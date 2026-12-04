---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-04T12:39:16Z
last_modified: 2026-12-04T12:39:16Z
approved_fingerprint: sha256:10fdd449bb0aa606bcadcf39974786f89146fdeeaf29398f39a9e038ff8523f1
source_requirements_approved_at: 2026-12-04T10:50:59Z
source_requirements_fingerprint: sha256:844bdbe069db110909f56ba47f9e7e27b54e293b11dd7cc0bc5058a1537890da
---

# Feature Design

## Architecture

This feature adds a second kind of source to the export cycle of `otel-core-and-exporter`: the session files of the factory's agents. It changes one script, `scripts/telemetry.py`, and adds one test file, `tests/sessions.test.sh`. No other file of the repository changes. `tests/mock-collector.py` is reused as it is.

```
~/.pi/agent/sessions/--<folder>--/*.jsonl ──┐
<config>/projects/<folder>/*.jsonl ─────────┤  from the cursor of each file, complete lines only
                                            ▼
                          read_session(file, cursor entry, context)
                            ├─ prompts      → sticky item, prompt offset
                            ├─ responses    → agent.turn records (Claude: held until complete)
                            ├─ tool calls   → pending calls ─ result → agent.tool_call records
                            └─ compactions  → agent.compaction records
                                            ▼
           records (spool record v1 dicts, in memory) ─► clean ─► OTLP JSON ─► POST /v1/traces
                                                                                 │ all 2xx?
           state/telemetry/cursors.json ◄── yes: offset, generation and session state of the file
```

The records of a session never go through the spool: they are built in memory, in the shape of spool record version 1, and handed to the mapping, cleaning and transport functions of `otel-core-and-exporter`. So what an agent wrote never touches the disk of `state/telemetry/`, and the cursor of a session file moves only when the collector accepted its spans.

### Where the cycle reads sessions

`export_pass(cfg)` of `otel-core-and-exporter` takes `export.lock` and runs `_export_locked(cfg)`, which handles its sources in order: first `events.jsonl`, then each session file, in the order of `sorted()` on their paths. Everything runs under `export.lock`, and the first failed request stops the cycle as it does for the spool (`R7.AC4`); `write_last` records the result of the whole cycle. While telemetry is disabled, `--once` and `--daemon` exit before the cycle, so no session file is opened and nothing is written (`R1.AC7`, `NFR2`).

### Session folders (`R1`)

`session_files(ROOT, environ)` returns the session files of the factory:

- *The folders of the factory:* `ROOT` and `REAL` of `otel-core-and-exporter`, once each when they are equal (`R1.AC3`).
- *pi:* `<home>/.pi/agent/sessions/--<folder.strip("/").replace("/", "-")>--/`, where `<home>` is `os.path.expanduser("~")`, so `HOME` decides it.
- *Claude Code:* `<config>/projects/<re.sub(r"[^A-Za-z0-9-]", "-", folder)>/`, where `<config>` is `os.path.expanduser(environ["CLAUDE_CONFIG_DIR"])` when that variable is set and not empty, and `<home>/.claude` otherwise (`R1.AC2`). A name longer than 200 characters is looked up as every entry of `os.listdir(<projects>)` that starts with `name[:200]`, the rule of `scripts/session-costs.py#claude_folders` without `glob`, so a `[` or `]` in the factory path is never read as a pattern.
- *The files:* the entries of `os.listdir(<session folder>)` whose name ends with `.jsonl`, joined to the folder, so only entries directly in the folder: a `subagents/` folder below it and folders named after other paths are never read (`R1.AC4`). Each file is taken once, by its real path. The kind of a file, `pi` or `claude`, is the kind of the folder it was found in. An entry that is a folder (such as one named `bad.jsonl`) fails at `open` with `IsADirectoryError` and is skipped by the rule below.
- A folder that does not exist gives no file (`R1.AC5`). An `OSError` while listing a folder (`os.listdir` of a `chmod 000` folder raises `PermissionError`), or while opening or reading a file (`PermissionError`, `IsADirectoryError`, a file removed between the listing and the read), skips that folder or file for this cycle: its cursor entry stays as it was and the cycle goes on (`R1.AC6`). Such a skip is not a failure of the cycle.
- Files are opened with `open(path, "rb")` and only read: never written, moved, locked or touched (`R1.AC8`, `NFR3`).

No new environment variable (`C3`): `HOME` and `CLAUDE_CONFIG_DIR` only, read like `scripts/session-costs.py` reads them.

### The cursor of a session file (`R7`, `NFR5`, `NFR6`)

`cursors.json` of `otel-core-and-exporter` holds one entry per source. A session file is a source whose key is its real path, an absolute path because it is not under `STATE`. Its entry adds a `session` object to the `offset` and `generation` of the spool's entry:

```json
{"offset": 12345, "generation": 0,
 "session": {"kind": "pi", "conversation": "s-one", "agent": "wf-spec",
             "model": "m-one", "provider": "p-one",
             "item": "C", "prompt": 11800, "time": "1767225601.25",
             "calls": [{"id": "toolu_x", "parent": "<16 hex>", "item": "C", "source": "prompt",
                        "name": "bash", "start": "1767225602.5", "line": 12001}],
             "last": {"id": "msg-one", "span": "<16 hex>", "item": "C", "source": "prompt"}}}
```

| Field | Meaning |
| --- | --- |
| `offset` | where the next cycle starts to read: the end of the last line whose records are delivered, or, while a Claude Code response is held, the start of its first line |
| `generation` | as for the spool: one more each time the file is found shorter than `offset` (`R7.AC7`) |
| `kind` | `pi` or `claude` |
| `conversation` | pi: the `id` of the `session` line; Claude Code: the `sessionId` of the last line that has one |
| `agent` | the name of the last pi `session_info` line, or the last Claude Code `agentName`, read before `offset` |
| `model`, `provider` | pi: the `modelId` and `provider` of the last `model_change` line, used when a response has no `model` or `provider` |
| `item` | the item named by the last prompt that named one (`R4.AC1` to `R4.AC3`), or `null` |
| `prompt` | the offset of the last prompt line when no response and no tool result came after it, else `null` (`R6.AC2`) |
| `time` | the time of the last line before `offset` that has a valid `timestamp`, as decimal seconds in text (`R2.AC12`) |
| `calls` | the tool calls whose response is delivered and whose result was not read yet (`R3.AC7`, `R7.AC3`); at most 256, the oldest dropped first |
| `last` | Claude Code only: the identifier, span identifier and item of the last delivered response, for a part of it that comes later (see "Claude Code responses") |

The state in `session` is the state of the reader at `offset`: reading from `offset` with it gives the same records as reading the file from its start. So a cycle reads only the bytes after `offset` (`R7.AC1`, `NFR6`), plus, while a Claude Code response is held, the lines of that response and those after it, again. The two exceptions are a few single lines read again with `seek` in `full` capture: the prompt at `prompt` and the line of a pending call at its `line`, for their texts.

The entry is saved with the `write_whole` of `otel-core-and-exporter` (through `save_cursors`), only after every request of the batch got a 2xx (`R7.AC4`). A file whose size is smaller than `offset` starts again at 0 with `generation` + 1 and an empty `session` (`R7.AC7`); as for the spool, that reset reaches the disk only with the first batch the collector accepts. A file whose size equals `offset` and that holds no Claude Code response is not opened.

A `session` object that is not in the shape above (not an object, `kind` not `pi` or `claude`, a field of the wrong type, an offset in `prompt` or a call's `line` not a non-negative integer below `offset`, a time that is not a decimal text, a span identifier not 16 lowercase hex) is not trusted: the file is read again from offset 0 with its `generation` and an empty `session`. Its spans keep their derived identifiers, so a backend sees the same spans again, as after a lost `cursors.json` (`R7.AC5`). `valid_cursors` of `otel-core-and-exporter` checks only `offset` and `generation`, so a bad `session` never sets aside the cursors of the other sources.

<!-- assumed: the session entries share cursors.json with the spool's entry; otel-core-and-exporter's design says that later features add keys for their sources (source: otel-core-and-exporter design, "Where the script finds things"). -->

### Reading a session file

`read_session(path, entry, ctx)` reads complete lines from `offset` (a last line without `\n` is left for a later cycle, `R7.AC6`), parses each with `json.loads(text, parse_float=Decimal, parse_constant=_reject)`, the parser of `parse_line` of `otel-core-and-exporter`, and skips a line that is not UTF-8, not JSON, or not a JSON object, and a line with `NaN`, `Infinity` or `-Infinity` (`R7.AC6`). So a fraction is a `Decimal`, never a `float`, and the mapping of `otel-core-and-exporter` writes it as `doubleValue`. A field of the wrong type counts as absent; a line never raises an error. `ctx` holds what the cycle read once: the capture mode, the items of `board/STATUS.md`, the roles of `team.tsv`, the panes of `state/panes.tsv`, the round identifier.

Numbers. A *count* (a token count, `durationMs`) is a JSON integer: an `int` that is not a `bool`. A *number* (a cost, a pi millisecond time) is a count or a `Decimal`, finite, through `_number` of `otel-core-and-exporter`, which drops `bool`, overflow and non-finite values.

Times. A pi `message.timestamp` is milliseconds as a JSON number; a `timestamp` of a line is ISO 8601 text such as `2026-01-01T00:00:01.250Z`. Both become seconds as `Decimal`, exact to the nanosecond:

- milliseconds: `Decimal(number) / 1000`;
- ISO text: it must match `(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d)(\.\d{1,9})?(Z|[+-]\d\d:\d\d)?` whole. The whole seconds are `int(datetime.fromisoformat(<date and time> + <offset>).timestamp())`, where `<offset>` is `+00:00` for `Z` or no offset; the fraction is `Decimal("0" + <fraction>)` and is added after. The fraction is split off before `fromisoformat` because Python 3.9 refuses a `Z` and any fraction of other than 3 or 6 digits (`.250Z`, `.25+00:00` and nine digits all raise `ValueError` on Python 3.9.6).

A time that does not match, that `fromisoformat` refuses, or that is before 1970 is absent. A record's times are converted to integer nanoseconds with `_time_ns` of `otel-core-and-exporter` when the record is built (see "The records").

**pi lines** (`type`):

- `session` → `conversation` = its `id`.
- `session_info` with a `name` → `agent`.
- `model_change` → `model`, `provider`.
- `message`, `message.role` = `user` → a prompt (see "Prompts").
- `message`, `message.role` = `assistant` → a response, complete on its line: its `agent.turn` record now (`R2.AC1`), and each `toolCall` part becomes a pending call.
- `message`, `message.role` = `toolResult` → the result of the pending call whose `id` equals its `toolCallId`: its `agent.tool_call` record now (`R3.AC1`); a result without a pending call is ignored. It also clears `prompt`.
- `compaction` → an `agent.compaction` record.

**Claude Code lines** (`type`), skipping every line whose `isSidechain` is `true` (a sub-agent's line in an older file, out of scope):

- any line with `sessionId` → `conversation`; with `agentName` → `agent`.
- `assistant` whose `message.model` does not start with `<` → a part of a response (see "Claude Code responses"). Two parts belong to the same response only when both have a `message.id` that is a non-empty string and the two are equal. A part without one is a response of its own: the next `assistant` line, whatever its `message.id`, is a line of another response.
- `user` whose content has a `tool_result` part → for each such part, the result of the pending call whose `id` equals its `tool_use_id`. A line that is both text and `tool_result` counts as results only.
- `user` whose content is text: a string, or a list of parts of which none is a `tool_result` and at least one is `text` → a prompt.
- `system` with `subtype` = `compact_boundary` → an `agent.compaction` record.

Every line with a valid `timestamp` sets `time` after it is handled.

### Claude Code responses (`R2.AC1`, `R2.AC5`, `R2.AC12`, `R2.AC13`)

Claude Code writes a response over several `assistant` lines, one per part, each with the same `message.id` and `usage`. On the machine where this design was written, 917 of 30643 Claude Code responses had `tool_result` lines between their parts: the CLI runs a tool as soon as its `tool_use` part is written, while the model still writes the next part.

So a response is *held* from its first line until one of these follows it:

1. a line of another response (an `assistant` line with another `message.id`);
2. a prompt;
3. the end of the file, when the file's modification time is 60 seconds or more in the past (`os.stat().st_mtime` against `time.time()`).

A tool result does not end it: its call becomes a span when the response is complete. The `system` lines that Claude Code writes after a turn do not end it either (`R2.AC13`).

<!-- assumed: a tool_result does not complete a Claude Code response, because parts of the same response follow tool results (917 of 30643 responses checked). R2.AC13 asks to hold a response while no prompt, no tool result and no line of another response follows it; it does not ask to release it at a tool result, and R2.AC1 asks for one span per complete response. The board's note for the requirements read it as "held until a prompt, a tool result or another response follows": the reviewer reads this choice. -->

When its first line is read, the reader notes a *checkpoint*: the offset of that line and a copy of the state. The start time of the response is `time` at that moment, the time of the line before it, or the time of its own first line when no line before it had one (`R2.AC12`).

<!-- assumed: "the time of the session line before its first line" is the time of the last line before it that has a valid timestamp; Claude Code writes lines without one (such as `last-prompt` and `ai-title`), and they are skipped (source: R2.AC12, local session files). --> Each later part adds its `tool_use` parts to the response and, in `full` capture, appends its `thinking` and `text` parts to the response's thinking and completion texts, in the order of the lines (`R6.AC2`). When the response is complete:

- its `agent.turn` record takes the `usage` and `message.model` of its last line, so its tokens count once (`R2.AC5`), and the time of its last line as end time (`R2.AC12`);
- the results read while it was held give their `agent.tool_call` records; its other calls become pending;
- `last` is set to it.

If the end of the file comes while a response is held and the file changed less than 60 seconds ago, the records made since the checkpoint are dropped, and the cursor entry is the checkpoint: its offset and its state. The next cycle reads the response again from its first line and makes the same records.

A line of the response named by `last`, read after it was delivered (a part written after 60 seconds of silence, such as the `tool_use` of a long file the model was still writing), adds its `tool_use` parts as pending calls with the span and item of `last`. Its usage, text and thinking are ignored: the response is delivered once and its tokens count once (`R2.AC5`, `R7.AC1`).

### Prompts and the item of a response (`R4`)

`ctx.items` is read from `board/STATUS.md` once per cycle: the rows of the table under `## Items`, by the rule of `scripts/approve.sh`. For each row (`|` cells, the header and `---` rows skipped):

- *id*: the second cell, without `` ` ``, `*` and blanks, kept only when it is made of `[A-Za-z0-9._-]`;
- *worktree name*: the run of `[A-Za-z0-9._-]` that the third cell starts with, without `` ` `` and `*`;
- *phase*: the first word of the fourth cell, without `` ` `` and `*`;
- *holders*: every run of `[A-Za-z0-9._-]` in the fifth cell, without `` ` `` and `*`.

A missing file, or no `## Items` table, gives no item (`R4.AC8`).

The text of a prompt is its string, or its `text` parts joined with `\n`. It is read for the item in both capture modes; it is exported only in `full` (`R6.AC1`). A prompt:

1. names item `<id>` when the text matches `^\s*Item ([A-Za-z0-9._-]+):` and `<id>` is an item (`R4.AC1`);
2. otherwise, for each id of `ctx.items`, the reader looks for `board/<id>-` not preceded by a letter, digit, `.`, `_` or `-`; the prompt names that item when exactly one id is found (`R4.AC2`). The search is one per known id, never a capture of `board/([A-Za-z0-9._-]+)-`: such a capture is greedy and reads `board/A-otel-core-and-exporter.md` as id `A-otel-core-and`;
3. otherwise names none.

A prompt that names an item sets `item`; one that names none leaves it (`R4.AC3`). Every prompt sets `prompt` to its offset. A response takes `prompt` at its first line and clears it; a tool result clears it too, so only a response that follows its prompt directly carries the prompt's text (`R6.AC2`).

When a response is complete, its item and the rule that chose it are, in this order:

1. `item`, the sticky item at its start, when it is still an item of `ctx.items` of this cycle: source `prompt` (`R4.AC1` to `R4.AC3`). A sticky item that is no longer in the table (a row removed, or `board/STATUS.md` gone, `R4.AC8`) is passed over, and the next rules decide;
2. the paths of its tool calls: each match of `(?<![A-Za-z0-9._-])wt/[A-Za-z0-9._-]+/([A-Za-z0-9._-]+)` in the JSON text of each call's arguments gives a worktree name; when the names match the worktree name of exactly one item, that item, source `path` (`R4.AC4`);
3. the agent of the session, when it is a holder of exactly one item: that item, source `holder` (`R4.AC5`);
4. none: the trace of the round (`R4.AC6`).

A compaction takes rules 1, 3 and 4 at its line (`R4.AC9`). The pending calls of a response keep its item and source, so a tool call span is in the trace of its response (`R3.AC2`).

<!-- assumed: the items table is read by the rule of scripts/approve.sh, which script-event-hooks uses for its item-of field; the holders are the name-shaped words of the Holder cell (source: requirements, "the items", "the holders"). -->

### The records

Each record is the dict that `_check_record` of `otel-core-and-exporter` returns for a valid span line, built directly, with every key that `to_span` reads: `kind: "span"`, `name`, `item` (`None` for the round), `start` and `end` as integer nanoseconds, `span_id`, `parent_span_id` (`None` when it has none), `status` (`"error"` or `None`), `status_message` (`None`), `attrs` (a dict), `content` (a dict, empty in `metadata` capture), and one new key, `links` (a list, possibly empty). `to_span(rec, 0, generation, cfg)` maps it; its `offset` argument is never used, because every record of a session has its `span_id`.

Times of a record. The reader keeps times as `Decimal` seconds ("Times" above) and converts each with `_time_ns` when it builds the record, so `startTimeUnixNano` is `1764843000500000000`, never `1764843000.5`. A start or end that is absent takes the other one; when both are absent, they take `time` of the state, the last valid time read before the line; when that is absent too, the record is not made, and the reader's state moves on as if it had been (its calls still become pending, the cursor still passes the line), so such a line never jams the file. A start after its end is set to the end. `_time_ns` refuses negative times, so no record has a time before 1970.

Numbers of a record. Each token attribute is a count, else 0, so it is an `int` and maps to `intValue` (`R2.AC4`). `factory.cost.estimated_usd` is a number converted with `Decimal(value)`, so an integer cost such as `0` or `2` maps to `doubleValue` too (`R2.AC6`); a cost that is not a number gives no attribute.

**Identifiers** (`R7.AC5`), each the first 16 hex characters of a SHA-256, with the zero rule of `otel-core-and-exporter` (an all-zero value has its last character replaced with `1`):

- `session` is `<kind>/<the file name without .jsonl>`, such as `pi/2026-01-01T00-00-00-000Z_s-one`;
- `agent.turn`: `sha256("agent.turn\0" + session + "\0" + response_id)`, where `response_id` is the pi line's `id`, or the Claude Code `message.id`; when it has none, `"@" + generation + ":" + offset` of its first line;
- `agent.tool_call`: `sha256("agent.tool_call\0" + session + "\0" + call_id)`, `call_id` being the `id` of the `toolCall` or `tool_use` part;
- `agent.compaction`: `sha256("agent.compaction\0" + session + "\0" + entry_id)`, `entry_id` being the pi line's `id` or the Claude Code `uuid`, else `"@" + generation + ":" + offset`;
- the round's span, the target of every link: `round_span_id = sha256("round.span\0" + round_id)`, where `round_id` is the round identifier of `otel-core-and-exporter` (`R5.AC2`). No span of this feature has this identifier; a later feature that sends a span for the whole round gives it this one.

The trace identifier is the `trace_id(round_id, item)` of `otel-core-and-exporter`, through the record's `item`.

**`agent.turn`** (`R2`):

| Attribute | pi | Claude Code |
| --- | --- | --- |
| `gen_ai.operation.name` | `chat` | `chat` |
| `gen_ai.provider.name` | `message.provider`, else `provider` of the state | `anthropic` |
| `gen_ai.request.model` | `message.model`, else `model` of the state | `message.model` |
| `gen_ai.response.model` | `message.responseModel`, when present | `message.model` |
| `gen_ai.response.id` | `message.responseId`, when present | `message.id` |
| `gen_ai.conversation.id` | `conversation` | `conversation` |
| `gen_ai.usage.output_tokens` | `usage.output` | `usage.output_tokens` |
| `gen_ai.usage.cache_read.input_tokens` | `usage.cacheRead` | `usage.cache_read_input_tokens` |
| `gen_ai.usage.cache_creation.input_tokens` | `usage.cacheWrite` | `usage.cache_creation_input_tokens` |
| `gen_ai.usage.input_tokens` | `input` + `cacheRead` + `cacheWrite` | `input_tokens` + `cache_read_input_tokens` + `cache_creation_input_tokens` |
| `factory.cost.estimated_usd` | `usage.cost.total`, or `usage.cost` when it is a number | never |
| start, end | `message.timestamp`; + `durationMs` | see "Claude Code responses" |

A token count that is absent or not a count counts as 0, so the four token attributes are always integers (`R2.AC4`). A pi response without `message.timestamp` starts at the time of its line; without `durationMs`, or with one that is not a count or is negative, it ends when it starts.

Agent attributes, on every span of this feature (`R2.AC7` to `R2.AC10`, `R3.AC3`): `agent.kind` (`pi` or `claude`); `agent.name` and `gen_ai.agent.name` when `agent` is known; `agent.role`, the second column of its row of `team.tsv`, read as `scripts/agents.py#load_team` reads it (a row that starts with `#off ` counts, other `#` lines do not); `agent.pane`, the second column of its row of `state/panes.tsv`.

Item attributes, on `agent.turn`, `agent.tool_call` and `agent.compaction` spans in the trace of an item (`R4.AC7`): `factory.item.id`, `factory.item.phase` (from `ctx.items` of the cycle that exports it, absent when the row has no phase), and `factory.item.source`. A span in the trace of the round has none of them.

Links (`R5`): an `agent.turn` span in the trace of an item has `links` = `[{"trace_id": trace_id(round_id, None), "span_id": round_span_id}]`; one in the trace of the round has none.

**`agent.tool_call`** (`R3`): child of the response (`parent_span_id` = the response's span identifier, same `item`, `R3.AC2`); `gen_ai.operation.name` = `execute_tool`, `gen_ai.tool.name`, `gen_ai.tool.call.id` (`R3.AC3`); `status` = `error` when the pi result's `isError` or the Claude Code part's `is_error` is `true`, else no status (`R3.AC6`). Times: pi, end = the result's `message.timestamp`, else the time of the result's line, and start = end − `durationMs`, where a `durationMs` that is absent, not a count or negative counts as 0 and a start below 0 is 0 (`R3.AC4`); Claude Code, start = the time of the line of the `tool_use` part, end = the time of the line of the result (`R3.AC5`). The rules of "Times of a record" fill an absent time and set a start after its end to the end.

**`agent.compaction`** (`R2.AC14`): start and end = the time of its line; the agent and item attributes; for pi, the four token attributes and the cost from its `usage` when it has one. A Claude Code compaction has no token attribute.

**Content**, only in `full` capture (`R6.AC2`, `R6.AC3`), under `content` so that `otel-core-and-exporter` cleans each text (secrets, 64 KB cut, `truncated`, `R6.AC4`, `R6.AC5`):

| Span | Attribute | Text |
| --- | --- | --- |
| `agent.turn` | `factory.prompt` | the prompt at `prompt` when the response starts, read again with `seek` when it was read in an earlier cycle |
| `agent.turn` | `factory.thinking` | its `thinking` parts, joined with `\n` |
| `agent.turn` | `factory.completion` | its `text` parts, joined with `\n` |
| `agent.tool_call` | `gen_ai.tool.call.arguments` | the call's `arguments` (pi) or `input` (Claude Code) as compact JSON text |
| `agent.tool_call` | `gen_ai.tool.call.result` | the result's text: its string, or its `text` parts joined with `\n` |

An empty text gives no attribute. A text read again with `seek` (the prompt at `prompt`, or the line of a pending call at its `line`, in `full` capture only) is used only when the line at that offset can be read, is a complete line, parses as above, and is still that prompt or that call (the same `type` and role, and for a call a part with the same call id); otherwise the text is absent, and the span is exported without it. An `OSError` at that read is handled the same way, never as a skip of the file. In `metadata` capture no record gets `content`, and the reader does not keep the texts of thinking, completions or results; it reads the arguments of a call only to find worktree names, and keeps none of them (`R6.AC1`, `NFR4`). No path of a tool call reaches any other attribute: the worktree name it gives is used only to choose the item (`R6.AC6`).

<!-- assumed: the texts use factory.prompt, factory.thinking and factory.completion, because the OpenTelemetry semantic conventions carry messages as structured gen_ai.input.messages and gen_ai.output.messages, not as one text each; gen_ai.tool.call.arguments and gen_ai.tool.call.result are the conventions' own names (source: requirements, names that this feature adds take the prefix factory.). -->

### Changes to the mapping of `otel-core-and-exporter`

- A span record may carry `links`: a list of objects with `trace_id` (32 lowercase hex) and `span_id` (16 lowercase hex), not all zero. `to_span` writes them as OTLP `links: [{"traceId", "spanId"}]`, and writes no `links` key when the list is absent or empty; an invalid entry is dropped. `_check_record` keeps a valid `links` of a spool line, so it is optional in spool record version 1 and a writer of the spool may use it too.
- The records of a session are handed to `to_span` directly, not read from the spool, so they do not pass `_check_record`: the reader builds them in its output form ("The records"), with integer nanoseconds, `Decimal` or `int` numbers and every key present.

### Batches (`R7`)

The records of one session file are sent in batches of at most 500 records, or fewer when the texts of their `content`, each counted at no more than 65536 bytes, reach 4 MiB, and always at least one record. A batch ends only at a line after which no Claude Code response is held, so the cursor saved after it is that line's end and the state there. When a batch reaches its limit while a Claude Code response is held, it is cut at the checkpoint of that response: the records made before the checkpoint are sent, the cursor saved is the checkpoint's offset and state, and the next batch starts by reading the response again from its first line. A batch is larger than the limits only when it starts at a checkpoint and the held response alone, with its tool calls, goes past them; the reader then keeps reading until the response is complete or held at the end of the file. After every request of a batch got a 2xx, the file's entry is saved; on a failure the cycle stops and the entry stays (`R7.AC4`). With nothing to send, the entry is still saved when it changed (for example a new `time`), so a file of system lines is not read again.

### Test harness

- `tests/sessions.test.sh`, a new file, in the form of `tests/telemetry.test.sh`: one function per criterion, a selector (`bash tests/sessions.test.sh R2.AC4`), the marker `(agent-session-tracing <criterion>)` on each check, a closing line `ok    criterion holds (agent-session-tracing <criterion>)` printed only when the criterion's checks ran and none failed, and, run whole, a last check `every criterion of agent-session-tracing holds (55)`. Its helpers are its own, so it does not depend on the frame of `tests/telemetry.test.sh`, which `factory-metrics-and-lifecycle` extends.
- Environment: every `OTEL_*`, `FACTORY_OTEL_CAPTURE`, `CLAUDE_CONFIG_DIR` and proxy variable unset, `no_proxy=127.0.0.1`. Each run of `$F/bin/telemetry.py` gets `HOME=$SCRATCH/home`, so no session of the person who runs the tests is ever read (`C4`).
- Session files are written by the test from short made-up lines, under the folders named after `$F` (and after a link to it for `R1.AC3`). A response held for 60 seconds is released by appending a prompt line, or by setting the file's modification time 61 seconds back with `os.utime`: no check waits for the clock.
- The test reads `requests.jsonl` of the mock collector and collects the spans of every request. Expected identifiers are computed in the test with `hashlib` from the formulas above and those of `otel-core-and-exporter`; expected times are literals written with the session lines.

## Options Considered

1. **Chosen: session files as sources of the export cycle, records in memory.** The cursor of each file, with the reader's state, moves only after the collector accepted its spans, so each span is sent once when the collector accepts it and sent again with the same identifier after a failure (`NFR5`). What agents wrote stays out of `state/telemetry/`.
2. **A tailer that writes the spool, and the exporter of `otel-core-and-exporter` sends it.** Rejected: the spool would hold every prompt and tool result on disk, even in `metadata` capture unless the tailer dropped them first; it never shrinks; and the tailer's cursor and the spool append are two writes that a crash can separate, so a response could be written twice or lost.
3. **Read every session file from its start at each cycle, and remember only what was sent.** Rejected: a round's session files reach tens of megabytes each, and the daemon runs a cycle every 5 seconds (`NFR6`).
4. **Release a Claude Code response at the first tool result after it.** Rejected for the reason in "Claude Code responses": parts of one response follow its tool results, so the span would miss their tool calls and texts, and its end time would be early. The rule for a part that arrives after the response was delivered stays, for the parts written after 60 seconds of silence.
5. **The round's span identifier at random, kept in `state/telemetry/`.** Rejected: a derived one is the same in every run and on every machine that reads the same factory (`R5.AC2`), and needs no file.

## Simplicity And Elegance Review

- One reader per CLI line type, a small state per file, and the mapping, cleaning, transport and cursor of `otel-core-and-exporter` reused as they are. The only change to that feature's code is `links` in the span mapping and a second kind of source in the cycle.
- The state of a file is the reader's state at its cursor, so "read again from the checkpoint" and "go on from the cursor" are the same operation. No list of sent identifiers grows with the round.
- A tool call waits in `calls` with five short fields; texts are read again from the file by offset, in `full` capture only.
- Not added: a span for a session or a prompt, a cost for Claude Code responses, a line of `--status` for sessions, a merge of the files of several sessions into one request.

## Failure Modes And Tradeoffs

- **A tool call that never gets a result** (an agent killed mid-call): it stays in `calls` until 256 newer calls push it out, and gets no span (out of scope).
- **A pi response before `/name`**: its spans have no `agent.name`. The factory names a pi session right after `/new`, before the first prompt.
- **A Claude Code response that pauses 60 seconds** (a long tool input written by the model): delivered early; its later parts give their tool calls as children of the delivered span, and their tokens and texts are not exported again. The response span's end time and texts cover what was written before the pause.
- **A Claude Code response held across a long run of lines**: each cycle reads its lines again until it is complete or its file has been quiet for 60 seconds. Bounded by the response's life.
- **A file replaced by a longer one** (never done by the CLIs): the reader skips the first `offset` bytes of the new file, as for the spool.
- **`board/STATUS.md` changes after export**: a span keeps the item and phase it was sent with (out of scope).
- **The phase**: read when the span is exported, not when the response was written. The first export of an old session gives old responses today's phase.
- **The first export of a factory that has worked for hours**: every session file is read from its start, in batches; a round's backlog can take several cycles.
- **One request per session file with new lines**: twenty active agents make up to twenty requests per cycle. Accepted for a simple cursor per file.
- **Paths in prompts and tool texts**: in `full` capture, `clean` of `otel-core-and-exporter` replaces the factory path and `HOME`; other paths stay (as for the spool).
- **Claude Code's `isSidechain` lines**: skipped, as sub-agent work, which is out of scope.
- **A line with `NaN` or `Infinity`**: skipped whole, like any line that is not valid JSON (`R7.AC6`). The CLIs write JSON with `JSON.stringify`, which never writes them.
- **A line whose span has no time at all** (no time on it and no valid time before it in the file): no span is made for it, and the cursor passes it. Its calls still wait for their results, under the identifier of the span that was not made.
- **A cursor entry whose `session` object is damaged**: the file is read again from its start; the backend receives its spans a second time, with the same identifiers.
- **A Claude Code meta prompt** (a `user` text line that the CLI writes itself, `isMeta`): it is a prompt by the requirements' definition, so it completes a held response and can be the prompt of `factory.prompt`. It names no item, so it changes no attribution.

## Verification Plan

Every criterion is proven by `tests/sessions.test.sh` through the command a user runs (`$F/bin/telemetry.py --once` or `--daemon` of a scratch factory), against `tests/mock-collector.py`, and read where a user would see it: the spans that the collector received. Nothing imports `scripts/telemetry.py`; every Python run uses `-B`. The expected values come from the test: marker texts, numbers and times it wrote into the session lines, and identifiers computed again in the test from the formulas of Architecture, "The records", and of `otel-core-and-exporter`, "Identifiers".

The file runs under the default `PATH` and under `PATH=/usr/bin:/bin:/usr/sbin:/sbin` (`NFR1`), and `tests/lint.sh` checks it. The end-to-end proof is `tests/run.sh`, the repository's own command.

Cost: about 55 criteria, each with its own scratch factory (about 0.7 s) and one to four runs of the script; two daemon checks with `--interval 0.2`. Expected under two minutes for the file.

### Testability Matrix

Mode: review of the drafted design. Language: Python 3.9 standard library and bash 3.2. Footprint: `scripts/telemetry.py` of `otel-core-and-exporter`, merged at its reviewed code (`export_pass`, `_export_locked`, `parse_line` and `_reject`, `_number`, `_time_ns`, `_check_record`, `to_span`, `any_value`, `Cleaner`, `sha`, `trace_id`, `load_cursors`, `valid_cursors`, `save_cursors`, `write_whole`, `write_last`), `scripts/session-costs.py#pi_folders`, `#claude_folders` and `#main` (the folder rule), `scripts/approve.sh` (the Items rule), `scripts/agents.py#load_team`, `#load_panes`, `tests/mock-collector.py`, `tests/lib.sh#new_factory`, `#wait_for`.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | scratch `HOME`; pi file with 2 responses in the folder of `$F`; `--once` | spans received | 2 `agent.turn` | example | inner loop | none: platform control (`HOME`) |
| `R1.AC2` | Claude file with 2 responses (released by a prompt) under `$HOME/.claude/projects`, then a second factory with `CLAUDE_CONFIG_DIR` | spans received per run | 2 `agent.turn` each | example | inner loop | none |
| `R1.AC3` | `$F` reached by a link named `l[1]`; one pi file in the folder of the link path, one in the folder of the real path; `--once` through the link | `gen_ai.response.id` of spans | both files' ids | example | inner loop | none |
| `R1.AC4` | pi and Claude files in folders of another path; Claude file in `<session>/subagents/`; one factory file | response ids received | only the factory file's | example | inner loop | none |
| `R1.AC5` | empty scratch `HOME`, no `CLAUDE_CONFIG_DIR`; one spool span | exit; spans | 0; the spool span only | example | inner loop | none |
| `R1.AC6` | a readable file beside a folder named `bad.jsonl`; when not root, also a `chmod 000` file and a `chmod 000` Claude folder | exit; spans; `last.json` | 0; the readable file's turns; `"ok": true` | example | inner loop | none: a folder named `*.jsonl` cannot be read even by root |
| `R1.AC7` | session files; endpoint unset; `--once` | `requests.jsonl`; `state/telemetry/` | no request; not created | example | inner loop | none |
| `R1.AC8` | session files; `--once`; then `--daemon --interval 0.2` until a request, `--stop` | `cksum` and `st_mtime_ns` of each file | equal before and after | example | checkpoint | none |
| `R2.AC1` | pi file with 3 responses; Claude response over 3 part lines, then a prompt; Claude response with parts around a `tool_result`; two consecutive Claude `assistant` lines without `message.id`, then a prompt | span counts | 3; 1; 1 with both tool calls as children; 2 | example | inner loop | none |
| `R2.AC2` | pi response `m-one`, `p-one`, session `s-one`; Claude response of model `c-model` | 4 attributes | `chat`, `p-one`, `m-one`, `s-one`; `anthropic`, `c-model` | example | inner loop | none |
| `R2.AC3` | pi with and without `responseModel` `m-two`; Claude response | `gen_ai.response.model` | `m-two`; absent; its `message.model` | example | inner loop | none |
| `R2.AC4` | pi usage 4/196/1305/5824; Claude same under its names | 4 `intValue`s | `"196"`, `"1305"`, `"5824"`, `"7133"` | example | inner loop | none |
| `R2.AC5` | Claude response of 3 parts, `output_tokens` 50 each; a second response released by idle, then a late part with a `tool_use` and its result | output tokens; spans | `"50"`; one `agent.turn` for the second, and its tool call span with that parent | example | inner loop | none |
| `R2.AC6` | pi `usage.cost.total` 0.033317; pi `usage.cost.total` 2 (a JSON integer); Claude response | `factory.cost.estimated_usd` | `doubleValue` 0.033317; `doubleValue` 2; absent | example | inner loop | none |
| `R2.AC7` | pi file and Claude file | `agent.kind` | `pi`; `claude` | example | inner loop | none |
| `R2.AC8` | pi `session_info` `wf-spec`; Claude `agent-name` line `wf-impl`; unnamed pi file | `agent.name`, `gen_ai.agent.name` | the names; both absent | example | inner loop | none |
| `R2.AC9` | `team.tsv` with `wf-spec` role `spec`; an agent without a row | `agent.role` | `spec`; absent | example | inner loop | none |
| `R2.AC10` | `state/panes.tsv` with `wf-spec` pane `p-7`; an agent without a row | `agent.pane` | `p-7`; absent | example | inner loop | none |
| `R2.AC11` | pi response `message.timestamp` T ms, `durationMs` 6758; one without `durationMs`; one with `durationMs` −5 | start, end nanos, as decimal digits | T·10⁶; (T+6758)·10⁶ as literals; end = start for the other two | example | inner loop | none |
| `R2.AC12` | Claude prompt at T0 written `…01.25+00:00`, parts up to T1 written with `Z` and nine fraction digits; a response on line 1 at T2 written `….250Z` | start, end nanos | T0, T1; T2 (literals) | example | inner loop | none |
| `R2.AC13` | Claude file ending with a part; `--once`; append part 2 and a `system` line; `--once`; append a prompt; `--once`; second file same, `os.utime` 61 s back | spans per run | 0; 0; 1 with both parts; 1 | example | inner loop | none: platform control (`os.utime`) |
| `R2.AC14` | pi `compaction` with `usage`; Claude `compact_boundary` | `agent.compaction` spans | with token values; without | example | inner loop | none |
| `R2.AC15` | pi `responseId` `r-one` and one without; Claude `msg-one` | `gen_ai.response.id` | `r-one`; absent; `msg-one` | example | inner loop | none |
| `R3.AC1` | pi response with 2 `toolCall`s and 2 results; same in Claude | `agent.tool_call` spans | 2 each | example | inner loop | none |
| `R3.AC2` | same | `parentSpanId`, `traceId` | the response's `spanId` and `traceId`, computed by the test | example | inner loop | none |
| `R3.AC3` | call of `bash` id `toolu_x`; agent with role and pane | attributes | `execute_tool`, `bash`, `toolu_x`, name, kind, role, pane | example | inner loop | none |
| `R3.AC4` | pi result at T ms, `durationMs` 615; a result without `durationMs` | start, end | (T−615)·10⁶, T·10⁶; start = end | example | inner loop | none |
| `R3.AC5` | Claude `tool_use` line at T0, result line at T1 | start, end | T0, T1 | example | inner loop | none |
| `R3.AC6` | pi `isError` true; Claude `is_error` true; results without error | `status.code` | 2; 2; not 2 | example | inner loop | none |
| `R3.AC7` | pi response with a call, no result; `--once`; append result; `--once` | spans per run | turn, no tool call; one tool call | example | inner loop | none |
| `R4.AC1` | `STATUS.md` with items `A` and `C`; prompt `Item C: read the board`, 2 responses | `traceId` | `trace_id(round, "C")`, test's hashlib | example | inner loop | none |
| `R4.AC2` | items `A` and `C`; prompt `go on with board/A-core.md`; prompt `read board/A-otel-core-and-exporter.md`; another naming `board/A-x.md` and `board/C-y.md` | `traceId` | item `A`'s; item `A`'s; round's | example | inner loop | none |
| `R4.AC3` | `Item C: start`, response, `continue`, response, `Item A: start`, response | `traceId`s | C, C, A | example | inner loop | none |
| `R4.AC4` | item `A` worktree `core`; call reading `wt/repo/core/x.py`; another response naming two items' worktrees | `traceId` | A's; round's | example | inner loop | none |
| `R4.AC5` | `wf-impl` holder of `B` only; then holder of `B` and `D` | `traceId` | B's; round's | example | inner loop | none |
| `R4.AC6` | unnamed session, no naming prompt, no path | `traceId` | round's | example | inner loop | none |
| `R4.AC7` | the sessions of `R4.AC1`, `R4.AC4`, `R4.AC5`, `R4.AC6`; Phase cells set | 3 item attributes | item, phase word, `prompt`/`path`/`holder`; none | example | inner loop | none |
| `R4.AC8` | `STATUS.md` removed; `Item C: go` and a response. Second session: `Item C: go`, a response, `--once`; remove `STATUS.md`; append a response; `--once` | `traceId`; exit | round's; 0. C's, then round's; 0 and 0 | example | inner loop | none |
| `R4.AC9` | compaction after `Item C: start`; compaction in an unnamed session | `traceId` | C's; round's | example | inner loop | none |
| `R5.AC1` | the session of `R4.AC1` | `links` | one entry: round `traceId`, `spanId` = test's `round_span_id`, 16 hex not all zero | example | inner loop | none |
| `R5.AC2` | two sessions, two runs | link `spanId`s | equal | example | inner loop | none |
| `R5.AC3` | the session of `R4.AC6` | `links` | absent or empty | example | inner loop | none |
| `R6.AC1` | prompt, thinking, text, arguments, result with 5 markers; capture unset, then `metadata` | every body | no marker | example | inner loop | none |
| `R6.AC2` | same, `full`; a second response after a tool result; a Claude response whose thinking and text markers are on two different part lines | turn attributes | 3 markers, one per attribute; no prompt marker on the second; both Claude markers | example | inner loop | none |
| `R6.AC3` | same, `full` | tool call attributes | argument and result markers | example | inner loop | none |
| `R6.AC4` | `full`; argument with a `Bearer` token, result with a `ghp_` token, built from pieces | bodies | tokens absent, `[REDACTED]` present | example | inner loop | none |
| `R6.AC5` | `full`; a 70000-byte result | attribute bytes; `truncated` | ≤ 65536; `true` on the tool span, absent on the turn | example | inner loop | none |
| `R6.AC6` | `metadata`; call reading `wt/repo/core/marker-file.py`; item of worktree `core` | bodies; `traceId` | no `marker-file`; the item's trace | example | inner loop | none |
| `R7.AC1` | 2 responses, `--once`, append 1, `--once`. Claude file of 300 responses with one tool call each, then a prompt; `--once` | turn spans in the second run; spans and requests | 1; 300 turns and 300 tool calls, each `spanId` once, in 2 or more requests | example | inner loop | none |
| `R7.AC2` | `--daemon`, 2 responses; poll `requests.jsonl` until both turns arrived; `--stop`; append 1; `--daemon`; poll until the third arrived; `--stop` | turn `spanId`s over all requests | 3, each once | example | checkpoint | none |
| `R7.AC3` | the check of `R3.AC7` | second run's spans | 1 tool call, 0 turns | example | inner loop | none |
| `R7.AC4` | answer 503, `--once`; answer 200, `--once` | span ids of both | every turn and tool call in the second, same ids | example | inner loop | none |
| `R7.AC5` | export; remove `cursors.json`; export. Then set the file's `session` object in `cursors.json` to `5`; append a response; export | turn `spanId`s; exit | equal, and equal to the test's sha256 of the formula; 0, and the old `spanId`s again with the new one | example | inner loop | none |
| `R7.AC6` | response, a non-JSON line, a line with `NaN`, a response without `\n`; `--once`; append `\n`; `--once` | spans per run | 1; 1, the second | example | inner loop | none |
| `R7.AC7` | export; replace the file with a shorter one holding a new response | spans | the new response | example | inner loop | none |

Gap lines:

- `R7.AC5`, `R5.AC1`, `R5.AC2`: the oracle needs the formulas of the span identifiers, which the requirements leave to the design. Accepted change: the design states them (Architecture, "The records", "Identifiers"), and the test computes them with `hashlib`.
- `R1.AC6`: `chmod 000` does not make a file unreadable for root, and CI or a container may run the tests as root, so the proof could pass with nothing skipped. Accepted change: the stimulus is a folder named `bad.jsonl`, which `open` refuses for every user; the `chmod 000` cases run only when `id -u` is not 0.
- `R2.AC13`: the 60-second rule depends on the clock. Platform control, no seam: the test sets the file's modification time 61 seconds back with `os.utime`. The other Claude Code checks release a response by appending a prompt line, so none waits.
- `R1.AC2`, `R1.AC1`: the default folders come from `HOME`. Platform control: every run gets a scratch `HOME`, and `CLAUDE_CONFIG_DIR` is unset unless a check sets it.
- `R2.AC1`, `R2.AC5`: the design's rule for Claude Code parts around tool results, and for a part after the response was delivered, is not stated by a criterion. Accepted change: the `R2.AC1` row adds a response whose parts surround a `tool_result`, and the `R2.AC5` row a part that arrives after an idle release, so both rules are proven where the criterion they serve is.
- `R2.AC3`: the requirements' check names pi only; the design gives Claude Code spans `gen_ai.response.model` too. Accepted change: the row checks the Claude Code value.
- `R2.AC11`, `R2.AC12`, `R3.AC4`, `R3.AC5`: expected times are literals of the test (ISO texts with their nanoseconds written beside them), never converted by the script under test.

Changes after round 0 (findings 0.1 to 0.5), all accepted:

- `R2.AC6` (0.1): a cost parsed by plain `json.loads` is a `float`, which the mapping of `otel-core-and-exporter` writes as `stringValue`. The design parses with `parse_float=Decimal` and converts every cost to `Decimal`; the row adds an integer cost, whose oracle is `doubleValue` too. Checked on Python 3.9.6 with the merged `any_value`: `Decimal("0.033317")` gives `{"doubleValue": 0.033317}`, `Decimal(0)` gives `{"doubleValue": 0.0}`.
- `R2.AC11`, `R3.AC4` (0.2): `to_span` writes `start` and `end` as they are, so the reader converts them to integer nanoseconds with `_time_ns`; the oracle reads the decimal digits of `startTimeUnixNano`, so a value in seconds fails it. The rows add a missing and a negative `durationMs`.
- `R2.AC1`, `R6.AC2` (0.3): the rows add two Claude lines without `message.id`, which stay two spans, and a response whose thinking and text are on different part lines.
- `R2.AC12`, `R1.AC3`, `R4.AC8`, `R7.AC5` (0.4): ISO times in the forms Python 3.9's `fromisoformat` refuses; a `[` and `]` in the factory path, which `glob` would read as a pattern; a sticky item whose row is gone; a `session` object of the wrong shape.
- `R7.AC1`, `R4.AC2`, `R7.AC2` (0.5): a file whose records pass 500 while a response is held, so a batch is cut at its checkpoint; an item id followed by a name with dashes; the daemon proof waits for the spans in `requests.jsonl` before each `--stop`, so it cannot pass with nothing sent in the first run.

No proposed change was rejected. No criterion is unverifiable.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | Session folders (`session_files`), the disabled exits of `otel-core-and-exporter`; checks R1.AC1–AC8 in `tests/sessions.test.sh` |
| `R2` | Reading a session file, Claude Code responses, The records (`agent.turn`, `agent.compaction`, agent attributes); checks R2.AC1–AC15 |
| `R3` | Pending calls in the cursor, The records (`agent.tool_call`); checks R3.AC1–AC7 |
| `R4` | Prompts and the item of a response, item attributes; checks R4.AC1–AC9 |
| `R5` | `round_span_id`, `links` on `agent.turn`, the `links` change of the mapping; checks R5.AC1–AC3 |
| `R6` | Content in `full` only, cleaned by `otel-core-and-exporter`; checks R6.AC1–AC6 |
| `R7` | The cursor of a session file (offset, generation, state), checkpoints, derived identifiers, batches; checks R7.AC1–AC7 |
| `NFR1` | Standard library only; the test file under both `PATH`s; `tests/lint.sh` |
| `NFR2` | The cycle is never reached while disabled; R1.AC7 |
| `NFR3` | Files opened `rb`, never written or locked; R1.AC8 |
| `NFR4` | `content` only in `full`, cleaned; no path in other attributes; R6 |
| `NFR5` | Cursor and state saved after every 2xx only; derived identifiers; R7 |
| `NFR6` | Reading from `offset`; held lines read again only while a response is held; R7.AC1, R7.AC3, R2.AC13 |
| `C1` | Merged `otel-core-and-exporter`; its cycle, cursor, `clean`, mapping, identifiers and mock collector reused |
| `C2` | Code in `scripts/telemetry.py`; checks in `tests/sessions.test.sh` |
| `C3` | `HOME` and `CLAUDE_CONFIG_DIR` only |
| `C4` | Scratch `HOME`, made-up lines, secret samples built from pieces |
| `C5` | `tests/lint.sh`, `tests/run.sh` under both `PATH`s |
| `C6` | No vendor, host, path or private name in the changed files |

### Shared files

- `scripts/telemetry.py`: `otel-core-and-exporter` (A) creates it and is merged here first. `script-event-hooks` (B) adds `--now`, `--emit` and an `item-of` reader of the Items table; this feature adds the session sources, the `links` mapping and its own reader of the same table, by the same rule. B and C are specified in parallel; B is merged first at integration (order A → B → C → D), and the merge of C keeps one reader of the Items table. `factory-metrics-and-lifecycle` (D) extends the script after C.
- `state/telemetry/cursors.json`: this feature adds entries keyed by the absolute path of a session file, with a `session` object. A later source must keep these entries as they are.
- `round_span_id` (Architecture, "Identifiers"): D, if it sends a span for the whole round, gives it this identifier so the links of this feature point at it.
- `tests/mock-collector.py`: reused unchanged. `tests/sessions.test.sh`: new, this feature only. `tests/lib.sh`: not changed (B changes it).
