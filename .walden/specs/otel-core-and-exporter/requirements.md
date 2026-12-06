---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-06T07:52:27Z
last_modified: 2026-12-06T07:52:27Z
approved_fingerprint: sha256:065f02218d667d360d1f8684c8f9c018a112ea6e4aaa667b155a15c7f9d423ba
---

# Requirements Document

<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-04 -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-05 -->

## Introduction

A factory round leaves its events in many places: boards, locks, approvals, agent sessions. Nothing today sends them to an observability backend. This feature adds the core that every later telemetry feature builds on: one script, `scripts/telemetry.py` (installed in a factory as `bin/telemetry.py`), that reads the events that other scripts append to a spool file of the factory, `state/telemetry/events.jsonl`, and exports them as OpenTelemetry traces, logs and metrics over OTLP/HTTP with JSON bodies.

The script is configured only by the standard OpenTelemetry variables (`OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_EXPORTER_OTLP_HEADERS`, `OTEL_EXPORTER_OTLP_COMPRESSION`, `OTEL_EXPORTER_OTLP_TIMEOUT`, `OTEL_SERVICE_NAME`, `OTEL_RESOURCE_ATTRIBUTES`, `OTEL_SDK_DISABLED`) and by `FACTORY_OTEL_CAPTURE=metadata|full`. Without an endpoint it does nothing at all. It gives every round and every item a trace identifier that any process of the factory computes the same way, redacts secrets and caps the size of every value, and remembers in `state/telemetry/cursors.json` how far the spool was exported, moving that cursor only when the collector accepted the data.

This feature defines the format of a spool record. The features that write records (script hooks, agent session tracing, factory metrics) use that format; they are not part of this feature.

The revision of round `wf-otel-r2` fixes what the data of the round before showed in a backend. The OS user name still left the machine in 119 spans: in the output of `ls -la`, in the folders of sessions that pi and Claude Code name after a path with its `/` written as `-`, and in `/Users/<name>` paths that were not the home of the process. Each text was cut at 64 KB only, so the arguments, the results and the thinking of tool calls made 12 MB of attributes in one round, and a cut text did not say which attribute was cut or how long it was. The resource of a request named the service and the round only, and nothing said whether `gen_ai.usage.input_tokens` counts the cached input. Now the user name and every home are replaced, the three largest texts have smaller caps that the span reports, the resource names the version, the SDK, the environment, the system and the base commit, and `references/running.md` says what the token attributes count and that `gen_ai.agent.name` is an alias of `agent.name`.

In this document:

- *the endpoint* is the value of `OTEL_EXPORTER_OTLP_ENDPOINT`;
- *a setting* is one of the variables named above, read from the environment of the process, or else from `factory.env` of the factory folder;
- *telemetry is enabled* when the endpoint is set and not empty, and `OTEL_SDK_DISABLED` is not `true`; otherwise *telemetry is disabled*;
- *an export cycle* is one pass that reads the spool from its cursor, sends what it read, and moves the cursor;
- *a record* is one line of the spool: a span, a log or a metric;
- *the content* of a record is the part of it that is exported only in `full` capture mode, such as a command line, a prompt or an output;
- *the mock collector* is an OTLP/HTTP server of the tests, on `127.0.0.1`, that records each request it receives;
- *the user name* is the name of the user that runs `bin/telemetry.py`: the value of `USER`, of `LOGNAME`, and the name that the password database gives to the user of the process, each one that is not empty;
- *a whole word* is an occurrence that no letter, digit or `_` comes just before or just after;
- *a dash-encoded path* is a path written as the two CLIs name the folder of a session: pi writes it between `--` and `--`, without its first `/`, with each `/` written `-`; Claude Code writes it with each character that is not a letter, a digit or `-` written `-`;
- *the version* is the version of `walden-agentic-factory` that `bin/telemetry.py` belongs to, the one that `SKILL.md` of the same repository declares.

<!-- assumed: a setting absent from the environment is read from factory.env, and the environment wins when both set it. Agents run in Herdr panes whose environment the operator does not control; factory.env is how the scripts of a factory already share their settings (source: scripts/status.py setting(), scripts/with-lock.sh). -->
<!-- assumed (revision wf-otel-r2): the user name is replaced in any letter case, so that `Alice` goes with `alice`; a user name shorter than 3 characters is replaced inside paths only, since as a word alone it would erase common words. A user name that is a common word (`root`, `runner`) is still replaced: what leaves the machine wins over what reads well. -->
<!-- assumed (revision wf-otel-r2): the caps are those of the audit TEL-08: 4096 bytes for the arguments and the result of a tool call, 2048 for the thinking, 65536 for every other text. They are fixed: a setting to choose them (the audit proposes `FACTORY_OTEL_CAPTURE_CONTENT`) would be a new variable of the public OpenTelemetry contract, which PLAN.md reserves to the operator, and C2 forbids it. The 64 KB of the constitution, hard invariant 5, stays the bound of every text, with `truncated` = `true`; the smaller caps are inside it. -->
<!-- assumed (revision wf-otel-r2): the size before the cut is `factory.attr.<name>.original_bytes`, in the namespace of this project, rather than `gen_ai.tool.call.result_bytes` as the audit writes it: the exporter caps any attribute by its name, the `gen_ai.` namespace belongs to the semantic conventions, and an attribute name must not also be the prefix of another one. -->
<!-- assumed (revision wf-otel-r2): the environment is `deployment.environment.name`, the name that the semantic conventions give it since `deployment.environment` was deprecated, with `local` by default; the factory is never run with an endpoint in CI, and a pair of `OTEL_RESOURCE_ATTRIBUTES` names another environment. No `host.name` is added: it would name the machine. -->
<!-- assumed (revision wf-otel-r2): the base commit is the commit that `scripts/factory-init.sh` wrote on the line `product-commit:` of `state/origin` when the factory was made, the only record of the product's commit that a factory keeps. Only the hexadecimal word at its start is taken: the rest of that line can name a path. -->
<!-- assumed (revision wf-otel-r2): the duplicate `agent.name` / `gen_ai.agent.name` is kept and documented as an alias, the second way that the audit TEL-12 allows. The two are required on each `agent.turn` span by `agent-session-tracing` `R2.AC8`, which items A and D revise in the same round; removing one belongs to that specification, and `agent.name` joins the spans to the logs of `script-event-hooks`. -->

## Requirements

### R1 Telemetry is off unless an endpoint is configured

**User Story:** As an operator who does not use telemetry, I want the factory to behave exactly as it does today, so that the feature costs me nothing.

#### Acceptance Criteria

1. `R1.AC1` WHILE telemetry is disabled, WHEN `bin/telemetry.py --once` runs, the system SHALL exit with status 0 without sending any request.
   - Acceptance check: with the endpoint unset, the mock collector listening, and records in the spool, the run exits 0 and the mock collector has received no request.
2. `R1.AC2` WHILE telemetry is disabled, WHEN `bin/telemetry.py --once`, `--daemon` or `--status` runs, the system SHALL leave `state/telemetry/` as it was, creating, changing and removing no file there.
   - Acceptance check: a listing of `state/telemetry/` with sizes and contents, taken before and after each of the three runs, is the same; in a factory with no `state/telemetry/`, the folder still does not exist after them.
3. `R1.AC3` WHILE telemetry is disabled, WHEN `bin/telemetry.py --daemon` runs, the system SHALL exit with status 0 without starting a background process.
   - Acceptance check: the run exits 0, and no process whose command line is that `bin/telemetry.py` is running after it.
4. `R1.AC4` WHILE telemetry is disabled, WHEN `bin/telemetry.py --status` runs, the system SHALL print a line that says telemetry is disabled.
   - Acceptance check: the output has a line that says disabled, and exit status is 0.
5. `R1.AC5` WHEN `OTEL_SDK_DISABLED` is `true`, in any letter case, and the endpoint is set, the system SHALL treat telemetry as disabled.
   - Acceptance check: with the endpoint pointing at the mock collector and `OTEL_SDK_DISABLED=true`, `--once` with records in the spool sends no request.
6. `R1.AC6` WHEN a setting is set in the environment and in `factory.env`, the system SHALL use the value of the environment.
   - Acceptance check: `factory.env` names one mock collector and the environment another; only the one named by the environment receives the records.
7. `R1.AC7` WHEN a setting is absent from the environment and set in `factory.env`, the system SHALL use the value of `factory.env`.
   - Acceptance check: with no `OTEL_EXPORTER_OTLP_ENDPOINT` in the environment and one in `factory.env`, `--once` sends the records to the mock collector it names.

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
   - Acceptance check: a mock collector that holds its answer for 5 seconds, with a timeout of 500 ms, makes `--once` exit 1 before those 5 seconds have passed.
9. `R2.AC9` The system SHALL give the resource of every export request the attribute `service.name`, whose value is a non-empty `OTEL_SERVICE_NAME` or, without one, `walden-agentic-factory`.
   - Acceptance check: the resource of each received request has `service.name` equal to the configured name, and to `walden-agentic-factory` without one.
10. `R2.AC10` WHERE `OTEL_RESOURCE_ATTRIBUTES` lists `key=value` pairs separated by commas, the system SHALL add each pair, percent-decoded, to the resource of every export request, except a `service.name` pair when `OTEL_SERVICE_NAME` is set.
    - Acceptance check: with `OTEL_RESOURCE_ATTRIBUTES=deployment.environment=test,team=a%2Cb`, each received resource has `deployment.environment=test` and `team=a,b`.
11. `R2.AC11` The system SHALL give the resource of every export request the attribute `factory.round.id`, whose value is the round identifier of R3.
    - Acceptance check: each received resource has `factory.round.id`, equal to the value R3 defines for that factory folder.
12. `R2.AC12` The system SHALL give the resource of every export request the attribute `service.version`, the version.
    - Acceptance check: each received resource has `service.version` equal to the version that the test reads from the front matter of `SKILL.md`.
13. `R2.AC13` The system SHALL give the resource of every export request the attributes `telemetry.sdk.name` = `walden-agentic-factory`, `telemetry.sdk.language` = `python` and `telemetry.sdk.version` = the version.
    - Acceptance check: each received resource has the three attributes with those values, the version read by the test from `SKILL.md`.
14. `R2.AC14` WHEN `OTEL_RESOURCE_ATTRIBUTES` gives neither `deployment.environment.name` nor `deployment.environment`, the system SHALL give the resource of every export request the attribute `deployment.environment.name` = `local`.
    - Acceptance check: without `OTEL_RESOURCE_ATTRIBUTES` the resource has `deployment.environment.name` = `local`; with `deployment.environment.name=staging` it has `staging`; with `deployment.environment=test` it has `deployment.environment` = `test` and no `deployment.environment.name`.
15. `R2.AC15` The system SHALL give the resource of every export request the attributes `os.type`, the operating system in lowercase as the semantic conventions name it, and `host.arch`, the architecture of the machine as they name it.
    - Acceptance check: on Linux `os.type` is `linux` and on macOS `darwin`; `host.arch` is `amd64` where `uname -m` prints `x86_64` and `arm64` where it prints `arm64` or `aarch64`.
16. `R2.AC16` WHEN the line `product-commit:` of `state/origin` starts with a word of 7 to 40 hexadecimal characters, the system SHALL give the resource of every export request the attribute `factory.base_commit`, that word.
    - Acceptance check: with `product-commit: e2e6cd9, with changes that are not committed`, the resource has `factory.base_commit` = `e2e6cd9`; with `product-commit: not a repository`, and with no `state/origin`, it has no `factory.base_commit`, and the export succeeds.
17. `R2.AC17` WHEN `OTEL_RESOURCE_ATTRIBUTES` gives a key of `R2.AC12`, `R2.AC13`, `R2.AC15` or `R2.AC16`, the system SHALL give the resource the value of that pair for it.
    - Acceptance check: with `OTEL_RESOURCE_ATTRIBUTES=service.version=9.9.9,os.type=plan9`, the resource has `service.version` = `9.9.9` and `os.type` = `plan9`, and the other attributes of `R2.AC13` to `R2.AC16` as without it.

### R3 Identifiers that every process computes alike

**User Story:** As an operator reading a backend, I want all the events of one item in one trace and all the events of the round correlated, so that I can follow a round without matching events by hand.

#### Acceptance Criteria

1. `R3.AC1` The system SHALL derive the round identifier from the real path of the factory folder and the `ROUND` of `factory.env`, so that every run in the same factory folder gives the same value.
   - Acceptance check: two runs in one factory folder, one of them reaching it through a symbolic link, export the same `factory.round.id`.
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
7. `R3.AC7` WHEN a span record carries no span identifier, the system SHALL derive one from the record's source and position, so that the same record sent again after a failed export carries the same span identifier.
   - Acceptance check: a first `--once` against a collector that answers 503 and a second against one that answers 200 send the spans with the same `spanId` values.
8. `R3.AC8` WHEN a span record carries a valid span identifier or parent span identifier, the system SHALL export the span with those values.
   - Acceptance check: a record with a given `span_id` and `parent_span_id` arrives with that `spanId` and `parentSpanId`.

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
7. `R4.AC7` The system SHALL keep the values of `OTEL_EXPORTER_OTLP_HEADERS` out of every exported request body, out of the output of `bin/telemetry.py`, and out of every file under `state/telemetry/`.
   - Acceptance check: with a header value that is a marker text, the marker is in the request headers only: not in any received body, not in the output of `--once` and `--status`, and not in any file under `state/telemetry/`.
8. `R4.AC8` The system SHALL replace, in every exported text, the real path of the factory folder with `<factory>`, and then the home folder of the user with `~`.
   - Acceptance check: a record whose attributes hold `<scratch factory>/wt/repo/x` and `$HOME/.config/x` arrives with `<factory>/wt/repo/x` and `~/.config/x`, and no received body contains the scratch factory's path or the value of `$HOME`.
9. `R4.AC9` The system SHALL replace with `<user>`, in every exported text, each whole word that is the user name in any letter case, when the user name has 3 characters or more.
   - Acceptance check: with `USER=zqxuser`, a record whose attributes hold `drwx 2 zqxuser staff`, `ZqxUser wrote` and `zqxusers` arrives with `drwx 2 <user> staff`, `<user> wrote` and `zqxusers`; no received body holds, as a whole word, the name that `id -un` prints.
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
17. `R4.AC17` WHEN the system cuts the text of one or more attributes of a span or a log, it SHALL give that span or log the attribute `factory.attr.truncated_fields`, an array of the names of those attributes.
    - Acceptance check: a tool call span with a result of 5000 bytes and arguments of 100 bytes has `factory.attr.truncated_fields` holding `gen_ai.tool.call.result` only, and `truncated` = `true`; a span with no cut text has neither attribute.
18. `R4.AC18` WHEN the system cuts the text of an attribute, it SHALL give its span or log the integer attribute `factory.attr.<name>.original_bytes`, where `<name>` is the name of that attribute, with the size in bytes of the text before the cut.
    - Acceptance check: the span of `R4.AC17` has `factory.attr.gen_ai.tool.call.result.original_bytes` = 5000 and no such attribute for the arguments; an attribute of 70000 bytes under another name has its own with 70000.

### R5 Reading the spool

**User Story:** As a writer of events, I want to append a line to one file and know the exporter will send it, so that my script never waits on the network.

#### Acceptance Criteria

1. `R5.AC1` WHEN an export cycle starts, the system SHALL read `state/telemetry/events.jsonl` from the byte offset that its cursor holds, or from the start when it has no cursor.
   - Acceptance check: after a first `--once` exported three records and three more were appended, a second `--once` sends only the three new ones.
2. `R5.AC2` WHEN a span record is exported, the system SHALL send it as a span with the record's name, start time, end time, attributes and status.
   - Acceptance check: a record with a name, two times, attributes of each type and status `error` arrives with the same `name`, `startTimeUnixNano`, `endTimeUnixNano`, attributes, and `status.code` 2.
3. `R5.AC3` WHEN a log record is exported, the system SHALL send it as a log record with the record's time, severity, body and attributes, and with the trace identifier of its item or of the round.
   - Acceptance check: a log record of item `A` with severity `WARN` arrives with its `timeUnixNano`, `severityText` `WARN`, `severityNumber` 13, its body and attributes, and the `traceId` of item `A`.
4. `R5.AC4` WHEN a metric record is exported, the system SHALL send it as a gauge data point with the record's name, unit, value, time and attributes.
   - Acceptance check: a metric record `factory.items` with value 3 and unit `{item}` arrives as a gauge whose data point has that value, time and attributes.
5. `R5.AC5` WHEN a record attribute is a text, an integer, a number with a fraction or a boolean, the system SHALL export it with the OTLP value of that type.
   - Acceptance check: the attributes arrive as `stringValue`, `intValue` (written as a JSON string), `doubleValue` and `boolValue`.
6. `R5.AC6` IF the last line of the spool does not end with a newline, THEN the system SHALL leave it, and its cursor before it, until the line is complete.
   - Acceptance check: a spool whose last line has no newline exports the lines before it; after the newline is appended, the next `--once` exports that line once.
7. `R5.AC7` IF a line of the spool is not a valid record, THEN the system SHALL skip it and export the records around it.
   - Acceptance check: a spool with a valid record, a line that is not JSON, a record of an unknown kind and another valid record sends the two valid records, and the next `--once` sends nothing.
8. `R5.AC8` IF the spool does not exist, THEN the system SHALL end the export cycle with nothing sent and count it as successful.
   - Acceptance check: `--once` in an enabled factory with no spool exits 0, and the mock collector receives no request.
9. `R5.AC9` IF the spool is shorter than the offset of its cursor, THEN the system SHALL read it from the start.
   - Acceptance check: after the spool was exported, then replaced by a shorter file of new records, `--once` sends the new records.
10. `R5.AC10` WHEN more records are pending than one request carries, the system SHALL send them all in the same export cycle, in several requests.
    - Acceptance check: 2000 pending span records are all received after one `--once`, over more than one request on `/v1/traces`.

### R6 The cursor moves only when the collector accepted the data

**User Story:** As an operator, I want no event lost and as few sent twice as possible when the collector is down or the exporter restarts, so that the backend tells the truth about the round.

#### Acceptance Criteria

1. `R6.AC1` WHEN every request of an export cycle receives an HTTP status from 200 to 299, the system SHALL record in `state/telemetry/cursors.json` the offset just after the last line it sent.
   - Acceptance check: after a successful `--once`, the offset that `cursors.json` gives for the spool equals the size of the spool.
2. `R6.AC2` IF a request of an export cycle receives another status, or no answer, THEN the system SHALL leave the cursor of the spool where it was.
   - Acceptance check: after `--once` against a collector that answers 503, and after one against a closed port, the offset in `cursors.json` is unchanged, and a following `--once` against a collector that answers 200 sends the same records.
3. `R6.AC3` WHEN a run starts, the system SHALL resume from the cursor recorded by the runs before it.
   - Acceptance check: a second `--once` with nothing appended sends no request.
4. `R6.AC4` IF `cursors.json` cannot be parsed, THEN the system SHALL rename it to `cursors.json.bad` and read the spool from the start.
   - Acceptance check: with `cursors.json` holding text that is not JSON, `--once` exits 0, sends every record, leaves `cursors.json.bad` with the old text, and writes a valid `cursors.json`.
5. `R6.AC5` WHEN an export cycle starts while another run of the same factory is in an export cycle, the system SHALL wait until that cycle ends before it reads the spool.
   - Acceptance check: with a daemon running and a mock collector that delays each answer, a `--once` started at the same time leaves every record received exactly once.

### R7 Modes of the command

**User Story:** As an operator or a script of the factory, I want to export once, keep exporting in the background, stop it and see its state, so that telemetry fits how a round is run and closed.

#### Acceptance Criteria

1. `R7.AC1` WHEN `bin/telemetry.py --once` finishes an export cycle in which every request succeeded or nothing was pending, the system SHALL exit with status 0.
   - Acceptance check: `--once` against a mock collector that answers 200 exits 0.
2. `R7.AC2` IF a request of a `--once` export cycle failed, THEN the system SHALL exit with status 1.
   - Acceptance check: `--once` against a collector that answers 503, and against a closed port, exits 1.
3. `R7.AC3` IF a request of a `--once` export cycle failed, THEN the system SHALL print on standard error one line that names the signal and the HTTP status or the error.
   - Acceptance check: the error output of `--once` against a collector that answers 503 has one line naming `traces` and `503`, and no Python traceback.
4. `R7.AC4` WHEN `bin/telemetry.py --daemon` runs, the system SHALL start a background process that runs an export cycle every interval, 5 seconds or the seconds that `--interval` gives, and return while that process keeps running.
   - Acceptance check: `--daemon --interval 1` returns; a record appended after it returned reaches the mock collector with no other command.
5. `R7.AC5` WHEN `bin/telemetry.py --daemon` runs while a daemon of the same factory is running, the system SHALL start no second daemon.
   - Acceptance check: after two `--daemon` runs, one process of that factory's `bin/telemetry.py` daemon is running, and the second run's output names the pid of the first.
6. `R7.AC6` IF the pid recorded for the daemon belongs to no running daemon, THEN `--daemon` SHALL start a new daemon.
   - Acceptance check: with a recorded pid of a process that has ended, `--daemon` starts a daemon, and `--status` shows its new pid.
7. `R7.AC7` WHILE a daemon runs, IF an export cycle fails, THEN the daemon SHALL keep running and try again at its next interval.
   - Acceptance check: a daemon started while the collector port is closed delivers the records once a mock collector listens on that port.
8. `R7.AC8` WHEN `bin/telemetry.py --stop` runs while a daemon of the same factory runs, the system SHALL end the daemon before `--stop` returns.
   - Acceptance check: after `--stop` returns, the daemon's pid is no longer a running process, and `--status` says no daemon runs.
9. `R7.AC9` WHEN `bin/telemetry.py --stop` runs while no daemon of the same factory runs, the system SHALL exit with status 0.
   - Acceptance check: `--stop` in a factory without a daemon exits 0 and says that none runs.
10. `R7.AC10` WHILE telemetry is enabled, WHEN `bin/telemetry.py --status` runs, the system SHALL print the endpoint without user information or query, the capture mode in effect, whether a daemon runs and its pid, the bytes of the spool not yet exported, and the time and result of the last export cycle.
    - Acceptance check: after one failed and one successful `--once`, the output names the endpoint's scheme, host and port, `metadata`, no daemon, 0 bytes pending, and a success with its time; with an endpoint `http://user:pw@127.0.0.1:<port>/?k=v`, neither `pw` nor `k=v` appears.
11. `R7.AC11` IF `state/telemetry/` cannot be created or written, THEN `--once` SHALL exit with status 1 and print one line on standard error that names the folder.
    - Acceptance check: with `state/telemetry` made a regular file, `--once` exits 1, its error output has a line naming `state/telemetry`, and no Python traceback.
12. `R7.AC12` IF `bin/telemetry.py` runs with no mode, more than one mode, or an option it does not know, THEN the system SHALL exit with status 2 and print its usage on standard error.
    - Acceptance check: runs with no argument, with `--once --daemon` and with `--bogus` each exit 2, with the usage on standard error and nothing sent to the mock collector.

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

- `NFR1` Zero dependencies: `scripts/telemetry.py` runs on the standard library of Python 3.9 or later and nothing else, and leaves no `__pycache__` or `.pyc` in `scripts/` or `bin/`. Bridged by every criterion: the proofs run it with stock macOS `PATH=/usr/bin:/bin:/usr/sbin:/sbin` as well as the default one.
- `NFR2` No cost when off: a disabled factory sends nothing and writes nothing for telemetry. Bridged by `R1.AC1` to `R1.AC5`.
- `NFR3` At-least-once delivery: a record that the collector did not accept is sent again; a record is sent twice only after a failed export cycle, and then with the same identifiers. Bridged by `R3.AC7`, `R6.AC1` to `R6.AC5` and `R7.AC7`.
- `NFR4` Privacy: no secret, no value of a request header, no path of the factory folder in any of its forms, no home folder, no folder name of a user and no user name of 3 characters or more leaves the machine in a request body or is printed. Bridged by `R3.AC3`, `R4.AC1`, `R4.AC3`, `R4.AC6`, `R4.AC7`, `R4.AC8`, `R4.AC9`, `R4.AC11`, `R4.AC12`, `R4.AC13`, `R4.AC14` and `R7.AC10`.
- `NFR5` Durability: `cursors.json` is replaced as a whole, never written in place, so a run that is killed leaves either the old cursors or the new ones. Bridged by `R6.AC1` and `R6.AC4`.
- `NFR6` Bounded waiting: no run waits on the network longer than the timeout of `R2.AC8` per request. Bridged by `R2.AC8` and `R7.AC8`.
- `NFR7` Bounded payload: no text of a span or a log is longer than 65536 bytes, the arguments and the result of a tool call no longer than 4096 and the thinking no longer than 2048, and a cut text says what it was. Bridged by `R4.AC4`, `R4.AC5`, `R4.AC15` to `R4.AC18`.
- `NFR8` A resource that tells rounds and builds apart: what made the data, in which version, on which system and from which commit. Bridged by `R2.AC11` to `R2.AC17`.

## Constraints And Dependencies

- `C1` One script, `scripts/telemetry.py`, executable, a regular file of `scripts/`. `scripts/factory-init.sh` copies it into a factory as `bin/telemetry.py`. Since revision `telemetry-modules` (round `wf-r3`), its code is in the modules `scripts/telemetry_*.py` next to it, which it imports, nobody runs, and `scripts/factory-init.sh` copies into `bin/` with it; a function, class or constant that this feature names in `scripts/telemetry.py`, such as `VERSION` (in `scripts/telemetry_core.py`), is in the module that holds it. Its folder of state is `state/telemetry/` of the factory folder, the parent of `bin/`.
- `C2` Only the variables named in the Introduction configure it. No other environment variable is added: the interval of the daemon is a command-line option.
- `C3` The checks live in `tests/telemetry.test.sh`. Its mock collector is a Python standard-library HTTP server in the test, bound to `127.0.0.1` on a port the system picks. No check reaches any other address.
- `C4` This feature defines the format of a spool record, in its design: the kinds, the fields, the item, the content, the times. The features that write records or add sources (script hooks, agent session tracing, factory metrics) use that format and the cursor file. They extend `scripts/telemetry.py` and `tests/telemetry.test.sh`, and are merged after this feature.
- `C5` `tests/lint.sh`, `tests/run.sh`, and `PATH=/usr/bin:/bin:/usr/sbin:/sbin tests/run.sh` pass with the script added.
- `C6` No observability vendor, host name, LAN address, user path or private name appears in any tracked file.
- `C7` Revision of round `wf-otel-r2`: the scripts changed are `scripts/telemetry.py`; the documents changed are the telemetry section of `references/running.md` and, in `CONTRIBUTING.md`, the sentence that says where a version is, which gains the constant that `scripts/telemetry.py` carries (`R2.AC12`); the checks are in `tests/telemetry.test.sh`. It changes no other specification: the texts that `agent-session-tracing` cuts at 65536 bytes (its `R6.AC5`) are cut at 4096 or 2048 bytes by this one, which its criterion allows.

## Out Of Scope

- Writing records to the spool from the scripts of the factory, tailing agent sessions, sampling `bin/status.py` for metrics, spans of item phases, and starting the daemon from `bin/agents.py up`: later features.
- Documentation of the feature in `SKILL.md`, `README.md`, `references/`, the templates of a factory and `CHANGELOG.md`: a later feature, except the telemetry section of `references/running.md`, which R8 of the revision changes. `CHANGELOG.md` is written at the integration of the round.
- OTLP over gRPC and OTLP/HTTP with protobuf bodies; the variables of one signal (`OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` and the like); client certificates (`OTEL_EXPORTER_OTLP_CERTIFICATE` and the like); `OTEL_EXPORTER_OTLP_PROTOCOL`, which is not read.
- Dropping a batch that the collector refuses for good, such as a 400: its cursor stays, and the export cycle fails again until the operator acts.
- Rotating, compacting or deleting the spool.
- Metric kinds other than a gauge.
- Waiting longer between attempts after failures: the daemon tries again at its interval.
- A setting that chooses the caps or the capture of content (`FACTORY_OTEL_CAPTURE_CONTENT` in the audit), and the full text of a cut attribute sent as a log of its own: a new variable of the public contract is a decision of the operator.
- A required mean size of the attributes of a round (the audit's 70 % less): the caps are fixed here, and their effect is read on the data of a round, not proven by a check.
- `host.name`, `process.*` and any other resource attribute that names the machine, a user or a path.
- Removing `agent.name` or `gen_ai.agent.name` from the spans of sessions (`agent-session-tracing` `R2.AC8`), and changing how tokens are counted: see the notes in the Introduction.
- `factory.cmd.kind` and the other attributes of tool calls of the audit TEL-08: `agent-session-tracing`, item D of the round.
- Replacing a host name, a user name written in another form than a whole word or a path, or the home of a user that is neither under `/home/` nor under `/Users/`.
- Caps on what the scripts write to the spool, and on `--status`, the output of the script and the files of `state/telemetry/`.
