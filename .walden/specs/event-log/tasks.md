---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-12T11:59:02Z
last_modified: 2026-12-12T12:56:51Z
approved_fingerprint: sha256:1a643317c0f026127991970311e7a4900bd4d88938fc8dcc432bf9aa2d5726e3
source_design_approved_at: 2026-12-12T11:37:52Z
source_design_fingerprint: sha256:9f339c64b0bf845bafca5597fb8a8720587a373b4d6ee2a5cc3871cbe9001062
---

# Implementation Plan

Conventions of every task below:

- **Files.** New: `go.mod`, `skill.go` (package `skill`, at the root), `cmd/factory/main.go`, and the files of `internal/board`, `internal/eventlog` and `internal/cli` with their `_test.go` files, as the design's Architecture lays them out. `internal/cli/commands.go` holds the table of commands. Task 6 changes two lines of copies in `tests/install.test.sh` and `tests/init.test.sh`. No other file: no script of `scripts/`, no template, no `CHANGELOG.md` (`C5`).
- **The test of a criterion.** Each criterion has one Go test function (`R5.AC16` has two, see below) whose name starts with `TestEventLog_R<n>_AC<m>_`, followed by a few words of its own (`TestEventLog_R2_AC3_ConcurrentProcesses`), in the package that the step names. The underscore after the number keeps `R4_AC1_` apart from `R4_AC10_`. A test may hold subtests. Its proof runs `go test -count=1 -v -run '^TestEventLog_R<n>_AC<m>_' ./<package>` and matches `--- PASS: TestEventLog_R<n>_AC<m>_`. With no such test, `go test` prints `testing: warning: no tests to run` and no `--- PASS:` line, so a missing or renamed test cannot pass; a failing one exits 1. `-count=1` keeps Go from reusing a cached result.
- **Expected values.** Literals written in the test by hand: event lines, keys, `seq` values, times, ids, counts, phase words, messages and exit codes, as the requirements' checks and the design's matrix state them. No test computes an expected value with `internal/board` or `internal/eventlog`. The test of `NFR1` parses only the files of `internal/board` that are not `_test.go` files: a test may import `os` to read a file, and the package may not (review finding 0.33). Two values come from outside the code under test: the version, read from `SKILL.md` by a small parser in the test (`R1.AC7`, `R10.AC4`); and the state that `Fold` gives for a log read back from disk, compared with the state that the follow-up received (`R7.AC1`), which is a comparison of two paths through the same function, as the requirement asks. In stage-2 revision `readers-out` (task 8), `R8.AC3` asserts the exact eleven phase words directly without reading removed `scripts/status.py`.
- **The seams.** The clock is `Log.Now` and `cli.Env.Now`. The file system and the two hooks around the lock are unexported fields of `eventlog.Log`, set only by the tests of `internal/eventlog`. The test command `probe` of `R10.AC1` and `R10.AC2` is added to the table of commands inside the test only, and removed by `t.Cleanup`.
- **Read-only.** Every test works in `t.TempDir()`, builds the binary into `t.TempDir()` with `go build -o`, and writes nothing in the repository, so `walden verify` can run every proof again. The tests that read `SKILL.md` only read it.
- **Timing.** One bounded wait: the test of `R2.AC1` checks for 200 ms that the append has not passed `afterLock` while the test holds the lock (design, gap line of `R2.AC1`); it can only let a broken lock pass on a machine slower than that, never fail a correct one. `R2.AC3` starts 8 child processes of the test binary that append 25 events each. The tests of `R10.AC4`, `R10.AC5` and the end-to-end test run `go build`, a few seconds each with a warm build cache. No test waits whole seconds (`NFR4`, task 7): the guard of task 7 fails on any `time.Second`, `time.Minute` or `time.Hour` in a `_test.go` file, except on a line that carries the comment `// clock-bound` (revision `one-marker`: one repository-wide marker in place of `NFR4 bound` and `NFR5 bound`). That comment marks a duration that no passing run waits on the wall clock: a deadline that only a failing run reaches, such as the limit on the child processes of `R2.AC3`, or a duration given to the clock of a test, such as the clock that goes back one minute in `R1.AC5` (`t0.Add(-time.Minute) // clock-bound`). A time for the clock is best written with `time.Date`, which needs no comment (review finding 0.36).
- **No whole suite.** No step runs `tests/run.sh` or `go test ./...`: each step runs the test of its criterion, task 6 two test files of `tests/`, and task 7 the end-to-end test and `go vet ./...`, which compiles and does not run the tests. The whole suite runs at integration, on the merged tree.
- **Test-first.** The implementer writes the test of a criterion, sees it fail on the code as it is, then writes the code.
- **The order of the tasks.** Each task needs only the code of the tasks before it, so every test fails first on the code as it is (review finding 0.29): the board package (tasks 1 to 3), then the command line with `eventlog.Read`, `Verify` and `factory log verify` (task 4), with `R3.AC1`, since `Read` skips the cut line (review finding 0.35), then the append (task 5), whose tests may run `Verify`, then the copies of task 6 and the end-to-end test of task 7. `R4.AC5` is in task 2, because its check needs `Apply` of `item.added` and the check of `R5.AC1`.
- **Clauses proven in another criterion's test.** Two checks of the requirements end with a clause about the log or `verify` that their own package cannot see (review finding 0.30). The test of `R9.AC2` in `internal/cli` also runs `factory log verify` on the two logs of `R5.AC17`, the first a `note` followed by two valid notes, and asserts exactly one problem line, naming line 1, then line 4 (review finding 0.37); its step covers `R5.AC17`. The test of `R2.AC4` in `internal/eventlog` also appends a `log.opened` and a `log.repaired` as a caller and asserts that the log's bytes are unchanged; its step covers `R4.AC9`.
- **`R5.AC16` has two tests,** one per package that can see a part of its check. `TestEventLog_R5_AC16_` in `internal/board` (task 2) asserts what `Check` returns after `round.closed`, a `log.repaired` by `factory` included. `TestEventLog_R5_AC16_RepairAfterClose` in `internal/cli` (task 5) writes a log whose last event is `round.closed`, adds 30 bytes without a newline, appends a `note` with `eventlog.Append`, asserts that the last two lines are `log.repaired` with `{"removed_bytes": 30}` and the note, and that `Main` with `log verify` on that folder returns 0. It is in task 5 because it needs the append, and it fails first there because the append does not exist yet.
- **Task 6 and the change that builds the command.** `tests/install.test.sh` and `tests/init.test.sh` gain, in the change that ships the command with the skill (the branch that builds `./cmd/factory` in `install.sh` and `scripts/factory-init.sh`), copies of the tree that take `go.mod`, `cmd` and `internal` and build the command from them. The package `skill` of this feature is a file at the root, so those copies must take it too, or the build fails on its import (review finding 0.28). That branch is merged into this one with `git merge --no-ff` before task 6 starts. Task 6 makes the two copies take every `*.go` file at the root of the tree as well, so a later root file needs no change of the tests. The step of `tests/init.test.sh` holds today and is a guard: after task 4, without task 6, the copy of `init.test.sh` lacks `skill.go`, `factory-init.sh` fails in it, and the step fails; task 6 fails today through its step of `tests/install.test.sh`, whose line is printed only once the tree has the command and its copy builds. Both files are shared with that change, which is merged first.
- **Shared files.** `internal/cli/commands.go` is extended by the features that add commands; this feature is merged first. `SKILL.md` is read, never changed.
- **The end-to-end test,** `TestEventLog_EndToEnd_` in `internal/cli` (task 7): it builds the binary into `<tmp>/bin/factory`, makes a factory folder in `<tmp>` with `board/`, `state/` and `factory.env`, appends events with `eventlog.Append`, and runs the binary from another folder: `factory log verify` exits 0 on that log, 1 after a line is edited by hand, and 1 after 30 bytes are added without a newline, with the log's bytes unchanged by each run. It asserts the exit codes and the unchanged bytes; the fields of `log.opened` and the count of problem lines are asserted by the tests of `R1.AC7` and `R9.AC2`, so its step does not cover them (review finding 0.32).
- **Revision `delivery-merged` (task 9).** Adds `case "delivery.merged":` with pure helper `hasIntegrated(s)` in `internal/board/check.go#checkType` (`R5.AC18`), leaving `delivery.merged` fields (`R4`), format 1 (`C6`), and `R8.AC2` unchanged. Shared with K2 (`done-integration`) on `internal/board/check.go` and `internal/board/check_test.go`; K1 merges first.
- **Revision `done-integration` (task 10).** Removes `review: true` from `integration` in `internal/board/types.go#steps`, guards `case "review.round":` in `internal/board/check.go#checkType` with pure helper `acceptsReviewRound(step string) bool { return stepNamed(step).review || step == reviewScope }`, updates the comment on `board.ReviewStep` in `internal/board/lists.go`, updates `TestEventLog_R5_AC13_ReviewStepClosesWithItsRound` (`internal/board/check_test.go:171`) to check the three item review steps (`round0`, `review`, `delta`) rather than expecting `integration` to be refused, and adds four exact-anchored tests (`TestEventLog_R5_AC13_DoneIntegration`, `TestEventLog_R5_AC14_ReviewAfterIntegrationDone`, `TestEventLog_R5_AC15_IntegrationRound0Refused`, `TestEventLog_R7_AC11_IntegrationStepDone`) so every proof fails on today's code before implementation (design round 0 finding 0.1) while still matching the prefix patterns of tasks 2 and 3 on `walden verify`. Shared with K1 (`delivery-merged`) on `internal/board/check.go` and `internal/board/check_test.go`; K1 merges first.
- **Revision `setup-out` (task 11).** Stage 3 removes `scripts/factory-init.sh` and `tests/init.test.sh` (replaced by `bin/factory init`, feature `factory-setup`). Tasks 6 and 8 replace their `tests/init.test.sh` steps with `factory-setup` Go tests (`TestSetup_R2_AC5_BinCopySkipsNonRegularAndFactoryDash` and `TestSetup_R8_AC2_InstallNoticesDirtySkillGo` in `./internal/setup`), while `tests/install.test.sh` stays and continues proving `install.sh` builds `./cmd/factory` with root `skill.go`.
- **Proofs run when this plan was written.** Every proof was run once on this worktree at `b680c56` (approved design, no Go code), again at `d948166` after round 0 of the tasks moved them and changed three steps, and the step of `R3.AC1` once more at `5b3c79b` in task 4 (it printed `go: go.mod file not found` and exited 1): the 77 steps of `go test` printed `go: go.mod file not found in current directory or any parent directory` and exited 1; the step of `go.mod` exited 2 (`grep: go.mod: No such file or directory`); the step of `gofmt` and `go vet` exited 1 (`directory prefix . does not contain main module`); the step of the tracked binary printed `no go.mod` and exited 1; the step of `NFR4` printed `no test waits whole seconds` and holds today, as a guard must, and task 7 fails through its other steps. On a scratch folder outside the repository the step of `NFR4` exited 1 and printed the line of a test holding `time.Sleep(time.Duration(n) * time.Second)`, `<-time.After(3 * time.Second)` and `d := time.Second`, and passed over a line marked `NFR4 bound`; the step of the tracked binary exited 1 where `git ls-files` fails. Task 6: `tests/install.test.sh` ended `73 passed, 0 failed` without the line of the step (1 second), and `tests/init.test.sh` printed the line of its guard (1.3 seconds). On a clone of this branch with the change that builds the command merged, `tests/install.test.sh` printed `skip  this tree has no cmd/factory yet` and ended `94 passed, 0 failed`, so the step fails until the command exists and its copy builds. The form of a `go test` step was checked in a scratch module outside the repository: with only `TestEventLog_R4_AC10_Other`, the step of `R4.AC1` printed `testing: warning: no tests to run` and no `--- PASS:` line; with `TestEventLog_R4_AC1_UnknownType` added, it printed `--- PASS: TestEventLog_R4_AC1_UnknownType`. The step of `R5.AC16` in `internal/cli`, added by the revision of `R5.AC16`, was run once at `60c4061` with the revised text: it printed `go: go.mod file not found` and exited 1, as did the unchanged step of `R5.AC16` in `internal/board`. For revision `delivery-merged` (task 9), the proof of `R5.AC18` was run at `31feda6` and failed as expected (`testing: warning: no tests to run`, no `--- PASS: TestEventLog_R5_AC18_` line); the three regression guards (`TestEventLog_R8_AC2_`, `TestEventLog_NFR1_BoardImports`, and `gofmt`/`go vet` on `internal/board`) ran and passed. For revision `done-integration` (task 10), all four new exact-anchored proofs (`TestEventLog_R5_AC13_DoneIntegration`, `TestEventLog_R5_AC14_ReviewAfterIntegrationDone`, `TestEventLog_R5_AC15_IntegrationRound0Refused`, `TestEventLog_R7_AC11_IntegrationStepDone`) were run at `7b44a2e` and failed as expected (`testing: warning: no tests to run`, no `--- PASS:` line); the five regression test guards (`TestEventLog_R5_AC13_ReviewStepClosesWithItsRound`, `TestEventLog_R5_AC14_RoundNeedsAnOpenReviewStep`, `TestEventLog_R5_AC15_Round0ExactlyForStepRound0`, `TestEventLog_R7_AC11_RoundSteps`, `TestEventLog_NFR1_BoardImports`) and `gofmt`/`go vet` on `internal/board` ran and passed.

- [x] 1. Add the Go module, the event and the table of types, with `Prepare` and the checks of one event
  - Requirements: `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC4`, `R4.AC6`, `R4.AC7`, `R4.AC8`, `R4.AC9`, `R4.AC10`, `NFR1`, `NFR5`, `C1`, `C2`
  - Design: Architecture ("The event in Go", "The table of types", "Prepare, Check, Apply, Fold"), Verification Plan
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R4_AC1_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R4_AC1_"
      covers: ["R4.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R4_AC2_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R4_AC2_"
      covers: ["R4.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R4_AC3_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R4_AC3_"
      covers: ["R4.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R4_AC4_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R4_AC4_"
      covers: ["R4.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R4_AC6_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R4_AC6_"
      covers: ["R4.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R4_AC7_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R4_AC7_"
      covers: ["R4.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R4_AC8_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R4_AC8_"
      covers: ["R4.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R4_AC9_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R4_AC9_"
      covers: ["R4.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R4_AC10_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R4_AC10_"
      covers: ["R4.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_NFR1_BoardImports", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_NFR1_BoardImports"
    - command: ["sh", "-c", "grep -qx 'go 1.22' go.mod && ! grep -q 'require' go.mod && echo 'go.mod: go 1.22, no require'"]
      expect_output: "go.mod: go 1.22, no require"
- [x] 2. Check an event against the state, and set the values that the binary owns
  - Requirements: `R4.AC5`, `R5.AC1`, `R5.AC2`, `R5.AC3`, `R5.AC4`, `R5.AC5`, `R5.AC6`, `R5.AC7`, `R5.AC8`, `R5.AC9`, `R5.AC10`, `R5.AC11`, `R5.AC12`, `R5.AC13`, `R5.AC14`, `R5.AC15`, `R5.AC16`, `R5.AC17`, `R6.AC1`, `R6.AC2`, `R6.AC3`
  - Design: Architecture ("Prepare, Check, Apply, Fold", "The state"), Verification Plan
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R4_AC5_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R4_AC5_"
      covers: ["R4.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R5_AC1_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R5_AC1_"
      covers: ["R5.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R5_AC2_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R5_AC2_"
      covers: ["R5.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R5_AC3_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R5_AC3_"
      covers: ["R5.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R5_AC4_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R5_AC4_"
      covers: ["R5.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R5_AC5_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R5_AC5_"
      covers: ["R5.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R5_AC6_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R5_AC6_"
      covers: ["R5.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R5_AC7_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R5_AC7_"
      covers: ["R5.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R5_AC8_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R5_AC8_"
      covers: ["R5.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R5_AC9_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R5_AC9_"
      covers: ["R5.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R5_AC10_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R5_AC10_"
      covers: ["R5.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R5_AC11_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R5_AC11_"
      covers: ["R5.AC11"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R5_AC12_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R5_AC12_"
      covers: ["R5.AC12"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R5_AC13_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R5_AC13_"
      covers: ["R5.AC13"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R5_AC14_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R5_AC14_"
      covers: ["R5.AC14"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R5_AC15_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R5_AC15_"
      covers: ["R5.AC15"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R5_AC16_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R5_AC16_"
      covers: ["R5.AC16"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R5_AC17_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R5_AC17_"
      covers: ["R5.AC17"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R6_AC1_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R6_AC1_"
      covers: ["R6.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R6_AC2_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R6_AC2_"
      covers: ["R6.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R6_AC3_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R6_AC3_"
      covers: ["R6.AC3"]
- [x] 3. Fold the events into the state, with the phase of every item and the round steps
  - Requirements: `R7.AC2`, `R7.AC3`, `R7.AC4`, `R7.AC5`, `R7.AC6`, `R7.AC7`, `R7.AC8`, `R7.AC9`, `R7.AC10`, `R7.AC11`, `R8.AC1`, `R8.AC2`, `R8.AC3`, `NFR1`
  - Design: Architecture ("The state", "Prepare, Check, Apply, Fold"), Verification Plan
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R7_AC2_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R7_AC2_"
      covers: ["R7.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R7_AC3_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R7_AC3_"
      covers: ["R7.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R7_AC4_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R7_AC4_"
      covers: ["R7.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R7_AC5_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R7_AC5_"
      covers: ["R7.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R7_AC6_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R7_AC6_"
      covers: ["R7.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R7_AC7_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R7_AC7_"
      covers: ["R7.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R7_AC8_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R7_AC8_"
      covers: ["R7.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R7_AC9_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R7_AC9_"
      covers: ["R7.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R7_AC10_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R7_AC10_"
      covers: ["R7.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R7_AC11_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R7_AC11_"
      covers: ["R7.AC11"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R8_AC1_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R8_AC1_"
      covers: ["R8.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R8_AC2_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R8_AC2_"
      covers: ["R8.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R8_AC3_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R8_AC3_"
      covers: ["R8.AC3"]
- [x] 4. Give every command one rule for help, usage and exit status, with `factory version`, the factory folder, and `factory log verify` over `eventlog.Read` and `Verify`
  - Requirements: `R10.AC1`, `R10.AC2`, `R10.AC3`, `R10.AC4`, `R10.AC5`, `R9.AC1`, `R9.AC2`, `R9.AC3`, `R9.AC4`, `R9.AC5`, `R9.AC6`, `R5.AC17`, `R3.AC1`, `NFR5`, `C1`
  - Design: Architecture ("The command line", the package `skill`, "Verify", `Read` in "The files and the append"), Verification Plan
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R10_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestEventLog_R10_AC1_"
      covers: ["R10.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R10_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestEventLog_R10_AC2_"
      covers: ["R10.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R10_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestEventLog_R10_AC3_"
      covers: ["R10.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R10_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestEventLog_R10_AC4_"
      covers: ["R10.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R10_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestEventLog_R10_AC5_"
      covers: ["R10.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R9_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestEventLog_R9_AC1_"
      covers: ["R9.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R9_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestEventLog_R9_AC2_"
      covers: ["R9.AC2", "R5.AC17"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R9_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestEventLog_R9_AC3_"
      covers: ["R9.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R9_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestEventLog_R9_AC4_"
      covers: ["R9.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R9_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestEventLog_R9_AC5_"
      covers: ["R9.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R9_AC6_", "./internal/cli"]
      expect_output: "--- PASS: TestEventLog_R9_AC6_"
      covers: ["R9.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R3_AC1_", "./internal/eventlog"]
      expect_output: "--- PASS: TestEventLog_R3_AC1_"
      covers: ["R3.AC1"]
- [x] 5. Append to the log on disk: the lock, the sync, the repair of a cut line, `ROUND`
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R1.AC4`, `R1.AC5`, `R1.AC6`, `R1.AC7`, `R1.AC8`, `R1.AC9`, `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `R2.AC5`, `R2.AC6`, `R2.AC7`, `R2.AC8`, `R3.AC2`, `R3.AC3`, `R7.AC1`, `R4.AC9`, `R5.AC16`, `NFR2`, `NFR3`, `NFR4`, `NFR5`
  - Design: Architecture ("The files and the append"), Failure Modes And Tradeoffs, Verification Plan
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R1_AC1_", "./internal/eventlog"]
      expect_output: "--- PASS: TestEventLog_R1_AC1_"
      covers: ["R1.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R1_AC2_", "./internal/eventlog"]
      expect_output: "--- PASS: TestEventLog_R1_AC2_"
      covers: ["R1.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R1_AC3_", "./internal/eventlog"]
      expect_output: "--- PASS: TestEventLog_R1_AC3_"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R1_AC4_", "./internal/eventlog"]
      expect_output: "--- PASS: TestEventLog_R1_AC4_"
      covers: ["R1.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R1_AC5_", "./internal/eventlog"]
      expect_output: "--- PASS: TestEventLog_R1_AC5_"
      covers: ["R1.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R1_AC6_", "./internal/eventlog"]
      expect_output: "--- PASS: TestEventLog_R1_AC6_"
      covers: ["R1.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R1_AC7_", "./internal/eventlog"]
      expect_output: "--- PASS: TestEventLog_R1_AC7_"
      covers: ["R1.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R1_AC8_", "./internal/eventlog"]
      expect_output: "--- PASS: TestEventLog_R1_AC8_"
      covers: ["R1.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R1_AC9_", "./internal/eventlog"]
      expect_output: "--- PASS: TestEventLog_R1_AC9_"
      covers: ["R1.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R2_AC1_", "./internal/eventlog"]
      expect_output: "--- PASS: TestEventLog_R2_AC1_"
      covers: ["R2.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R2_AC2_", "./internal/eventlog"]
      expect_output: "--- PASS: TestEventLog_R2_AC2_"
      covers: ["R2.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R2_AC3_", "./internal/eventlog"]
      expect_output: "--- PASS: TestEventLog_R2_AC3_"
      covers: ["R2.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R2_AC4_", "./internal/eventlog"]
      expect_output: "--- PASS: TestEventLog_R2_AC4_"
      covers: ["R2.AC4", "R4.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R2_AC5_", "./internal/eventlog"]
      expect_output: "--- PASS: TestEventLog_R2_AC5_"
      covers: ["R2.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R2_AC6_", "./internal/eventlog"]
      expect_output: "--- PASS: TestEventLog_R2_AC6_"
      covers: ["R2.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R2_AC7_", "./internal/eventlog"]
      expect_output: "--- PASS: TestEventLog_R2_AC7_"
      covers: ["R2.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R2_AC8_", "./internal/eventlog"]
      expect_output: "--- PASS: TestEventLog_R2_AC8_"
      covers: ["R2.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R3_AC2_", "./internal/eventlog"]
      expect_output: "--- PASS: TestEventLog_R3_AC2_"
      covers: ["R3.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R3_AC3_", "./internal/eventlog"]
      expect_output: "--- PASS: TestEventLog_R3_AC3_"
      covers: ["R3.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R5_AC16_RepairAfterClose$", "./internal/cli"]
      expect_output: "--- PASS: TestEventLog_R5_AC16_RepairAfterClose"
      covers: ["R5.AC16", "R3.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R7_AC1_", "./internal/eventlog"]
      expect_output: "--- PASS: TestEventLog_R7_AC1_"
      covers: ["R7.AC1"]
- [x] 6. Copy the root package `skill.go` into the trees that the install and setup tests build
  - Requirements: `C1`
  - Design: Architecture (the package `skill`), Requirement Coverage ("Shared files")
  - Verification:
    - command: ["bash", "tests/install.test.sh"]
      expect_output: "ok    install.sh builds the command of this tree"
      timeout: 15m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R2_AC5_BinCopySkipsNonRegularAndFactoryDash$", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R2_AC5_BinCopySkipsNonRegularAndFactoryDash"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R8_AC2_InstallNoticesDirtySkillGo$", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R8_AC2_InstallNoticesDirtySkillGo"
- [x] 7. Prove the feature end to end with the built binary, and keep the Go tree clean
  - Requirements: `R9.AC1`, `R9.AC3`, `R10.AC5`, `NFR4`, `C3`, `C4`
  - Design: Verification Plan
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_EndToEnd_", "./internal/cli"]
      expect_output: "--- PASS: TestEventLog_EndToEnd_"
      covers: ["R9.AC1", "R9.AC3", "R10.AC5"]
    - command: ["sh", "-c", "out=$(gofmt -l .) && [ -z \"$out\" ] && go vet ./... && echo 'gofmt and go vet: clean' || { printf '%s\\n' \"$out\"; exit 1; }"]
      expect_output: "gofmt and go vet: clean"
    - command: ["sh", "-c", "hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' .); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"
    - command: ["sh", "-c", "files=$(git ls-files) || exit 1; if printf '%s\\n' \"$files\" | grep -qxE 'factory|scripts/factory|bin/factory|cmd/factory/factory'; then echo 'a built binary is tracked'; exit 1; fi; [ -f go.mod ] || { echo 'no go.mod'; exit 1; }; echo 'no built binary tracked'"]
      expect_output: "no built binary tracked"
- [x] 8. Decouple `R8.AC3` from removed `scripts/status.py` and keep `C1` coverage (revision `readers-out`, updated in `setup-out`)
  - Requirements: `R8.AC3`, `C1`
  - Design: Architecture (revision `readers-out`), Verification Plan, Testability Matrix (`R8.AC3`), Shared files
  - Notes: Update `internal/board/phase_test.go` (`TestEventLog_R8_AC3_`) to assert directly that the phase words produced across `R8.AC1` are the exact eleven words of `R8.AC3` without reading `../../scripts/status.py` (any new duration constant in `*_test.go` must carry `// clock-bound`). In stage 3 (`setup-out`, task 11), `tests/init.test.sh` is removed and its `C1` check is replaced by `TestSetup_R2_AC5_BinCopySkipsNonRegularAndFactoryDash` in `./internal/setup`.
  - Verification:
    - command: ["sh", "-c", "if grep -n 'status\\.py' internal/board/phase_test.go; then exit 1; fi; echo 'phase_test.go asserts R8.AC3 without reading scripts/status.py'"]
      expect_output: "phase_test.go asserts R8.AC3 without reading scripts/status.py"
      covers: ["R8.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R8_AC3_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R8_AC3_"
      covers: ["R8.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestStatus_R1_AC1_FoldFromLog$", "./internal/status"]
      expect_output: "--- PASS: TestStatus_R1_AC1_FoldFromLog"
      covers: ["R8.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R2_AC5_BinCopySkipsNonRegularAndFactoryDash$", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R2_AC5_BinCopySkipsNonRegularAndFactoryDash"
      covers: ["C1"]
- [x] 9. Refuse `delivery.merged` when no item has phase `integrated` (revision `delivery-merged`)
  - Requirements: `R5.AC18`, `NFR1`, `C4`, `C6`
  - Design: Architecture ("Prepare, Check, Apply, Fold", revision `delivery-merged`), Verification Plan, Testability Matrix (`R5.AC18`), Shared files
  - Notes: Add `case "delivery.merged":` in `internal/board/check.go#checkType` using a pure helper `hasIntegrated(s)` over `s.Items`, returning `refuse("type", "no item has phase %s", phaseIntegrated)` when zero items have phase `integrated`. Add `TestEventLog_R5_AC18_DeliveryMergedRequiresIntegrated` in `internal/board/check_test.go` covering: empty log (refused on field `type` naming `integrated`), items only in `review` or `ready` (refused), at least one item in `integrated` (accepted), an immediate second `delivery.merged` after items moved to `delivered` (refused), and a second `delivery.merged` after another item reaches `integrated` (accepted). Keep `internal/board` free of new imports (`NFR1`) and format 1 (`C6`) unchanged.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R5_AC18_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R5_AC18_"
      covers: ["R5.AC18"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R8_AC2_", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R8_AC2_"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_NFR1_BoardImports$", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_NFR1_BoardImports"
    - command: ["sh", "-c", "out=$(gofmt -l internal/board) && [ -z \"$out\" ] && go vet ./internal/board && echo 'internal/board: gofmt and go vet clean' || { printf '%s\\n' \"$out\"; exit 1; }"]
      expect_output: "internal/board: gofmt and go vet clean"
- [x] 10. Allow `step.done` on the round step `integration` while keeping `review.round` on open `integration` (revision `done-integration`)
  - Requirements: `R5.AC13`, `R5.AC14`, `R5.AC15`, `R7.AC11`, `NFR1`, `C4`, `C6`
  - Design: Architecture ("The table of types", "Prepare, Check, Apply, Fold", "The state", revision `done-integration`), Verification Plan, Testability Matrix (`R5.AC13`, `R5.AC14`, `R5.AC15`, `R7.AC11`), Shared files
  - Notes: In `internal/board/types.go#steps`, remove `review: true` from `{name: "integration", round: true}` so `stepRule.review` marks exclusively the three item review steps (`round0`, `review`, `delta`). Update the doc comment on `ReviewStep` in `internal/board/lists.go` to reflect item review steps (`round0`, `review`, `delta`). In `internal/board/check.go#checkType`, keep `case "step.done", "step.blocked", "step.paused":` unchanged and in `case "review.round":` replace `!stepNamed(t.Step.Step).review` with `!acceptsReviewRound(t.Step.Step)` where `acceptsReviewRound(step string) bool { return stepNamed(step).review || step == reviewScope }`, preserving the existing refusal field `"item"`, error text `"%s has no open review step"`, and round-0 check. Leave `internal/board/apply.go`, format 1 (`C6`), event types (`R4`), and item phases (`R8`) unchanged, and add no imports to `internal/board` (`NFR1`). Update `TestEventLog_R5_AC13_ReviewStepClosesWithItsRound` (`internal/board/check_test.go:171`) to check the three item review steps (`round0`, `review`, `delta`) instead of expecting `done("", "integration")` to be refused (design round 0 finding 0.1). Add four exact-anchored tests with hand-written expected literals and no whole-second waits: (1) `TestEventLog_R5_AC13_DoneIntegration` in `internal/board/check_test.go` asserting `ReviewStep` is true for `round0`, `review` and `delta` and false for `integration` and `test`, `step.done` on `round0`, `review` and `delta` is refused on `data.step` naming `review.round`, first `step.done` on open `integration` and `test` is accepted (clearing `RoundSteps[<step>].Step`), and a second `step.done` on each is refused on `data.step`; (2) `TestEventLog_R5_AC14_ReviewAfterIntegrationDone` in `internal/board/check_test.go` asserting `review.round` on `A` is refused with no open step or `implementation` and accepted with `review` or `delta`, and `review.round` with no item is refused with no open step, with `test` open, and after `integration` was closed by `step.done` (field `item`, `"has no open review step"`), accepted while `integration` is open, and refused immediately after; (3) `TestEventLog_R5_AC15_IntegrationRound0Refused` in `internal/board/check_test.go` asserting that with `integration` open, round 0 is refused on `data.round` and round 1 is accepted; (4) `TestEventLog_R7_AC11_IntegrationStepDone` in `internal/board/state_test.go` asserting that after `integration` review round 1 with finding `1.1` and open `test`, a subsequent `item.assigned` of `integration` to `wf-implementer` and `step.done` of `integration` with commits leaves `RoundSteps["integration"].Step == nil`, updates `LastDone` with `integration`, `wf-implementer` and those commits, keeps round 1 and open finding `1.1` intact, keeps `test` held by `wf-tester`, and keeps `len(Items) == 0`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R5_AC13_DoneIntegration$", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R5_AC13_DoneIntegration"
      covers: ["R5.AC13"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R5_AC14_ReviewAfterIntegrationDone$", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R5_AC14_ReviewAfterIntegrationDone"
      covers: ["R5.AC14"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R5_AC15_IntegrationRound0Refused$", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R5_AC15_IntegrationRound0Refused"
      covers: ["R5.AC15"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R7_AC11_IntegrationStepDone$", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R7_AC11_IntegrationStepDone"
      covers: ["R7.AC11"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R5_AC13_ReviewStepClosesWithItsRound$", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R5_AC13_ReviewStepClosesWithItsRound"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R5_AC14_RoundNeedsAnOpenReviewStep$", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R5_AC14_RoundNeedsAnOpenReviewStep"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R5_AC15_Round0ExactlyForStepRound0$", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R5_AC15_Round0ExactlyForStepRound0"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R7_AC11_RoundSteps$", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R7_AC11_RoundSteps"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_NFR1_BoardImports$", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_NFR1_BoardImports"
    - command: ["sh", "-c", "out=$(gofmt -l internal/board) && [ -z \"$out\" ] && go vet ./internal/board && echo 'internal/board: gofmt and go vet clean' || { printf '%s\\n' \"$out\"; exit 1; }"]
      expect_output: "internal/board: gofmt and go vet clean"
- [x] 11. Replace removed `tests/init.test.sh` `C1` proofs with `factory-setup` Go tests (revision `setup-out`)
  - Requirements: `C1`
  - Design: Architecture (the package `skill`), Requirement Coverage ("Shared files")
  - Notes: Complete after `otel-docs-and-integration-tests` task 15 removes `scripts/factory-init.sh` and `tests/init.test.sh`. Tasks 6 and 8 replace their `tests/init.test.sh` steps with `factory-setup` Go proofs (`TestSetup_R2_AC5_BinCopySkipsNonRegularAndFactoryDash` and `TestSetup_R8_AC2_InstallNoticesDirtySkillGo` in `./internal/setup`), while `tests/install.test.sh` stays and continues proving `install.sh` builds `./cmd/factory` with root `skill.go`.
  - Verification:
    - command: ["sh", "-c", "if [ -e tests/init.test.sh ] || [ -e scripts/factory-init.sh ]; then echo 'init script or test still present'; exit 1; fi; echo 'init.test.sh and factory-init.sh removed'"]
      expect_output: "init.test.sh and factory-init.sh removed"
      covers: ["C1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R2_AC5_BinCopySkipsNonRegularAndFactoryDash$", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R2_AC5_BinCopySkipsNonRegularAndFactoryDash"
      covers: ["C1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R8_AC2_InstallNoticesDirtySkillGo$", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R8_AC2_InstallNoticesDirtySkillGo"
      covers: ["C1"]
    - command: ["bash", "tests/install.test.sh"]
      expect_output: "ok    install.sh builds the command of this tree"
      covers: ["C1"]
      timeout: 15m
- [x] 12. Add the round step `verify` alongside `integration` and `test` (revision `final-verify-step`)
  - Requirements: `R4.AC10`, `R5.AC13`, `R5.AC14`, `R7.AC11`, `NFR1`, `C4`, `C6`
  - Design: Architecture ("The table of types", "The state", revision `final-verify-step`), Verification Plan, Testability Matrix (`R4.AC10`, `R5.AC13`, `R5.AC14`, `R7.AC11`), Shared files
  - Notes: In `internal/board/types.go#steps`, append `{name: "verify", round: true}` after `{name: "test", round: true}` (with `review: false`, empty `phase`) and update the `itemRequiredOrRound` doc comment to name `integration`, `test` and `verify`. Update the `State.RoundSteps` doc comment in `internal/board/state.go` to name `integration`, `test` and `verify`. Leave `internal/board/check.go`, `internal/board/apply.go`, format 1 (`C6`), event types (`R4`), and item phases (`R8`) unchanged, and add no imports to `internal/board` (`NFR1`). Add four exact-anchored tests with hand-written expected literals and no whole-second waits: (1) `TestEventLog_R4_AC10_VerifyRoundStep` in `internal/board/types_test.go` asserting `RoundStep("verify") == true`, `ReviewStep("verify") == false`, `RoundStepNames()` equals `[]string{"integration", "test", "verify"}`, `item.assigned`/`step.done`/`step.blocked`/`step.paused` with item `A` and step `verify` refused on `item`, and with no item and step `verify` accepted; (2) `TestEventLog_R5_AC13_DoneVerify` in `internal/board/check_test.go` asserting after `item.assigned` of `verify` with no item, `step.done` of `verify` is accepted and clears `RoundSteps["verify"].Step`, and a second `step.done` of `verify` is refused on `data.step`; (3) `TestEventLog_R5_AC14_ReviewRefusedOnVerify` in `internal/board/check_test.go` asserting `review.round` with no item is refused on `item` (`"has no open review step"`) while `verify` is open (and after `integration` is closed by `step.done` while `verify` stays open), while still accepted when `integration` is open; (4) `TestEventLog_R7_AC11_VerifyIndependentOfIntegration` in `internal/board/state_test.go` asserting concurrent `item.assigned` of `integration` to `wf-reviewer` and `verify` to `wf-implementer` followed by `step.done` of `verify` with commits `{"walden-factory": "8e20abf"}` clears `RoundSteps["verify"].Step`, records `verify`, `wf-implementer`, those commits, `seq` and `at` in `RoundSteps["verify"].LastDone`, leaves `RoundSteps["integration"].Step` open and held by `wf-reviewer`, and keeps `len(Items) == 0`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R4_AC10_VerifyRoundStep$", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R4_AC10_VerifyRoundStep"
      covers: ["R4.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R5_AC13_DoneVerify$", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R5_AC13_DoneVerify"
      covers: ["R5.AC13"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R5_AC14_ReviewRefusedOnVerify$", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R5_AC14_ReviewRefusedOnVerify"
      covers: ["R5.AC14"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestEventLog_R7_AC11_VerifyIndependentOfIntegration$", "./internal/board"]
      expect_output: "--- PASS: TestEventLog_R7_AC11_VerifyIndependentOfIntegration"
      covers: ["R7.AC11"]
    - command: ["sh", "-c", "grep -Fq '{name: \"verify\", round: true}' internal/board/types.go || { echo 'verify missing from internal/board/types.go'; exit 1; }; go test -count=1 -v -run '^TestEventLog_NFR1_BoardImports$' ./internal/board && out=$(gofmt -l internal/board) && [ -z \"$out\" ] && go vet ./internal/board && echo 'event-log verify: imports, gofmt and go vet clean'"]
      expect_output: "event-log verify: imports, gofmt and go vet clean"
      covers: ["NFR1", "C4", "C6"]
