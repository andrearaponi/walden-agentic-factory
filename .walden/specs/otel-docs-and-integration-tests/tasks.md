---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-11T01:47:04Z
last_modified: 2026-12-11T02:13:55Z
approved_fingerprint: sha256:c921e397c2abda1d3891ad35b7ab1fba6cba0b7b1ae28900afdef4c3ef11b5ee
source_design_approved_at: 2026-12-11T01:27:31Z
source_design_fingerprint: sha256:4d77d2876757e4a633ebb5d24704876492d42f3095f19e2451607e647b50ef55
---

# Implementation Plan

Conventions of every task below:

- **Before task 1.** The tree holds the code of the four features it documents and checks (`C1`). `otel-core-and-exporter`, `script-event-hooks` @2351d8d and `agent-session-tracing` @9809bce are merged. The implementer merges `factory-metrics-and-lifecycle` once it reaches its own `DONE` of the implementation, and again any of the four that changed since, with `git merge --no-ff`, and records each merge on the boards of both items. Tasks 1, 3 and 5 to 8 use its `--sample`, its usage, its daemon started by `bin/agents.py up` and its sampler.
- **Files.** One new file, `tests/telemetry-round.test.sh`. Changed files: `assets/factory/factory.env`, `assets/factory/PLAN.md`, `references/interview.md`, `SKILL.md`, `README.md`, `references/running.md`, `references/agent-clis.md`, `CHANGELOG.md`, `tests/lint.sh`, `tests/lint.test.sh`, `tests/init.test.sh` and `tests/formats.test.sh`. No file of `scripts/` changes (`C2`): a defect that a check finds in a script goes back to the item that owns it.
- **The line a proof matches.** In each of the five test files, every check that proves a criterion ends its name with `(otel-docs-and-integration-tests <criterion>)`, and each criterion ends with one more line, `ok    criterion holds (otel-docs-and-integration-tests <criterion>)`, printed only when at least one check of that criterion ran in this run and none failed; otherwise `FAIL  criterion holds (...)`. A proof matches that `ok` line, so a missing check, a skipped criterion or a failed check cannot pass. `R3.AC1)` is not a substring of `R3.AC10)`: the closing parenthesis is part of the marker. In `tests/lint.sh` the closing line comes from the Python block that runs the check, which prints `ok<TAB>criterion holds (…)` or `FAIL<TAB>criterion holds (…)`, turned into `pass` or `fail` of `tests/lib.sh` like the block's other lines.
- **Exit status.** Every proof also needs its command to exit 0. `tests/lint.sh`, `tests/lint.test.sh`, `tests/init.test.sh` and `tests/formats.test.sh` exit 1 when any of their checks fails, so a proof of one criterion holds only on a tree where the whole file passes: each task leaves the files it touches green.
- **Running one criterion of the round.** `bash tests/telemetry-round.test.sh <criterion> ...` runs only the criteria it names, and a name that is not one of the 16 (`R6.AC1` to `R6.AC10`, `R7.AC1` to `R7.AC6`, listed literally in the test) prints a `FAIL` line and makes the file exit 1. A criterion runs the mode it needs (`full`, `metadata` or `off`) once, in a folder of its own; another criterion of the same run reads it again. Run with no argument, the file runs the three modes once each and ends with `every criterion of otel-docs-and-integration-tests holds (16)`, which passes only when the closing `ok` line of each of the 16 was printed in this run. The frame of `tests/telemetry.test.sh` (`begin`, `end_crit`, `start_mock`, `q`, the selector) is the model; the file does not source that test.
- **Environment.** `tests/lib.sh` unsets the eight settings. `tests/telemetry-round.test.sh` also unsets every other `OTEL_*` variable, `CLAUDE_CONFIG_DIR`, `HERDR_ENV` and the proxy variables, and sets `no_proxy` and `NO_PROXY` to `127.0.0.1` and `PYTHONDONTWRITEBYTECODE=1`; the section of `tests/formats.test.sh` does the same on its own command lines. Telemetry is turned on only with the endpoint of a mock collector of `tests/mock-collector.py`, on `127.0.0.1`. A check that needs Herdr uses a stand-in first in `PATH`; no check reaches a real Herdr, the lock folder of the machine, a session of the person who runs it, or any address but `127.0.0.1` (`NFR2`).
- **What is observed.** For the documents: the files of the tree. For the factory: the exit status and output of `bin/telemetry.py`, `bin/agents.py` and the other scripts of a scratch factory, its files, `ps -Aww -o pid=,command=`, and what a backend receives: the requests that the mock wrote in its `requests.jsonl`. Nothing imports a script, and every Python run of the tests uses `-B`.
- **Expected values.** Literals of the requirements and of the design: names, numbers, the version, exit statuses. Markers and secrets written by the test; a secret is built at run time from parts (`"gh" + "p_" + ...`), so no secret-shaped text is in a tracked file. Trace identifiers computed by the test with `hashlib.sha256` from the formulas of `otel-core-and-exporter` ("Identifiers"): `round_id` is the first 16 hex characters of the hash of `"walden-agentic-factory/round\0" + <real path of the factory> + "\0" + <ROUND>`, and the `trace_id` the first 32 of `"trace\0" + round_id` (the round) or `"trace\0" + round_id + "\0" + <item>` (an item). The cases of `tests/lint.test.sh` use literal names, never the `SETTINGS` or the usage that the lint reads (`NFR3`).
- **Negative checks.** A check that something is not written, not sent or not run has a contrast: the run that does it (the enabled `--status` of `R1.AC1`, the requests of `full` against the markers of `R7.AC1`, the contrast at the end of the mode `off` (task 7), the contrasts of `tests/lint.test.sh`), so the check cannot pass on a tree that never does it.
- **Waiting and background processes.** No fixed sleep but the commands under test. A check polls with a limit (`wait_for` of `tests/lib.sh`). Every process started in the background (mock collectors, the daemon that `bin/agents.py up` printed, the holder of `r-held`) goes into the list of pids that the file kills when it ends.
- **Read-only.** Every check works in the scratch folder of `tests/lib.sh` under `$TMPDIR`, or on a copy of the tree there, and writes nothing in the repository, so `walden verify` can run every proof again.
- **Timing.** No criterion states a time or a size: `tests/telemetry-round.test.sh` waits for files, and its `--run-timeout 1` bounds `sleep 30`. The round starts a daemon and about thirty processes: run tasks 6 to 8 where the full suites are serialised. The proofs carry no lock.
- **Test-first.** The implementer writes the checks of a task, sees them fail on the tree as it is, then writes the documents. Tasks 4 to 8 change no code: their checks hold the code of the four features as it is.
- **Proofs run when this plan was written.** Every proof was run once on this worktree at the approved design, with `script-event-hooks` @2351d8d and `agent-session-tracing` @9809bce merged and `factory-metrics-and-lifecycle` not yet implemented. The 24 steps of `tests/lint.sh`, the step of `tests/lint.test.sh`, the four of `tests/init.test.sh` and the eight of `tests/formats.test.sh` exited 0 without their line (`lint.sh: 16 passed`, `lint.test.sh: 26 passed`, `init.test.sh: 25 passed`, `formats.test.sh: 49 passed`); the 17 steps of `tests/telemetry-round.test.sh` failed with `No such file or directory` (exit 127); the two runs of `tests/run.sh` of task 8 ended `tests: all green` without the line of the 16 criteria (507 seconds under the default `PATH`, 447 under the system's). Three steps held, as guards must: the check of the version (`R3.AC14`, task 3) and the two reads of the tree (task 8); their tasks fail through their other steps. The form of every proof was checked on a `git clone` of the worktree whose five test files had placeholders that print the closing lines (the 16 names and the selector of `tests/telemetry-round.test.sh`, an unknown name `R9.AC9` failing): the 54 steps of tasks 1 to 7 and the two reads of task 8 passed, and `tests/run.sh telemetry-round`, under both `PATH`s, printed the line of the 16 criteria and `tests: all green`. The two whole runs of `tests/run.sh` were not repeated on that copy: the lock of the full suites was wanted by another item. Cost: a step of `tests/lint.sh` about 4 seconds; `tests/lint.test.sh` about 80 seconds today and about 100 with its new cases; a step of `tests/init.test.sh` 2 seconds, of `tests/formats.test.sh` about 6 seconds today and a few more with its section; a step of `tests/telemetry-round.test.sh` one round, estimated at 10 to 20 seconds, and the whole file about a minute; task 8 about 17 minutes, the two full suites.

- **Revision `telemetry-modules` (round `wf-r3`, task 9).** Tasks 1 to 8 were completed in round `wf-otel-r2`. Task 9 changes `tests/lint.sh` and `tests/lint.test.sh` only (`C7`). Its two new cases close with one line, printed only when both held: `ok    exactly the modules of bin/telemetry.py are exempt (otel-docs-and-integration-tests R4.AC5)`. That line does not exist before the task, so its proof cannot pass on the tree of before, and one step reads it, so `walden verify` of this feature runs `tests/lint.test.sh` twice, not three times (round 0, finding 3.4). They were run once at `d223632` (requirements approved, no change of the revision): the expected line absent, `tests/lint.test.sh` exit 0 with its 47 checks passing, in 267 seconds on a loaded machine (hence the timeout of 10 minutes); the third step, the lint on the tree as it is, holds before and after the task, as a guard; and on a copy of that tree with an extra executable `scripts/telemetry_extra.sh`, and on one with `scripts/telemetry_extra.py.sh`, `tests/lint.sh` printed `ok    every script that is not factory-* is in the Scripts table of SKILL.md (otel-docs-and-integration-tests R4.AC5)`, the defect the task removes.
- [x] 1. Hold the settings, the options, the endpoints and the scripts that the documents name to the code
  - Requirements: `R1.AC2`, `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC4`, `R4.AC5`, `R4.AC6`, `NFR4`
  - Design: Architecture ("The templates": `assets/factory/factory.env`; "The documents": the two rows of `SKILL.md`; "The checks of `tests/lint.sh`": Block 1; "The cases of `tests/lint.test.sh`"), Verification Plan
  - Verification:
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R1.AC2)"
      covers: ["R1.AC2"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R4.AC1)"
      covers: ["R4.AC1", "NFR4"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R4.AC2)"
      covers: ["R4.AC2", "NFR4"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R4.AC3)"
      covers: ["R4.AC3"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R4.AC4)"
      covers: ["R4.AC4", "NFR4"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R4.AC5)"
      covers: ["R4.AC5"]
    - command: ["bash", "tests/lint.test.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R4.AC6)"
      covers: ["R4.AC1", "R4.AC2", "R4.AC3", "R4.AC4", "R4.AC5", "R4.AC6", "NFR4"]
  - Notes:
    - `assets/factory/factory.env`: the block of the design, after `LOCK_DIR`, as written there: every line starts with `#`, and each of the eight settings has exactly one line `# NAME="value"`.
    - `SKILL.md`: the rows `bin/telemetry.py` (its five modes) and `bin/telemetry-hook.sh` (sourced by the four bash hooks, never run, no `--help`) in the table under `## Scripts`. The paragraph under the table is task 3.
    - `tests/lint.sh`, Block 1, after the check of the `bin/` names: the settings from `SETTINGS` of `scripts/telemetry.py` with `ast` (no import); the usage from `python3 -B scripts/telemetry.py --help`; the five rules of the design's table (`R4.AC1` with the lookahead `(?![A-Za-z0-9_])`; `R4.AC3` reading up to the first `` ` ``, `bin/`, `;`, `,`, `.` before a blank or the end, or the end of the line; `R4.AC4` dropping a trailing `.,;:)` from an unquoted value) and `R1.AC2`. Each failing line names what it found (`<file>: <name>`, `<name>`, `<file>: <option>`, `<file>: <value>`, `<line number>: <line>`). Each of the six criteria ends with its closing line (Conventions).
    - `tests/lint.test.sh`: the cases and contrasts of the design's table for `R4.AC1` to `R4.AC5`, each with `copy`, then `caught` on the start of the descriptive line of its check, then `expect_grep` of the name the line must give (`OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`, `OTEL_EXPORTER_OTLP_TIMEOUT`, `--flush`, `README.md`, `extra.sh`); a contrast checks that the lint prints no `FAIL` line of that criterion's check. The non-loopback endpoint is `http://192.0.2.20:4318`. Each case ends with the closing line of its criterion; after the five, `criterion holds (otel-docs-and-integration-tests R4.AC6)` is printed only when the five closing lines of this run were `ok`.
    - Before this task, the tree holds the code of `factory-metrics-and-lifecycle` (Conventions), so `--help` names `--sample` and `--sample-interval`; no document names `bin/telemetry.py --<option>` yet, so `R4.AC3` holds on the tree either way.

- [x] 2. Ask about telemetry at setup, and write it in the plan
  - Requirements: `R1.AC4`, `R1.AC5`, `R1.AC6`
  - Design: Architecture ("The templates": `assets/factory/PLAN.md`, `references/interview.md`; "The checks of `tests/lint.sh`": Block 2), Verification Plan
  - Verification:
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R1.AC4)"
      covers: ["R1.AC4"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R1.AC5)"
      covers: ["R1.AC5"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R1.AC6)"
      covers: ["R1.AC6"]
  - Notes:
    - `assets/factory/PLAN.md`: the Telemetry line under "Goal", after the line of the operator, and the reserved decision before the item of the operator's own decisions, as the design writes them.
    - `references/interview.md`: question 20 of Round C, after "Languages". No question is renumbered.
    - `tests/lint.sh`, Block 2, after Block 1: the three checks of the design's table for `R1.AC4`, `R1.AC5` and `R1.AC6`, each with its closing line. Task 3 adds the others to the same block.

- [x] 3. Document the telemetry where the operator and the assistant read about a factory
  - Requirements: `R3.AC1`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R3.AC6`, `R3.AC7`, `R3.AC8`, `R3.AC9`, `R3.AC10`, `R3.AC11`, `R3.AC12`, `R3.AC13`, `R3.AC14`, `NFR5`
  - Design: Architecture ("The documents"; "The checks of `tests/lint.sh`": Block 2; "The cases of `tests/lint.test.sh`": the case of Block 2), Verification Plan
  - Verification:
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R3.AC1)"
      covers: ["R3.AC1"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R3.AC2)"
      covers: ["R3.AC2"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R3.AC3)"
      covers: ["R3.AC3"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R3.AC4)"
      covers: ["R3.AC4"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R3.AC5)"
      covers: ["R3.AC5"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R3.AC6)"
      covers: ["R3.AC6"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R3.AC7)"
      covers: ["R3.AC7"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R3.AC8)"
      covers: ["R3.AC8"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R3.AC9)"
      covers: ["R3.AC9"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R3.AC10)"
      covers: ["R3.AC10"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R3.AC11)"
      covers: ["R3.AC11"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R3.AC12)"
      covers: ["R3.AC12"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R3.AC13)"
      covers: ["R3.AC13"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    SKILL.md and CHANGELOG.md give the same version, "
      covers: ["R3.AC14"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests NFR5)"
      covers: ["NFR5"]
  - Notes:
    - `SKILL.md`: the paragraph under the Scripts table. `README.md`: the section `## Telemetry` before `## Documentation`, and the word telemetry in the row of `references/running.md` of the Documentation table. `references/running.md`: `## 11. Telemetry`, its line in the contents, and its parts; the three tables with the headers of the design, the catalog with its 23 rows, one name each. `references/agent-clis.md`: one sentence in section 2, one in section 3. `CHANGELOG.md`: `### Added` under `## [Unreleased]`; no version is added by this task (revision `changelog-release`: task 11 releases `0.3.0`).
    - `tests/lint.sh`, Block 2: the thirteen checks of the design's table for `R3.AC1` to `R3.AC13`, each with its closing line. `R3.AC14` is the existing check of the version, unchanged. Its step matches the line without its number, so it holds before and after a release (revision `changelog-release`).
    - `NFR5`, the part of it that words show, in Block 2: in the telemetry texts this feature adds (the telemetry section of `references/running.md`, the `## Telemetry` section of `README.md`, the entry of `CHANGELOG.md` that describes the telemetry (`## [Unreleased]` until the release; revision `changelog-release`, task 10), the paragraph of `SKILL.md` that names `OTEL_EXPORTER_OTLP_ENDPOINT`, question 20 of `references/interview.md`, and the lines of `assets/factory/factory.env` from `# Telemetry:` to its end), no em dash or en dash, no curly quote, and none of the words of rule 7 of `assets/factory/skills/unslop/SKILL.md` (additionally, crucial, delve, enhance, foster, landscape, pivotal, showcase, testament, underscore, vibrant), as whole words without regard to case. Its closing line is `criterion holds (otel-docs-and-integration-tests NFR5)`. The rest of `NFR5` is the reviewer's reading at code review.
    - `tests/lint.test.sh`: the case of Block 2 of the design (`references/running.md` without its telemetry section), with `caught` on the start of the descriptive line of the check of `R3.AC4`.
    - The documents name `bin/telemetry.py --sample`, `--interval` and `--sample-interval`: Block 1 (`R4.AC3`) holds them to the usage of `factory-metrics-and-lifecycle`.

- [x] 4. A factory starts with telemetry off, can turn it on from its template line, and has `bin/telemetry.py` and all telemetry modules
  - Requirements: `R1.AC1`, `R1.AC3`, `R2.AC1`, `R2.AC2`
  - Design: Architecture ("`factory-setup` Go tests (`R1.AC1`, `R1.AC3`, `R2`)"), Verification Plan
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R2_AC7_TelemetryEnvDefaultAndEnable$", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R2_AC7_TelemetryEnvDefaultAndEnable"
      covers: ["R1.AC1", "R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_OtelDocs_R2_AllTelemetryModules$", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_OtelDocs_R2_AllTelemetryModules"
      covers: ["R2.AC1", "R2.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R2_AC6_UpdateScriptsRestoresTelemetry$", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R2_AC6_UpdateScriptsRestoresTelemetry"
      covers: ["R2.AC2"]
  - Notes: In stage 3 (`setup-out`, task 14), `scripts/factory-init.sh`, `scripts/telemetry-hook.sh`, and `tests/init.test.sh` are removed and replaced by `bin/factory init` (`factory-setup`) and its Go proofs in `./internal/setup`: `TestSetup_R2_AC7_TelemetryEnvDefaultAndEnable` (`R1.AC1`, `R1.AC3`), `TestSetup_OtelDocs_R2_AllTelemetryModules` (all 16 `scripts/telemetry*.py` files immediately after initial `factory init` and after `--update-scripts`, `R2.AC1`, `R2.AC2`), and `TestSetup_R2_AC6_UpdateScriptsRestoresTelemetry` (`R2.AC2`).

- [x] 5. The lines that the templates and the roles tell an agent to write are read by the telemetry
  - Requirements: `R5.AC1`, `R5.AC2`, `R5.AC3`, `R5.AC4`, `R5.AC5`, `R5.AC6`, `R5.AC7`, `R5.AC8`, `NFR3`
  - Design: Architecture ("`tests/formats.test.sh`"), Verification Plan
  - Verification:
    - command: ["bash", "tests/formats.test.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R5.AC1)"
      covers: ["R5.AC1", "NFR3"]
    - command: ["bash", "tests/formats.test.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R5.AC2)"
      covers: ["R5.AC2", "NFR3"]
    - command: ["bash", "tests/formats.test.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R5.AC3)"
      covers: ["R5.AC3", "NFR3"]
    - command: ["bash", "tests/formats.test.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R5.AC4)"
      covers: ["R5.AC4", "NFR3"]
    - command: ["bash", "tests/formats.test.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R5.AC5)"
      covers: ["R5.AC5", "NFR3"]
    - command: ["bash", "tests/formats.test.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R5.AC6)"
      covers: ["R5.AC6", "NFR3"]
    - command: ["bash", "tests/formats.test.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R5.AC7)"
      covers: ["R5.AC7", "NFR3"]
    - command: ["bash", "tests/formats.test.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R5.AC8)"
      covers: ["R5.AC8", "NFR3"]
  - Notes: no code is expected. One section of `tests/formats.test.sh`, "The lines that the telemetry reads", before the section of the Repositories table, as the design describes it: one `board/STATUS.md` with one item per phase of the template's list and `A1` in `spec` with the template's Feature cell; the question, choice and decision lines taken with `given` and filled (8 and 9 of `A1`; decision of question 7, asked `2026-11-20 10:00`, decided `2026-11-20 16:00`); the finding row with `row` and `put`; the signal line; a pi session whose prompt is the spec prompt of `$F/roles/orchestrator.md`, filled with `A1` and `feat-a`; `bin/with-lock.sh fmt -- true` in `$WT`; then one `--sample` and one `--once`. Telemetry is on only on those command lines (`OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:<port>` of a mock of the section), with `HERDR_ENV`, `CLAUDE_CONFIG_DIR` and the six proxy variables unset, `no_proxy` and `NO_PROXY` at `127.0.0.1`, `HOME=$SCRATCH/home` and `TZ=UTC`; the mock goes into `BG_PIDS`. The traces of `A1` and of the round are computed with `hashlib` (Conventions). Each criterion has its checks and its closing line.

- [x] 6. One round, every source, one backend: the round of the end-to-end check with `full` capture
  - Requirements: `R6.AC1`, `R6.AC2`, `R6.AC3`, `R6.AC4`, `R6.AC5`, `R6.AC6`, `R6.AC7`, `R6.AC8`, `R6.AC9`, `R7.AC2`, `R7.AC3`, `R7.AC4`, `NFR2`, `NFR3`
  - Design: Architecture ("`tests/telemetry-round.test.sh`": the frame, the round, the markers, the oracles, the mode `full`), Verification Plan
  - Verification:
    - command: ["bash", "tests/telemetry-round.test.sh", "R6.AC1"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R6.AC1)"
      covers: ["R6.AC1", "NFR2", "NFR3"]
    - command: ["bash", "tests/telemetry-round.test.sh", "R6.AC2"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R6.AC2)"
      covers: ["R6.AC2", "NFR2", "NFR3"]
    - command: ["bash", "tests/telemetry-round.test.sh", "R6.AC3"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R6.AC3)"
      covers: ["R6.AC3", "NFR2", "NFR3"]
    - command: ["bash", "tests/telemetry-round.test.sh", "R6.AC4"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R6.AC4)"
      covers: ["R6.AC4", "NFR2", "NFR3"]
    - command: ["bash", "tests/telemetry-round.test.sh", "R6.AC5"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R6.AC5)"
      covers: ["R6.AC5", "NFR2", "NFR3"]
    - command: ["bash", "tests/telemetry-round.test.sh", "R6.AC6"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R6.AC6)"
      covers: ["R6.AC6", "NFR2", "NFR3"]
    - command: ["bash", "tests/telemetry-round.test.sh", "R6.AC7"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R6.AC7)"
      covers: ["R6.AC7", "NFR2", "NFR3"]
    - command: ["bash", "tests/telemetry-round.test.sh", "R6.AC8"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R6.AC8)"
      covers: ["R6.AC8", "NFR2", "NFR3"]
    - command: ["bash", "tests/telemetry-round.test.sh", "R6.AC9"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R6.AC9)"
      covers: ["R6.AC9", "NFR2", "NFR3"]
    - command: ["bash", "tests/telemetry-round.test.sh", "R7.AC2"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R7.AC2)"
      covers: ["R7.AC2", "NFR2", "NFR3"]
    - command: ["bash", "tests/telemetry-round.test.sh", "R7.AC3"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R7.AC3)"
      covers: ["R7.AC3", "NFR2", "NFR3"]
    - command: ["bash", "tests/telemetry-round.test.sh", "R7.AC4"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R7.AC4)"
      covers: ["R7.AC4", "NFR2", "NFR3"]
  - Notes: no code is expected. The new file `tests/telemetry-round.test.sh`: the frame (Conventions: selector, the 16 names, closing lines, the whole-file line), the function that runs the round in a mode, steps 0 to 11 of the design, with the exit status of each step in `$R/steps`, the Herdr stand-in copied from `tests/hooks.test.sh#agents_setup`, the stand-ins of `osascript`, `notify-send` and `walden`, the nine markers (`zq` and letters and digits) and the three secrets built from parts, `q` over the mock's requests, and the twelve criteria of the mode `full`. Each criterion first checks `$R/steps` against the statuses written in the test (0, `r-timeout` 124, preflight 0 or 1). `R6.AC9` reads the catalog of `references/running.md` of task 3. The two other modes and their four criteria are task 7; until then their names are in the list of the file, and the file run whole does not print its last line.

- [x] 7. Capture and off across every source: the modes `metadata` and `off`
  - Requirements: `R6.AC10`, `R7.AC1`, `R7.AC5`, `R7.AC6`, `NFR2`, `NFR3`
  - Design: Architecture ("`tests/telemetry-round.test.sh`": the modes `metadata` and `off`, the oracles), Verification Plan
  - Verification:
    - command: ["bash", "tests/telemetry-round.test.sh", "R6.AC10"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R6.AC10)"
      covers: ["R6.AC10", "NFR2", "NFR3"]
    - command: ["bash", "tests/telemetry-round.test.sh", "R7.AC1"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R7.AC1)"
      covers: ["R7.AC1", "NFR2", "NFR3"]
    - command: ["bash", "tests/telemetry-round.test.sh", "R7.AC5"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R7.AC5)"
      covers: ["R7.AC5", "NFR2", "NFR3"]
    - command: ["bash", "tests/telemetry-round.test.sh", "R7.AC6"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R7.AC6)"
      covers: ["R7.AC6", "NFR2", "NFR3"]
    - command: ["bash", "tests/telemetry-round.test.sh"]
      expect_output: "ok    every criterion of otel-docs-and-integration-tests holds (16)"
      covers: ["R6.AC1", "R6.AC10", "R7.AC1", "R7.AC5", "NFR2"]
      timeout: 10m
  - Notes: no code is expected. In `metadata` the mock answers 503 from before step 1 until `bin/factory close` has returned, then 200, and step 11 runs `bin/telemetry.py --once`; in `off` `factory.env` has no endpoint and the mock listens. In `off`, after step 10, the round writes down what `R7.AC5` and `R7.AC6` read: the number of requests the mock received, whether `$R/factory/state/telemetry` exists, and the lines of `ps -Aww -o pid=,command=` that hold the factory's `bin/telemetry.py`. Then, as their contrast, it runs `bin/notify.sh` and `bin/telemetry.py --once` with the mock's endpoint on their command lines, and writes down the number of requests after them: it must be above 0, so the mock and the stand-ins of that run could have received what the round did not send. The last step runs the file whole: the three modes once each, and the 16 closing lines; the file kills every pid it listed, so no process is left after it.

- [x] 8. The test files of this feature pass, under both `PATH`s for the round, and the tree stays clean
  - Requirements: `NFR1`, `C5`, `C6`
  - Design: Verification Plan
  - Verification:
    - command: ["env", "PATH=/usr/bin:/bin:/usr/sbin:/sbin", "bash", "tests/telemetry-round.test.sh"]
      expect_output: "ok    every criterion of otel-docs-and-integration-tests holds (16)"
      covers: ["NFR1", "C5"]
      timeout: 15m
    - command: ["bash", "tests/formats.test.sh"]
      expect_output: " passed, 0 failed"
      covers: ["NFR1", "C5"]
      timeout: 10m
    - command: ["bash", "tests/lint.sh"]
      expect_output: " passed, 0 failed"
      covers: ["C5"]
      timeout: 10m
    - command: ["sh", "-c", "found=$(find scripts tests -name __pycache__ -o -name '*.pyc'); test -z \"$found\" && echo no-bytecode-in-scripts-or-tests"]
      expect_output: "no-bytecode-in-scripts-or-tests"
      covers: ["NFR1"]
    - command: ["sh", "-c", "case \"${HOME:-}\" in ''|/) echo 'HOME is empty or /: nothing to search'; exit 1;; esac; if git grep -n -I -F -e \"$HOME/\" -- SKILL.md README.md CHANGELOG.md references assets tests; then exit 1; fi; if git grep -n -I -E '(^|[^0-9])192[.]168[.][0-9]' -- SKILL.md README.md CHANGELOG.md references assets tests; then exit 1; fi; echo no-home-path-or-lan-address"]
      expect_output: "no-home-path-or-lan-address"
      covers: ["C6"]
  - Notes: no new code is expected. The whole `tests/run.sh` is not a proof of this feature: the round runs it once, at integration, under both `PATH`s, and that run decides the `tests/run.sh` half of `C5` (the factory's plan, "Integration and delivery"; revised in round `wf-otel-r2`, when the revision of `factory-metrics-and-lifecycle` changed this feature's requirements and design; the evidence of round `wf-otel-r1` came from two runs of `tests/run.sh`). The steps run, each once, `tests/telemetry-round.test.sh` whole under `PATH=/usr/bin:/bin:/usr/sbin:/sbin` (the system's `bash` 3.2 and `python3`, 3.9 on macOS), whose closing line is printed only when its 16 criteria held, while the steps of tasks 1 to 7 run the criteria under the default `PATH` (`NFR1`); `tests/formats.test.sh` and `tests/lint.sh`, which print `<n> passed, 0 failed` only when no check failed (a line with `10 failed` does not hold the expected text). The last two steps read the tree after the runs: no Python run left bytecode, and no document, template or test names the home folder of the person who runs it or an address of `192.168.0.0/16` (the search fails when `HOME` is empty or `/`, where it would match every line).

- [x] 9. Exempt from the Scripts table exactly the modules of `bin/telemetry.py`
  - Requirements: `R4.AC5`, `R4.AC6`, `C7`
  - Design: Architecture ("The checks of `tests/lint.sh`": the settings, the row `R4.AC5` of Block 1, revision `telemetry-modules`; "The cases of `tests/lint.test.sh`": the two rows of revision `telemetry-modules`; Shared files), Failure Modes And Tradeoffs (revision `telemetry-modules`), Testability Matrix (row `R4.AC5`)
  - Verification:
    - command: ["bash", "tests/lint.test.sh"]
      expect_output: "ok    exactly the modules of bin/telemetry.py are exempt (otel-docs-and-integration-tests R4.AC5)"
      covers: ["R4.AC5", "R4.AC6", "C7"]
      timeout: 10m
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    every script that is not factory-* is in the Scripts table of SKILL.md (otel-docs-and-integration-tests R4.AC5)"
      covers: ["R4.AC5", "C7"]
  - Notes:
    - `tests/lint.sh`, the check of `R4.AC5`: `not name.startswith("telemetry_")` becomes `not re.fullmatch(r"telemetry_[a-z0-9_]+\.py", name)`; the comment under it names the pattern. Its descriptive line does not change, so the closing line of `R4.AC5` and the case of `scripts/extra.sh` hold as before. The reading of `SETTINGS` stays as it is (design, "The settings").
    - `tests/lint.test.sh`, inside the cases of `R4.AC5`, before `crit R4.AC5 "$mark"`, so that its closing line holds only when they do: `mods=$FAILED`; `copy`; two executable files, `scripts/telemetry_extra.sh` and `scripts/telemetry_extra.py.sh` (`#!/usr/bin/env bash`, `true`), in the same copy, so one run of the lint; `caught "a script named like a module of bin/telemetry.py but not one is caught ($OTEL R4.AC5)" "every script that is not factory-\* is in the Scripts table"`; `expect_grep` of `telemetry_extra\.sh` and of `telemetry_extra\.py\.sh` in `$SCRATCH/lint.out` (the second holds only for an anchored pattern: `re.match`, `re.search` and `startswith` let it pass; round 0, finding 3.2). Then `copy`; an executable `scripts/telemetry_extra.py` (`#!/usr/bin/env python3`, a docstring); `lint || true`; `expect_no_grep "a module of bin/telemetry.py that no row names passes ($OTEL R4.AC5)" "^FAIL  every script that is not factory-" "$SCRATCH/lint.out"`. Then the closing line: `pass "exactly the modules of bin/telemetry.py are exempt ($OTEL R4.AC5)"` when `$FAILED` still equals `$mods`, otherwise `fail` with `a case of it failed`. The names are written by the test, not read from `scripts/`.
    - The third step is the lint on the tree as it is: the fifteen modules and `telemetry-hook.sh` pass.
- [x] 10. Find the telemetry in any entry of `CHANGELOG.md`, so that a release keeps the lint green
  - Requirements: `R3.AC13`, `R3.AC14`, `NFR5`, `C8`
  - Design: Architecture ("The checks of `tests/lint.sh`": the row `R3.AC13` and the paragraph of revision `changelog-release`; "The cases of `tests/lint.test.sh`": the two rows of revision `changelog-release`), Options Considered (7), Failure Modes And Tradeoffs (revision `changelog-release`), Testability Matrix (row `R3.AC13` and its gap line)
  - Verification:
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    CHANGELOG.md describes the telemetry under Unreleased or a numbered entry (otel-docs-and-integration-tests R3.AC13)"
      covers: ["R3.AC13"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests NFR5)"
      covers: ["NFR5"]
    - command: ["bash", "tests/lint.test.sh"]
      expect_output: "ok    the telemetry stays described in CHANGELOG.md after a release (otel-docs-and-integration-tests R3.AC13)"
      covers: ["R3.AC13", "R3.AC14", "NFR5"]
      timeout: 15m
  - Notes:
    - `tests/lint.sh`, the block that sets `CHANGES` (lines 387 to 391 at 755987b): split `TEXT["CHANGELOG.md"]` into entries at each line that starts with `## [` (`re.split(r"(?m)^(?=## \[)", text)`, keeping the pieces that start with `## [`). `CHANGES` is the first entry, in the order of the file, that holds both `bin/telemetry.py` and `OTEL_EXPORTER_OTLP_ENDPOINT`, or `""` when none does. The check becomes `check("R3.AC13", "CHANGELOG.md describes the telemetry under Unreleased or a numbered entry", bad)`, where `bad` is `["no entry of CHANGELOG.md names bin/telemetry.py and OTEL_EXPORTER_OTLP_ENDPOINT"]` when `CHANGES` is empty. The check of `NFR5` keeps reading `CHANGES` as it does: after this task it holds the entry of the telemetry, wherever it is.
    - `tests/lint.test.sh`, after the closing line of `R4.AC6` (`crit R4.AC6 "$all"`) and before `finish`, so that a failure here does not fail that closing line (round 0, finding 0.5): its own group closed by one line, as the cases of `R4.AC5` are: `rel=$FAILED`. Then `copy`, `CHANGELOG.md` rewritten with `awk` into a new file without the lines that hold `OTEL_EXPORTER_OTLP_ENDPOINT`, then `mv`; `caught "a CHANGELOG.md in which no entry describes the telemetry is caught ($OTEL R3.AC13)" "CHANGELOG.md describes the telemetry"`. Then `copy`, with `awk`, after the line `## [Unreleased]`: an empty line, `## [9.9.9] - 2026-12-07`, an empty line, `### Fixed`, an empty line, `- A later fix.`, an empty line, `## [9.9.8] - 2026-12-06`. `SKILL.md` gets `version: "9.9.9"` the way the case of the version writes it (`sed` into a new file, then `mv`). `lint` must exit 0 (`pass`/`fail` "two later releases above the entry of the telemetry pass the lint ($OTEL R3.AC13)"), and `expect_grep` finds `^ok    criterion holds (otel-docs-and-integration-tests R3.AC13)` and `^ok    criterion holds (otel-docs-and-integration-tests NFR5)` in `$SCRATCH/lint.out`. Then the same copy of two later releases, and with `awk` an em dash added at the end of the first line of `CHANGELOG.md` that holds `OTEL_EXPORTER_OTLP_ENDPOINT` (`dash=$(printf '\342\200\224')`, passed with `awk -v`, so the source of the test holds no dash): `caught "a dash in the entry of the telemetry under a numbered entry is caught ($OTEL NFR5)" "the telemetry texts have no dash"` and `expect_grep` of `CHANGELOG.md: an em dash` in `$SCRATCH/lint.out` (round 0, finding 0.1: a lint whose `NFR5` still read `## [Unreleased]` only passes this copy). Then the closing line: `pass "the telemetry stays described in CHANGELOG.md after a release ($OTEL R3.AC13)"` when `$FAILED` still equals `$rel`, otherwise `fail` with `a case of it failed`. The versions, the lines and the dash are written by the test.
    - `covers` (round 0, finding 0.2): the third step also covers `R3.AC14`, because the existing case of a `SKILL.md` with another version (`tests/lint.test.sh`, the case of the version) runs in it and its exit 0 needs that case. `C8` is on no step: no proof sees which files the change touches, and the reviewer reads the diff.
    - On the tree as it is (755987b), before this task: the first step fails (the descriptive line is the old one), the third fails (no closing line; the case of two later releases fails on today's lint, which reads `## [Unreleased]` only, empty in that copy; the case of the em dash is caught by today's lint only through its `R3.AC13` line, not through `NFR5`). The second step holds today, as a guard of `NFR5`. The case without the telemetry is caught by today's lint too: it guards the failure branch.
    - `tests/lint.test.sh` took about 9 minutes on this machine (52 passed, item 0); its three cases add three runs of the lint, a few seconds each. Hence `timeout: 15m`.
- [x] 11. Release the skill as `0.3.0`
  - Requirements: `R3.AC13`, `R3.AC14`, `C8`
  - Design: Architecture ("The release of the round"), Options Considered (8), Failure Modes And Tradeoffs (a release that forgets one place of the version)
  - Proof: delivery
  - Verification:
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    SKILL.md and CHANGELOG.md give the same version, 0.3.0"
      covers: ["R3.AC14"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R3.AC13)"
      covers: ["R3.AC13"]
    - command: ["bash", "tests/telemetry.test.sh", "R2.AC12"]
      expect_output: "ok    criterion holds (otel-core-and-exporter R2.AC12)"
    - command: ["sh", "-c", "grep -q '^## \\[Unreleased\\]$' CHANGELOG.md && grep -q '^## \\[0\\.3\\.0\\] - 20[0-9][0-9]-[0-1][0-9]-[0-3][0-9]$' CHANGELOG.md && grep -q '^VERSION = \"0\\.3\\.0\" ' scripts/telemetry_core.py && grep -q 'git checkout v0\\.3\\.0' README.md && echo 'the three files of a release and the example of README.md name 0.3.0'"]
      expect_output: "the three files of a release and the example of README.md name 0.3.0"
  - Notes:
    - After task 10, as the last change of the repository before the final verify of the round: the three files that "A release" of `CONTRIBUTING.md` lists, plus the example of `README.md`, which it does not list (round 0, finding 0.4). `version: "0.3.0"` in the front matter of `SKILL.md`; the line `## [0.3.0] - <day>`, with an empty line after it, right under `## [Unreleased]` and its empty line, so that every entry of `## [Unreleased]` moves under it and `## [Unreleased]` stays, empty; `VERSION = "0.3.0"` in `scripts/telemetry_core.py`, the comment after it unchanged; in `README.md`, `git checkout v0.2.1` becomes `git checkout v0.3.0`. No other file. The tag and the GitHub release are the assistant's, after the merge.
    - The day (round 0, finding 0.3): `<day>` is the day of the commit of this task, from `date +%Y-%m-%d`, as each earlier entry carries the day of its tag. The fourth step accepts any day, so the proof holds whatever day it is. If the tag falls on a later day, the heading is given that day in one edit; the delivery proof, already proven, is not run again.
    - A delivery proof (design, Options Considered 8): it is proven once, at the first `walden verify` on the committed tree, then reads `delivered`, so the next release does not make it fail. The steps that must keep holding, the version check without its number (task 3) and the entry of the telemetry (task 3, task 10), are regression steps of their own.
    - On the tree as it is (755987b): the first step fails (`0.2.1`), the third holds (`SKILL.md` and the constant both say `0.2.1`): it guards that the constant follows `SKILL.md` through the release, as `C2` allows (`otel-core-and-exporter#R2.AC12`). The fourth fails (exit 1). The second holds today, through `## [Unreleased]`, and holds after the release only with task 10.

- [x] 12. Switch `tests/formats.test.sh` and `tests/telemetry-round.test.sh` to `bin/factory` (revision `readers-out`)
  - Requirements: `R5.AC7`, `R6.AC1`, `R6.AC2`, `R6.AC3`, `R6.AC4`, `R6.AC5`, `R6.AC6`, `R6.AC7`, `R6.AC8`, `R6.AC9`, `R6.AC10`, `R7.AC1`, `R7.AC2`, `R7.AC3`, `R7.AC4`, `R7.AC5`, `R7.AC6`, `NFR1`, `NFR2`, `NFR3`, `C4`, `C5`, `C6`
  - Design: Architecture (revision `readers-out`, "`tests/formats.test.sh`", "`tests/telemetry-round.test.sh`"), Verification Plan, Testability Matrix (`R5.AC7`, `R6`, `R7`)
  - Notes: Complete this task before task 13 (no `SKILL.md` table or `tests/lint.sh` edits here, avoiding any circular dependency with removing the 7 scripts). Update `tests/formats.test.sh` so `R5.AC7` builds a valid canonical `board/events.jsonl` covering all 10 phases of `assets/factory/board/STATUS.md` (`P9` `merge.done` before `delivery.merged`, `P8` `merge.done` after `delivery.merged`, verified by `bin/factory log verify`) before writing the template-filled `board/STATUS.md` for `R5.AC2`–`R5.AC4`, and switch its `PLAN.md` Repositories and end-to-end sections to `bin/factory`. Update `tests/telemetry-round.test.sh` with the subcommand-aware JSON stand-in `walden`, `t-orch`/`t-spec`/`t-reviewer` in `team.tsv`, temporary Step 0 `state/panes.tsv` removed before `bin/agents.py up`, item `B` in `queued`, and exact `bin/factory ask --item A/B --file`, `bin/factory assign`, `bin/factory answer 1 --by operator --text`, `bin/factory review submit` (owner `t-spec`), `bin/factory signal "<fact>" --source "board/A"`, `bin/factory approve`, `bin/factory preflight`, and `bin/factory close --product`.
  - Verification:
    - command: ["sh", "-c", "if grep -nE 'bin/(status|view|metrics|close)\\.py|bin/(approve|preflight-delivery|validate-ci-walden)\\.sh' tests/formats.test.sh tests/telemetry-round.test.sh; then exit 1; fi; echo 'formats.test.sh and telemetry-round.test.sh use bin/factory'"]
      expect_output: "formats.test.sh and telemetry-round.test.sh use bin/factory"
      covers: ["R5.AC7", "R6.AC1", "R6.AC8"]
    - command: ["bash", "tests/formats.test.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R5.AC7)"
      covers: ["R5.AC7", "NFR3"]
      timeout: 10m
    - command: ["bash", "tests/telemetry-round.test.sh"]
      expect_output: "ok    every criterion of otel-docs-and-integration-tests holds (16)"
      covers: ["R6.AC1", "R6.AC2", "R6.AC3", "R6.AC4", "R6.AC5", "R6.AC6", "R6.AC7", "R6.AC8", "R6.AC9", "R6.AC10", "R7.AC1", "R7.AC2", "R7.AC3", "R7.AC4", "R7.AC5", "R7.AC6", "NFR2", "NFR3"]
      timeout: 15m

- [x] 13. Remove the 7 stage-0 scripts and 6 Bash test files atomically with updating telemetry documents, `references/lessons.md`, remaining doc/template callers, `tests/lint.sh`, and `tests/lint.test.sh` (revision `readers-out`)
  - Requirements: `R3.AC6`, `R3.AC9`, `R4.AC3`, `R4.AC5`, `R4.AC6`, `C4`, `C5`
  - Design: Architecture (revision `readers-out`, "`tests/lint.sh`", "`tests/lint.test.sh`", stage-2 preflight bootstrap constraint), Verification Plan, Testability Matrix (`R3.AC6`, `R4.AC3`, `R4.AC5`, `R4.AC6`)
  - Notes: Perform the script/test removal and the document/lint updates together so `tests/lint.sh` (`R4.AC5` Scripts table vs. `scripts/` and the `bin/` document check) passes in one atomic transition: remove `scripts/{status.py,view.py,metrics.py,approve.sh,preflight-delivery.sh,validate-ci-walden.sh,close.py}` and `tests/{status,view,metrics,approve,preflight,close}.test.sh`; update `references/running.md` (section 11, `R3.AC6`, all legacy `status.py --json` rows of the catalog table including `factory.disk.min_free_gb`, and `approve`/`preflight`/`close` rows), `SKILL.md` (Scripts table and step 6), all 27 legacy `bin/` lines in `references/lessons.md` (present-tense rules/backlog to `bin/factory ...`; the 4 historical past-round bullets in sections 5, 8, and 10 dropping the `bin/` prefix), and all remaining doc/template/role/asset callers so `tests/lint.sh` passes; update `tests/lint.sh` so its `bin/<name>.(py|sh)` document existence check excludes only `CHANGELOG.md` (keeping `references/lessons.md` checked) and its `R3.AC6` check asserts `bin/factory status` and `bin/factory close`; update `tests/lint.test.sh`'s `R4.AC3` contrast line to `bin/factory status --json`. Keep the 43 untouched historical/fixture/stage-1-spec lines intact (`CHANGELOG.md`, `internal/view/testdata/`, `factory-commands`, `otel-core-and-exporter`); delivery preflight runs `factory preflight --factory <0.5.0 factory folder>` (carrying the factory's `checks/`).
  - Verification:
    - command: ["sh", "-c", "for f in scripts/status.py scripts/view.py scripts/metrics.py scripts/approve.sh scripts/preflight-delivery.sh scripts/validate-ci-walden.sh scripts/close.py tests/status.test.sh tests/view.test.sh tests/metrics.test.sh tests/approve.test.sh tests/preflight.test.sh tests/close.test.sh; do if [ -e \"$f\" ]; then echo \"still present: $f\"; exit 1; fi; done; echo '7 stage-0 scripts and 6 test files removed'"]
      expect_output: "7 stage-0 scripts and 6 test files removed"
      covers: ["C5"]
    - command: ["sh", "-c", "if grep -nE 'bin/(status|view|metrics|close)\\.py|bin/(approve|preflight-delivery|validate-ci-walden)\\.sh' references/running.md SKILL.md references/lessons.md tests/lint.sh tests/lint.test.sh; then exit 1; fi; echo 'telemetry docs and lint use bin/factory'"]
      expect_output: "telemetry docs and lint use bin/factory"
      covers: ["R3.AC6", "R3.AC9", "R4.AC3", "R4.AC5"]
    - command: ["sh", "-c", "grep -Fq 'bin/factory status' tests/lint.sh && grep -Fq 'bin/factory close' tests/lint.sh && echo 'lint.sh checks R3.AC6 on bin/factory'"]
      expect_output: "lint.sh checks R3.AC6 on bin/factory"
      covers: ["R3.AC6"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R3.AC6)"
      covers: ["R3.AC6", "R3.AC9", "R4.AC3", "R4.AC5", "C5"]
      timeout: 10m
    - command: ["bash", "tests/lint.sh"]
      expect_output: " passed, 0 failed"
      covers: ["C5"]
      timeout: 10m
    - command: ["bash", "tests/lint.test.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R4.AC6)"
      covers: ["R4.AC3", "R4.AC5", "R4.AC6"]
      timeout: 15m
    - command: ["bash", "tests/formats.test.sh"]
      expect_output: " passed, 0 failed"
      covers: ["C5"]
      timeout: 10m

- [x] 14. Update `tests/lib.sh`, `tests/telemetry.test.sh`, `tests/formats.test.sh`, `tests/telemetry-round.test.sh`, and add `TestSetup_OtelDocs_R2_AllTelemetryModules` (revision `setup-out`)
  - Requirements: `R1.AC1`, `R1.AC3`, `R2.AC1`, `R2.AC2`, `R5.AC1`, `R5.AC2`, `R5.AC3`, `R5.AC4`, `R5.AC5`, `R5.AC6`, `R5.AC7`, `R5.AC8`, `R6.AC1`, `R6.AC2`, `R6.AC3`, `R6.AC4`, `R6.AC5`, `R6.AC6`, `R6.AC7`, `R6.AC8`, `R6.AC9`, `R6.AC10`, `R7.AC1`, `R7.AC2`, `R7.AC3`, `R7.AC4`, `R7.AC5`, `R7.AC6`, `NFR1`, `NFR2`, `NFR3`, `C2`, `C4`, `C5`, `C6`
  - Design: Architecture (revision `setup-out`, "`factory-setup` Go tests", "`tests/formats.test.sh`", "`tests/telemetry-round.test.sh`"), Verification Plan, Testability Matrix (`R1.AC1`, `R1.AC3`, `R2.AC1`, `R2.AC2`, `R5.AC8`, `R6`, `R7`), Shared files
  - Notes: Complete this task before task 15 (and before `script-event-hooks` task 28, `factory-metrics-and-lifecycle` task 27, and `agent-session-tracing` task 24, which reuse `tests/lib.sh`).
    1. In `tests/lib.sh`: export `FACTORY_NOTIFY_SILENT=1` at top; expose a lazy `ensure_factory_bin` helper caching `FACTORY_BIN` in its own temp dir `FACTORY_BIN_DIR=$(mktemp -d "${TMPDIR:-/tmp}/factory-bin.XXXXXX")` outside `$SCRATCH` (removed in `cleanup()` on `EXIT`), building from `$SKILL/cmd/factory` whenever `[ -d "$SKILL/cmd/factory" ]` with `GOFLAGS=-mod=readonly GOWORK=off CGO_ENABLED=0 GOOS="$(go env GOHOSTOS)" GOARCH="$(go env GOHOSTARCH)" go build -trimpath -buildvcs=false -o "$FACTORY_BIN_DIR/factory" ./cmd/factory` (matching `install.sh`) and falling back to `$SKILL/scripts/factory` only when `cmd/factory` is absent; update `new_factory` to call `ensure_factory_bin` and `"$FACTORY_BIN" init "$F" --skill "$SKILL" --name "test round" --prefix t` (dropping the `bin/notify.sh` stub); update `new_repo` to call `"$F/bin/factory" worktree add "$repo" "$checkout" "$feature"`.
    2. In `tests/telemetry.test.sh` (`mkfactory`, `:163`): call `ensure_factory_bin` and `"$FACTORY_BIN" init "$F2" --skill "$SKILL" --name "$2" --prefix t` (keeps `otel-core-and-exporter` green across `begin()` scratch resets without a spec revision).
    3. In `internal/setup/round_test.go`: add `TestSetup_OtelDocs_R2_AllTelemetryModules` globbing `scripts/telemetry_*.py` plus `scripts/telemetry.py` (all 16 files), asserting every file exists executable and byte-equal immediately after initial `factory init` (`R2.AC1`), and then removing `bin/telemetry.py` plus a `telemetry_*.py` module and verifying `factory init --update-scripts` restores both executable and byte-equal (`R2.AC2`). Mark any duration constant in `*_test.go` with `// clock-bound`.
    4. In `tests/formats.test.sh`: retire the `wait.py` closing-line check (`:87-111`), update `R5.AC8` (`:259-260`) to `bin/factory lock fmt -- true`, update factory/worktree calls (`:340,388,391`) to `ensure_factory_bin` + `"$FACTORY_BIN" init --skill "$SKILL"` and `bin/factory worktree`, extend the backticked `bin/factory <cmd>` `case` statement (`:359`) to `worktree | agents | delivery` accepting bare/alternation group tokens via `^usage: factory <group> <command>` while still rejecting `^commands:$` on concrete two-word subcommands, and strip tokens from bare `--` onward before checking `--<option>` flags against `--help`.
    5. In `tests/telemetry-round.test.sh`: call `ensure_factory_bin` in `run_round`, repoint steps 0–9 to `"$FACTORY_BIN" init --skill "$SKILL"`, `"$FACTORY_BIN" init --new-product "$R/product" --skill "$SKILL"` (`:311`), `bin/factory worktree add`, `bin/factory agents up`, `bin/factory lock`, `env -u FACTORY_NOTIFY_SILENT HERDR_ENV=1 bin/factory notify`, and `bin/factory agents remove` (dropping the `scripts/notify.sh` copy), update `off_contrast` (`:392`) to `"$F/bin/factory" notify` (which still writes the spool under `FACTORY_NOTIFY_SILENT=1` without firing live notifications), and update the `c_R6_AC8` pass/fail label (`:487`) to name `bin/factory agents up`.
  - Verification:
    - command: ["sh", "-c", "if grep -nE 'factory-init\\.sh|worktree\\.sh|with-lock\\.sh|notify\\.sh|agents\\.py|wait\\.py' tests/lib.sh tests/telemetry.test.sh tests/formats.test.sh tests/telemetry-round.test.sh; then exit 1; fi; echo 'lib.sh, telemetry, formats, and telemetry-round use bin/factory'"]
      expect_output: "lib.sh, telemetry, formats, and telemetry-round use bin/factory"
      covers: ["R5.AC8", "R6.AC1", "R6.AC8", "C5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R2_AC7_TelemetryEnvDefaultAndEnable$", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R2_AC7_TelemetryEnvDefaultAndEnable"
      covers: ["R1.AC1", "R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_OtelDocs_R2_AllTelemetryModules$", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_OtelDocs_R2_AllTelemetryModules"
      covers: ["R2.AC1", "R2.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R2_AC6_UpdateScriptsRestoresTelemetry$", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R2_AC6_UpdateScriptsRestoresTelemetry"
      covers: ["R2.AC2"]
    - command: ["bash", "tests/formats.test.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R5.AC8)"
      covers: ["R5.AC1", "R5.AC2", "R5.AC3", "R5.AC4", "R5.AC5", "R5.AC6", "R5.AC7", "R5.AC8", "NFR3"]
      timeout: 10m
    - command: ["bash", "tests/telemetry-round.test.sh"]
      expect_output: "ok    every criterion of otel-docs-and-integration-tests holds (16)"
      covers: ["R6.AC1", "R6.AC2", "R6.AC3", "R6.AC4", "R6.AC5", "R6.AC6", "R6.AC7", "R6.AC8", "R6.AC9", "R6.AC10", "R7.AC1", "R7.AC2", "R7.AC3", "R7.AC4", "R7.AC5", "R7.AC6", "NFR2", "NFR3"]
      timeout: 15m

- [x] 15. Remove the 8 stage-3 scripts and 6 Bash test files atomically with updating docs, roles, templates, `tests/lint.sh`, `tests/lint.test.sh`, `scripts/telemetry.py`, and `internal/status/status.go` (revision `setup-out`)
  - Requirements: `R3.AC6`, `R3.AC9`, `R4.AC3`, `R4.AC5`, `R4.AC6`, `C2`, `C4`, `C5`
  - Design: Architecture (revision `setup-out`, "`tests/lint.sh`", "`tests/lint.test.sh`", stage-3 preflight gate), Verification Plan, Testability Matrix (`R3.AC6`, `R3.AC9`, `R4.AC3`, `R4.AC5`, `R4.AC6`)
  - Notes: Complete after task 14, `board-views` task 10, `factory-checks` task 9, `factory-close` task 8, `script-event-hooks` task 28, `factory-metrics-and-lifecycle` task 27, and `agent-session-tracing` task 24 so every surviving test already runs on `bin/factory`. Perform the removal and document/lint updates together in one atomic transition so `tests/lint.sh` passes immediately:
    1. Remove the 8 stage-3 scripts (`scripts/{with-lock.sh,worktree.sh,agents.py,factory-init.sh,factory-adopt.py,notify.sh,wait.py,telemetry-hook.sh}`) and 6 Bash test files (`tests/{with-lock,agents,init,adopt,product,wait}.test.sh`).
    2. Update all callers to `bin/factory`: roles (`assets/factory/roles/{implementer,orchestrator,reviewer}.md`, preserving role line limits), `assets/factory/{PLAN.md,team.tsv,hooks/README.md}` (including bare `with-lock.sh` at `hooks/README.md:12`), `assets/factory/skills/{benchmark-checklist,correct,create-verification-skill}/SKILL.md`, `assets/product/README.md`, `SKILL.md` (body + Scripts table leaving `bin/factory`, `bin/session-costs.py`, `bin/telemetry.py`), `README.md`, `references/{agent-clis,integration-and-delivery,interview,lessons,running}.md` (preserving `of a holder that is gone`, `pgrep -l -g`, `kill -- -` in `references/running.md` section 5 for `script-event-hooks` task 22 while updating bare `with-lock.sh` at `:134`, keeping section 11 rule titles in `references/lessons.md` unchanged, and in `references/lessons.md:316` section 12 backlog item 13 avoiding an invented `--needs-answer` flag inside backticked `` `bin/factory notify ...` `` since `tests/formats.test.sh` rejects unknown options on `bin/factory` commands — e.g. drop `bin/` or put `--needs-answer` outside the backticks). Do NOT edit `CHANGELOG.md` (reserved for release item R).
    3. Update `scripts/telemetry.py:94` hint (`factory init <factory-dir> --update-scripts`), `scripts/telemetry_emit.py:79` docstring (`bin/with-lock.sh` -> `bin/factory lock`, avoiding an unexpected refusal in Q4 Option B's 0.5.0 preflight), `scripts/telemetry_session.py:462` comment (`scripts/agents.py`), and `internal/status/status.go:404` (`bin/factory lock %s --recover`).
    4. Update `tests/lint.sh`: `R3.AC6` (`:338`) -> `"bin/factory agents up"`, comment at `:30`, and agent CLI `KINDS` check (`:460-488`) querying `factory agents kinds --json` (building `./cmd/factory` into `$SCRATCH/factory` with `GOFLAGS=-mod=readonly GOWORK=off CGO_ENABLED=0 GOOS="$(go env GOHOSTOS)" GOARCH="$(go env GOHOSTARCH)" go build -trimpath -buildvcs=false` whenever `[ -d cmd/factory ]`, falling back to `./scripts/factory` on installed copies and `tests/lint.test.sh`'s `$TREE`; note `factory agents kinds --json` exposes `"role_option"` rather than `"role"`, and preserve the exact failure/diagnostic strings `"the rows of the agent CLIs"` and `"agent-clis.md does not show the row of claude"` asserted by `tests/lint.test.sh:66-74`).
    5. Update `tests/lint.test.sh`: call `ensure_factory_bin` once and copy `"$FACTORY_BIN"` into `"$TREE/scripts/factory"` inside `copy()` (avoiding ~30 Go rebuilds), and switch the shell/python syntax-error cases (`:35,38`) from removed `scripts/notify.sh` / `scripts/wait.py` to `install.sh` and `scripts/telemetry.py`.
    6. Gate (Question 4, Option B decided by operator): 0.6.0's `factory preflight --factory <0.6.0 factory folder>` (with `checks/` and `tools/shellcheck/shellcheck`) must pass with 0 findings; beside it, 0.5.0's compiled `bin/factory preflight` on a throwaway clone with an empty `scripts/factory-init.sh` committed must refuse only the known intentional historical/fixture/synthetic lines (`CHANGELOG.md`, `internal/lock/testdata/with-lock-0.5.0.sh`, `internal/checks/preflight_test.go`, `factory-wait/requirements.md`, `factory-commands/design.md`, `otel-core-and-exporter/requirements.md`, etc.).
  - Verification:
    - command: ["sh", "-c", "for f in scripts/with-lock.sh scripts/worktree.sh scripts/agents.py scripts/factory-init.sh scripts/factory-adopt.py scripts/notify.sh scripts/wait.py scripts/telemetry-hook.sh tests/with-lock.test.sh tests/agents.test.sh tests/init.test.sh tests/adopt.test.sh tests/product.test.sh tests/wait.test.sh; do if [ -e \"$f\" ]; then echo \"still present: $f\"; exit 1; fi; done; echo '8 stage-3 scripts and 6 test files removed'"]
      expect_output: "8 stage-3 scripts and 6 test files removed"
      covers: ["C5"]
    - command: ["sh", "-c", "if grep -nE 'bin/(with-lock|worktree|notify|telemetry-hook)\\.sh|bin/(agents|wait)\\.py|scripts/(with-lock|worktree|notify|telemetry-hook|factory-init)\\.sh|scripts/(agents|wait|factory-adopt)\\.py|factory-init\\.sh|factory-adopt\\.py' references/running.md SKILL.md README.md references/lessons.md references/agent-clis.md references/integration-and-delivery.md references/interview.md assets/factory/PLAN.md assets/factory/team.tsv assets/factory/roles/*.md assets/factory/hooks/README.md assets/factory/skills/*/SKILL.md assets/product/README.md tests/lint.sh tests/lint.test.sh scripts/telemetry.py scripts/telemetry_emit.py scripts/telemetry_session.py internal/status/status.go || grep -nE 'with-lock\\.sh' references/running.md assets/factory/hooks/README.md; then exit 1; fi; echo 'docs, templates, lint, telemetry scripts, and status.go use bin/factory'"]
      expect_output: "docs, templates, lint, telemetry scripts, and status.go use bin/factory"
      covers: ["R3.AC6", "R3.AC9", "R4.AC3", "R4.AC5"]
    - command: ["sh", "-c", "grep -Fq 'bin/factory agents up' tests/lint.sh && grep -Fq 'agents kinds --json' tests/lint.sh && echo 'lint.sh checks R3.AC6 and KINDS via bin/factory'"]
      expect_output: "lint.sh checks R3.AC6 and KINDS via bin/factory"
      covers: ["R3.AC6", "C5"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R3.AC6)"
      covers: ["R3.AC6", "R3.AC9", "R4.AC3", "R4.AC5", "C5"]
      timeout: 10m
    - command: ["bash", "tests/lint.sh"]
      expect_output: " passed, 0 failed"
      covers: ["C5"]
      timeout: 10m
    - command: ["bash", "tests/lint.test.sh"]
      expect_output: "ok    criterion holds (otel-docs-and-integration-tests R4.AC6)"
      covers: ["R4.AC3", "R4.AC5", "R4.AC6"]
      timeout: 15m
    - command: ["bash", "tests/formats.test.sh"]
      expect_output: " passed, 0 failed"
      covers: ["C5"]
      timeout: 10m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R5_AC3_", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R5_AC3_"
      covers: ["C5"]

