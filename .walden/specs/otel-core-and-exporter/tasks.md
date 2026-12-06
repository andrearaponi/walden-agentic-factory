---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-06T09:39:36Z
last_modified: 2026-12-06T09:39:36Z
approved_fingerprint: sha256:3e845ac9b28f6e968b30f0099fd5a811209281517ecbf466708f5ea6bfe3b324
source_design_approved_at: 2026-12-06T09:36:13Z
source_design_fingerprint: sha256:4ee19b0c0406d70768f43fb6647168ae24cde4e0ca9f1444ec54aeb99aaaeef4
---

# Implementation Plan

Conventions of every task below:

- **Files.** Three new files and no other change: `scripts/telemetry.py` (executable, `#!/usr/bin/env python3`, standard library only), `tests/mock-collector.py` and `tests/telemetry.test.sh`. Each task grows them; the design names their parts. `tests/lint.sh` runs `bash -n` and `shellcheck` on the test file and compiles the script, so both stay clean at every task.
- **Running one criterion.** `bash tests/telemetry.test.sh` runs every check. `bash tests/telemetry.test.sh <criterion> ...`, such as `R2.AC8`, runs only the checks of the criteria it names. A name that is not one of the 82 criteria of the test prints a `FAIL` line and makes the file exit 1, so a misspelt selector cannot pass. Each criterion's checks live in one function that makes its own scratch factory, mock collectors and spool, so it runs alone and in any order.
- **The line a proof matches.** Every check of a criterion ends its name with the marker `(otel-core-and-exporter <criterion>)`, as the design says. The function of a criterion starts with a helper that notes the count of checks, and ends with a helper that prints `ok    criterion holds (otel-core-and-exporter <criterion>)` only when at least one check ran since the start and none failed, and `FAIL  criterion holds (...)` otherwise. A proof matches that `ok` line and the exit status 0 of `finish`, so a missing function, a function without checks, a skipped criterion or a failed check cannot pass. `R1.AC1)` is not a substring of `R1.AC10)`: the closing parenthesis is part of the marker.
- **The whole file.** Run with no argument, the file ends with one more check, `every criterion of otel-core-and-exporter holds (82)`, which passes only when the closing `ok` line of each of the 82 criteria, listed literally in the test from `requirements.md`, was printed in this run. The end-to-end proof (task 8) matches it.
- **Environment of every check.** Every `OTEL_*`, `FACTORY_OTEL_CAPTURE` and proxy variable (`http_proxy`, `https_proxy`, `HTTP_PROXY`, `HTTPS_PROXY`, `ALL_PROXY`, `all_proxy`) is unset, and `no_proxy`/`NO_PROXY` are `127.0.0.1`. A check sets only the variables its case names, on the command line of the run (`VAR=value "$F/bin/telemetry.py" --once`) or in the scratch `factory.env`.
- **Mock collector.** `python3 -B "$TESTS/mock-collector.py" <folder> [<port>] &`, its pid added to `BG_PIDS`, then `wait_for <folder>/port`. A check reads `<folder>/requests.jsonl` with `json_of` or a short inline `python3 -c`. A *closed port* is the port of a mock that was started and then killed, read from its `port` file.
- **Daemons.** Every check that starts a daemon adds the pid of `state/telemetry/daemon.pid` to `BG_PIDS` as soon as it is known, and ends with `--stop`, so no daemon outlives the test even when a check fails. Daemons run with `--interval 0.2`.
- **Waiting.** No fixed sleep. A check polls for a file or a line with a limit (`wait_for` of `tests/lib.sh`, or a loop of `sleep 0.05` up to 10 seconds).
- **Expected values.** Literals of the requirements and of this plan: names, markers, times, numbers. Identifiers are computed by the test with `hashlib` from the formulas of the design ("Identifiers"), never by `scripts/telemetry.py`. Nothing imports `scripts/telemetry.py`, and every Python run of the tests uses `-B`, so no `__pycache__` appears in `scripts/` or `tests/`.
- **Secret samples.** The test builds each secret sample at run time from pieces (`"gh""p_"` and 36 letters and digits, `"-----BEGIN "` and `"PRIVATE KEY-----"`), so no tracked line looks like a real token to a secret scanner.
- **Read-only.** Every check works in the scratch folder of `tests/lib.sh` under `$TMPDIR` and writes nothing in the repository, so `walden verify` can run every proof again.
- **Timing.** `R2.AC8` decides a time bound in one run, with a margin of ten (a 500 ms timeout against an answer held 5 seconds; the run must end in under 4 seconds). It and the daemon checks of task 7 are sensitive to a loaded machine: run them where the full suites are serialised. The proofs carry no lock.
- **Task 13 (code review, finding 1.1).** Added after tasks 9 to 12 were completed: it narrows the exception of step 3 of the user name, and its proof matches the line of one added check of `R4.AC9`.
- **Test-first (round `wf-otel-r1`, tasks 1 to 8).** The implementer writes the checks of a task, sees them fail on the code as it is, then writes the code. When this plan was written, every proof below was run on the code of the worktree: each failed because `tests/telemetry.test.sh` and `scripts/telemetry.py` do not exist yet (`bash: tests/telemetry.test.sh: No such file or directory`, exit 127), and the end-to-end proofs failed because `tests/run.sh` printed no line of the telemetry test. The third step of task 8 holds today: it is a guard on the tree after the two runs, and its task fails through the first two. The form of every proof was checked too, on a copy of the tree with a frame of `tests/telemetry.test.sh` whose checks were placeholders: each proof passed there, the two runs of `tests/run.sh` included.
- **Revision `wf-otel-r2` (tasks 9 to 12, and the changed steps of task 8).** Tasks 1 to 8 were completed in round `wf-otel-r1`. The revision adds tasks 9 to 12 and changes the steps of task 8: the whole `tests/run.sh` runs once per round, at integration, so task 8 runs the test files that read `scripts/telemetry.py`, each once, and the count of criteria of the closing line becomes 82.
  - **Files of the revision.** `scripts/telemetry.py` (`Cleaner.__init__`, `Cleaner.basic`, `Cleaner.clean`, `any_value`, `attribute_list`, `_record_attributes`, `_truncated`, `to_span`, `to_log`, `Config._build_resource`, the constants `VERSION` and `CAPS`), `tests/telemetry.test.sh` (the 21 new criteria in `CRITERIA`, the added checks of `R4.AC3` and `R4.AC7`, the closing count `82`), section 11 of `references/running.md`, and the sentence of `CONTRIBUTING.md` that says where a version is. No other file (`C7`).
  - **New criteria.** `R2.AC12` to `R2.AC17`, `R4.AC9` to `R4.AC18` and `R8.AC1` to `R8.AC5` are added to `CRITERIA` in the order of `requirements.md`; until then their selector prints `FAIL  unknown criterion: <id>` and the file exits 1. Their proofs match the closing `ok    criterion holds (...)` line.
  - **Changed criteria.** `R4.AC3` and `R4.AC7` already print their closing line on today's code. Their proofs in task 10 match the line of one added check, quoted in full there, which cannot be printed before that check exists and holds; their closing lines are still matched by the proofs of tasks 6 and 7, which `walden verify` runs again.
  - **User names in a check.** A check sets `USER`, `LOGNAME` and `HOME` on the command line of the script's run (platform control), with the distinctive names of the design (`zqxuser`, `zqhome`, `qz`, `LOGNAME=factory`); the real name is read with `id -un` and checked only for its absence, and the checks that need it are skipped, with a line that says so, when it has fewer than 3 characters. Secret samples that hold a user name are built from pieces, as the other secret samples are.
  - **Expected values of the resource.** The version is read by the test from the front matter of `SKILL.md` with `sed`; `os.type` and `host.arch` come from the test's own table applied to `uname -s` and `uname -m` (the table of the design); `factory.base_commit` from the `state/origin` the test writes.
  - **Proofs run when the revision's tasks were written.** Run once on this worktree at its approved design (the code of round `wf-otel-r1`, no code of the revision). What each printed is summarised under each task and in the board of the item.

- [x] 1. Send span records to `/v1/traces` with `--once`, configured by the environment or `factory.env`
  - Requirements: `R1.AC6`, `R1.AC7`, `R2.AC1`, `R2.AC4`, `R2.AC5`, `R2.AC6`, `R2.AC7`, `R2.AC8`, `R7.AC1`, `R7.AC2`, `R7.AC3`, `R7.AC12`, `NFR1`, `NFR6`
  - Design: Architecture ("Where the script finds things", "Settings", "Transport", "Command line", "Test harness"), Verification Plan
  - Verification:
    - command: ["bash", "tests/telemetry.test.sh", "R1.AC6"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R1.AC6)"
      covers: ["R1.AC6"]
    - command: ["bash", "tests/telemetry.test.sh", "R1.AC7"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R1.AC7)"
      covers: ["R1.AC7"]
    - command: ["bash", "tests/telemetry.test.sh", "R2.AC1"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R2.AC1)"
      covers: ["R2.AC1"]
    - command: ["bash", "tests/telemetry.test.sh", "R2.AC4"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R2.AC4)"
      covers: ["R2.AC4"]
    - command: ["bash", "tests/telemetry.test.sh", "R2.AC5"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R2.AC5)"
      covers: ["R2.AC5"]
    - command: ["bash", "tests/telemetry.test.sh", "R2.AC6"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R2.AC6)"
      covers: ["R2.AC6"]
    - command: ["bash", "tests/telemetry.test.sh", "R2.AC7"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R2.AC7)"
      covers: ["R2.AC7"]
    - command: ["bash", "tests/telemetry.test.sh", "R2.AC8"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R2.AC8)"
      covers: ["R2.AC8", "NFR6"]
    - command: ["bash", "tests/telemetry.test.sh", "R7.AC1"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R7.AC1)"
      covers: ["R7.AC1"]
    - command: ["bash", "tests/telemetry.test.sh", "R7.AC2"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R7.AC2)"
      covers: ["R7.AC2"]
    - command: ["bash", "tests/telemetry.test.sh", "R7.AC3"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R7.AC3)"
      covers: ["R7.AC3"]
    - command: ["bash", "tests/telemetry.test.sh", "R7.AC12"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R7.AC12)"
      covers: ["R7.AC12"]
  - Notes: write `tests/mock-collector.py` whole, as the design's "Test harness" says (port file, `answer` file `<status> [<delay ms>]`, request logged and flushed before the delay, gzip decoded when the header says so, `allow_reuse_address`, `BrokenPipeError` and `ConnectionResetError` ignored). Write the frame of `tests/telemetry.test.sh` (selector, closing helpers, environment, the 61 names) and, in `scripts/telemetry.py`, the settings, the argument reading, the span records of the spool (`kind`, `name`, `start`, `end`), the resource with `service.name`, and `post` with `--once`. The cursor comes in task 3: until then every `--once` sends the whole spool. Checks, with the marker of their criterion:
    - `R2.AC1`: spans `alpha` and `beta`: one request, method `POST`, path `/v1/traces`, `Content-Type: application/json`, a body with `resourceSpans` whose span names are exactly `alpha` and `beta`.
    - `R2.AC4`: the endpoints `http://127.0.0.1:<port>/`, `http://127.0.0.1:<port>/otlp` and `http://127.0.0.1:<port>/otlp/` give the paths `/v1/traces`, `/otlp/v1/traces` and `/otlp/v1/traces`.
    - `R2.AC5`: with the compression unset, then `gzip`: the header `Content-Encoding: gzip`, and the mock decoded the body (its decoded body is the JSON with `resourceSpans`).
    - `R2.AC6`: `OTEL_EXPORTER_OTLP_COMPRESSION=none`: no `Content-Encoding` header, and the raw body parsed as JSON with `resourceSpans`.
    - `R2.AC7`: `OTEL_EXPORTER_OTLP_HEADERS=x-one=a%20b,x-two=c`, two `--once` runs with spans: every request has `x-one: a b` and `x-two: c`, and the resource's `service.name` is exactly `walden-agentic-factory` (a short header value rewrites no text).
    - `R2.AC8`: answer `200 5000`, `OTEL_EXPORTER_OTLP_TIMEOUT=500`: exit 1; the time of the run, measured by the test's own clock, under 4 seconds; one request on `/v1/traces` in `requests.jsonl`; standard error has a line with `traces` and `timed out`.
    - `R7.AC1`: answer 200: exit 0; and an enabled factory whose spool exists but is empty: exit 0, no request.
    - `R7.AC2`: answer 503: exit 1; a closed port: exit 1.
    - `R7.AC3`: answer 503: standard error has exactly one line, which holds `traces` and `503`, and no `Traceback`.
    - `R7.AC12`: with the endpoint set and records in the spool, no argument, `--once --daemon`, `--bogus`, `--interval 1` without `--daemon`, `--daemon --interval 0`, `--daemon --interval nan`: each exits 2, its standard error names `--once`, `--daemon`, `--stop` and `--status` (the usage), and the mock received no request.
    - `R1.AC6`: mock A named in `factory.env`, mock B in the environment: B received the spans, A received nothing; then `OTEL_EXPORTER_OTLP_ENDPOINT=` (present and empty) in the environment with A in `factory.env`: nothing is sent to A.
    - `R1.AC7`: no endpoint in the environment, mock A in `factory.env` (a line `OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:<port>"`): A receives the spans.

- [x] 2. Do nothing while telemetry is disabled
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R1.AC4`, `R1.AC5`, `NFR2`
  - Design: Architecture ("Settings": `enabled`; "Command line": the early exit of each mode)
  - Verification:
    - command: ["bash", "tests/telemetry.test.sh", "R1.AC1"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R1.AC1)"
      covers: ["R1.AC1", "NFR2"]
    - command: ["bash", "tests/telemetry.test.sh", "R1.AC2"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R1.AC2)"
      covers: ["R1.AC2", "NFR2"]
    - command: ["bash", "tests/telemetry.test.sh", "R1.AC3"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R1.AC3)"
      covers: ["R1.AC3", "NFR2"]
    - command: ["bash", "tests/telemetry.test.sh", "R1.AC4"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R1.AC4)"
      covers: ["R1.AC4", "NFR2"]
    - command: ["bash", "tests/telemetry.test.sh", "R1.AC5"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R1.AC5)"
      covers: ["R1.AC5", "NFR2"]
  - Notes: the check of `enabled` comes before any file of `state/telemetry/` is opened and before `urllib`, `gzip` or `fcntl` are imported. `--daemon` and `--status` exist here only as their disabled branch; task 7 writes the rest. Each negative check has a contrast run, so it cannot pass on a script that never sends or never writes:
    - `R1.AC1`: endpoint unset in the environment and in `factory.env`, mock listening, two spans in the spool: `--once` exits 0 and the mock has no request; then the same spool with the endpoint in the environment: the mock receives the spans.
    - `R1.AC2`: a listing of `state/telemetry/` (each file's path, size and `cksum`) is taken before and after `--once`, `--daemon` and `--status`, each run with the endpoint unset: the three are equal to the first. The folder holds a spool and the files that an enabled `--once` left there before the listing. In a second factory with no `state/telemetry/`, the folder still does not exist after the three runs.
    - `R1.AC3`: endpoint unset: `--daemon` exits 0; `ps -Aww -o command=` has no line that holds `$F/bin/telemetry.py`; there is no `state/telemetry/daemon.pid`.
    - `R1.AC4`: endpoint unset: `--status` exits 0 and its output has a line that holds `disabled`; with the endpoint set and `OTEL_SDK_DISABLED=true`, too.
    - `R1.AC5`: endpoint at the mock, spans in the spool: `OTEL_SDK_DISABLED=TRUE` and `OTEL_SDK_DISABLED=true` send nothing; then `OTEL_SDK_DISABLED=false` sends the spans.

- [x] 3. Read the spool from its cursor, and move the cursor only after every request succeeded
  - Requirements: `R5.AC1`, `R5.AC6`, `R5.AC7`, `R5.AC8`, `R5.AC9`, `R5.AC10`, `R6.AC1`, `R6.AC2`, `R6.AC3`, `R6.AC4`, `R7.AC11`, `NFR3`, `NFR5`
  - Design: Architecture ("The spool record, version 1", "An export cycle", `write_whole`, "Command line": `cannot write state/telemetry`), Failure Modes And Tradeoffs
  - Verification:
    - command: ["bash", "tests/telemetry.test.sh", "R5.AC1"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R5.AC1)"
      covers: ["R5.AC1"]
    - command: ["bash", "tests/telemetry.test.sh", "R5.AC6"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R5.AC6)"
      covers: ["R5.AC6"]
    - command: ["bash", "tests/telemetry.test.sh", "R5.AC7"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R5.AC7)"
      covers: ["R5.AC7"]
    - command: ["bash", "tests/telemetry.test.sh", "R5.AC8"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R5.AC8)"
      covers: ["R5.AC8"]
    - command: ["bash", "tests/telemetry.test.sh", "R5.AC9"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R5.AC9)"
      covers: ["R5.AC9"]
    - command: ["bash", "tests/telemetry.test.sh", "R5.AC10"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R5.AC10)"
      covers: ["R5.AC10"]
    - command: ["bash", "tests/telemetry.test.sh", "R6.AC1"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R6.AC1)"
      covers: ["R6.AC1", "NFR3", "NFR5"]
    - command: ["bash", "tests/telemetry.test.sh", "R6.AC2"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R6.AC2)"
      covers: ["R6.AC2", "NFR3"]
    - command: ["bash", "tests/telemetry.test.sh", "R6.AC3"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R6.AC3)"
      covers: ["R6.AC3", "NFR3"]
    - command: ["bash", "tests/telemetry.test.sh", "R6.AC4"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R6.AC4)"
      covers: ["R6.AC4", "NFR3", "NFR5"]
    - command: ["bash", "tests/telemetry.test.sh", "R7.AC11"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R7.AC11)"
      covers: ["R7.AC11"]
  - Notes: the export cycle of the design: `export.lock`, `cursors.json` written with `write_whole`, generation, batches of at most 500 records or 4 MiB (and always the first complete line), validation of every field of the record table, `last.json`. Span names below are the records' `name`; the checks read the names of the spans received, per run. Checks:
    - `R5.AC1`: spans `s1`, `s2`, `s3`, `--once`; `s4`, `s5`, `s6` appended, `--once`: the second run's requests hold exactly `s4`, `s5`, `s6`.
    - `R5.AC6`: the spool is the complete line of `p1` and the line of `p2` without its newline: `--once` sends only `p1`; the newline appended, `--once` sends only `p2`; a third `--once` sends nothing.
    - `R5.AC7`: the lines: span `v1`; `not json`; a record of kind `bogus`; span `bad-version` with `"v": 2`; span `bad-bool` with `"start": true`; span `bad-nan` with `"start": NaN`; span `bad-attrs` with `"attrs": [1]`; span `v2`. `--once` exits 0 and sends exactly `v1` and `v2`; the next `--once` sends nothing.
    - `R5.AC8`: endpoint set, no spool: `--once` exits 0 and the mock has no request.
    - `R5.AC9`: spans `o1` to `o5` exported; the spool replaced (`mv` of a new file) by the spans `n1` and `n2`, shorter than the cursor: `--once` sends exactly `n1` and `n2`.
    - `R5.AC10`: 2000 spans `s0000` to `s1999`: after one `--once`, exit 0, the requests on `/v1/traces` hold the 2000 names, each once, over more than one request, and none holds more than 500 spans; a second `--once` sends nothing.
    - `R6.AC1`: after a successful `--once`, the offset of `events.jsonl` in `cursors.json` equals the size of the spool from `wc -c`.
    - `R6.AC2`: `a1`, `a2` exported (offset X); `b1`, `b2` appended; answer 503: `--once` exits 1 and the offset is still X; a closed port: exit 1, offset X; answer 200 on a mock: `--once` sends exactly `b1` and `b2`, and the offset is the size of the spool.
    - `R6.AC3`: after a successful `--once`, a second `--once` with nothing appended adds no line to `requests.jsonl`.
    - `R6.AC4`: three spans, and `cursors.json` holds `not json`: `--once` exits 0 and sends the three; `cursors.json.bad` holds `not json`; `cursors.json` parses and its offset is the size of the spool.
    - `R7.AC11`: `state/telemetry` is a regular file, the endpoint set: `--once` exits 1; standard error has a line that starts with `telemetry: cannot write state/telemetry`; it has no `Traceback`, and holds neither the scratch folder's path nor `$HOME`.

- [x] 4. Give every round and item its identifiers, and build the resource
  - Requirements: `R2.AC9`, `R2.AC10`, `R2.AC11`, `R3.AC1`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R3.AC6`, `R3.AC7`, `R3.AC8`, `NFR3`, `NFR4`
  - Design: Architecture ("Identifiers", "OTLP JSON mapping": resource and span)
  - Verification:
    - command: ["bash", "tests/telemetry.test.sh", "R2.AC9"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R2.AC9)"
      covers: ["R2.AC9"]
    - command: ["bash", "tests/telemetry.test.sh", "R2.AC10"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R2.AC10)"
      covers: ["R2.AC10"]
    - command: ["bash", "tests/telemetry.test.sh", "R2.AC11"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R2.AC11)"
      covers: ["R2.AC11"]
    - command: ["bash", "tests/telemetry.test.sh", "R3.AC1"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R3.AC1)"
      covers: ["R3.AC1"]
    - command: ["bash", "tests/telemetry.test.sh", "R3.AC2"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R3.AC2)"
      covers: ["R3.AC2"]
    - command: ["bash", "tests/telemetry.test.sh", "R3.AC3"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R3.AC3)"
      covers: ["R3.AC3", "NFR4"]
    - command: ["bash", "tests/telemetry.test.sh", "R3.AC4"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R3.AC4)"
      covers: ["R3.AC4"]
    - command: ["bash", "tests/telemetry.test.sh", "R3.AC5"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R3.AC5)"
      covers: ["R3.AC5"]
    - command: ["bash", "tests/telemetry.test.sh", "R3.AC6"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R3.AC6)"
      covers: ["R3.AC6"]
    - command: ["bash", "tests/telemetry.test.sh", "R3.AC7"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R3.AC7)"
      covers: ["R3.AC7", "NFR3"]
    - command: ["bash", "tests/telemetry.test.sh", "R3.AC8"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R3.AC8)"
      covers: ["R3.AC8"]
  - Notes: the test computes the expected identifiers itself, with `hashlib.sha256` and the formulas of the design: `round_id` from `"walden-agentic-factory/round\0" + <real path of the factory> + "\0" + <ROUND>`, the first 16 hex characters; `trace_id` from `"trace\0" + round_id` (round) or `"trace\0" + round_id + "\0" + item` (item), the first 32. `ROUND` is what `new_factory` wrote in `factory.env` (`test round`), or what the check wrote. Checks:
    - `R2.AC9`: `OTEL_SERVICE_NAME=chosen-name` gives `service.name` = `chosen-name`; unset, and set but empty, give `walden-agentic-factory`; each resource has `service.name` exactly once.
    - `R2.AC10`: `OTEL_RESOURCE_ATTRIBUTES=deployment.environment=test,team=a%2Cb,service.name=ignored` with `OTEL_SERVICE_NAME=chosen`: `deployment.environment` = `test`, `team` = `a,b`, one `service.name`, equal to `chosen`; the same without `OTEL_SERVICE_NAME`: `service.name` = `ignored`.
    - `R2.AC11`: `factory.round.id` equals the test's `round_id`; with `OTEL_RESOURCE_ATTRIBUTES=factory.round.id=forged` too.
    - `R3.AC1`: a symbolic link to the factory folder; one `--once` through `$F/bin/telemetry.py`, one through `<link>/bin/telemetry.py`, each with a new span: the two `factory.round.id` are equal.
    - `R3.AC2`: two scratch factories with the same `ROUND`: their `factory.round.id` differ, and each equals the test's `round_id` of its own real path.
    - `R3.AC3`: a factory in a folder named `quokka-zebra-meadow`, with `ROUND="pelican-round"`: `factory.round.id` matches `^[0-9a-f]{16}$`, and holds neither `quokka-zebra-meadow`, `pelican-round`, `factory` nor `/`.
    - `R3.AC4`: one run sends a span of item `A`; a second run sends a span of item `A` and one of item `B`: the two `traceId` of `A` are equal and equal to the test's `trace_id` of `A`; that of `B` differs and equals the test's `trace_id` of `B`.
    - `R3.AC5`: two runs, each with a span without `item` (one of them with `"item": ""`): the two `traceId` are equal, equal to the test's round `trace_id`, and differ from the `trace_id` of item `A`.
    - `R3.AC6`: spans with and without an item, with and without `span_id`, and one with `"span_id": "0000000000000000"`: every `traceId` matches `^[0-9a-f]{32}$` and is not all zeros; every `spanId` and `parentSpanId` matches `^[0-9a-f]{16}$` and is not all zeros.
    - `R3.AC7`: three spans without `span_id`; answer 503, `--once` (exit 1); answer 200, `--once` (exit 0): the lists of `spanId` of the two requests are equal and hold three distinct values.
    - `R3.AC8`: a span with `"span_id": "00f067aa0ba902b7"` and `"parent_span_id": "53995c3f42cd8ad8"` arrives with that `spanId` and `parentSpanId`; a span with `"parent_span_id": "xyz"` arrives without `parentSpanId`.

- [x] 5. Export span, log and metric records with their fields and typed attributes
  - Requirements: `R2.AC2`, `R2.AC3`, `R5.AC2`, `R5.AC3`, `R5.AC4`, `R5.AC5`
  - Design: Architecture ("The spool record, version 1", "OTLP JSON mapping")
  - Verification:
    - command: ["bash", "tests/telemetry.test.sh", "R2.AC2"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R2.AC2)"
      covers: ["R2.AC2"]
    - command: ["bash", "tests/telemetry.test.sh", "R2.AC3"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R2.AC3)"
      covers: ["R2.AC3"]
    - command: ["bash", "tests/telemetry.test.sh", "R5.AC2"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R5.AC2)"
      covers: ["R5.AC2"]
    - command: ["bash", "tests/telemetry.test.sh", "R5.AC3"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R5.AC3)"
      covers: ["R5.AC3"]
    - command: ["bash", "tests/telemetry.test.sh", "R5.AC4"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R5.AC4)"
      covers: ["R5.AC4"]
    - command: ["bash", "tests/telemetry.test.sh", "R5.AC5"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R5.AC5)"
      covers: ["R5.AC5"]
  - Notes: times are written in the spool as JSON numbers and read with `Decimal`, so the expected nanoseconds below are exact literals. Checks:
    - `R2.AC2`: logs with the bodies `first log` and `second log`: one `POST` on `/v1/logs`, a body with `resourceLogs` that holds both bodies.
    - `R2.AC3`: metrics `factory.items` and `factory.agents`: one `POST` on `/v1/metrics`, a body with `resourceMetrics` that holds both names.
    - `R5.AC2`: the span `deploy`, `start` `1764843000.5`, `end` `1764843001.25`, `attrs` `{"s": "text", "i": 42, "d": 1.5, "b": true}`, `status` `error`, `status_message` `boom` arrives with `name` `deploy`, `startTimeUnixNano` `"1764843000500000000"`, `endTimeUnixNano` `"1764843001250000000"`, the four attributes, and `status` `{"code": 2, "message": "boom"}`; a span with `start` `1764843000.123456789` arrives with `"1764843000123456789"`; a span with `status` `ok` has `status.code` 1.
    - `R5.AC3`: the log of item `A`, `time` `1764843002`, `severity` `WARN`, `body` `lock waited`, `attrs` `{"k": "v"}` arrives with `timeUnixNano` `"1764843002000000000"`, `severityText` `WARN`, `severityNumber` 13, `body.stringValue` `lock waited`, the attribute `k`, and the `traceId` of the test's `trace_id` of `A`; a log with `severity` `WARNING` arrives with `WARN` and 13; one without `severity`, with `INFO` and 9.
    - `R5.AC4`: the metric `factory.items`, `value` 3, `unit` `{item}`, `time` `1764843003`, `attrs` `{"state": "ready"}` arrives as a `gauge` whose one data point has `asInt` `"3"`, `timeUnixNano` `"1764843003000000000"` and the attribute `state`, with the metric's `unit` `{item}`; a metric with `value` `2.5` arrives with `asDouble` 2.5; one with `value` `-1`, with `asInt` `"-1"`.
    - `R5.AC5`: on a span and on a log, the attributes `t` = `"text"`, `n` = 42, `f` = 1.5, `b` = true arrive as `{"stringValue": "text"}`, `{"intValue": "42"}`, `{"doubleValue": 1.5}`, `{"boolValue": true}`.

- [x] 6. Capture content only in `full`, redact secrets, replace paths, and cut long texts
  - Requirements: `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC4`, `R4.AC5`, `R4.AC6`, `R4.AC8`, `NFR4`
  - Design: Architecture ("Cleaning a text", "OTLP JSON mapping": capture and `truncated`)
  - Verification:
    - command: ["bash", "tests/telemetry.test.sh", "R4.AC1"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R4.AC1)"
      covers: ["R4.AC1", "NFR4"]
    - command: ["bash", "tests/telemetry.test.sh", "R4.AC2"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R4.AC2)"
      covers: ["R4.AC2"]
    - command: ["bash", "tests/telemetry.test.sh", "R4.AC3"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R4.AC3)"
      covers: ["R4.AC3", "NFR4"]
    - command: ["bash", "tests/telemetry.test.sh", "R4.AC4"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R4.AC4)"
      covers: ["R4.AC4"]
    - command: ["bash", "tests/telemetry.test.sh", "R4.AC5"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R4.AC5)"
      covers: ["R4.AC5"]
    - command: ["bash", "tests/telemetry.test.sh", "R4.AC6"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R4.AC6)"
      covers: ["R4.AC6", "NFR4"]
    - command: ["bash", "tests/telemetry.test.sh", "R4.AC8"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R4.AC8)"
      covers: ["R4.AC8", "NFR4"]
  - Notes: `clean` as the design orders it: paths, then secrets, then size. The secret values of the settings (header values and the endpoint's password of 8 characters or more) are part of step 2 here; their check is `R4.AC7`, in task 7, because it reads the output of `--status` and the files of the daemon. Checks:
    - `R4.AC1`: a span and a log whose `content` is `{"prompt": "content-marker-91"}` and whose `attrs` hold `{"visible": "attr-marker-37"}`: with `FACTORY_OTEL_CAPTURE` unset, `metadata` and `verbose`, no received body holds `content-marker-91`, and the bodies hold `attr-marker-37` (they were exported).
    - `R4.AC2`: the same records with `full`: the span and the log have the attribute `prompt` = `content-marker-91`.
    - `R4.AC3`: in `full`, one record whose `attrs` and `content` hold one sample of each kind, under names that are not secret keys (`note1`, `note2`, ...): `Bearer <token>`, a `ghp_` token, a `github_pat_` token, an `sk-` token, a `BEGIN PRIVATE KEY` block and a `BEGIN RSA PRIVATE KEY` block (each with its `END` line), `password="s3 cr3t"`, `{"api_key": "<value>"}`, `GITHUB_TOKEN=<value>`, `Authorization: Basic <value>`; and the attribute `access_token` = `<value>`. No received body holds any secret part of a sample (the tokens, the key blocks' bodies, `s3 cr3t` and the values); `password="s3 cr3t"` arrives as `password="[REDACTED]"`, `{"api_key": "<value>"}` as `{"api_key": "[REDACTED]"}`, and `access_token` as `[REDACTED]`; every other sample's attribute holds `[REDACTED]`. Beside them, the text attribute `usage` = `gen_ai.usage.input_tokens=1500` arrives as it is, and the integer attribute `gen_ai.usage.input_tokens` = 1500 arrives as `{"intValue": "1500"}`.
    - `R4.AC4`: an attribute of 70000 bytes of `a` arrives with exactly 65536 bytes of `a`; an attribute of 30000 `€` (90000 bytes) arrives as 21845 `€`, 65535 bytes of valid UTF-8.
    - `R4.AC5`: the span with the 70000-byte attribute has `truncated` = `{"boolValue": true}`; a log whose body has 70000 bytes has it too; a span with no long text has no `truncated` attribute.
    - `R4.AC6`: in `full`, an attribute made of 65519 bytes of `a`, a space, a 40-character `ghp_` token (from byte 65520), a space and 100 bytes of `z` arrives equal to 65519 `a`, ` [REDACTED] ` and 5 `z` (65536 bytes); no body holds `ghp_` or the token's last 36 characters; the span has `truncated` = true.
    - `R4.AC8`: with `HOME` set to `$SCRATCH/home-of-test`, the attributes `$F/wt/repo/x` and `$HOME/.config/x` arrive as `<factory>/wt/repo/x` and `~/.config/x`; no received body holds the path of `$F` or the value of `$HOME`.

- [x] 7. Run a daemon, stop it, report the state, and keep header values out of every output
  - Requirements: `R4.AC7`, `R6.AC5`, `R7.AC4`, `R7.AC5`, `R7.AC6`, `R7.AC7`, `R7.AC8`, `R7.AC9`, `R7.AC10`, `NFR3`, `NFR4`, `NFR6`
  - Design: Architecture ("Command line": `--daemon`, `--daemon-loop`, `--stop`, `--status`; "An export cycle": `export.lock`; "Cleaning a text": secret values)
  - Verification:
    - command: ["bash", "tests/telemetry.test.sh", "R4.AC7"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R4.AC7)"
      covers: ["R4.AC7", "NFR4"]
    - command: ["bash", "tests/telemetry.test.sh", "R6.AC5"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R6.AC5)"
      covers: ["R6.AC5", "NFR3"]
    - command: ["bash", "tests/telemetry.test.sh", "R7.AC4"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R7.AC4)"
      covers: ["R7.AC4"]
    - command: ["bash", "tests/telemetry.test.sh", "R7.AC5"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R7.AC5)"
      covers: ["R7.AC5"]
    - command: ["bash", "tests/telemetry.test.sh", "R7.AC6"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R7.AC6)"
      covers: ["R7.AC6"]
    - command: ["bash", "tests/telemetry.test.sh", "R7.AC7"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R7.AC7)"
      covers: ["R7.AC7", "NFR3"]
    - command: ["bash", "tests/telemetry.test.sh", "R7.AC8"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R7.AC8)"
      covers: ["R7.AC8", "NFR6"]
    - command: ["bash", "tests/telemetry.test.sh", "R7.AC9"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R7.AC9)"
      covers: ["R7.AC9"]
    - command: ["bash", "tests/telemetry.test.sh", "R7.AC10"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R7.AC10)"
      covers: ["R7.AC10", "NFR4"]
  - Notes: the daemon of the design: `daemon.lock` held for its life, `daemon.pid` and `last.json` with `write_whole`, `daemon.log`, `--stop` with its bounded waits. Checks:
    - `R7.AC4`: `--daemon --interval 0.2` exits 0 and prints `daemon started (pid N)`; then the span `late` is appended: the mock receives `late` with no other command; `--stop`.
    - `R7.AC5`: two `--daemon` runs: both exit 0; the second prints `a daemon runs (pid N)` with the pid of the first; `ps -Aww -o pid=,command=` has exactly one line that holds `$F/bin/telemetry.py` and `--daemon-loop`; `--stop`.
    - `R7.AC6`: `state/telemetry/daemon.pid` holds the pid of a process that has ended: `--daemon` exits 0; `--status` has `daemon: running (pid M)`, M is not the old pid, and `kill -0 M` succeeds; `--stop`.
    - `R7.AC7`: a closed port; spans in the spool; `--daemon --interval 0.2` on that port; once `last.json` exists, it says `"ok": false`; then a mock on that port: it receives the spans; `kill -0` of the daemon's pid still succeeds; `--stop`.
    - `R7.AC8`: a daemon of pid N: `--stop` exits 0 and prints `daemon stopped (pid N)`; right after it returns, `kill -0 N` fails and `--status` has `daemon: not running`.
    - `R7.AC9`: no daemon, endpoint set: `--stop` exits 0 and prints `no daemon runs`; the same with the endpoint unset.
    - `R7.AC10`: the endpoint `http://user:pw@127.0.0.1:<port>/?k=v`; spans; answer 503, `--once`; answer 200, `--once`; `--status` exits 0 and prints, as lines, `telemetry: enabled`, `endpoint: http://127.0.0.1:<port>/`, `capture: metadata`, `daemon: not running`, `pending: events.jsonl 0 bytes`, and `last export: <YYYY-MM-DD HH:MM:SS> ok`; its output holds neither `pw` nor `k=v`. The mock received `Authorization: Basic` with `user:pw` in base64.
    - `R4.AC7`: `OTEL_EXPORTER_OTLP_HEADERS=x-marker=hdrmark-7f3a9c`; spans that do not hold the marker; answer 503, `--once`; answer 200, `--once`; `--status`; `--daemon --interval 0.2`, a span appended and a wait until the mock receives it, `--stop`. Every request has `x-marker: hdrmark-7f3a9c`; no received body, no standard output or error of these runs, and no file under `state/telemetry/` but `events.jsonl` (`cursors.json`, `last.json`, `daemon.log` and the others) holds `hdrmark-7f3a9c`. Then a span whose attribute `note` is `x hdrmark-7f3a9c y`, `--once`: the body holds no `hdrmark-7f3a9c`.
    - `R6.AC5`: spans `r0` to `r9`; answer `200 1000`; `--daemon --interval 0.2`; wait for `requests.jsonl`, which the mock writes before it holds its answer, so the daemon's cycle holds `export.lock`; then `--once`: it exits 0; after `--stop`, the `spanId` values of all the requests received are ten, each once.

- [x] 8. The test files that read the script pass, under both `PATH`s for its own file, and the tree stays clean
  - Requirements: `NFR1`, `C5`
  - Design: Verification Plan
  - Verification:
    - command: ["env", "PATH=/usr/bin:/bin:/usr/sbin:/sbin", "bash", "tests/telemetry.test.sh"]
      expect_output: "ok    every criterion of otel-core-and-exporter holds (82)"
      covers: ["NFR1", "C5"]
      timeout: 15m
    - command: ["bash", "tests/lint.sh"]
      expect_output: " passed, 0 failed"
      covers: ["C5", "NFR1"]
      timeout: 10m
    - command: ["bash", "tests/sessions.test.sh"]
      expect_output: "ok    every criterion of agent-session-tracing holds ("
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
    - command: ["bash", "tests/telemetry-round.test.sh"]
      expect_output: "ok    every criterion of otel-docs-and-integration-tests holds ("
      covers: ["C5"]
      timeout: 15m
    - command: ["bash", "tests/formats.test.sh"]
      expect_output: " passed, 0 failed"
      covers: ["C5"]
      timeout: 10m
    - command: ["sh", "-c", "found=$(find scripts tests -name __pycache__ -o -name '*.pyc'); test -z \"$found\" && echo no-bytecode-in-scripts-or-tests"]
      expect_output: "no-bytecode-in-scripts-or-tests"
      covers: ["NFR1"]
  - Notes: no new code is expected. The whole `tests/run.sh` is not a proof of this feature: the round runs it once, at integration, under both `PATH`s, and that run decides the `tests/run.sh` half of `C5` (the factory's plan, "Integration and delivery"; revision of round `wf-otel-r2`; the evidence of round `wf-otel-r1` came from two runs of `tests/run.sh`). The steps run, each once, `tests/telemetry.test.sh` whole under `PATH=/usr/bin:/bin:/usr/sbin:/sbin` (the system's `bash` and `python3`, 3.9 on macOS), whose closing line is printed only when all 82 criteria held in that run, while the steps of tasks 1 to 12 run its criteria under the default `PATH` (`NFR1`); `tests/lint.sh`; and the files of the other features whose records pass through the cleaner, the caps and the resource: `tests/sessions.test.sh` (its `R6.AC5` accepts the 4 KB cap), `tests/hooks.test.sh`, `tests/lifecycle.test.sh`, `tests/telemetry-round.test.sh` and `tests/formats.test.sh`. A step of another file matches the start of its closing line without its count, which the revisions of those features change; `tests/lint.sh` and `tests/formats.test.sh`, which have no such line, print `<n> passed, 0 failed` only when no check failed (a line with `10 failed` does not hold the expected text). The last step reads the tree after the runs: no Python run left bytecode.
  - Proofs run when the revision's tasks were written: see the board of the item.

- [x] 9. Give every export request the resource that tells builds and systems apart
  - Requirements: `R2.AC12`, `R2.AC13`, `R2.AC14`, `R2.AC15`, `R2.AC16`, `R2.AC17`, `NFR8`, `C7`
  - Design: Architecture ("OTLP JSON mapping": the resource, `VERSION`, `factory.base_commit`; "Documentation": `CONTRIBUTING.md`), Testability Matrix (rows `R2.AC12` to `R2.AC17`)
  - Verification:
    - command: ["bash", "tests/telemetry.test.sh", "R2.AC12"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R2.AC12)"
      covers: ["R2.AC12", "NFR8"]
    - command: ["bash", "tests/telemetry.test.sh", "R2.AC13"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R2.AC13)"
      covers: ["R2.AC13"]
    - command: ["bash", "tests/telemetry.test.sh", "R2.AC14"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R2.AC14)"
      covers: ["R2.AC14"]
    - command: ["bash", "tests/telemetry.test.sh", "R2.AC15"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R2.AC15)"
      covers: ["R2.AC15", "NFR8"]
    - command: ["bash", "tests/telemetry.test.sh", "R2.AC16"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R2.AC16)"
      covers: ["R2.AC16", "NFR8"]
    - command: ["bash", "tests/telemetry.test.sh", "R2.AC17"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R2.AC17)"
      covers: ["R2.AC17"]
    - command: ["sh", "-c", "grep -n 'scripts/telemetry_core.py' CONTRIBUTING.md | grep -q VERSION && echo contributing-names-the-version-constant"]
      expect_output: "contributing-names-the-version-constant"
      covers: ["C7"]
  - Notes: revision `telemetry-modules` (round `wf-r3`): the step of `C7` greps `scripts/telemetry_core.py`, the module that holds `VERSION`, which `CONTRIBUTING.md` names since that revision; run once at `d223632`, the old step exited 1 and the new one printed its line. The five steps of the resource in order (`service.name`, the computed attributes, the pairs of `OTEL_RESOURCE_ATTRIBUTES`, `OTEL_SERVICE_NAME`, the round), `VERSION` next to `NAME` equal to the `version:` of `SKILL.md`, `factory.base_commit` from the first hexadecimal word of the `product-commit:` line of `state/origin` read with `errors="replace"`, `deployment.environment.name` = `local` unless a pair gives it or `deployment.environment`. In `CONTRIBUTING.md`, the sentence on where a version is names `VERSION` in `scripts/telemetry_core.py` and the check that keeps it equal to `SKILL.md`. Checks:
    - `R2.AC12`: any export: `service.version` is the version the test read from `SKILL.md`.
    - `R2.AC13`: `telemetry.sdk.name` `walden-agentic-factory`, `telemetry.sdk.language` `python`, `telemetry.sdk.version` that version.
    - `R2.AC14`: no pairs: `deployment.environment.name` `local`; `deployment.environment.name=staging`: `staging`; `deployment.environment=test`: `test` under that key and no `deployment.environment.name`.
    - `R2.AC15`: `os.type` and `host.arch` equal the test's mapping of `uname -s` and `uname -m`.
    - `R2.AC16`: `state/origin` with `product-commit: e2e6cd9, with changes that are not committed` (the form `scripts/factory-init.sh` writes for a product with uncommitted changes, where the word is followed by a comma): `factory.base_commit` `e2e6cd9`; with `product-commit: e2e6cd9 of <scratch>/outer, the repository that it is in`: `e2e6cd9`, and the scratch path in no body; `product-commit: not a repository`: absent; no file: absent, exit 0.
    - `R2.AC17`: `OTEL_RESOURCE_ATTRIBUTES=service.version=9.9.9,os.type=plan9`: `9.9.9` and `plan9`, the other attributes as without pairs.
  - Proofs run when written: the six steps printed `FAIL  unknown criterion: <id>` and exited 1; the step of `CONTRIBUTING.md` printed nothing and exited 1.
- [x] 10. Replace user names and the folders of users, also in dash-encoded paths, after the secrets
  - Requirements: `R4.AC9`, `R4.AC10`, `R4.AC11`, `R4.AC12`, `R4.AC13`, `R4.AC14`, `R4.AC3`, `R4.AC7`, `NFR4`
  - Design: Architecture ("Cleaning a text": steps 1.2, 1.4, 1.5, the left boundary, step 2 secrets, step 3 user name), Testability Matrix (rows `R4.AC3`, `R4.AC7`, `R4.AC9` to `R4.AC14`)
  - Verification:
    - command: ["bash", "tests/telemetry.test.sh", "R4.AC9"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R4.AC9)"
      covers: ["R4.AC9", "NFR4"]
    - command: ["bash", "tests/telemetry.test.sh", "R4.AC10"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R4.AC10)"
      covers: ["R4.AC10"]
    - command: ["bash", "tests/telemetry.test.sh", "R4.AC11"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R4.AC11)"
      covers: ["R4.AC11", "NFR4"]
    - command: ["bash", "tests/telemetry.test.sh", "R4.AC12"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R4.AC12)"
      covers: ["R4.AC12", "NFR4"]
    - command: ["bash", "tests/telemetry.test.sh", "R4.AC13"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R4.AC13)"
      covers: ["R4.AC13", "NFR4"]
    - command: ["bash", "tests/telemetry.test.sh", "R4.AC14"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R4.AC14)"
      covers: ["R4.AC14"]
    - command: ["bash", "tests/telemetry.test.sh", "R4.AC3"]
      expect_output: "ok    a token that holds the user name is redacted whole (otel-core-and-exporter R4.AC3)"
      covers: ["R4.AC3", "NFR4"]
    - command: ["bash", "tests/telemetry.test.sh", "R4.AC7"]
      expect_output: "ok    a header value that holds the user name stays out of every body (otel-core-and-exporter R4.AC7)"
      covers: ["R4.AC7", "NFR4"]
  - Notes: the order paths, secrets, user names, size; the pi and Claude Code forms of `ROOT` and `REAL`; the folder after `/home/` or `/Users/` and after `home-` or `Users-` of a dash-encoded path; the left boundary of steps 1.1, 1.3 and 1.4; the user names of `USER`, `LOGNAME` and the password database, 3 characters or more, whole words in any case, except the placeholders as written (`<user>`, `<factory>`, `[REDACTED]`). Checks:
    - `R4.AC9`: `USER` and `LOGNAME` `zqxuser`: `drwx 2 zqxuser staff` → `drwx 2 <user> staff`, `ZqxUser wrote` → `<user> wrote`, `zqxusers` unchanged; `owner <id -un> here` → `owner <user> here`; no body holds `id -un` as a whole word.
    - `R4.AC10`: `USER` and `LOGNAME` `qz`: `qz said` unchanged, `/home/qz/x` → `/home/<user>/x`.
    - `R4.AC11`: the texts of the acceptance check, and `-I/home/someone/include` → `-I/home/<user>/include`.
    - `R4.AC12`: the pi form between `--` → `--<factory>--`; the Claude Code form followed by `-wt-repo-x` → `<factory>-wt-repo-x`; neither form in any body.
    - `R4.AC13`: `/s/--Users-alice-dev-x--/f.jsonl` → `/s/--Users-<user>-dev-x--/f.jsonl`, `projects/-home-bob-dev-x` → `projects/-home-<user>-dev-x`, `make-home-page` unchanged.
    - `R4.AC14`: `HOME=$SCRATCH/zqhome`, `USER=zqhome`, `LOGNAME=factory`: `$HOME/x` → `~/x`, the factory's path → `<factory>`, no `<user>` in either.
    - `R4.AC3`, added: `USER` and `LOGNAME` `zqxuser`, the samples `sk-zqxuser-0123456789abcdefABCDEF` and `Bearer zqxuser.abcdefghijklmnop` in `full`: neither sample, no `sk-<user>` and no `Bearer <user>` in any body, `[REDACTED]` present; check `a token that holds the user name is redacted whole`.
    - `R4.AC7`, added: `USER` and `LOGNAME` `zqxuser`, `OTEL_EXPORTER_OTLP_HEADERS=x-k=hdr-zqxuser-secretvalue`, a record that holds that value: the value only in the request headers, no `secretvalue` and no `hdr-<user>` in any body, output or file of `state/telemetry/` but the spool; check `a header value that holds the user name stays out of every body`.
  - Proofs run when written: the six steps of new criteria printed `FAIL  unknown criterion: <id>`; the steps of `R4.AC3` and `R4.AC7` printed their closing `ok` line and not the quoted check.
  - Revised after the code review (finding 1.1): the exception of step 3 is narrowed to the placeholders as written; task 13 carries the change.
- [x] 11. Cut the tool calls and the thinking to their caps, and say what was cut
  - Requirements: `R4.AC15`, `R4.AC16`, `R4.AC17`, `R4.AC18`, `NFR7`
  - Design: Architecture ("Cleaning a text": step 4 and the report of a cut), Testability Matrix (rows `R4.AC15` to `R4.AC18`)
  - Verification:
    - command: ["bash", "tests/telemetry.test.sh", "R4.AC15"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R4.AC15)"
      covers: ["R4.AC15", "NFR7"]
    - command: ["bash", "tests/telemetry.test.sh", "R4.AC16"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R4.AC16)"
      covers: ["R4.AC16", "NFR7"]
    - command: ["bash", "tests/telemetry.test.sh", "R4.AC17"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R4.AC17)"
      covers: ["R4.AC17"]
    - command: ["bash", "tests/telemetry.test.sh", "R4.AC18"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R4.AC18)"
      covers: ["R4.AC18"]
  - Notes: `CAPS` by attribute name, `MAX_TEXT` for the rest, `clean` returning the size before the cut, `_truncated` adding `truncated`, `factory.attr.truncated_fields` (sorted names, `arrayValue`) and `factory.attr.<name>.original_bytes` last. Checks:
    - `R4.AC15`: `full`; a `gen_ai.tool.call.result` of 5000 bytes: at most 4096 bytes, a prefix of the text written; arguments of `€` across byte 4096: valid UTF-8, at most 4096; a result of 4000 bytes on another span: whole.
    - `R4.AC16`: `factory.thinking` of 3000 bytes: at most 2048; of 2000: whole; a `factory.prompt` of 5000: whole.
    - `R4.AC17`: a span with a result of 5000 bytes and arguments of 100: `factory.attr.truncated_fields` is an `arrayValue` of `gen_ai.tool.call.result` only, and `truncated` is `true`; a span with no long text has neither; a spool log record whose `attrs` hold `big` of 70000 bytes: its log has `factory.attr.truncated_fields` = [`big`] (the log path, `to_log`, makes its own report of a cut).
    - `R4.AC18`: that span: `factory.attr.gen_ai.tool.call.result.original_bytes` `intValue` `"5000"`, none for the arguments; an attribute `big` of 70000 bytes on a span: `"70000"`; the log of `R4.AC17`: `factory.attr.big.original_bytes` `"70000"`.
  - Proofs run when written: the four steps printed `FAIL  unknown criterion: <id>`.
- [x] 12. Say the semantics of the tokens, the resource, the user names and the caps in the telemetry section
  - Requirements: `R8.AC1`, `R8.AC2`, `R8.AC3`, `R8.AC4`, `R8.AC5`
  - Design: Architecture ("Documentation"), Testability Matrix (rows `R8`)
  - Verification:
    - command: ["bash", "tests/telemetry.test.sh", "R8.AC1"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R8.AC1)"
      covers: ["R8.AC1"]
    - command: ["bash", "tests/telemetry.test.sh", "R8.AC2"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R8.AC2)"
      covers: ["R8.AC2"]
    - command: ["bash", "tests/telemetry.test.sh", "R8.AC3"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R8.AC3)"
      covers: ["R8.AC3"]
    - command: ["bash", "tests/telemetry.test.sh", "R8.AC4"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R8.AC4)"
      covers: ["R8.AC4"]
    - command: ["bash", "tests/telemetry.test.sh", "R8.AC5"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R8.AC5)"
      covers: ["R8.AC5"]
  - Notes: the two places of section 11 of `references/running.md` that the design names, in the style of the section and under the factory's writing skills; `tests/lint.sh` keeps checking the words `full`, `[REDACTED]`, `64 KB` and `truncated`. Each check reads section 11 with a short inline Python and looks for the words of the acceptance check; a *sentence*, in `R8.AC1` and `R8.AC5`, is the text between two of `.`, `!`, `?` followed by a blank, or a blank line:
    - `R8.AC1`: the three token attributes named, and one sentence that names `gen_ai.usage.input_tokens` and both cache attributes and holds `included` or `part of` (`parts of`).
    - `R8.AC2`: `agent.name` and `gen_ai.agent.name` named with the word `alias`.
    - `R8.AC3`: the eight resource attributes of `R2.AC12` to `R2.AC16` named.
    - `R8.AC4`: `<user>`, `/home/` and `/Users/` named.
    - `R8.AC5`: `4 KB` with no digit before it (`(?<![0-9])4 KB`, since section 11 already says `64 KB`) in a sentence that names `gen_ai.tool.call.arguments` and `gen_ai.tool.call.result`; `2 KB` with no digit before it in a sentence that names `factory.thinking`; `64 KB`, `truncated`, `factory.attr.truncated_fields` and `original_bytes`.
  - Proofs run when written: the five steps printed `FAIL  unknown criterion: <id>`.
- [x] 13. Replace a user name between brackets unless it is a placeholder as written
  - Requirements: `R4.AC9`, `NFR4`
  - Design: Architecture ("Cleaning a text": step 3, user name), Testability Matrix (row `R4.AC9`)
  - Verification:
    - command: ["bash", "tests/telemetry.test.sh", "R4.AC9"]
      expect_output: "ok    a user name between brackets is replaced unless it is a placeholder (otel-core-and-exporter R4.AC9)"
      covers: ["R4.AC9", "NFR4"]
    - command: ["bash", "tests/telemetry.test.sh", "R4.AC3"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R4.AC3)"
      covers: ["R4.AC3"]
    - command: ["bash", "tests/telemetry.test.sh", "R4.AC14"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R4.AC14)"
      covers: ["R4.AC14"]
  - Notes: in `user_word`, the refusal of a match applies only when the matched word with the character before and after it equals `<user>`, `<factory>` or `[REDACTED]`, compared exactly. The added check of `R4.AC9`, in the function of that criterion: `USER` and `LOGNAME` `zqxuser`: `[zqxuser] said` → `[<user>] said`, `<zqxuser>` → `<<user>>`; then `USER` and `LOGNAME` `user`: `a <user> b` unchanged and `<User>` → `<<user>>`; check `a user name between brackets is replaced unless it is a placeholder`. The steps of `R4.AC3` (its `[REDACTED]` guard with a user called `redacted`, review finding 1.2) and of `R4.AC14` (`LOGNAME=factory`, `<factory>` kept) are guards that must still hold.
  - Proofs run when written: the step of `R4.AC9` printed its closing `ok` line and not the quoted check; the steps of `R4.AC3` and `R4.AC14` held.
