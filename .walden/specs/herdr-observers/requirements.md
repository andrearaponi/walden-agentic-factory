---
walden_schema_version: v1alpha1
status: in-review
approved_at: 
last_modified: 2026-12-22T10:17:16Z
approved_fingerprint: 
---

# Requirements Document

## Introduction

An operator who uses the Herdr window wants to see the workers there. The direct way is to give a worker's terminal a pane. The app then sets `keep` on that terminal, so that Core recovers it in place after a loss. The factory refuses a kept terminal, because the process at that address can change without the address changing. The worker goes on running, but the round can no longer read it, prompt it or accept its commands.

The refusal of a live kept terminal is right and stays. What is missing is a correct explanation, a way back, also when the program has ended, and a way to watch that does not cause the problem. This feature adds those three things. A round without a window works as before.

### What was reproduced

On version 0.10.0, in a scratch round with an isolated fake Core. Another client set `keep` on a worker's terminal, as `terminal.keep` does. Ending a program in this fake leaves `keep` as it was. No real Core, window or model took part.

| Situation | What the factory did |
| --- | --- |
| Before the change (control) | The worker was `idle`. Reading and prompting worked. |
| A second, kept terminal labeled for the window, recorded with the program `hc attach --observe t2` | Nothing changed for the worker in `t2`. |
| The worker's terminal has the label `herdr.space` and is not kept | Nothing changed for the worker. |
| The worker's terminal is kept | `agents read`, `agents send`, `agents remove --force` and `agents add` refused with an ownership error that does not name the cause. Commands run by the worker itself, such as `note` and `inbox`, were refused too. No input or stop request reached Core. |
| The same, in the lists | `agents list` said `NAME TAKEN by another terminal: t2`. `status` said `not running` and "it is not this factory's". `t2` was the worker's own terminal, and the worker was running. |
| The same, for a hand-off | `assign` recorded the event and exited 0. Its warning said that the prompt could not be confirmed and to check the inbox before resending, as if the text might have arrived. `agents up` said `cannot verify terminal t3`. |
| The same, in `serve` and `wait` | One warning, `cannot verify` the worker, without the cause. In the same `wait`, a second keep after a release gave no warning. That `wait` went on to its limit. |
| The same, with an open item and nobody working | `status` still warned that nobody was working. A trial that only changed the kept worker's state to `?` lost that warning. |
| A new process in the same terminal, with the same program, name and labels | Refused, with keep on and with keep off. The lists said `NAME TAKEN by another terminal` and gave the worker's own address. When the change fell between two waits of the orchestrator, the next one reported nothing. `agents add` worked only after that program had ended and its record had been removed from Core. |
| The program of a kept worker ended between two waits | The next wait of the orchestrator ended with `nothing new` and `not asked`. `status` gave `?`, without the line about nobody working. `agents remove`, with and without `--force`, and `agents add` were refused. A wait that was already running said `gone`. For a worker that was never kept, the next wait said `gone`, and removing and adding worked. |
| A trial that accepts the finished record of the original program although it is kept | `agents remove` worked, and its only request to change Core was the removal of that record. `agents add` worked without a removal too. When the fake Core then brought the old terminal back, two programs of the same worker were live and `agents list` showed `?` for the whole team. |
| The orchestrator is kept and has no wait of its own | A wait of the assistant went on to its limit with `nothing new`. Without keep, the same wait ended at the stall limit. |
| `keep` set back to false | The list, prompts and the worker's own commands worked again, without a new launch. |
| An idle holder kept for 30 minutes and then released, in a scratch test of the rules of `wait` | At the release `wait` reported it as stalled for 30 minutes. A next wait that started after the release counted the kept time too. |

`keep` is a flag that any Core client can set. `hc keep <terminal>` sets it and `hc keep <terminal> --off` clears it. Core reports the flag, not who set it or why.

The sources disagree about a recovery. The manual and the schema of `hc` 0.1.23 say that Core uses the resume command that the running program reported (OSC 7577) and starts a shell only without one. The guide inside `herdr-app` 0.1.21 says that a lost terminal gets a shell and that its command is never run again. Either way the process is new. A resumed agent can have the same address, name, labels and program as the worker, so only the process identity tells them apart.

The manual also says when a recovery happens. An ordinary exit and an explicit kill are final. Death by a signal without an exit code is a loss, and Core recovers a kept terminal after a delay. So a finished record that is still kept is not always the end of that terminal.

### What the repository checks do not verify

These statements come from documentation. The repository checks of this feature stay on the fake Core and prove none of them, because the fake would only repeat what its author wrote.

- `hc attach --observe` neither types nor resizes. The help of `hc` 0.1.23 says "Watch only: never type or resize".
- In the app, `terminal.keep` and the adoption of a terminal labeled `herdr.space` give it a pane and set keep. `terminal.park` removes the pane and clears keep. Closing a pane ends its terminal.
- The app's menu offers "Send back", its name for `terminal.park`, only for a terminal with a parent. The factory starts its workers without one, so a person should not expect that entry. The app's help gives the form `herdr-app do <command> [--arg value ...]` and the command `terminal.park {terminal}`. The full command under Terms is put together from these two and was not run.
- `hc keep --off` clears keep without ending the program. What a pane does afterwards is not documented, and the app could set keep again.
- Whether Core leaves keep set on a finished record, and whether removing that record during the delay before a recovery prevents the recovery. The criteria hold in either case: a terminal that came back is a replaced worker, and Core refuses to remove a live one.

A separate, supplementary probe looked at the first statement on 2026-12-22, with the installed `hc` 0.1.23 on macOS, a disposable private Core and a shell program. The observer showed the terminal and passed no typed text. Size, labels, keep and process stayed the same while it was attached, when its own window changed size and after it detached. A normal attachment, as a control, passed the text and changed the size. This agrees with the documentation. The probe ran with keep off, and without a window, an agent or a factory worker. It does not count as the proof of a criterion.

The other statements stay unverified. The probe did not try them.

### Terms

- *Original program*: the process recorded at registration, identified by its PID and creation time. A process that Core started later in the same terminal is not the original program, even when it is the same agent resumed.
- *Kept worker*: a registered launch whose terminal is live, still runs the original program and differs from its registration only because Core reports `keep: true`.
- *Ended worker*: a registered launch whose terminal Core reports as finished, with the original program still in its record. Keep does not matter.
- *Replaced worker*: a registered launch whose terminal has another process in its record, with keep on or off. A record that does not identify its process is not verified, and is neither ended nor replaced.
- *To release* a kept worker: to clear keep without ending its program. If the worker has a pane, a person runs `herdr-app do terminal.park --terminal <address>` on the machine of that window, which also removes the pane. Without a pane or without the app, a person runs `hc keep <address> --off` on the round's Core.
- *Occurrence* of a keep: it starts when a watch first finds a worker kept and ends when the same watch finds it verified and not kept, ended, replaced or registered with a new launch. A Core that does not answer neither starts nor ends one. There are three watches: the waits of the orchestrator, the waits of the assistant, and `serve`. Each remembers its occurrences from one wait to the next and across a restart.
- *Observer*: a separate program attached to a worker's terminal in the watch-only mode of Core. It can run in any terminal, a pane of the window included.
- *Dashboard*: the read-only page of `factory view`.

<!-- assumed: a new feature with Qualify declarations, not a revision of factory-herdr-core. The ownership rule does not change, and approved texts and proofs stay as they are (source: the impact table of factory-herdr-core) -->
<!-- assumed: a kept terminal stays refused instead of being tolerated. After a loss Core puts a new process at the same address, a shell or a resumed agent, and a prompt sent between the check and the delivery would reach it (source: factory-herdr-core api-notes.md, "Launch and delivery"; R3.AC4; hc 0.1.23 manual, "hc keep") -->
<!-- assumed: the factory never changes keep (C1). The request asks only to leave ownership, input and size alone, so this is a choice. The alternative, a release command run by the assistant, would undo a flag that a person or their window set, could leave a pane whose closing ends the worker, and could be undone by the app. A person needs one command, and the factory prints it. A release command can be added later without changing the other criteria -->
<!-- assumed: a kept worker is reported to the orchestrator like a block, an error or a loss, and ends its wait. The orchestrator cannot hand it work, and a warning alone would be read only when the wait ends, up to an hour later. A wait of the assistant only warns about a worker, as it already does not end for a block or a loss (source: factory-wait R5.AC6). It ends for a kept orchestrator, because then every command of the orchestrator is refused and nobody else is woken (source: factory-wait R5.AC2) -->
<!-- assumed: no wait ends for a release. The person who releases a worker is at the terminal, and the warning about withheld work already gives the next command (R1.AC9) -->
<!-- assumed: an ended worker whose record is still kept is replaced in two steps, `agents remove` and then `agents add`. Core can bring such a terminal back after a loss, so starting a replacement next to it could leave two agents at work in the same worktree. The reason that Core gives for the end is not used to skip the first step (source: hc 0.1.23 manual, "hc keep"; the trial above) -->
<!-- assumed: the factory gives the command of an observer and does not open panes, because layouts in the window are out of scope for the Core runtime (source: factory-herdr-core R1.AC2 and Out Of Scope) -->
<!-- assumed: the existing page of `factory view` is the dashboard. No second one is built (source: factory-status R8 to R10) -->

### Impact On Existing Contracts

| Operation | Existing contract | Proposed effect |
| --- | --- | --- |
| Qualify | `factory-herdr-core#R6.AC1`, `factory-herdr-core#R6.AC2` | `R1` separates a kept worker and a replaced one from a name conflict in the list, the status, the page and the live samples. Real conflicts keep their text and `taken_by_pane`. |
| Qualify | `factory-status#R6.AC6` | `R1.AC8` decides the line about nobody working from the state that Core reports for a kept worker, although its JSON state is `?`. |
| Qualify | `factory-herdr-core#R5.AC2`, `factory-wait#R6.AC3` | `R1.AC10` adds keep to the conditions that the orchestrator's wait reports once per occurrence. `R1.AC11` makes the loss of a kept or replaced worker visible to a later wait too. The closing line of a wait gives a kept worker as `kept`, not `not asked`. |
| Qualify | `factory-wait#R5.AC2` | `R1.AC14` adds a kept orchestrator to what ends a wait of the assistant, without waiting for the stall limit. |
| Qualify | `factory-herdr-core#R4.AC5` | `R2` gives the full command of an observer. An address alone can mean another terminal on another Core. |
| Preserve | `factory-herdr-core#R1.AC2`, `factory-herdr-core#R3.AC3`, `factory-herdr-core#R3.AC4`, `factory-herdr-core#R3.AC7`, `factory-herdr-core#R4.AC3`, `factory-herdr-core#R5.AC1`, `factory-herdr-core#R5.AC6`, `factory-herdr-core#R6.AC5`, `factory-herdr-core#R7.AC5`, `factory-herdr-core#C2` | Keep every refusal of an unverified terminal, the retirement of a launch whose program has ended, which `R1.AC12` applies to a kept record, the independence from the TUI, the event of an undelivered prompt, the watch rules, the guard on worktrees, and isolated verification. |
| Preserve | `factory-wait#R5.AC6` | A wait of the assistant does not end for a blocked or gone agent, or for a kept worker other than the orchestrator. |
| Preserve | `factory-status#R8.AC5`, `factory-status#R9.AC7`, `factory-status#R10.AC1` | Keep the page read-only and format 1 of the JSON output. |

### What already holds

These criteria, or the named part of them, are already true in version 0.10.0. They are regression guards: a passing check says that the feature broke nothing, not that it works. Where a proof exists, the plan reuses it instead of adding another scratch round.

| Criterion | What holds today | Existing proof to reuse |
| --- | --- | --- |
| `R1.AC4` | A released worker is accepted again. | None. |
| `R1.AC5` | A replaced program is refused. The explanation is wrong today, so that part is new. | The ownership tests of `internal/herdr`, for the refusal only. |
| `R1.AC7` | A `wait` reports a block after a release, and `serve` starts the free time again. `wait` does not, so that part is new. | None. |
| `R1.AC8` | With an idle kept holder the line is there. The new `?` of `R1.AC2` is what could remove it. With a `working` kept holder it is there too, which is wrong, so that part is new. | The proof of `factory-status#R6.AC6`, for a round without a kept worker. |
| `R1.AC11` | A worker that was never kept is reported as ended. So is a kept one, but only by a wait that was running when it ended. | None for a kept or replaced worker. |
| `R1.AC13` | `agents add`, `agents up` and `close --remove-merged` do not accept a finished record that is kept. The explanation is new. `R1.AC11` is what could remove the refusal. | None. |
| `R2.AC4` | A separate terminal that runs an observer has no effect on the round. | None. |
| `R3.AC3` | By reading, the page is an independent process that only reads. | `factory-status#R8.AC5` covers the exit and the free port, and `factory-status#R9.AC7` that requests change no file. Neither has a worker or `serve`: that they go on running needs a new check. |
| `R3.AC4` | By reading, the page does not depend on observers. | None. It needs a new check. |
| `R4.AC1`, `R4.AC2` | No command needs or calls the app. | The proofs of `factory-herdr-core#R1.AC2`. The request for an observer command is the new part of `R4.AC2`. |

## Requirements

### R1 Explain a kept worker and take it back

**User Story:** As the assistant, I want to know that a worker is only kept, so that I do not replace it, stop it or look for a foreign program.

#### Acceptance Criteria

1. `R1.AC1` WHILE a worker is kept, the system SHALL show it in `agents list`, `status` and the dashboard as this round's worker, refused because keep is set on its terminal.
   - Acceptance check: each of the three names the worker, its own address and the cause. A Herdr window pane appears only as an example of what sets keep, never as the established cause. None of them says that the worker is not running, that its name is taken, or that it belongs to someone else. The other workers read as before.
2. `R1.AC2` WHILE a worker is kept, the system SHALL report its state in `status --json` as `?` without `taken_by_pane`.
   - Acceptance check: `herdr` stays true, the top-level keys of format 1 do not change, and the attention list names the cause. The live telemetry sample gives the same `?` as `agent.status`, read from the local spool with no export. A foreign terminal with a worker's name still gives `not running` and `taken_by_pane`.
3. `R1.AC3` IF a command is refused because its target or its caller is a kept worker, THEN the system SHALL name keep as the cause and say how a person releases the worker.
   - Acceptance check: `agents read`, `agents send`, `agents remove --force`, `agents add`, `agents up` and a board command run by the worker each exit 1 with the cause and the release. The text gives both commands as they are under Terms, with the worker's address: `hc keep <address> --off` with the selection of the round's Core, and `herdr-app do terminal.park --terminal <address>` for a worker that has a pane. It says that closing the pane ends the worker and that an agent does not release a worker. Core receives no input, stop or keep request.
4. `R1.AC4` WHEN a kept worker is released, the system SHALL accept it again under its existing registration.
   - Acceptance check: reading, prompting and the worker's own board commands succeed with the same address and launch, and with no new launch. An event recorded while the worker was kept is still in its inbox.
5. `R1.AC5` IF a command or a view meets a replaced worker, THEN the system SHALL say that the program in the worker's terminal is not the one that was registered.
   - Acceptance check: two replacements, with keep on and with keep off. One is a shell. The other is a resumed agent with the same program, arguments, name, address and labels and a new PID. `agents list`, `status` and the refusal of `agents read`, `agents send`, `agents remove` and `agents add` give the worker's own address and this cause. None of them names keep as the cause, offers a release, or says that another terminal took the name. The refusals say how a person lets the round replace it: look at the terminal first, because it can hold the same agent with work in progress, then `hc kill <address>` and `hc rm <address>` on the round's Core, then `agents add`. After these steps `agents add` starts a new launch. The factory itself sends that terminal no input, stop or removal.
6. `R1.AC6` WHEN `serve` or a wait of the assistant observes that a worker is kept, the system SHALL warn once per occurrence with the worker's name and the cause.
   - Acceptance check: repeated observations of the same keep add no warning, and neither does the next wait of the assistant or a restarted `serve`. A keep after an observed release warns again. A release and a new keep that a watch did not see count as the same occurrence for it. No stall alert is raised for the kept worker, and the other workers are still watched. In a wait of the assistant the orchestrator follows `R1.AC14` instead.
7. `R1.AC7` WHEN `serve` or a wait first finds that an occurrence of a keep ended with a release, the system SHALL watch that worker again from that moment.
   - Acceptance check: a block after the release is reported. The free time starts at this first look, so the time spent kept raises no stall alert. This holds in three cases: the same process saw the keep, an earlier wait of the same actor saw it and the release fell between the two waits, and `serve` was restarted in between.
8. `R1.AC8` WHILE a worker is kept, the system SHALL decide the attention line of `factory-status#R6.AC6` from the state that Core reports for that worker.
   - Acceptance check: with an open item and a round that is not held. The holder is kept and `idle` and the other workers are free: `status` shows both the line about nobody working and the one about the kept worker. The holder is kept and `working`, or Core reports no known state for it: only the second. The holder is kept and `idle` and another worker is unknown: only the second, as before.
9. `R1.AC9` IF the prompt for a recorded event is withheld because its recipient is a kept worker, THEN the system SHALL warn that nothing was sent, with the cause, the release and the command that prompts the worker after it.
   - Acceptance check: `assign` to a kept worker records the event and exits 0. Its warning does not suggest that the text may have arrived. It gives one `agents send` command for this worker, to run once after the release. No input reaches Core. After the release the worker finds the event in its inbox, and the given command, run as printed, prompts it. `answer` and `approve` give the same warning. The orchestrator's role allows this one prompt after an assignment, because nothing was sent. A prompt whose reply is lost keeps the present warning and rule.
10. `R1.AC10` WHEN the orchestrator's wait observes that a watched worker is kept, the system SHALL report it once per occurrence and end the wait.
    - Acceptance check: the wait ends well before its limit with the worker's name and `kept`, in the report and in its closing line. A keep that was set while no wait was running is reported by the next wait. A later wait that starts while the worker is still kept does not repeat the report. A keep after an observed release is reported again.
11. `R1.AC11` IF the original program of a registered worker has ended, THEN the system SHALL report the worker as ended, whatever keep says.
    - Acceptance check: a program that exited, one that was killed and one that was replaced, each with keep on and off. `status --json` gives `not running` without `taken_by_pane`, `agents list` does not call the worker kept, and the line about nobody working is there when the others are free. The orchestrator's wait reports `gone` once. It does so when the program ended during the wait, and when it ended between two waits, with and without an earlier report of the keep.
12. `R1.AC12` WHEN `agents remove` is run for an ended worker whose record is kept, the system SHALL remove that record from Core and retire the launch.
    - Acceptance check: with and without `--force`, the only request that changes Core is the removal of that record. `agents add` then starts a new launch. If Core brought the terminal back before the removal, the command exits 1, the launch stays registered and the live program gets no input and no stop. Both orders are driven.
13. `R1.AC13` IF an operation needs the absence of an ended worker whose record is kept, THEN the system SHALL refuse it and name `agents remove` as the next step.
    - Acceptance check: `agents add` and `agents up` exit 1 and start nothing, and `close --remove-merged` keeps the worktrees. Each text gives the worker's name and `agents remove`. After the removal each of them goes on as for a worker that was never kept. An ended worker whose record is not kept is replaced by `agents add` alone, as before.
14. `R1.AC14` WHEN a wait of the assistant observes that the orchestrator is kept, the system SHALL report it once per occurrence and end the wait.
    - Acceptance check: with the orchestrator free and no wait of its own, the assistant's wait ends at once and not at the stall limit, with the orchestrator's name, `kept` and the release. The next wait of the assistant does not repeat it. A held round makes no difference, because a resume could not be delivered either. After the release, the measure of `factory-wait#R5.AC2` starts again.

### R2 Watch a worker without touching it

**User Story:** As an operator, I want a pane that shows a worker, so that I can follow it without typing in it by mistake or taking it from the factory.

#### Acceptance Criteria

1. `R2.AC1` WHEN a person asks the factory how to watch a verified live worker, the system SHALL give one command that opens an observer on that worker's terminal on the round's Core.
   - Acceptance check: run as given from a shell that selects another Core with a terminal at the same address, the command reaches the round's worker and not the other terminal. The same words, executed directly as a program and its arguments without a shell, reach it too, also when the path of the Core's socket contains a space. A window pane runs its program in this way.
2. `R2.AC2` IF the worker is not verified and live, THEN the system SHALL refuse to give an observer command and say why.
   - Acceptance check: a kept, ended, replaced, foreign and unknown worker, and an unreachable Core, each give a reason and no command.
3. `R2.AC3` WHEN the system gives an observer command, the system SHALL select the watch-only attachment of Core as the only operation on the worker's terminal.
   - Acceptance check: the command is `hc attach --observe` with the verified address and the selection of the round's Core, as the stand-in for `hc` receives them. It has no other operation on a terminal. While it prepares the command, the factory sends Core no input, resize, label or keep request. What the attachment does once open is documented by Core and is outside this check.
4. `R2.AC4` WHILE an observer's terminal exists, the system SHALL not count it as a member of the round.
   - Acceptance check: with that terminal live, finished and removed, the list, the status and a prompt to the worker give the same results, and `close` does not name it as a reason to protect worktrees.

### R3 Arrange the window safely

**User Story:** As an operator with the Herdr window open, I want to know which arrangement is safe, so that looking at a round cannot stop it.

#### Acceptance Criteria

1. `R3.AC1` The system SHALL document an arrangement with one observer pane for each worker to watch and the dashboard in a place of its own.
   - Acceptance check: a reader who has only the installed instructions can set up both without giving a worker's terminal a pane. The dashboard is in the browser or in a terminal that is neither a worker's nor an observer's.
2. `R3.AC2` The system SHALL document which actions of the window change a worker's terminal and how to undo them.
   - Acceptance check: the text covers giving the worker a pane, the keep button of a peek, labeling its terminal for a space, typing through an interactive view, the change of size that such a view causes, and closing a worker's pane. It says that the last one ends the worker, that a release does not bring it back, and that the way back is `agents remove` and then `agents add`. It gives the steps for a replaced worker as in `R1.AC5`. It gives both releases as commands, when each applies, and what is not known about a pane that remains after `hc keep --off`. The advice for the state `?` no longer sends the reader only to the availability of Core.
3. `R3.AC3` WHEN the dashboard stops, the system SHALL leave the workers, the observers and `serve` running.
   - Acceptance check: after the dashboard's process ends, the registrations, the live terminals of workers and observers, and the process of `serve` are the same as before.
4. `R3.AC4` WHEN every observer is closed, the system SHALL keep the dashboard's view of the team complete.
   - Acceptance check: the page shows the same workers and states with several observers open and with none.

### R4 Work without a window

**User Story:** As an operator on a server, I want the same round without the Herdr window, so that watching stays a choice.

#### Acceptance Criteria

1. `R4.AC1` WHERE the Herdr window is not installed, the system SHALL run a round with the same results.
   - Acceptance check: start, prompt, hold, resume, removal and close succeed without `herdr-app` on the path, and the instructions do not require an observer or the dashboard.
2. `R4.AC2` WHEN any factory command runs, the system SHALL open no pane and start no observer by itself.
   - Acceptance check: a full scratch round, including a request for an observer command, makes no call to `herdr-app` and creates no terminal besides the registered workers.

## Non-Functional Requirements

- `NFR1` Watching must not put a worker at risk. When the factory cannot tell a kept worker from a replaced program, it treats the terminal as not verified. It starts no replacement while the old terminal can come back. Bridges: `R1.AC3`, `R1.AC5`, `R1.AC9`, `R1.AC12`, `R1.AC13`, `R2.AC2`, `R2.AC3`.
- `NFR2` The checks of this feature run offline with a fake Core and touch no real terminal, window or collector. Both orders of a keep change, or of a recovery, and a competing event are driven explicitly. Bridges: `R1.AC6`, `R1.AC7`, `R1.AC10`, `R1.AC12`, `R1.AC14`, `R2.AC1`, `R4.AC2`.

## Constraints And Dependencies

- `C1` The factory never sets or clears keep on any terminal. A person releases a kept worker. This is an assumed choice, recorded under Terms.
- `C2` The ownership check keeps refusing a live kept terminal for every control and for the identity of a caller. For it only the explanation changes. The one new permission is `R1.AC12`: removing the finished record of the original program, which involves no input and no stop.
- `C3` Core access stays behind `internal/herdr`, with the standard library only. The baseline stays the public API of `hc` 0.1.23.
- `C4` The statements about the window come from the guide of `herdr-app` 0.1.21. Where a later version differs, `keep` as Core reports it decides.

## Out Of Scope

- Opening, arranging or closing panes, tabs or spaces from the factory, and a mod for the Herdr window.
- A new dashboard, or new content on the page beyond the text for a kept worker.
- Accepting a kept terminal as a worker, or releasing one automatically.
- A repository check against a real Core or a real window. The supplementary probe of an open observer is not such a check, and the behavior of the app is not verified. See "What the repository checks do not verify".
