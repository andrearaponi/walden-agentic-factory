---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-05T12:35:20Z
last_modified: 2026-12-05T12:35:20Z
approved_fingerprint: sha256:bfa280e05d6a838cb6016a62a05e495f3a7dafdebefe623d590b2af6115d6004
source_requirements_approved_at: 2026-12-05T12:02:17Z
source_requirements_fingerprint: sha256:61856968bc08ae8ba10002eb7e71da998ec0d369e65eb86f8e669580f60f5f56
---

# Feature Design

## Architecture

This feature adds a second kind of source to the export cycle of `otel-core-and-exporter`: the session files of the factory's agents. The revision `session-trace-hierarchy` turns the spans of each trace into one tree:

```
factory.item  (factory.round in the trace of the round)          sent by the final export
└─ agent.session    one per session file, trace and stretch      sent when the session file has ended
   ├─ agent.turn    one per response                             sent when the turn is complete
   │  ├─ gen_ai.chat       the call of the model                 sent when the response is complete
   │  └─ agent.tool_call   each tool call                        sent when its result is read
   └─ agent.compaction                                           sent when it is read
spool spans without a parent_span_id → children of factory.item, or of factory.round
```

A span is sent once and never updated, so a parent whose end is not known yet is sent after its children. Every parent identifier is derived from what the reader already knows when the child is built ("Identifiers"), so the child carries it before the parent exists.

Files changed:

- `scripts/telemetry.py`: the reader of session files, the closing pass, the roots, `--final`, and two changes to the export of spool spans;
- `scripts/close.py`: its last export runs `--final` in place of `--once` (`R11.AC5`);
- `references/running.md`, section 11: the new names and `--final` (`C8`);
- `tests/sessions.test.sh`: the checks of every criterion; `tests/telemetry-round.test.sh`, `tests/formats.test.sh`, `tests/telemetry.test.sh` and `tests/hooks.test.sh` only where a check of theirs reads a changed span (see "Test harness").

`tests/mock-collector.py` is reused as it is.

```
~/.pi/agent/sessions/--<folder>--/*.jsonl ──┐
<config>/projects/<folder>/*.jsonl ─────────┤  from the cursor of each file, complete lines only
                                            ▼
1. spool ─► 2. read_session(file)  ─ prompts → sticky item, prompt offset, asked prompt
                                    ─ responses → gen_ai.chat; the turn opens
                                    ─ tool calls → pending ─ result → agent.tool_call; the turn grows
                                    ─ next prompt or response → agent.turn of the open turn
                                    ─ compactions → agent.compaction
            3. closing pass  ─ for each session file that has ended (or every file, when final):
                               the open turn → agent.turn; each open trace → agent.session
            4. roots         ─ final only, once: factory.item per item, factory.round
                                            ▼
     records (spool record v1 dicts, in memory) ─► clean ─► OTLP JSON ─► POST /v1/traces
                                                                           │ all 2xx?
     state/telemetry/cursors.json ◄── yes: the file's entry and the "tree" object, in one write
```

The records of a session never go through the spool: they are built in memory, in the shape of spool record version 1, and handed to the mapping, cleaning and transport functions of `otel-core-and-exporter`. So what an agent wrote never touches the disk of `state/telemetry/`, and the cursor of a session file moves only when the collector accepted its spans.

### The export cycle

`export_pass(cfg, final=False)` of `otel-core-and-exporter` takes `export.lock` and runs `_export_locked(cfg, final)`, which runs four phases in order. The first failed request stops the cycle as it does for the spool (`R7.AC4`), and `write_last` records the result of the whole cycle. While telemetry is disabled, `--once`, `--final` and `--daemon` exit before the cycle, so no session file is opened and nothing is written (`R1.AC7`, `R11.AC2`, `NFR2`).

1. **The spool**, as `otel-core-and-exporter` exports it, with the two changes of "Spool spans".
2. **The session files**, each from its cursor, in the order of `sorted()` on their paths ("Reading a session file").
3. **The closing pass** ("Sessions"): for each session file that has ended, and for every session file when the cycle is final, the open turn and the open sessions are sent.
4. **The roots**, only when the cycle is final and the roots were never delivered ("The roots and the final export").

A cycle is *final* when it runs from `--final`, or when `tree.final` is `true` in `cursors.json`: `--final` sets it, and saves `cursors.json`, before its first request, and phase 4 clears it once every request of the cycle got a 2xx. So a final export that fails leaves the next cycle of `--once`, `--final` or the daemon final too (`R11.AC3`), as the definition of the final export in the requirements says.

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
             "item": "C", "prompt": 11800, "time": "1767225601.25", "first": "1767225500.0",
             "asked": ["<16 hex>", 1767225600250000000],
             "calls": [{"id": "toolu_x", "parent": "<16 hex>", "item": "C", "source": "prompt",
                        "scope": "item", "name": "bash", "start": "1767225602.5", "line": 12001,
                        "dispatch": [["wf-spec", "<16 hex>"], ["wf-impl", null]]}],
             "last": {"id": "msg-one", "span": "<16 hex>", "item": "C", "source": "prompt"},
             "turn": {"id": "msg-one", "span": "<16 hex>", "item": "C", "source": "prompt",
                      "scope": "item", "start": 1767225601250000000, "end": 1767225609000000000},
             "traces": {"C": {"start": 1767225501000000000, "end": 1767225609000000000,
                              "asks": [["<16 hex>", 1767225600250000000]]}},
             "stretch": {"C": 0}, "cwd": "/factory/wt/repo/core"}}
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
| `time` | the time of the last line before `offset` that has a valid `timestamp`, as decimal seconds in text (`R2.AC12`); it is also the time of the file's last line for "Sessions" |
| `first` | the time of the first line of the file that has a valid `timestamp`, as decimal seconds in text, or `null` (`R9.AC2`) |
| `asked` | the prompt hash and the prompt's time in nanoseconds of the last prompt that no response followed yet, or `null` (`R13`) |
| `calls` | the tool calls whose response is delivered and whose result was not read yet (`R3.AC7`, `R7.AC3`); at most 256, the oldest dropped first. Each keeps `dispatch`: a list with one `[agent, text hash or null]` per `herdr agent prompt` run of its command, in the order of the command, at most 16; empty when it runs none ("Dispatch links") |
| `last` | Claude Code only: the identifier, span identifier and item of the last delivered response, for a part of it that comes later (see "Claude Code responses") |
| `turn` | the open turn: its response identifier, `agent.turn` span identifier, item, source, scope, and start and end in integer nanoseconds so far; or `null` (`R8`) |
| `traces` | the open sessions: for each trace key (the item, or `""` for the round), the start and end in integer nanoseconds of the children sent so far, and the prompt hashes and times of `R13` (at most 64, the oldest dropped first) (`R9`) |
| `stretch` | for each trace key, the number of `agent.session` spans of this file already delivered in that trace (`R9.AC7`) |
| `cwd` | the folder the agent ran in: pi, the `cwd` of the `session` line; Claude Code, the `cwd` of the last line that has one; or `null` (`R13`, "Dispatch links") |

The state in `session` is the state of the reader at `offset`: reading from `offset` with it gives the same records as reading the file from its start. So a cycle reads only the bytes after `offset` (`R7.AC1`, `NFR6`), plus, while a Claude Code response is held, the lines of that response and those after it, again. The two exceptions are a few single lines read again with `seek` in `full` capture: the prompt at `prompt` and the line of a pending call at its `line`, for their texts.

The entry is saved with the `write_whole` of `otel-core-and-exporter` (through `save_cursors`), only after every request of the batch got a 2xx (`R7.AC4`). A file whose size is smaller than `offset` starts again at 0 with `generation` + 1 and an empty `session` (`R7.AC7`); as for the spool, that reset reaches the disk only with the first batch the collector accepts. A file whose size equals `offset` and that holds no Claude Code response is not opened in phase 2; the closing pass reads its entry.

**An entry of the first version.** A `session` object with exactly the ten fields that the first version writes (`kind`, `conversation`, `agent`, `model`, `provider`, `item`, `prompt`, `time`, `calls`, `last`), each valid as above, is completed, not set aside: `first` is set to the time of the first line with a valid `timestamp`, read once from offset 0 up to `offset` (`null` when none has one: the first line of a Claude Code file, `custom-title`, has no `timestamp`); `asked`, `turn` and `cwd` are `null`; `traces` and `stretch` are `{}`; each pending call without `scope` gets the scope of its item (`item` when it has one, else rule 2 or 4 of "Scope"), and `dispatch` = `[]`. The file goes on from its `offset`, so a factory whose `bin/` is updated with `scripts/factory-init.sh --update-scripts` while a round runs sends no span a second time (`R7.AC1`, `NFR5`). The spans that the first version sent before the update keep their first-version shape, and a tool call pending at the update keeps as parent the `agent.turn` the first version sent, which ends before it.

<!-- assumed: a tool call pending when the scripts are updated keeps its first-version parent, whose times are those of the response alone; dropping it would send it zero times, and its parent cannot be sent again (NFR5). This is the one case where a child of this feature may end after its parent: at most the calls of one turn per session file, once. -->

Any other `session` object that is not in the shape above (not an object, a missing or extra field, `kind` not `pi` or `claude`, a field of the wrong type, an offset in `prompt` or a call's `line` not a non-negative integer below `offset`, a time that is not a decimal text, a nanosecond time that is not a non-negative integer, a span identifier or hash not 16 lowercase hex, a `stretch` value that is not a non-negative integer) is not trusted: the file is read again from offset 0 with its `generation` and an empty `session`. Its spans keep their derived identifiers, so a backend sees the same spans again, as after a lost `cursors.json` (`R7.AC5`). `valid_cursors` of `otel-core-and-exporter` checks only `offset` and `generation`, so a bad `session` never sets aside the cursors of the other sources.

**The `tree` object.** `cursors.json` gets one more top-level key, beside `version` and `sources`, written in the same `write_whole` as the entries, so a batch and what it adds to the tree are saved together:

```json
"tree": {"final": false, "roots_sent": false,
         "extents": {"": [1767225400000000000, 1767226000000000000], "C": [1767225500000000000, 1767225900000000000]},
         "round": [1767225400000000000, 1767226000000000000],
         "dispatches": [["wf-spec", "<16 hex>", 1767225600000000000, 1767225601000000000, "<32 hex>", "<16 hex>"]]}
```

| Field | Meaning |
| --- | --- |
| `final` | a final export was asked for and has not delivered everything yet (`R11.AC3`) |
| `roots_sent` | the roots of `R10.AC1` and `R10.AC2` were delivered (`R10.AC8`) |
| `extents` | for each trace key, the earliest start and the latest end of every span delivered in that trace (`R10.AC5`) |
| `round` | the earliest start and the latest end of every span delivered in the round (`R10.AC6`) |
| `dispatches` | one entry per `herdr agent prompt` run of a tool call, so a call that prompts three agents takes three entries: the agent named, the hash of the text (or `null`), the start and the end of the `agent.tool_call` span in nanoseconds, its trace identifier and its span identifier (`R13`); at most 1024, the oldest dropped first |

`load_cursors` keeps unknown top-level keys, and `save_cursors` writes the whole dictionary, so the spool's entry and the session entries are unchanged by this key. A `tree` that is not in this shape is replaced by an empty one (`final` and `roots_sent` false, no extents, no dispatches); the cursors of the sources are kept.

<!-- assumed: the session entries and the tree share cursors.json with the spool's entry; otel-core-and-exporter's design says that later features add keys for their sources (source: otel-core-and-exporter design, "Where the script finds things"). One file keeps a batch, its cursor and its extents in one atomic write. -->

### Reading a session file

`read_session(path, entry, ctx)` reads complete lines from `offset` (a last line without `\n` is left for a later cycle, `R7.AC6`), parses each with `json.loads(text, parse_float=Decimal, parse_constant=_reject)`, the parser of `parse_line` of `otel-core-and-exporter`, and skips a line that is not UTF-8, not JSON, or not a JSON object, and a line with `NaN`, `Infinity` or `-Infinity` (`R7.AC6`). So a fraction is a `Decimal`, never a `float`, and the mapping of `otel-core-and-exporter` writes it as `doubleValue`. A field of the wrong type counts as absent; a line never raises an error. `ctx` holds what the cycle read once: the capture mode, the items of `board/STATUS.md`, the roles of `team.tsv`, the panes of `state/panes.tsv`, the round identifier, and the dispatches the cycle has found.

Numbers. A *count* (a token count, `durationMs`) is a JSON integer: an `int` that is not a `bool`. A *number* (a cost, a pi millisecond time) is a count or a `Decimal`, finite, through `_number` of `otel-core-and-exporter`, which drops `bool`, overflow and non-finite values.

Times. A pi `message.timestamp` is milliseconds as a JSON number; a `timestamp` of a line is ISO 8601 text such as `2026-01-01T00:00:01.250Z`. Both become seconds as `Decimal`, exact to the nanosecond:

- milliseconds: `Decimal(number) / 1000`;
- ISO text: it must match `(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d)(\.\d{1,9})?(Z|[+-]\d\d:\d\d)?` whole. The whole seconds are `int(datetime.fromisoformat(<date and time> + <offset>).timestamp())`, where `<offset>` is `+00:00` for `Z` or no offset; the fraction is `Decimal("0" + <fraction>)` and is added after. The fraction is split off before `fromisoformat` because Python 3.9 refuses a `Z` and any fraction of other than 3 or 6 digits.

A time that does not match, that `fromisoformat` refuses, or that is before 1970 is absent. A record's times are converted to integer nanoseconds with `_time_ns` of `otel-core-and-exporter` when the record is built (see "The records").

**pi lines** (`type`):

- `session` → `conversation` = its `id`, `cwd` = its `cwd` when it is a string.
- `session_info` with a `name` → `agent`.
- `model_change` → `model`, `provider`.
- `message`, `message.role` = `user` → the open turn is completed ("Turns"), then a prompt (see "Prompts").
- `message`, `message.role` = `assistant` → the open turn is completed, then a response, complete on its line: its `gen_ai.chat` record now (`R2.AC1`), its turn opens, and each `toolCall` part becomes a pending call.
- `message`, `message.role` = `toolResult` → the result of the pending call whose `id` equals its `toolCallId`: its `agent.tool_call` record now (`R3.AC1`), and the open turn grows to it; a result without a pending call is ignored. It also clears `prompt`.
- `compaction` → an `agent.compaction` record.

**Claude Code lines** (`type`), skipping every line whose `isSidechain` is `true` (a sub-agent's line in an older file, out of scope):

- any line with `sessionId` → `conversation`; with `agentName` → `agent`; with a string `cwd` → `cwd`.
- `assistant` whose `message.model` does not start with `<` → a part of a response (see "Claude Code responses"). Two parts belong to the same response only when both have a `message.id` that is a non-empty string and the two are equal. A part without one is a response of its own: the next `assistant` line, whatever its `message.id`, is a line of another response.
- `user` whose content has a `tool_result` part → for each such part, the result of the pending call whose `id` equals its `tool_use_id`. A line that is both text and `tool_result` counts as results only.
- `user` whose content is text: a string, or a list of parts of which none is a `tool_result` and at least one is `text` → the held response is completed, the open turn is completed, then a prompt.
- `system` with `subtype` = `compact_boundary` → an `agent.compaction` record.

Every line with a valid `timestamp` sets `time` after it is handled, and sets `first` when `first` is `null`.

### Claude Code responses (`R2.AC1`, `R2.AC5`, `R2.AC12`, `R2.AC13`)

Claude Code writes a response over several `assistant` lines, one per part, each with the same `message.id` and `usage`. On the machine where the first version was written, 917 of 30643 Claude Code responses had `tool_result` lines between their parts: the CLI runs a tool as soon as its `tool_use` part is written, while the model still writes the next part.

So a response is *held* from its first line until one of these follows it:

1. a line of another response (an `assistant` line with another `message.id`);
2. a prompt;
3. the end of the file, when the file's modification time is 60 seconds or more in the past (`os.stat().st_mtime` against `time.time()`), or when the reader is *forced*: in the closing pass ("Sessions").

A tool result does not end it: its call becomes a span when the response is complete. The `system` lines that Claude Code writes after a turn do not end it either (`R2.AC13`).

<!-- assumed: a tool_result does not complete a Claude Code response, because parts of the same response follow tool results (917 of 30643 responses checked). R2.AC13 asks to hold a response while no prompt, no tool result and no line of another response follows it; it does not ask to release it at a tool result, and R2.AC1 asks for one span per complete response. -->

When its first line is read, the reader completes the open turn of the response before it ("Turns"), then notes a *checkpoint*: the offset of that line and a copy of the state. The start time of the response is `time` at that moment, the time of the line before it, or the time of its own first line when no line before it had one (`R2.AC12`).

<!-- assumed: "the time of the session line before its first line" is the time of the last line before it that has a valid timestamp; Claude Code writes lines without one (such as `last-prompt` and `ai-title`), and they are skipped (source: R2.AC12, local session files). --> Each later part adds its `tool_use` parts to the response and, in `full` capture, appends its `thinking` and `text` parts to the response's thinking and completion texts, in the order of the lines (`R6.AC2`). When the response is complete:

- its `gen_ai.chat` record takes the `usage` and `message.model` of its last line, so its tokens count once (`R2.AC5`), and the time of its last line as end time (`R2.AC12`);
- its turn opens ("Turns"); the results read while it was held give their `agent.tool_call` records, and the turn grows to each; its other calls become pending;
- `last` is set to it.

If the end of the file comes while a response is held, the file changed less than 60 seconds ago and the reader is not forced, the records made since the checkpoint are dropped, and the cursor entry is the checkpoint: its offset and its state. The next cycle reads the response again from its first line and makes the same records.

A line of the response named by `last`, read after it was delivered (a part written after 60 seconds of silence, such as the `tool_use` of a long file the model was still writing), adds its `tool_use` parts as pending calls with the span and item of `last`, when the open turn is still that response's turn. When that turn is no longer open, the parts are ignored. Their usage, text and thinking are ignored in both cases: the response is delivered once and its tokens count once (`R2.AC5`, `R7.AC1`).

### Turns (`R8`)

When a response is complete, its turn *opens*: the state's `turn` takes the response identifier, its `agent.turn` span identifier, its item, source and scope, and the start and end of its `gen_ai.chat` record in nanoseconds (after the rules of "Times of a record"). Each `agent.tool_call` record whose `parent_span_id` is that span identifier lowers `turn.start` to its start when earlier, and raises `turn.end` to its end when later. So when the turn completes, its start is the earliest start and its end the latest end of its children (`R8.AC4`).

The open turn is *completed* when one of these comes, as the requirements define it:

1. a prompt line, or the first line of another response, in the same file: before the line is handled (pi) or before the held response is replaced (Claude Code);
2. the closing pass of its file, when the file has ended or the cycle is final.

Completing a turn:

- makes its `agent.turn` record ("The records") with the times of `turn` (`R8.AC1`, `R8.AC4`);
- removes from `calls` every pending call whose `parent` is the turn's span identifier: a call without a result when its turn completes gets no span, and a result read later for it finds no pending call and is ignored, so no tool call ever ends after its turn (`R8.AC5`, `R10.AC9`);
- adds the turn to the open session of its trace (see "Sessions");
- sets `turn` to `null`.

<!-- assumed: a tool call whose result comes after its turn completed is dropped. R3.AC1 asks for a span per result read and R8.AC5 for the turn without the call; a later span would sit outside its parent, which R10.AC9 forbids. In the agent CLIs a result follows its call before the next prompt or response; an interrupted call gets a result line from the CLI. -->

While no turn is completed, no `agent.turn` record exists for it (`R8.AC2`). A turn completed by a line of its own file is delivered with the batch that holds that line, and the state saved with the batch has the next turn open, or none.

### Sessions (`R9`)

The open sessions of a file are the entries of `traces`. Each `agent.turn` and `agent.compaction` record made from the file opens the entry of its trace key (the item, or `""`) when there is none, and widens its start and end to the record's times, so an `agent.session` span holds its children's times (`R9.AC4`). Its parent identifier is the session identifier of that key and of `stretch[key]` (`R9.AC3`, "Identifiers").

**When a session file has ended.** After phase 2, the closing pass builds an index from the cursor entries of the files that `session_files` found in this cycle: for each, its `agent`, `first` and `time`. A file *has ended* when another file of the index has the same `agent`, not `null`, and a `first` later than this file's `time` (`R9.AC1`, `R9.AC2`). A file whose `agent` is `null`, or whose `time` is `null`, ends only in a final cycle. A file ends again, after its sessions were delivered, only by the same rule or in a final cycle.

<!-- assumed: Claude Code's /clear and pi's /new start a new session file of the same agent (the factory names its sessions, so `agentName` or `session_info.name` is on the new file). Not checked on a /clear of this round yet: the board of item A lists it under "Premises not confirmed". Without it a session ends only in the final export, which the requirements accept. -->

**The closing pass**, phase 3, takes each file that has ended and has something open (`turn`, an entry of `traces`, or an offset before the end of the file), and, in a final cycle, every file of the index that has something open. For each such file, in the order of `sorted()` on the paths:

1. it reads the file from its cursor with the reader *forced*, so a held Claude Code response completes at the end of the file whatever its modification time, and the turns completed by those lines are made;
2. it completes the open turn;
3. it makes one `agent.session` record per entry of `traces` ("The records"), with the links of "Dispatch links";
4. it sends the records of steps 1 to 3 in one request, or in batches as "Batches" says;
5. after every 2xx, it saves the file's entry: the offset of step 1, `turn` = `null`, `traces` = `{}`, the pending calls of the completed turn removed, and `stretch[key]` + 1 for each key sent.

A turn or a compaction read after its trace's session was delivered opens a new entry under the next `stretch`, so its parent is a new `agent.session` span with another identifier, sent when the file ends again (`R9.AC7`). A failure in step 4 stops the cycle and saves nothing, so the next cycle makes the same records with the same identifiers (`R7.AC4`).

The dispatches of the files read in step 1 are added to `ctx` before step 3 of any file, so a session closed in this pass can link to a call read in the same pass: the pass runs step 1 for every file it closes, then steps 2 to 5.

### The roots and the final export (`R10`, `R11`)

**`--final`** is a mode of `parse_args`, like `--once`: it takes no `--interval` and no `--sample-interval`, and given with another mode it is a usage error, status 2 (`R11.AC4`). While telemetry is disabled, `run` returns 0 before it, as for `--once` (`R11.AC2`). Otherwise it runs `export_pass(cfg, final=True)`, and exits 0 when the cycle delivered everything and 1 otherwise, with the message of `--once` (`R11.AC6`).

**Phase 4, the roots**, runs in a final cycle after phase 3, when `tree.roots_sent` is false:

- one `factory.item` record for each non-empty key of `tree.extents`, whose times are that key's extent (`R10.AC1`, `R10.AC5`);
- one `factory.round` record in the trace of the round, whose times are `tree.round`, or the time of the cycle as both start and end when nothing was ever delivered (`R10.AC2`, `R10.AC6`).

After every request got a 2xx, `tree.roots_sent` and `tree.final` are saved as `true` and `false`. A final cycle with `roots_sent` already `true` runs phases 1 to 3 and clears `final` after them (`R10.AC8`).

**Extents.** After each request of phases 1 to 3 got a 2xx, every span it carried widens `tree.extents[key]` and `tree.round`, and the tree is saved with the cursor entry of the batch. Spool spans count, with their own item (`R10.AC5`). The extents of a batch sent again after a failure are the same, since its spans keep their times.

**`bin/close.py`.** `close_telemetry` runs `[program, "--final"]` where it ran `[program, "--once"]`, with the same timeout and the same message on failure, which already says that `bin/telemetry.py --once` sends the rest: by the carry-over of `tree.final`, it does (`R11.AC5`, `R11.AC3`).

### Spool spans (`R10.AC4`, `R12`)

`_export_spool` changes two things in each span record before `to_span`:

- a record without a `parent_span_id` field gets the root of its trace as parent: `factory_item_span_id(item)` when it names an item, `round_span_id` when it names none (`R10.AC4`). A record whose `parent_span_id` is not 16 lowercase hex keeps no parent, as the criterion of `otel-core-and-exporter` on given identifiers and its check `c_R3_AC8` of `tests/telemetry.test.sh` require: a spool line with a broken parent is a broken record, and no script of the factory writes one;
- its attributes get `factory.scope`: `item` when it names an item, `round` when it names none (`R12.AC2`, `R12.AC5`).

<!-- assumed: "has no parent span identifier" (R10.AC4) is a record without a `parent_span_id` field. An invalid one is dropped by otel-core-and-exporter, whose check asserts that the span then arrives without `parentSpanId`; giving it a root would break that approved proof, for a record no script writes. -->

### Scope (`R12`)

The scope of a span of a session is decided when its response is complete, and kept in `turn`, in each pending call and in the records:

1. `item` when the record is in the trace of an item (`R12.AC2`);
2. otherwise `integration` when the role of the session's agent in `team.tsv` is `tester` (`R12.AC3`);
3. otherwise, for the `gen_ai.chat`, `agent.turn` and `agent.tool_call` records of a turn, `integration` when the worktree names of its tool calls (the matches of `WORKTREE_PATH`, already read for `R4.AC4`) hold `_integration` (`R12.AC4`);
4. otherwise `round` (`R12.AC5`).

An `agent.session` and an `agent.compaction` take rules 1, 2 and 4. `factory.item` is `item` and `factory.round` is `round`.

### Dispatch links (`R13`)

A prompt is matched to a dispatch by its agent and its time, the text serving only to choose between two dispatches (`R13.AC2`, as revised after the third round of round 0).

**Reading a command.** When a response is complete and its item is chosen, each of its tool calls whose arguments are an object with a string `command` is read:

1. *Here-documents are removed.* The command is read line by line; a line that holds `<<` (but not `<<<`, a here-string, which opens nothing) followed by a word (with or without `-`, and with the word in single or double quotes or bare) opens a here-document, and the lines after it up to the line that equals the word (after removing leading tabs for `<<-`) are dropped. The rest of the command, the lines after the closing word included, is read.
2. *Tokens.* `shlex.shlex(rest, posix=True, punctuation_chars="();<>|&\n")` with `whitespace = " \t\r"` and `whitespace_split = True`: an unquoted line end is a token of its own, so it ends a simple command as `;` does, and a line end inside quotes stays in its word. A `ValueError`, such as an unclosed quote, gives no dispatch.
3. *The herdr runs.* Each run of tokens `herdr agent prompt`, where the first token is `herdr` or ends with `/herdr`, is followed by its words up to the next punctuation token: tokens that start with `-` are skipped, the first other token is the agent, the second is the text. Both are expanded (below). Every run of the command is read, so a command that prompts several agents gives one dispatch for each. An agent word that cannot be expanded gives no dispatch for that run; a text that cannot be expanded gives a dispatch with no hash.

The pending call keeps `dispatch`, the list of its runs in command order, each `[agent, sha256(expanded text .strip())[:16]]` or `[agent, null]`, at most 16 (a command that names more keeps its first 16). When its result is read and its `agent.tool_call` record is made, each entry gives one tuple: its agent, its hash, the start and the end of that record in nanoseconds, its trace identifier and its span identifier, the last four shared by every entry of the call. They are added to `ctx` and, once the batch that holds the record is delivered, to `tree.dispatches`. So two workers prompted by one command each link to that one tool call (`R13.AC1`, `R13.AC2`).

**Expanding a word**, for the agent and for the hash that chooses between two dispatches. The orchestrator writes a dispatch with variables inside the double quotes (`B=$PWD`, then, on the next line, `herdr agent prompt wf-spec "Item A: read $B/PLAN.md"`), and the receiving CLI stores the text the shell expanded. Before the herdr run, the reader walks the simple commands of the same command, in order, and keeps a table of variables:

- `PWD` starts as the folder the call ran in: in Claude Code, the `cwd` of the line that holds the call's `tool_use` part, which the held response keeps with each of its calls (Claude Code writes `cwd` on every line, and it changes within a file); in pi, the `cwd` of the `session` line;
- a simple command `cd <dir>` with one word sets `PWD` to `os.path.normpath(os.path.join(PWD, <dir>))`, after expanding `<dir>`; `cd` with no word, `-` or more than one word makes `PWD` unknown;
- a simple command made of assignments `NAME=value`, or `export NAME=value …`, sets each `NAME` to its value, expanded with the table as it stands.

A word is expanded by replacing each `$NAME` and `${NAME}` (`NAME` matching `[A-Za-z_][A-Za-z0-9_]*`) with its value in the table. The tokens of `shlex` in POSIX mode have their quotes removed, so a word that was single-quoted cannot be told from a double-quoted one: a `$` that the shell left alone in single quotes is expanded too, and such a text gives no link unless the receiving prompt holds the same expansion. A word that names a variable not in the table, or that still holds `$` or a backquote after the replacement, cannot be expanded. No environment variable of the export cycle is read: only the command line and the `cwd` of the session.

**A prompt that was sent.** Each prompt sets `asked` to `sha256(text.strip())[:16]` and the prompt's time in nanoseconds, but a Claude Code `user` line whose `isCompactSummary` is `true`: it is the summary the CLI writes after a compaction, so it sets no `asked` (it is still a prompt for turns and items). The first response after it, when complete, moves `asked` into the `asks` of the open session of its trace, and clears it. A response that has no `asked` adds nothing.

**The links.** When the closing pass makes an `agent.session` record, each entry `[hash, time]` of its `asks` is matched against the dispatches of `ctx` and `tree.dispatches`: those whose agent equals the session's `agent` and whose start is not later and whose end is not earlier than `time`. One such dispatch gives the link; of several, the one whose hash equals `hash` when exactly one does, and otherwise the one with the latest start (`R13.AC1`, `R13.AC2`). The link is its trace identifier and span identifier. The links of a session are its matches, each span identifier once, in the order of the asks (`R13.AC3`). An ask without a match gives no link (`R13.AC4`). A session whose `agent` is `null` gets no link.

<!-- assumed: `herdr agent prompt` returns after the receiving CLI has the text, so the prompt's line falls between the call's `tool_use` line and its result line; round 0 measured 26 of 29 delivered dispatches inside that window, the other 3 written 1.3 to 8.9 seconds after the result (no link). The text hash stays for the case of two dispatches to one agent at once: it chooses the one whose expanded text equals the prompt. -->

### Prompts and the item of a response (`R4`)

`ctx.items` is read from `board/STATUS.md` once per cycle: the rows of the table under `## Items`, by the rule of `scripts/approve.sh`. For each row (`|` cells, the header and `---` rows skipped):

- *id*: the second cell, without `` ` ``, `*` and blanks, kept only when it is made of `[A-Za-z0-9._-]`;
- *worktree name*: the run of `[A-Za-z0-9._-]` that the third cell starts with, without `` ` `` and `*`;
- *holders*: every run of `[A-Za-z0-9._-]` in the fifth cell, without `` ` `` and `*`.

A missing file, or no `## Items` table, gives no item (`R4.AC8`).

The text of a prompt is its string, or its `text` parts joined with `\n`. It is read for the item and for its hash in both capture modes; it is exported only in `full` (`R6.AC1`). A prompt:

1. names item `<id>` when the text matches `^\s*Item ([A-Za-z0-9._-]+):` and `<id>` is an item (`R4.AC1`);
2. otherwise, for each id of `ctx.items`, the reader looks for `board/<id>-` not preceded by a letter, digit, `.`, `_` or `-`; the prompt names that item when exactly one id is found (`R4.AC2`);
3. otherwise names none.

A prompt that names an item sets `item`; one that names none leaves it (`R4.AC3`). Every prompt sets `prompt` to its offset. A response takes `prompt` at its first line and clears it; a tool result clears it too, so only a response that follows its prompt directly carries the prompt's text (`R6.AC2`).

When a response is complete, its item and the rule that chose it are, in this order:

1. `item`, the sticky item at its start, when it is still an item of `ctx.items` of this cycle: source `prompt` (`R4.AC1` to `R4.AC3`). A sticky item that is no longer in the table is passed over;
2. the paths of its tool calls: each match of `(?<![A-Za-z0-9._-])wt/[A-Za-z0-9._-]+/([A-Za-z0-9._-]+)` in the JSON text of each call's arguments gives a worktree name; when the names match the worktree name of exactly one item, that item, source `path` (`R4.AC4`);
3. the agent of the session, when it is a holder of exactly one item: that item, source `holder` (`R4.AC5`);
4. none: the trace of the round (`R4.AC6`).

A compaction takes rules 1, 3 and 4 at its line (`R4.AC9`). The turn, the `gen_ai.chat` record and the pending calls of a response share its item and source, so its spans are in one trace (`R3.AC2`, `R8.AC3`).

The phase of an item is no longer read: `factory.item.phase` on the spans of a session belongs to the revision `phase-history-and-board-events` of `factory-metrics-and-lifecycle` (requirements, Out Of Scope).

### The records

Each record is the dict that `_check_record` of `otel-core-and-exporter` returns for a valid span line, built directly, with every key that `to_span` reads: `kind: "span"`, `name`, `item` (`None` for the round), `start` and `end` as integer nanoseconds, `span_id`, `parent_span_id` (`None` only for the roots), `status` (`"error"` or `None`), `status_message` (`None`), `attrs` (a dict), `content` (a dict, empty in `metadata` capture), and `links` (a list, possibly empty). `to_span(rec, 0, generation, cfg)` maps it; its `offset` argument is never used, because every record of a session has its `span_id`.

Times of a record. The reader keeps times as `Decimal` seconds and converts each with `_time_ns` when it builds the record, so `startTimeUnixNano` is `1764843000500000000`, never `1764843000.5`. A start or end that is absent takes the other one; when both are absent, they take `time` of the state; when that is absent too, the record is not made, and the reader's state moves on as if it had been (its calls still become pending, the cursor still passes the line), so such a line never jams the file. A start after its end is set to the end. `_time_ns` refuses negative times, so no record has a time before 1970. The `agent.turn`, `agent.session`, `factory.item` and `factory.round` records take the nanosecond times their state holds.

Numbers of a record. Each token attribute is a count, else 0, so it is an `int` and maps to `intValue` (`R2.AC4`). `factory.cost.estimated_usd` is a number converted with `Decimal(value)`, so an integer cost such as `0` or `2` maps to `doubleValue` too (`R2.AC6`); a cost that is not a number gives no attribute.

**Identifiers** (`R7.AC5`, `R9.AC8`), each `sha(text, 16)` of `scripts/telemetry.py`: the first 16 hex characters of a SHA-256 of the text encoded as UTF-8 with `surrogatepass` (an item of a spool record may hold a lone surrogate, which strict UTF-8 refuses), with the zero rule of `otel-core-and-exporter` (an all-zero value has its last character replaced with `1`); the test's formulas encode the same way:

- `session` is `<kind>/<the file name without .jsonl>`, such as `pi/2026-01-01T00-00-00-000Z_s-one`;
- `agent.turn`: `sha256("agent.turn\0" + session + "\0" + response_id)`, where `response_id` is the pi line's `id`, or the Claude Code `message.id`; when it has none, `"@" + generation + ":" + offset` of its first line. This is the identifier of the first version's response span, so a tool call's parent does not change;
- `gen_ai.chat`: `sha256("gen_ai.chat\0" + session + "\0" + response_id)`;
- `agent.tool_call`: `sha256("agent.tool_call\0" + session + "\0" + call_id)`, `call_id` being the `id` of the `toolCall` or `tool_use` part;
- `agent.compaction`: `sha256("agent.compaction\0" + session + "\0" + entry_id)`, `entry_id` being the pi line's `id` or the Claude Code `uuid`, else `"@" + generation + ":" + offset`;
- `agent.session`: `sha256("agent.session\0" + session + "\0" + key + "\0" + str(stretch))`, where `key` is the item or `""` and `stretch` the decimal number of `stretch[key]`;
- `factory.item`: `factory_item_span_id(item) = sha256("factory.item\0" + round_id + "\0" + item)`;
- `factory.round`, the target of every link to the round: `round_span_id = sha256("round.span\0" + round_id)`, the identifier of the first version (`R5.AC2`, `R10.AC2`).

The trace identifier is the `trace_id(round_id, item)` of `otel-core-and-exporter`, through the record's `item`.

**`gen_ai.chat`** (`R2`), child of its `agent.turn` (`R8.AC3`):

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

**`agent.turn`** (`R8`): parent, the `agent.session` of its trace and stretch (`R9.AC3`); times, those of `turn` (`R8.AC4`); attributes `gen_ai.conversation.id` when `conversation` is known (`R8.AC6`), the agent, item and scope attributes below, and no token or cost attribute (`R8.AC7`); links, as `R5` says. No content.

**`agent.tool_call`** (`R3`): parent, the `agent.turn` of its response (`parent_span_id` = the turn's span identifier, same `item`, `R3.AC2`); `gen_ai.operation.name` = `execute_tool`, `gen_ai.tool.name`, `gen_ai.tool.call.id` (`R3.AC3`); `status` = `error` when the pi result's `isError` or the Claude Code part's `is_error` is `true`, else no status (`R3.AC6`). Times: pi, end = the result's `message.timestamp`, else the time of the result's line, and start = end − `durationMs`, where a `durationMs` that is absent, not a count or negative counts as 0 and a start below 0 is 0 (`R3.AC4`); Claude Code, start = the time of the line of the `tool_use` part, end = the time of the line of the result (`R3.AC5`).

**`agent.compaction`** (`R2.AC14`): parent, the `agent.session` of its trace and stretch (`R9.AC3`); start and end = the time of its line; the agent, item and scope attributes; for pi, the four token attributes and the cost from its `usage` when it has one. A Claude Code compaction has no token attribute.

**`agent.session`** (`R9`): parent, `factory_item_span_id(key)`, or `round_span_id` for the key `""` (`R10.AC3`); times, those of its entry of `traces` (`R9.AC4`); attributes `gen_ai.conversation.id` when known (`R9.AC5`), `factory.item.id` = the key when it is an item (`R9.AC6`), the agent attributes and the scope; links, as "Dispatch links" says. No content.

**`factory.item`** (`R10`): no parent; `item` = the key; times, its extent; attributes `factory.item.id` (`R10.AC7`) and `factory.scope` = `item`; one link `{"trace_id": trace_id(round_id, None), "span_id": round_span_id}` (`R10.AC11`).

**`factory.round`** (`R10`): no parent; `item` = `None`; span identifier `round_span_id`; times, `tree.round`; attribute `factory.scope` = `round`; no link.

Agent attributes, on every span of a session (`R2.AC7` to `R2.AC10`): `agent.kind` (`pi` or `claude`); `agent.name` and `gen_ai.agent.name` when `agent` is known; `agent.role`, the second column of its row of `team.tsv`, read as `scripts/agents.py#load_team` reads it (a row that starts with `#off ` counts, other `#` lines do not); `agent.pane`, the second column of its row of `state/panes.tsv`.

Item attributes, on the `agent.turn`, `gen_ai.chat`, `agent.tool_call` and `agent.compaction` spans in the trace of an item (`R4.AC7`): `factory.item.id` and `factory.item.source`. A span in the trace of the round has neither.

Scope attribute, on every record of this feature: `factory.scope`, as "Scope" says (`R12.AC1`).

Links (`R5`): an `agent.turn` span in the trace of an item has `links` = `[{"trace_id": trace_id(round_id, None), "span_id": round_span_id}]`; one in the trace of the round has none.

**Content**, only in `full` capture (`R6.AC2`, `R6.AC3`), under `content` so that `otel-core-and-exporter` cleans each text (secrets, 64 KB cut, `truncated`, `R6.AC4`, `R6.AC5`):

| Span | Attribute | Text |
| --- | --- | --- |
| `gen_ai.chat` | `factory.prompt` | the prompt at `prompt` when the response starts, read again with `seek` when it was read in an earlier cycle |
| `gen_ai.chat` | `factory.thinking` | its `thinking` parts, joined with `\n` |
| `gen_ai.chat` | `factory.completion` | its `text` parts, joined with `\n` |
| `agent.tool_call` | `gen_ai.tool.call.arguments` | the call's `arguments` (pi) or `input` (Claude Code) as compact JSON text |
| `agent.tool_call` | `gen_ai.tool.call.result` | the result's text: its string, or its `text` parts joined with `\n` |

An empty text gives no attribute. A text read again with `seek` is used only when the line at that offset can be read, is a complete line, parses as above, and is still that prompt or that call; otherwise the text is absent, and the span is exported without it. In `metadata` capture no record gets `content`, and the reader does not keep the texts of thinking, completions or results; it reads the arguments of a call only to find worktree names and dispatches, and keeps none of their text: a dispatch keeps a hash (`R6.AC1`, `NFR4`). No path of a tool call reaches any other attribute (`R6.AC6`).

<!-- assumed: the texts use factory.prompt, factory.thinking and factory.completion, because the OpenTelemetry semantic conventions carry messages as structured gen_ai.input.messages and gen_ai.output.messages, not as one text each; gen_ai.tool.call.arguments and gen_ai.tool.call.result are the conventions' own names. -->

### Changes to the mapping of `otel-core-and-exporter`

- A span record may carry `links`: a list of objects with `trace_id` (32 lowercase hex) and `span_id` (16 lowercase hex), not all zero. `to_span` writes them as OTLP `links: [{"traceId", "spanId"}]`, and writes no `links` key when the list is absent or empty; an invalid entry is dropped (first version, unchanged).
- The records of a session are handed to `to_span` directly, not read from the spool, so they do not pass `_check_record`.
- The two changes of "Spool spans".

### Batches (`R7`)

The records of one session file are sent in batches of at most 500 records, or fewer when the texts of their `content`, each counted at no more than 65536 bytes, reach 4 MiB, and always at least one record. A batch ends only at a line after which no Claude Code response is held, so the cursor saved after it is that line's end and the state there. When a batch reaches its limit while a Claude Code response is held, it is cut at the checkpoint of that response: the records made before the checkpoint are sent, the cursor saved is the checkpoint's offset and state, and the next batch starts by reading the response again from its first line. The checkpoint is noted after the open turn was completed, so a turn completed by the first line of a response is sent before the cut. After every request of a batch got a 2xx, the file's entry and the tree are saved; on a failure the cycle stops and they stay (`R7.AC4`). With nothing to send, the entry is still saved when it changed. The closing pass of a file sends its records in the same batches, and saves the entry after its last one.

### Test harness

- `tests/sessions.test.sh` keeps its form: one function per criterion, a selector (`bash tests/sessions.test.sh R8.AC4`), the marker `(agent-session-tracing <criterion>)` on each check, a closing line `ok    criterion holds (agent-session-tracing <criterion>)` printed only when the criterion's checks ran and none failed, and, run whole, a last check `every criterion of agent-session-tracing holds (96)`.
- Its helpers gain `final` (one run of `--final`, as `once` runs `--once`), `named <span name>` over the received spans, and the identifier formulas of "Identifiers" in its Python prelude, computed with `hashlib`.
- Environment: every `OTEL_*`, `FACTORY_OTEL_CAPTURE`, `CLAUDE_CONFIG_DIR`, `HERDR_*` and proxy variable unset, `no_proxy=127.0.0.1`. Each run of `$F/bin/telemetry.py` gets `HOME=$SCRATCH/home`, so no session of the person who runs the tests is ever read (`C4`).
- Session files are written by the test from short made-up lines, with literal times. A response held for 60 seconds is released by appending a prompt line, by setting the file's modification time 61 seconds back with `os.utime`, or by `--final`: no check waits for the clock.
- `tests/telemetry-round.test.sh` (`otel-docs-and-integration-tests`) runs `bin/close.py`, now with `--final`; its checks of `agent.turn` keep their meaning. `tests/formats.test.sh` R5.AC1 counts `agent.turn` spans after `--once`: its response is followed by a prompt, so its turn completes in that cycle. Both files are run by the tasks that change their inputs.
- `tests/telemetry.test.sh` (`otel-core-and-exporter`): `c_R5_AC2` and `c_R5_AC5` compare the exact attribute list of a spool span, which now carries `factory.scope`. They compare the attributes without `factory.scope` with the record's, and check `factory.scope` apart. This is the reading of its `R5.AC2` ("arrives with the same … attributes"): the record's attributes, plus the scope that this revision adds. `c_R3_AC8` is unchanged.
- `tests/hooks.test.sh` (`script-event-hooks`): `bin/close.py` now runs `--final`, whose phase 4 sends `factory.round` and `factory.item`. `c_R2_AC1` counts and names only the spans of spool records (the exported span of a record, as that feature reads it), leaving the two roots out; the stand-in `bin/telemetry.py` of `c_R9_AC8` acts on `--final` as it acted on `--once`, so the bound of `bin/close.py` is still tested.

## Options Considered

1. **Chosen: a turn per response and one session per file and trace, each sent when its end is known, with derived parent identifiers.** Children reach the backend as soon as they are complete, and the tree is whole when the parents arrive; no span is ever sent twice to fix its end.
2. **A turn for every response after one prompt** (an `invoke_agent` span, as in the conventions for agents). Rejected: the requirements define the turn as one response and its tool calls (audit TEL-01), and a prompt's turn can last hours, so its span would wait as long as a session.
3. **Send each parent early with the end known so far, and send it again when it grows.** Rejected: OTLP has no update; a backend stores two spans with one identifier, and every sum over spans counts the parent twice.
4. **End an `agent.session` after a time of silence.** Rejected: an agent waits for a review or a decision for hours, the file unchanged, and its session would split into one span per dispatch, so "one per session file and trace" would not hold; a silence threshold also guesses at how long a tool may run. A newer file of the same agent is the end that the CLIs mark.
5. **Keep the extents, the dispatches and the final flag in a file of their own.** Rejected: a batch, its cursor and what it adds to the tree must reach the disk together, or a crash between two writes loses an extent or a dispatch; `cursors.json` is already written whole after each batch.
6. **Read every session file from its start at each cycle, and remember only what was sent.** Rejected (first version): a round's session files reach tens of megabytes each, and the daemon runs a cycle every 5 seconds (`NFR6`).
7. **Give a spool span with a broken `parent_span_id` a root too.** Rejected: the approved check `c_R3_AC8` of `otel-core-and-exporter` (`tests/telemetry.test.sh`) asserts that such a span arrives without a parent, and no script writes one.

## Simplicity And Elegance Review

- The reader keeps its shape: the new state is three small fields (`turn`, `traces`, `stretch`) and two for links (`asked`, `first`); the closing pass reuses the reader, forced, so a held response is completed by the same code that completes it at 60 seconds.
- Every parent identifier is a pure function of what the child already knows, so no child waits for its parent and no lookup table of sent spans grows with the round.
- One flag, `tree.final`, gives the carry-over of a failed final export: the next cycle is final because the flag is still set.
- Not added: a span per prompt, a parent for logs, a sweep of the session files of agents that are gone, an update of a span already sent.

## Failure Modes And Tradeoffs

- **Parents arrive late.** While the round runs, `agent.session` spans wait for a newer file of their agent, and the roots for the final export: a backend shows children whose parent is missing until then. Accepted by the requirements (Out Of Scope).
- **A round that is never closed** leaves its sessions and roots unsent; `bin/telemetry.py --final` sends them at any time.
- **A session file of an unnamed agent** ends only in the final export.
- **A tool call whose result comes after its turn completed** gets no span (see "Turns").
- **A tool call that never gets a result** (an agent killed mid-call): its turn completes without it at the next prompt or response, or in the closing pass, and it gets no span (`R8.AC5`).
- **A Claude Code response that pauses 60 seconds**: delivered early, its turn opens; its later parts add their tool calls to the open turn, and their tokens and texts are not exported again.
- **A file deleted while it has an open turn or session**: `session_files` no longer finds it, so the closing pass never closes it; its children stay without their parent.
- **A `herdr agent prompt` option with a separate value** (`--timeout 5`) would be read as the agent: the dispatch matches no session and gives no link. The factory's roles use no such option.
- **A dispatched text that reaches the worker after `herdr` returned**: no link (3 of 29 in round 0's sample).
- **A prompt typed into a worker while a dispatch to it runs** (the operator, or another tool) is linked to that dispatch: the time rule cannot tell them apart, and the text chooses only between two dispatches. A typed prompt outside every dispatch window gets no link (`R13.AC4`).
- **A `<<` inside a quoted dispatch text** is read as a here-document that is not there, and the lines after it are dropped; when the text goes on to the next line, the unclosed quote that is left gives no dispatch for the call. None of the 46 calls of round 0's sample has one.
- **A text that cannot be expanded** (`$HOME`, a variable of an earlier command, a command substitution or a backquote): the dispatch still links by time; only the choice between two simultaneous dispatches falls back to the later one.
- **A Claude Code prompt absorbed while the agent is busy**: Claude Code writes a `queue-operation` line and an `attachment` of type `queued_command`, and no `user` line. It is not a prompt by the definition of the requirements, so it names no item (`R4.AC1`), completes no turn and gives no link (`R13`): the work it starts stays in the trace of the last prompt that named an item until the next prompt (round 0, finding 0.3). Counting it as a prompt changes that definition; the board of item A proposes it for the revision `tool-call-diagnostics` of this feature.
- **A factory updated while a round runs** (`scripts/factory-init.sh --update-scripts`): its session files go on from their cursors ("An entry of the first version"); a tool call pending at the update keeps its first-version parent.
- **More than 1024 dispatches** in a round: the oldest are dropped, and a session closed after that cannot link to them.
- **`cursors.json` lost or set aside**: every file is read again from its start; spans keep their identifiers, `stretch` starts again at 0, and the extents and dispatches start empty, so the roots of a final export after that cover only what was sent again.
- **The first export of a factory that has worked for hours**: every session file is read from its start, in batches.
- **One request per session file with new lines**, and one per file in the closing pass.
- **Paths in prompts and tool texts**: in `full` capture, `clean` of `otel-core-and-exporter` replaces the factory path and `HOME`; other paths stay.
- **Claude Code's `isSidechain` lines**: skipped, as sub-agent work, which is out of scope.
- **A line whose span has no time at all**: no span is made for it, and the cursor passes it.
- **A cursor entry whose `session` object is damaged**: the file is read again from its start; the backend receives its spans a second time, with the same identifiers.
- **A Claude Code meta prompt** (`isMeta`): a prompt by the requirements' definition, so it completes the turn before it.

## Verification Plan

Every criterion is proven by `tests/sessions.test.sh` through the commands a user runs (`$F/bin/telemetry.py --once`, `--final` or `--daemon`, and `$F/bin/close.py` of a scratch factory), against `tests/mock-collector.py`, and read where a user would see it: the spans that the collector received. Nothing imports `scripts/telemetry.py`; every Python run uses `-B`. The expected values come from the test: marker texts, numbers and times it wrote into the session lines, identifiers computed again in the test from the formulas of "Identifiers" and of `otel-core-and-exporter`, and invariants checked over the received spans.

The file runs under the default `PATH` and under `PATH=/usr/bin:/bin:/usr/sbin:/sbin` (`NFR1`), and `tests/lint.sh` checks it. `tests/telemetry.test.sh`, `tests/hooks.test.sh`, `tests/lifecycle.test.sh`, `tests/formats.test.sh` and `tests/telemetry-round.test.sh` read spool spans or session spans, so the tasks that change the spool mapping or `bin/close.py` run them. The end-to-end proof is `tests/run.sh`, the repository's own command, at integration.

Cost: 96 criteria, each with its own scratch factory (about 0.7 s) and one to four runs of the script; two daemon checks with `--interval 0.2`; one run of `bin/close.py`. Expected under three minutes for the file.

### Testability Matrix

Mode: review of the drafted design. Language: Python 3.9 standard library and bash 3.2. Footprint: `scripts/telemetry.py` (`export_pass`, `_export_locked`, `_export_spool`, `_export_session`, `read_session_batch`, `Reader`, `Context`, `to_span`, `_links`, `load_cursors`, `save_cursors`, `valid_cursors`, `_valid_session`, `parse_args`, `run`, `run_once`, `sha`, `trace_id`, `_time_ns`), `scripts/close.py#close_telemetry`, `scripts/agents.py#load_team`, `#load_panes`, `tests/mock-collector.py`, `tests/lib.sh#new_factory`, `#wait_for`, `tests/telemetry.test.sh` (`c_R3_AC8`), `tests/formats.test.sh` (R5.AC1), `tests/telemetry-round.test.sh`.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | scratch `HOME`; pi file with 2 responses in the folder of `$F`; `--once` | spans received | 2 `gen_ai.chat` | example | inner loop | none: platform control (`HOME`) |
| `R1.AC2` | Claude file with 2 responses (released by a prompt) under `$HOME/.claude/projects`, then a second factory with `CLAUDE_CONFIG_DIR` | spans received per run | 2 `gen_ai.chat` each | example | inner loop | none |
| `R1.AC3` | `$F` reached by a link named `l[1]`; one pi file per folder; `--once` through the link | `gen_ai.response.id` of `gen_ai.chat` spans | both files' ids | example | inner loop | none |
| `R1.AC4` | pi and Claude files in folders of another path; Claude file in `subagents/`; one factory file | response ids received | only the factory file's | example | inner loop | none |
| `R1.AC5` | empty scratch `HOME`, no `CLAUDE_CONFIG_DIR`; one spool span | exit; spans | 0; the spool span only | example | inner loop | none |
| `R1.AC6` | a readable file beside a folder named `bad.jsonl`; when not root, a `chmod 000` file and folder | exit; spans; `last.json` | 0; the readable file's `gen_ai.chat`; `"ok": true` | example | inner loop | none |
| `R1.AC7` | session files; endpoint unset; `--once` | `requests.jsonl`; `state/telemetry/` | no request; not created | example | inner loop | none |
| `R1.AC8` | session files; `--once`, `--final`, then `--daemon --interval 0.2` until a request, `--stop` | `cksum` and `st_mtime_ns` of each file | equal before and after | example | checkpoint | none |
| `R2.AC1` | pi file with 3 responses; Claude response over 3 parts, then a prompt; Claude parts around a `tool_result`; two Claude lines without `message.id` | `gen_ai.chat` counts | 3; 1; 1 with both tool calls under its turn; 2 | example | inner loop | none |
| `R2.AC2` | pi `m-one`, `p-one`, session `s-one`; Claude model `c-model` | 4 attributes of `gen_ai.chat` | `chat`, `p-one`, `m-one`, `s-one`; `anthropic`, `c-model` | example | inner loop | none |
| `R2.AC3` | pi with and without `responseModel` `m-two`; Claude response | `gen_ai.response.model` | `m-two`; absent; its `message.model` | example | inner loop | none |
| `R2.AC4` | pi usage 4/196/1305/5824; Claude same | 4 `intValue`s on `gen_ai.chat` | `"196"`, `"1305"`, `"5824"`, `"7133"` | example | inner loop | none |
| `R2.AC5` | Claude response of 3 parts, 50 output tokens each; a response released by idle, then a late part with a `tool_use` and its result | output tokens; spans | `"50"`; one `gen_ai.chat`, its tool call under its `agent.turn` | example | inner loop | none |
| `R2.AC6` | pi cost 0.033317; pi cost 2; Claude response | `factory.cost.estimated_usd` | `doubleValue` 0.033317; 2; absent | example | inner loop | none |
| `R2.AC7` | pi file and Claude file; `--final` | `agent.kind` on the four span names | `pi`; `claude` | example | inner loop | none |
| `R2.AC8` | pi `wf-spec`; Claude `wf-impl`; unnamed pi file; `--final` | `agent.name`, `gen_ai.agent.name` on each span name | the names; absent | example | inner loop | none |
| `R2.AC9` | `team.tsv` gives `wf-spec` the role `spec`; an agent without a row; `--final` | `agent.role` on session, turn, chat | `spec`; absent | example | inner loop | none |
| `R2.AC10` | `state/panes.tsv` gives `wf-spec` pane `p-7`; `--final` | `agent.pane` on session, turn, chat | `p-7`; absent | example | inner loop | none |
| `R2.AC11` | pi response at T ms, `durationMs` 6758; one without; one with −5 | `gen_ai.chat` start, end nanos | literals; end = start for the other two | example | inner loop | none |
| `R2.AC12` | Claude prompt at T0 (`+00:00`), parts to T1 (`Z`, nine digits); a response on line 1 at T2 | `gen_ai.chat` start, end | literals T0, T1; T2 | example | inner loop | none |
| `R2.AC13` | Claude file ending with a part; append part 2 and `system`; append a prompt; second file, `os.utime` 61 s back | `gen_ai.chat` per run | 0; 0; 1 with both parts; 1 | example | inner loop | none: platform control (`os.utime`) |
| `R2.AC14` | pi `compaction` with `usage`; Claude `compact_boundary` | `agent.compaction` spans | with tokens; without | example | inner loop | none |
| `R2.AC15` | pi `responseId` `r-one`, one without; Claude `msg-one` | `gen_ai.response.id` | `r-one`; absent; `msg-one` | example | inner loop | none |
| `R3.AC1` | pi response with 2 calls and 2 results; same in Claude | `agent.tool_call` spans | 2 each | example | inner loop | none |
| `R3.AC2` | same; `--final` | `parentSpanId`, `traceId` | the `agent.turn` `spanId` and `traceId`, test's formula | example | inner loop | none |
| `R3.AC3` | call of `bash` id `toolu_x` | attributes | `execute_tool`, `bash`, `toolu_x` | example | inner loop | none |
| `R3.AC4` | pi result at T, `durationMs` 615; one without | start, end | (T−615)·10⁶, T·10⁶; start = end | example | inner loop | none |
| `R3.AC5` | Claude `tool_use` at T0, result at T1 | start, end | T0, T1 | example | inner loop | none |
| `R3.AC6` | pi `isError`; Claude `is_error`; results without | `status.code` | 2; 2; not 2 | example | inner loop | none |
| `R3.AC7` | pi call without result; `--once`; append result; `--once` | spans per run | `gen_ai.chat`, no tool call; one tool call | example | inner loop | none |
| `R4.AC1` | items `A`, `C`; `Item C: read the board`, 2 responses, a prompt | `traceId` of chat and turn | `trace_id(round, "C")`, test's `hashlib` | example | inner loop | none |
| `R4.AC2` | `go on with board/A-core.md`; `board/A-otel-core-and-exporter.md`; one naming `A-x` and `C-y` | `traceId` | A's; A's; round's | example | inner loop | none |
| `R4.AC3` | `Item C: start`, response, `continue`, response, `Item A: start`, response | `traceId`s | C, C, A | example | inner loop | none |
| `R4.AC4` | item `A` worktree `core`; call reading `wt/repo/core/x.py`; one naming two worktrees | `traceId` | A's; round's | example | inner loop | none |
| `R4.AC5` | `wf-impl` holder of `B` only; then of `B` and `D` | `traceId` | B's; round's | example | inner loop | none |
| `R4.AC6` | unnamed session, nothing naming an item | `traceId` | round's | example | inner loop | none |
| `R4.AC7` | sessions of `R4.AC1`, `R4.AC4`, `R4.AC5`, `R4.AC6`; `--final` | `factory.item.id`, `factory.item.source` on turn, chat, tool call | item and `prompt`/`path`/`holder`; neither | example | inner loop | none |
| `R4.AC8` | `STATUS.md` removed; `Item C: go`, a response; second session with the row removed between runs | `traceId`; exit | round's; 0 | example | inner loop | none |
| `R4.AC9` | compaction after `Item C: start`; compaction in an unnamed session | `traceId` | C's; round's | example | inner loop | none |
| `R5.AC1` | the session of `R4.AC1` | `links` of `agent.turn` | one: round `traceId`, `round_span_id` of the test | example | inner loop | none |
| `R5.AC2` | two sessions, two runs | link `spanId`s | equal | example | inner loop | none |
| `R5.AC3` | the session of `R4.AC6` | `links` of `agent.turn` | absent or empty | example | inner loop | none |
| `R6.AC1` | 5 markers; capture unset, then `metadata`; `--final` | every body | no marker | example | inner loop | none |
| `R6.AC2` | same, `full`; a response after a tool result; Claude thinking and text on two lines | `gen_ai.chat` attributes; turn and session bodies | markers, one per attribute; none on the second; none on turn or session | example | inner loop | none |
| `R6.AC3` | same, `full` | tool call attributes | argument and result markers | example | inner loop | none |
| `R6.AC4` | `full`; `Bearer` and `ghp_` tokens built from pieces | bodies | tokens absent, `[REDACTED]` present | example | inner loop | none |
| `R6.AC5` | `full`; a 70000-byte result | bytes; `truncated` | ≤ 65536; `true` on the tool span only | example | inner loop | none |
| `R6.AC6` | `metadata`; call reading `wt/repo/core/marker-file.py`; `--final` | bodies; `traceId` | no `marker-file`; the item's trace | example | inner loop | none |
| `R7.AC1` | 2 responses, `--once`, append 1, `--once`; a Claude file of 300 responses with a call each; a cursor entry in the first version's ten-field shape at the offset after 2 responses, then 1 response appended | second run's `gen_ai.chat`; ids over runs; spans of the last run | 1; each `spanId` once, in 2 or more requests; only the appended response's | example | inner loop | none |
| `R7.AC2` | `--daemon`, 2 responses; wait for both; `--stop`; append 1; `--daemon`; wait; `--stop`; `--final` | `spanId`s over all requests | each once; 3 `gen_ai.chat`, 3 `agent.turn` | example | checkpoint | none |
| `R7.AC3` | the check of `R3.AC7` | second run's spans | 1 tool call, 0 `gen_ai.chat` | example | inner loop | none |
| `R7.AC4` | answer 503, `--once`; answer 200, `--once` | ids of both | every chat and tool call again, same ids | example | inner loop | none |
| `R7.AC5` | `--final`; remove `cursors.json`; `--final`; then a damaged `session` object | turn and chat `spanId`s | equal both times, and to the test's formulas | example | inner loop | none |
| `R7.AC6` | response, non-JSON line, `NaN` line, a response without `\n`; append `\n` | `gen_ai.chat` per run | 1; 1 | example | inner loop | none |
| `R7.AC7` | export; replace with a shorter file and a new response | spans | its `gen_ai.chat` | example | inner loop | none |
| `R8.AC1` | pi and Claude sessions: prompt, response with a call, result, second response; `--final` | `agent.turn` count | 2 each | example | inner loop | none |
| `R8.AC2` | pi file ending with response, call, result; `--once`; append a prompt; `--once` | span names per run | chat and tool call, no turn; one turn, once | example | inner loop | none |
| `R8.AC3` | the session of `R8.AC1` | chat `parentSpanId`, `traceId` | its turn's, test's formula | example | inner loop | none |
| `R8.AC4` | pi response at T, 1000 ms, result at T+5000 with 3000 ms; Claude last result 40 s after the first line | turn start, end | T, T+5000 ms; the result's time | example | inner loop | none |
| `R8.AC5` | pi response with a call and no result, then a prompt; then the result appended | turn times; tool calls | the chat's; none, also after the result | example | inner loop | none |
| `R8.AC6` | pi response in `s-one` | `gen_ai.conversation.id` of the turn | `s-one` | example | inner loop | none |
| `R8.AC7` | pi response with tokens and a cost | turn and chat attributes | none on the turn; present on the chat | example | inner loop | none |
| `R9.AC1` | pi file all after `Item C:`; Claude file after `Item C:` and `Item A:`; `--final` | `agent.session` per trace | 1 in C; 1 in C and 1 in A | example | inner loop | none |
| `R9.AC2` | one file of `wf-x`; `--once`; add a later file of `wf-x`; `--once` | `agent.session` per run | none; the first file's only | example | inner loop | none |
| `R9.AC3` | the sessions of `R9.AC1` with a compaction | turn and compaction `parentSpanId` | the session `spanId` of their trace, test's formula | example | inner loop | none |
| `R9.AC4` | first turn from T0, last turn to T1 | session start, end | T0, T1 (literals) | example | inner loop | none |
| `R9.AC5` | pi `s-one`; Claude `sessionId` | `gen_ai.conversation.id` of the session | `s-one`; the `sessionId` | example | inner loop | none |
| `R9.AC6` | the sessions of `R9.AC1`, one in the round | `factory.item.id` of the session | `C`; absent | example | inner loop | none |
| `R9.AC7` | `--final`; append a prompt and a response; `--final` | sessions of the second run | one, another `spanId` (stretch 1 formula), parent of the new turn; the first not again | example | inner loop | none |
| `R9.AC8` | `--final`; remove `cursors.json`; `--final` | session `spanId` | equal, and to the test's formula | example | inner loop | none |
| `R10.AC1` | spans for `A` and `C` (spool and session); `--once`, then `--final` | `factory.item` per run | none; one with A's and one with C's `traceId`, none with B's | example | inner loop | none |
| `R10.AC2` | the session of `R5.AC1`; `--once`, `--final` | `factory.round` | none; `traceId` and `spanId` equal the turn's link | example | inner loop | none |
| `R10.AC3` | sessions in C and in the round; `--final` | session `parentSpanId` | `factory.item` of C; `factory.round` | example | inner loop | none |
| `R10.AC4` | `--emit span` with item `A`, without item, and with `parent_span_id`; `--final` | spool spans' `parentSpanId` | A's root; round root; the given one | example | inner loop | none |
| `R10.AC5` | spool span of `A` from T0; turn of `A` ending at T1 | `factory.item` start, end | T0, T1 | example | inner loop | none |
| `R10.AC6` | spans of `A` and of the round | `factory.round` start, end | the min of starts and max of ends, computed by the test from received spans | example | inner loop | none |
| `R10.AC7` | the round of `R10.AC5` | `factory.item.id` | `A` | example | inner loop | none |
| `R10.AC8` | `--final` twice | second run's roots | none | example | inner loop | none |
| `R10.AC9` | scratch round: pi and Claude sessions, two items, calls, a compaction, spool spans; `--final` | every received span with a received parent | count outside parent = 0, computed by the test | example | inner loop | none |
| `R10.AC10` | the round of `R10.AC9` | spans without `parentSpanId` per item trace | exactly one, `factory.item`, and every span reaches it | example | inner loop | none |
| `R10.AC11` | the round of `R10.AC5` | `links` of `factory.item` | one, `factory.round`'s ids | example | inner loop | none |
| `R11.AC1` | a session with a held turn and session; `--final` | exit; spans | 0; that `agent.turn` and `agent.session` | example | inner loop | none |
| `R11.AC2` | endpoint unset; `--final` | exit; requests; `state/telemetry/` | 0; none; unchanged | example | inner loop | none |
| `R11.AC3` | `--final` at 503; `--once` at 200 | spans with 200 | turn, session, roots, first attempt's ids, once each | example | inner loop | none |
| `R11.AC4` | `--final --daemon`, `--final --once` | exit; stderr; requests | 2; usage; none | example | inner loop | none |
| `R11.AC5` | scratch factory with a session file and a product; `bin/close.py` | spans received | `factory.round` and the session's `agent.session` | example | inner loop | none |
| `R11.AC6` | `--final` at 503 | exit | not 0 | example | inner loop | none |
| `R12.AC1` | the round of `R10.AC9` | `factory.scope` on every span | one of the three values | example | inner loop | none |
| `R12.AC2` | spans of item `C`; a spool span of `A` | `factory.scope` | `item` | example | inner loop | none |
| `R12.AC3` | `team.tsv` gives `wf-tester` role `tester`; its session in the round | `factory.scope` on its spans | `integration` | example | inner loop | none |
| `R12.AC4` | orchestrator response whose call runs in `wt/repo/_integration`, then one without a path | `factory.scope` of turn, chat, call | `integration`; `round` | example | inner loop | none |
| `R12.AC5` | `factory.round`; spool span without item; orchestrator session | `factory.scope` | `round` | example | inner loop | none |
| `R13.AC1` | orchestrator `bash` call `B=$PWD`, a line end, then `herdr agent prompt wf-spec "Item C: read $B/board"`, its `tool_use` at T0 and its result at T2; a `wf-spec` prompt at T1 holding the expanded path; a later file of each agent | `links` of the `wf-spec` session | one: the call's `traceId` and `spanId`, test's formula | example | inner loop | none |
| `R13.AC2` | a call to `wf-impl` around the prompt; a call to `wf-spec` whose result is before the prompt; one that starts after it; a `wf-spec` compaction summary inside a call's window, followed by a response; two calls to `wf-spec` around the prompt, the earlier with the prompt's text (written `$B/board` with `B=$PWD` on the line before, the `tool_use` line's `cwd` being `/f`, and its `tool_result` line, between the call and the completion of the response, carrying another `cwd`); two around it whose texts differ; a call whose command writes a here-document and then, after its closing word, runs `herdr agent prompt wf-spec` | `links` | none; none; none; none; the earlier, by its text; the later; one, to that call | example | inner loop | none |
| `R13.AC3` | two dispatched prompts in one file in trace C; one orchestrator call whose command is `herdr agent prompt wf-spec "Item C: a"; herdr agent prompt wf-impl "Item C: b"`, with a `wf-spec` prompt and a `wf-impl` prompt inside its window | `links` | two, to the two calls; the `wf-spec` session and the `wf-impl` session each one link, both to that one call | example | inner loop | none |
| `R13.AC4` | a typed prompt, no call | `links` | absent or empty | example | inner loop | none |

Gap lines:

- `R7.AC5`, `R9.AC8`, `R5.AC1`, `R10.AC2`, `R10.AC3`, `R13.AC1`: the oracle needs the formulas of the span identifiers, which the requirements leave to the design. Accepted change: the design states them ("Identifiers"), and the test computes them with `hashlib`.
- `R9.AC2`, `R9.AC1`, `R11.AC1`, `R2.AC7` to `R2.AC10`: the spans that wait for the end of a session file would need a newer file or the final export. Platform control, no seam: the test adds a second file of the same agent with a later first line, or runs `--final`; both are public paths.
- `R11.AC1`, `R8.AC1`: a held Claude Code response would need 60 seconds. Accepted change: the closing pass forces the reader ("Claude Code responses", item 3; "Sessions", step 1), so `--final` completes it, and no check waits.
- `R10.AC4`: the stimulus is a spool record. Platform control: `bin/telemetry.py --emit span`, the public path of `otel-core-and-exporter`, or a line written to the spool as `tests/telemetry.test.sh` does.
- `R10.AC4` and `tests/telemetry.test.sh` `c_R3_AC8`: a record with an invalid `parent_span_id` must keep no parent for that approved check. Accepted change: the root is given only to a record without the field ("Spool spans").
- `R10.AC9`, `R10.AC10`, `R10.AC6`: invariants over a scenario, decided by the test from the received spans alone; one scenario with every span name enumerates the cases (an example proof rather than a property proof, because the shapes of a session are few and each is written out).
- `R8.AC2`: "no `agent.turn`" could pass with nothing sent. The same run must receive the `gen_ai.chat` and the `agent.tool_call` of that response, so the request happened.
- `R1.AC6`: `chmod 000` does not stop root. The folder named `bad.jsonl` is refused for every user; the `chmod 000` cases run only when `id -u` is not 0 (first version).
- `R2.AC13`: platform control, `os.utime` (first version).
- `R11.AC5`: `bin/close.py` needs a product folder and a scratch factory; `tests/lib.sh#new_factory` and the `--product` of `tests/close.test.sh` give both, with the mock collector on `127.0.0.1`.
- `R2.AC11`, `R2.AC12`, `R3.AC4`, `R3.AC5`, `R8.AC4`, `R9.AC4`, `R10.AC5`: expected times are literals of the test, never converted by the script under test.

- `R13.AC2` (round 0, findings 0.1, 0.5 and the third round): a literal text passes a text check while real dispatches, written with variables, line breaks and here-documents, give no link. Accepted change, with the revision of `R13.AC2` (and finding 0.8: one dispatch per agent a call names, checked in the `R13.AC3` row): a dispatch links by agent and time window, and the text, expanded with the line-end tokens of finding 0.5 and the `cwd` of the call's own line (finding 0.6), only chooses between two; the rows check a dispatch written on two lines with `$B`, a here-document before the herdr line, and the compaction summary.
- `R7.AC1` (round 0, finding 0.2): a factory updated while a round runs would read its session files again from 0. Accepted change: an entry of the first version is completed ("The cursor of a session file"), and the row checks it.

No proposed change was rejected. No criterion is unverifiable.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | Session folders (`session_files`), the disabled exits; checks R1.AC1–AC8 in `tests/sessions.test.sh` |
| `R2` | Reading a session file, Claude Code responses, The records (`gen_ai.chat`, `agent.compaction`, agent attributes); checks R2.AC1–AC15 |
| `R3` | Pending calls in the cursor, The records (`agent.tool_call`); checks R3.AC1–AC7 |
| `R4` | Prompts and the item of a response, item attributes; checks R4.AC1–AC9 |
| `R5` | `round_span_id`, `links` on `agent.turn`; checks R5.AC1–AC3 |
| `R6` | Content in `full` only, on `gen_ai.chat` and `agent.tool_call`; checks R6.AC1–AC6 |
| `R7` | The cursor of a session file, checkpoints, derived identifiers, batches; checks R7.AC1–AC7 |
| `R8` | Turns: `turn` in the state, completion, dropped calls, the `agent.turn` record; checks R8.AC1–AC7 |
| `R9` | Sessions: `traces`, `stretch`, the end of a session file, the closing pass; checks R9.AC1–AC8 |
| `R10` | The roots and the final export, the `tree` object, Spool spans; checks R10.AC1–AC11 |
| `R11` | `--final` in `parse_args` and `run`, `tree.final`, `bin/close.py`; checks R11.AC1–AC6 |
| `R12` | Scope; Spool spans; checks R12.AC1–AC5 |
| `R13` | Dispatch links: dispatches, `asked`, `asks`, matching in the closing pass; checks R13.AC1–AC4 |
| `NFR1` | Standard library only (`shlex`, `hashlib`); the test file under both `PATH`s; `tests/lint.sh` |
| `NFR2` | The cycle is never reached while disabled; R1.AC7, R11.AC2 |
| `NFR3` | Files opened `rb`, never written or locked; R1.AC8 |
| `NFR4` | `content` only in `full`, cleaned; dispatches keep a hash; R6 |
| `NFR5` | Entries and tree saved after every 2xx only; derived identifiers; `stretch`; `roots_sent`; `tree.final`; R7, R9.AC7, R10.AC8, R11.AC3, R11.AC6 |
| `NFR6` | Reading from `offset`; held lines read again only while a response is held; R7.AC1, R7.AC3, R2.AC13 |
| `NFR7` | Times of each parent from its children's; one root per trace; R8.AC4, R9.AC4, R10.AC5, R10.AC6, R10.AC9, R10.AC10 |
| `C1` | Merged `otel-core-and-exporter`; its cycle, cursor, `clean`, mapping, identifiers and mock collector reused |
| `C2` | Code in `scripts/telemetry.py`; checks in `tests/sessions.test.sh` |
| `C3` | `HOME` and `CLAUDE_CONFIG_DIR` only |
| `C4` | Scratch `HOME`, made-up lines, secret samples built from pieces |
| `C5` | `tests/lint.sh`, `tests/run.sh` under both `PATH`s, at integration |
| `C6` | No vendor, host, path or private name in the changed files |
| `C7` | `--final` the only new option; `bin/close.py` runs it; no setting, record or `--json` format changed |
| `C8` | `references/running.md` section 11: rows for `gen_ai.chat`, `agent.session`, `factory.item`, `factory.round`, and `--final` beside the daemon |

### Shared files

- `scripts/telemetry.py`: also changed in this round by `phase-history-and-board-events` (B: span phases at their time, `item.phase` under `factory.item`), `exporter-redaction-payload-resource` (C: cleaning, caps, resource), `tool-call-diagnostics` (D: tool call errors, compaction) and `continuous-agent-metrics` (F). This item is merged first (Queue order); B and D merge this branch before their design. C changes the mapping of `to_span` and `_record_attributes`, where this revision adds the spool parent and scope: the merge of C keeps both.
- `state/telemetry/cursors.json`: this revision adds the top-level `tree` key and fields of the `session` object. A later source keeps both.
- `factory_item_span_id(item)` and `round_span_id` ("Identifiers"): B gives `item.phase` spans `factory_item_span_id` as parent through "Spool spans", with no change of its own.
- `scripts/close.py`: one word (`--once` → `--final`); no other item of the Queue changes it.
- `tests/telemetry.test.sh`: this revision changes `c_R5_AC2` and `c_R5_AC5` (task 14), which C (`exporter-redaction-payload-resource`) does not change. C adds to `c_R4_AC17` a check ("a cut span name or body sets truncated only") that compares the exact keys of a spool span, which carries `factory.scope` once this revision is merged. This revision is merged first (Queue order), so C's check leaves `factory.scope` out of the compared keys, as `c_R5_AC2` and `c_R5_AC5` do here; C can make that change on its own branch before the merge, and the merge keeps it.
- `tests/hooks.test.sh` (`c_R2_AC1`, `c_R9_AC8`): E (`lock-and-git-telemetry`) changes the same file; whichever is merged second keeps both changes.
- `references/running.md` section 11 and `tests/telemetry-round.test.sh`: B, C, E and F add names to the same table; each adds its rows, and the merge keeps them all.
