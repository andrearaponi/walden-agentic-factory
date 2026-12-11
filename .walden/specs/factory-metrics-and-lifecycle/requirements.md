---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-10T20:17:54Z
last_modified: 2026-12-10T20:17:54Z
approved_fingerprint: sha256:1b94705a8073d4c5956193129596594012b817579bc55828c1c1777e63b46c77
---

# Requirements Document

<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-04 -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-05 -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-09, for the stage-2 revision readers-out -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-10, for the stage-3 revision setup-out -->

## Introduction

The feature `otel-core-and-exporter` adds `bin/telemetry.py`, which exports the records of the spool `state/telemetry/events.jsonl` to an OpenTelemetry collector, by hand (`--once`) or from a daemon (`--daemon`). The feature `script-event-hooks` makes hooked scripts and commands of the factory write records there when they run. Neither of them records the state of the round itself: how many items are in each phase, how long an item stayed in a phase, which questions wait on the operator and how long the operator took to answer, what the reviews found, what the retrospective noted, and what `bin/factory status` shows under Attention. That state lives in the boards and in the answer of `bin/factory status --json`, which change as the round progresses.

This feature makes `bin/telemetry.py` read that state at intervals, a *sample*, and turn each sample into records of the spool:

| Source | Records |
| --- | --- |
| `bin/factory status --json` | the gauges of the factory (`factory.items`, `factory.agents`, `factory.questions.blocking`, `factory.questions.non_blocking`, `factory.lock.held_seconds`, `factory.disk.free_gb`, `factory.disk.min_free_gb`, `factory.attention.count`), and a log for each new line under Attention |
| the Items table of `board/STATUS.md` | a line of the transition log for each phase an item enters, and a span `item.phase` for each phase an item leaves |
| the questions and decisions of `board/STATUS.md` | a log `operator.question` for each question, also one answered before a sample saw it, a log `operator.decision` for each answer, with the time it waited |
| the Findings table of each item's board | a log `review.finding.opened` when a finding opens, and a log `review.finding.closed`, with the time it stayed open, when it closes |
| the Signals of `RETRO.md` | a log `retro.signal` for each signal |
| the `gen_ai.chat` spans that an export cycle sends (revision of item F) | the histograms `gen_ai.client.token.usage` and `gen_ai.client.operation.duration`, and the sum `factory.cost.usd` |
| the Claude Code session files that have ended (revision of item F) | the sum `factory.cost.usd`, with the total cost that the CLI recorded for the session |

The daemon samples by itself. `bin/factory agents up` starts the daemon when telemetry is enabled, so a round that starts its team exports without another command. `bin/factory status` says, in its text, how far the export is behind.

The revision of round `wf-otel-r2` fixes what the data of the round before showed. Every span of an item carried the phase that the board showed when the span was exported, so a replay at the end of the round gave `integrated` to the spans written while the specification was drafted. The logs of the findings had the time of the export, and no way to tell when a finding was closed. A question answered before any sample saw it left a decision and no question. Now each sample appends the phases it finds to an append-only *transition log*; the phase of a span of a session is read from that log at the time of the span, and never from the board; the logs of the board name the item and the `item.phase` span they happened in; and a finding has an opening and a closing event.

A second revision of round `wf-otel-r2` (item F, audit TEL-10) adds what a backend needs to watch the team while the round runs. The gauge `factory.agents` counted agents per status, so a chart could say that two agents were idle but not which ones; it now has one point per agent, with its name, its role and its status, so the state of each agent over time is a series. The disk has its limit beside its free space, as a gauge, so a dashboard can draw the line under which `bin/factory status` warns. And the responses of the models, which `agent-session-tracing` turns into `gen_ai.chat` spans, also become the metrics of the OpenTelemetry semantic conventions for generative AI clients: the tokens and the duration of each response as histograms, and the cost that a CLI estimated as a sum, per agent, model and item: pi records it with each response, Claude Code once for a whole session, which is added when the session has ended. These metrics are made by the export cycle from the spans it sends, as the histograms of the locks are made by `script-event-hooks` from its `lock.run` spans, so the spool keeps its record version 1 with gauges only.

**Revision `item-id-records` (round `wf-r3`, 2026-12-06).** An `item.phase` span is in the trace of its item, but it does not carry the attribute `factory.item.id`, which the board logs of the same item carry (`R14.AC1`): a backend that filters on the attribute finds the findings of an item and not how long it stayed in each phase (round `wf-otel-r2`, manual test). This revision adds `R4.AC9`.

**Revision `close-session-costs` (round `wf-r3`, 2026-12-06).** Claude Code writes the recorded cost of a session only when the session ends, so the cost of a session still running at the final export of `bin/factory close` is not in that export. In round `wf-otel-r2` those sessions held 67% of the output tokens of the round (its question 81). The session files of this machine show when the line is written (round `wf-r3`, read on 2026-12-06): 50 files end with one `cost-state` line written after a `/clear`, and three end with one written in the same second as `agents.py remove` closed the pane of their agent. The sessions still running had none. The close of a round already ends them: step 6 of the skill's guide runs `bin/factory close`, stops the agents with `bin/factory agents remove` after the operator's OK, and runs `bin/factory close --remove-merged`, whose final export adds the costs written in between (`R17.AC5`; checked on a fixture in round 0 of this revision). By the operator's decision (question 6 of round `wf-r3`, option (c)), this revision sends nothing to the agents. Instead, the first run says on standard error which Claude Code agents still have an open session, and that their cost reaches the export after they are stopped and `bin/factory close` runs again; the guide says the same next to the close steps (`R19`).

**Revision `readers-out` (stage 2, 2026-12-09).** Stage 2 removes `scripts/status.py`, `scripts/metrics.py` and `scripts/close.py` and replaces them with `bin/factory status` (`factory-status`), `bin/factory metrics` (`factory-metrics`) and `bin/factory close` (`factory-close`). `scripts/telemetry_sampler.py` now invokes `bin/factory status --json` (reporting its failure naming `bin/factory status`), `bin/factory status` carries the `telemetry:` lag line (`R1.AC3`, `R11`) while preserving format 1 of `--json`, and `bin/factory close` carries the open Claude Code session warning (`R19`). The Python telemetry sampler continues to read the generated Markdown boards until stage 4.

**Revision `setup-out` (stage 3, 2026-12-10).** Stage 3 removes `scripts/agents.py` (alongside the other stage-3 scripts) and replaces it with `bin/factory agents` (`factory-agents`). `R1.AC2` and `R10.AC1`–`R10.AC5` now govern `bin/factory agents` (`factory-agents` `R6.AC1` and `R6.AC7`–`R6.AC9`), and `R19.AC8` checks step 6 of `SKILL.md` for `bin/factory agents remove` in place of `agents.py remove`. `scripts/telemetry.py` (and its modules) stays Python until stage 4.

In this document:

- *telemetry is enabled* and *telemetry is disabled*, *a setting*, *the spool*, *a record*, *the content* of a record, *the daemon*, *the mock collector* and *spool record version 1* have the meanings that the requirements and the design of `otel-core-and-exporter` give them. In short: telemetry is enabled when `OTEL_EXPORTER_OTLP_ENDPOINT` is set and not empty and `OTEL_SDK_DISABLED` is not `true`; a setting is read from the environment, or else from `factory.env`, and the environment wins; the content is exported only when `FACTORY_OTEL_CAPTURE` is `full`; the daemon is the background process that `bin/telemetry.py --daemon` starts;
- *a sample* is one reading of the factory folder by `bin/telemetry.py`: one run of `bin/factory status --json`, and one reading of `board/STATUS.md`, of the boards of the items and of `RETRO.md`. Its records are appended to the spool; the export sends them as it sends any record;
- *the time of a sample* is the time at which it began;
- *an item* is a row of the table under `## Items` of `board/STATUS.md`, named by its Item cell;
- *the board of an item* is the file `board/<item>-<feature>.md` generated for that item;
- *the phase of an item* is read from its Phase cell, without the marks of Markdown and ignoring case: the first of `queued`, `preparation`, `reproduction`, `spec`, `round 0`, `implementation`, `review`, `delta`, `ready`, `integrated`, `delivered`, `merged`, `done` and `dropped` that the cell starts with, or `other` when it starts with none of them; it is written with `_` in place of a space, so `round 0` is `round_0`;
- *a question line* is a line under `### Blocking` or `### Non-blocking` of `## Waiting on the operator` that starts with `- **<n>**`; its *number* is `<n>`, and when it is written as the template of `board/STATUS.md` writes it, `- **<n>** (YYYY-MM-DD HH:MM, <item>) — <text>`, its *asked time* and its *item* are the time and the item in the brackets;
- *a decision line* is a line under `## Decisions` that starts with `- YYYY-MM-DD HH:MM`; its *decided time* is that time, its *question* is the number after `question`, its *asked time* the time after `asked`, and its *mark* `(as recommended)` or `(changed)` at its end, when it has them;
- *a finding row* is a row of the table under `### Findings` of the board of an item, with the columns `Finding`, `Severity`, `What`, `Owner` and `State`; a row whose Finding cell holds `<` is the template's and is not a finding. Its *state* is the first word of its State cell, in lowercase;
- *a signal line* is a line under `## Signals` of `RETRO.md` written as `- YYYY-MM-DD HH:MM · <who> · <fact> · <source>`;
- *an Attention line* is one text of the list `attention` of `bin/factory status --json`;
- *the sampler state* is what samples remember between runs, in `state/telemetry/lifecycle.json`;
- *the transition log* is the file `state/telemetry/phases.jsonl`: one line for each time a sample found an item in a phase other than the last one the log holds for it, with the time of that sample, the item, the phase it left (none for the first line of an item) and the phase it entered;
- *the phase of an item at a time* `t` is the phase entered by the last line of the transition log for that item whose time is not after `t`; an item has no phase at `t` when no such line exists;
- *the root span of an item* is the span that `agent-session-tracing` makes the one root of the item's trace;
- *a span of a session* is a span that `bin/telemetry.py` makes from the session file of an agent, as `agent-session-tracing` defines them; *a board log of an item* is an `operator.question`, `operator.decision`, `review.finding.opened` or `review.finding.closed` log that names an item;
- *a finding opens* when a sample finds a finding row that no earlier sample recorded for that item, or finds it in the state `open` while the last state recorded for it is another; it *closes* when a sample finds it in a state other than `open` while the last state recorded for it is `open` or none. A finding that the first sample to see it finds closed opens and closes in that sample;
- *the round* of a finding is the number written before the first `.` of its Finding cell, when it is written in digits: `0.3` is of round 0;
- *a response* is a `gen_ai.chat` span that `agent-session-tracing` makes from a session file; *the metrics of the responses* are `gen_ai.client.token.usage`, `gen_ai.client.operation.duration` and `factory.cost.usd`;
- *the recorded cost of a Claude Code session* is the number in the field `totalCostUSD` of the last line of type `cost-state` of its session file, the total that the CLI writes for the whole session when the session ends, by `/clear` or by the end of its process (revision `close-session-costs`, Introduction); *the item of a session* is the item in whose trace `agent-session-tracing` put the last response of its session file, and a session whose last response is in the trace of the round has none;
- *the disk limit* is the number of free gigabytes under which `bin/factory status` lists the disk under Attention: the value of `FACTORY_LOW_DISK_GB` in its environment, or 20 when it is unset or empty;
- *a Claude Code agent of the factory* is an agent whose row of `team.tsv` has the kind `claude` and that Herdr lists, by its name, in the pane that `state/panes.tsv` records for it, as `bin/factory close` finds the agents that run;
- *the open session* of a Claude Code agent of the factory is the newest of the Claude Code session files that `agent-session-tracing` reads for the factory and gives to that agent, when that file has no line of type `cost-state`.

<!-- assumed (revision close-session-costs): the operator chose, at question 6 of round `wf-r3`, to keep the team as it is at the first run: no `/clear` and no end of an agent from `bin/factory close`. The line of `R19.AC1` is written whatever the status of the agent, since the operator stops every agent before the second run. -->
<!-- assumed (revision close-session-costs): the lines are written only while telemetry is enabled, because only the export misses the cost (operator's answer). -->

<!-- assumed: the times of the boards (YYYY-MM-DD HH:MM) are local times of the machine, as `date "+%Y-%m-%d %H:%M"` writes them for every agent of the factory (source: references/running.md and the Rules of a factory's PLAN.md). -->
<!-- assumed: `delta` is a phase of this feature although the template of STATUS.md does not list it: PLAN.md, Queue row D, names it among the phases of an item, and an orchestrator that writes a delta pass in the Phase cell starts the cell with that word. Any other text is `other`. -->
<!-- assumed: the texts that agents and the operator write in the boards (a question, a decision, the What of a finding, the fact of a signal) and the texts of Attention, which quote owners, paths and the output of a factory's own checks, are content: exported only in `full` capture, as the command lines and notification bodies of `script-event-hooks` are (source: constitution, hard invariant 5). -->
<!-- assumed: `incidents.log` is not read by this feature. It is the lock folder's file, shared by every factory of the machine, and its lines do not name the factory that wrote them; each line that this factory's `bin/factory lock` writes is already a log of `script-event-hooks` (R4 there), and a resource that another factory left dirty is a line under Attention, which R8 records. -->
<!-- assumed: `bin/factory status --json` keeps its keys and its format 1 unchanged, enabled or disabled; the lag of the export is a line of the text only. A new key is allowed by the format's own rule, but the format is a contract that PLAN.md reserves to the operator, and nothing here needs one. -->
<!-- assumed (revision wf-otel-r2): the samples are the only writer of the transition log. The Phase cell is edited by hand, by the orchestrator, so no script runs when a phase changes; a script that agents would call to change a phase would change the process of the factory and still miss the edits made by hand. The time of a transition is the time of the sample that found it, which is up to one sample interval late (60 seconds with the daemon), and the same time bounds the `item.phase` spans, so the phase of a span always agrees with the `item.phase` span that contains it (source: audit TEL-02, which proposes an append-only log; PLAN.md, "Goal": the daemon runs live through the round). -->
<!-- assumed (revision wf-otel-r2): the transition log lives in `state/telemetry/`, not in `board/` as the audit proposes: it is written only while telemetry is enabled (NFR2), and `board/` holds what people write. Its lines carry no actor and no commit: a change of a Phase cell does not say who made it, and an item has a commit per repository. -->
<!-- assumed (revision wf-otel-r2): the phases keep the vocabulary of this document (`spec`, `round_0`, `implementation`, `review`, …), not the names of the audit (`spec_review`, `implement`, `code_review`, `verify`), so that `factory.items`, the `item.phase` spans and every span of an item use one set of values. A span of a session used the first word of the Phase cell as it was written (`round` for `round 0 (design)`); it now uses the phase as defined here. -->
<!-- assumed (revision wf-otel-r2): `factory.item.phase` on the spans of sessions moves from `agent-session-tracing` (its R4.AC7, "its phase when the span is exported") to this document, which owns the transition log; that clause of `agent-session-tracing` is removed by its own revision (item A of round wf-otel-r2), or else revised after it. See C8. -->
<!-- assumed (revision wf-otel-r2): a board log carries the span id of the `item.phase` span it happened in, not of the agent turn that wrote the line, as the audit TEL-11 proposes. A sample sees a line of a board, not the edit that made it: an edit can come from a tool call, from a shell command or from the operator's editor, and no part of the factory ties a line to a turn. -->
<!-- assumed (revision wf-otel-r2): `item.phase` spans are children of the root span of their item, and the spans of sessions are not their children. A conversation can go on across a change of phase, and a child would then end after its parent, which the round asks never to happen (PLAN.md, "Goal"). The phase of each span of a session is its attribute `factory.item.phase` (R13). -->
<!-- assumed (revision of item F): `factory.agents` keeps its name and becomes one point per agent of `team.tsv`, value 1, with `agent.name`, `agent.role` and `agent.status`, rather than a second gauge per agent beside the counts: a sum by `agent.status` gives the counts of before, and the zero point of `R3.AC11` closes the series of a status that an agent left, so the state of each agent over time is drawn from one metric (source: audit TEL-10, which offers both shapes; PLAN.md, Queue row F, "`factory.agents` per agent name and role"). -->
<!-- assumed (revision of item F): the statuses are those of `bin/factory status --json` (the status of Herdr, `not running`, or `?`). A status `waiting_lock`, which the audit names, is not one: no part of the factory tells the sampler that an agent waits for a lock. The waits for locks are the `lock.run` spans and the histogram `factory.lock.wait.duration` of `script-event-hooks` (item E). -->
<!-- assumed (revision of item F): the sample interval stays 60 seconds, the default that `bin/factory agents up` gives the daemon, so a series gets about 60 points an hour rather than the 120 that the audit counts with 30 seconds; `--sample-interval 30` gives those. The daemon of `R10` already samples through the round: the single final point that the audit saw came from a round whose factory was made before this feature was merged. -->
<!-- assumed (revision of item F): the metrics of the responses are made by the export cycle from the `gen_ai.chat` spans it sends, with delta temporality, as `script-event-hooks` (item E, its R10 and R12) makes its histograms and sums from the `lock.run` spans; a sample does not read the sessions. The names, units, attributes and bucket bounds of the two histograms are those of the OpenTelemetry semantic conventions for generative AI client metrics; `factory.cost.usd` is a name of the factory, since the conventions define no cost. -->
<!-- assumed (revision of item F): `gen_ai.client.token.usage` has an observation for each of the four token counts of a response, with `gen_ai.token.type` = `input`, `output`, `cache_read` and `cache_creation`. The conventions name `input` and `output`; the two cache types are added because the audit asks for them. `input` counts every input token, the cache read and written included, as `gen_ai.usage.input_tokens` does (`agent-session-tracing` R2.AC4), so the two cache types are parts of `input` and are never added to it. -->
<!-- assumed (revision of item F): `factory.cost.usd` adds the `factory.cost.estimated_usd` of the responses that carry it. pi records a cost with each response; Claude Code records one for a whole session when it ends, which no response carries (`agent-session-tracing` R2.AC6), so the cost of a Claude Code session is added once, from its recorded cost, when its session file has ended as `agent-session-tracing` defines it (another session file of the same agent starts after its last line, or the final export runs). Its unit is `{USD}`, an annotation in the form of the conventions' units. -->
<!-- assumed (revision of item F, round 0 of the contract fix of question 101): a negative `factory.cost.estimated_usd` is added as 0, so `R17.AC3` (a monotonic sum) wins over `R17.AC1` on that input; no check provokes a negative cost, so this case is not proven. -->
<!-- assumed (revision of item F, operator's decision 70): the cost of a Claude Code session is one point for the whole session, with `agent.name`, `gen_ai.provider.name` and the item of the session, and no `gen_ai.request.model`: the CLI records one total for every model of the session, and splitting it by model, by turn or by item would be a cost computed from a table of prices or from tokens. A session that worked on two items gives its whole cost to the item of its last response. The last `cost-state` line counts, so a session whose file grows after its cost was counted, and ends again with a higher total, adds the difference (`R17.AC7`); a lower total adds nothing, so a resumed session whose total restarts lower is under-counted. The point is in the export cycle that finds the session ended. The CLI writes the `cost-state` line only when the session ends: a session still running when the final export runs has none, and adds no cost (`R17.AC8`) (round 0 of the design, finding 0.1; operator's question 81, option A). Revision `close-session-costs` (round `wf-r3`): the end of the process writes the line too, so the second run of `bin/factory close`, after the agents are stopped, exports those costs, and the first run names the sessions still open (`R19`). -->
<!-- assumed (revision of item F): the disk limit is read from the environment, as `bin/factory status` reads it, and not from `factory.env`: the sample runs `bin/factory status` with its own environment, so both read the same value. A value that `bin/factory status` cannot read as an integer makes it fail, and the sample then writes no gauge (`R2.AC6`). -->

## Requirements

### R1 Nothing changes while telemetry is disabled

**User Story:** As an operator who does not use telemetry, I want the scripts of the factory to behave as they do today, so that this feature costs me nothing.

#### Acceptance Criteria

1. `R1.AC1` WHILE telemetry is disabled, WHEN `bin/telemetry.py --sample` runs, the system SHALL leave `state/telemetry/` as it was, creating, changing and removing no file there.
   - Acceptance check: with the endpoint unset, a board with items, questions, decisions, findings and signals, and the mock collector listening, a listing of `state/telemetry/` with sizes is the same before and after the run (a missing folder stays missing), and the mock collector has received no request.
2. `R1.AC2` WHILE telemetry is disabled, WHEN `bin/factory agents up` runs, the system SHALL run no `bin/telemetry.py`.
   - Acceptance check: with `bin/telemetry.py` of the scratch factory replaced by a stand-in that records each call, `bin/factory agents up` with a stand-in Herdr leaves the stand-in's record empty, with the endpoint unset and with `OTEL_SDK_DISABLED=true`.
3. `R1.AC3` WHILE telemetry is disabled, WHEN `bin/factory status` runs, the system SHALL print the text that it prints without telemetry.
   - Acceptance check: the output of `bin/factory status` has no line that starts with `telemetry:`, with the endpoint unset and with `OTEL_SDK_DISABLED=true`; the Go tests of `factory-status` pass.
4. `R1.AC4` WHILE telemetry is disabled, WHEN `bin/telemetry.py --sample` runs, the system SHALL exit with status 0.
   - Acceptance check: the runs of `R1.AC1` exit 0, with the endpoint unset and with `OTEL_SDK_DISABLED=true`.

### R2 Taking samples

**User Story:** As an operator, I want the state of the round read at regular intervals while the round runs, and on demand, so that the backend follows the round without anyone running a command for it.

#### Acceptance Criteria

1. `R2.AC1` WHILE telemetry is enabled, WHEN `bin/telemetry.py --sample` runs, the system SHALL take one sample and append its records to the spool.
   - Acceptance check: in a scratch factory with two items, one question and one Attention line, after `--sample` the spool holds the metric records of R3 with the time of that sample, and `bin/telemetry.py --once` exports them to the mock collector.
2. `R2.AC2` WHEN `bin/telemetry.py --sample` runs, the system SHALL send no request to the endpoint.
   - Acceptance check: with the endpoint at a listening mock collector, `--sample` appends records and the mock collector has received no request.
3. `R2.AC3` WHEN `bin/telemetry.py --once` runs, the system SHALL take no sample.
   - Acceptance check: in a scratch factory with items and questions and no spool, `--once` exits 0, sends no request, and leaves no `events.jsonl`, no `lifecycle.json` and no `phases.jsonl`.
4. `R2.AC4` WHILE the daemon runs, the system SHALL take a sample when the daemon starts, and another each time the sample interval has passed since the last one began: 60 seconds, or the seconds that the option `--sample-interval` of `--daemon` gives.
   - Acceptance check: with `--daemon --interval 0.2 --sample-interval 1`, after 3.5 seconds the mock collector has received `factory.items` points with 3 or 4 distinct times, each at least 0.9 seconds after the one before; with `--daemon --interval 0.2` alone, after 3 seconds it has received them with one time.
5. `R2.AC5` IF `--sample-interval` is given without `--daemon`, or with a value that is not a finite number greater than 0, THEN the system SHALL exit with status 2 and print its usage on standard error.
   - Acceptance check: `--once --sample-interval 1`, `--daemon --sample-interval 0` and `--daemon --sample-interval nan` each exit 2, with the usage on standard error and no daemon running after them.
6. `R2.AC6` IF `bin/factory status --json` exits with a status other than 0, prints no JSON object, or has not ended after 60 seconds, THEN the system SHALL write no record of R3 and R8 for that sample.
   - Acceptance check: with `bin/factory` replaced by a stand-in that exits 1, then by one that prints `not json`, then by one that sleeps past the limit, each `--sample` appends no metric record and no `factory.attention` log, and the stand-in that sleeps is no longer running when `--sample` returns.
7. `R2.AC7` IF `bin/factory status --json` fails as in `R2.AC6`, THEN the system SHALL still write the records of R4 to R7 for that sample.
   - Acceptance check: with the stand-in that exits 1 and a board with a new question, a new decision, a new finding and a new signal, `--sample` appends one `operator.question`, one `operator.decision`, one `review.finding.opened` and one `retro.signal` record.
8. `R2.AC8` IF `bin/factory status --json` fails as in `R2.AC6`, THEN `bin/telemetry.py --sample` SHALL exit with status 1 and print on standard error one line that names `bin/factory status`, with no Python traceback.
   - Acceptance check: the three runs of `R2.AC6` each exit 1 with one error line naming `bin/factory status` and no line `Traceback`.
9. `R2.AC9` WHILE the daemon runs, IF a sample fails, THEN the daemon SHALL keep running and take the next sample at its interval.
   - Acceptance check: with the stand-in that exits 1, `--daemon --interval 0.2 --sample-interval 1` is still running after 2.5 seconds; once the stand-in is replaced by the real `bin/factory`, `factory.items` points reach the mock collector with no other command.

### R3 Gauges of the factory

**User Story:** As an operator, I want the numbers of the round as time series in my backend, so that I can see at a glance where items wait, how busy the team is, and what holds the round.

Each metric is a gauge of spool record version 1, named and measured as this table says. Its values come from the answer of `bin/factory status --json` of that sample, and `factory.disk.min_free_gb` from the disk limit.

| Metric | Unit | One point for each | Attributes of a point | Value |
| --- | --- | --- | --- | --- |
| `factory.items` | `{item}` | phase that has at least one item | `factory.item.phase` | the number of items in that phase |
| `factory.agents` | `{agent}` | agent of `team.tsv` | `agent.name`, `agent.role` (when its row has a role), `agent.status` | 1 |
| `factory.questions.blocking` | `{question}` | sample | none | the number of blocking questions |
| `factory.questions.non_blocking` | `{question}` | sample | none | the number of non-blocking questions |
| `factory.lock.held_seconds` | `s` | resource held | `lock.resource`, `lock.held_by` | the seconds since the holder took the resource |
| `factory.disk.free_gb` | `GBy` | sample | none | the free space of the disk of the factory folder, in gigabytes |
| `factory.disk.min_free_gb` | `GBy` | sample | none | the disk limit |
| `factory.attention.count` | `{line}` | sample | none | the number of Attention lines |

#### Acceptance Criteria

1. `R3.AC1` WHEN a sample has the answer of `bin/factory status --json`, the system SHALL write one `factory.items` point for each phase that at least one item is in, with that phase as `factory.item.phase` and the number of items in it as value.
   - Acceptance check: with items whose phases in `bin/factory status --json` are `spec` (two items), `round 0` (one item) and an unrecognized phase (one item), the exported points are `spec` 2, `round_0` 1 and `other` 1, and no other.
2. `R3.AC2` WHEN a sample has the answer of `bin/factory status --json`, the system SHALL write one `factory.agents` point for each agent of that answer, with its name as `agent.name`, its role as `agent.role` when it has one, its status as `agent.status`, and the value 1.
   - Acceptance check: with a team `t-spec` (role `spec`), `t-impl` (role `implementer`) and `t-rev` (role `reviewer`), and a stand-in Herdr that reports `t-spec` `working` and `t-impl` `idle`, the points are (`t-spec`, `spec`, `working`, 1), (`t-impl`, `implementer`, `idle`, 1) and (`t-rev`, `reviewer`, `not running`, 1), and no other; after `t-spec` turns `idle`, the next sample writes (`t-spec`, `spec`, `working`, 0) once, by `R3.AC11`, and (`t-spec`, `spec`, `idle`, 1).
3. `R3.AC3` WHEN a sample has the answer of `bin/factory status --json`, the system SHALL write one `factory.questions.blocking` point whose value is the number of blocking questions in that answer.
   - Acceptance check: with two open blocking questions and one open non-blocking question, the point is 2; with none, it is 0.
4. `R3.AC4` WHEN a sample has the answer of `bin/factory status --json`, the system SHALL write one `factory.questions.non_blocking` point whose value is the number of non-blocking questions in that answer.
   - Acceptance check: with the questions of `R3.AC3`, the point is 1; with none, it is 0.
5. `R3.AC5` WHEN a sample has the answer of `bin/factory status --json`, the system SHALL write one `factory.lock.held_seconds` point for each resource held in the lock folder of the factory, with `lock.resource`, `lock.held_by` (`this factory` or `another factory`, as `bin/factory status` says it), and the seconds since the time of its holder's owner line as value.
   - Acceptance check: with a lock folder of the scratch factory where the test wrote a held lock whose owner line says it was taken 120 seconds before the sample, the point has its resource name, `this factory`, and a value of at least 120 and at most 120 plus the seconds the test measured around the sample.
6. `R3.AC6` IF the owner line of a held resource has no time that can be read, THEN the system SHALL write no `factory.lock.held_seconds` point for that resource.
   - Acceptance check: a held lock whose owner file holds `unsigned` gives no point, and the points of the other metrics are written.
7. `R3.AC7` WHEN a sample has the answer of `bin/factory status --json`, the system SHALL write one `factory.disk.free_gb` point whose value is the free space that the answer gives.
   - Acceptance check: the value is within 1 of the free gigabytes that the test reads for the scratch factory's disk just before and after the sample.
8. `R3.AC8` WHEN a sample has the answer of `bin/factory status --json`, the system SHALL write one `factory.attention.count` point whose value is the number of Attention lines of the answer.
   - Acceptance check: with a dirty resource and a disk below its limit (`FACTORY_LOW_DISK_GB` above the free space), the value is 2; without them, 0.
9. `R3.AC9` The system SHALL give each metric of R3 the unit that the table of R3 gives it.
   - Acceptance check: each exported metric of a sample has the `unit` of the table.
10. `R3.AC10` The system SHALL give every metric point of a sample the time of that sample.
    - Acceptance check: all points of one `--sample` have one `timeUnixNano`, not before the test's clock reading just before the run and not after the one just after it.
11. `R3.AC11` WHEN a point that the previous sample wrote for a metric and its attributes has no counterpart in the sample that follows, the system SHALL write that point once with the value 0.
    - Acceptance check: after a sample with one item in `spec` and a lock held, the item moved to `review` and the lock removed, the next sample writes `factory.items` `spec` 0 and `factory.lock.held_seconds` 0 for that resource; the sample after it writes neither.
12. `R3.AC12` WHEN a sample has the answer of `bin/factory status --json`, the system SHALL write one `factory.disk.min_free_gb` point whose value is the disk limit.
    - Acceptance check: with `FACTORY_LOW_DISK_GB=35` in the environment of `--sample`, the point is 35; with it unset, 20; with it empty, 20.

### R4 How long each item stayed in each phase

**User Story:** As an operator, I want each phase of each item as a span in the item's trace, so that I can see where the time of an item went.

#### Acceptance Criteria

1. `R4.AC1` WHEN a sample finds an item in a phase other than the last one the transition log holds for it, the system SHALL write one span named `item.phase` for the phase the item left.
   - Acceptance check: after a sample with item `A` in `spec`, a second sample with the Phase cell of `A` changed to `round 0 (design)` appends exactly one `item.phase` record; a third sample with nothing changed appends none.
2. `R4.AC2` The system SHALL give each `item.phase` span the attribute `factory.item.phase`, the phase that the item left.
   - Acceptance check: the span of `R4.AC1` has `factory.item.phase` = `spec`; after the cell becomes `implementation`, the next span has `round_0`.
3. `R4.AC3` The system SHALL give each `item.phase` span the attribute `factory.item.next_phase`, the phase that the item entered.
   - Acceptance check: the span of `R4.AC1` has `factory.item.next_phase` = `round_0`.
4. `R4.AC4` The system SHALL give each `item.phase` span as start the time of the line of the transition log by which the item entered that phase, and as end the time of the line by which it left it.
   - Acceptance check: the test reads the clock just before and after each `--sample`, each a separate run; the exported start lies between the readings around the first sample, the end between those around the sample that found the change, and both are the times of the two lines that the transition log holds for `A`.
5. `R4.AC5` The system SHALL name in each `item.phase` record the item it is about.
   - Acceptance check: the span of `R4.AC1` is exported with the `traceId` of item `A` that `otel-core-and-exporter` defines.
6. `R4.AC6` The system SHALL give each `item.phase` span the boolean attribute `factory.item.phase.entry_seen`: true for a phase whose entry a sample saw, false for the phase in which the first sample that found the item found it.
   - Acceptance check: in `R4.AC2`, the `spec` span has `false` and the `round_0` span has `true`.
7. `R4.AC7` The system SHALL make each `item.phase` span a child of the root span of its item.
   - Acceptance check: after the export of the spans of `R4.AC2` and of the root span of item `A`, the `parentSpanId` of each `item.phase` span is the `spanId` of that root span.
8. `R4.AC8` IF the sampler state is reset as `R9.AC3` says, THEN the system SHALL write no `item.phase` span and no line of the transition log for an item whose phase is the last one the transition log holds for it.
   - Acceptance check: after a sample with `A` in `spec`, `lifecycle.json` replaced by `not json` and a second sample with nothing changed, the second sample appends no `item.phase` record and the transition log still has one line for `A`; a third sample with `A` in `implementation` gives an `item.phase` span for `spec` with `factory.item.phase.entry_seen` = `false` and the start of the first sample.

9. `R4.AC9` The system SHALL give each `item.phase` span the attribute `factory.item.id`, the item it is about.
   - Acceptance check: the `item.phase` span of `R4.AC1` carries `factory.item.id` = `A`, the item whose `traceId` it has.

### R5 Questions to the operator and their answers

**User Story:** As an operator, I want each question that the factory asked me, and each of my answers with the time it waited, in the backend, so that I can see how much of the round waited on me.

#### Acceptance Criteria

1. `R5.AC1` WHEN a sample finds a question line whose number no earlier sample recorded, from a question line or from a decision line, the system SHALL write one log with the attribute `event.name` = `operator.question`.
   - Acceptance check: a board with one question under Blocking and one under Non-blocking gives two `operator.question` logs after one sample, and none after a second sample.
2. `R5.AC2` The system SHALL give each `operator.question` log of a question line the attributes `operator.question.number`, the number of its line, and the boolean `operator.question.blocking`, true for a line under `### Blocking`.
   - Acceptance check: the logs of `R5.AC1` carry their numbers, and `true` and `false`.
3. `R5.AC3` The system SHALL give each `operator.question` log of a question line the boolean attribute `operator.question.by_default`, true for a line that says `Decided by default:` and false for any other.
   - Acceptance check: a non-blocking line with `Decided by default: A` has `true`; the blocking line of `R5.AC1` has `false`.
4. `R5.AC4` The system SHALL give each `operator.question` log of a question line the asked time of its line as its time, or the time of the sample for a line that has no asked time.
   - Acceptance check: a question asked `2026-12-04 09:30` is exported with the `timeUnixNano` of that local time; a line `- **7** — text` is exported with the time of its sample.
5. `R5.AC5` The system SHALL name in each `operator.question` log of a question line the item of its line that is an item of `## Items`, and no item for any other line.
   - Acceptance check: a question of item `A` is exported with the `traceId` of item `A`; one of `all` with the `traceId` of the round.
6. `R5.AC6` The system SHALL put the text of a question line in the content of its log, under the name `operator.question.text`.
   - Acceptance check: a question whose text holds a marker is exported in `full` capture with `operator.question.text` holding the marker; in `metadata` capture no received body holds the marker.
7. `R5.AC7` WHEN a sample finds a decision line that no earlier sample recorded, the system SHALL write one log with `event.name` = `operator.decision` and, when the line names its question, `operator.question.number`.
   - Acceptance check: a decision line `- 2026-12-04 10:15 — question 3 (asked 2026-12-04 09:30): A (as recommended)` gives one `operator.decision` log with `operator.question.number` = `3` after one sample, and none after a second sample.
8. `R5.AC8` WHEN the asked time of a decision is known, from its decision line or else from the question line with its number that an earlier sample recorded, the system SHALL give its log the integer attribute `wait_seconds`, the seconds from the asked time to the decided time.
   - Acceptance check: the log of `R5.AC7` has `wait_seconds` = 2700; a decision line of question 5 without `(asked …)`, after a sample that recorded question 5 asked `2026-12-04 09:00` and decided `2026-12-04 09:20`, has `wait_seconds` = 1200; a decision line without `(asked …)` of a question that no sample recorded has no `wait_seconds`.
9. `R5.AC9` WHEN a decision line has a mark, the system SHALL give its log the attribute `operator.decision.outcome`: `as recommended` or `changed`.
   - Acceptance check: the log of `R5.AC7` has `as recommended`; a line ending `(changed)` has `changed`; a line without a mark has no such attribute.
10. `R5.AC10` The system SHALL give each `operator.decision` log the decided time of its line as its time.
    - Acceptance check: the log of `R5.AC7` is exported with the `timeUnixNano` of `2026-12-04 10:15`, local time.
11. `R5.AC11` The system SHALL name in each `operator.decision` log the item with which an earlier sample recorded the question it names, and no item for a decision whose question no sample recorded with an item of `## Items`.
    - Acceptance check: after a sample that recorded question 3 of item `A`, a decision of question 3 is exported with the `traceId` of item `A`; a decision of a question that no sample recorded has the `traceId` of the round.
12. `R5.AC12` The system SHALL put the text of a decision line in the content of its log, under the name `operator.decision.text`.
    - Acceptance check: a decision whose text holds a marker is exported in `full` capture with `operator.decision.text` holding the marker; in `metadata` capture no received body holds the marker.
13. `R5.AC13` WHEN a sample finds a decision line that names a question whose number no sample recorded, from a question line or from a decision line, the system SHALL write one `operator.question` log with that number.
    - Acceptance check: a first sample of a board with the decision line of `R5.AC7` and no question line gives one `operator.question` log with `operator.question.number` = `3` and one `operator.decision` log; a question line `- **3** …` that appears afterwards gives no other `operator.question` log.
14. `R5.AC14` The system SHALL give the `operator.question` log of `R5.AC13` the asked time of the decision line as its time, or its decided time when the line has no asked time.
    - Acceptance check: the question log of `R5.AC13` has the `timeUnixNano` of `2026-12-04 09:30`, local time; with a decision line without `(asked …)`, it has the time of the decision.
15. `R5.AC15` The system SHALL give the `operator.question` log of `R5.AC13` neither `operator.question.blocking` nor `operator.question.by_default`.
    - Acceptance check: the question log of `R5.AC13` has neither attribute; the logs of `R5.AC2` and `R5.AC3` still have both.

### R6 Findings of the reviews

**User Story:** As an operator, I want each finding of a review in the trace of its item, with the time it opened and the time it closed, so that I can see what the reviews found and how long each finding stayed open.

#### Acceptance Criteria

1. `R6.AC1` WHEN a finding opens, the system SHALL write one log with `event.name` = `review.finding.opened`, naming the item of the board.
   - Acceptance check: the board of item `A` with the template's row and two open findings, `0.1` and `0.2`, gives two `review.finding.opened` logs with the `traceId` of item `A` after one sample, and none after a second sample.
2. `R6.AC2` The system SHALL give each `review.finding.opened` and `review.finding.closed` log the attributes `review.finding.id`, `review.finding.severity`, `review.finding.owner` and `review.finding.state`, from the cells Finding, Severity and Owner and the state of its row.
   - Acceptance check: a row `| 1.2 | major | … | wf-impl | open |` is exported with `1.2`, `major`, `wf-impl` and `open`; once its State cell reads `closed @ abc1234`, its closing log has `closed`.
3. `R6.AC3` WHEN a finding closes, the system SHALL write one log with `event.name` = `review.finding.closed`, naming the item of the board.
   - Acceptance check: after the State cell of `0.1` changes from `open` to `closed @ abc1234`, the next sample writes one `review.finding.closed` log for `0.1` and none for `0.2`; a row first seen as `left: out of scope` gives one `review.finding.opened` and one `review.finding.closed` log in that sample.
4. `R6.AC4` The system SHALL give the severity `WARN` to a `review.finding.opened` log of a `blocker` or a `major` whose state is `open`, and `INFO` to any other log of a finding.
   - Acceptance check: the opening log of an open major, the closing log of the same major, and the opening log of an open minor arrive with `severityText` `WARN`, `INFO` and `INFO`.
5. `R6.AC5` The system SHALL put the What cell of a finding row in the content of its logs, under the name `review.finding.text`.
   - Acceptance check: a finding whose What holds a marker is exported in `full` capture with `review.finding.text` holding the marker; in `metadata` capture no received body holds the marker.
6. `R6.AC6` The system SHALL give each log of a finding the time of the sample that wrote it.
   - Acceptance check: the test reads the clock just before and after each `--sample`; the `timeUnixNano` of the opening log of `0.1` lies between the readings around the first sample, and that of its closing log between those around the sample that found it closed.
7. `R6.AC7` WHEN a finding closes and an earlier sample wrote its last `review.finding.opened` log, the system SHALL give its `review.finding.closed` log the integer attribute `review.finding.resolution_seconds`, the seconds from the time of that opening log to the time of the closing log.
   - Acceptance check: the closing log of `0.1` has `review.finding.resolution_seconds` equal to its time minus the time of its opening log, in whole seconds; the closing log of the row first seen as `left: out of scope` has no such attribute.
8. `R6.AC8` WHEN the Finding cell of a finding row has a round, the system SHALL give each log of that finding the integer attribute `review.round`, its round.
   - Acceptance check: the logs of `0.1` have `review.round` = 0 and those of `1.2` have 1; a finding `x1` has no `review.round`.
9. `R6.AC9` WHEN a sample finds a finding row in a state other than `open` while the last state recorded for it is another state other than `open`, the system SHALL write no log for it.
   - Acceptance check: after `0.1` was closed, a State cell changed from `closed @ abc1234` to `left: duplicate` gives no log in the next sample; a change back to `open` gives one `review.finding.opened` log.

### R7 Signals of the retrospective

**User Story:** As an operator, I want the signals that the agents note for the retrospective next to the rest of the round, so that I can read each one against what was happening when it was noted.

#### Acceptance Criteria

1. `R7.AC1` WHEN a sample finds a signal line that no earlier sample recorded, the system SHALL write one log with `event.name` = `retro.signal`, naming no item.
   - Acceptance check: `RETRO.md` with two signal lines and, under Signals, the template's explanation line, gives two `retro.signal` logs with the `traceId` of the round after one sample, and none after a second sample.
2. `R7.AC2` The system SHALL give each `retro.signal` log the attributes `retro.who` and `retro.source`, the second and the last field of its line.
   - Acceptance check: `- 2026-12-04 11:00 · wf-spec · proof ran twice · board/D` is exported with `retro.who` = `wf-spec` and `retro.source` = `board/D`.
3. `R7.AC3` The system SHALL give each `retro.signal` log the time of its line as its time.
   - Acceptance check: the log of `R7.AC2` has the `timeUnixNano` of `2026-12-04 11:00`, local time.
4. `R7.AC4` The system SHALL put the fact of a signal line, its third field, in the content of its log, under the name `retro.fact`.
   - Acceptance check: a fact that holds a marker is exported in `full` capture with `retro.fact` holding the marker; in `metadata` capture no received body holds the marker.

### R8 What needs attention

**User Story:** As an operator, I want each new line that `bin/factory status` shows under Attention as an event of the round, so that I can see when something started to need me and what the factory was doing then.

#### Acceptance Criteria

1. `R8.AC1` WHEN a sample finds an Attention line that the sample before it did not have, the system SHALL write one log with `event.name` = `factory.attention` and the severity `WARN`, naming no item.
   - Acceptance check: a sample with a dirty resource gives one `factory.attention` log with `severityText` `WARN` and the `traceId` of the round.
2. `R8.AC2` WHEN an Attention line that the sample before had is still there, the system SHALL write no log for it.
   - Acceptance check: a second sample with the resource still dirty appends no `factory.attention` log; a third sample after the resource was cleared and a fourth after it was made dirty again append none and one.
3. `R8.AC3` The system SHALL put the text of an Attention line in the content of its log, under the name `factory.attention.text`.
   - Acceptance check: the log of `R8.AC1` is exported in `full` capture with `factory.attention.text` naming the resource; in `metadata` capture no received body holds the resource's name.

### R9 Each line once, across runs

**User Story:** As an operator, I want each event of the board exported once, also when the daemon restarts or a sample runs by hand, so that the backend counts what happened and not how often it was read.

#### Acceptance Criteria

1. `R9.AC1` WHEN a sample runs after an earlier sample of the same factory ended, the system SHALL write no record of R4 to R7 for a line or a state that an earlier sample recorded.
   - Acceptance check: two `--sample` runs, each a separate process, on a board with questions, decisions, findings and signals that does not change between them: the second appends metric records only.
2. `R9.AC2` WHEN a sample runs in a factory whose sampler state has recorded nothing, the system SHALL write a record for every question line, decision line, finding row and signal line present.
   - Acceptance check: a board made before the first sample, with two questions, two decisions, three findings and two signals, gives two, two, three and two records of the four kinds after it.
3. `R9.AC3` IF `state/telemetry/lifecycle.json` cannot be parsed, THEN the system SHALL rename it to `lifecycle.json.bad` and take the sample as one whose sampler state has recorded nothing.
   - Acceptance check: with `lifecycle.json` holding `not json`, `--sample` exits 0, `lifecycle.json.bad` holds `not json`, the records of `R9.AC2` are written, and a valid `lifecycle.json` is left.
4. `R9.AC4` WHEN a sample starts while another sample of the same factory runs, the system SHALL wait until that sample ends before it reads the sampler state.
   - Acceptance check: with a stand-in `bin/factory` that takes 1 second, two `--sample` runs started together leave each question, decision, finding and signal of the board recorded exactly once in the spool.
5. `R9.AC5` IF `board/STATUS.md`, the board of an item or `RETRO.md` is missing or cannot be read, THEN the system SHALL write no record from that file and the records of the others.
   - Acceptance check: a factory with no `RETRO.md` and one with an unreadable board of item `A` each exit 0 from `--sample`, and write the records of the other files.

### R10 The daemon starts with the team

**User Story:** As an operator who turned telemetry on, I want the exporter running as soon as the team is started, so that I do not have to remember a command at the start of every round.

#### Acceptance Criteria

1. `R10.AC1` WHILE telemetry is enabled, WHEN `bin/factory agents up` has started the agents of the team, the system SHALL run `bin/telemetry.py --daemon`.
   - Acceptance check: with a stand-in Herdr and the endpoint at a mock collector, after `up` returns `bin/telemetry.py --status` says that a daemon runs, and records appended later reach the mock collector with no other command.
2. `R10.AC2` WHEN `bin/factory agents up` runs `bin/telemetry.py --daemon`, the system SHALL print on standard output the line that it printed.
   - Acceptance check: the output of `up` has a line `telemetry: daemon started (pid N)`, or `telemetry: a daemon runs (pid N)` when a daemon already ran, with the pid that `--status` shows.
3. `R10.AC3` IF `bin/telemetry.py --daemon` exits with a status other than 0 or cannot be run, THEN `bin/factory agents up` SHALL exit with the status it gives with telemetry disabled.
   - Acceptance check: with `bin/telemetry.py` replaced by a stand-in that exits 1, and with it removed, `up` exits 0 and the agents are started.
4. `R10.AC4` IF `bin/telemetry.py --daemon` exits with a status other than 0 or cannot be run, THEN `bin/factory agents up` SHALL print on standard error one line that says the telemetry daemon did not start, with no stack trace.
   - Acceptance check: in the two runs of `R10.AC3`, the error output has one such line and no stack trace (no `Traceback` or `goroutine`).
5. `R10.AC5` WHEN `bin/factory agents` runs `up --dry-run`, `add`, `remove`, `list` or `kinds`, or `up` stops before it starts an agent, the system SHALL run no `bin/telemetry.py --daemon`.
   - Acceptance check: with telemetry enabled and a stand-in `bin/telemetry.py` that records each call, those runs, and an `up` refused because an agent already runs, leave no call with `--daemon`.

### R11 The lag of the export in `bin/factory status`

**User Story:** As an operator, I want `bin/factory status` to tell me whether the telemetry is behind, so that I can trust what the backend shows or know that it is late.

#### Acceptance Criteria

1. `R11.AC1` WHILE telemetry is enabled, WHEN `bin/factory status` runs without `--json`, the system SHALL print one line that starts with `telemetry:` and gives the bytes of the spool not yet exported, whether the daemon runs, and the time and result of the last export cycle, or that none ran.
   - Acceptance check: with a spool of 300 bytes that a failed `--once` left unexported, the line names 300 bytes, no daemon, and a failure with its time; after a successful `--once` and `--daemon`, it names 0 bytes, a running daemon, and a success; before any export cycle, it says that none ran.
2. `R11.AC2` The system SHALL keep the keys and the `format` of the output of `bin/factory status --json` as they are without telemetry, with telemetry enabled or disabled.
   - Acceptance check: the set of keys of the JSON object, and of each of its entries, is the same with the endpoint set as with it unset, and `format` is 1.
3. `R11.AC3` WHEN `bin/factory status` runs, the system SHALL create, change and remove no file under `state/telemetry/`.
   - Acceptance check: a listing of `state/telemetry/` with sizes is the same before and after `bin/factory status` and `bin/factory status --json`, with a daemon running and without, and a missing folder stays missing.
4. `R11.AC4` IF the files of `state/telemetry/` that the line of `R11.AC1` reads are missing or cannot be parsed, THEN `bin/factory status` SHALL print that line with what it could read, and exit with status 0, with no stack trace.
   - Acceptance check: with no `state/telemetry/`, and with its cursor and result files holding `not json`, `bin/factory status` exits 0, prints a `telemetry:` line, and prints no stack trace.

### R12 The transition log

**User Story:** As an operator, I want each change of phase of each item kept as it was found, in a file that only grows, so that the phase of anything that happened in the round can be read later, whatever the board says by then.

#### Acceptance Criteria

1. `R12.AC1` WHEN a sample finds an item in a phase other than the last one the transition log holds for it, or an item that the transition log does not hold, the system SHALL append one line to the transition log with the time of the sample, the item, the phase it left (none for an item that the log does not hold) and the phase it entered.
   - Acceptance check: three samples with the Phase cell of `A` at `spec (requirements)`, `spec (design)` and `round 0 (design)` leave two lines for `A`: none to `spec` with the time of the first sample, and `spec` to `round_0` with the time of the third.
2. `R12.AC2` WHEN a sample finds every item in the last phase the transition log holds for it, the system SHALL leave the transition log as it was.
   - Acceptance check: a second sample of an unchanged board leaves the bytes and the modification time of `phases.jsonl` as they were.
3. `R12.AC3` The system SHALL change and remove no line of the transition log once written.
   - Acceptance check: across the samples of `R12.AC1`, `R4.AC8` and `R9.AC3`, the content of `phases.jsonl` after each sample starts with its whole content before it.
4. `R12.AC4` IF a line of the transition log cannot be parsed, THEN the system SHALL read the other lines as if that line were not there, and leave it in place.
   - Acceptance check: with a line `not json` between the two lines of `A`, a sample of an unchanged board exits 0 and appends no line, an export resolves the phases of `R13.AC1` from the two valid lines, and the line `not json` is still in the file.
5. `R12.AC5` WHEN an export cycle runs, the system SHALL create, change and remove no transition log.
   - Acceptance check: `--once` with a board whose phases differ from the last lines of `phases.jsonl` leaves its bytes as they were; without `phases.jsonl`, it creates none.

### R13 The phase of a span of a session, at the time of the span

**User Story:** As an operator, I want each span of an agent's session to carry the phase its item was in when the span happened, so that I can measure the cost and the time of each phase, also from an export run after the round.

#### Acceptance Criteria

1. `R13.AC1` WHEN the system exports a span of a session in the trace of an item, it SHALL give it the attribute `factory.item.phase`, the phase of that item at the start of the span.
   - Acceptance check: with a transition log that takes `A` to `spec` at `t0` and to `implementation` at `t1`, a Phase cell of `A` that reads `integrated`, and a session of item `A` with one turn that starts at `t0` plus 10 seconds and one at `t1` plus 10 seconds, `--once` exports the spans of the first turn with `spec` and those of the second with `implementation`, and no span with `integrated`.
2. `R13.AC2` IF the item of a span of a session has no phase at the start of the span, THEN the system SHALL export the span without `factory.item.phase`.
   - Acceptance check: with no `phases.jsonl` and the Phase cell of `A` at `integrated`, the spans of the session of `R13.AC1` have no `factory.item.phase`; with the log of `R13.AC1`, a turn that starts before `t0` has none either.
3. `R13.AC3` The system SHALL give a span of a session the same `factory.item.phase` in an export cycle after the round as in the first export cycle that sent it.
   - Acceptance check: the spans of `R13.AC1` exported by a first `--once` while the Phase cell reads `implementation`, then again by a `--once` with the cursors of `state/telemetry/` removed after the cell reads `integrated`, carry the same `factory.item.phase` in both exports.

### R14 The board logs in the trace of their item

**User Story:** As an operator, I want each question, decision and finding of an item placed in the item's trace, in the phase it happened in, so that I can query them by item and by phase and see them next to the work of that phase.

#### Acceptance Criteria

1. `R14.AC1` The system SHALL give each board log of an item the attribute `factory.item.id`, its item.
   - Acceptance check: the `review.finding.opened` log of `0.1` on the board of `A`, an `operator.question` of item `A` and the `operator.decision` of that question each carry `factory.item.id` = `A`; a question of `all` has no `factory.item.id`.
2. `R14.AC2` WHEN the item of a board log has a phase at the time of the log, the system SHALL give the log the attribute `factory.item.phase`, that phase.
   - Acceptance check: a finding opened while the transition log holds `A` in `round_0` has `factory.item.phase` = `round_0`, and its closing log, written after `A` moved to `implementation`, has `implementation`.
3. `R14.AC3` WHEN the item of a board log has a phase at the time of the log, the system SHALL give the log the `spanId` of the `item.phase` span of that phase of that item.
   - Acceptance check: after `A` moves from `round_0` to `implementation`, the `spanId` of the opening log of the finding of `R14.AC2` is the `spanId` of the exported `round_0` `item.phase` span of `A`, and differs from that of the `spec` span.
4. `R14.AC4` IF the item of a board log has no phase at the time of the log, THEN the system SHALL export the log without `factory.item.phase` and without a `spanId`.
   - Acceptance check: a question of item `A` asked `2026-12-04 09:30`, before the first line of `A` in the transition log, has neither.

### R15 The tokens of the responses

**User Story:** As an operator, I want the tokens that the models read and wrote as a metric per agent, model and item, so that I can chart them over the round without reading every span.

#### Acceptance Criteria

1. `R15.AC1` WHEN an export cycle exports a response, the system SHALL export, in the same cycle, the histogram `gen_ai.client.token.usage` with one observation of `gen_ai.usage.input_tokens` of the response, with `gen_ai.token.type` = `input`, and one of its `gen_ai.usage.output_tokens`, with `gen_ai.token.type` = `output`.
   - Acceptance check: a pi session with one response of `input` 4, `output` 196, `cacheRead` 1305 and `cacheWrite` 5824 gives a point of type `input` with `count` 1 and `sum` 7133, and a point of type `output` with `count` 1 and `sum` 196.
2. `R15.AC2` WHEN an export cycle exports a response, the system SHALL also count in `gen_ai.client.token.usage` one observation of its `gen_ai.usage.cache_read.input_tokens`, with `gen_ai.token.type` = `cache_read`, and one of its `gen_ai.usage.cache_creation.input_tokens`, with `gen_ai.token.type` = `cache_creation`.
   - Acceptance check: the response of `R15.AC1` gives a point of type `cache_read` with `sum` 1305 and one of type `cache_creation` with `sum` 5824, each with `count` 1.
3. `R15.AC3` The system SHALL give each point of `gen_ai.client.token.usage` the attributes `gen_ai.operation.name`, `gen_ai.provider.name` and `gen_ai.token.type`, and `gen_ai.request.model`, `agent.name` and `factory.item.id` when its responses carry them.
   - Acceptance check: the response of `R15.AC1`, of an agent `t-spec` started with a prompt that names item `A`, gives points with `chat`, `pi`, its model, `t-spec` and `A`; a response that names no item gives points without `factory.item.id`.
4. `R15.AC4` The system SHALL export `gen_ai.client.token.usage` with the unit `{token}`, delta temporality and the explicit bucket bounds 1, 4, 16, 64, 256, 1024, 4096, 16384, 65536, 262144, 1048576, 4194304, 16777216 and 67108864.
   - Acceptance check: each received point has the metric's `unit` `{token}`, `aggregationTemporality` 1 and `explicitBounds` equal to that list, and the observation 196 of `R15.AC1` is counted in the bucket above 64 and up to 256.

### R16 The duration of the responses

**User Story:** As an operator, I want the time each model took to answer as a histogram, so that I can see which models and agents wait longest for their answers.

#### Acceptance Criteria

1. `R16.AC1` WHEN an export cycle exports a response, the system SHALL export, in the same cycle, the histogram `gen_ai.client.operation.duration` with one observation equal to the seconds from the start to the end of that response.
   - Acceptance check: a pi response with `durationMs` 2500 gives a point with `count` 1 and `sum` 2.5; two responses of the same agent, model and item in one cycle, of 2500 and 500 milliseconds, give one point with `count` 2 and `sum` 3.0.
2. `R16.AC2` The system SHALL give each point of `gen_ai.client.operation.duration` the attributes `gen_ai.operation.name` and `gen_ai.provider.name`, and `gen_ai.request.model`, `agent.name` and `factory.item.id` when its responses carry them.
   - Acceptance check: the response of `R16.AC1` of `t-spec` on item `A` gives a point with `chat`, `pi`, its model, `t-spec` and `A`.
3. `R16.AC3` The system SHALL export `gen_ai.client.operation.duration` with the unit `s`, delta temporality and the explicit bucket bounds 0.01, 0.02, 0.04, 0.08, 0.16, 0.32, 0.64, 1.28, 2.56, 5.12, 10.24, 20.48, 40.96 and 81.92.
   - Acceptance check: each received point has the `unit` `s`, `aggregationTemporality` 1 and `explicitBounds` equal to that list, and the observation 2.5 is counted in the bucket above 1.28 and up to 2.56.

### R17 The cost of the responses and of the sessions

**User Story:** As an operator, I want the cost that the CLIs estimated as a sum per agent, model and item, so that I can follow what the round spends while it runs, for pi as each response arrives and for Claude Code as each session ends.

#### Acceptance Criteria

1. `R17.AC1` WHEN an export cycle exports responses that carry `factory.cost.estimated_usd`, the system SHALL export, in the same cycle, the sum `factory.cost.usd` whose points add the `factory.cost.estimated_usd` of those responses.
   - Acceptance check: two pi responses of the same agent, model and item with `usage.cost.total` 0.033317 and 0.010000 give one point of value 0.043317 (to 6 decimal places).
2. `R17.AC2` The system SHALL give each point of `factory.cost.usd` the attributes `gen_ai.provider.name`, and `gen_ai.request.model`, `agent.name` and `factory.item.id` when its responses carry them.
   - Acceptance check: the responses of `R17.AC1`, of `t-spec` on item `A`, give a point with `pi`, their model, `t-spec` and `A`.
3. `R17.AC3` The system SHALL export `factory.cost.usd` as a monotonic sum with delta temporality and the unit `{USD}`.
   - Acceptance check: each received point is in a `sum` with `isMonotonic` true and `aggregationTemporality` 1, and the metric has the `unit` `{USD}`.
4. `R17.AC4` IF the responses that an export cycle exports carry no `factory.cost.estimated_usd`, THEN the system SHALL export no point of `factory.cost.usd` for them.
   - Acceptance check: a Claude Code session file with two responses and no `cost-state` line, which has not ended, gives with `--once` points of `gen_ai.client.token.usage` and none of `factory.cost.usd`.
5. `R17.AC5` WHEN an export cycle finds that a Claude Code session file whose recorded cost is a number has ended, the system SHALL add that recorded cost to `factory.cost.usd` in that cycle.
   - Acceptance check: a Claude Code session file of `t-impl` with two responses and two `cost-state` lines, `totalCostUSD` 0.5 then 1.25: `--once` while it has not ended gives no point of `factory.cost.usd`; after a second session file of `t-impl` starts later than its last line, the next `--once` gives one point of value 1.25 (to 6 decimal places), and a pi session file that has ended adds no point beyond those of its responses.
6. `R17.AC6` The system SHALL give the point of the recorded cost of a Claude Code session the attributes `gen_ai.provider.name` = `anthropic` and `agent.name`, and `factory.item.id` with the item of the session when it has one.
   - Acceptance check: the session of `R17.AC5`, whose responses follow `Item C: start`, gives a point with `anthropic`, `t-impl` and `C` and no `gen_ai.request.model`; an ended session whose responses are in the trace of the round gives a point with no `factory.item.id`.
7. `R17.AC7` IF a Claude Code session file whose recorded cost was added grows and ends again, THEN the system SHALL add only the amount by which its new recorded cost exceeds the cost added before, and nothing when it does not.
   - Acceptance check: after the point of 1.25 of `R17.AC5`, a prompt, a response and a `cost-state` line with 2.0 are appended and a third session file of `t-impl` starts later: the next `--once` gives one point of 0.75; a further `--once`, and a `--final`, give no point for that session; over a daemon stopped and started between the two exports the result is the same.
8. `R17.AC8` IF a Claude Code session file that has ended has no `cost-state` line, or its last one has no number in `totalCostUSD`, THEN the system SHALL add nothing to `factory.cost.usd` for that session, whose other records are exported as without it.
   - Acceptance check: two ended session files, one with no `cost-state` line and one whose last `cost-state` line has `"totalCostUSD": "n/a"`: `--once` exits 0, sends their spans and points of `gen_ai.client.token.usage`, and no point of `factory.cost.usd`.

### R18 Each response counted once

**User Story:** As an operator, I want each response counted once in the metrics of the responses, so that the totals of a dashboard are the totals of the round.

#### Acceptance Criteria

1. `R18.AC1` The system SHALL count each response in the metrics of the responses in one export cycle only, except when that cycle failed and its spans are sent again.
   - Acceptance check: a session with two responses and two `--once` runs give `count` 2 for type `output` in the first export and no point in the second; with the collector answering 503 to the first run and 200 to the second, the second run's point of type `output` has `count` 2 and the `sum` of the two responses.
2. `R18.AC2` WHEN an export cycle exports no response and finds no Claude Code session file ended, the system SHALL export no point of the metrics of the responses.
   - Acceptance check: an export cycle that sends only spool records, with no session file, sends no point of the three metrics.

### R19 The close names the sessions whose cost is not in its export

**User Story:** As an operator, I want the first run of `bin/factory close` to name the Claude Code agents whose session is still open, so that I know that their cost reaches the export only after I stop them and run `bin/factory close` again.

#### Acceptance Criteria

1. `R19.AC1` WHILE telemetry is enabled, WHEN `bin/factory close` runs its final export while a Claude Code agent of the factory has an open session, the system SHALL print on standard error one line that names the agent and says that the cost of its session reaches the export after the agent is stopped and `factory close` runs again with `--remove-merged`.
   - Acceptance check: with a stand-in Herdr that lists `t-impl` (kind `claude`, `idle`) and `t-spec` (kind `claude`, `working`) with open sessions, `t-rev` (kind `claude`) whose newest session file ends with a `cost-state` line, and `t-pi` (kind `pi`), the error output of `bin/factory close` has exactly one such line naming `t-impl`, one naming `t-spec`, and none naming `t-rev` or `t-pi`.
2. `R19.AC2` IF a Claude Code agent that `state/panes.tsv` records is not listed by Herdr in its pane, THEN `bin/factory close` SHALL print no line of `R19.AC1` for it.
   - Acceptance check: after the run of `R19.AC1`, the stand-in Herdr no longer lists `t-impl`, whose session file now ends with a `cost-state` line, and still lists `t-spec`: the error output of a second run with `--remove-merged` has the line of `t-spec` and none naming `t-impl`.
3. `R19.AC3` WHEN `bin/factory close` runs after a Claude Code agent whose session was open at an earlier run has been stopped, the system SHALL include the recorded cost of that session in its final export.
   - Acceptance check: in the runs of `R19.AC2`, the `cost-state` line of `t-impl` holds `totalCostUSD` 0.75, written by the test between the two runs: after the second run, the mock collector has received one point of `factory.cost.usd` of value 0.75 with `agent.name` = `t-impl`, and after the first run it had received none.
4. `R19.AC4` WHILE telemetry is disabled, WHEN `bin/factory close` closes the round, the system SHALL print no line of `R19.AC1`.
   - Acceptance check: the setting of `R19.AC1` with the endpoint unset: no line names `t-impl` or `t-spec`.
5. `R19.AC5` IF telemetry is enabled, `state/panes.tsv` records a Claude Code agent and `bin/factory close` cannot learn from Herdr which agents of the factory run, THEN the system SHALL print on standard error one line that says the cost of sessions still running may be missing from the export.
   - Acceptance check: a run outside Herdr (`HERDR_ENV` unset) and a run with a stand-in Herdr whose `agent list` exits 1 each print that line once.
6. `R19.AC6` The system SHALL send no prompt to an agent from `bin/factory close`.
   - Acceptance check: the stand-in Herdr of the runs of `R19.AC1` and `R19.AC2` records every call, and none is `agent prompt`.
7. `R19.AC7` The system SHALL give `bin/factory close` the exit status that it gives without telemetry, whatever `R19` printed.
   - Acceptance check: the runs of `R19.AC1`, `R19.AC2` and `R19.AC5`, which close the round, each exit 0.
8. `R19.AC8` The close steps of the skill's guide (`SKILL.md`, step 6 of "When the round is over") SHALL say that the cost of a Claude Code session still open at the first run of `bin/factory close` reaches the export of the run after the agents are stopped, and that the first run names those agents.
   - Acceptance check: step 6 of `SKILL.md` holds a sentence that names `bin/factory close`, the cost of the sessions still open, and the second run after `bin/factory agents remove`.

## Non-Functional Requirements

- `NFR1` Zero dependencies and portability: Bash 3.2 and the standard library of Python 3.9 or later, no GNU-only option, and no `__pycache__` or `.pyc` left in `scripts/` or `bin/`. Bridged by every criterion: the checks run under the default `PATH` and under `PATH=/usr/bin:/bin:/usr/sbin:/sbin`.
- `NFR2` No cost when off: while telemetry is disabled no sample is taken, no daemon is started and no file of `state/telemetry/` is written. Bridged by `R1.AC1`, `R1.AC2`, `R1.AC3` and `R1.AC4`.
- `NFR3` Never break a factory command: `bin/factory agents up` and `bin/factory status` keep their exit status, and `bin/factory status --json` its output format, whatever the state of the telemetry. Bridged by `R10.AC3`, `R10.AC4`, `R11.AC2` and `R11.AC4`.
- `NFR4` Privacy: every text written by an agent or the operator in a board, and every Attention line, is content, exported only in `full` capture; everything else is cleaned by the exporter of `otel-core-and-exporter`. The transition log holds item names, phases and times only. Bridged by `R5.AC6`, `R5.AC12`, `R6.AC5`, `R7.AC4`, `R8.AC3` and `R12.AC1`.
- `NFR5` Bounded growth of the spool: a sample writes at most one point per metric and attribute set, plus a record per line or state that changed since the last sample, and the daemon samples once per sample interval. The transition log grows by one line per change of phase. Bridged by `R2.AC4`, `R3.AC11`, `R9.AC1`, `R12.AC1` and `R12.AC2`.
- `NFR6` One format: every record that a sample writes is a valid record of spool record version 1, exported by `bin/telemetry.py` with no change to its reading of the spool. Bridged by `R2.AC1`.
- `NFR7` Bounded waiting: a sample waits at most 60 seconds for `bin/factory status --json`. Bridged by `R2.AC6`.
- `NFR9` Low cardinality: the attributes of the points of the metrics of the responses and of `factory.agents` are names of agents, roles, statuses, models, providers, token types and items, never a path, a conversation, a response identifier or a text. Bridged by `R3.AC2`, `R15.AC3`, `R16.AC2`, `R17.AC2` and `R17.AC6`.
- `NFR10` A close that leaves the team as it is: `R19` sends nothing to an agent and adds no wait to a run of `bin/factory close`; it reads the session files once and prints. Bridged by `R19.AC6` and `R19.AC7`.
- `NFR8` History over current state: what a record says about the past of an item (its phase, the times of its findings and questions) does not depend on when the record is exported, nor on what the board shows at that moment. Bridged by `R4.AC4`, `R6.AC6`, `R12.AC3`, `R13.AC1`, `R13.AC3` and `R14.AC2`.

## Constraints And Dependencies

- `C1` This feature depends on `otel-core-and-exporter`: its spool record version 1, its settings rule, its identifiers of items and of the round, `bin/telemetry.py --once`, `--daemon` and `--status`, its files of `state/telemetry/`, and its mock collector `tests/mock-collector.py`. It depends on `script-event-hooks` and `factory-agents` for the changes they make to `bin/factory agents` and `scripts/telemetry.py`.
- `C2` No environment variable is added. The sample interval is an option of `--daemon`, as its export interval is.
- `C3` In stage 3, the Python script of this feature is `scripts/telemetry.py` (with its `scripts/telemetry_*.py` modules), while `bin/factory agents` (`factory-agents`) provides `R1.AC2` and `R10`, `bin/factory status` (`factory-status`) provides `R1.AC3` and `R11`, and `bin/factory close` (`factory-close`) provides `R19`. The sampler reads `bin/factory status --json` and the generated Markdown boards (`board/STATUS.md`, item boards and `RETRO.md`) until stage 4.
- `C4` The checks run against scratch factories made by `tests/lib.sh#new_factory`, with stand-ins for Herdr and for `bin/factory` (for `factory status`) where a criterion needs them, a lock folder of the scratch factory (`LOCK_DIR` in its `factory.env`), and a mock collector on `127.0.0.1`. No check touches the lock folder of the machine, a real Herdr, or any address but `127.0.0.1`.
- `C5` `bin/factory status --json` keeps format 1 and its keys: changing it is a decision of the operator.
- `C6` `tests/lint.sh`, `tests/run.sh`, and `PATH=/usr/bin:/bin:/usr/sbin:/sbin tests/run.sh` pass.
- `C7` No observability vendor, host name, LAN address, user path or private name appears in any tracked file.
- `C8` Revision of round `wf-otel-r2`: this document depends on the revision of `agent-session-tracing` made by item A of that round, for the root span of an item (`R4.AC7`) and for the spans of sessions it defines (`R13`). That revision is merged into this worktree before the design of this revision is written. `factory.item.phase` on a span of a session is defined here (`R13`), and no longer by `agent-session-tracing` `R4.AC7`, whose words "its phase when the span is exported" contradict `R13.AC1`: they are removed by item A's revision, or by a revision of `agent-session-tracing` made with this one.
- `C9` The scripts changed by the revision are `scripts/telemetry.py` (and its modules) and the test files that check it; `factory agents` is not changed by it.
- `C10` Revision of item F of round `wf-otel-r2`: the metrics of the responses depend on the revision of `agent-session-tracing` made by item A of that round, for the `gen_ai.chat` spans and their attributes (its R2.AC2, R2.AC4, R2.AC6, R2.AC8, R2.AC11, R2.AC12 and the trace of an item) and for the session files it reads, their agent, and its definition of a session file that has ended, and on the revision of `script-event-hooks` made by item E, for the export of histograms and monotonic sums with delta temporality. The branches of A and E are merged into this worktree before its design.
- `C11` The revision of item F changes `scripts/telemetry.py` (and its modules), the test files that check it, and, in the catalog table of the telemetry section of `references/running.md`, one row for each metric name it adds (`otel-docs-and-integration-tests` `R6.AC9` checks the names a round receives against that table). `factory agents` is not changed by it, and the output of `bin/factory status --json` keeps format 1 and its keys (`C5`).

- `C12` The revision `close-session-costs` is carried in stage 2 by `bin/factory close` (`factory-close`), the test files that check it, and step 6 of `SKILL.md`. `scripts/telemetry.py` is not changed by it: the final export already adds the recorded cost of a session that has ended (`R17.AC5`). The exit status and the standard output of `bin/factory close` do not change (`script-event-hooks#R9.AC6`, `script-event-hooks#R9.AC7`).

## Out Of Scope

- Reading `incidents.log`: see the note in the Introduction.
- A key for the telemetry in `bin/factory status --json`, and a line under Attention when the export is behind.
- A span for the phase an item is still in, or for an item removed from `## Items`; the span of the item as a whole is the root span of `agent-session-tracing`. A board log written in the phase an item is still in at the end of the round names the `spanId` of an `item.phase` span that is never exported.
- Spans of sessions as children of `item.phase` spans, and links between them: see the note in the Introduction.
- `factory.item.phase` on the spans and logs that scripts write to the spool (`script-event-hooks`): they are exported with the attributes of their record (`otel-core-and-exporter` `R5.AC2`); a phase there is a follow-up for the scripts that write them.
- A time of a change of phase closer than the sample interval, and who made the change or at which commit: see the notes in the Introduction.
- The span id of the agent turn that wrote a line of a board: see the note in the Introduction.
- Rewriting or compacting the transition log, and rebuilding it from the boards or from the history of a repository.
- A record for a change of the Owner or the What of a finding, for a change between two states of a finding that are not `open` (`R6.AC9`), for an edit of a question, decision or signal line already recorded (an edited line is a new line), for a question removed from the board without a decision, or for an Attention line that went away.
- Starting the daemon from `bin/factory agents add`, and stopping it from `remove`; `bin/factory close` stops it, in `script-event-hooks`.
- Metric kinds other than a gauge, a histogram and a monotonic sum; metrics of tool calls, of compactions and of the tokens before and after a compaction.
- The gauge `factory.ai.credits_remaining_pct`: the CLIs give no machine-readable usage (PLAN.md, Out of scope).
- Ending the sessions from `bin/factory close`, by `/clear` or by `bin/factory agents remove` (operator's question 6 of round `wf-r3`): the operator stops the agents, as step 6 of the guide says, and the second run exports their cost.
- The cost of a Claude Code session whose agent is not stopped before the last run of `bin/factory close`: that run names it (`R19.AC1`).
- A cost computed from a table of prices or from tokens; a cost of a Claude Code session per model, per turn or split between items; a cost from the subagent files of a Claude Code session: only the `cost-state` lines of the session's own file are read.
- An agent status `waiting_lock`, and a status other than those of `bin/factory status --json`; a sample interval other than 60 seconds by default.
- Dashboards and alerts in a backend.
- Rotating or compacting the spool and the sampler state.
- Documentation in `SKILL.md`, `README.md`, `references/`, the templates of a factory and `CHANGELOG.md`: the feature `otel-docs-and-integration-tests`. Two exceptions: the row of `review.finding` in the catalog table of the telemetry section of `references/running.md` becomes the rows of `review.finding.opened` and `review.finding.closed`, and the revision of item F adds a row for each metric name it adds (`C11`), because `otel-docs-and-integration-tests` `R6.AC9` checks the names a round receives against the first cells of that table.
  <!-- assumed: the catalog row follows the rename in this revision rather than at integration, so that tests/run.sh stays green on this branch and on the items merged after it (round 0 of the design, finding 0.9) -->
