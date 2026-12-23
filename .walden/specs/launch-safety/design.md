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

`internal/round/records.go` reads each record once and returns a `Records` value: the plan's answer, the recorded settings, the active choice (never stored, stored, or unreadable with its cause), whether the round is closed, and the answers at the close. It has no other effect.

`internal/round/consent.go` holds the rule. It opens no file and reads no environment:

- `Supported(choice)` is the definition of *Supported choice*.
- `Exceeds(choice)` compares a choice with the active one. An unreadable active choice is always exceeded. A round that never stored one is never exceeded.
- `MaySend(choice, export)` is the definition of *Allowed to send*. `export` is true for `telemetry export` and false for `telemetry daemon`, which has no fresh yes.
- Each refusal is a value with the record that caused it (the Telemetry line, a named line of `factory.env`, the active choice, or its file), and one text. A start, a command, a log and a warning print that text. It always gives the form of a yes and its section, also when the record is a line of `factory.env` or the active choice.

`internal/round/planyes.go` reads the plan: the Telemetry line, the section `## Goal`, comments and fences. It has the one function that says whether a line reads as a yes. The rule, `close` and `init` use that same function.

The collector in a `Choice` never has user information or a query. A refusal, a stored file and a preview are built from a `Choice`, so they cannot hold them. The exporter still takes the full endpoint and the headers from the settings.

### Who reads which settings

`Folder.TelemetrySettings` in `internal/round` becomes the only place that turns the environment and `factory.env` into settings. `telemetry.ReadSettings`, `Folder.TelemetrySetting` and `Folder.TelemetryEnabled` call it. It also returns the cause when it turns telemetry off, so `telemetry status` can name it.

| Reader | The round has a stored choice, or lost it | No start stored a choice |
| --- | --- | --- |
| Worker's command that records, such as `notify`, `lock` or `telemetry sample` | The worker's choice while it is supported, else off. Headers, credentials and the other settings come from `factory.env` or the defaults. Off when the launch ID is not registered or a record cannot be read. | As in 0.10.0 |
| Worker's command that sends: `telemetry export`, with or without `--final`, and `telemetry daemon`, with or without `--foreground` | The same | The settings of 0.10.0 when their choice is `Supported`, else off |
| Service, each export pass | The active choice while it is supported. Its endpoint keeps the credentials of the service's environment when that names the same collector, else those of the recorded line. | Nothing is sent, and the cause names the file: its own start stored a choice, so this one is lost |
| Send command | Its own settings, and only when `MaySend` | The same |
| Other commands of the assistant (`telemetry status`, `sample`, `lock`, `notify`) | As in 0.10.0 | As in 0.10.0 |

For a worker's command, off means what it means today: `telemetry export` and `telemetry daemon` exit 0, send nothing and start nothing. A worker's daemon asks again at each pass, so it stops sending when the yes is taken back.

`telemetry.SendSettings(factory, options, sender)` answers for the four ways to send: a command, a daemon pass, a service pass and a worker's command. It returns the settings to send with, or the refusal. The caller puts those settings in `telemetry.Options.Resolved`, and `ExportPass` uses them without a second read. So the choice that was checked is the choice that is sent.

- `internal/cli/telemetry.go` asks before the export, and exits 1 with one line on a refusal. Telemetry that is off stays a silent exit 0. The scheme of an address is judged after the yes, by the code that judges it now.
- `internal/cli/telemetry_daemon.go` asks before it starts or reports a daemon. The foreground loop asks again at each pass.
- `lifecycle.RunLoop` gets one optional field, `Settings`, which it calls before each export. On a refusal it does not export. It writes the cause once in `state/telemetry/daemon.log`, again only when the cause changes, and one line when it resumes. The samples go on. A loop whose own settings have telemetry off takes no sample, as now.
- `internal/cli/serve.go` gives the service the same field through `serve.Deps`, and a function that writes the cause on standard error, which is `state/serve.log`.

The new fields are empty for a caller that does not set them, as in the existing tests that call `ExportPass`, `RunLoop` or `serve.Run` directly (`C5`). The three commands always set them. The source test of `R3.AC13` fixes the list of callers, and each command is also driven with its yes taken back.

### The stored choice

The active choice is `state/telemetry-choice/active.json`: a version, on or off, the collector, the capture mode, and the source of each part. It can also hold the mark of the start that stored it (The last step), which is not part of the choice: two files that differ only in the mark or in a source hold the same choice. Both the folder and the file mean something:

| On disk | Meaning |
| --- | --- |
| No folder | No start of this version stored a choice. There is nothing to exceed. |
| The folder with a valid file | The active choice. |
| The folder without the file; a file that is cut short, damaged, of an unknown version, unreadable or not a regular file; a path of the folder that is not a folder | The stored choice cannot be read. Every start refuses. Every send command refuses and `close` skips its export, but for a fresh yes in a closed round (`R3.AC10`). The service and the daemon pause, and a worker's command runs with telemetry off. The message names the file and the cause. |

The first store writes the file in a temporary folder beside it, and then renames that folder. A later store replaces the file with a rename. A crash therefore leaves the old state or the new one, and never a folder without its file. The reader takes the whole file as one strict JSON object, with no unknown field and nothing after it, so no shorter piece of a valid file is valid.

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

- A refusal on this list leaves the stored choice as it was, whether the start would widen it or narrow it.
- With telemetry off on both sides and no stored choice, `serve --detach` finds the service that runs, stores its choice and prints `serve: already running`, as `R4.AC7` asks.
- A look at `state/serve.lock` or at `state/telemetry/daemon.lock` takes that lock for a moment. So do `factory status` and another start that looks. A lock that is found taken is therefore tried again, five times in all and 5 ms apart, before it counts as a service or a daemon that runs. This holds for the last step, for check 4 before it, and for the service when it takes `state/serve.lock` for itself. A lock file that cannot be opened is neither free nor taken: the start refuses, as now, before any process is created.
- Only `up` and `add` create `state/` when it is not there, as the first registration does now. `serve`, detached or in the foreground, refuses there before it takes the start lock, and creates no file (`factory-serve#R1.AC5`).
- `internal/agents` makes this step itself, on every path that launches a worker, so no worker is ever registered under a choice other than the stored one. This does not depend on the gate. A start without a gate, as in tests that call `agents.Up` directly, stores its choice when the round has none, goes on when the stored one is its own, and refuses when it is another one or cannot be read. What it lacks are the other checks. A stored choice is not a yes: without a supported choice nothing is sent under it.

**When the start makes no process after the store,** it puts back what the store replaced: the earlier file, or no folder. This is so when the registration cannot be written, when Core rejects the first launch, and when the child of `serve --detach` ends before it is ready, as when a telemetry daemon or a `close` came in between. A `serve` in the foreground does the same when its telemetry loop finds such a daemon.

A stored choice belongs to every start that goes on under it, not only to the one that stored it. A second start with the same choice can go on before the first one fails. Its worker or its service may even be gone again by then, and its choice is still that of the last permitted start. So a look at what is live or registered cannot decide. The file does:

- A start that replaces another choice, or that finds none, stores its own with a mark that no other start has.
- A start that finds its own choice already stored takes the mark away when it goes on. It replaces the file by a rename, under the shared lock. Every such start writes the same bytes, so two can do it together. `up` and `add` do it just before the first registration. A service does it when it holds the locks that its parent waits for: `state/serve.lock` and, with telemetry on, `state/telemetry/daemon.lock`. `serve --detach` does it before it reports success, also when it finds the service already running.
- A start that made no process drops its lock and tries the exclusive one, for one second at most. It puts the earlier state back only when it gets that lock, the file still has its own mark, and its own launch is not registered. In every other case the choice stays. A launch whose reply from Core was lost is still registered, so its choice stays.
- To put back "no folder", it first renames the folder to another name in `state/` and then removes it. So the folder is never there without its file, also when the process dies in between.

When `up` or `add` cannot take the mark away, it refuses, as for a choice that cannot be saved. A service that cannot, or whose telemetry loop does not start, goes on with a warning, as it does today for the loop. It keeps the shared lock while it runs, so nobody can take its choice away.

### Two starts at once

The launch lock covers `up` and `add`, but not `serve`. `serve` cannot take it: it must keep working while a team starts, which can take minutes. The start lock is an advisory lock on the folder `state/`, so it needs no new file. The kernel releases it when the process ends.

1. A start takes the lock *shared*, without waiting, and reads the stored choice. If that is its own, it runs its last refusals, goes on and keeps the lock.
2. Otherwise it drops the shared lock, and then tries the lock *exclusive*, without waiting. It never asks for the exclusive lock while it holds the shared one: two starts that did so would each wait for the other.
3. When either lock is taken by another start, it holds nothing, waits a moment and begins again from the reading. After 15 seconds, on the clock that the command receives, it refuses and says that another start of the round is running. That is longer than the 10 seconds that a start may wait for Core under this lock.
4. With the exclusive lock it makes the last step: it reads the stored choice, the service and the workers again, and stores.
5. Then it changes the lock to shared. That change is not atomic, on Linux as on macOS, so it reads the choice once more before its first registration or process, and refuses if another start has replaced it.

So two starts with the same choice both go on. Of two starts with different choices, one goes on. The other finds a worker or a service under the first choice, or a lock that stays taken, and creates no process.

`up` and `add` release the lock after the last launch, when the workers are registered. `serve --detach` releases it when its child is ready, and the child takes it shared beside its parent. A service releases it when it is ready and the mark of another start is gone (The last step). From then on the workers and the service themselves refuse another choice.

The order is always launch lock, then start lock, then service lock.

`serve` looks for `state/closed` again once it holds `state/serve.lock`, before it stores its choice, and leaves with exit 1 if the file is there. `close` writes that file before it looks for a service. So either `close` finds the service and stops it, or the service finds the file and ends.

### Close

`close` writes the answers at the close, `state/telemetry-answers.json`, just before `state/closed`. The file has a version, the list of collectors and capture modes, or a mark that the plan could not tell. It is written and read like the stored choice. In a round that is already closed, `close` leaves it alone. When it cannot write the new record it removes the old one, and a missing record makes no yes fresh. An old record can stay only when `state/` cannot be changed, and then `state/closed` cannot be written either.

For the final export, `closeTelemetry` in `internal/closing/telemetry.go` calls `SendSettings` for the same sender as the program that it is about to run. Without a launch ID in its environment that is a send command, and `MaySend` judges the choice of that environment. With one it is a worker's command, with the worker's choice. That is never refused: the export runs, and sends what `R2` allows. On a refusal `close` prints one warning and does not run the export. Otherwise it runs the round's program as today, and that program asks the same rule again.

The warning ends with a command only when the rule has already accepted that command:

1. It takes the records as they are and an environment without telemetry settings. If `MaySend` accepts a choice that is on, the command is the plain one. If not, it tries again with `FACTORY_OTEL_CAPTURE=metadata`, and adds that setting to the command only then.
2. If neither is accepted, it does the same on a copy of the records in memory. In the copy one line with the yes to the choice of this `close`, under `## Goal`, replaces every line of the plan that begins with the Telemetry label, commented ones included. The copy also has the lines of `factory.env` that are missing or in conflict. If the rule accepts, the warning lists exactly what the copy changed, says that the answer is the operator's, and gives the command last. When the plan has another line with that label, the warning asks to leave only the one that it shows, because two such lines do not count.
3. If the rule still refuses, the warning gives the choice under which the round ran, and names no command.

The command starts with `env -u` for each telemetry setting that this shell has, headers included. So it can be typed in the same shell, and a header of another collector does not go to the collector of the round. It never sets the endpoint and never sets `OTEL_SDK_DISABLED`. The endpoint and its credentials come from the recorded line, and the warning prints only the collector. A `close` whose own shell turns telemetry off skips in silence, as today, and is offered nothing.

A fresh yes makes every later `telemetry export` allowed, not only the first one. Each run is judged again, so an export that failed can be repeated. The documents say "each time it is run", not "one export".

### The preview

After the names, `agents up --dry-run` and `agents add --dry-run` print:

- `telemetry:` with off or on, the collector and the capture mode, each with its source: the environment, `factory.env` or the default. An off names the setting that turns it off, or says that no collector is set.
- `plan:` with the plan's answer. For an off that is not the word `off`, it gives the form of a yes and its section.
- When the plan has a yes and the start would send less, one line with the reason: the line that `factory.env` lacks, or the setting that narrows the choice and where it comes from. The operator sees it before the OK, while a start can still put it right.
- When a stored choice differs or cannot be read, that choice or its file, and when a live start is refused.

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
| `herdr-observers` | `internal/agents/core_plan.go`, `internal/agents/core_start.go`, `internal/serve`, `internal/cli/agents.go`, `references/running.md`, `SKILL.md` | It is merged first, as its own design says. The gate reads only `Presence`, which that design keeps. A worker that a person keeps is not absent, so it counts as live |
| `verification-design` | `SKILL.md`, `README.md`, `tests/lint.sh` | Text only, in other sections. The second one merged resolves the conflict |
| `review-convergence`, `factory-health`, `active-supervision` | Their designs are not written yet. Likely: `references/running.md` for all three, and `internal/status/pending.go` for `factory-health`, from which the test for a closed round moves | This feature first, because its design comes first. The move of that test is a commit of its own, so it can be taken alone |

## Options Considered

| Decision | Chosen | Alternative, and why not |
| --- | --- | --- |
| Where the rule lives | One pure function over the records | A check in each command. The requirements went through several reviews because two such checks differed. A pure function also lets `close` test the advice that it prints |
| How a lost choice is seen | A folder made by the first store, with the file inside | A second file as a mark: a crash between two writes leaves a mark without a choice, or a choice without a mark. A field in `state/terminals.json`: version 0.10.0 refuses unknown fields there. A copy of the choice: it needs a rule for two copies that differ |
| How two starts are ordered | A shared and exclusive lock on `state/`, never held shared while the exclusive one is asked for | The change from shared to exclusive in place: two starts that have both read can refuse each other, and no choice is left. One exclusive lock for the whole start: `serve` with the same choice would wait while a team starts. The launch lock for `serve` too: `serve --detach` would fail while a team starts. A check without a lock: `up` stores its choice before its first worker is registered, and a `serve` in between would replace it |
| How a failed start knows that its choice is used | A mark in the file, which a second start with the same choice takes away | Its own outcome alone: it takes the choice away from a worker that another start launched. A look at the registered launches and at the service: it misses a start that went on and has already stopped |
| Where the choice is stored | At the last step of each start, after its last refusal | At the end of the gate: a start that is then refused, for a telemetry daemon or for a name that is taken, has already replaced the choice |
| How a worker learns the choice | It reads the stored one through its launch ID | Settings in the launch request: Claude Code removes `OTEL_*` from its commands, and the request must not change (`C2`) |
| How the service is told apart | A field that the command `serve` sets | An environment variable: `C1` allows none, and a child process would inherit it |
| The command in the warning | `env -u` with the names of the settings | "Run it from a clean shell" leaves the reader to find out which settings to remove. Setting the endpoint in the command loses the recorded credentials, and the collector rejects the export |

## Simplicity And Elegance Review

- One rule, one parser of a yes and one reader of settings replace what would be a check in each of five places.
- There is no new process, dependency, environment variable or Core call in the launch request. The new files in `state/` are the active choice and the answers at the close.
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
| Core rejects the first launch, or the child of `serve --detach` refuses, after the store | The start puts the earlier choice back, unless another start has gone on with the new one (The last step) |
| The process dies between the store and the first launch, or the earlier choice cannot be put back | The new choice stays. The plan and the recorded lines allow it, and with nothing live the next start can replace it |
| Two starts overlap and both fail | The choice of one of them can stay, with the same limits |
| A `close` runs between the store of a start and the refusal of that start | Its export follows the choice that is stored at that moment, which can be wider than the one that comes back. Only what the plan and the recorded lines allow is sent. After the refusal the earlier choice counts again, also for `telemetry export --final`. `close` does not wait for the start lock: a team start can hold it for minutes |
| A team takes minutes to start, and another start with another choice comes | It refuses at once when it sees a registered worker, else after 15 seconds. The same choice goes on without waiting |
| Core does not answer when `serve` must know about workers | They count as not confirmed absent. Another choice is refused. Without a stored choice the start goes on with the warning of `R4.AC5` |
| A record changes during an export | That pass finishes with the settings that were checked. The next pass asks again |
| The token of the collector is only in the shell of `close` | The command of the warning removes it, and the collector can reject the export with an error. The records stay. This is the price of not sending a header to the wrong collector. The running guide says to record credentials in `factory.env` |
| A custom template has an address in its placeholder | The untouched line still reads as off. At the close it holds an address and is not a yes, so no later yes is fresh. `init` never copies such a line in place of a yes |
| A yes stood in the plan, and the round ran with less | After `close` the same yes stays refused, and so it does when the plan was missing or damaged at the close. The preview shows this before the start. A start with the full choice before the close sends everything |
| The event log cannot be read at a start | `state/closed` alone decides, as in the status today. No telemetry depends on it |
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

- **A second start with the same choice** between the store and the failure of the first one, with none and `full` stored before: an `agents add` whose worker stays, an `agents add` followed by `agents remove`, and a service that is stopped again. The new choice stayed, and a service start at `full` was refused while the worker lived. It stayed too when the second start only found the service running. With no second start the earlier choice came back. A copy that looks only at the outcome of the first start failed all three. A copy that looks at the registered launches and the service failed where the second start had stopped, and where it only found the service running.
- **A `close` between the store and the refusal,** with off stored and `full` allowed: `close` exited 0 with 3 requests, the start then exited 1 and off was back. A later `telemetry export --final` exited 1 with no request. This is the limit in the table above.
- **A paused loop without settings of its own,** with the collector's line commented out: no sample and no request. A notification from a shell with the settings grew the spool, with no request before the undo.
- **`serve` in a round without `state/`,** detached and in the foreground: exit 1, and no `state/` was made.

Not tried yet: a service that cannot take the mark away, the gate with live workers on a real Core, the preview, the lock on Linux, and the final form of the warnings. The proofs below cover them.

### How the proofs run

- **Rule and parser.** Tests in `internal/round` with expected values written by hand.
- **Commands with Core.** The fake Core of `internal/herdr/herdrtest` and the clocks that the commands already receive.
- **A worker's environment.** The compiled binary runs twice for each case: with the variables of the server, and with every `OTEL_*` name removed.
- **Orders.** The gate gets one hook for tests, called at four points: after it checks the closed round, between the reading of the stored choice and the exclusive lock, after it stores, and after the service lock. A test stops one command there and runs the other. Nothing sleeps to get an order. At the second point two starts are held together and released together, once with different choices and once with the same one. A copy of the source that keeps its shared lock there must fail this proof.
- **Passes of a loop.** A pass with no new record makes no request, so requests at the collector do not count the passes. The check of a paused service or daemon keeps new records coming, with a short `--sample-interval`. The loop starts from an environment that names the same collector and capture mode and has `OTEL_SDK_DISABLED=false`, so an edit of `factory.env` does not stop its samples. The check waits for the line that names the cause, then for the spool to grow over several export intervals, and expects no request in that time. After the undo it expects the requests again. Where the loop has no such settings, as in the last case of `R3.AC11`, an edit turns its samples off too. There a notification from a shell that has the settings makes the new record, and the check expects no sample and no request. One edit of `R3.AC3`, the line commented out, runs in this way too.
- **A second start with the same choice.** The first start is held after its store, or its child after the service lock. The second one goes on, and is left running or stopped again. Then a telemetry daemon makes the first one fail. The check compares the stored choice and what the worker reports, and asks for a start with the earlier choice. Two copies of the source must fail it: one that looks only at the outcome of the first start, and one that looks at the registered launches and the service.
- **A round without `state/`.** `serve` runs in a round that `init` made and whose `state/` was removed. The approved test uses an empty folder, which is not a round, and would not see a `state/` that is created.
- **The gate on the real paths.** The compiled `agents up`, `agents add`, `serve --detach` and `serve` each run once with a choice that the plan does not allow, and are refused. The source test of `R3.AC13` also holds the four start functions, `agents.Up`, `agents.Add`, `serve.StartDetached` and `serve.Run`, with the file and the number of their callers. A new caller fails it until somebody has looked at its gate. There is no other machinery.
- **Values of 0.10.0.** No test runs that version, except the manual check of `R4.AC7`. What it printed or wrote was recorded once from its binary and stands in the tests as data, with the way it was recorded.
- **A launch ID in the shell that runs the tests.** It changes the settings that a command reads. Each new test sets or removes it itself.
- **A collector off the machine.** Only in process, with a transport that cannot connect and counts each attempt, and a stub in place of the service process. The built binary never gets such an address.
- **Disk.** One binary for each variant of the source, linked into the rounds. At most eight rounds exist at a time. A case puts back the files that `init` wrote and empties `state/`, and does not install a round again. The campaign removes its rounds when it ends and keeps its results. Estimated peak: 200 MB, with two variants and eight rounds.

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
| `R2.AC7` | Damaged records, an unknown launch ID | Exit, requests, status text | Stated | example | checkpoint | none |
| `R2.AC8` | A round never started: a worker's `telemetry export` and `telemetry daemon`, each with and without the yes | Exit, requests, processes | Stated | example | checkpoint | none |
| `R2.AC9` | The same round | `telemetry status`, spool | Recorded values of 0.10.0 | differential | checkpoint | none |
| `R3.AC1` | Records in conflict, both orders of the lines | Exit, setting named, no effect | Stated | example | inner loop | none |
| `R3.AC2` | Each missing line | Exit, line named | Stated | example | inner loop | none |
| `R3.AC3` | Each edit and its undo under a running service | Requests for each pass, `serve.log` | Stated | example | checkpoint | G3 |
| `R3.AC4` | An empty endpoint in the caller | Status of worker and service | Stated | example | checkpoint | none |
| `R3.AC5` | Supported records, two shells | Requests, status | Stated | example | checkpoint | none |
| `R3.AC6` | Each damage to the yes | Exit, text, requests | Worked examples of the criterion | example | inner loop for the parser, checkpoint for the binary | G4 |
| `R3.AC7` | `init` over a product made from a round | Exit, text, requests | Stated | example | checkpoint | G5 |
| `R3.AC9` | The stored choice lost, damaged, a folder | Requests for each pass, `serve.log` | Stated | example | checkpoint | G3, G6 |
| `R3.AC10` | Each record state, four commands | Exit, line, requests, spool bytes | Stated | example | checkpoint | G4, G6 |
| `R3.AC11` | Each edit and its undo under a daemon | Requests for each pass, `daemon.log`, spool | Stated | example | checkpoint | G3, G6 |
| `R3.AC12` | `init` over each source of a yes | Bytes of the plan, standard error, requests | Recorded values of 0.10.0 for the other lines | differential | checkpoint | none |
| `R3.AC13` | The source, and copies with a caller added | Places found by the test | A list written in the test | property | inner loop | G7 |
| `R4.AC1` | `up` and `add` with another choice, both directions; refused for a name taken, a label in use and a launch that Core rejects, with none, a narrower and a wider choice stored | Exit, text, files, launches, bytes of the stored choice | Stated | example | inner loop | none |
| `R4.AC2` | `serve` with another choice, stopped and running; a start refused for a telemetry daemon that runs, or that starts between the store and the child, wider and narrower, detached and in the foreground; an `agents add` or a service with the same choice that goes on in between, left running and stopped again, with a wider choice stored before and with none; two `serve --detach` at once, with the same choice and with different ones; a round without `state/` | Exit, processes, requests, the choice that the worker reports, bytes of the stored choice, files made | Stated | example | checkpoint | none |
| `R4.AC3` | A stop, then another choice; `up` against `serve --detach` in both orders, held before the exclusive lock, after the store and at the first launch, with different choices and with the same one | Bytes of the stored choice, launches, processes, requests at each collector | Stated | example | checkpoint | G2 |
| `R4.AC4` | A damaged file, no permission, a failed write | Exit, file named, no process | Stated | example | inner loop | G6 |
| `R4.AC5` | Registrations of 0.10.0 | Exit, one warning, stored choice | A recorded file of 0.10.0 | example | checkpoint | none |
| `R4.AC6` | The sets above, `close` and then the command | Two exits, warning, requests, spool | Text written in the check, and the second run | differential | checkpoint | G8 |
| `R4.AC7` | A service of 0.10.0, on and off | Exit, text, processes | Stated | contract | checkpoint | G9 |
| `R5.AC1` | The documents | The text of each section | Statements written in the test | example | inner loop | G10 |
| `R5.AC2` | The templates, then a round that follows them | Text; service and requests | Stated | example | checkpoint | none |

Gaps, each with its smallest change:

- G1, `R1.AC1`, observability: `connect` drops the identity that it checks, so a test sees no reason. Change: pass it to the gate (`internal/agents/core_plan.go#connect`). Accepted.
- G2, `R1.AC3`, `R1.AC4`, `R4.AC3`, controllability: the order of two commands. Change: one hook of the gate with four points, empty in the product (How the proofs run). For `add` against `close` the fake Core can already hold the first call. Accepted.
- G3, `R3.AC3`, `R3.AC9`, `R3.AC11`, controllability: the moment of a pass. `lifecycle.LoopOptions` already takes the clock and `OnTick`, so the inner cases need no change. The compiled service runs with a short `--interval` and a short `--sample-interval`, and the check follows the log and the spool as How the proofs run says. Accepted, no design change.
- G4, `R3.AC6`, `R3.AC10`, cost: more than a hundred cases with a process each. Change: the parser and the rule are pure and are tested in process. The binary runs the listed cases in one round for each lane (The records and the rule). Accepted.
- G5, `R3.AC7`, observability: a collector off the machine must not be reached even when the check fails. `telemetry.Options.HTTPClient` and `agents.Options.StartServe` already exist. What stays unseen is a real send off the machine, and the evidence says so. Accepted, no design change.
- G6, `R3.AC9`, `R3.AC10`, `R3.AC11`, `R4.AC4`, observability: with a single file, a lost choice looks like a round never started. Change: the folder of the stored choice (The stored choice). Accepted.
- G7, `R3.AC13`, oracle: a list made by the test's own search would accept any source. Change: the places and their number for each file stand in the test. Accepted.
- G8, `R4.AC6`, oracle and cost: expected results from the rule itself would prove nothing, and open sets have no end. Change: the finite sets, their results as text, and a built negative control (The states around the close). Accepted.
- G9, `R4.AC7`, controllability: a service of 0.10.0 needs its binary. Change: none in the design. The test holds both locks and writes the pid files as that version does, and a manual check at the end runs the real 0.10.0 binary once. What the locks do not show is the real old process. Accepted.
- G10, `R5.AC1`, oracle: a test finds sentences and cannot judge whether a reader understands them. Change: none. The code review reads the text. Accepted.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | The start gate, checks 1 and 2, and the second look of `serve` in its last step. Tests with the fake Core and both orders. |
| `R2` | Who reads which settings, the stored choice and the preview. The compiled command in the environments of pi and of Claude Code. |
| `R3` | The rule, `SendSettings`, the pause of the loops, `init` and the source test. Tests of the rule, and the binary against loopback collectors. |
| `R4` | The last step, two starts at once, the stored choice and Close. The states around the close and their negative control. |
| `R5` | Documents and templates. Tests of the text, and a round that follows the templates. |
| `NFR1` | One rule for every way to send, a stored choice whose loss is seen, and records that can only take away. The source test and the cases with a lost or damaged record. No worker is registered under a choice other than the stored one, with or without a gate. |
| `NFR2` | One text for each refusal, with the way to go on. A refusal comes before the choice is stored, before a worker is registered and before a process is created (The last step). A start that makes no process after the store puts the earlier choice back, unless another start has gone on with it. Tests compare the files before and after, the stored choice included. |
| `NFR3` | How the proofs run: fake Core, loopback, two environments, a transport that cannot connect, controlled orders and a bound on disk. |
