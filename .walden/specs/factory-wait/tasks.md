---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-19T18:04:13Z
last_modified: 2026-12-19T18:04:13Z
approved_fingerprint: sha256:257827e3e68a93acaa90a02b96a125050b31d6f75b7a7010e4afcb61f13dcf42
source_design_approved_at: 2026-12-12T12:29:41Z
source_design_fingerprint: sha256:d3877f9af98cb3769a48da3ed487c83960fa733d5edabe94e1da4553bde8feb3
---

# Implementation Plan

## Core regression checks

For Core rounds, the [migration requirements](../factory-herdr-core/requirements.md) and [implementation plan](../factory-herdr-core/tasks.md) replace the original TUI instructions for the transferred behavior. The original implementation notes below describe the earlier delivery. Keep the other regression checks.

Task 4 checks subscription, cancellation, and the wire instead of repeated agent waits. Tasks 6 and 7 exercise the foreign caller refusal and a single subscription per watching command. Task 10 still checks actual child processes. Task 11 checks the current boundary files. Task 12 keeps all four cold-process runs of 100 each. Provoke block, loss, and free-spell transitions before and after the timer is armed. Test cancellation on log error, while printing, and while receiving. No private wait-and-ack channel is required.

The transferred statements are `C3`, `R4.AC8`. The new selectors check their successors. They do not claim proof of superseded behavior in this file. Check coverage with `walden trace factory-wait`. The Core selectors require their corresponding migration tasks before re-verification.

## Original plan and current verification steps

Conventions of every task below:

- **Where the work starts.** Tasks 1 to 3 need only the implementation of `event-log`, which is merged into this worktree: `go.mod`, `internal/board`, `internal/eventlog`, `internal/cli` with `Main`, `Env` and the table of commands, and `cmd/factory`. Task 4 needs the implementation of `factory-commands` through its task 8: `internal/herdr` with `herdrtest`, the actor of a call, `Env.Herdr` and `Env.After`, `harness_test.go`, `prompt.go`, and the commands `assign`, `answer`, `ask` and `approve`. Its branch is merged into this worktree with `git merge --no-ff` before task 4 starts, and not earlier. Task 11 needs the implementation of `board-views` (`view.MachineZone`, `view.ClosingLine`) and the task 9 of `factory-commands`, which prints the closing line of a round through `board-views`; both are merged the same way before task 11 starts (design, Shared files).
- **Until task 11.** `internal/cli` gives a nil `Env.Zone` the zone `time.UTC`, and passes `wait.Lines` a closing function that returns the empty text. Task 11 replaces the first with `view.MachineZone()` and the second with `view.ClosingLine`, as the design says. Every test before task 11 that prints a time sets `Env.Zone`, so no expected value depends on that interim zone.
- **Files.** New: `internal/clocktest`, `internal/cursors`, `internal/wait`, with their `_test.go` files; in `internal/cli`, `wait.go`, `inbox.go`, and the test files of this feature: `inbox_test.go` (task 5), `deliver_test.go` (task 9) and `wait_test.go` (tasks 6 to 8, 10 and 11); the tests of task 4 in `internal/herdr/agent_test.go` and `internal/herdr/herdrtest/agent_test.go`. Every test of this feature is in one of these files, and no test of `factory-commands` is. Changed: `internal/cli/cli.go` (`Env` gets `Signals`, `LockHooks`, `Zone`; `Main` builds the `cursors.Store` and sets `herdr.CLI.Path`), `internal/cli/commands.go` (the rows `wait` and `inbox`), `internal/cli/prompt.go` and its callers in `items.go`, `questions.go` and `approve.go` (`deliver(to, seqs, text)`), `internal/herdr` and `herdrtest` (task 4), and `internal/cli/harness_test.go` (the fields of the fixture, below). No script of `scripts/`, no template, no `CHANGELOG.md`: the changelog line goes in the board. `scripts/wait.py`, `state/wait-state.json`, `state/panes.tsv` and `team.tsv` are not changed (`C4`).
- **The test of a criterion.** Each test is named `TestWait_R<n>_AC<m>_<Words>`, and each step names one test whole: it runs `go test -count=1 -v -run '^<name>$' ./<package>` and matches `--- PASS: <name>`. The prefix keeps the tests apart from those of `event-log` (`TestEventLog_…`) and of `factory-commands` (`TestCommands_…`) in `internal/cli`, and the anchored name keeps two tests of one criterion apart, in two packages or two tasks (`TestWait_R4_AC5_Watch` in `internal/wait`, `TestWait_R4_AC5_Wait` in `internal/cli`). With no such test, `go test` prints `testing: warning: no tests to run` and no `--- PASS:` line, so a missing or renamed test cannot pass; a failing one exits 1. `-count=1` keeps Go from reusing a cached result. A test may hold subtests, one per case of the acceptance check or of the matrix row.
- **Expected values.** Literals written in the test by hand: event lines, report lines, cursor bytes, exit codes, the calls that the fake Herdr records, the `seq` values of the table of R2, the hours of a fixed zone (`20:41` for 19:41Z at UTC+01:00, and for 14:56Z at UTC+05:45), as the requirements' checks and the design's matrix state them. No test computes an expected value with `internal/wait` or `internal/cursors`. Two values come from code outside this feature: the hour of an event in the zone of the machine comes from `view.MachineZone()` of `board-views` (task 11, after its positive control), and the closing line of a round from the output of `factory review submit` in the same test (task 11).
- **The fixture.** `harness_test.go` of `factory-commands` makes the factory folder; each call of `f.run(pane, args...)` builds `Env`. The design's `runWith(t, opts, pane, args...)` with `runOpts` becomes, in that form, fields of the fixture that `run` reads (the design follows the names of `factory-commands`; review finding 0.51): `clock` (a `*clocktest.Clock`: `Now` and `After` of every call when set), `zone` (`Env.Zone`), `lockHooks` (`Env.LockHooks`), `signals` (`Env.Signals`), `herdrPath` (when set, `Env.Herdr` is `herdr.CLI{Path: herdrPath}` and not the fake), and `herdrNil` (when true, `Env.Herdr` is left nil, so `Main` resolves `herdr` with `exec.LookPath` under the `PATH` of `run`, a folder that holds only `git`; review finding 0.61). With none set, `run` builds the `Env` it builds today, so the tests of `factory-commands` do not change. `run` sets `HERDR_PANE_ID` and `PATH` with `t.Setenv` at each call, so a test that runs a wait in a goroutine starts its next call only once the wait has resolved its actor: after `Clock.BlockUntil(n)` or `Fake.Waiting(name)`.
- **The seams.** `clocktest.Clock`, `herdrtest.Fake`, `Env.Signals`, `Env.LockHooks` (the hooks `BeforeLock` and `AfterLock` of `cursors.Store`), `Env.Zone`, and `herdr.CLI.Path`. A limit that the code asks the clock for, such as the 10 seconds of a prompt, is asserted as the duration that `After` was asked for, and the test fires it by advancing the clock.
- **The `herdr` script** of tasks 4, 10 and 11 is written by the test into a folder of the test. Every program it runs is named by an absolute path that the test resolved with `exec.LookPath` before any `run` changed `PATH`: `sh` (on the `#!` line), `sleep`, `cat` (review finding 0.43). Per call: `agent get <name>` prints at once the JSON recorded from Herdr 0.9.3 for that agent; `agent wait …` appends its process id to a file of the test, then `exec`s `sleep 600`; `agent prompt …` appends its arguments to a file of the test and prints the recorded success; `agent list` prints the recorded list (review finding 0.35). Every test that runs it kills the recorded process ids at its cleanup.
- **Positive controls.** A check whose oracle could hold for a process that never ran, or for a zone that happens to be the machine's, first shows that it can fail:
  - `R6.AC1` (task 10): the test waits, bounded at 5 seconds and checking again until it holds, until one process id is recorded for each watched agent and `ps -o comm= -p <pid>` (`ps` by an absolute path) prints a name whose last element is `sleep`. Only then does it end the wait and expect `ESRCH` from `kill(pid, 0)` for every recorded id (review findings 0.43, 0.45).
  - `R7.AC2` (task 10): before `SIGKILL`, the recorded ids run `sleep` and a wait of the same actor in process is refused.
  - `R7.AC7`: in `internal/cursors` (task 1), every method of a `Locked` after `Unlock` returns `ErrUnlocked` and leaves `<a>.wait` free (review finding 0.50). In process (task 9), the test holds `<a>.lock`, starts a wait, waits, bounded at 5 seconds, for `BeforeLock` with the actor, and only then expects `<a>.wait` free to its own non-blocking `flock` (review finding 0.48).
  - `R4.AC3` (tasks 3 and 7): the zone of the report is a fixed UTC+05:45, the assignment at 14:56Z, the report `since 20:41`, after a check that the offset of `time.Local` at that instant is not +05:45. So a report formatted in `time.Local` fails on every machine, CI or not (review finding 0.56).
  - `R9.AC1` with the default zone (task 11): see "Notes on some tests".
- **Two statements of the design that the tasks fix.** The report of a stall: `Watch.Due` returns a `Report` that holds the time of the assignment as a `time.Time`, and `wait.ReportLine(r, loc)` gives its text; `Watch` formats nothing (review finding 0.57). The end of a wait: a refusal at step 4 or at step 5 (the second read of the log under the lock, after `Unlock`) ends through step 6, with the cancel and reap of the Herdr children (review finding 0.52).
- **Timing.** No test sleeps. A duration written in a test, given to the test's clock or asked of it (`clock.Advance(20 * time.Minute)`), or a deadline only a failing run reaches, carries the comment `// clock-bound` (revision `one-marker`: one repository-wide marker in place of `NFR4 bound` and `NFR5 bound`), and a time for the clock is best written with `time.Date`. The guard of task 11 checks that rule on the test files of this feature named in its step; a file of that list that does not exist fails the step, so the guard cannot pass over a test file that was named otherwise. The bounded waits that a passing run can reach are the 200 milliseconds of `R1.AC8` (the call has not passed `AfterLock` while the test holds the lock), the bounded loops of at most 5 seconds of tasks 9 and 10, which a passing run leaves at once, and the `go build` of tasks 10 and 11, a few seconds with a warm build cache.
- **Read-only.** Every test works in `t.TempDir()`, builds the binary into `t.TempDir()` with `go build -o`, and writes nothing in the repository, so `walden verify` can run every proof again.
- **No whole suite.** No step runs `tests/run.sh` or `go test ./...`. Each step runs one test, task 9 also the tests of the prompts of `factory-commands` that its change touches, and task 11 `go list`, `gofmt -l` and `go vet ./...`, which compiles and does not run the tests. The whole suite runs at integration, on the merged tree.
- **Test-first.** The implementer writes the test of a step, sees it fail on the code as it is, then writes the code.
- **The order of the tasks.** Each task needs only the code of the tasks before it, so every test fails first on the code as it is:
  - the clock and the cursor files (task 1), then the pure rules of `internal/wait`: the events of an actor and their lines (task 2), and the watch state with the report lines (task 3);
  - after the merge of `factory-commands`: the Herdr calls and the fake (task 4), `factory inbox` (task 5), the loop of `factory wait` without the watch of the agents (task 6), the watch of the orchestrator (task 7), the watch of the assistant (task 8), the prompts (task 9), and what only a process shows, with the end-to-end test (task 10);
  - after the merge of `board-views`: the zone of the machine and the closing line (task 11).
  `R3.AC1` is in task 6, because it reads the agents once with `AgentGet` and waits on none. `R10.AC1`, `R10.AC2`, `R10.AC3` and `R10.AC5` are in task 6, because each test runs both commands.
- **Task 9 and the prompts of `factory-commands`.** `deliver(to, seqs, text)` replaces `Context.prompt`, and its callers pass the events of the call that are for `to`: one for `assign` and `answer`, and for `approve` the `approval` and its `question.answered` (design, "The prompts of `factory-commands`"). The last step of task 9 runs the tests `TestCommands_R10_…` and `TestCommands_R1_AC7_HerdrDoesNotAnswer` of `factory-commands`: it proves that the prompts of `factory-commands` still pass with `deliver` in place, and nothing more. It cannot see one more call of `Env.After`, since those tests read only the first limit asked and both limits are 10 seconds (review finding 0.59). The rule that a free lock asks the clock nothing (design, "The files of `state/cursors/`", review finding 0.36) is proven by `TestWait_R7_AC9_FreeLockAsksNoClock` of task 1: an uncontended `Lock(a, 10 s, after)` with an `after` that fails the test when it is called. The last step of task 9 is a guard, and passes once `factory-commands` is merged; task 9 fails first through its other steps.
- **Notes on some tests.**
  - `TestWait_R9_AC1_Lines` (task 2) gives `Lines` an event of every type of the table of R9, with the zone a fixed UTC+01:00 and a closing function that returns a literal of the test for a `review.round`; a `step.done` at 19:41:05Z prints `20:41`. `TestWait_R9_AC1_Inbox` (task 5) prints the same `step.done` through `factory inbox` with `Env.Zone` UTC+01:00.
  - `TestWait_NFR4_Reader` (task 6) runs an inbox and a wait that ends for an event, and compares the bytes of `board/events.jsonl` and of every other file of `board/` and `state/` before and after: only files of `state/cursors/` change.
  - `TestWait_R4_AC13_GoneOncePerPlace` (task 7) also counts the calls that the fake records about a not-found agent: at most one `AgentGet` and one `AgentWait` in each wait, also when `NotFound` is set while an `AgentWait` waits (design, step 3).
  - `TestWait_R10_AC4_HerdrFails` (task 7) runs three cases. Herdr not on `PATH`: the fixture's `herdrNil`, so `Main` finds no `herdr` with `exec.LookPath`, sets `herdr.CLI{Path: ""}`, and every call fails with an error for which `errors.Is(err, exec.ErrNotFound)` holds. A `Path` naming a file that does not exist: the fixture's `herdrPath`, an error for which `errors.Is(err, fs.ErrNotExist)` holds. A failing call: the fake's `Fail`. In the first two cases the wait prints one warning that names Herdr, starts no `herdr` process for any agent after that, and still returns for an event; in the third, the warning names Herdr and the agent, and the other agents are still reported (review finding 0.61).
  - Task 4 extends the `herdr.Agent` of `factory-commands` (`Name`, `PaneID`, with their JSON tags) with `Status` and `Change`, read from `agent_status` and `state_change_seq`, and keeps `PaneID`, which `actor.go` reads: the design's `Pane` is that `PaneID`. `Fake.Sent()` of `factory-commands` leaves out the calls `agent get` and `agent wait`, as it leaves out `agent list`, so a test of a prompt does not count the reads of a wait as sent prompts (review finding 0.62).
  - `TestWait_R6_AC4_Binary` (task 10) starts the built binary's wait, and before it sends `SIGTERM` or `SIGINT` it waits, bounded at 5 seconds, until the `herdr` script has recorded one process id for each watched agent: the wait is then past its step 2 and past `signal.Notify`, so the signal is the wait's to handle and not the default action (review finding 0.60).
  - `TestWait_R7_AC5_Delivered` (task 9) holds the case of `approve` (review finding 0.34): `ask --approval` and `approve` with no wait of the orchestrator running, then a wait of the orchestrator returns for neither the `approval` nor its `question.answered`.
  - `TestWait_R6_AC1_HerdrChildren` (task 10) runs, in process with the fixture's `herdrPath` set to the script, three waits of the orchestrator: one that ends for an event, one at its limit, and one refused at step 4 for an invalid line written to the log, each after the positive control of `R6.AC1`.
  - `TestWait_R9_AC1_MachineZone` (task 11) runs the built binary's `factory inbox` in a child whose `TZ` is the first of `Asia/Tokyo` and `America/New_York` whose offset at the event's `at` differs from that of `view.MachineZone()` in the test, and expects the `HH:MM` of `at` in `view.MachineZone()`. Its positive control runs the test binary itself as a child with the same `TZ` and an environment variable that makes the test print the offset of `time.Local` at `at` and return: that offset must differ from `MachineZone()`'s, so an implementation on `time.Local`, or on the location of `time.Now()`, would print another hour (review finding 0.53).
  - `TestWait_R9_AC1_ReviewRound` (task 11) submits a round with `factory review submit`, keeps the closing line that it printed, and expects that text after the scope in the line that `factory inbox` of the orchestrator prints for the `review.round`.
  - The fourth step of task 11 checks the Go files of the binary, and leaves out every `_test.go`: `C4` is about what `factory wait` reads and writes, and `board-views` runs `scripts/wait.py` from `internal/view/scripts_test.go` by its approved design (its `R10.AC3` and `R11.AC5`), so that test must name it. The step first checks that `internal/cli/wait.go` and `internal/cli/inbox.go` exist, so it cannot pass on a tree without the code it reads. It filters the names that grep prints with `grep -v '_test\.go$'` and not with `--exclude`, since GNU and BSD grep differ on a file that both `--include` and `--exclude` match (revision of 2026-12-08, after the merge of `board-views`).
- **The end-to-end test,** `TestWait_EndToEnd_Orchestrator` in `internal/cli` (task 10). It builds `./cmd/factory` into `<tmp>/bin/factory` and writes the `herdr` script into `<tmp>/bin/`. Each child gets an environment built whole: `PATH` the test's `bin/` and the folders of `git` and `sh`, `HERDR_PANE_ID` the pane of the orchestrator or the empty string, `HOME` a folder of the test. The orchestrator's `factory wait` runs in the background with standard input closed and standard output to a file. Before `factory answer` runs, the test waits, bounded at 5 seconds, until the `herdr` script has recorded one process id for each watched agent: the wait has then marked itself running (step 2), so `answer` finds it running and sends no prompt (review finding 0.60). `factory answer` of a question that the orchestrator asked runs from no pane, and the script records no prompt. The wait ends with exit 0 within a bounded loop of 5 seconds, and its file holds the answer's line, matched without its `HH:MM`. Then `factory inbox` of the orchestrator prints `nothing new`. It covers no criterion of its own.
- **Shared files.** `internal/cli/commands.go` and `Env` with `event-log` and `factory-commands` (merged first); `internal/cli/prompt.go`, `internal/herdr`, `herdrtest`, `harness_test.go` and `herdr.CLI` with `factory-commands` (merged first; its tests unchanged); the package of `board-views`, called and never changed (merged before task 11).
- **Proofs run when this plan was written.** Every proof was run once on this worktree at `258b3e0` (approved design; the implementation of `event-log` merged, no code of `factory-commands`, of `board-views` or of this feature). The 17 steps whose package does not exist yet (`internal/clocktest`, `internal/cursors`, `internal/wait`, `internal/herdr`, `internal/herdr/herdrtest`) printed `stat …: directory not found` and `FAIL\t./internal/<package> [setup failed]`, and exited 1. The 73 steps of `internal/cli`, the guard of task 9 included, printed `testing: warning: no tests to run` and no `--- PASS:` line, and exited 0, so their `expect_output` is not met. The step of the fallback printed `no wait_test.go` and exited 1; the step of the standard library printed `factory does not build internal/wait` and exited 1. The step of `gofmt` and `go vet` printed `gofmt and go vet: clean`: it holds today, as a guard must, and task 11 fails through its other steps. After round 0 of these tasks (review findings 0.58 to 0.62) every step was run again at `fa5e287` with the revised text: the same results, with the new step `TestWait_R7_AC9_FreeLockAsksNoClock` failing as `[setup failed]`, and the step of the whole seconds, which now names the test files of this feature, printing `missing internal/clocktest` and exiting 1. Once `factory-commands` is merged, the steps of `internal/herdr` fail with `no tests to run` until their test exists, and the guard of task 9 passes. The form of a step was checked in a scratch module outside the repository: with `TestWait_R4_AC1_Blocked` and `TestWait_R4_AC10_TwoSteps`, the step of `^TestWait_R4_AC1_Blocked$` printed only `--- PASS: TestWait_R4_AC1_Blocked`, and the step of `^TestWait_R4_AC1_Other$` printed `testing: warning: no tests to run`. In a scratch folder holding the eight test paths of the guard, each with a line marked `NFR4 bound`, and a file of `internal/view` with a line marked `NFR5 bound`, the guard printed `no test waits whole seconds`; with `x := 3 * time.Second` added to `internal/cli/wait_test.go` it printed that line and exited 1; with `internal/cli/deliver_test.go` removed it printed `missing internal/cli/deliver_test.go` and exited 1. In the scratch module, the step of the fallback printed the name of a Go file holding `state/wait-state.json` and exited 1, and passed once that file was removed.

- [x] 1. Add the clock of the tests and the cursor files of an actor
  - Requirements: `R1.AC7`, `R1.AC8`, `R7.AC7`, `R7.AC9`, `NFR3`, `NFR5`
  - Design: Architecture (the table of packages, "The files of `state/cursors/`"), Verification Plan
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_NFR5_Clock$", "./internal/clocktest"]
      expect_output: "--- PASS: TestWait_NFR5_Clock"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R1_AC7_NeverLower$", "./internal/cursors"]
      expect_output: "--- PASS: TestWait_R1_AC7_NeverLower"
      covers: ["R1.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R1_AC8_LockHooks$", "./internal/cursors"]
      expect_output: "--- PASS: TestWait_R1_AC8_LockHooks"
      covers: ["R1.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R7_AC7_LockedAfterUnlock$", "./internal/cursors"]
      expect_output: "--- PASS: TestWait_R7_AC7_LockedAfterUnlock"
      covers: ["R7.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R7_AC9_LockLimit$", "./internal/cursors"]
      expect_output: "--- PASS: TestWait_R7_AC9_LockLimit"
      covers: ["R7.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R7_AC9_FreeLockAsksNoClock$", "./internal/cursors"]
      expect_output: "--- PASS: TestWait_R7_AC9_FreeLockAsksNoClock"
      covers: ["R7.AC9"]
- [x] 2. Choose the events for an actor and write the line of each
  - Requirements: `R2.AC1`, `R2.AC2`, `R9.AC1`, `R9.AC2`
  - Design: Architecture ("What a wait and an inbox print"), Verification Plan
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R2_AC1_Table$", "./internal/wait"]
      expect_output: "--- PASS: TestWait_R2_AC1_Table"
      covers: ["R2.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R2_AC2_OwnEvents$", "./internal/wait"]
      expect_output: "--- PASS: TestWait_R2_AC2_OwnEvents"
      covers: ["R2.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R9_AC1_Lines$", "./internal/wait"]
      expect_output: "--- PASS: TestWait_R9_AC1_Lines"
      covers: ["R9.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R9_AC2_LineUnder$", "./internal/wait"]
      expect_output: "--- PASS: TestWait_R9_AC2_LineUnder"
      covers: ["R9.AC2"]
- [x] 3. Keep the watch state of the agents and the questions, and write the report lines
  - Requirements: `R4.AC3`, `R4.AC5`, `R5.AC8`
  - Design: Architecture ("The watch of the agents and the questions", "What a wait and an inbox print"), Verification Plan
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R4_AC5_Watch$", "./internal/wait"]
      expect_output: "--- PASS: TestWait_R4_AC5_Watch"
      covers: ["R4.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R4_AC3_ReportLine$", "./internal/wait"]
      expect_output: "--- PASS: TestWait_R4_AC3_ReportLine"
      covers: ["R4.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R5_AC8_Watch$", "./internal/wait"]
      expect_output: "--- PASS: TestWait_R5_AC8_Watch"
      covers: ["R5.AC8"]
- [x] 4. Read an agent and wait on its status through Herdr, with the fake that the tests drive
  - Requirements: `NFR2`, `NFR5`, `C3`
  - Design: Architecture ("Herdr"), Verification Plan (`internal/herdr`)
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCoreWireGenerationOne$", "./internal/herdr"]
      expect_output: "--- PASS: TestCoreWireGenerationOne ("
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreSubscriptionTranscript$", "./internal/herdr"]
      expect_output: "--- PASS: TestCoreSubscriptionTranscript ("
      covers: ["NFR2"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreConnectorCancellation$", "./internal/herdr"]
      expect_output: "--- PASS: TestCoreConnectorCancellation ("
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreFakeIndependentSessions$", "./internal/herdr/herdrtest"]
      expect_output: "--- PASS: TestCoreFakeIndependentSessions ("
      covers: ["NFR5"]
- [x] 5. Add `factory inbox` with the cursor of the actor, and the fields of `Env` and of the fixture
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R1.AC6`, `R1.AC9`, `R2.AC1`, `R8.AC1`, `R8.AC2`, `R8.AC3`, `R8.AC4`, `R9.AC1`, `R9.AC3`, `NFR3`
  - Design: Architecture ("`factory inbox [--since <seq>]`", "What a wait and an inbox print"), Verification Plan
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R1_AC1_Inbox$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R1_AC1_Inbox"
      covers: ["R1.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R1_AC2_CursorsFolder$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R1_AC2_CursorsFolder"
      covers: ["R1.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R1_AC3_ThreeInboxes$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R1_AC3_ThreeInboxes"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R1_AC6_BadCursor$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R1_AC6_BadCursor"
      covers: ["R1.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R1_AC9_RangeLine$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R1_AC9_RangeLine"
      covers: ["R1.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R2_AC1_Inbox$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R2_AC1_Inbox"
      covers: ["R2.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R8_AC1_Inbox$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R8_AC1_Inbox"
      covers: ["R8.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R8_AC2_NothingNew$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R8_AC2_NothingNew"
      covers: ["R8.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R8_AC3_NoHerdr$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R8_AC3_NoHerdr"
      covers: ["R8.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R8_AC4_Since$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R8_AC4_Since"
      covers: ["R8.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R9_AC1_Inbox$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R9_AC1_Inbox"
      covers: ["R9.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R9_AC3_ShowLine$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R9_AC3_ShowLine"
      covers: ["R9.AC3"]
- [x] 6. Add `factory wait`: the start, the check of the log, the limit, the print and the end, without the watch of the agents
  - Requirements: `R1.AC4`, `R1.AC5`, `R1.AC8`, `R3.AC1`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R3.AC6`, `R6.AC4`, `R7.AC1`, `R10.AC1`, `R10.AC2`, `R10.AC3`, `R10.AC5`, `NFR1`, `NFR4`
  - Design: Architecture ("`factory wait [--limit <s>] [--stall <min>] [--question-age <min>]`", steps 1 to 6), Verification Plan
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R1_AC4_Unchanged$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R1_AC4_Unchanged"
      covers: ["R1.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R1_AC5_InboxDuringWait$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R1_AC5_InboxDuringWait"
      covers: ["R1.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R1_AC8_Wait$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R1_AC8_Wait"
      covers: ["R1.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R3_AC1_StartWithEvents$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R3_AC1_StartWithEvents"
      covers: ["R3.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R3_AC2_Within200ms$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R3_AC2_Within200ms"
      covers: ["R3.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R3_AC3_NotForActor$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R3_AC3_NotForActor"
      covers: ["R3.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R3_AC4_Limit$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R3_AC4_Limit"
      covers: ["R3.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R3_AC5_LimitOption$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R3_AC5_LimitOption"
      covers: ["R3.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R3_AC6_CutLine$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R3_AC6_CutLine"
      covers: ["R3.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R6_AC4_Signals$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R6_AC4_Signals"
      covers: ["R6.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R7_AC1_SecondWait$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R7_AC1_SecondWait"
      covers: ["R7.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R10_AC1_BadLine$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R10_AC1_BadLine"
      covers: ["R10.AC1"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreRefuseUncertainActor$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreRefuseUncertainActor ("
      covers: ["R10.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R10_AC3_NoState$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R10_AC3_NoState"
      covers: ["R10.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R10_AC5_Help$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R10_AC5_Help"
      covers: ["R10.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_NFR4_Reader$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_NFR4_Reader"
- [x] 7. Watch the agents for the orchestrator: blocked, gone and stalled holders, the status line and a failing Herdr
  - Requirements: `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC4`, `R4.AC5`, `R4.AC6`, `R4.AC7`, `R4.AC8`, `R4.AC9`, `R4.AC10`, `R4.AC11`, `R4.AC12`, `R4.AC13`, `R4.AC14`, `R4.AC15`, `R6.AC2`, `R6.AC3`, `R9.AC4`, `R10.AC4`, `NFR1`, `NFR2`
  - Design: Architecture (step 3 "Watch", step 4 "Loop", "The watch of the agents and the questions", "Herdr"), Failure Modes And Tradeoffs, Verification Plan
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R4_AC1_Blocked$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R4_AC1_Blocked"
      covers: ["R4.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R4_AC2_Gone$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R4_AC2_Gone"
      covers: ["R4.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R4_AC3_Stall$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R4_AC3_Stall"
      covers: ["R4.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R4_AC4_NoOpenStep$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R4_AC4_NoOpenStep"
      covers: ["R4.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R4_AC5_Wait$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R4_AC5_Wait"
      covers: ["R4.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R4_AC6_OncePerChange$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R4_AC6_OncePerChange"
      covers: ["R4.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R4_AC7_StallOption$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R4_AC7_StallOption"
      covers: ["R4.AC7"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreWaitAndInboxSubscriptions$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreWaitAndInboxSubscriptions ("
      covers: ["NFR2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R4_AC9_SpellAcrossWaits$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R4_AC9_SpellAcrossWaits"
      covers: ["R4.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R4_AC10_TwoSteps$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R4_AC10_TwoSteps"
      covers: ["R4.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R4_AC11_Unknown$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R4_AC11_Unknown"
      covers: ["R4.AC11"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R4_AC12_BadWatchState$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R4_AC12_BadWatchState"
      covers: ["R4.AC12"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R4_AC13_GoneOncePerPlace$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R4_AC13_GoneOncePerPlace"
      covers: ["R4.AC13"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R4_AC14_DoneToIdle$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R4_AC14_DoneToIdle"
      covers: ["R4.AC14"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R4_AC15_IdleToDone$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R4_AC15_IdleToDone"
      covers: ["R4.AC15"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R6_AC2_DueReports$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R6_AC2_DueReports"
      covers: ["R6.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R6_AC3_StatusLine$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R6_AC3_StatusLine"
      covers: ["R6.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R9_AC4_Order$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R9_AC4_Order"
      covers: ["R9.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R10_AC4_HerdrFails$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R10_AC4_HerdrFails"
      covers: ["R10.AC4"]
- [x] 8. Watch for the assistant: its stall limit, the orchestrator with no wait, the questions and the held round
  - Requirements: `R5.AC1`, `R5.AC2`, `R5.AC3`, `R5.AC4`, `R5.AC5`, `R5.AC6`, `R5.AC7`, `R5.AC8`
  - Design: Architecture ("The watch of the agents and the questions", step 4 "Loop"), Verification Plan
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R5_AC1_Stall45$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R5_AC1_Stall45"
      covers: ["R5.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R5_AC2_OrchestratorNoWait$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R5_AC2_OrchestratorNoWait"
      covers: ["R5.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R5_AC3_Question$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R5_AC3_Question"
      covers: ["R5.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R5_AC4_Once$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R5_AC4_Once"
      covers: ["R5.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R5_AC5_Options$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R5_AC5_Options"
      covers: ["R5.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R5_AC6_NoBlockedNoGone$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R5_AC6_NoBlockedNoGone"
      covers: ["R5.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R5_AC7_Held$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R5_AC7_Held"
      covers: ["R5.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R5_AC8_Resume$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R5_AC8_Resume"
      covers: ["R5.AC8"]
- [x] 9. Send the prompts of `factory-commands` under the cursor lock of the addressee, with the record and the fallback
  - Requirements: `R7.AC3`, `R7.AC4`, `R7.AC5`, `R7.AC6`, `R7.AC7`, `R7.AC8`, `R7.AC9`, `NFR3`, `C2`
  - Design: Architecture ("The prompts of `factory-commands`", step 2 "Start"), Verification Plan ("A positive control before every oracle of a process's end")
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R7_AC3_NoPromptWhileWaiting$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R7_AC3_NoPromptWhileWaiting"
      covers: ["R7.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R7_AC4_PromptWithoutWait$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R7_AC4_PromptWithoutWait"
      covers: ["R7.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R7_AC5_Delivered$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R7_AC5_Delivered"
      covers: ["R7.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R7_AC6_UnderLock$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R7_AC6_UnderLock"
      covers: ["R7.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R7_AC7_MarkAfterLock$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R7_AC7_MarkAfterLock"
      covers: ["R7.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R7_AC8_CursorsFolder$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R7_AC8_CursorsFolder"
      covers: ["R7.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R7_AC9_Fallback$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R7_AC9_Fallback"
      covers: ["R7.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^(TestCommands_R10_|TestCommands_R1_AC7_HerdrDoesNotAnswer$)", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R10_AC7_HerdrCannotSend"
- [x] 10. Prove with real processes the end of the Herdr children, the signals, a killed wait and the run in the background, and the whole flow end to end
  - Requirements: `R3.AC7`, `R6.AC1`, `R6.AC4`, `R7.AC2`, `R7.AC4`, `R7.AC7`, `NFR3`
  - Design: Verification Plan ("The built binary", "A positive control before every oracle of a process's end", "The end-to-end proof")
  - Verification:
    - command: ["go", "test", "-race", "-count=5", "-v", "-run", "^TestCoreProcessShutdownOrders$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreProcessShutdownOrders ("
      covers: ["R6.AC1"]
      timeout: 25m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R6_AC1_Sigterm$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R6_AC1_Sigterm"
      covers: ["R6.AC1"]
      timeout: 15m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R6_AC4_Binary$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R6_AC4_Binary"
      covers: ["R6.AC4"]
      timeout: 15m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R7_AC2_Sigkill$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R7_AC2_Sigkill"
      covers: ["R7.AC2"]
      timeout: 15m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R7_AC4_AfterKill$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R7_AC4_AfterKill"
      covers: ["R7.AC4"]
      timeout: 15m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R7_AC7_KilledBeforeRelease$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R7_AC7_KilledBeforeRelease"
      covers: ["R7.AC7"]
      timeout: 15m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R3_AC7_Background$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R3_AC7_Background"
      covers: ["R3.AC7"]
      timeout: 15m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_EndToEnd_Orchestrator$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_EndToEnd_Orchestrator"
      timeout: 15m
- [x] 11. Take the zone of the machine and the closing line of a round from `board-views`, and keep the Go tree clean
  - Requirements: `R9.AC1`, `NFR5`, `C1`, `C4`, `C5`
  - Design: Architecture ("What a wait and an inbox print"), Failure Modes And Tradeoffs ("The time of the line of an event"), Verification Plan ("The built binary")
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R9_AC1_MachineZone$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R9_AC1_MachineZone"
      covers: ["R9.AC1"]
      timeout: 15m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R9_AC1_ReviewRound$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R9_AC1_ReviewRound"
      covers: ["R9.AC1"]
    - command: ["sh", "-c", "files='internal/clocktest internal/cursors internal/wait internal/herdr internal/cli/inbox_test.go internal/cli/deliver_test.go internal/cli/wait_test.go'; for f in $files; do [ -e \"$f\" ] || { echo \"missing $f\"; exit 1; }; done; hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' $files); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"
    - command: ["sh", "-c", "for f in internal/cli/wait.go internal/cli/inbox.go; do [ -f \"$f\" ] || { echo \"missing $f\"; exit 1; }; done; hits=$(grep -rlE 'wait-state\\.json|wait\\.py' --include='*.go' internal cmd); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '_test\\.go$' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no Go file of the binary names the fallback of the wait'"]
      expect_output: "no Go file of the binary names the fallback of the wait"
    - command: ["sh", "-c", "out=$(go list -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' ./cmd/factory) || exit 1; bad=$(printf '%s\\n' \"$out\" | grep -v '^github.com/andrearaponi/walden-agentic-factory' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; printf '%s\\n' \"$out\" | grep -qx 'github.com/andrearaponi/walden-agentic-factory/internal/wait' || { echo 'factory does not build internal/wait'; exit 1; }; echo 'factory: standard library only'"]
      expect_output: "factory: standard library only"
    - command: ["sh", "-c", "out=$(gofmt -l .) && [ -z \"$out\" ] && go vet ./... && echo 'gofmt and go vet: clean' || { printf '%s\\n' \"$out\"; exit 1; }"]
      expect_output: "gofmt and go vet: clean"
- [x] 12. Add per-answer handshake and deadline-before-tick ordering in `internal/wait/run.go`, prove deterministically in `internal/wait/run_test.go`, and verify 100 cold-process runs each of the four vulnerable wait tests (revision `wait-handshake`)
  - Requirements: `R4.AC1`, `R4.AC2`, `R4.AC5`, `R4.AC11`, `R4.AC14`, `R4.AC15`, `R6.AC1`, `NFR2`, `NFR5`, `C5`
  - Design: Architecture ("`factory wait`" steps 3 and 4, revision `wait-handshake`), Options Considered, Verification Plan, Testability Matrix (`R4.AC1`, `R4.AC2`, `R4.AC5`, `R4.AC11`, `R4.AC14`, `R4.AC15`, `R6.AC1`), Shared files
  - Notes: Edit only `internal/wait/run.go` and create `internal/wait/run_test.go` (leaving `internal/wait/events.go` and `internal/cli/wait_test.go` untouched for clean merging with item F). In `internal/wait/run.go`: (1) add `done chan struct{}` to `answer`; (2) in `changes()`, when `err == nil`, allocate `done := make(chan struct{})`, send `answer{name, agent, err, w.d.Now(), done}` on `w.answers`, and wait on `select { case <-done: if ctx.Err() != nil { return }; case <-ctx.Done(): return }` before updating `last = agent.Status` and looping to the next `AgentWait` (when `err != nil`, send with `done == nil` and return at once); (3) in `Run()`, record `ack = a.done` on `case a := <-w.answers:`, arm `deadline = d.After(next.Sub(now))` before `tick = d.After(logEvery)`, and close `ack` (setting `ack = nil`) immediately before `select`. Create `internal/wait/run_test.go` (zero `time.Sleep`, marking every `time.(Second|Minute|Hour)` literal with `// clock-bound`) containing:
    - `TestWait_R4_AC1_NoSpuriousWaitAfterBlocked`: two subtests (`blocked` for `R4.AC1` and `moved_pane_gone` for `R4.AC2`) asserting `wait.Run` ends with the report and records exactly 1 `agent wait` call for `wf-spec` (zero spurious extra `AgentWait`).
    - `TestWait_R4_AC15_HandshakeBeforeNextAgentWait`: five subtests using wrapped `herdr.Client` and wrapped `Deps.After` / `clock.Asked()` proving (a) `deadline_before_tick_at_startup`: `Deps.After(20 * time.Minute)` is called strictly before `Deps.After(200 * time.Millisecond)` (`[1h0m0s 10s 20m0s 200ms]`); (b) `R4_AC15_idle_to_done` (starts `idle` at 20:50, advances 10 min to 21:00, then `idle -> done`, asserting second `Deps.After(20m)` already armed at entry to `AgentWait` #2 and report fires at 21:20); (c) `R4_AC5_working_to_idle` (starts `working`, transitions `working -> idle`, asserting `Deps.After(20m)` already armed at entry to `AgentWait` #2 and report fires at +20m); (d) `R4_AC11_unknown_to_idle` (starts `unknown`, transitions `unknown -> idle`, asserting `Deps.After(20m)` already armed at entry to `AgentWait` #2 and report fires at +20m); (e) `R4_AC14_no_first_answer` (`AgentGet` hangs past 10 s timeout, first `AgentWait` returns `idle`, asserting `Deps.After(20m)` already armed at entry to `AgentWait` #2 and report fires at +20m).
    - `TestWait_R6_AC1_HandshakeCancelNoDeadlock`: three subtests under `-race` proving clean exit and zero leaked goroutines while `changes()` awaits `<-done` / `<-ctx.Done()`: (a) `log_error_before_ack` (corrupt `board/events.jsonl` before a non-terminal status change so `w.look()` returns `*LogError` before `close(ack)`); (b) `sigterm_in_print_lock_before_ack` (hold `<a>.lock` with `Store.BeforeLock` and trigger a due `blocked` report before sending `SIGTERM` so `w.lock()` exits with `Stopped(143)` before `close(ack)`); (c) `ctx_cancel_in_after20m_before_ack` (cancel `ctx` inside wrapped `Deps.After(20 * time.Minute)` before `close(ack)`, asserting `context.Canceled`, zero leaked goroutines, and exactly 1 `AgentWait` call).
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreWaitOccurrencesAndSpells$", "./internal/wait"]
      expect_output: "--- PASS: TestCoreWaitOccurrencesAndSpells ("
      covers: ["R4.AC1", "R4.AC2", "R4.AC5", "R4.AC11", "R4.AC14", "R4.AC15", "NFR5"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreWaitAndInboxSubscriptions$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreWaitAndInboxSubscriptions ("
      covers: ["NFR2"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreWaitBoardProgressAndCancellation$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreWaitBoardProgressAndCancellation ("
      covers: ["R6.AC1"]
    - command: ["go", "test", "-race", "-count=5", "-v", "-run", "^TestCoreProcessShutdownOrders$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreProcessShutdownOrders ("
      covers: ["R6.AC1"]
      timeout: 25m
    - command: ["sh", "-c", "tmp=$(mktemp -d) || exit 1; trap 'rm -rf \"$tmp\"' EXIT; go test -c -o \"$tmp/cli.test\" ./internal/cli || exit 1; for name in TestWait_R4_AC15_IdleToDone TestWait_R4_AC5_Wait TestWait_R4_AC11_Unknown TestWait_R4_AC14_NoFirstAnswer; do i=0; while [ \"$i\" -lt 100 ]; do i=$((i + 1)); out=$(\"$tmp/cli.test\" -test.count=1 -test.v -test.run \"^${name}$\" 2>&1); rc=$?; if [ \"$rc\" -ne 0 ] || ! printf '%s\\n' \"$out\" | grep -Fq -- \"--- PASS: $name\"; then printf 'FAIL %s run %d/100 (rc=%d)\\n%s\\n' \"$name\" \"$i\" \"$rc\" \"$out\"; exit 1; fi; done; printf 'PASS %s 100/100\\n' \"$name\"; done; echo 'cold-process wait tests: 400/400 passed'"]
      expect_output: "cold-process wait tests: 400/400 passed"
      covers: ["R4.AC5", "R4.AC11", "R4.AC14", "R4.AC15"]
      timeout: 5m
    - command: ["sh", "-c", "test -f internal/wait/run_test.go || exit 1; hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' internal/wait/*_test.go); rc=$?; [ \"$rc\" -le 1 ] || exit 2; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); [ -z \"$bad\" ] || { printf '%s\\n' \"$bad\"; exit 1; }; test -z \"$(gofmt -l internal/wait)\" && go vet ./internal/wait ./internal/cli && echo 'factory-wait handshake gates: clean'"]
      expect_output: "factory-wait handshake gates: clean"
      covers: ["NFR5", "C5"]
- [x] 13. Route `step.done` of round step `verify` to `assistant` and prove wait wake-up and inbox formatting (revision `final-verify-step`)
  - Requirements: `R2.AC1`, `R2.AC2`, `R3.AC2`, `R9.AC1`, `R9.AC3`, `NFR5`, `C5`
  - Design: Architecture ("What a wait and an inbox print", revision `final-verify-step`), Verification Plan, Testability Matrix (`R2.AC1`, `R2.AC2`, `R3.AC2`, `R9.AC1`, `R9.AC3`), Shared files
  - Notes: Complete `event-log` task 12 (`internal/board/types.go`) and `factory-wait` task 12 (revision `wait-handshake`, merged from W) first. In `internal/wait/events.go#concerns`, split `"step.done"` out of the orchestrator-only switch case so it returns `true` for `role == Orchestrator` or `role == Assistant && e.Item == nil && dataOf(e).Step == "verify"` (keeping `step.done` of `integration`/`test` and `step.blocked`/`step.paused` of `verify` orchestrator-only). Leave `For`, `Scope`, `ShowLine`, `Lines`, `Watch`, `Run` (updated by task 12), `cli/wait.go`, `cli/inbox.go`, and `cli/prompt.go` unchanged by this task. Add six exact-anchored tests (hand-written literals, zero sleeps, `// clock-bound` on any whole-second duration): (1) `TestWait_R2_AC1_VerifyStepDone` in `internal/wait/events_test.go` asserting `For` on a fixture holding `step.done` of `integration`, `test`, `verify`, `step.blocked`/`step.paused` of `verify`, `question.asked`, and `merge.requested` returns all five step events to `orchestrator`, returns `question.asked`, `merge.requested`, and `step.done` of `verify` ONLY to `assistant`, and none of the five step events to `spec` or `reviewer`; (2) `TestWait_R2_AC1_InboxVerify` in `internal/cli/inbox_test.go` proving the same table through synchronous `cli.Main` `inbox` calls across `pOrch`, `pSpec`, `pRev`, and `noPane`; (3) `TestWait_R2_AC2_AssistantOwnVerifyDone` in `internal/wait/events_test.go` asserting `For` excludes a `step.done` of `verify` whose `actor` is `"assistant"` from `assistant` while keeping it for `orchestrator`; (4) `TestWait_R3_AC2_AssistantWakesOnVerifyDone` in `internal/cli/wait_test.go` (using the `wait_test.go` helpers `waiting`, `f.start`, `w.advance`, `w.goesOn`, `w.clock.Advance`, `w.result`): starts an assistant wait (`f.start(noPane)`), appends `item.assigned`, `step.blocked`, and `step.paused` of `verify`, calls `w.advance(tick)` and asserts `w.goesOn()`, then appends `step.done` of `verify` by `wf-implementer` with a commit, calls `w.clock.Advance(tick)` (200 ms), and asserts exit 0 via `w.result()` with the `#<seq> ... wf-implementer step.done verify verify <repo>=<sha7>` line and `factory show --step verify`; (5) `TestWait_R9_AC1_VerifyLine` in `internal/wait/events_test.go` asserting `Lines` on `step.done` of `verify` with commit `66fed9d…` in UTC+01:00 gives `#<seq> 20:41 wf-implementer step.done verify verify walden-factory=66fed9d`; (6) `TestWait_R9_AC3_ShowLineVerify` in `internal/cli/inbox_test.go` asserting `inbox` over events of `B`, `A`, `B`, `test`, `verify`, and a bare `decision` ends with `factory show B; factory show A; factory show --step test; factory show --step verify\n`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R2_AC1_VerifyStepDone$", "./internal/wait"]
      expect_output: "--- PASS: TestWait_R2_AC1_VerifyStepDone"
      covers: ["R2.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R2_AC1_InboxVerify$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R2_AC1_InboxVerify"
      covers: ["R2.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R2_AC2_AssistantOwnVerifyDone$", "./internal/wait"]
      expect_output: "--- PASS: TestWait_R2_AC2_AssistantOwnVerifyDone"
      covers: ["R2.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R3_AC2_AssistantWakesOnVerifyDone$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R3_AC2_AssistantWakesOnVerifyDone"
      covers: ["R3.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R9_AC1_VerifyLine$", "./internal/wait"]
      expect_output: "--- PASS: TestWait_R9_AC1_VerifyLine"
      covers: ["R9.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWait_R9_AC3_ShowLineVerify$", "./internal/cli"]
      expect_output: "--- PASS: TestWait_R9_AC3_ShowLineVerify"
      covers: ["R9.AC3"]
    - command: ["sh", "-c", "grep -Fq '\"verify\"' internal/wait/events.go || { echo 'verify routing missing from internal/wait/events.go'; exit 1; }; out=$(gofmt -l internal/wait internal/cli/inbox_test.go internal/cli/wait_test.go) && [ -z \"$out\" ] && go vet ./internal/wait ./internal/cli || { printf '%s\\n' \"$out\"; exit 1; }; hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' internal/wait internal/cli/inbox_test.go internal/cli/wait_test.go); rc=$?; [ \"$rc\" -le 1 ] || exit 2; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); [ -z \"$bad\" ] || { printf '%s\\n' \"$bad\"; exit 1; }; echo 'factory-wait verify: gofmt, go vet and clock-bound clean'"]
      expect_output: "factory-wait verify: gofmt, go vet and clock-bound clean"
      covers: ["NFR5", "C5"]
