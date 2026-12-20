---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-19T18:04:13Z
last_modified: 2026-12-19T18:04:13Z
approved_fingerprint: sha256:faed6594fc2737344237bb61b11a98f6c19228f0bbe6f57cbbd0fe96eeb38016
source_design_approved_at: 2026-12-12T11:37:52Z
source_design_fingerprint: sha256:770970925d823ea39e31937cf289b4a77a408e18ecc0da9b86474eb01df1fa79
---

# Implementation Plan

## Core regression checks

For Core rounds, the [migration requirements](../factory-herdr-core/requirements.md) and [implementation plan](../factory-herdr-core/tasks.md) replace the original TUI instructions for the transferred behavior. The original implementation notes below describe the earlier delivery. Keep the other regression checks.

Tasks 1 and 2 now check the Core wire, its independent fake, signed event actors, and refusal on an uncertain identity. A failed identity check cannot confer assistant rights. Task 5 checks the numbered local alert, not a TUI notification. Keep the checks for git, Walden, long text, role permissions, append order, and recipients. The existing end-to-end handover still has to run, with the new terminal fixture at cutover.

The transferred statements are `R1.AC1`, `R1.AC2`, `R1.AC6`, `R1.AC7`, `NFR5`, `R10.AC4`. The new selectors check their successors. They do not claim proof of superseded behavior in this file. Check coverage with `walden trace factory-commands`. The Core selectors require their corresponding migration tasks before re-verification.

## Original plan and current verification steps

Conventions of every task below:

- **Where the work starts.** This plan starts on the implementation of `event-log`: its branch is merged into this worktree with `git merge --no-ff` before task 1, and recorded in both boards. `go.mod`, `internal/board`, `internal/eventlog`, `internal/cli` (with `Main`, `Env`, `Refuse`, the table of commands) and `cmd/factory` come from there. Task 9 needs the implementation of `board-views` as well: its branch is merged in the same way before task 9 starts, and not earlier (design, Shared files). Tasks 1 to 8 pass no views to the append.
- **Files.** New: `internal/git`, `internal/herdr` with `internal/herdr/herdrtest`, `internal/walden` with `internal/walden/waldentest`, and, in `internal/cli`, the files of the design (`actor.go`, `perm.go`, `append.go`, `prompt.go`, `approve.go`, `merge.go`, `show.go`, `help.go`, the rows of the twenty commands) with their `_test.go` files and `harness_test.go`. Changed: `internal/cli` of `event-log` (`Env` gets `Herdr`, `Walden`, `After`; `Wrong` and `RefuseNext`; rows of `commands.go`), never `Refuse` or `eventlog.Append`. No script of `scripts/`, no template, no `CHANGELOG.md`: the changelog line goes in the board, under Implementation.
- **The test of a criterion.** Each criterion has one Go test function whose name starts with `TestCommands_R<n>_AC<m>_`, followed by a few words of its own (`TestCommands_R8_AC9_RerunAfterRefusal`), in `internal/cli`. The prefix keeps them apart from the tests of `event-log` in the same package (`TestEventLog_…`), and the underscore after the number keeps `R4_AC1_` apart from `R4_AC10_`. A test may hold subtests, one per case of the acceptance check. Its proof runs `go test -count=1 -v -run '^TestCommands_R<n>_AC<m>_' ./internal/cli` and matches `--- PASS: TestCommands_R<n>_AC<m>_`. With no such test, `go test` prints `testing: warning: no tests to run` and no `--- PASS:` line, so a missing or renamed test cannot pass; a failing one exits 1. `-count=1` keeps Go from reusing a cached result. The tests of task 1 follow the same rule with the names that their steps give.
- **Expected values.** Literals written in the test by hand: the fields of the events, the messages, the exit codes, the closing lines, the prompts, the lists of `factory help` per role, the commands of the table of `R12.AC2`, as the requirements' checks and the design's matrix state them. No test computes an expected value with `internal/git`, `internal/cli`, `perm.go` or `help.go`. Values that come from outside the code under test: a 40-digit commit, a `HEAD` and a predicted tree come from the test's own `git rev-parse` and `git merge-tree` run with `os/exec`; the state of an item comes from `board.Fold` of `event-log` over the log read back, as the checks of `R4.AC2`, `R4.AC11` and `R6.AC6` ask; in task 9 the text of a board comes from the file that the views of `board-views` wrote in the same test (design, matrix rows of `R11.AC1` and `R11.AC7`).
- **The harness.** `harness_test.go` makes the factory folder of the test in `t.TempDir()`: `board/`, `state/`, `team.tsv`, `state/panes.tsv`, the git repositories with `git worktree add`, `GIT_CONFIG_GLOBAL` and `GIT_CONFIG_NOSYSTEM` set. Earlier events are written with `eventlog.Append`. Every call of `run(t, pane, args...)` sets `HERDR_PANE_ID` (the pane, or the empty string), sets `PATH` to a folder of the test holding only a link to `git`, gives `Env.Herdr` and `Env.Walden` a fake, and `Env.After` the test's clock (design, Verification Plan, review finding 0.37).
- **The seams.** `Env.Herdr`, `Env.Walden` and `Env.After`; the unexported test hook of `internal/cli` that wraps `Context.log` (`R12.AC5`) and replaces `Context.views` (`R12.AC6`). The limits of 10 and 30 seconds are asserted as the durations that the code asks `Env.After` for, and the test fires the channel itself.
- **"The log does not grow"** is a comparison of the bytes of `board/events.jsonl` before and after the call, in every check that says so.
- **Read-only.** Every test works in `t.TempDir()`, builds the binary into `t.TempDir()` with `go build -o`, and writes nothing in the repository, so `walden verify` can run every proof again.
- **Timing.** No test sleeps. A duration written in a test, such as the limit that `Env.After` is asked for (`10 * time.Second`), carries the comment `// clock-bound` (revision `one-marker`: one repository-wide marker in place of `NFR4 bound` and `NFR5 bound`), which the guard of `event-log` (task 7's step) and task 10's step let pass: it is a value given to or read from the test's clock, or a deadline only a failing run reaches, never waited on the wall clock. The tests of task 1 and the end-to-end test run small shell scripts as `herdr` and `walden`; the end-to-end test runs `go build` once, a few seconds with a warm build cache.
- **No whole suite.** No step runs `tests/run.sh` or `go test ./...`: each step runs the test of its criterion, and task 10 the end-to-end test, `go list`, `gofmt -l` and `go vet ./...`, which compiles and does not run the tests. The whole suite runs at integration, on the merged tree.
- **Test-first.** The implementer writes the test of a criterion, sees it fail on the code as it is, then writes the code.
- **The revision of `R3.AC1`, `R3.AC2` and `R9.AC7`** (found by the implementer before task 3, walden-factory @ d1146ab): task 3 adds `IsAncestor` to `internal/git`, which task 1 delivered without it; its test is the test of `R3.AC1`, whose `integration` case gives a commit that the repository has as an object and that is not in the history of `_integration`. The test of `R3.AC2` (task 4) and of `R9.AC7` (task 7) gain the cases of their revised checks. Tasks 1 and 2 are unchanged.
- **The revision of `R2.AC10` (new), `R9.AC5` and `R9.AC7`** (code review round 1, findings 1.6 to 1.8, walden-factory @ f9c9693): tasks 4, 7 and 8 are done, so the cases of the revised checks are tests of their own, in task 11, which is open: `TestCommands_R2_AC10_OnlyTheHolder` (a second reviewer refused, naming the holder; with nothing assigned, the refusal of `event-log`; `R2.AC3` stays the role check of task 4, review finding 0.55), `TestCommands_R9_AC5_SecondMergeDone`, `TestCommands_R9_AC7_OnlyTheLastRequest` (a branch moved back to an earlier requested commit gets a new request), `TestCommands_R9_AC7_AfterTheMerge` (no request after a recorded merge, the phase stays `integrated`), and `TestCommands_R12_AC2_NotTheHolder` (the refusal of `R2.AC10`, with `factory show A` as its command). Their steps name them, so they fail with `no tests to run` until the cases exist, and on the code of f9c9693 the cases fail (review findings 0.50 to 0.52). The steps of tasks 7 and 8 match the names of `R9` and `R12` too (`^TestCommands_R9_AC5_` and so on), so a later `walden verify` runs them there as well. Task 11 needs only the code of tasks 1 to 8, and its block stands above task 9's, keeping its number: Walden starts the tasks in the order of the file, so it starts task 11 before task 9 and task 10 (review finding 0.54).
- **The revision of `R3.AC10` (new)** (code review of 6b31e20, finding 3.1: `item add` accepted a second item on the board path of another, and the views then wrote neither board): every other task is done, so the check is task 12, which is open and stands last. It has two tests of its own, whose steps name them: `TestCommands_R3_AC10_SharedBoardPath` (the cases of the acceptance check, the board path `board/A-event-log.md` written in the test by hand) and `TestCommands_R12_AC2_SharedBoardPath` (the refusal of `R3.AC10`, with `factory show A` as its command). Its code changes `internal/cli/items.go` and one file of `board-views`, `internal/view/render.go`, which exports `BoardPath` and `SamePath` and makes `Render` count shared paths through them (design, Architecture, Shared files); the step of `TestBoardViews_R1_AC5_` keeps C's own test of shared paths in the proof, and holds today, as a guard. On today's code the two new steps print `testing: warning: no tests to run` and no `--- PASS:` line; once written, the first fails on the code of 97bd375 because `item add` appends.
- **The order of the tasks.** Each task needs only the code of the tasks before it, so every test fails first on the code as it is: the packages of the outside programs (task 1); the actor, the text options and the commands that anyone runs (task 2); the items and their steps (task 3); the review rounds (task 4); questions, decisions, drops and holds (task 5); `approve`, which needs rounds and questions (task 6); the merges (task 7), where the last of the five commands of `R2.AC1` and the four of `R2.AC4` exist; the checks of `show`, `help` and the table of refusals, which need every command (task 8); then what needs `board-views` (task 9) and the end-to-end test (task 10). `R5.AC5` is in task 5 because its check uses a question file; `R1.AC4` and `R1.AC5` in task 5 because they use `factory answer`; `R1.AC3` in task 6 because it uses `factory approve`. `R12.AC4` is in task 3, and its test is written before the row of `done`: until then `factory done A --stepp design` and `factory done` are an unknown word to the parser of `event-log` and print no `usage: factory done`, so the test fails first; in task 8 the parser of `event-log` and the rows of tasks 2 and 3 would make it pass at its first run (review finding 0.47). `R10.AC6` (no prompt for any other event) is a property that no code adds, so its test cannot fail first on the code as it is: the implementer checks it by a mutation instead, a prompt added for a moment to the row of `note`, which must make the test fail, then removed (review finding 0.47). The test of `R11.AC4` asserts that `factory help tester` gives the example `factory done --step test --text "3/0/1"` (passed/failed/not tested), where the tester's counts go (design, "`factory show` and `factory help`"; review finding 0.48).
- **Task 9 and `board-views`.** `R2.AC6` (`factory show` exits 0 for any caller), `R5.AC3` (`factory show` prints the text), `R11.AC2` (`show` leaves the log and `state/cursors/` alone) and `R6.AC5` (the closing line, printed through the function of `board-views`) need the code of `board-views`, so they are in task 9. The test of `R12.AC6` replaces the views by a function that returns the view error that the code of `board-views` builds for `board/A-event-log.md` (its constructor, or its views run on a file they cannot write), never a text written by the test: the phrase "not be written again" of the check then comes from `board-views`, and the test asserts that standard error holds `factory: event <seq>: ` followed by the whole text of that error (review finding 0.45). The board of the round step `test` that `R11.AC7` compares with is `board/step@test.md`, the path that the check of `R11.AC7` names after its revision, after `board-views` R4.AC3 (review finding 0.46).
- **Shared files.** `internal/cli/commands.go` and `Env` with `event-log` (merged first); the package of `board-views`, merged first, before task 9, called by tasks 9 and 12 and changed only by task 12 (`internal/view/render.go`); `internal/cli/prompt.go` and `internal/herdr` with `factory-wait`, which this feature precedes.
- **The end-to-end test,** `TestCommands_EndToEnd_Handover` in `internal/cli` (task 10): it builds `./cmd/factory` into `<tmp>/bin/factory`, puts the scripts `herdr` and `walden` in `<tmp>/bin/`, and checks at its start that they are there. Each child gets an environment built whole: `PATH` the test's `bin/` and the folders of `git` and `sh`, `HERDR_PANE_ID` the pane of the step's agent or the empty string, `HOME` a folder of the test, the git configuration of the fixture. It runs `item add`, `assign`, `done`, `assign` of `round0`, `review submit`, `ask --approval`, `approve`, `merge request`, `merge done`, then `factory log verify`, and asserts the exit codes, the types of the events in order, the closing line that `review submit` printed, the arguments that the script `herdr` recorded for the prompts, and an exit 0 of `log verify`. It covers no criterion of its own: each criterion has its test.
- **The revision of `R2.AC11`, `R14` (`factory delivery merged`), and updates to `R10.AC6`, `R11.AC5`, `R12.AC2`, `R12.AC3`, `NFR3` (revision `delivery-merged`, tasks 13 and 14):** every earlier task is done, so the new command and its end-to-end proof are tasks 13 and 14, which stand last and run after `event-log` task 9 (`internal/board/check.go`). Task 13 adds `internal/cli/delivery.go` and `internal/cli/delivery_test.go`, registers `deliveryMergedCommand` in `internal/cli/commands.go`, `"delivery merged": {assistant}` in `internal/cli/perm.go`, and the example in `internal/cli/help.go`, and updates `internal/cli/help_test.go` (`TestCommands_R11_AC5_OnlyWhatTheRoleMayRun`, `TestCommands_R12_AC3_Help`, `TestCommands_R10_AC6_NoOtherPrompt`). Per design round 0 finding 0.1, the zero-worktrees refusal in `internal/cli/delivery.go` names both `<head>` and the repositories checked, and `TestCommands_R14_AC5_` asserts both. Task 14 adds `TestCommands_EndToEnd_DeliveryMerged` with the bare origin (`refs/remotes/origin/HEAD`), product folder (`factory/`), and `origin/main` push before the first `factory close` (design round 0 finding 0.2) so the first `factory close` keeps the worktrees solely because `A` is at `integrated` and the second marks both worktrees `not needed any more`. Shared files: `internal/cli/{commands,perm,help,help_test}.go` are shared with items F–I; K1 merges first.
- **The revision of `R2.AC2`, `R2.AC7`, `R3.AC1` and `R4.AC15` (revision `done-integration`, task 15):** runs after `event-log` task 10 (`internal/board/types.go`, `internal/board/check.go`, `internal/board/lists.go`). No runtime Go code in `internal/cli` changes because `internal/cli/items.go#Context.held` already delegates to `board.ReviewStep(step)`, `internal/cli/scope.go` already handles `integration` scope and `_integration` commit history, and `internal/cli/review.go` continues to close integration reviews with `review.round`. Per design round 0 finding 0.1, task 15 adds four exact-anchored tests in `internal/cli/items_test.go` (`TestCommands_R2_AC2_IntegrationHolder`, `TestCommands_R2_AC7_DoneIntegration`, `TestCommands_R3_AC1_DoneIntegrationCommits`, `TestCommands_R4_AC15_IntegrationDoneAndReview`) so each proof fails on today's code with `testing: warning: no tests to run` instead of matching the earlier passing prefix tests (while still matching task 3's prefix patterns on `walden verify`). Shared files: `.walden/specs/factory-commands/*` with K1 (`delivery-merged`, merged first); zero overlap with F–I (`internal/cli/{commands,perm,help,help_test}.go` are untouched).
- **Proofs run when this plan was written.** Every proof was run once on this worktree at the merge of the approved specification of `event-log` (`fe699f5`, no Go code): the 111 steps of `go test` and the two steps of `go list` printed `go: go.mod file not found in current directory or any parent directory` and exited 1; the step of `gofmt` and `go vet` exited 1 (`directory prefix . does not contain main module`); the step of the tracked binary printed `no go.mod` and exited 1; the step of the whole seconds printed `no test waits whole seconds` and holds today, as a guard must, and task 10 fails through its other steps. Once `event-log` is merged, the steps of `go test` fail with `testing: warning: no tests to run` and no `--- PASS:` line until their test exists. The form of a step was checked in a scratch module outside the repository: with only `TestCommands_R4_AC10_Other`, the step of `R4.AC1` printed `testing: warning: no tests to run` and no `--- PASS:` line; with `TestCommands_R4_AC1_ItemAdd` added, it printed `--- PASS: TestCommands_R4_AC1_ItemAdd`. The guard of whole seconds printed the line `want := 10 * time.Second` and passed over `10 * time.Second // NFR4 bound`. For revision `delivery-merged` (tasks 13 and 14), every new `go test` proof (11 steps in task 13 and `TestCommands_EndToEnd_DeliveryMerged` in task 14) was run at `31feda6` and failed as expected (`testing: warning: no tests to run`, no `--- PASS:` line); the regression and hygiene guards (`TestCommands_R11_AC5_OnlyWhatTheRoleMayRun`, `TestCommands_R12_AC3_Help`, `TestCommands_R10_AC6_NoOtherPrompt`, `go list`, `gofmt`/`go vet`, whole-seconds guard, tracked-binary guard) ran and passed. For revision `done-integration` (task 15), all four new exact-anchored proofs (`TestCommands_R2_AC2_IntegrationHolder`, `TestCommands_R2_AC7_DoneIntegration`, `TestCommands_R3_AC1_DoneIntegrationCommits`, `TestCommands_R4_AC15_IntegrationDoneAndReview`) were run at `7b44a2e` and failed as expected (`testing: warning: no tests to run`, no `--- PASS:` line); the five regression test guards (`TestCommands_R2_AC2_OnlyTheHolderCloses`, `TestCommands_R2_AC7_ReviewStepNeedsARound`, `TestCommands_R3_AC1_CommitsOfAScope`, `TestCommands_R4_AC15_RoundSteps`, `TestCommands_R3_AC2_CommitsOfARound`) and three hygiene guards (`gofmt`/`go vet` on `internal/cli`, whole-seconds guard, tracked-binary guard) ran and passed.
- [x] 1. Reach git, Herdr and Walden through one package each, with a fake for Herdr and for Walden
  - Requirements: `NFR1`, `NFR2`, `NFR3`, `C2`, `C3`
  - Design: Architecture (the table of packages), Verification Plan ("The fakes", "The real command lines")
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_Git_", "./internal/git"]
      expect_output: "--- PASS: TestCommands_Git_"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCoreWireGenerationOne$", "./internal/herdr"]
      expect_output: "--- PASS: TestCoreWireGenerationOne ("
      covers: ["C3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCoreProtocolRefusals$", "./internal/herdr"]
      expect_output: "--- PASS: TestCoreProtocolRefusals ("
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_C3_WaldenCLI", "./internal/walden"]
      expect_output: "--- PASS: TestCommands_C3_WaldenCLI"
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreFakeIndependentSessions$", "./internal/herdr/herdrtest"]
      expect_output: "--- PASS: TestCoreFakeIndependentSessions ("
      covers: ["NFR2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_NFR2_WaldenFake", "./internal/walden/waldentest"]
      expect_output: "--- PASS: TestCommands_NFR2_WaldenFake"
    - command: ["sh", "-c", "out=$(go list -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' ./internal/git ./internal/herdr/... ./internal/walden/...) || exit 1; bad=$(printf '%s\\n' \"$out\" | grep -v '^github.com/andrearaponi/walden-agentic-factory' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'outside programs: standard library only'"]
      expect_output: "outside programs: standard library only"

- [x] 2. Resolve the actor, take long text, and append `note` and `signal` through one `append`
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC6`, `R1.AC7`, `R4.AC8`, `R4.AC9`, `R4.AC10`, `R5.AC1`, `R5.AC2`, `R5.AC4`, `R12.AC1`, `NFR2`, `NFR3`, `NFR5`, `C1`
  - Design: Architecture ("What this feature adds to `internal/cli`", "The actor", "Text, files and commits", "The commands"), Verification Plan ("The fixture")
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCoreWorkerAndAssistantActors$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreWorkerAndAssistantActors ("
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreRefuseUncertainActor$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreRefuseUncertainActor ("
      covers: ["NFR2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R4_AC8_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R4_AC8_"
      covers: ["R4.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R4_AC9_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R4_AC9_"
      covers: ["R4.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R4_AC10_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R4_AC10_"
      covers: ["R4.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R5_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R5_AC1_"
      covers: ["R5.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R5_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R5_AC2_"
      covers: ["R5.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R5_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R5_AC4_"
      covers: ["R5.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R12_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R12_AC1_"
      covers: ["R12.AC1"]

- [x] 3. Add items and run their steps: `item add`, `assign`, `done`, `blocked`, `paused`, with the checks of git and the disk and the prompt of an assignment
  - Requirements: `R2.AC2`, `R2.AC7`, `R2.AC8`, `R3.AC1`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R3.AC6`, `R3.AC7`, `R3.AC8`, `R3.AC9`, `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC4`, `R4.AC5`, `R4.AC6`, `R4.AC7`, `R4.AC15`, `R4.AC16`, `R10.AC1`, `R10.AC5`, `R10.AC7`, `R10.AC8`, `R12.AC4`, `NFR3`
  - Design: Architecture ("Who may run what", "Text, files and commits", "The commands", "Prompts and notifications")
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R2_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R2_AC2_"
      covers: ["R2.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R2_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R2_AC7_"
      covers: ["R2.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R2_AC8_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R2_AC8_"
      covers: ["R2.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R3_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R3_AC1_"
      covers: ["R3.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R3_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R3_AC3_"
      covers: ["R3.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R3_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R3_AC4_"
      covers: ["R3.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R3_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R3_AC5_"
      covers: ["R3.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R3_AC6_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R3_AC6_"
      covers: ["R3.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R3_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R3_AC7_"
      covers: ["R3.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R3_AC8_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R3_AC8_"
      covers: ["R3.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R3_AC9_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R3_AC9_"
      covers: ["R3.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R4_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R4_AC1_"
      covers: ["R4.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R4_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R4_AC2_"
      covers: ["R4.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R4_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R4_AC3_"
      covers: ["R4.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R4_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R4_AC4_"
      covers: ["R4.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R4_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R4_AC5_"
      covers: ["R4.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R4_AC6_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R4_AC6_"
      covers: ["R4.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R4_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R4_AC7_"
      covers: ["R4.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R4_AC15_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R4_AC15_"
      covers: ["R4.AC15"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R4_AC16_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R4_AC16_"
      covers: ["R4.AC16"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R10_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R10_AC1_"
      covers: ["R10.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R10_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R10_AC5_"
      covers: ["R10.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R10_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R10_AC7_"
      covers: ["R10.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R10_AC8_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R10_AC8_"
      covers: ["R10.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R12_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R12_AC4_"
      covers: ["R12.AC4"]

- [x] 4. Submit review rounds and leave findings: `review submit`, `finding leave`
  - Requirements: `R2.AC3`, `R2.AC9`, `R3.AC2`, `R6.AC1`, `R6.AC2`, `R6.AC3`, `R6.AC4`, `R6.AC6`
  - Design: Architecture ("Text, files and commits": `decodeFile` and the `commits` of a round file; "The commands")
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R2_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R2_AC3_"
      covers: ["R2.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R2_AC9_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R2_AC9_"
      covers: ["R2.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R3_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R3_AC2_"
      covers: ["R3.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R6_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R6_AC1_"
      covers: ["R6.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R6_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R6_AC2_"
      covers: ["R6.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R6_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R6_AC3_"
      covers: ["R6.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R6_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R6_AC4_"
      covers: ["R6.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R6_AC6_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R6_AC6_"
      covers: ["R6.AC6"]

- [x] 5. Ask, answer and decide; drop an item; hold and resume the round
  - Requirements: `R1.AC4`, `R1.AC5`, `R2.AC5`, `R4.AC11`, `R4.AC12`, `R4.AC13`, `R4.AC14`, `R5.AC5`, `R7.AC1`, `R7.AC2`, `R7.AC3`, `R7.AC4`, `R7.AC5`, `R7.AC6`, `R7.AC7`, `R10.AC2`, `R10.AC4`, `R13.AC1`, `R13.AC2`
  - Design: Architecture ("The actor": `--by`; "Text, files and commits"; "The commands"; "Prompts and notifications")
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R1_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R1_AC4_"
      covers: ["R1.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R1_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R1_AC5_"
      covers: ["R1.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R2_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R2_AC5_"
      covers: ["R2.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R4_AC11_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R4_AC11_"
      covers: ["R4.AC11"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R4_AC12_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R4_AC12_"
      covers: ["R4.AC12"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R4_AC13_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R4_AC13_"
      covers: ["R4.AC13"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R4_AC14_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R4_AC14_"
      covers: ["R4.AC14"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R5_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R5_AC5_"
      covers: ["R5.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R7_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R7_AC1_"
      covers: ["R7.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R7_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R7_AC2_"
      covers: ["R7.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R7_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R7_AC3_"
      covers: ["R7.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R7_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R7_AC4_"
      covers: ["R7.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R7_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R7_AC5_"
      covers: ["R7.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R7_AC6_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R7_AC6_"
      covers: ["R7.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R7_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R7_AC7_"
      covers: ["R7.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R10_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R10_AC2_"
      covers: ["R10.AC2"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreBlockingQuestionAlert$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreBlockingQuestionAlert ("
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R13_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R13_AC1_"
      covers: ["R13.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R13_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R13_AC2_"
      covers: ["R13.AC2"]

- [x] 6. Approve a phase with the checks of `bin/approve.sh`, reading round 0 from the log
  - Requirements: `R1.AC3`, `R8.AC1`, `R8.AC2`, `R8.AC3`, `R8.AC4`, `R8.AC5`, `R8.AC6`, `R8.AC7`, `R8.AC8`, `R8.AC9`, `R8.AC10`, `R8.AC11`, `R8.AC12`, `R8.AC13`, `R8.AC14`, `R8.AC15`, `R10.AC3`, `NFR4`, `C4`
  - Design: Architecture ("`factory approve`", "Writes that need two appends")
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R1_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R1_AC3_"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R8_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R8_AC1_"
      covers: ["R8.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R8_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R8_AC2_"
      covers: ["R8.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R8_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R8_AC3_"
      covers: ["R8.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R8_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R8_AC4_"
      covers: ["R8.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R8_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R8_AC5_"
      covers: ["R8.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R8_AC6_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R8_AC6_"
      covers: ["R8.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R8_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R8_AC7_"
      covers: ["R8.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R8_AC8_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R8_AC8_"
      covers: ["R8.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R8_AC9_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R8_AC9_"
      covers: ["R8.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R8_AC10_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R8_AC10_"
      covers: ["R8.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R8_AC11_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R8_AC11_"
      covers: ["R8.AC11"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R8_AC12_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R8_AC12_"
      covers: ["R8.AC12"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R8_AC13_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R8_AC13_"
      covers: ["R8.AC13"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R8_AC14_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R8_AC14_"
      covers: ["R8.AC14"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R8_AC15_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R8_AC15_"
      covers: ["R8.AC15"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R10_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R10_AC3_"
      covers: ["R10.AC3"]

- [x] 7. Request a merge with the tree that `git merge-tree` predicts, and record the merge
  - Requirements: `R2.AC1`, `R2.AC4`, `R9.AC1`, `R9.AC2`, `R9.AC3`, `R9.AC4`, `R9.AC5`, `R9.AC6`, `R9.AC7`, `R12.AC5`, `NFR4`
  - Design: Architecture ("Merges", "Who may run what", "Writes that need two appends")
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R2_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R2_AC1_"
      covers: ["R2.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R2_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R2_AC4_"
      covers: ["R2.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R9_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R9_AC1_"
      covers: ["R9.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R9_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R9_AC2_"
      covers: ["R9.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R9_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R9_AC3_"
      covers: ["R9.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R9_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R9_AC4_"
      covers: ["R9.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R9_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R9_AC5_"
      covers: ["R9.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R9_AC6_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R9_AC6_"
      covers: ["R9.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R9_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R9_AC7_"
      covers: ["R9.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R12_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R12_AC5_"
      covers: ["R12.AC5"]

- [x] 8. Check the arguments of `show`, print `help` per role, and name the command to run instead
  - Requirements: `R10.AC6`, `R11.AC3`, `R11.AC4`, `R11.AC5`, `R11.AC6`, `R11.AC8`, `R12.AC2`, `R12.AC3`
  - Design: Architecture ("`factory show` and `factory help`", "The command to run instead", "Who may run what")
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R10_AC6_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R10_AC6_"
      covers: ["R10.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R11_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R11_AC3_"
      covers: ["R11.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R11_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R11_AC4_"
      covers: ["R11.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R11_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R11_AC5_"
      covers: ["R11.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R11_AC6_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R11_AC6_"
      covers: ["R11.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R11_AC8_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R11_AC8_"
      covers: ["R11.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R12_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R12_AC2_"
      covers: ["R12.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R12_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R12_AC3_"
      covers: ["R12.AC3"]

- [x] 11. Apply the revision of `R2.AC10`, `R9.AC5` and `R9.AC7` from code review round 1: only the holder submits a round, a second `merge done` is refused, `merge request` compares with the last request and asks nothing after a recorded merge
  - Requirements: `R2.AC10`, `R9.AC5`, `R9.AC7`, `R12.AC2`
  - Design: Architecture ("Who may run what", "Merges", "The command to run instead")
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R2_AC10_OnlyTheHolder", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R2_AC10_OnlyTheHolder"
      covers: ["R2.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R9_AC5_SecondMergeDone", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R9_AC5_SecondMergeDone"
      covers: ["R9.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R9_AC7_OnlyTheLastRequest", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R9_AC7_OnlyTheLastRequest"
      covers: ["R9.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R9_AC7_AfterTheMerge", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R9_AC7_AfterTheMerge"
      covers: ["R9.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R12_AC2_NotTheHolder", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R12_AC2_NotTheHolder"
      covers: ["R12.AC2"]
- [x] 9. Pass the views of `board-views` to every append, report a view error, print the text of a board and the closing line of a round
  - Requirements: `R2.AC6`, `R5.AC3`, `R6.AC5`, `R11.AC1`, `R11.AC2`, `R11.AC7`, `R12.AC6`, `NFR4`, `C6`
  - Design: Architecture ("What this feature needs from `board-views`", "What this feature adds to `internal/cli`": `append` and the view error, "`factory show` and `factory help`"), Shared files
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R2_AC6_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R2_AC6_"
      covers: ["R2.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R5_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R5_AC3_"
      covers: ["R5.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R6_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R6_AC5_"
      covers: ["R6.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R11_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R11_AC1_"
      covers: ["R11.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R11_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R11_AC2_"
      covers: ["R11.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R11_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R11_AC7_"
      covers: ["R11.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R12_AC6_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R12_AC6_"
      covers: ["R12.AC6"]

- [x] 10. Prove a whole handover with the built binary, and keep the Go tree clean
  - Requirements: `NFR1`, `NFR2`, `NFR3`, `C1`, `C5`
  - Design: Verification Plan ("The end-to-end proof")
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_EndToEnd_Handover", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_EndToEnd_Handover"
      timeout: 15m
    - command: ["sh", "-c", "out=$(go list -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' ./cmd/factory) || exit 1; bad=$(printf '%s\\n' \"$out\" | grep -v '^github.com/andrearaponi/walden-agentic-factory' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'factory: standard library only'"]
      expect_output: "factory: standard library only"
    - command: ["sh", "-c", "out=$(gofmt -l .) && [ -z \"$out\" ] && go vet ./... && echo 'gofmt and go vet: clean' || { printf '%s\\n' \"$out\"; exit 1; }"]
      expect_output: "gofmt and go vet: clean"
    - command: ["sh", "-c", "hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' .); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"
    - command: ["sh", "-c", "files=$(git ls-files) || exit 1; if printf '%s\\n' \"$files\" | grep -qxE 'factory|scripts/factory|bin/factory|cmd/factory/factory'; then echo 'a built binary is tracked'; exit 1; fi; [ -f go.mod ] || { echo 'no go.mod'; exit 1; }; echo 'no built binary tracked'"]
      expect_output: "no built binary tracked"
- [x] 12. Refuse at `item add` a board path that another item has, ignoring case, by the path rule of `board-views`
  - Requirements: `R3.AC10`, `R12.AC2`, `C6`
  - Design: Architecture ("What this feature needs from `board-views`", "Text, files and commits", "The command to run instead"), Shared files
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R3_AC10_SharedBoardPath", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R3_AC10_SharedBoardPath"
      covers: ["R3.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R12_AC2_SharedBoardPath", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R12_AC2_SharedBoardPath"
      covers: ["R12.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestBoardViews_R1_AC5_", "./internal/view"]
      expect_output: "--- PASS: TestBoardViews_R1_AC5_"
- [x] 13. Add `factory delivery merged <head>` with assistant-only access, git commit resolution, help listing, and CLI tests (revision `delivery-merged`)
  - Requirements: `R2.AC11`, `R10.AC6`, `R11.AC5`, `R12.AC2`, `R12.AC3`, `R14.AC1`, `R14.AC2`, `R14.AC3`, `R14.AC4`, `R14.AC5`, `R14.AC6`, `R14.AC7`, `NFR3`, `C5`
  - Design: Architecture ("Who may run what", "The commands", "Recording the delivery (`delivery.go`, revision `delivery-merged`)", "`factory show` and `factory help`", "The command to run instead"), Verification Plan, Testability Matrix (`R2.AC11`, `R10.AC6`, `R12.AC2`, `R12.AC3`, `R14.AC1`–`R14.AC7`), Shared files
  - Notes: Complete `event-log` task 9 (`internal/board/check.go`) first. Implement `internal/cli/delivery.go` (`deliveryMergedCommand` with `Path: []string{"delivery", "merged"}`, `Args: [2]int{1, 1}`, flags `--outcome`, `--link`, `--text`, `--file`) following steps 1–6 of Architecture: (1) check `<head>` against `shaForm` before any git or Herdr call (`Wrong`, exit 2); (2) read optional text via `c.text()`; (3) check caller via `c.caller("delivery merged")`; (4) read state via `c.state()` and collect integrated items in `item.added` order, refusing naming `integrated` when empty; (5) collect sorted unique repos of the integrated items and resolve `<head>` across the first existing git worktree (`_main`, `_integration`, then item paths via `isWorktree`) per repo with `git.Resolve` — per design round 0 finding 0.1, when zero repositories have an existing git worktree on disk, refuse with a message naming both `<head>` and the repositories checked (plus `next: factory help assistant`), and refuse similarly when `<head>` resolves to two different hashes across repos or resolves in none; (6) build `data` (`head` = 40-digit lowercase hash, optional non-empty `outcome`, optional non-empty `link`), call `c.write("delivery.merged", "", data, text)` (view errors warn per `R12.AC6`, zero Herdr prompts per `R10.AC6`), and print `delivered: <ids>\n` on stdout. Register `deliveryMergedCommand` in `internal/cli/commands.go#init`, add `"delivery merged": {assistant}` in `internal/cli/perm.go`, and add the `delivery merged` example immediately after `merge done` in `internal/cli/help.go`. Update `internal/cli/help_test.go` (`TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` assistant list, `TestCommands_R12_AC3_Help` 21 commands, and `TestCommands_R10_AC6_NoOtherPrompt` with a `delivery merged` call). Add `internal/cli/delivery_test.go` with tests matching every step below; in `TestCommands_R14_AC5_` explicitly assert that the zero-worktrees refusal names both `<head>` and the repositories checked (finding 0.1).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R2_AC11_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R2_AC11_"
      covers: ["R2.AC11"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R14_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R14_AC1_"
      covers: ["R14.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R14_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R14_AC2_"
      covers: ["R14.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R14_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R14_AC3_"
      covers: ["R14.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R14_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R14_AC4_"
      covers: ["R14.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R14_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R14_AC5_"
      covers: ["R14.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R14_AC6_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R14_AC6_"
      covers: ["R14.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R14_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R14_AC7_"
      covers: ["R14.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R10_AC6_DeliveryMergedNoPrompt$", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R10_AC6_DeliveryMergedNoPrompt"
      covers: ["R10.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R12_AC2_DeliveryMerged$", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R12_AC2_DeliveryMerged"
      covers: ["R12.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R12_AC3_DeliveryMergedHelp$", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R12_AC3_DeliveryMergedHelp"
      covers: ["R12.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R11_AC5_OnlyWhatTheRoleMayRun$", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R11_AC5_OnlyWhatTheRoleMayRun"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R12_AC3_Help$", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R12_AC3_Help"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R10_AC6_NoOtherPrompt$", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R10_AC6_NoOtherPrompt"
- [x] 14. Prove `factory delivery merged` end to end with the built binary and `factory close`, and keep the Go tree clean (revision `delivery-merged`)
  - Requirements: `R14.AC1`, `R14.AC2`, `NFR1`, `NFR2`, `NFR3`, `C1`, `C5`
  - Design: Verification Plan ("The end-to-end proof"), Shared files
  - Notes: Add `TestCommands_EndToEnd_DeliveryMerged` in `internal/cli/delivery_test.go` using the `TestClose_EndToEnd_Binary` fixture pattern (design round 0 finding 0.2): build `./cmd/factory` into `t.TempDir()`; create a bare origin repository (`git init --bare -b main`), clone it into an operator checkout with an initial commit pushed to `origin/main`, run `git remote set-head origin main`, and switch checkout to a scratch branch (`operator-work`); create a factory folder with `board/`, `state/`, `team.tsv`, `state/panes.tsv`, `factory.env` (`ROUND="wf-e2e-delivery"`), `PLAN.md`, `RETRO.md` (with an `## Actions` data row), a product folder with `product/factory/` referenced by `state/origin` (`product: <product>\n`), and two worktrees (`wt/app/feat-a` with one feature commit and `wt/app/_integration`); run every child binary call with an isolated environment (`PATH` containing only `git` and `sh`, empty `OTEL_EXPORTER_OTLP_ENDPOINT` and `OTEL_SDK_DISABLED`, `HOME` in `t.TempDir()`, `GIT_CONFIG_GLOBAL`/`GIT_CONFIG_NOSYSTEM=1`, `HERDR_PANE_ID` set to the orchestrator pane or `""`). Drive the binary through `item add A`, `merge request A`, `git merge --no-ff` into `_integration`, and `merge done A`; then push `_integration` `HEAD` (`<mergedHead>`) to bare origin `refs/heads/main` and fetch in the operator checkout so both worktrees are 0 commits ahead of `origin/main` before the first `factory close`. Assert: (1) first `factory close` exits 0 and prints `wt/app/feat-a: stays. In the log its item, A at integrated, is not over`, `wt/app/_integration: stays. The log has 1 item(s) that are not over`, `worktrees of wt/: 2 still needed, 0 not needed and still there, 0 removed`, and no `commit(s) that origin/main does not have`; (2) `factory delivery merged <mergedHead[:7]> --link "https://example.test/pr/1"` exits 0 with empty stderr and stdout `delivered: A\n`; (3) `factory log verify` exits 0, `board/events.jsonl` holds `delivery.merged` with 40-digit `<mergedHead>`, and `board/STATUS.md` shows `A` at `delivered`; (4) second `factory close` exits 0 and prints `wt/app/feat-a: not needed any more`, `wt/app/_integration: not needed any more`, and `worktrees of wt/: 0 still needed, 2 not needed and still there, 0 removed`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_EndToEnd_DeliveryMerged$", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_EndToEnd_DeliveryMerged"
      timeout: 15m
    - command: ["sh", "-c", "out=$(go list -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' ./cmd/factory) || exit 1; bad=$(printf '%s\\n' \"$out\" | grep -v '^github.com/andrearaponi/walden-agentic-factory' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'factory: standard library only'"]
      expect_output: "factory: standard library only"
    - command: ["sh", "-c", "out=$(gofmt -l .) && [ -z \"$out\" ] && go vet ./... && echo 'gofmt and go vet: clean' || { printf '%s\\n' \"$out\"; exit 1; }"]
      expect_output: "gofmt and go vet: clean"
    - command: ["sh", "-c", "hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' .); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"
    - command: ["sh", "-c", "files=$(git ls-files) || exit 1; if printf '%s\\n' \"$files\" | grep -qxE 'factory|scripts/factory|bin/factory|cmd/factory/factory'; then echo 'a built binary is tracked'; exit 1; fi; [ -f go.mod ] || { echo 'no go.mod'; exit 1; }; echo 'no built binary tracked'"]
      expect_output: "no built binary tracked"
- [x] 15. Prove `factory done --step integration` across holder, review-step, commit-history, and round-step checks (revision `done-integration`)
  - Requirements: `R2.AC2`, `R2.AC7`, `R3.AC1`, `R4.AC15`, `NFR3`, `C5`
  - Design: Architecture ("Who may run what", revision `done-integration`), Verification Plan, Testability Matrix (`R2.AC2`, `R2.AC7`, `R3.AC1`, `R4.AC15`), Shared files
  - Notes: Complete `event-log` task 10 (`internal/board/types.go`, `internal/board/check.go`, `internal/board/lists.go`) first; no runtime Go code in `internal/cli` changes for this revision. Add four exact-anchored tests in `internal/cli/items_test.go` (design round 0 finding 0.1), using hand-written expected literals, `f.head(...)` (the test's `git rev-parse`) for 40-digit hashes, and no whole-second waits: (1) `TestCommands_R2_AC2_IntegrationHolder` creates `wt/walden-factory/_integration`, assigns `integration` to `wf-implementer`, asserts `done --step integration` from `pSpec` exits 1 naming `wf-spec` and `next: factory show --step integration` (log bytes unchanged), from `noPane` exits 1 (log bytes unchanged), from `pImpl` exits 0 and appends `step.done` with actor `wf-implementer`, no item, `{"step":"integration"}`, and a second `done --step integration` from `pImpl` exits 1 (log bytes unchanged); (2) `TestCommands_R2_AC7_DoneIntegration` creates item `A` and `wt/walden-factory/_integration`, asserts `done A --step <step>` from `pRev` while holding `round0` (`on: "design"`), `review`, and `delta` each exits 1 naming `factory review submit` and `next: factory review submit` (log bytes unchanged), asserts `done --step integration` from `pImpl` while `wf-implementer` holds `integration` exits 0 appending `step.done` with actor `wf-implementer` and no item, and asserts `done --step integration` from `pRev` while `wf-reviewer` holds `integration` exits 0 appending `step.done` with actor `wf-reviewer` and no item; (3) `TestCommands_R3_AC1_DoneIntegrationCommits` creates item `A` (`dir`) and `wt/walden-factory/_integration` (`integration`), records `older := f.head(integration)`, commits `head` on `integration` and `unmerged` on `dir` (confirming `git cat-file -e` sees `unmerged` in `integration`), assigns `integration` to `wf-implementer`, asserts `done --step integration --commit 0123abc` and `done --step integration --commit <unmerged>` exit 1 naming the commit and `next: factory show --step integration` (log bytes unchanged), asserts `done --step integration --commit <head[:7]>` exits 0 appending `step.done` with no item and 40-digit `<head>`, then re-assigns `integration` to `wf-implementer` and asserts `done --step integration --commit <older[:7]>` exits 0 appending `step.done` with no item and 40-digit `<older>`; (4) `TestCommands_R4_AC15_IntegrationDoneAndReview` creates item `A` and `wt/walden-factory/_integration` (`head := f.head(integration)`), runs `assign --to wf-implementer --step integration` from `pOrch` (`item.assigned` with no item), runs `done --step integration --commit <head[:7]> --text "final verify ok"` from `pImpl` asserting `step.done` with actor `wf-implementer`, no item, `{"step":"integration","commits":{"walden-factory":"<head>"}}`, text `"final verify ok"`, and zero Herdr prompts sent by `done` (`R10.AC6`), asserts an immediate `review submit` (no item, round 1 on `<head>`) from `pRev` is refused because `step.done` closed `integration` (log bytes unchanged), runs a subsequent `assign --to wf-reviewer --step integration` from `pOrch` and `review submit` (no item, round 1 on `<head>`) from `pRev` asserting `review.round` with actor `wf-reviewer` and no item, and asserts `assign A --to wf-tester --step test` and `assign A --to wf-implementer --step integration` from `pOrch` are both refused (`step of the round`, log bytes unchanged).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R2_AC2_IntegrationHolder$", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R2_AC2_IntegrationHolder"
      covers: ["R2.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R2_AC7_DoneIntegration$", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R2_AC7_DoneIntegration"
      covers: ["R2.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R3_AC1_DoneIntegrationCommits$", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R3_AC1_DoneIntegrationCommits"
      covers: ["R3.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R4_AC15_IntegrationDoneAndReview$", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R4_AC15_IntegrationDoneAndReview"
      covers: ["R4.AC15"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R2_AC2_OnlyTheHolderCloses$", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R2_AC2_OnlyTheHolderCloses"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R2_AC7_ReviewStepNeedsARound$", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R2_AC7_ReviewStepNeedsARound"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R3_AC1_CommitsOfAScope$", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R3_AC1_CommitsOfAScope"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R4_AC15_RoundSteps$", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R4_AC15_RoundSteps"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R3_AC2_CommitsOfARound$", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R3_AC2_CommitsOfARound"
    - command: ["sh", "-c", "out=$(gofmt -l internal/cli) && [ -z \"$out\" ] && go vet ./internal/cli && echo 'internal/cli: gofmt and go vet clean' || { printf '%s\\n' \"$out\"; exit 1; }"]
      expect_output: "internal/cli: gofmt and go vet clean"
    - command: ["sh", "-c", "hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' .); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"
    - command: ["sh", "-c", "files=$(git ls-files) || exit 1; if printf '%s\\n' \"$files\" | grep -qxE 'factory|scripts/factory|bin/factory|cmd/factory/factory'; then echo 'a built binary is tracked'; exit 1; fi; [ -f go.mod ] || { echo 'no go.mod'; exit 1; }; echo 'no built binary tracked'"]
      expect_output: "no built binary tracked"
- [x] 16. Support round step `verify` across commit ancestry, `show` usage, `0.6.0` help fixtures, and `orchestrator.md` (revision `final-verify-step`)
  - Requirements: `R2.AC2`, `R2.AC7`, `R3.AC1`, `R4.AC15`, `R4.AC16`, `R10.AC1`, `R11.AC7`, `R11.AC8`, `NFR3`, `C5`
  - Design: Architecture ("Who may run what", "Text, files and commits", "`factory show` and `factory help`", revision `final-verify-step`), Verification Plan, Testability Matrix (`R2.AC2`, `R2.AC7`, `R3.AC1`, `R4.AC15`, `R4.AC16`, `R10.AC1`, `R11.AC7`, `R11.AC8`), Shared files
  - Notes: Complete `event-log` task 12 (`internal/board/types.go`) and `board-views` task 12 (`internal/view/{walk,render}.go`, committed in its own `internal/view/`-only commit) first. Runtime and role edits: (a) in `internal/cli/scope.go#commitOf`, add `const verifyStep = "verify"` and for round steps (`s.item == nil`) with `s.step == verifyStep`, call `git.IsAncestor(w.dir, "HEAD", full)` against `wt/<repo>/_integration` refusing with `"factory: commit %s does not descend from %s"` when `!descends`, while keeping `git.IsAncestor(w.dir, full, "HEAD")` for `integration`, `test`, and `review submit`; (b) in `internal/cli/show.go`, build `show`'s `Usage` as `"show (<item> | --step <" + strings.Join(board.RoundStepNames(), "|") + ">) [--factory <folder>]"` (`<integration|test|verify>`) and add helper `joinOr(names []string) string` formatting `["integration", "test", "verify"]` as `"integration, test or verify"` for `show` (`R11.AC8`) and `internal/cli/items.go#Context.stepScope` (`R4.AC16`); (c) in `internal/cli/testdata/0.6.0/`, update the single `show` usage line from `<integration|test>` to `<integration|test|verify>` in `command-help.txt` and `help-{assistant,implementer,orchestrator,reviewer,spec,tester}.txt` so `TestCommandRegistration_060Contract` stays green; (d) in `assets/factory/roles/orchestrator.md` (round 0 finding 0.1: line 39, not line 40), update line 16 (`` `integration`, `test` and `verify` take no item. ``) and line 39 (`- **Integration, manual test and final verify:** when the assistant asks, \`bin/factory assign --to <agent> --step integration\` (the reviewer), \`--step test\` (the tester) or \`--step verify\` (an implementer).`), staying at 69/80 lines within `tests/lint.sh`. Add eight exact-anchored tests (hand-written literals, `f.head(...)` from test git, `// clock-bound` on any whole-second duration): (1) `TestCommands_R2_AC2_VerifyHolder` in `internal/cli/items_test.go` (non-holder `pSpec` exits 1 with `next: factory show --step verify` and log unchanged; `noPane` exits 1; holder `pImpl` appends `step.done` with no item and `{"step":"verify"}`; second `done` refused); (2) `TestCommands_R2_AC7_DoneVerify` in `internal/cli/items_test.go` (`done --step verify` succeeds for both `wf-implementer` and `wf-reviewer`, while `round0`/`review`/`delta` stay refused naming `factory review submit`); (3) `TestCommands_R3_AC1_VerifyCommits` in `internal/cli/items_test.go` (creates `_integration` with `older` then `head`, unmerged item commit `unmerged`, and a release worktree branched from `head` with descendant commit `release`; verifies `assign`/`paused`/`done` on `--step verify` accept `head` and `release` recording 40-digit SHAs and refuse `0123abc`, `unmerged`, and `older` naming the sha with `next: factory show --step verify`; also verifies `review submit` with no item still refuses `release`); (4) `TestCommands_R4_AC15_VerifyRoundStep` in `internal/cli/items_test.go` (with `integration` open, runs `assign`/`blocked`/`paused`/`done` on `--step verify` with release commit and text, asserts 0 Herdr prompts on `done`, `integration` still open, and `assign A --to wf-implementer --step verify` refused); (5) `TestCommands_R4_AC16_NoItemNamesVerify` in `internal/cli/items_test.go` (wrong calls without item/round step exit 2 naming `integration`, `test`, `verify`); (6) `TestCommands_R10_AC1_VerifyPrompt` in `internal/cli/prompt_test.go` (`assign --to wf-implementer --step verify` prompts `"factory: verify verify is assigned to you by wf-orchestrator. Read it with: factory show --step verify"`); (7) `TestCommands_R11_AC7_ShowVerify` in `internal/cli/views_test.go` (`show --step verify` refuses before first event with `no event yet`, and after events equals `board/step@verify.md` after its first line); (8) `TestCommands_R11_AC8_ShowNamesVerify` in `internal/cli/help_test.go` (wrong `show` calls exit 2 naming `integration`, `test`, `verify`, and `show --help` prints `usage: factory show (<item> | --step <integration|test|verify>)`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R2_AC2_VerifyHolder$", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R2_AC2_VerifyHolder"
      covers: ["R2.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R2_AC7_DoneVerify$", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R2_AC7_DoneVerify"
      covers: ["R2.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R3_AC1_VerifyCommits$", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R3_AC1_VerifyCommits"
      covers: ["R3.AC1", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R4_AC15_VerifyRoundStep$", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R4_AC15_VerifyRoundStep"
      covers: ["R4.AC15"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R4_AC16_NoItemNamesVerify$", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R4_AC16_NoItemNamesVerify"
      covers: ["R4.AC16"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R10_AC1_VerifyPrompt$", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R10_AC1_VerifyPrompt"
      covers: ["R10.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R11_AC7_ShowVerify$", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R11_AC7_ShowVerify"
      covers: ["R11.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommands_R11_AC8_ShowNamesVerify$", "./internal/cli"]
      expect_output: "--- PASS: TestCommands_R11_AC8_ShowNamesVerify"
      covers: ["R11.AC8"]
    - command: ["sh", "-c", "grep -Fq '`integration`, `test` and `verify` take no item.' assets/factory/roles/orchestrator.md && grep -Fq -- '--step verify' assets/factory/roles/orchestrator.md || { echo 'orchestrator.md missing verify round step'; exit 1; }; bash tests/lint.sh && bash tests/formats.test.sh && echo 'orchestrator.md verify, lint and formats clean'"]
      expect_output: "orchestrator.md verify, lint and formats clean"
      covers: ["R4.AC15", "C5"]
      timeout: 10m
    - command: ["sh", "-c", "grep -Fq '<integration|test|verify>' internal/cli/testdata/0.6.0/command-help.txt || { echo 'testdata/0.6.0/command-help.txt missing verify'; exit 1; }; go test -count=1 -v -run '^TestCommandRegistration_060Contract$' ./internal/cli || exit 1; out=$(gofmt -l internal/cli) && [ -z \"$out\" ] && go vet ./internal/cli || { printf '%s\\n' \"$out\"; exit 1; }; hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' internal/cli); rc=$?; [ \"$rc\" -le 1 ] || exit 2; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); [ -z \"$bad\" ] || { printf '%s\\n' \"$bad\"; exit 1; }; echo 'factory-commands verify: 0.6.0 contract, gofmt, go vet and clock-bound clean'"]
      expect_output: "factory-commands verify: 0.6.0 contract, gofmt, go vet and clock-bound clean"
      covers: ["R11.AC8", "C5"]
