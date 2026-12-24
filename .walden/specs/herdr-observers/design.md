---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-22T23:51:24Z
last_modified: 2026-12-22T23:51:24Z
approved_fingerprint: sha256:a9a7ebbb5df44a4ff9003740e3268cbca71d5b64e93176efccedc593d0159e90
source_requirements_approved_at: 2026-12-22T20:39:36Z
source_requirements_fingerprint: sha256:9c4d689acaa9c2b8cd7d4d6fd5c174bd0d9fdaa3e2f1c98503bc260ea7525985
---

# Feature Design

## Architecture

The ownership check stays as strict as it is. The change is that every refusal knows its cause. One classification in `internal/herdr` decides the state of the worker's own terminal, one text gives its cause and next step, and one new command writes the commands for a person to a private file. The list, the status, the page, the waits, `serve` and `close` consume the classification and never derive the state themselves.

```text
register + Core record -> Project / Target.Inspect -> Condition -> list, status, page, close
                                                             \--> wait, serve (one occurrence each)
                                                             \--> refusal text (cause, next step, local reference)
person's request -> agents commands -> state read now + selection + Core check -> private file -> relative path
```

### Condition of a registered worker

`internal/herdr/ownership.go` keeps `Presence` and `Member` unchanged, because approved tests compare them exactly. `Projection` gets two new answers for a name:

- `Condition(name)`: `Matching`, `Kept`, `Ended`, `Lost`, `Replaced` or `Unverified`, together with the word that Core reports for the root program, whether the record is finished and whether keep is set. A consumer that treats `Ended` differently for a kept record, such as `close`, has no other way to know it.
- `Conflict(name)`: the address of another live terminal that holds the name. It is empty when the holder is the worker's own address, while the worker's own terminal is live, and for a reserved launch or an own record that cannot be read. A finished record does not hold the name. So a foreign terminal next to the finished record of the worker is a conflict, as today, and so is a live terminal with the name of a team row that has no registered launch. Today `TakenBy` names the worker's own address after a keep, and the list, the status, the page and the start check report that as a conflict.

The first matching row decides. "Matches apart from keep" compares every field of the registration that `binding` compares today, except keep and the reason.

| Record at the registered address | Condition | Presence |
| --- | --- | --- |
| Matches in everything, keep off | `Matching`, or `Ended` when finished | `Live` or `Finished`, as today |
| Matches apart from keep, finished | `Ended` | `Finished` |
| Matches apart from keep, live, with a reason other than `spawn_pending` | `Lost` | `Mismatch` |
| Matches, live, no reason, keep on | `Kept` | `Mismatch` |
| Both factory labels are those of this launch, the PID is valid and differs from the registered one, live or finished, any program | `Replaced` | `Mismatch` |
| Anything else: no PID, changed labels, `spawn_pending`, the same PID with another creation time | `Unverified` | `Mismatch` |

A finished record of another process is `Replaced` and never `Ended`. An unavailable Core, a reserved launch and an absent address have no condition: they stay as today.

`binding` accepts keep only on a finished record, and only for a registered launch in `Project` and `Target.Inspect`. This is the one permission of `C2`. `Bind` stays strict, so a launch that is not registered yet stays under `factory-herdr-core#R2.AC7`. On an ended kept record `Target.Read` and `Target.Send` already refuse, because the record is not live. `Target.Kill` already sends nothing for a finished record, and `Target.Remove` sends only `terminal.rm`.

### Refusals

`Target.Inspect`, `verifyCaller` and the readiness wait of a start return `*OwnershipError` for a mismatch. It holds the name, the address, the condition, whether the launch was ready, and whether the terminal is the target or the caller. It unwraps to `ErrUnverified`, and its text begins with the words of today, `hc: unverified terminal ownership`. The wrapper `cannot verify Core caller identity` stays too. Commands, exit codes and `errors.Is` callers do not change.

Whether Core gives a resumed program the environment of its launch is not known. Without `FACTORY_LAUNCH_ID` its commands are checked by `ordinaryCaller`, which refuses them with words that name no cause. When the caller's address belongs to a registered launch and its terminal does not match, that refusal keeps its words and adds the cause and the next step for the worker's own command. So a resumed agent reads the same instruction with and without the variable.

`internal/herdr/explain.go` is the only place with the cause and the next step. Every consumer takes the cause. `agents list`, the refusals, the warnings and the reports of a wait also take the next step, in every round. `status` and the page take it only in a round that is neither held nor closed.

| Condition | Cause | Next step for the `agents` commands | For the worker's own command |
| --- | --- | --- | --- |
| `Kept` | Keep is set on its terminal, so the round refuses it. A pane of the Herdr window is one example of what sets it. | A person releases it: the local reference, or `herdr-app do terminal.park --terminal <address in that window>` when it has a pane, with the address read from `herdr-app ls`. Closing the pane, its tab or its space ends the worker. An agent does not release a worker. | The same. |
| `Lost` | Its program was lost. Core may bring the terminal back. | Look at `agents list` again. If it lasts, a person ends the terminal: the local reference. | The same as unverified. |
| `Replaced` | The program in its terminal is not the one that was registered. | A person looks first, because the terminal can hold the same agent with work in progress, and then ends it: the local reference. Then the assistant runs `agents add`. | Stop and change nothing until a person decides. |
| `Unverified` | Its terminal could not be verified. | As for `Lost`. No replacement is called safe before that look. | Leave the work as it is until the terminal is verified again or a person decides. |
| `Ended`, kept | Its program has ended and the record is kept. | `agents remove`, then `agents add`. | None: no program runs. |

For a kept launch that was never ready, the next step after the release is `agents remove` and then `agents add`, and no prompt. No row for `Lost`, `Replaced` or `Unverified` mentions a release.

The local reference in all of these texts is the command `bin/factory agents commands <name>`. A refusal, a list, a wait or a view writes no file and prints no selection.

### Commands for a person

`factory agents commands <name> [--old <address>]`, for the roles assistant and orchestrator, is the only code that prepares such a command. It reads the register and the terminal, and sends Core only the handshake and one list. The state at that moment decides what it writes:

| State now | File | Content |
| --- | --- | --- |
| Verified and live, any word, `unknown` included | `...-watch.txt` | `hc attach --observe <address>` |
| `Kept` | `...-release.txt` | `hc keep <address> --off`, and the form for a pane as text |
| `Replaced`, `Lost`, `Unverified` | `...-end.txt` | Three steps in order: `hc attach --observe`, then `hc kill`, then `hc rm`. The text says that this terminal may not hold the worker |
| `--old <address>`: a retired launch of this name in the past intervals of the register | `...-end.txt` | The same three steps for that address. They are given even when another terminal hides the state of the team |
| Ended, absent, not registered, reserved, foreign, or no answer from Core | none | Exit 1 with the reason and the next step |

Standard output is one line, the path relative to the factory folder. Standard error says what the file is for, and that a watch command was refused when the state is not verified and live. So a person who asks how to watch a kept worker gets the release and the reason, never an observer.

The file is `state/commands/<name>-<address>-<kind>.txt`. The folder has mode 0700 and must be a real folder, not a link. The file has mode 0600 and replaces the previous one through a temporary file and a rename. It gives the time, the worker, the address and the reason. It says to run the commands on the machine and with the account of the factory, and to pass on the path and not the content. Each command is one shell-quoted line, followed by the same words as a JSON array, for a window pane that starts a program without a shell.

### Selection of the Core

`internal/herdr/selection.go` builds the start of every command for a person:

```text
/usr/bin/env -u HC_TERMINAL_ID -u HC_TERMINAL_SOCKET -u FACTORY_LAUNCH_ID
  -u NAME       for each selecting variable that the factory lacks
  NAME=value    for each selecting variable that the factory has
  /absolute/path/to/hc
```

The selecting variables are `HC_SOCKET`, `HC_SESSION`, `HOME`, `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME` and `XDG_RUNTIME_DIR`. All removals come before the first assignment, because `env` reads no option after one. A variable that the factory has is set, and one that it lacks is removed, so nothing of the person's shell changes the target. In a terminal of Core the value of `HC_SOCKET` is that of `HC_TERMINAL_SOCKET`, which the identity check already uses. A control character in any of them, or a relative path in one that holds a path, gives a reason that names the variable and not its value. `HC_SESSION` is a name, not a path.

Before a file is written, the same words run with `connect` through the existing `openSession`, which compares the Core with the registered one. Another Core, or none, gives a reason and no file.

### Team commands

- `agents list` shows the worker's own address and a short state. The cause and the next step follow below the table. Rows of other workers do not change.
- `agents add` and `agents up` refuse `Ended` with a kept record and name `agents remove`. They refuse the other conditions as in the table above. An ended record that is not kept is replaced by `agents add` alone, as today. The worker's own terminal is checked before a conflict, as today. A conflict next to an ended record that is not kept refuses the launch with the present text, and no start request is sent.
- `agents remove` works on an ended kept record with the existing calls. If Core brings the terminal back before the removal, `Inspect` or Core itself refuses, the launch stays registered and nothing is stopped. The output names the old address and `agents commands <name> --old <address>`.
- `close --remove-merged` treats `Ended` with a kept record as unresolved, like every mismatch today. It reads this from the keep flag of `Condition`, because the presence is `Finished`. It adds the cause and, there, `agents remove`.
- `deliver` in `internal/cli/prompt.go` tells a refusal from a lost reply. For an `OwnershipError` it says that nothing was sent, with the cause and the next step. For a ready kept recipient it also gives one `agents send` command, shell-quoted, to run once after the release and the look at the board. A lost reply keeps the present warning.

### Status and page

`status.Agent` gets the cause and the word of Core as fields without JSON, so format 1 does not change and the page, which runs in the same process, can show them. They are filled only for a kept, lost, replaced or unverified worker and for an ended one whose record is kept. For every other worker they stay empty, because approved tests compare `Agent` exactly. `Kept` and `Unverified` give `?`. `Lost`, `Replaced` and `Ended` give `not running`. None of them gives `taken_by_pane` by itself. Where `Conflict` names a terminal, the worker is `not running` with `taken_by_pane` and the present text, as today. The live telemetry sample uses the same projection and gives the same word.

The line about nobody working takes the word of Core only for a `Kept` worker and for an `Unverified` one whose record is live. A word that is unknown counts there as today. An unverified worker whose record is finished counts as not working. So do `Lost`, `Replaced` and `Ended`, whatever the word: Core can still report `working` for another program at that address. In an open round without a blocking question, the line names the person's action for a kept or unverified worker instead of `nothing waits on the operator`. The advice to prompt the orchestrator is left out when the orchestrator is the one affected. With a blocking question the text is the present one.

In a held or closed round the line about a worker gives only the cause. The next step is added after `closed` has been read, at the one place that decides it today, so Pending and Attention still agree.

### Waits

`Watch` in `internal/wait/watch.go` gets one optional field: for each name, the launch whose keep this actor has already reported. It lives in the cursor file that a wait already writes.

- A keep drops the free spell. The first verified observation after it ends the occurrence and starts a new spell at that moment, in the same wait or a later one. The mark of an earlier block report stays, so the same block is not reported twice.
- A wait of the orchestrator reports `kept` once per occurrence for every watched worker, whatever its word and whether or not it has an open step, and ends. This does not depend on the hold.
- A wait of the assistant warns once per occurrence about a worker and goes on. For the orchestrator it reports `kept` and ends.
- `Ended`, `Lost` and `Replaced` are read as the loss of the agent, which today's `gone` already covers, once per launch. They end an occurrence.
- `Unverified` keeps today's warning once per wait, today's measure and today's `not asked`. It does not end an occurrence.
- The closing line gives `kept` or `gone` where it would say `not asked` today.

### Serve

`internal/serve/team.go` keeps the same mark for each launch in the saved watch state, which is written at once when an occurrence starts or ends. So a restart adds no second warning. A keep drops the measure, and the release starts a new one. `serve` still warns once for each launch that it cannot verify, and an earlier warning about a keep does not replace that one.

### A terminal that left the filter

A wait and `serve` subscribe by the label of the round. When that label changes, Core announces the exit to a running stream, and the reducer already marks the terminal as not verified. A stream that starts later is not told, and today a wait then calls the worker `gone`. That contradicts `R1.AC19`. The same happens when the exit is among events that Core reports as missed.

So `Follow` asks for the complete list in two cases, once for each such answer: a registered address is missing from the first answer, or a terminal that this stream has seen live is missing from the replacement after missed events. It uses a second connection and a limit of 10 seconds. A record found there is unverified, and a fact of the stream always wins over it. An address that is not found stays absent, as today.

A list that fails, or gives no answer within its limit, concerns only the addresses that were missing. They become unverified, never `gone`, and stay so until the stream gives a fact about them. The stream itself is intact: it goes on, and every other worker stays watched, as `factory-herdr-core#R5.AC6` requires. This matters because a complete list is stricter than a subscription. One malformed record of any terminal on that Core makes it fail, while a subscription isolates that record.

A normal wait sends no list. Neither does `serve` for a worker that its stream has never seen. Approved tests require both.

### Instructions

- `references/running.md`: one section for the arrangement of the window, with an observer for each worker and the dashboard in the browser or in a terminal of its own. It has a table of the actions in the window that change a worker's terminal and how each is undone. It gives the steps for a replaced, lost or unverified worker and for an old terminal that comes back. In that last case `agents list` shows `NAME TAKEN` before a new launch and `?` for the whole team after one. The advice for `?` starts with the cause in `agents list`. A bare `hc` command is replaced by the request to the factory.
- `assets/factory/roles/orchestrator.md`: the rule for `kept` and for a worker that could not be verified, and the one prompt after its return, with the exception for a prompt that was not sent. The role has a limit of 80 lines in the lint. It has 70 lines, and 75 after `intent-and-reuse`.
- `SKILL.md`: the assistant's side, which is to bring the reference to the operator, answer once the operator decides, and wake a returned orchestrator once.
- `CHANGELOG.md`, and the command lists that name the `agents` commands.

### Files shared with other features

| Feature | Shared files | Order |
| --- | --- | --- |
| `intent-and-reuse`, with `skill-discovery` and `engineering-principles` below it | `SKILL.md`, `README.md`, `references/running.md`, `assets/factory/roles/orchestrator.md`, `internal/agents/core_plan.go`, `internal/cli/agents.go`, `tests/formats.test.sh`, `tests/lint.sh` | `intent-and-reuse` first. It is implemented. This feature then starts from the merged tree and stays inside the line limits that are left |
| `launch-safety` | The start path of `internal/agents`, `internal/serve`, `SKILL.md`, `references/running.md` and some tests of `internal/cli`. Its design is not written yet | This feature first, because its design comes first. `launch-safety` then builds on `Condition` and `OwnershipError`. If it is implemented earlier, this feature takes its tree and the order is reversed |
| Later work on the status, the page and the supervision of workers | `internal/status`, `internal/web`, `internal/wait`, `internal/serve` | This feature first |

`.agents/skills/verify-factory/scripts/fake-hc.py` and `verify-factory.sh` are not changed. A frozen evaluation baseline of another feature pins their content.

## Options Considered

- **Accept a kept terminal as the worker.** It is the shortest change and removes the whole problem for the reader. Rejected by the requirements: Core can put a new process at that address, and a prompt sent between the check and the delivery would reach it.
- **More values of `Presence`.** One type instead of two. Rejected: approved tests compare `Presence` and `Member` exactly, and every `switch` that means "do not touch" would have to list five values. A new state that one of them forgets would then be accepted. With a separate condition the refusal is the default and only the explanation varies.
- **Write the file at every refusal, and print its path.** One step less for the person. Rejected: `status` writes no file, a wait writes only cursors, `serve` changes no view, and a refused command would leave a file behind. One explicit command is one place to protect.
- **Print the command on the terminal.** Shortest for a person. Rejected by `R1.AC18`: the reader is often an agent, and its tool results can be exported.
- **Give only `HC_SOCKET` in the command.** The factory often does not know a socket path, because `hc` finds the Core by itself. Fixing the same variables that the factory has, and removing the others, works in every case and can be checked with the same words.
- **An observer that the factory starts.** Out of scope: the factory opens no pane.

## Simplicity And Elegance Review

The first draft had a state for each consumer, a file written by each refusal and a store for unverified workers. All three are gone. What remains is one table for the state, one for the texts, one command and one optional field in two saved watches.

- The strict check is still one function. It gains one exception, for a finished record.
- `Condition` and `Conflict` replace the reading of `TakenBy` in the list, the status, the page and the start checks. No consumer compares a PID or a label.
- `agents remove`, `Kill` and `Remove` need no new path for an ended kept record.
- The loss reports use the existing `gone`. There is no new event, no new board state and no field in `state/terminals.json`, whose reader is strict.
- No new dependency, no new process that stays and no new protocol request. The list of `Follow` and the check of the selection each run one more short `hc connect`. The only new protocol traffic of a wait is that list, once for each answer from which a terminal is missing without an explanation.

## Failure Modes And Tradeoffs

- **A person runs an old file.** The file gives its time and tells the person to look at `agents list` first. `hc keep --off` on a released worker changes nothing. The steps that end a terminal start with a look, and the selection excludes another Core. Whether one Core ever gives an old address to a new terminal is not documented in the sources of `factory-herdr-core`. The register refuses such an address for a new launch, and the look covers a terminal that is not the factory's.
- **The state changes while the file is written.** The factory reads the state once. The person's first step shows the present one. No lock can hold Core still.
- **The file contains local paths and is readable by the account.** It is private, stays in the factory folder and is not removed automatically. It is no secret for programs of the same account, and the command shows its words in the local process list while it runs.
- **The selection does not work.** For example the program `hc` moved, or Core is stopped. The person gets the reason and no command. There is no fallback to a bare `hc`.
- **A terminal outside the filter ends during a wait.** No event arrives, so the wait goes on with `not asked` and does not report `gone`. Accepted, because an unverified record is no evidence of an end. `status` and the next wait see it.
- **The complete list is slow.** The stream keeps its facts in order while `Follow` waits for the list, so the other workers are read up to 10 seconds late. Events that Core drops meanwhile are reported as missed, as today, and the limit is far below the 45 seconds after which a silent stream counts as failed.
- **The worker's own live terminal was renamed and another terminal has the name.** The texts give the state of the worker's own terminal and not the conflict. Accepted: `agents add` refuses in both cases, and the conflict shows once that terminal has ended.
- **A worker registered after the start of a watch changes its label among missed events.** The stream has never seen it, so it reads as absent. Accepted: it needs three rare events together, every command still checks the terminal, and an approved test of `serve` excludes a list there.
- **A replaced or lost worker is reported once.** If Core brings a new process later, the state goes from lost to replaced without a second report. `status` and `agents list` show it.
- **Core brings an old terminal back after `agents remove` and `agents add`.** Two live terminals then have the name, and the whole team reads `?`. This is a known limit of the requirements. `agents commands <name> --old <address>` still works, because it needs only the register and the Core.
- **An older binary reads a newer saved watch.** `serve` of 0.10.0 refuses an unknown field. A round keeps its binary, so this happens only after a manual downgrade. The field is left out while no worker is kept.
- **Rejected in the testability review, `R1.AC17`: show whether an agent's wait is running.** Without it the assistant sends its one prompt to a returned orchestrator whose wait may already run. The role then says to act and to start no other wait. The requirements accept this, and the scratch round proves the result without the new output.
- **A model may not follow the new rules of its role.** The checks prove the texts and that the steps work in a scratch round, not the behavior of a model.
- **The window is not tested.** The repository checks use fakes for Core and never start the app. The supplementary probe of an observer, recorded in the requirements, is not a proof of the window, and this design plans no other one.

## Verification Plan

Everything runs offline, against fakes for Core, in folders of the test. No check starts a real Core, a window, an agent or an external collector. Telemetry goes to a local mock collector. Clocks are injected, so no check waits for a stall limit.

### Test tooling

- The in-memory Core of `internal/herdr/herdrtest`, with its `Before` and `After` hooks, drives both orders of a race on a barrier and lists every request that it accepted. It leaves out the event of a label exit, which Core does send (`factory-herdr-core`, `api-notes.md`). A check of that case publishes the event itself, as an approved test of `serve` does.
- The fake clock of the wait and `serve` tests drives limits and spells.
- The compiled CLI of `internal/cli` with the process fake drives what a person or an agent runs.
- One new helper for tests only: a stand-in for `hc` in `internal/herdr/herdrtest`. It passes `connect` to one of two process fakes that both have a terminal at the same address. It chooses from all eight selecting variables as they reach it: if any of them belongs to the other Core, the request goes there. So one forgotten variable is enough to fail, without a claim about the order in which the real `hc` reads them. Its negative control leaves out one of the eight at a time, and each time the other Core must receive the request. It carries out `attach --observe`, `keep --off`, `kill` and `rm` for the person. Each request is logged with its Core and its exact arguments. The existing fake script is not edited.

### Checks

| Check | Where | What it drives |
| --- | --- | --- |
| `V1` Ownership | `internal/herdr` | A table written by hand: every row of the condition table with keep on and off, live and finished, ready and not ready. The refusals of `Read`, `Send`, `Kill` and `Remove`, the texts of each row, and the historical words. A finished record of another process. A finished own record with a foreign live terminal of the same name, which is a conflict, and the worker's own live terminal, which is none. A resumed caller with and without the launch variable. A terminal outside the filter, at the start and after missed events. A list that fails, that has a malformed foreign record and that does not answer: only the missing worker becomes unverified |
| `V2` Team commands | `internal/agents`, `internal/cli`, `internal/closing` | List, add, up, read, send, remove with and without `--force`, and close, for each condition. The accepted requests of Core. Removal before and after a recovery. A keep before the launch is ready. `assign`, `answer` and `approve`, with a withheld prompt and with a lost reply. `agents add` with a finished own record and a foreign terminal of the same name: the present refusal and no start request. `agents commands` for each row of its table: each live word, kept, replaced, lost, unverified, ended, absent, reserved, foreign and unregistered, `--old` for a retired launch and for an address that never was one, and no answer from Core. The cases that write a file use the process fake, because the check of the selection starts a program. The others stay in memory |
| `V3` Views | `internal/status`, `internal/web`, `internal/telemetry/lifecycle` | Text, JSON, page and local sample for each condition. The attention lines in an open, held, closed, and held and closed round, with and without a blocking question. A kept worker whose word is `idle`, `working` and `unknown`. A lost and a replaced worker whose word is `working`, with the others free: the line about nobody working is there. A foreign terminal with the name, next to a finished own record and without one |
| `V4` Waits | `internal/cli` with the fake clock | Both roles and each condition, at the start, during a wait and between two waits. A kept worker that is free, working, blocked, erroneous or `unknown`; whose step is open, `BLOCKED` or `PAUSED`; and one with no open step. Keep and release in both orders. Held rounds, with the next step in the report. A failed list while another worker becomes `blocked`: the wait ends with that report |
| `V5` Serve | `internal/serve` with the fake clock | Once per occurrence, across a restart in each order, the new measure after a release, the other workers, and the separate warning for an unverified terminal. A failed list with an idle holder in the same team: its stall alert comes |
| `V6` Commands for a person | compiled CLI with two Cores | The four commands, prepared in the four places of `R1.AC16`, run through a shell and as separate words, from an environment in which all eight selecting variables are set for the other Core, with a space in the paths. The factory's own environment once has `HOME` and lacks the `XDG` names, as an ordinary shell does. No answer and another Core. Folder and file modes, a link in place of the folder. The person's steps: release, end and replace |
| `V7` Return to work | compiled CLI, one scratch round | The question ends the assistant's wait and the answer ends the orchestrator's. A worker whose `done` was refused closes its step after one prompt. The orchestrator reads its answer after one prompt. An unconfirmed prompt is not followed by another |
| `V8` Privacy | compiled CLI with a mock collector | A round through a keep, a loss, a replacement, an unverified worker, a removal, an observer and a question, with unique markers in the selection, telemetry on, once for each capture setting |
| `V9` With and without a window | compiled CLI | A round without `herdr-app` on the path, and one with a logging stand-in that must stay unused. Observers live, finished and removed. The dashboard stopped with `serve`, workers and observers running |
| `V10` Instructions | `tests/lint.sh` and a new round from the built binary | The required statements are in the installed files, and the present advice for `?` is gone. A person judges in review whether they are clear |

Regression: the approved tests of ownership, controls, waits, `serve`, status and close run unchanged, apart from the one line of `C5`. `factory-wait` is verified again after it. A failure in any other approved proof stops the work and goes to the operator.

### Cost

Measured on 2026-12-22 on one machine, on a scratch prototype of the classification, the waits and the selection: all Go tests took 3 min 52 s of wall time, and the format checks 9 s. The existing tests of `wait` took 23 s of that, and one check of a selection with a compiled fake about 0.5 s.

These are budgets for the new checks, not measurements. A proof that needs clearly more is split or simplified, not given a longer limit.

| Group | Budget | Loop |
| --- | --- | --- |
| `V1` to `V5`, in memory except the files of `agents commands` | 40 s with the build | inner loop, for each task the part it touches |
| `V6` to `V9`, compiled | 90 s together | checkpoint |
| `V10` | 15 s | inner loop |
| `factory-wait`, verified again after the line of `C5` | The cost of its own plan | checkpoint, once |

Disk use is bounded too. A test package builds the CLI and the stand-in once and shares them among its cases. A table of states changes the records of one round instead of installing a round for each row. At most eight scratch rounds exist at a time, and each is removed at the end of its case. A round holds one copy of the program, about 15 MB, so the rounds need about 120 MB at the peak, besides the Go build cache. This is an estimate, and the plan records the measured peak.

No proof of a task runs the whole suite. The suite and the format checks run once, on the merged tree. The plan records the measured total of its own proofs when they have run.

### Testability Matrix

Mode: review of the drafted design. Language: Go 1.22 with the standard library, Bash 3.2 and Python 3.9 for the existing script checks. Footprint: `internal/herdr` (`ownership.go`, `observe.go`, `feed.go`, `caller.go`, `core.go`, `herdrtest`), `internal/agents` (`core_plan.go`, `core_roster.go`, `core_start.go`), `internal/cli` (`prompt.go`, `core_messages.go`, `actor.go`, `agents.go`, `wait.go`), `internal/status`, `internal/web/page.go`, `internal/wait`, `internal/serve`, `internal/closing/core.go`, `internal/telemetry/lifecycle/sample.go`.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | Set keep on a registered terminal of the in-memory Core (Refusals, Status and page) | Output of the list, the status and the page | Criterion: name, own address, cause, and the forbidden statements | example, `V2` `V3` | inner loop | none |
| `R1.AC2` | The same, and as control a foreign terminal with the name, with and without a finished own record (Condition, Status and page) | JSON output and the local spool | Criterion: `?`, no `taken_by_pane`, fixed top-level keys | example, `V3` | inner loop | none |
| `R1.AC3` | Each refused command, also with keep set through `After` of the start request (Refusals) | Exit code, text and the accepted requests of Core | Criterion: cause, both releases, that an agent does not release, in all six refusals; no input, stop or keep | example, `V1` `V2` | inner loop | none |
| `R1.AC4` | Clear keep, for a ready and an incomplete launch (Condition) | Command results, register and inbox through the CLI | Criterion: same address and launch | example, `V2` | inner loop | none |
| `R1.AC5` | Put another PID in the record: a shell, a resumed agent with and without the launch variable, a finished record (Condition, Refusals) | Text, exit codes, accepted requests; then the person's three steps | Criterion and the worked condition table | example, `V1` `V2`; steps in `V6` | inner loop; steps checkpoint | none |
| `R1.AC6` | Repeated keep and release, two waits, a restart (Waits, Serve) | Warnings on standard error | Criterion: count per occurrence | example, `V4` `V5` | inner loop | none |
| `R1.AC7` | Release during a wait, between waits and across a restart, with the fake clock (Waits, Serve) | Reports and alerts with their minutes | Worked example: time counted from the first look | example, `V4` `V5` | inner loop | none |
| `R1.AC8` | Words of Core × round open, held, closed × question (Status and page) | Attention and Pending in text and JSON | Criterion: which lines, and the forbidden calls to act | example, `V3` | inner loop | none |
| `R1.AC9` | `assign`, `answer`, `approve` to a kept recipient; a lost reply as control (Team commands) | Event log, warning, requests; then the given command run as printed | Criterion: nothing sent, one command | example, `V2` | inner loop | none |
| `R1.AC10` | Keep before, during and between waits, for each word and step state (Waits) | End, report and closing line of the wait | Criterion: once per occurrence, before the limit | example, `V4` | inner loop | none |
| `R1.AC11` | Exit, kill, loss, replacement and recovery, before and during a wait, also while Core gives `working` for the program there (Condition, Status and page, Waits) | JSON, list, the line about nobody working, report and closing line | Criterion: `gone` once, `not running`, the line when the others are free | example, `V3` `V4` | inner loop | none |
| `R1.AC12` | Remove an ended kept record; recovery on the barrier before and after the removal (Team commands) | Accepted requests, register, exit code, output | Criterion: only `terminal.rm`; exit 1 and no input when it came back | example, `V2` | inner loop | none |
| `R1.AC13` | Add, up and close with an ended kept record and with one not kept (Team commands) | Exit code, text, worktrees | Criterion | example, `V2` | inner loop | none |
| `R1.AC14` | Keep on the orchestrator, round open and held (Waits) | End, report and closing line; the next wait | Criterion: at once, once per occurrence | example, `V4` | inner loop | none |
| `R1.AC15` | A live record with a reason, then finished, removed or another process (Condition, Team commands) | Exit codes, texts, accepted requests | Criterion and the condition table | example, `V1` `V2` `V3` | inner loop | none |
| `R1.AC16` | Two Cores with the same address, four places, all eight variables set for the other Core, and each one left out in turn as negative control (Selection) | Log of the stand-in: Core and exact arguments | Criterion: only the round's Core is reached | end-to-end, `V6`: only the started program shows which Core its environment selects | checkpoint | G1 |
| `R1.AC17` | One scratch round driven through the CLI (Instructions) | Ends of the waits, the board, count of prompts, installed files | Criterion | end-to-end, `V7`: the waking crosses three commands of two actors; texts in `V10` | checkpoint | G2 |
| `R1.AC18` | Markers in the selection, each capture setting (Commands for a person) | Files, outputs, board, alert log, spool and mock export | Invariant: the markers are only in the private files | end-to-end, `V8`: a leak shows only in the exported output of whole commands | checkpoint | none |
| `R1.AC19` | No PID, changed labels, `spawn_pending`, a finished record with changed labels; loss during and between waits; a failed list with a healthy worker beside it (Condition, Terminal that left the filter) | Texts, JSON, requests, reports, warnings | Criterion and the condition table | example, `V1` to `V5` | inner loop | G3 |
| `R2.AC1` | `agents commands` for a verified worker in each live word (Commands for a person) | Standard output, the file, its content | Criterion | example, `V2` with the process fake; run as written in `V6` | inner loop | none |
| `R2.AC2` | `agents commands` for each other state, a foreign and an unknown name, `--old`, no Core (Commands for a person) | Exit code, text, no watch file | Criterion | example, `V2` | inner loop | none |
| `R2.AC3` | Run the observer file (Selection) | Arguments that the stand-in received; accepted requests during preparation | Criterion: only `attach --observe` | contract, `V6`: the boundary is the command line of `hc` | checkpoint | none |
| `R2.AC4` | An unregistered terminal that runs an observer: live, finished, removed (Condition) | List, status, prompt and close, compared with a run without it | Differential: equal output | differential, `V9` | checkpoint | none |
| `R3.AC1` | A new round from the built binary (Instructions) | The installed instructions | Criterion: the arrangement is there | manual for a reader's understanding, in review; `V10` for the presence of the statements | manual | G4 |
| `R3.AC2` | The same | The installed instructions | Criterion: each listed action, its undo and both releases | manual, as above; `V10` | manual | G4 |
| `R3.AC3` | Stop the dashboard's process (With and without a window) | Register, terminals, process of `serve` | Criterion: the same as before | end-to-end, `V9`: it concerns separate processes | checkpoint | none |
| `R3.AC4` | Several observers and none | The page over loopback | Differential: equal team | differential, `V9` | checkpoint | none |
| `R4.AC1` | A round without `herdr-app` | Exit codes and results of each command | Criterion | end-to-end, `V9`: the search path belongs to the process | checkpoint | none |
| `R4.AC2` | A round with a logging stand-in for the app and an observer request | Its empty log, and the terminals that Core created | Criterion | end-to-end, `V9`, as above | checkpoint | none |

- G1, `R1.AC16`, controllability: the existing process fake has one Core and answers only `connect`, so no test can show that a command reaches the wrong Core or carry out the person's step. Change: the stand-in for `hc` in `internal/herdr/herdrtest` (Test tooling). Test tooling only, no seam in the product. Accepted.
- G2, `R1.AC17`, observability: whether an agent's wait is running is not visible, so a check cannot see that a prompt woke it. Change considered: show the running wait in `agents list`. Rejected. The scratch round sees the end of each wait and the closed step, which is the response that the criterion names.
- G3, `R1.AC19`, controllability: in the filtered stream a terminal with another round label is absent, so its state cannot be told from an end. Change: the one complete list in `internal/herdr/feed.go#Follow`, with its limit on the clock that `Follow` already receives (A terminal that left the filter). Accepted.
- G4, `R3.AC1` and `R3.AC2`, oracle: a check can find a statement but cannot judge that a reader succeeds with it. No change of the design. The review of the text decides, and no proof in the plan claims that part.

Two texts that this design changes have no test today: the reason of `close` for unresolved registrations and the words `suspending its watch` of a wait. A search of the Go and shell tests for them finds nothing. The first task that touches each one pins the present words for an unverified worker before it adds the cause.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | Condition of a registered worker, Refusals, Commands for a person, Selection of the Core, Team commands, Status and page, Waits, Serve, A terminal that left the filter, Instructions. Checks `V1` to `V8` and `V10` |
| `R2` | Commands for a person and Selection of the Core. Checks `V2`, `V6` and `V9` |
| `R3` | Instructions, for `R3.AC1` and `R3.AC2`. The page and `serve` stay separate processes that only read. Checks `V9` and `V10` |
| `R4` | No code calls the app or starts an observer. Check `V9` |
| `NFR1` | The strict check with its one exception, the order of the condition table, the check of the selection before a command is given, and the private file. Checks `V1`, `V2`, `V6` and `V8` |
| `NFR2` | The in-memory Core with its barriers, the injected clocks, the process fakes and the mock collector. All checks, with both orders in `V2`, `V4` and `V5` |
