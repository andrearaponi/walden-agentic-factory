---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-23T20:52:53Z
last_modified: 2026-12-23T20:52:53Z
approved_fingerprint: sha256:e5e5224ba7f751610590aaac305e35df8e1f205a24f869a98d5857ccf3d87465
source_requirements_approved_at: 2026-12-23T20:21:41Z
source_requirements_fingerprint: sha256:e91de46f637622845e20fabd96b4daf07cd38ea6e969996dfea918600ef3b5df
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

`internal/round/records.go` reads each record once and returns a `Records` value: the plan's answer, the recorded settings, the active choice with what limits it (never stored, stored, or unreadable with its cause), and whether the round is closed. It opens the event log only for a start, or when the answer can change what may be sent. It has no other effect.

`internal/round/consent.go` holds the rule. It opens no file and reads no environment:

- `Supported(choice)` is the definition of *Supported choice*.
- `Exceeds(choice)` compares a choice with the active one. An unreadable active choice is always exceeded. A round that never stored one is never exceeded. The file can also hold choices of starts that have not succeeded (The last step). The question is asked of each choice in it, and any of them can make the answer yes.
- `MaySend(choice)` is the definition of *Allowed to send*. It has no case for a closed round and none for a kind of command.
- Each refusal is a value with the record that caused it (the Telemetry line, a named line of `factory.env`, the active choice, or its file), and one text. A start, a command, a log and a warning print that text. It always gives the form of a yes and its section, also when the record is a line of `factory.env` or the active choice.

`internal/round/planyes.go` reads the plan: the Telemetry line, the section `## Goal`, comments and fences. It has the one function that says whether a line reads as a yes. The rule and `init` use that same function.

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

For a worker's command, `Supported` is asked of the choice that counts, before anything narrows it. This order matters: `metadata` can be supported where `full` is not, so narrowing first would let a command send where it may not. While the file holds a tentative choice or a limit, the steps are:

1. The confirmed choice counts while it is supported, else off.
2. When none is confirmed, the settings that the command has in 0.10.0 take its place. For a command that sends, they too count only while their choice is supported (`R2.AC8`).
3. The result is the lesser of that, the limit and the tentative choice (The last step). It must be supported too, else off.
4. The command's own environment narrows the result.

For a worker's command, off means what it means today: `telemetry export` and `telemetry daemon` exit 0, send nothing and start nothing. A worker's daemon asks again at each pass, so it stops sending when the yes is taken back.

`telemetry.SendSettings(factory, options, sender)` answers for the four ways to send: a command, a daemon pass, a service pass and a worker's command. It returns the settings to send with, or the refusal. The caller puts those settings in `telemetry.Options.Resolved`, and `ExportPass` uses them without a second read. So the choice that was checked is the choice that is sent.

- `internal/cli/telemetry.go` asks before the export, and exits 1 with one line on a refusal. Telemetry that is off stays a silent exit 0. The scheme of an address is judged after the yes, by the code that judges it now.
- `internal/cli/telemetry_daemon.go` asks before it starts or reports a daemon. The foreground loop asks again at each pass.
- `lifecycle.RunLoop` gets one optional field, `Settings`, which it calls before each export. On a refusal it does not export. It writes the cause once in `state/telemetry/daemon.log`, again only when the cause changes, and one line when it resumes. The samples go on. A loop whose own settings have telemetry off takes no sample, as now.
- `internal/cli/serve.go` gives the service the same field through `serve.Deps`, and a function that writes the cause on standard error, which is `state/serve.log`.

The new fields are empty for a caller that does not set them, as in the existing tests that call `ExportPass`, `RunLoop` or `serve.Run` directly (`C5`). The three commands always set them. The source test of `R3.AC13` fixes the list of callers, and each command is also driven with its yes taken back.

### The stored choice

The active choice is in `state/telemetry-choice/active.json`: a version, and for each choice in it on or off, the collector, the capture mode, and the source of each part. Beside the confirmed choice the file holds what limits it (The last step). A reader gets all of it in one read. Both the folder and the file mean something:

| On disk | Meaning |
| --- | --- |
| No folder | No start of this version stored a choice. There is nothing to exceed. |
| The folder with a valid file | The active choice. When the file says that none is confirmed, there is nothing to exceed, as with no folder. A limit or a tentative choice in it still takes away. |
| The folder without the file; a file that is cut short, damaged, of an unknown version, unreadable or not a regular file; a path of the folder that is not a folder | The stored choice cannot be read. Every start refuses. Every send command refuses and `close` skips its export, in an open round and in a closed one. The service and the daemon pause, and a worker's command runs with telemetry off. The message names the file and the cause. |

The first store writes the file in a temporary folder beside it, and then renames that folder. A later store replaces the file with a rename. Each writer has a temporary file or folder of its own, with a name that no other writer can have, as `serve.WriteAtomic` makes it. A crash therefore leaves the old state or the new one, and never a folder without its file. The reader takes the whole file as one strict JSON object, with no unknown field and nothing after it, so no shorter piece of a valid file is valid. No other file is in the folder: the temporary file of a store and the files of the starts are in `state/`. No command removes the folder, so a folder without its file is always a lost choice.

This decides one point that the requirements leave to the design. `NFR1` says that a round without a stored choice is no doubt, "because the factory cannot tell" it from one whose stored choice was deleted. With the folder, the factory can tell when only the file is lost. That round had a start, so by the definition of *Active choice* it is not a round without a stored choice: its choice cannot be read. The exception of `NFR1` is left with the case that gives its reason, a round where every trace is gone. No criterion changes, and the factory sends less than under the other reading, never more.

**The limit.** When someone removes the whole folder `state/telemetry-choice`, nothing in the round says that a start ever stored a choice. `state/terminals.json`, `state/serve.log` and `state/serve.lock` can show that a team or a service ran, but a round of 0.10.0 has them too. The round counts as never started, and its yes and its lines decide. A service that runs is the exception: it knows that its start stored a choice, and pauses. `C3` already excludes a person who edits the round's files.

**The way out of an unreadable choice.** In an open round the refusal of a start says: put the file back, or, when the operator decides the telemetry again, stop the workers and the service, remove the folder and start. The refusal of a send command and the warning of `close` name the file, and do not suggest to remove it. In a closed round no start can store another choice, so nothing is sent unless the operator opens the round again and starts it.

### The start gate

`internal/cli/start_gate.go` is the check of `agents up`, `agents add` and `serve`. The checks run in this order, and a refusal ends the command before the next one. They store nothing and touch no file: the choice is stored later, by the last step of the start (The last step), which also looks at the closed round once more. Only that second look admits the start: an `add` that is caught between the two is refused and launches nothing, and one that was admitted before `close` wrote its file finishes as today.

1. **The round is open.** `state/closed` or a folded `round.closed` event refuses, and names which one. This runs before any contact with Core. The test for a closed round moves from `internal/status` to `internal/round`, and both use it.
2. **The caller is the assistant,** for a live `up` or `add`. `internal/agents` already identifies the caller on its control connection and drops the answer. It now passes it to the gate, so there is no second call to Core. The previews skip this check.
3. **The choice is supported.** This covers `R3.AC1`, `R3.AC2` and `R3.AC6`.
4. **The choice agrees with the round.** The active one is here the confirmed choice, or the tentative one when something was made under it (The last step). A choice other than that is refused while the service runs or a registered worker is not confirmed absent. A running service without a stored choice is refused as `R4.AC7` says. This first look takes no lock. It lets a start refuse before it does anything, and the last step looks again under the start lock.

`internal/agents` gets the gate through `Options`. In the product only `agents up` and `agents add` call it, and one function of `internal/cli` builds the `Options` of both, with the gate. The internal start function keeps working in a closed round without it, as the approved proof of `factory-herdr-core#R6.AC5` needs.

A registered worker is confirmed absent only when its presence is `Absent` or `Finished`. `up` and `add` take it from the view that they already have. `serve` reads Core only when it must know: a choice other than the stored one, or no stored choice with telemetry on, and in both cases only when the round has registrations. A `serve` with the active choice, or with telemetry off in a round without a stored choice, makes no new call to Core.

A preview runs checks 1 and 3, and compares the choices without the lock. It writes nothing.

### The last step

The *Active choice* is the choice of the last *permitted* start. So the store comes after every refusal of the start and before its first process. Under the start lock, the last step admits the start, makes check 4 again on what it reads there, runs the refusals that the command has left, and stores the choice when the file does not hold it already.

| Start | Refusals that it has left | The store comes just before |
| --- | --- | --- |
| `up`, `add` | None. The static checks, the names on Core and the free launch label come earlier | The first launch is registered in `state/terminals.json`. Check 4 uses the workers that the command already saw: the launch lock keeps their registrations as they are |
| `serve --detach` | Only when no service runs: a telemetry daemon that runs while this start has telemetry on (`factory-serve#R1.AC10`), and that counts only when a second look at the service still finds none, a log that cannot be opened, a program that is not found | The service process is created |
| `serve` in the foreground, also as the child of `--detach` | `state/serve.lock` that another process holds, then the same telemetry daemon, in this order as today (step 5 below) | It publishes its process ID and starts its loops. The child stores nothing: its parent has done it |

- One type in `internal/round` holds this step, with the store, the record of a success and the way back. `internal/agents` and `internal/serve` call it. It takes the clock and the pause of its command, so a test sees each wait.
- A refusal on this list leaves the stored choice as it was, whether the start would widen it or narrow it.
- Check 4 judges a service that runs, and it comes before this list. It refuses another choice. With the same choice `serve --detach` goes on, and records its success when that service is ready. The order matters: a service with telemetry on holds `state/telemetry/daemon.lock` itself (`factory-serve#R1.AC8`), so a look at that lock first would take the start's own service for a standalone daemon.
- With telemetry off on both sides and no stored choice, `serve --detach` finds the service that runs, stores its choice and prints `serve: already running`, as `R4.AC7` asks.
- A look at `state/serve.lock` or at `state/telemetry/daemon.lock` takes that lock for a moment. So do `factory status` and another start that looks. A lock that is found taken is therefore tried again, five times in all and 5 ms apart, before it counts as a service or a daemon that runs. This holds for the last step, for check 4 before it, and for the service when it takes `state/serve.lock` for itself. `serve --detach` looks once more after its child has ended, and repeats that look too. The pause between two looks uses the clock that the command receives.
- A `state/serve.lock` that cannot be opened is neither free nor taken. `serve` and `serve --detach` refuse, as now. `up` and `add` refuse only when they must know whether a service runs: with a choice other than the stored one, or with telemetry on and none stored. They name the file. With their own choice stored, or with telemetry off and none stored, they do not need the answer and go on, unless `state/telemetry/daemon.lock` shows that a service exports (`R4.AC7`), and `up` warns that the service did not start (`factory-agents#R6.AC9`). For `state/telemetry/daemon.lock` nothing changes: `serve` goes on with the warning that its loop stopped, and `serve --detach` gives up after its 10 seconds.
- Only `up` and `add` create `state/` when it is not there, as the first registration does now. `serve`, detached or in the foreground, refuses there before it takes the start lock, and creates no file (`factory-serve#R1.AC5`).
- `internal/agents` makes this step itself, on every path that launches a worker, so no worker is ever registered under a choice other than the stored one. This does not depend on the gate. A start without a gate, as in tests that call `agents.Up` directly, stores its choice when the round has none, goes on when the stored one is its own, and refuses when it is another one or cannot be read. What it lacks are the other checks. In a closed round it goes on too, as the approved proof of `factory-herdr-core#R6.AC5` needs, but it never succeeds there: its choice stays tentative. A stored choice is not a yes: without a supported choice nothing is sent under it.

**A start that has not succeeded can only take away** (`R4.AC8`). What a start stores is *tentative* until it succeeds, and it stands in the file beside the last confirmed choice, never in its place. `state/telemetry-choice/active.json` holds:

| Part | Meaning |
| --- | --- |
| Confirmed | The choice of the last start that succeeded, or none |
| Before | What the confirmed choice replaced: the earlier confirmed choice and the limit that stood beside it, each of them or none. One level only. It matters only after a `round.closed` event (The order between a start and a close) |
| Limit | The lesser of the choices that earlier starts left without success, or none |
| Tentative | The choice of the last start that has stored one and has not succeeded, or none. With it: the name of that start's own file, the launch IDs that `state/terminals.json` held at that moment, and the process ID of the service that ran then, if one did. Only a service of an earlier version can: beside another service, a start with another choice is refused |

Everybody who sends gets the lesser of all the choices that are there (Who reads which settings): `telemetry export`, `--final` or not, `telemetry daemon` at each pass, the export of `close`, and a worker's command. A narrower choice therefore counts at once, and a wider one only after a success. While a tentative one is there, the service sends nothing: its settings are those of its own start, and it waits for that start. With nothing confirmed there is nothing to exceed: the records decide for a typed command, the worker's own supported settings for a worker's command, and the limit and the tentative choice can still take away.

**The limit is what one failure leaves to the next start.** A round ran at `full`, a start at `metadata` died after its store, and a start at `full` stores its choice. Without the limit this last store would let an export at `full` send again, although neither start has succeeded. So a start that stores over a tentative choice puts that one into the limit, in the same write. Only a success takes the limit away, and then it goes with everything that was tentative.

**The start's own file.** Every start that is being admitted, also one that finds its choice already stored, first makes a file `state/.start-<its process ID>-<random>` and keeps it open. Before it launches anything it writes there the whole content of `active.json` as it will be after its success. It writes through the open file and never makes the name again. A `close` takes these files away (The order between a start and a close). A start that no longer has its file has been overtaken: it cannot succeed any more, whatever it finds later.

**After its store, a start changes the choice in one way only: it renames its own file over `active.json`.** It does so when it succeeds, and when it fails and takes its choice out. If the file is gone, the rename fails and nothing changes. So no look at the file, however recent, stands between a `close` and what a start does to the choice.

The steps, under the start lock:

1. It makes its own file, still empty. A start that begins again has its file already, and is refused when the file is gone (Two starts at once).
2. It takes away the temporary files of a `close` and looks whether the round is open, by both markers. It is admitted, or refuses because the round is closed.
3. With either lock, it reads the stored choice, the registrations and the service again, and makes check 4 on them. What it had read before counts for nothing. A start that is refused here has taken no file of another start.
4. It runs the refusals that it has left. `serve` in the foreground has its own at step 5.
5. `serve` in the foreground now takes `state/serve.lock`, and refuses when another process holds it. Then it looks at the telemetry daemon, and whether its own file is still there. It ends with exit 1 when a daemon runs or the file is gone. From here on its own lock never counts as a service that runs: not in what its store lists, and not when it takes its choice out.
6. When the file already holds its choice, it leaves that file as it is, and it takes no file of another start. Otherwise it is about to store, and it has the exclusive lock. It takes away the files of all other starts and reads the stored choice once more. Everything that it writes comes from this last reading.
7. It writes into its own file what `active.json` will be after its success. When it is about to store, it then stores its choice as tentative, over what it read at step 6: the confirmed choice and what stands as before stay, and a tentative choice that was there goes into the limit.

The file *holds the choice of a start* when that is the tentative choice, or when nothing is tentative, there is no limit, and it is the confirmed one. With anything else beside it, a start with the confirmed choice stores it as tentative like any other. So the choice of a dead start does not stay in the file for good.

**A start takes the files of the others only when it is about to store.** Another start can still be waiting to record its success, with its file in place and without the lock: `add`, and `up` with one launch, wait for their worker in this way. To take its file is to end its success. So the two sides are:

- *Not earlier.* Before check 4 the start does not know whether it will store. If it took the files and was then refused, neither of the two would have its choice recorded, and `R4.AC3` wants one active choice and the later start refused. The same holds for a start that finds its own choice there and then fails.
- *Not without a new reading.* Until its file is gone, the other start may record its success, also after check 4. The last reading sees that. Check 4 need not be made again: such a success only confirms a choice that was already there, and under the exclusive lock workers and services can only end. From then on it cannot: a late rename would undo the store. Nobody else can be admitted meanwhile, because the lock is exclusive.

One loss is left, as before. A start that is killed after it has taken the files, or whose store fails there, leaves the other one without a success. Less is sent then, and the same start can be made again.

A refusal, or a failure to list, remove, read or write in these steps, ends the start as for any choice that cannot be saved (`R4.AC4`): it takes its own file away and leaves the stored choice as it was. A listing that fails is never taken for an empty one. A file that is gone between the listing and its removal is no failure: its owner has just succeeded or ended.

**The content after a success** is the choice as confirmed, and as before the pair of the confirmed choice and the limit that the store left in `active.json`. The choice of a dead start is in that limit, so it is in what stands as before too. Nothing is tentative and there is no limit. When the choice was confirmed already, the content is the file as it was read.

**It succeeds** when it is ready, finds the round open by both markers, and its rename goes through. Any start with the same choice can record the success, not only the one that stored it, and the first one is enough.

| Start | It is ready when |
| --- | --- |
| `up`, `add` | The first worker that it launches is ready. A worker that is created and never gets ready is not enough |
| `serve --detach` | Its child is ready, or the service that it finds is. It asks of that service what it asks of its own child: the pid file and, with telemetry on, the lock of the daemon. It records its success before it prints its line |
| `serve` in the foreground | It has published its process ID and started its loops. A telemetry loop that does not start leaves a warning and the service goes on, as today |

- When `serve --detach` finds a service that is not ready, it prints `serve: already running` and exits 0, as today, and leaves the choice tentative.
- When the rename fails although the file is there, the workers and the service go on, the start exits 0, and one warning names the file and the cause. The choice stays tentative, so nobody sends more. A `serve --detach` with the same choice, run when the file can be written, records it. `up` and `add` cannot be run again for that: they refuse while their workers live.

**A published process ID means a service that has made its last look.** Today `state/serve.pid` is written together with the lock. A parent with telemetry off takes its child as ready from that moment, so it could succeed and give its file away before the child has looked for it. The child would then end for a success. So the order in the service changes, for the child and in the foreground:

1. It takes `state/serve.lock` and takes away the process ID that an earlier service may have left.
2. It makes its last look. The child looks for its parent's file, by the parent's process ID, and for a closed round. It also looks whether the stored choice is its own. In the foreground this is the look for its own file at step 5 above. If one of them is not as it must be, it ends with exit 1. The parent cannot have succeeded yet, so a missing file can only mean that the start was overtaken or that the parent has died.
3. It publishes its process ID.
4. It looks once more for `state/closed`, and ends if it is there.

`close` and `serve --stop` can meet the lock without a process ID. They look again in the way in which every start looks at a lock that is taken, five times and 5 ms apart, and then report it as today. A child that is held there for longer still finds `state/closed` at its fourth step. If the round has also been opened again by then, its parent is overtaken and stops it.

The child of `serve --detach` never records a success: its parent can still give up and stop it. The parent hands it the open `state/` as descriptor 3, and the child compares that with `state/` by device and file number. It does so before it opens any file, because later its own `state/` could get the number 3. Then it closes the descriptor, which shares the start lock of its parent, and takes that lock shared for itself. It makes no file of its own. Its first pass waits for the parent, for one second at most. A pass that finds the choice still tentative sends nothing and writes the cause, like any other pause.

**A start that was overtaken says so.** Its message names the cause: a `close` that began while it ran, the event, or a later start that took its place. It promises one thing about the choice: it says that the choice of this start is not the active one, unless that choice is the confirmed one and nothing stands beside it when the message is written. In that case it says only that the start has not succeeded. That is common, because most starts have the choice that the round already has. A choice that this start has stored and that is still tentative is not the active one. If the file cannot be read, the message names it. The message goes to standard error in every case, also when a worker is ready.

- `serve`, detached or in the foreground, leaves no service and exits 1, whenever it finds out. `serve --detach` stops the child that it made, as it does today when it gives up. It does not stop a service that it only found. The message says to run it again if the round is open.
- `up` and `add` finish as today, with exit 0 and their workers alive (`R1.AC3`). The same command cannot be run again while these live, so the message names `bin/factory serve --detach` with the same settings: in an open round it finds the tentative choice, starts the service and records the choice.

**The service at the end of `up`** is a start of its own: `serve --detach` is admitted, reads and compares for itself, with what is there at that moment. `up` makes it only when it has recorded its own success, and that cannot change any more. An `up` that has not does not make it, also when the round is open again: the new start would find the choice of `up` and record it, for an admission from before the `close`. The message of `up` names the command that starts the service.

**A start that fails takes out what it stored, and nothing else.** It stops its child, if it has one. It drops its shared lock and tries the exclusive one, for one second at most. Then it reads the file again, and goes on only when all of this holds:

- it has the exclusive lock, so no other start is going on;
- the round is open, by both markers;
- the choice in the file is still tentative and names this start's own file, so it is the one that stored it;
- nothing was made under the choice: `state/terminals.json` has no launch that the file does not list, and no service runs but the one that the file names. The lock that `serve` in the foreground holds itself does not count.

It writes into its own file what it has just read, without its tentative choice, and renames that over `active.json`. The confirmed choice, what stands as before, and the limit stay as they are, so the failure of this start does not lift the restriction of an earlier one. When no earlier start had failed, the file has the bytes that it had before the store. When nothing is left, the file says that no choice is confirmed, which means the same as no folder.

In every other case the file stays as it is, and with it the restriction:

- A start that a `close` overtook takes nothing out: it has no file to rename. A start that narrows therefore leaves the round with its own choice (`R4.AC8`), also when the `close` was cut off. The next success settles it.
- A start that only found its choice there takes nothing out: the one that stored it may be dead, and what that one took away still counts.
- A launch whose reply from Core was lost is registered, so the choice stays tentative: safe for the senders, and the next start with it can succeed.

**A start that dies** leaves its choice tentative. When its child is already a service, that service runs on and sends nothing. The next start with the same choice goes on, and records it when it succeeds. One with another choice takes the exclusive lock. If nothing was made under the tentative choice, by the last condition above, check 4 compares it with the confirmed one. When none is confirmed, check 4 treats the round as one without a stored choice. Otherwise check 4 compares it with the tentative one, and refuses while a worker or a service is live. When it stores, the dead start's choice goes into the limit.

### What each action of a start relies on

The rule has two halves. An action after a look uses what is there when it acts, or it does not act. And an action takes something from another command only when the start is about to do what it takes it for. A refusal may rest on an earlier look, because it changes nothing, so nothing may be taken before it. This is every action of a start, by the first half:

| Action | What could come after its look | Why it holds |
| --- | --- | --- |
| The gate refuses | Anything | It only refuses, and has taken nothing. That checks 1 and 4 passed there counts for nothing later: the last step makes them again. Check 3 is made only there. Every sender reads the records again, so a yes that is gone since then sends nothing |
| It takes the lock shared or exclusive | A late success of a start that has let go of the lock | The first reading only chooses the lock. Steps 3 and 6 read again |
| It is admitted | A `close` | Its own file is there before the look (The order between a start and a close) |
| It runs the refusals that are left | A telemetry daemon, or a service, that starts after the look | The one who needs a lock takes it itself: the child, or `serve` in the foreground at step 5, before it stores. A telemetry daemon that starts after the look is met after the store, by the child as in the foreground: the start fails and takes its choice out |
| It compares its choice with live workers and with the service | A worker that ends; a launch; a service | It compares under the lock, at step 3. Every launch is registered and every service is made under the start lock, so none can appear. A worker that was confirmed absent does not come back. One that has just ended costs a refusal, no more. The child of a dead start that is still on its way ends when another choice has been stored, because the file of its parent is gone |
| It takes the files of the others | A late success of one of them | It reads the choice once more when they are gone |
| It stores, and prepares its content | A success of another start | Both come from the reading of step 6, after which no other start can change the file |
| It launches, or makes its child | A start with another choice; a `close` | It reads the choice once more after the change of the lock, and is refused or begins again when it is not there (Two starts at once). It keeps the lock until the launch is registered. After a `close`, `up` and `add` finish as today, and the child looks for itself |
| The service publishes its process ID | A `close` | The `close` finds the service, or the service finds the `close`, or the parent does |
| It records its success | A `close`; a later start; the event | The rename fails when the file is gone. An event leaves the doubt that what stands as before answers |
| It takes its choice out | A `close`; a later start | The same rename. Nobody has the lock beside it |
| `up` starts the service | A `close`; an opening | The new start looks for itself, and an `up` that was overtaken makes none |
| It says how it ended | Any store or success of another command | Whether it succeeded cannot change any more. What it says of the stored choice comes from a reading at that moment |

By the second half, these are the actions that change what another command can still do:

| Action | What it takes from another one | When, and why that is enough |
| --- | --- | --- |
| It takes away the temporary file of a `close` | That `close` begins again | On every admission: a start cannot look for a closed round safely without it. It costs the `close` one more round (The order between a start and a close) |
| It holds the start lock | A start with another choice waits, 15 seconds at most, and is then refused. A start that fails meanwhile cannot take its choice out, so that choice stays tentative | Until its last launch is registered or its success is recorded. A start with the same choice goes on as soon as that choice is stored |
| `serve` in the foreground takes `state/serve.lock` | Another service cannot start, and `serve --stop` finds no process ID until it is published | After check 4, so a start that check 4 refuses never holds it, and no call to Core falls into that time |
| It takes the files of the other starts | Their success, and their way to take their choice out | Only when it is about to store |
| It stores its choice | Senders get the lesser choice, and the service pauses | After every refusal. Only a success, or its own taking out, lifts it (`R4.AC8`) |
| It launches a worker, or its child takes `state/serve.lock` | A start with another choice is refused, another service cannot start, and a failed start with the same choice can no longer take that choice out | After the store, or with its choice already there, and under the start lock. This is what `R4.AC1` and `R4.AC2` ask |
| It records its success | The limit and the tentative choice | Its own file is there, so nobody has stored another choice since its admission |
| It takes its choice out | The tentative choice, which another start with the same choice may have found | Only when nothing was made under it. A start that found it can still record its own success, from its own file. One that is changing its lock at that moment begins again |
| It stops its child | A service that a second start with the same choice may have reported | Only its own child, and only when it is overtaken or fails, as today. The second start may have said `already running` of a service that was not ready yet, as today, or have found it ready just before. The message of the first one says to start again |

### Two starts at once

The launch lock covers `up` and `add`, but not `serve`. `serve` cannot take it: it must keep working while a team starts, which can take minutes. The start lock is an advisory lock on the folder `state/`, so it needs no new file. The kernel releases it when the process ends.

1. A start takes the lock *shared*, without waiting, and reads the stored choice. If the file holds its own, it makes the last step, goes on and keeps the lock.
2. Otherwise it drops the shared lock, and then tries the lock *exclusive*, without waiting. It never asks for the exclusive lock while it holds the shared one: two starts that did so would each wait for the other.
3. When either lock is taken by another start, it holds nothing, waits a moment and begins again from the reading. After 15 seconds, on the clock that the command receives, it refuses and says that another start of the round is running. That is longer than the 10 seconds that a start may wait for Core under this lock.
4. With the exclusive lock it makes the last step, which reads the stored choice, the service and the workers again. Another start can have stored or recorded the same choice in the meantime: then it leaves the file as it is, takes no file of another start, and goes on.
5. Then it changes the lock to shared. The kernel lets go of the one before it gives the other, on Linux as on macOS, so the start does it in two calls, and waits as in point 3 when the shared one is taken. Then it reads the choice once more, before its first registration or process. It goes on when the file still holds its choice. If not, its own file tells why:
   - *Its file is gone.* Another start has stored a choice since then, or a `close` came. It is refused.
   - *Its file is there.* The start that had stored this choice has failed and has taken it out. That is no reason to refuse this one, so it begins again at point 1, within the same 15 seconds. The start keeps its file and makes no other, so whatever overtakes it meanwhile still takes that file.

So two starts with the same choice both go on. Of two starts with different choices, one goes on. The other finds a worker or a service under the first choice, or a lock that stays taken, and creates no process.

`up` and `add` release the lock after the last launch, when the workers are registered. `serve --detach` releases it after it has recorded its success, and the child takes it shared beside its parent. A service releases it when it is ready. From then on the workers and the service themselves refuse another choice.

The order is always launch lock, then start lock, then service lock.

### The order between a start and a close

A start can be ready at any moment of a `close`. Two steps of one command are never one moment for the others: another command can run between them, and the second one may never come. So a start and a `close` each take away the file that the other one needs for its last rename. Both renames already exist in the design: that of `state/closed` is the atomic write of today, and that of the start's own file is its success.

| Step | A start that is being admitted | A `close` that closes the round |
| --- | --- | --- |
| 1 | It makes its own file, `state/.start-…` | It makes the temporary file of `state/closed`, in `state/`, as today |
| 2 | It takes away the temporary files of every `state/closed` that is not there yet | It takes away the files of every start |
| 3 | It looks whether the round is open, by both markers. If so, it is admitted | It renames its temporary file to `state/closed`. From here the round is closed |
| Later | It renames its own file when it succeeds, or when it takes its choice out after a failure | |

Each one makes its own file before it takes away that of the other, so they cannot both go through:

- **A success before the `close` takes the files** counts, during the `close` and after it. It happened in an open round.
- **A start that was admitted before that and is ready later, or fails later,** finds its file gone. It cannot succeed, and it cannot take its choice out: not in the closed round, not after `state/closed` has been removed, and not when a second `close` runs meanwhile. Nobody has to compare times or remember which `close` it was.
- **A start that is admitted while a `close` runs** has taken the temporary file away. The rename of that `close` fails because the file is not there, and the `close` begins again at step 1. This time it takes away the file of that start. A `close` goes round once for each start that is admitted in between, which takes far less than a start does. After 100 rounds it gives up as for any `state/closed` that cannot be written, with exit 1.
- **A start that comes after `state/closed`** sees it and refuses.

**The choice at the close needs no record.** The file of the active choice does not change when the round is closed, and nothing can confirm another one in it until a start is admitted again. So a reader never asks whether the round is closed by `state/closed`. It gives the same answer just before a `close` and just after it (`R3.AC10`), also after a second `close`, and a yes that is written later meets the same active choice. Within that choice the records decide at each export as before: consent that is taken out stops an export, and consent that is put back lets it send again, with no new start.

**A `close` that cannot close changes nothing.** Before step 2 it looks whether `state/closed` is a folder, and fails as today if it is. If `state/` cannot be written, step 1 fails. When the files of the starts cannot be listed, or one of them cannot be removed, the `close` fails in the same way: a listing that fails is never taken for an empty one. A file that is gone before its removal is no failure: its owner has just succeeded or ended. A `close` that is cut off before step 2 changes nothing either. One that is cut off between steps 2 and 3, or that fails there, has left the round open and has taken the files of the starts that were running. Such a start is overtaken although the round was never closed. A widening choice is then not recorded. A narrower one stays tentative and still counts, also when that start then fails, because it takes nothing out without its file. The next start settles it (`R4.AC8`). A temporary file that stays behind goes with the next start. No reader opens it.

**A round that is opened again.** Only the operator does it, by removing `state/closed`. No command removes that file, and no refusal, warning or recovery asks for it. It is needed only to send more than the choice at the close. The opening alone changes nothing: the active choice stays, and a start that waited since before the `close` has lost its file. An `up` that has lost it before its success starts no service. One that had recorded its success before the `close` may still start its service, within that same choice. A new start is admitted, and when it succeeds its choice is the active one (`R4.AC3`). While a worker of the earlier start lives, check 4 judges the new one as always.

**A `round.closed` event** closes a round too. No command of this version writes one. Another program can, and it takes no start's file away. A start looks for the event when it is admitted and again before it records its success, and refuses. An event that comes between that last look and the rename cannot be told from one that came just after it. That is a doubt (`NFR1`). In a round whose event log says closed, or cannot be read, a reader therefore also takes the lesser of the confirmed choice and of both parts that stand as before. The limit is one of them, so the choice of a start that died before the last one still counts. It does so with or without `state/closed`, so a `close` after the event does not lift the doubt. The price is that a round closed in this way can send less than its last start allowed, also when that start had succeeded long before. The reader opens the log only when the answer can change what may be sent. When none was confirmed before, a worker's command also keeps the limit of its own supported settings. When there was no limit either, a typed command loses nothing.

**No new wait.** This adds no lock, and no command holds one longer than before. `close` never takes the start lock or `state/events.lock` (`factory-close#R5.AC5`), and `agents` does not take the latter either (`factory-agents#NFR5`). A start that is held, stopped or dead does not delay a `close`, and a `close` that is held or dead does not delay a start.

**No service is left by a `close`** (`R1.AC4`). `close` writes `state/closed` before it looks for a service, and a service makes its last look while it holds `state/serve.lock` and before it publishes its process ID (The last step). So either `close` finds the service and stops it, or the service finds that it was overtaken and ends. It ends too when the round has been closed and opened again before its look. A service that is overtaken after its look, by a `close` that is cut off, is ended by its start.

### Close

`close` does everything as today, but for two things: the steps around `state/closed` that are described above, and the decision about its final export. It writes no record of the choice or of the plan's answer, and every `close`, a later one included, writes `state/closed` anew by a rename, with its own time and the same bytes as today (`factory-close#R5.AC1`).

For the final export, `closeTelemetry` in `internal/closing/telemetry.go` calls `SendSettings` for the same sender as the program that it is about to run. Without a launch ID in its environment that is a send command, and `MaySend` judges the choice of that environment. With one it is a worker's command, with the worker's choice. That is never refused: the export runs, and sends what `R2` allows. A tentative choice needs nothing more here: `MaySend` already asks about all the choices in the file, so `close` never exports under the wider choice of a start that has not succeeded. It does not wait for that start. On a refusal `close` prints one warning and does not run the export. Otherwise it runs the round's program as today, and that program asks the same rule again.

The warning is of the first of three kinds that applies, and ends with a command only when the rule has already accepted that command:

1. It takes the records as they are and an environment without telemetry settings. If `MaySend` accepts a choice that is on, the command is the plain one. If not, it tries again with `FACTORY_OTEL_CAPTURE=metadata`, and adds that setting to the command only then. The warning gives the collector and the capture mode.
2. If neither is accepted, it does the same on a copy of the records in memory. In the copy one line with the yes to the choice of this `close`, under `## Goal`, replaces every line of the plan that begins with the Telemetry label, commented ones included. The copy also has the lines of `factory.env` that are missing or in conflict. If the rule accepts, the warning lists exactly what the copy changed, says that the answer is the operator's, and gives the command last. When the plan has another line with that label, the warning asks to leave only the one that it shows, because two such lines do not count.
3. If the rule still refuses, the active choice is what holds the export back. The warning says what the round ran with: telemetry off, `metadata`, another collector, or a choice that cannot be read. When a start that has not succeeded, or the event, takes something away, it says that. It says that a yes in the plan does not change this, whenever it was written, and that sending more takes a round that is opened again and started with that choice, as the running guide describes. It asks for no yes and names no command.

The command starts with `env -u` for each telemetry setting that this shell has, headers included. So it can be typed in the same shell, and a header of another collector does not go to the collector of the round. It never sets the endpoint and never sets `OTEL_SDK_DISABLED`. The endpoint and its credentials come from the recorded line, and the warning prints only the collector. A `close` whose own shell turns telemetry off skips in silence, as today, and is offered nothing.

Each run of an allowed export is judged again, so one that failed can be repeated after `close`.

### The preview

After the names, `agents up --dry-run` and `agents add --dry-run` print:

- `telemetry:` with off or on, the collector and the capture mode, each with its source: the environment, `factory.env` or the default. An off names the setting that turns it off, or says that no collector is set.
- `plan:` with the plan's answer. For an off that is not the word `off`, it gives the form of a yes and its section.
- When the plan has a yes and the start would send less, one line with the reason: the line that `factory.env` lacks, or the setting that narrows the choice and where it comes from. The operator sees it before the OK, while a start can still put it right.
- When a stored choice differs or cannot be read, that choice or its file, and when a live start is refused. When a start that has not succeeded takes something away, what it takes away.

A live start does not print these lines: `R2.AC4` asks for them in the preview only, and `R4.AC5` has the one warning of a live start.

### Init

`putFile` in `internal/setup/round.go` passes the text of `PLAN.md` through one step after it fills the placeholders. The step puts a line without an answer in place of every line that reads as a yes, keeps its line end, and says so once on standard error without the setting. The new line is the Telemetry line of the skill's template when, after filling, it starts with a `<`, does not read as a yes and holds no address. In every other case it is `- **Telemetry:** off`. A plan that is already there is not opened.

### Documents and templates

`references/interview.md`, `references/running.md`, `README.md`, `SKILL.md`, `assets/factory/PLAN.md`, `assets/factory/factory.env`, the recipes of `.agents/skills/verify-factory` that start telemetry, and `CHANGELOG.md` say what `R5` lists. Three points need care:

- The untouched Telemetry line of the template holds no address and nothing after the placeholder. The form of a yes stands on another line, which does not begin with the label.
- The running guide says to compare the plan's answer with the choice in the preview before the OK, and that the choice of the last successful start is the most that is sent after `close`.
- A yes that comes after `close` is enough by itself only within that choice. To send more, the running guide gives the steps of `R5.AC1`: the operator asks to open the round again, `state/closed` is removed, the earlier workers and service are stopped, and a new start succeeds with the wider choice. The guide says that this happens only because the operator asks, and that it is no part of a recovery. The rule never to restart a closed round stays word for word where it stands (`slim-review#R3.AC4`).

### Overlaps with other work

| Feature | Shared files | Order |
| --- | --- | --- |
| `intent-and-reuse`, with `skill-discovery` and `engineering-principles` below it | `internal/agents/core_plan.go`, `internal/cli/agents.go`, `internal/setup` tests, `assets/factory/PLAN.md`, `references/interview.md`, `references/running.md`, `SKILL.md`, `README.md`, `tests/formats.test.sh`, `tests/lint.sh` | Integrated. This feature takes the integrated tree before its tasks. The Telemetry line under `## Goal` and the code of `init` are the same there |
| `herdr-observers` | `internal/agents/core_plan.go`, `internal/agents/core_start.go`, `internal/serve`, `internal/cli/agents.go`, `internal/cli/observers_privacy_test.go`, `references/running.md`, `SKILL.md` | It is merged first, as its own design says. The test is its own, and this feature edits the set-up afterwards (Existing proofs). The gate reads only `Presence`, which that design keeps. A worker that a person keeps counts as live while its program runs. When the program has ended, its presence there is `Finished`, so it counts as absent |
| `verification-design` | `SKILL.md`, `README.md`, `tests/lint.sh` | Integrated. Text only, in other sections |
| `review-convergence` | `references/running.md`, `assets/factory/PLAN.md`, `SKILL.md`, `README.md`, `tests/formats.test.sh`, `tests/lint.sh`, and other files of `internal/round` and `internal/status` | Integrated before this feature, against the order that both designs had planned. Other sections and other files, so nothing in this design depends on it. This feature takes that tree and resolves the text there |
| `factory-health` | `references/running.md`; `internal/status/pending.go`, from which the test for a closed round moves | Either order, as its design says: other sections. The move of that test is a commit of its own, so it can be taken alone |
| `active-supervision` | `references/running.md`, `SKILL.md`, `assets/factory/PLAN.md`, in other sections; `internal/status/pending.go` and `internal/round`, where its design moves the same test for a closed round, unchanged, as `Closed` | Either order, as its design says. The move is a commit of its own. The second one merged drops its own and calls the function that is there |

## Options Considered

| Decision | Chosen | Alternative, and why not |
| --- | --- | --- |
| Where the rule lives | One pure function over the records | A check in each command. The requirements went through several reviews because two such checks differed. A pure function also lets `close` test the advice that it prints |
| How a lost choice is seen | A folder made by the first store, with the file inside | A second file as a mark: a crash between two writes leaves a mark without a choice, or a choice without a mark. A field in `state/terminals.json`: version 0.10.0 refuses unknown fields there. A copy of the choice: it needs a rule for two copies that differ |
| How two starts are ordered | A shared and exclusive lock on `state/`, never held shared while the exclusive one is asked for | The change from shared to exclusive in place: two starts that have both read can refuse each other, and no choice is left. One exclusive lock for the whole start: `serve` with the same choice would wait while a team starts. The launch lock for `serve` too: `serve --detach` would fail while a team starts. A check without a lock: `up` stores its choice before its first worker is registered, and a `serve` in between would replace it |
| What counts between the store and the success | The lesser of all the choices in one file: the confirmed one, the limit and the tentative one | The new one alone: a `close` in between exported under a wider choice of a start that then failed. The earlier one alone: a start that narrows would let the old choice send until it is ready. The confirmed and the tentative one without the limit: after a start at `metadata` that died, a start at `full` that has not succeeded lets `full` send again. `close` and the send commands wait for the start: it can hold the lock for minutes |
| Where a tentative choice stands | In the file of the stored choice, with the last confirmed one beside it. Every reader gets both in one read | A second file: a reader that forgets it would still see the confirmed choice, which is safe. But a crash between the two files gives states that need rules of their own, and every reader needs both files at one moment. The twin check (How the proofs run) finds a reader that forgets, at less cost |
| What orders a start and a `close` | Each takes away the file that the other needs for its last rename, and makes its own before that | One more look at the closed round before the success: a `close` that ends in between is followed by a wider choice. A record of the choice, written by `close`: a start that waits through a `close` and an opening finds the round open and counts, unless every start and every `close` also has a mark and every reader compares them. A form with such marks was modelled and tried: it kept `R4.AC8` too, with one more file and more rules for readers. A lock around the look and the rename, taken by `close` too: `close` waits for a start that is held there. The lock of the event log: the approved contracts of `close` and `agents` exclude it |
| What a yes counts for after `close` | The same as before it: it is needed, and it does not raise the active choice | A yes that is newer than the close lifts the choice: it takes a record of the answers and an order between every `close` and every sender, for a use that a new start serves. The operator decided against it |
| What a failed start takes out | Its own tentative choice, when nothing was made under it, by the rename of its own file | Whatever it finds in the file: a start that only found its choice there would lift the restriction of one that died, or take the choice from a worker that another start launched. The bytes before its store: they would lose the limit. A look at its own file and then an ordinary store: a `close` can come between the two. The removal of the folder when nothing is left: it cannot be one step with the look, and every reader would need a rule for a folder that goes away |
| How a parent knows that its child will stay | The process ID comes after the child's last look | The process ID with the lock, as today, and a child that finds out whether a missing file means a success: it would compare the parent's file with the stored one, and another start with the same choice can have replaced that in the meantime. A look before the lock alone: a whole `close` can come between it and the lock |
| How the child of `serve --detach` knows that it must not record a success | The open `state/` that its parent hands it as descriptor 3 | The file of the parent alone, found by the parent's process ID: a child whose parent has already died does not find it, and would take itself for a start of its own. The child records it too: when its parent gives up at the same moment, a failed start has let the service send. An environment variable: `C1` allows none. A flag: a person could type it |
| Where the choice is stored | At the last step of each start, after its last refusal | At the end of the gate: a start that is then refused, for a telemetry daemon or for a name that is taken, has already replaced the choice |
| How a worker learns the choice | It reads the stored one through its launch ID | Settings in the launch request: Claude Code removes `OTEL_*` from its commands, and the request must not change (`C2`) |
| How the service is told apart | A field that the command `serve` sets | An environment variable: `C1` allows none, and a child process would inherit it |
| The command in the warning | `env -u` with the names of the settings | "Run it from a clean shell" leaves the reader to find out which settings to remove. Setting the endpoint in the command loses the recorded credentials, and the collector rejects the export |

## Simplicity And Elegance Review

- One rule, one parser of a yes and one reader of settings replace what would be a check in each of five places.
- Two renames that exist anyway order a start against a `close`: the atomic write of `state/closed`, and the store of the choice. The second one serves for a success and for a failure, so there is no other way for a start to change the choice later. There is no lock, no wait, and no step that would have to be fast enough.
- There is no new process, dependency, environment variable or Core call in the launch request. One file stays in `state/`, that of the active choice. The file of a start lives only until the start ends or a `close` comes.
- The readers know one file and one rule. Only a round that an event has closed adds a question.
- The start lock adds no file. The end of a process releases it, so nothing has to be cleaned after a crash.
- `serve` asks Core only when the answer can change its decision.
- Removed from the prototype: an environment mark for the service, a third way to build the settings for `close`, and a second copy of the comparison with the active choice in the warning.
- Not added: a record of the close or of the plan's answers, a mark that says which `close` a fact belongs to, code for one system only, a command to accept or repair a choice or to open a round again, a migration for rounds of 0.10.0, a message in a live start, and any switch for tests.

## Failure Modes And Tradeoffs

| Failure or limit | What happens |
| --- | --- |
| The file of the active choice is lost, cut short or damaged | Nothing is sent, and a start refuses with the way out. The round's own work goes on |
| The whole folder of the choice is removed | The round counts as never started. Its yes and its lines decide. This is the limit of the detection |
| The process dies while it stores a choice | The old state or the new one stays. A temporary folder or file, or the file of the start, can stay in `state/`. No reader opens it |
| Core rejects the first launch, or the child of `serve --detach` refuses, after the store | The start takes its choice out again, unless something was made under it or another start is still going on (The last step) |
| The process dies between the store and its success, or its choice cannot be taken out | The choice stays tentative. Nobody sends more than every choice in the file allows, and a service sends nothing. The next start repairs it. In a closed round it stays so until the operator opens the round again and starts it |
| Two starts with the same choice overlap and both fail | The one that stored the choice takes it out when it fails last. When it fails first, or dies, the choice stays tentative, because the other one was still going on. It sends less until the next start that succeeds |
| A worker runs a command before its start has confirmed | In a round whose earlier choice said less, the command follows the lesser choice until the first worker is ready. What it would have recorded in that time is lost. In a round with no earlier choice nothing is lost |
| `serve --detach` dies when its child already runs | A child that has not made its last look ends. One that has goes on, sends nothing while the choice is tentative, and names the cause in its log. The next `serve --detach` with the same choice finds it ready and records the success |
| `serve --detach` is killed, its child stops for longer than `close` looks again between its last look and its process ID, and in that time a whole `close` runs and the round is opened again | The service stays in the open round. It sends nothing under a tentative choice, and nothing beyond the confirmed one. `close` has reported a service without a process ID. Nothing else leaves a service behind |
| A `close` runs between the admission of a start and its success | Its export follows the lesser of the choices, or is skipped with the warning. The start is overtaken and says so. The confirmed choice stays, and a narrower one of that start counts too. To send more, the operator opens the round again and starts it |
| A `close` is cut off just before `state/closed` | The round is open. Starts that were running may have lost their file: they say so, `serve` stops its service, and a choice that narrows still counts. The next start settles it. The next `close`, or the next start that stores a choice, leaves nothing of it behind |
| A `close` that is still running meets a new start | The `close` writes its temporary file again. The start is overtaken and leaves no service |
| An overtaken `up` or `add` has workers that live | They stay, as today, and no service is started for them. Their commands follow the lesser of the choices. In an open round `serve --detach` with the same choice records it beside them. A start with another choice is refused until they stop |
| A start succeeds after the export of an earlier moment and before a `close` takes its file | Its choice counts from then on, also after `state/closed`. A `close` that began before can export under it, because its export comes after `state/closed` |
| A `round.closed` event closes a round whose choice said more than the one before | The export follows the lesser of the two, and the message names the doubt, also when the start had succeeded long before. A `close` after it does not lift it. Such a round cannot be opened again by removing a file |
| The round is copied, or restored from a backup | The choice goes with its folder and means the same. A copy taken while a start runs holds a file of that start, which no process owns: the next `close`, or the next start that stores a choice, takes it away |
| The operator removes `state/closed` while a second `close` runs | The round is open until that `close` ends. A start that comes in between is overtaken or makes the `close` begin again, as beside any other |
| A team takes minutes to start, and another start with another choice comes | It refuses at once when it sees a registered worker, else after 15 seconds. The same choice goes on without waiting |
| Core does not answer when `serve` must know about workers | They count as not confirmed absent. Another choice is refused. Without a stored choice the start goes on with the warning of `R4.AC5` |
| A record changes during an export | That pass finishes with the settings that were checked. The next pass asks again |
| The token of the collector is only in the shell of `close` | The command of the warning removes it, and the collector can reject the export with an error. The records stay. This is the price of not sending a header to the wrong collector. The running guide says to record credentials in `factory.env` |
| A custom template has an address in its placeholder | The untouched line still reads as off. `init` never copies such a line in place of a yes |
| A yes stood in the plan, and the round ran with less | After `close` the export at more than that stays refused, and the third warning says how the operator can get it. The preview shows this before the start. A start with the full choice before the close sends everything |
| The event log cannot be read | A start goes by `state/closed` alone, as the status does today. A sender takes it as a doubt, and only where the confirmed choice says more than the one that it replaced |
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

With an earlier form of the tentative choice, on compiled commands, a fake Core and a loopback collector. A command was stopped at a named point and the others ran meanwhile. There were always new records to send, and the cases where a choice allows it show the requests. This form had no limit and no file for each start, and a start that found its choice could take it out. The rest of it is as written here.

- **Senders during a tentative choice.** From off to `metadata` and to `full`, from `metadata` to `full`, from `full` to `metadata`, and from none to `metadata`. `serve --detach` was stopped after its store and in its child, and `up` and `add` while Core held the launch. `telemetry export`, with and without `--final`, sent only what the lesser choice allows, a typed `telemetry daemon` was refused under off, and a worker's export sent something only when the lesser choice was not off. `close` from off sent nothing and exited 0. Then the start failed, and the earlier bytes were back: 23 cases.
- **The service.** Stopped just before its start confirmed, and with its parent killed there, after none, off and `full`: no request in 1.5 seconds with a pass every 0.2 seconds. Another choice was refused. The same start, run again, confirmed, and the requests came.
- **Death** after the store and during a launch, after none, off, `metadata` and `full`: the senders kept to the lesser choice. After a death at the store, a start with the earlier choice brought its exact bytes back.
- **Two starts with the same choice,** after none, off and `full`. Both fail, in both orders: the earlier bytes are back after the second failure, and not before it. One fails after the other has succeeded, as `add`, `add` and `remove`, `serve --detach`, or `serve` in the foreground, left running and stopped: the choice stays, confirmed. The failing one was `serve --detach`, `add` and `up`: 48 cases.
- **Writing.** Four starts that confirmed together, 25 times, beside a reader that never paused: no error, no line in `state/serve.log`, no unreadable read, no file left over. With the folder read-only, a second `add` was refused with no launch, and a `serve --detach` that could not confirm exited 0 with the file named and its service sent nothing until the same start ran again.
- **Locks.** A lock that is let go at the first, second, third or fourth pause counted as free, and one that is held through all five looks as taken. The look after the child has ended did the same. A look that is not repeated failed in each of these. A `state/serve.lock` that cannot be opened gave the results of The last step in 11 cases, and `state/telemetry/daemon.lock` in two.
- **Not ready, and an earlier version.** A worker that Core created and that reported an error left the choice tentative, and off still counted. In a round with a live registration and no stored choice, a rejected launch left none stored.
- **Negative controls.** A copy whose senders look only at the new choice failed 15 of the 23 cases and 10 of the 14 of the service and of death. A copy in which a failed start always puts back failed 36 of the 48 pairs. A copy whose child confirms failed the six cases of the service. The cases that these copies passed are those in which the rule makes no difference.
- **Existing tests.** On this form the tests of `internal/cli` (557), `internal/agents`, `internal/serve`, `internal/closing`, `internal/setup`, `internal/status`, `internal/round` and `internal/telemetry` passed, with no edit beyond the tables of `C4`, on macOS and without a launch ID in the environment.

That form still let a wider choice count without a start that had succeeded. Two of the corrections were tried on their own, and stand here as they were found:

- **The senders.** The same round and the same command, with and without a tentative choice: 2,304 pairs. The earlier form sent more than its twin in 31, all of them a worker's command. With the order of the questions in Who reads which settings, none did. A copy whose senders look only at the new choice did in 122 pairs of a worker's command and 49 of a typed one.
- **A service of an earlier version** that runs with telemetry off, and an `agents add` with telemetry off that Core rejects: no stored choice is left, and the typed export that sent before the start sends again.
- **`serve` in the foreground** recorded its choice, with the look at descriptor 3 before it opens a file.

The form with the limit, the file of each start and the order against a `close`, as it stood before the last correction. The model and the prototype of these results were not the text everywhere, as the end of this part says:

- **A model.** Each step is one file operation. The model takes every order of the steps, with an actor that may stop for good after each of its steps. It holds up to three starts, two `close`, the event and two openings, in 11 cases of 76 to 3,086 states each. Its judge keeps its own list, from the steps alone: what the last start that succeeded without a `close` since its admission allows, and what each start without success takes away. In no state could more be sent than the list allows. No success without a `close` was lost, but for the one case in which another start is killed between its last two file operations (below). The choice of a new success counted in every case. Six changed forms each failed: a start that does not take the temporary file of a `close` away, a `close` that does not take the files of the starts away, no limit, a start that takes out a choice that it only found, a start that leaves the files of other starts before it stores, and one that takes them away too early, which costs another start its success.
- **What the model cost the design.** A start with another choice takes the files of the others away just before it stores. If it is killed exactly between the two, a start that is ready at that moment is told to begin again. This sends less, and only a team whose first worker is ready and has already ended can meet it.
- **On compiled commands,** with a fake Core and a loopback collector, from a round at off and one at `metadata`, with the yes to `full` in place. A start at `full` was overtaken by a whole `close`, as `agents add` and as `serve --detach`: ready after the opening, ready before the `close`, and never opened while it waited. With no export typed for 1.2 seconds the collector got no request, and no service was left. An export at `full` was refused after the start, in the open round, and after the next `close`. After what was left had been stopped, a new start at `full` succeeded, and with the service stopped the export sent a new record once. These are 12 orders, driven by a check that the review wrote for another form.
- **A `close` that is held or killed,** at its temporary file and after it took the starts' files. A second `close` was held there, the first `state/closed` was removed and a start at `full` went on: the start said that it was overtaken, no service was left, and `full` was refused in the closed round and after another opening. With the `close` killed at the first point the start succeeded. With it killed at the second the start exited 1, its service sent nothing by itself, and the same command run again succeeded.
- **Two starts without success, one after the other.** The round ran at `full`, a start at `metadata` was killed after its store, and a start at `full` was held, killed, refused, or failed after its store: `full` was refused and `metadata` sent. After one that succeeded, `full` sent. A copy without the limit failed. So did the prototype at first, in the last of the four: its failed start put the bytes before its store back without the limit. This is why the design says what a failed start takes out.
- **More orders.** A start at `metadata` that succeeded while a `close` was held, then one at `full` held or killed. A start with the choice that was already confirmed, overtaken: no service was left, and the export at that choice still sent. The event in place of the file, before the success was recorded, then a `close` after it: `full` refused. A folder at `state/closed`: the `close` failed and the start succeeded. An `agents up` overtaken at its first launch and opened again: it exited 0 with the message, and started no service. A start that failed alone gave the earlier bytes back.
- **Without the opening and with it.** After a round with telemetry off, the yes and its lines did not let an export send, before and after a second `close`, nor after `state/closed` was removed. After a new start it sent. A yes that was taken out before `close` and put back after it sent within the confirmed choice.
- **Negative controls on compiled commands.** The copy whose starts leave the temporary file of a `close`, and the one whose `close` leaves the files of the starts, failed 11 and 14 of the 22 results of the held and killed `close`. The one without the limit failed 3 of 6.
- **Existing tests on this form,** on macOS: those of `internal/closing`, `internal/serve` and `internal/agents` passed. One of them, the proof of `factory-herdr-core#R6.AC5`, first failed, because the prototype refused a start without a gate in a closed round. The last step says now how such a start goes on. Of the 64 results of `internal/cli` about `close`, `serve`, `up` and the rounds with telemetry, the same few failed as on the earlier form, for the copy that they ran in: it was not a git folder, and it did not have the second round of `TestOtelDocs_R7_AC5`.
- **The second round for the contrast of `TestOtelDocs_R7_AC5`.** The set-up alone left no `events.jsonl` and made no request. With the notification and the export both tests passed. Without the notification both failed, and without the export, or without the yes, `R7_AC5` failed. With this set-up the 264 results of the approved tests that need a yes passed on the earlier form, where a yes after `close` no longer counted.


**The premise that was wrong.** The two last forms of this order rested on one sentence: when a start overlaps another command, only its success has to be ordered against it, and whatever else it does can rely on what it found earlier. A check on the model ran each action twice in every order, once with what the start had found and once with what was there when it acted. The success gave the same result. The other four actions did not: the content for what stands as before (1 of 145 states sent more, and 1 of 200 with none confirmed), the choice that a failed start takes out (8 of 161), the store (a success lost in 10 of 200), and the look of the child (a start that said started and had no service). With what was there at the action, all four were 0.

The results above had not shown it, because the model let each action read the file when it acted, and its list dropped the choice of every start that failed. The prototype differed too. Its child looked before the lock and with telemetry on. It kept the start lock longer than the text. It overtook no start that narrows and then fails. The event came beside one start only.

**The corrected text, step by step.** A new model takes each reading, listing, removal, write and rename as a step of its own, keeps what each step has read, and lets a start stop for good after each. Its list comes from `R4.AC8`, `R1.AC4` and `factory-serve#R1.AC8`. It has 12 cases, up to 51,161 states, all explored to the end: a start that narrows or widens with one or two `close` and an opening, `serve` in the foreground, two starts with the event and with a `close`, a team start that has let go of the lock, two starts with the same choice, and an `up` with its service.

- Nothing was sent beyond the list, and no success was lost, in any case.
- Twelve copies with one action changed each. Nine failed, each in its own way. They are a content made from the first reading, a store made from it, a choice taken out without its own file, the same with a look just before it, a missing file always read as overtaken, a child that looks only before the lock, an `up` that was overtaken and starts its service, and `close` or a start that leaves the other's files. `serve` in the foreground without its look left a service in two states more than with it.
- In the foreground case two states with a service left were a mistake of the model: it kept the service of a process that had been killed.
- The copy that compares with the workers of its first reading made no difference: the start lock keeps launches out in between. The copy for a choice of a dead start beside the confirmed one did not reach the case that it was made for. That rule rests on reading, and the order check must hold it.
- In that model the process ID still came with the lock, and the child compared the file number of its parent's file with that of the stored choice. In 4 states this left a start that said started without a service, because another start with the same choice had replaced the file. So the text has the process ID after the look instead. That order was tried apart: in a small model of parent, child and `close` no start said started without a service, and none was left after a `close`. On compiled commands with telemetry off, 130 starts all had their service, the child held between lock and look had it too, and both orders of `R1.AC4` left none.

**A second premise that was wrong.** The correction above, and its review, rested on another sentence: what has to be checked is what can disturb a start after its look, not what the start takes from another one. So the table had no line for taking the files of the other starts, and the text did it before check 4. The check that comes out differently has a worker that lives and is not ready yet. On compiled commands, on a copy of the prototype that follows that text, with off confirmed:

- A `serve --detach` at `metadata` was held between its first reading and the exclusive lock, and an `agents add` at `full` launched its worker. The first exited 1 because of the worker. The second exited 0 as overtaken, and an export at `full` was refused. Nobody's choice was recorded, against `R4.AC3`. It was the same with `up` and one worker.
- With no barrier, 9 of 24 pairs ended in this way.
- `serve` in the foreground at `metadata` found its own lock and refused itself.
- A start at `full`, overtaken with `full` confirmed, said that its choice was not the active one, while an export at `full` sent.

The earlier models had not shown it, because the worker of their team start had always ended when the other start came.

**The text with both halves of the rule.** With check 4 first, and the files taken only for a store, both held orders passed on the compiled copy and 0 of 24 pairs ended without a choice. The review's model, with each lock, reading, listing, removal and rename as a step of its own and a kill after each, had none of these states in 13 cases. That model was then extended with `serve` in the foreground, which takes its lock at step 5, and with check 4 made again at step 6:

- 18 cases, up to 149,632 states, all explored to the end: one start in the foreground, alone and with two `close` and an opening; two starts, with the same and with another choice, alone, with a `close` and once with the event; and three starts. Nothing more was sent, no two choices were alive together, no service was left by a `close`, and no start lost its success to one that was refused or that stored nothing. The loss to a start that is killed between the files and its store came in 7 of the cases.
- Four changed forms failed, each in its own way: the files taken before check 4, with another choice and with the same one; no reading after they are taken; a foreground start that counts its own lock, which never succeeds; and one whose store lists its own service, which lets another choice start beside it.

A store that fails after the files are taken was not a step of the model: by reading, it leaves the same state as the kill there.

**Three corrections of that text.** Its review ran it on a compiled copy, with one round at `metadata`, telemetry on and its service running. The text then had the refusals of the last step before check 4. Beside its own service, `serve --detach` and `serve` in the foreground were refused for a telemetry daemon that was that service, and `agents up` warned of the same. A start that was killed could not be made good by the same command. With the service judged first, all of these did what they should. The other two:

- One start took its choice out while another one, with the same choice, was changing its lock. The second was refused because "another start" had stored its choice, and nobody had. The text now lets it begin again.
- Check 4, made again at step 6, refused in none of 7,582 stores of the model. The text no longer has it.

The model was changed to this order, with the start that begins again: 19 cases, up to 179,786 states, all explored to the end, with nothing sent beyond the list, no two choices alive, no service left by a `close`, and no success lost but to a kill between the files and the store. In no state did the last reading of step 6 change what check 4 had allowed. A start began again in 13 of the cases, six of them with a `close` and an opening or with the event, and succeeded afterwards in each. Four changed forms failed: one that is refused there instead, one that does not read again after it has taken the files, one without the limit, and a `close` that leaves the files. The start that begins again has not run on compiled commands.

Not tried yet: the corrected text as a whole on compiled commands; the parent that stops an overtaken child, together with the new place of the process ID; a file that says that none is confirmed in place of a folder that goes away; this form on Linux, with a real Core, with the race detector, with the final text of the warnings and in the preview; the existing tests of the other packages on this form; and the same tests with a launch ID. The proofs below cover them, but for the real Core.

### How the proofs run

- **Rule and parser.** Tests in `internal/round` with expected values written by hand.
- **Commands with Core.** The fake Core of `internal/herdr/herdrtest` and the clocks that the commands already receive.
- **A worker's environment.** The compiled binary runs twice for each case: with the variables of the server, and with every `OTEL_*` name removed.
- **Orders.** A start gets one hook for tests, called at ten points: after the gate has looked at the closed round, between the first reading of the stored choice and the exclusive lock, after it is admitted, after the refusals of step 4, after it has taken the files of the others, after it stores, between the exclusive lock and the shared one, between the service lock and the last look of a service, after it has looked at the markers and before the rename of its success, and before the rename that takes its choice out. `close` calls the same hook three times: after it makes its temporary file, after it takes the files of the starts, and after it writes `state/closed`. It is a field of `cli.Env` that only tests set, as `LockHooks` is, so the product has no switch. The child of `serve --detach` is another process and does not see a field that a test sets in its own. So a small `main` package under `testdata` sets the hook and calls `cli.Main`, and the test installs that program as `bin/factory`. Parent and child then both have the hook, and `go list ./...` does not see the program. A test stops one command at a point and runs the other. Nothing sleeps to get an order. At the second point two starts are held together and released together, once with different choices and once with the same one. A copy of the source that keeps its shared lock there must fail this proof.
- **The program that a test starts as a service.** Never the test binary, which could start the tests again. One helper installs `bin/factory` for every new test. Before anything starts, it checks that the program exists, that it is not the running test binary, and that it is the build that the test has just made, by its SHA-256. Otherwise the test fails and starts nothing. Each test waits for its children with a limit, and stops its service by the process ID that it knows. It does so on every way out, also when a barrier is not reached or the set-up fails: the children are registered for this before the first one starts. One test gives the helper the test binary and a missing file, and expects no process.
- **Passes of a loop.** A pass with no new record makes no request, so requests at the collector do not count the passes. The check of a paused service or daemon keeps new records coming, with a short `--sample-interval`. The loop starts from an environment that names the same collector and capture mode and has `OTEL_SDK_DISABLED=false`, so an edit of `factory.env` does not stop its samples. The check waits for the line that names the cause, then for the spool to grow over several export intervals, and expects no request in that time. After the undo it expects the requests again. Where the loop has no such settings, as in the last case of `R3.AC11`, an edit turns its samples off too. There a notification from a shell that has the settings makes the new record, and the check expects no sample and no request. One edit of `R3.AC3`, the line commented out, runs in this way too.
- **A tentative choice.** The first start is held after its store, in its child, before it confirms, or in Core at its first launch. Then every sender runs with new records in the spool: `telemetry export` with and without `--final`, `telemetry daemon`, a worker's command and `close`, each at `metadata` and at `full`. The check compares exits, requests and the capture mode that arrives. Then the first start fails, succeeds or is killed. Four cases of a worker's command have records or an environment that do not agree with the stored choice, so that a lesser choice could be supported where the active one is not: no stored choice and `full` left in its environment; the records lowered to `metadata` under an active `full`, with `telemetry export` and with the loop of `telemetry daemon`; and the same records with no start at all, where the command's environment says `metadata`. Each expects no request before, during and after the start.
- **A second start with the same choice.** It goes on while the first one is held, and is left running or stopped again, or fails too, before or after the first. Both orders run: the held one is `serve --detach`, and it is `agents add` or `agents up` that Core then rejects, with none, a narrower and a wider choice stored before. The check compares the bytes of the stored choice, and asks for a start with the earlier choice.
- **Two starts without success, one after the other** (`R4.AC8`). A round at `full`, a start at `metadata` killed after its store, then one at `full` that is held, killed, refused by its last step, or fails after its store: `full` is refused and `metadata` sends. The control is a start at `full` that succeeds, after which `full` sends. The same round without an earlier choice is a case of its own: nothing is exceeded there, and an export at `metadata` with its yes and line sends after a first start that failed and after one that was killed.
- **The twin check, senders.** It runs in process, with no command, service or socket: the same records and the same command, once with the confirmed choice alone and once with a tentative one or a limit beside it. The sets are three answers of the plan, four sets of lines, five earlier choices with none, four that take away, six environments, and a worker's or a typed command. What the command may send must never go beyond its twin. The check counts the twins that send and fails when none does. A copy that takes the lesser of two choices before it asks whether the active one is supported must fail it.
- **The order check** (`R4.AC8`, `R4.AC3`). It is the proof that can fail for the last step and for the order between a start and a `close`. It calls the real functions of a start and of a `close` in process, on a small folder, and stops them at the points of the hook. It runs every order of the points in three sets, where a start may fail when it is ready, and a start or a `close` may stop for good at each point:

  | Set | Actors |
  | --- | --- |
  | A start and two closes | one start, a `close`, a second whole `close`, `state/closed` removed once. The start is at `full` after off, at `metadata` after `full`, or at `full` after `full` |
  | Two starts, with the event | a team start and a service start, with `full` after `metadata`, `metadata` after `full` and `full` twice, in a round that had off, `full` or no choice, and the event once. In one of the team's cases it lets go of the start lock, and its worker ends, before it records its success. In another it lets go of the lock while its worker lives and is not ready yet: the service start with another choice is refused, or the one with the same choice finds it stored and then fails, and the team start succeeds after that. In the last a start has the confirmed choice, after one that died and one that failed |
  | Two starts and a close | the same two starts, one whole `close` between any two points, and `state/closed` removed once |

  - After each step it asks what an export at `full` and one at `metadata` may send. The test keeps its own list, from `R4.AC8` and the steps alone: the choice of the last start that was ready with no `close` or event since its first admission, and the choices of the starts without success. A start that failed leaves the list only when no `close` has taken a file since its admission. One that a `close` overtook stays on it, whatever its own code does, until the next success. Nothing may ever send more than the list allows.
  - It also asks for what must be sent. After a start that succeeded with no `close` in between, its choice counts at once and after every later `close`. It counts too when another start with the same choice fails or dies. Silence is not a pass there. A start that was ready, with no `close` and no event, may lose its success only to a start that has stored another choice. The one exception, another start that is killed after it has taken the files and before its store, is named and counted. A start that is refused, or that finds its own choice, never costs another one its success, and two starts with different choices never both end without one while neither fails nor is killed.
  - It counts the orders in which a wider choice comes to count and those in which a `close` overtakes a start, and fails when a count is zero. It has a clock of its own, so no order depends on the load of the machine.
  - Eight copies must fail it: a start that takes the files of the others before check 4, one that does not read again after it has taken them, a start that leaves the temporary file of a `close` alone, a `close` that leaves the files of the starts alone, a start that forgets the limit, a start that takes out a choice that it only found, one that makes its content from its first reading, and one that takes its choice out by an ordinary store after a look at its own file.
  - The check reads nothing on behalf of a start. The steps are those of the text, each reading, removal and rename at its own point, and a start goes on with what it has read.
  - An earlier check of the prototype, with one small folder for each order, ran 30,469 orders in 76 seconds, eight at a time. The first set is the large one: 6,435 orders of the steps for each pair of choices, and about 37,000 with the stops. The third has about 13,000. An order that comes to files and positions that another one has reached already is not carried on. The check has a test package of its own, with the first set split by pair, so that a run at six times the length stays under eight minutes. The implementer measures it.
- **One order for each action.** For each action of the table in What each action of a start relies on, one case puts another command between the look and the action:

  | Action | What comes in between | Expected |
  | --- | --- | --- |
  | The gate has passed | `close` writes its file before the admission | `add` and `serve` are refused and launch nothing |
  | The first reading | a team start that has let go of the lock, and whose worker has ended, records its success | that success stays, also when the later start fails |
  | The refusals that are left | a telemetry daemon starts after the look | exit 1, and the choice of the start is out |
  | The comparison | a worker ends after it; another start tries to launch | refused, or not begun before the lock is free; no worker under another choice |
  | Taking the files, another choice | `serve --detach` is held between its first reading and the exclusive lock; `agents add`, then `agents up` with one worker, launches a worker that lives and is not ready; both go on, then the worker is ready | `serve --detach` exits 1 and names the worker; the team start succeeds, and an export at its choice sends |
  | Taking the files, the same choice | the same, with `serve --detach` at the choice of the team start, and a telemetry daemon that starts after its look and makes it fail | the team start succeeds, and an export at its choice sends |
  | Taking the files, a late success | a team start whose worker has ended records its success after check 4 of a later start, before its file is taken | the later start stores over that success; when it fails, the success is there again |
  | The change of the lock | `full` is confirmed; two starts at `metadata`; the second has found that choice there and is held between its two locks, while the first fails and takes it out; then the same, with a whole `close` and an opening when the second one has begun again and is held at its first reading | the second begins again and succeeds, and an export at `metadata` sends; after the `close` and the opening it is refused and launches nothing. With `metadata` confirmed and two starts at `full`, an export at `full` is then refused |
  | The store and the content | a start at `metadata` dies after its store, one at `full` stores and is ready, then the event; with `full` confirmed before and with none | `full` is refused, `metadata` sends |
  | The launch | `close` writes its file while Core holds `terminal.run` | `add` finishes with exit 0 and one launch |
  | The process ID, telemetry off | the child is held between the lock and its last look, alone and beside a whole `close` and an opening | alone: started, and the service stays; beside them: exit 1 and no service |
  | The success | a whole `close`; one that is cut off; the event; a later start | overtaken, with its message; no service |
  | The choice taken out | a round at `full`; a start at `metadata`, and one with telemetry off, is held after its store and before the rename that takes it out; a whole `close`, or one that is cut off after it took the files | `full` is refused after the start has ended, `metadata` sends; a new start at `full` settles it |
  | The message | a whole `close`, with `full` confirmed before a start at `full`; with off confirmed before it, so that `full` is there as the tentative choice | the first message says only that the start has not succeeded, and an export at `full` sends; the second says also that the choice is not the active one, and `full` is refused |
  | `serve` in the foreground, another choice | nothing: off is confirmed and nothing lives; then the same with a service that runs | it succeeds and its choice is the active one; beside the service it exits 1, and the stored choice is as it was |
  | `serve` in the foreground, a failure after its store | nothing; then a whole `close` before the rename that takes its choice out | the earlier choice is back; after the `close` the narrower one counts |
  | The service of `up` | a `close` and an opening before the end of an `up` that was overtaken | no service; with the command of the message the choice is recorded |

  One more group has nothing in between, because its look is the service itself: a round at `metadata` with telemetry on, and its service. `serve --detach` again says `already running` with its process ID and exits 0. `agents up` gives no warning about its service. After a start that was killed when its child was already a service, the same command exits 0, records the choice, and the service sends. `serve` in the foreground exits 1 and names `kill <pid>`. No message names a telemetry daemon. The control is a standalone daemon and no service: `serve --detach` and the foreground exit 1 and name it, as today.

  That group and the cases of the process ID, the launch, the daemon, the change of the lock, the files taken for another and for the same choice, `serve` in the foreground, the message, the choice taken out and `up` run on the compiled commands, the others in process. Each start that is expected to go on also shows that it does: the control of a case is the same order without the other command.
- **The same on the compiled commands,** each followed by typed exports at `full` and at `metadata`, from a round at off and one at `metadata`, with the yes to `full` and its lines in place:
  - A start at `full`, as `agents add` and as `serve --detach`, is held; a whole `close` runs; `state/closed` is removed; and the start goes on. It is held at its launch or after its store, so that it is ready after the opening, and just before it records its success, so that it was ready before the `close`. The check first observes the service itself: new records are in the spool, no export is typed, and over several export intervals the collector gets no request and no service holds its lock. Then it judges the typed exports, in the open round and after the next `close`.
  - The contrast in both orders: what that start launched is stopped, and a new start at `full` succeeds. Its service sends by itself, so it is stopped with `serve --stop` first. Then a new record is written, the requests are counted from there, and a typed export sends it once. The same after the next `close`.
  - A `close` held or killed after its temporary file and after it took the starts' files, with a start at `full` held just before it records its success. A second `close` held at the same points while the first `state/closed` is removed. The `close` must end while the start is still held, and the start while the `close` is held. After the killed one the round is open: the start succeeds, or says that it was overtaken, leaves no service, and succeeds when it is run again.
  - A start at `metadata` that succeeds while a `close` is held in a round at `full`, then one at `full` that is held or killed.
  - The `round.closed` event in place of the file, just before a start records its success, and a `close` after it.
  - A start with the choice that is already confirmed, overtaken in the same way: no service is left, and an export at that choice still sends. An `agents up` overtaken at its first launch and opened again starts no service. Each overtaken start names the cause, and its exit status is the one of The last step.
  - A yes, taken out before `close` and put back after it, lets an export send within the confirmed choice. No yes does so beyond it, and a second `close` changes neither.
  - A folder at `state/closed`: `close` fails, and the start that was held goes on and succeeds.
- **What the two checks in process do not see.** They have no real process and no socket. These run on the compiled commands: the earlier state after a failed start beside a service of an earlier version; a second `serve --detach` that finds a service which then ends; a parent killed while its child holds the service lock, and just before it records its success; and a `serve` in the foreground, which must record its own.
- **Negative controls.** Three more copies of the source must fail the checks on the compiled commands: one whose senders look only at the new choice, one in which a failed start always takes the choice out, whatever was made under it, and one whose service records the success although its parent has not. Each must fail the cases that it breaks and pass a case that it does not.
- **A lock that is taken for a moment.** The test holds the lock and gives the command a clock that lets go of it at the chosen pause. So each number of looks is a case with one result, without a race. It covers check 4, the last step, the service's own lock and the look after the child has ended.
- **A round without `state/`.** `serve` runs in a round that `init` made and whose `state/` was removed. The approved test uses an empty folder, which is not a round, and would not see a `state/` that is created.
- **The gate on the real paths.** The compiled `agents up`, `agents add`, `serve --detach` and `serve` each run once with a choice that the plan does not allow, and are refused. The source test of `R3.AC13` also holds the four start functions, `agents.Up`, `agents.Add`, `serve.StartDetached` and `serve.Run`, with the file and the number of their callers. A new caller fails it until somebody has looked at its gate. There is no other machinery.
- **Values of 0.10.0.** No test runs that version, except the manual check of `R4.AC7`. What it printed or wrote was recorded once from its binary and stands in the tests as data, with the way it was recorded.
- **A launch ID in the shell that runs the tests.** It changes the settings that a command reads. Each new test sets or removes it itself.
- **A collector off the machine.** Only in process, with a transport that cannot connect and counts each attempt, and a stub in place of the service process. The built binary never gets such an address.
- **Disk.** One binary for each variant of the source, linked into the rounds. At most eight rounds exist at a time. A case puts back the files that `init` wrote and empties `state/`, and does not install a round again. The campaign removes its rounds when it ends and keeps its results. The rounds link the binary and do not copy it. The proofs need seven programs of about 15 MB: the product, the program with the hook, the copy that keeps its shared lock, the three copies of a tentative choice and the control of `R4.AC6`. The copy for the twin check and the six for the order check are test binaries of about 7 MB. Each order has a small folder, which it removes at once. With the test binaries, eight rounds and the logs, the estimated peak is 370 MB, without the build cache. The prototype held 85 MB with four programs, one test binary, its rounds and its source.

### The states around the close

The check of `R4.AC6` uses these finite sets. The expected letter of each combination stands in the check as text, and no code of the product computes it.

| Part | Values |
| --- | --- |
| Active choice | never stored; off; `metadata`; `full`; another collector at `full`; damaged |
| Plan | off; yes to `metadata`; yes to `full`; yes to another collector at `full`; yes with words added; yes inside a comment |
| Lines of `factory.env` | none; the collector; the collector and `metadata`; the collector and `full`; another collector and `full`; the collector, `full` and `OTEL_SDK_DISABLED="true"` |
| Shell | no setting; the collector and `full`; `metadata` only; another collector and `full`; the collector, `full` and `OTEL_SDK_DISABLED=false`; an empty endpoint |

A first `close` has 6 x 6 x 6 x 6 = 1,296 combinations. A second one has 6 x 6 = 36: the active choice and the plan now, with the collector and `full` recorded and no setting in the shell. The plan at the first close is `off` there. Each of the 36 runs again with a yes to `full` and with no `PLAN.md` at the first close, and must give the same letter. Each one runs `close`, then `telemetry export --final` from the same shell. Where the warning names a command, the check does what the warning asks, types that command as printed, and expects requests. The prototype ran 4,536 such pairs in 277 seconds with eight processes, so this check, with 1,404 pairs, should take one to two minutes here. A run with one round for each process, put back between the combinations, took 0.11 seconds of one process for each. A slow runner can take six times as long, and `go test` gives each package ten minutes. So the check has a test package of its own, apart from `internal/cli`, and starts one process for each processor, eight at most. The implementer measures it, and splits the first closes from the second ones when a run at six times its length would pass eight minutes.

Named cases add what the sets do not hold: the untouched line and the word `off` at the first close; a recorded endpoint with a user and a password; a header of another collector in the shell; a lost choice; an allowed export that fails after `close` and sends when it is repeated; a yes whose lines were forgotten; a round that ran with telemetry off and got its yes after `close`, up to the export after it was opened again and started; a launch ID in the environment of `close`. For the third warning the check writes the missing lines and the yes, and the command stays refused.

The negative control builds a second binary, where `close` has one more condition of its own, and expects the check to report differences. It stops at the first difference of each kind of close.

### Existing proofs

The 157 Go tests and the shell check in the tables of `C4` get their synthetic yes as `C4` allows. The Go tests share one helper in `internal/telemetry/telemetrytest`. The shell check writes the same lines in its own set-up. Only set-up lines are added.

Two of the 157 meet the gate after they have started a worker, and need this:

- `TestCoreCloseOnlyStopsWatcher`, enabled: `agents add` runs before the test writes its endpoint, so the active choice would be off when the service starts. The set-up adds the yes and its endpoint line, for a loopback collector of its own, before `agents add`. It adds the same endpoint line again after the line that the test writes, because the last line counts. No line of the test is moved or removed, and the disabled case gets nothing. The yes, the stored choice and the service then name one collector, that of the set-up. The collector that the test itself makes gets no request, and no assertion of the test looks at it. A new test proves this on the compiled commands: the first start, the stored choice and the requests of the service name one collector, and a second one, named by an earlier line, receives nothing.
- `TestCoreUpServeHandoff`, enabled: it calls `agents.Up` without a gate, and then starts the service. The yes alone is enough, because the start itself stores its choice at the last step.

Neither needs another kind of edit. If one did, the operator would have to allow it first.

`TestOtelDocs_R7_AC5` and `TestOtelDocs_R7_AC6` get what `C4` allows for them. `executeOtelRound` keeps its round with telemetry off and every observation of it. After those it makes a second round with the same binary in the private folder of the test, with its own yes and line for the same loopback collector. The two contrast calls run there, and the look at `events.jsonl` goes there. No start touches that round. The set-up is checked when it is edited: alone it leaves no `events.jsonl` and no request; without the notification `R7_AC6` fails; without the export, or without the yes, `R7_AC5` fails.

`TestObserversPrivacy` comes with `herdr-observers`, so its set-up is edited on the tree that has both features. The plan that the test writes gets `## Goal`, and the Telemetry line that it has today becomes the yes there, for the same collector and the same capture mode. No second line is added, because two lines are no yes. When it is edited, the same export runs once without a valid yes: it is refused, and nothing arrives at the collector.

**The teardown of the eleven set-ups.** The ten in Go share one small function, beside the helper for the yes, and every new test that starts a service or a daemon uses it too. It is registered before the start and runs before the folder of the round goes, after the last observation of the test.

- *Where it is registered.* The nine tests have their folder from `t.TempDir`, so they register it with `t.Cleanup` before the start. `executeOtelRound` makes its folder itself and removes it with a `defer`, and returns an error where the others fail. There the function is deferred right after that removal, so that it runs first, and an error in the result counts as a failure. In the clean-ups of today every signal to a bare number is removed, also the one to the number in `watch.pid`, and the function takes their place. The fake `hc` of that file ends by itself when its service has ended. The kill in the body of check 1.4 stays, because it is what that check tests.
- *Which processes.* If the start command still runs, the function ends it by its handle and waits for it. Then it asks `pgrep -f` for the numbers of the processes whose command line names the folder of this round. The folder is private to the test, so a child is found whether it has published its process ID or not, also when its start gave up on it or was killed. `pgrep` takes a pattern, so the path is escaped. It is asked for both as it was passed and as resolved, because a child has it as its start got it.
- *Before each signal* it asks `pgrep` again, and then `ps` for the command line of that one process. It signals only when this names the program and the folder of this round, each as passed or as resolved. It signals single processes, never a group, and reads no list of all processes.
- *The end.* An interrupt, a wait with a limit, a kill, and one more wait with a limit. The children have ended when `pgrep` answers that there is none with this program and folder. A free lock, a missing file or a removed folder does not show it. A child that is still there fails the test, and so does a `pgrep` that cannot answer. A `ps` without an answer is a failure only when `pgrep`, asked again, still names that process: it can have ended between the two. No answer alone is never taken for the end. The failure names the number or the folder.
- *What a failed run shows.* After a failure the function writes the log of the service and that of the daemon into the output of the test, before the folder goes.
- *The shell check.* Its checks 1.4 and 2.1 register the same steps for their scratch folder before their `agents up`, for every way out of the script. After them comes the `cleanup` of the verify helper, which finds a child without a published process ID but does not end it, and then the clean-up of the script.

One new test shows these cases with a harmless program in place of a service, before any of the eleven runs: also a child that never publishes, a folder behind a link, a folder made and removed as in `executeOtelRound`, a `ps` that gives no answer for a process that is still there, and a process that ends between `pgrep` and `ps`. On the two ways out that `C4` names as beyond a teardown, whoever started the run takes the same steps for the private folder of that run, which holds the folders of its rounds.

 The two tests that would pass for the wrong reason, `TestSessions_R11_AC6` and `TestTelemetryDaemon_R20_AC9`, are also run to see their original cause. The fourteen features of `C4` are verified again. Their packages run with and without a launch ID in the environment. If another test fails, the implementer stops and reports it before editing it.

### Testability Matrix

Mode: review of the drafted design. Footprint: `internal/round` (`round.go`, `terminals.go`), `internal/telemetry` (`config.go`, `export.go`, `transport.go`, `lifecycle/daemon.go`, `lifecycle/sample.go`), `internal/serve` (`run.go`, `lifecycle.go`, `lock.go`), `internal/agents` (`core_plan.go`, `core_start.go`, `telemetry.go`), `internal/closing` (`close.go`, `telemetry.go`, `core.go`), `internal/setup/round.go`, `internal/status/pending.go`, `internal/spool/spool.go`, `internal/cli` (`agents.go`, `serve.go`, `telemetry.go`, `telemetry_daemon.go`, `perm.go`, `actor.go`).

"Checkpoint" means that the proof builds the binary or starts processes. "Stated" means a value that the criterion gives.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | A registered caller on the fake Core runs `up` and `add` | Exit, Core requests, bytes of the files | Stated | example | inner loop | G1 |
| `R1.AC2` | The same preview from both callers | Output and exit | Invariant: equal | differential | inner loop | none |
| `R1.AC3` | `close`, the event alone, a folder; both orders, with `add` held at its launch, and an `add` caught between its two looks | Exit, text, Core calls, launches | Stated | example | inner loop | G2 |
| `R1.AC4` | `serve` around a `close`, both orders, detached with telemetry on and off and in the foreground, held between the service lock and the last look, and with the round opened again before the service looks; an `up` that was overtaken | Exit, process and lock left, message; the service that is there after `serve: started` | Stated | example | checkpoint | G2 |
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
| `R3.AC10` | Each record state, four commands, each just before and just after a `close` and after a second one; a tentative choice, wider and narrower than the earlier one, held at each point, then failed, killed and recorded; the round opened again, without a start and with one | Exit, line, requests, capture mode, spool bytes | Stated | example | checkpoint | G2, G4, G6 |
| `R3.AC11` | Each edit and its undo under a daemon | Requests for each pass, `daemon.log`, spool | Stated | example | checkpoint | G3, G6 |
| `R3.AC12` | `init` over each source of a yes | Bytes of the plan, standard error, requests | Recorded values of 0.10.0 for the other lines | differential | checkpoint | none |
| `R3.AC13` | The source, and copies with a caller added | Places found by the test | A list written in the test | property | inner loop | G7 |
| `R4.AC1` | `up` and `add` with another choice, both directions; refused for a name taken, a label in use and a launch that Core rejects, with none, a narrower and a wider choice stored; the same rejection after a service with the same choice went on, left running and stopped again; the same rejection beside a service of an earlier version; `state/serve.lock` that cannot be opened, with the same choice, another one and none | Exit, text, files, launches, bytes of the stored choice | Stated | example | inner loop; checkpoint beside a service | G2 |
| `R4.AC2` | `serve` with another choice, stopped and running; the same choice beside its own service with telemetry on, by `serve --detach`, `up` and the foreground, and after a start that was killed; a start refused for a telemetry daemon that runs, or that starts between the store and the child, wider and narrower, detached and in the foreground; an `agents add` or a service with the same choice that goes on in between, left running and stopped again, with a wider choice stored before and with none; both starts fail, in both orders; two `serve --detach` at once, with the same choice and with different ones; a lock that is let go at each pause, also after the child has ended; a service whose choice cannot be confirmed; a second start that finds a service which never gets ready; a parent killed while its child holds the service lock, and just before it confirms; a round without `state/` | Exit, standard error, processes, requests, the choice that the worker reports, bytes of the stored choice, files made | Stated | example | checkpoint; inner loop for the looks | G2, G11 |
| `R4.AC3` | A stop, then another choice; `up` against `serve --detach` in both orders, held before the exclusive lock, after the store and at the first launch, with different choices and with the same one; a team start whose worker lives and is not ready yet; a first start that takes its choice out while the second one changes its lock; `serve` in the foreground with another choice, alone and beside a service | Bytes of the stored choice, launches, processes, requests at each collector | Stated | example | checkpoint | G2 |
| `R4.AC8`, `R4.AC3` | The order check: every order of a start and two closes, of two starts, and of two starts and a `close`, each of which may stop at each point | What an export may send after each step | The test's own list of the starts that were ready with no `close` since their admission: never more, what succeeded counts, and a refused start costs nobody a success; eight copies must fail it | property | checkpoint | G2, G12, G13 |
| `R4.AC8` | On the compiled commands: a start that is held, fails or is killed; a narrower choice before it; a start that narrows and is overtaken, then fails; two starts without success and the event; a late success; two closes that mix; the round opened again, in both orders, with the service observed before any typed export; the event; no earlier choice; and the contrasts that must send | Requests with no typed export, then exits and requests of typed exports at two capture modes, of `close` and of a worker's command; the service lock; exit and message of the overtaken start | Stated | example | checkpoint | G2, G13 |
| `R4.AC4` | A damaged file, no permission, a failed write; `agents add` that cannot prepare the final file while another start is held | Exit, file named, no process, no launch | Stated | example | inner loop; checkpoint beside a held start | G2, G6 |
| `R4.AC5` | Registrations of 0.10.0 | Exit, one warning, stored choice | A recorded file of 0.10.0 | example | checkpoint | none |
| `R4.AC6` | The sets above, `close` and then the command; what each kind of warning asks, done; `close` while a wider choice is tentative, and then the start is ready, as `agents add` and as `serve --detach` | Two exits, warning, requests, spool | Text written in the check, and the second run | differential | checkpoint | G8 |
| `R4.AC7` | A service of 0.10.0, on and off | Exit, text, processes | Stated | contract | checkpoint | G9 |
| `R5.AC1` | The documents | The text of each section | Statements written in the test | example | inner loop | G10 |
| `R5.AC2` | The templates, then a round that follows them | Text; service and requests | Stated | example | checkpoint | none |

Gaps, each with its smallest change:

- G1, `R1.AC1`, observability: `connect` drops the identity that it checks, so a test sees no reason. Change: pass it to the gate (`internal/agents/core_plan.go#connect`). Accepted.
- G2, `R1.AC3`, `R1.AC4`, `R3.AC10`, `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC4`, `R4.AC8`, controllability: the order of two commands, one of them in a child process. Change: one hook with ten points in a start and three in `close`, empty in the product, and a program under `testdata` that sets it for the child too (How the proofs run). For `add` against `close` the fake Core can already hold the launch, `terminal.run`. Its first call comes before the admission, where a `close` makes `add` refuse. Accepted.
- G3, `R3.AC3`, `R3.AC9`, `R3.AC11`, controllability: the moment of a pass. `lifecycle.LoopOptions` already takes the clock and `OnTick`, so the inner cases need no change. The compiled service runs with a short `--interval` and a short `--sample-interval`, and the check follows the log and the spool as How the proofs run says. Accepted, no design change.
- G4, `R3.AC6`, `R3.AC10`, cost: more than a hundred cases with a process each. Change: the parser and the rule are pure and are tested in process. The binary runs the listed cases in one round for each lane (The records and the rule). Accepted.
- G5, `R3.AC7`, observability: a collector off the machine must not be reached even when the check fails. `telemetry.Options.HTTPClient` and `agents.Options.StartServe` already exist. What stays unseen is a real send off the machine, and the evidence says so. Accepted, no design change.
- G6, `R3.AC9`, `R3.AC10`, `R3.AC11`, `R4.AC4`, observability: with a single file, a lost choice looks like a round never started. Change: the folder of the stored choice (The stored choice). Accepted.
- G7, `R3.AC13`, oracle: a list made by the test's own search would accept any source. Change: the places and their number for each file stand in the test. Accepted.
- G8, `R4.AC6`, oracle and cost: expected results from the rule itself would prove nothing, and open sets have no end. Change: the finite sets, their results as text, and a built negative control (The states around the close). Accepted.
- G9, `R4.AC7`, controllability: a service of 0.10.0 needs its binary. Change: none in the design. The test holds both locks and writes the pid files as that version does, and a manual check at the end runs the real 0.10.0 binary once. What the locks do not show is the real old process. Accepted.
- G10, `R5.AC1`, oracle: a test finds sentences and cannot judge whether a reader understands them. Change: none. The code review reads the text. Accepted.
- G11, `R4.AC2`, controllability: a lock that is taken for a moment is a race. Change: the pause between two looks uses the command's clock, which a test already gives (The last step). Accepted.
- G12, `R4.AC3`, `R4.AC8`, controllability and cost: every order of two starts, as commands, would take thousands of processes, and a wait for the lock would depend on the load. Change: one type holds the last step and takes the clock and the pause of its command, so the orders run in process and a wait is one more point (The last step). What stays unseen is a real process, and the cases on the compiled commands cover it. Accepted.
- G13, `R4.AC8`, observability: from outside, nothing tells whether a start succeeded before a `close` took it over. Change: none beyond the design. The file of a start is there or not, its rename is the success, and an overtaken start says so in its message. The senders show the rest (The order between a start and a close). Accepted.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | The start gate, checks 1 and 2, and the second look of `serve` in its last step. Tests with the fake Core and both orders. |
| `R2` | Who reads which settings, the stored choice and the preview. The compiled command in the environments of pi and of Claude Code. |
| `R3` | The rule, `SendSettings`, the pause of the loops, `init` and the source test. Tests of the rule, and the binary against loopback collectors. |
| `R4` | The last step, two starts at once, the order between a start and a close, the stored choice and Close. The order check with its eight copies, one order for each action of a start, the states around the close and their negative control. |
| `R5` | Documents and templates. Tests of the text, and a round that follows the templates. |
| `NFR1` | One rule for every way to send, a stored choice whose loss is seen, a choice that widens nothing before a start has succeeded with it in an open round, and records that can only take away. The source test, the twin check, the order check, and the cases with a lost or damaged record. No worker is registered under a choice other than the stored one, with or without a gate. |
| `NFR2` | One text for each refusal, with the way to go on. A refusal comes before the choice is stored, before a worker is registered and before a process is created (The last step). A start that fails after the store takes its choice out again, unless something was made under it or a `close` came in between. An overtaken start says what to do next. Tests compare the files before and after, the stored choice included. |
| `NFR3` | How the proofs run: fake Core, loopback, two environments, a transport that cannot connect, controlled orders and a bound on disk. |
