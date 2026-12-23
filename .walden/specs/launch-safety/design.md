---
walden_schema_version: v1alpha1
status: in-review
approved_at: 
last_modified: 2026-12-22T23:35:19Z
approved_fingerprint: 
source_requirements_approved_at: 
source_requirements_fingerprint: 
---

# Feature Design

Language: Go 1.22, standard library only, on Linux and macOS.

## Architecture

One rule decides whether a telemetry choice may be used. It lives in `internal/round`, as a function of the round's records and of one choice. A start, a pass of the service, a worker's command, a send command and `close` all ask that function. None of them has a condition of its own.

```text
 PLAN.md, factory.env, state/          environment of the process
        |                                        |
        v                                        v
     Records  ------------------------->   the rule (pure)   <---- Choice
                                                 |
        +------------------+-------------+-------+--------+------------------+
        v                  v             v                v                  v
   start gate        worker's command  service pass   send command     close: skip or run,
 (up, add, serve)    (launch ID)       and daemon     (typed, close)   and the warning
```

### The records and the rule

`internal/round/records.go` reads each record once and returns a `Records` value: the plan's answer, the recorded settings, the active choice (never stored, stored, or unreadable with its cause), whether the round is closed, the record of the close, and whether that record belongs to this closing (The order between a start and a close). It has no other effect.

`internal/round/consent.go` holds the rule. It opens no file and reads no environment:

- `Supported(choice)` is the definition of *Supported choice*.
- `Exceeds(choice)` compares a choice with the active one. An unreadable active choice is always exceeded. A round that never stored one is never exceeded. While the stored choice is *tentative* (The last step), the question is asked twice, with it and with what it replaced, and either can make the answer yes.
- `MaySend(choice, export)` is the definition of *Allowed to send*. `export` is true for `telemetry export` and false for `telemetry daemon`, which has no fresh yes.
- Each refusal is a value with the record that caused it (the Telemetry line, a named line of `factory.env`, the active choice, or its file), and one text. A start, a command, a log and a warning print that text. It always gives the form of a yes and its section, also when the record is a line of `factory.env` or the active choice.

`internal/round/planyes.go` reads the plan: the Telemetry line, the section `## Goal`, comments and fences. It has the one function that says whether a line reads as a yes. The rule, `close` and `init` use that same function.

The collector in a `Choice` never has user information or a query. A refusal, a stored file and a preview are built from a `Choice`, so they cannot hold them. The exporter still takes the full endpoint and the headers from the settings.

### Who reads which settings

`Folder.TelemetrySettings` in `internal/round` becomes the only place that turns the environment and `factory.env` into settings. `telemetry.ReadSettings`, `Folder.TelemetrySetting` and `Folder.TelemetryEnabled` call it. It also returns the cause when it turns telemetry off, so `telemetry status` can name it.

| Reader | The round has a stored choice, or lost it | No start stored a choice |
| --- | --- | --- |
| Worker's command that records, such as `notify`, `lock` or `telemetry sample` | The active choice while it is supported, else off. Only then does the command's own environment narrow it. A tentative choice can take away more (below the table). Headers, credentials and the other settings come from `factory.env` or the defaults. Off when the launch ID is not registered or a record cannot be read. | As in 0.10.0 |
| Worker's command that sends: `telemetry export`, with or without `--final`, and `telemetry daemon`, with or without `--foreground` | The same | The settings of 0.10.0 when their choice is `Supported`, else off |
| Service, each export pass | Nothing while the stored choice is tentative. Then the active choice while it is supported. Its endpoint keeps the credentials of the service's environment when that names the same collector, else those of the recorded line. | Nothing is sent, and the cause names the file: its own start stored a choice, so this one is lost |
| Send command | Its own settings, and only when `MaySend` | The same |
| Other commands of the assistant (`telemetry status`, `sample`, `lock`, `notify`) | As in 0.10.0 | As in 0.10.0 |

The *lesser* of two choices is off when one of them is off or they name two collectors. Otherwise it has the lower capture mode.

For a worker's command, `Supported` is asked of the choice that counts, before anything narrows it. This order matters: `metadata` can be supported where `full` is not, so narrowing first would let a command send where it may not. While the stored choice is tentative, the steps are:

1. The last confirmed choice counts while it is supported, else off.
2. When no choice was confirmed before, the settings that the command has in 0.10.0 take its place. For a command that sends, they too count only while their choice is supported (`R2.AC8`).
3. The result is the lesser of that and the tentative choice. It must be supported too, else off.
4. The command's own environment narrows the result.

For a worker's command, off means what it means today: `telemetry export` and `telemetry daemon` exit 0, send nothing and start nothing. A worker's daemon asks again at each pass, so it stops sending when the yes is taken back.

`telemetry.SendSettings(factory, options, sender)` answers for the four ways to send: a command, a daemon pass, a service pass and a worker's command. It returns the settings to send with, or the refusal. The caller puts those settings in `telemetry.Options.Resolved`, and `ExportPass` uses them without a second read. So the choice that was checked is the choice that is sent.

- `internal/cli/telemetry.go` asks before the export, and exits 1 with one line on a refusal. Telemetry that is off stays a silent exit 0. The scheme of an address is judged after the yes, by the code that judges it now.
- `internal/cli/telemetry_daemon.go` asks before it starts or reports a daemon. The foreground loop asks again at each pass.
- `lifecycle.RunLoop` gets one optional field, `Settings`, which it calls before each export. On a refusal it does not export. It writes the cause once in `state/telemetry/daemon.log`, again only when the cause changes, and one line when it resumes. The samples go on. A loop whose own settings have telemetry off takes no sample, as now.
- `internal/cli/serve.go` gives the service the same field through `serve.Deps`, and a function that writes the cause on standard error, which is `state/serve.log`.

The new fields are empty for a caller that does not set them, as in the existing tests that call `ExportPass`, `RunLoop` or `serve.Run` directly (`C5`). The three commands always set them. The source test of `R3.AC13` fixes the list of callers, and each command is also driven with its yes taken back.

### The stored choice

The active choice is `state/telemetry-choice/active.json`: a version, on or off, the collector, the capture mode, and the source of each part. The same file also holds what the choice replaced, and whether it is tentative or confirmed (The last step). That is not part of the choice: two files that differ only in it or in a source hold the same choice. A reader gets both in one read. Both the folder and the file mean something:

| On disk | Meaning |
| --- | --- |
| No folder | No start of this version stored a choice. There is nothing to exceed. |
| The folder with a valid file | The active choice. |
| The folder without the file; a file that is cut short, damaged, of an unknown version, unreadable or not a regular file; a path of the folder that is not a folder | The stored choice cannot be read. Every start refuses. Every send command refuses and `close` skips its export, but for a fresh yes in a closed round (`R3.AC10`). The service and the daemon pause, and a worker's command runs with telemetry off. The message names the file and the cause. |

The first store writes the file in a temporary folder beside it, and then renames that folder. A later store replaces the file with a rename. Each writer has a temporary file or folder of its own, with a name that no other writer can have, as `serve.WriteAtomic` makes it. A crash therefore leaves the old state or the new one, and never a folder without its file. The reader takes the whole file as one strict JSON object, with no unknown field and nothing after it, so no shorter piece of a valid file is valid. A start that puts "none" back removes the folder, and it can do so between a reader's look at the folder and its look at the file. So a reader that finds the folder without its file looks at both once more, and only then calls the choice lost.

This decides one point that the requirements leave to the design. `NFR1` says that a round without a stored choice is no doubt, "because the factory cannot tell" it from one whose stored choice was deleted. With the folder, the factory can tell when only the file is lost. That round had a start, so by the definition of *Active choice* it is not a round without a stored choice: its choice cannot be read. The exception of `NFR1` is left with the case that gives its reason, a round where every trace is gone. No criterion changes, and the factory sends less than under the other reading, never more.

**The limit.** When someone removes the whole folder `state/telemetry-choice`, nothing in the round says that a start ever stored a choice. `state/terminals.json`, `state/serve.log` and `state/serve.lock` can show that a team or a service ran, but a round of 0.10.0 has them too. The round counts as never started, and its yes and its lines decide. A service that runs is the exception: it knows that its start stored a choice, and pauses. `C3` already excludes a person who edits the round's files.

**The way out of an unreadable choice.** In an open round the refusal of a start says: put the file back, or, when the operator decides the telemetry again, stop the workers and the service, remove the folder and start. The refusal of a send command and the warning of `close` name the file, and do not suggest to remove it. In a closed round no start can store another choice, so only a fresh yes lets an export send.

### The start gate

`internal/cli/start_gate.go` is the check of `agents up`, `agents add` and `serve`. The checks run in this order, and a refusal ends the command before the next one. They store nothing: the choice is stored later, by the last step of the start (The last step).

1. **The round is open.** `state/closed` or a folded `round.closed` event refuses, and names which one. This runs before any contact with Core. The test for a closed round moves from `internal/status` to `internal/round`, and both use it.
2. **The caller is the assistant,** for a live `up` or `add`. `internal/agents` already identifies the caller on its control connection and drops the answer. It now passes it to the gate, so there is no second call to Core. The previews skip this check.
3. **The choice is supported.** This covers `R3.AC1`, `R3.AC2` and `R3.AC6`.
4. **The choice agrees with the round.** A choice other than the active one is refused while the service runs or a registered worker is not confirmed absent. A running service without a stored choice is refused as `R4.AC7` says. This first look takes no lock. It lets a start refuse before it does anything, and the last step looks again under the start lock.

`internal/agents` gets the gate through `Options`. In the product only `agents up` and `agents add` call it, and one function of `internal/cli` builds the `Options` of both, with the gate. The internal start function keeps working in a closed round without it, as the approved proof of `factory-herdr-core#R6.AC5` needs.

A registered worker is confirmed absent only when its presence is `Absent` or `Finished`. `up` and `add` take it from the view that they already have. `serve` reads Core only when it must know: a choice other than the stored one, or no stored choice with telemetry on, and in both cases only when the round has registrations. A `serve` with the active choice, or with telemetry off in a round without a stored choice, makes no new call to Core.

A preview runs checks 1 and 3, and compares the choices without the lock. It writes nothing.

### The last step

The *Active choice* is the choice of the last *permitted* start. So the store comes after every refusal of the start and before its first process. Under the start lock, the last step makes check 4 again on what it reads there, runs the refusals that the command has left, and stores the choice when it is not already the active one.

| Start | Refusals that it has left | The store comes just before |
| --- | --- | --- |
| `up`, `add` | None. The static checks, the names on Core and the free launch label come earlier | The first launch is registered in `state/terminals.json`. Check 4 uses the workers that the command already saw: the launch lock keeps their registrations as they are |
| `serve --detach` | A service that runs, a round that is closed, a telemetry daemon that runs while this start has telemetry on (`factory-serve#R1.AC10`), a log that cannot be opened, a program that is not found | The service process is created |
| `serve` in the foreground, also as the child of `--detach` | `state/serve.lock` is taken, a round that is closed, the same telemetry daemon | The loops of the service start |

- One type in `internal/round` holds this step, with the store, the confirmation and the way back. `internal/agents` and `internal/serve` call it. It takes the clock and the pause of its command, so a test sees each wait.
- A refusal on this list leaves the stored choice as it was, whether the start would widen it or narrow it.
- With telemetry off on both sides and no stored choice, `serve --detach` finds the service that runs, stores its choice and prints `serve: already running`, as `R4.AC7` asks.
- A look at `state/serve.lock` or at `state/telemetry/daemon.lock` takes that lock for a moment. So do `factory status` and another start that looks. A lock that is found taken is therefore tried again, five times in all and 5 ms apart, before it counts as a service or a daemon that runs. This holds for the last step, for check 4 before it, and for the service when it takes `state/serve.lock` for itself. `serve --detach` looks once more after its child has ended, and repeats that look too. The pause between two looks uses the clock that the command receives.
- A `state/serve.lock` that cannot be opened is neither free nor taken. `serve` and `serve --detach` refuse, as now. `up` and `add` refuse only when they must know whether a service runs: with a choice other than the stored one, or with telemetry on and none stored. They name the file. With their own choice stored, or with telemetry off and none stored, they do not need the answer and go on, unless `state/telemetry/daemon.lock` shows that a service exports (`R4.AC7`), and `up` warns that the service did not start (`factory-agents#R6.AC9`). For `state/telemetry/daemon.lock` nothing changes: `serve` goes on with the warning that its loop stopped, and `serve --detach` gives up after its 10 seconds.
- Only `up` and `add` create `state/` when it is not there, as the first registration does now. `serve`, detached or in the foreground, refuses there before it takes the start lock, and creates no file (`factory-serve#R1.AC5`).
- `internal/agents` makes this step itself, on every path that launches a worker, so no worker is ever registered under a choice other than the stored one. This does not depend on the gate. A start without a gate, as in tests that call `agents.Up` directly, stores its choice when the round has none, goes on when the stored one is its own, and refuses when it is another one or cannot be read. What it lacks are the other checks. A stored choice is not a yes: without a supported choice nothing is sent under it.

**Until a start succeeds in an open round, the last confirmed choice is the active one. A tentative choice can only take away.** This is the one rule of this part. A start that fails is not a permitted start, so its choice must not let anybody send more, not even for a moment. The same holds for a start that dies, and for one that is ready only after `close`.

What a start stores is therefore *tentative*, and the file says so. The file alone does not keep the rule. Three places ask for it:

- A sender asks whether the last confirmed choice is supported before it looks at the tentative one (Who reads which settings).
- A start that finds its own choice already stored leaves the file as it is, tentative or not (Two starts at once).
- A start asks whether the round is still open before it confirms, and every reader asks whether a confirmed choice was there before the round was closed. If not, it is still tentative (The order between a start and a close).

A tentative choice holds, beside the new choice:

- what it replaced: the earlier choice, or none;
- the launch IDs that were registered in `state/terminals.json` at that moment;
- the process ID of the service that ran at that moment, if one did. Only a service of an earlier version can: beside another service, a start with another choice is refused.

While it is tentative, every sender gets only what both choices allow (Who reads which settings): `telemetry export`, `--final` or not, `telemetry daemon` at each pass, the export of `close`, and a worker's command. A narrower choice therefore counts at once, and a wider one only after a success. The service sends nothing. When the choice replaced none, the round still has no active choice, and the other limit is that of such a round: the records for a typed command, and its own supported settings for a worker's command.

**A start confirms the choice when it succeeds and the round is still open.** To confirm is to replace the file with one that holds the choice as confirmed, still with what it replaced. That part has one level only: what a replaced choice had replaced is dropped. Any start that goes on with the same choice does it, not only the one that stored it, and the first one is enough.

| Start | It succeeds when |
| --- | --- |
| `up`, `add` | The first worker that it launches is ready. A worker that is created and never gets ready is not enough |
| `serve --detach` | Its child is ready, or the service that it finds is. It asks of that service what it asks of its own child: the pid file and, with telemetry on, the lock of the daemon. It confirms before it prints its line |
| `serve` in the foreground | It holds `state/serve.lock`, has looked at the closed round again and has started its loops. A telemetry loop that does not start leaves a warning and the service goes on, as today |

- When the round was closed before the start could confirm, by either marker, it renames nothing. It also reads the choice after the rename, as every reader does. In both cases, when its choice does not count, it ends as it does today and prints one warning that says so. A `close` that ends after that last look leaves no warning: the start had succeeded, and what the closed round may send is less.
- When `serve --detach` finds a service that is not ready, it prints `serve: already running` and exits 0, as today, and leaves the choice tentative.
- Before its first launch, process or loop, a start writes the final file beside the tentative one, as `.confirm-<its process ID>-<random>`. When it cannot, it refuses, as for any choice that cannot be saved (`R4.AC4`). To confirm is then only a rename.
- The child of `serve --detach` does not confirm: its parent can still give up and stop it. The parent hands it the open `state/` as descriptor 3, and the child compares that with `state/` by device and file number. It does so before it opens any file, because later its own `state/` could get the number 3. Then it closes the descriptor, which shares the start lock of its parent. A child that was made by a start never confirms, even when that start has died. It leaves the choice alone, and its first pass waits for the parent, for one second at most. A pass that finds the choice still tentative sends nothing and writes the cause, like any other pause.
- When the rename fails, the workers and the service go on, the start exits 0, and one warning names the file and the cause. The choice stays tentative, so nobody sends more. A `serve --detach` with the same choice, run when the file can be written, confirms it. `up` and `add` cannot be run again for that: they refuse while their workers live.

**A start that fails puts the earlier choice back,** whether it stored the tentative one or found it. It drops its shared lock and tries the exclusive one, for one second at most. It puts back what the file says that it replaced, only when all of this holds:

- it has the exclusive lock, so no other start is going on;
- the file itself says that the choice is tentative. What a reader makes of it after a `close` does not matter here: a choice that the file calls confirmed belongs to a start that succeeded, and nobody puts another one back over it;
- nothing was made under it: `state/terminals.json` has no launch that the file does not list, and no service runs but the one that the file names.

In every other case the file stays as it is. When another start is going on, that one confirms or puts back when it ends. A launch whose reply from Core was lost is registered, so the choice stays tentative: safe for the senders, and the next start with it confirms it. The earlier choice comes back with the bytes that it had. To put back "none", the start renames the folder into a new temporary folder in `state/`, and then removes that. So the folder is never on disk without its file.

**A start that dies** leaves the choice tentative, with the limits above. When its child is already a service, that service runs on and sends nothing. The next start repairs the choice. With the same one it goes on, and confirms when it succeeds. With another one it takes the exclusive lock. If nothing was made under the tentative choice, by the three conditions above, it counts from what that one replaced. Otherwise check 4 compares it with the tentative one, and the start is refused while a worker or a service is live. A new tentative choice always keeps the last confirmed one as what it replaced, never a tentative one. Under that lock the start also removes the temporary files that dead starts left in the folder.

### Two starts at once

The launch lock covers `up` and `add`, but not `serve`. `serve` cannot take it: it must keep working while a team starts, which can take minutes. The start lock is an advisory lock on the folder `state/`, so it needs no new file. The kernel releases it when the process ends.

1. A start takes the lock *shared*, without waiting, and reads the stored choice. If that is its own, tentative or not, it runs its last refusals, goes on and keeps the lock.
2. Otherwise it drops the shared lock, and then tries the lock *exclusive*, without waiting. It never asks for the exclusive lock while it holds the shared one: two starts that did so would each wait for the other.
3. When either lock is taken by another start, it holds nothing, waits a moment and begins again from the reading. After 15 seconds, on the clock that the command receives, it refuses and says that another start of the round is running. That is longer than the 10 seconds that a start may wait for Core under this lock.
4. With the exclusive lock it makes the last step: it reads the stored choice, the service and the workers again. When it now finds its own choice there, tentative or not, another start has stored it in the meantime: it leaves the file as it is and goes on as in step 1. Otherwise it stores its own as tentative. A choice that a dead start left is repaired here (The last step).
5. Then it changes the lock to shared. That change is not atomic, on Linux as on macOS, so it reads the choice once more before its first registration or process, and refuses if another start has replaced it.

So two starts with the same choice both go on. Of two starts with different choices, one goes on. The other finds a worker or a service under the first choice, or a lock that stays taken, and creates no process.

`up` and `add` release the lock after the last launch, when the workers are registered. `serve --detach` releases it when its child is ready, and the child takes it shared beside its parent. A service releases it when it is ready. From then on the workers and the service themselves refuse another choice.

The order is always launch lock, then start lock, then service lock.

### The order between a start and a close

A start can be ready at any moment of a `close`, and the operator can write in the plan at any moment. Two steps of one command are never one moment for the others, however near they stand: another command can run between them, and the second one may never come. So no fact here is taken from the step beside it. Each one names the file that it goes with.

**The three steps of `close`:**

1. It looks at the round and writes its record, just before the round is closed: the answers and the last confirmed choice (Close).
2. It writes `state/closed`, as today. The step that puts this file in place is the point: before it the round is open, after it the round is closed. When a `state/closed` is there already, `close` exchanges the two files in one step of the system, and so learns which file it has replaced, or that none was there any more.
3. It says that the record belongs to this closing. This is a second small file, `state/telemetry-closing.json`. It names `state/closed` and the record, each by its file number and the time of its last change.

**The choice** needs the first two steps. A reader reads the stored choice, then looks at `state/closed`, then reads the record. The record counts only beside a regular `state/closed`. Anywhere else it is as if there were none. Beside it:

- A choice that the record holds was confirmed before the close. It counts afterwards, for everybody.
- A choice that the record does not hold is for every reader still tentative, over the one in the record. It can only take away.

A start asks whether the round is closed, by either marker, between its success and its rename, and renames nothing when it is. So "confirmed" in the file always means that a start succeeded while the round was open. A `close` that ends after that look is the case that the record covers.

**The answers** need all three steps. A yes is new only when the operator wrote it after the round was closed, and only the third step can show that. It names the `state/closed` and the record that are there at that moment, and then reads the plan once more. It writes only when it can read the answer, and when every yes of the plan is in that record. A `close` of a round that was closed already, and has stayed so, needs no look at the plan (Close). Until that file is there, and when it names another `state/closed` or another record than the ones that are in place, no yes is fresh.

- So a yes that comes while an open round is being closed is never fresh, whether it came just before `state/closed` or just after. When `close` dies between the two last steps, both leave the same files, and nobody can tell them apart (`NFR1`).
- No sender can use such a yes for a moment and then lose it, because nothing is fresh before the third step.
- A yes that comes after the third step is fresh, and stays so through every later `close`, for as long as the round stays closed.
- Two `close` at once need no order between them. Whichever does the third step last names the two files that are in place.
- A sender reads the three files, then the plan, and then looks at the three files again. When they have changed, the yes is not fresh for it.

All readers use one function for the choice and one for the answers: the senders, the service, `close`, the starts and the preview.

**A close without a record.** No command of this version writes a `round.closed` event, but another program can, and that event closes a round too. It says nothing about a record. A record can also be missing because it could not be written. Then nobody can tell whether a choice was confirmed before the close or after it. That is a doubt (`NFR1`), and the reader takes the lesser of the choice and of what it replaced, which the file still holds. A choice that says less than the one before loses nothing. When it replaced none, a typed command loses nothing, and a worker's command keeps the limit that it has beside such a tentative choice (The last step). The file can hold no older doubt: a start with another choice needs the start lock alone, and it reads the choice in this same way. The reader opens the event log only when the answer can change what may be sent. A log that cannot be read is a doubt too.

**A round that is opened again,** by removing `state/closed`. The record stays and counts for nothing, and the next `close` replaces it. No start reads, removes or rewrites a record. A start that had succeeded in the open round counts again, also when its rename came after the closing: it did succeed while the round was open. A start that was ready only after the closing has renamed nothing, so it does not count here either.

**No new wait.** This adds no lock, and no command holds one longer than before. `close` never takes the start lock or `state/events.lock` (`factory-close#R5.AC5`), and `agents` does not take the latter either (`factory-agents#NFR5`). A start that is held, stopped or dead does not delay a `close`, and a `close` that fails or dies before `state/closed` changes nothing for a start or a sender.

`serve` looks for `state/closed` again once it holds `state/serve.lock`, before it stores its choice, and leaves with exit 1 if the file is there. `close` writes that file before it looks for a service. So either `close` finds the service and stops it, or the service finds the file and ends.

### Close

`close` writes one record, `state/telemetry-answers.json`, just before `state/closed`. The file has a version and two parts. The answers at the close are the list of collectors and capture modes, or a mark that the plan could not tell. The other part is the last confirmed choice, as the readers see it at that moment. It is written and read like the stored choice. Right after `state/closed` comes the third step (The order between a start and a close). What `close` finds decides about the steps:

| At its look the round is | Record | `state/closed` and the third step |
| --- | --- | --- |
| Open | It writes a new one. When it cannot, it removes the old one | A rename, or an exchange when another `close` has put a `state/closed` there since. Then the third step, when every yes of the plan is in the record |
| Closed by `state/closed`, with or without the event | It leaves the record alone | An exchange with the file that is there, because `factory-close#R5.AC1` asks for a new one each time. When the file that it gets back is the one that the third step of an earlier `close` had named, with this record, the round has been closed without a break since then. The third step then only names the new file: a yes that is not in the record was written in the closed round. Otherwise the third step is as for an open round |
| Closed by the event alone | It removes an older record, which is not of this closing | A rename, and no third step |

- When the exchange finds no `state/closed`, somebody has opened the round again since the look. Nothing of that look counts any more: `close` looks again and goes on as the table says, so it writes a new record, or none after the event. A yes that was fresh in the earlier closed round is not fresh in this one.
- Only a regular file is exchanged, so a folder at `state/closed` makes `close` fail as today. The old file is then removed. A crash can leave it in `state/` under a temporary name, which no reader opens.
- The exchange is `renameatx_np` with `RENAME_SWAP` on macOS and `renameat2` with `RENAME_EXCHANGE` on Linux, called through the standard library, in one small file for each system. On a file system that does not have it, `close` renames as today, and the third step is as for an open round. There a yes that was fresh stops being so at the next `close`, which then does not send it: a limit against `R3.AC10`, on the side of sending less.
- A missing record makes no yes fresh and leaves the doubt described above. An old record can stay only when `state/` cannot be changed, and then `state/closed` cannot be written either.
- When the third step cannot be done, `close` goes on with its exit status. A later `close` does it, unless the plan then has a yes that nobody can place. The operator's way out is to take that yes out of the plan, run `close`, and write it again.

For the final export, `closeTelemetry` in `internal/closing/telemetry.go` calls `SendSettings` for the same sender as the program that it is about to run. Without a launch ID in its environment that is a send command, and `MaySend` judges the choice of that environment. With one it is a worker's command, with the worker's choice. That is never refused: the export runs, and sends what `R2` allows. A tentative choice needs nothing more here: `MaySend` already asks about both choices, so `close` never exports under the wider choice of a start that has not succeeded. It does not wait for that start. On a refusal `close` prints one warning and does not run the export. Otherwise it runs the round's program as today, and that program asks the same rule again.

The warning ends with a command only when the rule has already accepted that command:

1. It takes the records as they are and an environment without telemetry settings. If `MaySend` accepts a choice that is on, the command is the plain one. If not, it tries again with `FACTORY_OTEL_CAPTURE=metadata`, and adds that setting to the command only then.
2. If neither is accepted, it does the same on a copy of the records in memory. In the copy one line with the yes to the choice of this `close`, under `## Goal`, replaces every line of the plan that begins with the Telemetry label, commented ones included. The copy also has the lines of `factory.env` that are missing or in conflict. If the rule accepts, the warning lists exactly what the copy changed, says that the answer is the operator's, and gives the command last. When the plan has another line with that label, the warning asks to leave only the one that it shows, because two such lines do not count.
3. If the rule still refuses, the warning gives the active choice, which is the last confirmed one also while another is tentative, and names no command. When no start has succeeded, it says that. When the plan has a yes that came while the round was being closed, or after a `close` that did not end, it says that and gives the way out above.

The command starts with `env -u` for each telemetry setting that this shell has, headers included. So it can be typed in the same shell, and a header of another collector does not go to the collector of the round. It never sets the endpoint and never sets `OTEL_SDK_DISABLED`. The endpoint and its credentials come from the recorded line, and the warning prints only the collector. A `close` whose own shell turns telemetry off skips in silence, as today, and is offered nothing.

A fresh yes makes every later `telemetry export` allowed, not only the first one. Each run is judged again, so an export that failed can be repeated. The documents say "each time it is run", not "one export".

### The preview

After the names, `agents up --dry-run` and `agents add --dry-run` print:

- `telemetry:` with off or on, the collector and the capture mode, each with its source: the environment, `factory.env` or the default. An off names the setting that turns it off, or says that no collector is set.
- `plan:` with the plan's answer. For an off that is not the word `off`, it gives the form of a yes and its section.
- When the plan has a yes and the start would send less, one line with the reason: the line that `factory.env` lacks, or the setting that narrows the choice and where it comes from. The operator sees it before the OK, while a start can still put it right.
- When a stored choice differs, is tentative or cannot be read, that choice, what it replaced or its file, and when a live start is refused.

A live start does not print these lines: `R2.AC4` asks for them in the preview only, and `R4.AC5` has the one warning of a live start.

### Init

`putFile` in `internal/setup/round.go` passes the text of `PLAN.md` through one step after it fills the placeholders. The step puts a line without an answer in place of every line that reads as a yes, keeps its line end, and says so once on standard error without the setting. The new line is the Telemetry line of the skill's template when, after filling, it starts with a `<`, does not read as a yes and holds no address. In every other case it is `- **Telemetry:** off`. A plan that is already there is not opened.

### Documents and templates

`references/interview.md`, `references/running.md`, `README.md`, `SKILL.md`, `assets/factory/PLAN.md`, `assets/factory/factory.env`, the recipes of `.agents/skills/verify-factory` that start telemetry, and `CHANGELOG.md` say what `R5` lists. Two points come from the review of the requirements:

- The untouched Telemetry line of the template holds no address and nothing after the placeholder. The form of a yes stands on another line, which does not begin with the label.
- The running guide says to compare the plan's answer with the choice in the preview before the OK, and that a yes needs a start before the `close`.

### Overlaps with other work

| Feature | Shared files | Order |
| --- | --- | --- |
| `intent-and-reuse`, with `skill-discovery` and `engineering-principles` below it | `internal/agents/core_plan.go`, `internal/cli/agents.go`, `internal/setup` tests, `assets/factory/PLAN.md`, `references/interview.md`, `references/running.md`, `SKILL.md`, `README.md`, `tests/formats.test.sh`, `tests/lint.sh` | It is merged first: it is implemented. This feature starts from its tree. The Telemetry line under `## Goal` and the code of `init` are the same there |
| `herdr-observers` | `internal/agents/core_plan.go`, `internal/agents/core_start.go`, `internal/serve`, `internal/cli/agents.go`, `references/running.md`, `SKILL.md` | It is merged first, as its own design says. The gate reads only `Presence`, which that design keeps. A worker that a person keeps counts as live while its program runs. When the program has ended, its presence there is `Finished`, so it counts as absent |
| `verification-design` | `SKILL.md`, `README.md`, `tests/lint.sh` | Text only, in other sections. The second one merged resolves the conflict |
| `review-convergence` | `references/running.md`, `assets/factory/PLAN.md`, `SKILL.md`, `README.md`, `tests/formats.test.sh`, `tests/lint.sh`, and other files of `internal/round` and `internal/status` | This feature first, as both designs say. Other sections and other files |
| `factory-health` | `references/running.md`; `internal/status/pending.go`, from which the test for a closed round moves | Either order, as its design says: other sections. The move of that test is a commit of its own, so it can be taken alone |
| `active-supervision` | Its design is not written yet. Likely `references/running.md` | This feature first |

## Options Considered

| Decision | Chosen | Alternative, and why not |
| --- | --- | --- |
| Where the rule lives | One pure function over the records | A check in each command. The requirements went through several reviews because two such checks differed. A pure function also lets `close` test the advice that it prints |
| How a lost choice is seen | A folder made by the first store, with the file inside | A second file as a mark: a crash between two writes leaves a mark without a choice, or a choice without a mark. A field in `state/terminals.json`: version 0.10.0 refuses unknown fields there. A copy of the choice: it needs a rule for two copies that differ |
| How two starts are ordered | A shared and exclusive lock on `state/`, never held shared while the exclusive one is asked for | The change from shared to exclusive in place: two starts that have both read can refuse each other, and no choice is left. One exclusive lock for the whole start: `serve` with the same choice would wait while a team starts. The launch lock for `serve` too: `serve --detach` would fail while a team starts. A check without a lock: `up` stores its choice before its first worker is registered, and a `serve` in between would replace it |
| What counts between the store and the success | The lesser of the new choice and the one before it, both in one file | The new one alone: a `close` in between exported under a wider choice of a start that then failed. The earlier one alone: a start that narrows would let the old choice send until it is ready. `close` and the send commands wait for the start: it can hold the lock for minutes |
| Where a tentative choice stands | In the file of the stored choice, with the last confirmed one beside it. Every reader gets both in one read | A second file: a reader that forgets it would still see the confirmed choice, which is safe. But a crash between the two files gives states that need rules of their own, and every reader needs both files at one moment. The twin check (How the proofs run) finds a reader that forgets, at less cost |
| What orders a start and a `close` | The rename of `state/closed`, with the last confirmed choice in the record beside it | The record alone, as the point: a `close` that stops after it has closed nothing, and its record would count for a later closing. One more look at the closed round before the rename: a `close` that ends in between is followed by a wider choice. A lock around the look and the rename, taken by `close` too: `close` waits for a start that is stopped there, or goes on without an order, and an event written by another program takes no lock of ours. The lock of the event log: the approved contracts of `close` and `agents` exclude it |
| How a second `close` knows that the round has stayed closed | It exchanges `state/closed` in one step, and gets the replaced file back | Its look at the beginning: a round that is opened again, and closed by the event, in between is taken for one that stayed closed, and an answer from the open round counts as new. A second look just before the rename makes that gap smaller. Moving the old file away first: the round is open for a moment. Leaving the old file: `factory-close#R5.AC1` asks for the time of each `close`. Dropping what was fresh: `R3.AC10` lets a second `close` send it |
| How a yes is known to be new | A third step of `close`, after `state/closed`, that names both files | The record before `state/closed` alone: a yes that comes between the two counts as new. The answers read after `state/closed` and written into the record: the approved text puts the record before, and a `close` that is held there could write over the record of a later one. An ID inside `state/closed`: its bytes are fixed by `factory-close#R5.AC1`. The time of `PLAN.md` against that of `state/closed`: any later edit of the plan makes an old yes new |
| How a failed start knows that its choice is used | A start that succeeds confirms the file | Its own outcome alone: it takes the choice away from a worker that another start launched. A look at the registered launches and at the service alone: it misses a start that succeeded and has already stopped |
| How the child of `serve --detach` knows that it must not confirm | The open `state/` that its parent hands it as descriptor 3 | The file that the parent has prepared, found by the parent's process ID: a child whose parent has already died does not find it, and confirms. The child confirms too: when its parent gives up at the same moment, a failed start has let the service send. An environment variable: `C1` allows none. A flag: a person could type it |
| Where the choice is stored | At the last step of each start, after its last refusal | At the end of the gate: a start that is then refused, for a telemetry daemon or for a name that is taken, has already replaced the choice |
| How a worker learns the choice | It reads the stored one through its launch ID | Settings in the launch request: Claude Code removes `OTEL_*` from its commands, and the request must not change (`C2`) |
| How the service is told apart | A field that the command `serve` sets | An environment variable: `C1` allows none, and a child process would inherit it |
| The command in the warning | `env -u` with the names of the settings | "Run it from a clean shell" leaves the reader to find out which settings to remove. Setting the endpoint in the command loses the recorded credentials, and the collector rejects the export |

## Simplicity And Elegance Review

- One rule, one parser of a yes and one reader of settings replace what would be a check in each of five places.
- One step, the one that puts `state/closed` in place, orders everything against a `close`. There is no lock, and no step that would have to be fast enough. No start touches a record.
- There is no new process, dependency, environment variable or Core call in the launch request. The new files in `state/` are the active choice, the record of the close, and the file that says to which closing the record belongs. This last one holds four numbers and nothing about the choice.
- The start lock adds no file. The end of a process releases it, so nothing has to be cleaned after a crash.
- `serve` asks Core only when the answer can change its decision.
- Removed from the prototype: an environment mark for the service, a third way to build the settings for `close`, and a second copy of the comparison with the active choice in the warning.
- Not added: a command to accept or repair a choice, a migration for rounds of 0.10.0, a message in a live start, and any switch for tests.

## Failure Modes And Tradeoffs

| Failure or limit | What happens |
| --- | --- |
| The file of the active choice is lost, cut short or damaged | Nothing is sent, and a start refuses with the way out. The round's own work goes on |
| The whole folder of the choice is removed | The round counts as never started. Its yes and its lines decide. This is the limit of the detection |
| The process dies while it stores a choice | The old state or the new one stays. A temporary folder or file can stay in `state/`. No reader opens it |
| Core rejects the first launch, or the child of `serve --detach` refuses, after the store | The start puts the earlier choice back, unless something was made under the new one, another start has succeeded with it, or another start is still going on (The last step) |
| The process dies between the store and its success, or the earlier choice cannot be put back | The choice stays tentative. Nobody sends more than both choices allow, and a service sends nothing. The next start repairs it. A round that is closed in this state stays under the lesser of the two: only a fresh yes lets an export send more |
| Two starts with the same choice overlap and both fail | The last one that fails puts the earlier choice back |
| A worker runs a command before its start has confirmed | In a round whose earlier choice said less, the command follows the lesser choice until the first worker is ready. What it would have recorded in that time is lost. In a round with no earlier choice nothing is lost |
| `serve --detach` dies when its child already runs | The service goes on, sends nothing and names the cause in its log. The next `serve --detach` with the same choice finds it ready and confirms |
| A `close` runs between the store of a start and its success | Its export follows the lesser of the two choices, or is skipped with the warning. When the start is then ready, its choice does not count and it warns: the last confirmed choice stays the active one, and only a fresh yes lets an export send more |
| A start confirms after `close` has read the choice and before `state/closed` | For that moment the round is open and the choice counts. From `state/closed` on it does not. The start warns when its last look comes after `state/closed`, and otherwise reports its success. A command can send less after such a `close` than in the moment before it, never more |
| A `round.closed` event alone closes a round whose choice said more than the one before | The export follows the lesser of the two, and the message names the doubt. `close`, run after that, does not lift it: the round was closed already. No yes is fresh there, because an older record is not of this closing |
| The operator writes a yes while the `close` of an open round runs, or `close` dies between `state/closed` and its third step | That yes is not fresh, also when it was truly written after the closing. The files are the same as for a yes written before it. Another `close` alone does not change it. The warning gives the way out: take the yes out, run `close`, write it again |
| A second `close` dies between `state/closed` and its third step, or runs on a file system without the exchange | A yes that was fresh before it is not any more, with the same way out |
| The round is copied, or restored from a backup | The file numbers or times are others, so no yes is fresh until the next `close`, as in the row above. Moving the folder on one disk changes nothing |
| The operator removes `state/closed` while a second `close` runs | That `close` closes an open round: it writes a new record, and no earlier yes is fresh. After the event it writes none |
| The operator moves `state/closed` away and puts the same file back | The round counts as closed all the time. Only the removal of the file opens a round |
| A team takes minutes to start, and another start with another choice comes | It refuses at once when it sees a registered worker, else after 15 seconds. The same choice goes on without waiting |
| Core does not answer when `serve` must know about workers | They count as not confirmed absent. Another choice is refused. Without a stored choice the start goes on with the warning of `R4.AC5` |
| A record changes during an export | That pass finishes with the settings that were checked. The next pass asks again |
| The token of the collector is only in the shell of `close` | The command of the warning removes it, and the collector can reject the export with an error. The records stay. This is the price of not sending a header to the wrong collector. The running guide says to record credentials in `factory.env` |
| A custom template has an address in its placeholder | The untouched line still reads as off. At the close it holds an address and is not a yes, so no later yes is fresh. `init` never copies such a line in place of a yes |
| A yes stood in the plan, and the round ran with less | After `close` the same yes stays refused, and so it does when the plan was missing or damaged at the close. The preview shows this before the start. A start with the full choice before the close sends everything |
| The event log cannot be read | A start goes by `state/closed` alone, as the status does today. A sender takes it as a doubt when there is no record of a close, and only where the choice says more than the one that it replaced |
| A stray launch ID of another round in the assistant's shell | In a round with a stored choice, its commands run with telemetry off, and `telemetry status` names the launch ID. A live start and an online preview already stop with `cannot verify Core caller identity`, before they print a choice |

Rejected changes from the testability review:

- `R4.AC6`, running every combination through the pure function only: rejected. The criterion asks to compare two runs of the binary, because the last defect was between two callers of one rule.
- `R3.AC6`, one folder made by `init` for every damage: rejected for its disk use. Each case starts instead from the bytes that `init` wrote, put back in the same folder, with the state removed.

## Verification Plan

### Evidence before the design

On a private prototype, with one built binary, one round and loopback collectors. It is evidence on the design, not on the final code.

- **A lost choice.** The plan had a yes to `full` with both lines, and the last start had stored off, then `metadata`. With the file removed, `telemetry export`, `export --final`, `daemon`, `daemon --foreground` and `serve --detach` each exited 1, and `close` skipped its export, all with 0 requests. An export after that `close` was refused too. A file without its last byte was refused.
- **Controls.** With the same records and no earlier start, the export was sent. With the whole folder removed, it was sent: this is the limit above.
- **A short read.** Every shorter piece of a valid file, for off, `metadata` and `full`, was refused.
- **The command of a warning.** The recorded endpoint had a user and a password, and the shell named another collector with a header. The command with `env -u` and `FACTORY_OTEL_CAPTURE=metadata` was accepted by the collector of the round. The other collector received nothing, and the password was not in the warning.
- **The lock.** On macOS, a folder takes two shared locks together, refuses an exclusive one meanwhile, and changes from exclusive to shared.

- **Two starts at once.** With the last step and the lock as written here: 1,920 pairs of `serve --detach` started together, half with different choices and half with the same one, and 384 pairs held together between the reading and the exclusive lock. No pair ended wrong. Without the repeated look at `state/serve.lock`, the review saw 6 wrong pairs in 1,924. A copy that keeps the shared lock while it asks for the exclusive one failed in 4 of 320 free pairs and in 35 of 64 held ones. So the held pairs show the defect, and the free ones can miss it.
- **A refused start.** With a telemetry daemon started by hand, `serve --detach` and `serve` exited 1 and left the stored choice as it was: from `metadata` to `full`, from `full` to `metadata`, and with none stored. The same held for a choice that could not be saved.
- **`up` and `serve --detach` as two commands,** with different choices, on a fake Core. Each was held first between the reading and the exclusive lock, then after the store, in both orders. One went on, with its choice stored. The other exited 1 with no launch and no service. While `up` was held at its first launch, another choice was refused and the same one started the service.
- **A refused `up` and `add`,** with none, `metadata` and `full` stored before and another choice in the shell: a name taken on Core, and a launch that Core rejects. Each exited 1 and left the stored choice as it was. The control without the obstacle stored the new one.
- **A telemetry daemon between the store and the child** of `serve --detach`: exit 1, and the earlier choice was back. A copy that does not put it back failed here and at the rejected launches.
- **One collector.** After a first `agents add`, a line for another collector stopped the service start. With the first line repeated after it, the service sent to the first collector, and the other one received nothing.
- **Existing tests.** The two that need more than one line (Existing proofs) passed with the set-up described there. So did the other tests of `internal/cli`, `internal/agents`, `internal/serve`, `internal/closing`, `internal/setup`, `internal/status`, `internal/round` and `internal/telemetry`, with the last step in place and no edit beyond the tables of `C4`. They ran on macOS with a launch ID in the environment, and once more without one after the mark was added.

The points above and the next four were tried on earlier forms, in which a wider choice counted from the moment of its store. What changed was tried again further down.

- **A second start with the same choice** between the store and the failure of the first one, with none and `full` stored before: an `agents add` whose worker stays, an `agents add` followed by `agents remove`, and a service that is stopped again. The new choice stayed, and a service start at `full` was refused while the worker lived. It stayed too when the second start only found the service running. With no second start the earlier choice came back. A copy that looks only at the outcome of the first start failed all three. A copy that looks at the registered launches and the service failed where the second start had stopped, and where it only found the service running.
- **A `close` between the store and the refusal,** with off stored and `full` allowed: `close` exited 0 with 3 requests, the start then exited 1 and off was back. This is the defect that the tentative choice removes.
- **A paused loop without settings of its own,** with the collector's line commented out: no sample and no request. A notification from a shell with the settings grew the spool, with no request before the undo.
- **`serve` in a round without `state/`,** detached and in the foreground: exit 1, and no `state/` was made.

With the tentative choice as it stood before the last review, on compiled commands, a fake Core and a loopback collector. A command was stopped at a named point and the others ran meanwhile. There were always new records to send, and the cases where a choice allows it show the requests.

- **Senders during a tentative choice.** From off to `metadata` and to `full`, from `metadata` to `full`, from `full` to `metadata`, and from none to `metadata`. `serve --detach` was stopped after its store and in its child, and `up` and `add` while Core held the launch. `telemetry export`, with and without `--final`, sent only what the lesser choice allows, a typed `telemetry daemon` was refused under off, and a worker's export sent something only when the lesser choice was not off. `close` from off sent nothing and exited 0. Then the start failed, and the earlier bytes were back: 23 cases.
- **The service.** Stopped just before its start confirmed, and with its parent killed there, after none, off and `full`: no request in 1.5 seconds with a pass every 0.2 seconds. Another choice was refused. The same start, run again, confirmed, and the requests came.
- **Death** after the store and during a launch, after none, off, `metadata` and `full`: the senders kept to the lesser choice. After a death at the store, a start with the earlier choice brought its exact bytes back.
- **Two starts with the same choice,** after none, off and `full`. Both fail, in both orders: the earlier bytes are back after the second failure, and not before it. One fails after the other has succeeded, as `add`, `add` and `remove`, `serve --detach`, or `serve` in the foreground, left running and stopped: the choice stays, confirmed. The failing one was `serve --detach`, `add` and `up`: 48 cases.
- **Writing.** Four starts that confirmed together, 25 times, beside a reader that never paused: no error, no line in `state/serve.log`, no unreadable read, no file left over. With the folder read-only, a second `add` was refused with no launch, and a `serve --detach` that could not confirm exited 0 with the file named and its service sent nothing until the same start ran again.
- **Locks.** A lock that is let go at the first, second, third or fourth pause counted as free, and one that is held through all five looks as taken. The look after the child has ended did the same. A look that is not repeated failed in each of these. A `state/serve.lock` that cannot be opened gave the results of The last step in 11 cases, and `state/telemetry/daemon.lock` in two.
- **Not ready, and an earlier version.** A worker that Core created and that reported an error left the choice tentative, and off still counted. In a round with a live registration and no stored choice, a rejected launch left none stored.
- **Negative controls.** A copy whose senders look only at the new choice failed 15 of the 23 cases and 10 of the 14 of the service and of death. A copy in which a failed start always puts back failed 36 of the 48 pairs. A copy whose child confirms failed the six cases of the service. The cases that these copies passed are those in which the rule makes no difference.
- **Existing tests.** On this form the tests of `internal/cli` (557), `internal/agents`, `internal/serve`, `internal/closing`, `internal/setup`, `internal/status`, `internal/round` and `internal/telemetry` passed, with no edit beyond the tables of `C4`, on macOS and without a launch ID in the environment.

That form still let a wider choice count without a start that had succeeded, in three ways that none of these cases met. The corrections in The last step and in Who reads which settings were tried on the same prototype:

- **The twin check, senders.** The same round and the same command, with and without a tentative choice: 2,304 pairs. The earlier form sent more than its twin in 31, all of them a worker's command. The form written here did in none. A copy whose senders look only at the new choice did in 122 pairs of a worker's command and 49 of a typed one.
- **The twin check, starts.** Two starts in every order at the points of the hook, each ending by failure, death or success, with `close` at each place or not at all. Of 33,600 orders the earlier form ended 3,960 with a wrong last confirmed choice: 3,688 by a success after `close`, and 272 without any success. The form written here did in none. In 4,232 orders a success in an open round changed the choice, as it should.
- **One correction taken away at a time,** on a set of 12,000 orders. Without the order of the questions, the check of the senders fails in the same 31 pairs. When a start that finds its own choice stores it again, 104 orders are wrong. Without a look at the closed round, 1,585 are: this form still had that look in place of the record of the close. The earlier form fails 1,762 of them, and the form written here none. This set took between 66 and 85 seconds for each form.
- **On compiled commands,** with a fake Core and a loopback collector: a worker's `telemetry export` and `telemetry daemon` with the records lowered, and in a round that no start has touched; a start that finds its own choice stored by one that died, and then fails too; a start that is ready after `close`, as `agents add` and as `serve --detach`; a service that is found and never gets ready; a parent killed while its child takes the service lock, and just before it confirms. Nobody sent more than before the start, and the last confirmed choice stayed. The 91 results of the cases above for the senders, the service, death, two starts and writing passed again.
- **A service of an earlier version** that runs with telemetry off, and an `agents add` with telemetry off that Core rejects: no stored choice is left, and the typed export that sent before the start sends again. The twin check does not see this one: without the correction it passes, because what is left can only make a command send less.
- **The order between a start and a close.** A first form took the record as the point, with no third step. Its own check of 96 orders passed, because it ran a `close` that always ended and never let the plan change. The review then found three ways around it on compiled commands. The check of every order, written below, tells the forms apart. It ran in process on six copies:

  | Form | More than allowed | A yes that must be sent is refused |
  | --- | --- | --- |
  | The record is the point | yes: a yes between the record and `state/closed`, starts that end around the closing, a round opened again | yes: a start removed the record |
  | The record counts beside `state/closed`, with no third step | yes: a yes between the record and `state/closed` | none |
  | The same, and no yes ever counts as new | none | yes: after every whole `close` |
  | The form written here, but a second `close` forgets what was fresh | none | yes: after a second `close` |
  | The form written here, but a second `close` decides at its look, with no exchange | yes: a round opened again during it | none |
  | The form written here | none | none |

  This table is for the 8,031 orders of the check that showed the first form wrong, each with the third step put right after `state/closed`. The form written here also passed the larger sets below, 30,469 orders in 76 seconds. In them a command sent in 4,937 orders, a yes that must be sent came in 802, and in 109 of the orders with two `close` at once.
- **The same on compiled commands,** with a loopback collector, from a round that ran with telemetry off. A yes after a whole `close`: `telemetry export --final` sent, a second `close` sent, and so did the command after it. A yes while `close` was held before `state/closed`, and while it was held before the third step: exit 1 and no request, during the hold, after it, and after a second `close`. A yes while a second `close` was held at its look: it sent. When `state/closed` was removed there, with or without the event after it, a yes that had already sent was refused, before the second `close` went on and after it. A `close` killed before its third step, then a yes: refused, and after the way out it sent. A `close` killed after its record, then a yes and the event alone: refused at each step. A start in progress went on at once beside a `close` that failed. A start that was ready after `close` or after the event was refused more than before, and one that was rejected put no wider choice back into the closed round. The existing tests of `internal/closing` passed on this form.
- **The twin check** found none of 2,304 pairs and none of 12,000 orders wrong on the form written here. On the first form the 93 results for the senders, the service, death, two starts, writing, a worker that is not ready and an earlier version passed again, the earlier bytes included.
- **`serve` in the foreground** confirmed its choice, with the look at descriptor 3 before it opens a file.
- **A reader beside the undo of "none":** 7.1 million reads during 9,952 undos, and none called the choice lost. Before the second look, 2,337 of 7.4 million did.

Not tried yet: a real event writer, the 93 results and the existing tests of the other packages on this last form, the same tests with a launch ID, the gate with live workers on a real Core, the preview, the lock and the exchange of files on Linux, a file system without the exchange, and the final form of the warnings. The proofs below cover them, but for the real Core.

### How the proofs run

- **Rule and parser.** Tests in `internal/round` with expected values written by hand.
- **Commands with Core.** The fake Core of `internal/herdr/herdrtest` and the clocks that the commands already receive.
- **A worker's environment.** The compiled binary runs twice for each case: with the variables of the server, and with every `OTEL_*` name removed.
- **Orders.** The gate gets one hook for tests, called at six points: after it checks the closed round, between the reading of the stored choice and the exclusive lock, after it stores, after the service lock, just before it confirms and just after. `close` calls the same hook three times: after its look, after it writes the record, and after it writes `state/closed`. A sender calls it between its reads. It is a field of `cli.Env` that only tests set, as `LockHooks` is, so the product has no switch. The child of `serve --detach` is another process and does not see a field that a test sets in its own. So a small `main` package under `testdata` sets the hook and calls `cli.Main`, and the test installs that program as `bin/factory`. Parent and child then both have the hook, and `go list ./...` does not see the program. A test stops one command at a point and runs the other. Nothing sleeps to get an order. At the second point two starts are held together and released together, once with different choices and once with the same one. A copy of the source that keeps its shared lock there must fail this proof.
- **The program that a test starts as a service.** Never the test binary, which could start the tests again. One helper installs `bin/factory` for every new test. Before anything starts, it checks that the program exists, that it is not the running test binary, and that it is the build that the test has just made, by its SHA-256. Otherwise the test fails and starts nothing. Each test waits for its children with a limit, and stops its service by the process ID that it knows. One test gives the helper the test binary and a missing file, and expects no process.
- **Passes of a loop.** A pass with no new record makes no request, so requests at the collector do not count the passes. The check of a paused service or daemon keeps new records coming, with a short `--sample-interval`. The loop starts from an environment that names the same collector and capture mode and has `OTEL_SDK_DISABLED=false`, so an edit of `factory.env` does not stop its samples. The check waits for the line that names the cause, then for the spool to grow over several export intervals, and expects no request in that time. After the undo it expects the requests again. Where the loop has no such settings, as in the last case of `R3.AC11`, an edit turns its samples off too. There a notification from a shell that has the settings makes the new record, and the check expects no sample and no request. One edit of `R3.AC3`, the line commented out, runs in this way too.
- **A tentative choice.** The first start is held after its store, in its child, before it confirms, or in Core at its first launch. Then every sender runs with new records in the spool: `telemetry export` with and without `--final`, `telemetry daemon`, a worker's command and `close`, each at `metadata` and at `full`. The check compares exits, requests and the capture mode that arrives. Then the first start fails, succeeds or is killed. Four cases of a worker's command have records or an environment that do not agree with the stored choice, so that a lesser choice could be supported where the active one is not: no stored choice and `full` left in its environment; the records lowered to `metadata` under an active `full`, with `telemetry export` and with the loop of `telemetry daemon`; and the same records with no start at all, where the command's environment says `metadata`. Each expects no request before, during and after the start.
- **A second start with the same choice.** It goes on while the first one is held, and is left running or stopped again, or fails too, before or after the first. Both orders run: the held one is `serve --detach`, and it is `agents add` or `agents up` that Core then rejects, with none, a narrower and a wider choice stored before. The check compares the bytes of the stored choice, and asks for a start with the earlier choice.
- **The twin check.** It is the proof that can fail for the one rule of The last step, whatever the way in which a tentative choice comes to count. It runs in process, with no command, service or socket, and in two parts:
  - *Senders.* The same records and the same command, once with the last confirmed choice and once with a tentative one beside it. The sets are three answers of the plan, four sets of lines, five earlier choices with none, four tentative ones, six environments, and a worker's or a typed command. What the command may send must never go beyond its twin.
  - *Starts.* A team start and a service start, in each order of their points and of a wait for the lock, with `close` at each place or not at all. The team start ends by failure or death, with or without a registered worker, or by success; the service start by failure, death or success. Off is stored, with `full` against `full`, `metadata` against `full` and the reverse; and `metadata` is stored, with `full` against `full`. The test keeps its own list of the successes in an open round. At the end the last confirmed choice in the file must be the last one on that list, or the one stored at the beginning.
  - The check counts the twins that send and the orders where a success changes the choice, and fails when either count is zero. It uses a clock of its own, so no order depends on the load of the machine.
  - Three copies must fail it, each in its own part: one that takes the lesser of two choices before it asks whether the active one is supported, one in which a start that finds its own choice stores it again, and one whose readers take no account of a close.
  - It has a test package of its own. The starts are 9,600 orders, and the set of 12,000 in the prototype took up to 85 seconds. The implementer measures it and splits the orders with a `close` from those without when a run at six times its length would pass eight minutes.
- **Every order around a close.** It is the proof that can fail for the rule that nothing is taken from the step beside it. It runs in process, with no command, service or socket. A set is a few actors, each with its steps, and the check runs every order of the steps, where an actor may also stop after each of its steps:

  | Set | Actors |
  | --- | --- |
  | A yes that comes late | a `close`, a second one after it, the event, the yes, a start, `state/closed` removed |
  | A start with a wider choice | the same, with the yes in the plan from the beginning |
  | A narrower choice | a `close`, the event, a start, a second start with the same choice that fails, `state/closed` removed |
  | Two closes at once | two `close` whose steps mix, the yes, `state/closed` removed |
  | A sender that is held | a sender stopped after each of its reads, a `close`, a second one, the yes written and taken out again, `state/closed` removed; and beside a start |

  - After each step it asks what a typed export with `full` and one with `metadata` may send. In the sets with a start it asks for a worker's export too, also with the records at `metadata`, `full` in the worker's environment and no choice before the start.
  - The test keeps its own list, from the steps alone: which starts confirmed after a success in an open round, and whether the yes came while the round was closed. No command may ever send more than the list allows. A sender that is held may send what the list allowed at one moment between its first read and its end.
  - A yes that comes after the last step of a `close`, in a round that stays closed by it, must be sent, also when it comes while a second `close` runs, by that `close` and after it, after two `close` at once, and by a sender that is held and finds the same files when it goes on. Silence is not a pass there.
  - What the list allows changes at each step and not only at the end. When `state/closed` is removed, no earlier yes is new any more, whatever a running `close` has seen, and the event after that does not bring it back.
  - One expected result comes from a rule and not from the steps, and the test names it and counts its orders. A yes that comes while the `close` of an open round runs, or while the last `close` has not done its third step, or has died before it, need not be sent, because the files do not tell it from an older one (`NFR1`). It may never send more.
  - The check counts the orders in which a command sends and those with a yes that must be sent, the latter also for two `close` at once and for a sender that is held, and fails when a count is zero.
  - Five copies must fail it. Three send too much: one in which the record is the point, one whose answers count without the third step, and one whose second `close` decides at its look. Two lose a yes that must be sent: one that never does the third step, and one whose second `close` forgets what was fresh.
  - It has two parts. The first is the 8,031 orders that showed the first form wrong, with the third step right after `state/closed`, up to ten steps long. The second mixes the third step with everything else, up to eight steps, nine for a sender beside a start. Each holds cases that the other does not. The prototype took 34 seconds for the first.
  - For the second it ran 30,469 orders in 76 seconds, with one small folder for each order, removed at once, and eight orders at a time. It looks once at each beginning that orders share. More at a time is not faster, because the disk is what it waits for. It has the test package of the twin check, or one of its own when a run at six times the length would pass eight minutes.
- **The same on the compiled commands,** each followed by `telemetry export --final` with no new consent:
  - A start held before its rename, with a `close` or the event alone at that point; the start first; the start killed there. `close` must end while the start is still held, and `serve --stop` must work after each.
  - A yes after a whole `close`, before `state/closed`, before the third step, after a `close` killed there, and after one killed at its record and followed by the event alone; each with a second `close`. The first one must send, and so must the way out.
  - An `agents add` and a `serve --detach` that run between the record and `state/closed`, and beside a `close` that cannot write `state/closed`: they end at once, and the late yes still sends.
  - A second `close` that is held at its look: a yes written there must send, and one that had already sent must be refused when `state/closed` is removed there, with and without the event after it.
  - A copy without the third step must send in the case of a yes before `state/closed`.
  - The exchange runs on each system that the tests run on. One case makes it answer that the file system does not have it: `close` ends as today, and a yes that was fresh is refused.
- **What the twin check does not see.** It compares what may be sent, not bytes, and it has no real process. These run on the compiled commands: the earlier state after a failed start beside a service of an earlier version; a second `serve --detach` that finds a service which then ends; a parent killed while its child holds the service lock, and just before it confirms; a start that is ready after `close`, as `agents add` and as `serve --detach`; and a `serve` in the foreground, which must confirm.
- **Negative controls.** Three more copies of the source must fail the checks on the compiled commands: one whose senders look only at the new choice, one in which a failed start puts the earlier choice back without looking whether another start succeeded, and one whose service confirms although its parent has not. Each must fail the cases that it breaks and pass a case that it does not.
- **A lock that is taken for a moment.** The test holds the lock and gives the command a clock that lets go of it at the chosen pause. So each number of looks is a case with one result, without a race. It covers check 4, the last step, the service's own lock and the look after the child has ended.
- **A round without `state/`.** `serve` runs in a round that `init` made and whose `state/` was removed. The approved test uses an empty folder, which is not a round, and would not see a `state/` that is created.
- **The gate on the real paths.** The compiled `agents up`, `agents add`, `serve --detach` and `serve` each run once with a choice that the plan does not allow, and are refused. The source test of `R3.AC13` also holds the four start functions, `agents.Up`, `agents.Add`, `serve.StartDetached` and `serve.Run`, with the file and the number of their callers. A new caller fails it until somebody has looked at its gate. There is no other machinery.
- **Values of 0.10.0.** No test runs that version, except the manual check of `R4.AC7`. What it printed or wrote was recorded once from its binary and stands in the tests as data, with the way it was recorded.
- **A launch ID in the shell that runs the tests.** It changes the settings that a command reads. Each new test sets or removes it itself.
- **A collector off the machine.** Only in process, with a transport that cannot connect and counts each attempt, and a stub in place of the service process. The built binary never gets such an address.
- **Disk.** One binary for each variant of the source, linked into the rounds. At most eight rounds exist at a time. A case puts back the files that `init` wrote and empties `state/`, and does not install a round again. The campaign removes its rounds when it ends and keeps its results. The rounds link the binary and do not copy it. The proofs need seven programs of about 15 MB: the product, the program with the hook, the copy that keeps its shared lock, the three copies of a tentative choice and the control of `R4.AC6`. The copy without the third step is an eighth. The three copies of the twin check and the five of the orders around a close are test binaries of about 7 MB. Each of its orders has a small folder, which it removes at once. With the test binaries, eight rounds and the logs, the estimated peak is 380 MB, without the build cache. The prototype held 200 MB with five programs and nine test binaries.

### The states around the close

The check of `R4.AC6` uses these finite sets. The expected letter of each combination stands in the check as text, and no code of the product computes it.

| Part | Values |
| --- | --- |
| Active choice | never stored; off; `metadata`; `full`; another collector at `full`; damaged |
| Plan | off; yes to `metadata`; yes to `full`; yes to another collector at `full`; yes with words added; yes inside a comment |
| Lines of `factory.env` | none; the collector; the collector and `metadata`; the collector and `full`; another collector and `full`; the collector, `full` and `OTEL_SDK_DISABLED="true"` |
| Shell | no setting; the collector and `full`; `metadata` only; another collector and `full`; the collector, `full` and `OTEL_SDK_DISABLED=false`; an empty endpoint |

A first `close` has 6 x 6 x 6 x 6 = 1,296 combinations. A second one has 6 x 6 x 6 = 216: the active choice, the plan now and the plan at the first close, with the collector and `full` recorded and no setting in the shell. Each one runs `close`, then `telemetry export --final` from the same shell. Where the warning names a command, the check does what the warning asks, types that command as printed, and expects requests. The prototype ran 4,536 such pairs in 277 seconds with eight processes, so this check should take one to two minutes here. A run with one round for each process, put back between the combinations, took 0.11 seconds of one process for each. A slow runner can take six times as long, and `go test` gives each package ten minutes. So the check has a test package of its own, apart from `internal/cli`, and starts one process for each processor, eight at most. The implementer measures it, and splits the first closes from the second ones when a run at six times its length would pass eight minutes.

Named cases add what the sets do not hold: the untouched line and the word `off` at the first close, each followed by a late yes; a recorded endpoint with a user and a password; a header of another collector in the shell; a lost choice; a fresh yes whose first export fails and whose second one sends; a yes whose lines were forgotten; a launch ID in the environment of `close`.

The negative control builds a second binary, where `close` has one more condition of its own, and expects the check to report differences. It stops at the first difference of each kind of close.

### Existing proofs

The 157 Go tests and the shell check in the tables of `C4` get their synthetic yes as `C4` allows. The Go tests share one helper in `internal/telemetry/telemetrytest`. The shell check writes the same lines in its own set-up. Only set-up lines are added.

Two of the 157 meet the gate after they have started a worker, and need this:

- `TestCoreCloseOnlyStopsWatcher`, enabled: `agents add` runs before the test writes its endpoint, so the active choice would be off when the service starts. The set-up adds the yes and its endpoint line, for a loopback collector of its own, before `agents add`. It adds the same endpoint line again after the line that the test writes, because the last line counts. No line of the test is moved or removed, and the disabled case gets nothing. The yes, the stored choice and the service then name one collector, that of the set-up. The collector that the test itself makes gets no request, and no assertion of the test looks at it. A new test proves this on the compiled commands: the first start, the stored choice and the requests of the service name one collector, and a second one, named by an earlier line, receives nothing.
- `TestCoreUpServeHandoff`, enabled: it calls `agents.Up` without a gate, and then starts the service. The yes alone is enough, because the start itself stores its choice at the last step.

Neither needs another kind of edit. If one did, the operator would have to allow it first.

 The two tests that would pass for the wrong reason, `TestSessions_R11_AC6` and `TestTelemetryDaemon_R20_AC9`, are also run to see their original cause. The thirteen features of `C4` are verified again. Their packages run with and without a launch ID in the environment. If another test fails, the implementer stops and reports it before editing it.

### Testability Matrix

Mode: review of the drafted design. Footprint: `internal/round` (`round.go`, `terminals.go`), `internal/telemetry` (`config.go`, `export.go`, `transport.go`, `lifecycle/daemon.go`, `lifecycle/sample.go`), `internal/serve` (`run.go`, `lifecycle.go`, `lock.go`), `internal/agents` (`core_plan.go`, `core_start.go`, `telemetry.go`), `internal/closing` (`close.go`, `telemetry.go`, `core.go`), `internal/setup/round.go`, `internal/status/pending.go`, `internal/spool/spool.go`, `internal/cli` (`agents.go`, `serve.go`, `telemetry.go`, `telemetry_daemon.go`, `perm.go`, `actor.go`).

"Checkpoint" means that the proof builds the binary or starts processes. "Stated" means a value that the criterion gives.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | A registered caller on the fake Core runs `up` and `add` | Exit, Core requests, bytes of the files | Stated | example | inner loop | G1 |
| `R1.AC2` | The same preview from both callers | Output and exit | Invariant: equal | differential | inner loop | none |
| `R1.AC3` | `close`, the event alone, a folder; both orders | Exit, text, Core calls | Stated | example | inner loop | G2 |
| `R1.AC4` | `serve` around a `close`, both orders | Exit, process and lock left | Stated | example | checkpoint | G2 |
| `R1.AC5` | A worker's terminal ends, then `add` | One launch request | Stated | example | inner loop | none |
| `R2.AC1` | The compiled command in each environment | `telemetry status`, spool, request | Stated | contract | checkpoint | none |
| `R2.AC2` | The same with the choice off or narrowed | Requests at the collector, spool | Stated | contract | checkpoint | none |
| `R2.AC3` | `up` with the choice off and on | Telemetry lock, requests | Stated | example | checkpoint | none |
| `R2.AC4` | Previews over the listed records | Output and exit | Stated | example | inner loop | none |
| `R2.AC5` | Markers in headers and endpoint | Files, output, logs, launch request | Invariant: no marker | property | checkpoint | none |
| `R2.AC6` | A server environment with markers; a collector that wants a token | Requests, spool, exit | Stated | contract | checkpoint | none |
| `R2.AC7` | Damaged records, an unknown launch ID, a tentative choice | Exit, requests, status text | Stated | example | checkpoint | none |
| `R2.AC8` | A round never started: a worker's `telemetry export` and `telemetry daemon`, each with and without the yes; the same beside a tentative choice, with a wider setting in the environment | Exit, requests, processes | Stated | example | checkpoint | none |
| `R2.AC9` | The same round | `telemetry status`, spool | Recorded values of 0.10.0 | differential | checkpoint | none |
| `R3.AC1` | Records in conflict, both orders of the lines | Exit, setting named, no effect | Stated | example | inner loop | none |
| `R3.AC2` | Each missing line | Exit, line named | Stated | example | inner loop | none |
| `R3.AC3` | Each edit and its undo under a running service; a worker's export and its daemon after an edit, with a lesser setting in the environment and beside a lesser tentative choice | Requests for each pass, `serve.log` | Stated | example | checkpoint | G3 |
| `R3.AC3`, `R2.AC8`, `R3.AC10` | The twin check, senders | The choice that the command may send with | Invariant: never beyond the same round without the tentative choice; one copy must fail it | differential | inner loop | none |
| `R3.AC4` | An empty endpoint in the caller | Status of worker and service | Stated | example | checkpoint | none |
| `R3.AC5` | Supported records, two shells | Requests, status | Stated | example | checkpoint | none |
| `R3.AC6` | Each damage to the yes | Exit, text, requests | Worked examples of the criterion | example | inner loop for the parser, checkpoint for the binary | G4 |
| `R3.AC7` | `init` over a product made from a round | Exit, text, requests | Stated | example | checkpoint | G5 |
| `R3.AC9` | The stored choice lost, damaged, a folder | Requests for each pass, `serve.log` | Stated | example | checkpoint | G3, G6 |
| `R3.AC10` | Each record state, four commands; a tentative choice, wider and narrower than the earlier one, held at each point, then failed, killed and confirmed | Exit, line, requests, capture mode, spool bytes | Stated | example | checkpoint | G2, G4, G6 |
| `R3.AC11` | Each edit and its undo under a daemon | Requests for each pass, `daemon.log`, spool | Stated | example | checkpoint | G3, G6 |
| `R3.AC12` | `init` over each source of a yes | Bytes of the plan, standard error, requests | Recorded values of 0.10.0 for the other lines | differential | checkpoint | none |
| `R3.AC13` | The source, and copies with a caller added | Places found by the test | A list written in the test | property | inner loop | G7 |
| `R4.AC1` | `up` and `add` with another choice, both directions; refused for a name taken, a label in use and a launch that Core rejects, with none, a narrower and a wider choice stored; the same rejection after a service with the same choice went on, left running and stopped again; the same rejection beside a service of an earlier version; `state/serve.lock` that cannot be opened, with the same choice, another one and none | Exit, text, files, launches, bytes of the stored choice | Stated | example | inner loop; checkpoint beside a service | G2 |
| `R4.AC2` | `serve` with another choice, stopped and running; a start refused for a telemetry daemon that runs, or that starts between the store and the child, wider and narrower, detached and in the foreground; an `agents add` or a service with the same choice that goes on in between, left running and stopped again, with a wider choice stored before and with none; both starts fail, in both orders; two `serve --detach` at once, with the same choice and with different ones; a lock that is let go at each pause, also after the child has ended; a service whose choice cannot be confirmed; a second start that finds a service which never gets ready; a parent killed while its child holds the service lock, and just before it confirms; a round without `state/` | Exit, standard error, processes, requests, the choice that the worker reports, bytes of the stored choice, files made | Stated | example | checkpoint; inner loop for the looks | G2, G11 |
| `R4.AC3` | A stop, then another choice; `up` against `serve --detach` in both orders, held before the exclusive lock, after the store and at the first launch, with different choices and with the same one | Bytes of the stored choice, launches, processes, requests at each collector | Stated | example | checkpoint | G2 |
| `R4.AC3`, `R3.AC10` | The twin check, starts: every order of two starts and a `close` | The last confirmed choice in the file | The test's own list of the successes in an open round; two copies must fail it | property | checkpoint | G12 |
| `R3.AC10`, `R4.AC6`, `R1.AC3`, `R1.AC4` | Every order around a close: one or two `close`, each ending or stopping after each step, the event, the yes, one or two starts, a sender that is held, the round opened again; the listed cases on the compiled commands | What a command may send after each step, requests of `telemetry export --final` and of a second `close`, the end of `close` while a start is held | The test's own list of the starts and of the yes: never more than it allows, and a yes after a whole `close` sends; five copies must fail it, three that send too much and two that lose a yes | property | checkpoint | G2, G13 |
| `R4.AC4` | A damaged file, no permission, a failed write; `agents add` that cannot prepare the final file while another start is held | Exit, file named, no process, no launch | Stated | example | inner loop; checkpoint beside a held start | G2, G6 |
| `R4.AC5` | Registrations of 0.10.0 | Exit, one warning, stored choice | A recorded file of 0.10.0 | example | checkpoint | none |
| `R4.AC6` | The sets above, `close` and then the command; `close` while a wider choice is tentative, and then the start is ready, as `agents add` and as `serve --detach` | Two exits, warning, requests, spool | Text written in the check, and the second run | differential | checkpoint | G8 |
| `R4.AC7` | A service of 0.10.0, on and off | Exit, text, processes | Stated | contract | checkpoint | G9 |
| `R5.AC1` | The documents | The text of each section | Statements written in the test | example | inner loop | G10 |
| `R5.AC2` | The templates, then a round that follows them | Text; service and requests | Stated | example | checkpoint | none |

Gaps, each with its smallest change:

- G1, `R1.AC1`, observability: `connect` drops the identity that it checks, so a test sees no reason. Change: pass it to the gate (`internal/agents/core_plan.go#connect`). Accepted.
- G2, `R1.AC3`, `R1.AC4`, `R3.AC10`, `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC4`, controllability: the order of two commands, one of them in a child process. Change: one hook with six points in the gate, three in `close` and those between the reads of a sender, empty in the product, and a program under `testdata` that sets it for the child too (How the proofs run). For `add` against `close` the fake Core can already hold the first call. Accepted.
- G3, `R3.AC3`, `R3.AC9`, `R3.AC11`, controllability: the moment of a pass. `lifecycle.LoopOptions` already takes the clock and `OnTick`, so the inner cases need no change. The compiled service runs with a short `--interval` and a short `--sample-interval`, and the check follows the log and the spool as How the proofs run says. Accepted, no design change.
- G4, `R3.AC6`, `R3.AC10`, cost: more than a hundred cases with a process each. Change: the parser and the rule are pure and are tested in process. The binary runs the listed cases in one round for each lane (The records and the rule). Accepted.
- G5, `R3.AC7`, observability: a collector off the machine must not be reached even when the check fails. `telemetry.Options.HTTPClient` and `agents.Options.StartServe` already exist. What stays unseen is a real send off the machine, and the evidence says so. Accepted, no design change.
- G6, `R3.AC9`, `R3.AC10`, `R3.AC11`, `R4.AC4`, observability: with a single file, a lost choice looks like a round never started. Change: the folder of the stored choice (The stored choice). Accepted.
- G7, `R3.AC13`, oracle: a list made by the test's own search would accept any source. Change: the places and their number for each file stand in the test. Accepted.
- G8, `R4.AC6`, oracle and cost: expected results from the rule itself would prove nothing, and open sets have no end. Change: the finite sets, their results as text, and a built negative control (The states around the close). Accepted.
- G9, `R4.AC7`, controllability: a service of 0.10.0 needs its binary. Change: none in the design. The test holds both locks and writes the pid files as that version does, and a manual check at the end runs the real 0.10.0 binary once. What the locks do not show is the real old process. Accepted.
- G10, `R5.AC1`, oracle: a test finds sentences and cannot judge whether a reader understands them. Change: none. The code review reads the text. Accepted.
- G11, `R4.AC2`, controllability: a lock that is taken for a moment is a race. Change: the pause between two looks uses the command's clock, which a test already gives (The last step). Accepted.
- G12, `R4.AC3`, `R3.AC10`, controllability and cost: every order of two starts, as commands, would take thousands of processes, and a wait for the lock would depend on the load. Change: one type holds the last step and takes the clock and the pause of its command, so the orders run in process and a wait is one more point (The last step). What stays unseen is a real process, and the cases on the compiled commands cover it. Accepted.
- G13, `R3.AC10`, observability: from outside, nothing tells whether a choice was confirmed, or a yes written, before or after a close. Change: the record of the close holds the last confirmed choice, a confirmed choice keeps what it replaced, and a third step of `close` says to which closing the record belongs. A second `close` exchanges `state/closed`, so it knows whether the round had stayed closed (The order between a start and a close, Close). Accepted.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | The start gate, checks 1 and 2, and the second look of `serve` in its last step. Tests with the fake Core and both orders. |
| `R2` | Who reads which settings, the stored choice and the preview. The compiled command in the environments of pi and of Claude Code. |
| `R3` | The rule, `SendSettings`, the pause of the loops, `init` and the source test. Tests of the rule, and the binary against loopback collectors. |
| `R4` | The last step, two starts at once, the stored choice and Close. The states around the close and their negative control. |
| `R5` | Documents and templates. Tests of the text, and a round that follows the templates. |
| `NFR1` | One rule for every way to send, a stored choice whose loss is seen, a choice that widens nothing before a start has succeeded with it in an open round, and records that can only take away. The source test, the twin check, every order around a close, and the cases with a lost or damaged record. No worker is registered under a choice other than the stored one, with or without a gate. |
| `NFR2` | One text for each refusal, with the way to go on. A refusal comes before the choice is stored, before a worker is registered and before a process is created (The last step). A start that fails after the store puts the earlier choice back, unless another start has succeeded with the new one or something was made under it. Tests compare the files before and after, the stored choice included. |
| `NFR3` | How the proofs run: fake Core, loopback, two environments, a transport that cannot connect, controlled orders and a bound on disk. |
