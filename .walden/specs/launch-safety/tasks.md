---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-23T22:08:58Z
last_modified: 2026-12-24T06:08:34Z
approved_fingerprint: sha256:fd63549e382e5847d4d503316b9d388831ccf86006039140a066eac8f25c9878
source_design_approved_at: 2026-12-23T20:52:53Z
source_design_fingerprint: sha256:e5e5224ba7f751610590aaac305e35df8e1f205a24f869a98d5857ccf3d87465
---

# Implementation Plan

The approved design holds the rule, the last step, the order between a start and a `close`, the tables of actions and the matrix. Build that. This plan says in which order, what each test must be able to catch, and what a run costs. Where a test is described by a section of the design, that section is the list of its cases. The runs described in the design are evidence on the design only: none of them completes a task.

**Limits of the work.**

1. No new file in the round beyond those of the design, no other lock, protocol, variable, switch or dependency (`C1`, `C2`). The product has no exception and no detection for a test (`C4`).
2. Existing tests change only as `C4` lists: the yes in the set-up of the 157 Go tests and of one shell check, the second round for the contrast of `TestOtelDocs_R7_AC5`, whose set-up `R7_AC6` shares, the yes of `TestObserversPrivacy`, and the teardown of the eleven set-ups. No assertion, expected result, proof command or older specification is edited, and no other test by analogy. Another test that fails, or that can leave a child, is reported, and the operator decides, before it is touched.
3. After a `close` nothing lets a command send more than the choice at the close. Only an operator who opens the round again, and a new start that succeeds, can widen it. `close` still writes `state/closed` by a rename.
4. No live round, no real Core, no installed version and no real collector is used in any task.

**The tree.** Once this plan is approved, this branch takes two inputs by a merge that keeps the history: the integrated tree, and then the reviewed branch of `active-supervision`. The second one holds `herdr-observers`, `factory-health` and the function for a closed round. Tried on copies of the trees only, both merges are without a conflict. All tasks run on that tree, so none waits for another feature.

- *One rule for a closed round.* `round.Closed(factoryDir string, state *board.State) bool` is there, in `internal/round/closed.go`. The gate, the last step and the status all call it. Nothing is moved or written again.
- *When an input changes,* it is merged again, and what rests on it is looked at again: the approvals, the proofs and the reviews. A conflict, or a change that this plan does not fit, stops the work.
- *This feature is integrated last,* after `herdr-observers`, `factory-health` and `active-supervision`. They also change `references/running.md`, `SKILL.md` and `assets/factory/PLAN.md`, in other sections. Task 9 edits those files on this tree and runs the text tests of all of them.

**Helpers.** Three small ones, in `internal/telemetry/telemetrytest`, beside the collector that is there:

- *The synthetic yes.* It does what an operator does. It fills in the untouched line of the template, replaces a line that it wrote before, or adds the line under `## Goal` when the plan has none. Beside any other Telemetry line it fails the test, because two lines are no yes. It takes the address from the caller, who gives a loopback collector.
- *The program of a round.* It builds the command once for each test binary that needs it, links it in as `bin/factory`, and checks what the design says before anything starts: that the file exists, that it is not the running test binary, and that its SHA-256 is the one of the build just made. It ends the children of the test as the next part says.
- *A copy of the source.* The test replaces one passage of one product file, gives the new text to `go build` or `go test -c` with `-overlay`, and writes nothing in the repository. The passage must occur exactly once, and the copy must compile. Otherwise the control itself fails, so that a later change of the code cannot leave a control that changes nothing. A copy counts as caught only when the check reports the difference that the copy was made for. A timeout, a crash or another message is a failure of the control.

**Who owns a child, and how it ends.** A detached service has a session of its own. It outlives the test, the folder of its round and any lock or time limit around the run. So this holds before any test runs that starts a service or a daemon. The steps are those of "The teardown of the eleven set-ups" in the design, in one function of the second helper. The ten Go set-ups and every new test use it.

- *Owner.* The test that starts the child. It registers the function before the start, so that it runs before the folder goes: with `t.Cleanup` where the folder comes from `t.TempDir`, and deferred right after the removal of the folder in `executeOtelRound`.
- *The start first.* A start command that still runs is ended by its handle at once and waited for. Nobody waits for it to finish, and nobody needs the process ID of its child.
- *Candidates.* `pgrep -f` with the escaped path of this round's folder, as passed and as resolved, gives numbers and nothing else. A number from a line, a file or an earlier question is never used for a signal.
- *Before each signal* `pgrep` is asked again, and `ps` for that one process. Three things must agree, each as a whole word and not as a part of one: the program of this round, the operation that the test started (`serve` or `telemetry daemon`), and the folder after `--factory`. Program and folder count as passed or as resolved. So the folder `0010` is not taken for `001`. The command line is compared and never printed. A candidate that does not agree gets no signal, and one that is still there after the limit fails the test with its number.
- *The end.* An interrupt, a limit, a kill of that one process, a limit. The child has ended when `pgrep` names it no longer. A free lock, a file that is gone or a folder that is removed does not show it. A `pgrep` that is missing or cannot answer fails the test, and so does a `ps` without an answer for a process that `pgrep` still names.
- *The fake connector.* The fake `hc connect` of a service names the folder of the fake Core, not that of the round. It ends by itself when its service has ended. The function asks for its path in the same way and waits for its end with a limit. One that is still there is ended after the same check, and the test fails.
- *A held process.* Each wait at a point of the hook has a limit, after which that process ends by itself. A test ends its children before the deadline that `go test` gave it.
- *What the test cannot end.* No teardown runs when `go test` reaches its own limit, when the test binary crashes, or when the run is killed from outside. The output can be empty then, because `go test` and `awk` hold back what they print. So each run that can start a service or a daemon gets a new folder of its own as `TMPDIR`, for that run alone. After every run, a good one too, whoever started it takes the same steps with that folder: the program and the round must lie below it. The folder is removed only when nothing is found there.
- *What a failed run shows.* After a failure the function writes the last part of the logs of the service and the daemon into the output of the test, 64 KB each at most. The output of the run goes to a file outside that `TMPDIR`. After a crash or a kill, the logs are copied from the folder to the same place before it is removed.
- *What closes a task.* Its text gives for each run how many children were found after it, and that none is left. An empty output is not an answer.
- *Existing tests.* The tests that start a detached service or a daemon were read, as text. The eleven set-ups of `C4` are those with a way out that has no teardown, and the inputs of The tree add none. Task 2 begins with the same reading on the merged tree, which runs nothing. One more that is found there is not run and not edited, and is reported to the operator with that way out.

**Where a test runs.** Some existing tests send a signal to a number whose process can have ended already, or let the product do it: `close`, `serve --stop` and `telemetry stop` signal the number that they find in a file. By then the number can belong to another program. No reading finds all such tests for sure, so this plan has no list of them. An existing test counts as unsafe on the machine itself until it is shown to be safe.

- *On the machine itself* only this runs: the new tests of this plan, chosen by name with `-run`, which includes the proofs of the tasks; `gofmt`, `go vet`, `go build` and `tests/lint.sh`; the runs by hand that this plan names; and an existing test that was checked as the next point says, chosen with `-run` by its full name between `^` and `$`.
- *An existing test is checked* when it was read whole, with its helpers, and three questions have a written answer before it runs here for the first time. The text that closes the task repeats the answers. Each holds for every way out, a failure too. Which processes does it start? To which does the test or the product send a signal, and is each a live child of the test, or one that nobody has waited for yet, so that its number is still its own? What ends each child? With one answer missing or in doubt, it does not run here.
- *In a separate Linux place* runs all the rest, unchanged and with its own commands: every other existing test, every run of a whole package, every other script in `tests/`, and every approved proof of another feature. That place has a process space of its own, where a signal cannot reach a process outside of the run. This is shown first, with two harmless programs: the one in the run gets the signal, and the one outside does not. `pgrep` and `ps` must answer there, because the eleven set-ups need them.
- *Who runs it there.* Not the implementer. They hand over a clean commit with the exact commands and names, and go on when the results are back.
- *When.* At the end of task 2, after `TestLaunchSafetyTeardown` has passed, and at the end of tasks 6 and 8: every package that has changed since the hand-over before, the first one counted from task 1, each as a whole, with and without a launch ID, and `tests/verify-factory.test.sh`. Then once more before the feature is ready. Each of these three tasks stays open until its tests have passed there.
- *Not run is no pass.* The text that closes a task before or between the hand-overs names the packages whose existing tests were not run, and says so.
- *What is edited.* In the existing tests nothing but what `C4` lists: the yeses, the second round and the teardown of the eleven set-ups. A signal elsewhere stays as it is, also in `tests/lib.sh`.
- *New tests* do not bring the trait back. When a new test holds the lock of the service or of the daemon itself, and `close` or a stop reads a number from a file, by a command or by a call in process, that number is the one of a child of the test. The test waits for that child only after the last such reading, so nobody else can get the number in the meantime. With a real service its own lock is the reason: the product signals the number only while that lock is held, and a new service first takes away the number that an earlier one left. All other signals go through the function above or a handle.

**Tests.**

- Their names begin with `TestLaunchSafety`. Expected values are written by hand from the criteria. No expected value comes from `Supported`, `Exceeds`, `MaySend`, `SendSettings` or a preview.
- An order is forced with the hook, with a lock that the test holds, or with the fake Core that holds a launch. No test sleeps to get an order. A duration in a test has the mark `// clock-bound` on its line.
- Each new test sets or removes `FACTORY_LAUNCH_ID` and the telemetry variables itself. A check that nothing is sent has beside it the same case with what it lacks, and that one sends.
- A test of a paused loop follows "Passes of a loop" in the design: it waits for the line that names the cause and for the spool to grow, and only then counts requests.
- A case with a collector off the machine runs only in process, with the transport that cannot connect and the stub in place of the service. The built binary gets loopback addresses only.
- The test binary is never the program of a service, also not as a fallback. Older helpers that run it as a child keep both of their guards, the `-test.run` selector and the mark of the child mode, and run unchanged. Before a change of the environment of a child meets them, one such helper is run alone in the separate Linux place, to see that it still ends in its child mode. The copies of task 4 are other test binaries. The test starts them with the named tests of one copy and a time limit, and waits for them.
- A command that a warning prints is never given to a shell. The test compares the printed text with the arguments written in the test. Only when they are equal does it run those written arguments, without a shell, in its own round.
- A case that cannot run where the test runs, such as a file without permission for root, is named in the log. It does not skip the test: a proof here fails on a skipped test.

**Values of 0.10.0.** Tasks 1, 2, 5 and 6 compare with what that version printed or wrote. The command is built once from the source of the tag `v0.10.0`, unpacked in a private folder, runs only in synthetic rounds there, with the fake Core and a loopback collector, and is never installed. The values stand in the tests as data, with the commands that gave them. No test runs that version.

**Before each task is closed,** run what may run on the machine itself (Where a test runs) for the packages that it changes, with and without a launch ID in the environment, and `gofmt -l .` and `go vet` on them. The rest runs at the hand-overs. That is a check of the work and the proof of no task. Every order that a test holds is tried once with the hook left out, to see that the test then fails or says that its barrier was not reached.

**Time and storage.** The implementer measures each proof when its task is done, and writes the time and the largest size of its private folder in the text that closes the task.

- *Time.* `go test` stops a package after ten minutes, whatever the number of its proofs, and a slow machine can take six times as long. So the limit is counted for all tests of a package together: six times the measured time of a new package stays under eight minutes, which is 80 seconds here. A proof that runs its packages one after the other has eight minutes for each of them.
- *`internal/cli`* is already long: 338 seconds on the tree of `active-supervision`, which is the tree of this plan. It gets only tests in process, 10 seconds in all. What runs the compiled command goes to packages of its own below it: `internal/cli/sendtest` for tasks 2, 8 and 9, and `internal/cli/starttest` for tasks 3, 5, 6 and 7. A package over the limit is divided into two beside each other. The proofs name `./internal/cli/...` and `./internal/closing/...`, so a test can move there without a change of this plan. No case is left out to save time.
- *The order check* has five named parts. By the numbers of the design the first set alone could take over four minutes: three pairs of about 37,000 orders, at 30,469 in 76 seconds. Orders that meet again are not carried on, so it can be less. It is measured before its copies are written, and its parts go to as many packages as the limit asks. A part that is over the limit alone is cut by its first step into two packages, under the same name in both. The proofs have the time for that. They count a name once and do not see a missing half, so the text that closes task 4 names the packages, with the number of orders of each.
- *The states around the close* have three named parts. At the rate of the design the 1,404 pairs take 86 seconds with eight processes. So the first closes are in two packages, and the proof runs the packages one after the other.
- *A copy of the source.* Measured on the tree of today, with a warm cache: a changed file of `internal/round` gives a test binary of `internal/closing` in about 1 second, and the command in the same time. The test binary has 14 MB, not the 7 MB that the design estimated, and the command 15 MB. For planning, these measured sizes take the place of that estimate. The build cache can grow by up to 10 MB for each copy.
- *The eight copies of the order check.* Kept together they would take 113 MB. They are built one at a time and removed at once, so they need 14 MB beside the 14 MB of the test itself, up to 80 MB more in the build cache, and the small folder of each order, which goes with its order. Run time of each copy: until its first difference. That is not measured yet.
- *Everything else.* A task has at most one lane for each processor and eight in all, and one round for each lane, with the command linked in. The largest is task 7: the command, the program with the hook, one copy at a time and up to eight rounds, about 60 MB with the test binary, and the rounds with their logs. No task should pass 200 MB without the build cache. One that does stops and is looked at first.

**Before the feature is ready.** These are checks of the whole, and the proof of no task.

- The fourteen features that `C4` names, `herdr-observers` among them, are checked on the last commit with `walden verify <feature> --check`, which writes nothing. That command cannot leave out a proof, so it runs for all fourteen in the separate Linux place and never on the machine itself. Their results stay outside the branch. Only the evidence of this feature belongs in it. In the same place run once `tests/lint.test.sh`, `tests/verify-factory.test.sh` and the guard of the clock marks, the third proof of task 7 of `event-log`. `gofmt -l .`, `go vet ./...` and `tests/lint.sh` run on the machine itself. The end-to-end command is `go test -v -count=1 -timeout 240s -run '^TestLaunchSafetyRound$' ./internal/cli/sendtest`. The whole suite and the race detector run at integration, on the merged tree. On macOS they need an isolation of their own first, which is no part of this plan.
- The manual check of `R4.AC7`, once: the command of 0.10.0, built and run as Values of 0.10.0 says, leaves a service in a synthetic round, and whoever runs the check ends it with the steps of Who owns a child. No service that exists on the machine is touched. The record says what was seen of the old process that the locks of the test do not show.
- The code review reads whether a person understands the texts, and checks that the diff of the existing tests has the set-up and teardown lines that `C4` lists, and nothing else.

**Order.** Tasks 1 and 2 close the ways to send that a person or a worker types; the service follows in task 6 and the export of `close` in task 8. Task 3 closes the starts that nobody agreed to, tasks 4 to 7 what a start stores and when it counts, task 8 the end of the round, task 9 the texts and the whole. The existing tests pass at each hand-over (Where a test runs). Until a start stores a choice (task 5), the tests write the stored choice by hand, in the form that the design gives.

- [x] 1. Read the records, judge a choice, and let `init` write no answer
  - Requirements: `R3.AC6`, `R3.AC12`, `NFR1`, `C1`, `C4`
  - Design: The records and the rule, The stored choice, Init, Verification Plan
  - Add `internal/round/records.go`, `consent.go` and `planyes.go`, with the reading of `state/telemetry-choice/active.json`, and change `internal/setup/round.go`. The records say nothing yet about `state/closed`: task 3 adds that with a call of `round.Closed`, and no answer of tasks 1 and 2 needs it. Nothing calls the rule yet but `init`, which uses the function that says whether a line reads as a yes.
  - `TestLaunchSafetyRule`: a table by hand of the choice, the plan's answer, the recorded lines and the stored parts, with the answers of `Supported`, `Exceeds` and `MaySend` and the record that each refusal names. The stored parts are none, confirmed, before, limit and tentative, one at a time and together, with and without the `round.closed` event, and with a log that cannot be read. A pair that differs only in the source of a setting is the same choice.
  - `TestLaunchSafetyRecords`: every state on disk of The stored choice, every shorter piece of a valid file, an unknown field, text after the object, and an unknown version. The log is opened only when the design says so: the test makes it unreadable and shows the cases in which that changes nothing.
  - `TestLaunchSafetyPlanYes`: each text that `R3.AC6` and the terms name, in process, in the section, outside it, in a comment and in a fence, once and twice, with the ends of line that count as nothing.
  - `TestLaunchSafetyR3AC12`: the compiled `init` over each source of a yes. The Telemetry line has no answer, standard error says so, and every other byte of the plan is the one recorded from 0.10.0. A yes that the operator wrote stays when `init` runs again.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -timeout 240s -run '^TestLaunchSafety(Rule|Records|PlanYes|R3AC12)$' ./internal/round ./internal/setup | awk '{print} /^--- PASS: TestLaunchSafety(Rule|Records|PlanYes|R3AC12) /{if(!seen[$3]++)n++} /--- SKIP/{s++} END{exit !(n==4 && !s)}'"]
      expect_output: "--- PASS: TestLaunchSafetyR3AC12 ("
      timeout: 5m
      covers: ["R3.AC12", "NFR1"]

- [x] 2. Ask the rule before every export and in every worker's command
  - Requirements: `R2.AC1`, `R2.AC2`, `R2.AC6`, `R2.AC7`, `R2.AC8`, `R2.AC9`, `R3.AC10`, `R3.AC11`, `NFR1`, `NFR3`, `C3`, `C4`, `C5`
  - Design: Who reads which settings, How the proofs run (A worker's environment, Passes of a loop, The twin check), Existing proofs
  - `Folder.TelemetrySettings` becomes the one place that gives settings, `telemetry.SendSettings` answers for a command, a pass of a daemon and a worker's command, and `lifecycle.RunLoop` gets its optional field. `telemetry export` and `telemetry daemon` use them. The service keeps its behavior until task 6.
  - The work has this order, and no existing test that starts a service or a daemon runs before the third step is done:
    1. The reading of the existing tests on the merged tree (Who owns a child).
    2. The function, and `TestLaunchSafetyTeardown`, which must pass with harmless programs.
    3. The teardown of the eleven set-ups, as the next point says.
    4. In one commit, the rule and all the yeses of `C4`.
  - *The eleven set-ups.* The function is registered in `executeOtelRound`, `TestServeCLI_R1_AC8_DetachAndStopRealProcess`, `TestServeCLI_R1_AC9_DetachIdempotent`, `TestServeCLI_R1_AC10_DetachDaemonConflict`, `TestClose_R6_AC2_Exit1And2LeaveServeRunning`, `TestTelemetryDaemon_R20_AC2_RealDaemonStartLockPIDAndAppendedEvents`, `TestTelemetryDaemon_R20_AC4_StalePIDOverwritten`, `TestTelemetryDaemon_R20_AC6_RealProcessStopAndLock`, `TestTelemetryDaemon_R20_AC8_StatusReportsRunningAndStoppedReadOnly` and `TestLifecycle_EndToEnd_Binary`, and the same steps in checks 1.4 and 2.1 of `tests/verify-factory.test.sh`. These signals to a bare number go, with the lines of today:
    - `internal/cli/serve_test.go`: 1228, 1275, 1342 and 1439 in `R1_AC8`, with the kill of the number in `watch.pid` at 1343 to 1345, 1479 in `R1_AC9` and 1547 in `R1_AC10`;
    - `internal/cli/close_test.go`: 603;
    - `internal/cli/telemetry_round_test.go`: the deferred kill at 413 to 417;
    - `tests/verify-factory.test.sh`: 273, in check 2.1. The `kill -0` before it and the failure after it stay.

    All else in those clean-ups stays, such as the release of a held request, `serve --stop` and `telemetry stop`. The kill at line 94 of the shell check stays, because it is what check 1.4 tests. The `cleanup` of the verify helper stays as it is, with its own look for survivors. If it finds one, the run stops, and only the check and the reason are reported.
  - *The yeses.* The 157 Go tests of both tables, the shell check 1.6, `TestObserversPrivacy`, and the second round in `executeOtelRound`. Tests of the first table type `telemetry export` or `telemetry daemon` too, or have a worker that exports: 36 of its 60 failed on a prototype that had this rule and not their set-ups. `TestCoreCloseOnlyStopsWatcher` and `TestCoreUpServeHandoff` get exactly what Existing proofs says. No set-up is left for a later task. The round of today stays with telemetry off, with every observation of it, and is not opened or started again.
  - *`TestObserversPrivacy`.* The plan that it writes gets `## Goal`, and its Telemetry line becomes the yes there, with the same collector and the same capture mode. There is no second line, and its checks stay.
  - *Checked once, when a set-up is edited.* Each of these runs an existing test that was changed for the moment. It runs on the machine itself only if that test is checked as Where a test runs says. If not, the change goes with the hand-over as a patch that is not in the branch. The second round alone leaves no `events.jsonl` and no request; without the notification `R7_AC6` fails; without the export, or without the yes, `R7_AC5` fails. `TestSessions_R11_AC6` and `TestTelemetryDaemon_R20_AC9` still fail for their original cause when that cause is taken away. The export of `TestObserversPrivacy`, run once without a valid yes, is refused, and nothing arrives. The steps of the shell check are run once on harmless programs before the script itself runs: one that ends at the interrupt, one that ignores it, and one of another folder, which gets no signal and still runs.
  - `TestLaunchSafetyInstall`: the helper is given the test binary, a missing file and another build. Each time it reports the reason and starts nothing. The helper for the yes has its cases here too: the line of the template, its own line, no line, and another line, which fails.
  - `TestLaunchSafetyTeardown`: the function on a small program that only waits, built for this test, with the operation and the folder in its command line as a service has them. It has an end of its own after a limit. The cases are: a set-up that fails before the start, after it and at a barrier; a child that never publishes; a child whose start was killed or still runs; one that ignores the interrupt; one that ends between `pgrep` and `ps`; a folder behind a link; a folder made and removed as in `executeOtelRound`, with an error in place of a failed test; a connector that ends with its service and one that does not; and the deadline of the test. After each the children are gone, and they went before the folder. The test sees that without the function and without `pgrep`: each program holds a pipe of the test open, and the end of the pipe is the end of the program. The logs are in the output after a failure, and only then. These get no signal and still run at the end of the case, when the test ends them by their handle: a program of another folder that has the same beginning, the same program with another operation, and one whose number stands in an old file. A `pgrep` that is missing, and a `ps` without an answer for a live process, fail and send no signal.
  - `TestLaunchSafetyR2AC1`, `R2AC2`, `R2AC6`, `R2AC7`, `R2AC8` and `R2AC9`: the cases of each acceptance check. The compiled command runs twice in each, with the variables of the server and with every `OTEL_*` name removed. `R2AC9` compares with what 0.10.0 printed and wrote, kept in the test as data with the way it was recorded. `R2AC7` and `R2AC8` have a tentative choice too, and the four cases of a worker's command that "A tentative choice" lists.
  - `TestLaunchSafetyR3AC10`: each state of the records with the four commands, just before and just after a `close` and after a second one, and with a tentative choice and a limit written by hand. Exit, line, requests, capture mode and the bytes of `state/telemetry/`. Consent that is taken out before the `close` and put back after it sends within the choice, and no yes sends beyond it.
  - `TestLaunchSafetyR3AC11`: each edit and its undo under a running daemon, started by the assistant and by a worker.
  - `TestLaunchSafetyTwins`: the twin check, with its count of the twins that send. `TestLaunchSafetyTwinCopy`: the copy that takes the lesser of two choices before it asks whether the active one is supported is caught.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -timeout 240s -run '^TestLaunchSafety(Install|Teardown|Twins|TwinCopy)$' ./internal/telemetry/... | awk '{print} /^--- PASS: TestLaunchSafety(Install|Teardown|Twins|TwinCopy) /{if(!seen[$3]++)n++} /--- SKIP/{s++} END{exit !(n==4 && !s)}'"]
      expect_output: "--- PASS: TestLaunchSafetyTwinCopy ("
      timeout: 5m
      covers: ["R2.AC8", "R3.AC10", "NFR3"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -timeout 480s -run '^TestLaunchSafety(R2AC[126789]|R3AC1[01])$' ./internal/cli/... | awk '{print} /^--- PASS: TestLaunchSafety(R2AC[126789]|R3AC1[01]) /{if(!seen[$3]++)n++} /--- SKIP/{s++} END{exit !(n==8 && !s)}'"]
      expect_output: "--- PASS: TestLaunchSafetyR3AC11 ("
      timeout: 10m
      covers: ["R2.AC1", "R2.AC2", "R2.AC6", "R2.AC7", "R2.AC8", "R2.AC9", "R3.AC10", "R3.AC11", "NFR1", "NFR3"]

- [x] 3. Refuse a start that nobody agreed to, and show the choice in the preview
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R2.AC4`, `R3.AC1`, `R3.AC2`, `R3.AC6`, `R3.AC7`, `NFR1`, `NFR2`, `NFR3`, `C2`, `C3`, `C4`
  - Design: The start gate (checks 1 to 3), The preview, Testability Matrix (G1, G4, G5), Existing proofs
  - `internal/cli/start_gate.go` with its first three checks, for `agents up`, `agents add` and `serve`; the identity that `connect` drops goes to the gate; the preview. The gate calls `round.Closed`, which is in the tree. The set-ups of the existing tests are there since task 2.
  - `TestLaunchSafetyR1AC1`, `R1AC2` and `R1AC3`: with the fake Core, exit, text, requests to Core and the bytes of the round's files. `R1AC3` has the file, the event alone and a folder at `state/closed`, and no request to Core in a refusal.
  - `TestLaunchSafetyR2AC4`: the previews of the acceptance check, with a stored choice that differs and one that cannot be read. Nothing is written and nothing is sent.
  - `TestLaunchSafetyR3AC1`, `R3AC2` and `R3AC6`: each case with the start that it must let through beside it. `up`, `add`, their previews, `serve` and `serve --detach`, compiled, each run once with a choice that the plan does not allow: no launch, no service, no registration, no request.
  - `TestLaunchSafetyR3AC7`: the rounds made from a product, translated and changed as the check says. The case off the machine runs in process, and its count of attempts is zero before and after the yes.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -timeout 480s -run '^TestLaunchSafety(R1AC[123]|R2AC4|R3AC[1267])$' ./internal/cli/... | awk '{print} /^--- PASS: TestLaunchSafety(R1AC[123]|R2AC4|R3AC[1267]) /{if(!seen[$3]++)n++} /--- SKIP/{s++} END{exit !(n==8 && !s)}'"]
      expect_output: "--- PASS: TestLaunchSafetyR3AC7 ("
      timeout: 10m
      covers: ["R1.AC1", "R1.AC2", "R1.AC3", "R2.AC4", "R3.AC1", "R3.AC2", "R3.AC6", "R3.AC7", "NFR1", "NFR2"]

- [x] 4. Store a choice, let it count only after a success, and order it against a `close`
  - Requirements: `R4.AC3`, `R4.AC8`, `NFR1`, `C1`
  - Design: The last step, What each action of a start relies on, Two starts at once, The order between a start and a close, How the proofs run (The order check, One order for each action)
  - One type in `internal/round` with the seven steps, the store, the success, the way back and the start lock. It takes the clock and the pause of its command. The steps around `state/closed` in `internal/closing/close.go`. The hook, with ten points in a start and three in `close`, is empty in the product. No command uses the type yet, so no round changes its behavior but for the files that a `close` takes away.
  - The order check, in the test package `internal/closing/ordertest`, has five parts: `TestLaunchSafetyOrderWidens`, `OrderNarrows` and `OrderSame` for a start and two closes, one for each pair of choices, `OrderEvent` for two starts with the event, and `OrderPair` for two starts and a `close`. The list of what may be sent is the test's own, from `R4.AC8` and the steps: the last start that was ready with no `close` and no event since its **first** admission, and the starts without success. Each part asks for what must not be sent and for what must be sent, and fails when it does not reach what it is for: a wider choice that comes to count, a start that is overtaken, or, with two starts, one that begins again. The one accepted loss, a start that is killed between taking the files and its store, is counted by name.
  - The eight copies of the design, one after the other, in two tests of the same package. `TestLaunchSafetyOrderCopiesFiles` has the four about files: taken before check 4, no reading after they are taken, the temporary file of a `close` left alone, and the files of the starts left alone. `TestLaunchSafetyOrderCopiesChoice` has the four about the choice: no limit, a choice taken out that was only found, the content from the first reading, and a choice taken out by an ordinary store. Each copy is built, runs the part that is made for it until its first difference, and is removed before the next one. The text of the difference that each must report stands in the test.
  - `TestLaunchSafetyActions`, in the same package: the rows of "One order for each action" that run in process. These are the first reading, the comparison, the late success of another start, the store and its content, and the success against a whole `close`, one that is cut off, the event and a later start. The control of each row is the same order without the other command.
  - `TestLaunchSafetyCloseSteps`, in `internal/closing`: a folder at `state/closed`, a `state/` that cannot be written, a listing that fails, a file that is gone between listing and removal, the limit of 100 rounds, and a `close` stopped at each of its points. The bytes and the rename of `state/closed` are those of today, and a second `close` writes it anew.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -timeout 240s -run '^TestLaunchSafety(Actions|CloseSteps)$' ./internal/closing/... | awk '{print} /^--- PASS: TestLaunchSafety(Actions|CloseSteps) /{if(!seen[$3]++)n++} /--- SKIP/{s++} END{exit !(n==2 && !s)}'"]
      expect_output: "--- PASS: TestLaunchSafetyActions ("
      timeout: 5m
      covers: ["R4.AC3", "R4.AC8"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -p 1 -timeout 480s -run '^TestLaunchSafetyOrder(Widens|Narrows|Same)$' ./internal/closing/... | awk '{print} /^--- PASS: TestLaunchSafetyOrder(Widens|Narrows|Same) /{if(!seen[$3]++)n++} /--- SKIP/{s++} END{exit !(n==3 && !s)}'"]
      expect_output: "--- PASS: TestLaunchSafetyOrderWidens ("
      timeout: 50m
      covers: ["R4.AC8", "NFR1"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -p 1 -timeout 480s -run '^TestLaunchSafetyOrder(Event|Pair)$' ./internal/closing/... | awk '{print} /^--- PASS: TestLaunchSafetyOrder(Event|Pair) /{if(!seen[$3]++)n++} /--- SKIP/{s++} END{exit !(n==2 && !s)}'"]
      expect_output: "--- PASS: TestLaunchSafetyOrderEvent ("
      timeout: 35m
      covers: ["R4.AC3", "R4.AC8", "NFR1"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -p 1 -timeout 480s -run '^TestLaunchSafetyOrderCopies(Files|Choice)$' ./internal/closing/... | awk '{print} /^--- PASS: TestLaunchSafetyOrderCopies(Files|Choice) /{if(!seen[$3]++)n++} /--- SKIP/{s++} END{exit !(n==2 && !s)}'"]
      expect_output: "--- PASS: TestLaunchSafetyOrderCopiesFiles ("
      timeout: 35m
      covers: ["R4.AC3", "R4.AC8"]

- [x] 5. Start and add workers under the active choice
  - Requirements: `R1.AC3`, `R1.AC5`, `R4.AC1`, `R4.AC4`, `R4.AC5`, `NFR2`, `C2`, `C4`
  - Design: The start gate (check 4), The last step, Two starts at once, Failure Modes And Tradeoffs
  - `internal/agents` makes the last step on every path that launches a worker, lets go of the lock after its last launch, and records the success when the first worker is ready. Check 4 of the gate compares with the stored choice. An `up` or `add` that was overtaken finishes with exit 0 and its message, and an overtaken `up` starts no service. A start without a gate goes on as The last step says, so the approved proof of `factory-herdr-core#R6.AC5` stays as it is.
  - `TestLaunchSafetyR1AC3Orders`: `add` between the gate and its admission, where a `close` makes it refuse and launch nothing; and `add` held by the fake Core at `terminal.run`, where it finishes with one launch and adds nothing to the choice.
  - `TestLaunchSafetyR1AC5`: a worker whose terminal ended is replaced with one launch request and no question.
  - `TestLaunchSafetyR4AC1`: the cases of its row in the matrix that need no service. The bytes of the stored choice are compared after each refusal and each rejected launch, with none, a narrower and a wider one stored before. The cases beside a service are in task 7.
  - `TestLaunchSafetyR4AC4` and `R4AC5`: damage, no permission and a write that fails, each with the file named, no launch and the earlier bytes; and the registrations recorded from 0.10.0, with one warning and the choice stored.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -timeout 240s -run '^TestLaunchSafety(R1AC3Orders|R1AC5|R4AC[145])$' ./internal/cli/... | awk '{print} /^--- PASS: TestLaunchSafety(R1AC3Orders|R1AC5|R4AC[145]) /{if(!seen[$3]++)n++} /--- SKIP/{s++} END{exit !(n==5 && !s)}'"]
      expect_output: "--- PASS: TestLaunchSafetyR4AC5 ("
      timeout: 5m
      covers: ["R1.AC3", "R1.AC5", "R4.AC1", "R4.AC4", "R4.AC5", "NFR2"]

- [x] 6. Start the service under the active choice, and pause it without one
  - Requirements: `R1.AC4`, `R2.AC3`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R3.AC9`, `R4.AC2`, `R4.AC4`, `R4.AC7`, `NFR1`, `NFR2`, `C4`
  - Design: The last step, Who reads which settings (the service), Two starts at once, How the proofs run (The program that a test starts as a service, A lock that is taken for a moment, A round without `state/`)
  - `serve`, detached, as the child and in the foreground: the order of the steps, the process ID after the last look, the refusals that count only when no service runs, and the pass that asks `SendSettings` and writes its cause in `state/serve.log`. `up` starts its service only after its own recorded success. The service takes its lock and publishes its process ID in two steps, with its last look in between. `serve.AcquireLock` is these same two steps, one right after the other: approved proofs of `factory-serve` call it and read the file at once, and so they go on testing the code that the service runs. The program under `testdata` of `internal/cli/starttest` sets the hook for parent and child.
  - `TestLaunchSafetyLooks`, in `internal/serve`: a lock that the test holds is let go at each pause, and through none of them, for check 4, the last step, the lock of the service and the look after the child has ended. Each number of looks is a case with one result.
  - `TestLaunchSafetyDaemonLook`, in `internal/serve`: the second look at the service. The test holds the lock of the daemon, and at a pause of that look takes `state/serve.lock`, as a service that gets ready at that moment does. Expected: `serve: already running` and exit 0. With the daemon's lock held and no service at the second look, `serve --detach` exits 1 and names the daemon. `TestLaunchSafetyDaemonLookCopy`: the copy without the second look names the daemon in the first case and is caught.
  - In `internal/cli/starttest`, on the compiled commands: `TestLaunchSafetyR1AC4`, `R2AC3`, `R3AC3`, `R3AC4`, `R3AC5`, `R3AC9`, `R4AC2`, `R4AC4Serve` and `R4AC7`, each with the cases of its row in the matrix. `R1AC4` has the row "The gate has passed" for `serve`: a `close` writes its file between the gate and the admission, and `serve`, detached and in the foreground, is refused and starts nothing. `R4AC2` has the same choice beside its own service with telemetry on, through `serve --detach`, `up`, the foreground, and after a start that was killed. `R4AC7` holds both locks and writes the files of the process IDs as 0.10.0 does. No test runs that version.
  - `TestLaunchSafetyOneCollector`, there too: with the set-up of `TestCoreCloseOnlyStopsWatcher`, the first start, the stored choice and the requests of the service name one collector. A second one, named by an earlier line, receives nothing.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -timeout 240s -run '^TestLaunchSafety(Looks|DaemonLook|DaemonLookCopy)$' ./internal/serve | awk '{print} /^--- PASS: TestLaunchSafety(Looks|DaemonLook|DaemonLookCopy) /{if(!seen[$3]++)n++} /--- SKIP/{s++} END{exit !(n==3 && !s)}'"]
      expect_output: "--- PASS: TestLaunchSafetyDaemonLookCopy ("
      timeout: 5m
      covers: ["R4.AC2"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -timeout 480s -run '^TestLaunchSafety(R1AC4|R2AC3|R3AC[3459]|R4AC2|R4AC4Serve|R4AC7|OneCollector)$' ./internal/cli/... | awk '{print} /^--- PASS: TestLaunchSafety(R1AC4|R2AC3|R3AC[3459]|R4AC2|R4AC4Serve|R4AC7|OneCollector) /{if(!seen[$3]++)n++} /--- SKIP/{s++} END{exit !(n==10 && !s)}'"]
      expect_output: "--- PASS: TestLaunchSafetyR4AC7 ("
      timeout: 10m
      covers: ["R1.AC4", "R2.AC3", "R3.AC3", "R3.AC4", "R3.AC5", "R3.AC9", "R4.AC2", "R4.AC4", "R4.AC7", "NFR1", "NFR2"]

- [x] 7. Show on the compiled commands that a start without success adds nothing
  - Requirements: `R1.AC3`, `R1.AC4`, `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC8`, `NFR1`
  - Design: One order for each action, The same on the compiled commands, What the two checks in process do not see, Negative controls (all in How the proofs run)
  - Tests only, in `internal/cli/starttest`. A defect that they find is repaired in the task that it belongs to, and the proof of that task runs again.
  - `TestLaunchSafetyActionsCompiled`: the rows of "One order for each action" that the design gives to the compiled commands, and the group beside a service with telemetry on. In the row of the choice taken out, `metadata` sends only when the start that failed was at `metadata`. After one with telemetry off nothing may send, at `metadata` or at `full`, until a new start succeeds.
  - `TestLaunchSafetyTentative`: a start held after its store, in its child, before its success and in Core at its first launch, with every sender at both capture modes. Then it fails, succeeds or is killed.
  - `TestLaunchSafetySameChoice`: a second start with the same choice, and two starts without success one after the other, with the case that has no earlier choice and its contrast.
  - `TestLaunchSafetyR4AC3`: `up` against `serve --detach` in both orders at each held point, pairs that are held and released together, a stop and then another choice, and `state/serve.lock` that cannot be opened. The cases of `R4.AC1` beside a service are here.
  - `TestLaunchSafetyR4AC8`: the list under "The same on the compiled commands". For each order the check observes first, with no export typed, that new records are in the spool, that the collector gets nothing and that no service holds its lock. Then it types the exports, in the open round and after the next `close`. A start that began before a `close` stays overtaken after the opening, also when it has begun again. A narrower start that was overtaken and then failed still takes away. A start that succeeded before the `close` still sends after it. The contrast stops what is left, starts again at `full`, and a new record arrives once.
  - `TestLaunchSafetyStartCopies`: four copies are caught, and each passes a case that it does not break. They are the start that keeps its shared lock while it asks for the exclusive one, the senders that look only at the new choice, the failed start that always takes the choice out, and the service that records the success itself.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -timeout 480s -run '^TestLaunchSafety(ActionsCompiled|Tentative|SameChoice|R4AC3)$' ./internal/cli/... | awk '{print} /^--- PASS: TestLaunchSafety(ActionsCompiled|Tentative|SameChoice|R4AC3) /{if(!seen[$3]++)n++} /--- SKIP/{s++} END{exit !(n==4 && !s)}'"]
      expect_output: "--- PASS: TestLaunchSafetyR4AC3 ("
      timeout: 10m
      covers: ["R1.AC3", "R1.AC4", "R4.AC1", "R4.AC2", "R4.AC3", "R4.AC8"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -timeout 480s -run '^TestLaunchSafetyR4AC8$' ./internal/cli/... | awk '{print} /^--- PASS: TestLaunchSafetyR4AC8 /{if(!seen[$3]++)n++} /--- SKIP/{s++} END{exit !(n==1 && !s)}'"]
      expect_output: "--- PASS: TestLaunchSafetyR4AC8 ("
      timeout: 10m
      covers: ["R4.AC8", "NFR1"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -timeout 480s -run '^TestLaunchSafetyStartCopies$' ./internal/cli/... | awk '{print} /^--- PASS: TestLaunchSafetyStartCopies /{if(!seen[$3]++)n++} /--- SKIP/{s++} END{exit !(n==1 && !s)}'"]
      expect_output: "--- PASS: TestLaunchSafetyStartCopies ("
      timeout: 10m
      covers: ["R4.AC2", "R4.AC3", "R4.AC8"]

- [x] 8. Give `close` the answer of the command, and hold every way to send
  - Requirements: `R2.AC5`, `R3.AC10`, `R3.AC13`, `R4.AC6`, `NFR1`, `NFR2`, `C5`
  - Design: Close, The states around the close, Testability Matrix (G7, G8)
  - `closeTelemetry` asks `SendSettings` for the sender that it is about to run, and prints one of the three warnings.
  - The states around the close, 1,404 pairs, below `internal/closing/statetest`. `TestLaunchSafetyStatesLow` has the first closes with no stored choice, off and `metadata`, and `StatesHigh` those with `full`, another collector and a damaged choice, 648 each and each in a package of its own. `StatesSecond` has the 36 second closes, and each again with a yes and with no `PLAN.md` at the first close. Each pair is two runs of the binary, and the expected letter stands in the test as text. A warning that names a command is done as it asks, with the arguments written in the test. One process for each processor, eight at most. `TestLaunchSafetyStatesCopy`: the copy in which `close` has one more condition of its own is caught, for the first and for the second closes.
  - `TestLaunchSafetyR4AC6`: the named cases of the design and of the acceptance check, up to the round that is opened again and started, whose collector has each record once. After the third warning, the lines and any yes leave the command refused.
  - `TestLaunchSafetyR2AC5`: the markers in the headers, in the endpoint and in the plan's line appear in no launch request, stored file, preview, refusal, warning or log, in a success, in each refusal and in each warning.
  - `TestLaunchSafetyR3AC13`: the places that send and the callers of the four start functions, with the file and the number of each written in the test. It reads the source as text and builds nothing. It also reads copies with a caller added in each of those places, and each is found.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -timeout 240s -run '^TestLaunchSafety(R2AC5|R3AC13|R4AC6)$' ./internal/cli/... | awk '{print} /^--- PASS: TestLaunchSafety(R2AC5|R3AC13|R4AC6) /{if(!seen[$3]++)n++} /--- SKIP/{s++} END{exit !(n==3 && !s)}'"]
      expect_output: "--- PASS: TestLaunchSafetyR4AC6 ("
      timeout: 5m
      covers: ["R2.AC5", "R3.AC13", "R4.AC6", "NFR2"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -p 1 -timeout 480s -run '^TestLaunchSafetyStates(Low|High|Second)$' ./internal/closing/... | awk '{print} /^--- PASS: TestLaunchSafetyStates(Low|High|Second) /{if(!seen[$3]++)n++} /--- SKIP/{s++} END{exit !(n==3 && !s)}'"]
      expect_output: "--- PASS: TestLaunchSafetyStatesLow ("
      timeout: 25m
      covers: ["R3.AC10", "R4.AC6", "NFR1"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -timeout 240s -run '^TestLaunchSafetyStatesCopy$' ./internal/closing/... | awk '{print} /^--- PASS: TestLaunchSafetyStatesCopy /{if(!seen[$3]++)n++} /--- SKIP/{s++} END{exit !(n==1 && !s)}'"]
      expect_output: "--- PASS: TestLaunchSafetyStatesCopy ("
      timeout: 5m
      covers: ["R4.AC6"]

- [ ] 9. Say it in the documents, and drive one round from the interview's answer to its close
  - Requirements: `R5.AC1`, `R5.AC2`, `R3.AC10`, `R4.AC3`, `R4.AC6`, `NFR2`, `C4`
  - Design: Documents and templates, Requirement Coverage
  - The files of Documents and templates, the recipes of the verify skill of this repository that start telemetry, and `CHANGELOG.md`. The rule never to restart a closed round stays word for word where it stands.
  - The running guide gives the way to send more after a `close` as something that only the operator asks for, and never as a recovery. Its steps are, in this order: stop the workers and the service that are left, where the command can do that in a closed round; remove `state/closed`; stop what could not be stopped before; start again with the wider choice, and wait until that start has succeeded.
  - `TestLaunchSafetyR5AC1`, in `internal/setup`: for each document, the statements of the acceptance check, written in the test and looked for in the section where they belong. The old statements that an endpoint alone is enough are gone. A copy of a text without one statement fails, for each statement.
  - `TestLaunchSafetyR5AC2`, in `internal/cli/sendtest`: the templates, then two rounds that follow them to the letter, one with a yes and one with off. The service and the requests are what the answer says.
  - `TestLaunchSafetyRound`, in `internal/cli/sendtest`, is the end-to-end test. One round of the compiled command, with the fake Core and a loopback collector: the preview without an answer, the yes and its lines, `up`, a worker's notification that arrives, a worker that is lost and replaced, `serve --detach` from a shell with another choice that is refused, `close`, an export that sends within the choice, a yes to more that stays refused, the opening by the operator, and a new start after which the export sends once.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -timeout 240s -run '^TestLaunchSafetyR5AC[12]$' ./internal/setup ./internal/cli/... | awk '{print} /^--- PASS: TestLaunchSafetyR5AC[12] /{if(!seen[$3]++)n++} /--- SKIP/{s++} END{exit !(n==2 && !s)}'"]
      expect_output: "--- PASS: TestLaunchSafetyR5AC2 ("
      timeout: 5m
      covers: ["R5.AC1", "R5.AC2"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -timeout 240s -run '^TestLaunchSafetyRound$' ./internal/cli/... | awk '{print} /^--- PASS: TestLaunchSafetyRound /{if(!seen[$3]++)n++} /--- SKIP/{s++} END{exit !(n==1 && !s)}'"]
      expect_output: "--- PASS: TestLaunchSafetyRound ("
      timeout: 5m
      covers: ["R3.AC10", "R4.AC3", "R4.AC6"]
