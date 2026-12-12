---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-12T10:38:06Z
last_modified: 2026-12-12T10:38:06Z
approved_fingerprint: sha256:8f51fabb06d4eb27f2ba171ab1b279b6cbf79969316ac573c8284b9320b7dab9
---

# Requirements Document

<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-04 -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-09, for the stage-2 revision readers-out -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-10, for the stage-3 revision setup-out -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-11, for the stage-4 revision go-telemetry-docs-and-parity -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-12, for the revision stale-telemetry-text -->

## Introduction

Four features add OpenTelemetry to a factory. `otel-core-and-exporter` provides the core telemetry package (`internal/telemetry`) and `bin/factory telemetry export [--final]` and `bin/factory telemetry status`, exporting records over OTLP/HTTP JSON. `script-event-hooks` makes hooked commands write records to the spool `state/telemetry/events.jsonl` and exports worktree `factory.git.commit` logs and code counters. `agent-session-tracing` reads the session files of pi and Claude Code incrementally into spans. `factory-metrics-and-lifecycle` reads `board/events.jsonl` with a cursor for event-derived gauges, `item.phase` spans, and board logs, runs live machine samples via `bin/factory telemetry sample`, runs the daemon via `bin/factory telemetry daemon` and `bin/factory telemetry stop`, attaches `factory.item.phase` to session spans, and emits session response metrics.

None of them documents what it added, and each one checks its own source alone. This feature does four things:

- it documents the Go telemetry commands where the operator and the assistant read about a factory: `SKILL.md`, `README.md`, `references/running.md` (section 11), `references/agent-clis.md`, `references/interview.md`, and the templates `assets/factory/PLAN.md` and `assets/factory/factory.env`;
- it makes the checks of the repository hold the documents and the templates to the Go code: `tests/lint.sh`, `tests/lint.test.sh`, and Go contract tests;
- it proves one end-to-end round in Go against `internal/telemetry/telemetrytest.Collector`, in which every source (`otel-core-and-exporter`, `script-event-hooks`, `agent-session-tracing`, and `factory-metrics-and-lifecycle`, bridged together) writes at once and one mock collector receives everything;
- it proves OTLP parity (`R8`) between the 0.6.0 Python exporter and the Go exporter on one recorded round, keeping the 0.6.0 Python capture in the repository as files so the parity proof keeps running after the legacy Python files leave the repository.

**Revision `telemetry-modules` (round `wf-r3`, 2026-12-06).** The code of `bin/telemetry.py` moved into modules next to it, `scripts/telemetry_*.py`, which `scripts/telemetry.py` imports and nobody runs. `SKILL.md` names them in the row of `bin/telemetry.py` of its Scripts table, not one row each. `tests/lint.sh` exempts them from `R4.AC5`, but it exempts every name of `scripts/` that starts with `telemetry_`, whatever its extension, so a script such as `scripts/telemetry_extra.sh`, which a user could run, passes unlisted. The revision states which files are exempt (`R4.AC5`) and adds that case to `tests/lint.test.sh`.

**Revision `changelog-release` (round `wf-r3`, 2026-12-06).** The round releases the skill as `0.3.0` (decision 44 of round `wf-r3`): `SKILL.md` gets that version, and the entries under `## [Unreleased]` of `CHANGELOG.md` move under `## [0.3.0] - 2026-12-06`. Two criteria of this feature did not allow it. `R3.AC13` wanted the telemetry under `## [Unreleased]`, which a release leaves empty, so `tests/lint.sh` fails after it. The acceptance check of `R3.AC14` wanted the version to stay `0.2.1`, and so did the step of its proof. This revision lets the telemetry be described under `## [Unreleased]` or under a numbered entry, and checks that the two versions are equal without naming one (decision 45 of round `wf-r3`).

**Revision `readers-out` (stage 2, 2026-12-09).** Stage 2 removes `scripts/status.py`, `scripts/view.py`, `scripts/metrics.py`, `scripts/approve.sh`, `scripts/preflight-delivery.sh`, `scripts/validate-ci-walden.sh` and `scripts/close.py`, replacing them with commands of `bin/factory`. The telemetry section (`R3.AC6`), the end-to-end round (`R6.AC8`, `R6.AC10`) and `C4` now name `bin/factory status`, `bin/factory approve`, `bin/factory preflight` and `bin/factory close` in place of those removed scripts.

**Revision `setup-out` (stage 3, 2026-12-10).** Stage 3 removes `scripts/with-lock.sh`, `scripts/worktree.sh`, `scripts/agents.py`, `scripts/factory-init.sh`, `scripts/factory-adopt.py`, `scripts/notify.sh`, `scripts/wait.py` and `scripts/telemetry-hook.sh`, along with `tests/init.test.sh` and their other Bash tests, replacing them with commands of `bin/factory` (`factory-lock`, `factory-worktree`, `factory-agents`, `factory-setup`).

**Revision `go-telemetry-docs-and-parity` (stage 4, 2026-12-11).** Stage 4 moves all telemetry export, session tracing, lifecycle metrics, git commit logs, and daemon management into `bin/factory` (`bin/factory telemetry export [--final]`, `bin/factory telemetry status`, `bin/factory telemetry daemon`, `bin/factory telemetry stop`, `bin/factory telemetry sample`). This revision:

- updates `references/running.md` section 11, the `bin/factory` row of `SKILL.md`'s Scripts table, `README.md`'s telemetry section, and the two telemetry bullets of `references/agent-clis.md` to document the Go commands, `telemetry.sdk.language` = `go`, event-log timestamps (without `phases.jsonl` or `phases.lock`), and the Go state files (`R3`);
- updates `tests/lint.sh` and `tests/lint.test.sh` to read the eight telemetry settings from the Go source (`internal/telemetry`) and validate `bin/factory telemetry` subcommands and options so all lint checks keep running after the Python telemetry scripts leave the repository (`R4`);
- wires the `agent-session-tracing` and `factory-metrics-and-lifecycle` integration bridge in `internal/cli/` so session spans receive `factory.item.phase` and emit response metrics when all four telemetry packages run together;
- moves the template-contract (`R5`) and end-to-end round (`R6`, `R7`) proofs to Go tests against `internal/telemetry/telemetrytest.Collector` with zero Python execution at test time;
- adds `R8`, the 0.6.0-Python-vs-Go parity proof comparing Go output against committed 0.6.0 Python OTLP capture files on one recorded round, listing by name the three decided differences (`telemetry.sdk.language` = `go`, event-log timestamps on event-derived gauges, `item.phase` spans, and board logs, and structured event text for `operator.question.text` and `operator.decision.text` in `full` capture per Question 3, operator, 2026-12-12).

Removing the 17 legacy Python scripts (`scripts/telemetry*.py`, `scripts/session-costs.py`) and their Bash tests (`tests/telemetry-round.test.sh`, `tests/mock-collector.py`, and the other legacy Python test files), switching `internal/agents/telemetry.go` and `internal/closing/telemetry.go` from `bin/telemetry.py` to `bin/factory telemetry`, removing the legacy `bin/telemetry.py` and `bin/session-costs.py` rows from `SKILL.md` and remaining `bin/session-costs.py` or `python3` references across docs and templates belong to the telemetry-removal maintenance work. Updating `CHANGELOG.md` and bumping the skill version belong to the release step.

**Revision `stale-telemetry-text` (2026-12-12).** Release 0.7.0 (`telemetry-out`) removed all 17 legacy Python scripts (`scripts/telemetry*.py` and `scripts/session-costs.py`) and legacy Bash telemetry tests, leaving `scripts/` with no tracked files, and switched `internal/agents/telemetry.go` and `internal/closing/telemetry.go` directly to `bin/factory telemetry`. This revision removes the obsolete `scripts/telemetry_*.py` module exemption from `R4.AC5`, removes the obsolete glossary entry for a module of the removed Python exporter, updates `tests/lint.sh` and `tests/lint.test.sh` to drop that exemption, and updates the pre-removal transitional notes in `C2`, `C7`, `C9`, and Out Of Scope. Runtime behaviour of `bin/factory` and what a collector receives do not change.

In this document:

- *telemetry is enabled* and *telemetry is disabled*, *a setting*, *the spool*, *a record*, *the content* of a record, *the daemon*, *a sample*, *the mock collector*, *the trace of an item* and *the trace of the round* have the meanings that `otel-core-and-exporter`, `script-event-hooks`, `agent-session-tracing` and `factory-metrics-and-lifecycle` give them. In short: telemetry is enabled when `OTEL_EXPORTER_OTLP_ENDPOINT` is set and not empty and `OTEL_SDK_DISABLED` is not `true`; a setting is read from the environment, or else from `factory.env`, and the environment wins; the content is exported only when `FACTORY_OTEL_CAPTURE` is `full`;
- *the settings of telemetry* are the eight variables that `internal/telemetry` reads to configure itself: `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_EXPORTER_OTLP_HEADERS`, `OTEL_EXPORTER_OTLP_COMPRESSION`, `OTEL_EXPORTER_OTLP_TIMEOUT`, `OTEL_SERVICE_NAME`, `OTEL_RESOURCE_ATTRIBUTES`, `OTEL_SDK_DISABLED` and `FACTORY_OTEL_CAPTURE`;
- *the documents* are `SKILL.md`, the files of `references/`, the Markdown files of `assets/factory/`, and `README.md`, `CHANGELOG.md`, `CONTRIBUTING.md` and `SECURITY.md` when they exist, as `tests/lint.sh` reads them; *the templates* are the files of `assets/factory/`;
- *the telemetry section* is section 11 of `references/running.md`, whose heading names telemetry;
- *a loopback address* is `127.0.0.1`, `localhost` or `[::1]`;
- *the round of the end-to-end check* is one isolated scratch factory with item `A` (worktree `wt/app/feat`), item `B`, a fake Herdr, a fake Walden, a scratch `HOME` and `CLAUDE_CONFIG_DIR`, and `internal/telemetry/telemetrytest.Collector` on `127.0.0.1`, in which these happen in order:
  1. `bin/factory agents up` starts a team of agents and `bin/factory telemetry daemon` starts the Go telemetry daemon;
  2. `bin/factory lock` runs a command in `wt/app/feat` that exits 0, then one that `--run-timeout` stops, then one whose post hook fails, so the resource is dirty;
  3. `bin/factory approve` is run for item `A` (worktree `wt/app/feat`), and `bin/factory preflight` on that worktree;
  4. `bin/factory notify` notifies the operator;
  5. with item `A` in `spec` and a blocking question of item `A` and a non-blocking question of item `B` recorded in `board/events.jsonl` via `bin/factory ask`, `bin/factory telemetry sample` runs;
  6. the round moves on: `bin/factory assign` moves item `A` to `round 0`; `bin/factory answer` answers the question of item `A`; `bin/factory review submit` records a finding for item `A`; `bin/factory signal` records a signal;
  7. a pi session of the factory holds a prompt `Item A: ...`, a response with a tool call and its result, and a compaction; a Claude Code session of the factory holds a prompt that names no item, a response whose tool call reads a file under `wt/app/feat`, its result, a prompt after it, and a `cost-state` line;
  8. `bin/factory telemetry sample` runs again while `bin/factory lock` holds another resource of the factory;
  9. `bin/factory agents remove` removes one agent;
  10. `bin/factory close` closes the round (emitting `round.closed`), `bin/factory telemetry stop` stops the daemon, and `bin/factory telemetry export --final` flushes all remaining spans, logs, metrics, and trace roots;
- *the received records* are the spans, logs and metric points that the mock collector received in that round;
- *the recorded round* of the parity proof (`R8`) is one committed synthetic fixture round containing one spool (`state/telemetry/events.jsonl`), one event log (`board/events.jsonl`) with matching 0.6.0 generated boards (`board/STATUS.md`, `board/A-feat.md`, `RETRO.md`), pi and Claude Code session files, and deterministic local git commits, paired with the committed OTLP JSON requests captured by running the 0.6.0 Python exporter (`scripts/telemetry.py`) on that exact round in `metadata` and `full` capture.

<!-- assumed: the catalog of what the factory exports (span names, log events, metrics) goes in a section of references/running.md, not in a new reference file. -->
<!-- assumed: references/interview.md is changed too: the assistant writes PLAN.md from the interview, so a line of the template that the interview never asks about stays a placeholder. -->
<!-- assumed: sending telemetry to a collector that is not on the machine, and choosing `full` capture, are decisions of the operator: rule 8 of SKILL.md ("Nothing leaves the machine without the operator's OK") and hard invariant 5 of the constitution. The documents say so; no script enforces it. -->
<!-- assumed (revision telemetry-modules): the modules are exempt from the Scripts table by their name, and are named together in the row of `bin/telemetry.py`, rather than one row each, so that the table lists what a user runs (decision 15 of round `wf-r3`, option (b), taken by default on the reviewer's recommendation). -->
<!-- assumed (revision changelog-release): the version number is the operator's choice, made when the skill is released; this feature does not choose it, and its checks hold before and after a release. -->
<!-- assumed (revision changelog-release): the telemetry may be described under any numbered entry, not only the newest, and may name either `bin/factory telemetry` or historical `bin/telemetry.py` alongside `OTEL_EXPORTER_OTLP_ENDPOINT`. -->
<!-- assumed (revision go-telemetry-docs-and-parity): this revision leaves `bin/telemetry.py` and `bin/session-costs.py` rows in SKILL.md Scripts table intact until the telemetry-removal maintenance work deletes those scripts, so `tests/lint.sh` R4.AC5 stays green both before and after removal. -->
<!-- assumed (revision go-telemetry-docs-and-parity): `factory serve` is optional for this round (PLAN.md notes it leaves the round first if the time box is at risk), so this revision documents and checks the five core `bin/factory telemetry` subcommands (`export`, `status`, `daemon`, `stop`, `sample`) and does not depend on `factory-serve`. -->
<!-- assumed (revision go-telemetry-docs-and-parity): in `R6` and `R7`, starting and stopping the Go telemetry daemon explicitly via `bin/factory telemetry daemon`, `bin/factory telemetry stop`, and `bin/factory telemetry export --final` alongside `bin/factory agents up` and `bin/factory close` keeps the Go end-to-end tests passing both before and after the telemetry-removal maintenance work switches `internal/agents/telemetry.go` and `internal/closing/telemetry.go` from Python to Go. -->
<!-- assumed (revision stale-telemetry-text): 0.7.0 removed `scripts/telemetry.py` and all `scripts/telemetry_*.py` modules, leaving `scripts/` with no tracked files. `R4.AC5` remains active without any `telemetry_*.py` exemption so that any unlisted file placed under `scripts/` (including a `scripts/telemetry_*.py` file) is caught by `tests/lint.sh`, while `scripts/factory` in an installed copy or lint test tree matches the `bin/factory` row of `SKILL.md`. -->

## Requirements

### R1 A factory starts with telemetry off, and says how to turn it on

**User Story:** As an operator, I want a new factory to send nothing until I give it a collector, and to show me where to give it one, so that turning telemetry on is a choice I make.

#### Acceptance Criteria

1. `R1.AC1` WHILE no setting of telemetry is in the environment, WHEN `scripts/factory init` makes a factory, the system SHALL give that factory a `factory.env` with which telemetry is disabled.
   - Acceptance check: in a factory just made, with every setting of telemetry unset, `bin/factory telemetry status` prints a line that says disabled and names `OTEL_EXPORTER_OTLP_ENDPOINT`, and `state/telemetry/` does not exist after it.
2. `R1.AC2` The template `assets/factory/factory.env` SHALL hold, for each setting of telemetry, a line that names it and that the shell reads as a comment.
   - Acceptance check: each of the eight names appears in `assets/factory/factory.env` on a line that starts with `#`, and on no other line.
3. `R1.AC3` WHEN the line of `OTEL_EXPORTER_OTLP_ENDPOINT` in the template is written without its `#` and with the address of a collector, the system SHALL treat telemetry as enabled with that endpoint.
   - Acceptance check: the line taken from the template, its leading `#` removed and its value replaced by the address of the mock collector, appended to the `factory.env` of a scratch factory, makes `bin/factory telemetry status` say enabled and name that address.
4. `R1.AC4` The template `assets/factory/PLAN.md` SHALL have a line on which the assistant writes the telemetry of the round: off, or the endpoint and the capture mode that the operator chose.
   - Acceptance check: the template has one line that names `OTEL_EXPORTER_OTLP_ENDPOINT` and `FACTORY_OTEL_CAPTURE` and holds a placeholder between `<` and `>` for the choice.
5. `R1.AC5` The template `assets/factory/PLAN.md` SHALL list, under "Decisions reserved to the operator", sending telemetry to a collector that is not on the machine and choosing `full` capture.
   - Acceptance check: the list under that heading has an item that names telemetry, `full` and a collector off the machine.
6. `R1.AC6` `references/interview.md` SHALL tell the assistant to ask the operator whether the round sends telemetry, to which collector, and with which capture mode.
   - Acceptance check: the round of questions on the rules of engagement names telemetry, the collector and `FACTORY_OTEL_CAPTURE`.

### R2 Every factory has the telemetry binary

**User Story:** As an operator, I want every factory, new or updated, to carry the `bin/factory` binary with its built-in telemetry commands, so that turning telemetry on never finds a command missing.

#### Acceptance Criteria

1. `R2.AC1` WHEN `scripts/factory init` makes a factory, the system SHALL put `bin/factory`, with its telemetry commands, in it, executable.
   - Acceptance check: in a factory just made, `bin/factory` exists under `bin/`, has the execute bit, and `bin/factory telemetry --help` lists its telemetry subcommands (`export`, `status`, `daemon`, `stop`, `sample`).
2. `R2.AC2` WHEN `scripts/factory init --update-scripts` runs on a factory whose `bin/` is missing `bin/factory`, the system SHALL restore it.
   - Acceptance check: after `bin/factory` is removed from a factory's `bin/`, `--update-scripts` puts it back, executable, with `bin/factory telemetry --help` working.

### R3 What the documents say

**User Story:** As an operator or an assistant, I want the documents to say how to turn telemetry on, what it sends, and what it keeps on the machine, so that I can decide to use it without reading the code.

#### Acceptance Criteria

1. `R3.AC1` The table under "Scripts" of `SKILL.md` SHALL name the telemetry subcommands (`telemetry export`, `telemetry daemon`, `telemetry stop`, `telemetry status` and `telemetry sample`) in the row for `bin/factory`.
   - Acceptance check: the row of that table starting with `` `bin/factory` `` names `telemetry export`, `telemetry daemon`, `telemetry stop`, `telemetry status` and `telemetry sample`.
2. `R3.AC2` `SKILL.md` SHALL say that telemetry is off until `OTEL_EXPORTER_OTLP_ENDPOINT` is set and that turning it on is a decision of the operator, with a link to the telemetry section.
   - Acceptance check: `SKILL.md` names `OTEL_EXPORTER_OTLP_ENDPOINT` in a sentence that says telemetry is off without it and that the operator decides, and has a relative link to `references/running.md`.
3. `R3.AC3` `README.md` SHALL have a section on telemetry that says how to turn it on, that it is off by default, what `metadata` and `full` capture send, and that links to the telemetry section.
   - Acceptance check: `README.md` has a heading that names telemetry; its section names `OTEL_EXPORTER_OTLP_ENDPOINT`, `FACTORY_OTEL_CAPTURE`, `metadata` and `full`, and has a relative link to `references/running.md`.
4. `R3.AC4` The telemetry section SHALL name each setting of telemetry and say what it does.
   - Acceptance check: the section names the eight settings; a reader finds for each one what it changes.
5. `R3.AC5` The telemetry section SHALL say that a setting in the environment wins over `factory.env`, so that an endpoint exported in the operator's shell turns telemetry on.
   - Acceptance check: the section has a sentence that says so, naming `factory.env` and the environment.
6. `R3.AC6` The telemetry section SHALL say how the telemetry commands and daemon are run: started by `bin/factory agents up` (or `bin/factory telemetry daemon`), exported once by `bin/factory telemetry export` (with `--final` at close), sampled by `bin/factory telemetry sample`, shown by `bin/factory telemetry status` and the `telemetry:` line of `bin/factory status`, stopped by `bin/factory telemetry stop`, and flushed and stopped by `bin/factory close`.
   - Acceptance check: the section names `bin/factory agents up`, `bin/factory telemetry daemon`, `bin/factory telemetry export`, `--final`, `bin/factory telemetry sample`, `bin/factory telemetry status`, `bin/factory status`, `bin/factory telemetry stop` and `bin/factory close`, each with what it does, and names `telemetry.sdk.language` as `go` and event-log timestamps from `board/events.jsonl`.
7. `R3.AC7` The telemetry section SHALL say what `full` capture adds, that secrets are replaced by `[REDACTED]`, and that each text is cut at 64 KB with `truncated` set.
   - Acceptance check: the section names `full`, `[REDACTED]`, 64 KB and `truncated`.
8. `R3.AC8` The telemetry section SHALL say that each item has a trace of its own, that the records of no item are in the trace of the round, and that the response spans of an item link to the trace of the round.
   - Acceptance check: the section has those three facts, and names `factory.round.id`.
9. `R3.AC9` The telemetry section SHALL give, for each name in its table of exported records, whether it is a span, a log or a metric, and which command or source writes it.
   - Acceptance check: each row of that table has a name, one of the three kinds, and a Go command or source (no legacy `bin/telemetry.py`); `R6.AC9` checks that no exported name is missing from it.
10. `R3.AC10` The telemetry section SHALL name the files that `bin/factory telemetry` keeps under `state/telemetry/` and what each one is for, omitting files that the Go exporter does not create (`phases.jsonl` and `phases.lock`).
    - Acceptance check: the files table names `events.jsonl`, `cursors.json`, `lifecycle.json`, `lifecycle.lock`, `commits.txt`, `last.json`, `daemon.pid`, `daemon.log`, `daemon.lock`, `export.lock` and `sample.lock`, each with a short reason, and does not list `phases.jsonl` or `phases.lock`.
11. `R3.AC11` `references/agent-clis.md` SHALL say, in the section of pi, from which folder `bin/factory telemetry` reads the sessions of pi.
    - Acceptance check: the section of pi names `bin/factory telemetry` and `~/.pi/agent/sessions/`.
12. `R3.AC12` `references/agent-clis.md` SHALL say, in the section of Claude Code, from which folder `bin/factory telemetry` reads the sessions of Claude Code, and that `CLAUDE_CONFIG_DIR` moves it.
    - Acceptance check: the section of Claude Code names `bin/factory telemetry`, `~/.claude/projects/` and `CLAUDE_CONFIG_DIR`.
13. `R3.AC13` `CHANGELOG.md` SHALL describe the telemetry under `## [Unreleased]` or under a numbered entry.
    - Acceptance check: the text of at least one entry, from its `## [` heading to the next `## [` heading, names `OTEL_EXPORTER_OTLP_ENDPOINT` and either `bin/factory telemetry` or `bin/telemetry.py`; a `CHANGELOG.md` in which no entry names both fails the check.
14. `R3.AC14` The system SHALL keep the version of `SKILL.md` equal to the first numbered entry of `CHANGELOG.md`.
    - Acceptance check: `tests/lint.sh` passes its check of the version, which names no fixed number, on the tree before and after a release; a copy of the tree whose `SKILL.md` gives another version than the first numbered entry fails it.

### R4 The lint holds the documents to the code

**User Story:** As a maintainer, I want the lint to fail when a document names a setting, an option or a script that the code does not have, or a collector off the machine, so that the documents cannot drift from the telemetry they describe.

#### Acceptance Criteria

1. `R4.AC1` IF a document or a template names a variable whose name starts with `OTEL_` or `FACTORY_OTEL_` and that is not a setting of telemetry, THEN `tests/lint.sh` SHALL fail with a line that names it.
   - Acceptance check: reading the eight settings from the Go source (`internal/telemetry`) without requiring `scripts/telemetry.py`, a copy of the tree in which `README.md` names `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` makes `tests/lint.sh` fail with a line naming that variable; the tree as it is passes, and a family written with a trailing `*`, such as `OTEL_EXPORTER_OTLP_*`, is not taken for a variable.
2. `R4.AC2` IF a setting of telemetry is not named in `assets/factory/factory.env`, THEN `tests/lint.sh` SHALL fail with a line that names it.
   - Acceptance check: a copy of the tree whose template has lost the line of `OTEL_EXPORTER_OTLP_TIMEOUT` makes `tests/lint.sh` fail with a line naming that variable.
3. `R4.AC3` IF a document writes `bin/factory telemetry` followed by a subcommand or an option that the usage of `bin/factory telemetry` does not name, THEN `tests/lint.sh` SHALL fail with a line that names it.
   - Acceptance check: a copy of the tree in which `references/running.md` writes `bin/factory telemetry export --flush` makes `tests/lint.sh` fail with a line naming `--flush`, and a copy writing `bin/factory telemetry bogus` makes it fail naming `bogus`; an option of another command on the same line (such as `bin/factory status --json`) is not flagged.
4. `R4.AC4` IF a document or a template gives `OTEL_EXPORTER_OTLP_ENDPOINT` a value that is not empty, not a placeholder between `<` and `>`, and not a URL whose host is a loopback address, THEN `tests/lint.sh` SHALL fail with a line that names the file.
   - Acceptance check: a copy of the tree in which `README.md` writes `OTEL_EXPORTER_OTLP_ENDPOINT=http://192.0.2.20:4318`, an address of a documentation range, makes `tests/lint.sh` fail with a line naming `README.md`; values `http://127.0.0.1:4318`, `http://localhost:4318` and `<collector>` pass.
5. `R4.AC5` IF a file of `scripts/` whose name does not start with `factory-` is not named in the table under "Scripts" of `SKILL.md`, THEN `tests/lint.sh` SHALL fail with a line that names it.
   - Acceptance check: a copy of the tree with an extra executable `scripts/extra.sh` makes `tests/lint.sh` fail with a line naming `extra.sh`, and a copy with an extra executable `scripts/telemetry_extra.py` makes `tests/lint.sh` fail with a line naming `telemetry_extra.py` (no `telemetry_*.py` exemption exists); the tree as it is passes.
6. `R4.AC6` The system SHALL show each failure of `R4.AC1` to `R4.AC5` in `tests/lint.test.sh`, on a copy of the tree broken in that one way.
   - Acceptance check: `tests/lint.test.sh` has one case per criterion, and each passes only when `tests/lint.sh` fails on the check that the criterion names.

### R5 The templates and commands write what the telemetry reads

**User Story:** As a maintainer, I want each prompt, phase list, and `bin/factory` command that the roles and templates tell agents to use to be read by the Go telemetry exporter as written, so that a change of a template or command cannot silently empty a trace.

#### Acceptance Criteria

1. `R5.AC1` WHEN a pi session holds, as a prompt, the prompt that `assets/factory/roles/orchestrator.md` gives for the spec agent, filled in with an item declared in `board/events.jsonl`, `bin/factory telemetry export` SHALL export the response after it in the trace of that item.
   - Acceptance check: the prompt is taken from `assets/factory/roles/orchestrator.md`, placeholders filled in; the exported `agent.turn` and `gen_ai.chat` spans have the `traceId` of that item, computed by the test from the formula of `otel-core-and-exporter`, and `factory.item.source` = `prompt`.
2. `R5.AC2` WHEN `bin/factory ask` records a question for an item in `board/events.jsonl`, `bin/factory telemetry export` SHALL export one `operator.question` log with its number in the trace of its item.
   - Acceptance check: recording question 1 for item `A1` with `bin/factory ask` and exporting gives one `operator.question` log with `operator.question.number` = `1` and the `traceId` of item `A1`.
3. `R5.AC3` WHEN `bin/factory ask` records a non-blocking question with a default choice in `board/events.jsonl`, `bin/factory telemetry export` SHALL export its `operator.question` log with `operator.question.by_default` = `true`.
   - Acceptance check: recording a non-blocking question with `default` set via `bin/factory ask` and exporting gives an `operator.question` log with `operator.question.by_default` = `true`.
4. `R5.AC4` WHEN `bin/factory answer` records a decision for an earlier question in `board/events.jsonl`, `bin/factory telemetry export` SHALL export one `operator.decision` log with the seconds between the two event timestamps as `wait_seconds`.
   - Acceptance check: asking at `2026-11-20T10:00:00Z` and answering at `2026-11-20T16:00:00Z` via `bin/factory` gives an `operator.decision` log with `wait_seconds` = 21600 and `operator.decision.outcome` = `as recommended`.
5. `R5.AC5` WHEN `bin/factory review submit` records a finding for an item in `board/events.jsonl`, `bin/factory telemetry export` SHALL export one `review.finding.opened` log with the finding identifier, severity, owner and state.
   - Acceptance check: submitting a round with finding `0.1`, severity `minor`, owner `t-implementer` via `bin/factory review submit` gives a `review.finding.opened` log with `review.finding.id` = `0.1`, `review.finding.severity` = `minor`, `review.finding.owner` = `t-implementer` and `review.finding.state` = `open`.
6. `R5.AC6` WHEN `bin/factory signal` records a signal in `board/events.jsonl`, `bin/factory telemetry export` SHALL export one `retro.signal` log with its who and its source.
   - Acceptance check: running `bin/factory signal` as `t-spec` with `--source board/A1` gives a `retro.signal` log with `retro.who` = `t-spec` and `retro.source` = `board/A1`.
7. `R5.AC7` WHEN an item is in any phase listed by `assets/factory/board/STATUS.md`, `bin/factory telemetry export` SHALL export its `factory.items` point with that normalized phase (not `other`).
   - Acceptance check: for each phase in the `Phases:` line of `assets/factory/board/STATUS.md`, an item in that phase in `board/events.jsonl` gives a `factory.items` point whose `factory.item.phase` equals that phase with `_` for a space.
8. `R5.AC8` WHEN `bin/factory lock` runs in the worktree of an item declared in `board/events.jsonl`, `bin/factory telemetry export` SHALL export its `lock.run` span in the trace of that item.
   - Acceptance check: with item `A1` owning `wt/app/feat-a` in `board/events.jsonl`, the `lock.run` span of a `bin/factory lock` call in that worktree has the `traceId` of item `A1`.

### R6 One round, every source, one backend

**User Story:** As an operator reading a backend, I want every event of an item, from every command, event log and agent session, in the one trace of that item, and every event of the round correlated with it, so that I can follow a round from one place.

#### Acceptance Criteria

1. `R6.AC1` WHILE telemetry is enabled, WHEN the round of the end-to-end check runs, the system SHALL export the `lock.run`, `walden.approve`, `delivery.preflight`, `item.phase`, `agent.session`, `agent.turn`, `gen_ai.chat`, `agent.tool_call`, `agent.compaction` and `factory.item` spans and the `lock.incident`, `operator.question`, `operator.decision` and `review.finding.opened` logs of item `A` in the trace of item `A`, with `factory.item.phase` attached to item `A`'s session spans.
   - Acceptance check: each of those received records has the `traceId` of item `A`, computed by the test from the formula of `otel-core-and-exporter`, at least one record of each of those names was received, and item `A`'s session spans carry `factory.item.phase`.
2. `R6.AC2` WHEN a response of the Claude Code session of that round is given its item by the path of its tool call, the system SHALL export it in the trace of item `A`.
   - Acceptance check: the `agent.turn` and `gen_ai.chat` spans of that session have the `traceId` of item `A` and `factory.item.source` = `path`.
3. `R6.AC3` WHEN that round writes the question of item `B`, the system SHALL export its log in the trace of item `B`.
   - Acceptance check: the `operator.question` log of item `B` has the `traceId` of item `B`, which differs from that of item `A`.
4. `R6.AC4` WHEN that round writes the `operator.notify`, `agent.lifecycle`, `retro.signal`, `factory.attention` and `round.closed` logs, the system SHALL export them in the trace of the round.
   - Acceptance check: each of those received logs has the `traceId` of the round, computed by the test, and at least one log of each of those names was received.
5. `R6.AC5` The system SHALL give each `agent.turn` span of item `A` in that round one link to the trace of the round.
   - Acceptance check: each such span has one entry in `links`, whose `traceId` is that of the round.
6. `R6.AC6` The system SHALL give the resource of every request of that round the same `factory.round.id` and `telemetry.sdk.language` = `go`.
   - Acceptance check: every received resource has `factory.round.id` equal to the value that the test computes for the scratch factory and `telemetry.sdk.language` = `go`.
7. `R6.AC7` WHILE that round runs, the system SHALL export a point of each of the metrics `factory.items`, `factory.agents`, `factory.questions.blocking`, `factory.questions.non_blocking`, `factory.lock.held_seconds`, `factory.disk.free_gb`, `factory.attention.count`, `gen_ai.client.token.usage`, `gen_ai.client.operation.duration` and `factory.cost.usd`.
   - Acceptance check: the received metrics hold at least one point of each of those ten names.
8. `R6.AC8` WHEN that round ends with `bin/factory close`, `bin/factory telemetry stop` and `bin/factory telemetry export --final`, the system SHALL leave no telemetry daemon of the factory running and no byte of the spool unexported.
   - Acceptance check: after the daemon is stopped and the final export returns, the daemon pid is no longer running, and `bin/factory telemetry status` shows the daemon not running and `pending: events.jsonl 0 bytes`.
9. `R6.AC9` The telemetry section SHALL name every span name, every value of `event.name` and every metric name received in that round.
   - Acceptance check: the set of names received in the round run with `full` capture is a subset of the names that the catalog table of the telemetry section holds; removing one row (`agent.compaction`) from that table in a negative check makes the comparison fail and name `agent.compaction`.
10. `R6.AC10` IF the collector answers every request with HTTP 503 during that round and with 200 after it, THEN the system SHALL deliver every span of the round in a request answered 200, once.
    - Acceptance check: with the mock collector answering 503 until `bin/factory telemetry export --final` has returned, then 200 and one `bin/factory telemetry export`: each `spanId` received in any request is received in exactly one request answered 200, and the spans received in requests answered 200 include each span name of `R6.AC1` plus `factory.round`.

### R7 Capture and off, across every source

**User Story:** As an operator who sends telemetry to a shared backend, I want the rules of capture and of off to hold for every source at once, so that one source cannot leak what the others keep.

#### Acceptance Criteria

1. `R7.AC1` WHILE `FACTORY_OTEL_CAPTURE` is not `full`, WHEN the round of the end-to-end check runs with a marker text in each content it has, the system SHALL export none of those markers.
   - Acceptance check: the round holds a distinct marker in a command line of `bin/factory lock`, the body of the notification, the text of a question, of a decision, of the finding and of the signal, the pi prompt, the Claude Code tool arguments and a tool result; with capture unset, no received body holds any marker.
2. `R7.AC2` WHILE `FACTORY_OTEL_CAPTURE` is `full`, WHEN that round runs, the system SHALL export each of those markers.
   - Acceptance check: with `full`, each marker of `R7.AC1` is in a received body.
3. `R7.AC3` WHILE `FACTORY_OTEL_CAPTURE` is `full`, WHEN the contents of that round hold secrets, the system SHALL export each of them as `[REDACTED]`.
   - Acceptance check: a `Bearer` token in the command line of `bin/factory lock`, a `ghp_` token in the text of a question, and an `sk-` key in a Claude Code tool result are in no received body, and `[REDACTED]` appears in their cleaned attributes.
4. `R7.AC4` The system SHALL export no path of the scratch factory and no path of the scratch `HOME` in that round.
   - Acceptance check: in the round with `full` capture, no received body holds the real path of the scratch factory or the value of `HOME`, and `<factory>` appears where the factory path was replaced.
5. `R7.AC5` WHILE telemetry is disabled, WHEN that round runs, the system SHALL send no request.
   - Acceptance check: with the endpoint unset and the mock collector listening, the round ends with zero requests received; a contrast call with the endpoint set reaches the collector.
6. `R7.AC6` WHILE telemetry is disabled, WHEN that round runs, the system SHALL create no `state/telemetry/` in the factory and start no telemetry daemon.
   - Acceptance check: after the round run with the endpoint unset, `state/telemetry/` does not exist and no daemon lock or pid file exists; a contrast call with the endpoint set creates `state/telemetry/events.jsonl`.

### R8 Parity with the 0.6.0 Python exporter

**User Story:** As an operator moving from the 0.6.0 Python exporter to `bin/factory telemetry`, I want a parity proof comparing both exporters on the same recorded round, so that any unintended change in what a collector receives is caught before Python leaves the repository and stays guarded after it is gone.

#### Acceptance Criteria

1. `R8.AC1` WHEN the Go exporter (`bin/factory telemetry export` and `--final`) runs on the recorded round, the system SHALL send on every traces, logs and metrics request the same resource attribute keys and values as the committed 0.6.0 Python capture for that recorded round, differing only in `telemetry.sdk.language` (`go` in place of `python`) and the run-bound attributes verified against their formulas (`factory.round.id`, host `os.type` and `host.arch`, and `service.version` and `telemetry.sdk.version` equal to `SKILL.md`).
   - Acceptance check: comparing every received resource in the Go run against the committed 0.6.0 Python capture shows identical attribute keys and values once `telemetry.sdk.language` (`go` vs `python`) and the verified run-bound attributes are accounted for.
2. `R8.AC2` WHEN the Go exporter runs on the recorded round, the system SHALL send the exact same set of span names, log `event.name` values, and metric names, with the same trace-and-parent hierarchy and link topology, as the committed 0.6.0 Python capture.
   - Acceptance check: every span name, log `event.name`, and metric name across spool records, session spans (including `factory.item.phase`), response metrics (`gen_ai.client.token.usage`, `gen_ai.client.operation.duration`, `factory.cost.usd`), derived lock and code metrics, worktree `factory.git.commit` logs, `item.phase` spans, board logs, and trace roots matches the 0.6.0 Python capture with zero missing or unexpected extra names and identical parent-child and link structure.
3. `R8.AC3` WHEN the Go exporter runs on the recorded round in `metadata` capture and in `full` capture, the system SHALL match every span, log record, and metric data point of the committed 0.6.0 Python capture in attributes (keys, OTLP value types, and values), span kinds, scope names, deterministic nanosecond timestamps, session span identifiers, status codes and status messages, log bodies and severity numbers/texts, redaction, truncation, metric units, `asInt`-vs-`asDouble` representations, and numeric values, allowing only the three decided differences listed by name in the proof: (1) `telemetry.sdk.language` (`go` vs `python`), (2) event-log timestamps (with `factory.item.phase.entry_seen` = `true`, timestamp-derived `item.phase` `spanId`, `wait_seconds`, `review.finding.resolution_seconds`, and `factory.item`/`factory.round` root span `startTimeUnixNano`/`endTimeUnixNano` widened from `item.phase` spans) on event-derived gauges (`factory.items`, `factory.questions.blocking`, `factory.questions.non_blocking`), `item.phase` spans, board logs (`operator.question`, `operator.decision`, `review.finding.opened`, `review.finding.closed`, `retro.signal`), and trace root spans, and (3) `operator.question.text` and `operator.decision.text` in `full` capture carrying the question (`data.question`) and answer (`data.answer`) from `board/events.jsonl` instead of the rendered Markdown lines of `board/STATUS.md` (Question 3, operator, 2026-12-12), while bare `decision` logs match 0.6.0 identically and `metadata` capture omits both attributes.
   - Acceptance check: every attribute key, type, and value, every span kind, scope name, deterministic timestamp, session `spanId`, status code and status message, log severity and body, redaction and truncation field, and metric unit, representation (`asInt` vs `asDouble`), and value matches between the Go run and the committed 0.6.0 Python capture across both capture modes, Go's root span extents equal the `[min(start), max(end)]` of Go's delivered spans, Go's `operator.question.text` equals `data.question` and `question.answered` `operator.decision.text` equals `data.answer` from `board/events.jsonl` in `full` capture (and both are absent in `metadata` capture), each allowed difference is explicitly named in the allowlist, and zero unlisted differences exist.
4. `R8.AC4` IF an unlisted difference exists between the Go output and the committed 0.6.0 Python capture, THEN the parity comparator SHALL fail and name the unexpected difference.
   - Acceptance check: mutating a Go output snapshot in negative checks (changing one attribute value, dropping one span, changing `telemetry.sdk.name`, shifting a deterministic timestamp such as `lock.run` `startTimeUnixNano`, and changing an `asInt` gauge point to `asDouble`) causes the parity comparator to fail each time and report the exact mutated field or missing record.
5. `R8.AC5` The system SHALL execute the parity proof of `R8.AC1` to `R8.AC4` using only the committed recorded round and committed 0.6.0 Python capture files, without invoking `python3` or reading `scripts/telemetry.py`.
   - Acceptance check: the Go parity test runs completely offline in Go with zero `python3` execution and zero dependency on `scripts/telemetry*.py`, continuing to pass after the legacy Python files leave the repository.

## Non-Functional Requirements

- `NFR1` Standard library only and portability: the Go code and tests of this feature use only the Go standard library (`go.mod` stays without `require` directives), pass `gofmt -l .`, `go vet ./...`, and `go test ./...` on Linux and macOS, inject clocks without whole-second sleeps, and the shell lint checks (`tests/lint.sh`, `tests/lint.test.sh`) remain Bash 3.2 portable with no GNU-only option and leave no `__pycache__` or `.pyc` in `scripts/` or `bin/`. Bridged by every criterion.
- `NFR2` Isolation: the end-to-end round and parity checks reach no address but `127.0.0.1`, read no real session (scratch `HOME` and `CLAUDE_CONFIG_DIR`), touch no lock folder of the machine and no real Herdr, notify nobody, and leave no process running after they finish. Bridged by `R6.AC1` to `R6.AC10`, `R7.AC1` to `R7.AC6`, and `R8.AC1` to `R8.AC5`.
- `NFR3` Oracles outside the code: every expected identifier is computed by the test from the formulas of `otel-core-and-exporter` and `agent-session-tracing`, every marker, secret, time, and count is written by the test, and the parity baseline comes from the committed 0.6.0 Python capture; no check calls the code under test to compute its own expected values. Bridged by `R5.AC1` to `R5.AC8`, `R6.AC1` to `R6.AC6`, `R7.AC1` to `R7.AC4`, and `R8.AC1` to `R8.AC4`.
- `NFR4` Vendor neutrality and privacy of the documents and fixtures: the documents, templates, and committed parity fixtures name only the standard OpenTelemetry settings and `FACTORY_OTEL_CAPTURE`, no observability vendor, no real token or user path, and no collector address but a loopback address or a placeholder. Bridged by `R4.AC1`, `R4.AC2`, `R4.AC4`, and `R8.AC1` to `R8.AC5`.
- `NFR5` Readable documents: the text this feature adds or updates follows `assets/factory/skills/technical-writing/SKILL.md` and `assets/factory/skills/unslop/SKILL.md`. Bridged by the lint check on telemetry texts and the reviewer's reading of `R1.AC4` to `R1.AC6` and `R3.AC1` to `R3.AC13`.

## Constraints And Dependencies

- `C1` This feature depends on `otel-core-and-exporter`, `agent-session-tracing`, `factory-metrics-and-lifecycle`, and `script-event-hooks`: their Go packages under `internal/telemetry/`, their `bin/factory telemetry` subcommands, and `internal/telemetry/telemetrytest.Collector`. All four are merged into this worktree before the design of this revision is written. This feature does not depend on `factory-serve`.
- `C2` The files owned by this feature are: telemetry documentation (`references/running.md` section 11, the `bin/factory` row of `SKILL.md`'s Scripts table, `README.md`'s telemetry section, and the telemetry bullets of `references/agent-clis.md`), `tests/lint.sh`, `tests/lint.test.sh`, `tests/formats.test.sh`, the `agent-session-tracing` and `factory-metrics-and-lifecycle` wiring file in `internal/cli/`, the Go tests proving `R1.AC1`, `R1.AC3`, `R2`, `R5`, `R6`, `R7`, and `R8`, and the committed recorded round and 0.6.0 Python parity capture files. In revision `stale-telemetry-text`, only `tests/lint.sh` and `tests/lint.test.sh` change outside `.walden/specs/`, with zero changes to Go runtime code or `scripts/`.
- `C3` The roles of `assets/factory/roles/` do not change, so their limits of lines in `tests/lint.sh` hold as they are. The rules under "What holds a factory together" of `SKILL.md` do not change, so `references/lessons.md` needs no new row.
- `C4` No environment variable is added, and the meaning of none changes. The public contract (`OTEL_EXPORTER_OTLP_*`, `FACTORY_OTEL_CAPTURE`, format 1 of `bin/factory status --json`) is the operator's.
- `C5` `gofmt -l .` prints nothing, `go vet ./...`, the Go tests of this feature, `tests/lint.sh`, `tests/lint.test.sh`, and `tests/formats.test.sh` pass; the full `tests/run.sh` suite runs at integration on the merged tree, not in a task of this revision.
- `C6` No observability vendor, host name, LAN address, user path, real token, or private name appears in any tracked file (including the committed parity fixture and 0.6.0 capture files), and no compiled binary is committed.
- `C7` The telemetry settings checked by `tests/lint.sh` (`R4.AC1`, `R4.AC2`, `R1.AC2`) are read from the Go source (`internal/telemetry`) without requiring any Python telemetry script to exist.
- `C8` Preserved from revision `changelog-release`: this revision does not edit `CHANGELOG.md` (only the release step writes `CHANGELOG.md`). `R3.AC13` accepts telemetry described with `OTEL_EXPORTER_OTLP_ENDPOINT` and either `bin/factory telemetry` or `bin/telemetry.py`; `R3.AC14` checks that `SKILL.md` and `CHANGELOG.md` agree on the version without pinning a number.
- `C9` All 17 legacy Python files (`scripts/telemetry*.py`, `scripts/session-costs.py`) and legacy Bash telemetry tests were removed in 0.7.0, leaving `scripts/` with no tracked files; this feature adds or restores no file under `scripts/` and does not depend on any Python telemetry script.

## Out Of Scope

- Any change to the collector-visible telemetry contract outside the three decided differences (`telemetry.sdk.language` = `go`, event-log timestamps on event-derived gauges, `item.phase` spans, and board logs, and structured event text for `operator.question.text` and `operator.decision.text` in `full` capture per Question 3, operator, 2026-12-12).
- Documenting or depending on `bin/factory serve` (`factory-serve`, which may leave the round if the time box is at risk).
- Changes to `bin/factory` Go runtime code, `SKILL.md`, `README.md`, `references/`, `assets/factory/`, or `tests/formats.test.sh` in revision `stale-telemetry-text` (already updated for Go telemetry in 0.7.0).
- Editing `CHANGELOG.md` or bumping the release version in `SKILL.md` and Go code (the release step).
- A check against a real collector or backend, dashboards, queries or alerts of any backend, and the manual test of the round (`board/checklist.md` of the factory).
- Changes to the roles, to the rules of `SKILL.md`, and to `references/lessons.md`.
- Changes to `.github/workflows/`.
- A document in another language than English.
- Measured times or sizes of the end-to-end check: it states no number to meet.
