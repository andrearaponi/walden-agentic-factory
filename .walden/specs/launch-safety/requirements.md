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

On version 0.10.0, with an isolated fake Core and a collector on loopback. The fake Core runs no worker. The worker's view was obtained by running the round's binary with a separate server environment plus the variables that the launch request carried. This is what a pi row sees. The Claude Code case follows the table.

| Situation | Caller | Service | Worker | Effect |
| --- | --- | --- | --- | --- |
| Telemetry off everywhere (control) | off | off | off | No request. |
| Only the Core server has an endpoint | off | off | **on** | `telemetry export` in the worker sent a record. |
| Only the caller has an endpoint | on | on | **off** | The service exported while the worker reported telemetry off. |
| `factory.env` says off, the caller's environment says on | on | **on** | off | The service exported against the recorded setting. |
| `serve --detach` run again from another shell | on | **on** | off | A round that started with telemetry off began to export. |
| The team stopped, then `up` from a shell with telemetry off | off | **on** | off | `serve: already running`, and the old service still held the export lock. |
| A round started with telemetry off, closed from a shell with an endpoint | on | stopped | not checked | The final export sent traces, logs and metrics. |

Claude Code adds a second gap. It does not pass `OTEL_*` variables to the commands that it runs, as its monitoring page says. Two live Claude Code workers confirmed it: their shells had `FACTORY_LAUNCH_ID` and `FACTORY_OTEL_CAPTURE` and no `OTEL_*` name. A choice handed to a worker in its environment is therefore lost before a factory command reads it. With a collector recorded in `factory.env` and telemetry off in the CLI's own environment, `telemetry export` from such a shell sent a record.

A header is a third gap. With the caller's collector and a server environment that held only `OTEL_EXPORTER_OTLP_HEADERS`, the caller's collector received the server's token.

A silent or old record is a fourth gap. A plan that says off, with no line in `factory.env`, does not stop an endpoint left in the shell. A line can also come from another round: `init --new-product --from` takes the telemetry lines of the round it reads, while the plan goes back to its template. The next round then reported `telemetry: enabled` with a collector off the machine and `full` capture, and nobody had answered for it. A missing, damaged or unusual record is the same gap: 0.10.0 never reads the plan's answer, so nothing in the round can say that the operator did not agree.

Two more launches had nobody's consent. A registered implementer ran `agents add` with `--like` and got a new live worker, while `serve --detach` refused the same caller. After `close`, `agents up` started a full team and a service in the closed round.

### Terms

- *Telemetry choice*: whether telemetry is on, the collector it goes to, and the capture mode. The rules of `otel-core-and-exporter` for reading settings still give the choice of a single process.
- *Recorded setting*: a telemetry setting that has an uncommented line in `factory.env`, even with an empty value. When a setting has several such lines, the last one is its recorded value, as the factory reads it today. The commented lines of a new round record nothing.
- *Plan's answer*: what the line that begins with `- **Telemetry:**` in the round's `PLAN.md` says. The factory recognises two texts, and everything else is off:
  - *yes*: `on, <collector>, <capture mode>`, as in `- **Telemetry:** on, http://127.0.0.1:4318, metadata`. The mode is `metadata` or `full`. A final period is allowed, and nothing else.
  - *open*: the whole line, exactly as a plan template of the skill has it before anyone answers.
  - *off*: the word `off`, any other text, words added to a yes or to the open line, no such line, more than one, and a plan that is missing, empty or unreadable.
- *Folder that `init` did not make*: a folder with no `- **Telemetry:**` line in a plan and with none of `board/_ITEM.md`, `checks/README.md`, `hooks/README.md` and `skills/README.md`. Every release of `init` wrote at least three of these files. One that is left is enough to make the folder a round of `init`.
- *Loopback*: the name `localhost` and the addresses `127.0.0.1` and `::1`.
- *Active choice*: the telemetry choice that the last permitted team start or service start stored in the round's `state/`. It stays after the team and the service stop and after `close`, until `R4.AC3` replaces it. A round that no such start has touched, such as one begun with an earlier version, has no stored choice.
- *Worker's command*: a factory command that runs with a launch ID that the round registered. The launch ID reaches the commands of pi and of Claude Code alike.
- *Team start*: a live `agents up` or `agents add`. *Service start*: `serve`, detached or in the foreground, including the one that `agents up` makes. `serve --stop` is not a start.
- *Closed round*: as in `factory-status`, a round with a folded `round.closed` event or with a regular file `state/closed`. A directory of that name does not close a round.
- *Collector*: the endpoint without its user information and query. Two endpoints that differ only in those are the same collector.
- *To widen* a choice: to turn telemetry on, to name another collector, or to raise the capture mode from `metadata` to `full`. To turn telemetry off or to lower the capture mode is to *narrow* it.
- *To widen the recorded settings*: a choice does so when telemetry is on and at least one recorded value is `true` for `OTEL_SDK_DISABLED`, an endpoint that is empty or names another collector, or a capture mode of `metadata` while the choice has `full`. A choice that is off widens nothing.
- *Supported choice*: a choice that the operator's records allow now. Off is always supported. A choice that is on is supported when `R3.AC1`, `R3.AC2`, `R3.AC6` and `R3.AC7` would not refuse it, and when a line that gave its collector or its `full` capture at the start still gives it. Telemetry on rests on a yes. The table has two named exceptions, both on loopback only. A record that the factory does not recognise allows nothing.

| What the records say | Collector on loopback | Collector elsewhere | `full` capture |
| --- | --- | --- | --- |
| a yes to this collector, and to this capture mode or a higher one | with its line | with its line | with its line |
| exception 1: the plan's answer is open | yes, with or without a line | no | on loopback with its line |
| exception 2: a folder that `init` did not make | yes, with or without a line | no | on loopback, with or without a line |
| anything else | no | no | no |

<!-- assumed: a new feature with Qualify declarations, not a revision of factory-agents. No approved feature owns consent to a launch, the change spans agents, serve, close and telemetry settings, and approved texts and proofs stay as they are (source: the impact table of factory-herdr-core) -->
<!-- assumed: the operator's OK stays a rule of the skill and the plan. This feature adds no consent token to `agents up`, because approved proofs start a team without one (source: SKILL.md, "Interview, plan, OK"; factory-herdr-core R2.AC2) -->
<!-- assumed: an endpoint in the environment still turns telemetry on when it is on loopback with metadata capture and the plan's answer is open, and the start says that nobody recorded it (source: otel-docs-and-integration-tests R3.AC5; the approved end-to-end proof of slim-lifecycle starts such a round) -->
<!-- assumed: a yes has one fixed form that names the collector and the capture mode. A first word alone would accept "on hold", and a list of the ways to say no can never be complete. The refusal and the preview print the form (source: references/interview.md question 22; the Telemetry line of the plan template, which already asks for the collector and the capture mode) -->
<!-- assumed: an open answer with a recorded full line still starts on loopback, because the approved proofs of otel-docs-and-integration-tests R6 and R7 start such a round -->
<!-- assumed: exception 2 exists for approved proofs of factory-agents, factory-close, factory-herdr-core, script-event-hooks and slim-lifecycle, which build a folder by hand and give it a loopback collector from the environment. No round of init can reach it by damage to its plan, and it never allows a collector off the machine -->
<!-- assumed: a worker's command reads the stored choice through its launch ID instead of its environment, because Claude Code removes OTEL_* from the environment of its commands (source: the Claude Code monitoring page, and two live workers on version 2.1.355) -->
<!-- assumed: a start with a stored choice other than its own is refused while workers are live, even though the stored choice would reach them, so that recovery cannot change what leaves the machine without a stop -->

### Impact On Existing Contracts

| Operation | Existing contract | Proposed effect |
| --- | --- | --- |
| Qualify | `factory-agents#R7.AC4` | `R1` limits live `agents up` and `agents add` to the assistant. The previews, `list` and `kinds` stay open to every caller. |
| Qualify | `factory-herdr-core#R1.AC4` | `R2` adds the telemetry choice to the preview, with any conflict with the active one. `R1` and `R3` refuse a preview whose live start they would refuse for its round or its settings. |
| Qualify | `factory-herdr-core#R2.AC9` | `R4` reuses a running service only under the same choice. |
| Qualify | `factory-serve#R1.AC8`, `factory-serve#R1.AC9` | `R1`, `R3` and `R4` add refusals to a service start. A matching start keeps its behavior and output. |
| Qualify | `otel-core-and-exporter#R1.AC6`, `otel-docs-and-integration-tests#R3.AC5` | The environment still wins for a command that the assistant runs. `R2` gives a worker's command the active choice instead. `R3` and `R4` stop the environment from widening the choice of a team or a service. |
| Qualify | `factory-serve#R2.AC1` | `R3` stops the export of a running service while its choice is not supported. |
| Qualify | `factory-close#R6.AC8`, `slim-lifecycle#R2.AC5` | `R4` skips the final export when the shell that closes the round widens the active choice, when that choice cannot be read, or when the records do not support the export. |
| Preserve | `factory-herdr-core#R6.AC5` | `close --remove-merged` keeps its fence against a concurrent start. `R1.AC3` belongs to the commands `agents up` and `agents add`. The approved proof calls the internal start function in a closed round, and keeps passing unchanged. |
| Preserve | `factory-setup#R2.AC7` | The `factory.env` that `init` writes keeps its content, and an uncommented loopback line still turns telemetry on. |
| Preserve | `factory-agents#R6.AC1`, `factory-agents#R6.AC7`, `factory-agents#R6.AC8`, `factory-herdr-core#R2.AC2`, `factory-herdr-core#R2.AC4`, `factory-herdr-core#R2.AC7`, `factory-herdr-core#R3.AC2`, `factory-herdr-core#R7.AC6`, `factory-herdr-core#R7.AC7`, `slim-lifecycle#R2.AC1`, `otel-core-and-exporter#C2` | Keep the no-op when telemetry is off, the launch request, registration before input, the block on uncertain launches, the assistant's rights in an ordinary terminal, and the eight settings. |

## Requirements

### R1 Only the assistant starts workers, and only in an open round

**User Story:** As an operator, I want every paid worker to come from the assistant I gave my OK to, so that a worker or a closed round cannot spend money on its own.

#### Acceptance Criteria

1. `R1.AC1` IF a registered worker runs a team start, THEN the system SHALL refuse it, naming the assistant as the one who may run it.
   - Acceptance check: a ready implementer runs `agents add` for a disabled row and with `--like`, and an orchestrator runs `agents up`. Each exits 1. Core receives no launch request, and `team.tsv` and the registrations keep their bytes.
2. `R1.AC2` WHEN a registered worker runs `agents list`, `agents kinds`, or a preview of `agents up` or `agents add`, the system SHALL answer as it does for the assistant.
   - Acceptance check: the same call from the worker and from the assistant in an ordinary Core terminal, with the active choice as the assistant's own, gives the same output and exit status. No launch request results.
3. `R1.AC3` IF the round is closed, THEN the system SHALL refuse the commands `agents up` and `agents add` before it contacts Core.
   - Acceptance check: after a successful `close`, live `up` and `add` and their previews exit 1 naming `state/closed`. With only a `round.closed` event they exit 1 naming that event. Core receives no call. A directory at `state/closed` refuses nothing. An `add` that made this check before `close` wrote the file finishes as today, and one that makes it afterwards is refused; both orders are forced.
4. `R1.AC4` IF the round is closed, THEN the system SHALL refuse a service start.
   - Acceptance check: after `close`, `serve` and `serve --detach` exit 1 naming `state/closed`, no service process remains, and `serve --stop` still works. The `round.closed` event alone has the same effect.
5. `R1.AC5` WHEN the assistant adds a worker whose loss is confirmed, in an open round and under the active choice, the system SHALL start the replacement without a further confirmation.
   - Acceptance check: a worker's terminal ends, and `agents add <name>` starts one replacement. A shell and an ordinary Core terminal both work. A hold on the round does not block the command.

### R2 One telemetry choice for the caller, the service and the workers

**User Story:** As an operator, I want the telemetry I agreed to in every process of the round, so that the environment of a Core server or of a shell does not decide it.

#### Acceptance Criteria

1. `R2.AC1` WHEN a worker's command reads the telemetry settings, the system SHALL use the active choice, whatever telemetry settings that command's own environment holds.
   - Acceptance check: with telemetry on for the caller, `telemetry status` in the worker shows the caller's collector and capture mode in each of these environments of the command: no telemetry setting; another endpoint, `full` capture and `OTEL_SDK_DISABLED=true` from the server; and the Claude Code case, where every `OTEL_*` name is absent and `FACTORY_OTEL_CAPTURE=full` remains. In a round without a stored choice the command reads its settings as in 0.10.0, and is off when they give a choice that is not supported.
2. `R2.AC2` WHILE the active choice is off, the system SHALL send no request to a collector from a worker's command.
   - Acceptance check: `factory.env` records a loopback collector and the caller started the round with an empty endpoint. A notification and `telemetry export` in the worker reach the collector with no request and create no `state/telemetry/`. Two environments are driven: the server's endpoint with `OTEL_SDK_DISABLED=false`, and the Claude Code case with every `OTEL_*` name absent. On 0.10.0 both drives deliver a request.
3. `R2.AC3` WHEN `agents up` starts or reuses the service, the system SHALL leave a service running whose telemetry choice is the one of that start.
   - Acceptance check: with the choice off, the service sends nothing and holds no telemetry lock. With it on, the collector named by the caller receives the start of each worker.
4. `R2.AC4` WHEN `agents up` or `agents add` runs with `--dry-run`, the system SHALL show the telemetry choice that the start would use and whether each part comes from the environment, `factory.env` or the default.
   - Acceptance check: the preview tells apart off by default, off by a recorded line, a loopback collector from the environment, and a recorded collector with `full` capture. For a choice that is on without a line, it says that the choice is not recorded. When a stored choice differs or cannot be read, it says so, and that the start is refused while a worker or the service runs or the file stays unreadable. It exits 0 in these cases, because an offline preview cannot tell which workers are live. It shows the plan's answer beside the choice, and for an off that is not the word `off` it prints the form of a yes. It writes nothing and sends nothing.
5. `R2.AC5` The system SHALL keep header values, and the user information and query of an endpoint, out of launch requests, the stored choice, previews and refusals.
   - Acceptance check: unique markers in the headers setting and in the endpoint's user information and query appear in none of them, in a successful start and in each refusal of `R3` and `R4`.
6. `R2.AC6` WHEN a worker's command exports, the system SHALL take the headers, the credentials of the endpoint and every setting outside the telemetry choice from `factory.env` or the defaults only.
   - Acceptance check: unique markers in the server's `OTEL_EXPORTER_OTLP_HEADERS`, `OTEL_RESOURCE_ATTRIBUTES` and `OTEL_SERVICE_NAME` never reach the collector, and a recorded header does. When the token is only in the caller's environment, a collector that demands it rejects the worker's export, which exits 1 and leaves its records in the spool. The service, which has the token, then delivers them once.
7. `R2.AC7` IF a round has a stored choice, and that choice or the registrations cannot be read, or the launch ID of a factory command is not registered, THEN the system SHALL run that command with telemetry off.
   - Acceptance check: with a corrupt choice, with corrupt registrations, without a registrations file, and with a launch ID that the registrations do not hold, as in a process left by a removed worker, a notification keeps its exit status and output, and the collector receives no request although the command's environment names it. `telemetry status` names the cause. A command without a launch ID is the assistant's and still follows its own environment.

### R3 No telemetry beyond what the operator recorded

**User Story:** As an operator, I want a variable left in a shell, a forgotten or damaged record or a line of another round to be unable to send my round somewhere I did not choose.

#### Acceptance Criteria

1. `R3.AC1` IF the choice of a start widens the recorded settings, THEN the system SHALL refuse a team start or a service start, naming each setting in conflict.
   - Acceptance check: a recorded `OTEL_SDK_DISABLED="true"`, a recorded empty endpoint, another recorded collector, and recorded `metadata` against `full` in the environment each refuse `up`, `add`, their previews, `serve` and `serve --detach`. No launch request, service, registration or request to a collector results. A file that records only `FACTORY_OTEL_CAPTURE="metadata"`, only `OTEL_SDK_DISABLED="false"` or only `OTEL_SERVICE_NAME` does not refuse a loopback endpoint with `metadata` from the environment while the plan's answer is open. In a file with an empty endpoint line and a loopback one below it, the loopback one is the recorded value and nothing is refused; in the reverse order the start is refused.
2. `R3.AC2` IF a start has telemetry on, and its collector or its `full` capture mode needs a recorded line by the table of *Supported choice* and has none, THEN the system SHALL refuse a team start or a service start, naming the line of `factory.env` that would record it.
   - Acceptance check: with a yes in the plan and no line, the collector of that yes from the environment is refused, with `metadata` and with `full`. With only the endpoint recorded, `full` from the environment is refused, although the yes names it. While the answer is open, `full` from the environment is refused too, with a loopback collector from the environment or from a line. With the matching lines in `factory.env` each start passes this check.
3. `R3.AC3` WHILE the active choice is not supported, as after an edit of `factory.env` or of the plan, the system SHALL send nothing from the service and from workers' commands.
   - Acceptance check: a service exports to a recorded loopback collector, and a worker's command has no `OTEL_*` name in its environment. Each of these edits is made alone, then undone: the line is commented out again, deleted, emptied, or replaced with a second collector; `OTEL_SDK_DISABLED="true"` is added; the plan's answer becomes off; the yes is reworded; its line is deleted; `PLAN.md` is deleted. From the export pass after each edit neither collector receives a request from the service or from the worker's `telemetry export`, the service stays up, and `state/serve.log` has one warning that names the cause. After each undo the export resumes. With `full` recorded and active, commenting that line out has the same effect. A choice that no line gave goes on without one only while its exception of *Supported choice* holds: when an open answer becomes a yes and `factory.env` has no line, the service stops sending, and it sends again once the line is there. An edit from `metadata` to `full` leaves the running service on `metadata` until the next start.
4. `R3.AC4` WHEN the environment narrows the choice that the recorded settings give, the system SHALL start the team and the service with the narrower choice.
   - Acceptance check: `factory.env` has a loopback collector and the caller exports an empty endpoint. `up` succeeds, and the worker and the service both report telemetry off.
5. `R3.AC5` WHEN the environment names a loopback collector with `metadata` capture, no recorded setting is widened and the plan's answer is open, the system SHALL start the team with telemetry on.
   - Acceptance check: a round that `init` made, with its template `factory.env` and plan, starts from a shell that exports a loopback endpoint. The worker and the service both report that collector.
6. `R3.AC6` IF the choice of a start is on, and the plan's answer is off or is a yes that this choice widens, THEN the system SHALL refuse a team start or a service start, naming the Telemetry line of `PLAN.md` and the form of a yes.
   - Acceptance check: a round that `init` made has a yes to a loopback collector with `full`, and both lines in `factory.env`. This control starts, and the collector receives a request. Each damage to the yes is then made alone, in a new round, and tried twice: with both lines and a clean shell, and with no line and a shell that exports the endpoint and `full`. The damages are: the line deleted, its label misspelt, `- **Telemetry**: off.`, `- Telemetry: off.`, `* **Telemetry:** off.`, `- **Telemetria:** spenta.`, and the answers `off.`, `none.`, `no.`, `spenta.`, `to be asked.`, `on hold.`, `on`, a yes without its mode, a yes to another loopback port, a yes to `metadata`, a yes followed by other words, two yes lines, a yes and an off, the placeholder with one word changed; `PLAN.md` deleted, emptied or replaced by a directory; the line deleted with `## Goal` translated or removed; and `PLAN.md` deleted with only one of the four files of *Folder that `init` did not make* left, once for each. Every one exits 1 with no service left, and the collector receives no request. On 0.10.0 every one starts and exports. `up`, `add` and their previews refuse the deleted line, `off.` and `on hold.` in the same way.
7. `R3.AC7` IF the choice of a start has a collector that is not on loopback, and the plan's answer is not a yes that names it, THEN the system SHALL refuse a team start or a service start, naming the Telemetry line of `PLAN.md`.
   - Acceptance check: under the transport rule of `NFR3`. A round with a recorded non-loopback collector and `full` becomes a product with `init --new-product --from`, and a new round starts from that product. Its first `up` and `serve --detach` exit 1, although `factory.env` has both lines and the answer is open. A folder that `init` did not make is refused too, with and without lines. No case asks for a service process or attempts a connection. Once the plan has the yes that names the collector and `full`, the same start asks for its service.
8. `R3.AC8` WHEN a live `agents up` or `agents add` goes on with telemetry on while the plan's answer is open, the system SHALL print one line on standard output that names the collector and the capture mode and says that the plan has no answer.
   - Acceptance check: the start of `R3.AC5` prints the line before the first worker, with nothing on standard error, and the rest of the output is as before. So does a round with an open answer and recorded lines taken from another round. A yes, a folder that `init` did not make and telemetry off print no such line. A service started alone writes the line to `state/serve.log`, and its standard output stays as before.

### R4 The same choice when a worker or the service is started again

**User Story:** As an assistant recovering a round from a new shell, I want a different telemetry setting to stop the command, so that recovery does not change what leaves the machine.

#### Acceptance Criteria

1. `R4.AC1` IF a team start has a telemetry choice other than the active one while a registered worker is live or cannot be confirmed absent, or while the service runs, THEN the system SHALL refuse it before launching any worker.
   - Acceptance check: `add` and `up` refuse in both directions, off to on and on to off, for another collector and for another capture mode. The message names both choices and says how to go on: use the active choice, or stop the workers and the service first. Live workers, registrations, `team.tsv` and the service are unchanged.
2. `R4.AC2` IF a service start has a telemetry choice other than the active one while a registered worker is live or cannot be confirmed absent, or while a service runs, THEN the system SHALL refuse it.
   - Acceptance check: after `serve --stop`, `serve --detach` and `serve` from a shell with another choice exit 1 with no process left and no request sent. With a service running under another choice, `serve --detach` refuses instead of printing `serve: already running`. The same choice still prints that line and exits 0.
3. `R4.AC3` WHEN a start finds every registered worker confirmed absent and no service running, the system SHALL make its own permitted choice the active one.
   - Acceptance check: after the team and the service stop, `up` with another choice allowed by `R3` succeeds, and the new workers and service all report the new choice. Two starts with different choices that overlap, `up` against `serve --detach` in both orders, leave one active choice: the later one is refused and creates no process.
4. `R4.AC4` IF the active choice cannot be read or saved, THEN the system SHALL refuse the team start or the service start before any process is created.
   - Acceptance check: a corrupt record, an unreadable one and a failed write each exit 1 naming the file and the cause. None is treated as telemetry off or as no record.
5. `R4.AC5` WHEN a team start or a service start finds a registered worker that is live or cannot be confirmed absent, no service running and no stored choice, as in a round begun with an earlier version, the system SHALL go on with its own permitted choice and store it.
   - Acceptance check: a round with live registrations written by 0.10.0 accepts `add` and `serve --detach`. When the choice is on, one warning on standard error says that the earlier workers' choice is unknown and that their commands follow this one from now on. A later start with another choice is refused under `R4.AC1` or `R4.AC2`.
6. `R4.AC6` IF `close` runs with telemetry on, and its choice widens the active one, or the active one cannot be read, or either of the two is not supported, THEN the system SHALL skip the final export with one warning.
   - Acceptance check: the drive that sent traces, logs and metrics on 0.10.0 sends no request, closes the round with exit 0 and the same standard output. So do a round that used one collector and is closed from a shell that names another, a second `close --remove-merged` after the service and the agents have stopped, a `close` with a corrupt stored choice, a `close` after the collector's line was removed from `factory.env`, and a round without a stored choice whose plan has neither a yes nor an open answer, such as one that an earlier version began with a free-text answer. The warning gives the reason and names `bin/factory telemetry export --final` for an operator who wants the export. A close under a supported active choice still exports once, and so does a close with a supported choice in a round without a stored one.
7. `R4.AC7` IF a team start or a service start finds a running service and no stored choice, and the service exports or the start has telemetry on, THEN the system SHALL refuse it before any process is created.
   - Acceptance check: a service left by 0.10.0 with telemetry on refuses `up`, `add` and `serve --detach` with telemetry on or off, since its collector cannot be read. One with telemetry off refuses a start with telemetry on. The message says to run `bin/factory serve --stop` first, after which the same start succeeds and stores its choice. With telemetry off on both sides the service is reused as today.

### R5 Instructions that match the behavior

**User Story:** As an assistant, I want the guides to say what a start checks, so that I record the operator's answer where the check reads it.

#### Acceptance Criteria

1. `R5.AC1` The system SHALL describe in its interview, running guide, plan template and `factory.env` template where the telemetry choice is recorded, which processes take it, and how to change it during a round.
   - Acceptance check: each document says that the collector and `full` capture need their lines in `factory.env`, whatever the destination, and that the plan's Telemetry line must have its yes, in the one form that the factory recognises. They say that any other text means off. The interview and the templates name no exception for loopback, and the running guide says what an open answer still allows. It also says that lines taken from another round are not an answer for this one. The running guide keeps the rule that the environment wins for a command of the assistant, and states its limits for a team, a service and a worker's command. It says that credentials left in a shell reach only the service started from it. To change the choice, it says to stop the workers and the service, then edit the plan's line and the lines of `factory.env`, then start again, and that an export turned on late also sends the earlier history of the round.
2. `R5.AC2` The system SHALL instruct the assistant, in its interview, plan template and `factory.env` template, to record every telemetry answer, off included, in the plan's Telemetry line and with uncommented lines of `factory.env`.
   - Acceptance check: the three texts give the lines for off (`OTEL_EXPORTER_OTLP_ENDPOINT=""`) and for a collector with its capture mode, and the two answers of the plan's line: `off`, and the yes with its collector and capture mode, in this form in every language. The placeholder of the plan template may change, and the one of earlier templates still reads as open. The template of `factory.env` keeps its telemetry settings commented. Forgetting or misspelling either record is covered by `R3.AC1`, `R3.AC2` and `R3.AC6`, not by this text.

## Non-Functional Requirements

- `NFR1` Privacy: a doubt about the telemetry choice never results in sending more, and a record that is absent, damaged or not recognised is a doubt. Telemetry is on only through a yes or one of the two exceptions of *Supported choice*, and no start, service, worker's command or `close` sends anything off the machine without a yes. The same rule for a supported choice holds at a start, at each export of the service, in a worker's command and at `close`. Bridges: `R2.AC2`, `R2.AC5`, `R2.AC6`, `R2.AC7`, `R3.AC1`, `R3.AC2`, `R3.AC3`, `R3.AC6`, `R3.AC7`, `R3.AC8`, `R4.AC4`, `R4.AC6`, `R4.AC7`.
- `NFR2` Recovery: a refusal leaves the round as it was, and its message is enough to go on. Bridges: `R1.AC5`, `R4.AC1`, `R4.AC2`, `R4.AC5`, `R4.AC7`.
- `NFR3` Isolated proofs: tests run on a fake Core and a loopback collector, control the server's environment apart from the caller's, use controlled clocks, and never use an inherited collector. A proof about a worker's command runs the binary twice: with the server's variables, as pi passes them, and with every `OTEL_*` name removed, as Claude Code does. A case with a collector off the machine runs only in process, with a stub transport that cannot open a connection and counts each attempt, and with a stub in place of the service process that records whether it was asked for. This holds also when the check fails. The built binary never runs with such an address: a proxy variable, a documentation address or a count on another collector does not show that nothing was sent. What the stubs cannot cover is reported as not verified. Bridges: `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC6`, `R3.AC2`, `R3.AC7`, `R4.AC2`, `R4.AC6`.

## Constraints And Dependencies

- `C1` Go standard library only, on Linux and macOS. No new environment variable configures telemetry. The settings stay the eight of `otel-core-and-exporter`.
- `C2` Core access stays behind `internal/herdr` and the generation 1 API. The launch request keeps its fields. No method of that API returns the server's environment, and the factory starts no probe to read it and never restarts the server.
- `C3` These checks prevent mistakes. They do not stop a process under the same account that forges its identity or edits the round's files, as in `factory-herdr-core` NFR1.
- `C4` Approved specifications and their proofs stay unchanged, and the existing tests keep passing without edits. That includes the ones that start or close a round with no stored choice, that call the internal start function in a closed round, that use a loopback collector, with `metadata` or `full`, in a folder that `init` did not make, and that start a round with an open answer from a shell with a loopback endpoint or with recorded `full` capture on loopback.

## Out Of Scope

- A record of the operator's OK that `agents up` would demand. The OK is still given in conversation, on the preview.
- Limits on `agents remove`, which starts nothing. A registered worker can still run it, as before.
- Telemetry that an agent CLI, or a program that a worker runs, sends by its own means. The assistant sets those variables in the row's settings or in the Core server, and they do not change what a worker's command does.
- `telemetry export`, `telemetry daemon` and `telemetry sample` run by hand by the assistant. The environment still wins for them, and the standalone daemon still follows an edit of `factory.env`.
- What `init` takes from a round into a product. The telemetry lines still travel. `R3.AC7` keeps them from sending the next round off the machine, and `R3.AC8` reports them on loopback.
- Who wrote the yes. A yes that nobody agreed to is a forged record (`C3`). The line counts also inside a comment or a code block of the plan.
- Differences in other variables of the Core server, such as `HOME`, `PATH` and an unset `CLAUDE_CONFIG_DIR`.

## Open Questions

- Should an open answer stop being an exception? Today it lets a round export to a collector on this machine with `metadata` from the shell. It also lets it export with `full`, prompts and completions included, from lines that came with another round. The start says so (`R3.AC8`), and nothing leaves the machine. Default: keep it. Refusing the first would change the approved end-to-end proof of `slim-lifecycle`, and refusing the second those of `otel-docs-and-integration-tests`. Both need the operator's approval.
- Should a folder that `init` did not make stop being an exception? A round of `init` reaches it only when its plan and all four files of the definition are gone. Default: keep it, on loopback only. Removing it changes about thirty approved tests that build their folder by hand.
- Should live `agents up` demand proof of the operator's OK, such as a digest printed by the preview? Default: no. It would change every documented start and the approved proofs that run one.
- When the caller has no `CLAUDE_CONFIG_DIR` and the Core server has one, the skills are checked in one folder and the worker reads another. This follows from the launch request and was not reproduced with a real CLI. Default: leave it to work on how skills are resolved.
