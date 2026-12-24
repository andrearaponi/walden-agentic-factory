---
walden_schema_version: v1alpha1
status: in-review
approved_at: 
last_modified: 2026-12-24T09:39:33Z
approved_fingerprint: 
---

# Requirements Document

## Introduction

<!-- assumed: phase approvals are given by the operator's assistant after an independent round 0 of each phase, requirements included (decision of the operator, 2026-12-22) -->

An operator who wants to know how a round is going asks the assistant, who answers with a table: what is done, what runs, what is left, for how long, and how much longer. This feature puts that table on the page of `factory view`. It adds a part named Progress to the panel of each round, from what the page already reads and one more local file, and changes nothing else about how the page works.

What the page says today, by reading its code at the revision that contains `factory-health`:

| What the operator wants to know | What the page says |
| --- | --- |
| What is done and what is left | the phase of each item in a word, and in Health how many items are in each group. Nothing separates a finished implementation from a clean review or a merge |
| Who works now | the agents and their states, in a section apart from the items. An item names its holder, who may be free |
| What runs with nobody typing | the lock and its owner line, with no time of its own and no item |
| How long each activity took | the time of the open step. The closed ones are in the log only |
| How much longer | nothing. `factory-health` left this out |
| Whether the operator has to act | the lamp says `waiting on you`, and the tab counts a question, also when the only blocking question is for the assistant |

**What an estimate can be worth.** Every open step looks like steps that the same log has already closed. The rule of `R3` was tried backwards on the log of one real round with 290 closed activities, using at each moment only what was closed before it:

| Net time so far | Activities that lasted longer | With at least three comparable ones | Real time inside their whole range | Inside their middle half |
| --- | --- | --- | --- | --- |
| 1 min | 256 | 225 | 191 (85%) | 92 (41%) |
| 5 min | 193 | 163 | 134 (82%) | 70 (43%) |
| 10 min | 153 | 122 | 99 (81%) | 48 (39%) |
| 20 min | 93 | 69 | 54 (78%) | 27 (39%) |
| 30 min | 46 | 24 | 16 (67%) | 7 (29%) |

So the page gives the whole range and how many activities it comes from. A narrow range would be wrong more often than right. The middle value was off by 5 to 7 minutes in the median, with 8 to 15 minutes really left, so it never stands without its range.

The forecast for the round (`R3.AC4`) rests on much less. In the same round only 8 moments had three comparable items. The real time was inside the range in 4 of them, and shorter in the other 4. Three items that were open at the end had been in review for longer than any integrated one, and the rule gives no number for those. This is one round and no rate, and the page has to show how thin the basis is.

In this document:

- *open item*, *closed round*, *open step*, *holder* and *round step* are those of `event-log`, `factory-status` and `slim-board#R3.AC1`. *Diagnostic that has reported* is that of `factory-health#R3.AC7`;
- an *activity* is a step of an item or of the round, from its assignment until it is closed, replaced by another step or dropped with its item. For a review step, what it reads (`on`) is part of the step. Giving the same step to somebody again before it is closed continues the same activity;
- the *elapsed time* of an activity runs from its first assignment to its closing, or to the reading while it is open. It says nothing about the work of a model or a processor;
- its *recorded wait* is the part of the elapsed time in which the round was held, or the step was blocked or paused and not yet assigned again. Time that is both counts once. Its *net time* is the rest;
- an open activity is *held up* while its step is blocked or paused, its item has an unanswered blocking question, or the round is held or closed;
- a *comparable activity* of an open one is a closed activity of the same step in the same log, of any item, whose net time is longer than the net time of the open one so far;
- an item is *integrated* in Progress when every repository with a merge request has its merge and no step of it is open, and a delivered item is integrated too. An item is *left* when it is neither integrated nor dropped nor a diagnostic that has reported;
- the *stages* of an item are specification, implementation, review, integration and delivery. A `fixes` step belongs to the specification after a round 0 and to the implementation otherwise, as in `event-log`. A `reproduction` belongs to the specification, or to the implementation of an item without a Walden feature;
- the *milestone* of an item is the furthest of `requirements`, `design`, `tasks`, `implementation`, `review` and merge request that the item has had. Its *time in the milestone* runs from the first event of that kind, without the time in which the round was held;
- a *comparable item* of an open one is an item of the same kind that is integrated or delivered, had the same milestone, and took longer from it to its last merge than the open one has been in it so far. That time is without holds too;
- a *background command* is a command of this round that holds an exclusive resource;
- times have the form of `factory-status#R10.AC4`, and are never negative.

<!-- assumed: Progress is on the page only. The text of `status` and format 1 stay as they are (source: the operator's request, which names `factory view`; factory-status R3.AC1) -->
<!-- assumed: at least three comparable activities or items for a number. With five the range held as often in the same trial (86% at 1 min) and 51 of 256 activities had none, in place of 31. The number of cases always stands next to the range -->
<!-- assumed: the task document of an item is read as a file in the item's worktree. It is a tracked document that the round itself writes, the reading of `status` already looks at those worktrees, and no command runs. A box that is checked is not evidence that still holds: `walden status` would say that, and it would be a command at each refresh -->
<!-- assumed: no cost or tokens. `factory costs` and `factory rework` get them from session archives, which this page must not read. The gap is stated in Out Of Scope -->
<!-- assumed: only a blocking question whose audience is the assistant stops counting as one that waits on the operator. One without an audience counts as today -->
<!-- assumed: earlier rounds are no basis for an estimate. Their team, models and items differ, and the page would need to find and read other folders -->

### Impact On Existing Contracts

The contracts were looked up by output: the sections of the panel, the lamp, the title, what a reading opens and runs, and what Health leaves out. The approved tests of the page were read for each: none has a blocking question for the assistant alone. Nothing was run yet on a copy.

| Operation | Existing contract | Proposed effect |
| --- | --- | --- |
| Qualify | `factory-status#R10.AC2` | The number in the title leaves out the blocking questions for the assistant (`R2.AC1`). |
| Qualify | `factory-status#R10.AC3` | A panel has one more part, Progress. `waiting on you`, its count and its section leave out the blocking questions for the assistant, which the page shows as such (`R2.AC1`). The other states, words, counts and sections stay. |
| Preserve | `factory-status#R3.AC1`, `factory-status#R4.AC1`, `factory-status#R4.AC7`, `factory-status#R10.AC1`, `factory-status#C2` | The text of `status`, `status --json` and `/status.json` do not change. The JSON goes on listing the questions of every audience. |
| Preserve | `factory-status#R8.AC7`, `factory-status#R8.AC8`, `factory-status#R9` | Refresh, cache, limits, headers, escaping and read-only behavior stay. |
| Preserve | `factory-status#R10.AC5` | The order of the items and their detail stay. |
| Preserve | `factory-health#R1`, `factory-health#R2`, `factory-health#R3`, `factory-health#R4`, `factory-health#R5` | Health keeps its lines, its rules and its independence of Core. Progress is another part, and Core counts there only for who works. |
| Preserve | `herdr-observers#R1` | A worker whose terminal is kept, lost, replaced or unverified keeps its words, and Progress does not call it working. |
| Preserve | `factory-metrics#R3.AC4`, `factory-metrics-and-lifecycle#R8.AC1` | No report changes, no attention line is added, and nothing more is exported. |

The lines about time and forecasts under Out Of Scope of `factory-health` limited that feature. They are no rule against showing them here.

## Requirements

### R1 Show what is done and what is left

**User Story:** As an operator, I want to see how far each item and the round are, so that I do not take a finished implementation for a finished round.

#### Acceptance Criteria

1. `R1.AC1` WHEN `factory view` shows a round, the system SHALL give in Progress how many of its items are integrated, how many are delivered and how many are left.
   - Acceptance check: with two items delivered, one integrated, one in `implementation`, one `queued` and one dropped, three of five are integrated, two of those are delivered, two are left, and the dropped one is counted apart. So is a diagnostic that has reported. An item merged in one of the two repositories it asked for is left. With every item integrated and nothing delivered, the round does not read as finished. A round without items says so.
2. `R1.AC2` WHEN `factory view` shows an item that is not dropped, the system SHALL give each of its stages one of the words done, in progress, stopped, to do and not needed.
   - Acceptance check, in general: a stage is to do until its first step is given, and in progress from then until it is done, also while no step is open. A blocked or paused step makes its stage stopped until the step is given again. A diagnostic has no stages, and the page says that it is one.
   - Acceptance check, specification and implementation: specification is done when a step of the implementation or a code review has followed its last step, and is not needed for an item without a Walden feature. After a closed `tasks` it is still in progress. Implementation is done when its last step was closed, and in progress again during a correction after a code review.
   - Acceptance check, review: it is done only when the last code review left no open blocker or major and no step was closed after it. An item with a clean round 0 and no code review has its review to do, and so has one whose correction was closed after the last review, until the next review is given.
   - Acceptance check, the end: integration is in progress from the first merge request, and done only for an integrated item. Delivery is done only for a delivered item, and is otherwise to do. An item that was given back after its merge shows the stage of its open step as in progress and its integration as to do.
3. `R1.AC3` The system SHALL mark a stage that is done with a check mark next to its word, and no other stage with one.
   - Acceptance check: with styles and colors removed the five words still tell the stages apart, and a screen reader gets the word of each stage once.
4. `R1.AC4` WHEN `factory view` shows a round, the system SHALL give in Progress each round step as closed, in progress, stopped or to do.
   - Acceptance check: with `integration` closed, `test` blocked and `verify` never given, the three words are closed, stopped and to do. An `integration` given again is in progress. A closed step has no check mark, and Progress does not say that it passed: the log does not know.
5. `R1.AC5` WHILE an item with a Walden feature is in `implementation`, `review` or `ready`, the system SHALL show how many of the tasks in its task document are checked off, for each of its repositories.
   - Acceptance check: a document with nine tasks, four of them checked, gives 4 of 9 with words that say checked off and not verified. A task with subtasks counts by its subtasks. A box in a code block or in the text of a task does not count. Checking one more is there at the next reading.
6. `R1.AC6` IF the task document of `R1.AC5` cannot be read as one, THEN the system SHALL say that the number of tasks is unknown.
   - Acceptance check: a missing worktree, a missing document, one without tasks, a folder or a link in its place, one without read permission and one larger than 1 MiB each give unknown and never 0, and the rest of the panel is complete. A link that leads out of the worktree is not followed.

### R2 Show who acts now

**User Story:** As an operator, I want to see whether I have to do something and what is really running, so that I neither wait for nothing nor interrupt a check.

#### Acceptance Criteria

1. `R2.AC1` WHEN `factory view` shows a round, the system SHALL say in Progress whether a blocking question waits on the operator, apart from those that wait on the assistant.
   - Acceptance check: with question 40 for the operator and 76 for the assistant, each is named under its own audience, the title counts 1 and the lamp says `waiting on you`. With 76 alone, Progress says that nothing waits on the operator and that 76 waits on the assistant. The title has no number and the lamp gives the next state of its order. The text of 76 can still be read on the page. Two rounds on one page add up only the questions for the operator.
2. `R2.AC2` WHEN an item has an open step, the system SHALL show its holder with the state that Core gives for that holder at the reading.
   - Acceptance check: the holder of an open `design` is shown as working, as free, as blocked and as unknown when Core says so, and the step stays open in all four. A holder whose terminal is kept, lost, replaced or unverified has the words of the Agents section and never `working`. With Core not reachable the state is unknown.
3. `R2.AC3` WHILE Core can be reached, the system SHALL name in Progress the agents that work at the reading, each with its open steps.
   - Acceptance check: an agent that works without a step is there and is said to have none. A free holder is not there. With nobody working it says so. With Core not reachable it says that who works is unknown, and does not say nobody.
4. `R2.AC4` WHILE a command of this round holds an exclusive resource, the system SHALL show in Progress the resource, for how long it has been held and whether its process is still there.
   - Acceptance check: with every agent free and a resource held for 44 minutes, Progress shows the resource and 44 min as a background command, and no agent as working because of it. When the command was started in the worktree of an item, the item is named, and otherwise none is. A process that is gone is said to be gone. A start time that cannot be read is unknown. The resource of another round is not there. Progress says that the command holds the resource, and not that it advances.
5. `R2.AC5` WHILE an open item has no working holder, the system SHALL show who can move it on, by the rules of Health for the next move.
   - Acceptance check: a blocked `implementation` names the orchestrator, one with question 76 the assistant, one with question 40 the operator, an item without a next step the orchestrator, and an open merge request the assistant. For any other open step it is the holder, whose state stands next to the name. A `queued` item is said not to have started. In a held or closed round nobody is named, and the round is said to be paused or closed. The reason and the text of the question are not repeated.

### R3 Show times and honest estimates

**User Story:** As an operator, I want to know how long things take and how much longer they may take, so that I can decide when to come back.

#### Acceptance Criteria

1. `R3.AC1` WHILE an activity is open, the system SHALL show its elapsed time and, when it has one, its recorded wait apart from it.
   - Acceptance check: a step given at 10:00, with a hold from 10:20 to 11:04 and read at 11:30, gives 1 h 30 min, of which 44 min of recorded wait. A step that was blocked at 10:10, given again at 10:25, and in a hold from 10:20 to 10:40 has 30 min of wait and not 35. Without a wait none is shown. The words say elapsed, and never work, active or CPU.
2. `R3.AC2` WHILE an activity is open, is not held up and has at least three comparable ones, the system SHALL show an estimate of its remaining time as the middle and the whole range of theirs, with their number.
   - Acceptance check: closed `design` activities with net times of 8, 12, 20, 30 and 50 min and an open one at 10 min net give 15 min left, from 2 to 40, from 4 earlier ones. A hold of an hour during the open one changes none of these numbers. A `round0` on `design` has no part in it, and neither has one on `requirements` in an estimate for `round0` on `design`. With four comparable ones the middle is the mean of the two in the middle, in whole minutes rounded down. Two minutes later, at 12 min net, the one of 12 min no longer counts: 18 min left, from 8 to 38, from 3.
3. `R3.AC3` IF an open activity has no estimate, THEN the system SHALL say why there is none.
   - Acceptance check: a kind of step that was closed twice gives too few earlier ones, with the number 2. An activity that has taken longer than all of 12 earlier ones says that, and gives neither 0 min nor a negative time. With two of 12 still longer it says that only two took this long. Each way of being held up is named as the reason. No case gives a number for the time left.
4. `R3.AC4` WHILE every item that is left has at least three comparable items and none of the obstacles of `R3.AC5`, the system SHALL show for the round when the last of them may be integrated, as a range of time left and of local clock time.
   - Acceptance check: item `A` has 60 to 200 min left by its comparable ones and item `B` 90 to 150 min. The round gives 90 to 200 min, which is the later of the two at each end, and not the sums 150 and 350. It names the item that sets the later end and the smallest number of comparable items. Read at 23:30, the clock times carry the date of the next day. The words say that this is until the last integration, if the items go on like the earlier ones, and that the test, the final verification and the delivery are not in it.
5. `R3.AC5` IF the forecast of `R3.AC4` cannot be given, THEN the system SHALL say what prevents it.
   - Acceptance check: each of these alone gives no number and is named, with its item: a `queued` item, a blocked or paused step, an unanswered blocking question with its number and audience, too few comparable items, an item that is in its milestone for longer than every earlier one, an item given back after its merge. A held and a closed round are named too. With several, the first is named and the others are counted. With every item integrated it says that no forecast covers what is left.
6. `R3.AC6` WHERE the operator opens the detail of an item, the system SHALL show for each kind of step that the item had the number of its activities, their elapsed time and their recorded wait.
   - Acceptance check: two rounds of `round0` on `design` of 20 and 25 min, the second with 5 min of hold, give 2 times, 45 min, of which 5 min of recorded wait. An open activity is in the sum and is marked as open. The detail also has the last result of the item and, where `R1.AC5` applies, the title of each task with its box. The sum is for one item, whose steps never overlap, and no sum of several items is shown. A detail that is open stays open when the page refreshes.

### R4 Keep the page small, private and honest

**User Story:** As an operator with telemetry off, I want this from what my machine already has, so that looking at a round costs and reveals nothing.

#### Acceptance Criteria

1. `R4.AC1` IF a complete line of the event log is not valid, THEN the system SHALL say in Progress that stages, times and estimates are unknown, and give none of them.
   - Acceptance check: a log with a damaged line gives no number from the log and names `factory log verify`. Who works and the background commands are still there. With only a cut last line, Progress is computed from the complete ones. An event time that cannot be read makes the times that need it unknown, and no estimate uses them.
2. `R4.AC2` WHEN the page is refreshed, the system SHALL compute Progress without starting a process, without a network connection and without opening a session archive.
   - Acceptance check: compared with the page before this feature, one reading starts the same processes, makes the same calls to Core and opens only the task documents of `R1.AC5` in addition. With telemetry on, off and unanswered the page is the same and no request leaves. No file in the round or in a worktree changes.
3. `R4.AC3` The system SHALL put into Progress no folder path, command line, process number, terminal address, session or launch identifier, or text of a question, note, reason or closing.
   - Acceptance check: with a unique marker in each of these, none is in Progress, open or closed. A marker in an item id, a holder name, a repository name, a resource name and a task title is there as text, and markup in it is not interpreted. The other sections keep what they show.
4. `R4.AC4` WHEN the panel of one round is shown at 1440 by 900 CSS pixels, the system SHALL show without scrolling the facts of `R1.AC1`, `R1.AC4`, `R2.AC1`, `R2.AC3`, `R2.AC4` and `R3.AC4` or `R3.AC5`.
   - Acceptance check: with twelve items, nine agents of which four work, one held resource, two blocking questions and one attention line, all of them are inside the window at the top of the page, with the time of the reading.
5. `R4.AC5` WHILE the window is 375 to 1440 CSS pixels wide, the system SHALL show Progress without making the page scroll sideways.
   - Acceptance check: at 375, 704, 705, 1024, 1025, 1120, 1121 and 1440 pixels, with names of 32 and 64 characters, an unbroken repository name and task title of 200 characters outside ASCII, a question of nearly 65,536 bytes, no item, and two rounds on one page, nothing covers other text, and each word of a stage, time and number can be read in full. The detail of an item opens and closes with the keyboard.

## Non-Functional Requirements

- `NFR1` **Same age for everything.** All facts of Progress come from one reading of the round, whose time the page shows, and refresh with the page as it does today. When the page cannot be read again, the present warning covers Progress too. Bridges: `R1.AC1`, `R2.AC2`, `R3.AC1`.
- `NFR2` **Bounded.** A reading opens at most one task document for each repository of each item that `R1.AC5` names, and at most 1 MiB of each. The detail of an item has one line for each kind of step, not one for each activity. Bridges: `R1.AC5`, `R1.AC6`, `R3.AC6`, `R4.AC2`.
- `NFR3` **Explainable.** Every estimate stands with its range, the number of cases it comes from and the word estimate. There is no percentage of completion, no score and no countdown between two readings. Bridges: `R3.AC2`, `R3.AC4`, `R1.AC1`.
- `NFR4` **Not by color alone.** Each state is a word. A mark or a color only repeats it. Bridges: `R1.AC3`, `R2.AC2`, `R4.AC5`.

## Constraints And Dependencies

- `C1` Only the Go standard library, on Linux and macOS. No new command, option, event, event field, stored file, service or setting, and no change to what telemetry sends.
- `C2` It needs `factory-health`, whose rules for the next move and the last result it uses and does not write again. `active-supervision` moves the test for a closed round to a shared function and changes nothing on the page: the one that is merged second uses that function.
- `C3` The page stays local and read-only, with its present script, headers and limits. It gets no control that acts on the round.
- `C4` Existing tests, proofs and historical specifications stay as they are. If one stands in the way, the work stops and the operator is asked.
- `C5` `README.md` and `references/running.md` say what Progress shows, that an estimate is no promise, and that telemetry is not needed for it. The line for `CHANGELOG.md` is handed to the release.

## Out Of Scope

- Cost and tokens. The only local sources are the session archives that `factory costs` and `factory rework` read, and the telemetry of the round. The page does not show them, and names no substitute.
- Any use of a telemetry backend, and any change to telemetry. Deep analysis of the same history stays there and in the reports.
- A check that runs without an exclusive resource. Nothing records it, so the page cannot show it. How far a background command has got is not recorded either.
- Whether the evidence of a checked task still holds. `walden status` and `walden verify` say so.
- A forecast for the test, the final verification and the delivery. A round has each of them once or twice, which is no basis.
- Estimates from other rounds, by agent or by model, and any judgement of an agent's speed.
- Answering, assigning or approving from the page, and any alert for a long activity or a missed estimate.
- Progress in the text of `status` or in its JSON.
