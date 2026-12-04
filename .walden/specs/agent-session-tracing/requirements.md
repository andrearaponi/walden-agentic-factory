---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-04T10:50:59Z
last_modified: 2026-12-04T10:50:59Z
approved_fingerprint: sha256:844bdbe069db110909f56ba47f9e7e27b54e293b11dd7cc0bc5058a1537890da
---

# Requirements Document

<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-04 -->

## Introduction

The agents of a factory run in agent CLIs, and each CLI keeps a file per session with every prompt, every response of the model and every tool call. `bin/session-costs.py` already reads those files to sum what each agent used. Nothing sends them to an observability backend, so a backend cannot show what an agent did for an item, how long a tool call took, or which model spent the tokens.

This feature makes `bin/telemetry.py` of `otel-core-and-exporter` read the session files of the factory's agents, a little more at each export cycle, and export one span per response of a model and one span per tool call, with the attributes of the OpenTelemetry semantic conventions for generative AI (`gen_ai.*`). It reads the sessions of two CLIs, pi and Claude Code, in the folders where `bin/session-costs.py` finds them. It decides the item each response worked on, so that its span is in the trace of that item, and links every such span to the trace of the round.

In this document:

- *telemetry is enabled* and *telemetry is disabled*, *a setting*, *an export cycle*, *a record*, *the content* of a record, *the mock collector*, *the trace of an item* and *the trace of the round* have the meanings that the requirements and the design of `otel-core-and-exporter` give them. In short: telemetry is enabled when `OTEL_EXPORTER_OTLP_ENDPOINT` is set and not empty and `OTEL_SDK_DISABLED` is not `true`; the content is exported only when `FACTORY_OTEL_CAPTURE` is `full`, after secrets are redacted and each text is cut at 65536 bytes;
- *a session file* is a `*.jsonl` file directly in one of *the session folders* of the factory folder:
  - for pi, `~/.pi/agent/sessions/--<the folder, with "-" for each "/">--/`;
  - for Claude Code, `<config>/projects/<the folder, with "-" for every character that is not a letter, a digit or "-">/`, where `<config>` is `$CLAUDE_CONFIG_DIR` when it is set and `~/.claude` otherwise, and a name longer than 200 characters is found as `bin/session-costs.py` finds it;
  - where *the folder* is the path of the factory folder, and also its real path when that differs;
- *a response* is one answer of a model in a session file: one `message` line whose `message.role` is `assistant` in pi; in Claude Code, the `assistant` lines that carry the same `message.id`, whose `message.model` does not start with `<`;
- *a tool call* is one `toolCall` part of a pi response, or one `tool_use` part of a Claude Code response; *its result* is the pi `toolResult` message, or the Claude Code `tool_result` part, that carries its identifier;
- *a prompt* is a pi `message` line whose `message.role` is `user`, or a Claude Code `user` line whose content is text and not a `tool_result`;
- *a compaction* is a pi `compaction` line, or a Claude Code `system` line whose `subtype` is `compact_boundary`;
- *the items* are the rows of `board/STATUS.md`, "## Items"; *the worktree name* of an item is the first word of its Feature cell, as `bin/approve.sh` reads it; *the holders* of an item are the agent names in its Holder cell; *the phase* of an item is the first word of its Phase cell;
- *the agent* of a session is the name the session was given (pi `session_info.name`, Claude Code `agentName`), as `bin/session-costs.py` reads it; *its role* is the role of its row in `team.tsv`, and *its pane* the pane of its row in `state/panes.tsv`;
- *the exported span* of a response or a tool call is what the mock collector receives for it after `bin/telemetry.py --once`.

<!-- assumed: span names are those of PLAN.md, Queue row C: `agent.turn` for a response and `agent.tool_call` for a tool call; a compaction gets a span of its own, `agent.compaction`, because pi records the tokens that a compaction spent and they belong with the tokens of the session. -->
<!-- assumed: the attribute names `agent.name`, `agent.role`, `agent.kind` and `agent.pane` are the ones that `script-event-hooks` gives to `agent.lifecycle`, so that a backend joins both features on them; the `gen_ai.*` names are those of the OpenTelemetry semantic conventions for generative AI; names that this feature adds take the prefix `factory.`. -->
<!-- assumed: `gen_ai.usage.input_tokens` counts every input token of a response, cached or not, as the semantic conventions ask; both CLIs record the uncached input apart from the cache read and the cache written, so the system adds the three. -->
<!-- assumed: a response is in the trace of one item at most. The item named by the last prompt that names one comes first, then the worktrees that the response's own tool calls name, then the one item that the agent holds; a response without any is in the trace of the round (source: PLAN.md, Queue row C, "3-level item/phase attribution"). -->

## Requirements

### R1 Which sessions are read

**User Story:** As an operator, I want the sessions of this factory's agents, and only those, to reach the backend, so that I see the whole round and nothing from my other work.

#### Acceptance Criteria

1. `R1.AC1` WHILE telemetry is enabled, WHEN an export cycle runs, the system SHALL export the responses of every session file in the pi session folder of the factory folder.
   - Acceptance check: with `HOME` set to a scratch folder that holds a pi session file of the scratch factory with two responses, `--once` sends two `agent.turn` spans.
2. `R1.AC2` WHILE telemetry is enabled, WHEN an export cycle runs, the system SHALL export the responses of every session file in the Claude Code session folder of the factory folder, under `$CLAUDE_CONFIG_DIR` when it is set and under `~/.claude` otherwise.
   - Acceptance check: a Claude Code session file with two responses under `~/.claude/projects/`, and in a second run one under a scratch `$CLAUDE_CONFIG_DIR/projects/`, each make `--once` send two `agent.turn` spans.
3. `R1.AC3` WHEN the factory folder is reached through a symbolic link, the system SHALL export the session files of the folders named after its path and after its real path.
   - Acceptance check: with the scratch factory reached through a link, one pi session file in the folder named after the link and one in the folder named after the real path are both exported.
4. `R1.AC4` The system SHALL export no session file outside the session folders of the factory folder.
   - Acceptance check: a pi and a Claude Code session file in the folders of another path, and a Claude Code file in a `subagents/` folder below the session folder, are not exported, while a session file of the factory beside them is.
5. `R1.AC5` IF no session folder of the factory folder exists, THEN the system SHALL end the export cycle with what the spool holds and count it as successful.
   - Acceptance check: with `HOME` pointing at an empty scratch folder and no `$CLAUDE_CONFIG_DIR`, `--once` exits 0 and sends the records of the spool.
6. `R1.AC6` IF a session file or a session folder cannot be read, THEN the system SHALL export the other session files and the spool, and count the export cycle as successful.
   - Acceptance check: with one session file made unreadable beside a readable one, `--once` exits 0 and sends the turns of the readable one.
7. `R1.AC7` WHILE telemetry is disabled, WHEN `bin/telemetry.py --once` runs, the system SHALL send no span of any session file.
   - Acceptance check: with session files in place and the endpoint unset, the mock collector receives no request.
8. `R1.AC8` The system SHALL leave every session file unchanged.
   - Acceptance check: the bytes and the modification time of every session file are the same before and after `--once` and after `--daemon` ran a cycle.

### R2 One span per response

**User Story:** As an operator, I want each answer of a model as a span with its model and its tokens, so that I can see what each agent spent and when.

#### Acceptance Criteria

1. `R2.AC1` WHEN an export cycle reads a complete response, the system SHALL export one span named `agent.turn` for it.
   - Acceptance check: a pi session with three responses gives three `agent.turn` spans; a Claude Code session with one response written over three lines, one per part, gives one.
2. `R2.AC2` The system SHALL give each `agent.turn` span the attributes `gen_ai.operation.name` = `chat`, `gen_ai.provider.name`, `gen_ai.request.model` and `gen_ai.conversation.id`.
   - Acceptance check: the span of a pi response of model `m-one` from provider `p-one` in session `s-one` has `chat`, `p-one`, `m-one` and `s-one`; the span of a Claude Code response has `gen_ai.provider.name` = `anthropic` and its `message.model`.
3. `R2.AC3` WHERE the session records the model that answered a response, the system SHALL give its `agent.turn` span the attribute `gen_ai.response.model` with that model.
   - Acceptance check: a pi response with `responseModel` `m-two` carries `gen_ai.response.model` = `m-two`; a pi response without `responseModel` carries no such attribute.
4. `R2.AC4` The system SHALL give each `agent.turn` span the integer attributes `gen_ai.usage.output_tokens`, `gen_ai.usage.cache_read.input_tokens`, `gen_ai.usage.cache_creation.input_tokens`, and `gen_ai.usage.input_tokens` equal to the uncached input plus the cache read plus the cache written.
   - Acceptance check: a pi response with `input` 4, `output` 196, `cacheRead` 1305 and `cacheWrite` 5824 gives 196, 1305, 5824 and 7133; a Claude Code response with the same numbers under its own names gives the same four values.
5. `R2.AC5` WHEN a Claude Code response is written over several lines, the system SHALL count its tokens once.
   - Acceptance check: the response of three lines of `R2.AC1`, each with `output_tokens` 50, gives `gen_ai.usage.output_tokens` = 50.
6. `R2.AC6` WHERE the session records the cost that the CLI estimated for a response, the system SHALL give its `agent.turn` span the attribute `factory.cost.estimated_usd` with that number.
   - Acceptance check: a pi response with `usage.cost.total` 0.033317 gives 0.033317; a Claude Code response, whose CLI records no cost per response, has no such attribute.
7. `R2.AC7` The system SHALL give each `agent.turn` span the attribute `agent.kind` with the CLI of its session, `pi` or `claude`.
   - Acceptance check: the spans of a pi session carry `pi`, and those of a Claude Code session carry `claude`.
8. `R2.AC8` WHEN the session names the agent, the system SHALL give each `agent.turn` span of that session the attributes `agent.name` and `gen_ai.agent.name` with its name.
   - Acceptance check: a pi session named `wf-spec` and a Claude Code session whose `agentName` is `wf-impl` give spans with those names in both attributes; the spans of a pi session with no name carry neither attribute.
9. `R2.AC9` WHEN the agent of a session has a row in `team.tsv`, the system SHALL give its `agent.turn` spans the attribute `agent.role` with the role of that row.
   - Acceptance check: with `team.tsv` giving `wf-spec` the role `spec`, its spans carry `agent.role` = `spec`; the spans of an agent without a row carry no `agent.role`.
10. `R2.AC10` WHEN the agent of a session has a row in `state/panes.tsv`, the system SHALL give its `agent.turn` spans the attribute `agent.pane` with the pane of that row.
    - Acceptance check: with `state/panes.tsv` giving `wf-spec` the pane `p-7`, its spans carry `agent.pane` = `p-7`; the spans of an agent without a row carry no `agent.pane`.
11. `R2.AC11` The system SHALL give a pi `agent.turn` span the start time of the response and an end time later by the `durationMs` of the response.
    - Acceptance check: a pi response whose `message.timestamp` is `T` milliseconds and whose `durationMs` is 6758 arrives with `startTimeUnixNano` `T`·10⁶ and `endTimeUnixNano` (`T` + 6758)·10⁶.
12. `R2.AC12` The system SHALL give a Claude Code `agent.turn` span the time of the session line before its first line as start time, or, for a response that starts its file, the time of its first line, and the time of its last line as end time.
    - Acceptance check: a Claude Code response whose prompt line is at `T0` and whose last part is at `T1` arrives with start `T0` and end `T1`; a response on the first line of its file at `T2` starts at `T2`.
13. `R2.AC13` WHILE no prompt, no tool result and no line of another response follows a Claude Code response in its session file, the system SHALL hold that response back until its file has not changed for 60 seconds.
    - Acceptance check: a session ending with the first part of a response sends no span; after a second part of it and a `system` line are appended, still none; after a prompt line is appended, one span with both parts; in a second session that ends the same way, after the file's modification time is set 61 seconds back, one span.
14. `R2.AC14` WHEN an export cycle reads a compaction, the system SHALL export one span named `agent.compaction`, with the token attributes of `R2.AC4` when the session records the tokens the compaction spent.
    - Acceptance check: a pi compaction with `usage` gives an `agent.compaction` span with its tokens; a Claude Code `compact_boundary` gives one without token attributes.
15. `R2.AC15` WHERE the session records the identifier that the provider gave a response, the system SHALL give its `agent.turn` span the attribute `gen_ai.response.id` with that identifier.
    - Acceptance check: a pi response with `responseId` `r-one` and a Claude Code response with `message.id` `msg-one` carry those values; a pi response without `responseId` carries no such attribute.

### R3 One span per tool call

**User Story:** As an operator, I want each tool call of an agent as a span under the response that asked for it, so that I can see where the time of a round went.

#### Acceptance Criteria

1. `R3.AC1` WHEN an export cycle reads the result of a tool call, the system SHALL export one span named `agent.tool_call` for the tool call.
   - Acceptance check: a pi response with two tool calls followed by their two results gives two `agent.tool_call` spans; so does the same in Claude Code.
2. `R3.AC2` The system SHALL make each `agent.tool_call` span a child of the `agent.turn` span of the response that holds the tool call, in the same trace.
   - Acceptance check: the `parentSpanId` of each tool call span equals the `spanId` of its response's span, and their `traceId` values are equal.
3. `R3.AC3` The system SHALL give each `agent.tool_call` span the attributes `gen_ai.operation.name` = `execute_tool`, `gen_ai.tool.name` and `gen_ai.tool.call.id`, and the agent attributes of `R2.AC7` to `R2.AC10`.
   - Acceptance check: a call of the tool `bash` with the identifier `toolu_x` gives `execute_tool`, `bash` and `toolu_x`, and the name, kind, role and pane of its session's agent.
4. `R3.AC4` The system SHALL give a pi `agent.tool_call` span the end time of its result's `timestamp` and a start time earlier by the result's `durationMs`.
   - Acceptance check: a pi result at `T` milliseconds with `durationMs` 615 gives start (`T` − 615)·10⁶ and end `T`·10⁶.
5. `R3.AC5` The system SHALL give a Claude Code `agent.tool_call` span the time of the line of its tool call as start time and the time of the line of its result as end time.
   - Acceptance check: a `tool_use` line at `T0` and its `tool_result` line at `T1` give start `T0` and end `T1`.
6. `R3.AC6` WHEN the result of a tool call says it is an error, the system SHALL export the `agent.tool_call` span with status error.
   - Acceptance check: a pi result with `isError` true and a Claude Code `tool_result` with `is_error` true give `status.code` 2; results without an error give spans with no `status.code` 2.
7. `R3.AC7` WHILE the result of a tool call is not in its session file, the system SHALL export no span for that tool call.
   - Acceptance check: a response with one tool call and no result gives its `agent.turn` span and no `agent.tool_call` span; after the result is appended, the next `--once` sends the tool call span, once.

### R4 The item of a response

**User Story:** As an operator, I want each response in the trace of the item it worked on, so that one trace shows everything an item cost.

#### Acceptance Criteria

1. `R4.AC1` WHEN a prompt starts with `Item <id>:` and `<id>` is one of the items, the system SHALL put the responses that follow that prompt in the session in the trace of item `<id>`.
   - Acceptance check: with items `A` and `C`, a prompt `Item C: read the board` followed by two responses gives two `agent.turn` spans with the `traceId` of item `C`.
2. `R4.AC2` WHEN a prompt does not start with `Item <id>:` and names `board/<id>-` of exactly one item, the system SHALL put the responses that follow it in the trace of that item.
   - Acceptance check: a prompt `go on with board/A-core.md` gives the responses after it the `traceId` of item `A`; a prompt naming `board/A-x.md` and `board/C-y.md` does not.
3. `R4.AC3` WHEN a prompt names no item, the system SHALL keep for the responses that follow it the item of the last prompt of the session that named one.
   - Acceptance check: `Item C: start`, a response, `continue`, a response: both spans have the `traceId` of item `C`; a later `Item A: start` moves the next response to item `A`.
4. `R4.AC4` WHEN no prompt before a response names an item, and its tool calls name a path under `wt/<repo>/<name>` for the worktree name of exactly one item, the system SHALL put that response in the trace of that item.
   - Acceptance check: with item `A` of worktree name `core`, a response with no naming prompt whose tool call reads `wt/repo/core/x.py` gets the `traceId` of item `A`; one whose tool calls name the worktrees of two items does not.
5. `R4.AC5` WHEN neither a prompt nor the tool calls of a response give it an item, and the agent of its session is a holder of exactly one item, the system SHALL put that response in the trace of that item.
   - Acceptance check: with `wf-impl` the holder of item `B` only, a response of `wf-impl` without a naming prompt or path gets the `traceId` of item `B`; with `wf-impl` holder of `B` and `D`, it gets the `traceId` of the round.
6. `R4.AC6` WHEN none of `R4.AC1` to `R4.AC5` gives a response an item, the system SHALL put it in the trace of the round.
   - Acceptance check: a response of an unnamed session with no prompt naming an item and no path of a worktree has the `traceId` of the round.
7. `R4.AC7` WHEN a response is put in the trace of an item, the system SHALL give its span the attributes `factory.item.id`, the item, `factory.item.phase`, its phase when the span is exported, and `factory.item.source`, one of `prompt`, `path` or `holder` after the rule that chose it.
   - Acceptance check: the spans of `R4.AC1`, `R4.AC4` and `R4.AC5` carry `prompt`, `path` and `holder` with their item and that item's phase in `board/STATUS.md`; the span of `R4.AC6` carries none of the three.
8. `R4.AC8` IF `board/STATUS.md` does not exist or has no "## Items" table, THEN the system SHALL put every response in the trace of the round and still export it.
   - Acceptance check: with `board/STATUS.md` removed, a prompt `Item C: go` and its response give a span with the `traceId` of the round, and `--once` exits 0.
9. `R4.AC9` WHEN an export cycle reads a compaction, the system SHALL put its `agent.compaction` span in the trace that `R4.AC1`, `R4.AC2`, `R4.AC3` and `R4.AC5` give at its place in the session, or in the trace of the round.
   - Acceptance check: a compaction after `Item C: start` has the `traceId` of item `C`; a compaction in a session without a naming prompt, whose agent holds no item, has the `traceId` of the round.

### R5 Link to the round

**User Story:** As an operator reading one item's trace, I want to reach the trace of the round in one step, so that I can move between an item and the whole round.

#### Acceptance Criteria

1. `R5.AC1` WHEN an `agent.turn` span is in the trace of an item, the system SHALL give it one span link whose trace identifier is that of the round.
   - Acceptance check: the span of `R4.AC1` has one entry in `links`, whose `traceId` is the `traceId` that `otel-core-and-exporter` defines for the round of the scratch factory, with a `spanId` of 16 hexadecimal characters not all zero.
2. `R5.AC2` The system SHALL give every link to the round the same span identifier, in every run and from every session.
   - Acceptance check: the links of turns of two sessions, exported by two separate runs, carry the same `spanId`.
3. `R5.AC3` WHEN an `agent.turn` span is in the trace of the round, the system SHALL give it no span link.
   - Acceptance check: the span of `R4.AC6` has no `links`, or an empty list.

### R6 Content only in full capture

**User Story:** As an operator who sends telemetry to a shared backend, I want what agents wrote and read to stay on my machine unless I ask for it, so that a prompt or a file never leaks by default.

#### Acceptance Criteria

1. `R6.AC1` WHILE `FACTORY_OTEL_CAPTURE` is not `full`, the system SHALL export no text of a prompt, of the thinking or the text of a response, of the arguments of a tool call or of its result.
   - Acceptance check: a session whose prompt, thinking, response text, tool arguments and tool result each hold a distinct marker text is exported with capture unset and with `metadata`; no received body holds any marker.
2. `R6.AC2` WHILE `FACTORY_OTEL_CAPTURE` is `full`, the system SHALL export the text of the prompt that comes just before a response in its session, and the thinking and text of the response, as attributes of its `agent.turn` span.
   - Acceptance check: in `full` capture, the span of the first response after the prompt holds the markers of the prompt, of its thinking and of its text, each in an attribute of its own; the span of a later response that follows a tool result holds no prompt marker.
3. `R6.AC3` WHILE `FACTORY_OTEL_CAPTURE` is `full`, the system SHALL export the arguments and the result of a tool call as attributes of its `agent.tool_call` span.
   - Acceptance check: in `full` capture, the tool call span holds the markers of its arguments and of its result, each in an attribute of its own.
4. `R6.AC4` WHILE `FACTORY_OTEL_CAPTURE` is `full`, the system SHALL export each text of `R6.AC2` and `R6.AC3` with every secret that `otel-core-and-exporter` redacts replaced by `[REDACTED]`.
   - Acceptance check: a tool argument holding a `Bearer` token and a tool result holding a `ghp_` token arrive with `[REDACTED]` in their place, and no received body holds either token.
5. `R6.AC5` IF a text of `R6.AC2` or `R6.AC3` is longer than 65536 bytes, THEN the system SHALL export it cut to at most 65536 bytes, with `truncated` = `true` on its span.
   - Acceptance check: in `full` capture, a tool result of 70000 bytes arrives with at most 65536 bytes, and its `agent.tool_call` span has `truncated` = `true`; the span of its response has no `truncated` attribute.
6. `R6.AC6` The system SHALL export no path that a tool call names outside the texts of `R6.AC2` and `R6.AC3`.
   - Acceptance check: in `metadata` capture, a tool call that reads `wt/repo/core/marker-file.py` gives spans in whose bodies `marker-file` does not appear, while the span of its response is in the trace of the item of worktree `core`.

### R7 Each response and tool call is sent once

**User Story:** As an operator, I want the backend to count each response and each tool call once, also when the exporter stops and starts again, so that the tokens and the times it sums are true.

#### Acceptance Criteria

1. `R7.AC1` WHEN an export cycle starts after an earlier cycle exported the spans of a session file, the system SHALL send only the spans of what was appended to that file since.
   - Acceptance check: after `--once` exported two responses and one more was appended, a second `--once` sends one `agent.turn` span.
2. `R7.AC2` WHEN the daemon is stopped and started again, the system SHALL send no span that a cycle before the stop exported.
   - Acceptance check: a daemon exports two responses, `--stop`, one response is appended, `--daemon` again: over all requests, each response's span arrives once, three in all.
3. `R7.AC3` WHEN the result of a tool call is read in a later export cycle than its response, the system SHALL send in that cycle the tool call span and not the response span again.
   - Acceptance check: in the check of `R3.AC7`, the second `--once` sends one `agent.tool_call` span and no `agent.turn` span.
4. `R7.AC4` IF an export cycle fails, THEN the system SHALL send in a later cycle the spans it did not deliver, with the same span identifiers.
   - Acceptance check: `--once` against a collector that answers 503, then `--once` against one that answers 200: the second sends every `agent.turn` and `agent.tool_call` span, with the `spanId` values of the first attempt.
5. `R7.AC5` The system SHALL derive the span identifier of a response from its session and its own identifier in the session, so that the same response gives the same span identifier in every run.
   - Acceptance check: a session file exported once, then exported again after `state/telemetry/cursors.json` is removed, gives the same `spanId` for each response both times, equal to the value the test computes from the formula of the design.
6. `R7.AC6` IF a line of a session file is not complete or not valid JSON, THEN the system SHALL skip an invalid line, wait for an incomplete last line, and export the responses around them.
   - Acceptance check: a session with a response, a line that is not JSON, and a response whose line has no newline yet sends one span; after the newline is appended, the next `--once` sends the second, once.
7. `R7.AC7` IF a session file is shorter than what was read of it, THEN the system SHALL read it again from its start.
   - Acceptance check: after a session file was exported, then replaced by a shorter one with a new response, `--once` sends the new response.

## Non-Functional Requirements

- `NFR1` Zero dependencies and portability: Python 3.9 standard library only, no `__pycache__` or `.pyc` in `scripts/` or `bin/`, no GNU-only option in a test. Bridged by every criterion: the checks run under the default `PATH` and under `PATH=/usr/bin:/bin:/usr/sbin:/sbin`.
- `NFR2` No cost when off: while telemetry is disabled nothing of a session is sent and no file of `state/telemetry/` is written for it. Bridged by `R1.AC7` and by `R1.AC1` and `R1.AC2` of `otel-core-and-exporter`.
- `NFR3` Read-only on the agents: the system never writes, moves or locks a session file. Bridged by `R1.AC8`.
- `NFR4` Privacy: what an agent wrote or read is content, exported only in `full` capture and cleaned by the exporter of `otel-core-and-exporter`; metadata spans carry names, identifiers, numbers and times only. Bridged by `R6.AC1` to `R6.AC6`.
- `NFR5` Exactly once when the collector accepts: each response and each tool call is sent once across cycles and restarts, and sent again, with the same identifiers, only after a failed cycle. Bridged by `R7.AC1` to `R7.AC7`.
- `NFR6` Incremental: a cycle reads only the bytes appended to each session file since the last cycle, and the lines it held back for a response or a tool call still incomplete. Bridged by `R7.AC1`, `R7.AC3` and `R2.AC13`.

## Constraints And Dependencies

- `C1` This feature depends on `otel-core-and-exporter`: its settings rule, its export cycle, its cursors in `state/telemetry/cursors.json`, its identifiers of items and of the round, its cleaning of texts, its capture modes, and its mock collector `tests/mock-collector.py`. That feature is merged into this worktree before the design of this one is written.
- `C2` The code lives in `scripts/telemetry.py`, and the checks in `tests/telemetry.test.sh` or a test file of their own. `factory-metrics-and-lifecycle` extends the same script; this feature is merged before it.
- `C3` No environment variable is added. The session folders are found from `HOME` and `CLAUDE_CONFIG_DIR`, as `bin/session-costs.py` finds them.
- `C4` The session files of the checks are written by the tests, under a scratch `HOME` and a scratch `CLAUDE_CONFIG_DIR`. They hold made-up text only: no session of a real agent, and no real token, path or name, is copied into the repository.
- `C5` `tests/lint.sh`, `tests/run.sh`, and `PATH=/usr/bin:/bin:/usr/sbin:/sbin tests/run.sh` pass.
- `C6` No observability vendor, host name, LAN address, user path or private name appears in any tracked file.

## Out Of Scope

- Agent CLIs other than pi and Claude Code.
- The sessions of Claude Code sub-agents (`subagents/` folders) and of pi sub-agents.
- A span for a tool call whose result never reaches its session file, such as one cut short by a killed agent.
- The system prompt of a session, and the definitions of its tools, even in `full` capture.
- A span that covers a whole session or a whole prompt, above its responses.
- The cost of a Claude Code response: Claude Code records a cost per session, not per response.
- Linking a `lock.run` span of `script-event-hooks` to the tool call that ran `bin/with-lock.sh`.
- Changing the item of a span once it is exported, when `board/STATUS.md` changes later.
- Documentation in `SKILL.md`, `README.md`, `references/`, the templates of a factory and `CHANGELOG.md`: the feature `otel-docs-and-integration-tests`.
