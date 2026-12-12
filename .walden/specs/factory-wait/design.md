---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-12T11:37:52Z
last_modified: 2026-12-12T11:37:52Z
approved_fingerprint: sha256:430479664ca2cb1f5e8d2a418dc6e7c5937018874c1f8056f918e7bef6db9c74
source_requirements_approved_at: 2026-12-12T10:50:48Z
source_requirements_fingerprint: sha256:4310bfa5eb2cfec289a08910257cfb69e44c30d373de7278a5d909c56356534c
---

# Feature Design

<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-12, for revision final-verify-step -->

## Architecture

This feature adds two commands, `factory wait` and `factory inbox`, to the binary of `event-log`, and changes the prompts of `factory-commands`. It follows the approved design of `event-log` (`C1`), merged into this worktree at `b680c56`: the log is read with `eventlog.Log.Read`, the state comes from `board.Fold`, and the commands are rows of the table of `internal/cli`. From the design of `factory-commands` (in review at `da3d134`, `C2`) it uses the fields `Env.Herdr`, `Env.After` and `Env.Now` of `cli.Env`, the package `internal/herdr` with its fake `herdrtest.Fake`, the actor of a call (`resolveActor` of `actor.go`, with the refusal of a foreign pane), the error `Wrong` for a wrong call, the test harness `run(t, pane, args...)`, the prompts of `prompt.go`, and the function that gives the closing line of a `review.round` that `factory review submit` prints. If that design changes a name, this one follows it: the meanings above are what it rests on.

| Path | What it holds | Imports |
| --- | --- | --- |
| `internal/cursors` | the files of `state/cursors/` for one actor: the lock, the cursor, the records of delivered prompts, the mark of a running wait, the watch state | `os`, `syscall`, `strconv`, `time`, the standard library |
| `internal/wait` | the rules, pure: which events are for an actor (R2), what a printed event looks like (R9), and the watch of the agents and questions (R4, R5); and `Run`, the loop of a wait | `internal/board`, `internal/eventlog`, `internal/cursors`, `internal/herdr` |
| `internal/clocktest` | `Clock`, a clock for the tests: `Now`, `After`, `Advance(d)`, and `BlockUntil(n)`, which returns once `n` timers wait on it | `sync`, `time` |
| `internal/herdr` (of `factory-commands`) | two more calls in `Client`: `AgentGet` and `AgentWait`; `herdrtest.Fake` learns them | — |
| `internal/cli` | the rows `wait` and `inbox` (`wait.go`, `inbox.go`); the fields `Signals`, `LockHooks` and `Zone` of `Env`; the change of `prompt.go` | `internal/wait`, `internal/cursors`, `internal/view` (of `board-views`, for `MachineZone`) |

`cmd/factory` does not change: `Main` fills `Env.Signals` when it is nil, as it does for the fields of `factory-commands`.

### The files of `state/cursors/`

For each actor `<a>`, all in `state/cursors/` of the factory folder:

| File | What it holds | Written by |
| --- | --- | --- |
| `<a>` | the cursor: decimal digits and a newline (`R1.AC1`) | a wait or an inbox of `<a>`, at its print, by a write to `<a>.tmp` and a rename |
| `<a>.lock` | nothing: the file of the exclusive `flock` that serializes everything below (`R1.AC8`, `R7.AC6`) | created empty by the first who needs it |
| `<a>.prompted` | one `seq` per line: the events for which a prompt to `<a>` was delivered (`R7.AC5`) | the prompting code of `factory-commands`, appended; pruned by the next cursor write of the `seq` values it passes |
| `<a>.wait` | the process id of the running wait of `<a>`; that wait holds an exclusive `flock` on it for its whole life (`R7.AC1`, `R7.AC7`) | the wait, at its start |
| `<a>.watch` | the watch state of `<a>` in JSON (below) | the wait, at its end, by a write to `<a>.watch.tmp` and a rename |

`cursors.Store{Dir}` opens them; its methods are:

```go
func (s *Store) Lock(actor string, limit time.Duration, after func(time.Duration) <-chan time.Time) (*Locked, error) // limit 0: wait as long as it takes; > 0: wait at most limit; < 0: try once
var ErrBusy = errors.New("cursors: lock busy")
func (l *Locked) Cursor() (int64, error)             // 0 without a file; an error naming the file for any other content (R1.AC6)
func (l *Locked) SetCursor(seq int64) error          // writes max(cursor, seq) and prunes <a>.prompted (R1.AC1, R1.AC7)
func (l *Locked) Prompted() (map[int64]bool, error)
func (l *Locked) AddPrompted(seq int64) error
func (l *Locked) Running() (pid int, running bool, err error) // a non-blocking flock on <a>.wait: refused means a wait holds it
func (l *Locked) MarkRunning() (*Mark, error)        // takes and keeps the flock on <a>.wait, writes os.Getpid()
func (l *Locked) Unlock()                            // closes <a>.lock; a second call does nothing
var ErrUnlocked = errors.New("cursors: used after Unlock")
func (m *Mark) Release()                             // closes <a>.wait: the kernel also does it at any death, SIGKILL included (R7.AC2)
func (s *Store) PeekCursor(actor string) (int64, error) // the cursor read without the lock: a hint for the loop of a wait, never a decision
func (s *Store) ReadWatch(actor string) ([]byte, error)
func (s *Store) WriteWatch(actor string, b []byte) error
```

`Lock` first tries `flock(LOCK_EX|LOCK_NB)`, with `EINTR` retried as `eventlog` does. When it gets the lock, it returns at once and asks the clock nothing, so a prompting command of `factory-commands` with a free lock calls `Env.After` no more than before (review finding 0.36). When the lock is busy: with a negative limit it returns `ErrBusy` at once (the probe of the orchestrator's wait); with a limit of 0 it takes `flock(LOCK_EX)` and waits as long as it takes, which is what a wait and an inbox use; with a positive limit it takes `flock(LOCK_EX)` in a goroutine and returns an error when `after(limit)` fires first, and the goroutine, when it gets the lock later, sees that it was abandoned and closes the file at once. `Lock` makes `state/cursors/` when it is missing (`R1.AC2`, `R7.AC8`). Two hooks, the fields `BeforeLock` and `AfterLock func(actor string)` of `cursors.Store`, nil in production, let a test see that a call waits inside `flock` (`R1.AC8`), as in `event-log`. `BeforeLock` runs when the non-blocking try found the lock busy, just before the blocking `flock(LOCK_EX)`; `AfterLock` runs once the lock is held. They are exported because the proofs that use them run the commands of `internal/cli`: `Main` builds the `cursors.Store` of a call with the hooks of `Env.LockHooks`, a struct of the two functions that `Main` leaves nil and a test sets (review finding 0.48).

**A `Locked` works only while it holds the lock** (review finding 0.50, STATUS q.37). After `Unlock`, every method of `Locked` (`Cursor`, `SetCursor`, `Prompted`, `AddPrompted`, `Running`, `MarkRunning`) returns `ErrUnlocked` and touches no file. So a wait cannot mark itself running after it released the lock of step 2: the order `Lock`, `Running`, `Unlock`, mark, which would let a prompt slip in between and show the event twice, cannot be written with this API (`R7.AC7`). A test of `internal/cursors` calls each method after `Unlock` and expects `ErrUnlocked`, and no `<a>.wait` held.

Every access to `<a>.wait` other than the running wait's own hold happens while the caller holds `<a>.lock`: the probe of `Running` holds `<a>.wait` for an instant, and without the lock a wait starting at that instant would find it taken and be refused. `flock` belongs to an open file description, so two goroutines of one test process that open the file twice conflict as two processes do: the tests of `R7` run in the test's process.

### What a wait and an inbox print

`wait.For(events []board.Event, actor, role string) []board.Event` returns the events for an actor (R2), in log order. It keeps, while it walks the events, the actor of each `question.asked` by its number, since the state does not keep who asked. `role` is the role of the actor in `team.tsv`, `assistant` for the assistant. An event whose `actor` is the actor is never for it (`R2.AC2`).

**Revision `final-verify-step` (2026-12-12).** Routes the close of the round step `verify` to `assistant` in addition to the orchestrator so `factory wait` of the assistant wakes on final verify completion without an extra hand-back question:

- `internal/wait/events.go#concerns`: split `"step.done"` out of the orchestrator-only switch case into its own case:
  ```go
  case "step.done":
      if role == Orchestrator {
          return true
      }
      return role == Assistant && e.Item == nil && dataOf(e).Step == "verify"
  ```
  `step.done` of `integration`, `test`, or any item remains `Orchestrator`-only, and `step.blocked` and `step.paused` of every scope (including `verify`) remain `Orchestrator`-only (`R2.AC1`).
- `internal/wait/events.go#For`: unchanged. The guard `e.Actor != actor && concerns(...)` already suppresses a `step.done` of `verify` written by `assistant` from `assistant`'s own inbox and wait (`R2.AC2`).
- `internal/wait/events.go#Scope`, `#ShowLine`, `#Lines`, and `internal/wait/watch.go`: unchanged. `Scope` already returns `dataOf(e).Step` (`"verify"`) for item-less step events, `ShowLine` already prints `factory show --step verify` (`R9.AC3`), `Lines` already formats `#<seq> <HH:MM> <actor> step.done verify verify <commits>` (`R9.AC1`), and `Watch.Due` iterates `s.RoundSteps` dynamically so an open `verify` step is watched for stalls like `integration` and `test`.
- `internal/wait/run.go`, `internal/cli/wait.go`, `internal/cli/inbox.go`, and `internal/cli/prompt.go`: unchanged. `wait.Run` checks `wait.For` on every 200 ms log tick for both the orchestrator and the assistant, so appending `step.done` of `verify` wakes a running assistant wait within 200 ms (`R3.AC2`); `step.done` sends no Herdr prompt (`factory-commands` R10.AC6), so `deliver` in `prompt.go` does not change.

`wait.Lines(e board.Event, loc *time.Location, closing func(board.Event) string) []string` gives the line of R9 and the line under it. The local time is `at` in `loc`, the zone of the machine as `board-views` gives it: `view.MachineZone()`, which reads `/etc/localtime` and never `TZ`, so an event shows the same `HH:MM` in a wait, in an inbox and in the views of `board-views`, whatever `TZ` each caller has (`R9.AC1`; `board-views` finding 0.34, STATUS q.37). It is not the location of `Env.Now()`, which follows `TZ`. `Env.Zone`, nil in production, replaces it in a test; `internal/cli` passes `Env.Zone` or, when it is nil, `view.MachineZone()` to `wait.Lines` and to the reports. The local time of a stall report (`R4.AC3`) uses the same zone: `Watch.Due` returns a `Report` with the time of the assignment as a `time.Time`, and `Run` formats it with `wait.ReportLine(r Report, loc *time.Location) string`, with `Deps.Zone`, as it calls `Lines` with `Deps.Zone`; `inbox.go` calls `Lines` with the zone it chose the same way. `Watch` holds no zone and formats nothing (review finding 0.54). The line under it is the first non-empty line of the text that the table of R9 names, cut to 200 characters (counted as runes, so a cut never splits a UTF-8 sequence), after four spaces (`R9.AC2`). `closing` is the function of `factory-commands` that gives the closing line of a round.

The output of a print, in this order (`R9.AC4`): `events #<a>..#<b>` (`R1.AC9`), the lines of the events, the line `factory show …` with one entry per scope in the order of its first event (`R9.AC3`), then, for a wait, the reports, and the line of the statuses `agents: <name>=<status> …` in the order of the rows of `state/panes.tsv` (`R6.AC3`). With no event and no report at the limit, the wait prints `nothing new after <n> s` before the line of the statuses (`R3.AC4`).

### `factory inbox [--since <seq>]`

1. Parse; an extra argument, an unknown option or a `--since` that is not an integer of 0 or more is a wrong call (`R10.AC5`, `R8.AC4`). Resolve the actor as `factory-commands` does; a foreign pane is refused (`R10.AC2`). A factory folder without `state/` is refused and names `state/` (`R10.AC3`).
2. With `--since`: read and fold the log, print the events for the actor after that `seq`, delivered prompts included, and end. No lock, and no file written (`R8.AC4`).
3. Otherwise: `Lock(actor, 0)`; `Cursor`; read and fold the log (an error is the refusal of `R10.AC1`, and nothing is written); the new events are those of `wait.For` after the cursor and not in `Prompted`; print them, or `nothing new` (`R8.AC2`); `SetCursor(last seq read)`; `Unlock`. No call to Herdr (`R8.AC3`).

### `factory wait [--limit <s>] [--stall <min>] [--question-age <min>]`

`wait.Run(ctx, Config, Deps) (exit int)` holds the loop; `internal/cli/wait.go` parses, resolves the actor and its role, and calls it. `Deps` carries `Now`, `After`, `Herdr`, the `cursors.Store`, the `eventlog.Log`, the closing-line function, the rows of `state/panes.tsv`, the orchestrator of `team.tsv` (its first row of role `orchestrator`, as `factory-commands` takes it), the streams, `Signals`, and `Zone`, the zone of every local time that the wait prints: `Env.Zone`, or `view.MachineZone()` when it is nil, chosen once by `internal/cli` (review finding 0.54). `Run` never takes a zone from `Now()` nor from `time.Local`.

1. **Call.** `--limit` is 1 to 86400 and 3600 without it (`R3.AC5`); `--stall` is 1 to 1440, 20 for the orchestrator and 45 for the assistant, and a wrong call for any other actor (`R4.AC7`, `R5.AC5`); `--question-age` is 1 to 1440, 30 without it, and a wrong call for any actor but the assistant (`R5.AC5`). The checks that depend on the actor run after the actor is known, and raise `Wrong`. Then the foreign pane and `state/` as for the inbox.
2. **Start.** `Lock(actor, 0)`. `Running`: a wait already runs, so refuse with its pid and `kill <pid>`, and change nothing (`R7.AC1`). Otherwise `MarkRunning`: from now on the wait is running (`R7.AC7`). `Cursor` is read once to refuse a bad one at the start (`R1.AC6`), and `Prompted` with it: the loop keeps both, since no prompt to this actor is delivered while its wait runs (`R7.AC3`, `R7.AC6`), except by the fallback of `R7.AC9`, which sends without the lock and so can deliver an event that this wait then prints too: a duplicate, the direction that review finding 0.28 accepts (review finding 0.41). It refreshes them at each print (review finding 0.38). `Unlock`. Read the watch state; one that does not decode is a warning that names the file, and an empty state (`R4.AC12`).
3. **Watch.** For the orchestrator and the assistant only, the watched agents are the rows of `state/panes.tsv` other than the actor. First, in the main flow, `AgentGet` of each of them in parallel, with a limit of 10 seconds on `After`: an agent with no answer by then is `not asked` (`R6.AC3`). When the log already holds new events for the actor (after the cursor and not in `Prompted`), the wait goes to the print at once, with no call that waits for a change (`R3.AC1`). Otherwise, and whenever the wait goes back to the loop without them, one goroutine per agent still asked (not one that this wait stopped asking for `agent_not_found` or a failure, review finding 0.42) calls `AgentWait(name, every status but the last one seen)` in a loop and sends each answer to the main goroutine with the clock's time. An answer whose pane is not the pane of the row is *gone, in that pane*: the goroutine goes on, since each further answer is a real change of status. `agent_not_found`, from `AgentGet` or from `AgentWait`, is *gone, nowhere*, and that agent is not asked again in this wait: Herdr answers it at once, so asking again would start `herdr` back to back (review finding 0.32); the next wait's `AgentGet` finds the agent again when it is back, which is what `R4.AC13` needs. Any other error is asked once, and only once in the wait for that agent, with `AgentGet` to tell a gone agent from a failure; a failure is a warning that names Herdr and the agent, after which that agent is not asked again in this wait (`R10.AC4`). So an agent costs at most one `AgentGet` and one `AgentWait` more than its changes of status. A missing `herdr` executable is one warning, and no call. `AgentWait` has no limit of its own on the wait's clock: a call waits until its status changes or the wait ends (`R4.AC8`, `NFR2`). `herdr.CLI` still passes `--timeout` with the limit of the wait plus 60 seconds, so that a call whose wait was killed by `SIGKILL` ends by itself.
4. **Loop.** The main goroutine waits on: the next check of the log, `After(200 ms)` (`R3.AC2`, `NFR2`); the answers of the agents; the next deadline of a report, `After(deadline − now)`; for the assistant, a probe of the orchestrator's wait every 10 seconds of the clock; the limit, `After(limit)` taken at the start; the context and `Signals`. At a check of the log it compares the size and modification time of `board/events.jsonl` with the last check, and only when they changed reads and folds it, and gives the state to `Watch.Log` (the held round and the last `round.resume`); an error ends the wait with the refusal of `R10.AC1`, the cursor unchanged, through the end of step 6 (review finding 0.47). When the events read hold one for the actor after `PeekCursor` and not in the `Prompted` set kept since step 2, or a report is due, or the limit passed, it goes to the print.
5. **Print.** `Lock(actor, 0)`; `Cursor` and `Prompted`; read and fold the log again (an error, a line that turned bad since the read of step 4, is the refusal of `R10.AC1`: `Unlock`, then the end of step 6; review finding 0.49); compute the new events and the reports due now (`R6.AC2`). When there is nothing to print and the limit has not passed, unlock and go back to the loop: an inbox took the events (`R1.AC5`), or the events were delivered by prompts. Otherwise print, `SetCursor(last seq read)`, write the watch state with the reports made, `Unlock`.
6. **End.** Cancel the context of the agents' goroutines and wait for them to return, so every `herdr` child is killed and reaped before the exit (`exec.CommandContext`, with `cmd.WaitDelay` of 2 seconds, so that a child that left a process of its own holding its output does not keep the wait in its end; review finding 0.35; `R6.AC1`); `Mark.Release`; exit 0. On `SIGTERM` or `SIGINT`: the same end, with no print and no cursor write, and exit 143 or 130 (`R6.AC4`, `R1.AC4`). On a refusal during the loop (step 4): the same cancel and reap, `Mark.Release`, the message on standard error, no cursor write, and exit 1 (`R10.AC1`, `R6.AC1`, review finding 0.47). No end of a wait returns from the loop without this step. The watch state is written at every end but a refusal, so the free spells seen are kept.

`Env.Zone` is the zone of the lines of a print, nil in production for `view.MachineZone()` ("What a wait and an inbox print"). `Env.LockHooks` carries the two hooks of `cursors.Store` (see "The cursor files"); nil in production. `Env.Signals` is a `<-chan os.Signal`. `Main` leaves it nil for every command but `wait`, which, when it is nil, calls `signal.Notify` for `SIGTERM` and `SIGINT` on a channel of its own. A test passes its own channel.

### The watch of the agents and the questions

`wait.Watch` is the watch state, and the only place of the rules of R4 and R5. It is a value that the tests drive with observations and times; it reads no clock and calls nothing.

```go
type Watch struct { // the JSON of <a>.watch
	Agents    map[string]*AgentWatch `json:"agents"`
	Questions map[int]bool           `json:"questions"` // reported
	Resumed   int64                  `json:"resumed"`   // seq of the last round.resume that a wait of this actor acted on
	Floor     time.Time              `json:"floor"`     // measures start no earlier than this: the moment a wait found that round.resume
}
type AgentWatch struct {
	Blocked   int64           `json:"blocked"`    // the change number of the last blocked report, 0 for none
	Gone      map[string]bool `json:"gone"`       // places reported: "" for nowhere, or a pane; cleared when found in its own pane
	Spell     *Spell          `json:"spell"`      // the free spell, nil when not free
	Last      string          `json:"last"`       // the last status seen, in any wait
}
type Spell struct {
	Changes  []int64             `json:"changes"`  // the change numbers it took in
	Steps    map[int64]time.Time `json:"steps"`    // seq of the assignment -> start of the stall measure
	Reported map[int64]bool      `json:"reported"`
	NoWait   time.Time           `json:"no_wait"`  // the orchestrator: first seen free with no wait running, zero otherwise
	NoWaitReported bool          `json:"no_wait_reported"`
}
func (w *Watch) Observe(o Obs, inWait bool, now time.Time) // one answer of Herdr
func (w *Watch) Log(s *board.State, lastResume int64, now time.Time) // the state after each fold: held, and the last round.resume
func (w *Watch) Due(s *board.State, c Config, orchWaiting bool, now time.Time) (due []Report, next time.Time)
func (w *Watch) Made(r []Report)
```

- **A free spell** (requirements, "free spell"). An observation `free` with a change number in `Spell.Changes` keeps the spell. A change from `done` to `idle` seen inside this wait (`inWait`, with the last status `done`) keeps it and adds the number (`R4.AC14`). Any other free observation starts a new spell at `now`, `idle` to `done` included (`R4.AC15`). `working`, `blocked`, `unknown` and gone end it (`R4.AC5`, `R4.AC11`).
- **A stall.** For each open step held by the agent and working (`board.State`: items and round steps, `Step.Holder`, `Step.Status`), the measure starts the first time a spell sees it open: `Steps[assignment seq] = max(now, Floor)`. A step that is closed or assigned anew has another `seq`, so its measure is new (`R4.AC5`). The report is due at `start + stall`, once per step and spell (`R4.AC6`, `R4.AC10`), and says `free for <whole minutes since start> min, holds <scope> <step> since <local HH:MM of the assignment>` (`R4.AC3`).
- **Blocked** is due when the agent is blocked with a change number other than `Blocked` (`R4.AC1`, `R4.AC6`). **Gone** is due for a place not in `Gone`; an observation in its own pane clears `Gone` (`R4.AC2`, `R4.AC13`). Neither is due in a wait of the assistant (`R5.AC6`), which still observes, to keep the spells.
- **The orchestrator with no wait** (the assistant only). The probe takes the orchestrator's `Lock` without waiting (a busy lock skips this probe) and calls `Running`. Free in a spell and not running sets `NoWait` the first time; running clears it. Due at `NoWait + stall`, once per spell (`R5.AC2`, `R5.AC4`).
- **A question** (the assistant only): open, blocking, not in `Questions`, due at `max(asked, Floor) + question-age` (`R5.AC3`, `R5.AC4`).
- **A held round.** While `State.Status` is `held`, no stall, no-wait or question report is due; blocked and gone still are (`R5.AC7`). The restart is decided from the log, not from what a wait saw (review finding 0.33): after each fold, `Log` takes the `seq` of the last `round.resume` of the log; when it is greater than `Resumed` and the round is open, it sets `Resumed` to it, `Floor = now`, and every measure of a spell (`Steps`, `NoWait`) to `now` (`R5.AC8`). So a hold and a resume written with no wait of the actor between them, the assistant's usual case, restart the measures at the first wait that reads the resume. A first wait with an empty watch state and an old `round.resume` in the log also sets `Floor` to its start: it has no measure to keep, and a question asked before is then measured from that start, later and never earlier.

`Due` also returns the earliest future deadline, which the loop waits for with `After`.

### Herdr

`herdr.CLI` gets a field `Path`, the executable it runs. `Main` sets it once, when it builds `Env`, to what `exec.LookPath("herdr")` gives, so a change of `PATH` while a wait runs does not change the program that its later calls start (review finding 0.40). An empty `Path` keeps the behaviour of `factory-commands`: the name `herdr` looked up at each call. A `Path` that names no executable is *Herdr not installed* (`R10.AC4`). `herdr.Client` gets two methods; `herdr.CLI` runs them with `exec.CommandContext`:

```go
type Agent struct{ Name, Pane, Status string; Change int64 }
var ErrNotFound = errors.New("herdr: agent not found")
AgentGet(ctx context.Context, name string) (Agent, error)                 // herdr agent get <name>
AgentWait(ctx context.Context, name string, until []string, timeout time.Duration) (Agent, error) // herdr agent wait <name> --until s... --timeout <ms>
```

They read `result.agent` with `name`, `pane_id`, `agent_status` and `state_change_seq`, and `error.code` `agent_not_found` as `ErrNotFound` (`C3`). `herdrtest.Fake` gets a status per agent that the test sets with `Set(name, status, change, pane)`, `NotFound(name)` and `Fail(name)`; its `AgentWait` returns `ErrNotFound` at once for an agent set with `NotFound`, also when `NotFound` is set while the call waits, as Herdr 0.9.3 does when it does not know the name (review finding 0.32); otherwise it returns when the status is one of `until`, or when its context ends, and ignores the timeout. It records each call, and `Waiting(name)` tells the test when a call of `AgentWait` for that agent has started.

### The prompts of `factory-commands`

`prompt.go` sends a prompt to an agent `to` for the events of the call (`factory-commands` R10.AC1 to R10.AC3) through one function, `deliver(to, seqs, text)`. `seqs` are the events of the call that are for `to` by `wait.For`: one for `assign` and for `answer`; for `approve`, the `approval` and, when the call answered the question that asked for it, its `question.answered`, both for the orchestrator, so the one prompt of `R10.AC3` is a prompt for both (review finding 0.34).

1. `Lock(to, 10 s, Env.After)`, which asks `Env.After` only when the lock is busy. It makes `state/cursors/` when it is missing (`R7.AC8`).
2. With the lock: `Running(to)`; a running wait means no prompt: the wait returns for the event (`R7.AC3`). Otherwise the prompt, as `factory-commands` sends it, with its limit of 10 seconds; when Herdr accepts it, `AddPrompted` of each of `seqs` (`R7.AC5`). `Unlock` (`R7.AC6`, `R7.AC4`).
3. When the lock cannot be taken, in 10 seconds or for an error of the folder or of the lock file: the prompt is sent all the same; when Herdr accepts it, the record is appended without the lock; a warning names the lock file, and also the record file when the record could not be written (`R7.AC9`).

**Review finding 0.28 (settled here, STATUS q.23).** When `state/cursors` cannot hold files (the check's case of a plain file), the record of `R7.AC5` cannot be written. `R7.AC9` is then read as "write the record when it can": the warning names both files, the event stays new for the agent, and its next wait shows it again. The agent gets the event twice, by the prompt and by the wait, and never zero times. The proof of `R7.AC9` asserts, in that case, that the warning names the record and that no record exists.

The cursor lock of the addressee is held while Herdr is asked to deliver, up to the 10 seconds of `factory-commands`. A wait or an inbox of that agent that prints in that time waits for it.

## Options Considered

- **A running wait known by a `flock` that it holds (chosen), or a pid file checked with `kill(pid, 0)` (rejected).** The kernel releases a `flock` at any death of its holder, `SIGKILL` included (`R7.AC2`), and a pid can be reused by another process. The pid is still written in the file, for the message of `R7.AC1`.
- **The agents watched by one `herdr agent wait` per agent (chosen, design §8 of the round), `herdr agent list` asked again and again (rejected), or Herdr's socket subscriptions (rejected).** Asking again is the polling that `NFR2` excludes; the socket is private (`C3`).
- **The log checked by a `stat` every 200 milliseconds (chosen, design §11 of the round), or `inotify` and `kqueue` (rejected).** These are outside the standard library through `syscall`, one per system, and a `stat` of one file five times a second costs nothing.
- **The deadlines of the reports on the wait's clock (chosen), or the `--timeout` of `herdr agent wait` (rejected).** A test cannot drive Herdr's clock, and a timeout that expires is one more call per agent (`R4.AC8`).
- **A record of delivered prompts (chosen), or moving the cursor at a prompt (rejected).** The cursor is one number: moving it past a prompted event would also move it past earlier events that the agent has not seen.
- **The rules as a value driven by observations (chosen), or written inside the loop (rejected).** As a value, the rules of R4 and R5 are proven with lists of observations and times, and the loop only feeds them.
- **Routing `step.done` of `verify` to `assistant` in `internal/wait/events.go#concerns` (chosen) vs routing all round-step `step.done` events to `assistant` (rejected) or keeping `verify` orchestrator-only (rejected).** `integration` and `test` close back to the orchestrator while other delivery steps or fixes may remain; only `verify` directly hands back to the assistant for final preflight/push/PR un-draft. Keeping `verify` orchestrator-only would preserve the exact hand-back gap that delayed `wf-r8` delivery by 19 minutes.

## Simplicity And Elegance Review

- One lock per actor serializes everything that touches its cursor: the print of a wait, an inbox, a prompt, the mark of a running wait. No second lock, so no order of locks to respect: the log's lock is never taken by a reader, and `factory-commands` prompts after it has released the log's lock (`factory-commands` R10.AC5).
- The rules of R4 and R5 are one value with three methods; the loop has no rule of its own.
- No new process: a wait is a command that ends. The only goroutines wait on Herdr, and the wait waits for them before it exits.
- A wait of an agent other than the orchestrator and the assistant starts no goroutine and asks Herdr nothing.
- The prompting code of `factory-commands` changes in one function.

## Failure Modes And Tradeoffs

- **A wait killed with `SIGKILL`** leaves its `herdr agent wait` children running. Each ends by itself at its `--timeout`, the limit of the wait plus 60 seconds. Its cursor is unchanged, so the events are shown by the next wait (`R1.AC4`), and its mark is released by the kernel (`R7.AC2`).
- **Herdr restarts** and numbers its changes from the start again. An agent that is free at a change number that a spell took in before the restart keeps that spell, and its stall report can come early. Accepted: rare, and one report.
- **A pane closed while `herdr agent wait` waits on its agent** (a premise not confirmed on Herdr; review finding 0.39). If Herdr answers with an error, the one `AgentGet` of step 3 tells it: `agent_not_found` is *gone, nowhere*, reported in this wait. If Herdr keeps waiting, this wait does not see it, and the next wait's `AgentGet` reports the agent gone at its start (`R4.AC2`, `R4.AC13`). The fake answers as in the first case; the second case is proven by the start of a wait (the first check of `R4.AC13`). Confirming it on Herdr needs a pane opened by the test in the operator's Herdr session, which the plan does not allow without the operator.
- **Herdr hangs on the first reading of an agent.** After 10 seconds that agent is `not asked` in the line of the statuses (`R6.AC3`), and the wait goes on with the others.
- **A watch state that does not decode** is replaced by an empty one, with a warning (`R4.AC12`); a blocked or gone agent is then reported once more.
- **A prompt holds the addressee's cursor lock** for up to 10 seconds. A wait or an inbox of that agent waits as long.
- **A held lock at a prompt** (a wait whose output is not read, a test) delays the prompt by 10 seconds, then sends it without the lock (`R7.AC9`): if a wait of that agent runs, it prints the event too. A duplicate, never a loss.
- **A record that cannot be written** (review finding 0.28) leaves the event new: the next wait prints it although the prompt delivered it.
- **The free spell between two waits** cannot tell a turn from a `done` to `idle` that no wait saw, so it starts a new spell, and the report comes later, never earlier (assumption of the requirements).
- **A background command of a holder** keeps it free in Herdr: a verify that waits for its lock longer than the stall limit gives one report per spell. Accepted in the requirements.
- **The time of the line of an event** is the zone of the machine from `view.MachineZone()`, not `TZ` nor the clock's location; a test fixes its own through `Env.Zone`. That the default ignores `TZ` can only be seen in a process that started with a `TZ` other than the machine's: Go loads `time.Local` once per process, from `TZ` when it is set and from `/etc/localtime` otherwise, so in a test process without `TZ` an implementation on `time.Local` gives the same hour as `MachineZone()`, and a `t.Setenv("TZ", …)` inside the test changes nothing (review finding 0.53). So the check of `R9.AC1` with the default zone runs the built binary in a child (Verification Plan). A machine whose `/etc/localtime` is missing or does not parse shows UTC, as the views of `board-views` do.
- **`flock` over NFS** is not reliable; the factory folder is local, as in `event-log`.
- **Both the orchestrator and the assistant wake on `step.done` of `verify`.** Accepted: the orchestrator learns that its worker is free and the round step closed, while the assistant wakes directly for post-verify delivery without waiting for an extra blocking question. `step.blocked` and `step.paused` of `verify` continue to wake only the orchestrator, which handles worker blocks and handovers.

## Verification Plan

Every criterion is proven by a Go test named `TestWait_R<n>_AC<m>_<What>`, so its line `--- PASS: TestWait_R<n>_AC<m>_…` cannot come from a test of `event-log` (`TestEventLog_…` since its revision at `7b4f921`) or of `factory-commands` (`TestCommands_…`). The proofs run `go test -count=1 -run '^TestWait_R<n>_AC<m>_' -v ./internal/<package>`. The expected values are written into the tests by hand: event lines, report lines, cursor bytes, exit codes, the calls the fake Herdr records. No test computes an expected value with `internal/wait` or `internal/cursors`.

- **`internal/cli`, in the test's process**, for the commands: the harness of `factory-commands` (`run(t, pane, args...)`, `t.TempDir()`, `PATH` without `herdr`), extended by one function, `runWith(t, opts runOpts, pane, args...)`, of which `run` is the case with no option. `runOpts.HerdrPath` gives `Env.Herdr` the real `herdr.CLI` with that `Path`: the `herdr` script of a test folder, or a path that names nothing for a missing Herdr. It changes no `PATH`, so a `run` that the test makes while a wait of `runWith` runs, with or without the option, does not change what that wait starts (review findings 0.37, 0.40). It serves the in-process proofs of `R6.AC1` and `R10.AC4`; otherwise each call has `Env.Now` and `Env.After` from `clocktest.Clock`, `Env.Herdr` a `herdrtest.Fake`, and `Env.Signals` a channel of the test. Earlier events are written through `eventlog.Append`, as in the other features. A running wait is `run` in a goroutine; the test synchronizes with `Clock.BlockUntil(n)` (the wait is waiting on its timers) and `Fake.Waiting(name)` (it is waiting on Herdr) before it advances the clock or changes a status. No test sleeps (`NFR5`).
- **`internal/wait`**, pure: `For`, `Lines` and `Watch` with event lists, observations and times written in the test.
- **`internal/cursors`**: files in `t.TempDir()`; the hooks of `Lock`; `SetCursor` over a greater cursor.
- **`internal/herdr`**: contract tests as in `factory-commands`: a `herdr` shell script on `PATH` that records its arguments and prints the JSON of Herdr 0.9.3 for `agent get` and `agent wait`, and the error of `agent_not_found` (`C3`).
- **The built binary**, for what only a process shows: `go build -o <tmp>/bin/factory ./cmd/factory`, run with a `herdr` script on `PATH`. The script names every program it runs by an absolute path: the test resolves `sh`, `sleep` and `cat` with `exec.LookPath` once, before any `run` changes `PATH`, as the harness of `factory-commands` does for `git`, and writes those paths into the script (the `#!` line included). So the script works under the `PATH` that `run` gives the wait's children, a folder that holds only `git`, and under the `PATH` of the built binary, whatever other folders it holds besides the script's (review finding 0.43). The script's behaviour is stated per call (review finding 0.35): `agent get <name>` prints at once the JSON recorded from Herdr 0.9.3 for that agent; `agent wait …` appends its process id to a file of the test and then `exec sleep 600`, so the sleep is the process whose id is recorded; `agent prompt …` appends its arguments to a file of the test and prints the recorded success; `agent list` prints the recorded list. Every test kills the recorded pids at its cleanup, since `R7.AC2` leaves the children of a killed wait by design. It proves the hour of an event's line in the default zone (`R9.AC1`, review finding 0.53): `factory inbox` of an actor of the fixture, on a log whose new event is that `step.done`, run with `TZ` set to the first of `Asia/Tokyo` and `America/New_York` whose offset at `at` differs from that of `view.MachineZone()` in the test; the line must show the `HH:MM` of `at` in `view.MachineZone()`. Its positive control: the test binary run as a child with the same `TZ` and a helper selected by an environment variable prints the offset of `time.Local` at `at`, which must differ from `MachineZone()`'s; so an implementation on `time.Local`, or on the location of `time.Now()`, which is `time.Local` there, would print another hour. It proves the end of the Herdr processes on `SIGTERM` (`R6.AC1`), the exit statuses of the signals (`R6.AC4`), the release of the running mark on `SIGKILL` (`R7.AC2`), and the run in the background (`R3.AC7`). The test waits for the pid files with a bounded loop of at most 5 seconds, and a process that has ended is one for which `kill(pid, 0)` gives `ESRCH`.

**A positive control before every oracle of a process's end** (review finding 0.43, third-round answer). An oracle `ESRCH` is true of a process that never ran, or that died before the step under test, as much as of one the wait ended. So each proof of a process's end first asserts, before it ends the wait, that the process it will judge is alive and is the process it should be. For `R6.AC1` (in process and built binary): the test waits, bounded at 5 seconds and checking again until it holds, until one pid is recorded for each watched agent and each recorded pid runs `sleep`: `ps -o comm= -p <pid>` prints a name whose last element is `sleep`, with `ps` resolved by an absolute path like `sh`. A `kill(pid, 0)` alone is not enough: the `sh` of a script whose `exec` fails has written its pid and lives an instant, then stays a zombie until it is reaped, so that check passes or fails by timing (review finding 0.45). Only then the test writes the event, lets the limit pass, sends `SIGTERM`, or writes an invalid line to the log, and expects `ESRCH` for every recorded pid after the wait has returned. A script that cannot reach its sleep, or a `herdr.CLI` that ignores `Path` and finds no `herdr` on the `PATH` of `run`, fails the control, not the oracle. For `R7.AC2`: before `SIGKILL`, the recorded pids are alive and a wait of the same actor in process is refused, so the mark was held; after it, a new wait is not refused. For `R7.AC7` the control runs in process, since only there the test can know that the wait has reached its `Lock` of step 2 (review finding 0.48, third-round answer: a binary that is alive is not yet blocked in its `Lock`, so a probe made then passes the mark-before-lock order too). The test holds `<a>.lock`, starts a wait with `run` in a goroutine with `Env.LockHooks.BeforeLock` set, and waits, bounded at 5 seconds, for `BeforeLock` with the actor: the wait is about to block in its step-2 `Lock`. Only then it opens `<a>.wait` itself, creating it when missing, and tries `flock(LOCK_EX|LOCK_NB)`: expected free, so the wait did not mark itself before it held the lock. A wait that took the mark first holds it at that moment, every time; two opens in one process conflict as two processes do. The test then releases its probe and `<a>.lock`, and ends the wait through `Env.Signals`. The part with the built binary (killed by `SIGKILL` before the release, then an answer and a new wait) stays, for the prompt and the new wait. It does not rely on `/proc/locks`, which only Linux has.
- **The end-to-end proof** of the feature is the built binary in a factory folder of the test, with the `herdr` script on `PATH`: the orchestrator's `factory wait` runs in the background with standard input closed and standard output to a file; `factory answer` of a question that the orchestrator asked, run through the binary from no pane, sends no prompt (the script records none); the wait ends with exit 0 and its file holds the answer's line; then `factory inbox` of the orchestrator prints `nothing new`. It is a Go test, `TestWait_EndToEnd_Orchestrator`, in `internal/cli`, and waits for the wait's end with a bounded loop of at most 5 seconds.
- **Revision `final-verify-step` proofs and dependency on item W (`internal/cli/wait_test.go`):**
  - `R2.AC1`, `R2.AC2`, `R9.AC1`, and `R9.AC3` are proven in `internal/wait/events_test.go` (pure unit tests of `For`, `Lines`, `Scope`, `ShowLine`) and synchronously via `f.ok` in `internal/cli/inbox_test.go`; none of these proofs uses the goroutine/clock helpers of `internal/cli/wait_test.go`.
  - **`R3.AC2` (`TestWait_R3_AC2_AssistantWakesOnVerifyDone`)** in `internal/cli/wait_test.go` is the one proof of this revision that uses the `internal/cli/wait_test.go` helpers (`waiting`, `f.start`, `f.launch`, `until`, `r.ticked`, `r.result`, `w.clock.Advance`): it starts an assistant wait (`f.start(noPane)`), appends `item.assigned` and `step.done` of `verify` by `wf-implementer`, advances the clock by `tick` (200 ms), and asserts exit 0 with the `step.done verify` line and `factory show --step verify`. Because item **W** (`factory-wait`, reproduction in progress) may modify those helpers in `internal/cli/wait_test.go` or revise `factory-wait`, W's branch is merged into F's worktree (`git merge --no-ff`) before F writes the task-plan proof touching `internal/cli/wait_test.go`, and F's implementation starts only after W is integrated (`PLAN.md`, Queue row 3 and Dependent items).

### Testability Matrix

Review of the drafted design. Go 1.22 (the `go` line of `event-log` C2; toolchain Go 1.26), standard `testing` only: no `testing/synctest`, so the clock is passed in. Footprint for revision `final-verify-step`: `internal/wait/events.go` (`concerns`, `For`, `Scope`, `ShowLine`, `Lines`), `internal/wait/watch.go` (`Watch.Due`, read-only), `internal/wait/run.go` (read-only), `internal/wait/events_test.go`, `internal/cli/inbox_test.go`, and `internal/cli/wait_test.go` (`TestWait_R3_AC2_` using the helpers shared with item W). Every modified symbol (`concerns`) is already exercised by `internal/wait/events_test.go` and `internal/cli/inbox_test.go`, so no separate characterization proof is needed.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | inbox on a log of 9 events, 4 and 7 for the actor | stdout; bytes of `state/cursors/<a>` | stated: events 4, 7; `9\n` | example | inner loop | none |
| `R1.AC2` | first inbox, no `state/cursors/` | exit; the folder and file | stated | example | inner loop | none |
| `R1.AC3` | three inboxes around one append | stdout of each | stated | example | inner loop | none |
| `R1.AC4` | running wait, signal on `Env.Signals`; then an append and an inbox | cursor bytes; inbox stdout | invariant: bytes equal; stated event | example | inner loop | signals: seam `Env.Signals` |
| `R1.AC5` | running wait; append; inbox before the clock advances | inbox stdout; wait stdout at limit | stated: inbox has it, wait prints `nothing new after 60 s` | example | inner loop | clock: `clocktest.Clock` |
| `R1.AC6` | cursor `abc`; cursor `40` on last seq 12 | exit, stderr, cursor bytes | stated | example | inner loop | none |
| `R1.AC7` | `SetCursor(10)` over a cursor of 12 | cursor bytes | stated: `12\n` | example | inner loop | oracle: the check's scenario cannot lower a cursor in this design (the print reads the log again under the lock); the proof drives the writer directly |
| `R1.AC8` | test holds `<a>.lock`; inbox and a wait with an event; then release; then a running wait with nothing to print | `BeforeLock`/`AfterLock` hooks; stdout; a non-blocking `flock` of the test | stated | example | inner loop | blocking inside `flock` invisible: hooks of `cursors.Lock` |
| `R1.AC9` | inbox with cursor 3 on 9 events | first line of stdout | stated: `events #4..#9` | example | inner loop | none |
| `R2.AC1` | log with one event of every type (including `step.done` of `integration`, `test`, `verify`, and `step.blocked`/`step.paused` of `verify`), several actors; `wait.For` and `inbox` from four callers (`internal/wait/events.go#concerns`) | `seq` values printed | stated per caller from the table by hand: `assistant` receives `question.asked`, `merge.requested` and `step.done` of `verify`, and neither `step.done` of `integration`/`test` nor `step.blocked`/`step.paused` of `verify` | example | inner loop | none |
| `R2.AC2` | own `item.assigned`; own `question.answered`; `step.done` of `verify` written by `assistant` (`internal/wait/events.go#For`) | stdout of the writer's inbox / `wait.For` result | stated: absent | example | inner loop | none |
| `R3.AC1` | wait with two new events, three agents; assistant from a pane without a row | stdout, exit; fake calls | stated: 3 `AgentGet`, 0 `AgentWait`, plus `agent list` for the pane | example | inner loop | Herdr: `herdrtest.Fake` |
| `R3.AC2` | running orchestrator wait with `step.done` of `A`; running assistant wait (`f.start(noPane)`) with `step.done` of `verify` by `wf-implementer`, advance 200 ms (`internal/wait/events.go#concerns`, `internal/cli/wait_test.go` helpers shared with W) | the wait's return, stdout, exit | stated: exit 0, `step.done verify` event line and `factory show --step verify` | example | inner loop | clock: `clocktest.Clock`; proof uses `wait_test.go` helpers shared with item W (W merged first) |
| `R3.AC3` | running wait; `note`, `signal`; advance 10 min, then to the limit | not returned; then stdout | stated | example | inner loop | clock |
| `R3.AC4` | `--limit 60`; advance 59.8 s, then 0.2 s | return, stdout, exit | stated: `nothing new after 60 s` | example | inner loop | clock |
| `R3.AC5` | no option to 3599 s and 3600 s; `--limit 86400`; four bad values | return; exits | stated | example | inner loop | clock |
| `R3.AC6` | log ending with 30 cut bytes of an event; then the line completed | return or not; stdout | stated | example | inner loop | none |
| `R3.AC7` | built binary with two new events, stdin closed and stdout a file; then stdin an open pipe and stdout a pipe | the two outputs | differential: equal bytes; the second returned, so it read no stdin | end-to-end: only a process has a closed stdin | inner loop (a `go build` of seconds) | terminal: no pty in the standard library; the code reads no terminal state, the unseen part |
| `R4.AC1` | fake `wf-spec` working, then blocked | stdout, exit | stated report | example | inner loop | Herdr: fake |
| `R4.AC2` | fake `agent_not_found`; fake pane other than the row | stdout | stated report | example | inner loop | Herdr: fake |
| `R4.AC3` | `design` of A assigned at 19:41Z, `Env.Zone` UTC+01:00, `wf-spec` idle; advance 19:59.8, then to 20 min | return; stdout | stated report, `since 20:41` | example | inner loop | clock, Herdr |
| `R4.AC4` | free agent with no step; free holder after `step.blocked` | stdout at limit | stated: no report | example | inner loop | none |
| `R4.AC5` | idle 15 min, working 1 min, idle | time of the report | stated: 20 min after the second idle | example on `Watch` and one through `cli` | inner loop | none |
| `R4.AC6` | blocked at 410 twice, at 412; stall at 300, third wait at 300 | reports of each wait | stated | example | inner loop | none |
| `R4.AC7` | `--stall 2`; `--stall 0`, `1441`; `--stall 3` from a spec agent | report time; exits | stated | example | inner loop | none |
| `R4.AC8` | three agents working for 3600 s | fake calls | stated: 3 `AgentGet`, 3 `AgentWait`, no `agent list` | example | inner loop | none |
| `R4.AC9` | first wait 20:50–20:53, second wait at 300 and at 302 | report times | stated: 21:10; 21:13 | example | inner loop | none |
| `R4.AC10` | `wf-spec2` holds B and C, idle 20 min | stdout | stated: two reports | example | inner loop | none |
| `R4.AC11` | idle 15, unknown 10, idle | report time; none while unknown | stated | example | inner loop | none |
| `R4.AC12` | `<a>.watch` holding `{{` | stderr warning; report; the file after | stated; next wait reads it with no warning | example | inner loop | none |
| `R4.AC13` | `agent_not_found` twice; found; again; `NotFound` set during a running `AgentWait`; pane `w1:p9` at 500, 503, then `w1:p10` | reports per wait; fake calls about the agent | stated; at most one `AgentGet` and one `AgentWait` per wait for a not-found agent | example | inner loop | none |
| `R4.AC14` | done 300 → idle 301 inside one wait; then a new wait at 301 | report time; second wait | stated | example | inner loop | none |
| `R4.AC15` | idle 300 → done 302 inside one wait | report time | stated: 20 min after done | example | inner loop | none |
| `R5.AC1` | assistant, same fixture as `R4.AC3` | report at 45 min, not before | stated | example | inner loop | none |
| `R5.AC2` | orchestrator idle, no wait; then with a wait of it running in another goroutine | report or none | stated | example | inner loop | none |
| `R5.AC3` | blocking question at 20:00; a non-blocking one | report at 20:30; none | stated | example | inner loop | none |
| `R5.AC4` | second waits after a question report and a no-wait report | stdout at limit | stated: no report | example | inner loop | none |
| `R5.AC5` | `--stall 3 --question-age 10`; four bad calls | report times; exits | stated | example | inner loop | none |
| `R5.AC6` | `wf-spec` blocked, assistant's wait | stdout at limit | stated: no report | example | inner loop | none |
| `R5.AC7` | `round.hold`, stall and question of 60 min; then blocked | reports | stated | example | inner loop | none |
| `R5.AC8` | a wait that measured `wf-spec` and saw question 4; then `round.hold` and `round.resume` 60 min apart with no wait between; next wait | report times | stated: 20 and 30 min after the next wait started, not before | example | inner loop | none |
| `R6.AC1` | in-process waits (`runWith`, `HerdrPath` the script, with absolute paths inside) ending for an event, at the limit, and by the refusal of an invalid line written to the log; built binary sent `SIGTERM` | before the end, `ps -o comm=` of each recorded pid; after it, `kill(pid, 0)` | stated: before, one pid per watched agent that runs `sleep` (positive control); after, `ESRCH` for all | example and end-to-end | inner loop | real children: the pid script, a platform control |
| `R6.AC2` | `step.done` with `wf-reviewer` just blocked; assistant with `question.asked` and question 4 at 31 min | stdout; second wait | stated | example | inner loop | none |
| `R6.AC3` | working, idle, unknown, failing agent | the status line | stated | example | inner loop | none |
| `R6.AC4` | built binary sent `SIGTERM`, another `SIGINT`; in process, the two signals on `Env.Signals` | exit statuses | stated: 143, 130 | example and end-to-end | inner loop | signals: seam `Env.Signals`; the real delivery needs a process |
| `R7.AC1` | second wait while one runs | exit, stderr; the first returns for the next event | stated: 1, pid, `kill <pid>` | example | inner loop | none |
| `R7.AC2` | built binary wait killed with `SIGKILL`, then a wait in process | before the kill: recorded pids alive and a wait in process refused (positive control); after: exit of the new wait | stated: not refused after the kill | end-to-end: only a killed process releases a `flock` by death | inner loop | none |
| `R7.AC3` | running wait; `factory answer` | fake prompts; the wait's stdout | stated: none; the answer printed | example | inner loop | none |
| `R7.AC4` | after a wait at its limit; after a wait killed (built binary) | fake prompts | stated: one each | example and end-to-end | inner loop | none |
| `R7.AC5` | answer with no wait; next wait; with a fake that refuses the prompt; `ask --approval` and `approve` with no wait, then a wait of the orchestrator | the next wait's return | stated: no return for the answer, nor for the `approval` and its `question.answered` | example | inner loop | none |
| `R7.AC6` | test holds `<a>.lock`; `factory answer` in a goroutine; release | fake prompts before and after; a wait started then | stated | example | inner loop | lock and clock |
| `R7.AC7` | in `internal/cursors`: every method of `Locked` after `Unlock` (`ErrUnlocked`, `<a>.wait` free); in process: wait started while the test holds the lock, `BeforeLock` awaited; built binary: wait killed before the release; answer; new wait | in process: `<a>.wait` free to a non-blocking `flock` after `BeforeLock` (positive control); built binary: fake prompt; exit | stated | example and end-to-end | inner loop | that the wait reached its `Lock` is invisible from outside: the `BeforeLock` hook |
| `R7.AC8` | `assign` with no `state/cursors/` | fake prompt; the folder and record | stated | example | inner loop | none |
| `R7.AC9` | lock held, clock advanced 10 s; `state/cursors` a plain file | fake prompt, exit, stderr, record | stated: prompt, 0, warning names the lock file, and the record file with no record in the second case (0.28) | example | inner loop | clock |
| `R8.AC1` | inbox with three new events | stdout, exit, before any advance | stated | example | inner loop | none |
| `R8.AC2` | second inbox | stdout | stated: `nothing new` | example | inner loop | none |
| `R8.AC3` | blocked agent, old question; orchestrator and assistant from a pane without a row | stdout; fake calls | stated: only `agent list` for the pane | example | inner loop | none |
| `R8.AC4` | `--since 3` after a wait; `-1`, `x` | stdout; cursor and watch bytes; exits | stated; invariant: bytes equal | example | inner loop | none |
| `R9.AC1` | `step.done` at 19:41:05Z, `Env.Zone` UTC+01:00; `step.done` of `test`; `step.done` of `verify` with commit `66fed9d…`; the built binary's `factory inbox` in a child whose `TZ` has an offset at `at` other than `MachineZone()`'s (`internal/wait/events.go#Lines`) | the line | stated: `20:41`, `verify verify walden-factory=66fed9d`; in the child, the `HH:MM` of `at` in `view.MachineZone()`, after a positive control that `time.Local` of a child with that `TZ` is at another offset | example on `Lines`, one through `cli`, and one built binary | inner loop | zone: `Env.Zone`; `time.Local` follows only the `TZ` a process starts with: a child |
| `R9.AC2` | text with an empty first line and a line of 300 characters; empty text | lines under | stated | example | inner loop | none |
| `R9.AC3` | events of B, A, B, `test`, `verify`, a `decision` (`internal/wait/events.go#ShowLine`) | the show line | stated: `factory show B; factory show A; factory show --step test; factory show --step verify` | example | inner loop | none |
| `R9.AC4` | wait ending with one event and one report | order of the lines | stated | example | inner loop | none |
| `R10.AC1` | line 3 `{"seq": 3}`: inbox; running wait whose log gets it | exit, stderr, cursor bytes | stated | example | inner loop | none |
| `R10.AC2` | pane where the fake names `wf4-reviewer` | exit, stderr; no cursor | stated | example | inner loop | none |
| `R10.AC3` | no `state/` | exit, stderr; no file | stated | example | inner loop | none |
| `R10.AC4` | no Herdr (`runWith`, `HerdrPath` naming nothing); fake failing for `wf-spec` | stderr; return on an event; report of `wf-reviewer` | stated | example | inner loop | none |
| `R10.AC5` | `--help`, `--limitt 5`, `extra` | exit, stdout, stderr; no cursor | stated | example | inner loop | none |

- `R1.AC4`, `R6.AC4`: a signal cannot be sent to the test's own process without stopping it. Change: `Env.Signals <-chan os.Signal`, nil in production (`signal.Notify` in `wait`), a channel of the test in process (Architecture, "`factory wait`", step 6). Accepted. The real delivery is proven once by the built binary.
- `R1.AC5`, `R3.AC2`–`R3.AC5`, R4, R5, `R7.AC6`, `R7.AC9`: every limit and deadline is on the clock, which `event-log` and `factory-commands` pass in as `Env.Now` and `Env.After`, but the tests need to advance it and know when the wait waits on it. Change: `internal/clocktest.Clock` with `Advance` and `BlockUntil` (Architecture). Accepted.
- R4, R5, `R6.AC3`, `R10.AC4`: Herdr is an outside program. Change: `AgentGet` and `AgentWait` in `herdr.Client`, and the matching `herdrtest.Fake` with `Set`, `NotFound`, `Fail` and `Waiting` (Architecture, "Herdr"). Accepted.
- `R1.AC7`: the check's scenario cannot fail in this design, since the print reads the log again under the lock and so never writes a seq below one an inbox wrote (review finding 0.6 asked for a proof that can fail). Change: none; the proof calls `Locked.SetCursor(10)` over a cursor of 12. Accepted.
- `R9.AC1` with the default zone: `time.Local` follows only the `TZ` a process starts with, so no in-process check tells `MachineZone()` from `time.Local` on a test run without `TZ` (review finding 0.53). Platform control: the built binary in a child with a `TZ` whose offset at `at` differs from `MachineZone()`'s, and a child of the test binary with the same `TZ` that shows `time.Local` at another offset, as the positive control. Accepted.
- `R4.AC3`, `R9.AC1`: no path for the zone into `wait.Run` (review finding 0.54). Change: `Deps.Zone`, and `wait.ReportLine` with a zone. Accepted.
- `R1.AC8`: that a call waits inside `flock` cannot be seen without timing. Change: hooks `BeforeLock` and `AfterLock` of `cursors.Store`, as `event-log` does, set from `Env.LockHooks` (review finding 0.48); the proof waits for `BeforeLock` and checks that `AfterLock` has not run within a bounded 200 ms. Accepted.
- `R3.AC7`: whether a run needs a terminal. Platform control: the built binary with stdin closed and stdout a file, against a run with pipes; no pseudo-terminal is opened, because the code reads no terminal state. Accepted, with the unseen part named in the row.
- `R6.AC1`, `R7.AC2`, `R7.AC7`: process death and real children. Platform control: the built binary and a `herdr` script that records the pid of the sleep it `exec`s, with `cmd.WaitDelay` in `herdr.CLI` (review finding 0.35). Accepted.
- `R6.AC1`, `R7.AC2`, `R7.AC7`: an oracle `ESRCH` also holds for a process that never ran (review finding 0.43). Change: absolute program paths in the script, and a positive control ahead of every oracle of a process's end: for `R6.AC1`, each recorded pid runs `sleep`, checked again until it holds (0.45); for `R7.AC7`, `<a>.wait` free once the in-process wait's `BeforeLock` has run (0.46, 0.48) (Verification Plan, "A positive control before every oracle of a process's end"). Accepted.
- `R6.AC1` by a refusal: no row saw the children after a refusal in the loop (review finding 0.47). Change: step 4's refusal goes through step 6; row `R6.AC1` adds a wait whose log gets an invalid line. Accepted.
- `R6.AC1`, `R10.AC4` in process: B's harness gives only fakes. Change: `runWith` with `runOpts.HerdrPath`, and the field `Path` of `herdr.CLI`, resolved once (Verification Plan; Architecture, "Herdr"; Shared files). Accepted.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `internal/cursors`: the cursor file, `SetCursor`, `Lock` with its hooks; the print of `wait.Run` and of `inbox`; tests `TestWait_R1_*` |
| `R2` | `wait.For` and `concerns` in `internal/wait/events.go` (including `step.done` of round step `verify` for `assistant`); tests on a log with every type |
| `R3` | `wait.Run`: the start, the check of the log every 200 ms (waking `assistant` on `step.done` of `verify` in `R3.AC2`), the limit; the built binary for `R3.AC7` |
| `R4` | `wait.Watch` (`Observe`, `Due`, `Made`) and the goroutines of the agents; `herdrtest.Fake`; `clocktest.Clock` |
| `R5` | `wait.Watch` for the assistant: stall of 45 min, the orchestrator's mark probed under its lock, the questions, the held round |
| `R6` | the end of `wait.Run`: the context cancelled and the goroutines awaited; the reports due at the print; the status line; `Env.Signals` and the built binary |
| `R7` | `<a>.wait` and its `flock`; `deliver` in `prompt.go` under `<a>.lock`; `<a>.prompted`; tests in process and with the built binary |
| `R8` | `internal/cli/inbox.go`, with `--since` |
| `R9` | `wait.Lines` and the order of the print |
| `R10` | `resolveActor` of `factory-commands`, the checks of `state/`, the refusal of `eventlog.Read`, the warning of a missing or failing Herdr, the rule of `event-log` R10 |
| `NFR1` | `wait.For` returns only the events of the table and not the delivered ones; the loop ends only for the print of step 5 |
| `NFR2` | one `AgentGet` then `AgentWait` calls without a limit; a `stat` every 200 ms; `R4.AC8` counts the calls |
| `NFR3` | the cursor and the records under `<a>.lock`; `SetCursor` never lowers; the range line and `--since` |
| `NFR4` | `internal/wait` and `internal/cli/wait.go` write only through `cursors.Store`; the proofs compare the log before and after |
| `NFR5` | `clocktest.Clock`, `herdrtest.Fake`, `Env.Signals`; the only bounded waits are 200 ms in `R1.AC8` and the pid files of the built binary |
| `C1` | `eventlog.Read`, `board.Fold`, `board.State`; the rule of `cli.Main` |
| `C2` | `resolveActor`, `Env.Herdr`, `Env.After`, the closing line, `deliver` in `prompt.go`; merged after `factory-commands` |
| `C3` | `herdr.CLI.AgentGet`, `AgentWait` and the contract tests on the recorded JSON of Herdr 0.9.3 |
| `C4` | no change to `scripts/wait.py`, `state/wait-state.json`, `state/panes.tsv` or `team.tsv` |
| `C5` | the standard library only; `gofmt -l`, `go vet ./...`, `go test ./...`; no binary committed; `syscall.Flock` on Linux and macOS |

### Shared files

- `internal/cli/prompt.go` and `internal/herdr` with `herdrtest` (item B, `factory-commands`): this feature changes the sending of a prompt (`deliver`, under the addressee's cursor lock, with the record and the fallback of `R7.AC6` to `R7.AC9`) and adds `AgentGet` and `AgentWait` to the client and its fake. B is merged first (`C2`).
- `internal/cli/commands.go` and `cli.Env` (item A, then B): this feature adds the rows `wait` and `inbox` and the fields `Signals`, `LockHooks` and `Zone`. A and B are merged first.
- The closing line of a `review.round`: B prints the line that the package of item C (`board-views`) gives; this feature calls the same function, and also `view.MachineZone()` of the same package for the zone of its lines. C is merged before B, as B's design says, and so before this feature.
- `internal/cli/harness_test.go` (item B): this feature adds `runWith` and `runOpts`, and `run` becomes `runWith` with no option, with the same signature and behaviour. B is merged first; B's tests are unchanged.
- `herdr.CLI` (item B): this feature adds the field `Path`; an empty one keeps B's behaviour, which B's contract tests use. B is merged first.
- The proofs of `factory-commands` that record what `Env.After` is asked (its R1.AC7, R10.AC7): `deliver` asks `Env.After` only when the addressee's cursor lock is busy, which those proofs never make it, so they keep their calls.
- `internal/clocktest` is new and this feature's own. If B's design brings a fake clock of its own, the two are merged into one when D's tasks are written.
- **Revision `final-verify-step` (round `wf-r9`, item F) shared files and merge order:**
  - `internal/cli/wait_test.go` (and potentially `.walden/specs/factory-wait/{requirements,design,tasks}.md` or `internal/wait/` if W's reproduction determines the cause is in the wait rather than the test helpers) is shared with **W** (`factory-wait`, worktree `wt/walden-factory/factory-wait`). **W merges first** (`PLAN.md`, Queue row 3 and Dependent items): W's branch is merged into F's worktree (`git merge --no-ff`) before F writes/runs the `R3.AC2` proof using `internal/cli/wait_test.go` helpers, and F's implementation starts after W is integrated.
  - `internal/wait/events.go`, `internal/wait/events_test.go`, and `internal/cli/inbox_test.go`: no overlap with `O`, `S`, `T`, or `R` (and `S` leaves `factory-wait` untouched; F leaves `factory-serve` untouched).
