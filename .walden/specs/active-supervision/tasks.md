---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-23T14:51:35Z
last_modified: 2026-12-23T14:51:35Z
approved_fingerprint: sha256:df924a6c37b715a182105e55fbbde36a2741736dc0f381f19805aa5b23ec6509
source_design_approved_at: 2026-12-23T14:25:26Z
source_design_fingerprint: sha256:b6bf779bfa99d50418ea999f26b6b3f0ee1e3f00b173b3900134aee6189a3a58
---

# Implementation Plan

The approved design holds the table of moves, the look at a wait, the text of the command and what each document says. Build that, with the points below. No event, option, stored file, JSON key, process, prompt or dependency is added, no output of `inbox`, `wait` or `status` changes, and `CHANGELOG.md` is not edited here.

**Settled after the design.** These change no criterion.

1. *Two finished round steps.* The design says that `pending` lists both results. That holds when both steps were assigned before either of them closed. One after the other, the assignment of the second settles the result of the first (`R1.AC2`), and the later result stands alone. The tests have both logs.
2. *The age after an approval.* The board takes an approval without a round 0 for requirements only. So the example is a clean round 0 of a design and then its approval. The age also differs for a round step that closes before the last item is settled: Health counts from the moment when nothing else was open.
3. *The words of the role.* The role calls the hold the one case in which a turn may end with no wait running. The order for a lasting unknown adds a second one, a person who takes over, and that is no hold: nobody runs `hold` or `resume` for it. The three texts below settle it. They are the text to write.
4. *Other branches.* This branch stands on `herdr-observers` and `factory-health`, merged in that order. If one of them gets a new commit, it is merged here again before this item is integrated, and the tests of task 1 on Health run again. `launch-safety` also moves the test for a closed round out of `internal/status/pending.go`, and changes other sections of `references/running.md`, `SKILL.md` and `assets/factory/PLAN.md`. The move is therefore a commit of its own. The branch that is merged second drops its own move and calls `round.Closed`.
5. *What `R3.AC4` has as evidence.* The proof covers the texts. That a CLI called its chat again is a record, made already ("Waking" in the design). No trial in a live chat is made for this feature.

**The texts of the role,** `assets/factory/roles/orchestrator.md`. It has 79 lines and may have 80.

- In "Never leave work in flight", after "its end calls you again.":

  > When it did not, wait inside your turn with the short limit, as elsewhere. Its end starts no new wait: read what it printed, act, start the next one, and only then end your turn.

- In "Hold", in place of "and end your turn with no wait running: the one case in which you may, with items open.":

  > and end your turn with no wait running. With items open you may do so only here, and when a person takes over ("Coming back").

- The new line, the last of "Hold and resume":

  > - **Coming back,** after a lost session, a restart or a Resume prompt: read the plan and the boards, then `bin/factory pending`. It says whether a wait of yours runs, on a held round too. End one that this session did not start, or that you are not sure of, with the `kill` that this reading printed, never with an older number, and read again. Then `resume`, only for a held round; `bin/factory pending` with `bin/factory status` and the Decisions of STATUS.md; your hand-offs as above; and one new wait, unless your own still runs. An old event in your inbox is news and not an order, a move that waits for a person stays with that person, and a prompt without confirmation is not sent again. When your wait is unknown, read again every 15 seconds for a minute. Still unknown: end no process and start no wait. Ask the operator once, blocking, with `bin/factory ask`: the question file quotes the line that `pending` printed, says that the answer may not reach this chat, and asks for a look at that file and at what holds it. Stay in your turn: every few minutes read `bin/factory pending` and the Decisions, and act on them. When your wait is known again, go on with the order above. End your turn before that only when the answer says that a person takes over and will prompt you with `bin/factory agents send`.

**Tests.**

- They go in `moves_test.go` of `internal/wait`, `look_test.go` of `internal/cursors`, `pending_test.go` of `internal/cli` and `internal/setup`, and `pending_compiled_test.go` of `internal/cli`, with the helpers that those packages have. No new harness is built, and no existing test is edited.
- Each case on moves writes down, by hand from the roles and the table of the requirements, the actor, the event that asks and the event that settles. No expected value comes from `Moves`, and neither command is the oracle of the other.
- Times are set by the test. Orders are forced with the hooks and with locks that the test holds, and never with a sleep. A duration written in a test has the mark `// clock-bound` on its line.
- A test that needs a second process runs the compiled CLI. It builds one binary, has one scratch round at a time and removes it before the next. Core is the fake one on this machine, telemetry is off, and nothing leaves loopback.
- Such a test signals only a wait that it started itself, through its own handle, after it has found the same process ID in the line that `pending` printed. It never signals a group, a name or a number read from a file. Its cleanup ends each child that is left and waits for it, within a limit.
- A case that cannot run where the test runs, such as a file without permission for root, is named in the test log and never skips the test: the proofs count the tests that passed.

**The order.** Task 1 goes all the way once: from the log to the open moves that each caller reads. Task 2 adds what was shown, task 3 the waits, and task 4 the texts and the use of the whole. Until task 3 the command says nothing about waits.

**Before the item is ready,** run once `go test ./internal/wait ./internal/cursors ./internal/round ./internal/status ./internal/board ./internal/setup ./internal/cli`, `gofmt -l .`, `go vet ./...`, `tests/lint.sh`, `tests/lint.test.sh`, `tests/verify-factory.test.sh` and the guard of the clock marks, which is the third proof of task 7 of `event-log`. No existing test, assertion, expected result or proof command changes (`C4`). The end-to-end command is `go test -v -count=1 -timeout 240s -run '^TestPendingOrder$' ./internal/cli`. The whole suite runs at integration and is the proof of no task here.

**For the code review.** No proof reads whether the words are clear to a person. The review reads the output once for each role, and the changed texts, and tries the mutations that each task names.

- [ ] 1. Show each caller its open moves
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R1.AC4`, `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC6`, `C1`, `C2`, `C3`, `C4`
  - Design: The moves, The text, Beside Health, Verification Plan
  - First, in a commit of its own, move the test for a closed round to `internal/round` as `Closed`, unchanged. Then add `internal/wait/moves.go`, the ID and the severity of findings in `internal/wait/events.go`, and `internal/cli/pending.go`, registered next to `inbox`, with the checks of `inbox`, the open moves and "Not in this list".
  - `TestPendingMoves`, in `internal/wait`: one log for each row of the table and each result in it, and one for each settling event of that row. The open moves are compared before and after that event, with the event that settled each. Both orders of a review whose last blocker is left before and after the assignment of another round step, and the two cases in which that assignment came before the review or never came. Two repositories, and a request made again after a reassignment. A result, a question, a decision, a note and an answer to another question after the `step.done` of a diagnostic and after its `step.blocked`. Next to each move that is settled stands one that is not.
  - `TestPendingR1AC1`: the first two cases of the table in the introduction, where `inbox` says `nothing new` and the moves are there. Each kind of move is shown to its actor and to no other, for the assistant, the orchestrator and a worker. `test` blocked and `integration` reviewed are the assistant's, `integration` blocked and `verify` paused the orchestrator's. `help` lists the command for every role.
  - `TestPendingR1AC2`: with the text of the command, the example of the acceptance check, reading after every event: `integration` with a blocker and `test` closed, then `verify` assigned, then `integration` assigned again. A blocked `test` stays open after an assignment of `verify`, and a paused `verify` after one of `test`. `delivery.merged` ends the moves of all round steps.
  - `TestPendingR1AC3`: number, local time, scope and age of each kind of move, with the audience of a question and whether it blocks, and the last requested commit of a repeated merge request with the first number and age. After a hold and a resume an older move has both ages, and one asked for later has one. The text names `factory show` for reading more.
  - `TestPendingR1AC4`: a blocked step and a blocked diagnostic, each with a blocking question to the operator, and a clean round 0 whose approval is asked for with `factory ask --approval`, which asks the assistant. Each question stands with its number and its audience next to the orchestrator's move while it is unanswered, and is gone after the answer while the move stays. A question that does not block, and one about another item, are not there. The assistant has each question as a move.
  - `TestPendingBeside`: the first seven rows of "Beside Health", with a hand-written answer for `pending` and for Health. Among them:

    | Log, in minutes | `pending` of the assistant at 60 | Health at 60 |
    | --- | --- | --- |
    | every item merged; `verify` assigned at 0, `test` at 1; `verify` done at 10, `test` at 20 | `verify` 50 min and `test` 40 min | what follows `test`, 40 min |
    | the same, with `test` assigned at 15 | `test` 40 min alone, and `verify` settled by the assignment of `test` | the same as above |
    | `verify` assigned at 0 and done at 10; the last item merged at 30 | `verify` 50 min | what follows `verify`, 30 min |

    The orchestrator has none of these three. In a fourth log a clean round 0 of a design closes at 10 and is approved at 30: at 60 the orchestrator has the review with 50 min, and Health gives its wait 30 min.
  - `TestPendingR4AC1`: an invalid line, a log that cannot be read, a cut last line and an empty log, with exit status, message and no list for the first two.
  - `TestPendingR4AC2`: one open move of each kind, then a hold, `round.closed`, a regular file `state/closed`, and hold and close together: the word for held or closed, no move, no `no open move found`, exit 0. After `resume` the moves are back.
  - `TestPendingR4AC3`: each caller of the acceptance check, with the exit status and the message of `inbox` on the same round beside those of `pending`.
  - `TestPendingR4AC6`: the last part for each role with no move and with one, line by line. With four queued items, and with every item merged and no round step assigned. Never `nothing to do`.
  - Mutations for the review: take away each condition of the rule that settles a result, one at a time; ask for open findings only at the assignment and not at the leaving; give a stopped `test` to the orchestrator; settle a blocked diagnostic with a question; count an age from an approval. Each fails a test above.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestPending(Moves|R1AC[1-4]|Beside|R4AC[1236])$' ./internal/wait ./internal/cli | awk '{print} /^--- PASS: TestPending(Moves|R1AC[1-4]|Beside|R4AC[1236]) /{if(!seen[$3]++)n++} END{exit n!=10}'"]
      expect_output: "--- PASS: TestPendingBeside ("
      covers: ["R1.AC1", "R1.AC2", "R1.AC3", "R1.AC4", "R4.AC1", "R4.AC2", "R4.AC3", "R4.AC6"]

- [ ] 2. Show what was settled before it was seen, and hand-offs with no sign of arrival
  - Requirements: `R1.AC5`, `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `NFR2`, `C1`, `C2`
  - Design: What was shown, The text
  - Add `PeekPrompted` to `internal/cursors/cursors.go`, and to `internal/cli/pending.go` the settled events, the hand-offs, the events new for the orchestrator, and the lines on what is unknown.
  - `TestPendingR1AC5`: the fifth case of the table in the introduction, in both lists of the first agent and of the second. With five and with seven settled events: the last five, and `2` others in the second case. After an `inbox` the list is gone. A cursor that is ahead of the events in memory, as after a wait that printed between the two readings: the test gives the older events with the newer log on disk, and nothing is unknown.
  - `TestPendingR2AC1`: a prompt that the fake Core refuses, read by both supervisors and by a worker, who does not get the list. It ends after an `inbox` of the holder, and in a second log after an event of the holder in that scope, and not after one in another scope. A delivered prompt and a step that its holder assigned to itself are never in it. One case fixes the order of the two readings: a pipe stands in the scratch round in place of the prompt record of the holder, as `parkBoard` of the package does with the log. Once the reading waits there, the test moves the cursor of the holder past the assignment and closes the pipe, and no hand-off is listed. The wait for the reader has a limit, and the cleanup lets a reading that still waits go on.
  - `TestPendingR2AC2`: under the hand-off, the words of the design with the name of the holder, and neither `failed` nor `lost`. The output has none of the commands `factory assign` and `factory agents send`. The line of the event names its type, `item.assigned`, as `inbox` does.
  - `TestPendingR2AC3`: two closed steps give 2, the number of the first and its age. An `inbox` of the orchestrator ends it, and an answer whose prompt was delivered does not count. The orchestrator counts also when it is not ready. A roster without an orchestrator, and one that cannot be read, each have their line.
  - `TestPendingR2AC4`: for a holder, for the orchestrator and for the caller: a cursor with a word, a cursor past the last event, and a prompt record that cannot be read. The line names the agent, the file and the cause, no arrival is claimed for that agent either way, the open moves are there and the exit status is 0. A file that does not exist counts as nothing shown.
  - `TestPendingNFR2`: a decision, a reason and a question that hold an erase-line sequence, a carriage return, a bell and U+009B, each in a line that the command prints. The output has no control character but the ends of its lines, U+FFFD stands in each place, and a text of 300 characters is cut to 200. `inbox` prints the same events as before.
  - Mutations for the review: read the cursor before the prompt record; take a file that does not exist for a damaged one; take a cursor ahead of memory for one past the end; list a hand-off after its holder wrote in that scope. Each fails a test above.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestPending(R1AC5|R2AC[1-4]|NFR2)$' ./internal/cli | awk '{print} /^--- PASS: TestPending(R1AC5|R2AC[1-4]|NFR2) /{if(!seen[$3]++)n++} END{exit n!=6}'"]
      expect_output: "--- PASS: TestPendingR2AC4 ("
      covers: ["R1.AC5", "R2.AC1", "R2.AC2", "R2.AC3", "R2.AC4", "NFR2"]

- [ ] 3. Say whether a wait runs, and hold none back
  - Requirements: `R3.AC1`, `R3.AC2`, `R3.AC3`, `R4.AC2`, `R4.AC4`, `R4.AC5`, `NFR1`, `C1`, `C2`, `C4`
  - Design: The look at a wait, Failure Modes And Tradeoffs, Verification Plan
  - Add `Look` to `internal/cursors/cursors.go`, with the lines after the lock is taken shared with `Lock`, and the lines on waits to `internal/cli/pending.go`.
  - `TestPendingLook`, in `internal/cursors`: every row of the table in "The look at a wait". The mark is missing, free with `4242`, or held with `4242`, `0`, `-1`, `1`, a word and nothing, or it is without permission. The lock is free, held by another, removed or without permission. A missing mark opens no lock. A removed lock is an error and is not made again. `Lock` still makes it, and calls its hook as before.
  - `TestPendingR3AC1`: the line of each of those rows for the caller, with its one file and its cause. `kill 4242` stands only at a held mark with that number.
  - `TestPendingR3AC2`: only the orchestrator waits: the assistant reads one running and none of its own, with no command. The orchestrator reads nothing about a wait of the assistant.
  - `TestPendingR3AC3`: the sentence of the design at every running wait, and nothing that says that somebody watches or that a chat will be called.
  - `TestPendingR4AC2Whole`: a round with an open move, a hand-off, a new event for the orchestrator and a running wait. Held, and then closed: the line on the wait is there, and none of the others.
  - `TestPendingR4AC4`: a round with something to show in every part. Content, times and names of all files are the same after two runs for every role, also without `state/cursors`, with a lock file removed and with a held mark. The fake Core got no input. The next `inbox` prints the events that the test has written out.
  - `TestPendingR4AC5`: the hook stops a reading while it holds the lock. A wait of the same actor that starts then is not refused, and returns once the event recorded meanwhile. A wait that ran before and finds an event does the same. In the other order the test holds the lock, and the reading ends with unknown before the lock is released. A wait of another actor goes on during each.
  - `TestPendingUnknown`: with no command in any of them. *For a moment:* a prompt that Core does not confirm, read while it holds the lock and after it. *For good:* a mark held with `0`, while an old wait has consumed the answer: Core gets no prompt, and the answer is in the Decisions of `board/STATUS.md`. A lock that stays busy without a held mark: the answer sends its one prompt after the present limit, and the line names the lock.
  - `TestPendingNFR1`: the calls at the fake Core for a registered worker are those of `inbox`, `hello` and `terminal.get`, as many. An assistant outside Core makes none. Both run with an empty search path.
  - `TestPendingProcess`, with the compiled CLI: `pending` says that none runs, then gives the process ID of the wait that the test started, and again none after `SIGKILL`, while the mark file is still there. The same for a wait that ends at its limit.
  - Mutations for the review: make the lock file in `Look`; wait for the lock; print a command for the wait of another; take a held `0` for a running wait; test the mark without the lock. Each fails a test above.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestPending(Look|R3AC[123]|R4AC2Whole|R4AC[45]|Unknown|NFR1)$' ./internal/cursors ./internal/cli | awk '{print} /^--- PASS: TestPending(Look|R3AC[123]|R4AC2Whole|R4AC[45]|Unknown|NFR1) /{if(!seen[$3]++)n++} END{exit n!=9}'"]
      expect_output: "--- PASS: TestPendingR4AC5 ("
      covers: ["R3.AC1", "R3.AC2", "R3.AC3", "R4.AC2", "R4.AC4", "R4.AC5", "NFR1"]
    - command: ["go", "test", "-v", "-count=1", "-timeout", "240s", "-run", "^TestPendingProcess$", "./internal/cli"]
      expect_output: "--- PASS: TestPendingProcess ("
      timeout: 5m
      covers: ["R3.AC1"]

- [ ] 4. Document how to come back, and follow it once
  - Requirements: `R3.AC4`, `R3.AC5`, `R3.AC6`, `C4`, `C5`
  - Design: Coming back, Waking, The texts, Verification Plan
  - Change the role with the texts above, and `assets/factory/PLAN.md`, `SKILL.md`, `references/running.md` and `references/lessons.md` as "The texts" of the design says. Add `pending` to the recipe on pending hand-offs of `.agents/skills/verify-factory` and to the two lists that name its commands. Every sentence that `slim-review` and `herdr-observers` fix stays word for word.
  - `TestPendingTextsR3AC4`, in `internal/setup`, on a round that `init` makes and on the guide and the skill: the trial with `factory wait --limit 5`, that it needs no message, and that what the wait printed is read. What to do without waking, in the guide, the role and the plan. Read, act, start the next wait, and then end the turn. The version on which waking was seen, and that for pi and other CLIs it was not verified.
  - `TestPendingTextsR3AC5`: the assistant's order in the guide, the skill and the plan, and the three texts of the role word for word, each in its section, with the steps found in their order. The three rules on an old event, on a move that waits for a person and on a prompt without confirmation. For a lasting unknown: no process ended, no wait started, one question. `agents read` when the round stays held. The role names none of the commands `bin/factory agents up`, `bin/factory agents add` and `bin/factory serve`; its present sentence on what `serve` does stays. It no longer says "the one case in which you may".
  - `TestPendingTextsR3AC6`: the guide and "Wait for what is yours" say to run `pending` after every return and every timeout, with the reason.
  - `TestPendingTextsC5`: each text that `C5` lists names the command, and the recipe and its two lists do.
  - In each of these four tests, a copy of the text without one statement fails the same check, for every statement.
  - `TestPendingR3AC6`, in `internal/cli`: the review of the integration closes with one blocker. The assistant's wait ends at its limit with nothing new, and its `pending` lists that review.
  - `TestPendingOrder`, with the compiled CLI. The test writes the scene to the log, and runs every documented step as its actor. The scene's `team.tsv` names the orchestrator so that the documented `agents send orchestrator` finds it, which the present fixture does not. It writes down which event each output has to show, and checks the order of the outputs and of the starts of the waits.
    - *Held:* a merge request, a question to the assistant and a paused `verify`, all shown before the hold. After the Resume prompt and `resume`, the assistant is shown the first two and the orchestrator the third, each before its new wait starts. While the round is held, `pending` says so.
    - *An old wait,* once for each supervisor: `pending` gives the process ID of the child that the test started. The child ends, and the next reading says that none runs. An event recorded after the last reading, a closed step for the orchestrator and a question for the assistant, is returned by the new wait, once. An answer whose prompt was delivered to the orchestrator is not printed again.
    - *Only the assistant was lost:* the orchestrator's own wait runs when the Resume prompt comes. It starts no other, none is refused, and that wait returns the next closed step once.
  - Mutations for the review: leave the new wait out of the order in a copy of each text; start the new wait before the last reading, in the test; put `resume` before the look at the old wait in the role. Each fails a test above.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestPending(TextsR3AC[456]|TextsC5|R3AC6)$' ./internal/setup ./internal/cli | awk '{print} /^--- PASS: TestPending(TextsR3AC[456]|TextsC5|R3AC6) /{if(!seen[$3]++)n++} END{exit n!=5}'"]
      expect_output: "--- PASS: TestPendingTextsR3AC5 ("
      covers: ["R3.AC4", "R3.AC5", "R3.AC6", "C5"]
    - command: ["go", "test", "-v", "-count=1", "-timeout", "240s", "-run", "^TestPendingOrder$", "./internal/cli"]
      expect_output: "--- PASS: TestPendingOrder ("
      timeout: 5m
      covers: ["R3.AC5"]
