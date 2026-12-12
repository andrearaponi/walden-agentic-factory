---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-12T10:50:48Z
last_modified: 2026-12-12T10:50:48Z
approved_fingerprint: sha256:4310bfa5eb2cfec289a08910257cfb69e44c30d373de7278a5d909c56356534c
---

# Requirements Document

<!-- assumed: the phases of this specification are approved by the operator's assistant, after a reviewer's reading (decisions 1 and 3 of round wf-r5, 2026-12-07). -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-12, for revision final-verify-step -->

## Introduction

Today the orchestrator learns what happened in a round from `bin/wait.py`. That script returns when any agent of the factory changes status, when a board gets a new line with `DONE`, `BLOCKED` or `PAUSED`, or at its time limit. It knows a line by the hash of its text, so a closing line written again word for word wakes nobody. In round `wf-r3` it returned 353 times for 145 closing lines: 102 returns at the limit with nothing new, and 251 early returns, most of them for a change of status that needed nothing from the orchestrator. Two workers once ran it and disturbed the orchestrator's state, because it keeps one state for the whole factory.

The feature `event-log` puts the state of a round in a log of typed events, and `factory-commands` gives the agents the commands that write it. This feature gives them the commands that read it for one caller: `factory wait` blocks until something concerns the caller, prints it and ends; `factory inbox` prints what is new for the caller and ends at once. Each actor has its own cursor, the `seq` of the last event it was shown. A wait of the orchestrator also watches the agents through Herdr, and reports an agent that is blocked, gone, or free for some minutes while it holds an open step. A wait of the assistant reports a holder that stopped, an orchestrator that is free with no wait running, and a question that waits too long. An agent whose wait runs is not prompted by the commands: its wait returns instead. An event that reached an agent by a prompt is not shown again by its next wait.

**Revision `final-verify-step` (2026-12-12).** Aligns with `event-log` revision `final-verify-step`: closing the round step `verify` (`step.done` with no item and `step` `"verify"`) is now an event for `assistant` in `R2`, in addition to the orchestrator, so the close of the final verify wakes the assistant's `factory wait` (`R2.AC1`, `R3.AC2`) and appears in `factory inbox` with scope `verify` and `factory show --step verify` (`R9.AC1`, `R9.AC3`). `step.done` of `integration` and `test`, and `step.blocked` or `step.paused` of `verify`, remain events for the orchestrator only.

In this document:

- *the factory folder*, *the log*, *an event* and its fields (`seq`, `at`, `actor`, `type`, `item`, `ref`, `data`, `text`), *the state*, *a round step*, *a review step*, *the scope* of an event and *the open step* of a scope, with its holder and whether it is working, blocked or paused, and whether the round is held, have the meanings that the requirements of `event-log` give them;
- *the caller*, *the actor* of a call, *an agent of the factory*, *its role*, *a foreign pane*, *a refusal* (exit 1) and *a wrong call* (exit 2) have the meanings that the requirements of `factory-commands` give them; in short, the actor is the agent whose row of `state/panes.tsv` names the pane of the caller, or `assistant`;
- *a prompt for an event* is a prompt that a command of `factory-commands` sends for the event it appended (`factory-commands` R10.AC1 to R10.AC3), and *a delivered prompt* is one that Herdr accepted;
- *the orchestrator* is an agent of the factory whose role is `orchestrator`;
- *a wait* is one run of `factory wait`; *a running wait of an actor* is a wait whose actor is that actor and whose process has started and not ended;
- *the cursor of an actor* is the number written in the file `state/cursors/<actor>` of the factory folder, or 0 when that file does not exist;
- *the events for an actor* are the events of the log whose `actor` is not that actor and that the table of R2 lists for it;
- *new* events for an actor are the events for it whose `seq` is greater than its cursor and for which no prompt to that actor was delivered;
- *a watched agent* of a wait is an agent named in the first column of a row of `state/panes.tsv`, other than the actor of the wait;
- an agent is *free* when Herdr reports its status as `idle` or `done`, *working* when it reports `working`, *blocked* when it reports `blocked`, *unknown* when it reports `unknown`, and *gone* when Herdr answers that it finds no agent of that name, or finds it in another pane than the pane of its row of `state/panes.tsv`;
- *the change number* of an agent is the `state_change_seq` that Herdr gives with its status; it grows at each change of status;
- *a free spell* of a watched agent, for an actor, starts when a wait of that actor sees the agent free with a change number that no wait of that actor saw in a free spell of it before, and lasts until a wait of that actor sees the agent in another status than free, or free with a change number that the spell did not take in; a change from `done` to `idle` that a running wait sees keeps the spell, which takes in the new change number, and a change from `idle` to `done` ends it;
- *a stalled holder* is a watched agent that is free while it holds an open step that is working (neither blocked nor paused), measured, for each such step, from the moment a wait of the same actor first saw it in its present free spell with that step open;
- *a report* is a line of the output of a wait about an agent or a question, as R4 and R5 define it;
- *the watch state* of an actor is what its waits keep from one wait to the next about the agents and the questions: the reports made, with the change number or the free spell each one saw, the agents that Herdr did not find, and each free spell with its change numbers and the start of its stall measures; it is the file `state/cursors/<actor>.watch`;
- *the clock* is the clock that the command is given: the machine's clock in the binary, a clock that the test controls in the tests.

<!-- assumed: the actor of a wait is the actor of the caller, as factory-commands R1 resolves it. The design's `factory wait --for assistant` is the call of a caller without a pane, whose actor is `assistant`; there is no `--for` option, so that no agent moves the cursor of another agent (lesson 15 of references/lessons.md: two workers ran bin/wait.py and disturbed the orchestrator's state). Every caller without a row of state/panes.tsv is `assistant` (factory-commands NFR5), the operator's shell and any script included, so they share the assistant's cursor: they read with `factory inbox --since <seq>`, which moves nothing (R8.AC4), and a second wait among them is refused (R7.AC1). Review finding 0.7. -->
<!-- assumed: only the waits of the orchestrator and of the assistant watch the agents through Herdr (design §8, "What ends a wait", and "What needs a process that lasts"); a wait of any other actor returns for its events and its limit only. -->
<!-- assumed: the limits that decide a report have defaults that a wait can change: a stalled holder after 20 minutes for the orchestrator and 45 for the assistant, a blocking question after 30 minutes, the limit of a wait 3600 seconds. Herdr shows a Claude Code agent as free while a command that it started in the background runs (seen on 2026-12-07: the orchestrator idle while its `bin/wait.py 3600` ran), and PLAN.md tells agents to run in the background what takes more than ten minutes; the longest such command that the plan budgets is a `walden verify` of about 16 minutes, so the orchestrator's stall limit is above it. A verify that waits for the `wf-suite` lock in the background can stay free longer (PLAN.md records waits of 41 and 51 minutes for that lock, and a chain of five verifies of 79 minutes): such a holder gives one report per free spell (R4.AC6), which the orchestrator reads as the verify it ordered; raising the limits above the longest wait for a lock would leave a real stop unseen for an hour. Review finding 0.21. The assistant's limit leaves the orchestrator time to act first. The numbers are not measured beyond that: the round measures them. Review finding 0.3. -->
<!-- assumed: an orchestrator that waits with the fallback `bin/wait.py` has no running `factory wait`, so the assistant's wait reports it as free with no wait running (R5.AC2) after the stall limit, while `bin/wait.py` runs in the background. The text of the roles (item F) says so where it names the fallback. Review finding 0.14. -->
<!-- assumed: Herdr 0.9.3 documents (`herdr --skill`) that `idle` and `done` both mean the agent is ready for input, `done` being a completion that nobody has seen yet and `idle` a seen one, and that focusing a pane marks it seen. So `done` to `idle` happens without a turn and keeps the free spell, while `idle` to `done` follows a completed turn, even one too short for Herdr to report `working`, and starts a new spell. A change of change number between two waits cannot be told from a turn that no wait saw, so it starts a new spell: the report then comes later, never earlier. Review findings 0.22 and 0.25. -->
<!-- assumed: the cursor of an actor that never waited is 0, so its first wait or inbox prints every event for it since the start of the log. -->
<!-- assumed: a wait and an inbox print, for each event, one line of its fields and the first line of its text, not the whole text: the review rounds were 41 % of the text of round wf-r3, and the agent reads a text in full with `factory show`. -->
<!-- assumed: an event shown by a delivered prompt counts as shown: the prompt names the event, and a wait that printed it again would cost the agent one more call to the model for each event that reaches it during a turn (review finding 0.1). A prompt that Herdr did not accept (factory-commands R10.AC7) leaves the event new. -->

## Requirements

### R1 The cursor of an actor

**User Story:** As an agent, I want the binary to remember which events it has written for me, so that every event that concerns me is written for me once, also after my session restarts, and an earlier range can be printed again.

#### Acceptance Criteria

1. `R1.AC1` WHEN a wait or an inbox of an actor prints its output and ends, the system SHALL write in `state/cursors/<actor>` the greater of the cursor and the `seq` of the last event of the log that it read, as decimal digits followed by a newline.
   - Acceptance check: on a log of 9 events, of which events 4 and 7 are for `wf-orchestrator`, `factory inbox` from the pane of `wf-orchestrator` prints events 4 and 7 and leaves `state/cursors/wf-orchestrator` holding `9` and a newline.
2. `R1.AC2` WHEN a wait or an inbox of an actor starts and `state/cursors/` does not exist, the system SHALL create it.
   - Acceptance check: in a factory folder with `state/` and no `state/cursors/`, a first `factory inbox` exits 0 and the folder and the cursor file exist after it.
3. `R1.AC3` The system SHALL print, in a wait or an inbox of an actor, only events that are new for that actor at the moment of printing.
   - Acceptance check: two inboxes of the same actor in a row print the new events the first time and none the second time; after one more event for the actor is appended, a third inbox prints only that event.
4. `R1.AC4` IF a wait ends without printing its output, because it was stopped by a signal or refused, THEN the system SHALL leave the cursor of its actor unchanged.
   - Acceptance check: a wait stopped by `SIGTERM` before any event for its actor is appended, then an event for it, then an inbox: the inbox prints that event, and the cursor file has the same bytes after the stopped wait as before it.
5. `R1.AC5` WHILE a wait of an actor runs, WHEN an inbox of the same actor prints new events, the system SHALL not print those events again in that wait.
   - Acceptance check: with a wait of `wf-orchestrator` running, the test appends an event for it and runs `factory inbox` of the same actor before it advances the wait's clock; the inbox prints the event; once the clock is advanced, the wait does not end for that event, and ends at its limit with `nothing new after <limit> s`.
6. `R1.AC6` IF the cursor file of the actor does not hold a non-negative integer followed by a newline, or holds a number greater than the `seq` of the last event of the log, THEN the system SHALL refuse the wait or the inbox with a message that names the file and the last `seq` of the log.
   - Acceptance check: a cursor file holding `abc`, and one holding `40` on a log whose last `seq` is 12, each make `factory inbox` exit 1 with a message naming `state/cursors/<actor>` and `12`, and the file is unchanged.
7. `R1.AC7` The system SHALL never lower the cursor of an actor.
   - Acceptance check: a wait of `wf-orchestrator` reads the log up to `seq` 10; events 11 and 12 are appended, 12 for it; `factory inbox` prints 12 and moves the cursor to 12; the fake Herdr then reports `wf-spec` blocked before the wait reads the log again, and the wait ends for that report having read the log only up to 10; the cursor still holds `12`.
8. `R1.AC8` The system SHALL hold an exclusive `flock` on `state/cursors/<actor>.lock` from the read of the cursor that decides what a wait or an inbox prints, through the printing of the events, until after it writes the cursor, and not for the time a wait waits.
   - Acceptance check: while the test holds that `flock`, `factory inbox` of the actor prints nothing and does not return, and a wait that has an event to print does not print it; once the test releases the lock, each prints its events once and the cursor holds the last `seq` read; while a wait of the actor runs with nothing to print, the test takes that `flock` without blocking.
9. `R1.AC9` WHEN a wait or an inbox prints at least one event, the system SHALL print first the line `events #<a>..#<b>`, where `<a>` is the cursor before it plus 1 and `<b>` the cursor it writes.
   - Acceptance check: with a cursor of 3 on a log of 9 events, of which 4 and 7 are for the actor, the inbox's first line is `events #4..#9`.

### R2 The events for an actor

**User Story:** As the orchestrator, I want a wait to end only for an event that I must act on, so that I am not called once more for each change that needs nothing from me.

| Actor | Events for it, when their `actor` is not this actor |
| --- | --- |
| any actor | an `item.assigned` whose `to` is this actor; a `question.answered` whose question was asked by this actor |
| the orchestrator, besides | `step.done`, `step.blocked`, `step.paused` and `review.round` of any scope; `question.answered` of any question; `decision`; `approval`; `merge.done`; `round.hold`, `round.resume` and `round.closed` |
| `assistant`, besides | `question.asked`; `merge.requested`; `step.done` of the round step `verify` |

#### Acceptance Criteria

1. `R2.AC1` The system SHALL take as the events for an actor exactly the events that the table of R2 lists for that actor.
   - Acceptance check: on a fixture log with one event of every type of `event-log` (including `step.done` of `integration`, `test`, and `verify`, and `step.blocked` and `step.paused` of `verify`), written by several actors, `factory inbox` from the orchestrator, from a spec agent, from a reviewer and without a pane prints, for each, the `seq` values that the test lists by hand from the table, and no other: `assistant` receives `question.asked`, `merge.requested`, and `step.done` of `verify`, and receives neither `step.done` of `integration` or `test` nor `step.blocked` or `step.paused` of `verify`.
2. `R2.AC2` The system SHALL not count as an event for an actor an event whose `actor` is that actor.
   - Acceptance check: an `item.assigned` of step `preparation` to `wf-orchestrator` written by `wf-orchestrator`, a `question.answered` written by the assistant, and a `step.done` of `verify` written by the assistant are not printed by the inbox of their writer.

### R3 Waiting for events

**User Story:** As the orchestrator running on Claude Code, I want a command that blocks until something concerns me and then ends, so that I can run it in the background, end my turn, and be called again only when there is work for me.

#### Acceptance Criteria

1. `R3.AC1` WHEN `factory wait` starts and the log has new events for its actor, the system SHALL print them and end with exit status 0, without waiting for a change of status of any watched agent.
   - Acceptance check: with two new events for the orchestrator in the log and three watched agents, `factory wait` prints both and exits 0 before the test advances its clock, and the fake Herdr records one reading of the status of each watched agent and no call that waits for a change; the same for the assistant, run from a pane without a row, where the fake also records the call of `factory-commands` R1 that tells that pane from a foreign one.
2. `R3.AC2` WHEN an event for the actor of a running wait is appended, the system SHALL print the new events for that actor and end the wait with exit status 0 within 200 milliseconds of its clock after the append.
   - Acceptance check: with a wait of the orchestrator running, the test appends a `step.done` of item `A` written by `wf-spec`, advances the clock by 200 milliseconds, and the wait has ended with exit 0 and printed that event; with a wait of the assistant running, appending a `step.done` of the round step `verify` written by `wf-implementer` and advancing the clock by 200 milliseconds ends the wait with exit 0 and prints that event and `factory show --step verify`.
3. `R3.AC3` WHILE a wait runs, WHEN an event that is not for its actor is appended, the system SHALL keep waiting.
   - Acceptance check: with a wait of the orchestrator running, a `note` and a `signal` are appended and the clock is advanced by 10 minutes; the wait has not ended; it ends at its limit and prints neither event.
4. `R3.AC4` WHEN the limit of a wait passes on its clock with no new event for its actor and no report, the system SHALL print that nothing is new and the limit, and end with exit status 0.
   - Acceptance check: `factory wait --limit 60` with nothing new prints `nothing new after 60 s` once the test advances its clock by 60 seconds, exits 0, and not before.
5. `R3.AC5` The system SHALL take as the limit of a wait the value of `--limit <seconds>`, a whole number from 1 to 86400, and 3600 seconds without the option.
   - Acceptance check: with no option the wait ends at 3600 seconds of the test's clock, not at 3599; `--limit 86400` is accepted; `--limit 0`, `--limit 86401`, `--limit -5` and `--limit 1m` are wrong calls that exit 2.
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
3. `R4.AC3` WHEN a watched agent has been a stalled holder of a step for the stall limit, the system SHALL print the report `agent <name>: free for <minutes> min, holds <scope> <step> since <HH:MM>` and end the wait, where `<HH:MM>` is the local time of the assignment of that step.
   - Acceptance check: with `wf-spec` holding step `design` of item `A`, assigned at 20:41, and the fake Herdr reporting it `idle`, the wait does not end before 20 minutes of the test's clock and ends at 20 minutes with `agent wf-spec: free for 20 min, holds A design since 20:41`.
4. `R4.AC4` WHILE a watched agent is free, IF it does not hold an open step, or each open step it holds is blocked or paused, THEN the system SHALL make no report about it.
   - Acceptance check: with `wf-implementer` free and holding no step, and `wf-spec` free and holding a step after its `step.blocked`, a wait with `--limit 3600` ends at its limit with no report.
5. `R4.AC5` WHEN a stalled holder works again, or its step is closed or assigned anew, before the stall limit, the system SHALL make no report about it and start the measure again the next time it is free with an open step.
   - Acceptance check: `wf-spec` free for 15 minutes, then `working` for 1 minute, then `idle` again: the wait reports it 20 minutes after it became idle the second time, not before.
6. `R4.AC6` The system SHALL make at most one report of a blocked agent for each change number that Herdr gives that agent, and at most one report of a stalled holder for each of its open steps in each free spell.
   - Acceptance check: after a wait that reported `agent wf-spec: blocked` at change number 410, a second wait with `wf-spec` blocked at 410 does not report it and ends at its limit; a third wait that finds it blocked at 412, with no wait having seen it in another status, reports it again. After the stall report of `R4.AC9` at 21:10, a third wait started at 21:11 with `wf-spec` still idle at 300 ends at its limit with no report.
7. `R4.AC7` The system SHALL take as the stall limit of a wait of the orchestrator `--stall <minutes>`, a whole number from 1 to 1440, and 20 minutes without the option.
   - Acceptance check: with `--stall 2` the report of `R4.AC3` comes at 2 minutes of the test's clock; `--stall 0` and `--stall 1441` are wrong calls that exit 2, and so is `--stall 3` given to a wait of a spec agent.
8. `R4.AC8` WHILE a wait of the orchestrator runs with no change of status of any watched agent and no stall limit reached, the system SHALL make, about the agents, two calls to Herdr for each watched agent, one that reads its status and one that waits for a change, and no other.
   - Acceptance check: with three watched agents reported `working` for the whole of a wait of 3600 seconds on the test's clock, the fake Herdr records exactly six calls about them, two per agent, and no `herdr agent list`.
9. `R4.AC9` WHEN a wait of an actor starts while a watched agent is in the free spell in which an earlier wait of that actor measured it, with the same open step, the system SHALL go on with the measure of the earlier wait, and otherwise start a new one.
   - Acceptance check: with step `design` of `A` assigned to `wf-spec` at 20:41, a first wait sees `wf-spec` idle at change number 300, with that step open, from 20:50, and ends at 20:53 for an event; a second wait, started at 20:53 with `wf-spec` idle at 300, reports `agent wf-spec: free for 20 min, holds A design since 20:41` at 21:10; the same second wait with `wf-spec` idle at 302 reports at 21:13, not before.
10. `R4.AC10` WHEN a watched agent is a stalled holder of more than one open step, the system SHALL make one report for each such step, each with its scope, its step and the time of its assignment.
    - Acceptance check: with `wf-spec2` holding `design` of `B`, assigned at 20:30, and `requirements` of `C`, assigned at 20:40, and idle for 20 minutes, the wait prints two reports, one naming `B design since 20:30` and one `C requirements since 20:40`.
11. `R4.AC11` WHILE a watched agent is unknown, the system SHALL make no report about it and keep no stall measure for it, and start a measure again when it is next free.
    - Acceptance check: `wf-spec`, holding an open step, idle for 15 minutes, then `unknown` for 10 minutes, then idle again: no report comes while it is unknown, and the stall report comes 20 minutes after it became idle the second time.
12. `R4.AC12` IF the watch state of the actor cannot be read as the binary writes it, THEN the system SHALL print a warning that names the file, go on with an empty watch state, and write a new one when the wait ends.
    - Acceptance check: with `state/cursors/wf-orchestrator.watch` holding `{{`, a wait of the orchestrator prints a warning naming that file, reports `wf-spec` blocked again although an earlier wait reported it, ends with exit 0, and leaves a watch state that the next wait reads without warning.

13. `R4.AC13` The system SHALL report a gone agent once for each place it is found gone in, nowhere or one pane other than the pane of its row, and again for the same place only after a wait of the same actor has found it in the pane of its row in between.
    - Acceptance check: after a wait that reported `agent wf-reviewer: gone` because the fake answers `agent_not_found`, a second wait with the same answer ends at its limit with no report; after a wait that finds `wf-reviewer` `working` in its pane, a wait that gets `agent_not_found` again reports it. After a wait that reported `wf-reviewer` gone because the fake shows it in pane `w1:p9` at change number 500, a second wait that finds it there at 503 ends at its limit with no report, and a third that finds it in pane `w1:p10` reports it.
14. `R4.AC14` WHILE a wait runs, WHEN a watched agent changes from `done` to `idle`, the system SHALL keep its free spell and its stall measures.
    - Acceptance check: `wf-spec`, holding an open step, is `done` at change number 300 and becomes `idle` at 301 ten minutes later during the same wait; the stall report comes 20 minutes after it became `done`, and a wait started after that report with `wf-spec` still `idle` at 301 makes no second report.
15. `R4.AC15` WHILE a wait runs, WHEN a watched agent changes from `idle` to `done`, the system SHALL start a new free spell and new stall measures for it.
    - Acceptance check: `wf-spec`, holding an open step, is `idle` at change number 300 and becomes `done` at 302 ten minutes later during the same wait, with no `working` between; the stall report comes 20 minutes after it became `done`, not before.

### R5 What the assistant's wait watches

**User Story:** As the assistant, I want my wait to tell me about a round that has stopped moving, so that a holder that stopped, an orchestrator with nothing to wake it, or a question that nobody answered does not wait for hours.

#### Acceptance Criteria

1. `R5.AC1` WHEN a watched agent has been a stalled holder for the stall limit of a wait of the assistant, the system SHALL print the report of `R4.AC3` and end the wait.
   - Acceptance check: with the same fixture as `R4.AC3` and a caller without a pane, the wait does not end before 45 minutes of the test's clock and ends at 45 minutes with `agent wf-spec: free for 45 min, holds A design since 20:41`.
2. `R5.AC2` WHEN the orchestrator has been free with no running wait of its own for the stall limit of a wait of the assistant, measured from the moment a wait of the assistant first saw it so in its present free spell, the system SHALL print the report `agent <name>: free for <minutes> min with no wait running` and end the wait.
   - Acceptance check: with `wf-orchestrator` reported `idle` and no wait of it running, a wait of the assistant ends at 45 minutes with `agent wf-orchestrator: free for 45 min with no wait running`; with a wait of `wf-orchestrator` running, the same wait ends at its limit with no such report.
3. `R5.AC3` WHEN a question that blocks has been open for the question limit, the system SHALL print the report `question <n>: open for <minutes> min, for <audience>` and end the wait of the assistant.
   - Acceptance check: a blocking question for the operator asked at 20:00 of the test's clock, still open, gives the report `question 4: open for 30 min, for operator` at 20:30; a question that does not block gives none.
4. `R5.AC4` The system SHALL make, in the waits of the assistant, at most one report of a stalled holder as `R4.AC6` says, at most one report of `R5.AC2` for each free spell of the orchestrator, and at most one report of each question.
   - Acceptance check: after a wait that reported question 4, a second wait with question 4 still open does not report it and ends at its limit; after a wait that reported `agent wf-orchestrator: free for 45 min with no wait running`, a second wait with `wf-orchestrator` still idle at the same change number ends at its limit with no report.
5. `R5.AC5` The system SHALL take as the stall limit of a wait of the assistant `--stall <minutes>`, 45 minutes without the option, and as its question limit `--question-age <minutes>`, 30 minutes without the option, each a whole number from 1 to 1440.
   - Acceptance check: with `--stall 3 --question-age 10` the reports of `R5.AC1` and `R5.AC3` come at 3 and 10 minutes of the test's clock; `--question-age 0`, `--question-age 1441` and `--stall 1441` are wrong calls that exit 2; `--question-age 10` given to a wait of the orchestrator or of another agent is a wrong call that exits 2.
6. `R5.AC6` The system SHALL make no report of a blocked or gone agent in a wait of the assistant.
   - Acceptance check: with the fake Herdr reporting `wf-spec` as `blocked`, a wait of the assistant ends at its limit with no report about `wf-spec`.
7. `R5.AC7` WHILE the round is held, the system SHALL make no report of a stalled holder, of an orchestrator with no wait running, or of a question.
   - Acceptance check: after a `round.hold`, with `wf-spec` a stalled holder for 60 minutes and a blocking question open for 60 minutes, a wait of the orchestrator and one of the assistant end at their limits without those reports, while a wait of the orchestrator still reports `wf-spec` when it becomes blocked.
8. `R5.AC8` WHEN a wait first sees the round open after it was held, the system SHALL start again from that moment the measures of stalled holders, of an orchestrator with no wait running, and of questions.
   - Acceptance check: after a `round.hold` of 60 minutes with `wf-spec` idle and holding an open step, and a `round.resume`, the stall report of the orchestrator's next wait comes 20 minutes after that wait started, not before; a blocking question asked before the hold is reported 30 minutes after that wait started.

### R6 The end of a wait

**User Story:** As an agent that runs its wait in the background or inside its turn, I want a wait that ends to leave nothing behind, so that the next wait starts clean and loses no event.

#### Acceptance Criteria

1. `R6.AC1` WHEN a wait ends, for an event, a report, its limit, a refusal, `SIGTERM` or `SIGINT`, the system SHALL end every Herdr process it started before it exits.
   - Acceptance check: in a test that runs the wait of the orchestrator as a process, with three watched agents and a fake `herdr` on `PATH` whose processes the test can see, none of those processes is running after a wait that ends for an event, one that ends at its limit, and one that is sent `SIGTERM`.
2. `R6.AC2` WHEN a wait of the orchestrator or of the assistant ends for an event or a report, the system SHALL also print the reports that are due at that moment.
   - Acceptance check: a wait of the orchestrator that ends for a `step.done` while `wf-reviewer` has just become blocked prints the event and `agent wf-reviewer: blocked`, and a second wait does not report `wf-reviewer` again; a wait of the assistant that ends for a `question.asked` while question 4 has been open for 31 minutes prints the new question and the report about question 4.
3. `R6.AC3` WHEN a wait of the orchestrator or of the assistant ends, the system SHALL print one line that gives each watched agent with the status that Herdr reported for it during this wait, `gone` for a gone agent, or `not asked` when this wait got no answer about it.
   - Acceptance check: a wait with `wf-spec` working, `wf-reviewer` idle, `wf-tester` unknown and a fake that fails for `wf-implementer` ends at its limit and prints a line that contains `wf-spec=working`, `wf-reviewer=idle`, `wf-tester=unknown` and `wf-implementer=not asked`.
4. `R6.AC4` WHEN a wait receives `SIGTERM` or `SIGINT`, the system SHALL exit with status 143 for `SIGTERM` and 130 for `SIGINT`.
   - Acceptance check: a wait run as a process exits 143 after `SIGTERM`, and another exits 130 after `SIGINT`.

### R7 One wait per actor, and no prompt to a waiting agent

**User Story:** As the orchestrator, I want an event addressed to me to reach me once, through my running wait or through a prompt, so that I neither get it twice nor start a second wait on top of the first.

#### Acceptance Criteria

1. `R7.AC1` IF a wait starts while a wait of the same actor runs, THEN the system SHALL refuse it with a message that names the process id of the running wait and the command `kill <pid>` that stops it without moving the cursor.
   - Acceptance check: with a wait of `wf-orchestrator` running, a second `factory wait` from the same pane exits 1, its message contains the process id of the first and `kill <that pid>`, and the first goes on and returns for the next event for it.
2. `R7.AC2` WHEN a wait of an actor ended, by any means, including `SIGKILL`, the system SHALL no longer count it as a running wait of that actor.
   - Acceptance check: after a wait of `wf-orchestrator` is killed with `SIGKILL`, a new wait from the same pane starts and is not refused.
3. `R7.AC3` WHILE a wait of an agent runs, WHEN a command of `factory-commands` appends an event for which it would prompt that agent, the system SHALL send no prompt to that agent.
   - Acceptance check: with question 3 asked by `wf-orchestrator` and a wait of `wf-orchestrator` running, `factory answer 3 --text "yes"` by the assistant appends the `question.answered`; the fake Herdr records no prompt to `wf-orchestrator`, and the wait ends and prints the answer.
4. `R7.AC4` WHEN a command of `factory-commands` appends an event for which it would prompt an agent that has no running wait, the system SHALL send that prompt as `factory-commands` says.
   - Acceptance check: after a wait of `wf-orchestrator` ended at its limit, and after one was killed with `SIGKILL`, `factory answer` of a question that `wf-orchestrator` asked prompts `wf-orchestrator` once in each case.
5. `R7.AC5` WHEN a prompt for an event is delivered to an agent, the system SHALL not count that event as new for that agent.
   - Acceptance check: with no wait of `wf-orchestrator` running, `factory answer 3 --text "yes"` prompts it, and its next `factory wait` does not end for that answer and ends at its limit with `nothing new after <limit> s`; with a fake Herdr that refuses the prompt, the next wait ends at once and prints the answer.

6. `R7.AC6` WHEN a command of `factory-commands` would prompt an agent for an event, the system SHALL check for a running wait of that agent, send the prompt and write the record of `R7.AC5` while it holds the `flock` of `R1.AC8` of that agent.
   - Acceptance check: with question 3 asked by `wf-orchestrator` and the test holding `state/cursors/wf-orchestrator.lock`, `factory answer 3 --text "yes"` appends the `question.answered` and the fake Herdr records no prompt until the test releases the lock; then it records one prompt, and a wait of `wf-orchestrator` started at that moment ends at its limit without printing the answer.
7. `R7.AC7` The system SHALL count a wait as running only once it has held the `flock` of `R1.AC8` of its actor and marked itself as running under it.
   - Acceptance check: with the test holding `state/cursors/wf-orchestrator.lock`, a wait of `wf-orchestrator` is started and then killed with `SIGKILL` before the test releases the lock; after the release, `factory answer` of a question that `wf-orchestrator` asked prompts `wf-orchestrator` once, and a new wait from the same pane is not refused.

8. `R7.AC8` WHEN a command of `factory-commands` would prompt an agent and `state/cursors/` does not exist, the system SHALL create it before it takes the `flock` of `R7.AC6`.
   - Acceptance check: in a factory folder with no `state/cursors/`, `factory assign A --to wf-spec --step design` by the orchestrator prompts `wf-spec` once, and `state/cursors/` exists after it with the record of that prompt.
9. `R7.AC9` IF a command of `factory-commands` cannot take the `flock` of `R7.AC6` within 10 seconds of its clock, or gets an error when it creates or opens the lock file, THEN the system SHALL send the prompt as `factory-commands` says, write the record of `R7.AC5`, and print a warning that names the lock file.
   - Acceptance check: with the test holding `state/cursors/wf-orchestrator.lock`, `factory answer 3 --text "yes"` prompts `wf-orchestrator` once after 10 seconds of the test's clock, writes the record, exits 0 and prints a warning naming `state/cursors/wf-orchestrator.lock`; with `state/cursors` a plain file, the same call prompts, exits 0 and prints a warning naming the lock file.

### R8 `factory inbox`

**User Story:** As an agent that cannot run a wait in the background, I want to ask at any time what is new for me, or to read again what was written for me, so that I learn of an event without blocking and lose none whose output I did not see.

#### Acceptance Criteria

1. `R8.AC1` WHEN an actor runs `factory inbox`, the system SHALL print the new events for that actor, in the order of `seq`, and exit 0 without waiting.
   - Acceptance check: on a log with three new events for `wf-spec`, `factory inbox` from its pane prints the three in order and exits 0 before the test advances its clock.
2. `R8.AC2` WHEN an actor runs `factory inbox` and the log has no new event for it, the system SHALL print `nothing new` and exit 0.
   - Acceptance check: a second `factory inbox` right after a first prints `nothing new` and exits 0.
3. `R8.AC3` The system SHALL make no call to Herdr about the watched agents and print no report in `factory inbox`.
   - Acceptance check: with a watched agent blocked and a question open for an hour, `factory inbox` of the orchestrator, and of the assistant run from a pane without a row, prints only events, and the fake Herdr records no call other than the one of `factory-commands` R1 for the pane without a row.
4. `R8.AC4` WHEN an actor runs `factory inbox --since <seq>`, the system SHALL print the events for that actor whose `seq` is greater than `<seq>`, delivered prompts included, and leave its cursor and its watch state unchanged.
   - Acceptance check: after a wait that printed `events #4..#9` with events 4 and 7, `factory inbox --since 3` prints events 4 and 7 again, and the cursor file and the watch state have the same bytes before and after; `--since -1` and `--since x` are wrong calls that exit 2.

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
   - Acceptance check: with the test's time zone set to UTC+01:00, a `step.done` of item `A`, step `design`, at `2026-12-07T19:41:05.000Z` by `wf-spec` with commit `walden-factory=66fed9d…`, is printed as a line that starts with `#14 20:41 wf-spec step.done A design walden-factory=66fed9d`; a `step.done` of the round step `test` prints `test` as its scope, and a `step.done` of the round step `verify` with commit `walden-factory=66fed9d…` prints `verify` as its scope followed by `verify walden-factory=66fed9d`.
2. `R9.AC2` WHEN the column "The line under it" of the table of R9 gives a non-empty text for a printed event, the system SHALL print under the line of the event the first non-empty line of that text, indented by four spaces and cut to 200 characters.
   - Acceptance check: a `step.done` whose text has an empty first line, then a line of 300 characters, then more lines, prints under its line four spaces and the first 200 characters of the line of 300; an event with an empty text prints no line under it.
3. `R9.AC3` WHEN a wait or an inbox prints an event whose scope is an item or a round step, the system SHALL end the events with one line that names, for each such scope in the order of its first event, `factory show <item>` or `factory show --step <round step>`.
   - Acceptance check: an inbox that prints events of items `B`, `A` and `B`, of the round steps `test` and `verify` and a `decision` with no item ends its events with a line that names `factory show B`, `factory show A`, `factory show --step test` and `factory show --step verify`, in that order, and no other.
4. `R9.AC4` The system SHALL print in a wait the line of `R1.AC9` and the events first, then the reports, then the line of `R6.AC3`.
   - Acceptance check: a wait of the orchestrator that ends with one event and one report prints, in this order, the range line, the event's line, the report and the line of the statuses.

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

- `NFR1` **A return only for what concerns the caller.** A wait of the orchestrator ends for an event for it, a report, or its limit, and for nothing else: not for an agent that ends a turn while it holds no open step, not for an event of another actor's concern, and not for an event that already reached it by a prompt (bridged by `R2.AC1`, `R3.AC3`, `R4.AC4`, `R4.AC5`, `R7.AC5`).
- `NFR2` **No polling of the agents.** A wait asks Herdr about an agent once for its status, then again only when that agent's status changes or a stall limit is reached; the log is checked on the clock of the wait, at least every 200 milliseconds (bridged by `R4.AC8`, `R3.AC2`).
- `NFR3` **Each event written once, and readable again.** An event for an actor is written to the standard output of a wait or an inbox of that actor, or delivered to it by a prompt, at least once, also after a wait is stopped; no wait or inbox that ends normally writes an event that an earlier one of the same actor wrote; and `factory inbox --since` writes again a range whose output the agent did not see (bridged by `R1.AC1`, `R1.AC3`, `R1.AC4`, `R1.AC5`, `R1.AC8`, `R1.AC9`, `R4.AC6`, `R4.AC13`, `R7.AC1`, `R7.AC3`, `R7.AC5`, `R7.AC6`, `R7.AC7`, `R8.AC4`).
- `NFR4` **A reader, not a writer.** A wait and an inbox append nothing to the log, change no view, and write no file outside `state/cursors/`; a command of `factory-commands` that would prompt an agent creates `state/cursors/` when it is missing, and writes there the lock file of `R7.AC6` and the record of `R7.AC5`, and nothing else of this feature (bridged by `R1.AC1`, `R8.AC4`, `R10.AC2`, `R10.AC3`, `R10.AC5`; checked in each proof that compares the log before and after).
- `NFR5` **Tests that do not wait.** Every criterion that depends on time is proven with a clock that the test controls and a fake Herdr; no test sleeps for whole seconds (bridged by `R3.AC2`, `R3.AC4`, `R4.AC3`, `R5.AC3`).

## Constraints And Dependencies

- `C1` **On `event-log`.** The log file, the reading that skips a cut line, the state function, the open step of a scope with its holder and whether it is working, blocked or paused, whether the round is held, the questions with their audience and whether they block, the types of event and their fields, and the rule for `--help`, usage and exit codes come from `event-log` and are not defined again here. The design of this feature follows the approved design of `event-log`, merged into this worktree first.
- `C2` **On `factory-commands`.** The actor of a call and the foreign pane (`factory-commands` R1), the closing line of a review round (`factory-commands` R6.AC5) and the prompts of `factory-commands` R10.AC1 to R10.AC3 come from that feature. `R7.AC3` adds a condition to those prompts, `R7.AC5` a record of each delivered one, and `R7.AC6` to `R7.AC9` the lock of the addressee's cursor around both, with its failure behaviour: this feature changes the code that sends them, and is merged after `factory-commands`.
- `C3` **Herdr 0.9.3.** The agents are watched with `herdr agent get <target>` and `herdr agent wait <target> --until <status> --timeout <ms>`, whose statuses are `idle`, `working`, `blocked`, `done` and `unknown`. Checked on 2026-12-07: both give the agent in JSON with `agent_status`, `pane_id` and `state_change_seq`; `agent wait` answers at once with exit 0 when the agent is already in a requested status, and fails with exit 1 and `error.code` `timeout` at the limit, and `agent_not_found` for a name it does not know. Herdr is reached through the binary's one Herdr package, with a fake for the tests. Its socket with subscriptions is private, and is not used.
- `C4` **Contracts that stay.** `state/panes.tsv` (name, pane, tab, separated by TABs) and `team.tsv` are read as they are. `bin/wait.py` and `state/wait-state.json` stay in release 0.4.0 as the fallback, unchanged; `factory wait` neither reads nor writes them.
- `C5` **Go rules of the repository.** The standard library only; `gofmt -l` prints nothing, and `go vet ./...` and `go test ./...` pass; the binary is never committed. The binary runs on Linux and macOS.

## Out Of Scope

- The log, its types, the state function and `factory log verify` (`event-log`); the commands that write events and the prompts they send, apart from the condition of `R7.AC3`, the record of `R7.AC5`, and the lock of `R7.AC6` to `R7.AC9` (`factory-commands`); the views (`board-views`).
- `factory serve`, a process that lasts and acts by itself, and the telemetry reading the log: a later stage of the design.
- Routing of the next step by the binary.
- Prompting or notifying anyone from a wait: a wait prints, and the agent that ran it acts.
- Watching the agents from the wait of an actor other than the orchestrator and the assistant.
- Telling a holder that waits for its own command in the background from one that stopped: the stall limits are set above the longest background command that the plan budgets.
- The text of the roles and of the plan that tells agents to use `factory wait` and `factory inbox` (item F), and the removal of `bin/wait.py` (round `wf-r6`).
- Proving that pi calls an agent again when a command in the background ends: the command needs nothing from the CLI that runs it (`R3.AC7`).
- A measured time on the machine's clock for a wait to return after an event. The bound of `R3.AC2` is on the clock of the wait.
