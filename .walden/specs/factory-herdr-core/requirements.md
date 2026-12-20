---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-19T15:23:59Z
last_modified: 2026-12-19T15:23:59Z
approved_fingerprint: sha256:8716aeef0d7e1b7b5764d5baa41800aa78e8c2c801f6f956f1532cb89b9625af
---

# Requirements Document

## Introduction

Run a factory round on Herdr Core (`hc`) without the Herdr TUI. An operator can start the team from a shell, inspect a worker, leave, and return to the same round. The board still records who owns each step. A terminal that finishes a turn does not close a step.

The [API observations](api-notes.md) cover the released Core API and the results of an isolated probe. Core creates terminals, not tabs or panes. A live terminal need not have a ready agent. Its name can pass to another program.

<!-- assumed: replace the TUI for new rounds rather than maintain two live runtimes (source: the migration request and the per-round binary in factory-setup R2). -->
<!-- assumed: retain access to each agent through Core without requiring a graphical window (source: the Core and App manuals in api-notes.md). -->

In this document:

- A *registration* is the round's durable record of a launch. It distinguishes the round, the selected Core instance, the full agent name, and the local terminal address. A name, a round title, or a terminal address alone does not identify a launch.
- An *owned terminal* matches its registration and the launch's round identity on that core. A remote terminal, another launch with the same name, and a replacement shell are not the registered agent.
- *Ready* means the intended interactive agent currently reports `idle` or `done` through OSC 7501. *Free* has the same two states. `working`, `blocked`, `error`, and `unknown` are not free. A missing root status is `unknown`. A confirmed end or loss of the registered program is `gone`. Failure to reach Core is not evidence of an exit.
- A *confirmed work prompt* has a successful submission reply with `started: true`. This confirms activity, not completion of the assignment. Control commands such as `/new` need no model turn.
- A *legacy registration* is a TUI pane row in `state/panes.tsv`. The previous round keeps its own copy of `bin/factory`. A new round can use the same product templates after the usual product update and review.

### Impact On Existing Contracts

The changes apply to Core rounds. Unlisted board, role, cursor, locking, product, and reporting rules stay in force. The references below identify the statements that change, not entire features to retire.

| Operation | Existing contract | Proposed effect |
| --- | --- | --- |
| Qualify | `factory-setup#R2.AC1`, `factory-setup#R2.AC4`, `factory-setup#R2.AC6`, `factory-setup#R7.AC4` | `R1` changes the launch instructions and protects rounds with TUI registrations. A legacy tab label has no layout effect. |
| Qualify | `factory-agents#R1.AC3`, `factory-agents#R1.AC5`, `factory-agents#NFR3` | `R1` and `R2` retain validation and argument expansion but reject reserved names and run the CLI directly in a terminal. |
| Supersede | `factory-agents#R3.AC1`, `factory-agents#R3.AC2`, `factory-agents#R3.AC3`, `factory-agents#R3.AC4`, `factory-agents#R3.AC5`, `factory-agents#R3.AC6`, `factory-agents#R3.AC7`, `factory-agents#R3.AC8` | `R1` and `R2` replace pane allocation, pre-start pane writes, and fixed start retries with checked launches and readiness. |
| Qualify | `factory-agents#R4.AC1`, `factory-agents#R4.AC3`, `factory-agents#R4.AC5`, `factory-agents#R6.AC7`, `factory-agents#R7.AC4` | `R1` to `R3` keep prefix resolution, row edits, and detached startup without a TUI environment. |
| Supersede | `factory-agents#R4.AC4`, `factory-agents#R4.AC6`, `factory-agents#R4.AC7`, `factory-agents#R4.AC8`, `factory-agents#R5.AC1`, `factory-agents#R5.AC2`, `factory-agents#R5.AC3`, `factory-agents#R5.AC4`, `factory-agents#C2`, `factory-agents#C3` | `R1` to `R3` and `R6` replace the TUI client, dry run, pane file, removal, and listing rules. |
| Supersede | `factory-commands#R1.AC1`, `factory-commands#R1.AC2`, `factory-commands#R1.AC6`, `factory-commands#R1.AC7`, `factory-commands#NFR5` | `R3` distinguishes callers by terminal and round. An uncertain worker does not become the assistant. |
| Qualify | `factory-commands#C3`, `factory-commands#R10.AC1`, `factory-commands#R10.AC2`, `factory-commands#R10.AC3`, `factory-commands#R10.AC5`, `factory-commands#R10.AC7`, `factory-checks#R1.AC4`, `factory-wait#R7.AC5`, `factory-wait#R10.AC2`, `factory-serve#R1.AC5` | `R3` and `R4` change the identity and delivery checks, not the recipients, approval rights, or order of log writes. |
| Supersede | `factory-wait#C3`, `factory-wait#R4.AC8`, `factory-serve#R3.AC7`, `factory-serve#R3.AC8`, `factory-serve#R3.AC9`, `factory-serve#R3.AC13`, `factory-serve#R3.AC14`, `factory-serve#R3.AC15`, `factory-serve#R3.AC16`, `factory-serve#R3.AC17`, `factory-serve#R3.AC18`, `factory-serve#NFR6` | `R5` replaces status waits and retries for preallocated panes with snapshots and changes for registered terminals. |
| Qualify | `factory-wait#C4`, `factory-wait#R4.AC6`, `factory-wait#R4.AC13`, `factory-wait#R6.AC1`, `factory-wait#R6.AC3`, `factory-wait#R10.AC4`, `factory-wait#NFR2`, `factory-serve#C3`, `factory-serve#R1.AC4`, `factory-serve#R3.AC4`, `factory-serve#R3.AC10` | `R5` changes the source of observations and their identity. The independent log watch and shutdown rules remain. |
| Supersede | `factory-status#R2.AC1`, `factory-status#R2.AC2`, `factory-status#R2.AC3`, `factory-status#R2.AC4`, `factory-status#R2.AC5` | `R6` distinguishes terminal state, agent status, name conflicts, and unavailability. |
| Qualify | `factory-status#C3`, `factory-status#R10.AC3`, `factory-close#C1`, `factory-close#R4.AC4`, `factory-close#R4.AC5`, `factory-close#R4.AC6`, `factory-close#R6.AC6`, `factory-close#R6.AC7` | `R6` uses registrations for the views, removal guard, and cost warning. |
| Supersede | `factory-commands#R10.AC4`, `factory-worktree#R5.AC1`, `factory-worktree#C2` | `R6` replaces TUI notifications with the existing local notification channels. |
| Qualify | `factory-worktree#R5.AC2`, `factory-worktree#R5.AC3`, `factory-worktree#R6.AC1`, `factory-serve#R5.AC5`, `script-event-hooks#R7.AC4` | `R6` keeps silent mode, logging, delivery fallback, and channel reporting without a TUI attempt. |
| Qualify | `factory-agents#R6.AC2`, `factory-agents#R6.AC3`, `factory-agents#R6.AC4`, `factory-lock#R2.AC3`, `factory-lock#R7.AC2`, `factory-lock#R7.AC3`, `script-event-hooks#R3.AC17`, `script-event-hooks#R3.AC18`, `script-event-hooks#R8.AC2`, `agent-session-tracing#R2.AC10` | `R7` attributes calls to terminals and retains the existing lock files and telemetry keys. |
| Qualify | `agent-session-tracing#R13.AC2`, `agent-session-tracing#R17.AC1`, `tool-efficiency#R2.AC4` | `R7` recognizes Core commands and dispatches as well as historical TUI calls. |

## Requirements

### R1 Prepare a round without a TUI

**User Story:** As the assistant, I want to check the team before it starts, so that I can catch a mistake before a round costs money.

#### Acceptance Criteria

1. `R1.AC1` WHEN an operator prepares a new round, the system SHALL give a complete Core workflow in the installation guide, skill, references, and generated round files.
   - Acceptance check: the default orchestrator uses the `herdr-core` skill. The instructions cover `hc`, status support, the operator's OK, launch, inspection, hold, resume, and removal without a TUI command, integration install, or graphical window.
2. `R1.AC2` WHEN the assistant runs a live team command from a shell or an ordinary Core terminal, the system SHALL use the selected local Core independently of the TUI environment.
   - Acceptance check: the same team works with `HERDR_ENV`, `HERDR_WORKSPACE_ID`, and `HERDR_PANE_ID` unset or misleading. No call reaches `herdr` or `herdr-app`.
3. `R1.AC3` IF `up` has no enabled rows, a selected row fails the team, role, argument, settings, or skill checks, or a requested name resembles a reserved Core address, THEN the system SHALL refuse the launch before contacting Core or changing the round.
   - Acceptance check: an empty selection, a bad final row, and a reserved name such as `t7` each produce an error naming the problem, no launch, and no new settings or registrations.
4. `R1.AC4` WHEN `agents up` or `agents add` runs with `--dry-run`, the system SHALL show the intended terminal names, folder, argument boundaries, and whether live names were checked, without starting agents or changing the round.
   - Acceptance check: a valid offline preview reports unchecked names. A preview inside Core checks names and refuses on a live conflict. Neither starts a program in Core, writes settings, emits telemetry, or starts `serve`.
5. `R1.AC5` IF the selected Core is missing, incompatible, or cannot confirm the local live set, THEN the system SHALL refuse a live team change with a diagnostic before changing any team member.
   - Acceptance check: a missing `hc`, incompatible protocol, malformed reply, and timeout each leave the existing team and registrations intact. No failed listing counts as an empty list.
6. `R1.AC6` IF a round has legacy registrations, THEN the system SHALL refuse to replace its binary with `init --update-scripts` or manage its team with Core.
   - Acceptance check: the diagnostic directs the operator to finish with the original binary. The old binary, pane rows, board, and running programs remain intact.

### R2 Start and scale the team

**User Story:** As the assistant, I want one persistent terminal per agent, so that I can inspect or restore a worker without starting the team twice.

#### Acceptance Criteria

1. `R2.AC1` IF any requested name is already live locally, THEN the system SHALL refuse `up` or `add` before launching any row.
   - Acceptance check: the message distinguishes an existing member from a foreign program and gives its address. A finished record or a remote namesake alone does not block a local launch.
2. `R2.AC2` WHEN a live `up` or `add` passes its checks, the system SHALL start each selected CLI interactively in its own named local terminal in the round folder.
   - Acceptance check: `up` starts only enabled rows in file order. `add` starts only its target. pi and Claude Code receive the expanded arguments, role option, and filtered skills or settings exactly once. Spaces, a literal dollar sign, and a Core template with the CLI's name do not change the program or its arguments.
3. `R2.AC3` WHEN the launching terminal exits, the system SHALL leave the round's workers running independently of it.
   - Acceptance check: the same addresses remain inspectable after the launcher ends. A worker exit sends no automatic input to the launcher's conversation.
4. `R2.AC4` WHEN Core assigns an address, the system SHALL durably register that launch before sending any factory input to it.
   - Acceptance check: a second process can identify the launch before the first prompt. Other registrations survive a partial start. A confirmed dead entry can be replaced without taking over a namesake.
5. `R2.AC5` WHEN a registered agent whose arguments omitted `{role_file}` first becomes ready, the system SHALL submit its fallback role prompt once.
   - Acceptance check: no input precedes the first ready report. A row that already received the role argument gets no fallback. Startup succeeds only when the agent is ready and any required fallback was confirmed. The success line names the agent, role, and address.
6. `R2.AC6` IF a launch fails, the program exits or reports `blocked` or `error` before readiness, or readiness takes over 180 seconds, THEN the system SHALL refuse the start with the agent name, cause, and any assigned address.
   - Acceptance check: a spawn failure, unconfirmed fallback, or silent live terminal at the deadline returns exit 1. A dialog receives no input. A surviving terminal remains identifiable for inspection and removal. A failed `up` starts no new `serve`.
7. `R2.AC7` IF a launch outcome is uncertain or its registration cannot be saved, THEN the system SHALL block a second launch of that member until it can account for the first.
   - Acceptance check: dropping the reply after creation, losing a name race, and failing the local write never create a duplicate or adopt a foreign terminal. The operator can locate any surviving launch or see what remains unknown.
8. `R2.AC8` WHEN `agents add` enables a row or copies one with `--like`, the system SHALL write the team edit only after successful startup.
   - Acceptance check: short and prefixed names select the same row. A failed launch leaves `team.tsv` byte-identical. A successful clone preserves skills, role, and arguments.
9. `R2.AC9` WHEN `agents up` finishes starting the team, the system SHALL start or reuse one detached `factory serve` for that round on the same Core.
   - Acceptance check: the list precedes the existing `serve` result with telemetry on or off. The detached watcher does not inherit the caller's worker identity. A failure to start it still warns without losing the team.

### R3 Identify callers and remove only owned agents

**User Story:** As an operator running several rounds, I want a name or address collision to have no effect on another round.

#### Acceptance Criteria

1. `R3.AC1` WHEN an agent runs a role-checked command, the system SHALL identify its actor from the current launch and `HC_TERMINAL_ID` using the role in `team.tsv`.
   - Acceptance check: the event actor, approval rights, help on refusal, and wait cursor belong to the registered worker. The worker cannot use `--by operator` or control `serve`.
2. `R3.AC2` WHEN a caller without a worker identity runs outside Core or in a confirmed non-worker terminal, the system SHALL retain the assistant's existing permissions.
   - Acceptance check: the assistant can answer for the operator without occupying an agent terminal. An ordinary shell is not a worker merely because Core lists it.
3. `R3.AC3` IF a worker belongs to another round, has a stale or incomplete registration, or cannot establish its identity, THEN the system SHALL refuse a role-checked command without granting assistant rights.
   - Acceptance check: a worker before registration, a removed worker, and another round's `t1` cannot append, approve, control `serve`, or consume another actor's cursor. A failed identity check refuses within 10 seconds and names the cause.
4. `R3.AC4` IF a target cannot be verified as the owned terminal, THEN the system SHALL withhold all control of that target.
   - Acceptance check: a reused name, wrong core, foreign round, remote address, and recovered shell receive no screen read, input, kill, or removal, even on `agents remove --force`.
5. `R3.AC5` IF a recorded agent is working and `--force` is absent, THEN `agents remove` SHALL refuse the removal without changing the team or terminal.
   - Acceptance check: a working agent stays registered and live. No team edit or termination request occurs.
6. `R3.AC6` WHEN `agents remove` validates the team and finds an owned live terminal that is not working or has explicit `--force`, the system SHALL stop only that terminal.
   - Acceptance check: an idle worker and a working worker with `--force` each stop. A malformed team or an unregistered name causes a refusal before any termination request.
7. `R3.AC7` WHEN removal confirms the registered program has ended or is already gone, the system SHALL retire the launch from the team.
   - Acceptance check: the registration and any owned finished record are gone. The matching row is disabled. A foreign namesake stays live with a warning. An unconfirmed stop retains the registration and the original row for recovery.

### R4 Deliver work and operator instructions

**User Story:** As the orchestrator, I want a prompt to reach the intended worker without losing the board event or answering a dialog.

#### Acceptance Criteria

1. `R4.AC1` WHEN an assignment, answer, or approval calls for a prompt, the system SHALL submit the existing message to the registered recipient under the existing cursor rules.
   - Acceptance check: submission follows the log unlock. A running recipient wait gets the event instead of the prompt. A confirmed work prompt suppresses the event in the next inbox and wait.
2. `R4.AC2` IF the agent is blocked, in error, has unknown status, or has never been ready, THEN the system SHALL withhold automated work and role prompts.
   - Acceptance check: a permission dialog receives neither text nor keys. No send forces input. An already recorded assignment remains available to its recipient.
3. `R4.AC3` IF Core refuses a work prompt, returns no evidence of activity, or gives no reply within 10 seconds, THEN the system SHALL warn without treating the event as delivered or resending the prompt automatically.
   - Acceptance check: the command keeps its successful append and exit code. A failed or lost reply, `started: false`, and an absent `started` leave the event readable. None triggers a second submission or a claim that work started.
4. `R4.AC4` WHEN the assistant or orchestrator sends a CLI control command to an owned, ready agent, the system SHALL deliver the command as literal input.
   - Acceptance check: `/new`, `/name <name>`, `/clear`, and `/usage` begin with `/` at the receiver, even when the sender also reports agent status. They need no global configuration change or new model turn.
5. `R4.AC5` WHEN the assistant or orchestrator inspects an owned terminal, the system SHALL provide its current screen without submitting input or presenting incomplete history as complete.
   - Acceptance check: an operator can inspect a block and attach to the reported address. Reading a working agent sends no scroll keys.
6. `R4.AC6` WHEN the assistant sends a start, hold, or resume instruction, the system SHALL address it to the verified recipient in this round.
   - Acceptance check: the initial instruction reaches the ready orchestrator. Hold can reach a working agent. Resume reaches the new launch after a replacement, never its predecessor. These messages do not create board events.

### R5 Watch status changes without polling

**User Story:** As the orchestrator, I want to notice a worker that needs help even if the worker was idle when my wait began.

#### Acceptance Criteria

1. `R5.AC1` WHEN `wait` or `serve` watches agents, the system SHALL follow an initial status snapshot and subsequent changes without polling terminal status.
   - Acceptance check: a long idle interval causes no repeated list, get, or immediate wait calls. A transition during startup is visible in the snapshot or stream. `inbox` starts no watch.
2. `R5.AC2` WHEN the orchestrator's wait observes a new block, error, or loss, the system SHALL report the affected member and condition once per occurrence.
   - Acceptance check: repeated snapshots do not repeat reports. A new observed block after recovery reports again even at the same turn. A normal turn end by itself does not wake the orchestrator.
3. `R5.AC3` WHILE a worker is free, the system SHALL preserve the existing per-step stall and orchestrator no-wait measures across observations of the same free spell.
   - Acceptance check: `done` followed by `idle` keeps the measure. `idle` followed by `done`, intervening work, unknown status, a new launch, or resume starts a fresh measure. A heartbeat never restarts a timer.
4. `R5.AC4` WHEN the set of registered launches changes during `serve`, the system SHALL follow the current launches without carrying observations over from removed ones.
   - Acceptance check: both event-before-registration and registration-before-event orders lead to one active watch. A late event for a former worker neither changes the new worker's state nor produces a stall alert.
5. `R5.AC5` WHEN Core supplies a replacement snapshot after missed events or a watch starts again, the system SHALL reconcile current registrations against that snapshot.
   - Acceptance check: changes older than the replacement snapshot cannot undo it. A fresh stream with lower sequence numbers works. The same free spell causes no duplicate alert across a watcher restart.
6. `R5.AC6` IF a watch fails, THEN the system SHALL warn and suspend the affected observations without stopping independent factory work.
   - Acceptance check: stale free status triggers no alert. Unaffected watches, board events, limits, question and merge alerts, and enabled exports continue. A failed watch does not reconnect for the same registration during that invocation.
7. `R5.AC7` WHEN a wait ends or `serve` stops, the system SHALL release the subscriptions and child processes it started without ending team terminals.
   - Acceptance check: normal completion, deadline, `SIGINT`, and `SIGTERM` leave no watch process or held watch lock. The same team can still receive work.

### R6 Show status, notify the operator, and close safely

**User Story:** As the operator, I want to tell a stopped worker from a connection problem before I remove worktrees.

#### Acceptance Criteria

1. `R6.AC1` WHEN `agents list` reads the team, the system SHALL show each row in order with its name, role, CLI, terminal address if recorded, and state.
   - Acceptance check: active, disabled, absent, unknown, and name-taken rows are distinct. A conflicting address is not presented as a terminal to control.
2. `R6.AC2` WHEN Core is reachable, the system SHALL report the same owned agent states in `status`, `status --json`, `view`, and live telemetry samples.
   - Acceptance check: format 1 retains `herdr` as the availability flag and `taken_by_pane` for a conflicting terminal address. Absent agents are `not running`. `blocked` and `error` draw attention. No view shows a foreign agent as working for this round.
3. `R6.AC3` IF Core is unavailable, returns invalid data, or does not answer within 10 seconds, THEN the system SHALL show unavailable live state without losing the board view.
   - Acceptance check: `herdr` is false, live states are `?`, and items, questions, and pending assistant hand-offs are still readable. No failed lookup becomes a report that everyone stopped.
4. `R6.AC4` WHEN the factory needs to alert the operator, the system SHALL use local notification delivery without sending input to any terminal.
   - Acceptance check: a blocking operator question names its number and round. The existing desktop and bell fallbacks, silent mode, log, and `serve` deduplication work without `herdr notification show`. The instructions require no duplicate manual notification for that question.
5. `R6.AC5` IF any recorded launch is live or its absence cannot be confirmed within the existing 20-second bound, THEN `close --remove-merged` SHALL preserve the worktrees and explain why.
   - Acceptance check: live, unresolved, unreadable, wrong-core, and legacy registrations all protect the worktrees. A single live check also supplies the existing Claude Code cost warnings. With no registrations, `close` makes no Core call.
6. `R6.AC6` WHEN `close` shuts down the round's watcher, the system SHALL leave Core and its terminals alone.
   - Acceptance check: closing stops the round's `serve`, not the Core server or any worker. Confirmed absence still allows the existing merged-worktree checks.

### R7 Preserve attribution and isolated verification

**User Story:** As a maintainer, I want historical and new rounds to remain comparable without needing a live team to read a report or run tests.

#### Acceptance Criteria

1. `R7.AC1` WHILE telemetry is enabled, the system SHALL attribute lifecycle, lock, and session records to the registered worker using the existing telemetry keys.
   - Acceptance check: `agent.pane` carries the Core address when available. A failed launch without an address invents none. The shared lock format still identifies a same-round holder without a Core call. Foreign holders stay unattributed.
2. `R7.AC2` WHEN the session reader encounters a Core command or a historical TUI command, the system SHALL classify it under the existing `herdr` command kind with the existing precedence.
   - Acceptance check: `tools` and exported tool spans agree. Text that mentions a command without running it does not count as a dispatch.
3. `R7.AC3` WHEN a recorded dispatch matches a receiving session, the system SHALL preserve the link between the sending tool call and the receiving session for both forms of dispatch.
   - Acceptance check: an owned Core dispatch and a historical `herdr agent prompt` link to the right agent in the matching time window. Reused names, unrelated text, and compaction summaries do not create spurious links.
4. `R7.AC4` WHEN an offline report runs, the system SHALL read the round without contacting either runtime.
   - Acceptance check: `costs`, `tools`, and `rework` read historical and new sessions without `hc` or `herdr` on the path.
5. `R7.AC5` WHEN the repository tests or `verify-factory` exercise the migrated runtime, the system SHALL isolate the exercise from the operator's machine state.
   - Acceptance check: a scratch lifecycle, hand-off, watch failure, and shutdown use a fake Core even with ambient Core and TUI variables. The exercise touches no real terminal, desktop notifier, shared lock, or remote collector.
6. `R7.AC6` WHILE telemetry is disabled, the system SHALL run the team without telemetry side effects.
   - Acceptance check: a launch, a watch, a notification, and a removal produce no telemetry files or export requests.
7. `R7.AC7` WHILE telemetry is enabled, the system SHALL exclude terminal screens, drafts, and Core environment values from runtime diagnostics sent to the collector.
   - Acceptance check: unique markers in those inputs appear in neither the diagnostic spool records nor their exports.

## Non-Functional Requirements

- `NFR1` Round isolation takes precedence over a name match. Core addresses are local to one instance. The caller guard prevents mistakes, not deliberate forgery by another process under the same account. Bridges: `R2.AC7`, `R3.AC3`, `R3.AC4`, `R6.AC5`.
- `NFR2` A slow or unavailable Core must not block the board indefinitely. The existing limits for prompts, status, and cleanup remain in force. Bridges: `R4.AC3`, `R5.AC6`, `R5.AC7`, `R6.AC3`, `R6.AC5`.
- `NFR3` Time-dependent checks use controlled clocks and force both orders of competing events. Default tests run offline on Linux and macOS. Bridges: `R2.AC6`, `R5.AC4`, `R5.AC5`, `R7.AC5`.
- `NFR4` The migration adds no telemetry content by default. Screen text, drafts, and the Core environment are not diagnostic attributes. Bridges: `R4.AC5`, `R7.AC1`, `R7.AC6`, `R7.AC7`.

## Constraints And Dependencies

- `C1` The compatibility baseline is the public Herdr Core generation 1 API observed in `hc` 0.1.23. No private socket protocol, server state file, or screen scraping supplies agent status.
- `C2` All runtime access to Core stays behind `internal/herdr`. The Go runtime uses only the standard library. Existing platform, test isolation, and portability rules apply.
- `C3` `board/events.jsonl` remains the authority for assignments, decisions, and completion. Core events never replace board events. The `team.tsv` columns, per-CLI skill controls, and operator approval gates remain in force.

## Out Of Scope

- A second live TUI backend, automatic conversion of an active TUI round, or a rewrite of historical boards, sessions, or evidence.
- Creating windows, tabs, or layouts in `herdr-app`, building a new UI, or scheduling agents on remote machines.
- Installing or updating Core, changing global settings, starting paid agents during verification, or stopping the user's Core server.
