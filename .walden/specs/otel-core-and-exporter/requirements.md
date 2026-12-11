---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-11T18:16:59Z
last_modified: 2026-12-11T18:16:59Z
approved_fingerprint: sha256:1b660def3e8c842873f26153cdcd6b0ea99d4e29e0704a2ec6d1d6e1aa63115f
---

# Requirements Document

<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-04 -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-05 -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-11, for the stage-4 Go telemetry revision -->

## Introduction

A factory round leaves its events in many places: boards, locks, approvals, agent sessions. This feature owns the OpenTelemetry core and exporter of `walden-agentic-factory`: the package `internal/telemetry` and the `bin/factory telemetry` commands (`export` and `status`), which read records from the spool `state/telemetry/events.jsonl` (and from additional sources registered by later stage-4 features) and export them as OpenTelemetry traces, logs and metrics over OTLP/HTTP with JSON bodies.

The exporter is configured only by the standard OpenTelemetry variables (`OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_EXPORTER_OTLP_HEADERS`, `OTEL_EXPORTER_OTLP_COMPRESSION`, `OTEL_EXPORTER_OTLP_TIMEOUT`, `OTEL_SERVICE_NAME`, `OTEL_RESOURCE_ATTRIBUTES`, `OTEL_SDK_DISABLED`) and by `FACTORY_OTEL_CAPTURE=metadata|full`. Without an endpoint it does nothing at all. It gives every round and every item a trace identifier that any process of the factory computes the same way, redacts secrets and caps the size of every value, derives lock histograms and code counters from exported records, emits trace root spans on final export, and remembers in `state/telemetry/cursors.json` how far each source was exported, moving a cursor only when the collector accepted the data.

The revision of round `wf-otel-r2` fixed privacy, attribute caps, resource metadata and documentation: the user name and every user home folder under `/home/` or `/Users/` (including dash-encoded session folders) are replaced with `<user>`, tool call arguments and results are capped at 4096 bytes and thinking at 2048 bytes (with `factory.attr.truncated_fields` and `factory.attr.<name>.original_bytes`), the resource reports `service.version`, `telemetry.sdk.*`, `deployment.environment.name`, `os.type`, `host.arch` and `factory.base_commit`, and `references/running.md` documents those rules alongside token counting and the `gen_ai.agent.name` alias.

**Revision `go-telemetry-core` (stage 4, 2026-12-11).** Stage 4 replaces the Python telemetry modules (`scripts/telemetry.py` and `scripts/telemetry_*.py`) with Go inside `bin/factory`. This revision moves the telemetry core and exporter (`telemetry_core`, `_config`, `_record`, `_clean`, `_otlp`, `_state`, `_export` and the `--once`, `--final`, `--status` modes of `telemetry.py`) into the Go standard-library package `internal/telemetry` and the `bin/factory telemetry export [--final]` and `bin/factory telemetry status` commands. What a collector receives stays identical to 0.6.0 except `telemetry.sdk.language`, which becomes `go` (`R2.AC13`, operator decision 2026-12-11). The version carried by `service.version` and `telemetry.sdk.version` is compiled into the `bin/factory` binary (equal to `metadata.version` of `SKILL.md`). Daemon lifecycle (`daemon` and `stop`, formerly `R1.AC3` and `R7.AC4` to `R7.AC9`) moves to `factory-metrics-and-lifecycle`, and those criterion IDs stay reserved here without renumbering. Existing Python files, Bash tests and docs remain untouched until later items of the round (`otel-docs-and-integration-tests` and `telemetry-out`). Whether command event records stay in `state/telemetry/events.jsonl` or move to `board/events.jsonl` is left open here and decided jointly with the design of `script-event-hooks`.

In this document:

- *the endpoint* is the value of `OTEL_EXPORTER_OTLP_ENDPOINT`;
- *a setting* is one of the eight variables named above, read from the environment of the process (even when empty), or else from `factory.env` of the factory folder;
- *telemetry is enabled* when the endpoint is non-empty after trimming whitespace and `OTEL_SDK_DISABLED` (trimmed, case-insensitive) is not `true`; otherwise *telemetry is disabled*;
- *an export cycle* is one pass that reads pending records from the spool (and any registered sources) starting from their cursors, sends them to the collector, and advances each cursor only after HTTP 2xx;
- *a record* is one line of the spool: a span, a log or a metric in spool record version 1;
- *the content* of a record is the part of it exported only in `full` capture mode, such as a command line, a prompt or an output;
- *the mock collector* is an offline OTLP/HTTP server in the tests, bound to `127.0.0.1`, that records each request it receives;
- *the user name* is the name of the user running `bin/factory`: the values of `USER`, `LOGNAME`, and the OS user name of the process, each one that is non-empty after trimming;
- *a whole word* is an occurrence that no letter, digit or `_` comes just before or just after;
- *a dash-encoded path* is a path written as the two agent CLIs name a session folder: pi writes it between `--` and `--`, without its leading `/`, with each `/` written `-`; Claude Code writes it with each character other than an ASCII letter, digit or `-` written `-`;
- *the version* is the version of `walden-agentic-factory` compiled into `bin/factory`, equal to `metadata.version` in the front matter of `SKILL.md`;
- *the factory folder* is the folder given by `--factory <folder>`, or else the parent of the folder holding the `factory` executable.

<!-- assumed: a setting absent from the environment is read from factory.env, and the environment wins when both set it (including an explicitly empty environment value). Agents run in Herdr panes whose environment the operator does not control; factory.env is how the factory shares settings (source: internal/round/round.go). -->
<!-- assumed (revision wf-otel-r2): the user name is replaced in any letter case, so that `Alice` goes with `alice`; a user name shorter than 3 characters is replaced inside paths only, since as a word alone it would erase common words. A user name that is a common word (`root`, `runner`) is still replaced: privacy wins over readability. -->
<!-- assumed (revision wf-otel-r2): the caps are 4096 bytes for `gen_ai.tool.call.arguments` and `gen_ai.tool.call.result`, 2048 bytes for `factory.thinking`, and 65536 bytes for every other text. They are fixed: adding a setting to choose them would alter the public OpenTelemetry contract reserved to the operator (C2). -->
<!-- assumed (revision wf-otel-r2): the size before truncation is `factory.attr.<name>.original_bytes` in the project namespace rather than under `gen_ai.`. -->
<!-- assumed (revision wf-otel-r2): the environment attribute is `deployment.environment.name` (default `local`, omitted when `OTEL_RESOURCE_ATTRIBUTES` sets `deployment.environment.name` or `deployment.environment`). No `host.name` is added. -->
<!-- assumed (revision wf-otel-r2): the base commit is the first hexadecimal token (7 to 40 hex chars) after `product-commit:` in `state/origin`, omitting the rest of the line so no local path leaks. -->
<!-- assumed (revision wf-otel-r2): `agent.name` and `gen_ai.agent.name` are both kept and documented as aliases. -->
<!-- assumed (revision go-telemetry-core): the CLI uses subcommands `bin/factory telemetry export [--final]` and `bin/factory telemetry status` (matching `factory agents`, `factory worktree`, and `factory log verify`) so that `factory-metrics-and-lifecycle` can register `daemon` and `stop` subcommands under `factory telemetry` in a separate file without editing X's CLI file; both commands appear under `factory help assistant` and run for any caller without calling Herdr or requiring `team.tsv`. -->
<!-- assumed (revision go-telemetry-core): daemon lifecycle (`R1.AC3` and `R7.AC4` to `R7.AC9`) moves to `factory-metrics-and-lifecycle` per PLAN.md Queue rows 2 and 4; those IDs remain reserved in this specification and are not reused. `factory telemetry status` still reports daemon state read-only by probing `state/telemetry/daemon.lock` and `state/telemetry/daemon.pid`. -->

## Requirements

### R1 Telemetry is off unless an endpoint is configured

**User Story:** As an operator who does not use telemetry, I want the factory to behave as it does without telemetry, so that the feature costs me nothing.

#### Acceptance Criteria

1. `R1.AC1` WHILE telemetry is disabled, WHEN `bin/factory telemetry export` (with or without `--final`) runs, the system SHALL exit with status 0 without sending any request.
   - Acceptance check: with the endpoint unset, the mock collector listening, and records in the spool, both `export` and `export --final` exit 0 and the mock collector receives no request.
2. `R1.AC2` WHILE telemetry is disabled, WHEN `bin/factory telemetry export` (with or without `--final`) or `bin/factory telemetry status` runs, the system SHALL leave `state/telemetry/` as it was, creating, changing and removing no file there.
   - Acceptance check: a listing of `state/telemetry/` with sizes and contents, taken before and after each run, is identical; in a factory with no `state/telemetry/`, the folder still does not exist after them.
3. `R1.AC4` WHILE telemetry is disabled, WHEN `bin/factory telemetry status` runs, the system SHALL print a line that says telemetry is disabled and exit with status 0.
   - Acceptance check: the output has a line saying disabled, standard error is empty, and exit status is 0.
4. `R1.AC5` WHEN `OTEL_SDK_DISABLED` is `true`, in any letter case, and the endpoint is set, the system SHALL treat telemetry as disabled.
   - Acceptance check: with the endpoint pointing at the mock collector and `OTEL_SDK_DISABLED=TRUE`, `bin/factory telemetry export` with records in the spool exits 0 and sends no request.
5. `R1.AC6` WHEN a setting is set in the environment (including explicitly empty) and in `factory.env`, the system SHALL use the value of the environment.
   - Acceptance check: with `factory.env` naming one mock collector and the environment naming another, only the collector named by the environment receives the records; with `OTEL_EXPORTER_OTLP_ENDPOINT=""` in the environment and a collector in `factory.env`, no request is sent.
6. `R1.AC7` WHEN a setting is absent from the environment and set in `factory.env`, the system SHALL use the value of `factory.env`.
   - Acceptance check: with no `OTEL_EXPORTER_OTLP_ENDPOINT` in the environment and one in `factory.env`, `bin/factory telemetry export` sends the records to the mock collector named in `factory.env`.

### R2 OTLP/HTTP JSON transport

**User Story:** As an operator, I want the factory to speak plain OTLP/HTTP, so that any OpenTelemetry collector or backend can receive its telemetry.

#### Acceptance Criteria

1. `R2.AC1` WHEN an export cycle has span records to send, the system SHALL send them as an OTLP trace export request in JSON, with `Content-Type: application/json`, by HTTP `POST` to the endpoint followed by `/v1/traces`.
   - Acceptance check: the mock collector receives a `POST` on `/v1/traces` whose decoded body parses as JSON with `resourceSpans`, holding the spans of the spool.
2. `R2.AC2` WHEN an export cycle has log records to send, the system SHALL send them as an OTLP logs export request in JSON by HTTP `POST` to the endpoint followed by `/v1/logs`.
   - Acceptance check: the mock collector receives a `POST` on `/v1/logs` whose decoded body has `resourceLogs`, holding the logs of the spool.
3. `R2.AC3` WHEN an export cycle has metric records to send, the system SHALL send them as an OTLP metrics export request in JSON by HTTP `POST` to the endpoint followed by `/v1/metrics`.
   - Acceptance check: the mock collector receives a `POST` on `/v1/metrics` whose decoded body has `resourceMetrics`, holding the metrics of the spool.
4. `R2.AC4` WHEN the endpoint ends with `/` or has a path, the system SHALL send to that path followed by `/v1/<signal>`, with no doubled `/`.
   - Acceptance check: with the endpoints `http://127.0.0.1:<port>/` and `http://127.0.0.1:<port>/otlp`, the mock collector sees the paths `/v1/traces` and `/otlp/v1/traces`.
5. `R2.AC5` WHERE `OTEL_EXPORTER_OTLP_COMPRESSION` is unset or `gzip`, the system SHALL compress each request body with gzip and send `Content-Encoding: gzip`.
   - Acceptance check: the mock collector sees the header, and the body it received decompresses with gzip into the JSON request.
6. `R2.AC6` WHERE `OTEL_EXPORTER_OTLP_COMPRESSION` is `none`, the system SHALL send each request body uncompressed and without a `Content-Encoding` header.
   - Acceptance check: the mock collector sees no `Content-Encoding` header, and the raw body parses as JSON.
7. `R2.AC7` WHERE `OTEL_EXPORTER_OTLP_HEADERS` lists `key=value` pairs separated by commas, the system SHALL send each pair as an HTTP header of every request, with its value percent-decoded.
   - Acceptance check: with `OTEL_EXPORTER_OTLP_HEADERS=x-one=a%20b,x-two=c`, every request the mock collector receives carries `x-one: a b` and `x-two: c`.
8. `R2.AC8` IF the collector does not answer a request within `OTEL_EXPORTER_OTLP_TIMEOUT` milliseconds, or 10000 milliseconds when that setting is unset or not a positive integer, THEN the system SHALL abandon the request and count the export as failed.
   - Acceptance check: against a mock collector that holds its answer past a short configured timeout, `bin/factory telemetry export` abandons the request before the collector answers, exits 1, and reports a timeout for the signal.
9. `R2.AC9` The system SHALL give the resource of every export request the attribute `service.name`, whose value is a non-empty `OTEL_SERVICE_NAME` or, without one, `walden-agentic-factory`.
   - Acceptance check: the resource of each received request has `service.name` equal to the configured name, and to `walden-agentic-factory` without one.
10. `R2.AC10` WHERE `OTEL_RESOURCE_ATTRIBUTES` lists `key=value` pairs separated by commas, the system SHALL add each pair, percent-decoded, to the resource of every export request, except a `service.name` pair when `OTEL_SERVICE_NAME` is set.
    - Acceptance check: with `OTEL_RESOURCE_ATTRIBUTES=deployment.environment=test,team=a%2Cb,service.name=ignored` and `OTEL_SERVICE_NAME=chosen`, each received resource has `deployment.environment=test`, `team=a,b`, and one `service.name` equal to `chosen`.
11. `R2.AC11` The system SHALL give the resource of every export request the attribute `factory.round.id`, whose value is the round identifier of R3.
    - Acceptance check: each received resource has `factory.round.id`, equal to the value R3 defines for that factory folder, and `factory.round.name` when `ROUND` is set in `factory.env`.
12. `R2.AC12` The system SHALL give the resource of every export request the attribute `service.version`, the version compiled into the binary.
    - Acceptance check: each received resource has `service.version` equal to `metadata.version` read from the front matter of `SKILL.md`, even when running from a factory folder that has no `SKILL.md`.
13. `R2.AC13` The system SHALL give the resource of every export request the attributes `telemetry.sdk.name` = `walden-agentic-factory`, `telemetry.sdk.language` = `go` and `telemetry.sdk.version` = the version.
    - Acceptance check: each received resource has the three attributes with those exact values, with the version matching `SKILL.md`.
14. `R2.AC14` WHEN `OTEL_RESOURCE_ATTRIBUTES` gives neither `deployment.environment.name` nor `deployment.environment`, the system SHALL give the resource of every export request the attribute `deployment.environment.name` = `local`.
    - Acceptance check: without `OTEL_RESOURCE_ATTRIBUTES` the resource has `deployment.environment.name` = `local`; with `deployment.environment.name=staging` it has `staging`; with `deployment.environment=test` it has `deployment.environment` = `test` and no `deployment.environment.name`.
15. `R2.AC15` The system SHALL give the resource of every export request the attributes `os.type`, the operating system in lowercase as the semantic conventions name it, and `host.arch`, the architecture of the machine as they name it.
    - Acceptance check: on Linux `os.type` is `linux` and on macOS `darwin`; `host.arch` is `amd64` on x86_64/amd64 and `arm64` on arm64/aarch64.
16. `R2.AC16` WHEN the line `product-commit:` of `state/origin` starts with a word of 7 to 40 hexadecimal characters, the system SHALL give the resource of every export request the attribute `factory.base_commit`, that word.
    - Acceptance check: with `product-commit: e2e6cd9, with changes that are not committed`, the resource has `factory.base_commit` = `e2e6cd9`; with `product-commit: not a repository`, and with no `state/origin`, it has no `factory.base_commit`, and the export succeeds.
17. `R2.AC17` WHEN `OTEL_RESOURCE_ATTRIBUTES` gives a key of `R2.AC12`, `R2.AC13`, `R2.AC15` or `R2.AC16`, the system SHALL give the resource the value of that pair for it.
    - Acceptance check: with `OTEL_RESOURCE_ATTRIBUTES=service.version=9.9.9,os.type=plan9`, the resource has `service.version` = `9.9.9` and `os.type` = `plan9`, and the other attributes of `R2.AC13` to `R2.AC16` as without it.

### R3 Identifiers that every process computes alike

**User Story:** As an operator reading a backend, I want all the events of one item in one trace and all the events of the round correlated, so that I can follow a round without matching events by hand.

#### Acceptance Criteria

1. `R3.AC1` The system SHALL derive the round identifier from the real path of the factory folder and the `ROUND` of `factory.env`, so that every run in the same factory folder gives the same value.
   - Acceptance check: two runs in one factory folder, one of them reaching it through a symbolic link, export the same `factory.round.id`, matching the 0.6.0 SHA-256 formula.
2. `R3.AC2` WHEN two factory folders have different real paths, the system SHALL give them different round identifiers, even when their `ROUND` is the same.
   - Acceptance check: two scratch factories with the same `ROUND` export different `factory.round.id` values.
3. `R3.AC3` The system SHALL derive a round identifier that contains no name of a folder of the factory's path.
   - Acceptance check: for a scratch factory in a folder with a distinctive name and a `ROUND` that differs from it, the exported `factory.round.id` contains no `/` and no name of a folder of that path.
4. `R3.AC4` WHEN a record names an item, the system SHALL export it with the trace identifier of that item in the round, the same for every record of that item in every run.
   - Acceptance check: two records of item `A`, exported by two separate runs, carry the same `traceId`; a record of item `B` carries another.
5. `R3.AC5` WHEN a record names no item, the system SHALL export it with the trace identifier of the round.
   - Acceptance check: two records without an item, exported by two separate runs, carry the same `traceId`, different from the `traceId` of any item.
6. `R3.AC6` The system SHALL write every trace identifier as 32 lowercase hexadecimal characters that are not all zero, and every span identifier as 16 such characters.
   - Acceptance check: every received `traceId` matches `^[0-9a-f]{32}$` and is not all zeros, and every `spanId` matches `^[0-9a-f]{16}$` and is not all zeros.
7. `R3.AC7` WHEN a span record carries no span identifier, the system SHALL derive one from the record's source, generation and byte offset, so that the same record sent again after a failed export carries the same span identifier.
   - Acceptance check: a first `bin/factory telemetry export` against a collector that answers 503 and a second against one that answers 200 send the spans with identical `spanId` values.
8. `R3.AC8` WHEN a span record carries a valid span identifier or parent span identifier, the system SHALL export the span with those values, and drop an invalid `parent_span_id`.
   - Acceptance check: a record with a given valid `span_id` and `parent_span_id` arrives with that `spanId` and `parentSpanId`; a record with `"parent_span_id": "xyz"` arrives without `parentSpanId`.
9. `R3.AC9` WHEN a span record of the spool omits `parent_span_id`, the system SHALL export it with `parentSpanId` equal to the deterministic root span identifier of its item (`factory.item`) or of the round (`factory.round`), and with `factory.scope` equal to `item` when the record names an item and `round` otherwise.
   - Acceptance check: an item spool span without `parent_span_id` arrives with `factory.scope` = `item` and `parentSpanId` equal to `item_span_id(round_id, item)`; a round spool span without `parent_span_id` arrives with `factory.scope` = `round` and `parentSpanId` equal to `round_span_id(round_id)`.
10. `R3.AC10` WHEN a span record carries valid `links` (each an object with a non-zero 32-hex `trace_id` and non-zero 16-hex `span_id`), the system SHALL export those links as OTLP span links and ignore invalid link entries.
    - Acceptance check: a spool span with one valid link and one malformed link arrives with `links` holding only the valid `{"traceId", "spanId"}` entry.

### R4 What is captured, redacted and cut

**User Story:** As an operator, I want the telemetry to carry no secrets and nothing I did not ask for, so that I can send it to a shared backend.

#### Acceptance Criteria

1. `R4.AC1` WHILE `FACTORY_OTEL_CAPTURE` is `metadata`, unset, or any value other than `full`, the system SHALL export no part of the content of any record.
   - Acceptance check: a spool whose records have content with a marker text is exported in `metadata` mode, with the setting unset, and with the setting `verbose`; no received body contains the marker.
2. `R4.AC2` WHILE `FACTORY_OTEL_CAPTURE` is `full`, the system SHALL export the content of each record as attributes of its span or log.
   - Acceptance check: in `full` mode, the span received for a record with content has an attribute holding the content's marker text.
3. `R4.AC3` The system SHALL replace with `[REDACTED]` every secret it finds in an exported text: a `Bearer` token, a token starting `ghp_`, `github_pat_` or `sk-`, a `PRIVATE KEY` block, and the value of a key named like a token, a password, a secret or an authorization.
   - Acceptance check: a record with one sample of each kind, in its attributes and in its content, exported in `full` mode, arrives with `[REDACTED]` in place of each sample, and no received body contains any sample.
4. `R4.AC4` IF an exported text is longer than 65536 bytes in UTF-8, THEN the system SHALL cut it to at most 65536 bytes, at the boundary of a character.
   - Acceptance check: an attribute of 70000 bytes, and one of multi-byte characters across the limit, each arrive with at most 65536 bytes and decode as valid UTF-8.
5. `R4.AC5` WHEN the system cuts a text of a span or a log, the system SHALL give that span or log the boolean attribute `truncated` with the value `true`.
   - Acceptance check: the span with the 70000-byte attribute has `truncated` = `true`; a span with no cut text has no `truncated` attribute.
6. `R4.AC6` The system SHALL redact a text before it cuts it.
   - Acceptance check: a `ghp_` token that starts a few bytes before the 65536th byte arrives as `[REDACTED]`, with no part of the token in the received body.
7. `R4.AC7` The system SHALL keep the values of `OTEL_EXPORTER_OTLP_HEADERS` (and any endpoint password) out of every exported request body, out of the output of `bin/factory telemetry`, and out of every file under `state/telemetry/`.
   - Acceptance check: with a header value that is a marker text, the marker appears in the request headers only: not in any received body, not in the output of `export` and `status`, and not in any file under `state/telemetry/`.
8. `R4.AC8` The system SHALL replace, in every exported text, the real path of the factory folder with `<factory>`, and then the home folder of the user with `~`.
   - Acceptance check: a record whose attributes hold `<scratch factory>/wt/repo/x` and `$HOME/.config/x` arrives with `<factory>/wt/repo/x` and `~/.config/x`, and no received body contains the scratch factory's path or the value of `$HOME`.
9. `R4.AC9` The system SHALL replace with `<user>`, in every exported text, each whole word that is a user name of 3 characters or more in any letter case.
   - Acceptance check: with `USER=zqxuser`, a record whose attributes hold `drwx 2 zqxuser staff`, `ZqxUser wrote` and `zqxusers` arrives with `drwx 2 <user> staff`, `<user> wrote` and `zqxusers`; placeholders `<user>`, `<factory>` and `[REDACTED]` stay intact even when the user name matches them.
10. `R4.AC10` IF the user name has fewer than 3 characters, THEN the system SHALL leave its whole words as they are outside the paths of `R4.AC11` and `R4.AC13`.
    - Acceptance check: with `USER=qz` and `LOGNAME=qz`, `qz said` arrives unchanged and `/home/qz/x` arrives as `/home/<user>/x`.
11. `R4.AC11` The system SHALL replace with `<user>`, in every exported text, the folder name that follows `/home/` or `/Users/` at the start of a path, whatever user it names.
    - Acceptance check: `/home/someone/x`, `/Users/Some.One/y` and `"/Users/bob"` arrive as `/home/<user>/x`, `/Users/<user>/y` and `"/Users/<user>"`; `/srv/home/x` and `/home/` arrive unchanged; `$HOME/z` still arrives as `~/z`.
12. `R4.AC12` The system SHALL replace with `<factory>` the real path of the factory folder written as a dash-encoded path, in every exported text.
    - Acceptance check: the scratch factory's path in the form of pi, between `--` and `--`, arrives as `--<factory>--`; in the form of Claude Code, followed by `-wt-repo-x`, it arrives as `<factory>-wt-repo-x`; no received body holds either form.
13. `R4.AC13` The system SHALL replace with `<user>`, in every exported text, the folder name that follows `home-` or `Users-` at the start of a dash-encoded path.
    - Acceptance check: `/s/--Users-alice-dev-x--/f.jsonl` and `projects/-home-bob-dev-x` arrive as `/s/--Users-<user>-dev-x--/f.jsonl` and `projects/-home-<user>-dev-x`; `make-home-page` arrives unchanged.
14. `R4.AC14` The system SHALL make the replacements of `R4.AC8`, `R4.AC11`, `R4.AC12` and `R4.AC13` before that of `R4.AC9`.
    - Acceptance check: with `USER` set to the name of the scratch home's folder, `$HOME/x` arrives as `~/x` and the scratch factory's path as `<factory>`, with no `<user>` in either.
15. `R4.AC15` IF the text of an attribute named `gen_ai.tool.call.arguments` or `gen_ai.tool.call.result` is longer than 4096 bytes in UTF-8, THEN the system SHALL cut it to at most 4096 bytes, at the boundary of a character.
    - Acceptance check: in `full` capture, a tool result of 5000 bytes and tool arguments of multi-byte characters across the limit each arrive with at most 4096 bytes, decode as valid UTF-8, and start with the first bytes of the text that was written; a result of 4000 bytes arrives whole.
16. `R4.AC16` IF the text of an attribute named `factory.thinking` is longer than 2048 bytes in UTF-8, THEN the system SHALL cut it to at most 2048 bytes, at the boundary of a character.
    - Acceptance check: in `full` capture, a thinking of 3000 bytes arrives with at most 2048 bytes; one of 2000 bytes arrives whole; a prompt of 5000 bytes arrives whole.
17. `R4.AC17` WHEN the system cuts the text of one or more attributes of a span or a log, the system SHALL give that span or log the attribute `factory.attr.truncated_fields`, an array of the names of those attributes.
    - Acceptance check: a tool call span with a result of 5000 bytes and arguments of 100 bytes has `factory.attr.truncated_fields` holding `gen_ai.tool.call.result` only, and `truncated` = `true`; a span with no cut text has neither attribute.
18. `R4.AC18` WHEN the system cuts the text of an attribute, the system SHALL give its span or log the integer attribute `factory.attr.<name>.original_bytes`, where `<name>` is the name of that attribute, with the size in bytes of the text before the cut.
    - Acceptance check: the span of `R4.AC17` has `factory.attr.gen_ai.tool.call.result.original_bytes` = 5000 and no such attribute for the arguments; an attribute of 70000 bytes under another name has its own with 70000.

### R5 Reading the spool and deriving metrics

**User Story:** As a writer of events, I want to append a line to one file and know the exporter will send it and its derived metrics, so that commands never wait on the network.

#### Acceptance Criteria

1. `R5.AC1` WHEN an export cycle starts, the system SHALL read `state/telemetry/events.jsonl` from the byte offset that its cursor holds, or from the start when it has no cursor.
   - Acceptance check: after a first `bin/factory telemetry export` exported three records and three more were appended, a second `bin/factory telemetry export` sends only the three new ones.
2. `R5.AC2` WHEN a span record is exported, the system SHALL send it as a span with the record's name, start time, end time, attributes and status.
   - Acceptance check: a record with a name, two times (including 9-decimal nanosecond precision), attributes of each type and status `error` arrives with the exact `name`, `startTimeUnixNano`, `endTimeUnixNano`, attributes, and `status.code` 2.
3. `R5.AC3` WHEN a log record is exported, the system SHALL send it as a log record with the record's time, severity, body and attributes, and with the trace identifier of its item or of the round.
   - Acceptance check: a log record of item `A` with severity `WARN` arrives with its `timeUnixNano`, `severityText` `WARN`, `severityNumber` 13, its body and attributes, and the `traceId` of item `A`; `WARNING` is sent as `WARN` (13) and absent severity as `INFO` (9).
4. `R5.AC4` WHEN a metric record is exported, the system SHALL send it as a gauge data point with the record's name, unit, value, time and attributes.
   - Acceptance check: a metric record `factory.items` with value 3 and unit `{item}` arrives as a gauge whose data point has that value, time and attributes.
5. `R5.AC5` WHEN a record attribute is a text, an integer, a number with a fraction or a boolean, the system SHALL export it with the OTLP value of that type.
   - Acceptance check: the attributes arrive as `stringValue`, `intValue` (written as a JSON string), `doubleValue` and `boolValue`.
6. `R5.AC6` IF the last line of the spool does not end with a newline, THEN the system SHALL leave it, and its cursor before it, until the line is complete.
   - Acceptance check: a spool whose last line has no newline exports the lines before it; after the newline is appended, the next `bin/factory telemetry export` exports that line once.
7. `R5.AC7` IF a line of the spool is not a valid record, THEN the system SHALL skip it and export the records around it.
   - Acceptance check: a spool with a valid record, a line that is not JSON, a record of an unknown kind and another valid record sends the two valid records, and the next `bin/factory telemetry export` sends nothing.
8. `R5.AC8` IF the spool does not exist, THEN the system SHALL end the export cycle with nothing sent and count it as successful.
   - Acceptance check: `bin/factory telemetry export` in an enabled factory with no spool exits 0, and the mock collector receives no request.
9. `R5.AC9` IF the spool is shorter than the offset of its cursor, THEN the system SHALL read it from the start.
   - Acceptance check: after the spool was exported, then replaced by a shorter file of new records, `bin/factory telemetry export` sends the new records.
10. `R5.AC10` WHEN more records are pending than one request carries, the system SHALL send them all in the same export cycle, in several requests.
    - Acceptance check: 2000 pending span records are all received after one `bin/factory telemetry export`, over more than one request on `/v1/traces`.
11. `R5.AC11` WHEN an export cycle exports `lock.run` span records, the system SHALL derive and export in the same cycle the delta histogram `factory.lock.wait.duration` (unit `s`, from `wait_ms` divided by 1000) for every `lock.run` span and `factory.lock.held.duration` (unit `s`, from `hold_ms` divided by 1000) for every `lock.run` span carrying `hold_ms`, with the lock bucket bounds and attributes `lock.resource`, `lock.outcome`, `factory.item.id` (when set) and `agent.name` (when set).
    - Acceptance check: exporting two `lock.run` spans with `hold_ms` and one without `hold_ms` produces delta histogram points (`aggregationTemporality: 1`) on `/v1/metrics` with total wait count 3, total held count 2, matching sums and bucket counts, and the expected attributes.
12. `R5.AC12` WHEN an export cycle exports `factory.git.commit` log records, the system SHALL derive and export in the same cycle the monotonic delta sums `factory.code.lines_added` (`{line}`), `factory.code.lines_deleted` (`{line}`) and `factory.code.files_changed` (`{file}`), carrying `factory.item.id` (when set) and `agent.name` (when set).
    - Acceptance check: exporting two `factory.git.commit` logs for item `A` produces monotonic delta sum points (`aggregationTemporality: 1`, `isMonotonic: true`) whose `asInt` totals match the summed line and file counts with `factory.item.id` = `A`.
13. `R5.AC13` WHEN successive export cycles derive delta metrics for the same metric name and attribute set, the system SHALL persist each series end time in `state/telemetry/cursors.json` only after the collector accepts the batch (HTTP 2xx), so the next point starts where the previous accepted point ended and ends at least 1 millisecond after its start.
    - Acceptance check: after a failed batch (503) leaves `series` unchanged, two accepted batches for the same lock series produce contiguous points where point 2's `startTimeUnixNano` equals point 1's `timeUnixNano` and `timeUnixNano > startTimeUnixNano`.

### R6 The cursor moves only when the collector accepted the data

**User Story:** As an operator, I want no event lost and as few sent twice as possible when the collector is down or the exporter restarts, so that the backend tells the truth about the round.

#### Acceptance Criteria

1. `R6.AC1` WHEN every request of an export cycle receives an HTTP status from 200 to 299, the system SHALL record in `state/telemetry/cursors.json` the offset just after the last line it sent.
   - Acceptance check: after a successful `bin/factory telemetry export`, the offset that `cursors.json` gives for `events.jsonl` equals the size of the spool.
2. `R6.AC2` IF a request of an export cycle receives another status, or no answer, THEN the system SHALL leave the cursor of the spool where it was.
   - Acceptance check: after `bin/factory telemetry export` against a collector that answers 503, and after one against a closed port, the offset in `cursors.json` is unchanged, and a following `bin/factory telemetry export` against a collector that answers 200 sends the same records.
3. `R6.AC3` WHEN a run starts, the system SHALL resume from the cursor recorded by the runs before it.
   - Acceptance check: a second `bin/factory telemetry export` with nothing appended sends no request.
4. `R6.AC4` IF `cursors.json` cannot be parsed, THEN the system SHALL rename it to `cursors.json.bad` and read the spool from the start.
   - Acceptance check: with `cursors.json` holding text that is not JSON, `bin/factory telemetry export` exits 0, sends every record, leaves `cursors.json.bad` with the old text, and writes a valid `cursors.json`.
5. `R6.AC5` WHEN an export cycle starts while another run of the same factory is in an export cycle, the system SHALL wait until that cycle ends before it reads the spool.
   - Acceptance check: with two concurrent `bin/factory telemetry export` runs against a mock collector that holds the first answer briefly, every spool record is received exactly once.

### R7 Modes of the command

**User Story:** As an operator or a command of the factory, I want to export once, run a final export with trace roots, and inspect telemetry status, so that telemetry fits how a round is run and closed.

#### Acceptance Criteria

1. `R7.AC1` WHEN `bin/factory telemetry export` finishes an export cycle in which every request succeeded or nothing was pending, the system SHALL exit with status 0.
   - Acceptance check: `bin/factory telemetry export` against a mock collector that answers 200 exits 0.
2. `R7.AC2` IF a request of a `bin/factory telemetry export` cycle failed (non-2xx HTTP status, connection error, timeout, or invalid endpoint URL or scheme), THEN the system SHALL exit with status 1.
   - Acceptance check: `bin/factory telemetry export` against a collector answering 503, against a closed port, and with a `file:///etc/passwd` endpoint each exit 1.
3. `R7.AC3` IF a request of a `bin/factory telemetry export` cycle failed, THEN the system SHALL print on standard error one line that names the signal (or `endpoint` for an invalid URL) and the HTTP status or the error, with no stack trace.
   - Acceptance check: the error output of `bin/factory telemetry export` against a collector answering 503 has one line naming `traces` and `503`, and no `goroutine` or stack trace.
4. `R7.AC10` WHILE telemetry is enabled, WHEN `bin/factory telemetry status` runs, the system SHALL read state read-only without creating, modifying or removing any file under `state/telemetry/` and print the endpoint without user information or query, the capture mode in effect, whether a daemon runs and its pid (from `state/telemetry/daemon.lock` and `daemon.pid`), the bytes of the spool not yet exported, and the time and result of the last export cycle.
   - Acceptance check: after one failed and one successful `bin/factory telemetry export`, the output names the endpoint's scheme, host and port, `metadata`, daemon state (`running (pid <n>)` when `daemon.lock` is held, `not running` otherwise), `0 bytes` pending, and the last export result with its time; with `http://user:pw@127.0.0.1:<port>/?k=v`, neither `pw` nor `k=v` appears; with missing or unparsable `cursors.json` or `last.json`, `status` exits 0 without renaming or writing any file, and a directory listing of `state/telemetry/` is identical before and after `status`.
5. `R7.AC11` IF `state/telemetry/` cannot be created or written, THEN `bin/factory telemetry export` SHALL exit with status 1 and print one line on standard error that names `state/telemetry`, with no stack trace.
   - Acceptance check: with `state/telemetry` made a regular file, `bin/factory telemetry export` exits 1, its error output has one line naming `state/telemetry`, and no stack trace.
6. `R7.AC12` IF `bin/factory telemetry` runs with no subcommand, an unknown subcommand, an unknown option, or an unexpected argument, THEN the system SHALL exit with status 2 and print its usage on standard error without sending any request or modifying `state/telemetry/`.
   - Acceptance check: `bin/factory telemetry`, `bin/factory telemetry bogus`, `bin/factory telemetry export --bogus`, `bin/factory telemetry export extra`, and `bin/factory telemetry status extra` each exit 2 with usage on standard error, empty stdout, and nothing sent to the mock collector.
7. `R7.AC13` WHEN `bin/factory telemetry export --final` runs while telemetry is enabled, the system SHALL export one `factory.item` root span (with `factory.item.id`, `factory.scope` = `item`, and a link to `factory.round`) for each item whose spans were exported in the round and one `factory.round` root span (with `factory.scope` = `round`) covering the round's span extent, at most once per round.
   - Acceptance check: after exporting spans for item `A`, running `bin/factory telemetry export --final` exports `factory.item` (for `A`, linked to `factory.round`) and `factory.round` with the observed start/end extents; a second `export --final` sends neither root span again.
8. `R7.AC14` IF a `bin/factory telemetry export --final` cycle fails before the trace roots are accepted by the collector, THEN the system SHALL keep pending finalization recorded in `state/telemetry/cursors.json` so that the next `bin/factory telemetry export` cycle (with or without `--final`) completes finalization and exports the trace roots once it succeeds.
   - Acceptance check: after `export --final` fails against a 503 collector, a subsequent `export` (without `--final`) against a 200 collector exports the pending spans and the `factory.item` and `factory.round` root spans, and clears pending finalization.
9. `R7.AC15` WHEN `bin/factory telemetry --help`, `bin/factory telemetry export --help`, or `bin/factory telemetry status --help` (or `-h`) runs, the system SHALL print its usage on standard output, print nothing on standard error, exit with status 0, and leave `state/telemetry/` untouched.
   - Acceptance check: all six help invocations exit 0 with `usage: factory telemetry` on stdout, empty stderr, and an unchanged `state/telemetry/`.
10. `R7.AC16` WHEN `bin/factory telemetry export` or `bin/factory telemetry status` runs with `--factory <folder>` (or without `--factory`, defaulting to the parent of the executable's folder), the system SHALL operate on that factory folder for any caller without calling Herdr and without requiring `team.tsv`.
    - Acceptance check: calling both commands with `--factory <dir>` on a factory folder lacking `team.tsv` from an agent pane, a foreign pane, and with `HERDR_PANE_ID` unset succeeds with zero Herdr calls.
11. `R7.AC17` The system SHALL list `telemetry export` and `telemetry status` in `factory --help`, `factory telemetry --help`, and `factory help assistant`.
    - Acceptance check: `factory --help`, `factory telemetry --help`, and `factory help assistant` each include `telemetry export` and `telemetry status`, and agent roles (`orchestrator`, `spec`, `implementer`, `reviewer`, `tester`) do not list them in `factory help <role>`.

### R8 What the telemetry section says

**User Story:** As an operator who builds dashboards, I want the documentation to say what the token attributes count, which attribute names mean the same thing, what the resource carries and how texts are cleaned and cut, so that I neither count a token twice nor look for a text that was cut.

#### Acceptance Criteria

1. `R8.AC1` The telemetry section of `references/running.md` SHALL say that `gen_ai.usage.input_tokens` counts every input token, the uncached input, the cache read and the cache written, and that `gen_ai.usage.cache_read.input_tokens` and `gen_ai.usage.cache_creation.input_tokens` are parts of it, not to be added to it.
   - Acceptance check: the section names the three attributes and says that the two cache counts are included in `gen_ai.usage.input_tokens`.
2. `R8.AC2` The telemetry section SHALL say that `gen_ai.agent.name` carries the same value as `agent.name`, as an alias.
   - Acceptance check: the section names both attributes and calls one the alias of the other.
3. `R8.AC3` The telemetry section SHALL name each attribute that `R2.AC12` to `R2.AC16` put in the resource.
   - Acceptance check: the section names `service.version`, `telemetry.sdk.name`, `telemetry.sdk.language`, `telemetry.sdk.version`, `deployment.environment.name`, `os.type`, `host.arch` and `factory.base_commit`.
4. `R8.AC4` The telemetry section SHALL say that the user name and the folder of a user under `/home/` or `/Users/` become `<user>`, also in the folder names of sessions.
   - Acceptance check: the section names `<user>`, `/home/` and `/Users/`.
5. `R8.AC5` The telemetry section SHALL say the caps of `R4.AC15` and `R4.AC16`, the cap of every other text, and the attributes `factory.attr.truncated_fields` and `factory.attr.<name>.original_bytes`.
   - Acceptance check: the section names 4 KB with `gen_ai.tool.call.arguments` and `gen_ai.tool.call.result`, 2 KB with `factory.thinking`, 64 KB, `truncated`, `factory.attr.truncated_fields` and `original_bytes`.

## Non-Functional Requirements

- `NFR1` Standard library only and portability: `internal/telemetry` and `bin/factory telemetry` use only the Go standard library (`go.mod` has no `require`), pass `gofmt -l .`, `go vet ./...`, and `go test ./...` on Linux and macOS, and keep existing `tests/lint.sh` and `tests/telemetry.test.sh` passing while legacy Python scripts remain in the repository. Bridged by every criterion.
- `NFR2` No cost when off: a disabled factory sends nothing and writes nothing for telemetry. Bridged by `R1.AC1`, `R1.AC2`, `R1.AC4` and `R1.AC5`.
- `NFR3` At-least-once delivery: a record that the collector did not accept is sent again; a record is sent twice only after a failed export cycle, and then with the same identifiers. Bridged by `R3.AC7`, `R5.AC13`, `R6.AC1` to `R6.AC5` and `R7.AC14`.
- `NFR4` Privacy: no secret, no value of a request header, no endpoint password, no path of the factory folder in any of its forms, no home folder, no folder name of a user and no user name of 3 characters or more leaves the machine in a request body or is printed. Bridged by `R3.AC3`, `R4.AC1`, `R4.AC3`, `R4.AC6`, `R4.AC7`, `R4.AC8`, `R4.AC9`, `R4.AC11`, `R4.AC12`, `R4.AC13`, `R4.AC14` and `R7.AC10`.
- `NFR5` Durability: `cursors.json` and `last.json` are replaced atomically as a whole, never written in place, so a run that is killed leaves either the old file or the new one. Bridged by `R6.AC1`, `R6.AC4` and `R7.AC10`.
- `NFR6` Bounded waiting: no request waits on the network longer than the timeout of `R2.AC8`. Bridged by `R2.AC8`.
- `NFR7` Bounded payload: no text of a span or a log is longer than 65536 bytes, the arguments and the result of a tool call no longer than 4096 and the thinking no longer than 2048, and a cut text says what it was. Bridged by `R4.AC4`, `R4.AC5`, `R4.AC15` to `R4.AC18`.
- `NFR8` A resource that tells rounds and builds apart: what made the data, in which version, on which system and from which commit. Bridged by `R2.AC11` to `R2.AC17`.
- `NFR9` Fast, deterministic, offline tests: Go tests bind only to loopback (`127.0.0.1`), inject the clock and environment seams where applicable, never reach any external address, and never sleep for whole seconds. Bridged by `R2.AC8`, `R6.AC5` and `R7.AC10`.

## Constraints And Dependencies

- `C1` **Go package and CLI commands.** The core lives in `internal/telemetry` (Go standard library only, zero external `require` in `go.mod`), exposed through `bin/factory telemetry export [--final]` and `bin/factory telemetry status`. Its state folder is `<factory>/state/telemetry/`.
- `C2` **Fixed public OpenTelemetry contract.** Only the eight variables named in the Introduction configure telemetry. No new environment variable is added. What a collector receives stays identical to 0.6.0 except `telemetry.sdk.language` = `go` (`R2.AC13`, operator decision 2026-12-11).
- `C3` **Dependency on `command-registration` (item M).** Registering `telemetry export` and `telemetry status` in `internal/cli` uses item M's self-registration pattern so `otel-core-and-exporter`, `factory-metrics-and-lifecycle`, `factory-costs`, and `factory-serve` do not conflict in `internal/cli/`. Design sections, proofs, and code that wire CLI registration wait until item M's branch is merged into this worktree.
- `C4` **Shared package API for downstream stage-4 items.** `internal/telemetry` defines the spool record version 1 contract, settings and resource builder, deterministic identifiers, text cleaner and attribute caps, OTLP JSON encoders (including delta histograms, monotonic delta sums, and response metric helpers for `agent-session-tracing`), HTTP/gzip transport, atomic cursor/state store, and pluggable export-pass sources so `agent-session-tracing`, `factory-metrics-and-lifecycle`, `script-event-hooks`, `factory-costs`, `factory-serve`, and `otel-docs-and-integration-tests` build directly on it.
- `C5` **Spool boundary with `script-event-hooks` (item H) kept open.** `internal/telemetry` reads and exports spool record version 1 from `state/telemetry/events.jsonl` (`R5`, `R6`, and the parity proof of `otel-docs-and-integration-tests`). Whether command event records remain in `state/telemetry/events.jsonl` or move to `board/events.jsonl` is left open here and decided jointly between the designs of `otel-core-and-exporter` and `script-event-hooks`.
- `C6` **Legacy Python files and docs remain until items D and E.** `scripts/telemetry.py`, `scripts/telemetry_*.py`, `scripts/session-costs.py`, `tests/telemetry.test.sh`, `tests/mock-collector.py`, `CONTRIBUTING.md`, `SKILL.md`, `README.md`, `references/running.md`, and `tests/lint.sh` are not removed or broken by this item. `otel-docs-and-integration-tests` updates the telemetry documentation and adds the Python-vs-Go parity proof; `telemetry-out` removes the Python files and repoints `internal/agents/telemetry.go`, `internal/closing/telemetry.go`, `CONTRIBUTING.md`, and `tests/lint.sh`.
- `C7` **Version compiled into the binary.** The version carried by `service.version` and `telemetry.sdk.version` (`R2.AC12`, `R2.AC13`) is compiled into `bin/factory` (matching `metadata.version` of `SKILL.md`, as `skill.Version()` already embeds `SKILL.md`), so exported resources carry the version without requiring `SKILL.md` in the factory folder.
- `C8` **Public repository hygiene.** No observability vendor, host name, LAN address, user home path, private product name, or local factory script path appears in any tracked file.

## Out Of Scope

- Daemon lifecycle (`daemon`, `stop`, background export loop, `daemon.lock` ownership, `daemon.pid` writing, `daemon.log`, `--interval`, formerly `R1.AC3` and `R7.AC4` to `R7.AC9`), event-log-driven gauges, `item.phase` spans, and board logs: `factory-metrics-and-lifecycle` (item L).
- Tailing pi and Claude Code agent session files and classifying tool-call commands: `agent-session-tracing` (item S).
- Command event hooks, deciding whether command records leave `state/telemetry/events.jsonl` for `board/events.jsonl`, and replacing `telemetry.py --emit` and `--now`: `script-event-hooks` (item H).
- Cost reporting (`factory costs`): `factory-costs` (item C).
- Long-running `factory serve` loop and stall, question, or merge watches: `factory-serve` (item V).
- Updating `references/running.md`, `SKILL.md`, and `README.md` to `bin/factory telemetry` and adding the Python-vs-Go parity proof: `otel-docs-and-integration-tests` (item D).
- Removing the 17 Python telemetry files and their Bash tests, repointing `internal/agents/telemetry.go` and `internal/closing/telemetry.go`, and updating `CONTRIBUTING.md` and `tests/lint.sh`: `telemetry-out` (item E).
- Writing `CHANGELOG.md` (owned by the release item R).
- OTLP over gRPC and OTLP/HTTP with protobuf bodies; per-signal variables (`OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` and the like); client certificates (`OTEL_EXPORTER_OTLP_CERTIFICATE` and the like); `OTEL_EXPORTER_OTLP_PROTOCOL`, which is not read.
- Dropping a batch that the collector refuses permanently, such as HTTP 400: its cursor stays, and the export cycle fails again until the operator acts.
- Rotating, compacting or deleting the spool.
- Metric kinds in spool record version 1 other than a gauge (delta histograms and monotonic delta sums are derived by the exporter, not written as spool records).
- Waiting longer between attempts after failures (backoff).
- A setting that chooses the caps or the capture of content (`FACTORY_OTEL_CAPTURE_CONTENT`), and the full text of a cut attribute sent as a log of its own: a new variable of the public contract is a decision reserved to the operator.
- A required mean size reduction of attributes across a round: the caps are fixed here.
- `host.name`, `process.*` and any other resource attribute that names the machine, a user or a path.
- Removing `agent.name` or `gen_ai.agent.name` from session spans, or changing how tokens are counted.
- Replacing a host name, a user name written in another form than a whole word or a path, or the home of a user that is neither under `/home/` nor under `/Users/`.
- Caps on what commands write to the spool, or on `factory telemetry status` output and files under `state/telemetry/`.
