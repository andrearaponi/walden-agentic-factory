---
walden_schema_version: v1alpha1
status: in-review
approved_at: 
last_modified: 2026-12-22T10:12:49Z
approved_fingerprint: 
---

# Requirements Document

## Introduction

A round starts processes in three environments: the shell that runs the command, the detached `factory serve`, and each worker. The service inherits the caller's environment. A worker inherits the environment of the Core server, which can date from another shell or another day. The launch request adds only the launch ID and, for Claude Code, a configuration folder that the caller exports. Every process then works out for itself whether telemetry is on, so one round can have several answers.

The operator agrees to a team and to a telemetry setting before the round starts. This feature makes both hold for every process that the factory starts, at the first start and during recovery.

### What was reproduced

On version 0.10.0, with an isolated fake Core and a collector on loopback. The fake Core runs no worker. The worker's view was obtained by running the round's binary with a separate server environment plus the variables that the launch request carried.

| Situation | Caller | Service | Worker | Effect |
| --- | --- | --- | --- | --- |
| Telemetry off everywhere (control) | off | off | off | No request. |
| Only the Core server has an endpoint | off | off | **on** | `telemetry export` in the worker sent a record. |
| Only the caller has an endpoint | on | on | **off** | The service exported while the worker reported telemetry off. |
| `factory.env` says off, the caller's environment says on | on | **on** | off | The service exported against the recorded setting. |
| `serve --detach` run again from another shell | on | **on** | off | A round that started with telemetry off began to export. |
| The team stopped, then `up` from a shell with telemetry off | off | **on** | off | `serve: already running`, and the old service still held the export lock. |
| A round started with telemetry off, closed from a shell with an endpoint | on | stopped | not checked | The final export sent traces, logs and metrics. |

Two more launches had nobody's consent. A registered implementer ran `agents add` with `--like` and got a new live worker, while `serve --detach` refused the same caller. After `close`, `agents up` started a full team and a service in the closed round.

### Terms

- *Telemetry choice*: whether telemetry is on, the collector it goes to, and the capture mode. The rules of `otel-core-and-exporter` for reading settings still give the choice of a single process.
- *Recorded setting*: a telemetry setting that has an uncommented line in `factory.env`, even with an empty value. The commented lines of a new round record nothing, so there is nothing to widen until a line is written.
- *Active choice*: the telemetry choice that the running team and service were started with.
- *Team start*: a live `agents up` or `agents add`. *Service start*: `serve`, detached or in the foreground, including the one that `agents up` makes. `serve --stop` is not a start.
- *Closed round*: a round folder that holds `state/closed`.
- *To widen* a choice: to turn telemetry on, to name another collector, or to raise the capture mode from `metadata` to `full`. To turn telemetry off or to lower the capture mode is to *narrow* it.

<!-- assumed: a new feature with Qualify declarations, not a revision of factory-agents. No approved feature owns consent to a launch, the change spans agents, serve, close and telemetry settings, and approved texts and proofs stay as they are (source: the impact table of factory-herdr-core) -->
<!-- assumed: the operator's OK stays a rule of the skill and the plan. This feature adds no consent token to `agents up`, because approved proofs start a team without one (source: SKILL.md, "Interview, plan, OK"; factory-herdr-core R2.AC2) -->
<!-- assumed: an endpoint in the environment still turns telemetry on when it is a loopback collector with metadata capture and nothing recorded says otherwise (source: otel-docs-and-integration-tests R3.AC5) -->
<!-- assumed: a collector outside this machine, or full capture, needs a recorded setting, since both are decisions of the operator (source: SKILL.md rule 8; references/interview.md question 22) -->

### Impact On Existing Contracts

| Operation | Existing contract | Proposed effect |
| --- | --- | --- |
| Qualify | `factory-agents#R7.AC4` | `R1` limits live `agents up` and `agents add` to the assistant. The previews, `list` and `kinds` stay open to every caller. |
| Qualify | `factory-herdr-core#R1.AC4` | `R2` adds the telemetry choice to the preview. `R1` and `R3` refuse a preview whose live start they would refuse for its round or its settings. |
| Qualify | `factory-herdr-core#R2.AC2`, `factory-herdr-core#R2.AC9` | `R2` gives a worker the telemetry choice along with its launch ID. `R4` reuses a running service only under the same choice. |
| Qualify | `factory-serve#R1.AC8`, `factory-serve#R1.AC9` | `R1`, `R3` and `R4` add refusals to a service start. A matching start keeps its behavior and output. |
| Qualify | `otel-core-and-exporter#R1.AC6`, `otel-docs-and-integration-tests#R3.AC5` | The environment still wins for a single command. `R3` and `R4` stop it from widening the choice of a team or a service. |
| Qualify | `factory-close#R6.AC8`, `slim-lifecycle#R2.AC5` | `R4` skips the final export when the shell that closes the round widens the active choice. |
| Preserve | `factory-agents#R6.AC1`, `factory-agents#R6.AC8`, `factory-herdr-core#R2.AC4`, `factory-herdr-core#R2.AC7`, `factory-herdr-core#R3.AC2`, `factory-herdr-core#R7.AC6`, `factory-herdr-core#R7.AC7`, `slim-lifecycle#R2.AC1`, `otel-core-and-exporter#C2` | Keep the no-op when telemetry is off, registration before input, the block on uncertain launches, the assistant's rights in an ordinary terminal, and the eight settings. |

## Requirements

### R1 Only the assistant starts workers, and only in an open round

**User Story:** As an operator, I want every paid worker to come from the assistant I gave my OK to, so that a worker or a closed round cannot spend money on its own.

#### Acceptance Criteria

1. `R1.AC1` IF a registered worker runs a team start, THEN the system SHALL refuse it, naming the assistant as the one who may run it.
   - Acceptance check: a ready implementer runs `agents add` for a disabled row and with `--like`, and an orchestrator runs `agents up`. Each exits 1. Core receives no launch request, and `team.tsv` and the registrations keep their bytes.
2. `R1.AC2` WHEN a registered worker runs `agents list`, `agents kinds`, or a preview of `agents up` or `agents add`, the system SHALL answer as it does for the assistant.
   - Acceptance check: the same call from the worker and from the assistant in an ordinary Core terminal, with the same telemetry settings, gives the same output and exit status. No launch request results.
3. `R1.AC3` IF the round is closed, THEN the system SHALL refuse a team start before it contacts Core.
   - Acceptance check: after a successful `close`, live `up` and `add` and their previews exit 1 naming `state/closed`. Core receives no call.
4. `R1.AC4` IF the round is closed, THEN the system SHALL refuse a service start.
   - Acceptance check: after `close`, `serve` and `serve --detach` exit 1 naming `state/closed`, no service process remains, and `serve --stop` still works.
5. `R1.AC5` WHEN the assistant adds a worker whose loss is confirmed, in an open round and under the active choice, the system SHALL start the replacement without a further confirmation.
   - Acceptance check: a worker's terminal ends, and `agents add <name>` starts one replacement. A shell and an ordinary Core terminal both work. A hold on the round does not block the command.

### R2 One telemetry choice for the caller, the service and the workers

**User Story:** As an operator, I want the telemetry I agreed to in every process of the round, so that the environment of a Core server or of a shell does not decide it.

#### Acceptance Criteria

1. `R2.AC1` WHEN a team start launches a worker, the system SHALL give the worker's factory commands the telemetry choice of that start, whatever the environment of the Core server.
   - Acceptance check: with telemetry on for the caller and no setting in the server, then with another endpoint and `full` capture in the server, `telemetry status` in the worker shows the caller's collector and capture mode. pi and Claude Code rows behave alike. A Claude Code row whose own settings narrow the choice keeps the narrower one.
2. `R2.AC2` WHILE the active choice is off, the system SHALL send no request to a collector from factory commands that run in a worker's own environment.
   - Acceptance check: the server's environment has a loopback endpoint and `OTEL_SDK_DISABLED=false`. A notification and `telemetry export` in the worker reach the collector with no request and create no `state/telemetry/`. The same drive on 0.10.0 delivers a request.
3. `R2.AC3` WHEN `agents up` starts or reuses the service, the system SHALL leave a service running whose telemetry choice is the one of that start.
   - Acceptance check: with the choice off, the service sends nothing and holds no telemetry lock. With it on, the collector named by the caller receives the start of each worker.
4. `R2.AC4` WHEN `agents up` or `agents add` runs with `--dry-run`, the system SHALL show the telemetry choice that the start would use and whether each part comes from the environment, `factory.env` or the default.
   - Acceptance check: the preview tells apart off, a loopback collector from the environment, and a recorded collector with `full` capture. It writes nothing and sends nothing.
5. `R2.AC5` The system SHALL keep header values, and the user information and query of an endpoint, out of launch requests, the stored choice, previews and refusals.
   - Acceptance check: unique markers in the headers setting and in the endpoint's user information and query appear in none of them, in a successful start and in each refusal of `R3` and `R4`.

### R3 No telemetry beyond what the operator recorded

**User Story:** As an operator, I want a variable left in a shell to be unable to send my round somewhere I did not choose.

#### Acceptance Criteria

1. `R3.AC1` IF the environment widens the choice that the recorded settings give, THEN the system SHALL refuse a team start or a service start, naming each setting in conflict.
   - Acceptance check: a recorded `OTEL_SDK_DISABLED="true"`, a recorded empty endpoint, another recorded collector, and recorded `metadata` against `full` in the environment each refuse `up`, `add`, their previews, `serve` and `serve --detach`. No launch request, service, registration or request to a collector results.
2. `R3.AC2` IF the choice has a collector that is not on loopback, or `full` capture, and no recorded setting gives that value, THEN the system SHALL refuse a team start or a service start, naming the line of `factory.env` that would record it.
   - Acceptance check: a non-loopback endpoint and `full` capture, each set only in the environment, are refused before any connection is attempted. With the matching line in `factory.env` the same start passes this check. The name `localhost` and the addresses `127.0.0.1` and `::1` count as loopback.
3. `R3.AC3` IF the settings that a Claude Code row passes to its CLI widen the choice of the start, THEN the system SHALL refuse the team start before launching any row, naming the agent and the setting.
   - Acceptance check: an endpoint in the `env` of a settings file, and one in inline settings, on the last row of the team refuse `up` with no launch request. Settings that turn telemetry off, or repeat the choice, pass.
4. `R3.AC4` WHEN the environment narrows the choice that the recorded settings give, the system SHALL start the team and the service with the narrower choice.
   - Acceptance check: `factory.env` has a loopback collector and the caller exports an empty endpoint. `up` succeeds, and the worker and the service both report telemetry off.
5. `R3.AC5` WHEN the environment names a loopback collector with `metadata` capture and no recorded setting conflicts, the system SHALL start the team with telemetry on.
   - Acceptance check: a new round with its template `factory.env` starts from a shell that exports a loopback endpoint. The worker and the service both report that collector.

### R4 The same choice when a worker or the service is started again

**User Story:** As an assistant recovering a round from a new shell, I want a different telemetry setting to stop the command, so that recovery does not change what leaves the machine.

#### Acceptance Criteria

1. `R4.AC1` IF a team start has a telemetry choice other than the active one while a registered worker is live or cannot be confirmed absent, or while the service runs, THEN the system SHALL refuse it before launching any worker.
   - Acceptance check: `add` and `up` refuse in both directions, off to on and on to off, for another collector and for another capture mode. The message names both choices and says how to go on: use the active choice, or stop the workers and the service first. Live workers, registrations, `team.tsv` and the service are unchanged.
2. `R4.AC2` IF a service start has a telemetry choice other than the active one while a registered worker is live or cannot be confirmed absent, or while a service runs, THEN the system SHALL refuse it.
   - Acceptance check: after `serve --stop`, `serve --detach` and `serve` from a shell with another choice exit 1 with no process left and no request sent. With a service running under another choice, `serve --detach` refuses instead of printing `serve: already running`. The same choice still prints that line and exits 0.
3. `R4.AC3` WHEN a start finds every registered worker confirmed absent and no service running, the system SHALL make its own permitted choice the active one.
   - Acceptance check: after the team and the service stop, `up` with another choice allowed by `R3` succeeds, and the new workers and service all report the new choice.
4. `R4.AC4` IF the active choice cannot be read or saved, THEN the system SHALL refuse the team start or the service start before any process is created.
   - Acceptance check: a corrupt record, an unreadable one and a failed write each exit 1 naming the file and the cause. None is treated as telemetry off or as no record.
5. `R4.AC5` WHEN a start finds a live registered worker and no stored choice, as in a round begun with an earlier version, the system SHALL go on with its own permitted choice and warn that the choice of the earlier workers is unknown.
   - Acceptance check: a round with live registrations written by 0.10.0 accepts `add`, with one warning on standard error. A later start with another choice is refused under `R4.AC1`. So is this one, when the running service exports and the start has telemetry off, or the reverse.
6. `R4.AC6` IF `close` runs with a telemetry choice that widens the active one, THEN the system SHALL skip the final export with one warning.
   - Acceptance check: the drive that sent traces, logs and metrics on 0.10.0 sends no request, closes the round with exit 0 and the same standard output. So does a round that used one collector and is closed from a shell that names another. The warning names `bin/factory telemetry export --final` for an operator who wants the export. A close under the active choice still exports once.

### R5 Instructions that match the behavior

**User Story:** As an assistant, I want the guides to say what a start checks, so that I record the operator's answer where the check reads it.

#### Acceptance Criteria

1. `R5.AC1` The system SHALL describe in its interview, running guide, plan template and `factory.env` template where the telemetry choice is recorded, which processes take it, and how to change it during a round.
   - Acceptance check: each document says that a collector outside the machine and `full` capture need their line in `factory.env`. The running guide keeps the rule that the environment wins for one command, and states its limit for a team or a service and the recovery steps of `R4.AC1`.

## Non-Functional Requirements

- `NFR1` Privacy: a doubt about the telemetry choice never results in sending more. Bridges: `R2.AC2`, `R2.AC5`, `R3.AC1`, `R3.AC2`, `R4.AC4`, `R4.AC6`.
- `NFR2` Recovery: a refusal leaves the round as it was, and its message is enough to go on. Bridges: `R1.AC5`, `R4.AC1`, `R4.AC2`, `R4.AC5`.
- `NFR3` Isolated proofs: tests run on a fake Core and a loopback collector, control the server's environment apart from the caller's, use controlled clocks, and never use an inherited collector. Bridges: `R2.AC1`, `R2.AC2`, `R2.AC3`, `R4.AC2`, `R4.AC6`.

## Constraints And Dependencies

- `C1` Go standard library only, on Linux and macOS. No new environment variable configures telemetry. The settings stay the eight of `otel-core-and-exporter`.
- `C2` Core access stays behind `internal/herdr` and the generation 1 API. No method of that API returns the server's environment. The factory states the worker's settings. It starts no probe to read the ones it replaces, and it never restarts the server.
- `C3` These checks prevent mistakes. They do not stop a process under the same account that forges its identity or edits the round's files, as in `factory-herdr-core` NFR1.
- `C4` Approved specifications and their proofs stay unchanged. The existing tests of the qualified criteria keep passing.

## Out Of Scope

- A record of the operator's OK that `agents up` would demand. The OK is still given in conversation, on the preview.
- Limits on `agents remove`, which starts nothing. A registered worker can still run it, as before.
- Telemetry that an agent CLI, or a program that a worker runs, sends by its own means. The assistant sets those variables in the row's settings or in the Core server.
- `telemetry export`, `telemetry daemon` and `telemetry sample` run by hand by the assistant. The environment still wins for them.
- Differences in other variables of the Core server, such as `HOME`, `PATH` and an unset `CLAUDE_CONFIG_DIR`.

## Open Questions

- Should live `agents up` demand proof of the operator's OK, such as a digest printed by the preview? Default: no. It would change every documented start and the approved proofs that run one.
- When the caller has no `CLAUDE_CONFIG_DIR` and the Core server has one, the skills are checked in one folder and the worker reads another. This follows from the launch request and was not reproduced with a real CLI. Default: leave it to work on how skills are resolved.
