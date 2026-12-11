---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-11T01:47:03Z
last_modified: 2026-12-11T02:01:15Z
approved_fingerprint: sha256:aa9dbd9e0beb5a1699d4f3e4000091473c02552062d9c62bc980bbcf401b261d
source_design_approved_at: 2026-12-11T01:00:12Z
source_design_fingerprint: sha256:12f3f52249fba1d73bd715be1eb837a4c4c2456bebd3ae54f0bee137fbf22e87
---

# Implementation Plan

Conventions of every task below:

- **Before task 1.** The tree holds the implementation of `script-event-hooks` (`C1`): the implementer merges that feature's branch, once it reaches its own `DONE` of the implementation, with `git merge --no-ff`, and records the merge on the boards of both items. This plan uses from it the writer of `--emit` (one `os.write` per line, `O_WRONLY | O_APPEND | O_CREAT`, mode `0o644`), `telemetry_enabled` of `scripts/agents.py`, and `tests/hooks.test.sh` (task 9). Its reader of the Items table, `item_of(path)`, names the item of a path, not the items of the table: the sampler has its own reader of `## Items`, by the rule of the design.
- **Files.** One new file, `tests/lifecycle.test.sh`. Changed files: `scripts/telemetry.py`, `scripts/agents.py`, `scripts/status.py`, `tests/telemetry.test.sh` (task 8) and `tests/hooks.test.sh` (task 9). No other file. `tests/lint.sh` runs `bash -n` and `shellcheck` on the shell files and compiles the Python scripts, so they stay clean at every task.
- **Running one criterion.** `bash tests/lifecycle.test.sh` runs every check. `bash tests/lifecycle.test.sh <criterion> ...`, such as `R3.AC5`, runs only the checks of the criteria it names. A name that is not one of the criteria that the test lists prints a `FAIL` line and makes the file exit 1, so a misspelt selector cannot pass. Each criterion's checks live in one function that makes its own scratch factory (`tests/lib.sh#new_factory`), boards, stand-ins, mock collectors and spool, so it runs alone and in any order. The frame of `tests/telemetry.test.sh` (`begin`, `end_crit`, `start_mock`, `q`, the selector) is the model; the file does not source that test.
- **The line a proof matches.** Every check of a criterion ends its name with the marker `(factory-metrics-and-lifecycle <criterion>)`. The function of a criterion ends with `ok    criterion holds (factory-metrics-and-lifecycle <criterion>)` only when at least one check ran since its start and none failed, and with `FAIL  criterion holds (...)` otherwise. A proof matches that `ok` line, so a missing function, a function without checks, a skipped criterion or a failed check cannot pass. `R3.AC1)` is not a substring of `R3.AC10)`: the closing parenthesis is part of the marker.
- **The whole file.** Run with no argument, the file ends with one more check, `every criterion of factory-metrics-and-lifecycle holds (<n>)`, which passes only when the closing `ok` line of each of the `<n>` criteria, listed literally in the test from `requirements.md`, was printed in this run (107 in round `wf-otel-r2`; each revision that adds criteria raises the number in the test). The end-to-end proof (task 11) matches `ok    every criterion of factory-metrics-and-lifecycle holds (`, without the number: the `ok` line is printed only when every listed criterion held, so a revision that adds a criterion changes the test and not that proof (revision `item-id-records`, round `wf-r3`: the proof pinned 107 and failed once the test listed 108).
- **Environment of every check.** The file unsets every `OTEL_*` variable, `FACTORY_OTEL_CAPTURE`, `HERDR_ENV` and the proxy variables, and sets `no_proxy` and `NO_PROXY` to `127.0.0.1` and `PYTHONDONTWRITEBYTECODE=1`, as `tests/telemetry.test.sh` does. A check that needs Herdr sets `HERDR_ENV=1` itself, with the stand-in Herdr first in `PATH`. A check enables telemetry with `OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:<port>`, the port of a mock collector of `tests/mock-collector.py`, on the command line of the script or in the scratch `factory.env`. `FACTORY_OTEL_CAPTURE=full` is set only where a check names it.
- **What is observed.** The lines of `$F/state/telemetry/events.jsonl` (spool record version 1 is a public format), and what a backend receives: `$F/bin/telemetry.py --once` with the endpoint of the mock, then the mock's `requests.jsonl`. Exit status, standard output and standard error of `bin/telemetry.py`, `bin/agents.py` and `bin/factory status`, and the files of `state/telemetry`. Nothing imports a script, and every Python run of the tests uses `-B`.
- **The boards.** Each check writes the files it needs in the formats of the templates of `assets/factory/`: rows of `## Items` of `board/STATUS.md`, question lines under `### Blocking` and `### Non-blocking`, decision lines under `## Decisions`, the table under `### Findings` of `board/<item>-<feature>.md` (with the template's row), and signal lines under `## Signals` of `RETRO.md` (with the template's explanation line).
- **Stand-ins,** made by the check: `bin/factory` of the scratch factory replaced by a shell script (exits 1; prints `not json`; writes its pid to a file and runs `exec sleep 300`; sleeps 1 second and `exec`s the real one, kept beside it under another name; or returns format 1 JSON with an unrecognized phase `waiting` for `R3.AC1`); `bin/telemetry.py` replaced by a shell script that appends its arguments to a file and exits 0, or that exits 1, or removed; the Herdr of `tests/agents.test.sh`, copied, whose state file the check can write (agent statuses, panes), with `state/panes.tsv` written to match; a held lock written in the scratch lock folder (`$LOCKS/<name>.lock/owner`, an owner line `<pid> <UTC time chosen by the check> <path> <command>`); a dirty resource (`$LOCKS/<name>.dirty`). No check reaches a real Herdr, the lock folder of the machine, or any address but `127.0.0.1`.
- **Expected values.** Literals of the requirements and of this plan: names, markers, numbers, exit statuses, counts. Times read by the test's own clock (`python3 -B -c 'import time; print("%.6f" % time.time())'`) just before and just after a call. Board times checked with `TZ=XYZ-2`, a zone two hours east of UTC: the expected `timeUnixNano` is `calendar.timegm` of the written time minus 7200 seconds, computed by the test. The free disk read with `df -Pk "$F"`: its `Available` column times 1024, divided by 10⁹. Trace identifiers computed by the test with `hashlib.sha256` from the formulas of `otel-core-and-exporter` ("Identifiers"): `round_id` is the first 16 hex characters of the hash of `"walden-agentic-factory/round\0" + <real path of the factory> + "\0" + <ROUND>`, and the `trace_id` the first 32 of `"trace\0" + round_id` (the round) or `"trace\0" + round_id + "\0" + <item>` (an item).
- **Attention.** A check that counts Attention lines or `factory.attention` logs keeps out of `## Items` the rows that `bin/factory status` reports on (an item in a phase with worktrees and no worktree), and runs with `HERDR_ENV` unset unless it names the stand-in Herdr, so the lines it counts are the ones it made.
- **Negative checks.** A check that something is not written, not sent or not run has a contrast in the same function: the run that does write, send or run it, so the check cannot pass on a script that never writes.
- **Waiting and background processes.** No fixed sleep but the commands under test and the durations a criterion states. A check polls with a limit (`wait_for` of `tests/lib.sh`, or a loop of `sleep 0.05` up to 10 seconds). Every process a check starts in the background, mock collectors, daemons and stand-ins, goes into `BG_PIDS` as soon as its pid is known, and every daemon a check starts is stopped with `$F/bin/telemetry.py --stop` before its function ends.
- **Read-only.** Every check works in the scratch folder of `tests/lib.sh` under `$TMPDIR` and writes nothing in the repository, so `walden verify` can run every proof again.
- **Timing.** Five criteria state a time bound, each decided by one run. `R3.AC5`, `R3.AC10` and `R4.AC4` compare with readings of the test's own clock taken around the command, so a loaded machine widens both sides and cannot fail a correct run. `R2.AC6` measures the 60-second bound of `NFR7`: `--sample` returns after at least 60 and at most 75 seconds. `R2.AC4` polls until three distinct sample times arrived (limit 10 seconds), then checks that consecutive times are at least 0.9 seconds apart and that there are no more distinct times than whole seconds elapsed since the daemon started, plus one. `R2.AC4`, `R2.AC6`, `R2.AC9` and `R9.AC4` are sensitive to a loaded machine: run them where the full suites are serialised. The proofs carry no lock.
- **The 60-second run.** The three failing answers of `bin/factory status` (`R2.AC6`, `R2.AC8`) are run once per run of the file, in a folder that the file removes when it ends, and read by both criteria. Run alone, each of the two criteria pays them: about 65 seconds. Their steps declare `timeout: 5m`.
- **Test-first.** The implementer writes the checks of a task, sees them fail on the code as it is, then writes the code. When this plan was written, every proof below was run on the code of the worktree; what each printed is under "Proofs run when this plan was written" below.
- **Proofs run when this plan was written (round `wf-otel-r1`, tasks 1 to 11).** Every proof was run once on the code of this worktree at its approved design, which holds the code of `otel-core-and-exporter` and the specification of `script-event-hooks`, not yet its code. The 68 steps of `tests/lifecycle.test.sh` and the three of `tests/hooks.test.sh` failed with `No such file or directory` (exit 127). The two runs of `tests/run.sh` of task 11 exited 0 without the line of the 68 criteria (285 seconds under the default `PATH`, 234 under the system's). Five steps held, as guards must: the two of `tests/telemetry.test.sh` (task 8), `tests/run.sh status` (task 10) and the two reads of the tree (task 11); their tasks fail through their other steps. On a copy of the tree of `script-event-hooks` with its implementation up to its task 9, the three steps of `tests/hooks.test.sh` printed `ok    criterion holds (script-event-hooks R8.AC<n>)` and not the new check, so they failed for the reason of task 9, and the two steps of `tests/telemetry.test.sh` held. The form of every proof was checked on that copy, with a frame of `tests/lifecycle.test.sh` whose checks were placeholders (the 68 names, the selector, the closing lines) and the new check of the three functions of `tests/hooks.test.sh` as a placeholder: all 78 steps passed, the two runs of `tests/run.sh` included (466 and 398 seconds). Cost: tasks 1 to 10 about 5 minutes together, of which about 130 seconds are the two runs of the 60-second answer; task 11 about 20 minutes, the two full suites with this feature's file added.
- **Revision `wf-otel-r2` (tasks 12 to 16, and the changed proofs of task 11).** Tasks 1 to 11 were completed in round `wf-otel-r1`; the revision adds tasks 12 to 16 and changes the steps of task 11: the whole `tests/run.sh` runs once per round, at integration, so task 11 runs the test files that this feature touches, each once, and its count of criteria becomes 89.
  - **Files of the revision.** `scripts/telemetry.py` (the design's revision: `sample`, `_board_records`, `load_lifecycle`, `valid_lifecycle`, `read_items`, `Context`, the attributes of a span of a session; new `read_transitions`, `ns_of`, `phase_line_at`, `phase_span_id`), `tests/lifecycle.test.sh` (the 21 new criteria in `CRITERIA`, the rewritten checks named below, the closing count `89`), two rows of the catalog table of `references/running.md` (task 15), one name in `tests/formats.test.sh` and one in `tests/telemetry-round.test.sh` (task 15), and, only if `agent-session-tracing`'s own tasks did not do it, the assertions of the board phase in `c_R4_AC7` of `tests/sessions.test.sh` (task 16). No other file; `scripts/agents.py` and `scripts/status.py` are not changed (`C9`).
  - **New criteria.** The 21 criteria `R4.AC7`, `R4.AC8`, `R5.AC13` to `R5.AC15`, `R6.AC6` to `R6.AC9`, `R12.AC1` to `R12.AC5`, `R13.AC1` to `R13.AC3` and `R14.AC1` to `R14.AC4` are added to `CRITERIA` in the order of `requirements.md`; until a criterion is in the list, its selector prints `FAIL  unknown criterion: <id>` and the file exits 1. Their proofs match the closing `ok    criterion holds (...)` line.
  - **Changed criteria.** A criterion whose checks the revision rewrites (`R2.AC3`, `R2.AC7`, `R4.AC1`, `R4.AC4`, `R5.AC8`, `R6.AC1` to `R6.AC5`) already prints its closing `ok` line on today's code, so its proof in tasks 12 to 15 matches the line of one new check, quoted in full in the task, which cannot be printed before that check exists and holds. The closing line of the criterion is still matched by the proofs of tasks 1 to 7, which `walden verify` runs again. The rename and the questions found in decisions also change the boards and the expected counts of `R9.AC2` to `R9.AC5` and of `R2.AC7` (task 15); the checks keep their names, and task 15 runs them again as guards.
  - **The transition log in a check.** A check reads `$F/state/telemetry/phases.jsonl` with `cat` and Python's `json`, and may write it itself, in the format of the design ("The transition log"), with times it chose: `R4.AC4` (a last line in the future, standing for a clock set back), `R12.AC4`, `R13` and `R14.AC4`. The expected span identifier of `R14.AC3` is computed by the test with `hashlib.sha256` from the formula of the design, over the round identifier (`rid`), the item, the `time` of the line read back from `phases.jsonl` written with `"%.6f"`, and its `to`.
  - **Sessions in a check** (task 16). `R13` writes a pi session file of item `A` under a scratch `HOME`, in the session folder and the line shapes of `agent-session-tracing`, as `tests/sessions.test.sh` does (its helpers are copied, not sourced), and reads what `--once` or `--final` delivers. Task 16 starts after the code of `agent-session-tracing` (item A) is merged into this worktree, at its own `DONE` of the implementation, with `git merge --no-ff`, recorded on the boards of both items; `R4.AC7` needs its `factory.item` span, `R13` its spans of a session.
  - **Shared files.** The catalog table of section 11 of `references/running.md` also gets rows from `agent-session-tracing` (A) and `script-event-hooks` (E), and its paragraphs change in `otel-core-and-exporter` (C). At each merge every row is kept: this revision changes only the row of `review.finding`. `scripts/telemetry.py` is shared with A, C, D, E and F as the design's Shared files say.
  - **Proofs run when the revision's tasks were written.** Run once on this worktree at `ca5592b` (the code of round `wf-otel-r1` with the specifications of this revision and of A's requirements; no code of the revision, no code of A). What each printed is in the board of the item; the summary is under each task.
- **Revision of item F (tasks 17 to 21, and the count of task 11).** Tasks 1 to 11 were completed in round `wf-otel-r1`, tasks 12 to 16 belong to the revision of item B. The revision of item F adds tasks 17 to 21 and changes the count of the closing line of `tests/lifecycle.test.sh` from 89 to 107, in "The whole file" above and in the first step of task 11, which `walden verify` runs again after task 21.
  - **Files of the revision.** `scripts/telemetry.py` (`gauges`, `UNITS`, the new `disk_limit` and `response_metrics`, the parameter `value_key` of `sum_metric`, the fields `cost` and `cost_added` of the `session` object of a Claude Code file's cursor entry, the condition of a cost to add in the closing pass, the `/v1/metrics` request after the spans of a batch), `tests/lifecycle.test.sh` (the 18 new criteria in `CRITERIA`, the rewritten checks of `R2.AC1`, `R3.AC2`, `R3.AC6` and `R3.AC9`, the count `107`), and four rows of the catalog table of section 11 of `references/running.md`. No other file (`C11`).
  - **Before task 18.** The tree holds the code of `agent-session-tracing` (its revision `session-trace-hierarchy`: the `gen_ai.chat` records, the cursor entry of a session file, the closing pass and the batches) and of `script-event-hooks` (its revision: `histogram_metric`, `sum_metric`, `series`): the implementer merges both branches once their code is merged, as `C10` says. Task 17 needs neither and can be done first.
  - **New criteria.** `R3.AC12`, `R15.AC1` to `R15.AC4`, `R16.AC1` to `R16.AC3`, `R17.AC1` to `R17.AC8`, `R18.AC1` and `R18.AC2` are added to `CRITERIA` in the order of `requirements.md`; until then their selector prints `FAIL  unknown criterion: <id>` and the file exits 1. Their proofs match the closing `ok    criterion holds (...)` line.
  - **Changed criteria.** `R2.AC1`, `R3.AC2`, `R3.AC6` and `R3.AC9` already print their closing line. Their proofs in task 17 match the line of one rewritten check, quoted in full there, which today's code cannot print; their closing lines are still matched by the proofs of tasks 1 and 2.
  - **Session files.** The checks of `R15` to `R18` write session files under a scratch `HOME`, as the checks of `R13` do (task 16): pi files in `$HOME/.pi/agent/sessions/--<the factory folder without its leading and trailing "/", with "-" for each "/">--/`, Claude Code files in `$CLAUDE_CONFIG_DIR/projects/<the factory folder, with "-" for every character that is not a letter, a digit or "-">/`, with `CLAUDE_CONFIG_DIR` in the scratch, in the line shapes of `agent-session-tracing`. A prompt `Item A: start` puts the responses that follow in the trace of item `A`; a file of an agent *has ended* when the check writes a second file of the same agent whose first line is later than the first file's last line, or runs `--final`.
  - **What is observed.** The `/v1/metrics` requests of the mock after `$F/bin/telemetry.py --once` or `--final`: for each metric its `name` and `unit`; for each point its attributes, `count`, `sum`, `bucketCounts`, `explicitBounds`, `aggregationTemporality`, `isMonotonic` and `asDouble`. A check reads them with a short inline Python, as the other checks of the file read the mock.
  - **Expected values.** The literals of the requirements: the token counts, the durations, the costs, the bounds. The bucket an observation falls in is computed by the test from the literal list of bounds (the first bound not below it), never read from the code. Costs are compared to 6 decimal places.
  - **Proofs run when the revision's tasks were written.** Run once on this worktree at its approved design (`0f56e1b`), with B's branch at bc71f26 and E's at dfc1814 merged and no code of A, E or F: what each printed is summarised under each task and in the board of the item.

- **Revision `item-id-records` (round `wf-r3`, task 22).** `R4.AC9` joins `CRITERIA` of `tests/lifecycle.test.sh` after `R4.AC8`, and the count of its closing line goes from 107 to 108 (item C of the round, revision `close-session-costs`, adds its own criteria after this one, on a branch that merges this one first). Until it is in the list, its selector prints `FAIL  unknown criterion: R4.AC9` and the file exits 1. The code is `record_transitions`, in `scripts/telemetry.py` on `origin/main`; once item 0 of the round (which moves the functions of that file into modules beside it) is merged into this worktree, in the module that then holds the function (`scripts/telemetry_emit.py`, `scripts/telemetry_sampler.py` and `scripts/telemetry_phases.py` in its work in progress). B's code starts after 0 is merged (Queue order). The proof of task 22 was run once on this worktree at `56462c4` (approved design, no code of the revision): it printed `FAIL  unknown criterion: R4.AC9` and exited 1.
- **Revision `close-session-costs` (round `wf-r3`, tasks 23 to 25; stage-2 revision `readers-out`, task 26).** `R19.AC1` to `R19.AC8` join `CRITERIA` of `tests/lifecycle.test.sh` after `R18.AC2`, and the count of its closing line goes up by 8: from 108 to 116, since the code of this revision starts once the code of item B (revision `item-id-records`, task 22, which brings it to 108) is merged into this branch (design, Shared files). Until a criterion is in the list, its selector prints `FAIL  unknown criterion: <id>` and the file exits 1. In stage 2, the checks run `$F/bin/factory close --product "$P"` with `HERDR_ENV=1`, the folder of a stand-in Herdr first in `PATH`, `HOME` and `CLAUDE_CONFIG_DIR` in the scratch, and the endpoint of the mock (design, "Tests"). The product is made as `tests/hooks.test.sh#close_setup` makes it, and the stand-in Herdr answers `agent list` from a file the check writes and appends every call to `$SCRATCH/herdr-calls`.
- [x] 1. Take a sample with `bin/telemetry.py --sample`, and write the gauges of the factory from `bin/factory status --json`
  - Requirements: `R1.AC1`, `R1.AC4`, `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC5`, `R3.AC1`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC7`, `R3.AC8`, `R3.AC10`, `NFR2`, `NFR6`
  - Design: Architecture ("The command line", "Taking a sample" steps 1 to 5, 7 to 9, "Running `bin/factory status`" without the failures, "The phase of an item", "The gauges" without `factory.lock.held_seconds` and the zero points, "The records of a sample": gauge, "Tests"), Verification Plan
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
  - Notes: the frame of `tests/lifecycle.test.sh` (selector, closing helpers, environment, the 68 names, the helpers that write boards, the stand-in Herdr, `q` over the mock's requests). In `scripts/telemetry.py`: `--sample` in `parse_args`, `run` and `USAGE`; `--sample-interval` read and checked (finite, greater than 0, only with `--daemon` and `--daemon-loop`), its use by the daemon in task 8; `sample(cfg)` with the enabled check first, `sample.lock`, `T`, `lifecycle.json` read and written (its full check of shape in task 7), `bin/factory status --json` run as a program in its own process group with `STATUS_SECONDS = 60` (the failures in task 7), `phase_of`, the gauges, the appending writer, the result lines. Checks:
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

- [x] 2. Write the held time of each lock, and a zero point for a point that went away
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

- [x] 3. Write an `item.phase` span for each phase an item leaves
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

- [x] 4. Write a log for each question to the operator, and for each decision with the time it waited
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

- [x] 5. Write a log for each finding of a review and each change of its state, and for each signal of the retrospective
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
    - `R6.AC1`: the board of item `A` with the template's row and the findings `0.1` and `0.2`: two `review.finding` lines (`review.finding.opened` since the revision of round `wf-otel-r2`) after one sample, with the `traceId` of item `A`, and none after a second.
    - `R6.AC2`: a row `| 1.2 | major | … | wf-impl | open |` is received with `review.finding.id` `1.2`, `.severity` `major`, `.owner` `wf-impl` and `.state` `open`.
    - `R6.AC3`: the State cell of `0.1` changed from `open` to `closed @ abc1234`: the next sample writes one log, for `0.1`, with `review.finding.state` `closed`, and none for `0.2`.
    - `R6.AC4`: the logs of an open major, of the same major once closed, and of an open minor are received with `severityText` `WARN`, `INFO` and `INFO`.
    - `R6.AC5`: a finding whose What holds a marker: `review.finding.text` holds it in `full`; in `metadata` no received request text holds it.
    - `R7.AC1`: `RETRO.md` with the template's explanation line and two signal lines: two `retro.signal` lines after one sample, with the `traceId` of the round, and none after a second.
    - `R7.AC2`: `- 2026-12-04 11:00 · wf-spec · proof ran twice · board/D` is received with `retro.who` `wf-spec` and `retro.source` `board/D`.
    - `R7.AC3`: `TZ=XYZ-2`; that log has `timeUnixNano` of `calendar.timegm(2026-12-04 11:00) − 7200`.
    - `R7.AC4`: a fact that holds a marker: `retro.fact` holds it in `full`; in `metadata` no received request text holds it.

- [x] 6. Write a log for each new line under Attention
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

- [x] 7. Keep the samples right when `bin/factory status` fails, when the state is broken, when two samples meet, and when a board cannot be read
  - Requirements: `R2.AC6`, `R2.AC7`, `R2.AC8`, `R9.AC1`, `R9.AC2`, `R9.AC3`, `R9.AC4`, `R9.AC5`, `NFR7`
  - Design: Architecture ("Taking a sample" steps 2, 4, 5, 6 and 9, "Running `bin/factory status`": the failures, "The sampler state"), Failure Modes And Tradeoffs (the 60-second bound), Testability Matrix (gap lines of `R2.AC6`, `R2.AC8`, `R9.AC4`, `R9.AC5`)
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
    - `R2.AC6`: `bin/factory` replaced by a stand-in that exits 1, then by one that prints `not json`, then by one that writes its pid and runs `exec sleep 300`: after each `--sample` the spool has no metric line and no `factory.attention` line; the third `--sample` returns after at least 60 and at most 75 seconds by the test's clock, and `kill -0` of the stand-in's pid fails when it returns. Contrast: with the real `bin/factory`, `--sample` writes metric lines.
    - `R2.AC7`: the stand-in that exits 1, and a board with a new question, decision, finding and signal: `--sample` appends one `operator.question`, one `operator.decision`, one `review.finding` (`review.finding.opened` since the revision of round `wf-otel-r2`) and one `retro.signal` line.
    - `R2.AC8`: the three runs exit 1; the standard error of each has exactly one line, which names `bin/factory status`, and no line `Traceback`.
    - `R9.AC1`: a board with questions, decisions, findings and signals; two `--sample` runs, each a separate process, with nothing changed between them: the lines that the second appends are all of `kind` `metric`.
    - `R9.AC2`: a board made before the first sample, with two questions, two decisions, three findings and two signals: the first sample writes two, two, three and two records of the four kinds.
    - `R9.AC3`: `lifecycle.json` holding `not json`: `--sample` exits 0, `lifecycle.json.bad` holds `not json`, the records of `R9.AC2` are written, and `lifecycle.json` parses as a JSON object with `version` 1. Again with `lifecycle.json` holding `{"version": 1, "items": []}`: renamed to `.bad`, the same records written again.
    - `R9.AC4`: a stand-in `bin/factory` that sleeps 1 second and then `exec`s the real one; the board of `R9.AC2`; two `--sample` started together in the background, both waited for: each question, decision, finding and signal is recorded exactly once in the spool.
    - `R9.AC5`: a factory with no `RETRO.md`: `--sample` exits 0 and writes the records of `board/STATUS.md` and of the board of `A`; a factory where `board/A-feat.md` is a folder: `--sample` exits 0 and writes the records of `board/STATUS.md` and of `RETRO.md`, and no `review.finding` (`review.finding.opened` since the revision of round `wf-otel-r2`).

- [x] 8. Sample from the daemon, at its start and at each sample interval, and keep the tests of `otel-core-and-exporter` exact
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
    - `R2.AC9`: the stand-in `bin/factory` that exits 1; `--daemon --interval 0.2 --sample-interval 1`; after 2.5 seconds `kill -0` of its pid succeeds and `daemon.log` has a line `sample failed`; the real `bin/factory` put back: `factory.items` points reach the mock within 10 seconds with no other command; `--stop`.

- [x] 9. Start the daemon from `bin/factory agents up` when telemetry is enabled, and stop it in the tests of `script-event-hooks`
  - Requirements: `R1.AC2`, `R10.AC1`, `R10.AC2`, `R10.AC3`, `R10.AC4`, `R10.AC5`, `NFR2`, `NFR3`
  - Design: Architecture ("`bin/factory agents up`", "What the sampling changes for the tests of `otel-core-and-exporter`": `tests/hooks.test.sh`)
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

- [x] 10. Say the lag of the export in `bin/factory status`
  - Requirements: `R1.AC3`, `R11.AC1`, `R11.AC2`, `R11.AC3`, `R11.AC4`, `NFR3`
  - Design: Architecture ("`bin/factory status`"), Testability Matrix (gap line of `R11.AC1`, `R11.AC3`)
  - Verification:
    - command: ["bash", "tests/lifecycle.test.sh", "R1.AC3"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R1.AC3)"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R4_AC4_TelemetryLagLine$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R4_AC4_TelemetryLagLine"
      covers: ["R11.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R4_AC5_TelemetryDisabled$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R4_AC5_TelemetryDisabled"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R4_AC6_TelemetryMalformedReadOnly$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R4_AC6_TelemetryMalformedReadOnly"
      covers: ["R11.AC4", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R4_AC7_JSONNoTelemetryKey$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R4_AC7_JSONNoTelemetryKey"
      covers: ["R11.AC2", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R1_AC8_ReadOnlyNoLock$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R1_AC8_ReadOnlyNoLock"
      covers: ["R11.AC3"]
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
  - Notes: In stage 2 (`readers-out`, task 26), `internal/status` (`factory-status`) provides the `telemetry:` lag line after the last events and before Attention, never in `--json`, leaving `state/telemetry/` untouched; the five `TestStatus_*` Go tests replace the removed `tests/status.test.sh`. Checks:
    - `R1.AC3`: the output of `bin/factory status` has no line that starts with `telemetry`, with the endpoint unset and with an endpoint and `OTEL_SDK_DISABLED=true`. Contrast: with an endpoint it has one.
    - `R11.AC1`: a spool of 300 bytes and a mock answering 503: `--once` exits 1, and the line names `300 bytes`, `daemon not running` and `failed`, with a time between the test's readings around `--once`; the mock answering 200, `--once`, then `--daemon --interval 3600 --sample-interval 3600` and a wait for the `last.json` of its first cycle: the line names `0 bytes`, `daemon running (pid N)` with the pid of `daemon.pid`, and `ok`; `--stop`. A factory where no export ran: the line says `no export has run yet`.
    - `R11.AC2`: `bin/factory status --json` with the endpoint set and unset: the set of keys of the object, and of each entry of its lists and objects, is the same both ways, and `format` is 1.
    - `R11.AC3`: a listing of `state/telemetry/` (path, size, `cksum` of each file) taken before and after `bin/factory status` and `bin/factory status --json`, enabled: with no `state/telemetry/` it stays missing; with a daemon at rest (`--interval 3600 --sample-interval 3600`, after its first cycle) the listing is the same; `--stop`.
    - `R11.AC4`: enabled, with no `state/telemetry/`, and with `cursors.json` and `last.json` holding `not json`: `bin/factory status` exits 0, prints a line that starts with `telemetry:`, and has no line `Traceback`.

- [x] 11. The test files that this feature touches pass, under both `PATH`s for its own file, and the tree stays clean
  - Requirements: `NFR1`, `C6`, `C7`
  - Design: Verification Plan
  - Verification:
    - command: ["env", "PATH=/usr/bin:/bin:/usr/sbin:/sbin", "bash", "tests/lifecycle.test.sh"]
      expect_output: "ok    every criterion of factory-metrics-and-lifecycle holds ("
      covers: ["NFR1", "C6"]
      timeout: 15m
    - command: ["bash", "tests/lint.sh"]
      expect_output: " passed, 0 failed"
      covers: ["C6", "NFR1"]
      timeout: 10m
    - command: ["bash", "tests/telemetry.test.sh"]
      expect_output: "ok    every criterion of otel-core-and-exporter holds ("
      covers: ["C6"]
      timeout: 15m
    - command: ["bash", "tests/hooks.test.sh"]
      expect_output: "ok    every criterion of script-event-hooks holds ("
      covers: ["C6"]
      timeout: 15m
    - command: ["bash", "tests/sessions.test.sh"]
      expect_output: "ok    every criterion of agent-session-tracing holds ("
      covers: ["C6"]
      timeout: 15m
    - command: ["bash", "tests/telemetry-round.test.sh"]
      expect_output: "ok    every criterion of otel-docs-and-integration-tests holds ("
      covers: ["C6"]
      timeout: 15m
    - command: ["sh", "-c", "found=$(find scripts tests -name __pycache__ -o -name '*.pyc'); test -z \"$found\" && echo no-bytecode-in-scripts-or-tests"]
      expect_output: "no-bytecode-in-scripts-or-tests"
      covers: ["NFR1"]
    - command: ["sh", "-c", "case \"${HOME:-}\" in ''|/) echo 'HOME is empty or /: nothing to search'; exit 1;; esac; if git grep -n -I -F -e \"$HOME/\" -- scripts tests; then exit 1; fi; echo no-home-path-in-scripts-or-tests"]
      expect_output: "no-home-path-in-scripts-or-tests"
      covers: ["C7"]
  - Notes: no new code is expected. The whole `tests/run.sh` is not a proof of this feature: the round runs it once, at integration, under both `PATH`s, and that run decides the `tests/run.sh` half of `C6` (the factory's plan, "Integration and delivery"; revision of round `wf-otel-r2`; the evidence of round `wf-otel-r1` came from two runs of `tests/run.sh`). The steps run the files that this feature's code touches, each once: `tests/lifecycle.test.sh` whole under `PATH=/usr/bin:/bin:/usr/sbin:/sbin` (the system's `bash` 3.2 and `python3`, 3.9 on macOS), whose closing line is printed only when every criterion that the test lists held in that run, while the steps of tasks 1 to 16 run its criteria under the default `PATH` (`NFR1`); `tests/lint.sh` (`bash -n`, `shellcheck`, the compile of the scripts, and the shape of the catalog of `references/running.md`); and the files of the other features that read `scripts/telemetry.py`: `tests/telemetry.test.sh`, `tests/hooks.test.sh` (with the changes of task 9), `tests/sessions.test.sh` and `tests/telemetry-round.test.sh` (the changes of tasks 15 and 16). `tests/formats.test.sh` is run whole by task 15. The steps of the other files match the start of their closing line without its count, which the revisions of those features change; a file prints that line only when every one of its criteria held, and `tests/lint.sh` prints `<n> passed, 0 failed` only when no check failed (a line with `10 failed` does not hold the expected text). The last two steps read the tree after the runs: no Python run left bytecode, and no file of `scripts/` or `tests/` names the home folder of the person who runs it (the search fails when `HOME` is empty or `/`, where it would match every line).
  - Proofs run when the revision's tasks were written: see the board of the item.

- [x] 12. Keep the phases of the items in the transition log, and make the `item.phase` spans from it
  - Requirements: `R12.AC1`, `R12.AC2`, `R12.AC3`, `R12.AC4`, `R12.AC5`, `R4.AC1`, `R4.AC4`, `R4.AC8`, `R2.AC3`, `NFR4`, `NFR8`
  - Design: Architecture ("Taking a sample" steps 3 and 4, "The transition log", "The records of a sample": phase left, "The sampler state"), Verification Plan, Testability Matrix (rows `R2.AC3`, `R4.AC1`, `R4.AC4`, `R4.AC8`, `R12`)
  - Verification:
    - command: ["bash", "tests/lifecycle.test.sh", "R12.AC1"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R12.AC1)"
      covers: ["R12.AC1", "NFR4", "NFR8"]
    - command: ["bash", "tests/lifecycle.test.sh", "R12.AC2"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R12.AC2)"
      covers: ["R12.AC2"]
    - command: ["bash", "tests/lifecycle.test.sh", "R12.AC3"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R12.AC3)"
      covers: ["R12.AC3", "NFR8"]
    - command: ["bash", "tests/lifecycle.test.sh", "R12.AC4"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R12.AC4)"
      covers: ["R12.AC4"]
    - command: ["bash", "tests/lifecycle.test.sh", "R12.AC5"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R12.AC5)"
      covers: ["R12.AC5"]
    - command: ["bash", "tests/lifecycle.test.sh", "R4.AC8"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R4.AC8)"
      covers: ["R4.AC8"]
    - command: ["bash", "tests/lifecycle.test.sh", "R4.AC1"]
      expect_output: "ok    the sample that found the change appended one line of A to phases.jsonl (factory-metrics-and-lifecycle R4.AC1)"
      covers: ["R4.AC1"]
    - command: ["bash", "tests/lifecycle.test.sh", "R4.AC4"]
      expect_output: "ok    start and end are the times of the two lines of A in phases.jsonl (factory-metrics-and-lifecycle R4.AC4)"
      covers: ["R4.AC4", "NFR8"]
    - command: ["bash", "tests/lifecycle.test.sh", "R4.AC4"]
      expect_output: "ok    a last line in the future: the new line and the end of the span take its time (factory-metrics-and-lifecycle R4.AC4)"
      covers: ["R4.AC4"]
    - command: ["bash", "tests/lifecycle.test.sh", "R2.AC3"]
      expect_output: "ok    --once writes no phases.jsonl (factory-metrics-and-lifecycle R2.AC3)"
      covers: ["R2.AC3"]
  - Notes: `phases.lock` exclusive in the sample from before `T` until the `item.phase` records are appended, before `bin/factory status` runs; `T6 = round(T, 6)`, a line's time `max(T6, last.time)`; `read_transitions` (lines skipped as the design says, each item's list sorted with a stable sort), `ns_of`, `phase_line_at`, `phase_span_id`; the `item.phase` record with that `span_id`, start the entry line's time, end the leaving line's time, no `parent_span_id`; `items` of `lifecycle.json` neither read nor written, still accepted by `valid_lifecycle`. Checks:
    - `R12.AC1`: Phase cells of `A` `spec (requirements)`, `spec (design)`, `round 0 (design)`, a sample after each, the clock read around each: `phases.jsonl` holds two lines of `A`, `{"from": null, "to": "spec"}` with a `time` within the readings of the first sample and `{"from": "spec", "to": "round_0"}` within those of the third; the keys of each line are exactly `v`, `time`, `item`, `from` and `to`, with `"v": 1` (`NFR4`: no text of a board in the log).
    - `R12.AC2`: a second sample of an unchanged board leaves the bytes of `phases.jsonl` and its `st_mtime_ns` (`python3 -B -c 'import os, sys; print(os.stat(sys.argv[1]).st_mtime_ns)'`) as they were; contrast: a sample after a change of cell changes both.
    - `R12.AC3`: across the samples of a cell changed twice, of a `lifecycle.json` replaced by `not json`, and of an unchanged board, the content of `phases.jsonl` before each sample is a prefix of its content after it.
    - `R12.AC4`: a line `not json` written by the check between the two lines of `A`: a sample of an unchanged board exits 0, adds no line of `A` and leaves the line in place; a sample after a change of cell appends one line whose `from` is the `to` of the last valid line. Item `B`, whose only line in the log has `"time": true` and `to` equal to `B`'s Phase cell: the first sample appends a first line of `B` (`from` `null`), since the bad line is skipped; a reader that took the line would append none. The export clause of the acceptance check needs sessions: task 16.
    - `R12.AC5`: the Phase cell of `A` changed after the last sample, then `--once`: the bytes of `phases.jsonl` are unchanged; with no `phases.jsonl`, `--once` with items on the board leaves it absent; contrast: a `--sample` creates it.
    - `R4.AC8`: a sample with `A` in `spec`; `lifecycle.json` replaced by `not json`; a sample: no `item.phase` record and one line of `A`; the cell changed to `implementation`, a sample: one `item.phase` record, `factory.item.phase` `spec`, `factory.item.phase.entry_seen` `false`, start = the `time` of the first line.
    - `R4.AC1`, added: after the second sample `phases.jsonl` holds one more line of `A` than after the first, with `to` = `round_0`; the third adds none. The check's name is `the sample that found the change appended one line of A to phases.jsonl`.
    - `R4.AC4`, added: the exported start and end equal the `time` of the two lines of `A` read back from `phases.jsonl` (to the microsecond), check `start and end are the times of the two lines of A in phases.jsonl`; then a log written by the check whose last line of `B` (`to` = `spec`) has a time 60 seconds after the test's clock, the cell of `B` changed, a sample: the new line of `B` and the end of its `item.phase` span both have that future time and the start is not after the end, check `a last line in the future: the new line and the end of the span take its time`.
    - `R2.AC3`, added: after `--once` with items and questions on the board, `phases.jsonl` does not exist, check `--once writes no phases.jsonl`; contrast: a `--sample` writes it.
  - Proofs run when written: the six steps of new criteria printed `FAIL  unknown criterion: <id>` and exited 1; the four steps of rewritten criteria printed their closing `ok` line and not the quoted check, so they fail for the reason of this task.
- [x] 13. Put the board logs of an item in its trace and in the span of its phase
  - Requirements: `R14.AC1`, `R14.AC2`, `R14.AC3`, `R14.AC4`, `NFR8`
  - Design: Architecture ("The board logs in the trace of their item", "The records of a sample"), Testability Matrix (rows `R14`)
  - Verification:
    - command: ["bash", "tests/lifecycle.test.sh", "R14.AC1"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R14.AC1)"
      covers: ["R14.AC1"]
    - command: ["bash", "tests/lifecycle.test.sh", "R14.AC2"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R14.AC2)"
      covers: ["R14.AC2", "NFR8"]
    - command: ["bash", "tests/lifecycle.test.sh", "R14.AC3"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R14.AC3)"
      covers: ["R14.AC3"]
    - command: ["bash", "tests/lifecycle.test.sh", "R14.AC4"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R14.AC4)"
      covers: ["R14.AC4"]
  - Notes: `_log()` gains the item's `factory.item.id`, and, when `phase_line_at(log, item, ns_of(time))` gives a line, `factory.item.phase` and the record's `span_id` = `phase_span_id` of that line; the log of the sample keeps the lines it appended. Checks:
    - `R14.AC1`: finding `0.1` on the board of `A`, a question of `A` and its decision, a question of `all`: the first three logs have `factory.item.id` `A`, the last has none.
    - `R14.AC2`: a sample with `A` in `round 0 (design)` and finding `0.1` open; the cell changed to `implementation`, a sample; `0.1` closed, a sample: the opening log has `factory.item.phase` `round_0`, the closing log `implementation`.
    - `R14.AC3`: those logs, then `--once`: the `spanId` of the opening log equals the `spanId` of the exported `item.phase` span of `round_0`, and equals the identifier the test computes from the formula and the `round_0` line read from `phases.jsonl`; it differs from the `spanId` of the `spec` span (the log of the check begins with `A` in `spec`).
    - `R14.AC4`: a log written by the check whose first line of `A` is at `2026-12-04 12:00` local time, and a question of `A` asked `2026-12-04 09:30` (`TZ=XYZ-2`): its log has neither `factory.item.phase` nor a `spanId`; contrast: a question of `A` asked `2026-12-04 12:30` has both.
  - Proofs run when written: the four steps printed `FAIL  unknown criterion: <id>` and exited 1.
- [x] 14. Write the questions found only in decisions, and the wait of a decision from the recorded question
  - Requirements: `R5.AC13`, `R5.AC14`, `R5.AC15`, `R5.AC8`
  - Design: Architecture ("The board logs in the trace of their item": questions found in decisions, the asked time of a decision; "The sampler state": `questions`, `asked`), Testability Matrix (rows `R5.AC8`, `R5.AC13` to `R5.AC15`)
  - Verification:
    - command: ["bash", "tests/lifecycle.test.sh", "R5.AC13"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R5.AC13)"
      covers: ["R5.AC13"]
    - command: ["bash", "tests/lifecycle.test.sh", "R5.AC14"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R5.AC14)"
      covers: ["R5.AC14"]
    - command: ["bash", "tests/lifecycle.test.sh", "R5.AC15"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R5.AC15)"
      covers: ["R5.AC15"]
    - command: ["bash", "tests/lifecycle.test.sh", "R5.AC8"]
      expect_output: "ok    a decision without (asked …) of a recorded question waited 1200 seconds (factory-metrics-and-lifecycle R5.AC8)"
      covers: ["R5.AC8"]
  - Notes: a decision naming a number not in `questions` first writes the `operator.question` log (number only, time = the decision's asked time, else its decided time, else `T`), then `questions[n] = ""`; `asked[n]` from a recorded question line; `load_lifecycle` and `valid_lifecycle` keep `asked` and `opened`. Checks:
    - `R5.AC13`: a first sample of a board with only `- 2026-12-04 10:15 — question 3 (asked 2026-12-04 09:30): A (as recommended)`: one `operator.question` log with `operator.question.number` `3` and one `operator.decision`; then the line `- **3** (2026-12-04 09:30, A) — …` added, a sample: no `operator.question`.
    - `R5.AC14`: `TZ=XYZ-2`; that board: the question log's `timeUnixNano` is `timegm(2026-12-04 09:30) − 7200` s; a decision of question 6 without `(asked …)`, decided `2026-12-04 10:40`: its question log has the decided time.
    - `R5.AC15`: the question log of `R5.AC13` has neither `operator.question.blocking` nor `operator.question.by_default`; contrast: a Blocking question line's log has both.
    - `R5.AC8`, added: question 5 asked `2026-12-04 09:00` recorded by a sample; its decision `- 2026-12-04 09:20 — question 5: B` added, a sample: `wait_seconds` `intValue` `"1200"`, check `a decision without (asked …) of a recorded question waited 1200 seconds`; a decision without `(asked …)` of a question never recorded has no `wait_seconds`.
  - Proofs run when written: the three steps of new criteria printed `FAIL  unknown criterion: <id>`; the step of `R5.AC8` printed the closing `ok` line and not the quoted check.
- [x] 15. Write an opening and a closing log for each finding, and carry the new names to the catalog and to the checks of `otel-docs-and-integration-tests`
  - Requirements: `R6.AC1`, `R6.AC2`, `R6.AC3`, `R6.AC4`, `R6.AC5`, `R6.AC6`, `R6.AC7`, `R6.AC8`, `R6.AC9`, `R2.AC7`, `R9.AC2`, `R9.AC3`, `R9.AC4`, `R9.AC5`, `C9`
  - Design: Architecture ("The board logs in the trace of their item": findings, "The records of a sample", "The sampler state": `findings`, `opened`; "What the revision changes for the checks of other features"), Testability Matrix (rows `R2.AC7`, `R6`)
  - Verification:
    - command: ["bash", "tests/lifecycle.test.sh", "R6.AC6"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R6.AC6)"
      covers: ["R6.AC6"]
    - command: ["bash", "tests/lifecycle.test.sh", "R6.AC7"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R6.AC7)"
      covers: ["R6.AC7"]
    - command: ["bash", "tests/lifecycle.test.sh", "R6.AC8"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R6.AC8)"
      covers: ["R6.AC8"]
    - command: ["bash", "tests/lifecycle.test.sh", "R6.AC9"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R6.AC9)"
      covers: ["R6.AC9"]
    - command: ["bash", "tests/lifecycle.test.sh", "R6.AC1"]
      expect_output: "ok    two open findings give two review.finding.opened logs (factory-metrics-and-lifecycle R6.AC1)"
      covers: ["R6.AC1"]
    - command: ["bash", "tests/lifecycle.test.sh", "R6.AC2"]
      expect_output: "ok    the closing log has the four attributes, with state closed (factory-metrics-and-lifecycle R6.AC2)"
      covers: ["R6.AC2"]
    - command: ["bash", "tests/lifecycle.test.sh", "R6.AC3"]
      expect_output: "ok    a row first seen as left gives one review.finding.opened and one review.finding.closed log (factory-metrics-and-lifecycle R6.AC3)"
      covers: ["R6.AC3"]
    - command: ["bash", "tests/lifecycle.test.sh", "R6.AC4"]
      expect_output: "ok    the opening log of the open major is WARN, its closing log INFO (factory-metrics-and-lifecycle R6.AC4)"
      covers: ["R6.AC4"]
    - command: ["bash", "tests/lifecycle.test.sh", "R6.AC5"]
      expect_output: "ok    in full capture the closing log has review.finding.text too (factory-metrics-and-lifecycle R6.AC5)"
      covers: ["R6.AC5"]
    - command: ["bash", "tests/lifecycle.test.sh", "R2.AC7"]
      expect_output: "ok    the failing answer still gives one review.finding.opened log (factory-metrics-and-lifecycle R2.AC7)"
      covers: ["R2.AC7"]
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
    - command: ["bash", "tests/formats.test.sh"]
      expect_output: "ok    the finding row of the board gives one review.finding.opened log with its four values (otel-docs-and-integration-tests R5.AC5)"
      covers: ["R6.AC1", "C9"]
      timeout: 10m
    - command: ["bash", "tests/telemetry-round.test.sh", "R6.AC1"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R6.AC1)"
      covers: ["R6.AC1", "C9"]
      timeout: 10m
    - command: ["bash", "tests/telemetry-round.test.sh", "R6.AC9"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R6.AC9)"
      covers: ["R6.AC1", "R6.AC3", "C9"]
      timeout: 10m
    - command: ["sh", "-c", "f=references/running.md; grep -qF '| `review.finding.opened` | log |' \"$f\" && grep -qF '| `review.finding.closed` | log |' \"$f\" && ! grep -qF '| `review.finding` |' \"$f\" && echo catalog-names-review-finding-opened-and-closed"]
      expect_output: "catalog-names-review-finding-opened-and-closed"
      covers: ["R6.AC1", "R6.AC3"]
  - Notes: the table of five cases of the design, `opened[item][id] = T6`, `review.finding.resolution_seconds = int(T6 − opened)`, `review.round` from `^(\d+)\.`, both logs at `T6`, bodies `finding <id> opened` and `finding <id> closed`. In `references/running.md`, the row of `review.finding` becomes the rows of `review.finding.opened` and `review.finding.closed` with the same other cells. In `tests/formats.test.sh`, the check of `otel-docs-and-integration-tests` `R5.AC5` selects `event("review.finding.opened")` and its name says `review.finding.opened`; in `tests/telemetry-round.test.sh`, `LOGS4` names `review.finding.opened`. Checks:
    - `R6.AC6`: the clock read around each sample: the `timeUnixNano` of the opening log of `0.1` lies within the readings of the sample that first saw it, that of its closing log within those of the sample that saw it closed.
    - `R6.AC7`: those logs: `review.finding.resolution_seconds` equals `floor((closed − opened) / 10⁹)` of their exported times; a row first seen as `left: out of scope` gives a closing log without it.
    - `R6.AC8`: findings `0.1`, `1.2` and `x1`: `review.round` `intValue` `"0"`, `"1"`, and absent.
    - `R6.AC9`: `0.1` closed, then its State `left: duplicate`, a sample: no finding log; then `open`, a sample: one `review.finding.opened`.
    - `R6.AC1`, added: the template row and open `0.1`, `0.2`, two samples: 2 then 0 `review.finding.opened` logs, with the `traceId` of item `A`; check `two open findings give two review.finding.opened logs`.
    - `R6.AC2`, added: row `| 1.2 | major | … | wf-impl | open |`, a sample, its State to `closed @ abc1234`, a sample: the closing log has `1.2`, `major`, `wf-impl`, `closed`; check `the closing log has the four attributes, with state closed`.
    - `R6.AC3`, added: `0.1` closed gives one `review.finding.closed` log for `0.1` and none for `0.2`; a new row first seen as `left: out of scope` gives one log of each name in the same sample; check `a row first seen as left gives one review.finding.opened and one review.finding.closed log`.
    - `R6.AC4`, added: an open major, then the same closed, then an open minor: `WARN`, `INFO`, `INFO`; check `the opening log of the open major is WARN, its closing log INFO`.
    - `R6.AC5`, added: a What with a marker, closed after a sample: in `full` capture both logs have it in `review.finding.text`, in `metadata` no body holds it; check `in full capture the closing log has review.finding.text too`.
    - `R2.AC7`, added: the stand-in `bin/factory` that exits 1 and a new open finding: one `review.finding.opened` record; check `the failing answer still gives one review.finding.opened log`. Its existing count `[1, 1, 1, 1]` counts `review.finding.opened`, and its decision names question `1`, the question line of its board (`- 2026-12-04 10:15 — question 1 (asked 2026-12-04 09:30): A (as recommended)`), so no question is found in a decision and the count stays.
    - `R9.AC2` to `R9.AC5`, changed: `kinds_counts` counts `review.finding.opened` in place of `review.finding`; the two decisions of `boards_for_r9` name questions `1` and `2`, the question lines of that board, in place of `3` and `4`, so the boards still hold two questions and the expected counts (`[2, 2, 3, 2]`, `[2, 2, 3, 0]`, `[2, 2, 0, 2]`) stay as the acceptance checks state them. Their names do not change: the four steps above, and those of task 7, match their closing lines.
  - Proofs run when written: the four steps of `R9.AC2` to `R9.AC5` held, as guards must: on the code with the rename and without these changes of the checks they fail (round 0 of the tasks ran it: `actual: [2, 2, 0, 2]`, 11 passed, 9 failed). The four steps of new criteria printed `FAIL  unknown criterion: <id>`; the six steps of rewritten criteria printed their closing `ok` line and not the quoted check; `tests/formats.test.sh` printed the check with `review.finding` and not the quoted line (68 passed); the catalog step printed nothing and exited 1. The two steps of `tests/telemetry-round.test.sh` held, as guards must: they keep the round of `otel-docs-and-integration-tests` green across the rename, and fail when the code says `review.finding.opened` while `LOGS4` or the catalog says `review.finding` (round 0 of the design ran that case: `not in the catalog: ['review.finding.opened']`).
- [x] 16. Give each span of a session the phase of its item at its start, and make the `item.phase` spans children of the item's root
  - Requirements: `R13.AC1`, `R13.AC2`, `R13.AC3`, `R4.AC7`, `R12.AC4`, `NFR8`, `C8`
  - Design: Architecture ("The phase of a span of a session", "The transition log": the span record without a parent; "What the revision changes for the checks of other features": `agent-session-tracing`), Testability Matrix (rows `R4.AC7`, `R13`)
  - Verification:
    - command: ["bash", "tests/lifecycle.test.sh", "R13.AC1"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R13.AC1)"
      covers: ["R13.AC1", "NFR8", "C8"]
    - command: ["bash", "tests/lifecycle.test.sh", "R13.AC2"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R13.AC2)"
      covers: ["R13.AC2"]
    - command: ["bash", "tests/lifecycle.test.sh", "R13.AC3"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R13.AC3)"
      covers: ["R13.AC3", "NFR8"]
      timeout: 5m
    - command: ["bash", "tests/lifecycle.test.sh", "R4.AC7"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R4.AC7)"
      covers: ["R4.AC7", "C8"]
    - command: ["bash", "tests/lifecycle.test.sh", "R12.AC4"]
      expect_output: "ok    an export reads the phases from the valid lines around a line that is not json (factory-metrics-and-lifecycle R12.AC4)"
      covers: ["R12.AC4"]
    - command: ["bash", "tests/sessions.test.sh", "R4.AC7"]
      expect_output: "ok    criterion holds (agent-session-tracing R4.AC7)"
      covers: ["C8"]
      timeout: 5m
  - Notes: starts after the code of `agent-session-tracing` is merged (Conventions). `Context` reads the log under the shared `phases.lock` with `read_ns`; `Context.phase_at(item, start)` reads it again for a start after `read_ns`; the place where a span of a session gets `factory.item.id` (A's name for it, `Reader.item_attrs` at 8cc87b2) adds `factory.item.phase` from `phase_at`; `read_items()` drops the board phase. If A's tasks left the assertions of the board phase in `c_R4_AC7` of `tests/sessions.test.sh`, this task removes them (the phase of a turn is proven by `R13`). Checks:
    - `R13.AC1`: a scratch `HOME`; a pi session of item `A` with a turn 10 s after `t0` and one 10 s after `t1`; a log `null→spec` at `t0`, `spec→implementation` at `t1`; the cell `integrated`; `--once` (and `--final` for the spans that wait for it): each turn gives at least one span (the check asserts the count of each), every span of the first turn has `factory.item.phase` `spec`, every span of the second `implementation`, none `integrated`.
    - `R13.AC2`: that session with no `phases.jsonl`: no span has `factory.item.phase`; with the log and a turn before `t0`: that turn's spans have none.
    - `R13.AC3`: (a) `--once` with the cell at `implementation`; `cursors.json` removed; the cell `integrated`; `--once`: the set of `spanId`s with a phase is not empty, its values are `spec` and `implementation`, and each `spanId` has the same `factory.item.phase` in both exports. (b) the mock answers `200 3000`; session `s1` of `A` with a past turn and `s2` with a turn starting 10 s after the test's clock, `s2` read after `s1` by A's reader; `--once` in the background; when the mock has logged its first request, the cell changed and `--sample`; the check asserts that the mock still has exactly one request when `--sample` returns (otherwise the run is not the case it means, and the check fails saying so); the answer is written back to `200`; the export ends; `cursors.json` removed; `--once`: the turn of `s2` has the new phase in both exports.
    - `R4.AC7`: the samples of `R4.AC2`, then `--final`: exactly two `item.phase` spans and exactly one `factory.item` span of `A` are received, and the `parentSpanId` of each `item.phase` span is the `spanId` of that `factory.item` span.
    - `R12.AC4`, added: the log of `R13.AC1` with a line `not json` between its two lines: `--once` gives the spans of the first turn `spec` and those of the second `implementation`, and the line is still in the file; check `an export reads the phases from the valid lines around a line that is not json`.
  - Proofs run when written: the five steps of `tests/lifecycle.test.sh` printed `FAIL  unknown criterion: <id>` and exited 1. The step of `tests/sessions.test.sh` held, as a guard must, on the code of round `wf-otel-r1`: it fails when the board phase leaves the spans of a session while `c_R4_AC7` still expects it (round 0 of the design ran that case: `2 passed, 4 failed`).

- [x] 17. Write one `factory.agents` point per agent and the point of the disk limit
  - Requirements: `R3.AC2`, `R3.AC12`, `R2.AC1`, `R3.AC6`, `R3.AC9`, `NFR9`, `C11`
  - Design: Architecture ("The gauges", revision of item F), Testability Matrix (rows `R2.AC1`, `R3.AC2`, `R3.AC6`, `R3.AC9`, `R3.AC12`)
  - Verification:
    - command: ["bash", "tests/lifecycle.test.sh", "R3.AC2"]
      expect_output: "ok    one factory.agents point per agent with its name, role and status (factory-metrics-and-lifecycle R3.AC2)"
      covers: ["R3.AC2", "NFR9"]
    - command: ["bash", "tests/lifecycle.test.sh", "R3.AC12"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R3.AC12)"
      covers: ["R3.AC12"]
    - command: ["bash", "tests/lifecycle.test.sh", "R2.AC1"]
      expect_output: "ok    the spool holds the seven metrics of R3 that need no held lock (factory-metrics-and-lifecycle R2.AC1)"
      covers: ["R2.AC1"]
    - command: ["bash", "tests/lifecycle.test.sh", "R3.AC6"]
      expect_output: "ok    the seven other metrics are written (factory-metrics-and-lifecycle R3.AC6)"
      covers: ["R3.AC6"]
    - command: ["bash", "tests/lifecycle.test.sh", "R3.AC9"]
      expect_output: "ok    eight metrics are received (factory-metrics-and-lifecycle R3.AC9)"
      covers: ["R3.AC9"]
    - command: ["sh", "-c", "f=references/running.md; grep -qF '| `factory.disk.min_free_gb` | metric |' \"$f\" && echo catalog-names-the-disk-limit"]
      expect_output: "catalog-names-the-disk-limit"
      covers: ["C11"]
  - Notes: `gauges` gives one point per entry of `d["agents"]` whose `name` and `status` are texts, with `agent.name`, `agent.role` when it is a non-empty text, `agent.status`, value 1; `disk_limit()` reads `FACTORY_LOW_DISK_GB` as `bin/factory status` does (`int(os.environ.get(...) or 20)`), and a value that `int` refuses gives no point; `UNITS` gains `factory.disk.min_free_gb` = `GBy`. The catalog row: `factory.disk.min_free_gb`, `metric`, a sample of `bin/telemetry.py`, from `bin/factory status --json`, none: a metric has no trace. Checks:
    - `R3.AC2`, rewritten: `team.tsv` `t-spec`/`spec`, `t-impl`/`implementer`, `t-rev`/`reviewer`; the stand-in Herdr reports `t-spec` `working` and `t-impl` `idle` in the panes of `state/panes.tsv`, `HERDR_ENV=1`; sample: the `factory.agents` points are (`t-spec`, `spec`, `working`, 1), (`t-impl`, `implementer`, `idle`, 1), (`t-rev`, `reviewer`, `not running`, 1) and no other; `t-spec` turns `idle`, sample: (`t-spec`, `spec`, `working`, 0) and (`t-spec`, `spec`, `idle`, 1); check `one factory.agents point per agent with its name, role and status`, which replaces the check of the counts per status.
    - `R3.AC12`: `FACTORY_LOW_DISK_GB=35` on the command line of `--sample`: one point 35 with the unit `GBy`; unset: 20; empty: 20.
    - `R2.AC1`, `R3.AC6`, `R3.AC9`: the lists of metric names gain `factory.disk.min_free_gb`; the checks become `the spool holds the seven metrics of R3 that need no held lock` (and `the mock received the same seven metrics`), `the seven other metrics are written`, and `eight metrics are received` with its list of names and units.
  - Proofs run when written: `R3.AC2`, `R2.AC1`, `R3.AC6` and `R3.AC9` printed their closing `ok` line and not the quoted check; `R3.AC12` printed `FAIL  unknown criterion: R3.AC12`; the catalog step printed nothing and exited 1.
- [x] 18. Export the tokens and the duration of the responses as histograms, each response once
  - Requirements: `R15.AC1`, `R15.AC2`, `R15.AC3`, `R15.AC4`, `R16.AC1`, `R16.AC2`, `R16.AC3`, `R18.AC1`, `R18.AC2`, `NFR9`, `C10`, `C11`
  - Design: Architecture ("Revision of item F: the metrics of the responses": Where, The observations), Testability Matrix (rows `R15`, `R16`, `R18`)
  - Verification:
    - command: ["bash", "tests/lifecycle.test.sh", "R15.AC1"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R15.AC1)"
      covers: ["R15.AC1"]
    - command: ["bash", "tests/lifecycle.test.sh", "R15.AC2"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R15.AC2)"
      covers: ["R15.AC2"]
    - command: ["bash", "tests/lifecycle.test.sh", "R15.AC3"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R15.AC3)"
      covers: ["R15.AC3", "NFR9"]
    - command: ["bash", "tests/lifecycle.test.sh", "R15.AC4"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R15.AC4)"
      covers: ["R15.AC4"]
    - command: ["bash", "tests/lifecycle.test.sh", "R16.AC1"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R16.AC1)"
      covers: ["R16.AC1"]
    - command: ["bash", "tests/lifecycle.test.sh", "R16.AC2"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R16.AC2)"
      covers: ["R16.AC2", "NFR9"]
    - command: ["bash", "tests/lifecycle.test.sh", "R16.AC3"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R16.AC3)"
      covers: ["R16.AC3"]
    - command: ["bash", "tests/lifecycle.test.sh", "R18.AC1"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R18.AC1)"
      covers: ["R18.AC1"]
    - command: ["bash", "tests/lifecycle.test.sh", "R18.AC2"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R18.AC2)"
      covers: ["R18.AC2"]
    - command: ["sh", "-c", "f=references/running.md; grep -qF '| `gen_ai.client.token.usage` | metric |' \"$f\" && grep -qF '| `gen_ai.client.operation.duration` | metric |' \"$f\" && echo catalog-names-the-histograms-of-the-responses"]
      expect_output: "catalog-names-the-histograms-of-the-responses"
      covers: ["C11"]
  - Notes: `response_metrics(records, cost)` builds, from the records named `gen_ai.chat` of a batch, four observations of `gen_ai.client.token.usage` and one of `gen_ai.client.operation.duration` per record, with the attributes and bounds of the design, through E's `histogram_metric`, unchanged; the attributes of an observation are built as `_point_attributes` builds them (cleaned), and a token observation's list gets the item `{"key": "gen_ai.token.type", "value": {"stringValue": <literal>}}` appended without the cleaner, whose rule of secret names would redact it and merge the four series (design, after task 18 was blocked); the export posts them to `/v1/metrics` after the batch's request to `/v1/traces`, and saves the entry, the tree and `series` after every 2xx; no observation, no request. Two catalog rows: `metric`, the export cycle of `bin/telemetry.py`, from the session files, none: a metric has no trace. Checks, each on a pi session of the scratch `HOME`:
    - `R15.AC1`: one response, `input` 4, `output` 196, `cacheRead` 1305, `cacheWrite` 5824: type `input` count 1 sum 7133, type `output` count 1 sum 196.
    - `R15.AC2`: the same response: type `cache_read` sum 1305, type `cache_creation` sum 5824, count 1 each.
    - `R15.AC3`: the same response, agent `t-spec`, after `Item A: start`: `gen_ai.operation.name` `chat`, `gen_ai.provider.name` `pi`, its model, `t-spec`, `A`; a second session whose prompt names no item: no `factory.item.id`; no point has `gen_ai.conversation.id` or `gen_ai.response.id`.
    - `R15.AC4`: unit `{token}`, `aggregationTemporality` 1, `explicitBounds` the literal list; 196 in the bucket the test computes (index 4: above 64, up to 256).
    - `R16.AC1`: `durationMs` 2500: count 1 sum 2.5; two responses of 2500 and 500 of one agent, model and item: one point, count 2, sum 3.0.
    - `R16.AC2`: the response of 2500 ms of `t-spec` on `A`: `chat`, `pi`, its model, `t-spec`, `A`.
    - `R16.AC3`: unit `s`, temporality 1, the literal bounds; 2.5 in the bucket above 1.28 and up to 2.56.
    - `R18.AC1`: two responses, `--once`, `--once`: type `output` count 2 in the first run, no point in the second; in a new scratch factory, the mock's answer `503`, `--once`, then `200`, `--once`: the second run's point of type `output` has count 2 and the sum of the two. The metrics request alone failing, in a third scratch factory: the answer `200 1500`, `--once` in the background; as soon as its `/v1/traces` request is in `requests.jsonl` (polled, 10 s limit), the answer becomes `503`; the run exits 1 and its `/v1/metrics` request was answered 503; then `200` and `--once`: over all `/v1/metrics` requests answered 200, type `output` has count 2 and the sum of the two (code that saves the entry after the spans alone loses these points). A held Claude Code response, in a fourth: a file of two responses whose second is the last line, its modification time recent, so it is held at the first `--once`; a prompt appended; `--once`: over both runs, type `output` has count 2 and the sum of the two responses' output tokens.
    - `R18.AC2`: spool records only (one `--emit` log), no session file: `--once` sends no point of the three metrics.
  - Proofs run when written: the nine steps printed `FAIL  unknown criterion: <id>`; the catalog step printed nothing and exited 1.
- [x] 19. Sum the cost that pi records with each response
  - Requirements: `R17.AC1`, `R17.AC2`, `R17.AC3`, `R17.AC4`, `NFR9`, `C11`
  - Design: Architecture ("Revision of item F: the metrics of the responses": The observations, `sum_metric` and `value_key`), Testability Matrix (rows `R17.AC1` to `R17.AC4`)
  - Verification:
    - command: ["bash", "tests/lifecycle.test.sh", "R17.AC1"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R17.AC1)"
      covers: ["R17.AC1"]
    - command: ["bash", "tests/lifecycle.test.sh", "R17.AC2"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R17.AC2)"
      covers: ["R17.AC2", "NFR9"]
    - command: ["bash", "tests/lifecycle.test.sh", "R17.AC3"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R17.AC3)"
      covers: ["R17.AC3"]
    - command: ["bash", "tests/lifecycle.test.sh", "R17.AC4"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R17.AC4)"
      covers: ["R17.AC4"]
    - command: ["sh", "-c", "f=references/running.md; grep -qF '| `factory.cost.usd` | metric |' \"$f\" && echo catalog-names-the-cost"]
      expect_output: "catalog-names-the-cost"
      covers: ["C11"]
  - Notes: one observation of `factory.cost.usd` per `gen_ai.chat` record that has `factory.cost.estimated_usd`, 0 when that number is below 0; `sum_metric(name, unit, observations, value_key="asInt")` gains its parameter, and the cost passes `"asDouble"` with the `float` of the `Decimal` sum; the callers of `script-event-hooks` keep the default. The catalog row: `factory.cost.usd`, `metric`, the export cycle of `bin/telemetry.py`, from the session files, none. Checks:
    - `R17.AC1`: two pi responses of one agent, model and item, `usage.cost.total` 0.033317 and 0.010000: one point, `asDouble` 0.043317 to 6 places.
    - `R17.AC2`: those responses of `t-spec` on `A`: `pi`, their model, `t-spec`, `A`.
    - `R17.AC3`: the metric is a `sum` with `isMonotonic` true, `aggregationTemporality` 1 and unit `{USD}`.
    - `R17.AC4`: a Claude Code file of two responses, no `cost-state` line, not ended: `--once` sends points of `gen_ai.client.token.usage` and none of `factory.cost.usd`.
  - Proofs run when written: the four steps printed `FAIL  unknown criterion: <id>`; the catalog step printed nothing and exited 1.
- [x] 20. Add the recorded cost of a Claude Code session once its session file has ended
  - Requirements: `R17.AC5`, `R17.AC6`, `R17.AC7`, `R17.AC8`, `NFR9`
  - Design: Architecture ("Revision of item F: the metrics of the responses": The recorded cost of a Claude Code session), Failure Modes And Tradeoffs, Testability Matrix (rows `R17.AC5` to `R17.AC8`)
  - Verification:
    - command: ["bash", "tests/lifecycle.test.sh", "R17.AC5"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R17.AC5)"
      covers: ["R17.AC5"]
    - command: ["bash", "tests/lifecycle.test.sh", "R17.AC6"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R17.AC6)"
      covers: ["R17.AC6", "NFR9"]
    - command: ["bash", "tests/lifecycle.test.sh", "R17.AC7"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R17.AC7)"
      covers: ["R17.AC7"]
      timeout: 5m
    - command: ["bash", "tests/lifecycle.test.sh", "R17.AC8"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R17.AC8)"
      covers: ["R17.AC8"]
  - Notes: the reader sets `cost` at each `cost-state` line from `totalCostUSD` read with `_number` (`str()` of an `int` or a finite `Decimal`, `null` for anything else); `cost_added` is `"0"` when absent; a Claude Code file whose `cost` is above `cost_added` counts as having something open; the closing pass adds one observation `Decimal(cost) − Decimal(cost_added)` with `anthropic`, the file's agent and the item of `last` when it is an item, start and end the file's `time`, and saves `cost_added` = `cost` with the entry; with no record to send it posts the point alone. Checks, on Claude Code files of the scratch `CLAUDE_CONFIG_DIR`:
    - `R17.AC5`: a file of `t-impl` with two responses and `cost-state` lines 0.5 then 1.25: `--once` gives no point of `factory.cost.usd`; a second file of `t-impl` whose first line is later: the next `--once` gives one point of 1.25 (6 places); an ended pi file adds no point beyond those of its responses; a file whose sessions were delivered, then a `cost-state` line 0.8 appended and a later file of its agent that holds only a prompt line: `--once` gives one point of 0.8 and no span of the first file.
    - `R17.AC6`: the file of `R17.AC5` after `Item C: start`: the point has `anthropic`, `t-impl`, `C` and no `gen_ai.request.model`; an ended file whose responses are in the trace of the round: no `factory.item.id`.
    - `R17.AC7`: after the point of 1.25, a prompt, a response and `cost-state` 2.0 appended and a third file of `t-impl`: `--once` gives one point of 0.75; a further `--once` and a `--final` give no cost point for that file; the same sequence in a new scratch factory with `--daemon --interval 0.2`: wait for the cost point 1.25 at the mock (polled, 10 s limit, the check fails at the limit), `--stop`, append the lines and the third file, `--daemon` again, wait for the cost point 0.75 the same way, `--stop`; then exactly two cost points were received, 1.25 and 0.75. Each daemon's pid joins `BG_PIDS`.
    - `R17.AC8`: two ended files, one with no `cost-state` line and one whose last has `"totalCostUSD": "n/a"`: `--once` exits 0, sends their `gen_ai.chat` spans and points of `gen_ai.client.token.usage`, and no point of `factory.cost.usd`.
  - Proofs run when written: the four steps printed `FAIL  unknown criterion: <id>`.
- [x] 21. The file of `otel-docs-and-integration-tests` that the revision reaches and task 11 does not run passes
  - Requirements: `C11`
  - Design: Architecture ("What the revision changes for the checks of other features", revision of item F), Verification Plan
  - Verification:
    - command: ["bash", "tests/formats.test.sh"]
      expect_output: " passed, 0 failed"
      covers: ["C11"]
      timeout: 10m
  - Notes: no new code is expected. The other files whose checks read what the export cycle sends are the steps of task 11, which `walden verify` runs again after this task, so they run once: `tests/lifecycle.test.sh` whole under `PATH=/usr/bin:/bin:/usr/sbin:/sbin` (its closing line, whatever the count), `tests/lint.sh`, `tests/telemetry.test.sh`, `tests/hooks.test.sh` (the `sum_metric` of `script-event-hooks` keeps its old default), `tests/sessions.test.sh` (its checks select requests by path and count them only to say that a run sent nothing or something more) and `tests/telemetry-round.test.sh` (its `R6.AC7` asks for a subset of the gauges, its `R6.AC9` for a catalog row of every name a round receives). This task adds `tests/formats.test.sh`, which prints `<n> passed, 0 failed` only when no check failed. The whole `tests/run.sh` is not a proof of this feature: the round runs it once, at integration.
  - Proofs run when written: see the board of the item.

- [x] 22. Give each `item.phase` span the attribute `factory.item.id`
  - Requirements: `R4.AC9`
  - Design: Architecture ("The transition log", revision `item-id-records`), Verification Plan (revision `item-id-records`), Testability Matrix (row `R4.AC9`, its gap line), Shared files
  - Verification:
    - command: ["bash", "tests/lifecycle.test.sh", "R4.AC9"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R4.AC9)"
      covers: ["R4.AC9"]
      timeout: 2m
  - Notes: in `record_transitions`, `"factory.item.id": i` in the `attrs` of the span record, beside `factory.item.phase`, `factory.item.next_phase` and `factory.item.phase.entry_seen`. Check `c_R4_AC9`, built like `c_R4_AC2`: item `A` in `spec (requirements)`; a sample; the Phase cell of `A` changed to `round 0 (design)`; a sample; `--once`. The one received `item.phase` span has the attribute `factory.item.id` = `A`, and its `traceId` is the trace of item `A` that the test computes with `hashlib` from the formulas of `otel-core-and-exporter` ("Identifiers"). The check's names end with `(factory-metrics-and-lifecycle R4.AC9)`.

- [x] 23. Name, at the first close, each Claude Code agent whose session is still open
  - Requirements: `R19.AC1`, `R19.AC2`, `R19.AC3`, `R19.AC4`, `R19.AC6`, `NFR10`, `C12`
  - Design: Architecture ("Revision `close-session-costs`: the close names the sessions whose cost is not in its export": Where, The Claude Code agents, The open sessions, The lines), Options Considered (16 to 18), Failure Modes And Tradeoffs (revision `close-session-costs`), Verification Plan (revision `close-session-costs`), Testability Matrix (rows `R19.AC1` to `R19.AC4`, `R19.AC6`, gap line `R19`)
  - Verification:
    - command: ["bash", "tests/lifecycle.test.sh", "R19.AC1"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R19.AC1)"
      covers: ["R19.AC1", "C12"]
      timeout: 2m
    - command: ["bash", "tests/lifecycle.test.sh", "R19.AC2"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R19.AC2)"
      covers: ["R19.AC2"]
      timeout: 2m
    - command: ["bash", "tests/lifecycle.test.sh", "R19.AC3"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R19.AC3)"
      covers: ["R19.AC3", "C12"]
      timeout: 2m
    - command: ["bash", "tests/lifecycle.test.sh", "R19.AC4"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R19.AC4)"
      covers: ["R19.AC4"]
      timeout: 2m
    - command: ["bash", "tests/lifecycle.test.sh", "R19.AC6"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R19.AC6)"
      covers: ["R19.AC6", "NFR10"]
      timeout: 2m
  - Notes: in stage 2–3 (`readers-out`, task 26; `setup-out`, task 27), `internal/closing` (`factory-close#R6.AC6`) implements this check, printing one line per running Claude Code agent with an open session: `close: <name> has a Claude Code session still open: its cost reaches the export after the agent is stopped (bin/factory agents remove <name>) and factory close runs again with --remove-merged`. No second call to Herdr is added. Checks, in the settings of the design (Verification Plan):
    - `R19.AC1`: `t-impl` (`claude`, `idle`) and `t-spec` (`claude`, `working`) with open sessions, `t-impl` also with an older file ending with `totalCostUSD` 0; `t-rev` (`claude`, `idle`) whose newest file ends with `totalCostUSD` 0 and an older file with no `cost-state` line; `t-pi` (`pi`, `idle`); the older files' modification times set one hour back with `os.utime`. The error output has exactly one line for `t-impl`, one for `t-spec`, none naming `t-rev` or `t-pi`, and no `Herdr could not be asked` line.
    - `R19.AC2`: after that run, `{"type": "cost-state", "totalCostUSD": 0.75}` appended to `t-impl`'s open session, the stand-in no longer lists `t-impl` (`state/panes.tsv` still records it), and a second run with `--remove-merged`: the line of `t-spec`, none naming `t-impl`.
    - `R19.AC3`: the two runs of `R19.AC2`: no `factory.cost.usd` point of `t-impl` in the requests of the first run; one of 0.75 with `agent.name` `t-impl` in those logged after it (counted from the mock's request count then).
    - `R19.AC4`: the setting of `R19.AC1` with no endpoint: no line naming `t-impl` or `t-spec`; contrast, the same setting with the endpoint has them.
    - `R19.AC6`: the runs of `R19.AC1` and `R19.AC2`: `$SCRATCH/herdr-calls` holds calls, and none starts with `agent prompt`.
    - `R19.AC2`, `R19.AC3` and `R19.AC6` hold on today's code apart from their markers (gap line `R19`); `R19.AC2`'s line of `t-spec` fails today.

- [x] 24. Say when Herdr cannot be asked, and keep the exit status of the close
  - Requirements: `R19.AC5`, `R19.AC7`, `NFR10`
  - Design: Architecture (same section: "Herdr cannot be asked", "The lines"), Testability Matrix (rows `R19.AC5`, `R19.AC7`)
  - Verification:
    - command: ["bash", "tests/lifecycle.test.sh", "R19.AC5"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R19.AC5)"
      covers: ["R19.AC5"]
      timeout: 2m
    - command: ["bash", "tests/lifecycle.test.sh", "R19.AC7"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R19.AC7)"
      covers: ["R19.AC7", "NFR10"]
      timeout: 2m
  - Notes: in `name_open_sessions`: when `known` is false and a name of `claude_agents()` is in `recorded`, one line `close: Herdr could not be asked which agents run: the cost of sessions still running may be missing from the export`, and nothing more. Checks:
    - `R19.AC5`: the endpoint set, `team.tsv` and `state/panes.tsv` naming `t-impl` (`claude`); one run with `HERDR_ENV` unset, one with a stand-in whose `agent list` exits 1: each prints that line exactly once. Contrast: `team.tsv` naming `t-impl` as `pi`: no such line.
    - `R19.AC7`: the runs of `R19.AC1`, `R19.AC2` and `R19.AC5`: each exits 0.

- [x] 25. Say it next to the close steps of the guide and in the help of `bin/factory close`
  - Requirements: `R19.AC8`, `C12`
  - Design: Architecture (same section: "What the guide and `--help` say"), Testability Matrix (row `R19.AC8`)
  - Verification:
    - command: ["bash", "tests/lifecycle.test.sh", "R19.AC8"]
      expect_output: "ok    criterion holds (factory-metrics-and-lifecycle R19.AC8)"
      covers: ["R19.AC8", "C12"]
      timeout: 2m
  - Notes: in step 6 of "When the round is over" of `SKILL.md`, one sentence names `bin/factory close`, `still open`, `the export of the second run`, and `bin/factory agents remove`; and `$F/bin/factory close --help` (`factory-close#R7.AC1`) exits 0 naming `open Claude Code sessions` and `reaches the export of the second run`.

- [x] 26. Switch telemetry sampler, daemon, `SKILL.md` step 6, and `tests/lifecycle.test.sh` to `bin/factory status` and `bin/factory close` (revision `readers-out`, updated in `setup-out`)
  - Requirements: `R1.AC3`, `R2.AC1`, `R2.AC4`, `R2.AC6`, `R2.AC7`, `R2.AC8`, `R2.AC9`, `R3.AC1`, `R3.AC3`, `R3.AC4`, `R3.AC6`, `R3.AC8`, `R3.AC9`, `R3.AC10`, `R3.AC11`, `R6.AC6`, `R6.AC7`, `R9.AC4`, `R11.AC1`, `R11.AC2`, `R11.AC3`, `R11.AC4`, `R19.AC1`, `R19.AC2`, `R19.AC3`, `R19.AC4`, `R19.AC5`, `R19.AC6`, `R19.AC7`, `R19.AC8`, `C3`, `C4`, `C5`, `C12`
  - Design: Architecture (revision `readers-out`, "Running `bin/factory status`", "`bin/factory status`", "Revision `close-session-costs`", "Tests"), Verification Plan, Testability Matrix (`R1.AC3`, `R2.AC1`, `R2.AC4`, `R2.AC6`–`R2.AC9`, `R3.AC1`, `R3.AC6`, `R3.AC9`–`R3.AC11`, `R6.AC6`–`R6.AC7`, `R11`, `R19`)
  - Notes: Update `scripts/telemetry_sampler.py` (including line 97 `[os.path.join(ROOT, "bin", "factory"), "status", "--json"]`), and update failure messages in `scripts/telemetry.py` and `scripts/telemetry_daemon.py` to name `bin/factory status --json` (`R2.AC8`). Update `SKILL.md` step 6 to name `bin/factory close` (and `bin/factory agents remove` in stage-3 revision `setup-out`, task 27) (`R19.AC8`). Update `tests/lifecycle.test.sh`: populate `board/events.jsonl` via `bin/factory` (with git worktrees and orchestrator pane for non-`preparation` `assign` steps) wherever `bin/factory status --json` reads items or questions (including `R2.AC1`, `R2.AC4`, `R3.AC1`, `R3.AC3`, `R3.AC4`, `R3.AC6`, `R3.AC9`, `R3.AC10`, `R3.AC11`), update `timed_finding()` (`R6.AC6`, `R6.AC7`) to use `stub_status slow` on `bin/factory`, use the two-sample split for `R3.AC1` (real `bin/factory` for `spec`/`round 0` + stand-in JSON `waiting` for `other`), stub `bin/factory` for `R2.AC6`–`R2.AC9` and `R9.AC4`, invoke `bin/factory status` for `R1.AC3`/`R11`, and invoke `bin/factory close` for `R19` (checking `open Claude Code sessions` and `reaches the export of the second run` in `bin/factory close --help` for `R19.AC8`). Task 10 replaces `bash tests/run.sh status` with the five `factory-status` Go tests.
  - Verification:
    - command: ["sh", "-c", "if grep -nE '(status|close)\\.py' scripts/telemetry_sampler.py scripts/telemetry.py scripts/telemetry_daemon.py tests/lifecycle.test.sh; then exit 1; fi; echo 'telemetry runtime and lifecycle.test.sh use bin/factory'"]
      expect_output: "telemetry runtime and lifecycle.test.sh use bin/factory"
      covers: ["C3", "C4", "C12"]
    - command: ["sh", "-c", "python3 -B -c 'import sys; items=[l for l in open(sys.argv[1], encoding=\"utf-8\").read().splitlines() if l.startswith(\"6. Close the round.\")]; needles=(\"bin/factory close\",\"still open\",\"the export of the second run\",\"bin/factory agents remove\"); ok=len(items)==1 and any(all(n in s for n in needles) for i in items for s in i.split(\". \")); print(\"skill-step-6-uses-factory-close\" if ok else \"missing\")' SKILL.md | grep -qx 'skill-step-6-uses-factory-close' && echo skill-step-6-uses-factory-close"]
      expect_output: "skill-step-6-uses-factory-close"
      covers: ["R19.AC8", "C12"]
    - command: ["bash", "tests/lifecycle.test.sh", "R1.AC3", "R2.AC1", "R2.AC4", "R2.AC6", "R2.AC7", "R2.AC8", "R2.AC9", "R3.AC1", "R3.AC3", "R3.AC4", "R3.AC6", "R3.AC8", "R3.AC9", "R3.AC10", "R3.AC11", "R6.AC6", "R6.AC7", "R9.AC4", "R11.AC1", "R11.AC2", "R11.AC3", "R11.AC4", "R19.AC1", "R19.AC2", "R19.AC3", "R19.AC4", "R19.AC5", "R19.AC6", "R19.AC7", "R19.AC8"]
      expect_output: " passed, 0 failed"
      covers: ["R1.AC3", "R2.AC1", "R2.AC4", "R2.AC6", "R2.AC7", "R2.AC8", "R2.AC9", "R3.AC1", "R3.AC3", "R3.AC4", "R3.AC6", "R3.AC8", "R3.AC9", "R3.AC10", "R3.AC11", "R6.AC6", "R6.AC7", "R9.AC4", "R11.AC1", "R11.AC2", "R11.AC3", "R11.AC4", "R19.AC1", "R19.AC2", "R19.AC3", "R19.AC4", "R19.AC5", "R19.AC6", "R19.AC7", "R19.AC8"]
      timeout: 15m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R4_AC4_TelemetryLagLine$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R4_AC4_TelemetryLagLine"
      covers: ["R11.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R4_AC5_TelemetryDisabled$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R4_AC5_TelemetryDisabled"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R4_AC6_TelemetryMalformedReadOnly$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R4_AC6_TelemetryMalformedReadOnly"
      covers: ["R11.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R4_AC7_JSONNoTelemetryKey$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R4_AC7_JSONNoTelemetryKey"
      covers: ["R11.AC2", "C5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R1_AC8_ReadOnlyNoLock$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R1_AC8_ReadOnlyNoLock"
      covers: ["R11.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC6_OpenClaudeSessionsSingleHerdrReadOnly$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC6_OpenClaudeSessionsSingleHerdrReadOnly"
      covers: ["R19.AC1", "R19.AC2", "R19.AC4", "R19.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC7_HerdrUnreachableClaudeWarningStillRunsFinal$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC7_HerdrUnreachableClaudeWarningStillRunsFinal"
      covers: ["R19.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC8_FinalExportBoundedKillsProcessGroup$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC8_FinalExportBoundedKillsProcessGroup"
      covers: ["R19.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC9_FinalExportFailuresIsolateStdoutAndExitZero$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC9_FinalExportFailuresIsolateStdoutAndExitZero"
      covers: ["R19.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R7_AC1_HelpAndOpenSessionNote$", "./internal/cli"]
      expect_output: "--- PASS: TestClose_R7_AC1_HelpAndOpenSessionNote"
      covers: ["R19.AC8"]

- [x] 27. Switch `SKILL.md` step 6 and `tests/lifecycle.test.sh` to `bin/factory agents` and `bin/factory init` (revision `setup-out`)
  - Requirements: `R1.AC2`, `R10.AC1`, `R10.AC2`, `R10.AC3`, `R10.AC4`, `R10.AC5`, `R19.AC1`, `R19.AC2`, `R19.AC3`, `R19.AC4`, `R19.AC5`, `R19.AC6`, `R19.AC7`, `R19.AC8`, `NFR2`, `NFR3`, `C3`, `C4`, `C12`
  - Design: Architecture (revision `setup-out`, "`bin/factory agents up`", "Tests"), Verification Plan, Testability Matrix (`R1.AC2`, `R10.AC1`–`R10.AC5`, `R19.AC8`), Shared files
  - Notes: Complete after `factory-close` task 8 (so `bin/factory close` prints `bin/factory agents remove <name>`) and `otel-docs-and-integration-tests` task 14 (for updated `tests/lib.sh`). Update `SKILL.md` step 6 ("6. Close the round.", line 148, which contains `bin/agents.py remove` twice — update both occurrences to `bin/factory agents remove`, leaving the Scripts table removal for `otel-docs-and-integration-tests` task 15). Update `tests/lifecycle.test.sh`: repoint the `ag` helper (`:1432,1510`) to `"$F/bin/factory" agents`, add `kinds` to `R10.AC5`, repoint `R19`'s product creation (`:2608`) to `"$F/bin/factory" init --new-product "$P" --skill "$SKILL"`, update `R19.AC1` expected stderr (`:2638`) to `bin/factory agents remove`, and update `R19.AC8` `SKILL.md` check (`:2735,2739`) to `bin/factory agents remove`. Task 26's `SKILL.md` step 6 check is updated in lockstep to `bin/factory agents remove`.
  - Verification:
    - command: ["sh", "-c", "if grep -nE 'agents\\.py|factory-init\\.sh' tests/lifecycle.test.sh; then exit 1; fi; echo 'lifecycle.test.sh uses bin/factory agents and bin/factory init'"]
      expect_output: "lifecycle.test.sh uses bin/factory agents and bin/factory init"
      covers: ["C3", "C4", "C12"]
    - command: ["sh", "-c", "python3 -B -c 'import sys; items=[l for l in open(sys.argv[1], encoding=\"utf-8\").read().splitlines() if l.startswith(\"6. Close the round.\")]; needles=(\"bin/factory close\",\"still open\",\"the export of the second run\",\"bin/factory agents remove\"); ok=len(items)==1 and any(all(n in s for n in needles) for i in items for s in i.split(\". \")); print(\"skill-step-6-uses-factory-agents\" if ok else \"missing\")' SKILL.md | grep -qx 'skill-step-6-uses-factory-agents' && echo skill-step-6-uses-factory-agents"]
      expect_output: "skill-step-6-uses-factory-agents"
      covers: ["R19.AC8", "C12"]
    - command: ["bash", "tests/lifecycle.test.sh", "R1.AC2", "R10.AC1", "R10.AC2", "R10.AC3", "R10.AC4", "R10.AC5", "R19.AC1", "R19.AC2", "R19.AC3", "R19.AC4", "R19.AC5", "R19.AC6", "R19.AC7", "R19.AC8"]
      expect_output: " passed, 0 failed"
      covers: ["R1.AC2", "R10.AC1", "R10.AC2", "R10.AC3", "R10.AC4", "R10.AC5", "R19.AC1", "R19.AC2", "R19.AC3", "R19.AC4", "R19.AC5", "R19.AC6", "R19.AC7", "R19.AC8", "NFR2", "NFR3"]
      timeout: 15m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R6_AC1_DisabledTelemetryIsNoOp$", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R6_AC1_DisabledTelemetryIsNoOp"
      covers: ["R1.AC2", "NFR2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R6_AC7_UpStartsTelemetryDaemon$", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R6_AC7_UpStartsTelemetryDaemon"
      covers: ["R10.AC1", "R10.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R6_AC8_OnlyLiveUpStartsDaemon$", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R6_AC8_OnlyLiveUpStartsDaemon"
      covers: ["R10.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R6_AC9_DaemonFailureIsolationAndTimeoutKill$", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R6_AC9_DaemonFailureIsolationAndTimeoutKill"
      covers: ["R10.AC3", "R10.AC4", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC6_OpenClaudeSessionsSingleHerdrReadOnly$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC6_OpenClaudeSessionsSingleHerdrReadOnly"
      covers: ["R19.AC1", "R19.AC2", "R19.AC4", "R19.AC6"]
