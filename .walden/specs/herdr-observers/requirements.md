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

The refusal is right and stays. What is missing is a correct explanation, a way back, and a way to watch that does not cause the problem. This feature adds those three things. A round without a window works as before.

### What was reproduced

On version 0.10.0, in a scratch round with an isolated fake Core. Another client set `keep` on a worker's terminal, as `terminal.keep` does. No real Core, window or model took part.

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
| A new process in the same terminal, with the same program, name and labels | Refused, with keep on and with keep off. |
| `keep` set back to false | The list, prompts and the worker's own commands worked again, without a new launch. |
| An idle holder kept for 30 minutes and then released, in a scratch test of the rules of `wait` | At the moment of the release `wait` reported it as stalled for 30 minutes. |

`keep` is a flag that any Core client can set. `hc keep <terminal>` sets it and `hc keep <terminal> --off` clears it. Core reports the flag, not who set it or why.

The sources disagree about a recovery. The manual and the schema of `hc` 0.1.23 say that Core uses the resume command that the running program reported (OSC 7577) and starts a shell only without one. The guide inside `herdr-app` 0.1.21 says that a lost terminal gets a shell and that its command is never run again. Either way the process is new. A resumed agent can have the same address, name, labels and program as the worker, so only the process identity tells them apart.

### What the repository checks do not verify

These statements come from documentation. The repository checks of this feature stay on the fake Core and prove none of them, because the fake would only repeat what its author wrote.

- `hc attach --observe` neither types nor resizes. The help of `hc` 0.1.23 says "Watch only: never type or resize".
- In the app, `terminal.keep` and the adoption of a terminal labeled `herdr.space` give it a pane and set keep. `terminal.park` removes the pane and clears keep. Closing a pane ends its terminal.
- The app's menu offers "Send back", its name for `terminal.park`, only for a terminal with a parent. The factory starts its workers without one, so a person should not expect that entry.
- `hc keep --off` clears keep without ending the program. What a pane does afterwards is not documented, and the app could set keep again.

The first statement gets a separate, supplementary probe: the installed `hc`, a disposable private Core and shell programs, with no window, agent or model. It looks at whether the observer shows the terminal, sends no input, leaves size, labels and keep unchanged, and leaves the program running when it detaches. Its result was not available when this text was written, so nothing here relies on it. It does not count as the proof of a criterion. If it contradicts the documentation, `R2` goes back to review before the design relies on it.

The other statements stay unverified whatever the probe shows. They concern the app, or a release with `hc keep --off`, which the probe does not plan to try.

### Terms

- *Original program*: the process recorded at registration, identified by its PID and creation time. A process that Core started later in the same terminal is not the original program, even when it is the same agent resumed.
- *Kept worker*: a registered launch whose terminal still runs the original program and differs from its registration only because Core reports `keep: true`.
- *To release* a kept worker: to clear keep without ending its program. If the worker has a pane, a person runs `terminal.park` in the app, which also removes the pane. Without a pane or without the app, a person runs `hc keep <address> --off` on the round's Core.
- *Observer*: a separate program attached to a worker's terminal in the watch-only mode of Core. It can run in any terminal, a pane of the window included.
- *Dashboard*: the read-only page of `factory view`.

<!-- assumed: a new feature with Qualify declarations, not a revision of factory-herdr-core. The ownership rule does not change, and approved texts and proofs stay as they are (source: the impact table of factory-herdr-core) -->
<!-- assumed: a kept terminal stays refused instead of being tolerated. After a loss Core puts a new process at the same address, a shell or a resumed agent, and a prompt sent between the check and the delivery would reach it (source: factory-herdr-core api-notes.md, "Launch and delivery"; R3.AC4; hc 0.1.23 manual, "hc keep") -->
<!-- assumed: the factory never changes keep (C1). The request asks only to leave ownership, input and size alone, so this is a choice. The alternative, a release command run by the assistant, would undo a flag that a person or their window set, could leave a pane whose closing ends the worker, and could be undone by the app. A person needs one command, and the factory prints it. A release command can be added later without changing the other criteria -->
<!-- assumed: a kept worker is reported to the orchestrator like a block, an error or a loss, and ends its wait. The orchestrator cannot hand it work, and a warning alone would be read only when the wait ends, up to an hour later. A wait of the assistant only warns, as it already does for a block or a loss (source: factory-wait R5.AC6) -->
<!-- assumed: the factory gives the command of an observer and does not open panes, because layouts in the window are out of scope for the Core runtime (source: factory-herdr-core R1.AC2 and Out Of Scope) -->
<!-- assumed: the existing page of `factory view` is the dashboard. No second one is built (source: factory-status R8 to R10) -->

### Impact On Existing Contracts

| Operation | Existing contract | Proposed effect |
| --- | --- | --- |
| Qualify | `factory-herdr-core#R6.AC1`, `factory-herdr-core#R6.AC2` | `R1` separates a kept worker from a name conflict in the list, the status, the page and the live samples. Real conflicts keep their text and `taken_by_pane`. |
| Qualify | `factory-status#R6.AC6` | `R1.AC8` keeps the line about nobody working when a worker is kept. A kept worker counts as working only while Core reports it `working`, although its JSON state is `?`. |
| Qualify | `factory-herdr-core#R5.AC2`, `factory-wait#R6.AC3` | `R1.AC10` adds keep to the conditions that the orchestrator's wait reports once per occurrence. The closing line of a wait gives such a worker as `kept`, not `not asked`. |
| Qualify | `factory-herdr-core#R4.AC5` | `R2` gives the full command of an observer. An address alone can mean another terminal on another Core. |
| Preserve | `factory-herdr-core#R1.AC2`, `factory-herdr-core#R3.AC3`, `factory-herdr-core#R3.AC4`, `factory-herdr-core#R3.AC7`, `factory-herdr-core#R4.AC3`, `factory-herdr-core#R5.AC1`, `factory-herdr-core#R5.AC6`, `factory-herdr-core#R6.AC5`, `factory-herdr-core#R7.AC5`, `factory-herdr-core#C2` | Keep every refusal of an unverified terminal, the independence from the TUI, the event of an undelivered prompt, the watch rules, the guard on worktrees, and isolated verification. |
| Preserve | `factory-wait#R5.AC6` | A wait of the assistant does not end for the state of a worker. |
| Preserve | `factory-status#R8.AC5`, `factory-status#R9.AC7`, `factory-status#R10.AC1` | Keep the page read-only and format 1 of the JSON output. |

### What already holds

These criteria, or the named part of them, are already true in version 0.10.0. They are regression guards: a passing check says that the feature broke nothing, not that it works. Where a proof exists, the plan reuses it instead of adding another scratch round.

| Criterion | What holds today | Existing proof to reuse |
| --- | --- | --- |
| `R1.AC4` | A released worker is accepted again. | None. |
| `R1.AC5` | A replaced program is refused. The new risk is that the new explanation covers it. | The ownership tests of `internal/herdr`, for the refusal only. |
| `R1.AC7` | A `wait` reports a block after a release. By reading, `serve` already starts the free time again. In `wait` it does not, so that part is new. | None. |
| `R1.AC8` | With an idle kept holder the line is there. The new `?` of `R1.AC2` is what could remove it. With a `working` kept holder it is there too, which is wrong, so that part is new. | The proof of `factory-status#R6.AC6`, for a round without a kept worker. |
| `R2.AC4` | A separate terminal that runs an observer has no effect on the round. | None. |
| `R3.AC3`, `R3.AC4` | The page is an independent reader. | The proof of `factory-status#R8.AC5` for the shutdown, `factory-status#R9.AC7` for the read-only page. |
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
   - Acceptance check: `agents read`, `agents send`, `agents remove --force`, `agents add`, `agents up` and a board command run by the worker each exit 1 with the cause and the release. The text gives `hc keep <address> --off` with the selection of the round's Core, and `terminal.park` for a worker that has a pane. It says that closing the pane ends the worker and that an agent does not release a worker. Core receives no input, stop or keep request.
4. `R1.AC4` WHEN a kept worker is released, the system SHALL accept it again under its existing registration.
   - Acceptance check: reading, prompting and the worker's own board commands succeed with the same address and launch, and with no new launch. An event recorded while the worker was kept is still in its inbox.
5. `R1.AC5` IF the original program of a registered terminal was replaced, THEN the system SHALL refuse that terminal without describing it as a kept worker or offering a release.
   - Acceptance check: two replacements are refused with keep on and with keep off. One is a shell. The other is a resumed agent with the same program, arguments, name, address and labels and a new PID. Neither text names keep as the cause.
6. `R1.AC6` WHEN `serve` or a wait of the assistant observes that a worker became kept, the system SHALL warn once per occurrence with the worker's name and the cause.
   - Acceptance check: repeated observations of the same keep add no warning. A keep after an observed release warns again. A release and a new keep that no watch saw count as the same occurrence. No stall alert is raised for the kept worker, and the other workers are still watched.
7. `R1.AC7` WHEN a running `serve` or `wait` observes the release of a kept worker, the system SHALL watch that worker again from that moment.
   - Acceptance check: a block after the release is reported by the same process. The free time starts at the release in both, so the time spent kept raises no stall alert.
8. `R1.AC8` WHILE an item is open in a round that is not held and Core reports no worker of the round as `working`, the system SHALL keep the attention line of `factory-status#R6.AC6` when a worker is kept.
   - Acceptance check: with the holder kept and `idle` and the other workers free, `status` shows both the line about nobody working and the one about the kept worker. With the holder kept and `working`, only the second. A worker whose state is unknown for another reason suppresses the first line as before.
9. `R1.AC9` IF the prompt for a recorded event is withheld because its recipient is a kept worker, THEN the system SHALL warn that nothing was sent, with the cause and the release.
   - Acceptance check: `assign` to a kept worker records the event and exits 0. Its warning does not suggest that the text may have arrived. No input reaches Core, and the worker finds the event in its inbox after the release. `answer` and `approve` give the same warning. A prompt whose reply is lost keeps the present warning.
10. `R1.AC10` WHEN the orchestrator's wait observes that a watched worker became kept, the system SHALL report it once per occurrence and end the wait.
    - Acceptance check: the wait ends well before its limit with the worker's name and `kept`, in the report and in its closing line. A later wait that starts while the worker is still kept does not repeat the report. A keep after an observed release is reported again.

### R2 Watch a worker without touching it

**User Story:** As an operator, I want a pane that shows a worker, so that I can follow it without typing in it by mistake or taking it from the factory.

#### Acceptance Criteria

1. `R2.AC1` WHEN a person asks the factory how to watch a verified live worker, the system SHALL give one command that opens an observer on that worker's terminal on the round's Core.
   - Acceptance check: run as given from a shell that selects another Core with a terminal at the same address, the command reaches the round's worker and not the other terminal. The same command works as the program of a window pane.
2. `R2.AC2` IF the worker is not verified and live, THEN the system SHALL refuse to give an observer command and say why.
   - Acceptance check: a kept, stopped, foreign and unknown worker, and an unreachable Core, each give a reason and no command.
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
   - Acceptance check: the text covers giving the worker a pane, the keep button of a peek, labeling its terminal for a space, typing through an interactive view, the change of size that such a view causes, and closing a worker's pane. It says that the last one ends the worker and cannot be undone by a release. It gives both releases, when each applies, and what is not known about a pane that remains after `hc keep --off`. The advice for the state `?` no longer sends the reader only to the availability of Core.
3. `R3.AC3` WHEN the dashboard stops, the system SHALL leave the workers, the observers and `serve` running.
   - Acceptance check: after the dashboard's process ends, the registrations, the live terminals and the service are the same as before.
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

- `NFR1` Watching must not put a worker at risk. When the factory cannot tell a kept worker from a replaced program, it treats the terminal as not verified. Bridges: `R1.AC3`, `R1.AC5`, `R1.AC9`, `R2.AC2`, `R2.AC3`.
- `NFR2` The checks of this feature run offline with a fake Core and touch no real terminal, window or collector. Both orders of a keep change and a competing event are driven explicitly. Bridges: `R1.AC6`, `R1.AC7`, `R1.AC10`, `R2.AC1`, `R4.AC2`.

## Constraints And Dependencies

- `C1` The factory never sets or clears keep on any terminal. A person releases a kept worker. This is an assumed choice, recorded under Terms.
- `C2` The ownership check keeps refusing a kept terminal for every control and for the identity of a caller. Only the explanation changes.
- `C3` Core access stays behind `internal/herdr`, with the standard library only. The baseline stays the public API of `hc` 0.1.23.
- `C4` The statements about the window come from the guide of `herdr-app` 0.1.21. Where a later version differs, `keep` as Core reports it decides.

## Out Of Scope

- Opening, arranging or closing panes, tabs or spaces from the factory, and a mod for the Herdr window.
- A new dashboard, or new content on the page beyond the text for a kept worker.
- Accepting a kept terminal as a worker, or releasing one automatically.
- A repository check against a real Core or a real window. What an open observer does to a real terminal is left to the supplementary probe, and the behavior of the app is not verified. See "What the repository checks do not verify".
