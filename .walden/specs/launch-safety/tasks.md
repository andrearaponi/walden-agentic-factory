---
walden_schema_version: v1alpha1
status: in-review
approved_at: 
last_modified: 2026-12-23T16:39:05Z
approved_fingerprint: 
source_design_approved_at: 
source_design_fingerprint: 
---

# Implementation Plan

The approved design holds the rule, the last step, the order between a start and a `close`, the tables of actions and the matrix. Build that. This plan says in which order, what each test must be able to catch, and what a run costs. Where a test is described by a section of the design, that section is the list of its cases. The runs described in the design are evidence on the design only: none of them completes a task.

**Limits of the work.**

1. No new file in the round beyond those of the design, no other lock, protocol, variable, switch or dependency (`C1`, `C2`). The product has no exception and no detection for a test (`C4`).
2. Existing tests change only as `C4` lists: set-up lines in the 157 Go tests and in one shell check, and the second round for the contrast of `TestOtelDocs_R7_AC5`, whose set-up `R7_AC6` shares. No assertion, expected result, proof command or older specification is edited. Another test that fails is reported, and the operator decides, before it is touched. What the two questions in The tree ask for is not in `C4`, and waits.
3. After a `close` nothing lets a command send more than the choice at the close. Only an operator who opens the round again, and a new start that succeeds, can widen it. `close` still writes `state/closed` by a rename.
4. No live round, no real Core, no installed version and no real collector is used in any task.

**The tree.** This branch first takes the integrated tree of the features that the design calls integrated.

- `herdr-observers` is merged before this feature. It changes files that tasks 3, 4, 5 and 6 need: `internal/agents/core_plan.go`, `internal/agents/core_start.go`, `internal/cli/agents.go`, `internal/serve`, `internal/closing/core.go`, `internal/status/core.go` and `internal/status/status.go`. The tasks run in their order, and each waits for the one before. So tasks 1 and 2 can be done before `herdr-observers` is in the tree, and tasks 3 to 9 wait for it.
- The test for a closed round is already moved on the branch of `active-supervision`: `round.Closed(factoryDir string, state *board.State) bool`, in `internal/round/closed.go`, in a commit that does nothing else and changes `internal/status/pending.go` and `internal/status/status.go`. Task 3 is its first caller and takes that commit as it is, unless the tree has it already. It applies without a conflict once `herdr-observers` is in, and not before. There is no second version of the rule: the gate, the last step and the status all call this function.
- **Two answers of the operator are awaited.** Neither is assumed here, and no test is edited for them before they are given. An answer goes into this text only before the plan is approved. One that comes later stands in the record of the work and changes nothing here, because a changed line would take the approval away from every task. An answer that asks for other work than the tasks describe is a revision of this plan.
  1. *`TestObserversPrivacy`*, an approved proof of `herdr-observers`, is in no table of `C4`. It starts a service and exports without a yes, and writes a Telemetry line of its own, so it fails under the rule. A yes beside that line does not help, because two lines are no yes. The question is whether its set-up may write that line as the synthetic yes. What waits: the tree that has both the rule and `herdr-observers`. That is task 3, or task 2 if `herdr-observers` is merged before it.
  2. *The teardown of eleven existing set-ups.* Each starts a service or a daemon, and has a way out on which nothing ends it. The question is whether each may get a teardown for what it starts, and nothing else. Until a yes, none of them is edited or run.
     - `executeOtelRound`, in `internal/cli/telemetry_round_test.go`, and with it every `TestOtelDocs_` test that uses this round.
     - In `internal/cli/serve_test.go`: `TestServeCLI_R1_AC8_DetachAndStopRealProcess`, `TestServeCLI_R1_AC9_DetachIdempotent` and `TestServeCLI_R1_AC10_DetachDaemonConflict`.
     - In `internal/cli/close_test.go`: `TestClose_R6_AC2_Exit1And2LeaveServeRunning`.
     - In `internal/cli/telemetry_daemon_test.go`: `TestTelemetryDaemon_R20_AC2_RealDaemonStartLockPIDAndAppendedEvents`, `TestTelemetryDaemon_R20_AC4_StalePIDOverwritten`, `TestTelemetryDaemon_R20_AC6_RealProcessStopAndLock`, `TestTelemetryDaemon_R20_AC8_StatusReportsRunningAndStoppedReadOnly` and `TestLifecycle_EndToEnd_Binary`.
     - `tests/verify-factory.test.sh`, after each of its two `agents up`.

     What waits: task 2, which edits the set-up of most of them, and the tasks after it. Only task 1 can be done before this answer. After a yes, the teardowns are the first change of task 2, before any of these is run.
- `active-supervision` and `factory-health` also change `references/running.md`, and the first one `SKILL.md` and `assets/factory/PLAN.md`, in other sections. Task 9 edits those files on the tree of that moment. Whoever is merged second resolves the text and runs the text tests of both.

**Helpers.** Three small ones, in `internal/telemetry/telemetrytest`, beside the collector that is there:

- *The synthetic yes.* It does what an operator does. It fills in the untouched line of the template, replaces a line that it wrote before, or adds the line under `## Goal` when the plan has none. Beside any other Telemetry line it fails the test, because two lines are no yes. It takes the address from the caller, who gives a loopback collector.
- *The program of a round.* It builds the command once for each test binary that needs it, links it in as `bin/factory`, and checks what the design says before anything starts: that the file exists, that it is not the running test binary, and that its SHA-256 is the one of the build just made. It owns the children of the test as the next part says.
- *A copy of the source.* The test replaces one passage of one product file, gives the new text to `go build` or `go test -c` with `-overlay`, and writes nothing in the repository. The passage must occur exactly once, and the copy must compile. Otherwise the control itself fails, so that a later change of the code cannot leave a control that changes nothing. A copy counts as caught only when the check reports the difference that the copy was made for. A timeout, a crash or another message is a failure of the control.

**Who owns a child, and how it ends.** A detached service has a session of its own. It outlives the test, the folder of its round and any lock or time limit around the run. So this holds before any test runs that starts a service or a daemon.

- *Owner.* The test that starts it. A child in the foreground is known by its handle. A detached one is known by the process ID that its start printed, or, when the start printed none, by `state/serve.pid` or `state/telemetry/daemon.pid` of the test's own round, and only while the lock beside that file is held. The test writes the process ID and the path of the program in its log at once.
- *A child without a published process ID.* A service has none between its lock and its last look. So the program with the hook gives its own process ID together with the sign that it has reached a point, in a file beside the round and not in it. Each wait at a point has a limit, after which that process ends. Between two points a child can still be unnamed. So a teardown first lets go of what it holds and waits, with a limit, for the start to end by itself: by then the start has published its child or ended it. A test kills a start only before it has a child, or when the process ID of the child is known.
- *Registered first.* The teardown is registered before the start, and after the removal of the folder is registered, so it runs before the folder goes. It therefore covers a start that fails, a set-up that fails later, and a barrier that is never reached.
- *The end.* An interrupt, a wait with a limit, then a kill of that one process, and a wait until it is gone and its lock is free. A child that is still there fails the test. The test never searches by name, never signals a group that it did not make, and lists no processes.
- *A time limit.* When `go test` reaches its own limit, no teardown runs. So every wait has a limit, and a test ends its children before the deadline that `go test` gave it.
- *A test binary that is killed from outside* can end nothing, and its log can be empty, because `go test` and `awk` hold back what they print. So whoever ran it takes the process IDs from `state/serve.pid`, `state/telemetry/daemon.pid` and the signs of the hook, in the private folder of that run. They look once the longest wait of the hook is over, when a child that was between two points has published or ended. They check that each process is still the program in that folder, and end those and no other. The text that closes a task says how many children each run had, where their process IDs were read, and that each is gone. An empty log is not an answer.
- *Existing tests.* The tests that start a detached service or a daemon were read, as text. Those with a way out that has no teardown are listed in The tree. Task 2 begins with the same reading on its own tree, which runs nothing. One more that is found there is not run and not edited, and is reported to the operator with that way out.

**Tests.**

- Their names begin with `TestLaunchSafety`. Expected values are written by hand from the criteria. No expected value comes from `Supported`, `Exceeds`, `MaySend`, `SendSettings` or a preview.
- An order is forced with the hook, with a lock that the test holds, or with the fake Core that holds a launch. No test sleeps to get an order. A duration in a test has the mark `// clock-bound` on its line.
- Each new test sets or removes `FACTORY_LAUNCH_ID` and the telemetry variables itself. A check that nothing is sent has beside it the same case with what it lacks, and that one sends.
- A test of a paused loop follows "Passes of a loop" in the design: it waits for the line that names the cause and for the spool to grow, and only then counts requests.
- A case with a collector off the machine runs only in process, with the transport that cannot connect and the stub in place of the service. The built binary gets loopback addresses only.
- The test binary is never the program of a service, also not as a fallback. The copies of task 4 are other test binaries. The test starts them with the named tests of one copy and a time limit, and waits for them.
- A command that a warning prints is never given to a shell. The test compares the printed text with the arguments written in the test. Only when they are equal does it run those written arguments, without a shell, in its own round.
- A case that cannot run where the test runs, such as a file without permission for root, is named in the log. It does not skip the test: a proof here fails on a skipped test.

**Values of 0.10.0.** Tasks 1, 2, 5 and 6 compare with what that version printed or wrote. The command is built once from the source of the tag `v0.10.0`, unpacked in a private folder, runs only in synthetic rounds there, with the fake Core and a loopback collector, and is never installed. The values stand in the tests as data, with the commands that gave them. No test runs that version.

**Before each task is closed,** run the existing tests of the packages that it changes, with and without a launch ID in the environment, and `gofmt -l .` and `go vet` on them. In task 2 also `tests/verify-factory.test.sh`, whose set-up changes there. Tests that wait for an answer, or whose teardown has a way out that is not covered, are left out and named. That is a check of the work and the proof of no task. Every order that a test holds is tried once with the hook left out, to see that the test then fails or says that its barrier was not reached.

**Time and storage.** The implementer measures each proof when its task is done, and writes the time and the largest size of its private folder in the text that closes the task.

- *Time.* `go test` stops a package after ten minutes, whatever the number of its proofs, and a slow machine can take six times as long. So the limit is counted for all tests of a package together: six times the measured time of a new package stays under eight minutes, which is 80 seconds here. A proof that runs its packages one after the other has eight minutes for each of them.
- *`internal/cli`* is already long: 338 seconds on the tree of `active-supervision`. It gets only tests in process, 10 seconds in all. What runs the compiled command goes to packages of its own below it: `internal/cli/sendtest` for tasks 2, 8 and 9, and `internal/cli/starttest` for tasks 3, 5, 6 and 7. A package over the limit is divided into two beside each other. The proofs name `./internal/cli/...` and `./internal/closing/...`, so a test can move there without a change of this plan. No case is left out to save time.
- *The order check* has five named parts. By the numbers of the design the first set alone could take over four minutes: three pairs of about 37,000 orders, at 30,469 in 76 seconds. Orders that meet again are not carried on, so it can be less. It is measured before its copies are written, and its parts go to as many packages as the limit asks. A part that is over the limit alone is cut by its first step into two packages, under the same name in both. The proofs have the time for that. They count a name once and do not see a missing half, so the text that closes task 4 names the packages, with the number of orders of each.
- *The states around the close* have three named parts. At the rate of the design the 1,404 pairs take 86 seconds with eight processes. So the first closes are in two packages, and the proof runs the packages one after the other.
- *A copy of the source.* Measured on the tree of today, with a warm cache: a changed file of `internal/round` gives a test binary of `internal/closing` in about 1 second, and the command in the same time. The test binary has 14 MB, not the 7 MB that the design estimated, and the command 15 MB. For planning, these measured sizes take the place of that estimate. The build cache can grow by up to 10 MB for each copy.
- *The eight copies of the order check.* Kept together they would take 113 MB. They are built one at a time and removed at once, so they need 14 MB beside the 14 MB of the test itself, up to 80 MB more in the build cache, and the small folder of each order, which goes with its order. Run time of each copy: until its first difference. That is not measured yet.
- *Everything else.* A task has at most one lane for each processor and eight in all, and one round for each lane, with the command linked in. The largest is task 7: the command, the program with the hook, one copy at a time and up to eight rounds, about 60 MB with the test binary, and the rounds with their logs. No task should pass 200 MB without the build cache. One that does stops and is looked at first.

**Before the feature is ready.** These are checks of the whole, and the proof of no task.

- The thirteen features that `C4` names are verified again, and `gofmt -l .`, `go vet ./...`, `tests/lint.sh`, `tests/lint.test.sh`, `tests/verify-factory.test.sh` and the guard of the clock marks, the third proof of task 7 of `event-log`, are run once. The end-to-end command is `go test -v -count=1 -timeout 240s -run '^TestLaunchSafetyRound$' ./internal/cli/sendtest`. The whole suite, the race detector and Linux run at integration, on the merged tree.
- The manual check of `R4.AC7`, once: the command of 0.10.0, built and run as Values of 0.10.0 says, leaves a service in a synthetic round, and whoever runs the check ends it as Who owns a child says. No service that exists on the machine is touched. The record says what was seen of the old process that the locks of the test do not show.
- The code review reads whether a person understands the texts, and checks that the diff of the existing tests has set-up lines only, and what an answer of the operator allowed.

**Order.** Tasks 1 and 2 close the ways to send that a person or a worker types; the service follows in task 6 and the export of `close` in task 8. Task 3 closes the starts that nobody agreed to, tasks 4 to 7 what a start stores and when it counts, task 8 the end of the round, task 9 the texts and the whole. After each task the existing tests pass. Until a start stores a choice (task 5), the tests write the stored choice by hand, in the form that the design gives.

- [ ] 1. Read the records, judge a choice, and let `init` write no answer
  - Requirements: `R3.AC6`, `R3.AC12`, `NFR1`, `C1`, `C4`
  - Design: The records and the rule, The stored choice, Init, Verification Plan
  - Add `internal/round/records.go`, `consent.go` and `planyes.go`, with the reading of `state/telemetry-choice/active.json`, and change `internal/setup/round.go`. The records say nothing yet about `state/closed`: task 3 adds that with `round.Closed`, and no answer of tasks 1 and 2 needs it. Nothing calls the rule yet but `init`, which uses the function that says whether a line reads as a yes.
  - `TestLaunchSafetyRule`: a table by hand of the choice, the plan's answer, the recorded lines and the stored parts, with the answers of `Supported`, `Exceeds` and `MaySend` and the record that each refusal names. The stored parts are none, confirmed, before, limit and tentative, one at a time and together, with and without the `round.closed` event, and with a log that cannot be read. A pair that differs only in the source of a setting is the same choice.
  - `TestLaunchSafetyRecords`: every state on disk of The stored choice, every shorter piece of a valid file, an unknown field, text after the object, and an unknown version. The log is opened only when the design says so: the test makes it unreadable and shows the cases in which that changes nothing.
  - `TestLaunchSafetyPlanYes`: each text that `R3.AC6` and the terms name, in process, in the section, outside it, in a comment and in a fence, once and twice, with the ends of line that count as nothing.
  - `TestLaunchSafetyR3AC12`: the compiled `init` over each source of a yes. The Telemetry line has no answer, standard error says so, and every other byte of the plan is the one recorded from 0.10.0. A yes that the operator wrote stays when `init` runs again.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -timeout 240s -run '^TestLaunchSafety(Rule|Records|PlanYes|R3AC12)$' ./internal/round ./internal/setup | awk '{print} /^--- PASS: TestLaunchSafety(Rule|Records|PlanYes|R3AC12) /{if(!seen[$3]++)n++} /--- SKIP/{s++} END{exit !(n==4 && !s)}'"]
      expect_output: "--- PASS: TestLaunchSafetyR3AC12 ("
      timeout: 5m
      covers: ["R3.AC12", "NFR1"]

- [ ] 2. Ask the rule before every export and in every worker's command
  - Requirements: `R2.AC1`, `R2.AC2`, `R2.AC6`, `R2.AC7`, `R2.AC8`, `R2.AC9`, `R3.AC10`, `R3.AC11`, `NFR1`, `NFR3`, `C3`, `C4`, `C5`
  - Design: Who reads which settings, How the proofs run (A worker's environment, Passes of a loop, The twin check), Existing proofs
  - `Folder.TelemetrySettings` becomes the one place that gives settings, `telemetry.SendSettings` answers for a command, a pass of a daemon and a worker's command, and `lifecycle.RunLoop` gets its optional field. `telemetry export` and `telemetry daemon` use them. The service keeps its behavior until task 6.
  - First the reading of the existing tests (Who owns a child). Then, in the same commit as the rule, all the set-ups of `C4`: the 157 Go tests of both tables, the shell check, and the second round in `executeOtelRound`. Tests of the first table type `telemetry export` or `telemetry daemon` too, or have a worker that exports: 36 of its 60 failed on a prototype that had this rule and not their set-ups. `TestCoreCloseOnlyStopsWatcher` and `TestCoreUpServeHandoff` get exactly what Existing proofs says. No set-up is left for a later task. The round of today stays with telemetry off, with every observation of it, and is not opened or started again. When the set-up is edited, check once: alone it leaves no `events.jsonl` and no request; without the notification `R7_AC6` fails; without the export, or without the yes, `R7_AC5` fails; and `TestSessions_R11_AC6` and `TestTelemetryDaemon_R20_AC9` still fail for their original cause when that cause is taken away.
  - `TestLaunchSafetyInstall`: the helper is given the test binary, a missing file and another build. Each time it reports the reason and starts nothing. Each way out of Who owns a child has a case with a harmless program that waits, in the foreground and detached: a set-up that fails before the start, after it and at a barrier, a start that prints no process ID, a child whose start was killed and that only the sign of the hook names, the same child when nobody ends it and its wait runs out, a child that ignores the interrupt, and the deadline of the test. After each the child is gone, and it went before the folder. The helper for the yes has its cases here too: the line of the template, its own line, no line, and another line, which fails.
  - `TestLaunchSafetyR2AC1`, `R2AC2`, `R2AC6`, `R2AC7`, `R2AC8` and `R2AC9`: the cases of each acceptance check. The compiled command runs twice in each, with the variables of the server and with every `OTEL_*` name removed. `R2AC9` compares with what 0.10.0 printed and wrote, kept in the test as data with the way it was recorded. `R2AC7` and `R2AC8` have a tentative choice too, and the four cases of a worker's command that "A tentative choice" lists.
  - `TestLaunchSafetyR3AC10`: each state of the records with the four commands, just before and just after a `close` and after a second one, and with a tentative choice and a limit written by hand. Exit, line, requests, capture mode and the bytes of `state/telemetry/`. Consent that is taken out before the `close` and put back after it sends within the choice, and no yes sends beyond it.
  - `TestLaunchSafetyR3AC11`: each edit and its undo under a running daemon, started by the assistant and by a worker.
  - `TestLaunchSafetyTwins`: the twin check, with its count of the twins that send. `TestLaunchSafetyTwinCopy`: the copy that takes the lesser of two choices before it asks whether the active one is supported is caught.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -timeout 240s -run '^TestLaunchSafety(Install|Twins|TwinCopy)$' ./internal/telemetry/... | awk '{print} /^--- PASS: TestLaunchSafety(Install|Twins|TwinCopy) /{if(!seen[$3]++)n++} /--- SKIP/{s++} END{exit !(n==3 && !s)}'"]
      expect_output: "--- PASS: TestLaunchSafetyTwinCopy ("
      timeout: 5m
      covers: ["R2.AC8", "R3.AC10", "NFR3"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -timeout 480s -run '^TestLaunchSafety(R2AC[126789]|R3AC1[01])$' ./internal/cli/... | awk '{print} /^--- PASS: TestLaunchSafety(R2AC[126789]|R3AC1[01]) /{if(!seen[$3]++)n++} /--- SKIP/{s++} END{exit !(n==8 && !s)}'"]
      expect_output: "--- PASS: TestLaunchSafetyR3AC11 ("
      timeout: 10m
      covers: ["R2.AC1", "R2.AC2", "R2.AC6", "R2.AC7", "R2.AC8", "R2.AC9", "R3.AC10", "R3.AC11", "NFR1", "NFR3"]

- [ ] 3. Refuse a start that nobody agreed to, and show the choice in the preview
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R2.AC4`, `R3.AC1`, `R3.AC2`, `R3.AC6`, `R3.AC7`, `NFR1`, `NFR2`, `NFR3`, `C2`, `C3`, `C4`
  - Design: The start gate (checks 1 to 3), The preview, Testability Matrix (G1, G4, G5), Existing proofs
  - `internal/cli/start_gate.go` with its first three checks, for `agents up`, `agents add` and `serve`; the identity that `connect` drops goes to the gate; the preview. First it takes the move of `round.Closed` (The tree), as a commit of its own. The set-ups of the existing tests are there since task 2.
  - `TestLaunchSafetyR1AC1`, `R1AC2` and `R1AC3`: with the fake Core, exit, text, requests to Core and the bytes of the round's files. `R1AC3` has the file, the event alone and a folder at `state/closed`, and no request to Core in a refusal.
  - `TestLaunchSafetyR2AC4`: the previews of the acceptance check, with a stored choice that differs and one that cannot be read. Nothing is written and nothing is sent.
  - `TestLaunchSafetyR3AC1`, `R3AC2` and `R3AC6`: each case with the start that it must let through beside it. `up`, `add`, their previews, `serve` and `serve --detach`, compiled, each run once with a choice that the plan does not allow: no launch, no service, no registration, no request.
  - `TestLaunchSafetyR3AC7`: the rounds made from a product, translated and changed as the check says. The case off the machine runs in process, and its count of attempts is zero before and after the yes.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -timeout 480s -run '^TestLaunchSafety(R1AC[123]|R2AC4|R3AC[1267])$' ./internal/cli/... | awk '{print} /^--- PASS: TestLaunchSafety(R1AC[123]|R2AC4|R3AC[1267]) /{if(!seen[$3]++)n++} /--- SKIP/{s++} END{exit !(n==8 && !s)}'"]
      expect_output: "--- PASS: TestLaunchSafetyR3AC7 ("
      timeout: 10m
      covers: ["R1.AC1", "R1.AC2", "R1.AC3", "R2.AC4", "R3.AC1", "R3.AC2", "R3.AC6", "R3.AC7", "NFR1", "NFR2"]

- [ ] 4. Store a choice, let it count only after a success, and order it against a `close`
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

- [ ] 5. Start and add workers under the active choice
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

- [ ] 6. Start the service under the active choice, and pause it without one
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

- [ ] 7. Show on the compiled commands that a start without success adds nothing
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

- [ ] 8. Give `close` the answer of the command, and hold every way to send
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
