---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-04T12:39:12Z
last_modified: 2026-12-04T13:00:03Z
approved_fingerprint: sha256:1059fd85830c3f110ae4d66f637b1b46b7022c47c0e8245c94446c1c7f442b29
source_design_approved_at: 2026-12-04T11:58:12Z
source_design_fingerprint: sha256:2fa56378d22f36cef2f49de896fef847435ae5ce903a428d6148686433451241
---

# Implementation Plan

Conventions of every task below:

- **Files.** Two new files: `scripts/telemetry-hook.sh` (executable, `#!/usr/bin/env bash`; run directly it prints that it is sourced, not run, and exits 2) and `tests/hooks.test.sh`. Changed files: `scripts/telemetry.py` (the internal modes `--now` and `--emit`, kept out of the usage), `scripts/with-lock.sh`, `scripts/approve.sh`, `scripts/preflight-delivery.sh`, `scripts/notify.sh`, `scripts/agents.py`, `scripts/close.py` and `tests/lib.sh`. No other file. The tree holds the implementation of `otel-core-and-exporter` (`scripts/telemetry.py`, `tests/mock-collector.py`) before task 1 starts (`C1`). `tests/lint.sh` runs `bash -n` and `shellcheck` on the new shell files and compiles the Python scripts, so they stay clean at every task.
- **Running one criterion.** `bash tests/hooks.test.sh` runs every check. `bash tests/hooks.test.sh <criterion> ...`, such as `R3.AC5`, runs only the checks of the criteria it names. A name that is not one of the 64 criteria of the test prints a `FAIL` line and makes the file exit 1, so a misspelt selector cannot pass. Each criterion's checks live in one function that makes its own scratch factory, stand-ins, mock collectors and spool, so it runs alone and in any order. The frame of `tests/telemetry.test.sh` (`begin`, `end_crit`, `start_mock`, `q`, the selector) is the model; the file does not source that test.
- **The line a proof matches.** Every check of a criterion ends its name with the marker `(script-event-hooks <criterion>)`. The function of a criterion ends with `ok    criterion holds (script-event-hooks <criterion>)` only when at least one check ran since its start and none failed, and with `FAIL  criterion holds (...)` otherwise. A proof matches that `ok` line, so a missing function, a function without checks, a skipped criterion or a failed check cannot pass. `R2.AC1)` is not a substring of `R2.AC10)`: the closing parenthesis is part of the marker.
- **The whole file.** Run with no argument, the file ends with one more check, `every criterion of script-event-hooks holds (64)`, which passes only when the closing `ok` line of each of the 64 criteria, listed literally in the test from `requirements.md` (every criterion but `R1.AC3`), was printed in this run. The end-to-end proof (task 10) matches it. `R1.AC3` is proven by the existing test files of the hooked scripts (task 10).
- **Environment of every check.** `tests/lib.sh` unsets, when it loads, `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_EXPORTER_OTLP_HEADERS`, `OTEL_EXPORTER_OTLP_COMPRESSION`, `OTEL_EXPORTER_OTLP_TIMEOUT`, `OTEL_SERVICE_NAME`, `OTEL_RESOURCE_ATTRIBUTES`, `OTEL_SDK_DISABLED` and `FACTORY_OTEL_CAPTURE` (task 1 writes it; task 10 proves it). `tests/hooks.test.sh` also unsets every other `OTEL_*` and the proxy variables, sets `no_proxy` and `NO_PROXY` to `127.0.0.1` and `PYTHONDONTWRITEBYTECODE=1`, as `tests/telemetry.test.sh` does. Every check sets or unsets `HERDR_ENV` itself: the person who runs the tests can be inside Herdr.
- **Telemetry on and off.** A check enables telemetry with a line `OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:<port>"` in the scratch `factory.env` or the variable on the command line of the script, with the port of a mock collector of `tests/mock-collector.py`. `FACTORY_OTEL_CAPTURE=full` is set only where a check names it. A check reads the spool, `$F/state/telemetry/events.jsonl`, as JSON lines, and reads what a backend receives by running `$F/bin/telemetry.py --once` with the endpoint of its mock and then the mock's `requests.jsonl`.
- **Stand-ins,** first in `PATH`: `walden` as `tests/approve.test.sh` and `tests/preflight.test.sh` write it; the Herdr of `tests/agents.test.sh`, copied, with a switch (a file or a variable) that makes `agent start` always fail; and `herdr`, `osascript` and `notify-send` for `bin/notify.sh`, each made to succeed or fail by the check. A check of `bin/notify.sh` copies `$SKILL/scripts/notify.sh` over the replacement that `new_factory` writes. No check reaches a real Herdr, notifies the person who runs it, or sends anything but to `127.0.0.1`.
- **Expected values.** Literals of the requirements and of this plan: names, markers, exit statuses, counts. Times read by the test's own clock (`python3 -B -c 'import time; print("%.6f" % time.time())'`) just before and just after a call. Commits read by the test with `git -C <worktree> rev-parse HEAD` before the call. Trace identifiers computed by the test with `hashlib.sha256` from the formulas of `otel-core-and-exporter` ("Identifiers"): `round_id` is the first 16 hex characters of the hash of `"walden-agentic-factory/round\0" + <real path of the factory> + "\0" + <ROUND>`, and the `trace_id` the first 32 of `"trace\0" + round_id` (the round) or `"trace\0" + round_id + "\0" + <item>` (an item). Nothing imports a script, and every Python run of the tests uses `-B`.
- **Negative checks.** A check that something is not written, not sent or not run has a contrast in the same function: the run that does write, send or run it, so the check cannot pass on a script that never writes.
- **Comparing with a disabled run.** Where a criterion compares a run with the same run while telemetry is disabled (`R2.AC5`, `R2.AC6`, `R9.AC7`), both runs start from the same files at the same paths: the check saves the folders the script changes with `cp -Rp` before the disabled run and puts them back before the other. The output of several scripts holds the paths of the factory and of the product, so a second factory made alike would not do.
- **Waiting and background processes.** No fixed sleep but the commands under test. A check polls for a file with a limit (`wait_for` of `tests/lib.sh`, or a loop of `sleep 0.05` up to 10 seconds). Every process a check starts in the background, holders of a lock, mock collectors, daemons and stand-ins, goes into `BG_PIDS` as soon as its pid is known.
- **Read-only.** Every check works in the scratch folder of `tests/lib.sh` under `$TMPDIR` and writes nothing in the repository, so `walden verify` can run every proof again.
- **Timing.** Four criteria state a time bound, each decided by one run: `R2.AC11` (the span inside the test's two clock readings, 10 ms allowed), `R3.AC5` (`wait_ms` of at least 1500 behind a holder that keeps the resource 2 seconds), `R3.AC6` (`hold_ms` of at least 500 for a command that sleeps 0.5 seconds), and `R9.AC8` (under 6 seconds for a bound of 5.5, where the run takes 0.06 to 0.16 seconds disabled, three runs measured when this plan was written). The first three compare with the test's own clock around the call, so a loaded machine makes both sides longer. They and `R2.AC3` (200 calls from 8 writers) are sensitive to a loaded machine: run them where the full suites are serialised. The proofs carry no lock.
- **Test-first.** The implementer writes the checks of a task, sees them fail on the code as it is, then writes the code. When this plan was written, every proof below was run on the code of the worktree: the proofs of tasks 1 to 9 failed because `tests/hooks.test.sh` does not exist yet (`bash: tests/hooks.test.sh: No such file or directory`, exit 127); the proof of `tests/lib.sh` in task 10 failed because the file unsets nothing yet; the two runs of `tests/run.sh` failed because they printed no line of the hooks test. Three steps of task 10 hold today: the run of the existing test files (`R1.AC3`, a guard that must keep holding) and the two guards on the tree after the runs; their task fails through the other steps. The form of every proof was checked too, on a copy of the tree with a frame of `tests/hooks.test.sh` whose checks were placeholders and a `tests/lib.sh` that unsets the variables: each proof passed there, the two runs of `tests/run.sh` included.

- [x] 1. Write a `lock.run` span for each run of `bin/with-lock.sh` that took its lock
  - Requirements: `R2.AC2`, `R3.AC1`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC7`, `R3.AC11`, `R3.AC14`, `NFR4`, `NFR6`
  - Design: Architecture ("Enabled or not, without a process", "The writer", `bin/with-lock.sh` steps 1, 2, 4 and 5, `with_lock_span`, "Tests"), Verification Plan
  - Verification:
    - command: ["bash", "tests/hooks.test.sh", "R2.AC2"]
      expect_output: "ok    criterion holds (script-event-hooks R2.AC2)"
      covers: ["R2.AC2"]
    - command: ["bash", "tests/hooks.test.sh", "R3.AC1"]
      expect_output: "ok    criterion holds (script-event-hooks R3.AC1)"
      covers: ["R3.AC1", "NFR4"]
    - command: ["bash", "tests/hooks.test.sh", "R3.AC2"]
      expect_output: "ok    criterion holds (script-event-hooks R3.AC2)"
      covers: ["R3.AC2"]
    - command: ["bash", "tests/hooks.test.sh", "R3.AC3"]
      expect_output: "ok    criterion holds (script-event-hooks R3.AC3)"
      covers: ["R3.AC3"]
    - command: ["bash", "tests/hooks.test.sh", "R3.AC4"]
      expect_output: "ok    criterion holds (script-event-hooks R3.AC4)"
      covers: ["R3.AC4"]
    - command: ["bash", "tests/hooks.test.sh", "R3.AC7"]
      expect_output: "ok    criterion holds (script-event-hooks R3.AC7)"
      covers: ["R3.AC7"]
    - command: ["bash", "tests/hooks.test.sh", "R3.AC11"]
      expect_output: "ok    criterion holds (script-event-hooks R3.AC11)"
      covers: ["R3.AC11", "NFR6"]
    - command: ["bash", "tests/hooks.test.sh", "R3.AC14"]
      expect_output: "ok    criterion holds (script-event-hooks R3.AC14)"
      covers: ["R3.AC14"]
  - Notes: the unset of the eight variables in `tests/lib.sh`, near its top. The frame of `tests/hooks.test.sh` (selector, closing helpers, environment, the 64 names). `--now` and `--emit` in `scripts/telemetry.py`, with every field of the design's table, `item-of=` included (its checks come in tasks 2 and 5), the clamp of `end`, the error lines and their exit statuses. `scripts/telemetry-hook.sh` whole: `telemetry_on`, the reading of `factory.env`, `telemetry_source_env`, `telemetry_now`, `telemetry_emit`. In `bin/with-lock.sh`: step 1 (source, `telemetry_on`, the empty `_telemetry_*` names, `telemetry_source_env` in place of the bare `.`), step 2 without the `git rev-parse` and without its `EXIT` trap (task 2), step 4, step 5 and `with_lock_span` with `lock.resource`, `exit_code`, `status`, `timed_out`, `dirty` and `command`. Checks:
    - `R2.AC2`: a factory with no `state/telemetry/`, enabled: `with-lock.sh plain -- true` exits 0; the folder exists; the spool has exactly one line, of `kind` `span` and `name` `lock.run`.
    - `R3.AC1`: `with-lock.sh plain -- true`, then `--once`: the received spans are exactly one, named `lock.run`.
    - `R3.AC2`: that span has `lock.resource` = `plain`.
    - `R3.AC3`: `-- true`, `-- sh -c 'exit 7'` and `--run-timeout 1 -- sleep 30` (its output sent to `/dev/null`, as `tests/with-lock.test.sh` does for its `sleep 10`, so an orphaned `sleep 30` cannot hold the standard output of the proof open): the wrapper exits 0, 7 and 124; the three spans have `exit_code` `{"intValue": "0"}`, `"7"` and `"124"`.
    - `R3.AC4`: those spans have `status.code` 1, 2 and 2.
    - `R3.AC7`: the span of the call stopped by `--run-timeout` has `timed_out` `{"boolValue": true}`; the two others have `false`.
    - `R3.AC11`: `-- echo cmd-marker-5c1e`: with `FACTORY_OTEL_CAPTURE=full` the span has an attribute `command` that holds `cmd-marker-5c1e`; with it unset the span is received and no received request text holds `cmd-marker-5c1e`.
    - `R3.AC14`: `--recover` on a resource that is not dirty (exit 1), `--clear` on a free resource (exit 0), `--bogus -- true` and a call with no command (exit 2): the spool has no `lock.run` line (or does not exist); contrast: `plain -- true` then adds one.

- [x] 2. Time the wait and the hold, and name the worktree, the commit and the item of a `lock.run` span
  - Requirements: `R2.AC3`, `R2.AC10`, `R3.AC5`, `R3.AC6`, `R3.AC8`, `R3.AC9`, `R3.AC10`, `R3.AC12`, `R3.AC13`, `NFR4`
  - Design: Architecture ("The item of a worktree", `bin/with-lock.sh` steps 2 and 3, `with_lock_span`), Failure Modes And Tradeoffs ("Clock steps"), Testability Matrix (`R2.AC3` gap line)
  - Verification:
    - command: ["bash", "tests/hooks.test.sh", "R2.AC3"]
      expect_output: "ok    criterion holds (script-event-hooks R2.AC3)"
      covers: ["R2.AC3", "NFR4"]
    - command: ["bash", "tests/hooks.test.sh", "R2.AC10"]
      expect_output: "ok    criterion holds (script-event-hooks R2.AC10)"
      covers: ["R2.AC10"]
    - command: ["bash", "tests/hooks.test.sh", "R3.AC5"]
      expect_output: "ok    criterion holds (script-event-hooks R3.AC5)"
      covers: ["R3.AC5"]
    - command: ["bash", "tests/hooks.test.sh", "R3.AC6"]
      expect_output: "ok    criterion holds (script-event-hooks R3.AC6)"
      covers: ["R3.AC6"]
    - command: ["bash", "tests/hooks.test.sh", "R3.AC8"]
      expect_output: "ok    criterion holds (script-event-hooks R3.AC8)"
      covers: ["R3.AC8"]
    - command: ["bash", "tests/hooks.test.sh", "R3.AC9"]
      expect_output: "ok    criterion holds (script-event-hooks R3.AC9)"
      covers: ["R3.AC9"]
    - command: ["bash", "tests/hooks.test.sh", "R3.AC10"]
      expect_output: "ok    criterion holds (script-event-hooks R3.AC10)"
      covers: ["R3.AC10"]
    - command: ["bash", "tests/hooks.test.sh", "R3.AC12"]
      expect_output: "ok    criterion holds (script-event-hooks R3.AC12)"
      covers: ["R3.AC12"]
    - command: ["bash", "tests/hooks.test.sh", "R3.AC13"]
      expect_output: "ok    criterion holds (script-event-hooks R3.AC13)"
      covers: ["R3.AC13"]
  - Notes: in `bin/with-lock.sh`, the `git rev-parse --show-toplevel HEAD` of step 2 and its `trap 'with_lock_span $?' EXIT` (the spans of 75 and 76), step 3 (`T1`, the commit of `journal_head` in a variable, the `readonly` list without `_telemetry_timed_out`), and the attributes `wait_ms`, `hold_ms`, `worktree`, `commit_sha` and `item-of=`. Where a check has several spans, it tells them apart by their `command`, in `full` capture. Checks:
    - `R3.AC5`: a holder in the background, `with-lock.sh plain -- sh -c 'while [ ! -e "$S/go" ]; do sleep 0.05; done; sleep 2'`; once `$LOCKS/plain.lock/owner` exists, the test reads its clock, creates `$S/go`, runs `with-lock.sh plain --poll 1 -- true` and reads its clock again: the call's `wait_ms` is at least 1500 and at most the milliseconds between the two readings. A call on a free resource has `wait_ms` lower than its own duration measured the same way.
    - `R3.AC6`: `-- sleep 0.5`: `hold_ms` is at least 500 and at most the call's duration measured by the test.
    - `R3.AC8`: a resource whose `hooks/<resource>.post.sh` is `false`: the span has `dirty` `{"boolValue": true}` and `$LOCKS/<resource>.dirty` exists; a resource whose post hook is `true`: `dirty` `false`, no `.dirty` file.
    - `R3.AC9`: `new_repo repo feat`; a call started in `$WT/sub` (a folder made by the test) has `worktree` = `<factory>/wt/repo/feat` (the exporter of `otel-core-and-exporter` writes `<factory>` for `$F` in every exported text, `R4.AC8` of that feature; only the spool holds `$F`); a call started in `$SCRATCH/outside`, not in git, has no `worktree` attribute.
    - `R3.AC10`: the call in `$WT` has `commit_sha` equal to `git -C "$WT" rev-parse HEAD` read by the test before the call (40 hex characters).
    - `R3.AC12`: a holder keeps `plain` until the test creates a file; `with-lock.sh plain --timeout 1 --poll 1 -- true` exits 75; a resource left dirty by a post hook that fails, then `with-lock.sh <it> -- true` exits 76: the two spans have `exit_code` 75 and 76, `status.code` 2, and no `hold_ms` attribute.
    - `R3.AC13`: `with-lock.sh plain -- sh -c 'echo $$ > "$S/cmd.pid"; exec sleep 30'` in the background; once `cmd.pid` exists, `kill -TERM <its pid> <the wrapper's pid>`; the wrapper exits 143, and its span has `exit_code` 143.
    - `R2.AC10`: a call started in `$SCRATCH/outside`, and one in the worktree of `new_repo other nobody`, which no row of `board/STATUS.md` names: both spans are received with the `traceId` of the round computed by the test.
    - `R2.AC3`: 8 background loops, one per resource `r1` to `r8`, each of 25 calls `with-lock.sh r<n> -- true <a 3000-byte argument>`, with `FACTORY_OTEL_CAPTURE=full`; after all 8 end: the spool has 200 lines, each parses as a JSON object of `kind` `span` and `name` `lock.run`; `--once` exits 0 and the requests hold 200 spans named `lock.run`.

- [x] 3. Write a log for each incident of a lock, in the trace of its run
  - Requirements: `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC4`, `R4.AC5`, `NFR6`
  - Design: Architecture (`bin/with-lock.sh` steps 6 and 7, the log of an incident)
  - Verification:
    - command: ["bash", "tests/hooks.test.sh", "R4.AC1"]
      expect_output: "ok    criterion holds (script-event-hooks R4.AC1)"
      covers: ["R4.AC1"]
    - command: ["bash", "tests/hooks.test.sh", "R4.AC2"]
      expect_output: "ok    criterion holds (script-event-hooks R4.AC2)"
      covers: ["R4.AC2"]
    - command: ["bash", "tests/hooks.test.sh", "R4.AC3"]
      expect_output: "ok    criterion holds (script-event-hooks R4.AC3)"
      covers: ["R4.AC3"]
    - command: ["bash", "tests/hooks.test.sh", "R4.AC4"]
      expect_output: "ok    criterion holds (script-event-hooks R4.AC4)"
      covers: ["R4.AC4", "NFR6"]
    - command: ["bash", "tests/hooks.test.sh", "R4.AC5"]
      expect_output: "ok    criterion holds (script-event-hooks R4.AC5)"
      covers: ["R4.AC5"]
  - Notes: `incident` writes the log after its line; the shell of `--recover` reads the holder's `factory.env` with `telemetry_source_env` when that factory has `bin/telemetry-hook.sh`. The sequence of `R4.AC1` to `R4.AC3`, in one factory, as `tests/with-lock.test.sh` makes such resources: a run of `plain` stopped by `--run-timeout 1` (`timed-out`); a resource `d1` whose pre hook saves a file in `$LOCK_STATE` and whose post hook fails while `$S/fail` exists (`dirty`), then `--recover` (`recover-failed`), then `$S/fail` removed and `--recover` (`recovered`); a resource `d2` whose post hook fails (`dirty`), then `--clear` (`cleared`). Checks:
    - `R4.AC1`: the lines that the sequence added to `$LOCKS/incidents.log`, counted by the test before and after, equal the received logs that have a `lock.incident` attribute (six).
    - `R4.AC2`: those logs carry `lock.incident` `timed-out`, `dirty`, `recover-failed`, `recovered`, `dirty` and `cleared`, with `lock.resource` `plain`, `d1`, `d1`, `d1`, `d2` and `d2`.
    - `R4.AC3`: their `severityText` is `WARN` for `timed-out`, `dirty` and `recover-failed`, and `INFO` for `recovered` and `cleared`.
    - `R4.AC4`: `with-lock.sh plain --run-timeout 1 -- sh -c 'sleep 30' inc-marker-3b7d`, its output sent to `/dev/null` for the same reason as in `R3.AC3`: with `FACTORY_OTEL_CAPTURE=full` its incident log has `lock.incident.detail` holding `inc-marker-3b7d`; with it unset the log is received and no received request text holds `inc-marker-3b7d`.
    - `R4.AC5`: that run, started in `$WT` of `new_repo repo feat` whose row in `board/STATUS.md` gives the item `B`: its incident log has the `spanId` and the `traceId` of the run's `lock.run` span, and that `traceId` is the test's `trace_id` of item `B`.

- [x] 4. Write a `walden.approve` span for each call of `bin/approve.sh` that accepted its arguments
  - Requirements: `R5.AC1`, `R5.AC2`, `R5.AC3`, `R5.AC4`, `R5.AC5`, `R5.AC6`, `R5.AC7`
  - Design: Architecture (`bin/approve.sh`)
  - Verification:
    - command: ["bash", "tests/hooks.test.sh", "R5.AC1"]
      expect_output: "ok    criterion holds (script-event-hooks R5.AC1)"
      covers: ["R5.AC1"]
    - command: ["bash", "tests/hooks.test.sh", "R5.AC2"]
      expect_output: "ok    criterion holds (script-event-hooks R5.AC2)"
      covers: ["R5.AC2"]
    - command: ["bash", "tests/hooks.test.sh", "R5.AC3"]
      expect_output: "ok    criterion holds (script-event-hooks R5.AC3)"
      covers: ["R5.AC3"]
    - command: ["bash", "tests/hooks.test.sh", "R5.AC4"]
      expect_output: "ok    criterion holds (script-event-hooks R5.AC4)"
      covers: ["R5.AC4"]
    - command: ["bash", "tests/hooks.test.sh", "R5.AC5"]
      expect_output: "ok    criterion holds (script-event-hooks R5.AC5)"
      covers: ["R5.AC5"]
    - command: ["bash", "tests/hooks.test.sh", "R5.AC6"]
      expect_output: "ok    criterion holds (script-event-hooks R5.AC6)"
      covers: ["R5.AC6"]
    - command: ["bash", "tests/hooks.test.sh", "R5.AC7"]
      expect_output: "ok    criterion holds (script-event-hooks R5.AC7)"
      covers: ["R5.AC7"]
  - Notes: the factory as `tests/approve.test.sh` makes it: `new_repo repo feat`, a row of `board/STATUS.md` that gives `feat` the item `B`, a board `board/B-feat.md`, the specification of `feat` committed in `$WT`, the stand-in `walden`. Three calls: *approved*, `approve.sh feat requirements "$WT"` with `walden` answering 0 (exit 0); *refused*, `approve.sh feat design "$WT"` whose board's last round 0 line found `0 blocker, 1 major` (exit 1); *unchecked*, `approve.sh feat design "$SCRATCH/outside"`, a folder outside git (exit 2). Checks:
    - `R5.AC1`: the three calls are received as three spans named `walden.approve`, one per call.
    - `R5.AC2`: the refused call's span has `walden.feature` = `feat` and `walden.phase` = `design`.
    - `R5.AC3`: the spans have `exit_code` 0, 1 and 2, and `status.code` 1, 2 and 2.
    - `R5.AC4`: `approve.outcome` `approved`, `refused` and `unchecked`.
    - `R5.AC5`: the refused span's `approve.reason` is `the last round 0 of B found 0 blocker and 1 major`, and equals the text after `REFUSED ` on the first line of that call's standard output that starts with `REFUSED`; the approved span has no `approve.reason`.
    - `R5.AC6`: the approved span has `worktree` = `<factory>/wt/repo/feat` (the exporter of `otel-core-and-exporter` writes `<factory>` for `$F` in every exported text, `R4.AC8` of that feature; only the spool holds `$F`) and `commit_sha` equal to `git -C "$WT" rev-parse HEAD` read by the test before the call; the unchecked span has neither.
    - `R5.AC7`: `approve.sh` with no argument, `approve.sh feat bogus "$WT"` and `approve.sh feat design "$WT" extra` each exit 2, and the spool has no `walden.approve` line; contrast: the approved call then adds one.

- [x] 5. Write a `delivery.preflight` span for each call of `bin/preflight-delivery.sh` that accepted its arguments, and name the item of a worktree
  - Requirements: `R6.AC1`, `R6.AC2`, `R6.AC3`, `R6.AC4`, `R6.AC5`, `R6.AC6`, `R6.AC7`, `R2.AC9`
  - Design: Architecture (`bin/preflight-delivery.sh`, "The item of a worktree")
  - Verification:
    - command: ["bash", "tests/hooks.test.sh", "R6.AC1"]
      expect_output: "ok    criterion holds (script-event-hooks R6.AC1)"
      covers: ["R6.AC1"]
    - command: ["bash", "tests/hooks.test.sh", "R6.AC2"]
      expect_output: "ok    criterion holds (script-event-hooks R6.AC2)"
      covers: ["R6.AC2"]
    - command: ["bash", "tests/hooks.test.sh", "R6.AC3"]
      expect_output: "ok    criterion holds (script-event-hooks R6.AC3)"
      covers: ["R6.AC3"]
    - command: ["bash", "tests/hooks.test.sh", "R6.AC4"]
      expect_output: "ok    criterion holds (script-event-hooks R6.AC4)"
      covers: ["R6.AC4"]
    - command: ["bash", "tests/hooks.test.sh", "R6.AC5"]
      expect_output: "ok    criterion holds (script-event-hooks R6.AC5)"
      covers: ["R6.AC5"]
    - command: ["bash", "tests/hooks.test.sh", "R6.AC6"]
      expect_output: "ok    criterion holds (script-event-hooks R6.AC6)"
      covers: ["R6.AC6"]
    - command: ["bash", "tests/hooks.test.sh", "R6.AC7"]
      expect_output: "ok    criterion holds (script-event-hooks R6.AC7)"
      covers: ["R6.AC7"]
    - command: ["bash", "tests/hooks.test.sh", "R2.AC9"]
      expect_output: "ok    criterion holds (script-event-hooks R2.AC9)"
      covers: ["R2.AC9"]
  - Notes: the factory as `tests/preflight.test.sh` makes it, with `new_repo repo feat` and the stand-in `walden`. The script's `EXIT` trap becomes the one function of the design, installed before `cd "$WT"`, with `TOP`, `findings` and `own_out` set empty before it. Calls: *clean*, `preflight-delivery.sh "$WT"` on a committed worktree (exit 0); *refused*, an uncommitted file and a committed file whose text holds the scratch factory's path, written by the test at run time (exit 1, two `REFUSED` lines). Checks:
    - `R6.AC1`: the clean and the refused call are received as two spans named `delivery.preflight`, one per call.
    - `R6.AC2`: the clean span has `exit_code` 0 and `status.code` 1; the refused span `exit_code` 1 and `status.code` 2.
    - `R6.AC3`: `delivery.outcome` is `passed` for the clean call and `refused` for the refused one; a factory check `checks/x.delivery.sh` that exits 3 makes the call exit 2, with `unchecked`; `preflight-delivery.sh "$SCRATCH/outside"`, a folder outside git, exits 2 with `unchecked` and no `worktree` attribute.
    - `R6.AC4`: the refused span has `delivery.findings` `{"intValue": "2"}`, the number of lines of its standard output that start with `REFUSED`, counted by the test; the clean span has 0.
    - `R6.AC5`: `preflight-delivery.sh "$WT" feat-a feat-b` and `preflight-delivery.sh "$WT" --all`, with `walden release check` answering 0: `delivery.features` = `feat-a feat-b` and `--all`; the clean call, with no feature, has no `delivery.features`.
    - `R6.AC6`: the clean span has `worktree` = `<factory>/wt/repo/feat` (the exporter of `otel-core-and-exporter` writes `<factory>` for `$F` in every exported text, `R4.AC8` of that feature; only the spool holds `$F`) and `commit_sha` equal to `git -C "$WT" rev-parse HEAD` read by the test before the call.
    - `R6.AC7`: `preflight-delivery.sh` with no argument and `preflight-delivery.sh "$WT" --bogus` each exit 2, and the spool has no `delivery.preflight` line; contrast: the clean call then adds one.
    - `R2.AC9`: a row of `board/STATUS.md` gives `feat` the item `B`; a call `with-lock.sh plain -- true` started in `$WT`, `approve.sh feat requirements "$WT"` (stand-in `walden` answering 0) and `preflight-delivery.sh "$WT"`: the three spans are received with the `traceId` that the test computes for item `B`, which differs from the round's.

- [x] 6. Write an `operator.notify` log for each notification, and read the endpoint from `factory.env`
  - Requirements: `R7.AC1`, `R7.AC2`, `R7.AC3`, `R7.AC4`, `R7.AC5`, `R2.AC8`, `NFR6`
  - Design: Architecture (`bin/notify.sh`, "Enabled or not, without a process": the reading of `factory.env`)
  - Verification:
    - command: ["bash", "tests/hooks.test.sh", "R7.AC1"]
      expect_output: "ok    criterion holds (script-event-hooks R7.AC1)"
      covers: ["R7.AC1"]
    - command: ["bash", "tests/hooks.test.sh", "R7.AC2"]
      expect_output: "ok    criterion holds (script-event-hooks R7.AC2)"
      covers: ["R7.AC2"]
    - command: ["bash", "tests/hooks.test.sh", "R7.AC3"]
      expect_output: "ok    criterion holds (script-event-hooks R7.AC3)"
      covers: ["R7.AC3", "NFR6"]
    - command: ["bash", "tests/hooks.test.sh", "R7.AC4"]
      expect_output: "ok    criterion holds (script-event-hooks R7.AC4)"
      covers: ["R7.AC4"]
    - command: ["bash", "tests/hooks.test.sh", "R7.AC5"]
      expect_output: "ok    criterion holds (script-event-hooks R7.AC5)"
      covers: ["R7.AC5"]
    - command: ["bash", "tests/hooks.test.sh", "R2.AC8"]
      expect_output: "ok    criterion holds (script-event-hooks R2.AC8)"
      covers: ["R2.AC8"]
  - Notes: the real `scripts/notify.sh` copied into the scratch factory, the stand-ins `herdr`, `osascript` and `notify-send` first in `PATH`; nothing is added above line 13 of the script. Checks:
    - `R7.AC1`: `HERDR_ENV=1`, the `herdr` stand-in answering 0: `notify.sh "title" "body"` exits 0 and is received as exactly one log, whose `event.name` is `operator.notify`.
    - `R7.AC2`: with `ROUND="r1"` in `factory.env`, that log's body is `[r1] title`.
    - `R7.AC3`: `notify.sh "title" notify-marker-8d2f`: with `FACTORY_OTEL_CAPTURE=full` the log has `notify.body` holding `notify-marker-8d2f`; with it unset the log is received and no received request text holds `notify-marker-8d2f`.
    - `R7.AC4`: `HERDR_ENV=1` with `herdr` answering 0: `notify.channel` = `herdr`; `HERDR_ENV` unset, `osascript` answering 0: `desktop`; `HERDR_ENV=1` and the three stand-ins answering 1: `bell`.
    - `R7.AC5`: `notify.sh` with no argument and `notify.sh --help` each exit 2 and leave the spool absent; contrast: `notify.sh t` then writes one line.
    - `R2.AC8`: no endpoint in the environment; `factory.env` ends with `OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:<port>  # mock`, written with no newline after it: `with-lock.sh plain -- true` appends one `lock.run` line, and `notify.sh t` one `operator.notify` line.

- [x] 7. Write an `agent.lifecycle` log for each agent started, not started or removed
  - Requirements: `R8.AC1`, `R8.AC2`, `R8.AC3`, `R8.AC4`, `R8.AC5`
  - Design: Architecture (`bin/agents.py`), Failure Modes And Tradeoffs (`R8.AC4` costs 12 seconds)
  - Verification:
    - command: ["bash", "tests/hooks.test.sh", "R8.AC1"]
      expect_output: "ok    criterion holds (script-event-hooks R8.AC1)"
      covers: ["R8.AC1"]
    - command: ["bash", "tests/hooks.test.sh", "R8.AC2"]
      expect_output: "ok    criterion holds (script-event-hooks R8.AC2)"
      covers: ["R8.AC2"]
    - command: ["bash", "tests/hooks.test.sh", "R8.AC3"]
      expect_output: "ok    criterion holds (script-event-hooks R8.AC3)"
      covers: ["R8.AC3"]
    - command: ["bash", "tests/hooks.test.sh", "R8.AC4"]
      expect_output: "ok    criterion holds (script-event-hooks R8.AC4)"
      covers: ["R8.AC4"]
    - command: ["bash", "tests/hooks.test.sh", "R8.AC5"]
      expect_output: "ok    criterion holds (script-event-hooks R8.AC5)"
      covers: ["R8.AC5"]
  - Notes: `telemetry_log` in `scripts/agents.py`, with the enabled check of the environment first and its `settings()` second; `pane` kept before `del panes[name]` in `cmd_remove`. The factory and `team.tsv` as `tests/agents.test.sh` makes them (two agents enabled, a third row for `add`), `HERDR_ENV=1` and the stand-in Herdr first in `PATH`. Checks:
    - `R8.AC1`: `agents.py up`, then `agents.py add <third>`: three logs with `event.name` `agent.lifecycle` and `agent.action` `start`, one per agent.
    - `R8.AC2`: each of those logs has `agent.name`, `agent.role` and `agent.kind` as its row of `team.tsv` gives them, and `agent.pane` equal to the pane that `state/panes.tsv` records for that name.
    - `R8.AC3`: `agents.py remove <one>`: one log with `agent.action` `remove` and that `agent.name`.
    - `R8.AC4`: the stand-in's `agent start` always fails: `agents.py add <name>` exits 1 and is received as one log with `agent.action` `start-failed`, `severityText` `ERROR` and that `agent.name`. The four tries of `start_agent` make this check take about 12 seconds.
    - `R8.AC5`: `agents.py list`, `agents.py up --dry-run` and `agents.py add <name> --dry-run` leave the spool absent; contrast: `agents.py add <name>` then writes one line.

- [ ] 8. Close the round's telemetry from `bin/close.py`: a `round.closed` log, the daemon stopped, a final export with a bound
  - Requirements: `R9.AC1`, `R9.AC2`, `R9.AC3`, `R9.AC4`, `R9.AC5`, `R9.AC6`, `R9.AC7`, `R9.AC8`, `NFR3`, `NFR4`
  - Design: Architecture (`bin/close.py` steps 1 to 4), Testability Matrix (`R9.AC8` gap line), Failure Modes And Tradeoffs
  - Verification:
    - command: ["bash", "tests/hooks.test.sh", "R9.AC1"]
      expect_output: "ok    criterion holds (script-event-hooks R9.AC1)"
      covers: ["R9.AC1"]
    - command: ["bash", "tests/hooks.test.sh", "R9.AC2"]
      expect_output: "ok    criterion holds (script-event-hooks R9.AC2)"
      covers: ["R9.AC2"]
    - command: ["bash", "tests/hooks.test.sh", "R9.AC3"]
      expect_output: "ok    criterion holds (script-event-hooks R9.AC3)"
      covers: ["R9.AC3"]
    - command: ["bash", "tests/hooks.test.sh", "R9.AC4"]
      expect_output: "ok    criterion holds (script-event-hooks R9.AC4)"
      covers: ["R9.AC4"]
    - command: ["bash", "tests/hooks.test.sh", "R9.AC5"]
      expect_output: "ok    criterion holds (script-event-hooks R9.AC5)"
      covers: ["R9.AC5"]
    - command: ["bash", "tests/hooks.test.sh", "R9.AC6"]
      expect_output: "ok    criterion holds (script-event-hooks R9.AC6)"
      covers: ["R9.AC6", "NFR3"]
    - command: ["bash", "tests/hooks.test.sh", "R9.AC7"]
      expect_output: "ok    criterion holds (script-event-hooks R9.AC7)"
      covers: ["R9.AC7", "NFR3"]
    - command: ["bash", "tests/hooks.test.sh", "R9.AC8"]
      expect_output: "ok    criterion holds (script-event-hooks R9.AC8)"
      covers: ["R9.AC8", "NFR4"]
  - Notes: steps 1 to 4 of the design after the last line `bin/close.py` prints; no exception leaves `main`. The round as `tests/close.test.sh` makes it: a product made with `factory-init.sh --new-product`, a round started from it with `--product`, its locks in the scratch folder, `close.py` run with `HERDR_ENV` unset. Every daemon's pid, read from `state/telemetry/daemon.pid`, goes into `BG_PIDS` at once. Checks:
    - `R9.AC1`: a run that exits 0 is received as one log with `event.name` `round.closed`, whose `traceId` is the test's round `trace_id` of that factory (its real path and `ROUND`).
    - `R9.AC2`: worktrees and `board/STATUS.md` rows made as `tests/close.test.sh` makes them, so that the run prints `worktrees of wt/: 1 still needed, 2 not needed and still there, 0 removed`: the test finds that line in the output, and the log has `close.worktrees.needed` 1, `close.worktrees.unneeded` 2 and `close.worktrees.removed` 0, as integers.
    - `R9.AC3`: a factory without a product (exit 1) and `close.py --bogus` (exit 2) leave no `round.closed` line in the spool; contrast: the closing run then writes one.
    - `R9.AC4`: `$F/bin/telemetry.py --daemon --interval 0.2` with the endpoint of a mock; `kill -0` of its pid succeeds; `close.py`, enabled, returns, and `kill -0` of that pid fails. Again with the endpoint given to `--daemon` on its command line only and absent from `factory.env` and from the environment of `close.py`: the pid no longer runs after `close.py` returns.
    - `R9.AC5`: records in the spool from `with-lock.sh plain -- true` and `notify.sh t`, run enabled; no daemon; a mock answering 200: when `close.py` returns, the mock has received the `lock.run` span, the `operator.notify` log and the `round.closed` log, and `$F/bin/telemetry.py --status` prints `pending: events.jsonl 0 bytes`.
    - `R9.AC6`: three runs, each with records in the spool: the endpoint at a closed port; a mock answering 503; `bin/telemetry.py` removed from the factory with the endpoint set. `close.py` exits 0 each time.
    - `R9.AC7`: in those three runs the standard error of `close.py` has exactly one line holding `not all exported`, and no line `Traceback`; its standard output equals the one of the same run with telemetry disabled, from the same state (Conventions, "Comparing with a disabled run").
    - `R9.AC8`: first the disabled run, timed by the test: under 1 second. Then `OTEL_EXPORTER_OTLP_TIMEOUT=500` and a mock answering `200 20000`: `close.py` exits 0 in under 6 seconds by the test's clock. Then a stand-in `bin/telemetry.py` (a shell script) that exits 0 at once for `--emit` and `--stop`, and for `--once` writes its pid to a file and runs `exec sleep 30`: `close.py` returns in under 10 seconds, and `kill -0` of the stand-in's pid fails.

- [ ] 9. Across the six scripts: nothing while disabled, one valid line each while enabled, no request, and no harm when the spool cannot be written
  - Requirements: `R1.AC1`, `R1.AC2`, `R2.AC1`, `R2.AC4`, `R2.AC5`, `R2.AC6`, `R2.AC7`, `R2.AC11`, `NFR2`, `NFR3`, `NFR4`, `NFR5`
  - Design: Architecture ("Enabled or not, without a process": `telemetry_source_env`; "The writer"), Testability Matrix (`R1.AC1`, `R1.AC2` gap lines)
  - Verification:
    - command: ["bash", "tests/hooks.test.sh", "R1.AC1"]
      expect_output: "ok    criterion holds (script-event-hooks R1.AC1)"
      covers: ["R1.AC1", "NFR2"]
    - command: ["bash", "tests/hooks.test.sh", "R1.AC2"]
      expect_output: "ok    criterion holds (script-event-hooks R1.AC2)"
      covers: ["R1.AC2", "NFR2"]
    - command: ["bash", "tests/hooks.test.sh", "R2.AC1"]
      expect_output: "ok    criterion holds (script-event-hooks R2.AC1)"
      covers: ["R2.AC1", "NFR5"]
    - command: ["bash", "tests/hooks.test.sh", "R2.AC4"]
      expect_output: "ok    criterion holds (script-event-hooks R2.AC4)"
      covers: ["R2.AC4", "NFR4"]
    - command: ["bash", "tests/hooks.test.sh", "R2.AC5"]
      expect_output: "ok    criterion holds (script-event-hooks R2.AC5)"
      covers: ["R2.AC5", "NFR3"]
    - command: ["bash", "tests/hooks.test.sh", "R2.AC6"]
      expect_output: "ok    criterion holds (script-event-hooks R2.AC6)"
      covers: ["R2.AC6", "NFR3"]
    - command: ["bash", "tests/hooks.test.sh", "R2.AC7"]
      expect_output: "ok    criterion holds (script-event-hooks R2.AC7)"
      covers: ["R2.AC7", "NFR3"]
    - command: ["bash", "tests/hooks.test.sh", "R2.AC11"]
      expect_output: "ok    criterion holds (script-event-hooks R2.AC11)"
      covers: ["R2.AC11"]
  - Notes: no new code is expected; these checks run the six scripts together, in a round made from a product (task 8) that also has `new_repo repo feat`, the board of item `B`, and the stand-ins of tasks 4 to 7. The runs of the six scripts: `with-lock.sh plain -- true` in `$WT`, `approve.sh feat requirements "$WT"`, `preflight-delivery.sh "$WT"`, `notify.sh t b`, `agents.py add <name>`, and `close.py`. Checks:
    - `R1.AC1`: three disabled settings: the endpoint unset; the endpoint in `factory.env` and `OTEL_EXPORTER_OTLP_ENDPOINT=` in the environment; the endpoint in `factory.env` and `OTEL_SDK_DISABLED=TRUE  # off` in it. In each, a listing of `state/telemetry/` (each file's path, size and `cksum`), whose spool an enabled run wrote before, is the same before and after each of the six runs; in a factory with no `state/telemetry/` the folder does not exist after them. In the second setting also `with-lock.sh plain -- "$F/bin/notify.sh" t`, with the real `notify.sh` and a post hook of `plain` that fails, so `mark_dirty` runs `bin/notify.sh` too: the listing is unchanged. Contrast: the six runs enabled each add a line.
    - `R1.AC2`: `bin/telemetry.py` of the factory replaced by a stand-in that appends its arguments to a file, and prints `1764843000.000000 00f067aa0ba902b7` for `--now`; no `state/telemetry/`; the six runs disabled, in the three settings of `R1.AC1`, and the `with-lock.sh` call whose post hook fails: the stand-in's file does not exist. Contrast: one enabled `with-lock.sh plain -- true` makes the file hold `--now` and `--emit`.
    - `R2.AC1`: the six runs enabled, with a mock answering 200: every line of the spool parses as a JSON object with `"v": 1`; after them and a `--once`, the spans and logs received in all the requests are as many as the lines of the spool, and among them are `lock.run`, `walden.approve`, `delivery.preflight` and the logs `operator.notify`, `agent.lifecycle` and `round.closed`.
    - `R2.AC4`: the five runs but `close.py`, enabled, with a mock listening: the spool has the line of each of them, and the mock's `requests.jsonl` does not exist or is empty.
    - `R2.AC5`: `state/telemetry` is a regular file and telemetry is enabled: `with-lock.sh plain -- sh -c 'echo cmd-out; exit 7'` exits 7; each other run exits as the same run disabled, from the same state (Conventions, "Comparing with a disabled run").
    - `R2.AC6`: in those runs, the standard output of `with-lock.sh` is exactly `cmd-out`, and that of each other script equals its output in the disabled run.
    - `R2.AC7`: in those runs, the standard error of each of the six scripts has a line that holds `state/telemetry`, and none has a line `Traceback`.
    - `R2.AC11`: for `with-lock.sh plain -- sleep 0.2`, the approved `approve.sh` call and the clean `preflight-delivery.sh` call, the test reads its clock to the microsecond just before and just after each call: each received span has `startTimeUnixNano` not before the first reading less 10 ms, `endTimeUnixNano` not after the second plus 10 ms, and a start not after its end.

- [ ] 10. The existing tests keep passing, and the whole suite passes under both `PATH`s
  - Requirements: `R1.AC3`, `NFR1`, `NFR2`, `NFR3`, `C5`, `C6`
  - Design: Architecture ("Tests": `tests/lib.sh`), Verification Plan, Testability Matrix (`R1.AC3` gap line)
  - Verification:
    - command: ["env", "OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:9", "OTEL_EXPORTER_OTLP_HEADERS=x-a=b", "OTEL_EXPORTER_OTLP_COMPRESSION=none", "OTEL_EXPORTER_OTLP_TIMEOUT=500", "OTEL_SERVICE_NAME=s", "OTEL_RESOURCE_ATTRIBUTES=a=b", "OTEL_SDK_DISABLED=false", "FACTORY_OTEL_CAPTURE=full", "bash", "-c", ". tests/lib.sh; for v in OTEL_EXPORTER_OTLP_ENDPOINT OTEL_EXPORTER_OTLP_HEADERS OTEL_EXPORTER_OTLP_COMPRESSION OTEL_EXPORTER_OTLP_TIMEOUT OTEL_SERVICE_NAME OTEL_RESOURCE_ATTRIBUTES OTEL_SDK_DISABLED FACTORY_OTEL_CAPTURE; do if [ -n \"${!v+set}\" ]; then echo \"still set: $v\"; exit 1; fi; done; echo lib.sh-unsets-the-otel-settings"]
      expect_output: "lib.sh-unsets-the-otel-settings"
      covers: ["R1.AC3"]
    - command: ["env", "OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:9", "FACTORY_OTEL_CAPTURE=full", "bash", "tests/run.sh", "with-lock", "approve", "preflight", "agents", "close"]
      expect_output: "tests: all green"
      covers: ["R1.AC3", "NFR2", "NFR3"]
      timeout: 15m
    - command: ["bash", "tests/run.sh"]
      expect_output: "ok    every criterion of script-event-hooks holds (64)"
      covers: ["NFR1", "C5"]
      timeout: 25m
    - command: ["env", "PATH=/usr/bin:/bin:/usr/sbin:/sbin", "bash", "tests/run.sh"]
      expect_output: "ok    every criterion of script-event-hooks holds (64)"
      covers: ["NFR1", "C5"]
      timeout: 25m
    - command: ["sh", "-c", "found=$(find scripts tests -name __pycache__ -o -name '*.pyc'); test -z \"$found\" && echo no-bytecode-in-scripts-or-tests"]
      expect_output: "no-bytecode-in-scripts-or-tests"
      covers: ["NFR1"]
    - command: ["sh", "-c", "case \"${HOME:-}\" in ''|/) echo 'HOME is empty or /: nothing to search'; exit 1;; esac; if git grep -n -I -F -e \"$HOME/\" -- scripts tests; then exit 1; fi; echo no-home-path-in-scripts-or-tests"]
      expect_output: "no-home-path-in-scripts-or-tests"
      covers: ["C6"]
  - Notes: no new code is expected. The first step reads `tests/lib.sh` itself: with the eight variables set, sourcing it leaves none of them set. The second runs the existing test files of the five hooked scripts that have one (`bin/notify.sh` has none; its existing behaviour is the replacement of `tests/lib.sh`), unchanged, with an endpoint in the environment of the run: `tests/lib.sh` unsets it, so they run with telemetry disabled and must pass as before (`R1.AC3`). `tests/run.sh` is the repository's own command: `tests/lint.sh` and every test file, the hooks test with no argument. The expected line is printed only by a run of the whole hooks test in which all 64 criteria held, and `tests/run.sh` exits 0 only when every other file passed too. Under `PATH=/usr/bin:/bin:/usr/sbin:/sbin` the run uses the system's `bash` 3.2 and `python3` (3.9 on macOS). The last two steps read the tree after the runs: no Python run left bytecode, and no file of `scripts/` or `tests/` names the home folder of the person who runs it. That guard searches `$HOME/`, with the slash, so it finds a path under the home folder and not a word that ends a path, such as `$LOCK/root` of `scripts/with-lock.sh` when the tests run as root (`HOME=/root`); it fails when `HOME` is empty or `/`, where the search would match every line. A full run took 171 seconds under the default `PATH` and 129 seconds under the system's when this plan was written, before `otel-core-and-exporter` was implemented in this tree, which adds about a minute; this feature's test is expected to add about two. The run of the existing test files took 82 seconds.
