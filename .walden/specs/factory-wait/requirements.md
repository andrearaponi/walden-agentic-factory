---
walden_schema_version: v1alpha1
status: in-review
approved_at: 
last_modified: 2026-12-07T19:48:03Z
approved_fingerprint: 
---

# Requirements Document

<!-- assumed: the phases of this specification are approved by the operator's assistant, after a reviewer's reading (decisions 1 and 3 of round wf-r5, 2026-12-07). -->

## Introduction

Today the orchestrator learns what happened in a round from `bin/wait.py`. That script returns when any agent of the factory changes status, when a board gets a new line with `DONE`, `BLOCKED` or `PAUSED`, or at its time limit. It knows a line by the hash of its text, so a closing line written again word for word wakes nobody. In round `wf-r3` it returned 353 times for 145 closing lines: 102 returns at the limit with nothing new, and 251 early returns, most of them for a change of status that needed nothing from the orchestrator. Two workers once ran it and disturbed the orchestrator's state, because it keeps one state for the whole factory.

The feature `event-log` puts the state of a round in a log of typed events, and `factory-commands` gives the agents the commands that write it. This feature gives them the commands that read it for one caller: `factory wait` blocks until something concerns the caller, prints it and ends; `factory inbox` prints what is new for the caller and ends at once. Each actor has its own cursor, the `seq` of the last event it was shown. A wait of the orchestrator also watches the agents through Herdr, and reports an agent that is blocked, gone, or free for some minutes while it holds an open step. A wait of the assistant reports a holder that stopped, an orchestrator that is free with no wait running, and a question that waits too long. An agent whose wait runs is not prompted by the commands: its wait returns instead.

In this document:

- *the factory folder*, *the log*, *an event* and its fields (`seq`, `at`, `actor`, `type`, `item`, `ref`, `data`, `text`), *the state*, *a round step*, *a review step*, *the scope* of an event and *the open step* of a scope, with its holder and whether it is working, blocked or paused, have the meanings that the requirements of `event-log` give them;
- *the caller*, *the actor* of a call, *an agent of the factory*, *its role*, *a foreign pane*, *a refusal* (exit 1) and *a wrong call* (exit 2) have the meanings that the requirements of `factory-commands` give them; in short, the actor is the agent whose row of `state/panes.tsv` names the pane of the caller, or `assistant`;
- *the orchestrator* is an agent of the factory whose role is `orchestrator`;
- *a wait* is one run of `factory wait`; *a running wait of an actor* is a wait whose actor is that actor and whose process has started and not ended;
- *the cursor of an actor* is the number written in the file `state/cursors/<actor>` of the factory folder, or 0 when that file does not exist;
- *the events for an actor* are the events of the log whose `actor` is not that actor and that the table of R2 lists for it;
- *new* events for an actor are the events for it whose `seq` is greater than its cursor;
- *a watched agent* of a wait is an agent named in the first column of a row of `state/panes.tsv`, other than the actor of the wait;
- an agent is *free* when Herdr reports its status as `idle` or `done`, *working* when it reports `working`, *blocked* when it reports `blocked`, and *gone* when Herdr answers that it finds no agent of that name, or finds it in another pane than the pane of its row of `state/panes.tsv`;
- *a stalled holder* is a watched agent that is free while it holds an open step that is working (neither blocked nor paused), measured from the moment a wait of the same actor first saw it free with that step open, since it last worked and since that step was assigned;
- *a report* is a line of the output of a wait about an agent or a question, as R4 and R5 define it;
- *the clock* is the clock that the command is given: the machine's clock in the binary, a clock that the test controls in the tests.

<!-- assumed: the actor of a wait is the actor of the caller, as factory-commands R1 resolves it. The design's `factory wait --for assistant` is the call of a caller without a pane, whose actor is `assistant`; there is no `--for` option, so that no caller moves the cursor of another actor (lesson 15 of references/lessons.md: two workers ran bin/wait.py and disturbed the orchestrator's state). -->
<!-- assumed: only the waits of the orchestrator and of the assistant watch the agents through Herdr (design §8, "What ends a wait", and "What needs a process that lasts"); a wait of any other actor returns for its events and its limit only. -->
<!-- assumed: the limits that decide a report have defaults that this specification sets and a wait can change: a stalled holder after 5 minutes for the orchestrator and 15 for the assistant, a blocking question after 30 minutes, the limit of a wait 3600 seconds. The orchestrator acts first on a stalled holder; the assistant's longer limit catches what the orchestrator did not. The numbers are not measured: the round measures them. -->
<!-- assumed: the cursor of an actor that never waited is 0, so its first wait or inbox prints every event for it since the start of the log. -->
<!-- assumed: a wait and an inbox print, for each event, one line of its fields and the first line of its text, not the whole text: the review rounds were 41 % of the text of round wf-r3, and the agent reads a text in full with `factory show`. -->

## Requirements

### R1 The cursor of an actor

**User Story:** As an agent, I want the binary to remember which events it has shown me, so that I see every event that concerns me once, also after my session restarts, and never twice.

#### Acceptance Criteria

1. `R1.AC1` WHEN a wait or an inbox of an actor prints its output and ends, the system SHALL write in `state/cursors/<actor>` the `seq` of the last event of the log that it read, as decimal digits followed by a newline.
   - Acceptance check: on a log of 9 events, of which events 4 and 7 are for `wf-orchestrator`, `factory inbox` from the pane of `wf-orchestrator` prints events 4 and 7 and leaves `state/cursors/wf-orchestrator` holding `9` and a newline.
2. `R1.AC2` WHEN a wait or an inbox of an actor starts and `state/cursors/` does not exist, the system SHALL create it.
   - Acceptance check: in a factory folder with `state/` and no `state/cursors/`, a first `factory inbox` exits 0 and the folder and the cursor file exist after it.
3. `R1.AC3` The system SHALL print, in a wait or an inbox of an actor, only events whose `seq` is greater than the cursor of that actor as it stands at the moment of printing.
   - Acceptance check: two inboxes of the same actor in a row print the new events the first time and none the second time; after one more event for the actor is appended, a third inbox prints only that event.
4. `R1.AC4` IF a wait ends without printing its output, because it was stopped by a signal or refused, THEN the system SHALL leave the cursor of its actor unchanged.
   - Acceptance check: a wait stopped by `SIGTERM` before any event for its actor is appended, then an event for it, then an inbox: the inbox prints that event, and the cursor file has the same bytes after the stopped wait as before it.
5. `R1.AC5` WHILE a wait of an actor runs, WHEN an inbox of the same actor prints new events, the system SHALL not print those events again in that wait.
   - Acceptance check: with a wait of `wf-orchestrator` running, the test appends an event for it and runs `factory inbox` of the same actor before it advances the wait's clock; the inbox prints the event; once the clock is advanced, the wait does not end for that event, and ends at its limit with `nothing new after <limit> s`.
6. `R1.AC6` IF the cursor file of the actor does not hold a non-negative integer followed by a newline, or holds a number greater than the `seq` of the last event of the log, THEN the system SHALL refuse the wait or the inbox with a message that names the file and the last `seq` of the log.
   - Acceptance check: a cursor file holding `abc`, and one holding `40` on a log whose last `seq` is 12, each make `factory inbox` exit 1 with a message naming `state/cursors/<actor>` and `12`, and the file is unchanged.
7. `R1.AC7` The system SHALL never lower the cursor of an actor.
   - Acceptance check: a wait of `wf-orchestrator` reads the log up to `seq` 10; events 11 and 12 are appended, 12 for it; `factory inbox` prints 12 and moves the cursor to 12; the wait then ends at its limit, and the cursor still holds `12`.

### R2 The events for an actor

**User Story:** As the orchestrator, I want a wait to end only for an event that I must act on, so that I am not called once more for each change that needs nothing from me.

| Actor | Events for it, when their `actor` is not this actor |
| --- | --- |
| any actor | an `item.assigned` whose `to` is this actor; a `question.answered` whose question was asked by this actor |
| the orchestrator, besides | `step.done`, `step.blocked`, `step.paused` and `review.round` of any scope; `question.answered` of any question; `decision`; `approval`; `merge.done`; `round.hold`, `round.resume` and `round.closed` |
| `assistant`, besides | `question.asked`; `merge.requested` |

#### Acceptance Criteria

1. `R2.AC1` The system SHALL take as the events for an actor exactly the events that the table of R2 lists for that actor.
   - Acceptance check: on a fixture log with one event of every type of `event-log`, written by several actors, `factory inbox` from the orchestrator, from a spec agent, from a reviewer and without a pane prints, for each, the `seq` values that the test lists by hand from the table, and no other.
2. `R2.AC2` The system SHALL not count as an event for an actor an event whose `actor` is that actor.
   - Acceptance check: an `item.assigned` of step `preparation` to `wf-orchestrator` written by `wf-orchestrator`, and a `question.answered` written by the assistant, are not printed by the inbox of their writer.

### R3 Waiting for events

**User Story:** As the orchestrator running on Claude Code, I want a command that blocks until something concerns me and then ends, so that I can run it in the background, end my turn, and be called again only when there is work for me.

#### Acceptance Criteria

1. `R3.AC1` WHEN `factory wait` starts and the log has new events for its actor, the system SHALL print them and end with exit status 0, without asking Herdr about the watched agents.
   - Acceptance check: with two new events for the orchestrator in the log, `factory wait` prints both and exits 0 before the test advances its clock, and the fake Herdr records no call.
2. `R3.AC2` WHEN an event for the actor of a running wait is appended, the system SHALL print the new events for that actor and end the wait with exit status 0 within 200 milliseconds of its clock after the append.
   - Acceptance check: with a wait of the orchestrator running, the test appends a `step.done` of item `A` written by `wf-spec`, advances the clock by 200 milliseconds, and the wait has ended with exit 0 and printed that event.
3. `R3.AC3` WHILE a wait runs, WHEN an event that is not for its actor is appended, the system SHALL keep waiting.
   - Acceptance check: with a wait of the orchestrator running, a `note` and a `signal` are appended and the clock is advanced by 10 minutes; the wait has not ended; it ends at its limit and prints neither event.
4. `R3.AC4` WHEN the limit of a wait passes on its clock with no new event for its actor and no report, the system SHALL print that nothing is new and the limit, and end with exit status 0.
   - Acceptance check: `factory wait --limit 60` with nothing new prints `nothing new after 60 s` once the test advances its clock by 60 seconds, exits 0, and not before.
5. `R3.AC5` The system SHALL take as the limit of a wait the value of `--limit <seconds>`, a whole number from 1 up, and 3600 seconds without the option.
   - Acceptance check: with no option the wait ends at 3600 seconds of the test's clock, not at 3599; `--limit 0`, `--limit -5` and `--limit 1m` are wrong calls that exit 2.
6. `R3.AC6` WHEN a wait reads the log, the system SHALL read it as `event-log` reads it, skipping a cut last line.
   - Acceptance check: a log whose last bytes are the first 30 bytes of an event for the orchestrator does not end its wait; once the writer completes that line, the wait prints the event.
7. `R3.AC7` The system SHALL run a wait without reading its standard input and without a terminal, and write its whole output on standard output before it ends.
   - Acceptance check: a wait started with standard input closed and standard output to a file, as a command in the background is run, writes the same output into the file as a wait run with a terminal.

### R4 What the orchestrator's wait watches

**User Story:** As the orchestrator, I want my wait to tell me about an agent that is blocked, gone or stopped without closing its step, so that I notice it without being called for every turn that an agent ends.

#### Acceptance Criteria

1. `R4.AC1` WHEN a wait of the orchestrator finds a watched agent blocked, the system SHALL print the report `agent <name>: blocked` and end the wait.
   - Acceptance check: with the fake Herdr reporting `wf-spec` as `working`, the wait runs; when the fake changes `wf-spec` to `blocked`, the wait ends with exit 0 and prints `agent wf-spec: blocked`.
2. `R4.AC2` WHEN a wait of the orchestrator finds a watched agent gone, the system SHALL print the report `agent <name>: gone` and end the wait.
   - Acceptance check: when the fake Herdr answers for `wf-reviewer` that it finds no such agent, and when it reports `wf-reviewer` in another pane than the one of its row, each wait ends and prints `agent wf-reviewer: gone`.
3. `R4.AC3` WHEN a watched agent has been a stalled holder for the stall limit, the system SHALL print the report `agent <name>: free for <minutes> min, holds <scope> <step> since <HH:MM>` and end the wait, where `<HH:MM>` is the local time of the assignment.
   - Acceptance check: with `wf-spec` holding step `design` of item `A`, assigned at 20:41, and the fake Herdr reporting it `idle`, the wait does not end before 5 minutes of the test's clock and ends at 5 minutes with `agent wf-spec: free for 5 min, holds A design since 20:41`.
4. `R4.AC4` WHILE a watched agent is free, IF it does not hold an open step, or its open step is blocked or paused, THEN the system SHALL make no report about it.
   - Acceptance check: with `wf-implementer` free and holding no step, and `wf-spec` free and holding a step after its `step.blocked`, a wait with `--limit 3600` ends at its limit with no report.
5. `R4.AC5` WHEN a stalled holder works again, or its step is closed or assigned anew, before the stall limit, the system SHALL make no report about it and start the measure again the next time it is free with an open step.
   - Acceptance check: `wf-spec` free for 4 minutes, then `working` for 1 minute, then `idle` again: the wait reports it 5 minutes after it became idle the second time, not before.
6. `R4.AC6` The system SHALL make each report once: a blocked agent once until Herdr reports it in another status, a gone agent once until Herdr finds it again, a stalled holder once for each assignment of its step and each time it becomes free.
   - Acceptance check: after a wait that reported `agent wf-spec: blocked`, a second wait with `wf-spec` still blocked does not report it and ends at its limit; after the fake reports it `working` and then `blocked` again, a third wait reports it again.
7. `R4.AC7` The system SHALL take as the stall limit of a wait of the orchestrator `--stall <minutes>`, a whole number from 1 up, and 5 minutes without the option.
   - Acceptance check: with `--stall 2` the report of `R4.AC3` comes at 2 minutes of the test's clock; `--stall 0` is a wrong call that exits 2, and so is `--stall 3` given to a wait of a spec agent.
8. `R4.AC8` WHILE a wait of the orchestrator runs with no change of status of any watched agent and no stall limit reached, the system SHALL make one call to Herdr for each watched agent and no other call about the agents.
   - Acceptance check: with three watched agents reported `working` for the whole of a wait of 3600 seconds on the test's clock, the fake Herdr records exactly three calls, one `herdr agent wait` per agent, and no `herdr agent list`.
9. `R4.AC9` WHEN a wait of an actor starts while a watched agent is free with the same open step that an earlier wait of that actor saw it free with, the system SHALL go on with the measure of the earlier wait.
   - Acceptance check: a first wait sees `wf-spec` idle with step `design` of `A` open from 20:50 and ends at 20:53 for an event; a second wait, started at 20:53 with `wf-spec` still idle, reports `agent wf-spec: free for 5 min, holds A design since 20:41` at 20:55.

### R5 What the assistant's wait watches

**User Story:** As the assistant, I want my wait to tell me about a round that has stopped moving, so that a holder that stopped, an orchestrator with nothing to wake it, or a question that nobody answered does not wait for hours.

#### Acceptance Criteria

1. `R5.AC1` WHEN a watched agent has been a stalled holder for the stall limit of a wait of the assistant, the system SHALL print the report of `R4.AC3` and end the wait.
   - Acceptance check: with the same fixture as `R4.AC3` and a caller without a pane, the wait does not end before 15 minutes of the test's clock and ends at 15 minutes with `agent wf-spec: free for 15 min, holds A design since 20:41`.
2. `R5.AC2` WHEN the orchestrator has been free with no running wait of its own for the stall limit of a wait of the assistant, measured from the moment a wait of the assistant first saw it so, the system SHALL print the report `agent <name>: free for <minutes> min with no wait running` and end the wait.
   - Acceptance check: with `wf-orchestrator` reported `idle` and no wait of it running, a wait of the assistant ends at 15 minutes with `agent wf-orchestrator: free for 15 min with no wait running`; with a wait of `wf-orchestrator` running, the same wait ends at its limit with no such report.
3. `R5.AC3` WHEN a question that blocks has been open for the question limit, the system SHALL print the report `question <n>: open for <minutes> min, for <audience>` and end the wait of the assistant.
   - Acceptance check: a blocking question for the operator asked at 20:00 of the test's clock, still open, gives the report `question 4: open for 30 min, for operator` at 20:30; a question that does not block gives none.
4. `R5.AC4` The system SHALL make each report of a wait of the assistant once, as `R4.AC6` says, and a question once.
   - Acceptance check: after a wait that reported question 4, a second wait with question 4 still open does not report it and ends at its limit.
5. `R5.AC5` The system SHALL take as the stall limit of a wait of the assistant `--stall <minutes>` and 15 minutes without the option, and as its question limit `--question-age <minutes>`, a whole number from 1 up, and 30 minutes without the option.
   - Acceptance check: with `--stall 3 --question-age 10` the reports of `R5.AC1` and `R5.AC3` come at 3 and 10 minutes of the test's clock; `--question-age 0` is a wrong call that exits 2; `--question-age 10` given to a wait of the orchestrator or of another agent is a wrong call that exits 2.
6. `R5.AC6` The system SHALL make no report of a blocked or gone agent in a wait of the assistant.
   - Acceptance check: with the fake Herdr reporting `wf-spec` as `blocked`, a wait of the assistant ends at its limit with no report about `wf-spec`.

### R6 The end of a wait

**User Story:** As an agent that runs its wait in the background or inside its turn, I want a wait that is stopped to leave nothing behind, so that the next wait starts clean and loses no event.

#### Acceptance Criteria

1. `R6.AC1` WHEN a wait receives `SIGTERM` or `SIGINT`, the system SHALL end every Herdr process it started and exit with status 143 for `SIGTERM` and 130 for `SIGINT`.
   - Acceptance check: a wait of the orchestrator with three watched agents, in a test that runs it as a process with a fake `herdr` on `PATH`, sent `SIGTERM`: it exits 143, and none of the processes of the fake that it started is running after it exits.
2. `R6.AC2` WHEN a wait of the orchestrator or of the assistant ends for an event or a report, the system SHALL also print the reports that are due at that moment.
   - Acceptance check: a wait of the orchestrator that ends for a `step.done` while `wf-reviewer` has just become blocked prints the event and `agent wf-reviewer: blocked`, and a second wait does not report `wf-reviewer` again; a wait of the assistant that ends for a `question.asked` while question 4 has been open for 31 minutes prints the new question and the report about question 4.
3. `R6.AC3` WHEN a wait of the orchestrator or of the assistant ends, the system SHALL print one line that gives each watched agent with the status that Herdr last reported for it.
   - Acceptance check: a wait with `wf-spec` working and `wf-reviewer` idle ends at its limit and prints a line that contains `wf-spec=working` and `wf-reviewer=idle`.

### R7 One wait per actor, and no prompt to a waiting agent

**User Story:** As the orchestrator, I want an event addressed to me to reach me once, through my running wait or through a prompt, so that I neither get it twice nor start a second wait on top of the first.

#### Acceptance Criteria

1. `R7.AC1` IF a wait starts while a wait of the same actor runs, THEN the system SHALL refuse it with a message that names the process id of the running wait.
   - Acceptance check: with a wait of `wf-orchestrator` running, a second `factory wait` from the same pane exits 1, its message contains the process id of the first, and the first goes on and returns for the next event for it.
2. `R7.AC2` WHEN a wait of an actor ended, by any means, including `SIGKILL`, the system SHALL no longer count it as a running wait of that actor.
   - Acceptance check: after a wait of `wf-orchestrator` is killed with `SIGKILL`, a new wait from the same pane starts and is not refused.
3. `R7.AC3` WHILE a wait of an agent runs, WHEN a command of `factory-commands` appends an event for which it would prompt that agent, the system SHALL send no prompt to that agent.
   - Acceptance check: with question 3 asked by `wf-orchestrator` and a wait of `wf-orchestrator` running, `factory answer 3 --text "yes"` by the assistant appends the `question.answered`; the fake Herdr records no prompt to `wf-orchestrator`, and the wait ends and prints the answer.
4. `R7.AC4` WHEN a command of `factory-commands` appends an event for which it would prompt an agent that has no running wait, the system SHALL send that prompt as `factory-commands` says.
   - Acceptance check: after a wait of `wf-orchestrator` ended at its limit, and after one was killed with `SIGKILL`, `factory answer` of a question that `wf-orchestrator` asked prompts `wf-orchestrator` once in each case.

### R8 `factory inbox`

**User Story:** As an agent that cannot run a wait in the background, I want to ask at any time what is new for me, so that I learn of an event without blocking.

#### Acceptance Criteria

1. `R8.AC1` WHEN an actor runs `factory inbox`, the system SHALL print the new events for that actor, in the order of `seq`, and exit 0 without waiting.
   - Acceptance check: on a log with three new events for `wf-spec`, `factory inbox` from its pane prints the three in order and exits 0 before the test advances its clock.
2. `R8.AC2` WHEN an actor runs `factory inbox` and the log has no new event for it, the system SHALL print `nothing new` and exit 0.
   - Acceptance check: a second `factory inbox` right after a first prints `nothing new` and exits 0.
3. `R8.AC3` The system SHALL make no call to Herdr about the watched agents and print no report in `factory inbox`.
   - Acceptance check: with a watched agent blocked and a question open for an hour, `factory inbox` of the orchestrator and of the assistant prints only events, and the fake Herdr records no call.

### R9 What a wait and an inbox print

**User Story:** As the orchestrator, I want each event printed as one line that says what happened and where, so that I can act on it without reading the boards and without paying for the whole text of a review.

For each event the line holds, after the common part of `R9.AC1`:

| Type | The rest of the line | The line under it |
| --- | --- | --- |
| `item.assigned` | the step, `to <agent>`, and `on <subject>` when there is one | the first line of `text` |
| `step.done` | the step, and each commit as `<repo>=<7-digit sha>` | the first line of `text` |
| `step.blocked` | the step | the reason |
| `step.paused` | the step | the first line of `text` |
| `review.round` | the closing line that `factory review submit` prints for that round | the first line of `text` |
| `question.asked` | `question <n>`, `for <audience>`, and `blocking` when it blocks | the question |
| `question.answered` | `question <n>` and `by <who decided>` | the answer |
| `decision` | `by <who decided>` | the decision |
| `approval` | the feature and the phase | the first line of `text` |
| `merge.requested` | the repository and the commit as a 7-digit sha | the first line of `text` |
| `merge.done` | the repository, and `as predicted` or `not as predicted` | the first line of `text` |
| `round.hold`, `round.resume`, `round.closed` | nothing | the first line of `text` |

#### Acceptance Criteria

1. `R9.AC1` WHEN a wait or an inbox prints an event, the system SHALL print one line that starts with `#<seq> <HH:MM> <actor> <type> <scope>`, where `<HH:MM>` is the local time of `at` and `<scope>` is the item, or the round step of the event when it has no item, or `-`, followed by what the table of R9 gives for its type.
   - Acceptance check: with the test's time zone set to UTC+01:00, a `step.done` of item `A`, step `design`, at `2026-12-07T19:41:05.000Z` by `wf-spec` with commit `walden-factory=66fed9d…`, is printed as a line that starts with `#14 20:41 wf-spec step.done A design walden-factory=66fed9d`; a `step.done` of the round step `test` prints `test` as its scope.
2. `R9.AC2` WHEN the column "The line under it" of the table of R9 gives a non-empty text for a printed event, the system SHALL print under the line of the event the first non-empty line of that text, indented by four spaces and cut to 200 characters.
   - Acceptance check: a `step.done` whose text has an empty first line, then a line of 300 characters, then more lines, prints under its line four spaces and the first 200 characters of the line of 300; an event with an empty text prints no line under it.
3. `R9.AC3` WHEN a wait or an inbox prints an event whose scope is an item or a round step, the system SHALL end the events with one line that names, for each such scope in the order of its first event, `factory show <item>` or `factory show --step <round step>`.
   - Acceptance check: an inbox that prints events of items `B`, `A` and `B`, of the round step `test` and a `decision` with no item ends its events with a line that names `factory show B`, `factory show A` and `factory show --step test`, in that order, and no other.
4. `R9.AC4` The system SHALL print in a wait the events first, then the reports, then the line of `R6.AC3`.
   - Acceptance check: a wait of the orchestrator that ends with one event and one report prints, in this order, the event's line, the report and the line of the statuses.

### R10 Errors

**User Story:** As an agent, I want a wait that cannot work to say so and what to run, instead of blocking forever or returning with nothing.

#### Acceptance Criteria

1. `R10.AC1` IF the log has a line that is not a valid event when a wait or an inbox reads it, THEN the system SHALL refuse the call with the message that `event-log` gives for that line, which names `factory log verify`, and leave the cursor unchanged.
   - Acceptance check: a log whose line 3 is `{"seq": 3}` makes `factory inbox` exit 1 with a message naming line 3 and `factory log verify`; a running wait whose log gets such a line ends with exit 1 and the same message; the cursor file is unchanged in both cases.
2. `R10.AC2` IF the caller of a wait or an inbox is in a foreign pane, THEN the system SHALL refuse the call with a message that names the agent that Herdr reports and `state/panes.tsv`.
   - Acceptance check: with the fake Herdr reporting `wf4-reviewer` in a pane that `state/panes.tsv` does not name, `factory wait` and `factory inbox` from that pane each exit 1, name `wf4-reviewer` and `state/panes.tsv`, and write no cursor.
3. `R10.AC3` IF the folder `state/` of the factory folder does not exist, THEN the system SHALL refuse a wait or an inbox with a message that names `state/`.
   - Acceptance check: in a factory folder without `state/`, `factory inbox` exits 1, names `state/`, and creates no file.
4. `R10.AC4` IF Herdr is not installed, or a call to Herdr about a watched agent fails for another reason than a time limit or an agent it does not find, THEN the system SHALL print a warning that names Herdr and the agent, ask Herdr nothing more about that agent in this wait, and go on waiting for events, the other agents, the questions and the limit.
   - Acceptance check: with no `herdr` on `PATH`, a wait of the orchestrator prints a warning that names Herdr, still ends within 200 milliseconds of its clock after an event for it is appended, and ends at its limit when none is; with a fake that fails for `wf-spec` only, the wait still reports `wf-reviewer` blocked.
5. `R10.AC5` WHEN a wait or an inbox is called with `--help`, an unknown option or an extra argument, the system SHALL answer as `event-log` R10 says, with exit 0 for `--help` and 2 for the others, and write no cursor.
   - Acceptance check: `factory wait --help` and `factory inbox --help` exit 0 and print a line starting with `usage: factory`; `factory wait --limitt 5` and `factory inbox extra` exit 2; no cursor file is written in any of these calls.

## Non-Functional Requirements

- `NFR1` **A return only for what concerns the caller.** A wait of the orchestrator ends for an event for it, a report, or its limit, and for nothing else: not for an agent that ends a turn while it holds no open step, and not for an event of another actor's concern (bridged by `R2.AC1`, `R3.AC3`, `R4.AC4`, `R4.AC5`).
- `NFR2` **No polling of the agents.** A wait asks Herdr about an agent once, then again only when that agent's status changes or a stall limit is reached; the log is checked on the clock of the wait, at least every 200 milliseconds (bridged by `R4.AC8`, `R3.AC2`).
- `NFR3` **Each event shown once.** An event for an actor is shown by a wait or an inbox of that actor at least once, also after a wait is stopped or the session restarts, and no wait or inbox that ends normally shows an event that an earlier one of the same actor showed (bridged by `R1.AC1`, `R1.AC3`, `R1.AC4`, `R1.AC5`, `R7.AC1`, `R7.AC3`).
- `NFR4` **A reader, not a writer.** A wait and an inbox append nothing to the log, change no view, and write no file outside `state/cursors/` (bridged by `R1.AC1`, `R10.AC2`, `R10.AC3`, `R10.AC5`; checked in each proof that compares the log before and after).
- `NFR5` **Tests that do not wait.** Every criterion that depends on time is proven with a clock that the test controls and a fake Herdr; no test sleeps for whole seconds (bridged by `R3.AC2`, `R3.AC4`, `R4.AC3`, `R5.AC3`).

## Constraints And Dependencies

- `C1` **On `event-log`.** The log file, the reading that skips a cut line, the state function, the open step of a scope with its holder and whether it is working, blocked or paused, the questions with their audience and whether they block, the types of event and their fields, and the rule for `--help`, usage and exit codes come from `event-log` and are not defined again here. The design of this feature follows the approved design of `event-log`, merged into this worktree first.
- `C2` **On `factory-commands`.** The actor of a call and the foreign pane (`factory-commands` R1), the closing line of a review round (`factory-commands` R6.AC5) and the prompts of `factory-commands` R10.AC1 to R10.AC3 come from that feature. `R7.AC3` adds a condition to those prompts: this feature changes the code that sends them, and is merged after `factory-commands`.
- `C3` **Herdr 0.9.3.** The agents are watched with `herdr agent wait <target> --until <status> --timeout <ms>`, whose statuses are `idle`, `working`, `blocked`, `done` and `unknown`. Checked on 2026-12-07: it answers at once, with the agent in JSON (`result.agent.agent_status`) and exit 0, when the agent is already in a requested status; it fails with exit 1 and `error.code` `timeout` at the limit, and `agent_not_found` for a name it does not know. Herdr is reached through the binary's one Herdr package, with a fake for the tests. Its socket with subscriptions is private, and is not used.
- `C4` **Contracts that stay.** `state/panes.tsv` (name, pane, tab, separated by TABs) and `team.tsv` are read as they are. `bin/wait.py` and `state/wait-state.json` stay in release 0.4.0 as the fallback, unchanged; `factory wait` neither reads nor writes them.
- `C5` **Go rules of the repository.** The standard library only; `gofmt -l` prints nothing, and `go vet ./...` and `go test ./...` pass; the binary is never committed. The binary runs on Linux and macOS.

## Out Of Scope

- The log, its types, the state function and `factory log verify` (`event-log`); the commands that write events and the prompts they send, apart from the condition of `R7.AC3` (`factory-commands`); the views (`board-views`).
- `factory serve`, a process that lasts and acts by itself, and the telemetry reading the log: a later stage of the design.
- Routing of the next step by the binary.
- Prompting or notifying anyone from a wait: a wait prints, and the agent that ran it acts.
- Watching the agents from the wait of an actor other than the orchestrator and the assistant.
- The text of the roles and of the plan that tells agents to use `factory wait` and `factory inbox` (item F), and the removal of `bin/wait.py` (round `wf-r6`).
- Proving that pi calls an agent again when a command in the background ends: the command needs nothing from the CLI that runs it (`R3.AC7`).
- A measured time on the machine's clock for a wait to return after an event. The bound of `R3.AC2` is on the clock of the wait.
