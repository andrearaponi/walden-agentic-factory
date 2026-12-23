---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-23T08:52:03Z
last_modified: 2026-12-23T08:52:03Z
approved_fingerprint: sha256:986fc4ecaf5076fe6f4d2bd26fe386d3a99cfc6493d0c65826dcf7734df05926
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
- a *move* is something that an actor has to do next, of one of the kinds in the table. An event asks for it and a later event settles it, whoever wrote them. A move that is not settled is *open*. An actor can have more to do than its moves: Out Of Scope names what the table leaves out, and `R4.AC6` makes the command say it;
- an event was *shown* to an agent when it is not new for that agent: a wait or an inbox of that agent printed it, or a prompt for it was delivered. That does not prove that anyone read it.

| Move | Who has it | Asked by | Settled by the first later |
| --- | --- | --- | --- |
| Work on a step | the holder | `item.assigned` | result of that step, or `item.assigned` or `item.dropped` of the same scope |
| Decide what follows for an item | the orchestrator | a result of the item | result, `item.assigned`, `merge.requested`, `merge.done` or `item.dropped` of the item. For a `step.done` of an item with the scope `diagnostic-only`, also a question or a decision about it |
| Decide what follows for a stopped round step | the orchestrator | `step.blocked` or `step.paused` of `integration` or `verify` | result or `item.assigned` of the same round step, or `delivery.merged` |
| Decide what follows for the round | the assistant | any other result of a round step | result or `item.assigned` of the same round step, or `delivery.merged`. For a `step.done`, or a `review.round` with no open blocker and no open major, also `item.assigned` of another round step |
| Answer, or bring the answer of the operator | the assistant | `question.asked` | `question.answered` with its number |
| Merge | the assistant | the first `merge.requested` of an item for a repository since the last event that settled one | `merge.done` for that repository, or `item.assigned` or `item.dropped` of the item |

An open move is a fact and not a fault. The orchestrator can hold back a step on purpose, and a decision in words can hold back a merge. The command knows neither.

What follows a finished round step is the assistant's to decide, and so is what follows a stopped `test`, although the events of `integration` and `test` wake only the orchestrator. The orchestrator assigns a round step when the assistant asks, and the tester's questions go to the assistant. A stopped `integration` or `verify` is the orchestrator's: its role takes up blocked and paused work.

`integration` and `test` can be open together, so the result of one says nothing about the other. A step that is blocked or paused, or a review with an open blocker or major, still needs its own answer when another round step is assigned. A blocker or a major is open until it is closed or left on a decision. Once the last one of a review is closed or left, the review counts as one without them. If another round step was assigned after that review, the closing or the leaving settles the move at once. If not, the review stays open, also when another round step was assigned before it, until a later event of the table settles it.

<!-- assumed: a new command, and no option or mark in `inbox` and `wait`. A trial that marked settled events in their output failed 4 approved tests of factory-wait, which fix that output, and an option of `inbox` failed 2 that fix its help. A new command failed none of the tests of `internal/cli` (source: trials on a scratch clone, 2026-12-23) -->
<!-- assumed: a command for its caller, and no section of `status`, nor a `status --for orchestrator`. `status --for` filters by a name that anyone can give. It does not know who asks, and what was settled before the caller saw it, and the list of hand-offs, depend on the caller and on the cursors. A worker would need a value there too -->
<!-- assumed: the name `pending`, after the section `== Pending for assistant` (source: factory-status R4.AC9) -->
<!-- assumed: the reported result of a diagnostic is settled by a question or a decision about it, because the orchestrator reports it once and asks whether to keep it (source: assets/factory/PLAN.md, "Item cycle", step 2). A blocked or paused diagnostic has reported nothing, and is settled as any other item. An answer that says to drop it is then one of the answers that Out Of Scope names -->
<!-- assumed: what follows a finished round step or a stopped `test` goes to the assistant alone (source: the orchestrator's role, "Integration, manual test and final verify"; the tester's role; references/integration-and-delivery.md, sections 3 and 4). A stopped `integration` or `verify` goes to the orchestrator alone (source: its role, "Hold and resume"; factory-wait R2.AC1, where these events are not the assistant's) -->
<!-- assumed: no watcher that prompts an agent, although `references/lessons.md` proposes one in its seventh proposal. The operator's direction for this item excludes new live automation -->

### Impact On Existing Contracts

The contracts were looked up by output: who learns of an event and when, what an inbox prints, what a delivered prompt records, what `status` lists as pending, and what the documents say about resuming. No approved criterion changes.

| Operation | Existing contract | Proposed effect |
| --- | --- | --- |
| Add | `factory-wait#R8` | A second reading beside the inbox. The inbox gives what is new, `pending` gives what is open. |
| Preserve | `factory-wait#R1.AC6` | `inbox` and `wait` still refuse a damaged cursor. `pending`, which moves no cursor, says that it is damaged and still lists the open moves. |
| Preserve | `factory-wait#R1`, `factory-wait#R7`, `factory-wait#R8`, `factory-wait#R9`, `slim-board#R1.AC5`, `slim-board#R1.AC6` | Cursors, prompt records, the one wait per actor, and the output of `wait` and `inbox` stay as they are, byte for byte. |
| Preserve | `factory-wait#R2` | The events for each actor stay as they are. Some moves of the assistant are asked for by events that are not for it, so its wait does not return for them (`R3.AC6`). |
| Preserve | `factory-wait#R4.AC6`, `factory-wait#R5.AC2`, `factory-wait#R5.AC4`, `factory-serve#R3.AC4`, `factory-serve#R4.AC3` | Reports and alerts keep their limits and still come once. `pending` does not repeat them, and says so. |
| Preserve | `factory-status#R4.AC1`, `factory-status#R4.AC7`, `factory-status#R4.AC9`, `factory-status#R4.AC11`, `factory-status#R4.AC13` | `status`, its section `== Pending for assistant` and format 1 stay. For merge requests and blocking questions to the assistant, both commands name the same ones. |
| Preserve | `factory-commands#R10.AC6`, `factory-commands#R10.AC7`, `factory-herdr-core#R4.AC2`, `factory-herdr-core#R4.AC3` | No new prompt or notification. A prompt without confirmation is not sent again. |
| Preserve | `slim-review#R3` | The sentences on recovery that its approved proof fixes, in the orchestrator's role, the plan template and the running guide, stay word for word. The order of `R3.AC5` is added to them. |
| Preserve | `factory-commands#R11.AC4`, `factory-commands#R11.AC5` | The help of every role lists the new command by the present rule. |

## Requirements

### R1 Show what is still open for the caller

**User Story:** As an agent or an assistant who comes back to a round, I want to see what still needs a move from me, so that I neither miss it nor do it twice.

#### Acceptance Criteria

1. `R1.AC1` WHEN an actor runs `factory pending`, the system SHALL list every open move of that actor, whatever its cursor holds.
   - Acceptance check: after the first two cases of the table above, the orchestrator sees the closed step and the assistant sees both questions, although `inbox` says `nothing new`. A worker sees the step that it holds. With no open move the command says that it found none (`R4.AC6`). Each kind of move appears for its actor and for no other. A `step.blocked` of `test` and a `review.round` of `integration` appear for the assistant and not for the orchestrator. A `step.blocked` of `integration` and a `step.paused` of `verify` appear for the orchestrator and not for the assistant.
2. `R1.AC2` WHEN the event that settles a move is recorded, the system SHALL no longer list that move as open.
   - Acceptance check: each settling event of the table removes the move that it settles at the next reading, and no other. An assignment of an item cancels its merge requests in both of its repositories. A merge in one repository leaves the request in the other. With `integration` and `test` open together, `integration` closes with one blocker and then `test` closes: both results are open. An assignment of `verify` then settles the result of `test` and leaves the blocker, which a new assignment of `integration` settles. The same assignment of `verify` settles the review when its blocker was left before it. When the blocker is left after it, the review is gone at the next reading after the leaving. When `test` was assigned before that review and nothing after it, or when no other round step was ever assigned, the review is still listed right after its last blocker is left, and the next assignment of another round step settles it. A blocked `test` stays open after an assignment of `verify`, and a paused `verify` after one of `test`. `delivery.merged` settles them all. A question about a diagnostic settles its `step.done` and not its `step.blocked`. A note, a read inbox and an answer to another question settle nothing.
3. `R1.AC3` The system SHALL give for each open move its scope, the number and the local time of the event that asked for it, its age, and, when it was asked for before the last resume of the round, its age since that resume.
   - Acceptance check: the step, the question number with its audience and whether it blocks, and the repository with the last requested commit are there where they apply. A repeated merge request keeps the first number and age, and one made after a reassignment of the item has its own. After a hold and a `resume`, an older move has both ages and one asked for later has one. The text names `factory show` for reading more.
4. `R1.AC4` WHILE an item has an unanswered blocking question, the system SHALL name that question next to the orchestrator's open move for that item.
   - Acceptance check: a blocked step with a question to the operator is listed with the number of the question and `operator`. After the answer the move is still open and the question is no longer named. Both hold for a blocked diagnostic too. After a clean round 0 and `factory ask --approval`, the orchestrator has that review with the question next to it, and the assistant has the question. A blocking question to the operator is a move of the assistant, who brings the answer. A question that does not block is a move of the assistant too, and is not named next to the orchestrator's move. A question about another item is not named there.
5. `R1.AC5` WHEN the caller has new events that asked it for a move that is already settled, the system SHALL list them apart from the open moves, each with the event that settled it.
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
   - Acceptance check: with a cursor that is no number, one past the last event, and a prompt record without read permission, the text names the file, and neither a confirmed nor an unconfirmed arrival is claimed for that agent. This holds for the caller's own files in `R1.AC5` too: the command is not refused, and the open moves are still listed. A file that does not exist means that nothing was shown by it.

### R3 Come back with or without being woken

**User Story:** As an operator, I want supervision to recover also where nothing can wake the chat, so that a quiet chat is not taken for a quiet round.

#### Acceptance Criteria

1. `R3.AC1` WHEN the assistant or the orchestrator runs `factory pending`, the system SHALL say whether a wait of the caller is running, with its process ID.
   - Acceptance check: the answer changes when a wait starts, when it ends, and when it is killed with `SIGKILL`. The mark file of a wait that has ended does not count as a running wait. With no mark file the answer is that no wait runs. For a wait of the caller that runs at this reading, the text gives the command that ends it without moving the cursor, the one that the refusal of a second wait names. `factory pending` itself sends no signal. A mark file that no wait holds gets no command, whatever number is in it. A mark file that is held, but with no whole number above 1 in it, such as `0`, `-1` or a word, gives unknown, with no process ID and no command. When another process holds the lock that the look needs, the text says unknown and the command does not wait for it. The same when the state cannot be found out for another cause.
2. `R3.AC2` WHEN the assistant runs `factory pending`, the system SHALL say also whether a wait of the orchestrator is running, with its process ID.
   - Acceptance check: with only the orchestrator waiting, the assistant sees one running and none of its own, and gets no command that ends it. The orchestrator is not told about the assistant's wait.
3. `R3.AC3` WHEN the system reports a running wait, the system SHALL say that this does not show that a chat will be woken.
   - Acceptance check: the sixth case of the table above gives that text while the wait without a reader runs. No text of the command says that somebody is watching, or that the chat will be called.
4. `R3.AC4` The system SHALL document how a supervisor finds out whether its CLI wakes the chat at the end of a background command, and what to do if not.
   - Acceptance check: the documentation has a trial with a wait of a few seconds that needs no agent and no model beyond the chat itself, and says to read what that wait printed. For a CLI that did not wake the chat, it says to tell the operator so, and to run `factory pending` at the start of each turn. Each text that says that a CLI calls its chat again also says what to do when it does not: wait inside the turn, with a short limit, as for the other CLIs. This holds for the two that say it of Claude Code today, the orchestrator's role and the plan template. The running guide gives the CLI version on which it was seen. That observation is one ordinary `factory wait` of a supervisor's own chat: the version, what the wait printed, and that the chat went on without a message from anyone. It is kept with the review of this feature. For a CLI without it, the guide says that waking was not verified.
5. `R3.AC5` The system SHALL document the order for coming back to a round after a lost session or a restart, for the assistant and for the orchestrator.
   - *The old wait*, for both: `factory pending` says whether a wait of the caller runs, on a held round too. The caller ends a wait that this session did not start, or that it is not sure of, with the command that `factory pending` has just given, and runs `factory pending` again before anything else. Left running, that wait prints the next event to nobody. The caller never uses a process ID from an earlier output, from a file or of another actor. When the answer is unknown it reads again. If it stays unknown, it ends no process, starts no wait and says so to a person: the assistant to the operator, the orchestrator with `factory ask`.
   - *One wait*, for both: an actor has one wait at a time. A wait that this session started and that still runs is that one wait, and "one new wait" below is only for a caller that has none. For the short wait on a held round, the assistant first ends a longer one of its own with the same command.
   - The assistant: first the agents and the watcher; then the old wait. On a round that is not held: the open moves, with `factory status` and the Decisions of `board/STATUS.md` for what they leave out; then the Resume prompt to the orchestrator. On a held round that is to go on: the Resume prompt first; then a short wait and `factory pending`, again until it no longer says that the round is held; then the open moves with the same two readings. In both cases, one new wait at the end, unless its own still runs.
   - The orchestrator, when it starts again or gets that prompt: first the plan and the boards; then the old wait; then `factory resume`, only for a held round, because `factory pending` lists nothing before it; then `factory pending`, with the same two readings; then its hand-offs as its role says; then one new wait, unless its own still runs.
   - Acceptance check: the skill, the running guide and the plan template give the assistant's order, and the orchestrator's role gives its own. None gives the orchestrator a command that only the assistant can run, such as `agents up`, `agents add` or `serve`. They keep the present rules on the Resume prompt, on held and closed rounds and on confirmed loss. They say that an old event in the inbox is news and not an order, that a move waiting for a person's answer stays with that person, and that a prompt without confirmation is not sent again. When the round stays held after the Resume prompt, they have the assistant look at the orchestrator with `factory agents read`, and not send the prompt again.
   - Acceptance check, the order in use: the documented steps are followed in a scratch round with the compiled CLI. In a round held with a merge request, a question to the assistant and a paused `verify` from before the hold, all already shown, the assistant is shown the first two and the orchestrator the third before their new waits start. With an old wait still running, an event recorded between the last reading and the new wait, and not delivered by a prompt, is returned by that new wait, once: a closed step for the orchestrator, a question for the assistant. An answer whose prompt was delivered to the orchestrator is not printed again. When only the assistant's session was lost, the orchestrator gets the Resume prompt while the wait that its session started still runs: it starts no other, none is refused, and that wait returns the next closed step once.
6. `R3.AC6` The system SHALL document that the assistant runs `factory pending` after every return and every timeout of its wait.
   - Acceptance check: the running guide and "Wait for what is yours" in the skill say it where they say the same of `factory status --for assistant`. They give the reason: a review of the integration and a result of `test` do not end a wait of the assistant, so the limit of that wait is how long such a move can stay unseen. In a scratch round where the review of the integration closes with one blocker, the assistant's wait ends at its limit with nothing new, and its `factory pending` lists that review.

### R4 Fail without a false "nothing to do"

**User Story:** As an assistant, I want a reading that failed or does not apply to look different from an empty one, so that I do not leave a round that waits for me.

#### Acceptance Criteria

1. `R4.AC1` IF a complete line of the event log is not valid, or the log cannot be read, THEN the system SHALL refuse `factory pending` and list no move.
   - Acceptance check: the exit status is 1. For an invalid line the message names `factory log verify`, as `inbox` does. A cut last line is skipped. A round without events has no open move and exits 0.
2. `R4.AC2` WHILE the round is held or closed, the system SHALL say so in `factory pending` and list no move, hand-off or number of new events.
   - Acceptance check: with one move of each kind, a hold, `round.closed` and a regular file `state/closed` each give that answer, with exit 0 and without the words for an empty list. A round that is both held and closed reads as closed. What `R3.AC1` and `R3.AC2` say of a running wait is still there. After `resume` the moves are back, with the ages of `R1.AC3`.
3. `R4.AC3` IF `factory inbox` refuses the caller for its identity, its registration or its folder, THEN the system SHALL refuse `factory pending` for the same cause.
   - Acceptance check: a worker of another round, a worker with a stale registration, and a folder without `state/` get exit 1 and a message that names the cause. None of them gets a list, the assistant's included. A worker whose terminal has ended in Core, with its registration unchanged, is refused too, and so is a worker when Core cannot be asked. A damaged cursor of the caller is not such a cause (`R2.AC4`).
4. `R4.AC4` WHEN `factory pending` runs, the system SHALL change nothing in the round.
   - Acceptance check: after two runs for every role, all files of the round have the same content and modification times and none was added. The fake Core received no input. The next `inbox` prints what it would have printed.
5. `R4.AC5` WHEN a wait starts, prints or ends while `factory pending` looks for a running wait of the same actor, the system SHALL let that wait go on as soon as the look ends, without a refusal and without losing an event.
   - Acceptance check: a reading is stopped during its look, with the lock that it takes. A wait of the same actor that starts then is not refused. Once the reading goes on, the wait returns the event that was recorded meanwhile, once, and ends as without the reading. A wait that was already running and has an event to print does the same. In the other order, with the lock held by a wait, the reading ends without waiting and says unknown. Waits of other actors are not held back.
6. `R4.AC6` WHEN `factory pending` gives the open moves of the caller, or finds none, the system SHALL say what that list does not cover and where to read it.
   - Acceptance check: the text is there with an empty list and with a list of one move, and does not say that there is nothing to do. For every caller it names answers and decisions, with the Decisions of `board/STATUS.md`. For the orchestrator and the assistant it also names the reports about agents, with `factory status`. For the orchestrator it also names the items that are still `queued`, with `factory status` and the Queue of the plan. For the assistant it also names the first round step after the last merge, the close of the round after the delivery, and the failures that the manual test gives only in its text, with `board/outcome.md`. An orchestrator whose lost session was told of a decision gets this text. So does one with four queued items and nothing handed out, and so does an assistant when every item is merged and no round step was assigned.

## Non-Functional Requirements

- `NFR1` **Immediate, and no other call to Core.** The command makes the same check of its caller as `factory inbox`, with the same limits and the same read-only calls to Core. Apart from that it reads files of the round only. It starts no other process, sends no input, does not use the network, and waits for nothing else. With the fake Core, the calls of a registered worker are `hello` and `terminal.get`, as many as `inbox` makes, and an assistant outside Core makes none. Bridges: `R1.AC1`, `R4.AC3`, `R4.AC4`, `R4.AC5`.
- `NFR2` **Safe to copy and to show.** Text from the log is printed as `inbox` prints it, one line for each event and cut to 200 characters, with one difference: each control character is replaced by a visible sign. With a decision, a reason and a question that hold an erase-line sequence, a carriage return, a bell and U+009B, the output has no control character but the ends of its own lines. Bridges: `R1.AC3`, `R1.AC5`.

## Constraints And Dependencies

- `C1` No new event type, event field, stored file, background process, prompt, notification or dependency. Go standard library, on Linux and macOS.
- `C2` The meaning of an open step, an unanswered question, an open merge request, a new event and a running wait comes from the code that decides it today. This feature adds no second rule for any of them. The check of the number in a held mark file (`R3.AC1`) only decides whether a process ID and a command can be shown.
- `C3` `factory-health` also shows who has the next move, from the same log. It answers another question for another reader: what holds the round, and who can release it. `factory pending` shows what its caller still has to do. So the two can differ on the same log, and a difference is not a fault. These requirements do not rest on the text of that feature, and the table above holds until it is revised. The design starts after the merge of that feature. It reads the same logs with both rules, lists what differs, and judges each difference by what the roles and the guides give the caller to do, not by the other rule. A difference comes back to these requirements, before the design is approved, only when it shows that the table is wrong for its caller: a move that its role gives it is missing and Out Of Scope does not name it, a move of somebody else is given to it, or a move is listed after it was done. These are examples of differences that are meant, and not a full list:
  - an item keeps its move of the orchestrator while a blocking question about it is unanswered, after a result of any kind, a clean round 0 that waits for its approval included, with the question next to it (`R1.AC4`);
  - a blocking question to the operator is a move of the assistant, who brings the answer, and so is a question that does not block;
  - the age of a move counts from the event that asked for it, and an approval or an answer does not start it again (`R1.AC3`);
  - a round step that ended is a move at once, also while an item or another round step is open;
  - the reported result of a diagnostic is a move until a question or a decision about it.
- `C4` Existing tests and proofs keep their assertions, expected results and commands. The roles stay within the limits of `tests/lint.sh`. A check that needs a second process runs the compiled CLI or a small entrypoint made for tests, never the Go test binary, and ends it within a limit.
- `C5` The texts that list the reading commands name the new one: in `SKILL.md`, "Wait for what is yours" and the row of `bin/factory`; in `references/running.md`, the paragraphs on `factory wait` and on `status --for assistant`; in section 11 of `references/lessons.md`, the row on waking. The line for `CHANGELOG.md` is kept with the record of this item and written there at the delivery, as `references/integration-and-delivery.md` says.

## Out Of Scope

- Waking a chat, prompting an agent, assigning a step, answering a question or restarting an agent or the watcher, or ending a wait. The command shows, and its caller acts.
- A mark on settled events in `wait` and `inbox`, and any change to their output, limits or cursors.
- Sections, lines or keys in `status`, the page and `status --json`, and a JSON form of `pending`.
- A record in the log that a prompt was not confirmed.
- Whether a wait that is running still has a reader. The factory cannot see it.
- What an actor has to do for an answer, a decision or a report about an agent that an earlier session was told. None of these has an event that settles it. The Decisions of `board/STATUS.md` hold the answers and the decisions, and `factory status` shows the agents.
- The first round step after the last merge, and the close of the round after `delivery.merged`. No event asks for them. `factory status` shows that every item is integrated or delivered.
- Failures that a `step.done` of `test` gives only in its text. The command does not read them, so the assignment of another round step settles that result.
- A trial in a live chat made for this feature.
- Items that are still `queued`. The orchestrator takes them from the Queue of the plan.
- Kept, lost and replaced workers, their warnings and their recovery, which belong to `herdr-observers`.
