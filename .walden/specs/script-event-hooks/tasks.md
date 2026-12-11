---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-11T01:47:04Z
last_modified: 2026-12-11T01:47:04Z
approved_fingerprint: sha256:fedf28b563c5093d497aaadd0ccae4efeb9c63d4c5738996288bed2365dee645
source_design_approved_at: 2026-12-11T01:00:12Z
source_design_fingerprint: sha256:27aa7bdad0e3949ff4db390594226eb241af862c7bf47c71a7d782a2b8d0e557
---

# Implementation Plan

Conventions of every task below:

- **Files.** Two new files: `scripts/telemetry-hook.sh` (executable, `#!/usr/bin/env bash`; run directly it prints that it is sourced, not run, and exits 2) and `tests/hooks.test.sh`. Changed files: `scripts/telemetry.py` (the internal modes `--now` and `--emit`, kept out of the usage), `scripts/with-lock.sh`, `scripts/approve.sh`, `scripts/preflight-delivery.sh`, `scripts/notify.sh`, `scripts/agents.py`, `scripts/close.py` and `tests/lib.sh`. No other file. The tree holds the implementation of `otel-core-and-exporter` (`scripts/telemetry.py`, `tests/mock-collector.py`) before task 1 starts (`C1`). `tests/lint.sh` runs `bash -n` and `shellcheck` on the new shell files and compiles the Python scripts, so they stay clean at every task.
- **Running one criterion.** `bash tests/hooks.test.sh` runs every check. `bash tests/hooks.test.sh <criterion> ...`, such as `R3.AC5`, runs only the checks of the criteria it names. A name that is not one of the criteria that the test lists prints a `FAIL` line and makes the file exit 1, so a misspelt selector cannot pass. Each criterion's checks live in one function that makes its own scratch factory, stand-ins, mock collectors and spool, so it runs alone and in any order. The frame of `tests/telemetry.test.sh` (`begin`, `end_crit`, `start_mock`, `q`, the selector) is the model; the file does not source that test.
- **The line a proof matches.** Every check of a criterion ends its name with the marker `(script-event-hooks <criterion>)`. The function of a criterion ends with `ok    criterion holds (script-event-hooks <criterion>)` only when at least one check ran since its start and none failed, and with `FAIL  criterion holds (...)` otherwise. A proof matches that `ok` line, so a missing function, a function without checks, a skipped criterion or a failed check cannot pass. `R2.AC1)` is not a substring of `R2.AC10)`: the closing parenthesis is part of the marker.
- **The whole file.** Run with no argument, the file ends with one more check, `every criterion of script-event-hooks holds (<n>)`, which passes only when the closing `ok` line of each of the `<n>` criteria, listed literally in the test from `requirements.md` (every criterion but `R1.AC3`), was printed in this run (94 in round `wf-otel-r2`; each revision that adds criteria raises the number in the test). The end-to-end proof (task 10) matches `ok    every criterion of script-event-hooks holds (`, without the number: the `ok` line is printed only when every listed criterion held, so a revision that adds a criterion changes the test and not that proof (revision `item-id-records`, round `wf-r3`, round 0 finding 0.15). `R1.AC3` is proven by the existing test files of the hooked scripts (task 10).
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

- **Revision `lock-and-git-telemetry` (tasks 11 to 16, and the changed steps of task 10).** Tasks 1 to 10 were completed in round `wf-otel-r1`. The revision adds tasks 11 to 16 and changes the steps of task 10: the whole `tests/run.sh` runs once per round, at integration, so task 10 runs the test files that this feature touches, each once, and its count of criteria becomes 94.
  - **Files of the revision.** `scripts/with-lock.sh` (the agent, the holder, the outcome, the traps before the lock), `scripts/telemetry.py` (`build_record` with `pane=` and the three `holder-` fields; `_commit_records` in `sample()` and `commits.txt`; `derived_metrics`, `histogram_metric`, `sum_metric` and the `series` of `cursors.json` in `_export_spool`), `tests/hooks.test.sh` (the 30 new criteria, the rewritten checks of `R3.AC5` and `R3.AC12`, the closing count `94`), and section 11 of `references/running.md` (task 16). `tests/lib.sh` and `tests/mock-collector.py` are used as they are. No other file.
  - **New criteria.** `R3.AC15` to `R3.AC21`, `R10.AC1` to `R10.AC6`, `R11.AC1` to `R11.AC13` and `R12.AC1` to `R12.AC4` are added to `CRITERIA` in the order of `requirements.md`. Until a criterion is in the list, its selector prints `FAIL  unknown criterion: <id>` and the file exits 1. Their proofs match the closing `ok    criterion holds (...)` line.
  - **Changed criteria.** `R3.AC5` and `R3.AC12` were amended after round 0 of the design. Their closing `ok` line is already printed on today's code, so their proofs in task 11 match the line of one new check, quoted in full in the task, which cannot be printed before that check exists and holds. The closing line of each is still matched by task 2, which `walden verify` runs again.
  - **Waiting for a waiter.** A check that needs a call to be in its wait loop (a signal while it waits, a holder found) starts it in the background and polls, with the limit of "Waiting and background processes", until a `sleep` process whose parent is that call exists (`pgrep -P <pid> sleep`, which matches the process name on macOS and Linux alike, where `ps -o comm=` gives `/bin/sleep` on macOS; round 0, finding 0.9): the poll sleep of the wait loop. No fixed sleep stands in for it.
  - **Holders and panes.** A holder is the `hold` helper of the file, run with the `HERDR_PANE_ID` the check names. A check writes `$F/state/panes.tsv` itself, one tab-separated row per agent: name, pane, tab (`wf-impl` `p-7` `t-1`, `wf-rev` `p-8` `t-1`). A lock left by a dead process is written as `tests/with-lock.test.sh` writes it: a folder `$LOCKS/<resource>.lock` whose `owner` holds the number of a process that has ended (its `dead_pid`), a time, a folder and a command.
  - **Commits in a check.** A check makes its repositories with `new_repo` of `tests/lib.sh` (a seed, a bare `origin`, a checkout, and the worktree `$F/wt/<repo>/<feature>` made by `bin/worktree.sh`), commits in the worktree with `tgit`, and runs `$F/bin/telemetry.py --sample` with telemetry enabled and the stand-in of `fake_herdr` first in `PATH` (`HERDR_ENV=1`), as `tests/lifecycle.test.sh` does. The rows of `board/STATUS.md` are written with `item_row`. Expected identifiers are read by the test with `git -C <worktree> rev-parse HEAD` after each commit; expected counts are those of the files the test wrote.
  - **Points of a metric.** A check reads the `histogram` and `sum` points of the metrics requests of the mock (`reqs("/v1/metrics")`), and decides them from values read elsewhere: the `wait_ms` and `hold_ms` of the spans received in the same requests, the lines and files of the commits the test made, and the bucket bounds of `R10.AC4`, written literally in the test.
  - **Timing.** Three checks of the revision compare with the test's own clock or with a span, each decided by one run: `R3.AC5` (a call that gives up after `--timeout 1` has a `wait_ms` of at least 1000 and at most its duration by the test's clock), `R3.AC21` (`wait_ms + hold_ms` within 2 ms of the span's duration, both read from the same span), and `R10.AC4` (a wait of about 2 seconds behind a holder falls in the bucket between 1 and 5). A loaded machine makes both sides of the first longer and moves the third further inside its bucket; the second is rounding only.
  - **Shared code.** Task 15 changes `_export_spool` and `cursors.json`, which `agent-session-tracing` (revision `session-trace-hierarchy`) also changes. Before task 15 the branch of that revision is merged into this worktree with `git merge --no-ff`, at its own end of implementation, and the merge keeps both changes (design, "Shared files"). Tasks 11 to 14 and 16 do not touch those two and can be carried out before the merge.
  - **Proofs run when the revision's tasks were written.** Every proof of tasks 10 to 16 was run once on this worktree at `f88eebc` (the code of round `wf-otel-r1`, with the requirements, design and tasks of this revision; no code of the revision). The 30 steps of new criteria printed `FAIL  unknown criterion: <id>` and exited 1. The three steps of rewritten criteria (`R3.AC5`, `R3.AC12` twice) printed the closing `ok` line of their criterion and not the quoted check (exit 0, 2 to 3 seconds each), so they fail for the reason of task 11. The step of task 16 printed `missing or wrong: [...]` with the six names and `commits.txt`; on a copy of the guide with the rows added, the same command printed the expected line. Task 10: the run of `tests/hooks.test.sh` under the system's `PATH` took 99 seconds and ended `ok    every criterion of script-event-hooks holds (64)`, not `(94)`, so it fails until the 30 criteria are in. The other steps hold today, as guards must, and their task fails through that one: `tests/lib.sh` unsets the settings; the five existing test files of the hooked scripts, 25 seconds; `tests/lint.sh`, 7 seconds; `tests/telemetry.test.sh`, 33; `tests/lifecycle.test.sh`, 129; `tests/sessions.test.sh`, 29; `tests/telemetry-round.test.sh`, 13; the two guards on the tree. The whole task 10 takes about six minutes, and `tests/hooks.test.sh` is expected to grow by about two minutes with the revision's checks.

- **Revision `lock-timeouts` (round `wf-r3`, tasks 17 to 20).** Tasks 1 to 16 were completed in earlier rounds. The revision changes `scripts/with-lock.sh` and `tests/with-lock.test.sh` only (`C10`).
  - **Running one criterion.** `tests/with-lock.test.sh` gains one function per criterion, `r13_ac1` to `r13_ac11`, and `r13_ac12` to `r13_ac16` for code review 1.1 (task 22). `bash tests/with-lock.test.sh R13.AC1 …` runs only the named functions and skips the checks of before; an unknown name prints `FAIL  unknown criterion: <id>` and the file exits 1. With no argument the file runs its checks of before, as today, and then the functions in order. Each check of a function ends its name with `(script-event-hooks R13.ACn)`, and the function ends with `ok    criterion holds (script-event-hooks R13.ACn)` only when at least one of its checks ran and none failed. Each function uses a resource of its own (`r1` … `r11`) in the file's scratch factory; `r13_ac12` to `r13_ac16` each build their own setting on resources of their own: `r12`, `r13` (with a post hook) and `r17` (no hooks) for `r13_ac13`, `r14`, `r15`, `r16` (round 0 of the guard, finding 2.8).
  - **Helpers of the file.** `clock` prints `python3 -B -c 'import time; print(time.time())'`, and a bound is decided by Python arithmetic on two readings. `within <seconds> <out file> <err file> <command…>` starts the command under `set -m` (a process group of its own) with its output in the two files and its input from `/dev/null`, checks every 0.1 seconds that it still runs, and after the given seconds sends `SIGKILL` to its whole group, waits for it and returns 124; otherwise it returns the command's status. Checks read the two files, never a `$(…)` of the call. Every call that a check starts, through `within` or not, writes its standard output and its standard error to files, so no process it leaves can hold a pipe of the test or of a Walden step open; and every pid that a check reads from a pid file is added to `BG_PIDS`, which `cleanup` of `tests/lib.sh` sends `SIGKILL`, so a red run leaves no child behind (round 0 of the tasks, finding 0.9). (The matrix rows of the design write `within <seconds> <command…>`; the two files are those of the helper as the Verification Plan describes it, round 0, finding 0.7.) The processes of a command are seen through the pid its child writes to a file, and `kill -0` on it, by the test after the call and by a post hook of the criterion's resource that writes `running` or `gone`.
  - **Timing.** `R13.AC1` (1 ≤ duration < 2 s, with telemetry disabled and enabled), `R13.AC6` (< 6 s) and `R13.AC8` (< 10 s) are each decided by one run, with the test's clock read around the call. Each of these calls, and each call of `R13.AC9`, is bounded by the test (`within`, or a wait of at most 15 seconds and then `SIGKILL` to its group), so a command left without a process group of its own fails its check in seconds instead of running until the step's timeout (round 0 of the tasks, finding 0.8).
  - **Proofs run when these tasks were written.** Every proof of tasks 17 to 20 was run once on this worktree at the approved design (`e9752d2`, no code of the revision): the steps of `tests/with-lock.test.sh R13.ACn` ran the file's checks of before (it reads no argument today) and ended `79 passed, 0 failed` with no `criterion holds` line, so they fail because their checks do not exist; the step of task 20 printed `missing: set -m, whole seconds, process group`. The proofs of task 22 (code review 1.1) were run once at `ebf4d9b` (requirements approved, no code of the guard), and its new steps after round 0 of the guard at the commit that brought them: the five `R13.AC12` … `R13.AC16` steps printed `FAIL  unknown criterion` and exited 1; the step of the runbook row printed nothing and exited 1; the step that reads the script printed `missing: the job writes its group, group_runs, usage: the group keeps the lock`; the whole file ended `166 passed, 0 failed` (48 s) without the line of `R13.AC16`.
- **Revision `item-id-records` (round `wf-r3`, task 21).** `R14.AC1` to `R14.AC3` join `CRITERIA` of `tests/hooks.test.sh` in the order of `requirements.md`, and the count of its closing line goes from 94 to 97. Until a criterion is in the list, its selector prints `FAIL  unknown criterion: <id>` and the file exits 1. The code is `build_record` and `_commit_record`, in `scripts/telemetry.py` on `origin/main`; once item 0 of the round (which moves the functions of that file into modules beside it) is merged into this worktree, in the module that then holds the function (`scripts/telemetry_emit.py`, `scripts/telemetry_sampler.py` and `scripts/telemetry_phases.py` in its work in progress). B's code starts after 0 is merged (Queue order). The design of `otel-core-and-exporter` was reopened by this revision (its matrix row `R4.AC3`): after its design and tasks are approved again, the implementer runs `walden verify otel-core-and-exporter`, which reruns its proofs (`tests/telemetry.test.sh`, by criterion), and `walden release check otel-core-and-exporter` is part of this revision's readiness (design, Verification Plan; round 0, finding 0.5). Every proof of task 21 was run once on this worktree at `56462c4` (approved designs, no code of the revision): each printed `FAIL  unknown criterion: R14.ACn` and exited 1.
- **Revision `lock-queue` (round `wf-r4`, tasks 23 to 26).** Tasks 1 to 22 were completed in earlier rounds. The revision changes `scripts/with-lock.sh` (its usage comment included), `tests/with-lock.test.sh` and one line of `CHANGELOG.md` (`C12`). No other file.
  - **Running one criterion.** `CRITERIA` of `tests/with-lock.test.sh` gains `R15.AC1` to `R15.AC7`, after the sixteen of `R13`. The dispatch runs `r15_ac<n>` for `R15.AC<n>` as it runs `r13_ac<n>` for `R13.AC<n>`, and `begin_crit` makes `$SCRATCH/q<n>` for an `R15` criterion and keeps `$SCRATCH/r<n>` for `R13`. Until a criterion is in the list, its selector prints `FAIL  unknown criterion: <id>` and the file exits 1. Each check of a function ends its name with `(script-event-hooks R15.AC<n>)`, and the function ends with `ok    criterion holds (script-event-hooks R15.AC<n>)` only when at least one of its checks ran and none failed. A proof matches that line, so a missing function, a function without checks or a failed check cannot pass. Each function builds its own setting on resources of its own (`q1` to `q7`, and `q3b`, `q4b`, `q5b`, `q7b`), so it runs alone and in any order.
  - **Helpers of the file,** as the design's Verification Plan writes them: `gate <resource>` (a holder whose command creates `started` in the criterion's folder and ends once the test creates `go` there; it fails the check when `started` does not appear within 10 seconds), `waits <err file>` (returns once the file has a line with `waiting`, fails the check after 10 seconds), `stamp <file>` (a command that writes the test's `clock` to the file), `gone_ahead <resource>` (task 24), and `queue_empty <resource>` (one check: `$LOCKS/<resource>.queue` holds no file, and `$LOCKS` no file whose name starts with `.<resource>.queue.`; round 0 of the tasks, finding 0.8). Every file a check names, `order`, `started`, `go`, a stamp or a marker, is in the criterion's folder `$SCRATCH/q<n>`, and the test passes it to a command by its absolute path: a relative name in the notes below means that folder, never the worktree, from which Walden runs a step (finding 0.9). Every call is started with `start_bg` and ended with `await_end <pid> 20`, or run through `within`, so a call that never gets its turn fails its check in seconds and its group is killed. Every pid a check starts goes into `BG_PIDS`. The test starts a call only once the call before it prints its waiting line, so the order in which waits begin is the test's, not a matter of timing.
  - **Expected values.** The names, the order and the counts the test set up, the pid that `start_bg` returned, the statuses of the requirements (0, 75) and of a signal (143), the test's `clock`, and, once no call waits, a queue folder with no file, the state the usage comment documents. Every function ends, once all of its calls have ended, with `queue_empty` of each resource on which a call waited (finding 0.8): a call that waited and then took the lock must have removed its files (`queue_leave` once the lock is taken), which no order, stamp or line shows, since a file left by a call that took the lock is skipped by the next try only once that call has ended, and a later call that is given its pid waits on a free lock. Never the number or the content of a file of the queue, and no time written by the script.
  - **Timing.** Two criteria state a bound, each decided by one run: `R15.AC4` (a command starts less than 2 seconds after the test's clock read just before `go`, with `--poll 1`; the hand-off takes about one second) and `R15.AC5` (a call with `--poll 30` on a free resource ends in less than 2 seconds by the test's clock; it takes a fraction of a second). The orders of `R15.AC1`, `R15.AC2` and `R15.AC6` rest on margins of 1 to 2 seconds between the tries of the calls (design, gap line of `R15.AC1`). All are sensitive to a loaded machine: run the file where the heavy runs are serialised. The proofs carry no lock.
  - **Test-first.** The implementer writes the checks of a task, sees them fail on the code as it is, then writes the code. `R15.AC3`, `R15.AC4` and `R15.AC5` hold on today's code, which has no queue (design, gap line): their steps fail today only because their criteria are not in the list, and they guard the queue against the file of a call that is gone.
  - **Other test files.** `tests/hooks.test.sh` exercises `bin/with-lock.sh` with telemetry enabled (the `lock.run` spans, the `EXIT` traps); its whole run is the proof of task 10, which `walden verify script-event-hooks` runs again once the script has changed. The whole `tests/run.sh` runs at integration, on the merged tree.
  - **Proofs run when these tasks were written.** Every proof of tasks 23 to 26 was run once on this worktree at `ca97317` (approved design, no code of the revision), load average 1.5: the seven steps `R15.AC1` to `R15.AC7` printed `FAIL  unknown criterion: R15.ACn` and exited 1, in about one second each; the step of `R13.AC3` printed its `ok    criterion holds` line (2 seconds), as a guard must, and task 23 fails through its three other steps; the step that reads the script printed `missing: turns in the order the waits began, one file per waiting call, the own file of a call, an older with-lock.sh, queue_join, queue_ahead, queue_leave`; the step of `CHANGELOG.md` printed nothing and exited 1; the whole file ended `189 passed, 0 failed` (63 seconds) without the line of `R15.AC7`. The form of the two text steps was checked on a copy of the two files with a paragraph of the usage comment, the three functions and the line of `CHANGELOG.md` added: each printed its expected line. The comment's lines are joined before the match, so a phrase wrapped across two lines of the comment still matches.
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

- [x] 4. Write a `walden.approve` span for each call of `bin/factory approve` that accepted its arguments
  - Requirements: `R5.AC1`, `R5.AC2`, `R5.AC3`, `R5.AC4`, `R5.AC5`, `R5.AC6`, `R5.AC7`
  - Design: Architecture (`bin/factory approve`)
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

- [x] 5. Write a `delivery.preflight` span for each call of `bin/factory preflight` that accepted its arguments, and name the item of a worktree
  - Requirements: `R6.AC1`, `R6.AC2`, `R6.AC3`, `R6.AC4`, `R6.AC5`, `R6.AC6`, `R6.AC7`, `R2.AC9`
  - Design: Architecture (`bin/factory preflight`, "The item of a worktree")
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

- [x] 8. Close the round's telemetry from `bin/factory close`: a `round.closed` log, the daemon stopped, a final export with a bound
  - Requirements: `R9.AC1`, `R9.AC2`, `R9.AC3`, `R9.AC4`, `R9.AC5`, `R9.AC6`, `R9.AC7`, `R9.AC8`, `NFR3`, `NFR4`
  - Design: Architecture (`bin/factory close` steps 1 to 4), Testability Matrix (`R9.AC8` gap line), Failure Modes And Tradeoffs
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
  - Notes: steps 1 to 4 of the design after the last line `bin/factory close` prints; no exception leaves `main`. The round has a product made with `factory-init.sh --new-product`, a round started from it with `--product`, its locks in the scratch folder, and `bin/factory close` run with `HERDR_ENV` unset. Every daemon's pid, read from `state/telemetry/daemon.pid`, goes into `BG_PIDS` at once. Checks:
    - `R9.AC1`: a run that exits 0 is received as one log with `event.name` `round.closed`, whose `traceId` is the test's round `trace_id` of that factory (its real path and `ROUND`).
    - `R9.AC2`: worktrees and `board/STATUS.md` rows made as `tests/close.test.sh` makes them, so that the run prints `worktrees of wt/: 1 still needed, 2 not needed and still there, 0 removed`: the test finds that line in the output, and the log has `close.worktrees.needed` 1, `close.worktrees.unneeded` 2 and `close.worktrees.removed` 0, as integers.
    - `R9.AC3`: a factory without a product (exit 1) and `close.py --bogus` (exit 2) leave no `round.closed` line in the spool; contrast: the closing run then writes one.
    - `R9.AC4`: `$F/bin/telemetry.py --daemon --interval 0.2` with the endpoint of a mock; `kill -0` of its pid succeeds; `close.py`, enabled, returns, and `kill -0` of that pid fails. Again with the endpoint given to `--daemon` on its command line only and absent from `factory.env` and from the environment of `close.py`: the pid no longer runs after `close.py` returns.
    - `R9.AC5`: records in the spool from `with-lock.sh plain -- true` and `notify.sh t`, run enabled; no daemon; a mock answering 200: when `close.py` returns, the mock has received the `lock.run` span, the `operator.notify` log and the `round.closed` log, and `$F/bin/telemetry.py --status` prints `pending: events.jsonl 0 bytes`.
    - `R9.AC6`: three runs, each with records in the spool: the endpoint at a closed port; a mock answering 503; `bin/telemetry.py` removed from the factory with the endpoint set. `close.py` exits 0 each time.
    - `R9.AC7`: in those three runs the standard error of `close.py` has exactly one line holding `not all exported`, and no line `Traceback`; its standard output equals the one of the same run with telemetry disabled, from the same state (Conventions, "Comparing with a disabled run").
    - `R9.AC8`: first the disabled run, timed by the test: under 1 second. Then `OTEL_EXPORTER_OTLP_TIMEOUT=500` and a mock answering `200 20000`: `close.py` exits 0 in under 6 seconds by the test's clock. Then a stand-in `bin/telemetry.py` (a shell script) that exits 0 at once for `--emit` and `--stop`, and for `--once` writes its pid to a file and runs `exec sleep 30`: `close.py` returns in under 10 seconds, and `kill -0` of the stand-in's pid fails.

- [x] 9. Across the six scripts: nothing while disabled, one valid line each while enabled, no request, and no harm when the spool cannot be written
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

- [x] 10. The existing tests keep passing, the test files this feature touches pass, under both `PATH`s for its own file, and the tree stays clean
  - Requirements: `R1.AC3`, `NFR1`, `NFR2`, `NFR3`, `C5`, `C6`, `C9`
  - Design: Architecture ("Tests": `tests/lib.sh`), Verification Plan, Testability Matrix (`R1.AC3` gap line), Shared files
  - Verification:
    - command: ["env", "OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:9", "OTEL_EXPORTER_OTLP_HEADERS=x-a=b", "OTEL_EXPORTER_OTLP_COMPRESSION=none", "OTEL_EXPORTER_OTLP_TIMEOUT=500", "OTEL_SERVICE_NAME=s", "OTEL_RESOURCE_ATTRIBUTES=a=b", "OTEL_SDK_DISABLED=false", "FACTORY_OTEL_CAPTURE=full", "bash", "-c", ". tests/lib.sh; for v in OTEL_EXPORTER_OTLP_ENDPOINT OTEL_EXPORTER_OTLP_HEADERS OTEL_EXPORTER_OTLP_COMPRESSION OTEL_EXPORTER_OTLP_TIMEOUT OTEL_SERVICE_NAME OTEL_RESOURCE_ATTRIBUTES OTEL_SDK_DISABLED FACTORY_OTEL_CAPTURE; do if [ -n \"${!v+set}\" ]; then echo \"still set: $v\"; exit 1; fi; done; echo lib.sh-unsets-the-otel-settings"]
      expect_output: "lib.sh-unsets-the-otel-settings"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSpool_TelemetryEnabledAndGuards$", "./internal/spool"]
      expect_output: "--- PASS: TestSpool_TelemetryEnabledAndGuards"
      covers: ["R1.AC3", "NFR2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R7_AC1_DisabledTelemetryNoOp$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R7_AC1_DisabledTelemetryNoOp"
      covers: ["R1.AC3", "NFR2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R7_AC8_TelemetryWriteErrorIsolation$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R7_AC8_TelemetryWriteErrorIsolation"
      covers: ["NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestNotify_R6_AC4_DisabledTelemetryNoOp$", "./internal/notify"]
      expect_output: "--- PASS: TestNotify_R6_AC4_DisabledTelemetryNoOp"
      covers: ["R1.AC3", "NFR2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestNotify_R6_AC5_SpoolWriteErrorPreservesStdoutAndExitZero$", "./internal/notify"]
      expect_output: "--- PASS: TestNotify_R6_AC5_SpoolWriteErrorPreservesStdoutAndExitZero"
      covers: ["NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R6_AC1_DisabledTelemetryIsNoOp$", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R6_AC1_DisabledTelemetryIsNoOp"
      covers: ["R1.AC3", "NFR2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R6_AC6_SpoolWriteFailurePreservesStdoutAndExit$", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R6_AC6_SpoolWriteFailurePreservesStdoutAndExit"
      covers: ["NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R8_AC1_ApproveDisabled$", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R8_AC1_ApproveDisabled"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R8_AC2_ApproveTelemetrySpans$", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R8_AC2_ApproveTelemetrySpans"
      covers: ["R5.AC1", "R5.AC2", "R5.AC3", "R5.AC4", "R5.AC5", "R5.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R8_AC3_ApproveRejectedNoSpan$", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R8_AC3_ApproveRejectedNoSpan"
      covers: ["R5.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R8_AC6_ApproveUnwritable$", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R8_AC6_ApproveUnwritable"
      covers: ["NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R8_AC1_PreflightDisabled$", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R8_AC1_PreflightDisabled"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R8_AC4_PreflightTelemetrySpans$", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R8_AC4_PreflightTelemetrySpans"
      covers: ["R6.AC1", "R6.AC2", "R6.AC3", "R6.AC4", "R6.AC5", "R6.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R8_AC5_PreflightRejectedNoSpan$", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R8_AC5_PreflightRejectedNoSpan"
      covers: ["R6.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R8_AC6_PreflightUnwritable$", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R8_AC6_PreflightUnwritable"
      covers: ["NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R8_AC7_ConcurrentSpoolAppends$", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R8_AC7_ConcurrentSpoolAppends"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC1_EmitRoundClosedCounts$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC1_EmitRoundClosedCounts"
      covers: ["R9.AC1", "R9.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC3_DaemonStopEnabledAndDisabled$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC3_DaemonStopEnabledAndDisabled"
      covers: ["R9.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC4_DaemonStopFailureTimeoutMissingWarnsAndExitsZero$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC4_DaemonStopFailureTimeoutMissingWarnsAndExitsZero"
      covers: ["R9.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC5_DisabledAndUnlockedMakesZeroTelemetryCalls$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC5_DisabledAndUnlockedMakesZeroTelemetryCalls"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC8_FinalExportBoundedKillsProcessGroup$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC8_FinalExportBoundedKillsProcessGroup"
      covers: ["R9.AC5", "R9.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC9_FinalExportFailuresIsolateStdoutAndExitZero$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC9_FinalExportFailuresIsolateStdoutAndExitZero"
      covers: ["R9.AC6", "R9.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC2_ZeroTelemetryCallsOnExit1AndExit2$", "./internal/cli"]
      expect_output: "--- PASS: TestClose_R6_AC2_ZeroTelemetryCallsOnExit1AndExit2"
      covers: ["R9.AC3"]
    - command: ["env", "PATH=/usr/bin:/bin:/usr/sbin:/sbin", "bash", "tests/hooks.test.sh"]
      expect_output: "ok    every criterion of script-event-hooks holds ("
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
    - command: ["bash", "tests/lifecycle.test.sh"]
      expect_output: "ok    every criterion of factory-metrics-and-lifecycle holds ("
      covers: ["C5"]
      timeout: 15m
    - command: ["bash", "tests/sessions.test.sh"]
      expect_output: "ok    every criterion of agent-session-tracing holds ("
      covers: ["C5"]
      timeout: 15m
    - command: ["bash", "tests/telemetry-round.test.sh"]
      expect_output: "ok    every criterion of otel-docs-and-integration-tests holds ("
      covers: ["C5", "C9"]
      timeout: 15m
    - command: ["sh", "-c", "found=$(find scripts tests -name __pycache__ -o -name '*.pyc'); test -z \"$found\" && echo no-bytecode-in-scripts-or-tests"]
      expect_output: "no-bytecode-in-scripts-or-tests"
      covers: ["NFR1"]
    - command: ["sh", "-c", "case \"${HOME:-}\" in ''|/) echo 'HOME is empty or /: nothing to search'; exit 1;; esac; if git grep -n -I -F -e \"$HOME/\" -- scripts tests; then exit 1; fi; echo no-home-path-in-scripts-or-tests"]
      expect_output: "no-home-path-in-scripts-or-tests"
      covers: ["C6"]
  - Notes: no new code is expected. The whole `tests/run.sh` is not a proof of this feature: the round runs it once, at integration, under both `PATH`s, as `C5` says since round 0 of this revision (finding 0.10); the steps here prove the rest of `C5`: `tests/lint.sh`, the test files of the hooked scripts and of the features that read `scripts/telemetry.py`, and `tests/hooks.test.sh` under the system's `PATH`. The first step reads `tests/lib.sh` itself: with the eight variables set, sourcing it leaves none of them set. The second runs, through the selector of `tests/run.sh`, only the existing test files of the five hooked scripts that have one (`tests/with-lock.test.sh`, `tests/approve.test.sh`, `tests/preflight.test.sh`, `tests/agents.test.sh`, `tests/close.test.sh`; `bin/notify.sh` has none), unchanged, with an endpoint in the environment of the run: `tests/lib.sh` unsets it, so they run with telemetry disabled and must pass as before (`R1.AC3`); the signal handling that task 11 changes in `bin/with-lock.sh` is covered there too. The third runs `tests/hooks.test.sh` whole under `PATH=/usr/bin:/bin:/usr/sbin:/sbin` (the system's `bash` 3.2 and `python3`, 3.9 on macOS); its closing line is printed only when every criterion that the test lists held in that run, while the steps of tasks 1 to 9 and 11 to 15 run its criteria under the default `PATH` (`NFR1`). Then `tests/lint.sh` (`bash -n`, `shellcheck`, the compile of the scripts, and the shape of section 11 of `references/running.md`), and the files of the other features that read `scripts/telemetry.py`: `tests/telemetry.test.sh` (the export and `cursors.json`), `tests/lifecycle.test.sh` (the sampler), `tests/sessions.test.sh` (the shared `_export_spool` and `cursors.json`) and `tests/telemetry-round.test.sh`, whose check of the catalog requires that every name received in its end-to-end round, `factory.git.commit` and the new metrics included, is in the catalog that task 16 writes (`C9`). The steps of the other files match the start of their closing line without its count, which the revisions of those features change; a file prints that line only when every one of its criteria held, and `tests/lint.sh` prints `<n> passed, 0 failed` only when no check failed (a line with `10 failed` does not hold the expected text). The last two steps read the tree after the runs: no Python run left bytecode, and no file of `scripts/` or `tests/` names the home folder of the person who runs it. That guard searches `$HOME/`, with the slash, so it finds a path under the home folder and not a word that ends a path, such as `$LOCK/root` of `scripts/with-lock.sh` when the tests run as root (`HOME=/root`); it fails when `HOME` is empty or `/`, where the search would match every line.
  - Proofs run when the revision's tasks were written: see the Conventions, "Proofs run when the revision's tasks were written".

- [x] 11. Say whether a call of `bin/with-lock.sh` was contended and how it ended, and end a waiter killed by a signal with one span
  - Requirements: `R3.AC5`, `R3.AC12`, `R3.AC15`, `R3.AC16`, `R3.AC21`, `NFR3`
  - Design: Architecture ("The agent, the holder and the outcome of a lock call": items 1, 2, 3 for `_telemetry_contended`, and 5; the fields `b:lock.contended`, `s:lock.outcome` and `ms:wait_ms=T0,end` of `with_lock_span`; the table of `<outcome>`; "The duration"), Failure Modes And Tradeoffs ("A signal while a call waits", "A hook killed with `SIGKILL`"), Testability Matrix (rows `R3.AC5`, `R3.AC12`, `R3.AC15`, `R3.AC16`, `R3.AC21`)
  - Verification:
    - command: ["bash", "tests/hooks.test.sh", "R3.AC15"]
      expect_output: "ok    criterion holds (script-event-hooks R3.AC15)"
      covers: ["R3.AC15"]
    - command: ["bash", "tests/hooks.test.sh", "R3.AC16"]
      expect_output: "ok    criterion holds (script-event-hooks R3.AC16)"
      covers: ["R3.AC16", "NFR3"]
    - command: ["bash", "tests/hooks.test.sh", "R3.AC21"]
      expect_output: "ok    criterion holds (script-event-hooks R3.AC21)"
      covers: ["R3.AC21"]
    - command: ["bash", "tests/hooks.test.sh", "R3.AC5"]
      expect_output: "ok    wait_ms of the call that gave up after --timeout 1 is at least 1000 and at most its duration (script-event-hooks R3.AC5)"
      covers: ["R3.AC5"]
    - command: ["bash", "tests/hooks.test.sh", "R3.AC12"]
      expect_output: "ok    a waiter sent SIGTERM exits 143, and its span has exit_code 143 and no hold_ms (script-event-hooks R3.AC12)"
      covers: ["R3.AC12", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R7_AC9_SignalDuringFinalSpanEmit$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R7_AC9_SignalDuringFinalSpanEmit"
      covers: ["R3.AC12"]
  - Notes: in `bin/with-lock.sh`: `_telemetry_contended` and `_telemetry_signal` (set empty at step 1), the contended flag at the first try that finds the lock held by a live or not yet signed holder (after the checks that remove a stale lock), the traps after the lock with `_telemetry_signal=1`, and, while telemetry is enabled, the traps on `HUP`, `INT` and `TERM` before the lock with `_telemetry_die`, the `EXIT` trap before the lock that keeps the status and ignores the three signals while it writes the span (round 0, finding 0.7), and the poll sleep run in the background with `wait`; `wait_ms` to the end of a call that did not take the lock; `lock.contended` and `lock.outcome` in `with_lock_span`. While telemetry is disabled the wait loop and the traps are those of the first version, but the assignment `_telemetry_signal=1` in the traps after the lock. Where a check has several spans, it tells them apart by their `command`, in `full` capture. Checks:
    - `R3.AC15`: a holder keeps `plain`; a call `--poll 1 -- echo behind`, released once it waits, and a call `--timeout 1 --poll 1 -- echo gave-up`: `lock.contended` `{"boolValue": true}` on both. A call on a free resource, a call on a resource left dirty by a post hook that fails (exit 76), and a call on a resource whose lock was left by a dead process (exit 0; its standard error says the stale lock was removed): `false` on the three.
    - `R3.AC16`: nine calls, each with its own `command`: `-- true` (`completed`), `-- sh -c 'exit 7'` (`failed`), `--timeout 1 --poll 1` behind a holder (`wait_timeout`), a call on a dirty resource (`dirty`), `--run-timeout 1 -- sleep 30` with its output to `/dev/null` (`run_timeout`), a resource whose `hooks/<resource>.pre.sh` is `false` (exit 70, `failed`), a call sent `SIGTERM` while its command runs, as in `R3.AC13` (`interrupted`), a call sent `SIGTERM` while it waits behind a holder (`interrupted`; the call exits 143), and `-- sh -c 'exit 75'` on a free resource (exit 75, `failed`). Each span carries, as a string, the `lock.outcome` named in brackets.
    - `R3.AC21`: a call released after waiting behind a holder, and a call on a free resource: for each span, the absolute difference between `wait_ms + hold_ms` and (`endTimeUnixNano` − `startTimeUnixNano`) / 10⁶, computed by the test, is at most 2.
    - `R3.AC5`, added: a holder keeps `plain` until the test creates a file; the test reads its clock, runs `with-lock.sh plain --timeout 1 --poll 1 -- echo gave-up` (exit 75), and reads its clock again: the span's `wait_ms` is at least 1000 and at most the milliseconds between the two readings. The check's name is `wait_ms of the call that gave up after --timeout 1 is at least 1000 and at most its duration`.
    - `R3.AC12`, added: a holder keeps `plain`; a waiter `with-lock.sh plain --poll 1 -- echo waiter` in the background; once it waits, `kill -TERM <its pid>`: the waiter exits 143 (the status `wait` gives), and its span, the only one with that `command`, has `exit_code` 143 and no `hold_ms`. The check's name is `a waiter sent SIGTERM exits 143, and its span has exit_code 143 and no hold_ms`. The existing check of the two spans with `exit_code` 75 and 76 selects them by their `command`, so the span of the waiter does not change it.
    - `R3.AC12`, added (finding 0.7): `$F/bin/telemetry.py` moved to `$F/bin/telemetry-real.py` and replaced by a shell script that runs the real one with its arguments and keeps its status, and, after an `--emit span lock.run`, creates `$S/emitted` and sleeps 2 seconds before it exits. A holder keeps `plain` (its own span goes through the stand-in too; the check creates the holder's release file only at the end); `with-lock.sh plain --timeout 1 --poll 1 -- echo gave-up` in the background; once `$S/emitted` exists, `kill -TERM <the call's pid>`, which reaches `bin/with-lock.sh` while its `EXIT` trap waits for `--emit`. The `kill` returns 0, so the call was still running when the signal came (a call that had already ended would give one line and 75 on today's code too; round 0, finding 0.14); the call exits 75, and the spool has exactly one `lock.run` line whose `content.command` is `echo gave-up`: the check compares `<status of kill> <exit> [<exit_code of each such line>]` with `0 75 [75]`. Contrast in the same check: a call `--poll 1 -- echo waiter` sent `SIGTERM` while it waits writes one line with `exit_code` 143 through the same stand-in, so the stand-in passes records on. The check's name is `a SIGTERM while the span of a call that gave up is written leaves one lock.run line, and the call exits 75`.

- [x] 12. Name the agent of a call of `bin/with-lock.sh` and the holder it found
  - Requirements: `R3.AC17`, `R3.AC18`, `R3.AC19`, `R3.AC20`, `NFR7`, `C7`
  - Design: Architecture ("The agent, the holder and the outcome of a lock call": items 3 and 4, the fields `pane=` and `holder-root=`, `holder-pane=`, `holder-worktree=`, "`--emit` resolves them"; "The writer", the table of fields), Failure Modes And Tradeoffs ("A holder not yet signed", "A holder whose telemetry is disabled", "A factory reached through two paths"), Testability Matrix (rows `R3.AC17` to `R3.AC20`, gap line `R3.AC18`, `R3.AC19`)
  - Verification:
    - command: ["bash", "tests/hooks.test.sh", "R3.AC17"]
      expect_output: "ok    criterion holds (script-event-hooks R3.AC17)"
      covers: ["R3.AC17"]
    - command: ["bash", "tests/hooks.test.sh", "R3.AC18"]
      expect_output: "ok    criterion holds (script-event-hooks R3.AC18)"
      covers: ["R3.AC18", "NFR7", "C7"]
    - command: ["bash", "tests/hooks.test.sh", "R3.AC19"]
      expect_output: "ok    criterion holds (script-event-hooks R3.AC19)"
      covers: ["R3.AC19", "NFR7"]
    - command: ["bash", "tests/hooks.test.sh", "R3.AC20"]
      expect_output: "ok    criterion holds (script-event-hooks R3.AC20)"
      covers: ["R3.AC20"]
  - Notes: in `bin/with-lock.sh`: the `pane` file of the journal, written after `mkdir` succeeds and before `owner` while telemetry is enabled and `HERDR_PANE_ID` is not empty; the first lines of `root`, `head` and `pane` of the holder read once, at the first wait behind it; the four fields passed to `--emit`. In `scripts/telemetry.py#build_record`: `pane=`, `holder-root=`, `holder-pane=` and `holder-worktree=`, resolved through `state/panes.tsv` and `item_of`, and `realpath` of the two roots. Checks:
    - `R3.AC17`: `state/panes.tsv` with the rows of `wf-impl` (`p-7`) and `wf-rev` (`p-8`); calls with `HERDR_PANE_ID=p-7`, with `HERDR_PANE_ID=p-9` and without it, each with its own `command`: `agent.name` `wf-impl` on the first, no `agent.name` on the two others.
    - `R3.AC18`: a holder with `HERDR_PANE_ID=p-7` keeps `plain`; while it holds, `$LOCKS/plain.lock/pane` holds `p-7` and `owner`, `root` and `head` are there as the first version writes them (`C7`); a waiter with `HERDR_PANE_ID=p-8` and `--poll 1`, the holder released once the waiter waits: the waiter's span has `lock.holder.agent` = `wf-impl`; the holder's span, which found the resource free, has none. Contrast in the same check: a holder with telemetry disabled (`OTEL_EXPORTER_OTLP_ENDPOINT=` on its command line) and `HERDR_PANE_ID=p-7` leaves no `pane` file in its lock folder, and the call that waited behind it has no `lock.holder.agent`.
    - `R3.AC19`: `new_repo repo feat` and the row of item `B` (`item_row B feat`); the holder of `R3.AC18` started in `$WT`: the waiter's span has `lock.holder.item` = `B`; the same with the holder started in `$SCRATCH/outside`, not in git: no `lock.holder.item`.
    - `R3.AC20`: a second factory made by `scripts/factory-init.sh` in `$SCRATCH/factory2`, with the same `LOCK_DIR`, its own `state/panes.tsv` giving `wf-impl` the pane `p-7`, a worktree of item `B` on its board, and telemetry enabled; a holder of `plain` started from that factory's `bin/with-lock.sh` in that worktree with `HERDR_PANE_ID=p-7`; a waiter of the first factory with `HERDR_PANE_ID=p-8`: the waiter's span has `lock.holder.other_factory` `{"boolValue": true}`, and neither `lock.holder.agent` nor `lock.holder.item`. Contrast: the waiter of `R3.AC18`, run again in this check, has `lock.holder.agent` and no `lock.holder.other_factory`.

- [x] 13. Write a `factory.git.commit` log for each new commit of a worktree of the factory
  - Requirements: `R11.AC1`, `R11.AC2`, `R11.AC3`, `R11.AC4`, `R11.AC5`, `R11.AC6`, `R11.AC7`, `R11.AC8`, `R11.AC11`, `R11.AC13`, `NFR6`, `NFR7`, `C8`
  - Design: Architecture ("Commits in the sampler": the worktrees, the three runs of `git`, the record of a commit), Failure Modes And Tradeoffs ("The cost of the sample", "A commit pushed before any sample", "More than 1000 new commits"), Testability Matrix (rows `R11.AC1` to `R11.AC8`, `R11.AC11`, `R11.AC13`)
  - Verification:
    - command: ["bash", "tests/hooks.test.sh", "R11.AC1"]
      expect_output: "ok    criterion holds (script-event-hooks R11.AC1)"
      covers: ["R11.AC1", "C8"]
    - command: ["bash", "tests/hooks.test.sh", "R11.AC2"]
      expect_output: "ok    criterion holds (script-event-hooks R11.AC2)"
      covers: ["R11.AC2", "NFR7"]
    - command: ["bash", "tests/hooks.test.sh", "R11.AC3"]
      expect_output: "ok    criterion holds (script-event-hooks R11.AC3)"
      covers: ["R11.AC3"]
    - command: ["bash", "tests/hooks.test.sh", "R11.AC4"]
      expect_output: "ok    criterion holds (script-event-hooks R11.AC4)"
      covers: ["R11.AC4"]
    - command: ["bash", "tests/hooks.test.sh", "R11.AC5"]
      expect_output: "ok    criterion holds (script-event-hooks R11.AC5)"
      covers: ["R11.AC5"]
    - command: ["bash", "tests/hooks.test.sh", "R11.AC6"]
      expect_output: "ok    criterion holds (script-event-hooks R11.AC6)"
      covers: ["R11.AC6"]
    - command: ["bash", "tests/hooks.test.sh", "R11.AC7"]
      expect_output: "ok    criterion holds (script-event-hooks R11.AC7)"
      covers: ["R11.AC7"]
    - command: ["bash", "tests/hooks.test.sh", "R11.AC8"]
      expect_output: "ok    criterion holds (script-event-hooks R11.AC8)"
      covers: ["R11.AC8"]
    - command: ["bash", "tests/hooks.test.sh", "R11.AC11"]
      expect_output: "ok    criterion holds (script-event-hooks R11.AC11)"
      covers: ["R11.AC11", "NFR6"]
    - command: ["bash", "tests/hooks.test.sh", "R11.AC13"]
      expect_output: "ok    criterion holds (script-event-hooks R11.AC13)"
      covers: ["R11.AC13"]
  - Notes: in `scripts/telemetry.py`: `_commit_records()` called by `sample()` after the records of the board and before the spool is written; the worktrees of `wt/` but `_main` and names that start with `.`; the three runs of `git` with their environment, timeout and parsing; one `factory.git.commit` record per commit, oldest first, through `_log`. The worktree of a commit and `commits.txt` come in task 14: until then a check of this task reads its records by their `vcs.ref.head.revision`, and runs one sample per state of its repositories. Checks:
    - `R11.AC1`: `new_repo repo feat`, two commits in `$WT`; `--sample`: the spool gained two `factory.git.commit` records; `--once`: two logs with that `event.name` are received. Contrast: before the two commits, a `--sample` appended none.
    - `R11.AC2`: a commit made with `GIT_COMMITTER_DATE` set to a time one hour before the test's clock, written by the test as `@<epoch seconds> +0000`: the received log's `timeUnixNano` is that epoch second times 10⁹.
    - `R11.AC3`: `vcs.ref.head.revision` equals `git -C "$WT" rev-parse HEAD` read by the test after the commit.
    - `R11.AC4`: a branch `feat` checked out in `$WT` (`tgit -C "$WT" checkout -q -b feat`; `bin/worktree.sh` names its own branch with the prefix of the factory) and a commit on it: `vcs.ref.head.name` = `feat`; a second worktree `new_repo other det`, its `HEAD` detached with `git -C <it> checkout --detach`, then a commit there: its log has no `vcs.ref.head.name`.
    - `R11.AC5`: `worktree` = `<factory>/wt/repo/feat` in the received log (the exporter writes `<factory>` for the factory folder), and the spool record holds the path `pwd -P` gives for `$WT`.
    - `R11.AC6`: a branch `side` with one commit, merged into `feat` in `$WT` with `tgit merge --no-ff side`: the merge commit's log has `factory.git.merge` `{"boolValue": true}`; the commit of `side` has `false`.
    - `R11.AC7`: one commit that adds `three.txt` of 3 lines, removes 2 lines of `README` (which the check made of 4 lines in an earlier commit, pushed to `origin` so it is not new), and adds `blob.bin` with a NUL byte: `factory.git.files_changed` 3, `factory.git.lines_added` 3, `factory.git.lines_deleted` 2, as integers.
    - `R11.AC8`: the merge commit of `R11.AC6`: none of the three counts.
    - `R11.AC11`: a commit whose subject is `subject-marker-8d2e`: with `FACTORY_OTEL_CAPTURE=full` its log has `factory.git.subject` holding the marker; again in a new factory with the capture unset: the log is received and no received request text holds the marker.
    - `R11.AC13`: a second worktree `wt/repo/broken` whose `.git` file names a folder that does not exist, beside `$WT` with one new commit: `--sample` appends the record of that commit and its standard error has no line `Traceback`; the same sample, from the same state saved with `cp -Rp`, run after `wt/repo/broken` is removed, exits with the same status.

- [x] 14. Give each commit to the worktree whose own line of work holds it, with its item and its agent, and record it once
  - Requirements: `R11.AC9`, `R11.AC10`, `R11.AC12`
  - Design: Architecture ("Commits in the sampler": "The worktree of a commit", the fields `item` and `agent.name` of the record, "The commits recorded"), Failure Modes And Tradeoffs ("`commits.txt` removed"), Testability Matrix (rows `R11.AC9`, `R11.AC10`, `R11.AC12`, gap lines `R11.AC9`, `R11.AC12`)
  - Verification:
    - command: ["bash", "tests/hooks.test.sh", "R11.AC9"]
      expect_output: "ok    criterion holds (script-event-hooks R11.AC9)"
      covers: ["R11.AC9"]
    - command: ["bash", "tests/hooks.test.sh", "R11.AC10"]
      expect_output: "ok    criterion holds (script-event-hooks R11.AC10)"
      covers: ["R11.AC10"]
    - command: ["bash", "tests/hooks.test.sh", "R11.AC12"]
      expect_output: "ok    criterion holds (script-event-hooks R11.AC12)"
      covers: ["R11.AC12"]
  - Notes: in `scripts/telemetry.py`: every worktree read before any record is made; the worktree of a commit, by the `rev-list --first-parent` run first and then the `log` run, each in the order of the paths; `item_of` of that worktree and the one holder of its item from `read_items()`; `state/telemetry/commits.txt` read whole (lines of 40 or 64 lowercase hex only) and appended with one `os.write` on an `O_APPEND` descriptor under `sample.lock`, after the spool is written. Checks:
    - `R11.AC9`: `new_repo repo feat` with the row of item `B`, and the worktree `wt/repo/_integration` of the same repository (`bin/worktree.sh integration repo "$SCRATCH/checkout-repo"`); a commit in `feat`, a sample: its log has the test's `trace_id` of item `B`; a commit in `_integration`, a sample: the `trace_id` of the round. Then, with no sample between: a commit in `feat`, `_integration` merges `feat` with `tgit merge --no-ff`, a sample: the commit of `feat` has the `trace_id` of item `B`, and the merge commit that of the round.
    - `R11.AC10`: the row of item `B` with the Holder cell `wf-impl`: the log of the commit of `feat` has `agent.name` = `wf-impl`; the Holder cell `wf-impl, wf-spec` and a new commit: no `agent.name`; the commit of `_integration`: no `agent.name`.
    - `R11.AC12`: after the sample of `R11.AC1`, a second `--sample` with no new commit appends no `factory.git.commit` record, and `commits.txt` holds the two identifiers the test read; `feat` merged into a worktree `wt/repo/other` with `tgit merge --no-ff`, then a sample: one record, whose `vcs.ref.head.revision` is the merge commit, and none for the two commits of `feat`. Then `lifecycle.json` replaced by `not json` and a sample: no record is appended, and the damaged file is set aside as `lifecycle.json.bad` (the commits survive a damaged `lifecycle.json`, finding 0.4). Then `lifecycle.json` damaged again, a new commit in `$WT`, and a sample: exactly one record is appended, whose `vcs.ref.head.revision` is that commit, so a sampler that skips the commits after a damaged `lifecycle.json` fails (round 0, finding 0.12).

- [x] 15. Export the histograms of the waits and holds of a lock and the counters of the code produced, per batch
  - Requirements: `R10.AC1`, `R10.AC2`, `R10.AC3`, `R10.AC4`, `R10.AC5`, `R10.AC6`, `R12.AC1`, `R12.AC2`, `R12.AC3`, `R12.AC4`, `NFR8`
  - Design: Architecture ("Histograms and counters in the export": the observations, their attributes, `histogram_metric`, `sum_metric`, "Times of a point"), Failure Modes And Tradeoffs ("`cursors.json` lost or set aside"), Shared files (`_export_spool`, `cursors.json`), Testability Matrix (rows `R10`, `R12`, gap lines `R10.AC4`, `R12.AC3`, `R10.AC5`, `R12.AC4`)
  - Verification:
    - command: ["bash", "tests/hooks.test.sh", "R10.AC1"]
      expect_output: "ok    criterion holds (script-event-hooks R10.AC1)"
      covers: ["R10.AC1"]
    - command: ["bash", "tests/hooks.test.sh", "R10.AC2"]
      expect_output: "ok    criterion holds (script-event-hooks R10.AC2)"
      covers: ["R10.AC2"]
    - command: ["bash", "tests/hooks.test.sh", "R10.AC3"]
      expect_output: "ok    criterion holds (script-event-hooks R10.AC3)"
      covers: ["R10.AC3", "NFR8"]
    - command: ["bash", "tests/hooks.test.sh", "R10.AC4"]
      expect_output: "ok    criterion holds (script-event-hooks R10.AC4)"
      covers: ["R10.AC4"]
    - command: ["bash", "tests/hooks.test.sh", "R10.AC5"]
      expect_output: "ok    criterion holds (script-event-hooks R10.AC5)"
      covers: ["R10.AC5"]
    - command: ["bash", "tests/hooks.test.sh", "R10.AC6"]
      expect_output: "ok    criterion holds (script-event-hooks R10.AC6)"
      covers: ["R10.AC6"]
    - command: ["bash", "tests/hooks.test.sh", "R12.AC1"]
      expect_output: "ok    criterion holds (script-event-hooks R12.AC1)"
      covers: ["R12.AC1"]
    - command: ["bash", "tests/hooks.test.sh", "R12.AC2"]
      expect_output: "ok    criterion holds (script-event-hooks R12.AC2)"
      covers: ["R12.AC2", "NFR8"]
    - command: ["bash", "tests/hooks.test.sh", "R12.AC3"]
      expect_output: "ok    criterion holds (script-event-hooks R12.AC3)"
      covers: ["R12.AC3"]
    - command: ["bash", "tests/hooks.test.sh", "R12.AC4"]
      expect_output: "ok    criterion holds (script-event-hooks R12.AC4)"
      covers: ["R12.AC4"]
  - Notes: before this task, the merge of `session-trace-hierarchy` (Conventions, "Shared code"). In `scripts/telemetry.py`: `_export_spool` keeps the records of a batch and appends to its metrics the points of `derived_metrics(records, cfg)`; `histogram_metric` and `sum_metric`; the key `series` of `cursors.json`, saved with the cursor of the batch after every request got a 2xx, and replaced by an empty object when it is not an object of non-negative integers. Checks:
    - `R10.AC1`: a call released after waiting behind a holder, a call on a free resource and a call that gives up after `--timeout 1`, then `--once`: the counts of the received `factory.lock.wait.duration` points add up to 3, and their sums to the three `wait_ms` of the received spans divided by 1000, within 0.003.
    - `R10.AC2`: two calls that take the lock and one that gives up: the counts of `factory.lock.held.duration` add up to 2, their sums to the two `hold_ms` divided by 1000, within 0.002.
    - `R10.AC3`: `item_row B feat`, `state/panes.tsv` with `wf-impl` at `p-7`; a call on `res-a` in `$WT` with `HERDR_PANE_ID=p-7`, and a call on `res-b` in `$SCRATCH/outside` without `HERDR_PANE_ID`: the wait points have the attributes `lock.resource` `res-a`, `lock.outcome` `completed`, `factory.item.id` `B`, `agent.name` `wf-impl`, and `lock.resource` `res-b`, `lock.outcome` `completed` and no other; no point has an attribute whose value holds `/`.
    - `R10.AC4`: a call released about 2 seconds after it starts waiting, then `--once`: every point of both histograms has `aggregationTemporality` 1 and `explicitBounds` `[0.1, 1, 5, 15, 30, 60, 120, 300, 600, 900, 1800, 3600]`, a literal of the test; the wait point's `bucketCounts` has its one observation in the bucket that the test computes from the received `wait_ms` and that list (the third, between 1 and 5); its `startTimeUnixNano` is before its `timeUnixNano`. A second call on the same resource, by the same caller, then a second `--once`: the new wait point of the same attributes starts at the `timeUnixNano` of the first.
    - `R10.AC5`: two calls, `--once`, one call, `--once`: the counts of the wait points over both cycles add up to 3. Then one call with the mock answering 503, `--once` (fails), the mock answering 200, `--once`: the counts received in the requests answered 200 add up to the one call of that run.
    - `R10.AC6`: a spool with only the record of an `approve.sh` call (a `walden.approve` span): the metrics requests of `--once` hold neither histogram. Contrast: a `with-lock.sh` call and a second `--once` send `factory.lock.wait.duration`.
    - `R12.AC1`: two commits with 3 and 5 added lines, 2 and 0 deleted lines, 1 and 2 files, a `--sample`, `--once`: the points of `factory.code.lines_added`, `factory.code.lines_deleted` and `factory.code.files_changed` add up to 8, 2 and 3.
    - `R12.AC2`: commits of `wt/repo/feat` of item `B`, whose Holder cell is `wf-impl`, and one commit of `wt/repo/_integration`: the points have the attributes `factory.item.id` `B` with `agent.name` `wf-impl`, and no attribute.
    - `R12.AC3`: the points of `R12.AC1` are in a `sum` with `isMonotonic` true and `aggregationTemporality` 1, each with `startTimeUnixNano` before `timeUnixNano`.
    - `R12.AC4`: one commit, `--sample`, `--once`; a second commit, `--sample`, `--once`: the points of `factory.code.lines_added` over both cycles add up to the lines the test added in the two commits.

- [x] 16. Name the new records and metrics, and `commits.txt`, in the telemetry section of the running guide
  - Requirements: `C9`
  - Design: Architecture (Files: `references/running.md`), Shared files (`references/running.md` section 11)
  - Verification:
    - command: ["python3", "-B", "-c", "import re; t = open('references/running.md', encoding='utf-8').read(); s = t.split('## 11. Telemetry', 1)[1].split('\\n## ', 1)[0]; rows = dict((m.group(1), m.group(2).strip()) for m in re.finditer(r'^\\| `([^`]+)` \\| ([^|]+)\\|', s, re.M)); want = {'factory.git.commit': 'log', 'factory.lock.wait.duration': 'metric', 'factory.lock.held.duration': 'metric', 'factory.code.lines_added': 'metric', 'factory.code.lines_deleted': 'metric', 'factory.code.files_changed': 'metric'}; bad = [n for n in sorted(want) if rows.get(n) != want[n]] + ([] if 'commits.txt' in rows else ['commits.txt']); print('running.md names the records, the metrics and commits.txt of script-event-hooks' if not bad else 'missing or wrong: %s' % bad)"]
      expect_output: "running.md names the records, the metrics and commits.txt of script-event-hooks"
      covers: ["C9"]
  - Notes: in section 11 of `references/running.md`: rows of the table "What is exported" for `factory.git.commit` (kind `log`, written by a sample of `bin/telemetry.py`, from the worktrees of the factory, in the trace of the item of its worktree, else the round), `factory.lock.wait.duration` and `factory.lock.held.duration` (kind `metric`, made by the export from the `lock.run` spans) and the three `factory.code.*` counters (kind `metric`, made by the export from the `factory.git.commit` logs); a sentence that the points of these five metrics are deltas, to be summed per series; and a row of the table "Files on the machine" for `commits.txt`. The rows that other revisions of the round add to the same tables are kept at each merge. The step reads the two tables of section 11 for the six names, the kind of each, and `commits.txt`; `tests/lint.sh` and `tests/telemetry-round.test.sh` (task 10) read the same section.

- [x] 17. Read `--timeout`, `--poll` and `--run-timeout` as whole seconds, and refuse any other value with exit 2
  - Requirements: `R13.AC4`, `R13.AC5`
  - Design: Architecture ("The limits of a call": "Whole seconds", revision `setup-out`), Failure Modes And Tradeoffs ("The messages change"), Testability Matrix (rows `R13.AC4`, `R13.AC5`)
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R1_AC3_WholeSecondsValidation$", "./internal/cli"]
      expect_output: "--- PASS: TestLock_R1_AC3_WholeSecondsValidation"
      covers: ["R13.AC4", "R13.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R1_AC2_InvalidResourceName$", "./internal/cli"]
      expect_output: "--- PASS: TestLock_R1_AC2_InvalidResourceName"
      covers: ["R13.AC5"]
  - Notes: first the frame of `tests/with-lock.test.sh` (the selector, `clock`, `within`, the eleven function names, each still failing until its task), then `seconds <option> <value>` in `bin/with-lock.sh`: digits only, leading zeros dropped (an empty rest is 0), more than 9 digits taken as 999999999, `--poll` at least 1, otherwise `with-lock: <option> needs whole seconds` (`, at least 1` for `--poll`) on standard error and exit 2, before the call is accepted; the `${2:?…}` expansions go. Checks:
    - `R13.AC4`: a holder keeps `r4`; six calls through `within 5`, each `-- touch <marker>`: `--timeout nope`, `--timeout 1.5`, `--timeout ""`, `--poll 0.5`, `--poll 0`, `--poll -1`. Each exits 2 in under 1 second by the test's clock, the marker is absent, and the holder's `owner` file is the one the test read before the calls. Contrast in the same function, once the holder of `r4` is stopped: `--timeout 08 --poll 1 -- touch <marker>` exits 0 and creates the marker (round 0 of the tasks, finding 0.12).
    - `R13.AC5`: the error files of the six calls: each has exactly one line that starts with `with-lock:` and holds the option given (`--timeout` or `--poll`).

- [x] 18. Give up a wait within one second of `--timeout`, whatever `--poll` is
  - Requirements: `R13.AC1`, `R13.AC2`, `R13.AC3`, `NFR9`
  - Design: Architecture ("The limits of a call": "The wait", revision `setup-out`), Testability Matrix (rows `R13.AC1` to `R13.AC3`, gap lines `R13.AC1`, `R13.AC2`, `R13.AC4` and `R13.AC3`, `R13.AC10`, `R13.AC11`)
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC8_WaitTimeoutExactness$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC8_WaitTimeoutExactness"
      covers: ["R13.AC1", "R13.AC2", "NFR9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R7_AC2_LockRunSpanAllOutcomesAndExporterContract$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R7_AC2_LockRunSpanAllOutcomesAndExporterContract"
      covers: ["R13.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC9_AcquireBeforeTimeout$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC9_AcquireBeforeTimeout"
      covers: ["R13.AC3"]
  - Notes: the loop keeps `waited`; before each sleep `nap=$POLL`, capped at `TIMEOUT - waited` when `TIMEOUT` is greater than 0; it prints `waiting ${nap}s`, sleeps `nap` (the backgrounded `sleep` and `wait` while telemetry is enabled), adds `nap` to `waited`; the test of the limit stays after the try. Checks:
    - `R13.AC1`: a holder keeps `r1`; `within 10 … with-lock.sh r1 --timeout 1 -- true` with telemetry disabled, then with `OTEL_EXPORTER_OTLP_ENDPOINT` set to a port of `127.0.0.1` where nothing listens: each exits 75, and each duration by the test's clock is at least 1 and under 2 seconds.
    - `R13.AC2`: a holder that releases `r2` 3 seconds after it starts; `within 10 … with-lock.sh r2 --timeout 1 --poll 30 -- touch <marker>` exits 75; the test then waits for the holder to end, and the marker is absent.
    - `R13.AC3`: a holder of `r3` that ends when the test creates `go`; `with-lock.sh r3 --timeout 3 --poll 1 -- touch <marker>` in the background, with its errors in a file; `go` once that file says it waits: the call exits 0 and the marker exists. This holds on today's code (gap line); the step fails today only because its line is not printed.

- [x] 19. Run the command of `--run-timeout` in a process group of its own, and end the whole group at the limit and on a signal
  - Requirements: `R13.AC6`, `R13.AC7`, `R13.AC8`, `R13.AC9`, `R13.AC10`, `R13.AC11`, `NFR9`
  - Design: Architecture ("The limits of a call": "The process group of the command", revision `setup-out`), Options Considered (10 to 13), Failure Modes And Tradeoffs, Testability Matrix (rows `R13.AC6` to `R13.AC11`)
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R5_AC1_RunTimeoutFastExitAndEmptyStdin$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R5_AC1_RunTimeoutFastExitAndEmptyStdin"
      covers: ["R13.AC6", "R13.AC10", "R13.AC11", "NFR9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R5_AC2_RunTimeoutKillsProcessGroup$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R5_AC2_RunTimeoutKillsProcessGroup"
      covers: ["R13.AC6", "R13.AC7", "R13.AC8", "NFR9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R5_AC4_SignalsDuringHold$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R5_AC4_SignalsDuringHold"
      covers: ["R13.AC9", "NFR9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R5_AC5_SignalMaskingDuringPostHook$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R5_AC5_SignalMaskingDuringPostHook"
      covers: ["R13.AC9", "NFR9"]
  - Notes: the command started as the design writes it, one command per line: `set -m`, `"$@" < /dev/null &`, `_with_lock_cmd_pid=$!`, `_with_lock_cmd_group=$_with_lock_cmd_pid`, `set +m` (round 0 of the tasks, finding 0.11); `end_group <pgid>` (TERM, CONT, up to 5 one-second checks of `kill -0 -- -<pgid>`, KILL, up to 5 more, then the line `with-lock: processes of the command still run after SIGKILL (group <pgid>)`); the timer ignores TERM and INT once its sleep is over and calls `end_group` on the group; the call kills and waits for the timer, then clears the group unless `$LOCK/timed-out` exists and the group is not empty; `release` stops and waits for the timer, then ends what is left of the group and clears it. Checks:
    - `R13.AC6`: `within 10 … with-lock.sh r6 --run-timeout 1 -- sh -c 'sleep 300 & echo $! > <pid file>; wait'`: exit 124, duration under 6 seconds by the test's clock, and `kill -0` on the pid fails.
    - `R13.AC7`: the same call, `r7` with a post hook that writes `running` or `gone` for that pid: the post hook's file holds `gone`.
    - `R13.AC8`: `within 15 <out> <err> with-lock.sh r8 --run-timeout 1 -- sh -c 'trap "" TERM; sleep 30 & echo $! > <pid file>; wait'` (the child of the design's row): exit 124, duration under 10 seconds, the child gone. Without a group, `within` ends the call at 15 seconds and the check fails on its duration (finding 0.8).
    - `R13.AC9`: each call is started in the background under `set -m`, with its output in files; after its signal the check waits for it at most 15 seconds, then sends `SIGKILL` to its group and fails (finding 0.8). `with-lock.sh r9 --run-timeout 60 -- sh -c 'sleep 300 & echo $! > <pid file>; wait'`, `SIGTERM` to the call once the pid file exists: exit 143, the post hook's file `gone`, the child gone; the same with `SIGHUP`: 129. Third run, the window of round 0 finding 0.1: `--run-timeout 1` with `sh -c "sh -c 'trap \"\" TERM; exec sleep 300' & echo \$! > <pid file>; wait"`; the check waits (`wait_for`) for `$LOCKS/r9.lock/timed-out`, which the timer writes before it ends the group, then sends `SIGTERM` to the call, so the signal comes inside the window by construction and not after a fixed time (finding 0.10): exit 143, the post hook's file `gone`, the child gone.
    - `R13.AC10`: `--run-timeout 10 -- sh -c 'exit 7'` exits 7; `--run-timeout 10 -- true` exits 0.
    - `R13.AC11`: `printf 'line\n' | with-lock.sh r11 --run-timeout 10 -- sh -c 'read -r x; echo "[$x]"'` prints `[]`.

- [x] 20. Say the limits in help, and prove `bin/factory lock` limit handling (updated in `setup-out`)
  - Requirements: `C10`
  - Design: Architecture ("The limits of a call", revision `setup-out`), Verification Plan
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R1_AC5_HelpBeforeDash$", "./internal/cli"]
      expect_output: "--- PASS: TestLock_R1_AC5_HelpBeforeDash"
      covers: ["C10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC8_WaitTimeoutExactness$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC8_WaitTimeoutExactness"
      covers: ["R13.AC1", "C10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R5_AC1_RunTimeoutFastExitAndEmptyStdin$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R5_AC1_RunTimeoutFastExitAndEmptyStdin"
      covers: ["R13.AC6", "R13.AC11", "C10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R5_AC2_RunTimeoutKillsProcessGroup$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R5_AC2_RunTimeoutKillsProcessGroup"
      covers: ["R13.AC6", "C10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R5_AC4_SignalsDuringHold$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R5_AC4_SignalsDuringHold"
      covers: ["R13.AC9", "C10"]
  - Notes: the usage comment at the top of `scripts/with-lock.sh` says that `--timeout` and `--poll` take whole seconds, that a call gives up within one try of its limit whatever `--poll` is, and that `--run-timeout` ends the whole process group of the command. The second step is the feature's own end-to-end proof: the whole file, the checks of before and the eleven functions, which prints the line of `R13.AC11` last and exits 0 only when every check passed; it is not the whole suite (`tests/run.sh` runs at integration, on the merged tree). Bash 3.2: the CI job `tests (macos-latest)` runs this file; the premise of `set -m` on bash 3.2.57 was measured before these tasks (operator's question 5).

- [x] 21. Give each record of an item the attribute `factory.item.id`, and refuse it as a field of `--emit`
  - Requirements: `R14.AC1`, `R14.AC2`, `R14.AC3`, `C11`
  - Design: Architecture ("The item of a worktree", revision `item-id-records`), Options Considered (15), Failure Modes And Tradeoffs ("records written before the revision"), Verification Plan (revision `item-id-records`), Testability Matrix (rows `R14.AC1` to `R14.AC3`, gap line `R14`), Shared files
  - Verification:
    - command: ["bash", "tests/hooks.test.sh", "R14.AC1"]
      expect_output: "ok    criterion holds (script-event-hooks R14.AC1)"
      covers: ["R14.AC1", "C11"]
      timeout: 3m
    - command: ["bash", "tests/hooks.test.sh", "R14.AC2"]
      expect_output: "ok    criterion holds (script-event-hooks R14.AC2)"
      covers: ["R14.AC2", "C11"]
      timeout: 3m
    - command: ["bash", "tests/hooks.test.sh", "R14.AC3"]
      expect_output: "ok    criterion holds (script-event-hooks R14.AC3)"
      covers: ["R14.AC3", "C11"]
      timeout: 3m
  - Notes: `build_record`: when `item-of` gives an item, `record["item"]` as now and `attrs["factory.item.id"] = item`; a field of any kind (`s:`, `i:`, `b:`, `ms:`, `c:`) named `factory.item.id` raises `BadField`, so `--emit` exits 2 and appends nothing. `_commit_record`: `"factory.item.id": item` in `attrs` when `item` is set. No bash hook changes, the spool stays version 1, the export does not change (`C11`). Checks:
    - `R14.AC1`: `worktree_setup` (item `B` for `feat`); in `$WT`, a call of `bin/with-lock.sh` and a call stopped by `--run-timeout 1`; `approve feat requirements "$WT"`; `pf "$WT"`; `--once`. Two `lock.run` spans, the incident log, `walden.approve` and `delivery.preflight` are received, each with `factory.item.id` = `B` and the `traceId` `item_trace B`.
    - `R14.AC2`: `integration_setup` and the commits of `c_R11_AC9` (one of `feat`; one of `feat` merged into `_integration` before any sample); samples; `--once`: the two `factory.git.commit` logs carry `factory.item.id` = `B`.
    - `R14.AC3`: `integration_setup` first, `agents_setup` last (both write `$SCRATCH/fake/herdr`; the stand-in of `agents_setup`, kept, answers `agent add` and the `agent list` of the sample; the check asserts that `bin/agents.py add` and the sample each exit 0). `notify_setup` (which copies `scripts/notify.sh` into the scratch factory and puts its stand-ins first in `PATH`) and `close_setup` (which makes the product `$P` that `close_py` passes with `--product`) also run before the calls (round 0 of the tasks, finding 0.7). A call of `bin/with-lock.sh` from a folder outside any worktree, one from a worktree that no row names (the row of `feat` removed), `bin/notify.sh`, `bin/agents.py add`, `close_py`, a commit of `_integration` and a sample, `--once`: each record is received, and none carries `factory.item.id`. Then `bin/telemetry.py --emit span probe start=1` from a folder outside any worktree with each kind of field named `factory.item.id`, one call each: `s:factory.item.id=Y`, `i:factory.item.id=1`, `b:factory.item.id=true`, `ms:factory.item.id=1,2` and `c:factory.item.id=Y`. Each exits 2 and leaves the spool's line count as it was, so a refusal written for some kinds only fails the check (round 0 of the tasks, finding 0.6). Only this last part fails on today's code once the criterion is in the list (gap line `R14`).

- [x] 22. Keep the lock while the process group of a holder that is gone still runs
  - Requirements: `R13.AC12`, `R13.AC13`, `R13.AC14`, `R13.AC15`, `R13.AC16`, `NFR9`, `C10`
  - Design: Architecture ("The limits of a call", revision `setup-out`), Options Considered (13), Failure Modes And Tradeoffs (code review 1.1), Verification Plan, Testability Matrix (rows `R13.AC12` to `R13.AC16`)
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R5_AC6_OrphanedGroupHoldsLock$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R5_AC6_OrphanedGroupHoldsLock"
      covers: ["R13.AC12", "R13.AC13", "R13.AC14", "NFR9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R5_AC7_OrphanedGroupReleaseOrDirty$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R5_AC7_OrphanedGroupReleaseOrDirty"
      covers: ["R13.AC13", "NFR9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R6_AC8_ClearRefusesLiveHolderOrGroup$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R6_AC8_ClearRefusesLiveHolderOrGroup"
      covers: ["R13.AC15", "NFR9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R6_AC4_RecoverHappyPath$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R6_AC4_RecoverHappyPath"
      covers: ["R13.AC16"]
    - command: ["sh", "-c", "grep -F 'of a holder that is gone' references/running.md | grep -F 'pgrep -l -g' | grep -q 'kill -- -' && echo running-md-names-the-group-of-a-holder-that-is-gone"]
      expect_output: "running-md-names-the-group-of-a-holder-that-is-gone"
      covers: ["C10"]
  - Notes:
    - `scripts/with-lock.sh`, as the design writes it:
      - the start of the job under `set -m`: `sh -c 'echo "$$" > "$1" && shift && exec "$@"' with-lock "$LOCK/group" "$@" < /dev/null &`;
      - `group_runs`, and `holder_runs` asking it once the pid is gone;
      - the wait loop's test of a dead holder, `[ -n "$pid" ] && ! holder_runs`, in place of its own `kill -0`;
      - the waiting line `is held by process group <g> of a holder that is gone (<owner>)` when the pid is gone and the group runs;
      - the lines of `--clear` and `--recover` for that case;
      - `rm -f "$LOCK/group"` where the call lets the group go: next to `_with_lock_cmd_group=""` after the wait for the command, and in `release` after the `end_group` of a signal (round 0 of the guard, finding 2.1);
      - one sentence of the usage comment: the lock stays held while a process of the command's group runs after its call is gone.
    - `references/running.md`, section 5: the row of the design ("The runbook"), after the row of a dirty resource (finding 2.5).
    - `tests/with-lock.test.sh`, the five functions of the design's Verification Plan. The design's shared setting is built by each function for itself, through one helper, so that a function run alone has its setting and no function ends the setting of another (round 0 of the guard, finding 2.8; the observations and expected values of the design do not change):
      - `orphan <resource>` starts `with-lock.sh <resource> --run-timeout 60 -- sh -c 'sleep 300 & echo $! > <pid file>; sleep 2'` under `set -m`, with its output in files, waits for the pid file (at most 10 seconds, else the check fails), sends `kill -KILL -- -<pid of the call>`, waits for the call, adds the child's pid to `BG_PIDS`, and leaves the child's pid in a variable (findings 2.2 and 2.4);
      - the group of the child is read with `ps -o pgid= -p <child>`, stripped of blanks.
    - `r13_ac12`: `orphan r12`, then `within 10 with-lock.sh r12 --timeout 4 --poll 1 -- touch <marker>`, past the end of the command's first process: 75, no marker, the child runs.
    - `r13_ac13`: `orphan r13` (the test writes its post hook) and `orphan r17` (no hooks). First a call on `r13` while its child runs: 75, no `$LOCKS/r13.dirty`. Then it kills both children and runs the call on `r17` (0, marker) and on `r13` (76, `$LOCKS/r13.dirty`).
    - `r13_ac14`: `orphan r14`, then its own waiting call, the call of `r13_ac12` on `r14`; its error file has the line with `process group` and the group of the child.
    - `r13_ac15`: `orphan r15`, reads `$LOCKS/r15.lock/owner`, then `with-lock.sh r15 --clear` while the child runs: 1, and the owner file still there and unchanged.
    - `r13_ac16`: `r16` with a pre hook that saves a file in `LOCK_STATE` (`--recover` refuses without one, as today) and a post hook that fails until the test creates `allow`; the call `--run-timeout 60 -- sh -c 'sleep 300 & echo $! > <pid file>'` ends at once and leaves `$LOCKS/r16.dirty`; after `allow`, `--recover` while the child runs: 0, and no `r16.dirty`.
    - The expected values are the statuses of the requirements and what the test wrote or read from `ps`, never the `group` file.
    - Cost: about 16 seconds for the five, of which 12 for the three `--timeout 4` calls of `r13_ac12`, `r13_ac13` and `r13_ac14` (the design says 12 for its shared setting; each function now waits for itself).
    - The sixth step reads the runbook row. The seventh reads the script: the job writes its group, `group_runs` exists, the usage comment names the group and a holder that is gone, and there is no `setsid`.
    - The eighth is the feature's own end-to-end proof, the whole file, whose last function is now `r13_ac16`. Task 20's step, which expects the line of `R13.AC11`, still holds.

- [x] 23. Give a busy lock to the live call that has waited longest, and put a call that asks while others wait behind them
  - Requirements: `R15.AC1`, `R15.AC2`, `R15.AC6`, `R13.AC3`, `NFR10`, `C12`
  - Design: Architecture ("The queue of a resource", revision `setup-out`), Options Considered (16 to 22), Failure Modes And Tradeoffs (revision `lock-queue`), Verification Plan, Testability Matrix (rows `R13.AC3`, `R15.AC1`, `R15.AC2`, `R15.AC6`)
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC1_QueueJoin$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC1_QueueJoin"
      covers: ["R15.AC1", "NFR10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC3_FIFOOrderAndMonotonicTurns$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC3_FIFOOrderAndMonotonicTurns"
      covers: ["R15.AC1", "R15.AC2", "R15.AC6", "NFR10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC9_AcquireBeforeTimeout$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC9_AcquireBeforeTimeout"
      covers: ["R13.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC10_Interop050$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC10_Interop050"
      covers: ["R15.AC6", "C12"]
  - Notes:
    - First the frame of the revision in `tests/with-lock.test.sh` (`CRITERIA`, the dispatch, `begin_crit`, the helpers of the conventions, the seven function names, each failing until its task), then the code.
    - `scripts/with-lock.sh`, as the design writes it: `QUEUE="$LOCKS/$RESOURCE.queue"`, `TURN` empty until the call joins; `queue_join` (`[ -d "$QUEUE" ] || mkdir -p "$QUEUE"`, the largest number by a glob and `10#<name>`, the line `<pid> <factory folder>` written to `$LOCKS/.<resource>.queue.<pid>`, `ln` of that file to the next free number, the line `with-lock: cannot join the queue of <resource>: waiting without a turn` when `ln` fails and the name does not exist); `queue_ahead` (`AHEAD` and `FIRST`; a pid that does not run, or `$$` under a number that is not the call's turn, is a call that is gone, whose file is read again and removed with its own file only when it still holds that pid, not the own file of `$$`; the link of the call's turn again when its name is missing or holds another pid); `queue_leave` (`$QUEUE/<turn>` only when it holds `$$`, and the call's own file, in one `rm -f`); the wait loop of the design, with `mkdir` of the lock only when `AHEAD` is 0, `queue_join` after the first try that fails, the checks of a dead holder, of an unsigned lock and the reading of the holder found under `[ -d "$LOCK" ]`, and `queue_leave` once the lock is taken; `trap queue_leave EXIT` before the loop while telemetry is disabled, `queue_leave` in the telemetry `EXIT` trap (after it ignores the three signals, before `with_lock_span`) and in `_telemetry_die`; `trap release EXIT` replacing both once the lock is taken. Builtins, `mkdir`, `ln` and `rm` only (`C12`).
    - Checks, as the design writes them:
      - `r15_ac1`: `gate q1`; W1 `--poll 5`, W2 `--poll 2`, W3 `--poll 1`, each started once the one before waits and one second has passed, each `-- sh -c 'echo <name> >> "$1"; sleep 1' sh <order>`, with `<order>` the absolute path `$SCRATCH/q1/order`; `go` once W3 waits. The three exit 0, `order` holds `W1`, `W2`, `W3`, one per line, and `queue_empty q1` holds. Without `queue_leave` once the lock is taken, the order and the lines still hold and the folder keeps three files (the reviewer's mutant, round 0 of the tasks). Today's code gives `W2 W3 W1` (design, finding 0.1).
      - `r15_ac2`: one `start_bg` of the chain `sh -c "<with-lock> q2 --poll 1 -- sh -c 'touch <started>; sleep 3; echo chain >> <order>'; <with-lock> q2 --poll 1 -- sh -c 'echo chain >> <order>'"`, with `<started>` and `<order>` the absolute paths `$SCRATCH/q2/started` and `$SCRATCH/q2/order`; once `started` exists and one second has passed, a call with `--poll 2` whose command appends `waiter` to `<order>`. Both exit 0, `order` holds `chain`, `waiter`, `chain`, and `queue_empty q2` holds. Today: `chain`, `chain`, `waiter`.
      - `r15_ac6`: a second scratch factory made as `c_R3_AC20` of `tests/hooks.test.sh` makes it (`scripts/factory-init.sh`, then `LOCK_DIR` of its `factory.env` set to `$LOCKS`); `gate q6` from the first; a call of the second with `--poll 3` appending `second`; once it waits and one second has passed, a call of the first with `--poll 1` appending `first`; `go`. Both exit 0, `order` (`$SCRATCH/q6/order`) holds `second`, then `first`, and `queue_empty q6` holds. Today: `first`, `second`.
    - `R13.AC3` keeps its check (the lock becomes the turn of the only waiting call when the holder ends); its step holds today and guards the condition `AHEAD is 0` of the loop. The task fails today through the three other steps.

- [x] 24. Pass the turn of a call that is gone, take a free lock at once, and remove the files of a call when it ends
  - Requirements: `R15.AC3`, `R15.AC4`, `R15.AC5`, `NFR10`
  - Design: Architecture ("The queue of a resource", revision `setup-out`), Failure Modes And Tradeoffs, Verification Plan, Testability Matrix (rows `R15.AC3` to `R15.AC5`)
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC2_QueueLeaveOnAllExits$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC2_QueueLeaveOnAllExits"
      covers: ["R15.AC3", "NFR10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC4_DeadAndOwnPIDEviction$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC4_DeadAndOwnPIDEviction"
      covers: ["R15.AC3", "R15.AC5", "NFR10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC5_ExternalTurnDeletionSelfHeal$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC5_ExternalTurnDeletionSelfHeal"
      covers: ["R15.AC3", "NFR10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC6_FolderWatchHandOver$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC6_FolderWatchHandOver"
      covers: ["R15.AC4", "NFR10"]
  - Notes:
    - The code of task 23 carries these criteria; this task adds their checks, and fixes what they find.
    - `gone_ahead <resource>`: `gate`; call A `--poll 1` appending `A` to `order` of the criterion's folder; call B `--timeout 2 --poll 1`; call C `--poll 1 -- stamp <file>`; each once the one before waits. Then `kill -KILL -- -<A>` and `await_end` of A; `await_end` of B; the test's clock, then `go`; `await_end` of C; then `queue_empty <resource>`: A's files are removed by the try of a call behind it, B's by its own end, C's when it takes the lock, so `r15_ac3` and the second part of `r15_ac4` each see a call that waited and then took the lock leave nothing (finding 0.8).
    - `r15_ac3`: `gone_ahead q3`. B exits 75 and its error file has a line that matches `^with-lock: q3 is still held after [0-9]+s` (the pattern of `LOCK_BUSY` in `scripts/telemetry_commands.py`, written in the test); C exits 0 and its stamp exists; `order` does not hold `A`. Then, each alone behind `gate q3b`, so that no call behind it removes its files: a call `--timeout 1 --poll 1` with telemetry disabled (75); the same with `OTEL_EXPORTER_OTLP_ENDPOINT` at a port of `127.0.0.1` where nothing listens, as `r13_ac1` picks it (75); a call `--poll 1` with that endpoint, sent `SIGTERM` once it waits (143). After each has ended, `$LOCKS/q3b.queue` holds no file and `$LOCKS` no file whose name starts with `.q3b.queue.`.
    - `r15_ac4`: `gate q4`; one call `--poll 1 -- stamp <file>`; once it waits, the test's clock, then `go`; the call exits 0, its stamp minus that clock is under 2 seconds, and `queue_empty q4` holds. Then `gone_ahead q4b`: C exits 0 and its stamp minus the clock read before `go` is under 2 seconds.
    - `r15_ac5`: `gate q5`; two calls `--poll 1`, each once the one before waits; `kill -KILL` to the group of each and `await_end` of each; `go`; the test waits for the holder. The test's clock, `within 5 … <with-lock> q5 --poll 30 -- touch <marker>`, the clock: 0, the marker exists, under 2 seconds, then `$LOCKS/q5.queue` holds no file and `$LOCKS` no file whose name starts with `.q5.queue.`. Then `within 5 … sh -c 'mkdir -p "$1" && echo "$$ /gone" > "$1/1" && exec "$2" q5b --poll 30 -- touch "$3"' sh "$LOCKS/q5b.queue" "$WITH_LOCK" <marker b>`, timed the same way: 0, marker b exists, under 2 seconds, and `$LOCKS/q5b.queue` holds no file (finding 0.6: without its rule the call waits on a free lock until `within` kills it).
    - Cost: about 9 seconds for `r15_ac3`, 14 for `r15_ac4`, 5 for `r15_ac5`.

- [x] 25. Say in the waiting line how many live calls wait before the call, and which one is first while the lock is free
  - Requirements: `R15.AC7`
  - Design: Architecture ("The queue of a resource", revision `setup-out`), Failure Modes And Tradeoffs ("a pid used again"), Verification Plan, Testability Matrix (row `R15.AC7`)
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC7_PacedStderrMessages$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC7_PacedStderrMessages"
      covers: ["R15.AC7"]
  - Notes:
    - `scripts/with-lock.sh`: when `AHEAD` is greater than 0, the waiting line gives `; <n> call waits before this one` (`calls wait` for more than one) before `; waiting <n>s`; while the lock is free it gives `with-lock: <resource> is free; <n> calls wait before this one; the first is <pid> <factory folder> (<file of FIRST>); waiting <n>s`. With `AHEAD` at 0 the lines are those of today. The line of a call that gives up keeps `with-lock: <resource> is still held after <s>s (`, and its parenthesis gives, while the lock is free, `<n> calls wait before this one; the first is <pid> <factory folder> (<file>)`.
    - `r15_ac7`: `gate q7`; three calls `--poll 1`, each once the one before waits; once the third waits, `go`. The error file of the third has a line that starts with `with-lock:` and holds `; 2 calls wait before this one;`, and that of the second a line that holds `; 1 call waits before this one;`; once the three have ended, `queue_empty q7` holds. Then `gate q7b`; call X `--poll 1` (its pid is the `BGPID` of `start_bg`); once it waits, `kill -STOP` X, `go`, and the test waits for the holder; call Y `--poll 1`; once Y's error file has a line with `is free`, `kill -CONT` X. That line holds `; 1 call waits before this one; the first is <pid of X> `, X and Y exit 0, and `queue_empty q7b` holds.

- [x] 26. Keep the queue record in `CHANGELOG.md`, and prove `bin/factory lock` queue and 0.5.0 interoperability (updated in `setup-out`)
  - Requirements: `C12`, `R15.AC1`, `R15.AC3`, `R15.AC5`, `R15.AC7`
  - Design: Architecture ("The queue of a resource", revision `setup-out`), Verification Plan, Shared files
  - Verification:
    - command: ["sh", "-c", "grep -F 'with-lock.sh' CHANGELOG.md | grep -F 'waited longest' | grep -q -F -- '--update-scripts' && echo changelog-names-the-queue-of-with-lock"]
      expect_output: "changelog-names-the-queue-of-with-lock"
      covers: ["C12"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC3_FIFOOrderAndMonotonicTurns$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC3_FIFOOrderAndMonotonicTurns"
      covers: ["R15.AC1", "C12"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC4_DeadAndOwnPIDEviction$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC4_DeadAndOwnPIDEviction"
      covers: ["R15.AC3", "R15.AC5", "C12"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC7_PacedStderrMessages$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC7_PacedStderrMessages"
      covers: ["R15.AC7", "C12"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC10_Interop050$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC10_Interop050"
      covers: ["C12"]
  - Notes:
    - The usage comment of `scripts/with-lock.sh` gains the paragraph of the design after "The limits": the calls that wait for a resource take turns in the order in which they began to wait; a call takes a free lock only when no live call waits before it, so a call that asks while others wait goes behind them; a call that is gone loses its turn; `<resource>.queue` holds one file per waiting call, named by its turn and holding `<pid> <factory folder>`, linked from the call's own file `.<resource>.queue.<pid>` of the lock folder; a file of either kind whose process is not a waiting `with-lock.sh` can be removed by hand, and while the lock is free the waiting line names the first file that the calls wait for; a call of an older `with-lock.sh` does not see the queue. The sentence on the files of the lock folder names `<resource>.queue` and `.<resource>.queue.<pid>`.
    - `CHANGELOG.md`, under `[Unreleased]`, `### Changed`: one line that says that `bin/with-lock.sh` gives a busy lock to the call that has waited longest, that a call that releases a lock and asks for it again waits behind the calls already waiting, that a waiting call that has ended loses its turn, and that a factory gets the queue with `scripts/factory-init.sh <factory-dir> --update-scripts`. The second step looks for that line anywhere in the file, so item D's rename of `[Unreleased]` to `[0.3.1]` keeps it (design, Shared files).
    - The third step is the feature's own end-to-end proof: the whole file, the checks of before, the sixteen functions of `R13` and the seven of `R15`, which prints the line of `R15.AC7` last and exits 0 only when every check passed (about 110 seconds). It is not the whole suite. The steps of tasks 20 and 22, which expect the lines of `R13.AC11` and `R13.AC16`, still hold.

- [x] 27. Switch `tests/hooks.test.sh` to `bin/factory approve`, `bin/factory preflight`, `bin/factory close`, and `bin/factory status` (revision `readers-out`, updated in `setup-out`)
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R2.AC1`, `R2.AC4`, `R2.AC5`, `R2.AC6`, `R2.AC7`, `R2.AC9`, `R2.AC11`, `R5.AC1`, `R5.AC2`, `R5.AC3`, `R5.AC4`, `R5.AC5`, `R5.AC6`, `R5.AC7`, `R6.AC1`, `R6.AC2`, `R6.AC3`, `R6.AC4`, `R6.AC5`, `R6.AC6`, `R6.AC7`, `R9.AC1`, `R9.AC2`, `R9.AC3`, `R9.AC4`, `R9.AC5`, `R9.AC6`, `R9.AC7`, `R9.AC8`, `R10.AC6`, `R14.AC1`, `R14.AC3`
  - Design: Architecture (revision `readers-out`, "`bin/factory approve`", "`bin/factory preflight`", "`bin/factory close`", "Tests"), Verification Plan, Testability Matrix (`R1.AC2`, `R1.AC3`, `R2.AC5`–`R2.AC7`, `R5`, `R6`, `R9`, `R14.AC1`)
  - Notes: Update `tests/hooks.test.sh` to use the subcommand-aware JSON stand-in `walden` (with toggleable failing `walden status`), populate `board/events.jsonl` via `bin/factory item add`, `bin/factory assign`, and `bin/factory review submit` (using orchestrator/reviewer rows in `team.tsv` and `state/panes.tsv`), update `six_setup` and `six` (covering `R1.AC1`, `R1.AC2`, `R2.AC1`, `R2.AC4`, `R2.AC5`, `R2.AC6`, `R2.AC7`, `R2.AC11`) to invoke `bin/factory approve`, `bin/factory preflight`, and `bin/factory close`, make one new commit (`HEAD_AFTER`) in `$WT` before Call 3 of `three_approvals` to bypass `a.done()` idempotency (`R5.AC1`, `R5.AC6` with `NOPE` contrast), update `R6` to `bin/factory preflight` and `R9` to `bin/factory close` (including `c_R9_AC8` printing `ok    bin/factory close runs bin/telemetry.py --final within its bound (script-event-hooks R9.AC8)`). In stage 3 (`setup-out`, task 28), `tests/with-lock.test.sh` is removed and replaced by `internal/lock` Go tests.
  - Verification:
    - command: ["sh", "-c", "if grep -nE 'bin/(approve\\.sh|preflight-delivery\\.sh|close\\.py|status\\.py)' tests/hooks.test.sh; then exit 1; fi; echo 'hooks.test.sh uses bin/factory'"]
      expect_output: "hooks.test.sh uses bin/factory"
      covers: ["R5.AC1", "R6.AC1", "R9.AC1"]
    - command: ["bash", "tests/hooks.test.sh", "R1.AC1", "R1.AC2", "R2.AC1", "R2.AC4", "R2.AC5", "R2.AC6", "R2.AC7", "R2.AC9", "R2.AC11", "R5.AC1", "R5.AC2", "R5.AC3", "R5.AC4", "R5.AC5", "R5.AC6", "R5.AC7", "R6.AC1", "R6.AC2", "R6.AC3", "R6.AC4", "R6.AC5", "R6.AC6", "R6.AC7", "R9.AC1", "R9.AC2", "R9.AC3", "R9.AC4", "R9.AC5", "R9.AC6", "R9.AC7", "R9.AC8", "R10.AC6", "R14.AC1", "R14.AC3"]
      expect_output: " passed, 0 failed"
      covers: ["R1.AC1", "R1.AC2", "R2.AC1", "R2.AC4", "R2.AC5", "R2.AC6", "R2.AC7", "R2.AC9", "R2.AC11", "R5.AC1", "R5.AC2", "R5.AC3", "R5.AC4", "R5.AC5", "R5.AC6", "R5.AC7", "R6.AC1", "R6.AC2", "R6.AC3", "R6.AC4", "R6.AC5", "R6.AC6", "R6.AC7", "R9.AC1", "R9.AC2", "R9.AC3", "R9.AC4", "R9.AC5", "R9.AC6", "R9.AC7", "R9.AC8", "R10.AC6", "R14.AC1", "R14.AC3"]
      timeout: 15m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R7_AC1_DisabledTelemetryNoOp$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R7_AC1_DisabledTelemetryNoOp"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R8_AC1_ApproveDisabled$", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R8_AC1_ApproveDisabled"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R8_AC2_ApproveTelemetrySpans$", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R8_AC2_ApproveTelemetrySpans"
      covers: ["R5.AC1", "R5.AC2", "R5.AC3", "R5.AC4", "R5.AC5", "R5.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R8_AC3_ApproveRejectedNoSpan$", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R8_AC3_ApproveRejectedNoSpan"
      covers: ["R5.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R8_AC6_ApproveUnwritable$", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R8_AC6_ApproveUnwritable"
      covers: ["R2.AC5", "R2.AC6", "R2.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R8_AC1_PreflightDisabled$", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R8_AC1_PreflightDisabled"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R8_AC4_PreflightTelemetrySpans$", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R8_AC4_PreflightTelemetrySpans"
      covers: ["R6.AC1", "R6.AC2", "R6.AC3", "R6.AC4", "R6.AC5", "R6.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R8_AC5_PreflightRejectedNoSpan$", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R8_AC5_PreflightRejectedNoSpan"
      covers: ["R6.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R8_AC6_PreflightUnwritable$", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R8_AC6_PreflightUnwritable"
      covers: ["R2.AC5", "R2.AC6", "R2.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R8_AC7_ConcurrentSpoolAppends$", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R8_AC7_ConcurrentSpoolAppends"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC1_EmitRoundClosedCounts$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC1_EmitRoundClosedCounts"
      covers: ["R9.AC1", "R9.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC3_DaemonStopEnabledAndDisabled$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC3_DaemonStopEnabledAndDisabled"
      covers: ["R9.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC4_DaemonStopFailureTimeoutMissingWarnsAndExitsZero$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC4_DaemonStopFailureTimeoutMissingWarnsAndExitsZero"
      covers: ["R9.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC5_DisabledAndUnlockedMakesZeroTelemetryCalls$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC5_DisabledAndUnlockedMakesZeroTelemetryCalls"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC8_FinalExportBoundedKillsProcessGroup$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC8_FinalExportBoundedKillsProcessGroup"
      covers: ["R9.AC5", "R9.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC9_FinalExportFailuresIsolateStdoutAndExitZero$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC9_FinalExportFailuresIsolateStdoutAndExitZero"
      covers: ["R9.AC6", "R9.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC2_ZeroTelemetryCallsOnExit1AndExit2$", "./internal/cli"]
      expect_output: "--- PASS: TestClose_R6_AC2_ZeroTelemetryCallsOnExit1AndExit2"
      covers: ["R9.AC3"]

- [ ] 28. Switch `tests/hooks.test.sh` to `bin/factory lock`, `notify`, `agents`, `worktree`, and `init`, and map `R1.AC3`, `R7`, `R8`, `R13`, and `R15` to stage-3 Go proofs (revision `setup-out`)
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC5`, `R2.AC6`, `R2.AC8`, `R2.AC9`, `R2.AC11`, `R3.AC1`, `R3.AC3`, `R3.AC5`, `R3.AC12`, `R3.AC13`, `R3.AC15`, `R3.AC16`, `R3.AC17`, `R3.AC18`, `R3.AC19`, `R3.AC20`, `R3.AC21`, `R4.AC1`, `R4.AC4`, `R4.AC5`, `R7.AC1`, `R7.AC2`, `R7.AC3`, `R7.AC4`, `R7.AC5`, `R8.AC1`, `R8.AC2`, `R8.AC3`, `R8.AC4`, `R8.AC5`, `R9.AC5`, `R10.AC3`, `R10.AC6`, `R11.AC4`, `R11.AC9`, `R13.AC1`, `R13.AC2`, `R13.AC3`, `R13.AC4`, `R13.AC5`, `R13.AC6`, `R13.AC7`, `R13.AC8`, `R13.AC9`, `R13.AC10`, `R13.AC11`, `R13.AC12`, `R13.AC13`, `R13.AC14`, `R13.AC15`, `R13.AC16`, `R14.AC1`, `R14.AC3`, `R15.AC1`, `R15.AC2`, `R15.AC3`, `R15.AC4`, `R15.AC5`, `R15.AC6`, `R15.AC7`, `NFR2`, `NFR3`, `NFR9`, `NFR10`, `C2`, `C5`, `C10`, `C12`
  - Design: Architecture (revision `setup-out`), Verification Plan, Testability Matrix (`R1.AC2`, `R1.AC3`, `R3.AC12`, `R7`, `R8`, `R13`, `R14`, `R15`), Shared files
  - Notes: Complete after `otel-docs-and-integration-tests` task 14 (for updated `tests/lib.sh` `ensure_factory_bin`, `FACTORY_BIN`, `FACTORY_NOTIFY_SILENT=1`, `new_factory`, and `new_repo`). Update `tests/hooks.test.sh` to repoint all wrappers (`lock`, `hold`, `waiter`, `notify`, `agents`, `post_fails_run`, `worktree_setup`, `integration_setup`, and the second factory in `c_R3_AC20`) to `bin/factory lock`, `env -u FACTORY_NOTIFY_SILENT bin/factory notify`, `bin/factory agents`, `bin/factory worktree`, and `ensure_factory_bin` + `"$FACTORY_BIN" init --skill "$SKILL"` (dropping all `scripts/notify.sh` copies). Apply all five Go adaptations:
    1. `wait_waiting`: replace `pgrep -P "$1" sleep` with polling the waiter's captured stderr file for `waiting ` or `$LOCKS/<resource>.queue/` for a turn file (Go `factory lock` spawns no `sleep` child);
    2. `item_row`: populate canonical `board/events.jsonl` via `bin/factory item add` (passing `bin/factory log verify`) alongside `board/STATUS.md` for `c_R3_AC19`, `c_R3_AC20`'s second factory, `c_R4_AC5`, `c_R10_AC3`, and `integration_setup` so `internal/spool.ItemOfWorktree` resolves item ownership: (a) read the orchestrator agent name from `$F/team.tsv` (row whose role column is `orchestrator`, handling `--prefix u` / `u-orchestrator` in `c_R3_AC20`'s second factory) and derive `<repo>=wt/<repo>/<feat>` from `$WT` relative to `$F` (handling `wt/elsewhere/feat` in `c_R3_AC20`); (b) save and restore `$F/state/panes.tsv` around `bin/factory item add` (preserving rows written earlier by `panes()` in `c_R3_AC19`, `c_R3_AC20`, and `c_R10_AC3`); (c) skip `bin/factory item add` when `$F/board/events.jsonl` already records that item (idempotent across repeat `item_row` calls in `c_R11_AC10` and `integration_setup`); and (d) run `rm -f "$F/board/STATUS.md"` before redirecting `> "$F/board/STATUS.md"` because `bin/factory item add` writes `board/STATUS.md` with mode `0444`. In `c_R14_AC3`, run `rm -f "$F/board/STATUS.md" "$F/board/events.jsonl"` before `cp "$SCRATCH/STATUS.template" "$F/board/STATUS.md"` so both Markdown and log item ownership are cleared (`bin/factory close --product` exits 0 without `board/events.jsonl`);
    3. `c_R7_AC5`: assert exit `0` for `bin/factory notify --help` (keeping zero spool lines), and in `c_R8_AC5` add `bin/factory agents kinds`;
    4. `c_R1_AC2`: verify zero `bin/telemetry.py` calls across all six hooked commands while disabled, and use `bin/factory close` for the enabled `--emit`/`--final` contrast (while `bin/factory lock` writes directly in Go with zero `bin/telemetry.py` calls);
    5. `c_R3_AC12`: keep `--timeout` 75, dirty 76, and waiter-`SIGTERM` 143 checks in `tests/hooks.test.sh`, and drop the removed Bash stand-in `bin/telemetry.py` mid-emit trap sleep (proven in Go by `TestLock_R7_AC9_SignalDuringFinalSpanEmit` in `./internal/lock`, replacing Task 11's Bash mid-emit step).
    (Note: `factory approve` R8 Go tests use `^TestChecks_R8_AC` in `./internal/cli`, as wired in Tasks 10 and 27.)
  - Verification:
    - command: ["sh", "-c", "if grep -nE 'with-lock\\.sh|notify\\.sh|agents\\.py|factory-init\\.sh|worktree\\.sh' tests/hooks.test.sh; then exit 1; fi; echo 'hooks.test.sh uses bin/factory for all six hooked commands'"]
      expect_output: "hooks.test.sh uses bin/factory for all six hooked commands"
      covers: ["R1.AC1", "R3.AC1", "R7.AC1", "R8.AC1", "C2"]
    - command: ["bash", "tests/hooks.test.sh"]
      expect_output: "ok    every criterion of script-event-hooks holds ("
      covers: ["R1.AC1", "R1.AC2", "R2.AC1", "R2.AC2", "R2.AC3", "R2.AC5", "R2.AC6", "R2.AC8", "R2.AC9", "R2.AC11", "R3.AC1", "R3.AC3", "R3.AC5", "R3.AC12", "R3.AC13", "R3.AC15", "R3.AC16", "R3.AC17", "R3.AC18", "R3.AC19", "R3.AC20", "R3.AC21", "R4.AC1", "R4.AC4", "R4.AC5", "R7.AC1", "R7.AC2", "R7.AC3", "R7.AC4", "R7.AC5", "R8.AC1", "R8.AC2", "R8.AC3", "R8.AC4", "R8.AC5", "R9.AC5", "R10.AC3", "R10.AC6", "R11.AC4", "R11.AC9", "R14.AC1", "R14.AC3"]
      timeout: 15m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSpool_TelemetryEnabledAndGuards$", "./internal/spool"]
      expect_output: "--- PASS: TestSpool_TelemetryEnabledAndGuards"
      covers: ["R1.AC3", "NFR2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSpool_SpanAndLogContract$", "./internal/spool"]
      expect_output: "--- PASS: TestSpool_SpanAndLogContract"
      covers: ["R2.AC1", "R2.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSpool_ConcurrentAppendAndErrorIsolation$", "./internal/spool"]
      expect_output: "--- PASS: TestSpool_ConcurrentAppendAndErrorIsolation"
      covers: ["R2.AC3", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R7_AC1_DisabledTelemetryNoOp$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R7_AC1_DisabledTelemetryNoOp"
      covers: ["R1.AC2", "R1.AC3", "NFR2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R7_AC2_LockRunSpanAllOutcomesAndExporterContract$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R7_AC2_LockRunSpanAllOutcomesAndExporterContract"
      covers: ["R3.AC1", "R3.AC3", "R3.AC16", "R13.AC1", "R14.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R7_AC3_ContentionHolderAttribution$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R7_AC3_ContentionHolderAttribution"
      covers: ["R3.AC15", "R3.AC18", "R3.AC19", "R3.AC20"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R7_AC4_UncontendedCallsOmitHolder$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R7_AC4_UncontendedCallsOmitHolder"
      covers: ["R3.AC15", "R3.AC17"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R7_AC5_RecoverAndClearEmitNoSpan$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R7_AC5_RecoverAndClearEmitNoSpan"
      covers: ["R4.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R7_AC5_CLINoSpan$", "./internal/cli"]
      expect_output: "--- PASS: TestLock_R7_AC5_CLINoSpan"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R7_AC6_IncidentSpoolLogs$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R7_AC6_IncidentSpoolLogs"
      covers: ["R4.AC1", "R4.AC4", "R4.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R7_AC7_ConcurrentSpoolAppendsNoHTTP$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R7_AC7_ConcurrentSpoolAppendsNoHTTP"
      covers: ["R2.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R7_AC8_TelemetryWriteErrorIsolation$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R7_AC8_TelemetryWriteErrorIsolation"
      covers: ["R2.AC5", "R2.AC6", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R7_AC9_SignalDuringFinalSpanEmit$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R7_AC9_SignalDuringFinalSpanEmit"
      covers: ["R3.AC12", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R1_AC2_InvalidResourceName$", "./internal/cli"]
      expect_output: "--- PASS: TestLock_R1_AC2_InvalidResourceName"
      covers: ["R13.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R1_AC3_WholeSecondsValidation$", "./internal/cli"]
      expect_output: "--- PASS: TestLock_R1_AC3_WholeSecondsValidation"
      covers: ["R13.AC4", "R13.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC1_QueueJoin$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC1_QueueJoin"
      covers: ["R15.AC1", "NFR10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC2_QueueLeaveOnAllExits$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC2_QueueLeaveOnAllExits"
      covers: ["R15.AC3", "NFR10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC3_FIFOOrderAndMonotonicTurns$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC3_FIFOOrderAndMonotonicTurns"
      covers: ["R15.AC1", "R15.AC2", "R15.AC6", "NFR10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC4_DeadAndOwnPIDEviction$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC4_DeadAndOwnPIDEviction"
      covers: ["R15.AC3", "R15.AC5", "NFR10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC5_ExternalTurnDeletionSelfHeal$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC5_ExternalTurnDeletionSelfHeal"
      covers: ["R15.AC3", "NFR10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC6_FolderWatchHandOver$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC6_FolderWatchHandOver"
      covers: ["R15.AC4", "NFR10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC7_PacedStderrMessages$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC7_PacedStderrMessages"
      covers: ["R15.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC8_WaitTimeoutExactness$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC8_WaitTimeoutExactness"
      covers: ["R13.AC1", "R13.AC2", "NFR9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC9_AcquireBeforeTimeout$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC9_AcquireBeforeTimeout"
      covers: ["R13.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC10_Interop050$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC10_Interop050"
      covers: ["R15.AC6", "C12"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R5_AC1_RunTimeoutFastExitAndEmptyStdin$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R5_AC1_RunTimeoutFastExitAndEmptyStdin"
      covers: ["R13.AC6", "R13.AC10", "R13.AC11", "NFR9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R5_AC2_RunTimeoutKillsProcessGroup$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R5_AC2_RunTimeoutKillsProcessGroup"
      covers: ["R13.AC6", "R13.AC7", "R13.AC8", "NFR9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R5_AC4_SignalsDuringHold$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R5_AC4_SignalsDuringHold"
      covers: ["R13.AC9", "NFR9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R5_AC5_SignalMaskingDuringPostHook$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R5_AC5_SignalMaskingDuringPostHook"
      covers: ["R13.AC9", "NFR9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R5_AC6_OrphanedGroupHoldsLock$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R5_AC6_OrphanedGroupHoldsLock"
      covers: ["R13.AC12", "R13.AC13", "R13.AC14", "NFR9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R5_AC7_OrphanedGroupReleaseOrDirty$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R5_AC7_OrphanedGroupReleaseOrDirty"
      covers: ["R13.AC13", "NFR9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R6_AC4_RecoverHappyPath$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R6_AC4_RecoverHappyPath"
      covers: ["R13.AC16"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R6_AC8_ClearRefusesLiveHolderOrGroup$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R6_AC8_ClearRefusesLiveHolderOrGroup"
      covers: ["R13.AC15", "NFR9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestNotify_R5_AC1_HerdrSuccessAndTimeout$", "./internal/notify"]
      expect_output: "--- PASS: TestNotify_R5_AC1_HerdrSuccessAndTimeout"
      covers: ["R7.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestNotify_R5_AC2_DesktopCascadeAndTimeouts$", "./internal/notify"]
      expect_output: "--- PASS: TestNotify_R5_AC2_DesktopCascadeAndTimeouts"
      covers: ["R7.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestNotify_R5_AC3_AllFailOrHangFallsBackToBell$", "./internal/notify"]
      expect_output: "--- PASS: TestNotify_R5_AC3_AllFailOrHangFallsBackToBell"
      covers: ["R7.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestNotify_R6_AC1_SpoolRecordInProcessAndPythonContract$", "./internal/notify"]
      expect_output: "--- PASS: TestNotify_R6_AC1_SpoolRecordInProcessAndPythonContract"
      covers: ["R1.AC2", "R7.AC1", "R7.AC2", "R7.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestNotify_R6_AC2_ContentBodyOnlyAndCaptureModes$", "./internal/notify"]
      expect_output: "--- PASS: TestNotify_R6_AC2_ContentBodyOnlyAndCaptureModes"
      covers: ["R7.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestNotify_R6_AC3_EmptyBodyOmitsContentKey$", "./internal/notify"]
      expect_output: "--- PASS: TestNotify_R6_AC3_EmptyBodyOmitsContentKey"
      covers: ["R7.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestNotify_R6_AC4_DisabledTelemetryNoOp$", "./internal/notify"]
      expect_output: "--- PASS: TestNotify_R6_AC4_DisabledTelemetryNoOp"
      covers: ["R1.AC2", "R1.AC3", "NFR2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestNotify_R6_AC5_SpoolWriteErrorPreservesStdoutAndExitZero$", "./internal/notify"]
      expect_output: "--- PASS: TestNotify_R6_AC5_SpoolWriteErrorPreservesStdoutAndExitZero"
      covers: ["R2.AC5", "R2.AC6", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktreeNotify_R6_AC6_NoLogOrSpoolOnErrorOrHelp$", "./internal/cli"]
      expect_output: "--- PASS: TestWorktreeNotify_R6_AC6_NoLogOrSpoolOnErrorOrHelp"
      covers: ["R7.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R6_AC1_DisabledTelemetryIsNoOp$", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R6_AC1_DisabledTelemetryIsNoOp"
      covers: ["R1.AC2", "R1.AC3", "NFR2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R6_AC2_StartLifecycleSpoolRecords$", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R6_AC2_StartLifecycleSpoolRecords"
      covers: ["R8.AC1", "R8.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R6_AC3_StartFailedSpoolRecord$", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R6_AC3_StartFailedSpoolRecord"
      covers: ["R8.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R6_AC4_RemoveLifecycleSpoolRecord$", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R6_AC4_RemoveLifecycleSpoolRecord"
      covers: ["R8.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R6_AC5_ReadOnlyDryRunAndRefusalsWriteZeroSpool$", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R6_AC5_ReadOnlyDryRunAndRefusalsWriteZeroSpool"
      covers: ["R8.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R6_AC6_SpoolWriteFailurePreservesStdoutAndExit$", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R6_AC6_SpoolWriteFailurePreservesStdoutAndExit"
      covers: ["R2.AC5", "R2.AC6", "NFR3"]
