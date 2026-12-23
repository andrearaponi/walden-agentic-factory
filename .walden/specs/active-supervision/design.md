---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-23T14:25:26Z
last_modified: 2026-12-23T14:25:26Z
approved_fingerprint: sha256:b6bf779bfa99d50418ea999f26b6b3f0ee1e3f00b173b3900134aee6189a3a58
source_requirements_approved_at: 2026-12-23T08:52:03Z
source_requirements_fingerprint: sha256:986fc4ecaf5076fe6f4d2bd26fe386d3a99cfc6493d0c65826dcf7734df05926
---

# Feature Design

## Architecture

`factory pending` reads the files of the round once, works out the moves in memory, prints them and ends. It keeps nothing.

| Part | What changes |
| --- | --- |
| new `internal/wait/moves.go` | the table of moves, as one pure function over the events: who has a move, what asked for it, what settled it |
| `internal/wait/events.go` | the private `data` also reads the ID and the severity of the findings of a review |
| `internal/cursors/cursors.go` | two readings that make no file: `Look`, whether a wait runs, and `PeekPrompted`, the delivered prompts |
| new `internal/cli/pending.go` | the command: the checks of `inbox`, the reading and the text |
| `internal/round` | the test for a closed round moves here from `internal/status/pending.go`, unchanged, as `Closed` |
| the texts of `C5`, the role, the plan template, `references/running.md` | the order for coming back, and waking |
| `.agents/skills/verify-factory`, the recipe on pending hand-offs and the two lists that name its commands | how to drive the command |

`inbox`, `wait`, `status`, the page and the log stay as they are. The command is registered like the others, for every role, next to `inbox`, so `help` lists it by the present rule.

### The moves

`Moves(events)` applies the events one after the other to one `board.State`. After each event it asks of every open move whether this event settled it, then whether the event asks for a new one. So each settled move knows the event that settled it, and no second pass is needed.

The five readings that `C2` names stay where they are decided today:

| Reading | Whose rule |
| --- | --- |
| a step is open and working | `Step` of the state: same `Seq`, status `working` |
| a question is unanswered | `Answered` of the state |
| a merge request is open, and which one was the first | `round.OpenMerges` on the events so far |
| an event is new for an actor | `wait.For`, `wait.Fresh` and `wait.CheckCursor` |
| a wait runs | `cursors.Locked.Running` |

Only what settles a result is new. It is the table of the requirements:

- a result of an item is settled by the next result, `item.assigned`, `merge.requested`, `merge.done` or `item.dropped` of that item. A `step.done` of a `diagnostic-only` item is also settled by a question or a decision about it;
- a result of a round step is settled by the next result or assignment of the same step, or by `delivery.merged`;
- a result that is the assistant's also remembers whether another round step was assigned after it. When it has, and the result is a `step.done` or a review of which no blocker and no major is open, the event at hand settles it. That one condition gives both orders of `R1.AC2`: the last blocker left before the assignment, and after it. The findings are those that this review opened, with the state that the board gives them now.

A move belongs to the holder of a step by name, or to the role `orchestrator` or `assistant`.

### What was shown

For an actor, the command reads the prompt record first and the cursor second, both without a lock. A wait moves its cursor before it drops the records behind it, so this order never misses an event that was shown.

The cursor can be ahead of the events in memory, when an event was appended and shown after the log was read. Then the log is read once more, only to judge that cursor. If the cursor is past the new end too, the answer is unknown.

- *Settled before it was seen* (`R1.AC5`): the events new for the caller that asked for a move of the caller that is settled.
- *No confirmed arrival* (`R2.AC1`): an open move of work whose assignment is new for its holder, when the holder has recorded nothing in that scope since. An actor's own events are never new for it, so a step that an agent assigned to itself is not there.
- *New for the orchestrator* (`R2.AC3`): counted for the first agent of `team.tsv` with that role, ready or not: a lost orchestrator is a case to show. When there is none, or the file cannot be read, a line says so.
- *Unknown* (`R2.AC4`): one line for each agent, with the file and the cause, outside the list of hand-offs. The rest of the answer stays.

### The look at a wait

`Look(actor)`:

1. No mark file: no wait runs. Nothing else is opened.
2. It opens the lock file of the actor without the flag that makes it, and tries the lock with the present call that does not wait. A lock that another holds is `ErrBusy`. A lock file that is gone is an error, and stays gone.
3. With the lock it asks `Running`, the present test, and releases the lock.

`Lock` and `Look` share the few lines after the lock is taken: they call the hook `AfterLock`, which only tests set, and give the `Locked` that `Running` needs.

A wait makes its mark only under that lock. So a wait that starts or prints during a look waits for the lock and goes on (`R4.AC5`). Without the lock, the test for the mark could make a starting wait fail. A wait that a signal ends gives its mark back without the lock. The file stays, and the look finds either a wait that still runs or none.

What is printed:

| `Look` says | Text | Command to end it |
| --- | --- | --- |
| no mark, or a mark that nobody holds | none runs | no |
| held, with a whole number above 1 | runs, process N, and that this does not show that a chat will be woken | `kill N`, only for the caller's own wait |
| held, with anything else in it | unknown | no |
| busy lock | unknown: another command holds the lock, a prompt on its way does so for up to 10 seconds, read again | no |
| any other error | unknown, with the cause | no |

The third row is the one difference from `wait` and from the commands that send a board prompt, which read such a mark as a running wait. It holds for both waits that the assistant sees. `Running` and the refusal of a second wait do not change.

Each unknown line names the one file that it is about, by its path in the round: the mark when it is held without a number, the lock when that is busy, or the file that could not be opened, with the cause.

### The text

In this order: the waits, for the assistant and the orchestrator; then that the round is closed or held, and nothing more; or else the open moves, what was settled before it was seen, the hand-offs, the events new for the orchestrator, and what the list does not cover. A worker gets the open moves, the settled ones and the last part.

```
wait of assistant: runs, process 4242. This does not show that a chat will be woken. To end it without moving its cursor: kill 4242.
wait of wf-orchestrator: none runs
== Open for assistant
  #61 14:02 wf-orchestrator question.asked A question 7 for operator blocking
      Ship it without the second format?
    open for 2 h 5 min (12 min since resume)
  factory show A
== Hand-offs with no confirmed arrival
  #64 15:50 wf-orchestrator item.assigned B design to wf-spec
    17 min. The text may have arrived. To check: factory agents read wf-spec, or the factory inbox of wf-spec itself
events new for wf-orchestrator: 1, the oldest #66, 4 min
Not in this list:
  answers and decisions: the Decisions of board/STATUS.md
  ...
```

- The lines of an event are those of `wait.Lines`, and the line that names `factory show` is `wait.ShowLine`. Ages use `round.LastResumeTime` and the words of `status.AgeWords`.
- Under a move stand its age, the last requested commit of a merge, and, for the orchestrator's move on an item, each unanswered blocking question of that item with its audience.
- With no open move the text is `no open move found`, followed by the same last part.
- Every line goes through one function that writes U+FFFD in place of each control character and of the two Unicode line separators.
- The text is complete before the first byte is printed, so a refusal prints no list.

### Beside Health

`C3` asks for both rules on the same logs, and for a judgement by the roles. A prototype of `Moves` ran beside `round.Moves` of `factory-health` on 3000 random logs that the board accepts, with two product items, one diagnostic and all three round steps, and on the log of a real round of 905 events. The review ran both after every event of 20,000 other random logs, and at 230 points of a real one, and compared the ages too. These differences were seen. Samples do not prove that there is no other kind:

| Only in, or different | What the roles and the guides give | Judgement |
| --- | --- | --- |
| `pending`: a result of an item with an open blocking question | the orchestrator resumes the item after the answer | meant, the question stands next to it |
| owner of a blocking question to the operator: the operator in Health, the assistant here | the assistant brings it and records the answer | meant |
| `pending`: a question that does not block | the same | meant |
| `pending`: the result of a diagnostic | the orchestrator reports it once and asks keep or drop | meant |
| `pending`: a finished round step while items or another round step are open | the assistant decides the next round step | meant |
| two round steps have finished and nothing else is open: `pending` lists both results, Health one move, after the step closed last | the assistant reads both results before it chooses the next step: a failure of the first is not answered by the second | meant |
| the age of the same move, after an approval or an answer: `pending` counts from the result, Health from that event | the orchestrator has had the item since the result. Health asks since when nothing else holds the item back | meant, `C3` names it |
| `pending`: a review that ends after the merge request or the merge of its item | a finding goes back through the orchestrator | meant. A review leaves the phase as it is, and Health names no next step for an item that is ready, integrated or delivered |
| Health: a step still stopped after a merge request or a merge of its item | the orchestrator has decided, by asking for the merge | meant, the merge has a move of its own |
| Health: a round step still stopped after `delivery.merged` | the assistant closes the round | meant, Out Of Scope and the text name the close |

None of these shows a move that is missing, given to somebody else, or listed after it was done. So nothing goes back to the requirements. A kind that turns up later is judged in the same way, by the roles. On the real log each of the four moves of the two supervisors is one that its role gives it. `references/running.md` tells the reader of both why they differ: Health says what holds the round and who can release it, `pending` what its caller still has to do.

### Coming back

The order of `R3.AC5` stands in full in the guide for the assistant, and in the role for the orchestrator. The skill and the plan template have the short form of the assistant's order. What brings the next event, for each state of the caller's wait after the first `factory pending`:

| The caller's wait | Assistant | Orchestrator |
| --- | --- | --- |
| none | its new wait | its new wait. Until then, the prompt of an assignment or an answer |
| of a lost session | the caller ends it, reads again, then as above | the same |
| its own, still running | that wait. On a held round the assistant first ends one with a long limit, because a resume does not end it | that wait |
| unknown for a moment | the caller reads again, then one of the rows above | the same. The prompt that held the lock is itself the event |
| unknown for good | the operator, whom it tells in the chat. It reads `pending` at the start of each turn | its own turn, below |

On a held round `pending` lists no moves. The assistant sends the Resume prompt once, then uses short waits and `pending` until the round goes on. With an unknown wait it uses `pending` alone. The Resume prompt brings the orchestrator back, because `agents send` does not depend on a wait. The orchestrator then runs `factory resume` as its role says, and from there the table holds.

*For a moment* is up to a minute: the caller reads again every 15 seconds. A prompt holds the lock for at most 10 seconds, so two readings in a row prove nothing.

*Unknown for good, the orchestrator.* What can still reach it depends on the cause, and it cannot rely on any of it:

- *A held mark without a number.* A sender takes it for a running wait and sends no prompt. A wait without a reader can take the answer.
- *A lock that stays busy.* An `inbox` whose output nobody reads keeps it, because it prints under the lock. A sender waits 10 seconds and then sends its prompt without the lock, so the answer can arrive. A new wait would hang on the lock.
- *A file that cannot be opened.* A prompt can arrive.

So the order is one for all three:

1. It ends no process and starts no wait.
2. It asks once, with `factory ask`, a blocking question to the operator. The question quotes the unknown line of `factory pending` as printed, which names the file and the cause, and says that the answer may not reach this chat. It asks a person to look at that file and at what holds it. The orchestrator does not name another file or guess at a process. The text goes into the question file and not into a shell command. The alert of `ask` is the way to a person.
3. It stays in its turn. Every few minutes it reads `factory pending` and the Decisions of `board/STATUS.md`, and acts on what they show.
4. It ends its turn only when its wait is known again, or when the answer says that a person takes over and will prompt it with `factory agents send`.

The assistant ends no process and starts no wait either. It tells the operator in the chat, with the same line, and the next message there brings its next turn.

It never asks twice, and nobody repeats a prompt that was not confirmed.

### Waking

Two facts are kept apart in the texts, because one was seen without the other. A CLI can call its chat again when a background command ends. That starts no new wait: an orchestrator was woken by its wait, ended its turn without the next one, and a step that closed 20 seconds later stayed unread. The assistant noticed it 8 minutes later and sent the orchestrator one prompt. In that state `pending` shows the assistant that no wait of the orchestrator runs, and one new event with its age.

- *The trial:* run `factory wait --limit 5` in the background, end the turn and write nothing. If the chat goes on by itself, read what that wait printed. If it does not, tell the operator, wait inside the turn with a short limit, and run `factory pending` at the start of each turn.
- *What was seen:* Claude Code 2.1.357, 2026-12-23. An ordinary `factory wait --limit 3600` of an orchestrator read three events, printed the one that was for it, and ended with exit 0. The chat went on without a message from anyone. The record is kept with the review of this feature. For pi, and for any other CLI, the guide says that waking was not verified.
- *After each wake:* read, act, start the next wait, and only then end the turn.

### The texts

| File | Change |
| --- | --- |
| `assets/factory/roles/orchestrator.md` | one new line in "Hold and resume", the order and the unknown wait. In "Never leave work in flight", inside the present line: what to do when Claude Code does not call back, and the next wait before the turn ends |
| `assets/factory/PLAN.md` | in "Hold and resume" the short order of the assistant. In the orchestrator's wait on Claude Code the same two points |
| `SKILL.md` | "Wait for what is yours", "Stop and resume", the row of `bin/factory` |
| `references/running.md` | section 1: the wait, the trial, `pending` after every return and timeout with the reason of `R3.AC6`, and why Health and `pending` differ. Section 10: the assistant's order, before "Resuming" |
| `references/lessons.md` | the row on waking in section 11 |

The role has 79 lines and `tests/lint.sh` allows 80, so the new line is the last one there is. Every sentence that `slim-review#R3` and `herdr-observers` fix stays word for word. The line for `CHANGELOG.md` goes with the record of this item.

### Files that other features change too

| File | Other feature | First |
| --- | --- | --- |
| all of the above | `herdr-observers`, `factory-health` | those two. Their reviewed text is the base of this design |
| `internal/status/pending.go`, from which the test for a closed round moves | `launch-safety`, whose design makes the same move | either. The move is a commit of its own. The second one merged drops its own and calls the function that is there |
| `references/running.md`, `SKILL.md`, `assets/factory/PLAN.md` | `launch-safety` | either. Other sections |

## Options Considered

1. **One walk that asks the existing rules after each event (chosen).** It gives the settling event at no extra cost.
2. **A walk with its own memory of steps, questions and merges.** An earlier trial did this. It repeats the rules of `OpenMerges` and of the board, which `C2` forbids.
3. **The open moves from the final state, and a search for what settled them.** The state does not keep when a step stopped, a decision was taken or a delivery came. It would need the events anyway, and two passes.
4. **`round.Moves` of Health with a filter.** It answers another question. It lacks the work of a holder, the questions that do not block and the settling events, and its answers differ as "Beside Health" shows.
5. **`Store.Lock` for the look,** after a check that both files are there. `Lock` makes a file that is missing. One that is removed between the check and the call would come back, and `R4.AC4` forbids that.
6. **A repair of `Running` for a mark without a valid number.** It would change the refusal of a second wait, which `factory-wait` fixes.

## Simplicity And Elegance Review

- One pure function holds the only new rule. The command around it prints.
- No option, JSON form, stored file, event, prompt, process or dependency.
- The lines, the commands to read more, the ages and the refusals are those that exist.
- The hint to read again stands in the answer that needs it, so no text has to explain lock files.
- `pending` and Health share facts and no rule, because their questions differ.

## Failure Modes And Tradeoffs

- **The walk is quadratic,** because `OpenMerges` reads the events so far. It is asked only after an event of an item, and a question is looked up only after an answer. The prototype took 40 ms on 905 real events, with the reading of the log, and 22 ms on 1500 random ones without it.
- **A prompt on its way** has no record yet. Its assignment can be listed for some seconds as not confirmed. The text says that it may have arrived, and its age shows that it is new.
- **A process ID can be reused** after the output. The order says to use only the command just printed. The mark is held at the reading, so the number is that of a live wait.
- **An assistant that is stopped during its look at the orchestrator's wait** holds that lock until it goes on or ends, as an `inbox` with blocked output does today. The kernel frees it at any death.
- **A wait that runs without a reader** cannot be told from a good one. The text says so at each running wait.
- **A lasting unknown costs the orchestrator its turn.** That is better than an answer that nobody brings. The question gives a person the way to end it.
- **The list can be long** after a long absence. It is not cut, because a cut list would hide a move. Only the settled events are limited to five.
- **The last free line of the role is used.** A later feature that needs one has to make room.

## Verification Plan

Tests run in process on the fixture of `internal/cli`, with its clock and its fake Core, wherever that is enough. Expected owners and settling events are written by hand from the roles and from the table of the requirements, never taken from `Moves`.

- **The table.** One log for each scope and result with its owner, and one for each settling event of each row, read before and after it. Taking away any one condition of the rule has to fail a case.
- **Beside Health.** The logs of the first seven rows of "Beside Health", with a hand-written answer for each of the two commands. Two are small and new: `verify` and `test` both assigned and then both done, where `pending` has two results and Health one move; and an implementation that is done, then an approval some minutes later, where the two ages differ.
- **The look.** The test stops a reading through the present hook `AfterLock`, then starts a wait, and in a second case lets a running one find an event. For the other order the test holds the lock.
- **Processes.** The compiled CLI with the fake Core of `internal/herdr/herdrtest`: a wait that is killed with `SIGKILL`, and the documented order in a held round, in one with an old wait, and in one where only the assistant was lost. Each process ends within a limit.
- **Unknown wait.** In each case `pending` gives no command and names only its own file:
  - for a moment: a prompt that Core does not confirm, read during it and after it;
  - for good, a held mark with `0`, with an answer that an old wait has consumed: no prompt is sent, and the answer is in the Decisions;
  - for good, a lock that stays busy while no mark is held: the answer sends its one prompt after the present limit, and the line names the lock and not the mark;
  - a mark that cannot be opened, and a lock file that was removed, which is not made again.
- **Texts.** A test on a round that `init` makes reads the role, the plan, the guide and the skill for the statements of `R3.AC4` to `R3.AC6`, and checks that the role names no command of the assistant alone. Changed copies without one statement have to fail.
- **Existing contracts.** The tests of `factory-wait`, `factory-status`, `factory-health` and `slim-review` are not edited. The prototype passed all 586 tests of `internal/cli` and those of `cursors`, `wait`, `round`, `status`, `setup`, `board` and `eventlog`.

What the prototype showed, beyond that: its moves and their settling events were the same as those of a model that another reader had written from the requirements alone, on 3000 random logs with 63,910 moves. When 50 of the logs were changed, that comparison found all 50.

### Testability Matrix

Mode: review of the drafted design. Language: Go 1.22, standard library, tests with the fixtures of the repository. Footprint: `internal/wait/events.go`, `print.go`, `run.go`; `internal/cursors/cursors.go`; `internal/cli/inbox.go`, `actor.go`, `prompt.go`, `append.go`, `wait.go`; `internal/round/merges.go`, `helpers.go`, `progress.go`; `internal/board/state.go`, `apply.go`; `internal/status/pending.go`, `health.go`; the texts of "The texts".

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | events of each scope and result, cursors at the end of the log ("The moves") | output of `pending` for each role | owners written by hand from the roles | example | inner loop | none |
| `R1.AC2` | each settling event, in both orders for a review | output before and after | the table of the requirements | example | inner loop | none |
| `R1.AC3` | events at set times, a hold and a resume, the test clock ("The text") | output | times and ages stated in the case | example | inner loop | none |
| `R1.AC4` | questions of each audience, and an approval that is asked for | output for both supervisors, and Health | the acceptance check, and the roles | example | inner loop | none |
| `R1.AC5` | a reassigned step with an old cursor, then an inbox ("What was shown") | output | the acceptance check | example | inner loop | G1 |
| `R2.AC1` | an assignment whose prompt the fake Core refuses | output for each role | the acceptance check | example | inner loop | none |
| `R2.AC2` | the same | output | words that must and must not be there | example | inner loop | none |
| `R2.AC3` | two closed steps, an inbox, a delivered answer | output for the assistant | counts of the acceptance check | example | inner loop | none |
| `R2.AC4` | damaged cursors, a prompt record that cannot be read | output and exit status | the acceptance check | example | inner loop | none |
| `R3.AC1` | a wait that starts, ends and is killed; marks written by the test ("The look at a wait") | output | the process ID that the test started, and the table of the look | example | checkpoint | none |
| `R3.AC2` | a wait of the orchestrator alone | output for both supervisors | the acceptance check | example | inner loop | none |
| `R3.AC3` | a running wait | output | words that must and must not be there | example | inner loop | none |
| `R3.AC4` | the texts of the skill ("Waking") | the files of a new round | the statements of the acceptance check | example | inner loop | G2 |
| `R3.AC5` | the texts; the documented steps on three rounds ("Coming back") | the files; what each actor was shown | statements; the events that the case recorded | end-to-end, because the order spans processes of two actors | checkpoint | none |
| `R3.AC6` | the texts; an integration review with a blocker | the files; the end of the wait, then `pending` | the acceptance check | example | inner loop | none |
| `R4.AC1` | an invalid line, a log that cannot be read, a cut line, no events | exit status and output | the acceptance check | example | inner loop | none |
| `R4.AC2` | a hold, a close by event, a close by file, both | output and exit status | the acceptance check | example | inner loop | none |
| `R4.AC3` | the callers that `inbox` refuses | exit status and message, beside those of `inbox` | the acceptance check | example | inner loop | none |
| `R4.AC4` | two runs for every role, also without `state/cursors` | content, times and names of all files; inputs at the fake Core; the next inbox | equality before and after | example | inner loop | none |
| `R4.AC5` | a reading stopped in its look, and a lock held by a wait | end and output of the wait and of the reading | the acceptance check | example | inner loop | G3 |
| `R4.AC6` | no move, one move, each role | output | the statements of the acceptance check | example | inner loop | none |

- G1, `R1.AC5`: controllability. An event that is appended and shown between the reading of the log and that of the cursor depends on timing. Change: none in the design, a platform control. The test gives the function that reads "What was shown" the older events, with the newer log and cursor on disk. Accepted.
- G2, `R3.AC4`: controllability. No test can make a CLI wake its chat. Change: none. The observation of a supervisor's own chat is a manual record, made already ("Waking"), and the proof covers the texts. Accepted.
- G3, `R4.AC5`: controllability. The moment of the look depends on timing. Change: `Look` reaches the present hook `AfterLock` of `internal/cursors/cursors.go#Store` through the lines that it shares with `Lock` ("The look at a wait"). Accepted.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | "The moves", "The text" and "Beside Health"; the tests of the table |
| `R2` | "What was shown"; tests with refused prompts and damaged files |
| `R3` | "The look at a wait", "Coming back", "Waking" and "The texts"; tests of the marks, the texts and the order in use |
| `R4` | "The look at a wait" and "The text"; tests of refusals, held and closed rounds, unchanged files and both orders of the lock |
| `NFR1` | the calls at the fake Core compared with those of `inbox`, for a worker and for an assistant outside Core, with no program in the search path |
| `NFR2` | the one function that writes a line; a decision, a reason and a question with the four hostile sequences, and no control character in the output |
