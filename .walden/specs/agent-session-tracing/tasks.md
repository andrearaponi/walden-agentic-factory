---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-11T01:47:04Z
last_modified: 2026-12-11T01:47:04Z
approved_fingerprint: sha256:60088d61aee644a60492626c009037d968f6448ea30b8bdb85fbc48853afb5b8
source_design_approved_at: 2026-12-11T01:00:12Z
source_design_fingerprint: sha256:3adb55c42c7eb8e3221f6b5a90d809c5590fa9a24a393f3ee35274db9bfc10fe
---

# Implementation Plan

Conventions of every task below:

- **Files.** One script changes and one test file is new: `scripts/telemetry.py` (the session sources, the `links` mapping, a reader of the Items table) and `tests/sessions.test.sh`. No other file changes; `tests/mock-collector.py` and `tests/lib.sh` are used as they are. `tests/lint.sh` runs `bash -n` and `shellcheck` on the test file and compiles the script, so both stay clean at every task.
- **Running one criterion.** `bash tests/sessions.test.sh` runs every check. `bash tests/sessions.test.sh <criterion> ...`, such as `R2.AC4`, runs only the checks of the criteria it names. A name that is not one of the 96 criteria of `requirements.md` prints a `FAIL` line and makes the file exit 1, so a misspelt selector cannot pass. Each criterion's checks live in one function that makes its own scratch factory (`new_factory` of `tests/lib.sh`), its own mock collector and its own session files, so it runs alone and in any order.
- **The line a proof matches.** Every check of a criterion ends its name with the marker `(agent-session-tracing <criterion>)`. The function of a criterion starts with a helper that notes the count of checks, and ends with a helper that prints `ok    criterion holds (agent-session-tracing <criterion>)` only when at least one check ran since the start and none failed, and `FAIL  criterion holds (...)` otherwise. A proof matches that `ok` line and the exit status 0 of `finish`, so a missing function, a function without checks, a skipped criterion or a failed check cannot pass. The closing parenthesis is part of the marker: `R1.AC1)` is not a substring of `R1.AC10)`.
- **The whole file.** Run with no argument, the file ends with one more check, `every criterion of agent-session-tracing holds (96)`, which passes only when the closing `ok` line of each of the 96 criteria, listed literally in the test, was printed in this run. The end-to-end proof (task 9) matches it.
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

- **Revision `session-trace-hierarchy` (tasks 10 to 16, and the changed steps of task 9).** Tasks 1 to 9 were completed in round `wf-otel-r1`. The revision adds tasks 10 to 16 and changes the steps of task 9: the whole `tests/run.sh` runs once per round, at integration, so task 9 runs the test files that this feature touches, each once, and its count of criteria becomes 96.
  - **Files of the revision.** `scripts/telemetry.py` (the turns, the sessions, the closing pass, `--final`, the roots, the spool parent and scope, the dispatch links, the completed first-version cursor entries), `bin/factory close` (replacing stage-0 `close.py` in stage-2 revision `readers-out`), section 11 of `references/running.md` (task 16), `tests/sessions.test.sh` (the 41 new criteria, the rewritten checks of the changed ones, the helpers `final` and `named`, the identifier formulas of the design, the closing count `96`), and, only where one of their checks reads a span this revision changes, `tests/telemetry-round.test.sh` and `tests/formats.test.sh` (task 16), `tests/hooks.test.sh` (`c_R2_AC1` and `c_R9_AC8`, task 13) and `tests/telemetry.test.sh` (`c_R5_AC2` and `c_R5_AC5`, task 14). `tests/mock-collector.py` and `tests/lib.sh` are used as they are. No other file.
  - **New criteria.** `R8.AC1` to `R8.AC7`, `R9.AC1` to `R9.AC8`, `R10.AC1` to `R10.AC11`, `R11.AC1` to `R11.AC6`, `R12.AC1` to `R12.AC5` and `R13.AC1` to `R13.AC4` are added to `CRITERIA` in the order of `requirements.md`. Until a criterion is in the list, its selector prints `FAIL  unknown criterion: <id>` and the file exits 1. Their proofs match the closing `ok    criterion holds (...)` line.
  - **Changed criteria.** A response is now a `gen_ai.chat` span under the `agent.turn` span of its turn, so the 41 criteria whose text the revision changed (`R1.AC1`, `R1.AC2`, `R1.AC6`, `R1.AC8`, `R2.AC1` to `R2.AC4`, `R2.AC6` to `R2.AC13`, `R2.AC15`, `R3.AC2`, `R3.AC3`, `R3.AC7`, `R4.AC1` to `R4.AC8`, `R5.AC1`, `R5.AC3`, `R6.AC1`, `R6.AC2`, `R6.AC5`, `R6.AC6`, `R7.AC1` to `R7.AC7`) get their checks rewritten. Their closing `ok` line is already printed on today's code, so their proofs in tasks 10 to 12 match the line of one new check, quoted in full in the task, that names a span or a run this revision adds (`gen_ai.chat`, `agent.session`, `--final`), so it cannot be printed before that check exists and holds. The closing line of each is still matched by tasks 1 to 8, which `walden verify` runs again. A criterion whose text did not change but whose checks read on `agent.turn` what is now on `gen_ai.chat` (the tokens of `R2.AC5`, the texts of `R6.AC3` and `R6.AC4`) has its checks moved to `gen_ai.chat` in task 10; its proof stays that of tasks 1 to 8.
  - **Helpers.** `final` runs `$F/bin/telemetry.py --final` with the scratch `HOME`, as `once` runs `--once`; `named <span name>` selects the received spans of that name; the Python prelude of `q` computes, with `hashlib`, the identifiers of the design ("Identifiers": `gen_ai.chat`, `agent.session` with its key and stretch, `factory.item`, `round_span`) beside those of the first version, with the zero rule. A check names a span by its computed `spanId`.
  - **Ended sessions without the clock.** A check makes a session file end by adding a second file of the same agent whose first line is later than the last line of the first (`R9.AC1`), or by `--final`. A Claude Code response is released by a following line, by `os.utime` 61 seconds back, or by `--final`. No check waits for the clock.
  - **Proofs run when the revision's tasks were written.** Every proof of tasks 9 to 16 was run once on this worktree at `b2ee163` (the code of round `wf-otel-r1`, with the approved requirements and design of this revision and these tasks; no code of the revision). The 42 steps of new criteria printed `FAIL  unknown criterion: <id>` and exited 1. The 42 steps of changed criteria (one per criterion, and a second one for `R7.AC1`) printed the closing `ok` line of their criterion and not the quoted check (exit 0, under 1.1 seconds each), so they fail for the reason of their task. The step of task 16 printed `missing or wrong: ['gen_ai.chat', 'agent.session', 'factory.item', 'factory.round', '--final']`; on a copy of the guide with the four rows and a sentence on `--final`, the same command printed the expected line. Task 9: the run of `tests/sessions.test.sh` under the system's `PATH` took 29 seconds and ended `ok    every criterion of agent-session-tracing holds (55)`, not `(96)`, so it fails until the 41 criteria are in. The other steps hold today, as guards must, and their task fails through that one: `tests/lint.sh` 7 seconds, `tests/telemetry.test.sh` 33, `tests/hooks.test.sh` 100, `tests/lifecycle.test.sh` 129, `tests/formats.test.sh` 4, `tests/close.test.sh` 9, `tests/telemetry-round.test.sh` 13, and the two guards on the tree. After round 0 of the tasks (findings 0.12 to 0.17), the changed and added steps were run once more at `7e61355` with today's code: the quoted checks of `R3.AC2` and of the first `R7.AC1` step, the two steps of `tests/hooks.test.sh` in task 13 (`R2.AC1` 1 second, `R9.AC8` 7 seconds) and the two of `tests/telemetry.test.sh` in task 14 (under 1 second each) print their criterion's checks and closing line but not the quoted one, so they fail for the reason of their task; task 16's step, now reading only the table "What is exported" and the paragraph on the daemon, prints the same `missing or wrong` line, prints the expected line on a copy of the guide with the four rows and `--final` in that paragraph, and prints `missing or wrong: ['--final']` on a copy that names `--final` elsewhere in the section. Task 9 takes about six minutes; the 84 selector steps of tasks 10 to 15 took 24 seconds on today's code, and `tests/sessions.test.sh` is expected to grow to about three minutes with the revision's checks.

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

- **Revision `tool-call-diagnostics` (tasks 17 to 22, and the count of task 9).** The revision `session-trace-hierarchy` comes first: its tasks 10 to 16 are carried out, and its branch merged, before these. Tasks 17 to 22 add 30 criteria, so the count of task 9 becomes 126.
  - **Files of the revision.** `scripts/telemetry.py` (queued prompts, the reading of a shell command and its kind, the error type, exit code and status message of a failed tool call, the failed calls of the model and the inferred model, the compaction attributes and times, the skills, the completed cursor entries of `session-trace-hierarchy`) and `tests/sessions.test.sh` (the 30 new criteria, the rewritten check of `R2.AC3`, a check added to `R7.AC1`, the closing count `126`). No other file: the revision adds attributes and statuses to the spans of a session, which no check of another feature reads (round 0 of the design, Reach).
  - **New criteria.** `R2.AC16`, `R4.AC10`, `R13.AC5`, `R14.AC1` to `R14.AC7`, `R15.AC1` to `R15.AC6`, `R16.AC1` to `R16.AC7`, `R17.AC1` to `R17.AC4` and `R18.AC1` to `R18.AC3` are added to `CRITERIA` in the order of `requirements.md`. Until a criterion is in the list its selector prints `FAIL  unknown criterion: <id>`; their proofs match its closing line.
  - **Changed criteria.** `R2.AC3`'s check now asks that a response with `responseModel` carry no `factory.model.inferred`; its proof in task 20 matches the line of that new check, quoted in full. `R7.AC1` gains a check of a cursor entry in the shape of `session-trace-hierarchy`, quoted in task 17.
  - **Failed results.** The checks of `R14` write made-up failed results that hold the texts of pi 1.5.2, Claude Code 2.1.337 and `bin/with-lock.sh` named in the design ("Why a tool call failed"); a marker sits in a line that the fixed message replaces, and a secret is built from pieces (`C4`).
  - **Proofs run when the revision's tasks were written.** Every proof of tasks 17 to 22, and the changed first step of task 9, was run once on this worktree at `f838c5f` (the code of round `wf-otel-r1`, with the approved documents of both revisions; no code of either revision). The 30 steps of new criteria printed `FAIL  unknown criterion: <id>`. The quoted checks of `R2.AC3` and `R7.AC1` were not printed (their criteria's checks and closing lines were, exit 0, about 1 second each), so they fail for the reason of their task. The 32 steps took 1.5 seconds. After round 0 of the tasks (findings 0.9 to 0.12, checks added to `R4.AC10`, `R14.AC6`, `R15.AC5` and `R18.AC1`, whose commands are unchanged), the steps of tasks 17, 19, 20 and 22 were run once more at the merge of `c9d38ed`, with the same results. Task 9's first step, `tests/sessions.test.sh` under the system's `PATH`, took 28 seconds and ended `(55)`, not `(126)`; its other steps are unchanged by this revision.

- [x] 9. The test files this feature touches pass, under both `PATH`s for its own file, and the tree stays clean
  - Requirements: `NFR1`, `C5`, `C6`, `C8`
  - Design: Verification Plan, Test harness, Shared files
  - Verification:
    - command: ["env", "PATH=/usr/bin:/bin:/usr/sbin:/sbin", "bash", "tests/sessions.test.sh"]
      expect_output: "ok    every criterion of agent-session-tracing holds (126)"
      covers: ["NFR1", "C5"]
      timeout: 15m
    - command: ["bash", "tests/lint.sh"]
      expect_output: " passed, 0 failed"
      covers: ["C5", "NFR1"]
      timeout: 10m
    - command: ["bash", "tests/telemetry.test.sh"]
      expect_output: "ok    every criterion of otel-core-and-exporter holds ("
      covers: ["C5"]
      timeout: 15m
    - command: ["bash", "tests/hooks.test.sh"]
      expect_output: "ok    every criterion of script-event-hooks holds ("
      covers: ["C5"]
      timeout: 15m
    - command: ["bash", "tests/lifecycle.test.sh"]
      expect_output: "ok    every criterion of factory-metrics-and-lifecycle holds ("
      covers: ["C5"]
      timeout: 15m
    - command: ["bash", "tests/formats.test.sh"]
      expect_output: " passed, 0 failed"
      covers: ["C5"]
      timeout: 10m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC8_FinalExportBoundedKillsProcessGroup$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC8_FinalExportBoundedKillsProcessGroup"
      covers: ["C5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_EndToEnd_Binary$", "./internal/cli"]
      expect_output: "--- PASS: TestClose_EndToEnd_Binary"
      covers: ["C5"]
    - command: ["bash", "tests/telemetry-round.test.sh"]
      expect_output: "ok    every criterion of otel-docs-and-integration-tests holds ("
      covers: ["C5", "C8"]
      timeout: 15m
    - command: ["sh", "-c", "found=$(find scripts tests -name __pycache__ -o -name '*.pyc'); test -z \"$found\" && echo no-bytecode-in-scripts-or-tests"]
      expect_output: "no-bytecode-in-scripts-or-tests"
      covers: ["NFR1"]
    - command: ["sh", "-c", "test -f tests/sessions.test.sh || exit 1; if grep -n -E '(^|[^A-Za-z0-9_}.-])/(Users|home)/[A-Za-z]|192\\.168\\.' scripts/telemetry.py scripts/telemetry_*.py tests/sessions.test.sh; then exit 1; fi; echo no-user-path-or-lan-address"]
      expect_output: "no-user-path-or-lan-address"
      covers: ["C6"]
  - Notes: no new code is expected. Revision `telemetry-modules` (round `wf-r3`, round 0 finding 3.1): the step of `C6` also reads `scripts/telemetry_*.py`, where the code of `scripts/telemetry.py` now is (`otel-core-and-exporter` `C1`). Revision `readers-out` (stage 2, task 23): `tests/close.test.sh` and `scripts/close.py` are removed and replaced by `bin/factory close` (`factory-close`, `./internal/closing` and `./internal/cli`). The whole `tests/run.sh` is not a proof of this feature: the round runs it once, at integration, under both `PATH`s, as `C5` says since the revision `session-trace-hierarchy`; the steps here prove the rest of `C5`: `tests/lint.sh`, the touched files, `factory-close` Go tests, and `tests/sessions.test.sh` under the system's `PATH`. The first step runs `tests/sessions.test.sh` whole under `PATH=/usr/bin:/bin:/usr/sbin:/sbin` (the system's `bash` and `python3`, 3.9 on macOS); its closing line is printed only when all 126 criteria held in that run, while the steps of tasks 1 to 8, 10 to 15 and 17 to 22 run its criteria under the default `PATH` (`NFR1`). Then `tests/lint.sh` (`bash -n`, `shellcheck`, the compile of the scripts, the shape of section 11 of `references/running.md`), and the files that read spool spans, session spans or `bin/factory close`: `tests/telemetry.test.sh` (the spool mapping, `cursors.json`), `tests/hooks.test.sh` and `tests/lifecycle.test.sh` (spool spans that now get a parent and `factory.scope`), `tests/formats.test.sh` (its count of `agent.turn` spans), `factory-close` Go tests (`--final` in `bin/factory close`) and `tests/telemetry-round.test.sh`, whose check of the catalog requires every span name received in its round, the four new ones included, to be in the table that task 16 writes (`C8`). The steps of the other files match the start of their closing line without its count, or the `<n> passed, 0 failed` line that `finish` of `tests/lib.sh` prints only when no check failed. The last two steps read the tree after the runs: no Python run left bytecode, and the changed files name no user home path or private LAN address.
  - Proofs run when the revision's tasks were written: see the Conventions, "Proofs run when the revision's tasks were written".

- [x] 10. Send each response as a `gen_ai.chat` span under the `agent.turn` span of its turn
  - Requirements: `R8.AC1`, `R8.AC2`, `R8.AC3`, `R8.AC4`, `R8.AC5`, `R8.AC6`, `R8.AC7`, `R1.AC1`, `R1.AC2`, `R1.AC6`, `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `R2.AC6`, `R2.AC11`, `R2.AC12`, `R2.AC13`, `R2.AC15`, `R3.AC2`, `R3.AC3`, `R3.AC7`, `R7.AC3`, `R7.AC4`, `R7.AC6`, `R7.AC7`, `NFR5`, `NFR6`, `NFR7`
  - Design: Architecture ("The cursor of a session file": `turn`; "Reading a session file"; "Claude Code responses"; "Turns"; "The records": identifiers, `gen_ai.chat`, `agent.turn`, `agent.tool_call`), Testability Matrix (rows `R8`, and the rows of the changed criteria named here)
  - Verification:
    - command: ["bash", "tests/sessions.test.sh", "R8.AC1"]
      expect_output: "ok    criterion holds (agent-session-tracing R8.AC1)"
      covers: ["R8.AC1"]
    - command: ["bash", "tests/sessions.test.sh", "R8.AC2"]
      expect_output: "ok    criterion holds (agent-session-tracing R8.AC2)"
      covers: ["R8.AC2"]
    - command: ["bash", "tests/sessions.test.sh", "R8.AC3"]
      expect_output: "ok    criterion holds (agent-session-tracing R8.AC3)"
      covers: ["R8.AC3"]
    - command: ["bash", "tests/sessions.test.sh", "R8.AC4"]
      expect_output: "ok    criterion holds (agent-session-tracing R8.AC4)"
      covers: ["R8.AC4", "NFR7"]
    - command: ["bash", "tests/sessions.test.sh", "R8.AC5"]
      expect_output: "ok    criterion holds (agent-session-tracing R8.AC5)"
      covers: ["R8.AC5"]
    - command: ["bash", "tests/sessions.test.sh", "R8.AC6"]
      expect_output: "ok    criterion holds (agent-session-tracing R8.AC6)"
      covers: ["R8.AC6"]
    - command: ["bash", "tests/sessions.test.sh", "R8.AC7"]
      expect_output: "ok    criterion holds (agent-session-tracing R8.AC7)"
      covers: ["R8.AC7"]
    - command: ["bash", "tests/sessions.test.sh", "R1.AC1"]
      expect_output: "ok    the pi response arrives as a gen_ai.chat span (agent-session-tracing R1.AC1)"
      covers: ["R1.AC1"]
    - command: ["bash", "tests/sessions.test.sh", "R1.AC2"]
      expect_output: "ok    the Claude Code responses arrive as gen_ai.chat spans (agent-session-tracing R1.AC2)"
      covers: ["R1.AC2"]
    - command: ["bash", "tests/sessions.test.sh", "R1.AC6"]
      expect_output: "ok    the gen_ai.chat spans of the readable session files arrive (agent-session-tracing R1.AC6)"
      covers: ["R1.AC6"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC1"]
      expect_output: "ok    one gen_ai.chat span per complete response (agent-session-tracing R2.AC1)"
      covers: ["R2.AC1"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC2"]
      expect_output: "ok    the gen_ai.chat span carries the four gen_ai attributes (agent-session-tracing R2.AC2)"
      covers: ["R2.AC2"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC3"]
      expect_output: "ok    the gen_ai.chat span carries gen_ai.response.model (agent-session-tracing R2.AC3)"
      covers: ["R2.AC3"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC4"]
      expect_output: "ok    the four token attributes of the gen_ai.chat span are integers (agent-session-tracing R2.AC4)"
      covers: ["R2.AC4"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC6"]
      expect_output: "ok    the gen_ai.chat span carries the cost as a double (agent-session-tracing R2.AC6)"
      covers: ["R2.AC6"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC11"]
      expect_output: "ok    the pi gen_ai.chat span ends durationMs after its start (agent-session-tracing R2.AC11)"
      covers: ["R2.AC11"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC12"]
      expect_output: "ok    the Claude Code gen_ai.chat span starts at the line before its first line and ends at its last line (agent-session-tracing R2.AC12)"
      covers: ["R2.AC12"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC13"]
      expect_output: "ok    the held Claude Code response sends no gen_ai.chat span until it is released (agent-session-tracing R2.AC13)"
      covers: ["R2.AC13", "NFR6"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC15"]
      expect_output: "ok    the gen_ai.chat span carries gen_ai.response.id (agent-session-tracing R2.AC15)"
      covers: ["R2.AC15"]
    - command: ["bash", "tests/sessions.test.sh", "R3.AC2"]
      expect_output: "ok    the agent.tool_call span and the gen_ai.chat span of a response have its agent.turn span as parent (agent-session-tracing R3.AC2)"
      covers: ["R3.AC2"]
    - command: ["bash", "tests/sessions.test.sh", "R3.AC3"]
      expect_output: "ok    the agent.tool_call span carries execute_tool, the tool name and the call id, beside a gen_ai.chat span (agent-session-tracing R3.AC3)"
      covers: ["R3.AC3"]
    - command: ["bash", "tests/sessions.test.sh", "R3.AC7"]
      expect_output: "ok    the gen_ai.chat span arrives and no agent.tool_call span while the result is missing (agent-session-tracing R3.AC7)"
      covers: ["R3.AC7"]
    - command: ["bash", "tests/sessions.test.sh", "R7.AC3"]
      expect_output: "ok    the later cycle sends the agent.tool_call span and not the gen_ai.chat span again (agent-session-tracing R7.AC3)"
      covers: ["R7.AC3", "NFR6"]
    - command: ["bash", "tests/sessions.test.sh", "R7.AC4"]
      expect_output: "ok    the gen_ai.chat and agent.tool_call spans sent again after the failure keep their spanId (agent-session-tracing R7.AC4)"
      covers: ["R7.AC4", "NFR5"]
    - command: ["bash", "tests/sessions.test.sh", "R7.AC6"]
      expect_output: "ok    the gen_ai.chat spans around the invalid and the incomplete lines arrive (agent-session-tracing R7.AC6)"
      covers: ["R7.AC6"]
    - command: ["bash", "tests/sessions.test.sh", "R7.AC7"]
      expect_output: "ok    the gen_ai.chat span of the shortened file is sent again (agent-session-tracing R7.AC7)"
      covers: ["R7.AC7"]
  - Notes: in `scripts/telemetry.py`: the `gen_ai.chat` record of a complete response, with the attributes and times of the first version's response span and the identifier `sha256("gen_ai.chat\0" + session + "\0" + response_id)`; the open `turn` of the state, widened by each `agent.tool_call` of the response; the turn completed by the next prompt or response of the file (the closing pass of task 11 completes the last one), its `agent.turn` record with the first version's identifier, `gen_ai.conversation.id`, no token or cost attribute; pending calls of a completed turn dropped; `agent.tool_call` a child of the `agent.turn` span. Until task 11, an `agent.turn` record has no parent and the turn of the last response of a file stays open, so the checks of this task end their session files with a prompt. Every check that reads tokens, costs, models, response identifiers, times or texts of a response reads its `gen_ai.chat` span. Checks:
    - `R8.AC1`: a pi file with a prompt, a response with one tool call, its result, a second response and a prompt, `--once`: two `agent.turn` spans with the computed identifiers; a Claude Code file of the same shape: two.
    - `R8.AC2`: a pi file that ends with a response, its tool call and the result: `--once` sends the `gen_ai.chat` and `agent.tool_call` spans and no `agent.turn` span; a prompt appended, `--once`: that `agent.turn` span, once.
    - `R8.AC3`: the `parentSpanId` of each `gen_ai.chat` span is the computed `spanId` of the `agent.turn` span of its response, with the same `traceId`.
    - `R8.AC4`: a pi response at `T` with `durationMs` 1000 and a tool call whose result is at `T` + 5000 with `durationMs` 3000, then a prompt: the `agent.turn` span runs from `T` to `T` + 5000 ms; a Claude Code response whose last `tool_result` comes 40 seconds after its first line, then a prompt: its `agent.turn` ends at the time of that `tool_result` line.
    - `R8.AC5`: a pi response with one tool call and no result, then a prompt: the `agent.turn` span has the start and end of its `gen_ai.chat` span, and no `agent.tool_call` span arrives; a result line appended later sends none either.
    - `R8.AC6`: the `agent.turn` span of a response of pi session `s-one` carries `gen_ai.conversation.id` = `s-one`.
    - `R8.AC7`: a pi response with tokens and a cost of `0.25`: its `agent.turn` span has no attribute that starts with `gen_ai.usage.` and no `factory.cost.estimated_usd`; its `gen_ai.chat` span has them.
    - The checks of the changed criteria keep the session files and the expected values of the first version, read on the `gen_ai.chat` span where they were read on `agent.turn`, and each adds the check quoted in its step: `R1.AC1`, `R1.AC2`, `R1.AC6` (the spans of the readable files), `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `R2.AC6`, `R2.AC11`, `R2.AC12`, `R2.AC13` (held until a prompt, a 61-second `os.utime` or the closing of a later task), `R2.AC15`; `R3.AC2` (the parent of the tool call and of the `gen_ai.chat` span of its response is the computed `agent.turn` `spanId`), `R3.AC3` (the three attributes of the tool call; the agent attributes are checked by `R2.AC7` to `R2.AC10`), `R3.AC7`; `R7.AC3` (the later cycle: one `agent.tool_call`, no `gen_ai.chat`), `R7.AC4` (503 then 200: the same `spanId` values), `R7.AC6`, `R7.AC7`.

- [x] 11. Send one `agent.session` span per session file and trace when the file has ended, and add `--final`
  - Requirements: `R9.AC1`, `R9.AC2`, `R9.AC3`, `R9.AC4`, `R9.AC5`, `R9.AC6`, `R9.AC7`, `R9.AC8`, `R11.AC1`, `R11.AC2`, `R11.AC3`, `R11.AC4`, `R11.AC6`, `R1.AC8`, `R6.AC1`, `R6.AC6`, `R7.AC1`, `R7.AC2`, `R7.AC5`, `NFR2`, `NFR3`, `NFR4`, `NFR5`, `NFR6`, `NFR7`, `C7`
  - Design: Architecture ("The export cycle"; "The cursor of a session file": `first`, `traces`, `stretch`, "An entry of the first version", "The `tree` object": `final`; "Sessions"; "The roots and the final export": `--final`; "Batches"), Failure Modes And Tradeoffs ("A factory updated while a round runs", "A cursor entry whose `session` object is damaged"), Testability Matrix (rows `R9`, `R11`, `R7.AC1`, `R7.AC2`)
  - Verification:
    - command: ["bash", "tests/sessions.test.sh", "R9.AC1"]
      expect_output: "ok    criterion holds (agent-session-tracing R9.AC1)"
      covers: ["R9.AC1"]
    - command: ["bash", "tests/sessions.test.sh", "R9.AC2"]
      expect_output: "ok    criterion holds (agent-session-tracing R9.AC2)"
      covers: ["R9.AC2"]
    - command: ["bash", "tests/sessions.test.sh", "R9.AC3"]
      expect_output: "ok    criterion holds (agent-session-tracing R9.AC3)"
      covers: ["R9.AC3"]
    - command: ["bash", "tests/sessions.test.sh", "R9.AC4"]
      expect_output: "ok    criterion holds (agent-session-tracing R9.AC4)"
      covers: ["R9.AC4", "NFR7"]
    - command: ["bash", "tests/sessions.test.sh", "R9.AC5"]
      expect_output: "ok    criterion holds (agent-session-tracing R9.AC5)"
      covers: ["R9.AC5"]
    - command: ["bash", "tests/sessions.test.sh", "R9.AC6"]
      expect_output: "ok    criterion holds (agent-session-tracing R9.AC6)"
      covers: ["R9.AC6"]
    - command: ["bash", "tests/sessions.test.sh", "R9.AC7"]
      expect_output: "ok    criterion holds (agent-session-tracing R9.AC7)"
      covers: ["R9.AC7", "NFR5"]
    - command: ["bash", "tests/sessions.test.sh", "R9.AC8"]
      expect_output: "ok    criterion holds (agent-session-tracing R9.AC8)"
      covers: ["R9.AC8"]
    - command: ["bash", "tests/sessions.test.sh", "R11.AC1"]
      expect_output: "ok    criterion holds (agent-session-tracing R11.AC1)"
      covers: ["R11.AC1", "C7"]
    - command: ["bash", "tests/sessions.test.sh", "R11.AC2"]
      expect_output: "ok    criterion holds (agent-session-tracing R11.AC2)"
      covers: ["R11.AC2", "NFR2"]
    - command: ["bash", "tests/sessions.test.sh", "R11.AC3"]
      expect_output: "ok    criterion holds (agent-session-tracing R11.AC3)"
      covers: ["R11.AC3", "NFR5"]
    - command: ["bash", "tests/sessions.test.sh", "R11.AC4"]
      expect_output: "ok    criterion holds (agent-session-tracing R11.AC4)"
      covers: ["R11.AC4", "C7"]
    - command: ["bash", "tests/sessions.test.sh", "R11.AC6"]
      expect_output: "ok    criterion holds (agent-session-tracing R11.AC6)"
      covers: ["R11.AC6", "NFR5"]
    - command: ["bash", "tests/sessions.test.sh", "R1.AC8"]
      expect_output: "ok    every session file is unchanged after --final (agent-session-tracing R1.AC8)"
      covers: ["R1.AC8", "NFR3"]
    - command: ["bash", "tests/sessions.test.sh", "R6.AC1"]
      expect_output: "ok    after --final no received span holds a text of the session in metadata capture (agent-session-tracing R6.AC1)"
      covers: ["R6.AC1", "NFR4"]
    - command: ["bash", "tests/sessions.test.sh", "R6.AC6"]
      expect_output: "ok    after --final no attribute of the spans of the turn holds the path (agent-session-tracing R6.AC6)"
      covers: ["R6.AC6", "NFR4"]
    - command: ["bash", "tests/sessions.test.sh", "R7.AC1"]
      expect_output: "ok    over both runs and --final spans arrive and each spanId arrives once (agent-session-tracing R7.AC1)"
      covers: ["R7.AC1", "NFR5", "NFR6"]
    - command: ["bash", "tests/sessions.test.sh", "R7.AC1"]
      expect_output: "ok    a cursor entry of the first version goes on from its offset and sends only the appended response (agent-session-tracing R7.AC1)"
      covers: ["R7.AC1", "NFR5"]
    - command: ["bash", "tests/sessions.test.sh", "R7.AC2"]
      expect_output: "ok    after the restart and --final each spanId arrives once, with three gen_ai.chat and three agent.turn spans (agent-session-tracing R7.AC2)"
      covers: ["R7.AC2", "NFR5"]
    - command: ["bash", "tests/sessions.test.sh", "R7.AC5"]
      expect_output: "ok    the agent.turn and gen_ai.chat spanIds equal the test's formula in both runs through --final (agent-session-tracing R7.AC5)"
      covers: ["R7.AC5", "NFR5"]
  - Notes: in `scripts/telemetry.py`: `first`, `traces` and `stretch` in the `session` object; the index of ended files after phase 2; the closing pass (forced read, open turn completed, one `agent.session` record per entry of `traces`, its entry saved after every 2xx); `agent.session` the parent of `agent.turn` and `agent.compaction`, with the identifier of its file, key and stretch; `--final` in `parse_args` (refused with another mode), `tree.final` set before the first request and cleared when the cycle delivered everything, exit 1 when it did not; a first-version entry of ten fields completed (`first` from the first line with a valid `timestamp` up to `offset`, `dispatch` = `[]`). Until task 13 the `agent.session` record has no parent. Checks:
    - `R9.AC1`: after `--final`, a pi file whose responses all follow `Item C: start` gives one `agent.session` span, in the trace of item `C`; a Claude Code file with responses after `Item C: start` and after `Item A: start` gives two, one in each trace, with the computed identifiers.
    - `R9.AC2`: `--once` on a file of agent `wf-spec` with no other file: no `agent.session` span; a second file of `wf-spec` whose first line is later than the last line of the first, `--once`: the `agent.session` span of the first file, and none of the second.
    - `R9.AC3`: every `agent.turn` and `agent.compaction` span of a file with a compaction has as `parentSpanId` the `spanId` of the `agent.session` span of the same file and trace.
    - `R9.AC4`: a file whose first turn starts at `T0` and whose last turn ends at `T1` (literals): its `agent.session` span runs from `T0` to `T1`.
    - `R9.AC5`: the `agent.session` span of pi session `s-one` carries `gen_ai.conversation.id` = `s-one`; that of a Claude Code session carries its `sessionId`.
    - `R9.AC6`: the `agent.session` span of item `C` of `R9.AC1` carries `factory.item.id` = `C`; one in the trace of the round carries none.
    - `R9.AC7`: after `--final` sent the `agent.session` span of a file, a prompt and a response appended, `--final` again: one new `agent.session` span with another `spanId` (stretch 1), parent of the new `agent.turn`, and the first one not sent again.
    - `R9.AC8`: the session of `R7.AC5`, through `--final` twice with `cursors.json` removed between the runs: the same `agent.session` `spanId`, equal to the formula with stretch 0.
    - `R11.AC1`: a session whose last turn and whose session wait: `--final` exits 0 and sends that `agent.turn` and that `agent.session` span.
    - `R11.AC2`: session files in place, the endpoint unset: `--final` exits 0, the mock receives no request, and the listing of `state/telemetry/` (path, size, `cksum` of each file, or its absence) is the same before and after; contrast: with the endpoint, `--final` sends spans.
    - `R11.AC3`: `--final` against a mock answering 503 (exit 1), then `--once` against 200: the `agent.turn` and `agent.session` spans arrive with the computed `spanId` values, each once; the check of the roots is added by task 13.
    - `R11.AC4`: `--final --daemon` and `--final --once`: each exits 2, prints the usage on standard error and sends no request.
    - `R11.AC6`: `--final` against a mock answering 503 exits with a status other than 0.
    - `R1.AC8`, `R6.AC1`, `R6.AC6`: the files and captures of the first version, the run ending with `--final`, each with the line quoted in its step. `R7.AC2`: the daemon run of the first version, then `--final`: three `gen_ai.chat` and three `agent.turn` spans, each `spanId` once over all requests. `R7.AC5`: the `agent.turn` and `gen_ai.chat` `spanId` values of a response equal the formulas, in two runs through `--final` with `cursors.json` removed between them.
    - `R7.AC1`: the runs of the first version, the turns of the last run completed by `--final`, at least one span received and each `spanId` once over both runs and `--final`. Added: a cursor entry written by the check in the first version's shape (the ten fields, with a pending call without `scope`) at the offset after two responses of a pi file, a third response appended, `--once`: the `gen_ai.chat` of the appended response arrives, and no `agent.turn` with the `spanId` of the first or the second response and no `gen_ai.chat` of the first two (the first version sent their turns already, and the completed entry has no open turn); the check's name is `a cursor entry of the first version goes on from its offset and sends only the appended response`.

- [x] 12. Put the turns of a response in the trace of its item, with the agent attributes on every span of a session and the texts on `gen_ai.chat`
  - Requirements: `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC4`, `R4.AC5`, `R4.AC6`, `R4.AC7`, `R4.AC8`, `R5.AC1`, `R5.AC3`, `R2.AC7`, `R2.AC8`, `R2.AC9`, `R2.AC10`, `R6.AC2`, `R6.AC5`, `NFR4`
  - Design: Architecture ("Prompts and the item of a response"; "The records": agent attributes, item attributes, links, content), Testability Matrix (rows of the criteria named here)
  - Verification:
    - command: ["bash", "tests/sessions.test.sh", "R4.AC1"]
      expect_output: "ok    the agent.turn and gen_ai.chat spans after the prompt are in the trace of item C (agent-session-tracing R4.AC1)"
      covers: ["R4.AC1"]
    - command: ["bash", "tests/sessions.test.sh", "R4.AC2"]
      expect_output: "ok    the agent.turn and gen_ai.chat spans after the prompt that names board/C- are in the trace of item C (agent-session-tracing R4.AC2)"
      covers: ["R4.AC2"]
    - command: ["bash", "tests/sessions.test.sh", "R4.AC3"]
      expect_output: "ok    the agent.turn and gen_ai.chat spans keep the item of the last prompt that named one (agent-session-tracing R4.AC3)"
      covers: ["R4.AC3"]
    - command: ["bash", "tests/sessions.test.sh", "R4.AC4"]
      expect_output: "ok    the agent.turn and gen_ai.chat spans of the response are in the trace of the item of its worktree (agent-session-tracing R4.AC4)"
      covers: ["R4.AC4"]
    - command: ["bash", "tests/sessions.test.sh", "R4.AC5"]
      expect_output: "ok    the agent.turn and gen_ai.chat spans of the response are in the trace of the item its agent holds (agent-session-tracing R4.AC5)"
      covers: ["R4.AC5"]
    - command: ["bash", "tests/sessions.test.sh", "R4.AC6"]
      expect_output: "ok    the agent.turn and gen_ai.chat spans of the response are in the trace of the round (agent-session-tracing R4.AC6)"
      covers: ["R4.AC6"]
    - command: ["bash", "tests/sessions.test.sh", "R4.AC7"]
      expect_output: "ok    the agent.turn, gen_ai.chat and agent.tool_call spans carry factory.item.id and factory.item.source and no factory.item.phase (agent-session-tracing R4.AC7)"
      covers: ["R4.AC7"]
    - command: ["bash", "tests/sessions.test.sh", "R4.AC8"]
      expect_output: "ok    without the Items table the agent.turn and gen_ai.chat spans are in the trace of the round (agent-session-tracing R4.AC8)"
      covers: ["R4.AC8"]
    - command: ["bash", "tests/sessions.test.sh", "R5.AC1"]
      expect_output: "ok    the agent.turn span in the trace of the item has one link to the round, and its gen_ai.chat span none (agent-session-tracing R5.AC1)"
      covers: ["R5.AC1"]
    - command: ["bash", "tests/sessions.test.sh", "R5.AC3"]
      expect_output: "ok    the agent.turn span in the trace of the round has no link, and its gen_ai.chat span none (agent-session-tracing R5.AC3)"
      covers: ["R5.AC3"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC7"]
      expect_output: "ok    agent.kind is on the agent.session, agent.turn, gen_ai.chat and agent.tool_call spans (agent-session-tracing R2.AC7)"
      covers: ["R2.AC7"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC8"]
      expect_output: "ok    agent.name and gen_ai.agent.name are on the agent.session, agent.turn, gen_ai.chat and agent.tool_call spans (agent-session-tracing R2.AC8)"
      covers: ["R2.AC8"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC9"]
      expect_output: "ok    agent.role is on the agent.session, agent.turn and gen_ai.chat spans (agent-session-tracing R2.AC9)"
      covers: ["R2.AC9"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC10"]
      expect_output: "ok    agent.pane is on the agent.session, agent.turn and gen_ai.chat spans (agent-session-tracing R2.AC10)"
      covers: ["R2.AC10"]
    - command: ["bash", "tests/sessions.test.sh", "R6.AC2"]
      expect_output: "ok    the prompt, the thinking and the completion are on the gen_ai.chat span and on no agent.turn or agent.session span (agent-session-tracing R6.AC2)"
      covers: ["R6.AC2", "NFR4"]
    - command: ["bash", "tests/sessions.test.sh", "R6.AC5"]
      expect_output: "ok    the cut text and truncated are on the gen_ai.chat span (agent-session-tracing R6.AC5)"
      covers: ["R6.AC5", "NFR4"]
  - Notes: in `scripts/telemetry.py`: the turn, the `gen_ai.chat` record and the pending calls of a response share its item and source; `factory.item.id` and `factory.item.source` on `agent.turn`, `gen_ai.chat` and `agent.tool_call`, and no `factory.item.phase` (that attribute now belongs to `factory-metrics-and-lifecycle`, revision `phase-history-and-board-events`); the link to the round on `agent.turn` only; the agent attributes on every record of a session; the texts of `full` capture on `gen_ai.chat` only. The checks keep the session files and boards of the first version; the agent attributes of `R2.AC7` to `R2.AC10` are checked on every span of a session that the check's file gives, the `agent.session` span included, through `--final` (task 11). Each check adds the line quoted in its step.

- [x] 13. Send the roots of the traces in the final export, and close the round with `--final`
  - Requirements: `R10.AC1`, `R10.AC2`, `R10.AC3`, `R10.AC5`, `R10.AC6`, `R10.AC7`, `R10.AC8`, `R10.AC11`, `R11.AC5`, `NFR5`, `NFR7`, `C7`
  - Design: Architecture ("The roots and the final export": phase 4, extents, `bin/factory close`; "The `tree` object"; "The records": `factory.item`, `factory.round`, `agent.session` parent), Testability Matrix (rows `R10.AC1` to `R10.AC3`, `R10.AC5` to `R10.AC8`, `R10.AC11`, `R11.AC5`)
  - Verification:
    - command: ["bash", "tests/sessions.test.sh", "R10.AC1"]
      expect_output: "ok    criterion holds (agent-session-tracing R10.AC1)"
      covers: ["R10.AC1"]
    - command: ["bash", "tests/sessions.test.sh", "R10.AC2"]
      expect_output: "ok    criterion holds (agent-session-tracing R10.AC2)"
      covers: ["R10.AC2"]
    - command: ["bash", "tests/sessions.test.sh", "R10.AC3"]
      expect_output: "ok    criterion holds (agent-session-tracing R10.AC3)"
      covers: ["R10.AC3"]
    - command: ["bash", "tests/sessions.test.sh", "R10.AC5"]
      expect_output: "ok    criterion holds (agent-session-tracing R10.AC5)"
      covers: ["R10.AC5", "NFR7"]
    - command: ["bash", "tests/sessions.test.sh", "R10.AC6"]
      expect_output: "ok    criterion holds (agent-session-tracing R10.AC6)"
      covers: ["R10.AC6", "NFR7"]
    - command: ["bash", "tests/sessions.test.sh", "R10.AC7"]
      expect_output: "ok    criterion holds (agent-session-tracing R10.AC7)"
      covers: ["R10.AC7"]
    - command: ["bash", "tests/sessions.test.sh", "R10.AC8"]
      expect_output: "ok    criterion holds (agent-session-tracing R10.AC8)"
      covers: ["R10.AC8", "NFR5"]
    - command: ["bash", "tests/sessions.test.sh", "R10.AC11"]
      expect_output: "ok    criterion holds (agent-session-tracing R10.AC11)"
      covers: ["R10.AC11"]
    - command: ["bash", "tests/sessions.test.sh", "R11.AC5"]
      expect_output: "ok    criterion holds (agent-session-tracing R11.AC5)"
      covers: ["R11.AC5", "C7"]
    - command: ["bash", "tests/hooks.test.sh", "R2.AC1"]
      expect_output: "ok    the spans of spool records and the logs are as many as the spool has lines, the roots of --final left out (script-event-hooks R2.AC1)"
      covers: ["R11.AC5"]
    - command: ["bash", "tests/hooks.test.sh", "R9.AC8"]
      expect_output: "ok    bin/factory close runs bin/telemetry.py --final within its bound (script-event-hooks R9.AC8)"
      covers: ["R11.AC5"]
    - command: ["bash", "tests/sessions.test.sh", "R11.AC3"]
      expect_output: "ok    the factory.item and factory.round spans of the failed final export arrive with the next --once, each once (agent-session-tracing R11.AC3)"
      covers: ["R11.AC3", "NFR5"]
  - Notes: in `scripts/telemetry.py`: `tree.extents` and `tree.round` widened by every span of a delivered batch, spool spans included; phase 4 in a final cycle with `roots_sent` false: one `factory.item` record per item key, one `factory.round` with `round_span_id`; `roots_sent` and `final` saved after every 2xx; `agent.session` a child of `factory.item` or `factory.round`. In stage 2 (`readers-out`, task 23), `bin/factory close` (`internal/closing`, `factory-close#R6.AC8`) runs `--final`. In `tests/hooks.test.sh` (`script-event-hooks`): `c_R2_AC1` counts and names only the spans of spool records, leaving out `factory.item` and `factory.round`, which the final export of `bin/factory close` now adds; its count check is renamed as quoted, and its check of the three span names keeps its expected list over those spans. The stand-in `bin/telemetry.py` of `c_R9_AC8` acts on `--once` and `--final` (`--once|--final)`), writes the option it was given to a file, and the check quoted asserts that the option is `--final` and that `bin/factory close` returns before 10 seconds; without the bound the stand-in sleeps 30 seconds and the check fails. Checks:
    - `R10.AC1`: spans exported for items `A` and `C` and none for `B` (all three on the board); `--once` sends no `factory.item`; `--final` sends one with the `traceId` of `A`, one with that of `C`, none with that of `B`.
    - `R10.AC2`: `--once` sends no `factory.round`; `--final` sends one whose `traceId` and `spanId` equal those of the link of the `agent.turn` span of `R5.AC1`.
    - `R10.AC3`: the `parentSpanId` of the `agent.session` span of item `C` is the `spanId` of the `factory.item` of `C`; that of an `agent.session` in the trace of the round is the `spanId` of `factory.round`.
    - `R10.AC5`: a spool span of item `A` starting at `T0` and a session turn of `A` ending at `T1`, later than every other span of `A` (literals): the `factory.item` of `A` runs from `T0` to `T1`.
    - `R10.AC6`: spans of `A` and of the round: `factory.round` starts at the earliest of their starts and ends at the latest of their ends, both read from the received spans.
    - `R10.AC7`: the `factory.item` of `A` carries `factory.item.id` = `A`.
    - `R10.AC8`: a second `--final` after a successful one sends no `factory.item` and no `factory.round`.
    - `R10.AC11`: the `factory.item` of `A` has one link, with the `traceId` and `spanId` of the received `factory.round`.
    - `R11.AC5`: a scratch round with a product, a session file and the mock collector, telemetry enabled: `bin/factory close` returns, and the mock received the `factory.round` span and the `agent.session` span of that session.
    - `R11.AC3`, added: in the check of task 11, the roots too arrive with the `--once` after the failed `--final`, with the `spanId` values the test computes, each once; the check's name is `the factory.item and factory.round spans of the failed final export arrive with the next --once, each once`.

- [x] 14. Give spool spans without a parent the root of their trace, and every span its scope
  - Requirements: `R10.AC4`, `R10.AC9`, `R10.AC10`, `R12.AC1`, `R12.AC2`, `R12.AC3`, `R12.AC4`, `R12.AC5`, `NFR7`
  - Design: Architecture ("Spool spans", "Scope", "The records": scope attribute), Shared files, Testability Matrix (rows `R10.AC4`, `R10.AC9`, `R10.AC10`, `R12`)
  - Verification:
    - command: ["bash", "tests/sessions.test.sh", "R10.AC4"]
      expect_output: "ok    criterion holds (agent-session-tracing R10.AC4)"
      covers: ["R10.AC4"]
    - command: ["bash", "tests/sessions.test.sh", "R10.AC9"]
      expect_output: "ok    criterion holds (agent-session-tracing R10.AC9)"
      covers: ["R10.AC9", "NFR7"]
    - command: ["bash", "tests/sessions.test.sh", "R10.AC10"]
      expect_output: "ok    criterion holds (agent-session-tracing R10.AC10)"
      covers: ["R10.AC10", "NFR7"]
    - command: ["bash", "tests/sessions.test.sh", "R12.AC1"]
      expect_output: "ok    criterion holds (agent-session-tracing R12.AC1)"
      covers: ["R12.AC1"]
    - command: ["bash", "tests/sessions.test.sh", "R12.AC2"]
      expect_output: "ok    criterion holds (agent-session-tracing R12.AC2)"
      covers: ["R12.AC2"]
    - command: ["bash", "tests/sessions.test.sh", "R12.AC3"]
      expect_output: "ok    criterion holds (agent-session-tracing R12.AC3)"
      covers: ["R12.AC3"]
    - command: ["bash", "tests/sessions.test.sh", "R12.AC4"]
      expect_output: "ok    criterion holds (agent-session-tracing R12.AC4)"
      covers: ["R12.AC4"]
    - command: ["bash", "tests/sessions.test.sh", "R12.AC5"]
      expect_output: "ok    criterion holds (agent-session-tracing R12.AC5)"
      covers: ["R12.AC5"]
    - command: ["bash", "tests/telemetry.test.sh", "R5.AC2"]
      expect_output: "ok    a spool span carries the record's attributes and factory.scope round (otel-core-and-exporter R5.AC2)"
      covers: ["R12.AC5"]
    - command: ["bash", "tests/telemetry.test.sh", "R5.AC5"]
      expect_output: "ok    span attribute types beside factory.scope (otel-core-and-exporter R5.AC5)"
      covers: ["R12.AC5"]
  - Notes: in `scripts/telemetry.py`: `_export_spool` gives a span record without a `parent_span_id` field the parent `factory_item_span_id(item)` or `round_span_id`, keeps a record whose `parent_span_id` is not 16 lowercase hex without a parent (the check `c_R3_AC8` of `tests/telemetry.test.sh` stays as it is), and adds `factory.scope` to every spool span. In `tests/telemetry.test.sh` (`otel-core-and-exporter`), `c_R5_AC2` and `c_R5_AC5` compare the span's attributes without `factory.scope` with the record's and check `factory.scope` = `round` apart, under the names quoted (their records name no item); this is the reading of its `R5.AC2`, "arrives with the same … attributes": the record's attributes, plus the scope this revision adds. `c_R3_AC8` stays as it is; the scope of a session span decided when its response is complete (item, the `tester` role of `team.tsv`, a tool call under `wt/<repo>/_integration`, round). The round of `R10.AC9`: a pi session and a Claude Code session with prompts for items `A` and `C`, tool calls, a compaction, and spool spans of `A` and of the round written by `bin/with-lock.sh` of the scratch factory with telemetry enabled, ended with `--final`. Checks:
    - `R10.AC4`: a spool span of item `A` without `parent_span_id` arrives with the computed `spanId` of the `factory.item` of `A` as `parentSpanId`; one without an item, with that of `factory.round`; one with a `parent_span_id` keeps it.
    - `R10.AC9`: after that round, for every received span whose parent was received, `startTimeUnixNano` ≥ the parent's and `endTimeUnixNano` ≤ the parent's: the count of spans outside their parent is 0. Contrast in the same check: the same count over a list of spans in which the test moved one child 1 second past its parent's end is 1.
    - `R10.AC10`: after that round, each item trace holds exactly one received span without `parentSpanId`, named `factory.item`, and every span of that trace reaches it through received parents.
    - `R12.AC1`: after that round, every received span carries `factory.scope` with `item`, `round` or `integration`.
    - `R12.AC2`: the `factory.item`, `agent.session`, `agent.turn`, `gen_ai.chat` and `agent.tool_call` spans of item `C` and a spool span of item `A` carry `item`.
    - `R12.AC3`: `team.tsv` giving `wf-tester` the role `tester`: the spans of a session of `wf-tester` in the trace of the round carry `integration`.
    - `R12.AC4`: an orchestrator session without an item whose first response's tool call runs a command in `wt/repo/_integration`: its `agent.turn`, `gen_ai.chat` and `agent.tool_call` spans carry `integration`; the next response, whose tool call names no worktree, gives spans with `round`.
    - `R12.AC5`: the `factory.round` span, a spool span without an item, and the `agent.session` span of an orchestrator session in the trace of the round carry `round`.

- [x] 15. Link the session of a worker to the tool call that dispatched its prompt
  - Requirements: `R13.AC1`, `R13.AC2`, `R13.AC3`, `R13.AC4`, `NFR4`
  - Design: Architecture ("Dispatch links": reading a command, expanding a word, a prompt that was sent, the links; "The cursor of a session file": `asked`, `calls[].dispatch`, `cwd`, `traces[].asks`, `tree.dispatches`), Failure Modes And Tradeoffs (the dispatch lines), Testability Matrix (rows `R13`, gap line `R13.AC2`)
  - Verification:
    - command: ["bash", "tests/sessions.test.sh", "R13.AC1"]
      expect_output: "ok    criterion holds (agent-session-tracing R13.AC1)"
      covers: ["R13.AC1"]
    - command: ["bash", "tests/sessions.test.sh", "R13.AC2"]
      expect_output: "ok    criterion holds (agent-session-tracing R13.AC2)"
      covers: ["R13.AC2", "NFR4"]
    - command: ["bash", "tests/sessions.test.sh", "R13.AC3"]
      expect_output: "ok    criterion holds (agent-session-tracing R13.AC3)"
      covers: ["R13.AC3"]
    - command: ["bash", "tests/sessions.test.sh", "R13.AC4"]
      expect_output: "ok    criterion holds (agent-session-tracing R13.AC4)"
      covers: ["R13.AC4"]
  - Notes: in `scripts/telemetry.py`: here-document bodies removed (a `<<<` opens none), the tokenizer with the line-end token, every `herdr agent prompt` run of a command kept as `[agent, hash or null]` in the pending call (at most 16), the expansion of `PWD` from the `cwd` of the call's own line, `NAME=value`, `export` and `cd`; one dispatch tuple per run when the call's `agent.tool_call` record is made, added to `ctx` and, once delivered, to `tree.dispatches` (at most 1024 entries, one per run); `asked` set by each prompt but a Claude Code `isCompactSummary` line, moved into `traces[key].asks` by the first response after it; the links of an `agent.session` matched by agent and window, the hash choosing between two. Expected link values are the `traceId` and the computed `spanId` of the orchestrator's `agent.tool_call` span. Checks:
    - `R13.AC1`: an orchestrator Claude Code session whose `bash` call runs `B=$PWD`, a line end, then `herdr agent prompt wf-spec "Item C: read $B/board"`, its `tool_use` line at `T0` with `cwd` `/f` and its result at `T2`; a `wf-spec` session whose prompt `Item C: read /f/board` is at `T1` between them; `--final`: the `agent.session` span of `wf-spec` in the trace of item `C` has one link, to that call.
    - `R13.AC2`: in separate scratch factories, each with its own orchestrator and `wf-spec` sessions: a call to `wf-impl` around the prompt; a call to `wf-spec` whose result is before the prompt; one that starts after it; a `wf-spec` compaction summary (`isCompactSummary` true) inside a call's window, followed by a response: no link in the four. Two calls to `wf-spec` around the prompt, the earlier with the prompt's text (written `$B/board` with `B=$PWD` on the line before, the `tool_use` line's `cwd` `/f`, and its `tool_result` line, between the call and the completion of the response, carrying another `cwd`): the link names the earlier. Two around it whose texts both differ: the later. A call whose command writes a here-document and then, after its closing word, runs `herdr agent prompt wf-spec`: one link, to that call.
    - `R13.AC3`: two dispatched prompts `Item C: write the design` and `Item C: correct it` in one `wf-spec` file, each inside the window of its own call: its `agent.session` span of `C` has two links, to the two calls; one orchestrator call whose command is `herdr agent prompt wf-spec "Item C: a"; herdr agent prompt wf-impl "Item C: b"`, with a `wf-spec` prompt and a `wf-impl` prompt inside its window: the `wf-spec` session and the `wf-impl` session each have one link, both to that one call.
    - `R13.AC4`: a session whose only prompt was typed, with no call in any file around it: its `agent.session` span has no `links`, or an empty list.

- [x] 16. Name the new spans and `--final` in the running guide, and keep the checks of the other features that read changed spans
  - Requirements: `C8`
  - Design: Architecture (Files: `references/running.md`, `tests/telemetry-round.test.sh`, `tests/formats.test.sh`), Test harness, Shared files
  - Verification:
    - command: ["python3", "-B", "-c", "import re; t = open('references/running.md', encoding='utf-8').read(); s = t.split('## 11. Telemetry', 1)[1].split('\\n## ', 1)[0]; h = '| Name | Kind | Written by | Trace |'; tab = s.split(h, 1)[1].split('\\n\\n', 1)[0] if h in s else ''; rows = dict((m.group(1), m.group(2).strip()) for m in re.finditer(r'^\\| `([^`]+)` \\| ([^|]+)\\|', tab, re.M)); d = [p for p in s.split('\\n\\n') if p.startswith('**The daemon.**')]; bad = [n for n in ('gen_ai.chat', 'agent.session', 'factory.item', 'factory.round', 'agent.turn', 'agent.tool_call') if rows.get(n) != 'span'] + ([] if d and '--final' in d[0] else ['--final']); print('running.md names the spans and --final of agent-session-tracing' if not bad else 'missing or wrong: %s' % bad)"]
      expect_output: "running.md names the spans and --final of agent-session-tracing"
      covers: ["C8"]
  - Notes: in section 11 of `references/running.md`: rows of the table "What is exported" for `gen_ai.chat`, `agent.session`, `factory.item` and `factory.round` (kind `span`), the row of `agent.turn` saying it now holds the call of the model and the tool calls, and `--final` described beside the daemon and `--once`. The rows that other revisions of the round add to the same table are kept at each merge. In `tests/telemetry-round.test.sh` and `tests/formats.test.sh`, only a check that reads on `agent.turn` what is now on `gen_ai.chat`, or that counts spans a final export adds, is updated, and each file passes whole in task 9. The step reads the table "What is exported" of section 11, from its header row `| Name | Kind | Written by | Trace |` to the blank line after it, for the six span names with kind `span`, and the paragraph **The daemon.** for `--final`.

- [x] 17. Read the prompts Claude Code takes while the agent works, and go on from a cursor entry of `session-trace-hierarchy`
  - Requirements: `R4.AC10`, `R13.AC5`, `R7.AC1`, `NFR5`
  - Design: Architecture ("Revision `tool-call-diagnostics`": "Queued prompts", "The cursor entry"), Testability Matrix (rows `R4.AC10`, `R13.AC5`, `R7.AC1`)
  - Verification:
    - command: ["bash", "tests/sessions.test.sh", "R4.AC10"]
      expect_output: "ok    criterion holds (agent-session-tracing R4.AC10)"
      covers: ["R4.AC10"]
    - command: ["bash", "tests/sessions.test.sh", "R13.AC5"]
      expect_output: "ok    criterion holds (agent-session-tracing R13.AC5)"
      covers: ["R13.AC5"]
    - command: ["bash", "tests/sessions.test.sh", "R7.AC1"]
      expect_output: "ok    a cursor entry of session-trace-hierarchy goes on from its offset and sends only the appended response (agent-session-tracing R7.AC1)"
      covers: ["R7.AC1", "NFR5"]
  - Notes: in `scripts/telemetry.py`: the Claude Code `attachment` line of type `queued_command` with `commandMode` `prompt` noted in `queued` (`[offset, time, hash, item]`, at most 16), without setting `time` or `first`, and handled as a prompt just before the next line of another response, the next prompt, or step 2 of the closing pass; the new fields of the `session` object, and an entry in the sixteen-field shape of `session-trace-hierarchy` completed (`cmodel`, `skill`, `queued`, `kind`, `skills`). Checks:
    - `R4.AC10`: a Claude Code session after `Item A: start`: a response with two `tool_use` parts at `2026-01-01T00:00:10.000Z`, the first `tool_result` at `00:00:20`, a queued prompt `Item C: also this` with `timestamp` `00:00:15`, the second `tool_result` at `00:00:25`, a second response at `00:00:30`, then `--final`: the first `agent.turn` and both `agent.tool_call` spans have the `traceId` of `A`, the second `agent.turn` and its `gen_ai.chat` that of `C`, and that `gen_ai.chat` starts at `"1767225625000000000"` (the second `tool_result`, not the queued prompt's time).
    - `R13.AC5`: an orchestrator `bash` call `herdr agent prompt wf-spec "Item C: also this"` with its `tool_use` at `T0` and its result at `T2`; a Claude Code `wf-spec` file whose queued prompt `Item C: also this` has `timestamp` `T1` and follows a `tool_result` at `T3` later than `T2`, then a response; later files of both agents; `--once`: the `agent.session` span of `wf-spec` in the trace of `C` has one link, the orchestrator call's `traceId` and computed `spanId`.
    - `R7.AC1`, added: a cursor entry written by the check in the sixteen-field shape of `session-trace-hierarchy` (a pending call without `kind` and `skills`, `turn` and `traces` without `skills`) at the offset after two responses of a pi file, a third response appended, `--once`: the `gen_ai.chat` of the appended response arrives and none of the first two; the check's name is `a cursor entry of session-trace-hierarchy goes on from its offset and sends only the appended response`.

- [x] 18. Give each shell tool call the kind of its command
  - Requirements: `R17.AC1`, `R17.AC2`, `R17.AC3`, `R17.AC4`
  - Design: Architecture ("Revision `tool-call-diagnostics`": "Reading a shell command"), Testability Matrix (rows `R17.AC1` to `R17.AC4`)
  - Verification:
    - command: ["bash", "tests/sessions.test.sh", "R17.AC1"]
      expect_output: "ok    criterion holds (agent-session-tracing R17.AC1)"
      covers: ["R17.AC1"]
    - command: ["bash", "tests/sessions.test.sh", "R17.AC2"]
      expect_output: "ok    criterion holds (agent-session-tracing R17.AC2)"
      covers: ["R17.AC2"]
    - command: ["bash", "tests/sessions.test.sh", "R17.AC3"]
      expect_output: "ok    criterion holds (agent-session-tracing R17.AC3)"
      covers: ["R17.AC3"]
    - command: ["bash", "tests/sessions.test.sh", "R17.AC4"]
      expect_output: "ok    criterion holds (agent-session-tracing R17.AC4)"
      covers: ["R17.AC4"]
  - Notes: in `scripts/telemetry.py`: one reading of a command (here-documents removed, the tokens of `shlex`) shared by the dispatches, the kind and the skills; simple commands, the program (keywords, assignments, wrappers, `bash`/`sh`/`python`/`python3` scripts, `python -m`), the kind table and its order; `kind` kept in the pending call; `factory.cmd.kind` on the `agent.tool_call` of a shell tool call only. Checks:
    - `R17.AC1`: nine pi `bash` calls with the commands of the acceptance check give `wait`, `lock`, `poll`, `proofs`, `test`, `walden`, `herdr`, `git` and `other`.
    - `R17.AC2`: `git status; sleep 5; bin/wait.py` gives `wait`; `while ! git fetch; do sleep 30; done` gives `poll`.
    - `R17.AC3`: `echo "unclosed` and a `bash` call whose `command` is the number 7 give `other`.
    - `R17.AC4`: a pi `read` call and a Claude Code `Edit` call give spans without `factory.cmd.kind`.

- [x] 19. Say why a tool call failed: its error type, exit code, timeout and status message
  - Requirements: `R14.AC1`, `R14.AC2`, `R14.AC3`, `R14.AC4`, `R14.AC5`, `R14.AC6`, `R14.AC7`, `NFR4`
  - Design: Architecture ("Revision `tool-call-diagnostics`": "Why a tool call failed"), Testability Matrix (rows `R14.AC1` to `R14.AC7`)
  - Verification:
    - command: ["bash", "tests/sessions.test.sh", "R14.AC1"]
      expect_output: "ok    criterion holds (agent-session-tracing R14.AC1)"
      covers: ["R14.AC1"]
    - command: ["bash", "tests/sessions.test.sh", "R14.AC2"]
      expect_output: "ok    criterion holds (agent-session-tracing R14.AC2)"
      covers: ["R14.AC2"]
    - command: ["bash", "tests/sessions.test.sh", "R14.AC3"]
      expect_output: "ok    criterion holds (agent-session-tracing R14.AC3)"
      covers: ["R14.AC3"]
    - command: ["bash", "tests/sessions.test.sh", "R14.AC4"]
      expect_output: "ok    criterion holds (agent-session-tracing R14.AC4)"
      covers: ["R14.AC4", "NFR4"]
    - command: ["bash", "tests/sessions.test.sh", "R14.AC5"]
      expect_output: "ok    criterion holds (agent-session-tracing R14.AC5)"
      covers: ["R14.AC5"]
    - command: ["bash", "tests/sessions.test.sh", "R14.AC6"]
      expect_output: "ok    criterion holds (agent-session-tracing R14.AC6)"
      covers: ["R14.AC6", "NFR4"]
    - command: ["bash", "tests/sessions.test.sh", "R14.AC7"]
      expect_output: "ok    criterion holds (agent-session-tracing R14.AC7)"
      covers: ["R14.AC7"]
  - Notes: in `scripts/telemetry.py`: the text of a failed result read in both capture modes, the tags `<tool_use_error>` removed, its lines, its status line and exit code, the error-type table of the design in its order, and three values kept with the call (type, code, message), with the held results of a Claude Code response until it completes; `error.type`, `factory.tool.timed_out`, `process.exit_code` and the status message on the record; the message in `full` capture cleaned with the exporter's cleaner and then cut to 256 characters. Checks (the results made up as the Conventions say):
    - `R14.AC1`: the nine failed results of the acceptance check give its nine types; and a Claude Code `Permission for this command was denied by a built-in Claude Code safety check …`, a `<tool_use_error>Blocked: sleep 30 followed by: …</tool_use_error>`, a `File content (31550 tokens) exceeds maximum allowed tokens (25000) …`, a pi `edit` result `Could not find edits[1] in f.txt …`, a Claude Code `Bash` result `Exit code 1` … `Command timed out after 2m`, and one `Exit code 1` … `done`, give `permission_denied`, `permission_denied`, `invalid_input`, `edit_mismatch`, `command_timeout` and `command_exit_nonzero`.
    - `R14.AC2`: `process.exit_code` is `{"intValue": "2"}` for `Command exited with code 2`, `"1"` for the Claude Code `Exit code 1`, and absent for the pi timeout.
    - `R14.AC3`: `factory.tool.timed_out` is `true` on the timed-out call and `false` on the call that exited with 2.
    - `R14.AC4`: in `metadata` capture, the nine calls of the acceptance check arrive with its nine fixed messages, and no received body holds the marker text written in their results.
    - `R14.AC5`: in `full` capture, `building\nFAIL: marker-x\n\nCommand exited with code 1` arrives with `FAIL: marker-x`; a result that is only `Command timed out after 30 seconds` with that line; a result whose last line is 300 characters of `m` with its first 256 (the test slices its own text).
    - `R14.AC6`: in `full` capture, a failed result whose last line starts with a `ghp_` token built from pieces arrives with `[REDACTED]` in its status message, and no received body holds the token; a failed result whose last line is 240 characters `a` followed by a 36-character `ghp_` token built from pieces arrives with `status.message` = those 240 characters then `[REDACTED]`, and no received body holds `ghp_` followed by the token's first 12 characters (a cut before the cleaning would export part of it).
    - `R14.AC7`: a pi `bash` result that is not an error and ends with `Command exited with code 0` gives a tool call span without `error.type`, `process.exit_code`, `factory.tool.timed_out` and `status.message`.

- [x] 20. Mark a failed or empty call of the model as an error, and infer the response model
  - Requirements: `R15.AC1`, `R15.AC2`, `R15.AC3`, `R15.AC4`, `R15.AC5`, `R15.AC6`, `R2.AC16`, `R2.AC3`, `NFR4`
  - Design: Architecture ("Revision `tool-call-diagnostics`": "A failed call of the model"), Testability Matrix (rows `R15.AC1` to `R15.AC6`, `R2.AC3`, `R2.AC16`)
  - Verification:
    - command: ["bash", "tests/sessions.test.sh", "R15.AC1"]
      expect_output: "ok    criterion holds (agent-session-tracing R15.AC1)"
      covers: ["R15.AC1"]
    - command: ["bash", "tests/sessions.test.sh", "R15.AC2"]
      expect_output: "ok    criterion holds (agent-session-tracing R15.AC2)"
      covers: ["R15.AC2"]
    - command: ["bash", "tests/sessions.test.sh", "R15.AC3"]
      expect_output: "ok    criterion holds (agent-session-tracing R15.AC3)"
      covers: ["R15.AC3"]
    - command: ["bash", "tests/sessions.test.sh", "R15.AC4"]
      expect_output: "ok    criterion holds (agent-session-tracing R15.AC4)"
      covers: ["R15.AC4", "NFR4"]
    - command: ["bash", "tests/sessions.test.sh", "R15.AC5"]
      expect_output: "ok    criterion holds (agent-session-tracing R15.AC5)"
      covers: ["R15.AC5"]
    - command: ["bash", "tests/sessions.test.sh", "R15.AC6"]
      expect_output: "ok    criterion holds (agent-session-tracing R15.AC6)"
      covers: ["R15.AC6"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC16"]
      expect_output: "ok    criterion holds (agent-session-tracing R2.AC16)"
      covers: ["R2.AC16"]
    - command: ["bash", "tests/sessions.test.sh", "R2.AC3"]
      expect_output: "ok    a pi response with responseModel carries no factory.model.inferred (agent-session-tracing R2.AC3)"
      covers: ["R2.AC3"]
  - Notes: in `scripts/telemetry.py`: at the completion of a response, status `error` and `error.type` `model_error`, `aborted` or `empty_model_response` on its `gen_ai.chat` record, the fixed message in `metadata` capture, and in `full` capture the first non-empty line of a pi `errorMessage`, cleaned and then cut to 256 characters; `gen_ai.response.model` from the requested model with `factory.model.inferred` = `true` when a pi response has no `responseModel`. Checks:
    - `R15.AC1` to `R15.AC3`: the pi responses of the acceptance checks give `status.code` 2 with `model_error`, `aborted`, `empty_model_response`; the response with `output` 0 and a `responseId` gives neither.
    - `R15.AC4`: in `metadata` capture those three arrive with `model error`, `aborted` and `empty model response`, and no body holds the marker of their `errorMessage`.
    - `R15.AC5`: in `full` capture a response with `stopReason` `error` and `errorMessage` `marker-e: overloaded\nmore` arrives with `status.message` `marker-e: overloaded`; one whose `errorMessage` is 240 characters `a` followed by a 36-character `ghp_` token built from pieces arrives with those 240 characters then `[REDACTED]`, and no received body holds `ghp_` followed by the token's first 12 characters.
    - `R15.AC6`: the responses of `R2.AC1` arrive with no `status.code` 2 and no `error.type`.
    - `R2.AC16`: a pi response of model `m-one` without `responseModel` carries `gen_ai.response.model` `m-one` and `factory.model.inferred` `true`; a pi response with no model, in a file with no `model_change`, carries neither.
    - `R2.AC3`, changed: the first version's checks, and a pi response with `responseModel` `m-two` carries no `factory.model.inferred`; the check's name is `a pi response with responseModel carries no factory.model.inferred`.

- [x] 21. Complete each compaction: operation, conversation, model, sizes and times
  - Requirements: `R16.AC1`, `R16.AC2`, `R16.AC3`, `R16.AC4`, `R16.AC5`, `R16.AC6`, `R16.AC7`
  - Design: Architecture ("Revision `tool-call-diagnostics`": "Compactions"), Testability Matrix (rows `R16.AC1` to `R16.AC7`)
  - Verification:
    - command: ["bash", "tests/sessions.test.sh", "R16.AC1"]
      expect_output: "ok    criterion holds (agent-session-tracing R16.AC1)"
      covers: ["R16.AC1"]
    - command: ["bash", "tests/sessions.test.sh", "R16.AC2"]
      expect_output: "ok    criterion holds (agent-session-tracing R16.AC2)"
      covers: ["R16.AC2"]
    - command: ["bash", "tests/sessions.test.sh", "R16.AC3"]
      expect_output: "ok    criterion holds (agent-session-tracing R16.AC3)"
      covers: ["R16.AC3"]
    - command: ["bash", "tests/sessions.test.sh", "R16.AC4"]
      expect_output: "ok    criterion holds (agent-session-tracing R16.AC4)"
      covers: ["R16.AC4"]
    - command: ["bash", "tests/sessions.test.sh", "R16.AC5"]
      expect_output: "ok    criterion holds (agent-session-tracing R16.AC5)"
      covers: ["R16.AC5"]
    - command: ["bash", "tests/sessions.test.sh", "R16.AC6"]
      expect_output: "ok    criterion holds (agent-session-tracing R16.AC6)"
      covers: ["R16.AC6"]
    - command: ["bash", "tests/sessions.test.sh", "R16.AC7"]
      expect_output: "ok    criterion holds (agent-session-tracing R16.AC7)"
      covers: ["R16.AC7"]
  - Notes: in `scripts/telemetry.py`: `cmodel` set by a pi `model_change` and by the first line of each response; on `agent.compaction`, `gen_ai.operation.name` `compaction`, `gen_ai.conversation.id`, `gen_ai.request.model`, `factory.compaction.tokens_before` and `factory.compaction.tokens_after`; its start from `compactMetadata.durationMs`, else from the time of the line before it. Expected times are literals of the test. Checks:
    - `R16.AC1`, `R16.AC2`: a pi compaction in session `s-one` and a Claude Code `compact_boundary` carry `compaction`, and `s-one` or the `sessionId`.
    - `R16.AC3`: a pi compaction after a response of `m-one` carries `m-one`; a Claude Code `compact_boundary` written while a response of `c-model` is held (its part lines before and after the boundary) carries `c-model`; a compaction on the first line of its file carries no `gen_ai.request.model`.
    - `R16.AC4`, `R16.AC5`: `tokensBefore` 180000 and `preTokens` 170000 give `factory.compaction.tokens_before` `"180000"` and `"170000"`; `postTokens` 9000 gives `factory.compaction.tokens_after` `"9000"`, and the pi compaction has none.
    - `R16.AC6`: a `compact_boundary` at `2026-01-01T00:01:00.000Z` with `durationMs` 41000 arrives with `"1767225619000000000"`/`"1767225660000000000"`.
    - `R16.AC7`: a pi compaction at `2026-01-01T00:00:30.000Z` after a line at `2026-01-01T00:00:10.000Z` arrives with `"1767225610000000000"`/`"1767225630000000000"`; one on the first line of its file at `T2` starts and ends at `T2`.

- [x] 22. Record the skills each tool call, turn and session loaded
  - Requirements: `R18.AC1`, `R18.AC2`, `R18.AC3`
  - Design: Architecture ("Revision `tool-call-diagnostics`": "Skills"), Testability Matrix (rows `R18.AC1` to `R18.AC3`)
  - Verification:
    - command: ["bash", "tests/sessions.test.sh", "R18.AC1"]
      expect_output: "ok    criterion holds (agent-session-tracing R18.AC1)"
      covers: ["R18.AC1"]
    - command: ["bash", "tests/sessions.test.sh", "R18.AC2"]
      expect_output: "ok    criterion holds (agent-session-tracing R18.AC2)"
      covers: ["R18.AC2"]
    - command: ["bash", "tests/sessions.test.sh", "R18.AC3"]
      expect_output: "ok    criterion holds (agent-session-tracing R18.AC3)"
      covers: ["R18.AC3"]
  - Notes: in `scripts/telemetry.py`: the skills of a call (Claude Code `Skill`, the read tool or `cat`/`head`/`sed`/`less`/`more`/`nl` of a skill path `…/skills/<name>/SKILL.md`), names kept only when they match `[A-Za-z0-9._:-]{1,128}`; `skill` set by a pi prompt `<skill name="…"`; `turn.skills` and `traces[key].skills`; `factory.skill.name` on the tool call, `factory.skills.loaded` on `agent.turn` and `agent.session`. Checks:
    - `R18.AC1`: a Claude Code `Skill` call with `skill` `walden`, a pi `read` of `/x/skills/walden-testability/SKILL.md`, a Claude Code `Read` of `/x/.claude/skills/other/SKILL.md` and a pi `bash` call `cat /x/skills/walden/SKILL.md` give `walden`, `walden-testability`, `other` and `walden`; a pi `read` of `/x/README.md`, a Claude Code `Read` of `/x/wt/repo/feat/SKILL.md` a pi `bash` call `cat /x/wt/repo/feat/SKILL.md` and a Claude Code `Skill` call whose `skill` is `x/y z` give no `factory.skill.name`.
    - `R18.AC2`: a pi turn whose prompt starts with `<skill name="walden" location="/x/skills/walden/SKILL.md">` and whose tool calls read the `SKILL.md` of `walden-testability` and again that of `walden` carries `walden,walden-testability`; a turn that loads none carries no `factory.skills.loaded`; `--final`.
    - `R18.AC3`: a session whose first turn loads `walden` and whose second loads `walden-testability` and `walden` carries `walden,walden-testability` on its `agent.session`; a session that loads none carries no `factory.skills.loaded`; `--final`.

- [x] 23. Switch `R11.AC5` and `C7` from removed `close.py` to `bin/factory close` (revision `readers-out`)
  - Requirements: `R11.AC5`, `C5`, `C6`, `C7`
  - Design: Architecture (revision `readers-out`, "`bin/factory close`"), Verification Plan, Testability Matrix (`R11.AC5`), Shared files
  - Notes: Update `tests/sessions.test.sh` (`c_R11_AC5`) to invoke `$F/bin/factory close --product "$prod"` (using `bin/factory` built/installed by `tests/lib.sh#new_factory`) in place of removed `close.py`. Task 9 replaces `tests/close.test.sh` with `factory-close` Go proofs and removes `scripts/close.py` from the `C6` grep; task 13 updates `c_R9_AC8`'s check label in `tests/hooks.test.sh` to `bin/factory close` (complete `script-event-hooks` task 27 before running Step 3 here).
  - Verification:
    - command: ["sh", "-c", "if grep -n 'close\\.py' tests/sessions.test.sh; then exit 1; fi; echo 'sessions.test.sh invokes bin/factory close'"]
      expect_output: "sessions.test.sh invokes bin/factory close"
      covers: ["R11.AC5", "C7"]
    - command: ["bash", "tests/sessions.test.sh", "R11.AC5"]
      expect_output: "ok    criterion holds (agent-session-tracing R11.AC5)"
      covers: ["R11.AC5", "C7"]
      timeout: 2m
    - command: ["bash", "tests/hooks.test.sh", "R9.AC8"]
      expect_output: "ok    bin/factory close runs bin/telemetry.py --final within its bound (script-event-hooks R9.AC8)"
      covers: ["R11.AC5"]
      timeout: 2m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC8_FinalExportBoundedKillsProcessGroup$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC8_FinalExportBoundedKillsProcessGroup"
      covers: ["R11.AC5", "C5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_EndToEnd_Binary$", "./internal/cli"]
      expect_output: "--- PASS: TestClose_EndToEnd_Binary"
      covers: ["C5"]

- [ ] 24. Classify `bin/factory wait` and `bin/factory lock` in `R17` and switch `tests/sessions.test.sh` live calls to `bin/factory` (revision `setup-out`)
  - Requirements: `R10.AC9`, `R10.AC10`, `R11.AC5`, `R14.AC1`, `R17.AC1`, `R17.AC2`, `C5`, `C6`, `C7`
  - Design: Architecture (revision `setup-out`, "Reading a shell command", "Why a tool call failed"), Verification Plan, Testability Matrix (`R11.AC5`, `R14.AC1`, `R17.AC1`, `R17.AC2`), Shared files
  - Notes: Complete after `otel-docs-and-integration-tests` task 14 (for updated `tests/lib.sh` `ensure_factory_bin`/`FACTORY_BIN` and `FACTORY_NOTIFY_SILENT=1`).
    - In `scripts/telemetry_commands.py#_simple_kind`: extend the `wait` and `lock` branches to match `name == "factory" and follows == "wait"` (`"wait"`) and `name == "factory" and follows == "lock"` (`"lock"`), alongside legacy `name == "wait.py"` and `name == "with-lock.sh"`, keeping `bin/factory status` and other `factory` subcommands as `None` (`"other"`). Leave `LOCK_BUSY` unchanged (`bin/factory lock` preserves `with-lock: <resource> is still held after <n>s` per `factory-lock#R4.AC8`).
    - In `tests/sessions.test.sh`:
      1. `second_factory` (`:293`): call `ensure_factory_bin` and `"$FACTORY_BIN" init "$F2" --name "$2" --prefix t --skill "$SKILL"` in place of `scripts/factory-init.sh`;
      2. `c_R11_AC5` (`:1492`): call `"$F/bin/factory" init --new-product "$P" --skill "$SKILL"` in place of `scripts/factory-init.sh --new-product "$P"`;
      3. `tree_round` (`:1517-1523`): populate canonical `board/events.jsonl` via `bin/factory item add A --title "Item A" --kind feature --source "test" --worktree "repo=wt/repo/core" --feature core` (using a temporary `t-orchestrator` pane in `state/panes.tsv` with `HERDR_PANE_ID`, removing that temporary `state/panes.tsv` afterward if it did not exist so agent-pane checks stay unaffected, and removing the mode-`0444` `$F/board/STATUS.md` with `rm -f "$file"` in `write_status` — or before calling `write_status` — so redirecting `> "$file"` succeeds and `board/STATUS.md` still holds both items `A` and `C` for Markdown readers) before running `"$F/bin/factory" lock plain -- true` in `$F/wt/repo/core` and in `$F`;
      4. `c_R17_AC1`: replace the legacy `bin/wait.py` and `bin/with-lock.sh` strings in the 9-command check with `bin/factory wait --limit 300` and `cd wt/r/x && ../../../bin/factory lock suite -- tests/run.sh`, and add a check named `bin/factory wait and bin/factory lock give wait and lock while bin/factory status gives other` testing `"bin/factory wait --limit 300"`, `"wait.py --timeout 300"`, `"cd wt/r/x && ../../../bin/factory lock suite -- tests/run.sh"`, `"with-lock.sh suite -- tests/run.sh"`, and `"bin/factory status"` (expecting `["wait", "wait", "lock", "lock", "other"]`);
      5. `c_R17_AC2`: replace `bin/wait.py` with `bin/factory wait` and add a check named `bin/factory wait wins over git and sleep in a compound command` testing `"git status; sleep 5; bin/factory wait"`, `"git status; sleep 5; wait.py"`, and `"while ! git fetch; do sleep 30; done"` (expecting `["wait", "wait", "poll"]`).
  - Verification:
    - command: ["sh", "-c", "if grep -nE 'factory-init\\.sh|bin/with-lock\\.sh|bin/wait\\.py' tests/sessions.test.sh; then exit 1; fi; echo 'sessions.test.sh invokes bin/factory and has no bin/<removed>'"]
      expect_output: "sessions.test.sh invokes bin/factory and has no bin/<removed>"
      covers: ["R11.AC5", "R17.AC1", "R17.AC2", "C7"]
    - command: ["bash", "tests/sessions.test.sh", "R17.AC1"]
      expect_output: "ok    bin/factory wait and bin/factory lock give wait and lock while bin/factory status gives other (agent-session-tracing R17.AC1)"
      covers: ["R17.AC1"]
      timeout: 2m
    - command: ["bash", "tests/sessions.test.sh", "R17.AC2"]
      expect_output: "ok    bin/factory wait wins over git and sleep in a compound command (agent-session-tracing R17.AC2)"
      covers: ["R17.AC2"]
      timeout: 2m
    - command: ["bash", "tests/sessions.test.sh", "R10.AC9", "R10.AC10", "R11.AC5", "R14.AC1"]
      expect_output: " passed, 0 failed"
      covers: ["R10.AC9", "R10.AC10", "R11.AC5", "R14.AC1"]
      timeout: 5m
