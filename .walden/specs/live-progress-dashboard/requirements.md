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

An operator who wants to know how a round is going asks the assistant, who answers with a table: what is done, what runs, what is left, for how long, and how much longer. This feature puts that table on the page of `factory view`. It adds a short part named Progress to the panel of each round, and a few facts to the rows of the present Items table. Both come from what the page already reads and from the task documents of the items. The other sections, the title and the lamp stay as they are.

What the page says today, by reading its code at the revision that contains `factory-health`:

| What the operator wants to know | What the page says |
| --- | --- |
| What is done and what is left | the phase of each item in a word, and in Health how many items are in each group. Nothing separates a finished implementation from a clean review or a merge. The count `items open` leaves out the items that are `ready` |
| Who works now | the agents and their states, in a section apart from the items. An item names its holder, who may be free |
| What runs with nobody typing | the lock and its owner line, with no time of its own and no item |
| What an item waits for | the column `Waiting for` has the reason of a block and the numbers of the open questions, blocking or not. For a merge or a next step that nobody gave it is empty |
| How long each activity took | the time of the open step, in Health. The closed ones are in the log only |
| How much longer | nothing. `factory-health` left this out |
| Whether the operator has to act | the lamp says `waiting on you`, and the tab counts a question, also when the only blocking question is for the assistant. Whom it is for is in the text of the question |

**What an estimate can be worth.** Every open step looks like steps that the same log has already closed. The rule of `R3` was tried backwards on the log of one real round with 290 closed activities, using at each moment only what was closed before it:

| Net time so far | Activities that lasted longer | With at least three comparable ones | Real time inside their whole range | Inside their middle half |
| --- | --- | --- | --- | --- |
| 1 min | 256 | 225 | 191 (85%) | 92 (41%) |
| 5 min | 193 | 163 | 134 (82%) | 70 (43%) |
| 10 min | 153 | 122 | 99 (81%) | 48 (39%) |
| 20 min | 93 | 69 | 54 (78%) | 27 (39%) |
| 30 min | 46 | 24 | 16 (67%) | 7 (29%) |

So the page gives the whole range and how many activities it comes from. A narrow range would be wrong more often than right. The middle value was off by 5 to 7 minutes in the median, with 8 to 15 minutes really left, so it never stands without its range.

**What a finish time of the round would be worth: nothing.** The same rule, for the time from a phase of an item to its last merge, had three comparable items at 23 moments of that log. The real time was inside the range at 4 of them and shorter at 4. At the other 15 the item was still open and had already taken longer than the whole range. A finish time would have been too early each time that all items had a basis. An item waits for others, for decisions and for its place in the integration, and the earlier items do not tell for how long.

So the page gives no finish time. Each item that is left and has three comparable ones has a range, and the latest of the lower ends of those ranges is a time before which the last integration is not likely (`R3.AC4`). The page gives that time and names what is not known.

That time is loose too. The log could give one in 1417 of 2659 minutes. It was 97 min ahead in the median, and an hour or less in about 40% of those minutes, while the round still went on for 1255 min or more in the median. It moved later more than a dozen times, by up to 144 min, and 8 times just when it had come. It was never beaten, but the round was still open at the end of the log. For a single item the lower end was too late at 4 of the 23 moments. So the time says when it is too early to come back, and nothing about when the round will be over. This is one round and no rate, and the page shows the basis next to the time.

In this document:

- *open item*, *closed round*, *open step*, *holder* and *round step* are those of `event-log`, `factory-status` and `slim-board#R3.AC1`. *Diagnostic that has reported* is that of `factory-health#R3.AC7`;
- an *activity* is a step of an item or of the round, from its assignment until it is closed, replaced by another step or dropped with its item. For a review step, what it reads (`on`) is part of the step. Giving the same step to somebody again before it is closed continues the same activity;
- the *elapsed time* of an activity runs from its first assignment to its closing, or to the reading while it is open. It says nothing about the work of a model or a processor;
- its *recorded wait* is the part of the elapsed time in which the round was held, or the step was blocked or paused and not yet assigned again. Time that is both counts once. Its *net time* is the rest;
- an open activity is *held up* while its step is blocked or paused, or the round is held or closed. A blocking question alone does not hold it up: the holder can go on, and one who cannot marks the step as blocked;
- a *comparable activity* of an open one is a closed activity of the same step in the same log, of any item, whose net time is longer than the net time of the open one so far;
- the *state* of an item is the first line of this table that applies. It uses the phase of the item and the rules of Health, and keeps no state of its own:

| State | When |
| --- | --- |
| dropped | the item was dropped |
| merge requested | it has an open merge request, also when another repository of it is already merged |
| delivered, integrated | its phase says so |
| reported | it is a diagnostic that has reported |
| open, blocked, paused | it has an open step, in the words of Health |
| question open | it has an unanswered blocking question |
| not started | its phase is `queued` |
| next step not given | in every other case |

- an item is *left* unless its state is delivered, integrated, reported or dropped;
- the *milestone* of an item is the furthest of `requirements`, `design`, `tasks`, `implementation`, `review` and merge request that the item has had. Its *time in the milestone* runs from the first event of that kind, without the time in which the round was held;
- a *comparable item* of an open one is an item of the same kind that is integrated or delivered, had the same milestone, and took longer from it to its last merge than the open one has been in it so far. That time is without holds too;
- a *background command* is a command of this round that holds an exclusive resource;
- times have the form of `factory-status#R10.AC4`, and are never negative.

<!-- assumed: Progress is on the page only. The text of `status` and format 1 stay as they are (source: the operator's request, which names `factory view`; factory-status R3.AC1) -->
<!-- assumed: at least three comparable activities or items for a number, and not five, to have a number more often: at 1 min 31 of 256 activities had none, against 51. The range held as often at 1 min (85% and 86%) and less often later (78% and 82% at 20 min, 67% and 83% at 30 min, where only 12 activities had five). The number of cases always stands next to the range -->
<!-- assumed: the task document of an item is read as a file in the item's worktree. It is a tracked document that the round itself writes, the reading of `status` already looks at those worktrees, and no command runs. A box that is checked is not evidence that still holds: `walden status` would say that, and it would be a command at each refresh -->
<!-- assumed: no cost or tokens. `factory costs` and `factory rework` get them from session archives, which this page must not read. The gap is stated in Out Of Scope -->
<!-- assumed: the title, the lamp, their counts and the section of the questions go on counting the questions for the assistant too (source: the operator's decision that the feature only adds). Progress says whom each question is for, and says that they count it -->
<!-- assumed: a closed activity is in the detail of its item, as one sum for each kind of step, and not at first sight. One item of the round above was assigned 100 times -->
<!-- assumed: earlier rounds are no basis for an estimate. Their team, models and items differ, and the page would need to find and read other folders -->

### Impact On Existing Contracts

The contracts were looked up by output: the sections of the panel, the rows of the items, the title and the lamp, who counts a question, what a reading opens and runs, and what Health leaves out. The independent review tried an earlier draft that changed the title and the lamp on a copy. That part is gone.

| Operation | Existing contract | Proposed effect |
| --- | --- | --- |
| Qualify | `factory-status#R10.AC3` | A panel has one more part, Progress, before its sections, and the rows of Items have more facts and a detail. The states of the panel, the lamp and its order, the counts and all present sections with their content stay. |
| Preserve | `factory-status#R10.AC2`, `factory-status#R6.AC6` | The title, and the line that says how many questions wait when nobody works, count the questions of every audience, as today. |
| Preserve | `factory-status#R3.AC1`, `factory-status#R4.AC1`, `factory-status#R4.AC7`, `factory-status#R10.AC1`, `factory-status#C2` | The text of `status`, `status --json` and `/status.json` do not change. The JSON goes on listing the questions of every audience. |
| Preserve | `factory-status#R8.AC7`, `factory-status#R8.AC8`, `factory-status#R9` | Refresh, cache, limits, headers, escaping and read-only behavior stay. |
| Preserve | `factory-status#R10.AC5` | The order of the items and what the Detail column says stay. |
| Preserve | `factory-health#R1`, `factory-health#R2`, `factory-health#R3`, `factory-health#R4`, `factory-health#R5` | Health keeps its lines, its rules and its independence of Core. The state of an item and who has the next move follow the same rules. Core counts in Progress only for who works. |
| Preserve | `herdr-observers#R1` | A worker whose terminal is kept, lost, replaced or unverified keeps its words, and Progress does not call it working. |
| Preserve | `factory-metrics#R3.AC4`, `factory-metrics-and-lifecycle#R8.AC1` | No report changes, no attention line is added, and nothing more is exported. |

The lines about time and forecasts under Out Of Scope of `factory-health` limited that feature. They are no rule against showing them here.

## Requirements

### R1 Show what is done and what is left

**User Story:** As an operator, I want to see how far each item and the round are, so that I do not take a finished implementation for a finished round.

#### Acceptance Criteria

1. `R1.AC1` WHEN `factory view` shows a round, the system SHALL give in Progress how many of its items are integrated, how many are delivered and how many are left.
   - Acceptance check: with two items delivered, one integrated, one in `implementation`, one `queued` and one dropped, three of five are integrated, two of those are delivered, two are left, and the dropped one is counted apart. So is a diagnostic that has reported. Progress also says how many of those left have a merge requested, which `items open` does not count. With every item integrated and nothing delivered, the round does not read as finished. A round without items says so.
   - Acceptance check, two repositories: an item merged in one and with an open request in the other is left. Health counts it as integrated, by its phase, and Progress says next to its number that one merge is still open.
2. `R1.AC2` WHEN `factory view` shows an item, the system SHALL give its state in words next to its phase.
   - Acceptance check: one item for each line of the table of states has the word of that line. For an item with a clean review and no request the next step is not given. Merged, given back and with its fixes closed, that is so again, and it is not integrated. Requested again, it has a merge requested. A new assignment that voids a request makes it open. A `queued` item with question 40 has a question open.
   - Acceptance check, the column `Waiting for`: it says what it says today, and nothing in its row contradicts it. With a merge requested it is empty, and the state does not call that waiting.
   - Acceptance check, what came before: an item whose next step is not given names its last result as Health does. One whose tasks were approved says so, and can be told from one whose `design` was closed and from one whose `implementation` was closed.
3. `R1.AC3` WHEN an item has had `implementation` or a code review, the system SHALL show what its last code review left, apart from its state.
   - Acceptance check: a closed `implementation` without a review says that the code is not reviewed. A review with a major says one major open, and after the correction that this is from before it. A review that leaves two minors says so, and that no blocker and no major is open. An `implementation` or a correction that was closed after a clean review is said to be not reviewed since, in words, before a merge and after one. A clean round 0 is not a code review.
4. `R1.AC4` WHEN `factory view` shows a round, the system SHALL give in Progress each round step as closed, open, blocked, paused or not started.
   - Acceptance check: with `integration` closed, `test` blocked and `verify` never given, the three words are closed, blocked and not started. An `integration` given again is open. Progress does not say that a closed step passed: the log does not know.
5. `R1.AC5` WHILE an item with a Walden feature is in `implementation`, `review` or `ready`, the system SHALL show how many of the tasks in its task document are checked off, for each of its repositories.
   - Acceptance check: a document with nine tasks, four of them checked, gives 4 of 9 with words that say checked off and not verified. A task with subtasks counts by its subtasks. A box in a code block or in the text of a task does not count. Checking one more is there at the next reading.
6. `R1.AC6` IF the task document of `R1.AC5` cannot be read as one, THEN the system SHALL say that the number of tasks is unknown.
   - Acceptance check: a missing worktree, a missing document, one without tasks, a folder or a link in its place, one without read permission and one larger than 1 MiB each give unknown and never 0, and the rest of the panel is complete. A link that leads out of the worktree is not followed.
7. `R1.AC7` The system SHALL put a check mark next to the state of an item that is delivered, integrated or reported, and next to a code review that left no blocker and no major open and that no closed step has followed.
   - Acceptance check: nothing else has one: not a closed implementation, a closed round step, the counts, or the phase `integrated` of an item that still has a merge requested. With styles and colors removed the words alone tell every state, and a screen reader does not read the mark as another fact.

### R2 Show who acts now

**User Story:** As an operator, I want to see whether I have to do something and what is really running, so that I neither wait for nothing nor interrupt a check.

#### Acceptance Criteria

1. `R2.AC1` WHEN `factory view` shows a round, the system SHALL say in Progress who has to answer a blocking question, with the number of each unanswered one.
   - Acceptance check: with question 40 for the operator and 76 for the assistant, each is under its own name. With 76 alone, Progress says that the operator has nothing to answer, that 76 is for the assistant, and that the title and the lamp count it too. With none, it says that nobody has a blocking question to answer. The title, the lamp, the counts and the section of the questions are the same as without this feature, in each case and with two rounds on one page.
2. `R2.AC2` WHEN an item has an open step, the system SHALL show its holder with the state that Core gives for that holder at the reading.
   - Acceptance check: the holder of an open `design` is shown as working, as free, as blocked and as unknown when Core says so, and the word for the step stays `open` in all four. A holder whose terminal is kept, lost, replaced or unverified has the words of the Agents section and never `working`. With Core not reachable the state is unknown.
3. `R2.AC3` WHEN `factory view` shows a round, the system SHALL say in Progress which agents work at the reading, each with its open steps.
   - Acceptance check: an agent that works without a step is there and is said to have none. A free holder is not there. With nobody working it says so, unless Core does not know the state of some agent: then it gives their number, and does not say that nobody works. With Core not reachable it says that who works is unknown, and does not say nobody.
4. `R2.AC4` WHEN `factory view` shows a round, the system SHALL say in Progress which background commands there are, each with its resource, for how long it has held it and whether its process is still there.
   - Acceptance check: with every agent free and a resource held for 44 minutes, Progress shows the resource and 44 min as a background command, and no agent as working because of it. When the command was started in the worktree of an item, the item is named, and otherwise none is. A process that is gone is said to be gone. A start time that cannot be read is unknown. With no such command Progress says that there is none. The resource of another round is not there, also when the name of its folder begins with the name of this one. Progress says that the command holds the resource, and not that it advances.
5. `R2.AC5` WHILE an item that is left has no working holder or has an unanswered blocking question, the system SHALL show who can move it on, by the rules of Health for the next move.
   - Acceptance check, one name: a blocked `implementation` names the orchestrator, an item whose next step is not given the orchestrator, and one with a merge requested the assistant. For an open step that is not blocked or paused it is the holder, whose state stands next to the name. An item that has not started and has no question names nobody.
   - Acceptance check, a question: with question 40 the operator is named, and with 76 the assistant, for a `queued` item, for one without an open step and for a blocked one. For an open step that is not blocked or paused the holder is named too, working or free, and with a merge requested the assistant for the merge too.
   - Acceptance check, at rest: in a held or closed round nobody is named, and the round is said to be paused or closed. The reason and the text of the question are not repeated.
6. `R2.AC6` IF the lock folder exists and cannot be listed, THEN the system SHALL say in Progress that the background commands are unknown.
   - Acceptance check: with a file in place of the folder, and with a folder without read permission, Progress does not say that there is none. A lock folder that does not exist means that there is none.

### R3 Show times and honest estimates

**User Story:** As an operator, I want to know how long things take and how much longer they may take, so that I can decide when to come back.

#### Acceptance Criteria

1. `R3.AC1` WHILE an activity is open, the system SHALL show its elapsed time and, when it has one, its recorded wait apart from it.
   - Acceptance check: a step given at 10:00, with a hold from 10:20 to 11:04 and read at 11:30, gives 1 h 30 min, of which 44 min of recorded wait. A step that was blocked at 10:10, given again at 10:25, and in a hold from 10:20 to 10:40 has 30 min of wait and not 35. Without a wait none is shown. The words say elapsed, and never work, active or CPU.
2. `R3.AC2` WHILE an activity is open, is not held up and has at least three comparable ones, the system SHALL show an estimate of its remaining time, if it goes on like them, as the middle and the whole range of theirs, with their number.
   - Acceptance check: closed `design` activities with net times of 8, 12, 20, 30 and 50 min and an open one at 10 min net give 15 min left, from 2 to 40, from 4 earlier ones. A hold of an hour during the open one changes none of these numbers. A `round0` on `design` has no part in it, and neither has one on `requirements` in an estimate for `round0` on `design`. With four comparable ones the middle is the mean of the two in the middle, in whole minutes rounded down. An unanswered question of the item changes none either. With a free, lost or unknown holder the estimate is there with the same condition, and the state of the holder stands next to it. Two minutes later, at 12 min net, the one of 12 min no longer counts: 18 min left, from 8 to 38, from 3.
3. `R3.AC3` IF an open activity has no estimate, THEN the system SHALL say why there is none.
   - Acceptance check: a kind of step that was closed twice gives too few earlier ones, with the number 2. An activity that has taken longer than all of 12 earlier ones says that, and gives neither 0 min nor a negative time. With two of 12 still longer it says that only two took this long. Each way of being held up is named as the reason. No case gives a number for the time left.
4. `R3.AC4` WHILE the round is neither held nor closed and at least one item that is left has three comparable items, the system SHALL show for the round, as a clock time, the latest of the lower ends of the ranges of those items.
   - Acceptance check, which time: read at 12:00, `A` has been in its milestone for 10 min, and the earlier ones took 70, 100 and 210. `B` has been in its own for 20 min, against 110, 120, 140 and 170. `C` has only two. The round gives 13:30, from `B` and its 4 comparable items: `A` alone would give 13:00. It gives no upper end, no sum and no number of minutes left.
   - Acceptance check, when the time comes: at 13:31 the item of 110 no longer counts, and the round gives 13:40, from 3. The words say that the time can move later. Read at 23:30, a time after midnight carries its date.
   - Acceptance check, the words: they call it an estimate, say that the last integration is not likely before it, and never say by or until. They say that when the round ends is not known, and that the test, the final verification and the delivery come after the integration.
5. `R3.AC5` WHEN `factory view` shows a round, the system SHALL say in Progress what the time of `R3.AC4` does not know, or why there is no such time.
   - Acceptance check: for the items that are left the reasons are, in this order, an unanswered blocking question with its number and audience, a blocked or paused step, an item that has not started, one that has taken longer than every earlier one, and one with too few earlier ones. Each alone is named with its item. With several, the first is named and the others are counted, and inside a reason the order is that of the log. In the check of `R3.AC4`, `C` is there with too few. With no comparable item at all there is no time. A held and a closed round give no time and say which they are.
   - Acceptance check, nothing left: with every item integrated there is no time, and Progress says that the test, the final verification and the delivery have no estimate.
6. `R3.AC6` WHERE the operator opens the detail of an item in Items, the system SHALL show for each kind of step that the item had the number of its activities, their elapsed time and their recorded wait.
   - Acceptance check: two rounds of `round0` on `design` of 20 and 25 min, the second with 5 min of hold, give 2 times, 45 min, of which 5 min of recorded wait. An open activity is in the sum and is marked as open. The detail also has the last result of the item and, where `R1.AC5` applies, the title of each task with its box. The sum is for one item, whose steps never overlap, and no sum of several items is shown. A detail that is open stays open when the page refreshes.

### R4 Keep the page small, private and honest

**User Story:** As an operator with telemetry off, I want this from what my machine already has, so that looking at a round costs and reveals nothing.

#### Acceptance Criteria

1. `R4.AC1` IF a complete line of the event log is not valid, THEN the system SHALL say in Progress that everything this feature takes from the log is unknown, and give none of it there or in Items.
   - Acceptance check: with the line damaged that asked the operator a question, Progress names `factory log verify`. It gives no count of items, time or estimate, and does not say that nobody has to answer. The rows of Items keep what they show today, and have no state, review, name of who can move the item on, or detail. Which agents work and the background commands are still there. With only a cut last line, Progress is computed from the complete ones. An event time that cannot be read makes the times that need it unknown, and no estimate uses them.
2. `R4.AC2` WHEN the page is refreshed, the system SHALL compute Progress without starting a process, without a network connection and without opening a session archive.
   - Acceptance check: compared with the page before this feature, one reading starts the same processes, makes the same calls to Core and opens in addition only the task documents of `R1.AC5` and the files of a lock that is held. With telemetry on, off and unanswered the page is the same and no request leaves. No file in the round or in a worktree changes.
3. `R4.AC3` The system SHALL put into Progress, and into what it adds to Items, no folder path, command line, process number, terminal address, session or launch identifier, or text of a question, note, reason or closing.
   - Acceptance check: with a unique marker in each of these, none is in Progress or in the facts added to Items, with the details open or closed. A marker in an item id, a holder name, a repository name, a resource name and a task title is there as text, and markup in it is not interpreted. The other sections keep what they show.
4. `R4.AC4` WHEN the panel of one round is shown at 1440 by 900 CSS pixels, the system SHALL show without scrolling the facts of `R1.AC1`, `R1.AC4`, `R2.AC1` to `R2.AC4`, `R2.AC6` and `R3.AC1` to `R3.AC5`.
   - Acceptance check: with twelve items, five open activities of which one has no estimate, nine agents of which four work, one held resource, one attention line and two blocking questions of 1,600 characters each, all of them are inside the window at the top of the page, with the time of the reading. Progress stands before the questions, which may need scrolling, and names their numbers.
5. `R4.AC5` WHILE the window is 375 to 1440 CSS pixels wide, the system SHALL show Progress and what it adds to Items without making the page scroll sideways.
   - Acceptance check: at 375, 704, 705, 1024, 1025, 1120, 1121 and 1440 pixels, with names of 32 and 64 characters, an unbroken repository name and task title of 200 characters outside ASCII, a question of nearly 65,536 bytes, no item, and two rounds on one page, nothing covers other text, and each word of a state, time and number can be read in full. The detail of an item opens and closes with the keyboard.

## Non-Functional Requirements

- `NFR1` **Same age for everything.** All facts of Progress come from one reading of the round, whose time the page shows, and refresh with the page as it does today. When the page cannot be read again, the present warning covers Progress too. Bridges: `R1.AC1`, `R2.AC2`, `R3.AC1`.
- `NFR2` **Bounded.** A reading opens at most one task document for each repository of each item that `R1.AC5` names, and at most 1 MiB of each. The detail of an item has one line for each kind of step, not one for each activity. Bridges: `R1.AC5`, `R1.AC6`, `R3.AC6`, `R4.AC2`.
- `NFR3` **Explainable.** Every estimate stands with the number of cases it comes from and the word estimate. That of an activity has its whole range, and that of the round is only a clock time before which the last integration is not likely. There is no percentage of completion, no score and no countdown between two readings. Bridges: `R3.AC2`, `R3.AC4`, `R3.AC5`.
- `NFR4` **Not by color alone.** Each state is a word. A mark or a color only repeats it. Bridges: `R1.AC7`, `R2.AC2`, `R4.AC5`.

## Constraints And Dependencies

- `C1` Only the Go standard library, on Linux and macOS. No new command, option, event, event field, stored file, service or setting, and no change to what telemetry sends.
- `C2` It needs `factory-health`, whose rules for the next move, the last result and the open findings it uses and does not write again. `active-supervision` moves the test for a closed round to a shared function and changes nothing on the page: the one that is merged second uses that function.
- `C3` The page stays local and read-only, with its present script, headers and limits. It gets no control that acts on the round.
- `C4` Existing tests, proofs and historical specifications stay as they are. If one stands in the way, the work stops and the operator is asked.
- `C5` `README.md` and `references/running.md` say what Progress shows, that an estimate is no promise, and that telemetry is not needed for it. They also say that an item whose next step is not given may be held back for another one, and that the page cannot tell. The line for `CHANGELOG.md` is handed to the release.

## Out Of Scope

- Cost and tokens. The only local sources are the session archives that `factory costs` and `factory rework` read, and the telemetry of the round. The page does not show them, and names no substitute.
- Any use of a telemetry backend, and any change to telemetry. Deep analysis of the same history stays there and in the reports.
- A check that runs without an exclusive resource. Nothing records it, so the page cannot show it. How far a background command has got is not recorded either.
- Whether the evidence of a checked task still holds. `walden status` and `walden verify` say so.
- A finish time of the round, for the reason in the introduction, and any estimate for what comes after the last integration. A round has its test, its final verification and its delivery once or twice, which is no basis.
- That an item waits for another one, for example for its place in the integration. The log records no order between items, so the page says that the next step is not given and names the orchestrator, as Health does.
- Estimates from other rounds, by agent or by model, and any judgement of an agent's speed.
- The time of each closed activity at first sight, or one by one. The detail of an item has them as one sum for each kind of step.
- Any change to what the title, the lamp and the present counts say.
- Answering, assigning or approving from the page, and any alert for a long activity or a missed estimate.
- Progress in the text of `status` or in its JSON.
