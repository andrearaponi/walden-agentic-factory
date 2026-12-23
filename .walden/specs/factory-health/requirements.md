---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-23T03:30:52Z
last_modified: 2026-12-23T03:30:52Z
approved_fingerprint: sha256:a03cdde64d9e521c9de5b6ab6594d7f9929cb93ee0dd9837836dee871dd0e562
---

# Requirements Document

## Introduction

<!-- assumed: phase approvals are given by the operator's assistant after an independent round 0 of each phase, requirements included (decision of the operator, 2026-12-22) -->

`factory status` and the page of `factory view` say which agents work and which phase each item is in. A working agent is a sign of life and not of progress: an item can stand still while another one keeps the team busy. This feature adds a Health section that says, from the event log alone, what each item last produced, how often it was corrected, what its last review found, what the review of the integration left open, and who has to make the next move. It also corrects four readings where something unknown looks like zero or like "all is well".

What was run on the base, in a scratch round with the fake Core and telemetry off:

| Case | What the base shows |
| --- | --- |
| The implementation of an item is closed, nobody was given its next step, and another agent works | its phase under Items and the closing line under Last events, until five newer events push that out. Nothing says that the next step is missing, or since when |
| An item is `ready` and its merge request is open | the event under Last events, until five newer ones push it out. As something that waits, with its age, it is only in `status --for assistant` |
| The round step `verify` is blocked | the event under Last events, until five newer ones push it out. No section keeps it, or says who has the next move |
| The round step `integration` is closed and `test` is not handed out | the same |
| The review of `integration` found a blocker, while an item is still being built | after five newer events nothing in `status --for assistant`. `factory show --step integration` still lists the finding as open |
| Two of four agents have the state `unknown` | the page counts `0/4 agents working` |
| The lock folder cannot be read | `none in use` in the text and on the page, and no attention line |
| The Git `HEAD` of a `ready` item's worktree cannot be read | no line, as when the review is current |
| The log line that asked a blocking question is damaged | `0 blocking`. Attention names the damaged line. `factory metrics` refuses the same log |

The first case has a cost on record. In one round five steps waited 27 to 42 minutes for the next one, and nothing showed them (`references/lessons.md`, section 6 and the twelfth proposal of its list). That is one round, and no rate.

Two reports already count part of this. `factory metrics` counts review rounds and findings for a retrospective, and `factory rework` divides the cost of sessions. Neither says what is true now or who has the next move. Health uses their counting rules and does not replace them.

In this document:

- *open item*, *closed round*, *open merge request*, *waiting age* and *last resume time* are those of `factory-status`. A closed round counts as in `slim-board#R3.AC1`, by an event or by the regular file `state/closed`;
- an *active item* is one that has left `queued` and is not `integrated`, `delivered` or `dropped`. A `ready` item is active;
- a *result* of an item is a `step.done`, a `review.round`, an `approval` or a `merge.done` of that item. An assignment, a note, a question, an answer, a block, a pause, a merge request and a commit are not results. A review that finds a blocker is one: the review was done;
- a *correction* is a `fixes` step, from its assignment until it is closed, replaced by another step or dropped with its item. A second assignment of `fixes` before that belongs to the same correction. It is a correction *after round 0* or *after a code review* by the last review before its first assignment, as in `review-rework#R2.AC2`, and *without a review* when there was none;
- a *wait* is a next move that somebody owes. Its *age* is the waiting age from the event that made the move due. When that event is earlier than the last resume time, the age since the resume stands next to it, as in `factory-status#R4.AC14`. A blocking question hands the move to its audience, and the answer hands it back: for an item, the move of the orchestrator is due from the event that `R3.AC1` or `R3.AC2` names, or from the last answer to a blocking question of that item when that is later. The answer to a question that did not block changes no age. The move of `R3.AC8` is due from the event after which its conditions last became true: the closing of the round step, or a later one, such as the merge or the drop of the last item that was not settled;
- a *settled item* is one that asks nothing more of the round for now: it is dropped, or it is `integrated`, `delivered` or a diagnostic that has reported (`R3.AC7`), with no open step and no wait of its own;
- every time that Health gives as *how long*, an age included, has the form of `factory-status#R10.AC4`: `<m> min`, `<h> h <m> min` or `<d> d <h> h`, in the text and on the page. It is never negative. The ages of the other sections keep their form;
- the *state* of an open step is one of the words `open`, `blocked` and `paused`. The log calls the first one working from the assignment on, also when its holder does nothing, so Health does not use that word.

A wait is a fact and not a fault. The orchestrator can hold back a step on purpose, for example for an item that depends on another one. Health says how long, and a person or a later feature judges.

<!-- assumed: Health is a section of `status` and of the page, and no new command: `status` is already read before every answer to the operator, and the page shows the operator the same round (source: references/running.md, section 1; README.md) -->
<!-- assumed: no threshold and no new attention line for a long wait. No source gives a limit, and `wait` and `serve` have their own for holders, questions and merge requests (source: factory-wait R4 and R5, factory-serve R3 and R4) -->
<!-- assumed: programs do not get Health in `status --json`, because format 1 has exactly 13 keys (source: factory-status R3.AC1 and R4.AC7). A second format is a separate decision and is not ruled out -->
<!-- assumed: the reading of a damaged log follows `factory metrics`, which gives no number for a damaged complete line and ignores a cut last line (source: factory-metrics R1.AC3 and R1.AC5) -->
<!-- assumed: after a round step the assistant has the next move, because it does the merges and the delivery and asks for each round step (source: assets/factory/roles/orchestrator.md, "Integration, manual test and final verify"). What comes after that step is due only when every item is settled: integration starts with two ready items and is repeated while others are still built (source: SKILL.md, section 5; references/integration-and-delivery.md, section 1). What the step found does not depend on that: its fixes go to the items' branches and then into the integration again (source: SKILL.md, section 5). The log keeps the findings and not who corrects them, so Health shows them as a fact (R2.AC5) and names nobody. A blocked `test` waits on the assistant too, who reads the tester's questions (source: assets/factory/roles/tester.md; references/running.md, section 4) -->
<!-- assumed: a drop does not end the wait of a blocking question, because `status` goes on counting that question until it is answered -->
<!-- assumed: R1.AC3 on round steps, R1.AC5, R2.AC4, R2.AC5, R3.AC8 and R4.AC4 are additions of the writer and of the independent review, from the runs above and from reading the state function -->

### Impact On Existing Contracts

The contracts were looked up by what changes: the sections of the text, the parts of the page, the count of agents, the resources, and who is told about a wait. A trial on a copy of the base, with a placeholder for the text of Health, passed the existing tests of `status`, of the page, of `serve` and of telemetry, and those of the commands that read a status. It shows that the additions fit, and nothing about what Health computes.

| Operation | Existing contract | Proposed effect |
| --- | --- | --- |
| Qualify | `factory-status#R4.AC1` | The text has one more section, Health. The other sections keep their headings and order, and their words except in the case of `R4.AC2`. |
| Qualify | `factory-status#R10.AC3` | A panel has one more section, Health. The count of working agents names the agents whose state is unknown (`R4.AC3`), and unreadable resources are not shown as unused (`R4.AC2`). States, lampwords and the other parts stay. |
| Add | `factory-status#R5.AC2`, `factory-status#R6.AC1` | Neither says what happens when the lock folder, or the `HEAD` of a worktree that exists, cannot be read. `R4.AC2` and `R4.AC4` do. |
| Preserve | `factory-status#R3.AC1`, `factory-status#R4.AC7`, `factory-status#R10.AC1`, `factory-status#C2` | Format 1 keeps its 13 keys, their names and types, in `status --json` and in `/status.json`. |
| Preserve | `factory-status#R4.AC2`, `factory-status#R4.AC9`, `factory-status#R4.AC11`, `factory-status#R4.AC13` | The filter by audience and `== Pending for assistant` stay as they are. Health is the same for every audience and names a question only by its number. |
| Preserve | `factory-status#R1.AC5`, `factory-status#R1.AC8`, `factory-status#R9.AC6`, `factory-status#R9.AC7` | A damaged log still gives the readable items and its attention line. Reading writes nothing, takes no log lock, and the page escapes what it shows. |
| Preserve | `factory-status#R6.AC2`, `factory-status#R6.AC3`, `factory-status#R6.AC4`, `slim-board#R3` | The present attention lines, and what a held or closed round says, stay. |
| Preserve | `factory-wait#R2.AC1` | Whom an event wakes stays. Health names who has the next move, which after a round step is not always the actor that the event wakes. |
| Preserve | `factory-metrics#R3.AC4`, `factory-metrics#R3.AC5`, `review-rework#R2.AC2` | Both reports keep their output. Health counts with the same rules. |
| Preserve | `factory-metrics-and-lifecycle#R8.AC1`, `factory-metrics-and-lifecycle#R8.AC3` | The two new attention lines are exported like any other, only when telemetry is on, and their text only in full capture. |

The note under Out Of Scope of `factory-status` that leaves an assistant panel out of the page limited that revision. It is no rule against showing a wait there.

## Requirements

### R1 Show progress apart from signs of life

**User Story:** As an operator, I want to see what each item last produced, so that a busy team does not hide an item that stands still.

#### Acceptance Criteria

1. `R1.AC1` WHEN `factory status` runs without `--json`, the system SHALL show in Health how many of the round's items are queued, active, integrated, delivered and dropped, and how many of the active ones are `ready`.
   - Acceptance check: with one item in each of these states and one `ready`, the numbers add up to the number of items, the `ready` one counts as active and is named as the one of them that is ready, and a dropped item does not count as delivered. A round without items says so.
2. `R1.AC2` WHILE an item is active, the system SHALL show in Health its last result and how long ago that was.
   - Acceptance check: after a closed design, an assignment, a note, a question, a block and a commit leave the result and its time unchanged. A review that found a major and an approval each replace it, and so does a merge for an item that is assigned again after it. An item that was assigned and has closed nothing says that it has no result yet, and gives no age for one.
3. `R1.AC3` WHILE a step of an item or of the round is open, the system SHALL show in Health the step, its holder, its state and the time since its assignment.
   - Acceptance check: with an item in `design` and the round step `verify` blocked, both are there with their holders, the first as `open` and the second as `blocked`. Closing `verify` removes it as an open step. With its holder free, the first is still `open` and never `working`. The time is that of the assignment, whether its holder works or not.
4. `R1.AC4` The system SHALL give the same Health for the same event log, close marker and clock, whatever Core reports about the agents.
   - Acceptance check: one log is read with all agents working, all free, one of unknown state, and Core not reachable. The Agents section differs each time and Health does not.
5. `R1.AC5` WHEN a round step has been closed, the system SHALL show in Health the round step that was closed last and how long ago that was.
   - Acceptance check: with `integration` closed at 10:00 and an item in `implementation`, Health at 15:04 gives `integration` and 5 h 4 min, and names nobody for it. Five notes, a merge and handing out `test` leave the step and its time as they are, and closing `test` replaces them. A round in which no round step was closed shows none.

### R2 Show corrections and what the last review left

**User Story:** As an assistant, I want to see how much of an item's work is correction, and what its review and that of the integration left open, so that I look at the right place first.

#### Acceptance Criteria

1. `R2.AC1` WHILE an item is active, the system SHALL show in Health the number of its corrections after round 0 and the number after a code review, separately.
   - Acceptance check: a round 0 with a major, its correction, a code review with a blocker, and two corrections with a review between them give 1 and 2. Giving an open `fixes` step to another holder does not add one. A correction without a review before it is named as such and is in neither number.
2. `R2.AC2` WHEN an active item has had a review, the system SHALL show in Health the subject of its last review and the number of findings of the item that are still open, by severity.
   - Acceptance check: after a review with two majors and a minor, and a second that closes one major, one major and one minor are open. A finding that was left on a decision does not count as open.
3. `R2.AC3` IF an active item has had no code review, THEN the system SHALL say in Health that its code is not reviewed.
   - Acceptance check: this holds for an item that was never reviewed and for one with a clean round 0. Neither shows zero findings in the code. A clean code review does show that nothing was found.
4. `R2.AC4` WHILE an active item has open findings and no review has followed its last closed correction, the system SHALL say in Health that they are from before that correction.
   - Acceptance check: after a review with a major and a closed `fixes` step, the major is still counted and marked as from before the correction. The next review removes the mark, whether it closes the major or not.
5. `R2.AC5` WHEN the integration has had a review, the system SHALL show in Health the number of findings of the integration that are still open, by severity.
   - Acceptance check, what the review found: two logs differ only in the review that closed `integration` at 10:00, with one blocker in the first and no finding in the second, and an item is in `implementation` in both. At 15:04 the first gives one open blocker and the second says that no finding is open. An `integration` that its holder closed without a review gives no number, and not zero.
   - Acceptance check, how long it stays: the blocker is still there after five notes, after a merge, while `test` is open and after `test` was closed, and after a second review that does not close it. A review that closes it, a `finding.closed` and a finding left on a decision each end it. It is not among the findings of any item, and theirs are not in this number. Health names nobody for it. With every item settled, the wait of `R3.AC8` stands next to it.

### R3 Show who has the next move

**User Story:** As an orchestrator or an assistant who comes back to a round, I want to see every move that the log shows as owed, by whom and for how long, so that a finished step does not wait unseen.

#### Acceptance Criteria

1. `R3.AC1` WHILE an open item that has left `queued` and has a result, other than a diagnostic of `R3.AC7`, has no open step and no unanswered blocking question, the system SHALL show in Health that it waits on the orchestrator for its next step.
   - Acceptance check: the first case of the table above shows the item and the age of the wait, while another agent works. The age counts from its last result. An approval starts it again, and so does the answer to a blocking question of the item. The answer to one that did not block does not. With a hold and a resume in between, both ages are there. A `queued` item shows no wait of this kind, also when it has an approval.
2. `R3.AC2` WHILE a step of an item or of the round is blocked or paused, and it is not the step of an item with an unanswered blocking question, the system SHALL show in Health that it waits on the assistant when it is the round step `test`, and on the orchestrator otherwise.
   - Acceptance check: a blocked `design`, a paused `implementation` and a blocked `verify` are each there on the orchestrator, and a blocked `test` on the assistant, with the word blocked or paused and the age since that event. A `design` blocked at 15:32 whose blocking question is answered at 16:16 shows 1 min at 16:17, and not 45. A question about another item hides none of them. A blocking question without an item belongs to no step: with one open, the blocked `verify` and the wait of the question are both there.
3. `R3.AC3` WHILE a blocking question is unanswered, the system SHALL show in Health that its item, or the round, waits on the audience of the question.
   - Acceptance check: a question to the operator and one to the assistant give their number, their audience and their age, with each value of `--for` and without it. The text of the question is not repeated. A question that does not block shows no wait. The question of a dropped item still waits, as the other sections count it, until it is answered.
4. `R3.AC4` WHILE a merge request is open, the system SHALL show in Health that the item waits on the assistant for the merge in that repository.
   - Acceptance check: an item with requests in two repositories shows both, also without `--for assistant`. The merge in one leaves the other, although the item is then `integrated`. A repeated request keeps the first age.
5. `R3.AC5` WHEN the move that a wait names is recorded, the system SHALL no longer show that wait.
   - Acceptance check: an assignment, an answer and a merge each end the waits they settle at the next reading, and no other. A drop ends the waits of the item for a step and for a merge, and not that of a question. A note and a read inbox end none.
6. `R3.AC6` WHILE the round is held or closed, the system SHALL show in Health no wait.
   - Acceptance check: with two logs, one that has a wait of each of `R3.AC1` to `R3.AC4` and one that has the wait of `R3.AC8`, which cannot stand with all of those, `hold`, `round.closed` and a regular file `state/closed` each remove every wait, and Health says that the round is paused or closed. A round that is both reads as closed. The facts of `R1` and `R2` stay. After `resume` the waits are back.
7. `R3.AC7` WHEN a standalone diagnostic has reported its result, the system SHALL show it in Health as reported and not as waiting for a next step.
   - Acceptance check: an item registered with the scope `diagnostic-only` that closed `reproduction` shows its result and no wait. An ordinary item that closed the same step waits for the next one. A diagnostic whose step is blocked waits as in `R3.AC2`.
8. `R3.AC8` WHILE every item is settled, no round step is open and no `delivery.merged` has followed the round step that was closed last, the system SHALL show in Health that the round waits on the assistant for what comes after that step.
   - Acceptance check, when it shows: with `integration` closed at 10:00, by a review or by its holder, every item integrated or dropped and `test` not handed out, the step, the assistant and the age since 10:00 are there, also after five later notes. Handing out `test` ends this wait, and closing it starts one that names `test`. After a closed `verify`, `delivery.merged` ends it. An unanswered question of a dropped item, or one without an item, does not hide it.
   - Acceptance check, when it does not: with `integration` closed at 10:00 and one item still in `implementation`, there is no such wait at 15:04. When that item is merged at 15:10 the wait is there at 15:11 with 1 min, and not 5 h 11 min, and so it is when the item is dropped at 15:10 instead. There is none while a merged item is back for a correction, while the merge of an item in a second repository is open, or while an item is `queued`. A round in which no round step was closed has none. The waits of the items stay as they are.

### R4 Say unknown when it is not known

**User Story:** As an operator, I want a reading that failed to look different from zero, so that I do not decide on a number that nobody read.

#### Acceptance Criteria

1. `R4.AC1` IF a complete line of the event log is not valid, THEN the system SHALL say in Health that progress, corrections, reviews and waits are unknown, and give none of them.
   - Acceptance check: with the damaged question of the table above, Health names `factory log verify`, gives no number, and says that the counts of the other sections cover only the readable lines. The rest of `status` is as today. With only a cut last line, Health is computed from the complete ones.
2. `R4.AC2` IF the lock folder exists and cannot be listed, THEN the system SHALL say that the state of the exclusive resources is unknown.
   - Acceptance check: with a file in its place, and with a folder without read permission, neither the text nor the page says that none is in use, and an attention line says it in the text, on the page and in the JSON. A folder that does not exist still means that none is in use.
3. `R4.AC3` WHILE Core answers and the state of at least one agent is `unknown` or `?`, the system SHALL show on the page the number of those agents next to the number that work.
   - Acceptance check: with one agent working, two unknown and one free, the page gives 1 working and 2 unknown of 4. With none unknown, and with Core not reachable, the count is as today.
4. `R4.AC4` IF an item is `ready` or `integrated` after a code review and the `HEAD` of one of its existing worktrees cannot be read, THEN the system SHALL add an attention line which says that the item's review cannot be compared with that repository.
   - Acceptance check: in each of the two phases, with a worktree folder whose Git link is missing or broken, the line names the item and the repository. It goes when `HEAD` can be read again. A worktree that does not exist still gives no line, as the approved check of `factory-status#R6.AC1` asks, and neither does an item without a code review.

### R5 Show the same Health on the page

**User Story:** As an operator with several rounds in the browser, I want the facts of the text on the page, so that I need no terminal to see what stands still.

#### Acceptance Criteria

1. `R5.AC1` WHEN `factory view` shows a round, the system SHALL give in its panel the same Health as `factory status` for the same log, close marker and clock.
   - Acceptance check: for a log with a wait of each of `R3.AC1` to `R3.AC4`, one with the wait of `R3.AC8` and an open finding of the integration, a held one, a closed one, a damaged one and one without events, the items, numbers, ages and words for unknown are the same in both. Two rounds on one page keep their own. Markup in the repository name of a merge request is shown as text.
2. `R5.AC2` WHILE the window is 375 to 1440 CSS pixels wide, the system SHALL show Health without making the page scroll sideways.
   - Acceptance check: at 375, 704, 705, 1024, 1025, 1120, 1121 and 1440 pixels, which are both sides of each width where the page changes its layout, with item ids and agent names of 32 and of 64 characters, the longest that the log accepts, and an unbroken repository name of 200 characters outside ASCII, nothing covers other text, and who has the next move, its age and each number can be read in full. A question and a note of nearly 65,536 bytes add no text to Health.

## Non-Functional Requirements

- `NFR1` **Short.** In the text, an active item takes at most three lines of 100 characters, one more for each wait. An open round step, the round step that was closed last, the open findings of the integration and each wait of the round take one each. A long name is cut with `…`. A number, an age, a severity, the word unknown and the words of `R2.AC3` and `R2.AC4` never are, and no fact of `R1` or `R2` is left out for room. Bridges: `R1.AC2`, `R1.AC3`, `R1.AC5`, `R2.AC1`, `R2.AC2`, `R2.AC5`, `R3.AC1`.
- `NFR2` **Read-only and offline.** Health comes from the same reading of the log as the rest of `status`. It writes no file, takes no log lock and calls neither Core nor the network. Bridges: `R1.AC4`, `R5.AC1`.
- `NFR3` **Plain facts.** Health gives no order, no score and no colour that stands alone for a state. Bridges: `R3.AC1`, `R3.AC6`, `R3.AC8`, `R5.AC1`.

## Constraints And Dependencies

- `C1` Format 1 of `status --json` and `/status.json` stays as it is. The page stays local and read-only, with its present security headers.
- `C2` No new dependency: Go standard library, on Linux and macOS. Health needs no new event type, event field, stored file or command either. That is a choice of this feature, and not a rule against one later.
- `C3` Attention lines that other features add stay where they are. Health repeats none of them and depends on none.
- `C4` `references/running.md` explains the section and says that a wait is not a fault, and its sentence that the default output of `status` stays unchanged is corrected. `README.md` names Health among what `status` and the page show, and no longer says that `status --json` prints the same facts: Health is not in it. The twelfth proposal in `references/lessons.md` says what is now shown. `CHANGELOG.md` is not edited here: the release writes the entry, from the line that this feature hands over (`references/integration-and-delivery.md`, section 2).
- `C5` Existing tests and proofs keep their assertions, expected results and commands.

## Out Of Scope

- Waking an agent, prompting it, handing out a step, or recovering work after a restart.
- A limit, an alert or a notification for a long wait, and any change to `factory wait`, `factory serve` or their thresholds.
- Costs, tokens and time per item. `factory rework` and `factory costs` give them.
- Judging whether a review loop converges, whether findings are related, or whether an item will be ready in time.
- Who corrects a finding of the integration, and whether an item already has the correction. An assignment names no finding, so the log does not say it. Health gives the number of `R2.AC5` until the log ends the finding.
- What a round step found when it was closed without a review, such as a `test` that failed. Only the text of its closing says so, and Health cannot tell it from one that passed.
- When a `queued` item should get its first step, and when a new integration is worth doing while other items are still worked on. The log has no event that makes either due, so Health gives the number of queued items and the round step closed last, and names nobody.
- A first round step that nobody has asked for yet, and the parts of a delivery between the last round step and its merge, such as a pull request that waits on the operator. The log has no event that makes the first one due, and no command records the others.
- The check for commits that no line of the board follows (`factory-status#R6.AC4`), which also skips a `HEAD` that cannot be read. It looks at open items that have left `queued`, and Health shows the open step or the wait of each of them, with its time, whether the `HEAD` can be read or not.
- Why the orchestrator has not handed out a step. The log does not record it.
- Changes to `factory metrics`, which prints zero findings for an item that was never reviewed. It is a table for the retrospective and its approved contract asks for the sum.
