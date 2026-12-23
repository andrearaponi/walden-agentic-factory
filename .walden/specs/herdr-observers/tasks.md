---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-23T02:03:01Z
last_modified: 2026-12-23T02:34:04Z
approved_fingerprint: sha256:3d9dc2ddcfb834ae10349229439f19c4309b06e83fdfbf5f712a5b3b5cc11865
source_design_approved_at: 2026-12-22T23:51:24Z
source_design_fingerprint: sha256:a9a7ebbb5df44a4ff9003740e3268cbca71d5b64e93176efccedc593d0159e90
---

# Implementation Plan

Follow the [approved design](design.md). `V1` to `V10` are the checks of its Verification Plan, and each task writes the checks that its notes name together with the code.

## Order

| Tasks | Outcome |
| --- | --- |
| 1 to 3 | The state of a registered worker with its texts, the terminal that left the filter, and the selection of the Core. The words of a refusal change. After task 1 the views, the waits and `agents remove` already read an ended worker whose record is kept as ended, which is the final result still without its texts. A start and `close` keep refusing it from task 1 on. Nothing else changes its result before task 4. |
| 4 to 7 | What a person or an agent gets from the team commands, from `close` and from a hand-off. |
| 8 to 10 | The views, the waits and `serve`. |
| 11 | The instructions. |
| 12 to 15 | The compiled command line: the commands for a person, the return to work, privacy, and a round with and without a window. |

Work in this order. Tasks 2, 3 and 8 need only task 1. Task 9 needs 1 and 2, and task 10 needs 9. Task 11 needs 4 to 10, and tasks 12 to 15 need 4 to 11.

**The tree to start from.** `intent-and-reuse` is implemented and changes files that tasks 4, 6 and 11 change too. Its branch, with `skill-discovery` and `engineering-principles` in it, is merged here before task 1.

## Rules for every task

- **One table for the state, one for the texts.** No consumer compares a PID, a label or a reason, and none writes its own cause or next step. A kept, lost, replaced or unverified terminal stays refused by default. An error in the new code may cost an explanation and never open a control.
- **A refused command changes nothing.** The checks compare the register, `team.tsv`, the event log and `state/commands` before and after each refusal, and read every request that Core received in between, the ones that it refused included. Only `hello`, `terminal.list`, `terminal.get` and `events.subscribe` may be there: any other method fails the check, `terminal.read` too. In memory this list is `Calls()`. `Accepted()` holds inputs only, so it cannot show a stop, and it stays as it is for the tests that use it. For the compiled program the list is the log of the stand-in of task 3, because the process fake does not log a method that it does not know. Where a command is refused after a request of its own, the case lists the expected requests by hand: the start in a keep before readiness, and the removal in a recovery just before it. As the control, the same assertion on a verified worker must see its stop and its removal. `status` and the page write no file. A wait writes only under `state/cursors/`. `serve` changes no event, view or cursor.
- **The fake cannot confirm itself.** Expected states and texts are written by hand in the test, never taken from `Condition` or from `explain.go`. Orders are driven with barriers and the injected clock, both ways where the notes say so. A list with a count of cases fails when a case is missing.
- **Approved proofs stay as they are.** The one change is the line of `C5`, in task 9. `Presence`, `Member`, `status.Agent` for a verified worker, the historical words of a refusal and the scripts of `verify-factory` do not change. If another approved proof fails, stop: the operator decides.
- **Isolation.** Folders of the test, loopback, the fakes for Core and a local mock collector. No real Core, window, agent or external collector.
- **Disk and time.** A test package builds the program and the stand-in once and shares them. A table of states changes the records of one round. At most eight scratch rounds exist at a time, and each is removed at the end of its case. The peak is estimated at 120 MB besides the build cache. The budget for the new checks is 40 s for tasks 1 to 10, 15 s for task 11 and 90 s for tasks 12 to 15. The regression steps come on top. A check that needs clearly more is split or simplified, not given a longer limit. Record the measured time and peak with the implementation.
- **Before each commit,** run `gofmt -l .`, `go vet ./...`, the approved tests of the packages that the task touches, and the clock guard of task 15. Mark a genuine fail-safe duration with `// clock-bound` on its line.
- `CHANGELOG.md` is not edited. It is written once for the whole delivery, and the entry for this feature is proposed when task 11 closes.

A step without `covers` is a regression check that already passes. In each task at least one step fails until the behavior exists.

## Tasks

- [x] 1. Name the state of a registered worker and its cause
  - Requirements: `R1.AC3`, `R1.AC5`, `R1.AC13`, `R1.AC15`, `R1.AC19`, `NFR1`, `C2`, `C3`
  - Design: Architecture (Condition of a registered worker, Refusals), Verification Plan (`V1`)
  - Notes: First pin the present words for an unverified worker: the refusal, the two callers and the reason of a start. Then add `Condition` and `Conflict` to `Projection`, `OwnershipError`, and the texts in `internal/herdr/explain.go`. `binding` accepts keep only on a finished record of a registered launch, in `Project` and `Target.Inspect`. `Bind` stays strict. A start and `close` decide by the presence, which becomes `Finished` for such a record. So in this task `checkNames` in `internal/agents` and `checkCoreAgents` in `internal/closing` read the keep flag of `Condition` and go on refusing it, with the words of today: `agents add` and `agents up` send no start request, and `close --remove-merged` keeps the worktree and its branch. The control is the same record without keep, which both accept. Task 6 adds the cause and the next step. Drive the table by hand: every row with keep on and off, live and finished, ready and not ready, and the first matching row when two could match: the same PID with another creation time, a finished record of another process, `spawn_pending` with changed labels. For each, `Read`, `Send`, `Kill` and `Remove`, `errors.Is` with `ErrUnverified`, and the requests that Core received. `Conflict` is empty while the worker's own terminal is live, for a reserved launch and for an own record that cannot be read. It names a foreign live terminal beside a finished own record and for a team row without a launch. Every cause contains the worker's own address, because `status` and the page have no other field for it. The next step is a separate part that a consumer can leave out. No text of a lost, replaced or unverified worker mentions a release, and every release says that an agent does not release a worker. A resumed agent reads the same instruction with and without `FACTORY_LAUNCH_ID`. An ordinary terminal at an address that is not registered keeps today's words.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestObservers(ConditionTable|Conflicts|Refusals|Texts|ResumedCaller)$' ./internal/herdr | awk '{print} /^--- PASS: TestObservers(ConditionTable|Conflicts|Refusals|Texts|ResumedCaller) /{if(!seen[$3]++)n++} END{exit n!=5}'"]
      expect_output: "--- PASS: TestObserversResumedCaller ("
      covers: ["R1.AC3", "R1.AC5", "R1.AC15", "R1.AC19"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestObserversEndedKept(Start|Close)$' ./internal/agents ./internal/closing | awk '{print} /^--- PASS: TestObserversEndedKept(Start|Close) /{if(!seen[$3]++)n++} END{exit n!=2}'"]
      expect_output: "--- PASS: TestObserversEndedKeptClose ("
      covers: ["R1.AC13", "NFR1"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestCore(LocalTerminalProjection|ControlTargetFence|SubscriptionTranscript|ObservationOccurrences)$' ./internal/herdr | awk '{print} /^--- PASS: TestCore(LocalTerminalProjection|ControlTargetFence|SubscriptionTranscript|ObservationOccurrences) /{if(!seen[$3]++)n++} END{exit n!=4}'"]
      expect_output: "--- PASS: TestCoreObservationOccurrences ("

- [x] 2. Tell a terminal that left the filter from one that ended
  - Requirements: `R1.AC19`, `NFR2`, `C3`
  - Design: Architecture (A terminal that left the filter), Failure Modes And Tradeoffs, Verification Plan (`V1`)
  - Notes: In `internal/herdr/feed.go`, `Follow` asks for one complete list on a second connection, with a limit of 10 seconds on the clock that it already receives, in exactly two cases. The first answer lacks a registered address: this holds for `serve` as for a wait, although the stream has never seen that worker. The replacement after missed events lacks a terminal that this stream has seen live: here, and only here, a worker that the stream has never seen sends no list. A reserved launch has no address and counts in neither case. A normal start and a normal replacement send no list. A record found by the list is unverified. An address that is not found is absent, as today. A fact of the stream wins over the list, also one that arrives while the list is pending: drive both orders on a barrier. A list that fails, that holds a malformed record of a foreign terminal, or that never answers makes only the missing workers unverified. No healthy worker is suspended, and the stream goes on: prove it with an event of another worker after the failure. Closing the feed while the list is pending ends both connections. The in-memory Core sends no event when a label exits the filter, so the check publishes it. Do not change the lines of `internal/herdr/observe.go` that `tests/core-sensitivity.sh` looks for.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -race -v -count=1 -run '^TestObservers(MissingAtStart|MissingAfterGap|ListFailure|ListRelease)$' ./internal/herdr | awk '{print} /^--- PASS: TestObservers(MissingAtStart|MissingAfterGap|ListFailure|ListRelease) /{if(!seen[$3]++)n++} END{exit n!=4}'"]
      expect_output: "--- PASS: TestObserversListRelease ("
      covers: ["R1.AC19", "NFR2"]

- [x] 3. Select the round's Core in a command for a person
  - Requirements: `R1.AC16`, `NFR1`, `C3`
  - Design: Architecture (Selection of the Core), Verification Plan (Test tooling, `V6`), Testability Matrix (G1)
  - Notes: `internal/herdr/selection.go` builds the words of the design: all removals, then the assignments, then the absolute path of `hc`. Check the words against a list written by hand for three environments: all eight variables, an ordinary shell with `HOME` and no `XDG` name, and a terminal of Core, where `HC_SOCKET` takes the value of `HC_TERMINAL_SOCKET`. A control character, or a relative path in a variable that holds a path, gives a reason with the name of the variable and not its value. `HC_SESSION` may be a plain name. Add the stand-in for `hc` to `internal/herdr/herdrtest`. It serves two process fakes that both have a terminal at the same address. If any of the eight selecting variables belongs to the other Core, the request goes there. It logs the Core, the exact arguments, the method and the address of each request that reaches `connect`, before the fake can refuse it, and which of `HC_TERMINAL_ID`, `HC_TERMINAL_SOCKET` and `FACTORY_LAUNCH_ID` reached it. The existing fake script is not edited. The control of the stand-in starts from an environment with all eight variables and the three markers set for the other Core. The complete words reach the round's Core with no marker. Then leave out one of the eleven names at a time: for each of the eight the other Core receives the request, and for each of the three the log shows that marker. The test names all eleven cases and fails when one of them goes unnoticed. A second control sends `terminal.kill`, `terminal.keep`, `terminal.resize` and `terminal.label` through `connect`: the log shows all four, although the fake refuses the last three.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestObserversSelectionWords$' ./internal/herdr | awk '{print} /^--- PASS: TestObserversSelectionWords /{if(!seen[$3]++)n++} END{exit n!=1}'"]
      expect_output: "--- PASS: TestObserversSelectionWords ("
      covers: ["R1.AC16"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestObservers(StandIn|StandInControls)$' ./internal/herdr/herdrtest | awk '{print} /^--- PASS: TestObservers(StandIn|StandInControls) /{if(!seen[$3]++)n++} END{exit n!=2}'"]
      expect_output: "--- PASS: TestObserversStandInControls ("
      covers: ["R1.AC16", "NFR2"]

- [x] 4. Prepare the commands for a person in a private file
  - Requirements: `R1.AC16`, `R1.AC18`, `R2.AC1`, `R2.AC2`, `R2.AC3`, `NFR1`, `C1`
  - Design: Architecture (Commands for a person, Selection of the Core), Verification Plan (`V2`)
  - Notes: Add `factory agents commands <name> [--old <address>]` for the assistant and the orchestrator, with the code in `internal/agents/commands.go`. It sends Core only the handshake and one list, and the check of the selection runs the same words with `connect`. States without a file, in memory: ended, absent, reserved, foreign, not registered, `--old` with an address that no past launch of this name had, and no answer from Core. Each gives exit 1, the reason, the next step, and no file. States with a file, on the process fake: each live word of a verified worker, `unknown` included, then kept, replaced, lost, unverified, and `--old` for a retired launch, also while two live terminals hide the state of the team. Only a verified live worker gets a watch file. For the others standard error says why there is none, and the text does not present that terminal as the worker. Standard output is one line, a path relative to the factory folder. The folder has mode 0700 and the file 0600, also when an earlier file had wider rights. A link in place of `state/commands`, or of the file, is never followed: the target keeps its bytes. A failed rename leaves the earlier file whole and no temporary one. Each command is one shell line and the same words as a JSON array: compare the array with the words that a shell gets from the line, with a space and a quote in a path. The text of each file says to run its commands on the machine and with the account of the factory. Another Core at that selection, or none, gives the reason, no file and no value of the selection on any output. An approved test forbids the word "pane" in every help text, so the help of this command says it in another way.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestObservers(CommandStates|CommandFiles|CommandSelection)$' ./internal/agents | awk '{print} /^--- PASS: TestObservers(CommandStates|CommandFiles|CommandSelection) /{if(!seen[$3]++)n++} END{exit n!=3}'"]
      expect_output: "--- PASS: TestObserversCommandSelection ("
      covers: ["R1.AC16", "R2.AC1", "R2.AC2", "R2.AC3"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestObserversCommandAccess$' ./internal/cli | awk '{print} /^--- PASS: TestObserversCommandAccess /{if(!seen[$3]++)n++} END{exit n!=1}'"]
      expect_output: "--- PASS: TestObserversCommandAccess ("
      covers: ["R2.AC1", "R2.AC2"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestCoreHelpAndRuntimeBoundary$' ./internal/cli | awk '{print} /^--- PASS: TestCoreHelpAndRuntimeBoundary /{if(!seen[$3]++)n++} END{exit n!=1}'"]
      expect_output: "--- PASS: TestCoreHelpAndRuntimeBoundary ("

- [ ] 5. Explain a refused worker in the team commands and take a released one back
  - Requirements: `R1.AC1`, `R1.AC3`, `R1.AC4`, `R1.AC5`, `R1.AC15`, `R1.AC19`, `C1`, `C2`
  - Design: Architecture (Refusals, Team commands), Verification Plan (`V2`)
  - Notes: `agents list` shows the own address, a short state, and the cause with the next step below the table. The rows of the others do not change. `NAME TAKEN` stays for a real conflict only. For a kept, replaced, lost and unverified worker, each with keep on and off where the state allows it, run `agents read`, `agents send`, `agents remove` with and without `--force`, `agents add`, `agents up` and a board command of the worker itself. Each exits 1 with the cause and the next step of its row, and Core receives no input, stop, removal or keep request. The replaced worker is once a shell and once a resumed agent with the same program, arguments, name, address and labels. The three unverified live records are one without a PID, one with changed labels and one with `spawn_pending`, and the finished one has changed labels. A worker that is kept while its start still waits for readiness: set keep through the `After` hook of the start request. The start exits 1 with the cause, and the way on after the release is `agents remove` and then `agents add`. After a release a ready launch reads, gets a prompt and runs its own commands with the same address and launch, and an event recorded meanwhile is in its inbox. An incomplete launch stays incomplete. When a lost or an unverified record matches the registration again, it is accepted again.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestObservers(List|TeamRefusals|KeptBeforeReady|Release)$' ./internal/agents | awk '{print} /^--- PASS: TestObservers(List|TeamRefusals|KeptBeforeReady|Release) /{if(!seen[$3]++)n++} END{exit n!=4}'"]
      expect_output: "--- PASS: TestObserversRelease ("
      covers: ["R1.AC1", "R1.AC3", "R1.AC4", "R1.AC5", "R1.AC15", "R1.AC19"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestObservers(AgentRefusals|OwnCommandRefusals)$' ./internal/cli | awk '{print} /^--- PASS: TestObservers(AgentRefusals|OwnCommandRefusals) /{if(!seen[$3]++)n++} END{exit n!=2}'"]
      expect_output: "--- PASS: TestObserversOwnCommandRefusals ("
      covers: ["R1.AC3", "R1.AC4", "R1.AC5", "R1.AC15", "R1.AC19"]

- [ ] 6. Retire an ended worker whose record is kept
  - Requirements: `R1.AC12`, `R1.AC13`, `R1.AC15`, `R1.AC19`, `NFR1`, `C2`
  - Design: Architecture (Team commands), Failure Modes And Tradeoffs, Verification Plan (`V2`)
  - Notes: First pin the present reason of `close` for an unresolved registration: no test holds it today. `agents remove`, with and without `--force`, sends Core only `terminal.rm`, retires the launch, and names the old address and `agents commands <name> --old <address>`. A recovery on the barrier just before the removal gives exit 1, a launch that is still registered, and no input or stop for the live program. A recovery just after the removal leaves the launch retired, and the `--old` form still writes its file. A finished record with changed labels is not removed, with keep on and off. `agents add` and `agents up` refuse the kept record, start nothing, and name the worker and `agents remove`. After the removal they start a new launch. The control is an ended record that is not kept: `agents add` alone replaces it, as before. A finished own record beside a foreign live terminal of the same name keeps the present refusal, and no start request is sent. `close --remove-merged` keeps the worktrees for a kept, lost, replaced and unverified worker and for an ended one whose record is kept, with the cause. It names `agents remove` only for the last one. After that `agents remove`, the same `close --remove-merged` goes on and removes the merged worktree, as for a worker that was never kept.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestObservers(RemoveEndedKept|RemoveOrders|StartOnFinished)$' ./internal/agents | awk '{print} /^--- PASS: TestObservers(RemoveEndedKept|RemoveOrders|StartOnFinished) /{if(!seen[$3]++)n++} END{exit n!=3}'"]
      expect_output: "--- PASS: TestObserversStartOnFinished ("
      covers: ["R1.AC12", "R1.AC13", "R1.AC19"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestObserversClose$' ./internal/closing | awk '{print} /^--- PASS: TestObserversClose /{if(!seen[$3]++)n++} END{exit n!=1}'"]
      expect_output: "--- PASS: TestObserversClose ("
      covers: ["R1.AC13", "R1.AC15", "R1.AC19"]

- [ ] 7. Say that nothing was sent when a prompt is withheld
  - Requirements: `R1.AC4`, `R1.AC5`, `R1.AC9`, `R1.AC15`, `R1.AC19`
  - Design: Architecture (Team commands), Verification Plan (`V2`)
  - Notes: In `internal/cli/prompt.go`, `deliver` tells an `OwnershipError` from a lost reply. Run `assign` to a worker, and `answer` and `approve` to the orchestrator, for a kept, replaced, lost and unverified recipient. The event is recorded, the exit is 0, Core gets no input, and the warning says that nothing was sent, with the cause and the next step. It has none of the words that suggest an arrival. Only a ready kept recipient also gets one `agents send` command. Take that command from the warning as printed, release the worker, and run it through a shell: exactly one prompt reaches the worker, and the event is in its inbox. An item name and a text with quotes survive the shell. An incomplete kept launch gets `agents remove` and `agents add` instead, and no command to send. The control is a lost reply: the present warning, word for word, and no `agents send` command. A recipient whose wait is running gets no prompt and no warning, as today.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestObservers(WithheldPrompt|PromptAfterRelease|LostReply)$' ./internal/cli | awk '{print} /^--- PASS: TestObservers(WithheldPrompt|PromptAfterRelease|LostReply) /{if(!seen[$3]++)n++} END{exit n!=3}'"]
      expect_output: "--- PASS: TestObserversLostReply ("
      covers: ["R1.AC4", "R1.AC5", "R1.AC9", "R1.AC15", "R1.AC19"]

- [ ] 8. Show the state in the status, the page and the live sample
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC5`, `R1.AC8`, `R1.AC11`, `R1.AC15`, `R1.AC19`
  - Design: Architecture (Status and page), Verification Plan (`V3`)
  - Notes: `status.Agent` gets the cause and the word of Core as fields without JSON. They stay empty for a verified worker and for an ended one that is not kept. The cause carries the worker's own address, so no JSON field is added. States: `?` for kept and unverified, `not running` for lost, replaced and ended, no `taken_by_pane` from any of them. A foreign terminal with the name, beside a finished own record and without one, still gives `not running` with `taken_by_pane`. Compare the top-level keys and the keys of an agent with a list written by hand. The sample gives the same word in the local spool, with no export. The line about nobody working, as a table of the holder (kept or unverified, with Core at `idle`, `working` or `unknown`; unverified with a finished record; lost and replaced while Core says `working`), of the other workers (free, or one `unknown`), and of the round (open, held, closed, held and closed), with and without a blocking question. In an open round the line names what a person has to do and does not say that nothing waits on the operator. It gives no advice to prompt an orchestrator that is kept or unverified. In the other rounds the line about the worker has only the cause, the pause or the summary has the words that a verified idle holder gives, and Pending says that no action is needed. The page is served on loopback, with a name of 32 characters. It shows the cause as text, never as markup.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestObservers(StatusStates|StatusConflict|NobodyWorking|HeldAndClosed)$' ./internal/status | awk '{print} /^--- PASS: TestObservers(StatusStates|StatusConflict|NobodyWorking|HeldAndClosed) /{if(!seen[$3]++)n++} END{exit n!=4}'"]
      expect_output: "--- PASS: TestObserversHeldAndClosed ("
      covers: ["R1.AC1", "R1.AC2", "R1.AC5", "R1.AC8", "R1.AC11", "R1.AC15", "R1.AC19"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestObserversPage$' ./internal/web | awk '{print} /^--- PASS: TestObserversPage /{if(!seen[$3]++)n++} END{exit n!=1}'"]
      expect_output: "--- PASS: TestObserversPage ("
      covers: ["R1.AC1", "R1.AC19"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestObserversSample$' ./internal/telemetry/lifecycle | awk '{print} /^--- PASS: TestObserversSample /{if(!seen[$3]++)n++} END{exit n!=1}'"]
      expect_output: "--- PASS: TestObserversSample ("
      covers: ["R1.AC2"]

- [ ] 9. Report a kept worker once and measure again after its release
  - Requirements: `R1.AC6`, `R1.AC7`, `R1.AC10`, `R1.AC11`, `R1.AC14`, `R1.AC19`, `NFR2`, `C5`
  - Design: Architecture (Waits, A terminal that left the filter), Verification Plan (`V4`)
  - Notes: First pin the present warning `suspending its watch` of a wait. In `TestWait_R6_AC3_StatusLine` change only `unverified.PID++` to `unverified.PID = 0`. Its assertions, its expected text and its proof command stay. `Watch` gets one optional field. A saved watch without it still reads, and one is written without it while no worker is kept. The orchestrator's wait reports `kept` once per occurrence and ends, in a held round too, with the next step in the report. Drive a kept worker that is free, working, blocked, in error and `unknown`, with a step that is open, `BLOCKED` or `PAUSED`, and one without a step, with keep set before the wait, while it runs and between two waits. The next wait does not repeat the report. The closing line of a wait gives `kept` for that worker, also in a wait that does not repeat the report. A keep after an observed release is reported again. A wait of the assistant warns once and goes on, also in its next wait. A release and a new keep between two of its waits are the same occurrence, so the next one gives no warning. For the orchestrator it reports `kept` and ends at once, in an open and in a held round, and after the release its measure starts again. The other workers are still watched: a block of another worker is reported. After a release the measure starts at the first look, in the same wait and in a later one, so 30 minutes of keep raise no stall. A worker that becomes `blocked` after its release is reported, in the same wait and in a later one. An earlier report of the same block is not repeated. Exit, kill, loss and replacement, with keep on and off, before the wait, while it runs and between two waits, with and without an earlier report of the keep: `gone` once for each launch, and nothing more when Core then brings the worker back as a new process. The replaced worker has its own case, in which only a valid PID differs, at the start and during the wait: `gone` at the first look, well before the limit, also in the closing line. A wait of the assistant gives it only in the closing line. An unverified worker gets one warning in each wait, `not asked`, and no `gone`. A wait of the assistant does the same for the orchestrator, past its stall limit. When the record matches again, a running wait goes on with the measure that it had: a worker that was free with its step open for 10 minutes, unverified for 10 and then verified is reported at a limit of 20, without a new spell. The same times with a keep in place of the unverified record give no stall report after the release, because a release does start the measure again. When Core announces a loss to a running wait, that wait still says `gone`, also without a PID. A failed complete list while another worker becomes `blocked`: the wait ends with that report.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -race -v -count=1 -run '^TestObservers(WaitKept|WaitKeptOrchestrator|WaitRelease|WaitEnded|WaitReplaced|WaitUnverified|WaitListFailure)$' ./internal/cli | awk '{print} /^--- PASS: TestObservers(WaitKept|WaitKeptOrchestrator|WaitRelease|WaitEnded|WaitReplaced|WaitUnverified|WaitListFailure) /{if(!seen[$3]++)n++} END{exit n!=7}'"]
      expect_output: "--- PASS: TestObserversWaitListFailure ("
      covers: ["R1.AC6", "R1.AC7", "R1.AC10", "R1.AC11", "R1.AC14", "R1.AC19", "NFR2"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestObserversSavedWatch$' ./internal/wait | awk '{print} /^--- PASS: TestObserversSavedWatch /{if(!seen[$3]++)n++} END{exit n!=1}'"]
      expect_output: "--- PASS: TestObserversSavedWatch ("
      covers: ["R1.AC7", "R1.AC10"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestWait_R6_AC3_StatusLine$' ./internal/cli | awk '{print} /^--- PASS: TestWait_R6_AC3_StatusLine /{if(!seen[$3]++)n++} END{exit n!=1}'"]
      expect_output: "--- PASS: TestWait_R6_AC3_StatusLine ("

- [ ] 10. Keep the same occurrences in `serve`
  - Requirements: `R1.AC6`, `R1.AC7`, `R1.AC19`, `NFR2`
  - Design: Architecture (Serve, A terminal that left the filter), Verification Plan (`V5`, Regression)
  - Notes: The mark lives in the saved watch state and is written at once when an occurrence starts or ends. One warning for each occurrence, also after a restart in each order: keep, warning, restart; keep, restart, warning; release and a new keep while `serve` is stopped, which count as the same occurrence. No stall alert for a kept worker. After the release the measure starts at the first look, also across a restart. The other workers keep their alerts. An unverified worker gets its own warning once for each launch while `serve` runs, and an earlier warning about a keep does not replace it. A registered worker whose label changed before `serve` started is missing from the first answer. `serve` asks for the complete list, warns, and does not treat it as ended. When that list fails, only this worker is unverified: the idle holder of the same team still gets its stall alert. After missed events a worker that the stream has never seen sends no list, as an approved test requires. The sensitivity check looks for three exact pieces of source in `internal/herdr/observe.go` and `internal/watch/rules.go`. Keep them as they are.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -race -v -count=1 -run '^TestObservers(ServeOccurrence|ServeRestart|ServeRelease|ServeUnverified|ServeListFailure)$' ./internal/serve | awk '{print} /^--- PASS: TestObservers(ServeOccurrence|ServeRestart|ServeRelease|ServeUnverified|ServeListFailure) /{if(!seen[$3]++)n++} END{exit n!=5}'"]
      expect_output: "--- PASS: TestObserversServeListFailure ("
      covers: ["R1.AC6", "R1.AC7", "R1.AC19", "NFR2"]
    - command: ["bash", "tests/core-sensitivity.sh"]
      expect_output: "Core sensitivity: 3/3 mutations detected"
      timeout: 20m

- [ ] 11. Write the instructions for a window and for the way back to work
  - Requirements: `R1.AC9`, `R1.AC17`, `R3.AC1`, `R3.AC2`, `R4.AC1`
  - Design: Architecture (Instructions), Verification Plan (`V10`, Regression), Testability Matrix (G4)
  - Notes: `references/running.md` gets one new section at its end, after section 12. The numbers of the others stay, because approved proofs find sections 10 and 11 by number. It has the arrangement of the window, the table of the actions that change a worker's terminal with the undo of each, both releases with when each applies and what is not known afterwards, the steps for a replaced, lost or unverified worker, and the old terminal that comes back. Section 1 sends the reader of `?` to the cause in `agents list` first. `assets/factory/roles/orchestrator.md` gets the rule for `kept`, the one for a worker that could not be verified, and the one prompt after the return with its conditions. It has 75 lines of 80 after `intent-and-reuse`: add at most three, because later features need the rest. Its line on `assign` forbids today any other prompt after an assignment, which contradicts `R1.AC9`. The words `Never follow an assignment with another prompt` stay, because an approved test looks for them, and the exception follows on the same line: when the warning says that nothing was sent, the one prompt after the return is allowed. `Send no second work prompt` in section 1 of `references/running.md` gets the same exception. The rule for an unconfirmed prompt does not change. `SKILL.md` gets the assistant's side and `agents commands` in its list of commands. `SKILL.md`, `README.md`, `references/running.md` and `assets/factory/PLAN.md` give a bare `hc attach --observe <address>` today. Each says instead that the factory prepares the full command and how to ask for it. Section 1 of `references/running.md` also gives a bare `hc attach <address>`, which opens a terminal for typing and, from a shell that selects another Core, a foreign one. That command goes, because the factory prepares none for typing. The sentence keeps that only the operator decides whether to type in a worker's terminal and dismiss a dialog. The words `hc attach --observe` stay in the first two and in the plan, because an approved test looks for them. The text for an agent says to pass on the path and not the content. No text requires an observer, the window or the dashboard. Add one check to `tests/lint.sh` that finds each required statement in its file, both exceptions included, and that refuses a bare `hc attach` followed by an address. Show on a changed copy that it fails for each missing statement and for each bare command that comes back. The Go test makes a new round with the built program and reads the installed role and plan. These checks prove that the statements are there. They do not prove that a reader succeeds with them. For `R3.AC1` and `R3.AC2` the operator, or a person whom the operator names, does that reading when the code review starts: from the installed text only, they set out both arrangements and the undo of each action. The reading by an agent does not count. The operator is asked for it explicitly, and their recorded answer is the evidence. The feature is not ready without that answer, also when every proof of this plan passes.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "bash tests/lint.sh | awk '{print} /^ok    the instructions for a kept worker and a window \\(herdr-observers R1[.]AC9 R1[.]AC17 R3[.]AC1 R3[.]AC2\\)/{n++} END{exit n!=1}'"]
      expect_output: ", 0 failed"
      covers: ["R1.AC9", "R1.AC17", "R3.AC1", "R3.AC2"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestObservers(LintControl|NewRound)$' ./internal/cli | awk '{print} /^--- PASS: TestObservers(LintControl|NewRound) /{if(!seen[$3]++)n++} END{exit n!=2}'"]
      expect_output: "--- PASS: TestObserversNewRound ("
      covers: ["R1.AC9", "R1.AC17", "R3.AC1", "R3.AC2", "R4.AC1"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestCorePublishedWorkflow$' ./internal/cli | awk '{print} /^--- PASS: TestCorePublishedWorkflow /{if(!seen[$3]++)n++} END{exit n!=1}'"]
      expect_output: "--- PASS: TestCorePublishedWorkflow ("
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestInstructionsHandoffGuidance$' ./internal/setup | awk '{print} /^--- PASS: TestInstructionsHandoffGuidance /{if(!seen[$3]++)n++} END{exit n!=1}'"]
      expect_output: "--- PASS: TestInstructionsHandoffGuidance ("
    - command: ["sh", "-c", "python3 -c 'import re, sys; r = open(\"references/running.md\", encoding=\"utf-8\").read(); sec = lambda txt, h: re.search(r\"(?m)^\" + re.escape(h) + r\".*?(?=^## |\\Z)\", txt, re.S); s10, s11 = sec(r, \"## 10.\"), sec(r, \"## 11.\"); assert s10 and \"`bin/factory serve --detach`\" in s10.group(0), \"running.md ## 10. missing backticked serve --detach\"; assert s11 and \"`bin/factory serve --detach`\" in s11.group(0) and \"`bin/factory serve --stop`\" in s11.group(0), \"running.md ## 11. missing separate backticked serve --detach / --stop\"; rm = open(\"README.md\", encoding=\"utf-8\").read(); st = sec(rm, \"## Telemetry\"); assert st and \"bin/factory serve\" in st.group(0), \"README.md ## Telemetry missing bin/factory serve\"' && bash tests/lint.sh && bash tests/formats.test.sh"]
      expect_output: ", 0 failed"
    - command: ["sh", "-c", "sec=$(awk '/^## 11\\. Telemetry/{f=1} f&&/^## /&&!/^## 11\\. Telemetry/{exit} f' references/running.md); printf '%s\\n' \"$sec\" | grep -Eq '`telemetry\\.sdk\\.language`[^.]*`go`' && printf '%s\\n' \"$sec\" | grep -Fq 'board/events.jsonl' && printf '%s\\n' \"$sec\" | grep -Fq '`lifecycle.lock`' && ! printf '%s\\n' \"$sec\" | grep -Eq 'phases\\.(jsonl|lock)' && echo 'running.md section 11 updated to Go telemetry'"]
      expect_output: "running.md section 11 updated to Go telemetry"

- [ ] 12. Run the commands for a person against two Cores
  - Requirements: `R1.AC5`, `R1.AC12`, `R1.AC16`, `R2.AC1`, `R2.AC3`, `NFR1`, `NFR2`
  - Design: Architecture (Selection of the Core, Commands for a person), Verification Plan (Test tooling, `V6`)
  - Notes: Compiled program, the stand-in of task 3, and two Cores that both have a terminal at the worker's address. A path of the round contains a space. Prepare each of the four commands in four places: an ordinary shell with neither `HC_SOCKET` nor `HC_SESSION`, one with each of the two, and a terminal of the round's Core. One of the ordinary shells has `HOME` and no `XDG` name. Run each as written in the file, once through a shell and once as the words of the JSON array without a shell. The environment has all eight selecting variables and the three markers `HC_TERMINAL_ID`, `HC_TERMINAL_SOCKET` and `FACTORY_LAUNCH_ID` set for the other Core. The log shows only the round's Core, the exact arguments, and none of the markers. The count of executed cases is fixed in the test. The observer file runs `attach --observe` with the verified address and nothing else on a terminal. While the factory prepares any file, Core receives no input, stop, removal, resize, label or keep request: the log of the stand-in has only the handshake and the lists. The control is `agents remove --force` on a verified worker, whose stop and removal are in that log. When the round's Core is stopped, or another Core answers at that selection, there is no file. The steps of a person: release a kept worker, after which it works again; end and remove a replaced one, after which `agents add` starts a new launch; the same for a lost and an unverified one; and end an old terminal that came back after `agents remove`, with the `--old` file.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestObservers(PersonCommands|PersonSteps)$' ./internal/cli | awk '{print} /^--- PASS: TestObservers(PersonCommands|PersonSteps) /{if(!seen[$3]++)n++} END{exit n!=2}'"]
      expect_output: "--- PASS: TestObserversPersonSteps ("
      covers: ["R1.AC5", "R1.AC12", "R1.AC16", "R2.AC1", "R2.AC3", "NFR1", "NFR2"]

- [ ] 13. Bring a worker and the orchestrator back to work
  - Requirements: `R1.AC9`, `R1.AC17`
  - Design: Architecture (Instructions, Waits), Verification Plan (`V7`), Testability Matrix (G2)
  - Notes: One scratch round, compiled program, waits as separate processes. A worker is kept while it works and its `done` is refused. The orchestrator's wait ends with `kept`. Its blocking question with the local reference ends the assistant's wait. After the release the answer ends the orchestrator's next wait. The worker, free with its step open, gets one prompt and closes the step. Then the orchestrator is kept when an answer arrives: after its release it gets one prompt, reads the answer in its inbox and starts its wait. Count the prompts that Core accepted, for each recipient: one. The control is a delivery whose reply was lost, once to each: no further prompt is sent. While the round is held the prompt waits for the resume. The test acts as the two agents by following the installed rules. It proves that the steps work, not that a model follows them.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestObserversReturnToWork$' ./internal/cli | awk '{print} /^--- PASS: TestObserversReturnToWork /{if(!seen[$3]++)n++} END{exit n!=1}'"]
      expect_output: "--- PASS: TestObserversReturnToWork ("
      covers: ["R1.AC9", "R1.AC17"]

- [ ] 14. Keep the selection of the Core on this machine
  - Requirements: `R1.AC18`, `NFR1`
  - Design: Architecture (Commands for a person), Failure Modes And Tradeoffs, Verification Plan (`V8`)
  - Notes: Compiled program and a mock collector on loopback, once with `metadata` and once with `full`. The synthetic plan of the round names that collector and the capture setting as the operator's choice, in the form of the template, so the check stays valid when a start or a send asks for an explicit yes. Each value of the selection has its own marker. The factory folder lies outside the marked folders. The round goes through a keep, a loss, a replacement, an unverified worker, a removal, a request for an observer, and a blocking question with its alert. It writes a synthetic session whose tool results are the real outputs of the factory commands of this round, because that is what `full` exports. First prove that the search works: the markers are found in the files for a person, and a control marker put in a tool result is found in the `full` export and not in the `metadata` one. Then search for each marker in every standard output and error, `status`, the page, the waits, `serve`, the event log, the boards, the alerts, the notification log, the spool and each request that the collector received: none. A missing source of this list fails the check.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestObserversPrivacy$' ./internal/cli | awk '{print} /^--- PASS: TestObserversPrivacy /{if(!seen[$3]++)n++} END{exit n!=1}'"]
      expect_output: "--- PASS: TestObserversPrivacy ("
      covers: ["R1.AC18", "NFR1"]

- [ ] 15. Run a round without a window and with observers
  - Requirements: `R2.AC4`, `R3.AC3`, `R3.AC4`, `R4.AC1`, `R4.AC2`, `NFR2`, `C1`
  - Design: Architecture, Verification Plan (`V9`, Cost)
  - Notes: Compiled program. Without `herdr-app` on the path: the harness puts a stub of it in three folders of the path, and the program of the machine can be behind them. So this case runs with a path made of one folder of the test and the system folders. That folder holds the other stand-ins of the harness and links to the tools that the fakes need. The case first asserts that `herdr-app` is not found on that path, and stops if it is. Then start, prompt, hold, resume, a request for an observer, removal and close succeed. With a logging stand-in for `herdr-app` first on the path, the same round leaves its log empty, and Core has no terminal besides the registered workers. A direct call of the stand-in at the end proves that its log works. Observers as unregistered terminals, live, finished and removed: `agents list`, `status`, a prompt and `close` give the same results as in the round without them, apart from times. The page shows the same workers and states with several observers and with none. The dashboard runs as a process beside `serve`, the workers and the observers. After it ends, by a signal and by its own stop, compare the register, the live terminals, and the process and heartbeat of `serve`: the same as before. The clock guard of the repository closes the plan, because it reads every test of the tasks before it.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestObservers(WithoutWindow|WindowUnused|ObserverTerminals|DashboardStops)$' ./internal/cli | awk '{print} /^--- PASS: TestObservers(WithoutWindow|WindowUnused|ObserverTerminals|DashboardStops) /{if(!seen[$3]++)n++} END{exit n!=4}'"]
      expect_output: "--- PASS: TestObserversDashboardStops ("
      covers: ["R2.AC4", "R3.AC3", "R3.AC4", "R4.AC1", "R4.AC2", "NFR2"]
    - command: ["sh", "-c", "hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' .); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'no test waits whole seconds'"]
      expect_output: "no test waits whole seconds"

## After the last task

- Verify this feature, and then `factory-wait` once, because the line of `C5` is in one of its proofs. Then verify the other features whose evidence these files make stale, with `factory-herdr-core`, `factory-serve` and `otel-docs-and-integration-tests` among them. No proof above starts another proof workflow.
- Record the measured time of the proofs of this plan, and the peak of the scratch rounds. Record there too the answer of the operator on the reading of the instructions (task 11), with who read them and the revision of the text. If the answer is missing, the feature is not ready.
- The whole suite and the format checks run once, on the merged tree.
