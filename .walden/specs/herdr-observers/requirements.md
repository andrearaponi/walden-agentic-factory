---
walden_schema_version: v1alpha1
status: in-review
approved_at: 
last_modified: 2026-12-22T14:09:37Z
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
| The same, for commands of the new process and a hand-off to it | Its own `inbox` was refused with an ownership error and no cause. `assign` exited 0 and warned that the prompt could not be confirmed, although nothing was sent. |
| A kept terminal whose record was still live, with the registered PID and the reason `signaled`, as during a recovery | `agents list` said `NAME TAKEN by another terminal` with the worker's own address. The next wait of the orchestrator said `nothing new` and `not asked`. After the release the list said the same and `agents remove` was still refused. |
| A launch that was not ready when it was kept, after a dialog at its start or during `agents add` | Refused while kept. After the release it was still `incomplete launch`, and `agents send` said that the worker was not ready. `agents remove` worked. |
| A live record at the worker's address with the reason `spawn_pending`, or without a PID, or with changed factory labels | `agents list` said `NAME TAKEN by another terminal` with the worker's own address, and `status --json` gave that address in `taken_by_pane`. For the record without a PID, the next wait of the orchestrator said `nothing new` and `not asked`. |
| A worker that was kept while it worked, and closed its step during the keep | Its `done` was refused. After the release it was `idle` with its step open and nothing in its inbox. The next wait of the orchestrator reported it only at the stall limit. One prompt was enough for it to close the step. |
| A worker that holds an open step and is `idle`, whose factory label changed or whose record lost its PID | `status` said that nobody was working. A trial that only changed the text and the state `?` for this worker lost that line. With a changed label and a stall limit of one minute, the orchestrator's wait did not report the worker as stalled: it warned `cannot verify` and ended at its limit of 75 seconds with `not asked`. A verified worker was reported after one minute. |
| The same, for a hand-off, its own commands and its replacement | `assign` exited 0 and warned that the prompt could not be confirmed, although nothing was sent. Its own `note` was refused without a cause. `agents remove` and `agents add` were refused. After the terminal was ended and its record removed on the round's Core, `agents add` started a new launch. |
| Core announced the loss of a kept worker to a running wait of the orchestrator | The wait said `gone`, with the PID still in the record and without it. When no wait was running and the record had no PID, the next wait only warned and ended with `not asked`. |
| The orchestrator asked a question, was kept when the answer came, and was then released | The answer was in its inbox and no prompt had reached it. It held no step. The assistant's wait reported it only at the stall limit. `agents list` and `status --json` do not show whether an agent's wait is running, and the log has no trace of a prompt that was not delivered. |
| A blocking question for the operator whose text contains the selection of the Core, with telemetry on | The selection was in the notification log and in the spool with both capture settings, and in the export with `full`. |
| Commands from an ordinary shell with neither `HC_SOCKET` nor `HC_SESSION` | The factory reached the round's Core and verified the workers, without knowing the path of a socket. |
| The program of a kept worker ended between two waits | The next wait of the orchestrator ended with `nothing new` and `not asked`. `status` gave `?`, without the line about nobody working. `agents remove`, with and without `--force`, and `agents add` were refused. A wait that was already running said `gone`. For a worker that was never kept, the next wait said `gone`, and removing and adding worked. |
| A trial that accepts the finished record of the original program although it is kept | `agents remove` worked, and its only request to change Core was the removal of that record. `agents add` worked without a removal too. When the fake Core then brought the old terminal back, two programs of the same worker were live and `agents list` showed `?` for the whole team. The same happened after `agents remove` and `agents add`, when the old terminal was put back after its record had been removed. |
| The orchestrator is kept and has no wait of its own | A wait of the assistant went on to its limit with `nothing new`. Without keep, the same wait ended at the stall limit. |
| `keep` set back to false | The list, prompts and the worker's own commands worked again, without a new launch. |
| An idle holder kept for 30 minutes and then released, in a scratch test of the rules of `wait` | At the release `wait` reported it as stalled for 30 minutes. A next wait that started after the release counted the kept time too. |

`keep` is a flag that any Core client can set. `hc keep <terminal>` sets it and `hc keep <terminal> --off` clears it. Core reports the flag, not who set it or why.

The sources disagree about a recovery. The manual and the schema of `hc` 0.1.23 say that Core uses the resume command that the running program reported (OSC 7577) and starts a shell only without one. The guide inside `herdr-app` 0.1.21 says that a lost terminal gets a shell and that its command is never run again. Either way the process is new. A resumed agent can have the same address, name, labels and program as the worker, so only the process identity tells them apart.

The manual also says when a recovery happens. An ordinary exit and an explicit kill are final. Death by a signal without an exit code is a loss, and Core recovers a kept terminal after a delay. The schema gives a record a reason why its program "ended or is pending", and has separate events for a loss, a restart and an end. So the record of a lost terminal may be live or finished while it waits for its recovery, and neither is always the end of that terminal.

An address such as `t2` belongs to one Core. Two Cores on one machine can both have a `t2`, and `hc` acts on the Core that the shell selects. The window app uses addresses of its own: a terminal of another machine has the name of that machine in front, as in `vps/t3`, and a bare address means the machine of the window. The registered address alone therefore does not name the worker wherever a person runs a command.

With `full` capture, telemetry exports the results of the tool calls of the agents. So a text that a factory command prints to an agent can leave the machine, and so can a question or an alert that repeats it. `factory-herdr-core#R7.AC7` keeps the values that select a Core out of the diagnostics.

### What the repository checks do not verify

These statements come from documentation. The repository checks of this feature stay on the fake Core and prove none of them, because the fake would only repeat what its author wrote.

- `hc attach --observe` neither types nor resizes. The help of `hc` 0.1.23 says "Watch only: never type or resize".
- In the app, `terminal.keep` and the adoption of a terminal labeled `herdr.space` give it a pane and set keep. `terminal.park` removes the pane and clears keep. Closing a pane, or the tab or space that contains it, ends its terminal.
- The app's menu offers "Send back", its name for `terminal.park`, only for a terminal with a parent. The factory starts its workers without one, so a person should not expect that entry. The app's help gives the form `herdr-app do <command> [--arg value ...]` and the command `terminal.park {terminal}`. The command under Terms is put together from these two and was not run. `herdr-app ls` lists the terminals of the open window. That its addresses are the ones `terminal.park` takes was read, not run.
- `hc keep --off` clears keep without ending the program. What a pane does afterwards is not documented, and the app could set keep again.
- Whether Core leaves keep set on a finished record, and whether the record of a terminal that waits for its recovery is live or finished. The criteria cover both.
- Whether the record of a lost terminal still has its PID. If it has none, the worker is not a *lost worker* here but an unverified one (`R1.AC19`). A wait of the orchestrator that is running when Core announces the loss reports it as `gone`. A wait that starts later warns that it cannot verify the worker and does not say that it ended. Then a person has to look.
- Whether `hc kill` ends a terminal that waits for its recovery.
- Whether removing a finished record prevents a recovery that was still due. This is a known limit and no criterion covers it. If the old terminal comes back after `agents remove` and `agents add`, its launch is no longer registered, and two programs with the worker's name can be live. In the fake Core this hid the state of the whole team. A person then ends the old terminal by its address on the round's Core (`R1.AC12`, `R3.AC2`).

A separate, supplementary probe looked at the first statement on 2026-12-22, with the installed `hc` 0.1.23 on macOS, a disposable private Core and a shell program. The observer showed the terminal and passed no typed text. Size, labels, keep and process stayed the same while it was attached, when its own window changed size and after it detached. A normal attachment, as a control, passed the text and changed the size. This agrees with the documentation. The probe ran with keep off, and without a window, an agent or a factory worker. It does not count as the proof of a criterion.

The other statements stay unverified. The probe did not try them.

### Terms

- *Original program*: the process recorded at registration, identified by its PID and creation time. A process that Core started later in the same terminal is not the original program, even when it is the same agent resumed.
- *Kept worker*: a registered launch whose terminal is live, still runs the original program and differs from its registration only because Core reports `keep: true`. The launch may be ready or still incomplete.
- *Ended worker*: a registered launch whose terminal Core reports as finished, with the original program still in its record. Keep does not matter.
- *Lost worker*: a registered launch whose record is live and still names the original program, but gives a reason for the end of that program, such as `signaled` or `holder_lost`. Core may be about to recover it. Keep does not matter. The reason `spawn_pending` is not a loss.
- *Replaced worker*: a registered launch whose terminal still has the factory's labels for this launch but another process in its record, identified by a different PID. Keep may be on or off.
- *Unverified worker*: a registered launch whose terminal is in the answer of Core but fits none of the terms above and does not match its registration, for example because the record has no PID, its labels changed or its reason is `spawn_pending`. A launch whose outcome is still unresolved is not registered yet and stays under `factory-herdr-core#R2.AC7`; `spawn_pending` usually falls there. An unverified state is not evidence that the program ended, that another terminal took the name, or that a replacement is safe.
- *To release* a kept worker: to clear keep without ending its program. A person does it in one of two ways. Without a pane or without the app, with the command for a person `hc keep <address> --off`. If the worker has a pane, with `herdr-app do terminal.park --terminal <address in that window>`, which also removes the pane. That address is the one that `herdr-app ls` lists in that window for the terminal with the worker's name, with the name of the machine in front when the Core is on another machine. After either one, `agents list` no longer shows the worker as kept.
- *Command for a person*: a complete `hc` command that the factory prepares for a person, to look at, release, end or remove a terminal. `R1.AC16` and `R1.AC18` apply to all of them.
- *Selection* of a Core: the values that make `hc` reach that Core, such as a socket path, a session name or the folders they depend on.
- *Local reference*: what every other text gives instead of a command for a person: the path of the local file that holds it, or the factory command that writes that file and answers with its path. The path is relative to the factory folder, because an absolute one can contain the home folder, which can be part of the selection. A local reference contains names and addresses, but no selection.
- *Occurrence* of a keep: it starts when a watch first finds a worker kept and ends when the same watch finds it verified and not kept, ended, lost, replaced or registered with a new launch. A Core that does not answer neither starts nor ends one. There are three watches: the waits of the orchestrator, the waits of the assistant, and `serve`. Each remembers its occurrences from one wait to the next and across a restart.
- *Observer*: a separate program attached to a worker's terminal in the watch-only mode of Core. It can run in any terminal, a pane of the window included.
- *Dashboard*: the read-only page of `factory view`.

<!-- assumed: a new feature with Qualify declarations, not a revision of factory-herdr-core. The ownership rule does not change, and approved texts and proofs stay as they are (source: the impact table of factory-herdr-core) -->
<!-- assumed: a kept terminal stays refused instead of being tolerated. After a loss Core puts a new process at the same address, a shell or a resumed agent, and a prompt sent between the check and the delivery would reach it (source: factory-herdr-core api-notes.md, "Launch and delivery"; R3.AC4; hc 0.1.23 manual, "hc keep") -->
<!-- assumed: the factory never changes keep (C1). The request asks only to leave ownership, input and size alone, so this is a choice. The alternative, a release command run by the assistant, would undo a flag that a person or their window set, could leave a pane whose closing ends the worker, and could be undone by the app. A person needs one command, and the factory prepares it. A release command can be added later without changing the other criteria -->
<!-- assumed: a kept worker is reported to the orchestrator like a block, an error or a loss, and ends its wait. The orchestrator cannot hand it work, and a warning alone would be read only when the wait ends, up to an hour later. A wait of the assistant only warns about a worker, as it already does not end for a block or a loss (source: factory-wait R5.AC6). It ends for a kept orchestrator, because then every command of the orchestrator is refused and nobody else is woken (source: factory-wait R5.AC2) -->
<!-- assumed: an unverified worker gets a warning and does not end a wait, as today. The state can pass by itself, for example while a record has no PID yet, and it proves neither an end nor a keep. The warning is repeated by every wait while the state lasts, so it needs no stored occurrence -->
<!-- assumed: the factory does not record a prompt that was not confirmed. Its sender has the warning, and the recipient's screen can be read once it is verified again. If neither settles it, nothing is sent and the stall limit reports the agent as before. A record on the board would be a new event for a rare case -->
<!-- assumed: no wait ends for a release by itself. The orchestrator asks the operator for the release with a question, which ends the wait of the assistant, and the recorded answer ends the wait of the orchestrator. Both rules exist, so no new event is needed (source: factory-wait R2.AC1) -->
<!-- assumed: the commands for a person go to a private local file and nowhere else. Printing them would be shorter for the reader, but the reader of most factory output is an agent, and its tool results leave the machine with full capture (source: factory-herdr-core R7.AC7; agent-session-tracing R6.AC3) -->
<!-- assumed: the factory gives the command of the app only as a form, without a registered address. It cannot know which window shows the worker, nor how that window names the machine of the Core -->
<!-- assumed: an ended worker whose record is still kept is replaced in two steps, `agents remove` and then `agents add`. Core can bring such a terminal back after a loss, so starting a replacement next to it could leave two agents at work in the same worktree. The reason that Core gives for the end is not used to skip the first step (source: hc 0.1.23 manual, "hc keep"; the trial above) -->
<!-- assumed: the factory gives the command of an observer and does not open panes, because layouts in the window are out of scope for the Core runtime (source: factory-herdr-core R1.AC2 and Out Of Scope) -->
<!-- assumed: the existing page of `factory view` is the dashboard. No second one is built (source: factory-status R8 to R10) -->

### Impact On Existing Contracts

| Operation | Existing contract | Proposed effect |
| --- | --- | --- |
| Qualify | `factory-herdr-core#R6.AC1`, `factory-herdr-core#R6.AC2` | `R1` separates every state of the worker's own terminal from a name conflict in the list, the status, the page and the live samples. Real conflicts keep their text and `taken_by_pane`. |
| Qualify | `factory-status#R6.AC6` | `R1.AC8` decides the line about nobody working from the state that Core reports for a kept or unverified worker, although its JSON state is `?`. For such a worker the line does not say that nothing waits on the operator. |
| Qualify | `factory-herdr-core#R5.AC2`, `factory-wait#R6.AC3` | `R1.AC10` adds keep to the conditions that the orchestrator's wait reports once per occurrence. `R1.AC11` makes the end of a kept, lost or replaced worker visible to a later wait too. The closing line of a wait gives a kept worker as `kept`, not `not asked`. `R1.AC19` changes no report: what Core announces to a running wait is reported as today, with or without a PID, and a wait that only finds an unverified record warns. |
| Qualify | `factory-wait#R5.AC2` | `R1.AC14` adds a kept orchestrator to what ends a wait of the assistant, without waiting for the stall limit. |
| Qualify | `factory-herdr-core#R4.AC5` | `R2` gives the full command of an observer. An address alone can mean another terminal on another Core. |
| Preserve | `factory-herdr-core#R1.AC2`, `factory-herdr-core#R3.AC3`, `factory-herdr-core#R3.AC4`, `factory-herdr-core#R3.AC7`, `factory-herdr-core#R4.AC2`, `factory-herdr-core#R4.AC3`, `factory-herdr-core#R5.AC1`, `factory-herdr-core#R5.AC6`, `factory-herdr-core#R6.AC5`, `factory-herdr-core#R7.AC5`, `factory-herdr-core#C2` | Keep every refusal of an unverified terminal, the retirement of a launch whose program has ended, which `R1.AC12` applies to a kept record, the independence from the TUI, the rule that a worker which has never been ready gets no work, the event of an undelivered prompt, the watch rules, the guard on worktrees, and isolated verification. |
| Preserve | `factory-wait#R2.AC1`, `factory-wait#R5.AC6` | A question ends the wait of the assistant and its answer ends the wait of the orchestrator. A wait of the assistant does not end for a blocked or gone agent, or for a kept worker other than the orchestrator. |
| Preserve | `factory-herdr-core#R7.AC7` | No new text carries a selection to a board, an alert, the spool or an export. `R1.AC18` proves it for the texts of this feature. |
| Preserve | `factory-status#R8.AC5`, `factory-status#R9.AC7`, `factory-status#R10.AC1` | Keep the page read-only and format 1 of the JSON output. |

### What already holds

These criteria, or the named part of them, are already true in version 0.10.0. They are regression guards: a passing check says that the feature broke nothing, not that it works. Where a proof exists, the plan reuses it instead of adding another scratch round.

| Criterion | What holds today | Existing proof to reuse |
| --- | --- | --- |
| `R1.AC4` | A released worker is accepted again. | None. |
| `R1.AC5` | A replaced program is refused. The explanation is wrong today, so that part is new. | The ownership tests of `internal/herdr`, for the refusal only. |
| `R1.AC7` | A `wait` reports a block after a release, and `serve` starts the free time again. `wait` does not, so that part is new. | None. |
| `R1.AC8` | With an idle kept or unverified holder the line is there. The new `?` of `R1.AC2` and `R1.AC19` is what could remove it. With a `working` kept holder it is there too, which is wrong, so that part is new. | The proof of `factory-status#R6.AC6`, for a round without a kept or unverified worker. |
| `R1.AC11` | A worker that was never kept is reported as ended. So is a kept one, but only by a wait that was running when it ended. | None for a kept, lost or replaced worker. |
| `R1.AC13` | `agents add`, `agents up` and `close --remove-merged` do not accept a finished record that is kept. The explanation is new. `R1.AC11` is what could remove the refusal. | None. |
| `R1.AC15` | A lost worker is refused. The explanation is wrong today, so that part is new. | The `recovery` case of the ownership tests of `internal/herdr`, for the refusal only. |
| `R1.AC18` | The diagnostics of today's commands carry no selection. The texts of this feature are new. | The proof of `factory-herdr-core#R7.AC7`, which asks no question and prepares no command. |
| `R1.AC19` | An unverified worker is refused, a wait warns once about it, and a running wait of the orchestrator reports a loss that Core announces. The explanations are wrong or missing today, so that part is new. | The ownership tests of `internal/herdr`, for the refusal only. |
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
   - Acceptance check: `agents read`, `agents send`, `agents remove --force`, `agents add`, `agents up` and a board command run by the worker each exit 1 with the cause and the release. So does an `agents add` whose new terminal is kept before it is ready. The text gives both ways of Terms: the local reference to the command that releases this worker, and the form for a worker that has a pane, which says where to read the address and contains no registered one. It says that closing the pane, or the tab or space that contains it, ends the worker, and that an agent does not release a worker. Core receives no input, stop or keep request.
4. `R1.AC4` WHEN a kept worker is released, the system SHALL accept it again under its existing registration.
   - Acceptance check: for a launch that was ready, reading, prompting and the worker's own board commands succeed with the same address and launch, and with no new launch. An event recorded while the worker was kept is still in its inbox. A launch that was not ready stays incomplete, as without keep: it gets no work, and `agents remove` and then `agents add` replace it. For such a launch the texts of `R1.AC3` and `R1.AC9` give this way on, and no prompt to send after the release.
5. `R1.AC5` IF a command or a view meets a replaced worker, THEN the system SHALL say that the program in the worker's terminal is not the one that was registered.
   - Acceptance check: two replacements, with keep on and with keep off. One is a shell. The other is a resumed agent with the same program, arguments, name, address and labels and a new PID. `agents list`, `status` and the refusal of `agents read`, `agents send`, `agents remove`, `agents add` and `agents up` give the worker's own address and this cause. A board command run by the resumed agent is refused with the same cause, and tells it to stop and change nothing until a person decides. `assign` to the worker, and `answer` or `approve` when it is the orchestrator, record the event, exit 0 and say that nothing was sent, with the same cause. No text names keep as the cause, offers a release, or says that another terminal took the name. The refusals of the `agents` commands say how a person lets the round replace the worker, with the local reference to three commands: look with `hc attach --observe`, because the terminal can hold the same agent with work in progress, then `hc kill` and `hc rm`. Then the assistant runs `agents add`. After these steps `agents add` starts a new launch. The factory itself sends that terminal no input, stop or removal.
6. `R1.AC6` WHEN `serve` or a wait of the assistant observes that a worker is kept, the system SHALL warn once per occurrence with the worker's name and the cause.
   - Acceptance check: repeated observations of the same keep add no warning, and neither does the next wait of the assistant or a restarted `serve`. A keep after an observed release warns again. A release and a new keep that a watch did not see count as the same occurrence for it. No stall alert is raised for the kept worker, and the other workers are still watched. In a wait of the assistant the orchestrator follows `R1.AC14` instead.
7. `R1.AC7` WHEN `serve` or a wait first finds that an occurrence of a keep ended with a release, the system SHALL watch that worker again from that moment.
   - Acceptance check: a block after the release is reported. The free time starts at this first look, so the time spent kept raises no stall alert. This holds in three cases: the same process saw the keep, an earlier wait of the same actor saw it and the release fell between the two waits, and `serve` was restarted in between.
8. `R1.AC8` WHILE a worker is kept or unverified, the system SHALL decide the attention line of `factory-status#R6.AC6` from the state that Core reports for that worker.
   - Acceptance check: with an open item and a round that is not held, once with a kept holder and once with an unverified one. The holder is `idle` and the other workers are free: `status` shows both the line about nobody working and the one about this worker. The first says that a person has to release it, or to look at its terminal, and not that nothing waits on the operator. It does not advise to prompt an orchestrator that is kept or unverified. With an open blocking question it counts the questions as before. The holder is `working`, or Core reports no known state for it: only the second line. The holder is `idle` and another worker has the state `unknown`: only the second, as before.
9. `R1.AC9` IF the prompt for a recorded event is withheld because its recipient is a kept worker, THEN the system SHALL warn that nothing was sent, with the cause, the release and the command that prompts the worker after it.
   - Acceptance check: `assign` to a kept worker records the event and exits 0. Its warning does not suggest that the text may have arrived. It gives one `agents send` command for this worker, to run once after the release and the look of `R1.AC17`. No input reaches Core. After the release the worker finds the event in its inbox, and the given command, run as printed, prompts it. `answer` and `approve` give the same warning for a kept orchestrator, with the command that prompts the orchestrator. The orchestrator's role allows this one prompt after an assignment, because nothing was sent. A prompt whose reply is lost keeps the present warning and rule.
10. `R1.AC10` WHEN the orchestrator's wait observes that a watched worker is kept, the system SHALL report it with the release once per occurrence and end the wait.
    - Acceptance check: the wait ends well before its limit. The report has the worker's name, `kept` and the local reference to the release, and says that a person does it. The closing line gives `kept` too. A keep that was set while no wait was running is reported by the next wait. A later wait that starts while the worker is still kept does not repeat the report. A keep after an observed release is reported again.
11. `R1.AC11` IF the original program of a registered worker has ended, THEN the system SHALL report the worker as ended, whatever keep says.
    - Acceptance check: a program that exited, one that was killed, one that is lost and one that was replaced, each with keep on and off. `status --json` gives `not running` without `taken_by_pane`, `agents list` does not call the worker kept, and the line about nobody working is there when the others are free. The orchestrator's wait reports `gone` once. It does so when the program ended during the wait, and when it ended between two waits, with and without an earlier report of the keep. A lost worker that Core then brings back as a new process is not reported a second time. A record without the PID of the original program follows `R1.AC19`.
12. `R1.AC12` WHEN `agents remove` is run for an ended worker whose record is kept, the system SHALL remove that record from Core and retire the launch.
    - Acceptance check: with and without `--force`, the only request that changes Core is the removal of that record. `agents add` then starts a new launch. If Core brought the terminal back before the removal, the command exits 1, the launch stays registered and the live program gets no input and no stop. Both orders are driven. The output of a removal names the old address and gives the local reference to the commands that look at that terminal and end it if it comes back later. They stay available although the launch is retired.
13. `R1.AC13` IF an operation needs the absence of an ended worker whose record is kept, THEN the system SHALL refuse it and name `agents remove` as the next step.
    - Acceptance check: `agents add` and `agents up` exit 1 and start nothing, and `close --remove-merged` keeps the worktrees. Each text gives the worker's name and `agents remove`. After the removal each of them goes on as for a worker that was never kept. An ended worker whose record is not kept is replaced by `agents add` alone, as before.
14. `R1.AC14` WHEN a wait of the assistant observes that the orchestrator is kept, the system SHALL report it once per occurrence and end the wait.
    - Acceptance check: with the orchestrator free and no wait of its own, the assistant's wait ends at once and not at the stall limit, with the orchestrator's name, `kept` and the local reference to the release. The next wait of the assistant does not repeat it. A held round makes no difference, because a resume could not be delivered either. After the release the assistant follows `R1.AC17` and does not leave the orchestrator to the stall limit. The measure of `factory-wait#R5.AC2` starts again.
15. `R1.AC15` IF an operation needs a lost worker or its absence, THEN the system SHALL refuse it and say that the program was lost and that Core may bring its terminal back.
    - Acceptance check: a live record with the registered PID and a loss reason, with keep on and off. `agents read`, `agents send`, `agents remove`, `agents add` and `agents up` exit 1, and `close --remove-merged` keeps the worktrees. `assign`, and `answer` or `approve` when it is the orchestrator, record the event, exit 0 and say that nothing was sent. `agents list`, `status` and these texts give the worker's own address and this cause. None offers a release or says that another terminal took the name. They say to look at `agents list` again, and that a person can end the terminal with the steps of `R1.AC5` if the state lasts. Once Core reports the terminal as finished, removed or running another process, the worker is treated as ended, gone or replaced.
16. `R1.AC16` WHEN the system prepares a command for a person, the system SHALL include the selection of the round's Core in that command.
    - Acceptance check: the commands that look, release, end and remove (`hc attach --observe`, `hc keep --off`, `hc kill`, `hc rm`). Each is prepared in four places: an ordinary shell with neither `HC_SOCKET` nor `HC_SESSION`, a shell with one of them, and a terminal of the round's Core. Each is then run as written from a shell that sets both variables, and the markers of a Core terminal, for another Core with a terminal at the same address. It reaches the terminal of the round, and the other Core receives no request. The same words, executed directly as a program and its arguments without a shell, do the same, also when a path contains a space. The text says to run them on the machine and account of the factory. Before it hands out a command, the system reaches a Core with exactly that selection and compares its identity with the registered one. If that Core does not answer or is another one, the system gives the reason and no command.
17. `R1.AC17` The system SHALL tell the orchestrator and the assistant, in their instructions, how a kept or unverified worker gets from the report back to work.
    - Acceptance check: the orchestrator's role has a rule for `kept`. It assigns nothing new to that worker, releases nothing itself, and asks the operator one question with the local reference to the release, blocking when an open item needs that worker. For a worker that could not be verified it looks at `agents list` again. If the state lasts, it does the same with the local reference to the steps of `R1.AC5`. The assistant's instructions say to bring the reference to the operator. They say to answer the question as soon as the operator decides: after a release, once `agents list` no longer shows the worker as kept, and at once for any other decision. In a scratch round these steps wake each side: the question ends the assistant's wait and the answer ends the orchestrator's. A kept or unverified orchestrator can ask nothing, so the assistant brings its reference to the operator without a question.
    - When `agents list` shows the worker as verified again, the orchestrator looks before it acts: the step and its holder on the board, the registration and state in `agents list`, and whether an earlier prompt was left unconfirmed. If the worker is free, still holds its open step and no delivery is uncertain, it gets one prompt to read its board and inbox and to go on with that step or close it. This covers a withheld prompt and a closing command that was refused, and is one prompt for both. In every other case the orchestrator sends nothing: it does not assign the step again, repeat an uncertain prompt or answer a dialog.
    - The assistant looks in the same way at an orchestrator that is verified again. An orchestrator normally holds no step, so its condition is only that it is free and no delivery to it is uncertain. It gets one prompt to read its inbox, act on it and start its wait. If its wait already runs, its role says to act and start no other.
    - For both, a prompt that was delivered after the return, such as the one of a new `answer`, counts as this one prompt. While the round is held, the prompt waits for the resume. An unconfirmed prompt is found in the warning of the command that sent it. A sender that no longer has that output reads the terminal with `agents read`. If the screen does not settle it, the delivery stays uncertain, nothing is sent, and the stall limit reports the agent as before.
    - One scratch round drives both. A worker whose `done` was refused while it was kept closes its step after its one prompt. An orchestrator that was kept while a question was answered reads the answer in its inbox and starts its wait after its one prompt. With an unconfirmed prompt to either, no further prompt is sent.
18. `R1.AC18` WHEN the system prepares a command for a person, the system SHALL write it only to a local file that no other account can read.
    - Acceptance check: with unique markers in the selection, telemetry on and each capture setting, one round goes through a keep, a loss, a replacement, an unverified worker, a removal, a request for an observer and a question with its alert. The markers are in the files for the person. They are in no output of a factory command, `status`, page or wait, in no board event or view, in no alert or notification log, and in no record of the spool or of its export to a local mock collector. The factory folder of this check lies outside the marked folders, because other texts name that folder. The instructions tell agents to pass on the path and not the content.
19. `R1.AC19` IF a command or a view meets an unverified worker, THEN the system SHALL say that its terminal could not be verified.
    - Acceptance check: a registered launch with a live record without a PID, one with changed factory labels and one with the reason `spawn_pending`, each with keep on and off. `agents list`, `status`, the page and the refusals give the worker's own address and this cause. `status --json` gives `?` without `taken_by_pane`. None of them says that the worker is kept, lost, replaced or ended, or that another terminal took the name. With an idle unverified holder and an open item, `status` shows both lines of `R1.AC8`.
    - `agents read`, `agents send`, `agents remove`, `agents add` and `agents up` are refused, `close --remove-merged` keeps the worktrees, and Core receives no input, stop or removal. `assign`, and `answer` or `approve` when the worker is the orchestrator, record the event, exit 0 and say that nothing was sent. A board command run in that terminal is refused with this cause, writes nothing, and tells the agent to leave its work as it is until its terminal is verified again or a person decides. The refusals of the `agents` commands say to look at `agents list` again. If the state lasts, a person looks at the terminal and decides whether to end it, with the steps of `R1.AC5`. No text calls a replacement safe before that look. After those steps `agents add` starts a new launch.
    - A wait that finds such a record warns once for each worker, does not report `gone` and goes on. The next wait warns again while the state lasts. `serve` warns once for each launch while it runs. An earlier warning about a keep does not replace this one. When Core announces to a running wait of the orchestrator that the program was lost, ended or restarted, that wait reports `gone` as today, also when the record has no PID. Both orders are driven: the loss during a wait, and the loss between two waits.
    - When the record matches the registration again, the worker is accepted, and `R1.AC17` says how it gets back to work.

### R2 Watch a worker without touching it

**User Story:** As an operator, I want a pane that shows a worker, so that I can follow it without typing in it by mistake or taking it from the factory.

#### Acceptance Criteria

1. `R2.AC1` WHEN a person asks the factory how to watch a verified live worker, the system SHALL give one command that opens an observer on that worker's terminal on the round's Core.
   - Acceptance check: the command is given for each live state of a verified worker, `unknown` included. The answer to the request is the path of the file that holds it, and the command passes the check of `R1.AC16`. A window pane runs its program without a shell, so that part of the check covers it.
2. `R2.AC2` IF the worker is not verified and live, THEN the system SHALL refuse to give an observer command and say why.
   - Acceptance check: a kept, ended, lost, unverified and foreign worker, a name that is not registered, and an unreachable Core each give a reason and no observer command for the worker. A kept worker gets the release of `R1.AC3`, and a replaced one the steps of `R1.AC5`. A lost or unverified one gets the advice to look at `agents list` again and, if the state lasts, the same steps. The first of these looks at the terminal, and the text does not present that terminal as the worker.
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
   - Acceptance check: the text covers giving the worker a pane, the keep button of a peek, labeling its terminal for a space, typing through an interactive view, the change of size that such a view causes, and closing a worker's pane or the tab or space that contains it. It says that the last one ends the worker, that a release does not bring it back, and that the way back is `agents remove` and then `agents add`. It gives the steps for a replaced worker as in `R1.AC5`, also for one that stays lost or unverified, and for an old terminal that comes back after `agents remove`: what `agents list` then shows and how a person ends that terminal. A documented `hc` command says that the factory prepares the full one and how to ask for it. It gives both releases, when each applies, and what is not known about a pane that remains after `hc keep --off`. The advice for the state `?` no longer sends the reader only to the availability of Core.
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

- `NFR1` Watching must not put a worker at risk. When the factory cannot tell a kept worker from a replaced program, it treats the terminal as not verified. It starts no replacement while the old terminal still has a live record or a finished one that is kept. A command for a person does not reach another Core, and its selection does not leave the machine. Bridges: `R1.AC3`, `R1.AC5`, `R1.AC9`, `R1.AC12`, `R1.AC13`, `R1.AC15`, `R1.AC16`, `R1.AC18`, `R1.AC19`, `R2.AC2`, `R2.AC3`.
- `NFR2` The checks of this feature run offline with a fake Core and touch no real terminal, window or collector. Both orders of a keep change, or of a recovery, and a competing event are driven explicitly. Bridges: `R1.AC6`, `R1.AC7`, `R1.AC10`, `R1.AC12`, `R1.AC14`, `R1.AC15`, `R1.AC16`, `R1.AC18`, `R1.AC19`, `R2.AC1`, `R4.AC2`.

## Constraints And Dependencies

- `C1` The factory never sets or clears keep on any terminal. A person releases a kept worker. This is an assumed choice, recorded under Terms.
- `C2` The ownership check keeps refusing a live kept terminal for every control and for the identity of a caller. For it only the explanation changes. The one new permission is `R1.AC12`: removing the finished record of the original program, which involves no input and no stop.
- `C3` Core access stays behind `internal/herdr`, with the standard library only. The baseline stays the public API of `hc` 0.1.23.
- `C4` The statements about the window come from the guide of `herdr-app` 0.1.21. Where a later version differs, `keep` as Core reports it decides.

## Out Of Scope

- Opening, arranging or closing panes, tabs or spaces from the factory, and a mod for the Herdr window.
- A new dashboard, or new content on the page beyond the texts for the states of `R1`.
- Accepting a kept terminal as a worker, or releasing one automatically.
- A repository check against a real Core or a real window. The supplementary probe of an open observer is not such a check, and the behavior of the app is not verified. See "What the repository checks do not verify".
