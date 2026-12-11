---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-11T01:24:16Z
last_modified: 2026-12-11T01:24:16Z
approved_fingerprint: sha256:e400929c0fbd5e67527e9dc0e4cee72c39de3939f967d03835b92ba10cbcb9e1
---

# Requirements Document

<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-04 -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-09, for the stage-2 revision readers-out -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-10, for the stage-3 revision setup-out -->

## Introduction

Four features add OpenTelemetry to a factory. `otel-core-and-exporter` adds `bin/telemetry.py`, which exports the records of the spool `state/telemetry/events.jsonl` over OTLP/HTTP JSON. `script-event-hooks` makes hooked commands write records to that spool. `agent-session-tracing` makes `bin/telemetry.py` read the session files of pi and Claude Code. `factory-metrics-and-lifecycle` makes it sample the boards and `bin/factory status --json`, start its daemon from `bin/factory agents up`, and show its lag in `bin/factory status`.

None of them documents what it added, and each one checks its own source alone. This feature does three things:

- it documents the telemetry where the operator and the assistant read about a factory: `SKILL.md`, `README.md`, `references/running.md`, `references/agent-clis.md`, `references/interview.md`, the templates `assets/factory/PLAN.md` and `assets/factory/factory.env`, and `CHANGELOG.md`;
- it makes the checks of the repository hold the documents and the templates to the code: `tests/lint.sh`, the `factory-setup` Go tests (replacing `tests/init.test.sh`) and `tests/formats.test.sh`;
- it adds one end-to-end check of a whole round, in which every source writes at once and one mock collector receives everything, so that the correlation across sources is proven where a backend sees it.

**Revision `telemetry-modules` (round `wf-r3`, 2026-12-06).** The code of `bin/telemetry.py` moved into modules next to it, `scripts/telemetry_*.py`, which `scripts/telemetry.py` imports and nobody runs. `SKILL.md` names them in the row of `bin/telemetry.py` of its Scripts table, not one row each. `tests/lint.sh` exempts them from `R4.AC5`, but it exempts every name of `scripts/` that starts with `telemetry_`, whatever its extension, so a script such as `scripts/telemetry_extra.sh`, which a user could run, passes unlisted. The revision states which files are exempt (`R4.AC5`) and adds that case to `tests/lint.test.sh`.

**Revision `changelog-release` (round `wf-r3`, 2026-12-06).** The round releases the skill as `0.3.0` (decision 44 of round `wf-r3`): `SKILL.md` gets that version, and the entries under `## [Unreleased]` of `CHANGELOG.md` move under `## [0.3.0] - 2026-12-06`. Two criteria of this feature did not allow it. `R3.AC13` wanted the telemetry under `## [Unreleased]`, which a release leaves empty, so `tests/lint.sh` fails after it. The acceptance check of `R3.AC14` wanted the version to stay `0.2.1`, and so did the step of its proof. This revision lets the telemetry be described under `## [Unreleased]` or under a numbered entry, and checks that the two versions are equal without naming one (decision 45 of round `wf-r3`).

**Revision `readers-out` (stage 2, 2026-12-09).** Stage 2 removes `scripts/status.py`, `scripts/view.py`, `scripts/metrics.py`, `scripts/approve.sh`, `scripts/preflight-delivery.sh`, `scripts/validate-ci-walden.sh` and `scripts/close.py`, replacing them with commands of `bin/factory`. The telemetry section (`R3.AC6`), the end-to-end round (`R6.AC8`, `R6.AC10`) and `C4` now name `bin/factory status`, `bin/factory approve`, `bin/factory preflight` and `bin/factory close` in place of those removed scripts.

**Revision `setup-out` (stage 3, 2026-12-10).** Stage 3 removes `scripts/with-lock.sh`, `scripts/worktree.sh`, `scripts/agents.py`, `scripts/factory-init.sh`, `scripts/factory-adopt.py`, `scripts/notify.sh`, `scripts/wait.py` and `scripts/telemetry-hook.sh`, along with `tests/init.test.sh` and their other Bash tests, replacing them with commands of `bin/factory` (`factory-lock`, `factory-worktree`, `factory-agents`, `factory-setup`). `R1.AC1`, `R2.AC1` and `R2.AC2` now govern `scripts/factory init` and require `bin/telemetry.py` and its `bin/telemetry_*.py` modules without `telemetry-hook.sh`; `R3.AC6`, `R4.AC5`, `R5.AC8`, `R6.AC8`, `R7.AC1`, `R7.AC3`, the end-to-end round definition and `C2` now name `bin/factory agents`, `bin/factory lock`, `bin/factory notify` and `factory-setup`.

In this document:

- *telemetry is enabled* and *telemetry is disabled*, *a setting*, *the spool*, *a record*, *the content* of a record, *the daemon*, *a sample*, *the mock collector*, *the trace of an item* and *the trace of the round* have the meanings that the requirements and the designs of `otel-core-and-exporter`, `script-event-hooks`, `agent-session-tracing` and `factory-metrics-and-lifecycle` give them. In short: telemetry is enabled when `OTEL_EXPORTER_OTLP_ENDPOINT` is set and not empty and `OTEL_SDK_DISABLED` is not `true`; a setting is read from the environment, or else from `factory.env`, and the environment wins; the content is exported only when `FACTORY_OTEL_CAPTURE` is `full`;
- *the settings of telemetry* are the variables that `bin/telemetry.py` reads to configure itself: `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_EXPORTER_OTLP_HEADERS`, `OTEL_EXPORTER_OTLP_COMPRESSION`, `OTEL_EXPORTER_OTLP_TIMEOUT`, `OTEL_SERVICE_NAME`, `OTEL_RESOURCE_ATTRIBUTES`, `OTEL_SDK_DISABLED` and `FACTORY_OTEL_CAPTURE`;
- *the documents* are `SKILL.md`, the files of `references/`, the Markdown files of `assets/factory/`, and `README.md`, `CHANGELOG.md`, `CONTRIBUTING.md` and `SECURITY.md` when they exist, as `tests/lint.sh` reads them today; *the templates* are the files of `assets/factory/`;
- *the telemetry section* is the section of `references/running.md` whose heading names telemetry;
- *a module of `bin/telemetry.py`* is a file of `scripts/` whose name is `telemetry_`, then one or more lowercase letters, digits or `_`, then `.py`, such as `scripts/telemetry_core.py`;
- *a loopback address* is `127.0.0.1`, `localhost` or `[::1]`;
- *the round of the end-to-end check* is one scratch factory, made by `tests/lib.sh#new_factory`, with item `A` whose worktree is `wt/app/feat`, item `B`, a stand-in Herdr, a scratch `HOME` and `CLAUDE_CONFIG_DIR`, and the mock collector, in which these happen in order:
  1. `bin/factory agents up` starts a team of agents;
  2. `bin/factory lock` runs a command in `wt/app/feat` that exits 0, then one that `--run-timeout` stops, then one whose post hook fails, so the resource is dirty;
  3. `bin/factory approve` is run for item `A` (whose worktree is `wt/app/feat`), and `bin/factory preflight` on that worktree;
  4. `bin/factory notify` notifies the operator;
  5. with item `A` in `spec` and a question of item `A` and one of item `B` in the round (`board/events.jsonl` and its generated `board/STATUS.md`), `bin/telemetry.py --sample` runs;
  6. the round moves on: item `A` moves to `round 0`; the question of item `A` is answered in `board/STATUS.md`; item `A` gets a finding; `RETRO.md` gets a signal;
  7. a pi session of the factory holds a prompt `Item A: …`, a response with a tool call and its result, and a compaction; a Claude Code session of the factory holds a prompt that names no item, a response whose tool call reads a file under `wt/app/feat`, its result, and a prompt after it;
  8. `bin/telemetry.py --sample` runs again, while `bin/factory lock` holds another resource of the factory;
  9. `bin/factory agents remove` removes one agent;
  10. `bin/factory close` closes the round;
- *the received records* are the spans, logs and metric points that the mock collector received in that round.

<!-- assumed: the catalog of what the factory exports (span names, log events, metrics) goes in a section of references/running.md, not in a new reference file: PLAN.md, Queue row E, lists the files to change, and running.md is where the assistant reads how to run a round (source: PLAN.md, Queue row E). -->
<!-- assumed: references/interview.md is changed too, although Queue row E does not name it: the assistant writes PLAN.md from the interview, so a line of the template that the interview never asks about stays a placeholder. -->
<!-- assumed: sending telemetry to a collector that is not on the machine, and choosing `full` capture, are decisions of the operator: rule 8 of SKILL.md ("Nothing leaves the machine without the operator's OK") and hard invariant 5 of the constitution. The documents say so; no script enforces it. -->
<!-- assumed: in stage 3, `factory-setup` (`factory-setup#R2.AC5`, `factory-setup#R2.AC6`, `factory-setup#R2.AC7`) replaces `tests/init.test.sh` and proves that `factory init` and `--update-scripts` copy and restore `bin/telemetry.py` and its `bin/telemetry_*.py` modules while `telemetry-hook.sh` is removed. -->
<!-- assumed (revision telemetry-modules): the modules are exempt from the Scripts table by their name, and are named together in the row of `bin/telemetry.py`, rather than one row each, so that the table lists what a user runs (decision 15 of round `wf-r3`, option (b), taken by default on the reviewer's recommendation). A file named like a module that is in fact run by hand is not caught by this check; the review of a change that adds a file to `scripts/` sees it. -->
<!-- assumed (revision changelog-release): the version number is the operator's choice, made when the skill is released (round wf-r3: 0.3.0, decision 44); this feature does not choose it, and its checks hold before and after a release (source: PLAN.md, Goal; decision 45 of round wf-r3). -->
<!-- assumed (revision changelog-release): the telemetry may be described under any numbered entry, not only the newest. Decision 45 named the newest one, but the entry of 0.3.0 stops being the newest at the next release, and the lint would fail again there for the same reason. The criterion still fails when no entry describes the telemetry. -->

## Requirements

### R1 A factory starts with telemetry off, and says how to turn it on

**User Story:** As an operator, I want a new factory to send nothing until I give it a collector, and to show me where to give it one, so that turning telemetry on is a choice I make.

#### Acceptance Criteria

1. `R1.AC1` WHILE no setting of telemetry is in the environment, WHEN `scripts/factory init` makes a factory, the system SHALL give that factory a `factory.env` with which telemetry is disabled.
   - Acceptance check: in a factory just made, with every setting of telemetry unset, `bin/telemetry.py --status` prints a line that says disabled and names `OTEL_EXPORTER_OTLP_ENDPOINT`, and `state/telemetry/` does not exist after it.
2. `R1.AC2` The template `assets/factory/factory.env` SHALL hold, for each setting of telemetry, a line that names it and that the shell reads as a comment.
   - Acceptance check: each of the eight names appears in `assets/factory/factory.env` on a line that starts with `#`, and on no other line.
3. `R1.AC3` WHEN the line of `OTEL_EXPORTER_OTLP_ENDPOINT` in the template is written without its `#` and with the address of a collector, the system SHALL treat telemetry as enabled with that endpoint.
   - Acceptance check: the line taken from the template, its leading `#` removed and its value replaced by the address of the mock collector, appended to the `factory.env` of a scratch factory, makes `bin/telemetry.py --status` say enabled and name that address.
4. `R1.AC4` The template `assets/factory/PLAN.md` SHALL have a line on which the assistant writes the telemetry of the round: off, or the endpoint and the capture mode that the operator chose.
   - Acceptance check: the template has one line that names `OTEL_EXPORTER_OTLP_ENDPOINT` and `FACTORY_OTEL_CAPTURE` and holds a placeholder between `<` and `>` for the choice.
5. `R1.AC5` The template `assets/factory/PLAN.md` SHALL list, under "Decisions reserved to the operator", sending telemetry to a collector that is not on the machine and choosing `full` capture.
   - Acceptance check: the list under that heading has an item that names telemetry, `full` and a collector off the machine.
6. `R1.AC6` `references/interview.md` SHALL tell the assistant to ask the operator whether the round sends telemetry, to which collector, and with which capture mode.
   - Acceptance check: the round of questions on the rules of engagement names telemetry, the collector and `FACTORY_OTEL_CAPTURE`.

### R2 Every factory has the telemetry scripts

**User Story:** As an operator, I want every factory, new or updated, to carry the scripts that telemetry needs, so that turning it on never finds a script missing.

#### Acceptance Criteria

1. `R2.AC1` WHEN `scripts/factory init` makes a factory, the system SHALL put `bin/telemetry.py` and every module of `bin/telemetry.py` in it, executable.
   - Acceptance check: in a factory just made, `bin/telemetry.py` and every `scripts/telemetry_*.py` module exist under `bin/`, have the execute bit, and are equal to their files in `scripts/`.
2. `R2.AC2` WHEN `scripts/factory init --update-scripts` runs on a factory whose `bin/` is missing `bin/telemetry.py` or any module of `bin/telemetry.py`, the system SHALL restore them.
   - Acceptance check: after `bin/telemetry.py` and a module of `bin/telemetry.py` are removed from a factory's `bin/`, `--update-scripts` puts them back, executable and equal to their files in `scripts/`.

### R3 What the documents say

**User Story:** As an operator or an assistant, I want the documents to say how to turn telemetry on, what it sends, and what it keeps on the machine, so that I can decide to use it without reading the code.

#### Acceptance Criteria

1. `R3.AC1` The table under "Scripts" of `SKILL.md` SHALL have a row for `bin/telemetry.py` that names its modes `--once`, `--daemon`, `--stop`, `--status` and `--sample`.
   - Acceptance check: one row of that table starts with `bin/telemetry.py`, and its text names the five modes.
2. `R3.AC2` `SKILL.md` SHALL say that telemetry is off until `OTEL_EXPORTER_OTLP_ENDPOINT` is set and that turning it on is a decision of the operator, with a link to the telemetry section.
   - Acceptance check: `SKILL.md` names `OTEL_EXPORTER_OTLP_ENDPOINT` in a sentence that says telemetry is off without it and that the operator decides, and has a relative link to `references/running.md`.
3. `R3.AC3` `README.md` SHALL have a section on telemetry that says how to turn it on, that it is off by default, what `metadata` and `full` capture send, and that links to the telemetry section.
   - Acceptance check: `README.md` has a heading that names telemetry; its section names `OTEL_EXPORTER_OTLP_ENDPOINT`, `FACTORY_OTEL_CAPTURE`, `metadata` and `full`, and has a relative link to `references/running.md`.
4. `R3.AC4` The telemetry section SHALL name each setting of telemetry and say what it does.
   - Acceptance check: the section names the eight settings; a reader finds for each one what it changes.
5. `R3.AC5` The telemetry section SHALL say that a setting in the environment wins over `factory.env`, so that an endpoint exported in the operator's shell turns telemetry on.
   - Acceptance check: the section has a sentence that says so, naming `factory.env` and the environment.
6. `R3.AC6` The telemetry section SHALL say how the daemon is run: started by `bin/factory agents up`, shown by `bin/telemetry.py --status` and the `telemetry:` line of `bin/factory status`, stopped by `bin/telemetry.py --stop`, and flushed and stopped by `bin/factory close`.
   - Acceptance check: the section names `bin/factory agents up`, `--status`, `bin/factory status`, `--stop` and `bin/factory close`, each with what it does to the daemon.
7. `R3.AC7` The telemetry section SHALL say what `full` capture adds, that secrets are replaced by `[REDACTED]`, and that each text is cut at 64 KB with `truncated` set.
   - Acceptance check: the section names `full`, `[REDACTED]`, 64 KB and `truncated`.
8. `R3.AC8` The telemetry section SHALL say that each item has a trace of its own, that the records of no item are in the trace of the round, and that the response spans of an item link to the trace of the round.
   - Acceptance check: the section has those three facts, and names `factory.round.id`.
9. `R3.AC9` The telemetry section SHALL give, for each name in its table of exported records, whether it is a span, a log or a metric, and which script or source writes it.
   - Acceptance check: each row of that table has a name, one of the three kinds, and a script or a source; `R6.AC9` checks that no exported name is missing from it.
10. `R3.AC10` The telemetry section SHALL name the files that `bin/telemetry.py` keeps under `state/telemetry/` and what each one is for.
    - Acceptance check: the section names `events.jsonl`, `cursors.json` and `lifecycle.json`, each with a short reason.
11. `R3.AC11` `references/agent-clis.md` SHALL say, in the section of pi, from which folder `bin/telemetry.py` reads the sessions of pi.
    - Acceptance check: the section of pi names `bin/telemetry.py` and `~/.pi/agent/sessions/`.
12. `R3.AC12` `references/agent-clis.md` SHALL say, in the section of Claude Code, from which folder `bin/telemetry.py` reads the sessions of Claude Code, and that `CLAUDE_CONFIG_DIR` moves it.
    - Acceptance check: the section of Claude Code names `bin/telemetry.py`, `~/.claude/projects/` and `CLAUDE_CONFIG_DIR`.
13. `R3.AC13` `CHANGELOG.md` SHALL describe the telemetry under `## [Unreleased]` or under a numbered entry.
    - Acceptance check: the text of one entry, from its `## [` heading to the next `## [` heading, names `bin/telemetry.py` and `OTEL_EXPORTER_OTLP_ENDPOINT`: the entry `## [Unreleased]` before a release, a numbered entry after it, also once a later release has added a newer entry above it; a `CHANGELOG.md` in which no entry names both fails the check.
14. `R3.AC14` The system SHALL keep the version of `SKILL.md` equal to the first numbered entry of `CHANGELOG.md`.
    - Acceptance check: `tests/lint.sh` passes its check of the version, which names no fixed number, on the tree before and after the release; a copy of the tree whose `SKILL.md` gives another version than the first numbered entry fails it.

### R4 The lint holds the documents to the code

**User Story:** As a maintainer, I want the lint to fail when a document names a setting, an option or a script that the code does not have, or a collector off the machine, so that the documents cannot drift from the telemetry they describe.

#### Acceptance Criteria

1. `R4.AC1` IF a document or a template names a variable whose name starts with `OTEL_` or `FACTORY_OTEL_` and that is not a setting of telemetry, THEN `tests/lint.sh` SHALL fail with a line that names it.
   - Acceptance check: a copy of the tree in which `README.md` names `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` makes the lint fail with a line naming that variable; the tree as it is passes, and a family written with a trailing `*`, such as `OTEL_EXPORTER_OTLP_*`, is not taken for a variable.
2. `R4.AC2` IF a setting of telemetry is not named in `assets/factory/factory.env`, THEN `tests/lint.sh` SHALL fail with a line that names it.
   - Acceptance check: a copy of the tree whose template has lost the line of `OTEL_EXPORTER_OTLP_TIMEOUT` makes the lint fail with a line naming that variable.
3. `R4.AC3` IF a document writes `bin/telemetry.py` followed by an option that the usage of `bin/telemetry.py` does not name, THEN `tests/lint.sh` SHALL fail with a line that names the option.
   - Acceptance check: a copy of the tree in which `references/running.md` writes `bin/telemetry.py --flush` makes the lint fail with a line naming `--flush`.
4. `R4.AC4` IF a document or a template gives `OTEL_EXPORTER_OTLP_ENDPOINT` a value that is not empty, not a placeholder between `<` and `>`, and not a URL whose host is a loopback address, THEN `tests/lint.sh` SHALL fail with a line that names the file.
   - Acceptance check: a copy of the tree in which `README.md` writes `OTEL_EXPORTER_OTLP_ENDPOINT=http://192.0.2.20:4318`, an address of a documentation range, makes the lint fail with a line naming `README.md`; values `http://127.0.0.1:4318`, `http://localhost:4318` and `<collector>` pass.
5. `R4.AC5` IF a file of `scripts/` whose name does not start with `factory-` and that is not a module of `bin/telemetry.py` is not named in the table under "Scripts" of `SKILL.md`, THEN `tests/lint.sh` SHALL fail with a line that names it.
   - Acceptance check: a copy of the tree with an extra executable `scripts/extra.sh` makes the lint fail with a line naming `extra.sh`, and a copy with an extra executable `scripts/telemetry_extra.sh` makes it fail with a line naming `telemetry_extra.sh`; a copy with an extra `scripts/telemetry_extra.py` that no row names passes that check; the tree as it is passes, `bin/factory`, `bin/telemetry.py`, `bin/session-costs.py` and the modules included.
6. `R4.AC6` The system SHALL show each failure of `R4.AC1` to `R4.AC5` in `tests/lint.test.sh`, on a copy of the tree broken in that one way.
   - Acceptance check: `tests/lint.test.sh` has one case per criterion, and each passes only when the lint fails on the check that the criterion names.

### R5 The templates write what the telemetry reads

**User Story:** As a maintainer, I want each line that a template or a role tells an agent to write to be read by the telemetry as the agent writes it, so that a change of a template cannot silently empty a trace.

#### Acceptance Criteria

1. `R5.AC1` WHEN a pi session holds, as a prompt, the prompt that `roles/orchestrator.md` gives for the spec agent, filled in with an item of `## Items`, the system SHALL export the response after it in the trace of that item.
   - Acceptance check: the prompt is taken from the role, `<id>` and the other placeholders filled in; the exported `agent.turn` span has the `traceId` of that item, computed by the test from the formula of `otel-core-and-exporter`, and `factory.item.source` = `prompt`.
2. `R5.AC2` WHEN `board/STATUS.md` holds a question line written from the line that its template gives for a question, a sample SHALL export one `operator.question` log with its number, in the trace of its item.
   - Acceptance check: the line taken from the template, filled in with number 8 and item `A1`, gives one log with `operator.question.number` = `8` and the `traceId` of item `A1`.
3. `R5.AC3` WHEN `board/STATUS.md` holds a line written from the line that its template gives for a choice taken by default, a sample SHALL export its `operator.question` log with `operator.question.by_default` = `true`.
   - Acceptance check: the line taken from the template and filled in gives a log with `operator.question.by_default` = `true`.
4. `R5.AC4` WHEN `board/STATUS.md` holds a decision line written from the line that its template gives for a decision, a sample SHALL export one `operator.decision` log with the seconds between its two times as `wait_seconds`.
   - Acceptance check: the line filled in with the times `2026-11-20 10:00` (asked) and `2026-11-20 16:00` (decided) gives a log with `wait_seconds` = 21600 and `operator.decision.outcome` = `as recommended`.
5. `R5.AC5` WHEN the board of an item holds a finding row written from the row that `board/_ITEM.md` gives, a sample SHALL export one `review.finding.opened` log with the finding, its severity, its owner and its state.
   - Acceptance check: the row filled in as `1.2`, `minor`, `t-implementer`, `open` gives a log with those four values in `review.finding.id`, `review.finding.severity`, `review.finding.owner` and `review.finding.state`.
   <!-- assumed: the name follows the revision of factory-metrics-and-lifecycle in round wf-otel-r2 (its R6), which splits review.finding into review.finding.opened and review.finding.closed; the four attributes are unchanged -->
6. `R5.AC6` WHEN `RETRO.md` holds a signal line written from the line that its template gives under "Signals", a sample SHALL export one `retro.signal` log with its who and its source.
   - Acceptance check: the line filled in with `t-spec` and `board/A1` gives a log with `retro.who` = `t-spec` and `retro.source` = `board/A1`.
7. `R5.AC7` WHEN an item is in one of the phases that the template of `board/STATUS.md` lists, a sample SHALL export its `factory.items` point with a phase other than `other`.
   - Acceptance check: for each phase of the template's list, an item in that phase in `board/events.jsonl` gives a `factory.items` point whose `factory.item.phase` is that phase, written with `_` for a space.
8. `R5.AC8` WHEN `bin/factory lock` runs in the worktree of an item whose `board/events.jsonl` and generated `board/STATUS.md` Feature cell give that worktree to the item, the system SHALL export its `lock.run` span in the trace of that item.
   - Acceptance check: with item `A1` owning `wt/app/feat-a` in `board/events.jsonl` and its generated `board/STATUS.md` Feature cell, the `lock.run` span of a `bin/factory lock` call in that worktree has the `traceId` of item `A1`.

### R6 One round, every source, one backend

**User Story:** As an operator reading a backend, I want every event of an item, from every script, board and agent session, in the one trace of that item, and every event of the round correlated with it, so that I can follow a round from one place.

#### Acceptance Criteria

1. `R6.AC1` WHILE telemetry is enabled, WHEN the round of the end-to-end check runs, the system SHALL export the `lock.run`, `walden.approve`, `delivery.preflight`, `item.phase`, `agent.turn`, `agent.tool_call` and `agent.compaction` spans and the `lock.incident`, `operator.question`, `operator.decision` and `review.finding.opened` logs of item `A` in the trace of item `A`.
   - Acceptance check: each of those received records has the `traceId` of item `A`, computed by the test from the formula of `otel-core-and-exporter`, and at least one record of each of those names was received.
2. `R6.AC2` WHEN a response of the Claude Code session of that round is given its item by the path of its tool call, the system SHALL export it in the trace of item `A`.
   - Acceptance check: the `agent.turn` span of that session has the `traceId` of item `A` and `factory.item.source` = `path`.
3. `R6.AC3` WHEN that round writes the question of item `B`, the system SHALL export its log in the trace of item `B`.
   - Acceptance check: the `operator.question` log of item `B` has the `traceId` of item `B`, which differs from that of item `A`.
4. `R6.AC4` WHEN that round writes the `operator.notify`, `agent.lifecycle`, `retro.signal`, `factory.attention` and `round.closed` logs, the system SHALL export them in the trace of the round.
   - Acceptance check: each of those received logs has the `traceId` of the round, computed by the test, and at least one log of each of those names was received.
5. `R6.AC5` The system SHALL give each `agent.turn` span of item `A` in that round one link to the trace of the round.
   - Acceptance check: each such span has one entry in `links`, whose `traceId` is that of the round.
6. `R6.AC6` The system SHALL give the resource of every request of that round the same `factory.round.id`.
   - Acceptance check: every received resource has `factory.round.id` equal to the value that the test computes for the scratch factory.
7. `R6.AC7` WHILE that round runs, the system SHALL export a point of each of the metrics `factory.items`, `factory.agents`, `factory.questions.blocking`, `factory.questions.non_blocking`, `factory.lock.held_seconds`, `factory.disk.free_gb` and `factory.attention.count`.
   - Acceptance check: the received metrics hold at least one point of each name.
8. `R6.AC8` WHEN `bin/factory close` returns at the end of that round, the system SHALL leave no daemon of the factory running and no byte of the spool unexported.
   - Acceptance check: after `bin/factory close` returns, the pid that `bin/factory agents up` printed for the daemon is no longer a running process, and `bin/telemetry.py --status` shows 0 bytes pending.
9. `R6.AC9` The telemetry section SHALL name every span name, every value of `event.name` and every metric name received in that round.
   - Acceptance check: the set of names received in the round run with `full` capture is a subset of the names that the table of the telemetry section holds; a name removed from that table makes the check fail and name it.
10. `R6.AC10` IF the collector answers every request with HTTP 503 during that round and with 200 after it, THEN the system SHALL deliver every span of the round in a request answered 200, once.
    - Acceptance check: with the mock collector answering 503 until `bin/factory close` has returned, then 200 and one `bin/telemetry.py --once`: each `spanId` received in any request is received in exactly one request answered 200, and the spans received in requests answered 200 include each span name of `R6.AC1`.

### R7 Capture and off, across every source

**User Story:** As an operator who sends telemetry to a shared backend, I want the rules of capture and of off to hold for every source at once, so that one source cannot leak what the others keep.

#### Acceptance Criteria

1. `R7.AC1` WHILE `FACTORY_OTEL_CAPTURE` is not `full`, WHEN the round of the end-to-end check runs with a marker text in each content it has, the system SHALL export none of those markers.
   - Acceptance check: the round holds a distinct marker in a command line of `bin/factory lock`, the body of the notification, the text of a question, of a decision, of the finding and of the signal, the pi prompt, the Claude Code tool arguments and a tool result; with capture unset, no received body holds any marker.
2. `R7.AC2` WHILE `FACTORY_OTEL_CAPTURE` is `full`, WHEN that round runs, the system SHALL export each of those markers.
   - Acceptance check: with `full`, each marker of `R7.AC1` is in a received body.
3. `R7.AC3` WHILE `FACTORY_OTEL_CAPTURE` is `full`, WHEN the contents of that round hold secrets, the system SHALL export each of them as `[REDACTED]`.
   - Acceptance check: a `Bearer` token in the command line of `bin/factory lock`, a `ghp_` token in the text of a question, and an `sk-` key in a Claude Code tool result are in no received body, and `[REDACTED]` is.
4. `R7.AC4` The system SHALL export no path of the scratch factory and no path of the scratch `HOME` in that round.
   - Acceptance check: in the round with `full` capture, no received body holds the real path of the scratch factory or the value of `HOME`.
5. `R7.AC5` WHILE telemetry is disabled, WHEN that round runs, the system SHALL send no request.
   - Acceptance check: with the endpoint unset and the mock collector listening, the round ends and the mock collector has received no request.
6. `R7.AC6` WHILE telemetry is disabled, WHEN that round runs, the system SHALL create no `state/telemetry/` in the factory.
   - Acceptance check: after the round run with the endpoint unset, `state/telemetry/` does not exist, and no process whose command line is the factory's `bin/telemetry.py` runs.

## Non-Functional Requirements

- `NFR1` Zero dependencies and portability: the checks of this feature use Bash 3.2 and the standard library of Python 3.9 or later, no GNU-only option, and leave no `__pycache__` or `.pyc` in `scripts/` or `bin/`. Bridged by every criterion: the checks run under the default `PATH` and under `PATH=/usr/bin:/bin:/usr/sbin:/sbin`.
- `NFR2` Isolation: the end-to-end check reaches no address but `127.0.0.1`, reads no real session (scratch `HOME` and `CLAUDE_CONFIG_DIR`), touches no lock folder of the machine and no real Herdr, notifies nobody, and leaves no process running after it. Bridged by `R6.AC1` to `R6.AC10` and `R7.AC1` to `R7.AC6`.
- `NFR3` Oracles outside the code: every identifier that a check expects is computed by the test from the formulas of `otel-core-and-exporter`, and every marker, secret, time and count is written by the test; no check imports `scripts/telemetry.py` to compute an expected value. Bridged by `R5.AC1` to `R5.AC8`, `R6.AC1` to `R6.AC6` and `R7.AC1` to `R7.AC4`.
- `NFR4` Vendor neutrality and privacy of the documents: the documents and the templates name only the standard OpenTelemetry settings and `FACTORY_OTEL_CAPTURE`, no observability vendor, and no collector address but a loopback address or a placeholder. Bridged by `R4.AC1`, `R4.AC2` and `R4.AC4`.
- `NFR5` Readable documents: the text this feature adds follows `assets/factory/skills/technical-writing/SKILL.md` and `assets/factory/skills/unslop/SKILL.md`. Bridged by the reviewer's reading of `R1.AC4` to `R1.AC6` and `R3.AC1` to `R3.AC13`.

## Constraints And Dependencies

- `C1` This feature depends on `otel-core-and-exporter`, `script-event-hooks`, `agent-session-tracing` and `factory-metrics-and-lifecycle`: their scripts, their record names, their usage of `bin/telemetry.py`, and their test helpers (`tests/mock-collector.py`, the stand-ins of `tests/lib.sh`). All four are merged into this worktree, in that order, before the design of this feature is written.
- `C2` The files changed are the documents and templates named in the Introduction, `tests/lint.sh`, `tests/lint.test.sh`, `tests/formats.test.sh`, and one test file for the end-to-end check (`tests/telemetry-round.test.sh`), while `factory-setup` Go tests cover `R1.AC1`, `R2.AC1` and `R2.AC2` after stage 3 removes `tests/init.test.sh`. No file of `scripts/` changes: a defect that the checks find in a script goes back to the item that owns it. The one exception is the constant `VERSION` of `scripts/telemetry_core.py`, which the release of revision `changelog-release` sets to the new version (`C8`).
- `C3` The roles of `assets/factory/roles/` do not change, so their limits of lines in `tests/lint.sh` hold as they are. The rules under "What holds a factory together" of `SKILL.md` do not change, so `references/lessons.md` needs no new row.
- `C4` No environment variable is added, and the meaning of none changes. The public contract (`OTEL_EXPORTER_OTLP_*`, `FACTORY_OTEL_CAPTURE`, format 1 of `bin/factory status --json`) is the operator's.
- `C5` `tests/lint.sh`, `tests/run.sh`, and `PATH=/usr/bin:/bin:/usr/sbin:/sbin tests/run.sh` pass.
- `C6` No observability vendor, host name, LAN address, user path or private name appears in any tracked file.
- `C7` The revision `telemetry-modules` changes `tests/lint.sh` and `tests/lint.test.sh` only. The settings of telemetry, which `R4.AC1`, `R4.AC2` and `R1.AC2` compare with the documents, are the same tuple `SETTINGS`, now read from the file of `scripts/telemetry.py` or of its modules that assigns it.
- `C8` The revision `changelog-release` changes `tests/lint.sh` and `tests/lint.test.sh` only: the check of `R3.AC13`, and the entry of `CHANGELOG.md` that the check of `NFR5` reads, which is the entry that describes the telemetry. The check of the version (`R3.AC14`) does not change. The release itself (the version of `SKILL.md`, the heading `## [0.3.0]`, the constant `VERSION` of `otel-core-and-exporter`) is a change of the documents and of that constant, not of this feature's checks.

## Out Of Scope

- Any change to the behaviour of `bin/telemetry.py`, the hooked commands, `bin/factory agents` or `bin/factory status`.
- A check against a real collector or backend, dashboards, queries or alerts of any backend, and the manual test of the round (`board/checklist.md` of the factory).
- Changes to the roles, to the rules of `SKILL.md`, and to `references/lessons.md`.
- Choosing a version number, a tag, or a GitHub release: they are the operator's. The checks of this feature hold with the telemetry under `## [Unreleased]` and after it moves under a numbered entry.
- Changes to `.github/workflows/`: the CI runs `tests/run.sh`, which picks up the new test file by its name.
- A document in another language than English.
- Measured times or sizes of the end-to-end check: it states no number to meet.
