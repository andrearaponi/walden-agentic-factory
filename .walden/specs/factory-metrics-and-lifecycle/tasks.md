---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-04T14:18:24Z
last_modified: 2026-12-04T14:53:06Z
approved_fingerprint: sha256:220539b2b1a65f5dac150871cca531ed333014aca0444c10612e0cad72454c13
source_design_approved_at: 2026-12-04T13:10:05Z
source_design_fingerprint: sha256:41bb541bd87a5ab4b9f744c724d5182b90b17c3e59b24ef64e2ca9ca0e6358ba
---

# Implementation Plan

Conventions of every task below:

- **Before task 1.** The tree holds the implementation of `script-event-hooks` (`C1`): the implementer merges that feature's branch, once it reaches its own `DONE` of the implementation, with `git merge --no-ff`, and records the merge on the boards of both items. This plan uses from it the writer of `--emit` (one `os.write` per line, `O_WRONLY | O_APPEND | O_CREAT`, mode `0o644`), `telemetry_enabled` of `scripts/agents.py`, and `tests/hooks.test.sh` (task 9). Its reader of the Items table, `item_of(path)`, names the item of a path, not the items of the table: the sampler has its own reader of `## Items`, by the rule of the design.
- **Files.** One new file, `tests/lifecycle.test.sh`. Changed files: `scripts/telemetry.py`, `scripts/agents.py`, `scripts/status.py`, `tests/telemetry.test.sh` (task 8) and `tests/hooks.test.sh` (task 9). No other file. `tests/lint.sh` runs `bash -n` and `shellcheck` on the shell files and compiles the Python scripts, so they stay clean at every task.
- **Running one criterion.** `bash tests/lifecycle.test.sh` runs every check. `bash tests/lifecycle.test.sh <criterion> ...`, such as `R3.AC5`, runs only the checks of the criteria it names. A name that is not one of the 68 criteria prints a `FAIL` line and makes the file exit 1, so a misspelt selector cannot pass. Each criterion's checks live in one function that makes its own scratch factory (`tests/lib.sh#new_factory`), boards, stand-ins, mock collectors and spool, so it runs alone and in any order. The frame of `tests/telemetry.test.sh` (`begin`, `end_crit`, `start_mock`, `q`, the selector) is the model; the file does not source that test.
- **The line a proof matches.** Every check of a criterion ends its name with the marker `(factory-metrics-and-lifecycle <criterion>)`. The function of a criterion ends with `ok    criterion holds (factory-metrics-and-lifecycle <criterion>)` only when at least one check ran since its start and none failed, and with `FAIL  criterion holds (...)` otherwise. A proof matches that `ok` line, so a missing function, a function without checks, a skipped criterion or a failed check cannot pass. `R3.AC1)` is not a substring of `R3.AC10)`: the closing parenthesis is part of the marker.
- **The whole file.** Run with no argument, the file ends with one more check, `every criterion of factory-metrics-and-lifecycle holds (68)`, which passes only when the closing `ok` line of each of the 68 criteria, listed literally in the test from `requirements.md`, was printed in this run. The end-to-end proof (task 11) matches it.
- **Environment of every check.** The file unsets every `OTEL_*` variable, `FACTORY_OTEL_CAPTURE`, `HERDR_ENV` and the proxy variables, and sets `no_proxy` and `NO_PROXY` to `127.0.0.1` and `PYTHONDONTWRITEBYTECODE=1`, as `tests/telemetry.test.sh` does. A check that needs Herdr sets `HERDR_ENV=1` itself, with the stand-in Herdr first in `PATH`. A check enables telemetry with `OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:<port>`, the port of a mock collector of `tests/mock-collector.py`, on the command line of the script or in the scratch `factory.env`. `FACTORY_OTEL_CAPTURE=full` is set only where a check names it.
- **What is observed.** The lines of `$F/state/telemetry/events.jsonl` (spool record version 1 is a public format), and what a backend receives: `$F/bin/telemetry.py --once` with the endpoint of the mock, then the mock's `requests.jsonl`. Exit status, standard output and standard error of `bin/telemetry.py`, `bin/agents.py` and `bin/status.py`, and the files of `state/telemetry`. Nothing imports a script, and every Python run of the tests uses `-B`.
- **The boards.** Each check writes the files it needs in the formats of the templates of `assets/factory/`: rows of `## Items` of `board/STATUS.md`, question lines under `### Blocking` and `### Non-blocking`, decision lines under `## Decisions`, the table under `### Findings` of `board/<item>-<feature>.md` (with the template's row), and signal lines under `## Signals` of `RETRO.md` (with the template's explanation line).
- **Stand-ins,** made by the check: `bin/status.py` of the scratch factory replaced by a shell script (exits 1; prints `not json`; writes its pid to a file and runs `exec sleep 300`; sleeps 1 second and `exec`s the real one, kept beside it under another name); `bin/telemetry.py` replaced by a shell script that appends its arguments to a file and exits 0, or that exits 1, or removed; the Herdr of `tests/agents.test.sh`, copied, whose state file the check can write (agent statuses, panes), with `state/panes.tsv` written to match; a held lock written in the scratch lock folder (`$LOCKS/<name>.lock/owner`, an owner line `<pid> <UTC time chosen by the check> <path> <command>`); a dirty resource (`$LOCKS/<name>.dirty`). No check reaches a real Herdr, the lock folder of the machine, or any address but `127.0.0.1`.
- **Expected values.** Literals of the requirements and of this plan: names, markers, numbers, exit statuses, counts. Times read by the test's own clock (`python3 -B -c 'import time; print("%.6f" % time.time())'`) just before and just after a call. Board times checked with `TZ=XYZ-2`, a zone two hours east of UTC: the expected `timeUnixNano` is `calendar.timegm` of the written time minus 7200 seconds, computed by the test. The free disk read with `df -Pk "$F"`: its `Available` column times 1024, divided by 10⁹. Trace identifiers computed by the test with `hashlib.sha256` from the formulas of `otel-core-and-exporter` ("Identifiers"): `round_id` is the first 16 hex characters of the hash of `"walden-agentic-factory/round\0" + <real path of the factory> + "\0" + <ROUND>`, and the `trace_id` the first 32 of `"trace\0" + round_id` (the round) or `"trace\0" + round_id + "\0" + <item>` (an item).
- **Attention.** A check that counts Attention lines or `factory.attention` logs keeps out of `## Items` the rows that `bin/status.py` reports on (an item in a phase with worktrees and no worktree), and runs with `HERDR_ENV` unset unless it names the stand-in Herdr, so the lines it counts are the ones it made.
- **Negative checks.** A check that something is not written, not sent or not run has a contrast in the same function: the run that does write, send or run it, so the check cannot pass on a script that never writes.
- **Waiting and background processes.** No fixed sleep but the commands under test and the durations a criterion states. A check polls with a limit (`wait_for` of `tests/lib.sh`, or a loop of `sleep 0.05` up to 10 seconds). Every process a check starts in the background, mock collectors, daemons and stand-ins, goes into `BG_PIDS` as soon as its pid is known, and every daemon a check starts is stopped with `$F/bin/telemetry.py --stop` before its function ends.
- **Read-only.** Every check works in the scratch folder of `tests/lib.sh` under `$TMPDIR` and writes nothing in the repository, so `walden verify` can run every proof again.
- **Timing.** Five criteria state a time bound, each decided by one run. `R3.AC5`, `R3.AC10` and `R4.AC4` compare with readings of the test's own clock taken around the command, so a loaded machine widens both sides and cannot fail a correct run. `R2.AC6` measures the 60-second bound of `NFR7`: `--sample` returns after at least 60 and at most 75 seconds. `R2.AC4` polls until three distinct sample times arrived (limit 10 seconds), then checks that consecutive times are at least 0.9 seconds apart and that there are no more distinct times than whole seconds elapsed since the daemon started, plus one. `R2.AC4`, `R2.AC6`, `R2.AC9` and `R9.AC4` are sensitive to a loaded machine: run them where the full suites are serialised. The proofs carry no lock.
- **The 60-second run.** The three failing answers of `bin/status.py` (`R2.AC6`, `R2.AC8`) are run once per run of the file, in a folder that the file removes when it ends, and read by both criteria. Run alone, each of the two criteria pays them: about 65 seconds. Their steps declare `timeout: 5m`.
- **Test-first.** The implementer writes the checks of a task, sees them fail on the code as it is, then writes the code. When this plan was written, every proof below was run on the code of the worktree; what each printed is under "Proofs run when this plan was written" below.
- **Proofs run when this plan was written.** Every proof was run once on the code of this worktree at its approved design, which holds the code of `otel-core-and-exporter` and the specification of `script-event-hooks`, not yet its code. The 68 steps of `tests/lifecycle.test.sh` and the three of `tests/hooks.test.sh` failed with `No such file or directory` (exit 127). The two runs of `tests/run.sh` of task 11 exited 0 without the line of the 68 criteria (285 seconds under the default `PATH`, 234 under the system's). Five steps held, as guards must: the two of `tests/telemetry.test.sh` (task 8), `tests/run.sh status` (task 10) and the two reads of the tree (task 11); their tasks fail through their other steps. On a copy of the tree of `script-event-hooks` with its implementation up to its task 9, the three steps of `tests/hooks.test.sh` printed `ok    criterion holds (script-event-hooks R8.AC<n>)` and not the new check, so they failed for the reason of task 9, and the two steps of `tests/telemetry.test.sh` held. The form of every proof was checked on that copy, with a frame of `tests/lifecycle.test.sh` whose checks were placeholders (the 68 names, the selector, the closing lines) and the new check of the three functions of `tests/hooks.test.sh` as a placeholder: all 78 steps passed, the two runs of `tests/run.sh` included (466 and 398 seconds). Cost: tasks 1 to 10 about 5 minutes together, of which about 130 seconds are the two runs of the 60-second answer; task 11 about 20 minutes, the two full suites with this feature's file added.

- [x] 1. Take a sample with `bin/telemetry.py --sample`, and write the gauges of the factory from `bin/status.py --json`
  - Requirements: `R1.AC1`, `R1.AC4`, `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC5`, `R3.AC1`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC7`, `R3.AC8`, `R3.AC10`, `NFR2`, `NFR6`
  - Design: Architecture ("The command line", "Taking a sample" steps 1 to 5, 7 to 9, "Running `bin/status.py`" without the failures, "The phase of an item", "The gauges" without `factory.lock.held_seconds` and the zero points, "The records of a sample": gauge, "Tests"), Verification Plan
  - Verification:
    - command: ["bash", "tests/lifecycle.test.sh", "R1.AC1"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R1.AC1)"
      covers: ["R1.AC1", "NFR2"]
    - command: ["bash", "tests/lifecycle.test.sh", "R1.AC4"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R1.AC4)"
      covers: ["R1.AC4", "NFR2"]
    - command: ["bash", "tests/lifecycle.test.sh", "R2.AC1"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R2.AC1)"
      covers: ["R2.AC1", "NFR6"]
    - command: ["bash", "tests/lifecycle.test.sh", "R2.AC2"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R2.AC2)"
      covers: ["R2.AC2"]
    - command: ["bash", "tests/lifecycle.test.sh", "R2.AC3"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R2.AC3)"
      covers: ["R2.AC3"]
    - command: ["bash", "tests/lifecycle.test.sh", "R2.AC5"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R2.AC5)"
      covers: ["R2.AC5"]
    - command: ["bash", "tests/lifecycle.test.sh", "R3.AC1"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R3.AC1)"
      covers: ["R3.AC1"]
    - command: ["bash", "tests/lifecycle.test.sh", "R3.AC2"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R3.AC2)"
      covers: ["R3.AC2"]
    - command: ["bash", "tests/lifecycle.test.sh", "R3.AC3"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R3.AC3)"
      covers: ["R3.AC3"]
    - command: ["bash", "tests/lifecycle.test.sh", "R3.AC4"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R3.AC4)"
      covers: ["R3.AC4"]
    - command: ["bash", "tests/lifecycle.test.sh", "R3.AC7"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R3.AC7)"
      covers: ["R3.AC7"]
    - command: ["bash", "tests/lifecycle.test.sh", "R3.AC8"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R3.AC8)"
      covers: ["R3.AC8"]
    - command: ["bash", "tests/lifecycle.test.sh", "R3.AC10"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R3.AC10)"
      covers: ["R3.AC10"]
  - Notes: the frame of `tests/lifecycle.test.sh` (selector, closing helpers, environment, the 68 names, the helpers that write boards, the stand-in Herdr, `q` over the mock's requests). In `scripts/telemetry.py`: `--sample` in `parse_args`, `run` and `USAGE`; `--sample-interval` read and checked (finite, greater than 0, only with `--daemon` and `--daemon-loop`), its use by the daemon in task 8; `sample(cfg)` with the enabled check first, `sample.lock`, `T`, `lifecycle.json` read and written (its full check of shape in task 7), `bin/status.py --json` run as a program in its own process group with `STATUS_SECONDS = 60` (the failures in task 7), `phase_of`, the gauges, the appending writer, the result lines. Checks:
    - `R1.AC1`: endpoint unset; a board with items, a question of each kind, a decision, a finding and a signal; a mock listening: `--sample` in a factory with no `state/telemetry/` leaves none; in one whose `state/telemetry/` holds a spool, a `cursors.json` and a `lifecycle.json` written by an enabled sample before, the listing (path, size, `cksum` of each file) is the same after; the mock received no request. Again with the endpoint set and `OTEL_SDK_DISABLED=true`. Contrast: the same `--sample` enabled appends lines.
    - `R1.AC4`: those disabled runs exit 0.
    - `R2.AC1`: two items, one question, a dirty resource; enabled `--sample` exits 0 and prints `telemetry: sample taken (<n> records)`; the spool holds metric records of the six metrics of R3 other than `factory.lock.held_seconds` (no lock is held), all with one time; `--once` exports them, and the mock received those six metrics.
    - `R2.AC2`: a mock listening on the endpoint; `--sample` appends lines and the mock's `requests.jsonl` does not exist or is empty.
    - `R2.AC3`: items and questions in the board, no `state/telemetry/`; enabled `--once` exits 0, the mock received no request, and neither `events.jsonl` nor `lifecycle.json` exists. Contrast: `--sample` then writes both.
    - `R2.AC5`: `--once --sample-interval 1`, `--daemon --sample-interval 0` and `--daemon --sample-interval nan` each exit 2 with the usage on standard error, and no `--daemon-loop` process of the scratch factory runs after them (`ps -Aww -o command=`).
    - `R3.AC1`: Phase cells `spec (requirements)`, `Spec`, `round 0 (design)` and `waiting`: the received `factory.items` points are `spec` 2, `round_0` 1 and `other` 1, and no other.
    - `R3.AC2`: `team.tsv` of three agents; the stand-in Herdr reports one `working` and one `idle` in the panes that `state/panes.tsv` records, `HERDR_ENV=1`: the `factory.agents` points are `working` 1, `idle` 1 and `not running` 1.
    - `R3.AC3`: two question lines under Blocking and one under Non-blocking: `factory.questions.blocking` is 2; with none, 0.
    - `R3.AC4`: in those boards `factory.questions.non_blocking` is 1, then 0.
    - `R3.AC7`: `df -Pk "$F"` read before and after `--sample`: `factory.disk.free_gb` is within 1 of both readings, each `Available` × 1024 / 10⁹.
    - `R3.AC8`: no row in `## Items` (an item in a phase with worktrees adds Attention lines of its own), a dirty resource and `FACTORY_LOW_DISK_GB=100000`: `factory.attention.count` is 2; in a factory with neither, 0.
    - `R3.AC10`: the test's clock read just before and just after one `--sample`: all its points have one `timeUnixNano`, within the two readings.

- [ ] 2. Write the held time of each lock, and a zero point for a point that went away
  - Requirements: `R3.AC5`, `R3.AC6`, `R3.AC9`, `R3.AC11`, `NFR5`
  - Design: Architecture ("The gauges": `factory.lock.held_seconds` and the zero points, "The sampler state": points)
  - Verification:
    - command: ["bash", "tests/lifecycle.test.sh", "R3.AC5"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R3.AC5)"
      covers: ["R3.AC5"]
    - command: ["bash", "tests/lifecycle.test.sh", "R3.AC6"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R3.AC6)"
      covers: ["R3.AC6"]
    - command: ["bash", "tests/lifecycle.test.sh", "R3.AC9"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R3.AC9)"
      covers: ["R3.AC9"]
    - command: ["bash", "tests/lifecycle.test.sh", "R3.AC11"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R3.AC11)"
      covers: ["R3.AC11", "NFR5"]
  - Notes: the owner time read as UTC with `%Y-%m-%dT%H:%M:%SZ` or `%Y-%m-%dT%H:%M:%S`, the value `max(0.0, round(T − since, 3))`, `points` in the sampler state, the zero point with its unit, written once. Checks:
    - `R3.AC5`: the test reads its clock t0, writes `$LOCKS/x.lock/owner` as `<pid> <UTC time of t0 − 120 s> $F/wt/r/f cmd`, runs `--sample`, reads t1: one `factory.lock.held_seconds` point with `lock.resource` `x`, `lock.held_by` `this factory`, and a value between t0 − since and t1 − since, since being the written time.
    - `R3.AC6`: an owner file holding `unsigned`: no `factory.lock.held_seconds` point, and the six other metrics are received.
    - `R3.AC9`: a sample with an item, the agents of the scratch `team.tsv`, a question of each kind and a held lock whose owner line has a UTC time: the seven metrics are received, each with the `unit` of the table of R3 (`factory.items` `{item}`, `factory.agents` `{agent}`, both question metrics `{question}`, `factory.lock.held_seconds` `s`, `factory.disk.free_gb` `GBy`, `factory.attention.count` `{line}`).
    - `R3.AC11`: a sample with one item in `spec` and the lock `x` held; the item moved to `review` and the lock removed; a second sample writes `factory.items` `spec` 0 with unit `{item}` and `factory.lock.held_seconds` 0 for `x` with unit `s`; a third writes neither.

- [ ] 3. Write an `item.phase` span for each phase an item leaves
  - Requirements: `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC4`, `R4.AC5`, `R4.AC6`
  - Design: Architecture ("Reading `board/STATUS.md`": items, "The phase of an item", "The records of a sample": phase left, "The sampler state": items)
  - Verification:
    - command: ["bash", "tests/lifecycle.test.sh", "R4.AC1"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R4.AC1)"
      covers: ["R4.AC1"]
    - command: ["bash", "tests/lifecycle.test.sh", "R4.AC2"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R4.AC2)"
      covers: ["R4.AC2"]
    - command: ["bash", "tests/lifecycle.test.sh", "R4.AC3"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R4.AC3)"
      covers: ["R4.AC3"]
    - command: ["bash", "tests/lifecycle.test.sh", "R4.AC4"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R4.AC4)"
      covers: ["R4.AC4"]
    - command: ["bash", "tests/lifecycle.test.sh", "R4.AC5"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R4.AC5)"
      covers: ["R4.AC5"]
    - command: ["bash", "tests/lifecycle.test.sh", "R4.AC6"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R4.AC6)"
      covers: ["R4.AC6"]
  - Notes: the reader of `## Items`, `items` of the sampler state, the span with start `since` and end `max(T, since)`, `entry_seen`. Each sample is a separate run of `--sample`. Checks:
    - `R4.AC1`: item `A` in `spec`, a sample: no `item.phase` line; the Phase cell changed to `round 0 (design)`, a sample: exactly one; nothing changed, a sample: none.
    - `R4.AC2`: that span has `factory.item.phase` = `spec`; the cell changed to `implementation`, the next span has `round_0`.
    - `R4.AC3`: the first span has `factory.item.next_phase` = `round_0`.
    - `R4.AC4`: the test reads its clock around each sample: the exported `startTimeUnixNano` lies between the readings around the first sample, and `endTimeUnixNano` between those around the sample that found the change.
    - `R4.AC5`: the exported span has the `traceId` that the test computes for item `A`.
    - `R4.AC6`: the `spec` span has `factory.item.phase.entry_seen` `false`, the `round_0` span `true`.

- [ ] 4. Write a log for each question to the operator, and for each decision with the time it waited
  - Requirements: `R5.AC1`, `R5.AC2`, `R5.AC3`, `R5.AC4`, `R5.AC5`, `R5.AC6`, `R5.AC7`, `R5.AC8`, `R5.AC9`, `R5.AC10`, `R5.AC11`, `R5.AC12`, `NFR4`
  - Design: Architecture ("Reading `board/STATUS.md`": questions and decisions, "Times of the boards", "The records of a sample": question and decision, "The sampler state": questions and decisions), Testability Matrix (gap line of `R5.AC4`, `R5.AC10`, `R7.AC3`)
  - Verification:
    - command: ["bash", "tests/lifecycle.test.sh", "R5.AC1"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R5.AC1)"
      covers: ["R5.AC1"]
    - command: ["bash", "tests/lifecycle.test.sh", "R5.AC2"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R5.AC2)"
      covers: ["R5.AC2"]
    - command: ["bash", "tests/lifecycle.test.sh", "R5.AC3"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R5.AC3)"
      covers: ["R5.AC3"]
    - command: ["bash", "tests/lifecycle.test.sh", "R5.AC4"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R5.AC4)"
      covers: ["R5.AC4"]
    - command: ["bash", "tests/lifecycle.test.sh", "R5.AC5"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R5.AC5)"
      covers: ["R5.AC5"]
    - command: ["bash", "tests/lifecycle.test.sh", "R5.AC6"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R5.AC6)"
      covers: ["R5.AC6", "NFR4"]
    - command: ["bash", "tests/lifecycle.test.sh", "R5.AC7"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R5.AC7)"
      covers: ["R5.AC7"]
    - command: ["bash", "tests/lifecycle.test.sh", "R5.AC8"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R5.AC8)"
      covers: ["R5.AC8"]
    - command: ["bash", "tests/lifecycle.test.sh", "R5.AC9"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R5.AC9)"
      covers: ["R5.AC9"]
    - command: ["bash", "tests/lifecycle.test.sh", "R5.AC10"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R5.AC10)"
      covers: ["R5.AC10"]
    - command: ["bash", "tests/lifecycle.test.sh", "R5.AC11"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R5.AC11)"
      covers: ["R5.AC11"]
    - command: ["bash", "tests/lifecycle.test.sh", "R5.AC12"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R5.AC12)"
      covers: ["R5.AC12", "NFR4"]
  - Notes: the regular expression `QUESTION` of `scripts/status.py`, the decision line, `^question\s+\**([A-Za-z0-9._-]+)` at the start of its text, `(asked …)`, the mark, local times with `time.mktime`, a time that does not parse counted as absent, `questions` and `decisions` of the sampler state (keys as `sha256` cut to 32 hex characters). Checks:
    - `R5.AC1`: one question under Blocking and one under Non-blocking: two `operator.question` lines after one sample, none after a second.
    - `R5.AC2`: the received logs carry `operator.question.number` with their numbers, and `operator.question.blocking` `true` and `false`.
    - `R5.AC3`: a Non-blocking line with `Decided by default: A` has `operator.question.by_default` `true`; the Blocking one `false`.
    - `R5.AC4`: `TZ=XYZ-2`; a question asked `2026-12-04 09:30` is received with `timeUnixNano` of `calendar.timegm(2026-12-04 09:30) − 7200`; a line `- **7** — text` with a time between the test's readings around its sample.
    - `R5.AC5`: item `A` in `## Items`; a question of `A` is received with the `traceId` of item `A`; a question of `all` with the round's.
    - `R5.AC6`: a question whose text holds a marker made at run time: with `FACTORY_OTEL_CAPTURE=full` the log has `operator.question.text` holding it; with capture unset the log is received and no received request text holds it.
    - `R5.AC7`: the lines `- 2026-12-04 10:15 — question 3 (asked 2026-12-04 09:30): A (as recommended)` and `- 2026-12-04 10:20 — decided without question number`: two `operator.decision` lines after one sample, none after a second; the first has `operator.question.number` `3`, the second none.
    - `R5.AC8`: the first line has `wait_seconds` `{"intValue": "2700"}`; a decision without `(asked …)`, and the line `- 2026-13-40 10:00 — question 4 (asked 2026-12-04 09:30): B`, have no `wait_seconds`.
    - `R5.AC9`: `operator.decision.outcome` is `as recommended` for the first line, `changed` for a line that ends `(changed)`, and absent for a line without a mark.
    - `R5.AC10`: `TZ=XYZ-2`; the first line is received with `timeUnixNano` of `calendar.timegm(2026-12-04 10:15) − 7200`.
    - `R5.AC11`: a sample that records question 3 of item `A`; the question removed and its decision added; a sample: the decision has the `traceId` of item `A`; a decision of question 9, never asked, has the round's.
    - `R5.AC12`: a decision whose text holds a marker: `operator.decision.text` holds it in `full`; in `metadata` no received request text holds it.

- [ ] 5. Write a log for each finding of a review and each change of its state, and for each signal of the retrospective
  - Requirements: `R6.AC1`, `R6.AC2`, `R6.AC3`, `R6.AC4`, `R6.AC5`, `R7.AC1`, `R7.AC2`, `R7.AC3`, `R7.AC4`, `NFR4`
  - Design: Architecture ("Reading the board of an item", "Reading `RETRO.md`", "Times of the boards", "The records of a sample": finding and signal, "The sampler state": findings and signals)
  - Verification:
    - command: ["bash", "tests/lifecycle.test.sh", "R6.AC1"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R6.AC1)"
      covers: ["R6.AC1"]
    - command: ["bash", "tests/lifecycle.test.sh", "R6.AC2"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R6.AC2)"
      covers: ["R6.AC2"]
    - command: ["bash", "tests/lifecycle.test.sh", "R6.AC3"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R6.AC3)"
      covers: ["R6.AC3"]
    - command: ["bash", "tests/lifecycle.test.sh", "R6.AC4"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R6.AC4)"
      covers: ["R6.AC4"]
    - command: ["bash", "tests/lifecycle.test.sh", "R6.AC5"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R6.AC5)"
      covers: ["R6.AC5", "NFR4"]
    - command: ["bash", "tests/lifecycle.test.sh", "R7.AC1"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R7.AC1)"
      covers: ["R7.AC1"]
    - command: ["bash", "tests/lifecycle.test.sh", "R7.AC2"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R7.AC2)"
      covers: ["R7.AC2"]
    - command: ["bash", "tests/lifecycle.test.sh", "R7.AC3"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R7.AC3)"
      covers: ["R7.AC3"]
    - command: ["bash", "tests/lifecycle.test.sh", "R7.AC4"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R7.AC4)"
      covers: ["R7.AC4", "NFR4"]
  - Notes: the board of an item as `scripts/status.py#board_of` finds it, the Findings table by the names of its columns, the state as the leading run of letters, the severity of the log, the signal split on ` · `. Checks:
    - `R6.AC1`: the board of item `A` with the template's row and the findings `0.1` and `0.2`: two `review.finding` lines after one sample, with the `traceId` of item `A`, and none after a second.
    - `R6.AC2`: a row `| 1.2 | major | … | wf-impl | open |` is received with `review.finding.id` `1.2`, `.severity` `major`, `.owner` `wf-impl` and `.state` `open`.
    - `R6.AC3`: the State cell of `0.1` changed from `open` to `closed @ abc1234`: the next sample writes one log, for `0.1`, with `review.finding.state` `closed`, and none for `0.2`.
    - `R6.AC4`: the logs of an open major, of the same major once closed, and of an open minor are received with `severityText` `WARN`, `INFO` and `INFO`.
    - `R6.AC5`: a finding whose What holds a marker: `review.finding.text` holds it in `full`; in `metadata` no received request text holds it.
    - `R7.AC1`: `RETRO.md` with the template's explanation line and two signal lines: two `retro.signal` lines after one sample, with the `traceId` of the round, and none after a second.
    - `R7.AC2`: `- 2026-12-04 11:00 · wf-spec · proof ran twice · board/D` is received with `retro.who` `wf-spec` and `retro.source` `board/D`.
    - `R7.AC3`: `TZ=XYZ-2`; that log has `timeUnixNano` of `calendar.timegm(2026-12-04 11:00) − 7200`.
    - `R7.AC4`: a fact that holds a marker: `retro.fact` holds it in `full`; in `metadata` no received request text holds it.

- [ ] 6. Write a log for each new line under Attention
  - Requirements: `R8.AC1`, `R8.AC2`, `R8.AC3`, `NFR4`
  - Design: Architecture ("The records of a sample": Attention, "The sampler state": attention)
  - Verification:
    - command: ["bash", "tests/lifecycle.test.sh", "R8.AC1"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R8.AC1)"
      covers: ["R8.AC1"]
    - command: ["bash", "tests/lifecycle.test.sh", "R8.AC2"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R8.AC2)"
      covers: ["R8.AC2"]
    - command: ["bash", "tests/lifecycle.test.sh", "R8.AC3"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R8.AC3)"
      covers: ["R8.AC3", "NFR4"]
  - Notes: the keys of the Attention lines of the last successful answer. Checks:
    - `R8.AC1`: a dirty resource: one `factory.attention` log, `severityText` `WARN`, with the `traceId` of the round.
    - `R8.AC2`: a second sample with the resource still dirty appends no `factory.attention` line; a third after the `.dirty` file was removed and a fourth after it was written again append none and one.
    - `R8.AC3`: the dirty resource named with a marker: in `full` the log has `factory.attention.text` naming it; in `metadata` no received request text holds the marker.

- [ ] 7. Keep the samples right when `bin/status.py` fails, when the state is broken, when two samples meet, and when a board cannot be read
  - Requirements: `R2.AC6`, `R2.AC7`, `R2.AC8`, `R9.AC1`, `R9.AC2`, `R9.AC3`, `R9.AC4`, `R9.AC5`, `NFR7`
  - Design: Architecture ("Taking a sample" steps 2, 4, 5, 6 and 9, "Running `bin/status.py`": the failures, "The sampler state"), Failure Modes And Tradeoffs (the 60-second bound), Testability Matrix (gap lines of `R2.AC6`, `R2.AC8`, `R9.AC4`, `R9.AC5`)
  - Verification:
    - command: ["bash", "tests/lifecycle.test.sh", "R2.AC6"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R2.AC6)"
      covers: ["R2.AC6", "NFR7"]
      timeout: 5m
    - command: ["bash", "tests/lifecycle.test.sh", "R2.AC7"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R2.AC7)"
      covers: ["R2.AC7"]
    - command: ["bash", "tests/lifecycle.test.sh", "R2.AC8"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R2.AC8)"
      covers: ["R2.AC8"]
      timeout: 5m
    - command: ["bash", "tests/lifecycle.test.sh", "R9.AC1"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R9.AC1)"
      covers: ["R9.AC1"]
    - command: ["bash", "tests/lifecycle.test.sh", "R9.AC2"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R9.AC2)"
      covers: ["R9.AC2"]
    - command: ["bash", "tests/lifecycle.test.sh", "R9.AC3"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R9.AC3)"
      covers: ["R9.AC3"]
    - command: ["bash", "tests/lifecycle.test.sh", "R9.AC4"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R9.AC4)"
      covers: ["R9.AC4"]
    - command: ["bash", "tests/lifecycle.test.sh", "R9.AC5"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R9.AC5)"
      covers: ["R9.AC5"]
  - Notes: the failures of the answer (`exit <n>`, `no JSON object`, `no answer in 60 s` with the process group killed, `cannot be run: <strerror>`), the `finally` that kills the group, the check of `lifecycle.json` field by field and its rename to `.bad`, the boards read whatever the answer, a file that cannot be read giving no records and keeping its part of the state. The three runs of `R2.AC6` and `R2.AC8` are shared (Conventions, "The 60-second run"). Checks:
    - `R2.AC6`: `bin/status.py` replaced by a stand-in that exits 1, then by one that prints `not json`, then by one that writes its pid and runs `exec sleep 300`: after each `--sample` the spool has no metric line and no `factory.attention` line; the third `--sample` returns after at least 60 and at most 75 seconds by the test's clock, and `kill -0` of the stand-in's pid fails when it returns. Contrast: with the real `bin/status.py`, `--sample` writes metric lines.
    - `R2.AC7`: the stand-in that exits 1, and a board with a new question, decision, finding and signal: `--sample` appends one `operator.question`, one `operator.decision`, one `review.finding` and one `retro.signal` line.
    - `R2.AC8`: the three runs exit 1; the standard error of each has exactly one line, which names `bin/status.py`, and no line `Traceback`.
    - `R9.AC1`: a board with questions, decisions, findings and signals; two `--sample` runs, each a separate process, with nothing changed between them: the lines that the second appends are all of `kind` `metric`.
    - `R9.AC2`: a board made before the first sample, with two questions, two decisions, three findings and two signals: the first sample writes two, two, three and two records of the four kinds.
    - `R9.AC3`: `lifecycle.json` holding `not json`: `--sample` exits 0, `lifecycle.json.bad` holds `not json`, the records of `R9.AC2` are written, and `lifecycle.json` parses as a JSON object with `version` 1. Again with `lifecycle.json` holding `{"version": 1, "items": []}`: renamed to `.bad`, the same records written again.
    - `R9.AC4`: a stand-in `bin/status.py` that sleeps 1 second and then `exec`s the real one; the board of `R9.AC2`; two `--sample` started together in the background, both waited for: each question, decision, finding and signal is recorded exactly once in the spool.
    - `R9.AC5`: a factory with no `RETRO.md`: `--sample` exits 0 and writes the records of `board/STATUS.md` and of the board of `A`; a factory where `board/A-feat.md` is a folder: `--sample` exits 0 and writes the records of `board/STATUS.md` and of `RETRO.md`, and no `review.finding`.

- [ ] 8. Sample from the daemon, at its start and at each sample interval, and keep the tests of `otel-core-and-exporter` exact
  - Requirements: `R2.AC4`, `R2.AC9`, `NFR5`, `C1`
  - Design: Architecture ("The daemon", "The command line": `--sample-interval` given to `--daemon-loop`, "What the sampling changes for the tests of `otel-core-and-exporter`"), Testability Matrix (gap line of `tests/telemetry.test.sh#c_R7_AC4`)
  - Verification:
    - command: ["bash", "tests/lifecycle.test.sh", "R2.AC4"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R2.AC4)"
      covers: ["R2.AC4", "NFR5"]
    - command: ["bash", "tests/lifecycle.test.sh", "R2.AC9"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R2.AC9)"
      covers: ["R2.AC9"]
    - command: ["bash", "tests/telemetry.test.sh", "R7.AC4"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R7.AC4)"
      covers: ["C1"]
    - command: ["bash", "tests/telemetry.test.sh", "R4.AC7"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R4.AC7)"
      covers: ["C1"]
  - Notes: `daemon_loop(cfg, interval, sample_interval)` on `time.monotonic()`, the export right after each sample, `except Exception` and never `BaseException`, `sample failed: <detail>` once in `daemon.log`, `start_daemon` passing `--sample-interval` with `repr()`. In `tests/telemetry.test.sh`: `HERDR_ENV` added to the variables the file unsets; `c_R7_AC4` polls, with the limit of `wait_reqs`, until the spans received are `late`; `c_R4_AC7` polls, with the same limit, until a span named `k3` was received. The last two steps run those two checks of `otel-core-and-exporter` with a daemon that now samples at its start: they held before this feature and must hold after it. Checks:
    - `R2.AC4`: an item in `## Items`; `--daemon --interval 0.2 --sample-interval 1`, the test's clock read when it returns: the mock receives `factory.items` points with three distinct times within 10 seconds; consecutive times are at least 0.9 seconds apart; the distinct times are no more than the whole seconds elapsed since the start, plus one; `--stop`. Then `--daemon --interval 0.2` alone: once the first `factory.items` point arrived, 3 seconds later the points have exactly one distinct time; `--stop`.
    - `R2.AC9`: the stand-in `bin/status.py` that exits 1; `--daemon --interval 0.2 --sample-interval 1`; after 2.5 seconds `kill -0` of its pid succeeds and `daemon.log` has a line `sample failed`; the real `bin/status.py` put back: `factory.items` points reach the mock within 10 seconds with no other command; `--stop`.

- [ ] 9. Start the daemon from `bin/agents.py up` when telemetry is enabled, and stop it in the tests of `script-event-hooks`
  - Requirements: `R1.AC2`, `R10.AC1`, `R10.AC2`, `R10.AC3`, `R10.AC4`, `R10.AC5`, `NFR2`, `NFR3`
  - Design: Architecture ("`bin/agents.py up`", "What the sampling changes for the tests of `otel-core-and-exporter`": `tests/hooks.test.sh`)
  - Verification:
    - command: ["bash", "tests/lifecycle.test.sh", "R1.AC2"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R1.AC2)"
      covers: ["R1.AC2", "NFR2"]
    - command: ["bash", "tests/lifecycle.test.sh", "R10.AC1"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R10.AC1)"
      covers: ["R10.AC1"]
    - command: ["bash", "tests/lifecycle.test.sh", "R10.AC2"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R10.AC2)"
      covers: ["R10.AC2"]
    - command: ["bash", "tests/lifecycle.test.sh", "R10.AC3"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R10.AC3)"
      covers: ["R10.AC3", "NFR3"]
    - command: ["bash", "tests/lifecycle.test.sh", "R10.AC4"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R10.AC4)"
      covers: ["R10.AC4", "NFR3"]
    - command: ["bash", "tests/lifecycle.test.sh", "R10.AC5"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R10.AC5)"
      covers: ["R10.AC5"]
    - command: ["bash", "tests/hooks.test.sh", "R8.AC1"]
      expect_output: "ok    the telemetry daemon that up started was stopped (script-event-hooks R8.AC1)"
      covers: ["R10.AC1"]
    - command: ["bash", "tests/hooks.test.sh", "R8.AC2"]
      expect_output: "ok    the telemetry daemon that up started was stopped (script-event-hooks R8.AC2)"
      covers: ["R10.AC1"]
    - command: ["bash", "tests/hooks.test.sh", "R8.AC3"]
      expect_output: "ok    the telemetry daemon that up started was stopped (script-event-hooks R8.AC3)"
      covers: ["R10.AC1"]
  - Notes: `start_telemetry_daemon()` at the end of `cmd_up`, after the loop that starts the agents and `cmd_list()`, with `telemetry_enabled` of `script-event-hooks`, a timeout of 30 seconds, its standard output printed, and one line on standard error for any failure. In `tests/hooks.test.sh` of `script-event-hooks`, the functions whose checks run `bin/agents.py up` while telemetry is enabled (`c_R8_AC1` and `c_R8_AC2` through `up_and_add`, and `c_R8_AC3`): the pid of `state/telemetry/daemon.pid` goes into `BG_PIDS` as soon as `up` returns (`track_daemon` of that file), and before `end_crit` the function runs `$F/bin/telemetry.py --stop` and checks `the telemetry daemon that up started was stopped`: the pid was read and running after `up`, and `kill -0` of it fails after `--stop`. Those functions already count only the logs whose `event.name` is `agent.lifecycle` (`agent_logs`); `c_R8_AC4`, `c_R8_AC5` and `c_R9_AC4` start no daemon through `up`: unchanged. The proof of each of the three functions matches its new check, which cannot print before this task. Checks of `tests/lifecycle.test.sh`, each with the stand-in Herdr, `HERDR_ENV=1` and `HOME` in the scratch folder:
    - `R1.AC2`: `bin/telemetry.py` replaced by a stand-in that appends its arguments to a file; `up` with the endpoint unset; the stand-in's `test restart` (Herdr restarted, agents gone); `up` with an endpoint and `OTEL_SDK_DISABLED=true`: each `up` exits 0 with the agents of the team started (a refused `up` would prove nothing), and the stand-in's file does not exist. Contrast: after another `test restart`, `up` enabled makes the file hold `--daemon`.
    - `R10.AC1`: the endpoint of a mock, the real `bin/telemetry.py`: after `up` returns, `$F/bin/telemetry.py --status` prints `daemon: running`, and a span appended to the spool later reaches the mock within 10 seconds with no other command; `--stop`.
    - `R10.AC2`: the output of that `up` has the line `telemetry: daemon started (pid N)` with the pid that `--status` shows; after the stand-in's `test restart` (Herdr restarted, agents gone), `up` again prints `telemetry: a daemon runs (pid N)` with the same pid; `--stop`.
    - `R10.AC3`: a stand-in `bin/telemetry.py` that exits 1; the stand-in's `test restart`; `bin/telemetry.py` removed: `up` exits 0 each time, and after each the stand-in Herdr's state has the agents of the team started.
    - `R10.AC4`: in those two runs the standard error of `up` has exactly one line holding `the telemetry daemon did not start`, and no line `Traceback`.
    - `R10.AC5`: enabled, the recording stand-in: `up --dry-run`, `list`, `add <name>`, an `up` refused because that agent already runs (it exits other than 0 and starts nobody), and `remove <name>`: the stand-in's file has no line with `--daemon`. Contrast: after the stand-in's `test restart`, an `up` that starts the team adds one.

- [ ] 10. Say the lag of the export in `bin/status.py`
  - Requirements: `R1.AC3`, `R11.AC1`, `R11.AC2`, `R11.AC3`, `R11.AC4`, `NFR3`
  - Design: Architecture ("`bin/status.py`"), Testability Matrix (gap line of `R11.AC1`, `R11.AC3`)
  - Verification:
    - command: ["bash", "tests/lifecycle.test.sh", "R1.AC3"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R1.AC3)"
      covers: ["R1.AC3"]
    - command: ["bash", "tests/run.sh", "status"]
      expect_output: "tests: all green"
      covers: ["R1.AC3"]
    - command: ["bash", "tests/lifecycle.test.sh", "R11.AC1"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R11.AC1)"
      covers: ["R11.AC1"]
    - command: ["bash", "tests/lifecycle.test.sh", "R11.AC2"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R11.AC2)"
      covers: ["R11.AC2", "NFR3"]
    - command: ["bash", "tests/lifecycle.test.sh", "R11.AC3"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R11.AC3)"
      covers: ["R11.AC3"]
    - command: ["bash", "tests/lifecycle.test.sh", "R11.AC4"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R11.AC4)"
      covers: ["R11.AC4", "NFR3"]
  - Notes: `telemetry_line()` in `scripts/status.py`, said with `say` after the last events and before the Attention block, never in `--json`; every read guarded; `daemon.lock` opened `O_RDONLY` without creating it. The second step runs `tests/status.test.sh`, the test file of `bin/status.py` that exists before this feature, unchanged (`R1.AC3`). Checks:
    - `R1.AC3`: the output of `bin/status.py` has no line that starts with `telemetry`, with the endpoint unset and with an endpoint and `OTEL_SDK_DISABLED=true`. Contrast: with an endpoint it has one.
    - `R11.AC1`: a spool of 300 bytes and a mock answering 503: `--once` exits 1, and the line names `300 bytes`, `daemon not running` and `failed`, with a time between the test's readings around `--once`; the mock answering 200, `--once`, then `--daemon --interval 3600 --sample-interval 3600` and a wait for the `last.json` of its first cycle: the line names `0 bytes`, `daemon running (pid N)` with the pid of `daemon.pid`, and `ok`; `--stop`. A factory where no export ran: the line says `no export has run yet`.
    - `R11.AC2`: `bin/status.py --json` with the endpoint set and unset: the set of keys of the object, and of each entry of its lists and objects, is the same both ways, and `format` is 1.
    - `R11.AC3`: a listing of `state/telemetry/` (path, size, `cksum` of each file) taken before and after `bin/status.py` and `bin/status.py --json`, enabled: with no `state/telemetry/` it stays missing; with a daemon at rest (`--interval 3600 --sample-interval 3600`, after its first cycle) the listing is the same; `--stop`.
    - `R11.AC4`: enabled, with no `state/telemetry/`, and with `cursors.json` and `last.json` holding `not json`: `bin/status.py` exits 0, prints a line that starts with `telemetry:`, and has no line `Traceback`.

- [ ] 11. The whole suite passes under both `PATH`s
  - Requirements: `NFR1`, `C6`, `C7`
  - Design: Verification Plan
  - Verification:
    - command: ["bash", "tests/run.sh"]
      expect_output: "ok    every criterion of factory-metrics-and-lifecycle holds (68)"
      covers: ["NFR1", "C6"]
      timeout: 30m
    - command: ["env", "PATH=/usr/bin:/bin:/usr/sbin:/sbin", "bash", "tests/run.sh"]
      expect_output: "ok    every criterion of factory-metrics-and-lifecycle holds (68)"
      covers: ["NFR1", "C6"]
      timeout: 30m
    - command: ["sh", "-c", "found=$(find scripts tests -name __pycache__ -o -name '*.pyc'); test -z \"$found\" && echo no-bytecode-in-scripts-or-tests"]
      expect_output: "no-bytecode-in-scripts-or-tests"
      covers: ["NFR1"]
    - command: ["sh", "-c", "case \"${HOME:-}\" in ''|/) echo 'HOME is empty or /: nothing to search'; exit 1;; esac; if git grep -n -I -F -e \"$HOME/\" -- scripts tests; then exit 1; fi; echo no-home-path-in-scripts-or-tests"]
      expect_output: "no-home-path-in-scripts-or-tests"
      covers: ["C7"]
  - Notes: no new code is expected. `tests/run.sh` is the repository's own command: `tests/lint.sh` and every test file, `tests/lifecycle.test.sh` with no argument, and `tests/telemetry.test.sh` and `tests/hooks.test.sh` with the changes of tasks 8 and 9. The expected line is printed only by a run of the whole lifecycle test in which all 68 criteria held, and `tests/run.sh` exits 0 only when every other file passed too. Under `PATH=/usr/bin:/bin:/usr/sbin:/sbin` the run uses the system's `bash` 3.2 and `python3` (3.9 on macOS). The last two steps read the tree after the runs: no Python run left bytecode, and no file of `scripts/` or `tests/` names the home folder of the person who runs it (the search fails when `HOME` is empty or `/`, where it would match every line). Costs are under "Proofs run when this plan was written".
