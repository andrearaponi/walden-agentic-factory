---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-04T13:11:12Z
last_modified: 2026-12-04T13:52:53Z
approved_fingerprint: sha256:19d5a5f2ddf30ab140037f49cdc87c1fb574bd8548222a8be02112194e5078c2
source_design_approved_at: 2026-12-04T12:39:16Z
source_design_fingerprint: sha256:10fdd449bb0aa606bcadcf39974786f89146fdeeaf29398f39a9e038ff8523f1
---

# Implementation Plan

Conventions of every task below:

- **Files.** One script changes and one test file is new: `scripts/telemetry.py` (the session sources, the `links` mapping, a reader of the Items table) and `tests/sessions.test.sh`. No other file changes; `tests/mock-collector.py` and `tests/lib.sh` are used as they are. `tests/lint.sh` runs `bash -n` and `shellcheck` on the test file and compiles the script, so both stay clean at every task.
- **Running one criterion.** `bash tests/sessions.test.sh` runs every check. `bash tests/sessions.test.sh <criterion> ...`, such as `R2.AC4`, runs only the checks of the criteria it names. A name that is not one of the 55 criteria of `requirements.md` prints a `FAIL` line and makes the file exit 1, so a misspelt selector cannot pass. Each criterion's checks live in one function that makes its own scratch factory (`new_factory` of `tests/lib.sh`), its own mock collector and its own session files, so it runs alone and in any order.
- **The line a proof matches.** Every check of a criterion ends its name with the marker `(agent-session-tracing <criterion>)`. The function of a criterion starts with a helper that notes the count of checks, and ends with a helper that prints `ok    criterion holds (agent-session-tracing <criterion>)` only when at least one check ran since the start and none failed, and `FAIL  criterion holds (...)` otherwise. A proof matches that `ok` line and the exit status 0 of `finish`, so a missing function, a function without checks, a skipped criterion or a failed check cannot pass. The closing parenthesis is part of the marker: `R1.AC1)` is not a substring of `R1.AC10)`.
- **The whole file.** Run with no argument, the file ends with one more check, `every criterion of agent-session-tracing holds (55)`, which passes only when the closing `ok` line of each of the 55 criteria, listed literally in the test, was printed in this run. The end-to-end proof (task 9) matches it.
- **The frame.** The file has its own helpers, written in the form of those of `tests/telemetry.test.sh` (`begin`, `end_crit`, `eq`, `has`, `lacks`, `start_mock`, `answer`, `nreq`, `wait_reqs`, a `q` that loads the requests of a mock, `tel`, `track_daemon`); it does not source `tests/telemetry.test.sh`, which `factory-metrics-and-lifecycle` extends.
- **Environment of every check.** Every `OTEL_*`, `FACTORY_OTEL_CAPTURE`, `CLAUDE_CONFIG_DIR`, `HERDR_ENV` and proxy variable (`http_proxy`, `https_proxy`, `HTTP_PROXY`, `HTTPS_PROXY`, `ALL_PROXY`, `all_proxy`) is unset, and `no_proxy`/`NO_PROXY` are `127.0.0.1`. Every run of `$F/bin/telemetry.py` gets `HOME=$SCRATCH/home`, so no session file of the person who runs the tests is ever read (`C4`). A check sets the endpoint, `FACTORY_OTEL_CAPTURE` or `CLAUDE_CONFIG_DIR` on the command line of the run only when its case names them.
- **Session files.** The test writes them from short made-up lines, with `python3 -B` and `json.dumps`, in the folders the design names after `$F`: pi in `$SCRATCH/home/.pi/agent/sessions/--<$F without its first "/", with "-" for each "/">--/`, Claude Code in `$SCRATCH/home/.claude/projects/<$F with "-" for every character that is not a letter, a digit or "-">/`. The test computes both names itself. A pi file is named `2026-01-01T00-00-00-000Z_<conversation>.jsonl` and starts with a `session` line whose `id` is `<conversation>`; a Claude Code file is named `<conversation>.jsonl` and every line has `"sessionId": "<conversation>"`. The line shapes are those of the design ("Reading a session file"). A Claude Code response that a check needs complete is followed by a prompt line; no check waits for the 60 seconds: `R2.AC13` and `R2.AC5` set a file's modification time 61 seconds back with `os.utime`.
- **Mock collector.** `python3 -B tests/mock-collector.py <folder> &`, its pid added to `BG_PIDS`, then `wait_for <folder>/port`. A check reads `<folder>/requests.jsonl` and collects the spans of every request on `/v1/traces`; `FROM=<n>` looks only at the requests after the first `n`, so a check reads the spans of one run.
- **Daemons.** A check that starts a daemon adds the pid of `state/telemetry/daemon.pid` to `BG_PIDS` as soon as it is known, polls `requests.jsonl` until the spans it waits for arrived, named by their computed `spanId` (a loop of `sleep 0.05`, at most 10 seconds), never only for a count of requests, and ends with `--stop`. Daemons run with `--interval 0.2`. No fixed sleep anywhere.
- **Expected values.** Literals of the requirements and of this plan: names, markers, times, numbers. Identifiers are computed by the test with `hashlib.sha256` from the formulas of the design ("The records", "Identifiers") and of `otel-core-and-exporter` ("Identifiers"), with the zero rule (an all-zero value has its last character replaced with `1`), never by `scripts/telemetry.py`:
  - `turn <kind>/<file name without .jsonl> <response id>` = `sha256("agent.turn\0" + session + "\0" + id)[:16]`, and likewise `call` with `agent.tool_call` and the call id, and `compaction` with `agent.compaction` and the line's `id` or `uuid`;
  - `rid` = `sha256("walden-agentic-factory/round\0" + <real path of $F> + "\0" + "test round")[:16]`; `tid <rid>` = `sha256("trace\0" + rid)[:32]`, `tid <rid> <item>` = `sha256("trace\0" + rid + "\0" + item)[:32]`;
  - `round_span` = `sha256("round.span\0" + rid)[:16]`.
  A check that names a span by its response identifies it by that computed `spanId`. Expected times are decimal literals written beside the session lines, for example `1767225600000` milliseconds is `"1767225600000000000"` nanoseconds and `2026-01-01T00:00:01.25+00:00` is `"1767225601250000000"`.
- **Secret samples.** The test builds each secret sample at run time from pieces (`"Bear""er "` and 30 letters, `"gh""p_"` and 36 letters and digits), so no tracked line looks like a real token to a secret scanner.
- **Read-only.** Every check works in the scratch folder of `tests/lib.sh` under `$TMPDIR` and writes nothing in the repository, so `walden verify` can run every proof again. Nothing imports `scripts/telemetry.py`, and every Python run of the tests uses `-B`.
- **Timing.** No criterion states a measured number. The daemon checks of `R1.AC8` and `R7.AC2` poll with a limit of 10 seconds; the proofs carry no lock.
- **Test-first.** The implementer writes the checks of a task, sees them fail on the code as it is, then writes the code. When this plan was written, every proof below was run on the code of the worktree (`otel-core-and-exporter` merged at its reviewed code): each criterion's proof failed because `tests/sessions.test.sh` does not exist yet (`bash: tests/sessions.test.sh: No such file or directory`, exit 127), the two runs of `tests/run.sh` in task 9 ended `tests: all green` with no line of this feature, and its last step failed at `test -f tests/sessions.test.sh`. The third step of task 9 holds today: it is a guard on the tree after the two runs, and its task fails through the others. The form of every proof was checked too, on a copy of the tree with a frame of `tests/sessions.test.sh` whose checks were placeholders: each proof passed there, the two runs of `tests/run.sh` included.

- [x] 1. Read the pi session files of the factory and send one `agent.turn` span per response
  - Requirements: `R1.AC1`, `R1.AC3`, `R1.AC5`, `R1.AC7`, `R2.AC11`, `R7.AC5`, `R7.AC6`, `R7.AC7`, `NFR2`, `NFR5`
  - Design: Architecture ("Where the cycle reads sessions", "Session folders", "The cursor of a session file", "Reading a session file": numbers, times, pi lines; "The records": times, identifiers; "Batches"; "Test harness")
  - Verification:
    - command: ["bash", "tests/sessions.test.sh", "R1.AC1"]
      expect_output: "ok    criterion holds (agent-session-tracing R1.AC1)"
      covers: ["R1.AC1"]
    - command: ["bash", "tests/sessions.test.sh", "R1.AC3"]
      expect_output: "ok    criterion holds (agent-session-tracing R1.AC3)"
      covers: ["R1.AC3"]
    - command: ["bash", "tests/sessions.test.sh", "R1.AC5"]
      expect_output: "ok    criterion holds (agent-session-tracing R1.AC5)"
      covers: ["R1.AC5"]
    - command: ["bash", "tests/sessions.test.sh", "R1.AC7"]
      expect_output: "ok    criterion holds (agent-session-tracing R1.AC7)"
      covers: ["R1.AC7", "NFR2"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC11"]
      expect_output: "ok    criterion holds (agent-session-tracing R2.AC11)"
      covers: ["R2.AC11"]
    - command: ["bash", "tests/sessions.test.sh", "R7.AC5"]
      expect_output: "ok    criterion holds (agent-session-tracing R7.AC5)"
      covers: ["R7.AC5", "NFR5"]
    - command: ["bash", "tests/sessions.test.sh", "R7.AC6"]
      expect_output: "ok    criterion holds (agent-session-tracing R7.AC6)"
      covers: ["R7.AC6"]
    - command: ["bash", "tests/sessions.test.sh", "R7.AC7"]
      expect_output: "ok    criterion holds (agent-session-tracing R7.AC7)"
      covers: ["R7.AC7"]
  - Notes: write the frame of `tests/sessions.test.sh` (selector, closing helpers, environment, the 55 names) and, in `scripts/telemetry.py`, `session_files` for the pi folders of `ROOT` and `REAL` (the Claude Code folders come in task 3), the reader of pi lines, the records of `agent.turn` with their times and identifiers, the session cursor entry with its `session` object, and the session files as sources of `_export_locked` after `events.jsonl`. The attributes of the spans come in task 4; here a check identifies a span by its name and its computed `spanId`. Checks:
    - `R1.AC1`: a pi file `s-one` with two responses of `id` `p-1` and `p-2`: `--once` exits 0 and sends exactly two `agent.turn` spans, whose `spanId` values are `turn pi/<file> p-1` and `turn pi/<file> p-2`.
    - `R1.AC3`: `$F` reached through a link `$SCRATCH/l[1]`; one pi file in the folder named after `$SCRATCH/l[1]` (response `link-1`) and one in the folder named after the real path (response `real-1`); `--once` run as `$SCRATCH/l[1]/bin/telemetry.py`: the spans received are exactly the two turns, by their computed `spanId`.
    - `R1.AC5`: `HOME` an empty scratch folder, `CLAUDE_CONFIG_DIR` unset, one span `spool-1` in `state/telemetry/events.jsonl`: `--once` exits 0, the spans received are exactly `spool-1`, and `state/telemetry/last.json` says `"ok": true`.
    - `R1.AC7`: a pi file with two responses and a Claude Code file with one; the endpoint unset in the environment and in `factory.env`, the mock listening: `--once` exits 0, the mock has no request, and `state/telemetry/` does not exist. Contrast: the same run with the endpoint at the mock sends the two pi turns.
    - `R2.AC11`: pi responses with `message.timestamp` `1767225600000` and `durationMs` 6758, `1767225620000` without `durationMs`, and `1767225630000` with `durationMs` -5: the spans arrive with `startTimeUnixNano`/`endTimeUnixNano` `"1767225600000000000"`/`"1767225606758000000"`, `"1767225620000000000"`/`"1767225620000000000"` and `"1767225630000000000"`/`"1767225630000000000"`.
    - `R7.AC5`: a pi file with responses `p-1` and `p-2`; `--once`; `state/telemetry/cursors.json` removed; `--once`: both runs send the two turns, and their `spanId` values are equal to `turn pi/<file> p-1` and `p-2`. Then the file's entry in `cursors.json` (key: its real path) gets `"session": 5`, a response `p-3` is appended, and `--once` exits 0 and sends the turns `p-1`, `p-2` and `p-3`, with their computed `spanId` values.
    - `R7.AC6`: the lines of a pi file: response `p-1`, `not json`, `{"type": "message", "x": NaN}`, and response `p-2` without its newline: `--once` sends exactly the turn of `p-1`; the newline appended, `--once` sends exactly the turn of `p-2`; a third `--once` sends no span.
    - `R7.AC7`: a pi file with responses `p-1`, `p-2`, `p-3` exported; the file replaced (`mv` of a new file) by one with the `session` line and the response `p-new` only, shorter than the cursor: `--once` sends exactly the turn of `p-new`.

- [x] 2. Send one `agent.tool_call` span per pi tool call once its result is read
  - Requirements: `R3.AC4`, `R3.AC7`, `R7.AC3`, `NFR5`, `NFR6`
  - Design: Architecture ("The cursor of a session file": `calls`; "Reading a session file": pi `toolResult`; "The records": `agent.tool_call`)
  - Verification:
    - command: ["bash", "tests/sessions.test.sh", "R3.AC4"]
      expect_output: "ok    criterion holds (agent-session-tracing R3.AC4)"
      covers: ["R3.AC4"]
    - command: ["bash", "tests/sessions.test.sh", "R3.AC7"]
      expect_output: "ok    criterion holds (agent-session-tracing R3.AC7)"
      covers: ["R3.AC7", "NFR6"]
    - command: ["bash", "tests/sessions.test.sh", "R7.AC3"]
      expect_output: "ok    criterion holds (agent-session-tracing R7.AC3)"
      covers: ["R7.AC3", "NFR5", "NFR6"]
  - Notes: pending calls in the `session` object (at most 256, the oldest dropped first), the `agent.tool_call` record of a pi result, with the response as parent. Checks:
    - `R3.AC4`: a pi response with the tool calls `call-1` and `call-2`; the result of `call-1` with `message.timestamp` `1767225610000` and `durationMs` 615, the result of `call-2` with `message.timestamp` `1767225611000` and no `durationMs`: the span `call pi/<file> call-1` has `"1767225609385000000"`/`"1767225610000000000"`, the span of `call-2` `"1767225611000000000"`/`"1767225611000000000"`.
    - `R3.AC7`: a pi response with one tool call `call-9` and no result: `--once` sends one `agent.turn` and no `agent.tool_call`; the result appended, `--once` sends exactly one `agent.tool_call`, whose `spanId` is `call pi/<file> call-9`; a third `--once` sends no span.
    - `R7.AC3`: the same file and runs: the second run's spans are one `agent.tool_call` and no `agent.turn`, and over the three runs the turn's `spanId` arrived once.

- [x] 3. Read the Claude Code session files, holding a response until it is complete
  - Requirements: `R1.AC2`, `R1.AC4`, `R1.AC6`, `R1.AC8`, `R2.AC1`, `R2.AC12`, `R2.AC13`, `R3.AC1`, `R3.AC2`, `R3.AC5`, `R3.AC6`, `NFR3`, `NFR6`
  - Design: Architecture ("Session folders": Claude Code, the files, unreadable folders and files; "Reading a session file": Claude Code lines; "Claude Code responses"; "The records": `agent.tool_call`; "Batches": the checkpoint)
  - Verification:
    - command: ["bash", "tests/sessions.test.sh", "R1.AC2"]
      expect_output: "ok    criterion holds (agent-session-tracing R1.AC2)"
      covers: ["R1.AC2"]
    - command: ["bash", "tests/sessions.test.sh", "R1.AC4"]
      expect_output: "ok    criterion holds (agent-session-tracing R1.AC4)"
      covers: ["R1.AC4"]
    - command: ["bash", "tests/sessions.test.sh", "R1.AC6"]
      expect_output: "ok    criterion holds (agent-session-tracing R1.AC6)"
      covers: ["R1.AC6"]
    - command: ["bash", "tests/sessions.test.sh", "R1.AC8"]
      expect_output: "ok    criterion holds (agent-session-tracing R1.AC8)"
      covers: ["R1.AC8", "NFR3"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC1"]
      expect_output: "ok    criterion holds (agent-session-tracing R2.AC1)"
      covers: ["R2.AC1"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC12"]
      expect_output: "ok    criterion holds (agent-session-tracing R2.AC12)"
      covers: ["R2.AC12"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC13"]
      expect_output: "ok    criterion holds (agent-session-tracing R2.AC13)"
      covers: ["R2.AC13", "NFR6"]
    - command: ["bash", "tests/sessions.test.sh", "R3.AC1"]
      expect_output: "ok    criterion holds (agent-session-tracing R3.AC1)"
      covers: ["R3.AC1"]
    - command: ["bash", "tests/sessions.test.sh", "R3.AC2"]
      expect_output: "ok    criterion holds (agent-session-tracing R3.AC2)"
      covers: ["R3.AC2"]
    - command: ["bash", "tests/sessions.test.sh", "R3.AC5"]
      expect_output: "ok    criterion holds (agent-session-tracing R3.AC5)"
      covers: ["R3.AC5"]
    - command: ["bash", "tests/sessions.test.sh", "R3.AC6"]
      expect_output: "ok    criterion holds (agent-session-tracing R3.AC6)"
      covers: ["R3.AC6"]
  - Notes: the Claude Code folders (`CLAUDE_CONFIG_DIR`, the 200-character rule with `os.listdir`), the reader of Claude Code lines, the held response with its checkpoint, the late part of a delivered response, and the skipping of unreadable folders and files. Checks:
    - `R1.AC2`: a Claude Code file `c-sess` with the responses `msg-1` and `msg-2` and a prompt after them under `$SCRATCH/home/.claude/projects/`: `--once` sends two `agent.turn` spans with the `spanId` values `turn claude/c-sess msg-1` and `msg-2`. In a second scratch factory, one file with two responses under `$SCRATCH/cc/projects/<its folder>/` and one under its `$SCRATCH/home/.claude/projects/<its folder>/`, `--once` with `CLAUDE_CONFIG_DIR=$SCRATCH/cc` sends exactly the two turns of the first.
    - `R1.AC4`: a pi file and a Claude Code file in the folders named after `$SCRATCH/other`, a Claude Code file in `<the Claude Code folder of $F>/subagents/`, and a pi file of `$F` with response `p-1`: `--once` sends exactly the turn of `p-1`.
    - `R1.AC6`: in the pi folder of `$F`, a readable file with two responses and a folder named `bad.jsonl`; when `id -u` is not 0, also a pi file made `chmod 000` and a Claude Code folder of `$F` made `chmod 000` with a file in it: `--once` exits 0, the spans received are exactly the two turns of the readable file, and `last.json` says `"ok": true`. The modes are given back before the scratch folder is removed.
    - `R1.AC8`: a pi file with two responses and a Claude Code file whose last response is held (its file just written): the `cksum` and `st_mtime_ns` of each file are taken; `--once`; `cursors.json` removed, `--daemon --interval 0.2`, poll until the two pi turns arrived again (by their `spanId`; a request of another kind does not end the wait), `--stop`: both values of both files are as before, after each of the two runs.
    - `R2.AC1`: a pi file with three responses gives three `agent.turn` spans; a Claude Code response `msg-a` of three part lines and a prompt gives one; a Claude Code response `msg-b` of a part with `tool_use` `tu-1`, the `tool_result` of `tu-1`, a part with `tool_use` `tu-2`, the `tool_result` of `tu-2` and a prompt gives one `agent.turn` and two `agent.tool_call` spans whose `parentSpanId` is the turn's `spanId`; two `assistant` lines without `message.id` and a prompt give two `agent.turn` spans. Each case is a file of its own.
    - `R2.AC12`: a Claude Code file: a prompt at `2026-01-01T00:00:01.25+00:00`, the parts of a response at `2026-01-01T00:00:02.000Z` and `2026-01-01T00:00:03.123456789Z`, a prompt at `2026-01-01T00:00:04.000Z`: the turn has `"1767225601250000000"`/`"1767225603123456789"`. A second file whose first line is a response at `2026-01-01T00:00:05.250Z`, then a prompt: `"1767225605250000000"`/`"1767225605250000000"`.
    - `R2.AC13`: a Claude Code file ending with the first part of `msg-h` at `2026-01-01T00:00:01.000Z`: `--once` sends no `agent.turn`; its second part at `2026-01-01T00:00:02.500Z` and a `system` line appended: `--once` sends none; a prompt appended: `--once` sends one `agent.turn`, `turn claude/<file> msg-h`, with `endTimeUnixNano` `"1767225602500000000"`. In a second scratch factory, a file that ends the same way: `--once` sends no `agent.turn`; after `os.utime` sets its modification time 61 seconds back, `--once` sends its turn.
    - `R3.AC1`: a pi response with two tool calls and their two results gives two `agent.tool_call` spans; a Claude Code response with two `tool_use` parts, their two `tool_result` parts and a prompt gives two.
    - `R3.AC2`: in the files of `R3.AC1`, the `parentSpanId` of each tool call span equals the computed `spanId` of its response's turn, and its `traceId` equals the turn's.
    - `R3.AC5`: a Claude Code `tool_use` part on a line at `2026-01-01T00:00:10.000Z`, its `tool_result` on a line at `2026-01-01T00:00:12.500Z`, then a prompt: the tool call span has `"1767225610000000000"`/`"1767225612500000000"`.
    - `R3.AC6`: a pi result with `isError` true and a Claude Code `tool_result` with `is_error` true give tool call spans with `status.code` 2; a pi result with `isError` false and a Claude Code result without `is_error` give spans with no `status.code` 2.

- [x] 4. Give turns and tool calls their `gen_ai.*`, token, cost and agent attributes, and send compactions
  - Requirements: `R2.AC2`, `R2.AC3`, `R2.AC4`, `R2.AC5`, `R2.AC6`, `R2.AC7`, `R2.AC8`, `R2.AC9`, `R2.AC10`, `R2.AC14`, `R2.AC15`, `R3.AC3`
  - Design: Architecture ("The records": the table of `agent.turn`, numbers of a record, agent attributes, `agent.tool_call`, `agent.compaction`; "Claude Code responses": the late part)
  - Verification:
    - command: ["bash", "tests/sessions.test.sh", "R2.AC2"]
      expect_output: "ok    criterion holds (agent-session-tracing R2.AC2)"
      covers: ["R2.AC2"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC3"]
      expect_output: "ok    criterion holds (agent-session-tracing R2.AC3)"
      covers: ["R2.AC3"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC4"]
      expect_output: "ok    criterion holds (agent-session-tracing R2.AC4)"
      covers: ["R2.AC4"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC5"]
      expect_output: "ok    criterion holds (agent-session-tracing R2.AC5)"
      covers: ["R2.AC5"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC6"]
      expect_output: "ok    criterion holds (agent-session-tracing R2.AC6)"
      covers: ["R2.AC6"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC7"]
      expect_output: "ok    criterion holds (agent-session-tracing R2.AC7)"
      covers: ["R2.AC7"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC8"]
      expect_output: "ok    criterion holds (agent-session-tracing R2.AC8)"
      covers: ["R2.AC8"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC9"]
      expect_output: "ok    criterion holds (agent-session-tracing R2.AC9)"
      covers: ["R2.AC9"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC10"]
      expect_output: "ok    criterion holds (agent-session-tracing R2.AC10)"
      covers: ["R2.AC10"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC14"]
      expect_output: "ok    criterion holds (agent-session-tracing R2.AC14)"
      covers: ["R2.AC14"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC15"]
      expect_output: "ok    criterion holds (agent-session-tracing R2.AC15)"
      covers: ["R2.AC15"]
    - command: ["bash", "tests/sessions.test.sh", "R3.AC3"]
      expect_output: "ok    criterion holds (agent-session-tracing R3.AC3)"
      covers: ["R3.AC3"]
  - Notes: the attributes are read from the received spans as OTLP values: a count as `intValue` (a text of digits), a cost as `doubleValue`, a name as `stringValue`. Checks:
    - `R2.AC2`: a pi file of conversation `s-one`, a response with `model` `m-one` and `provider` `p-one`: `gen_ai.operation.name` `chat`, `gen_ai.provider.name` `p-one`, `gen_ai.request.model` `m-one`, `gen_ai.conversation.id` `s-one`; after a `model_change` line with `provider` `p-two` and `modelId` `m-three`, a response without `model` and `provider`: `p-two` and `m-three`. A Claude Code file `c-sess` with a response of model `c-model`: `chat`, `anthropic`, `c-model`, `c-sess`.
    - `R2.AC3`: a pi response with `responseModel` `m-two` has `gen_ai.response.model` `m-two`; a pi response without it has no such attribute; a Claude Code response of model `c-model` has `c-model`.
    - `R2.AC4`: a pi response with `usage` `input` 4, `output` 196, `cacheRead` 1305, `cacheWrite` 5824, and a Claude Code response with `input_tokens` 4, `output_tokens` 196, `cache_read_input_tokens` 1305, `cache_creation_input_tokens` 5824: each has `gen_ai.usage.output_tokens` `"196"`, `gen_ai.usage.cache_read.input_tokens` `"1305"`, `gen_ai.usage.cache_creation.input_tokens` `"5824"` and `gen_ai.usage.input_tokens` `"7133"`, all four as `intValue`; a pi response without `usage` has the four at `"0"`.
    - `R2.AC5`: a Claude Code response `msg-t` of three part lines, each with `output_tokens` 50, and a prompt: one turn with `gen_ai.usage.output_tokens` `"50"`. A second file: the first part of `msg-late` with `output_tokens` 7; its modification time set 61 seconds back; `--once` sends its turn; a later part of `msg-late` with `output_tokens` 9 and a `tool_use` `tu-late`, the `tool_result` of `tu-late` and a prompt appended; `--once` sends no `agent.turn` and one `agent.tool_call` whose `parentSpanId` is `turn claude/<file> msg-late`; over both runs that turn arrived once, with `"7"`.
    - `R2.AC6`: a pi response with `usage.cost.total` 0.033317 has `factory.cost.estimated_usd` `{"doubleValue": 0.033317}`; one with `usage.cost.total` 2, written as the JSON integer `2`, has `{"doubleValue": 2}` (a `doubleValue` key, not `intValue`); a Claude Code response has no such attribute.
    - `R2.AC7`: the turn and tool call spans of a pi file have `agent.kind` `pi`; those of a Claude Code file `claude`.
    - `R2.AC8`: a pi file with a `session_info` line named `wf-spec` and a Claude Code file with an `agent-name` line whose `agentName` is `wf-impl`: their turns have `agent.name` and `gen_ai.agent.name` `wf-spec` and `wf-impl`; the turns of a pi file without `session_info` have neither attribute.
    - `R2.AC9`: `team.tsv` with the row `wf-spec<TAB>spec<TAB>pi<TAB>all<TAB>--x`: the turns of the session named `wf-spec` have `agent.role` `spec`; those of a session named `wf-none` have no `agent.role`.
    - `R2.AC10`: `state/panes.tsv` with the row `wf-spec<TAB>p-7<TAB>t-1`: the turns of `wf-spec` have `agent.pane` `p-7`; those of `wf-none` have no `agent.pane`.
    - `R2.AC14`: a pi `compaction` line with `usage` `input` 1, `output` 2, `cacheRead` 3, `cacheWrite` 4 gives one `agent.compaction` span, `compaction pi/<file> <its id>`, with the four token attributes `"2"`, `"3"`, `"4"` and `"8"`; a Claude Code `system` line with `subtype` `compact_boundary` gives one `agent.compaction` span, `compaction claude/<file> <its uuid>`, with no attribute whose name starts with `gen_ai.usage.`.
    - `R2.AC15`: a pi response with `responseId` `r-one` has `gen_ai.response.id` `r-one`; one without has no such attribute; a Claude Code response `msg-one` has `msg-one`.
    - `R3.AC3`: `team.tsv` and `state/panes.tsv` as in `R2.AC9` and `R2.AC10`; a pi session named `wf-spec` with a call of the tool `bash` of id `toolu_x` and its result: the tool call span has `gen_ai.operation.name` `execute_tool`, `gen_ai.tool.name` `bash`, `gen_ai.tool.call.id` `toolu_x`, `agent.name` `wf-spec`, `agent.kind` `pi`, `agent.role` `spec` and `agent.pane` `p-7`.

- [x] 5. Put each response in the trace of its item
  - Requirements: `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC4`, `R4.AC5`, `R4.AC6`, `R4.AC7`, `R4.AC8`, `R4.AC9`, `R6.AC6`, `NFR4`
  - Design: Architecture ("Prompts and the item of a response", "The records": item attributes)
  - Verification:
    - command: ["bash", "tests/sessions.test.sh", "R4.AC1"]
      expect_output: "ok    criterion holds (agent-session-tracing R4.AC1)"
      covers: ["R4.AC1"]
    - command: ["bash", "tests/sessions.test.sh", "R4.AC2"]
      expect_output: "ok    criterion holds (agent-session-tracing R4.AC2)"
      covers: ["R4.AC2"]
    - command: ["bash", "tests/sessions.test.sh", "R4.AC3"]
      expect_output: "ok    criterion holds (agent-session-tracing R4.AC3)"
      covers: ["R4.AC3"]
    - command: ["bash", "tests/sessions.test.sh", "R4.AC4"]
      expect_output: "ok    criterion holds (agent-session-tracing R4.AC4)"
      covers: ["R4.AC4"]
    - command: ["bash", "tests/sessions.test.sh", "R4.AC5"]
      expect_output: "ok    criterion holds (agent-session-tracing R4.AC5)"
      covers: ["R4.AC5"]
    - command: ["bash", "tests/sessions.test.sh", "R4.AC6"]
      expect_output: "ok    criterion holds (agent-session-tracing R4.AC6)"
      covers: ["R4.AC6"]
    - command: ["bash", "tests/sessions.test.sh", "R4.AC7"]
      expect_output: "ok    criterion holds (agent-session-tracing R4.AC7)"
      covers: ["R4.AC7"]
    - command: ["bash", "tests/sessions.test.sh", "R4.AC8"]
      expect_output: "ok    criterion holds (agent-session-tracing R4.AC8)"
      covers: ["R4.AC8"]
    - command: ["bash", "tests/sessions.test.sh", "R4.AC9"]
      expect_output: "ok    criterion holds (agent-session-tracing R4.AC9)"
      covers: ["R4.AC9"]
    - command: ["bash", "tests/sessions.test.sh", "R6.AC6"]
      expect_output: "ok    criterion holds (agent-session-tracing R6.AC6)"
      covers: ["R6.AC6", "NFR4"]
  - Notes: `ctx.items` read from `board/STATUS.md` once per cycle by the rule of the design; the sticky item of a session; the worktree names of the tool calls' arguments; the holders. The test writes `$F/board/STATUS.md` with a `## Items` table in the header of the template (`| # | Item | Feature | Phase | Holder | Waiting for |`), whose rows are, unless a check says otherwise: `A`, Feature `core`, Phase `implementation (task 3)`, Holder `wf-impl`; `C`, Feature `session-tracing`, Phase `spec`, Holder `wf-spec`. Sessions are pi files unless a check says otherwise; a session with no `session_info` has no agent. Each `traceId` is compared with `tid <rid> <item>` or `tid <rid>`. Checks:
    - `R4.AC1`: an unnamed session: the prompt `Item C: read the board`, two responses: both turns have the `traceId` of item `C`. A Claude Code file with the same prompt and one response, then a prompt: item `C` too.
    - `R4.AC2`: three unnamed sessions: the prompt `go on with board/A-core.md` and a response: item `A`; the prompt `read board/A-otel-core-and-exporter.md` and a response: item `A`; the prompt `compare board/A-x.md and board/C-y.md` and a response: the round.
    - `R4.AC3`: an unnamed session: `Item C: start`, a response, `continue`, a response, `Item A: start`, a response: the three turns have the `traceId` of `C`, `C` and `A`.
    - `R4.AC4`: an unnamed session without prompt: a response whose tool call has the arguments `{"path": "wt/repo/core/x.py"}`, and its result: the turn has the `traceId` of `A`; a second response whose tool calls name `wt/repo/core/y.py` and `wt/repo/session-tracing/z.py`, and their results: the round.
    - `R4.AC5`: a session named `wf-impl`, without naming prompt or path, with `wf-impl` the holder of `A` only: its turn has the `traceId` of `A`. With `board/STATUS.md` rewritten so that `wf-impl` holds `A` and `C`, a new session of `wf-impl`: the round.
    - `R4.AC6`: an unnamed session, a prompt `hello` and a response that calls `bash` with `{"command": "ls"}`: the turn has the `traceId` of the round.
    - `R4.AC7`: the sessions of `R4.AC1` (item `C`), `R4.AC4` (item `A`, the first response), `R4.AC5` (item `A`, holder) and `R4.AC6`, in one factory: the turns carry `factory.item.id` `C`, `A`, `A`, `factory.item.phase` `spec`, `implementation`, `implementation`, and `factory.item.source` `prompt`, `path`, `holder`; the turn of `R4.AC6` has none of the three attributes; the tool call span of the `R4.AC4` response carries `factory.item.id` `A` and `factory.item.source` `path`.
    - `R4.AC8`: `board/STATUS.md` removed: an unnamed session with `Item C: go` and a response: `--once` exits 0 and the turn has the `traceId` of the round. A second factory: `Item C: go` and a response, `--once` (item `C`); `board/STATUS.md` removed; a response appended; `--once` exits 0 and the new turn has the `traceId` of the round.
    - `R4.AC9`: an unnamed session: `Item C: start`, a response, a pi `compaction` line: the `agent.compaction` span has the `traceId` of `C`; an unnamed session with a `compaction` line and no prompt: the round.
    - `R6.AC6`: `FACTORY_OTEL_CAPTURE=metadata`, an unnamed session without naming prompt: a response that calls `read` with `{"path": "wt/repo/core/marker-file.py"}`, and its result: no received body holds `marker-file`, and the turn has the `traceId` of `A`.

- [x] 6. Link the spans of an item to the round
  - Requirements: `R5.AC1`, `R5.AC2`, `R5.AC3`
  - Design: Architecture ("The records": identifiers, links; "Changes to the mapping of `otel-core-and-exporter`")
  - Verification:
    - command: ["bash", "tests/sessions.test.sh", "R5.AC1"]
      expect_output: "ok    criterion holds (agent-session-tracing R5.AC1)"
      covers: ["R5.AC1"]
    - command: ["bash", "tests/sessions.test.sh", "R5.AC2"]
      expect_output: "ok    criterion holds (agent-session-tracing R5.AC2)"
      covers: ["R5.AC2"]
    - command: ["bash", "tests/sessions.test.sh", "R5.AC3"]
      expect_output: "ok    criterion holds (agent-session-tracing R5.AC3)"
      covers: ["R5.AC3"]
  - Notes: `links` on a span record, mapped by `to_span` to OTLP `links` and kept by `_check_record` for a spool line; `round_span_id`. Checks:
    - `R5.AC1`: the session of `R4.AC1`: each turn has exactly one entry in `links`, whose `traceId` is `tid <rid>` and whose `spanId` is `round_span`, 16 hex characters not all zero.
    - `R5.AC2`: a pi session with `Item C: one` and a response, `--once`; then a Claude Code session with `Item A: two`, a response and a prompt, `--once`: the `spanId` of the two links are equal, and equal to `round_span`.
    - `R5.AC3`: the session of `R4.AC6`: its turn has no `links` key or an empty list. Contrast: a span of the spool without `links` arrives without `links` too.

- [x] 7. Export prompts, thinking, completions, arguments and results only in `full` capture
  - Requirements: `R6.AC1`, `R6.AC2`, `R6.AC3`, `R6.AC4`, `R6.AC5`, `NFR4`
  - Design: Architecture ("The records": content; "Reading a session file": texts read again with `seek`)
  - Verification:
    - command: ["bash", "tests/sessions.test.sh", "R6.AC1"]
      expect_output: "ok    criterion holds (agent-session-tracing R6.AC1)"
      covers: ["R6.AC1", "NFR4"]
    - command: ["bash", "tests/sessions.test.sh", "R6.AC2"]
      expect_output: "ok    criterion holds (agent-session-tracing R6.AC2)"
      covers: ["R6.AC2"]
    - command: ["bash", "tests/sessions.test.sh", "R6.AC3"]
      expect_output: "ok    criterion holds (agent-session-tracing R6.AC3)"
      covers: ["R6.AC3"]
    - command: ["bash", "tests/sessions.test.sh", "R6.AC4"]
      expect_output: "ok    criterion holds (agent-session-tracing R6.AC4)"
      covers: ["R6.AC4", "NFR4"]
    - command: ["bash", "tests/sessions.test.sh", "R6.AC5"]
      expect_output: "ok    criterion holds (agent-session-tracing R6.AC5)"
      covers: ["R6.AC5"]
  - Notes: the texts go under `content`, so `otel-core-and-exporter` cleans them. The markers: `prompt-marker-11`, `thinking-marker-12`, `text-marker-13`, `args-marker-14`, `result-marker-15`. A *marker session* is a pi file and a Claude Code file, each with a prompt holding `prompt-marker-11`, a response with a thinking part holding `thinking-marker-12`, a text part holding `text-marker-13` and a tool call whose arguments hold `args-marker-14`, the tool's result holding `result-marker-15`, a second response with a text part, and, in Claude Code, a prompt at the end. Checks:
    - `R6.AC1`: the marker session with `FACTORY_OTEL_CAPTURE` unset, then in a new factory with `metadata`: the turns and tool calls arrive, and no received body holds any of the five markers.
    - `R6.AC2`: the marker session in `full`: the first turn of each file has `factory.prompt` holding `prompt-marker-11`, `factory.thinking` holding `thinking-marker-12` and `factory.completion` holding `text-marker-13`; the second turn, which follows a tool result, has no `factory.prompt`, and none of its attributes holds `prompt-marker-11`. A pi file whose prompt `prompt-marker-21` is exported by a first `--once` and whose response is appended before a second `--once`: that turn has `factory.prompt` holding `prompt-marker-21`. A Claude Code response whose thinking `thinking-marker-31` and text `text-marker-32` are on two part lines: its turn holds both.
    - `R6.AC3`: the marker session in `full`: each tool call span has `gen_ai.tool.call.arguments` holding `args-marker-14` and `gen_ai.tool.call.result` holding `result-marker-15`. A pi response with a call whose arguments hold `args-marker-41`, exported by a first `--once`, and its result appended before a second: that tool call span has the arguments marker.
    - `R6.AC4`: `full`; a pi call whose arguments hold `Authorization: <Bearer sample>` and whose result holds a `ghp_` sample: no received body holds the token of either sample, and the two attributes hold `[REDACTED]`.
    - `R6.AC5`: `full`; a pi call whose result is 70000 bytes of `r`: its `gen_ai.tool.call.result` arrives with at most 65536 bytes, its tool call span has `truncated` = `{"boolValue": true}`, and the turn of its response has no `truncated` attribute.

- [x] 8. Send each span once across batches, restarts and failed cycles
  - Requirements: `R7.AC1`, `R7.AC2`, `R7.AC4`, `NFR5`, `NFR6`
  - Design: Architecture ("Batches", "The cursor of a session file", "Where the cycle reads sessions")
  - Verification:
    - command: ["bash", "tests/sessions.test.sh", "R7.AC1"]
      expect_output: "ok    criterion holds (agent-session-tracing R7.AC1)"
      covers: ["R7.AC1", "NFR5", "NFR6"]
    - command: ["bash", "tests/sessions.test.sh", "R7.AC2"]
      expect_output: "ok    criterion holds (agent-session-tracing R7.AC2)"
      covers: ["R7.AC2", "NFR5"]
    - command: ["bash", "tests/sessions.test.sh", "R7.AC4"]
      expect_output: "ok    criterion holds (agent-session-tracing R7.AC4)"
      covers: ["R7.AC4", "NFR5"]
  - Notes: batches of at most 500 records or 4 MiB of texts, cut at the checkpoint of a held response; the entry saved only after every request of the batch got a 2xx. Checks:
    - `R7.AC1`: a pi file with responses `p-1` and `p-2`, `--once`; `p-3` appended, `--once`: the second run sends exactly the turn of `p-3`. A Claude Code file of 300 responses `msg-000` to `msg-299`, each with one `tool_use` and its `tool_result`, then a prompt: one `--once` exits 0, sends 300 `agent.turn` and 300 `agent.tool_call` spans, each computed `spanId` exactly once, over 2 or more requests on `/v1/traces`, none with more than 500 spans; a second `--once` sends nothing.
    - `R7.AC2`: a pi file with responses `p-1` and `p-2`; `--daemon --interval 0.2`; poll until both turns arrived; `--stop`; `p-3` appended; `--daemon --interval 0.2`; poll until the turn of `p-3` arrived; `--stop`: over all requests, the turn `spanId` values are exactly the three computed ones, each once.
    - `R7.AC4`: a pi file with two responses, each with one tool call and its result, and a Claude Code file with one response with one tool call, its result and a prompt; answer 503: `--once` exits 1; answer 200: `--once` exits 0: the second run sends every `agent.turn` and `agent.tool_call` span of both files, and its set of `spanId` values equals the set computed by the test, and holds every `spanId` that the first attempt sent (the first attempt stops at its first failed request, so it may have sent the spans of one file only).

- [x] 9. The whole suite passes under both `PATH`s
  - Requirements: `NFR1`, `C5`, `C6`
  - Design: Verification Plan
  - Verification:
    - command: ["bash", "tests/run.sh"]
      expect_output: "ok    every criterion of agent-session-tracing holds (55)"
      covers: ["NFR1", "C5"]
      timeout: 25m
    - command: ["env", "PATH=/usr/bin:/bin:/usr/sbin:/sbin", "bash", "tests/run.sh"]
      expect_output: "ok    every criterion of agent-session-tracing holds (55)"
      covers: ["NFR1", "C5"]
      timeout: 25m
    - command: ["sh", "-c", "found=$(find scripts tests -name __pycache__ -o -name '*.pyc'); test -z \"$found\" && echo no-bytecode-in-scripts-or-tests"]
      expect_output: "no-bytecode-in-scripts-or-tests"
      covers: ["NFR1"]
    - command: ["sh", "-c", "test -f tests/sessions.test.sh || exit 1; if grep -n -E '(^|[^A-Za-z0-9_}.-])/(Users|home)/[A-Za-z]|192\\.168\\.' scripts/telemetry.py tests/sessions.test.sh; then exit 1; fi; echo no-user-path-or-lan-address"]
      expect_output: "no-user-path-or-lan-address"
      covers: ["C6"]
  - Notes: `tests/run.sh` is the repository's own command: `tests/lint.sh` and every test file, this one with no argument. The expected line is printed only by a run of the whole session test in which all 55 criteria held, and `tests/run.sh` exits 0 only when every other file passed too, `tests/telemetry.test.sh` of `otel-core-and-exporter` included. Under `PATH=/usr/bin:/bin:/usr/sbin:/sbin` the run uses the system's `bash` and `python3` (3.9 on macOS). The third step reads the tree after both runs: no Python run left bytecode. The last step reads the two changed files for a user home path or a private LAN address. Before this feature a full run took 217 seconds under the default `PATH` and 158 seconds under the system's; the session test is expected to add one to two minutes.
