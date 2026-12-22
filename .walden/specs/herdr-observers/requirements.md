---
walden_schema_version: v1alpha1
status: in-review
approved_at: 
last_modified: 2026-12-22T10:17:16Z
approved_fingerprint: 
---

# Requirements Document

## Introduction

An operator who uses the Herdr window wants to see the workers there. The direct way is to give a worker's terminal a pane. Herdr then marks that terminal as kept, so that Core restarts a shell in it after a loss. The factory refuses a kept terminal, because the program at that address can change without the address changing. The worker goes on running, but the round can no longer read it, prompt it or accept its commands.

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
| The same, in `serve` | One warning, `cannot verify Core worker`, without the cause. |
| `keep` set back to false | The list, prompts and the worker's own commands worked again, without a new launch. |

The link between a pane and `keep` comes from the guide inside `herdr-app` 0.1.21 and the command list it prints, not from a live window. `terminal.keep` and the adoption of a terminal labeled `herdr.space` give it a pane and enable keep. `terminal.park` removes the pane and disables keep. Closing a pane ends its terminal. The schema of `hc` 0.1.23 describes `observe` as "Watch only: never type or resize".

### Terms

- *Kept worker*: a registered launch whose terminal still runs the original program and differs from its registration only because Core reports `keep: true`. A terminal whose program was replaced is not a kept worker, whatever its name and address.
- *To release* a kept worker: to set keep back to false without ending its program.
- *Observer*: a separate program attached to a worker's terminal in the watch-only mode of Core. It can run in any terminal, a pane of the window included.
- *Dashboard*: the read-only page of `factory view`.

<!-- assumed: a new feature with Qualify declarations, not a revision of factory-herdr-core. The ownership rule does not change, and approved texts and proofs stay as they are (source: the impact table of factory-herdr-core) -->
<!-- assumed: a kept terminal stays refused instead of being tolerated. After a loss Core puts a shell at the same address, and a prompt sent between the check and the delivery would reach that shell (source: factory-herdr-core api-notes.md, "Launch and delivery"; R3.AC4) -->
<!-- assumed: the factory gives the command of an observer and does not open panes, because layouts in the window are out of scope for the Core runtime (source: factory-herdr-core R1.AC2 and Out Of Scope) -->
<!-- assumed: the existing page of `factory view` is the dashboard. No second one is built (source: factory-status R8 to R10) -->

### Impact On Existing Contracts

| Operation | Existing contract | Proposed effect |
| --- | --- | --- |
| Qualify | `factory-herdr-core#R6.AC1`, `factory-herdr-core#R6.AC2` | `R1` separates a kept worker from a name conflict in the list, the status, the page and the live samples. Real conflicts keep their text and `taken_by_pane`. |
| Qualify | `factory-herdr-core#R4.AC5` | `R2` gives the full command of an observer. An address alone can mean another terminal on another Core. |
| Preserve | `factory-herdr-core#R1.AC2`, `factory-herdr-core#R3.AC3`, `factory-herdr-core#R3.AC4`, `factory-herdr-core#R3.AC7`, `factory-herdr-core#R5.AC1`, `factory-herdr-core#R5.AC6`, `factory-herdr-core#R6.AC5`, `factory-herdr-core#R7.AC5`, `factory-herdr-core#C2` | Keep every refusal of an unverified terminal, the independence from the TUI, the watch rules, the guard on worktrees, and isolated verification. |
| Preserve | `factory-status#R8.AC5`, `factory-status#R9.AC7`, `factory-status#R10.AC1` | Keep the page read-only and format 1 of the JSON output. |

## Requirements

### R1 Explain a kept worker and take it back

**User Story:** As the assistant, I want to know that a worker is only kept by a window, so that I do not replace it, stop it or look for a foreign program.

#### Acceptance Criteria

1. `R1.AC1` WHILE a worker is kept, the system SHALL show it in `agents list`, `status` and the dashboard as this round's worker, kept by a window.
   - Acceptance check: each of the three names the worker, its own address and the cause. None says that it is not running, that its name is taken, or that it belongs to someone else. The other workers read as before.
2. `R1.AC2` WHILE a worker is kept, the system SHALL report its state in `status --json` as `?` without `taken_by_pane`.
   - Acceptance check: `herdr` stays true, the top-level keys of format 1 do not change, and the attention list names the cause. A foreign terminal with a worker's name still gives `not running` and `taken_by_pane`.
3. `R1.AC3` IF a command is refused because its target or its caller is a kept worker, THEN the system SHALL name keep as the cause and say how to release the worker.
   - Acceptance check: `agents read`, `agents send`, `agents remove --force`, `agents add` and a board command run by the worker each exit 1 with the cause and the release. The text says that closing the pane would end the worker. Core receives no input, stop or keep request.
4. `R1.AC4` WHEN a kept worker is released, the system SHALL accept it again under its existing registration.
   - Acceptance check: reading, prompting and the worker's own board commands succeed with the same address and launch, and with no new launch. An event recorded while the worker was kept is still in its inbox.
5. `R1.AC5` IF the original program of a registered terminal was replaced, THEN the system SHALL refuse that terminal without describing it as a kept worker or offering a release.
   - Acceptance check: a recovered shell with the same name, address and labels is refused, both with keep on and with keep off.
6. `R1.AC6` WHEN `serve` or the orchestrator's `wait` observes that a worker became kept, the system SHALL warn once with the worker's name and the cause.
   - Acceptance check: repeated observations add no warning, no stall alert is raised for that worker, and the other workers are still watched.
7. `R1.AC7` WHEN a running `serve` or `wait` observes the release of a kept worker, the system SHALL watch that worker again.
   - Acceptance check: a block after the release is reported by the same `wait`. In `serve` the free time starts from the release, so the time spent kept raises no stall alert.

### R2 Watch a worker without touching it

**User Story:** As an operator, I want a pane that shows a worker, so that I can follow it without typing in it by mistake or taking it from the factory.

#### Acceptance Criteria

1. `R2.AC1` WHEN a person asks the factory how to watch a verified live worker, the system SHALL give one command that opens an observer on that worker's terminal on the round's Core.
   - Acceptance check: run as given from a shell that selects another Core with a terminal at the same address, the command reaches the round's worker and not the other terminal. The same command works as the program of a window pane.
2. `R2.AC2` IF the worker is not verified and live, THEN the system SHALL refuse to give an observer command and say why.
   - Acceptance check: a kept, stopped, foreign and unknown worker, and an unreachable Core, each give a reason and no command.
3. `R2.AC3` WHILE an observer is open, the system SHALL leave the worker's terminal without input, a change of size, a label or keep from that observer.
   - Acceptance check: the only request for the worker's terminal that the given command makes is a watch-only attachment. The terminal's record has the same size, labels and keep value before, during and after it, and the worker can still take a prompt.
4. `R2.AC4` WHEN an observer or its pane is closed, the system SHALL leave the worker running and registered.
   - Acceptance check: after the observer's own terminal is stopped, the worker has the same address and launch and accepts a prompt. An observer never counts as a member of the team or as a reason to protect worktrees at close.

### R3 Arrange the window safely

**User Story:** As an operator with the Herdr window open, I want to know which arrangement is safe, so that looking at a round cannot stop it.

#### Acceptance Criteria

1. `R3.AC1` The system SHALL document an arrangement with one observer pane for each worker to watch and the dashboard in a place of its own.
   - Acceptance check: a reader who has only the installed instructions can set up both without giving a worker's terminal a pane. The dashboard is in the browser or in a terminal that is neither a worker's nor an observer's.
2. `R3.AC2` The system SHALL document which actions of the window change a worker's terminal and how to undo them.
   - Acceptance check: the text covers giving the worker a pane, labeling its terminal for a space, typing through an interactive view, and closing a worker's pane. It says that the last one ends the worker and cannot be undone by a release.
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

- `NFR1` Watching must not put a worker at risk. When the factory cannot tell a kept worker from a replaced program, it treats the terminal as not verified. Bridges: `R1.AC3`, `R1.AC5`, `R2.AC2`, `R2.AC3`.
- `NFR2` The checks of this feature run offline with a fake Core and touch no real terminal or window. Both orders of a keep change and a competing event are driven explicitly. Bridges: `R1.AC6`, `R1.AC7`, `R2.AC1`, `R4.AC2`.

## Constraints And Dependencies

- `C1` The factory never sets or clears keep on any terminal. A person releases a kept worker.
- `C2` The ownership check keeps refusing a kept terminal for every control and for the identity of a caller. Only the explanation changes.
- `C3` Core access stays behind `internal/herdr`, with the standard library only. The baseline stays the public API of `hc` 0.1.23.
- `C4` The statements about the window come from the guide of `herdr-app` 0.1.21. Where a later version differs, `keep` as Core reports it decides.

## Out Of Scope

- Opening, arranging or closing panes, tabs or spaces from the factory, and a mod for the Herdr window.
- A new dashboard, or new content on the page beyond the text for a kept worker.
- Accepting a kept terminal as a worker, or releasing one automatically.
- A check against a real Core or a real window. What `--observe` guarantees is taken from the Core contract.
