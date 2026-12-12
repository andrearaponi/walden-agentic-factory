---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-11T21:08:30Z
last_modified: 2026-12-11T21:08:30Z
approved_fingerprint: sha256:dd1609ac762031a21f964e1f391344a95a9f9558cbdd5e4570f2066a46f37b95
source_requirements_approved_at: 2026-12-11T19:27:40Z
source_requirements_fingerprint: sha256:4860e12f51cd00ac9d4d6b1b60ba1618bc0066d22615f454c344b493e70069c3
---

# Feature Design

<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-11 -->

## Architecture

`factory serve` is the single foreground process of a running factory round. It uses the Go standard library only (`go.mod` stays at `go 1.22` with zero `require` directives) and keeps a strictly separable footprint (`NFR7`, `C2`): one new package `internal/serve/` and one new CLI registration file `internal/cli/serve.go`, editing zero existing Go, Python, shell, test, or documentation files. `factory telemetry daemon` and `factory telemetry stop` remain standalone commands so `factory serve` can be omitted without affecting the rest of the runtime.

### Package layout

| File | Responsibility |
| --- | --- |
| `internal/serve/lock.go` | Single-instance locking (`state/serve.lock` via non-blocking `flock`, `state/serve.pid` atomic write and PID-checked removal), `AlreadyRunningError`, `DaemonRunningError`, `ReadServePID`, and `WriteAtomic` (unique temp file + `Sync` + `Close` + `Rename`) (`R1.AC1`–`R1.AC5`, `R2.AC2`, `R5.AC1`) |
| `internal/serve/watch.go` | Pure deterministic watch state machine (`WatchState`, schema `version: 1`): strict JSON decode/validation (`DisallowUnknownFields` + EOF + field checks), free-spell tracking matching `factory-wait`, open merge-request extraction `OpenMerges(events, state)`, `round.resume` floor handling, due-alert evaluation `Due`, deduplication `MarkNotified`, and alert message formatting `AlertMessage` (`R3.AC1`–`R3.AC6`, `R3.AC11`–`R3.AC12`, `R4.AC1`–`R4.AC10`, `R5.AC1`–`R5.AC2`) |
| `internal/serve/run.go` | `Config`, `Deps`, and `Run(ctx, cfg, deps)`: validates `state/`, acquires `state/serve.lock`, checks telemetry enabled/disabled and probes `state/telemetry/daemon.lock`, runs `lifecycle.RunLoop` in its own goroutine when enabled, watches `board/events.jsonl` and `state/panes.tsv` read-only on `LogInterval` (default 200 ms), manages one per-agent Herdr goroutine (`AgentGet` once + `AgentWait` loop) per watched agent with dynamic add/remove and error isolation, delivers alerts via `internal/notify`, persists `state/serve-watch.json`, and coordinates clean `SIGTERM`/`SIGINT` shutdown (`R1`–`R5`, `NFR1`–`NFR7`) |
| `internal/cli/serve.go` | Registers `factory serve` via `command-registration`'s `register(...)` in `init()` with `Roles: []string{assistant}`, `Example: "factory serve"`, `Args: [2]int{0, 0}`, and unset `Order`/`HelpOrder`; validates flags (`--interval`, `--sample-interval`, `--stall`, `--question-age`, `--merge-age`), enforces assistant-only caller permission via `c.caller("serve")`, invokes `serve.Run`, and maps refusal errors to exit status 1 (`R1.AC1`–`R1.AC7`, `R2.AC2`, `C1`, `C2`) |

```
bin/factory serve [--interval 5] [--sample-interval 60] [--stall 45] [--question-age 30] [--merge-age 30]
  │
  ├─ 1. Flag validation (exit 2) + caller check (`c.caller("serve")`, exit 1) + `state/` check (exit 1)
  ├─ 2. Arm `signal.Notify(SIGTERM, SIGINT)` (when `Signals == nil`) BEFORE locking or printing stdout
  ├─ 3. Acquire `state/serve.lock` + write `state/serve.pid` (refuse exit 1 if already held)
  ├─ 4. Check telemetry settings (`telemetry.ReadSettings` + `telemetry.DisabledReason`):
  │       ├─ enabled:  read-only `telemetry.ProbeDaemon` guard (refuse exit 1 if daemon.lock held,
  │       │            releasing serve.pid/serve.lock), then start `lifecycle.RunLoop` goroutine
  │       │            (holds `state/telemetry/daemon.lock` + `daemon.pid`, logs to `daemon.log`)
  │       └─ disabled: skip telemetry completely; never touch `state/telemetry/`
  ├─ 5. Load `state/serve-watch.json` (missing -> empty; corrupt/invalid -> warn stderr + empty)
  ├─ 6. Print `serve: running (pid <N>)` on stdout
  └─ 7. Watch loop goroutine (independent of telemetry HTTP/sample latency):
          ├─ Signal watcher goroutine: immediately calls `cancelRun()` on `SIGTERM`/`SIGINT`
          ├─ `board/events.jsonl` read-only scan (`eventlog.Log.Read` + `board.Fold`, every 200 ms)
          ├─ `state/panes.tsv` read-only reconciliation (`round.Folder.Panes`, every 200 ms):
          │    └─ 1 goroutine per watched agent: `Herdr.AgentGet` once, then `Herdr.AgentWait` loop
          │       (dynamic add spawns goroutine; remove/pane-change cancels agent context & waits for exit)
          ├─ Pure `WatchState.Due` -> exact next deadline timer (no whole-second sleeps)
          ├─ Deliver due alerts via `internal/notify` -> `MarkNotified` -> atomic `serve-watch.json`
          └─ On SIGTERM / SIGINT (`runCtx` canceled):
               wait all agent goroutines (kills Herdr children)
               -> if `telDone != nil`: wait `<-telDone` (finishes in-flight export batch, no final roots,
                  removes `daemon.pid` & unlocks `daemon.lock`)
               -> atomic persist `state/serve-watch.json`
               -> remove `state/serve.pid` & unlock `state/serve.lock` -> exit 0
```

### Boundaries and shared files with other Queue items

- **Depends on M (`command-registration`, merged first):** uses `register(...)` in `internal/cli/commands.go`. Because `serve` leaves `Order` and `HelpOrder` unset (defaulting after ordered commands, sorted alphabetically before `help`) and restricts `Roles` to `[]string{assistant}`, all 0.6.0 golden help files and agent role help outputs remain unchanged without touching `internal/cli/help_test.go` or `internal/cli/register_test.go`.
- **Depends on X (`otel-core-and-exporter`, merged before L):** uses `telemetry.ReadSettings`, `telemetry.DisabledReason`, `telemetry.ProbeDaemon`, and `telemetry.ReadPID` from `internal/telemetry` with zero changes to X.
- **Depends on L (`factory-metrics-and-lifecycle`, merged before V):** calls `lifecycle.RunLoop(ctx, factoryDir, opts)` and checks `lifecycle.ErrDaemonAlreadyRunning` from `internal/telemetry/lifecycle` with zero changes to L.
- **No shared modified files:** no other item in the Queue creates or edits `internal/serve/*` or `internal/cli/serve.go`. Existing `internal/wait`, `internal/notify`, `internal/herdr`, `internal/eventlog`, `internal/board`, `internal/round`, and `internal/cli/cli.go` are imported read-only and never modified (`C2`, `C3`).

### Single-instance locking and startup (`internal/serve/lock.go`, `R1`, `R2.AC2`)

1. `AcquireLock(factoryDir)` first calls `os.Stat(filepath.Join(factoryDir, "state"))`: if missing or not a directory, it returns an error naming `state/` without creating any file or directory (`R1.AC5`).
2. Opens `filepath.Join(stateDir, "serve.lock")` with `os.O_RDWR|os.O_CREATE, 0o644` and calls `syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)`:
   - On contention, closes the descriptor, reads `pid := ReadServePID(stateDir)` (strict positive decimal integer; `0` if absent/unreadable/invalid), and returns `*AlreadyRunningError{PID: pid}` formatted as `factory serve: already running (pid <pid>); stop it with: kill <pid>` (or `pid unknown` and `kill <pid>` when `pid == 0`), leaving `state/serve.pid` untouched (`R1.AC2`).
   - Acquiring `state/serve.lock` *before* probing `state/telemetry/daemon.lock` guarantees that a second `factory serve` invoked while a first telemetry-enabled `factory serve` is running (which holds both locks) always reports `R1.AC2` (`kill <pid>`) rather than `R2.AC2` (`factory telemetry stop`).
3. Atomically writes `fmt.Sprintf("%d\n", os.Getpid())` to `state/serve.pid` via `WriteAtomic` (overwriting any stale PID left from an earlier crash, `R1.AC3`).
4. `(*ServeLock).Release()` removes `state/serve.pid` only when its content still equals `os.Getpid()`, unlocks `state/serve.lock` (`LOCK_UN`), and closes the file descriptor (`R1.AC4`, `R2.AC2`).

### Telemetry export loop and signal coordination (`internal/serve/run.go`, `R1.AC4`, `R2`)

1. **Signal arming before lock/stdout (`R1.AC4`, `NFR2`)**: when `deps.Signals == nil`, `Run` (and `internal/cli/serve.go`) allocates `own := make(chan os.Signal, 1)` and calls `signal.Notify(own, syscall.SIGTERM, syscall.SIGINT)` with `defer signal.Stop(own)` *before* acquiring `state/serve.lock` and printing `serve: running (pid <N>)`. Once `runCtx, cancelRun := context.WithCancel(ctx)` is created, a dedicated signal-watcher goroutine (stopped cleanly on exit by closing `sigDone` and joining `<-sigWatcherDone`) selects on `<-signals` and `<-sigDone` and immediately calls `cancelRun()` on any non-nil signal. Because `cancelRun()` fires directly from the watcher goroutine without waiting for the main watch `select`, `SIGTERM`/`SIGINT` cancels Herdr children and triggers `lifecycle.RunLoop`'s shutdown grace immediately even if the main loop is momentarily inside `reconcilePanes` or `notify.Send`, and an immediate `SIGTERM` right after stdout can never trigger default OS exit 143 leaving an orphaned `serve.pid`.
2. `Run` reads telemetry settings via `telemetry.ReadSettings(cfg.Factory, telOpts)` and checks `telemetry.DisabledReason(settings)`:
   - **Disabled (`DisabledReason != ""`)**: sets `telemetryEnabled = false`, never probes or creates `state/telemetry/`, and never starts `lifecycle.RunLoop` (`R2.AC3`, `NFR3`).
   - **Enabled (`DisabledReason == ""`)**:
     - Probes `telemetry.ProbeDaemon(filepath.Join(cfg.Factory, "state", "telemetry"))` strictly read-only before printing the startup line. If held, reads `pid := telemetry.ReadPID(...)`, releases `state/serve.pid` and `state/serve.lock` via `defer`, and returns `*DaemonRunningError{PID: pid}` formatted as `factory serve: telemetry daemon already running (pid <pid|unknown>); stop it first with: factory telemetry stop` (exit 1, `R2.AC2`).
     - Launches `deps.RunTelemetry(runCtx, cfg.Factory, loopOpts)` (default `lifecycle.RunLoop`) in a dedicated goroutine reporting to `telDone chan error` (buffer 1). `loopOpts` passes `Interval: cfg.Interval`, `SampleInterval: cfg.SampleInterval`, `Now: deps.Now`, `After: deps.After`, `Zone: deps.Zone`, `Log: nil` (so `lifecycle.RunLoop` logs failure/recovery transitions to `state/telemetry/daemon.log`, `R2.AC4`), `TelemetryOpts` with `LookupEnv`/`Now`/`Zone`, and `SampleOpts` with `LookupEnv`/`Now`/`After`/`Zone` and `StatusOpts: &status.Options{Herdr: deps.Herdr}` (when `deps.Herdr != nil`) so live samples also respect test fakes.
     - When the main loop receives `err := <-telDone`, it immediately sets `telDone = nil` so shared shutdown cleanup (`if telDone != nil { <-telDone }`) never blocks reading an already-drained channel:
       - If `errors.Is(err, lifecycle.ErrDaemonAlreadyRunning)` (simultaneous startup race): cancels `runCtx`, waits `calls.Wait()`, skips `state/serve-watch.json` persistence (startup refused), lets `defer lock.Release()` remove `serve.pid` and unlock `serve.lock`, and returns `*DaemonRunningError` (exit 1, `R2.AC2`).
       - If `err != nil` for any other unexpected reason (for example, unwritable `state/telemetry/`): prints one warning on `deps.Stderr` naming telemetry and the error, leaves `telDone = nil`, and keeps both watches running without exiting (`NFR4`).
       - If `err == nil`: leaves `telDone = nil` and continues running the watches.
3. Because `lifecycle.RunLoop` runs in its own goroutine and the watch loop never waits on HTTP or `status.Read`, collector 503s or slow/failing live samples never delay watch notifications (`R2.AC4`, `NFR4`).
4. On `SIGTERM` or `SIGINT` (when `runCtx` cancels), the watch loop exits cleanly, waits for all Herdr watch goroutines (`calls.Wait()`), and if `telDone != nil` waits on `<-telDone`. Inside `lifecycle.RunLoop`, canceling `runCtx` prevents new cycles, gives any in-flight `ExportPass` its bounded shutdown grace (`OTEL_EXPORTER_OTLP_TIMEOUT + 2s`) without ever passing `final: true` (so the in-flight batch commits to `cursors.json`/`lifecycle.json`/`last.json` with zero premature `factory.round` or `factory.item` roots), removes `state/telemetry/daemon.pid`, and unlocks `state/telemetry/daemon.lock`. `Run` then persists `state/serve-watch.json` atomically, stops the signal-watcher goroutine, and lets `defer lock.Release()` remove `state/serve.pid` and unlock `state/serve.lock`, returning `nil` (exit 0, `R1.AC4`, `NFR2`).

### Watch state, open merge requests, and persistence (`internal/serve/watch.go`, `R3`, `R4`, `R5`)

`WatchState` is persisted to `state/serve-watch.json` (separate from `state/cursors/`, `R5.AC4`):

```json
{
  "version": 1,
  "agents": {
    "wf-spec": {
      "last": "idle",
      "spell": {
        "changes": [300, 301],
        "steps": {"12": "2026-12-11T20:41:00Z"},
        "reported": {"12": true}
      }
    }
  },
  "questions": [4],
  "merges": [
    {"item": "B", "repo": "walden-factory", "first_request_seq": 13}
  ],
  "resumed": 0,
  "floor": "0001-01-01T00:00:00Z"
}
```

- **Strict schema validation (`R5.AC2`)**: `ReadWatchState(raw)` uses `json.NewDecoder` with `DisallowUnknownFields()`, checks EOF for trailing tokens, requires `version == 1`, `resumed >= 0`, valid agent statuses (`""`, `"idle"`, `"done"`, `"working"`, `"blocked"`, `"unknown"`, `"gone"`), positive step `seq` keys (`> 0`) in `spell.steps` and `spell.reported`, positive question numbers (`> 0`), and non-empty `item`, non-empty `repo`, and `first_request_seq > 0` in every merge entry. On missing file (`fs.ErrNotExist`), `Run` starts from `NewWatchState()` silently. On any read, parse, or schema error, `Run` prints one warning on `deps.Stderr` naming `state/serve-watch.json`, continues from `NewWatchState()`, and overwrites `state/serve-watch.json` atomically via `WriteAtomic` on the next notification or clean shutdown (`R5.AC1`, `R5.AC2`).
- **Stalled-holder rules (`R3.AC1`–`R3.AC6`, `R3.AC11`–`R3.AC12`)**:
  - `Observe(obs, inSession, now)` matches `factory-wait`'s free-spell semantics:
    - Any status other than `idle` or `done` (`working`, `blocked`, `unknown`, `gone`) clears `a.Spell = nil` (`R3.AC2`, `R3.AC3`).
    - When `a.Spell != nil` and `a.Spell.took(obs.Change)`: keeps `a.Spell` (preserving `Steps` and `Reported` across restarts, `R3.AC4`).
    - When `a.Spell != nil && inSession && a.Last == "done" && obs.Status == "idle"`: appends `obs.Change` to `a.Spell.Changes` and keeps `a.Spell` (`R3.AC4`).
    - Otherwise (including `idle` -> `done`, `R3.AC5`): starts a fresh `Spell{Changes: []int64{obs.Change}}`.
    - Sets runtime-only `a.seen = true` (unmarshaled as `false` on restart, so no notification fires before a live Herdr observation arrives).
  - `Lose(name)` sets `a.seen = false` when an agent is removed from `state/panes.tsv` or its Herdr watch fails (`R3.AC9`, `R3.AC10`).
  - `Due` runs only when `state.Status == "open"` (suppressing all alerts when `held` or `closed`, `R3.AC11`, `R4.AC9`). For each watched agent in sorted order with `a.seen && a.Spell != nil`: collects open working steps (`step != nil && step.Holder == name && step.Status == "working"`) across both `state.Items` and `state.RoundSteps` sorted by `step.Seq`, prunes any `seq` in `a.Spell.Steps` that is no longer an open working step (so closing/blocking/pausing/reassigning resets any future measure, `R3.AC3`), initializes missing `a.Spell.Steps[seq] = w.floor(now)`, and emits one `AlertStall` per step whose `start.Add(cfg.Stall) <= now` and `!a.Spell.Reported[seq]` (`R3.AC1`, `R3.AC4`, `R3.AC6`).
- **Open merge-request extraction (`OpenMerges(events, state)`, `R4.AC4`–`R4.AC7`)**:
  - Because `board.Item` clears `Step` when closed and does not retain the `seq` of the last `item.assigned`, `OpenMerges` scans `events` once to record `lastAssigned[itemID] = max(e.Seq)` for `e.Type == "item.assigned" && e.Item != nil`.
  - For each non-dropped `item` in `state.Items`, walks `item.Merges` in log order skipping entries with `m.Seq <= lastAssigned[item.ID]`: `m.Done == true` deletes `openByRepo[m.Repo]`; `m.Done == false` records `OpenMerge{Item: item.ID, Repo: m.Repo, FirstRequestSeq: m.Seq, At: parseTime(m.At)}` only if `m.Repo` is not already in `openByRepo`.
  - Returns all remaining entries sorted by item order then `(FirstRequestSeq, Repo)`. This preserves `(item, repo, firstRequestSeq)` across re-checked `merge.requested` events (`R4.AC6`), clears on `merge.done` / `item.assigned` / `item.dropped` (`R4.AC5`), notifies independently per repo (`R4.AC4`), and creates a distinct `firstRequestSeq` after `item.assigned` + new `merge.requested` (`R4.AC7`).
- **Blocking-question and merge-request evaluation (`R4.AC1`–`R4.AC10`)**:
  - When `state.Status == "open"`:
    - For each `q` in `state.Questions` with `q.Answered == "" && q.Blocking && !w.Questions[q.Number]`: computes `start := w.floor(parseTime(q.Asked))`; emits `AlertQuestion` when `!now.Before(start.Add(cfg.QuestionAge))`, tracking earliest future deadline `next`.
    - For each `m` in `openMerges` with `!w.Merges[m.Key()]`: computes `start := w.floor(m.At)`; emits `AlertMerge` when `!now.Before(start.Add(cfg.MergeAge))`, tracking earliest future deadline `next`.
- **`round.resume` floor (`R3.AC12`, `R4.AC10`)**:
  - `LastResumeSeq(events)` returns the highest `Seq` of any `round.resume` event in `events` (0 if none).
  - `WatchState.Log(state, lastResume, now)`: whenever `lastResume > w.Resumed && state.Status == "open"`, sets `w.Resumed = lastResume`, `w.Floor = now`, and resets every active `a.Spell.Steps[seq] = now`. Persisting `Resumed` and `Floor` ensures a later restart does not move `Floor` forward again.
- **Notification text (`AlertMessage(a, zone)`)**:
  - `AlertStall`: title `Stalled agent: <agent> (<scope> <step>)`; body `agent <agent>: free for <N> min, holds <scope> <step> since <HH:MM>` (in `zone`, `R3.AC1`).
  - `AlertQuestion`: with item, title `Blocking question <N> (<item>, <audience>)` and body `question <N> for <audience> (item <item>): open for <M> min`; round-level, title `Blocking question <N> (<audience>)` and body `question <N> for <audience>: open for <M> min` (`R4.AC1`).
  - `AlertMerge`: title `Merge request waiting: <item> (<repo>)`; body `merge request for <item> (<repo>): waiting for <M> min` (`R4.AC4`).

### Event-log reading, dynamic Herdr watches, and non-interference (`internal/serve/run.go`, `R3.AC7`–`R3.AC10`, `R4.AC8`, `R5.AC3`–`R5.AC5`)

- **Resilient read-only log scan (`R4.AC8`, `R5.AC3`, `R5.AC4`)**:
  - Every `cfg.LogInterval` (default 200 ms on `deps.After`), `pollLog` checks `os.Stat` on `board/events.jsonl` (without acquiring `state/events.lock`, never writing `board/` or `state/cursors/`). When `!logFault` and `(exists, size, modTime)` match the previous read, it skips re-reading; when `logFault == true`, it re-reads on every tick so even a same-size in-place repair is noticed immediately.
  - Calls `(&eventlog.Log{Dir: cfg.Factory}).Read()`: missing or empty file yields empty open state; a trailing cut line without `\n` is ignored until completed; a malformed complete line sets `logFault = true` and prints ONE warning per fault on `deps.Stderr` naming `board/events.jsonl`, pausing watch evaluation on the faulted log until `Read()` succeeds again (which resets `logFault = false` and resumes `R4` immediately).
- **Dynamic non-polling Herdr watches (`R3.AC7`–`R3.AC10`, `NFR4`, `NFR6`)**:
  - Every `cfg.LogInterval`, `reconcilePanes` reads `state/panes.tsv` via `(&round.Folder{Dir: cfg.Factory}).Panes()` (missing file -> empty map -> zero Herdr calls, `R4.AC8`).
  - Checks BOTH `runners` and `agentStopped` for removed or pane-changed agents: for each `name` in `runners` absent from `panes` or whose recorded pane changed, calls `runner.cancel()`, waits `<-runner.done`, deletes from `runners`, and calls `watch.Lose(name)` (`R3.AC9`); for each `name` in `agentStopped` absent from `panes` or whose recorded pane differs from `agentStopped[name]`, deletes from `agentStopped` so an agent updated directly from pane A to pane B is immediately re-watched.
  - If `!herdrDisabled`, for each new `(name, pane)` not in `runners` and not in `agentStopped`: creates child `agentCtx, agentCancel := context.WithCancel(runCtx)` with a monotonic generation `gen`, registers `runners[name]`, and starts `go watchAgent(...)` tracked by `calls sync.WaitGroup` (`R3.AC8`).
  - `watchAgent` NEVER blocks the main loop (`NFR4`):
    1. Calls `deps.Herdr.AgentGet(agentCtx, name)` once and sends the initial answer on `answers` (`select { case answers <- ans: case <-agentCtx.Done(): return }`). If `err != nil` or `agent.PaneID != pane`, returns immediately (preventing any hot loop on a moved pane).
    2. Loops calling `deps.Herdr.AgentWait(agentCtx, name, untilExcluding(last), cfg.AgentWaitTimeout)` (default `24 * time.Hour`, so no polling occurs and no `herdr agent list` is ever called, `R3.AC7`):
       - On `agentCtx.Err() != nil`: exits immediately (killing the `herdr` child process via `exec.CommandContext`).
       - On `errors.Is(err, herdr.ErrTimeout)`: continues waiting without warning and without extra `AgentGet` (`R3.AC10`).
       - On other non-`ErrNotFound`, non-`notInstalled` errors: makes one clarifying `AgentGet` call to distinguish `ErrNotFound` or a moved pane (`again == nil && got.PaneID != pane`) from a Herdr failure.
       - Sends answer on `answers` (aborting cleanly on `<-agentCtx.Done()` so `runner.cancel(); <-runner.done` can never deadlock). If `err != nil` OR `agent.PaneID != pane`, returns immediately (so a moved pane never busy-spins `AgentWait` after an error; the agent stays stopped on that pane until `state/panes.tsv` updates its pane); otherwise sets `last = agent.Status`.
  - Answer handling in the main loop (ignoring answers whose `gen` no longer matches `runners[name]`):
    - `notInstalled(err)` (`exec.ErrNotFound` or `fs.ErrNotExist`): sets `herdrDisabled = true`, prints ONE warning on `deps.Stderr` naming Herdr, cancels and waits for all active runners, calls `watch.Lose` on all agents, and continues running telemetry and `R4` (`R3.AC10`).
    - `errors.Is(err, herdr.ErrNotFound)`: removes `runners[name]`, records `agentStopped[name] = pane`, observes `Status: "gone"` (clearing spell, zero warning per `R3.AC2` and `R3.AC10`).
    - Any other error: prints warning on `deps.Stderr` naming Herdr and `name`, removes `runners[name]`, records `agentStopped[name] = pane`, calls `watch.Lose(name)`, and continues watching other agents, telemetry, and `R4` (`R3.AC10`).
    - Success with `agent.PaneID != pane`: removes `runners[name]`, records `agentStopped[name] = pane`, observes `Status: "gone"` (clearing spell, `R3.AC2`).
    - Success with matching pane: observes `(agent.Status, agent.Change)` with `inSession = !ans.initial`.
- **Notification delivery (`R5.AC1`, `R5.AC5`)**:
  - Calls `deps.Notify(title, body)` (in direct `serve.Run` calls when `deps.Notify == nil`, defaults to `notify.Send` with `Stdout: io.Discard`, `Stderr: deps.Stderr`, `Now`, `Zone`, `After`, `Herdr`, `Desktop`; when invoked via `cli.Main`, `cli.Main` pre-populates `c.Env.Notify` with `notify.Send` using `Stdout: io.Discard`, `Stderr: io.Discard`, `Now`, `Zone`, `After`, `Herdr`, `Desktop`), then calls `watch.MarkNotified(a)` and atomically persists `state/serve-watch.json`. Even when `FACTORY_NOTIFY_SILENT=1` or external channels fail, `notify.Send` still appends to `state/notifications.log`, `Run` stays alive, and `MarkNotified` prevents duplicate notifications (`R5.AC5`).

### Command line (`internal/cli/serve.go`, `R1.AC5`–`R1.AC7`, `C1`, `C2`)

- Registers `serve` in `init()` via `register(...)` with:
  - `Path: []string{"serve"}`
  - `Usage: "serve [--interval <seconds>] [--sample-interval <seconds>] [--stall <minutes>] [--question-age <minutes>] [--merge-age <minutes>] [--factory <folder>]"`
  - `Help: "Run the telemetry export loop and operator watches in the foreground."`
  - `Roles: []string{assistant}`, `Example: "factory serve"`, `Args: [2]int{0, 0}`
- Parses `--interval` (default `5`), `--sample-interval` (default `60`) as finite floats `> 0` (clamping huge finite floats `>= float64(math.MaxInt64)/float64(time.Second)` to `time.Duration(math.MaxInt64)` and clamping sub-nanosecond positive finite floats whose `time.Duration` conversion truncates to `<= 0` to `time.Nanosecond`, so valid tiny floats never silently fall back to the 5 s / 60 s defaults), and `--stall` (default `45`), `--question-age` (default `30`), `--merge-age` (default `30`) via `c.number(..., 1440)`. Any invalid flag, unknown flag, or positional argument returns `Wrong(...)` (exit 2 with usage on stderr, touching no file, `R1.AC7`). `--help` is handled by `cli.Main` (exit 0, usage on stdout, touching no file, `R1.AC6`).
- Calls `c.caller("serve")` to refuse agent panes (naming the actor) and foreign panes (naming `state/panes.tsv`) with exit 1 before touching any file (`R1.AC5`). Note that when invoked by the assistant with `HERDR_PANE_ID` unset, `c.caller("serve")` makes zero Herdr calls (`R4.AC8`).
- Arms `signals := c.Env.Signals`; when `signals == nil` (as `cmd/factory/main.go` passes in production), registers a buffered channel `own := make(chan os.Signal, 1)` with `signal.Notify(own, syscall.SIGTERM, syscall.SIGINT)` and `defer signal.Stop(own)` (matching `internal/cli/wait.go` and `internal/cli/view.go`) before calling `serve.Run`.
- Calls `serve.Run(context.Background(), cfg, deps)` wiring `c.Env.Now`, `c.Env.After`, `c.zone()`, `c.Env.Herdr`, `c.Env.Desktop`, `c.Env.Notify` (note: `cli.Main` pre-populates `c.Env.Notify` with `notify.Send(..., Stdout: io.Discard, Stderr: io.Discard)` whenever `Env.Notify` was not injected by a test), `c.Env.Stdout`, `c.Env.Stderr`, and `signals`. Translates `*serve.AlreadyRunningError`, `*serve.DaemonRunningError`, and missing-`state/` errors to `Refuse(...)` (exit 1).

### Testability seams (`Deps` and `Config`)

`serve.Config` and `serve.Deps` carry the seams needed so every time-, signal-, Herdr-, notifier-, and telemetry-dependent criterion runs deterministically in milliseconds with zero whole-second sleeps (`NFR1`):

```go
type Config struct {
	Factory          string
	Interval         time.Duration // <= 0: 5s
	SampleInterval   time.Duration // <= 0: 60s
	Stall            time.Duration // <= 0: 45m
	QuestionAge      time.Duration // <= 0: 30m
	MergeAge         time.Duration // <= 0: 30m
	LogInterval      time.Duration // <= 0: 200ms
	AgentWaitTimeout time.Duration // <= 0: 24h
}

type Deps struct {
	Now          func() time.Time
	After        func(time.Duration) <-chan time.Time
	LookupEnv    func(string) (string, bool)
	Zone         *time.Location
	Herdr        herdr.Client
	Desktop      notify.DesktopNotifier
	Notify       func(title, body string)
	Stdout       io.Writer
	Stderr       io.Writer
	Signals      <-chan os.Signal
	RunTelemetry func(ctx context.Context, factoryDir string, opts lifecycle.LoopOptions) error
	OnReady      func()
	OnLoop       func()
}
```

## Options Considered

1. **Chosen: dedicated `internal/serve/watch.go` state machine over extending `internal/wait.Watch`.**
   - *Why:* `internal/wait.Watch` is tailored to one-shot `factory wait` (tracking `Blocked`, `Gone`, and `NoWait`, lacking schema versioning and merge-request tracking, and checking `s.Status != "held"` instead of `s.Status == "open"`). Keeping `WatchState` in `internal/serve/watch.go` preserves `C2`/`NFR7` (zero edits to `internal/wait`), handles `closed` rounds cleanly (`R3.AC11`, `R4.AC9`), adds strict schema validation (`R5.AC2`), and keeps `factory serve` fully separable.
2. **Chosen: asynchronous per-agent `watchAgent` goroutine (calling `AgentGet` then looping `AgentWait`) over synchronous startup `readAgents` (as in `internal/wait/run.go`).**
   - *Why:* in `factory serve`, `R4` (blocking questions and open merge requests) must never block on Herdr (`NFR4`, `R4.AC8`), and `state/panes.tsv` changes dynamically while running (`R3.AC8`, `R3.AC9`). A per-agent goroutine with its own cancelable context gives non-blocking startup, clean dynamic add/remove, exact two-call steady state (`R3.AC7`), and deadlock-free shutdown (`R1.AC4`).
3. **Chosen: read-only `telemetry.ProbeDaemon` pre-check plus `lifecycle.RunLoop` goroutine (handling `ErrDaemonAlreadyRunning`) over adding a new startup handshake hook to L's `lifecycle.RunLoop`.**
   - *Why:* requires zero edits to L (`C2`) while still rejecting an already-running standalone daemon before printing the startup line (`R2.AC2`) and cleanly catching any simultaneous lock race if `RunLoop` returns `ErrDaemonAlreadyRunning`.
4. **Chosen: `OpenMerges(events, state)` computing `lastAssigned[item]` from `events` over modifying `board.Item` in `internal/board`.**
   - *Why:* `board.Item` clears `Step` on close and does not expose `lastAssignedSeq`. Computing it in one linear scan over `events` satisfies `R4.AC4`–`R4.AC7` accurately while keeping `internal/board` untouched (`C2`, `C3`).

## Simplicity And Elegance Review

- Three focused files in `internal/serve/` (`lock.go`, `watch.go`, `run.go`) and one thin CLI wrapper (`internal/cli/serve.go`) — zero edits to any existing file.
- Pure `WatchState` in `internal/serve/watch.go` isolates all stall-spell, blocking-question, merge-request, and `round.resume` logic from concurrency, timers, filesystem polling, and Herdr, making 22 of the 38 ACs provable as fast, deterministic table/example tests and keeping `run.go` solely a coordinator.
- Single `runCtx` cancellation tree (driven by a dedicated signal-watcher goroutine) shuts down every per-agent Herdr child process and `lifecycle.RunLoop` in deterministic order (`cancelRun` -> `calls.Wait()` -> `if telDone != nil { <-telDone }` -> persist `serve-watch.json` -> release `serve.pid`/`serve.lock`).
- Reuses `lifecycle.RunLoop`, `telemetry.ReadSettings`/`DisabledReason`/`ProbeDaemon`/`ReadPID`, `eventlog.Log.Read`, `board.Fold`, `round.Folder.Panes`, `internal/herdr`, and `internal/notify` directly with zero duplicated protocol or OTLP code.

## Failure Modes And Tradeoffs

- **Simultaneous start of `factory serve` and `factory telemetry daemon`:** `telemetry.ProbeDaemon` catches an already-running standalone daemon synchronously before printing stdout; if both race for `daemon.lock` at the exact same microsecond, `lifecycle.RunLoop` returns `ErrDaemonAlreadyRunning`, which causes `serve.Run` to stop watches, clean up `serve.pid`/`serve.lock`, and exit 1 naming the running daemon PID and `factory telemetry stop` (`R2.AC2`). Accepted tradeoff: in that microsecond race only, the startup line may already have been printed before the refusal on stderr.
- **Process killed with `SIGKILL` (unclean crash):** `serve.pid` and `daemon.pid` may remain on disk, and in-memory `done -> idle` transitions since the last notification are not persisted. On the next start, OS-released `flock` locks allow `factory serve` to overwrite stale PID files cleanly (`R1.AC3`), and `state/serve-watch.json` retains every previously delivered notification because notifications persist atomically immediately upon delivery (`R5.AC1`).
- **Corrupt or schema-invalid `state/serve-watch.json` (`R5.AC2`):** `factory serve` warns once on stderr, falls back to empty state, and overwrites the file atomically on the next write. Accepted tradeoff: an alert previously delivered before the file became corrupt may fire once more after recovery.
- **Malformed `board/events.jsonl` (`R5.AC3`):** `factory serve` warns once per fault on stderr and pauses watch evaluation on the faulted log while keeping the telemetry loop and process alive, resuming automatically as soon as `board/events.jsonl` becomes valid again.
- **Herdr absent or failing (`R3.AC10`):** global absence disables agent watching with one stderr warning; per-agent failure disables only that agent with one stderr warning and calls `watch.Lose(name)`. In both cases, `R4` (questions and merge requests) and telemetry continue unaffected.
- **External notification channel failure or `FACTORY_NOTIFY_SILENT=1` (`R5.AC5`):** `internal/notify` always appends to `state/notifications.log` first and swallows external delivery errors; `serve` marks the alert notified and persists `state/serve-watch.json` so failing desktop/Herdr channels never cause notification storms.
- **Long-lived `herdr agent wait` timeout:** `AgentWaitTimeout` defaults to `24h`; if a real `herdr` process returns `herdr.ErrTimeout` after 24 hours of silence, `watchAgent` silently re-issues `AgentWait` without warning and without calling `AgentGet`.

## Verification Plan

All 38 acceptance criteria are proven in Go tests (`internal/serve/watch_test.go`, `internal/serve/run_test.go`, `internal/cli/serve_test.go`) with `-race`, zero whole-second sleeps, injected `Now`/`After`/fake `Herdr`/fake `Desktop` seams, and `telemetrytest.Collector` on `127.0.0.1`:

- **Pure state-machine unit tests (`internal/serve/watch_test.go`):** named `TestServeWatch_R<n>_AC<m>_<ShortName>`, covering stall rules, free-spell transitions (`done -> idle` vs `idle -> done`), multi-step independence, blocking/non-blocking questions, open merge requests (`merge.requested` re-checks, multi-repo independence, `merge.done`/`item.assigned`/`item.dropped`, reassignment + new request), `held`/`closed`/`round.resume` floor behavior, notification text formatting, and strict `serve-watch.json` schema validation.
- **Coordinator & loop tests (`internal/serve/run_test.go`):** named `TestServe_R<n>_AC<m>_<ShortName>`, using an injectable manual clock (`Now` + fake `After`), `herdrtest.Fake`, `telemetrytest.Collector` on `127.0.0.1`, and `t.TempDir()` scratch factories to prove locking (`serve.lock`/`serve.pid`/stale PID), telemetry enabled/disabled (via `t.Setenv`/`os.Unsetenv` with real `notify.Send` so `spool.EmitLog` is proven too)/503-retry/sample-failure/daemon-conflict, exact 2-call Herdr steady state (0 `agent list`), dynamic `panes.tsv` add/remove/pane-change, Herdr missing/per-agent failure isolation, log resilience (missing/empty/cut/corrupt/repaired), read-only non-interference (`board/events.jsonl`, `board/STATUS.md`, `state/cursors/`), failing external notifiers (non-silent) AND `FACTORY_NOTIFY_SILENT=1` in separate runs, and clean shutdown + restart persistence.
- **CLI & real-process signal tests (`internal/cli/serve_test.go`):** named `TestServeCLI_R<n>_AC<m>_<ShortName>`, testing `cli.Main` for `--help` (`R1.AC6`), invalid flags and extra args (`R1.AC7`), caller refusals (agent pane, foreign pane, missing `state/`, `R1.AC5`), `factory telemetry status` interoperability (`R2.AC1`), AND compiling `./cmd/factory` into `t.TempDir()` to prove real-process `serve.lock`/`serve.pid` exclusion (`R1.AC1`, `R1.AC2`), standalone daemon lock refusal (`R2.AC2`), and real `SIGTERM` + `SIGINT` shutdown (`R1.AC4`, `NFR2`) with a portable POSIX fake `herdr` on `PATH` (recording `$$` to a PID file and executing `exec sleep 60` so `exec.CommandContext`'s kill ends the recorded PID directly with zero orphaned grandchild, verified via `ESRCH`) and `telemetrytest.Collector` (`Started`/`Release`) blocking an in-flight export batch — closing `Release` ONLY AFTER sending `SIGTERM`/`SIGINT`, then verifying exit 0, that the in-flight cycle committed (`state/telemetry/cursors.json` offset and/or `state/telemetry/lifecycle.json` `last_seq` advanced, `tree.roots_sent == false`, `tree.final == false`, `state/telemetry/last.json` `ok == true`, zero `factory.round`/`factory.item` root spans at collector), `state/serve-watch.json` valid, `serve.pid` and `daemon.pid` removed, and both locks released. The real-process signal test (`TestServeCLI_R1_AC4_RealProcessShutdown`) is directly runnable under repeated load runs at code review.
- **Repository gates:** `gofmt -l .` empty, `go vet ./...`, `go test -race ./internal/serve/... ./internal/cli/...`, `GOOS=darwin go build -o /dev/null ./cmd/factory`, zero `require` in `go.mod`, and `bash tests/lint.sh`. Full `tests/run.sh` runs at integration on the merged tree (`C5`).
- No characterization proofs are needed because `factory-serve` adds only new files (`internal/serve/*`, `internal/cli/serve.go`) and modifies zero existing Go or Python symbols.

### Testability Matrix

Mode: **review of the drafted design**. Language and toolchain: **Go 1.22** (`go.mod`, toolchain Go 1.26, stdlib only). Footprint: `internal/serve/{lock,watch,run}.go` (new), `internal/cli/serve.go` (new), `internal/cli/{cli,commands,perm,actor,wait,inbox}.go` (existing, read-only), `internal/telemetry/{config,state}.go` (existing in X, read-only), `internal/telemetry/telemetrytest/collector.go` (existing in X, read-only), `internal/telemetry/lifecycle/daemon.go` (L design, read-only), `internal/eventlog/log.go` (existing, read-only), `internal/board/{state,apply}.go` (existing, read-only), `internal/round/round.go` (existing, read-only), `internal/herdr/herdr.go` and `internal/herdr/herdrtest/fake.go` (existing, read-only), `internal/notify/notify.go` (existing, read-only).

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | compiled `factory serve` started in scratch factory with `state/` and no lock holder | stdout startup line; `state/serve.pid`; `flock` probe on `state/serve.lock`; process stays alive until `SIGTERM` | stdout names child PID; `serve.pid` equals child PID; `serve.lock` held | end-to-end (real OS PID, `flock`, and signal lifecycle) | inner loop | none |
| `R1.AC2` | second `factory serve` while first holds `state/serve.lock` (with valid `serve.pid`, and in a second check with unreadable/missing `serve.pid`) | exit code; stderr; `state/serve.pid`; first process liveness | exit 1; stderr names first PID (or `unknown`) and `kill <pid>`; `serve.pid` unchanged; first stays running | end-to-end (cross-process `flock` exclusion) | inner loop | none |
| `R1.AC3` | stale PID written to `state/serve.pid` with `state/serve.lock` unlocked; start `factory serve` | exit after clean stop; `state/serve.pid` while running; `serve.lock` | starts cleanly and overwrites `serve.pid` with new PID | example | inner loop | none |
| `R1.AC4` | compiled `factory serve` with watched agents (fake `herdr` writing `$$` then `exec sleep 60`) and an in-flight export batch held by `telemetrytest.Collector` `Started`/`Release`; wait `<-Started`, send `SIGTERM` (and in second run `SIGINT`), then close `Release` | exit code; `kill(childPID, 0)`; `state/telemetry/cursors.json`, `lifecycle.json`, `last.json`; collector trace/log/metric payloads; `state/serve-watch.json`; `serve.pid` & `daemon.pid`; `flock` probes on `serve.lock` & `daemon.lock` | exit 0; all Herdr children `ESRCH`; in-flight cycle committed (`cursors.json` offset and/or `lifecycle.json` `last_seq` advanced, `tree.roots_sent == false`, `tree.final == false`, `last.json` `ok == true`) with zero `factory.round`/`factory.item` roots; valid `serve-watch.json`; both PID files absent; both locks unlocked | end-to-end (real OS signals, child process reaping, committed export, and lock release) | inner loop | controllability (in-flight export timing & Herdr child PIDs): closed by `telemetrytest.Collector` `Started`/`Release` (released after signal) and temp-dir fake `herdr` using `exec sleep` |
| `R1.AC5` | `cli.Main("serve")` with `HERDR_PANE_ID` of `wf-spec`, foreign pane reported by fake Herdr, and assistant in folder missing `state/` | exit code; stderr; recursive directory snapshot | exit 1; stderr names `wf-spec`, `state/panes.tsv`, or `state/`; zero files created or modified | example | inner loop | none |
| `R1.AC6` | `cli.Main("serve", "--help")` in scratch factory | exit code; stdout; recursive directory snapshot | exit 0; stdout begins with `usage: factory serve`; zero files touched | example | inner loop | none |
| `R1.AC7` | `cli.Main("serve", ...)` with `--interval 0`, `--interval nan`, `--sample-interval -1`, `--stall 0`, `--question-age 1441`, `--merge-age 0`, `--unknown`, and extra positional arg | exit code; stderr; recursive directory snapshot | exit 2; stderr contains `usage: factory serve`; zero files touched | example | inner loop | none |
| `R2.AC1` | telemetry enabled pointing at `telemetrytest.Collector` on `127.0.0.1`; `serve.Run` (with injected clock) and compiled `factory serve` + `factory telemetry status` | `state/telemetry/daemon.lock`; `state/telemetry/daemon.pid`; `factory telemetry status` stdout; collector `/v1/traces`, `/v1/logs`, `/v1/metrics` | `daemon.lock` held; `daemon.pid` equals PID; status prints `daemon: running (pid <N>)`; initial + periodic live samples and appended event-log records delivered | example | inner loop | controllability (sample/export intervals): closed by `Deps.Now`/`After` seam |
| `R2.AC2` | standalone telemetry daemon (or external holder) holds `state/telemetry/daemon.lock` with `daemon.pid` (and second case unreadable `daemon.pid`); start `factory serve` | exit code; stderr; `state/serve.pid` & `state/serve.lock`; standalone daemon lock/liveness | exit 1; stderr names daemon PID (or `unknown`) and `factory telemetry stop`; `serve.pid` absent; `serve.lock` unlocked; daemon undisturbed | example | inner loop | controllability (lock race branch): closed by `Deps.RunTelemetry` seam plus real-lock test |
| `R2.AC3` | run 1: OTel env vars cleared (`t.Setenv`/`os.Unsetenv`), no endpoint in `factory.env`; run 2: endpoint in `factory.env` + `t.Setenv("OTEL_SDK_DISABLED", "true")`; both with `t.Setenv("FACTORY_NOTIFY_SILENT", "1")`, real `notify.Send` (`Deps.Notify == nil`), listening `telemetrytest.Collector`, and due watch alert | `os.Stat("state/telemetry")`; `collector.Requests()`; `state/notifications.log` | `state/telemetry/` absent in both runs (neither `serve.Run` nor `notify.Send` creates it); 0 HTTP requests; watch notification logged | example | inner loop | controllability (clock & process env read by `spool.EmitLog`): closed by `Deps.Now`/`After` seams and `t.Setenv`/`os.Unsetenv` |
| `R2.AC4` | run 1: `telemetrytest.Collector` returning 503 during startup and watch threshold then switching to 200; run 2: failing live sample on tick 1 (`Deps.LookupEnv` returning `FACTORY_LOW_DISK_GB=abc`) recovering on tick 2 (`FACTORY_LOW_DISK_GB=1`) while watch threshold expires | `state/telemetry/daemon.log`; delivered watch notifications; collector payloads after recovery | failure transitions logged in `daemon.log`; `serve` stays running; watch notifications delivered on time during both failures; pending telemetry and recovered sample delivered afterward | example | inner loop | controllability (clock, sample failure & collector status): closed by `Deps.Now`/`After`/`LookupEnv` seams and `telemetrytest.Collector` |
| `R3.AC1` | round `open`; `wf-spec` holding item `A` step `design` (assigned 20:41 local) and round step `test`, reported `idle` by fake Herdr; advance clock to 44 m then 45 m (and `--stall 2` at 2 m) | notifications via `Deps.Notify` / `state/notifications.log` | 0 at 44 m; 1 at 45 m naming `wf-spec`, `A`, `design`, `20:41`, `45 min`; same for `--stall 2` and round step `test` | example | inner loop | controllability (clock & Herdr): closed by `Deps.Now`/`After`/`Zone`/`Herdr` seams |
| `R3.AC2` | `wf-impl` free with no step; `wf-spec` free with `blocked` and `paused` steps; `wf-rev` `working`, `blocked`, `unknown`, and `gone` holding working step; advance past `--stall` | notifications recorded | 0 notifications | example | inner loop | controllability (clock & Herdr): closed by `Deps.Now`/`After`/`Herdr` seams |
| `R3.AC3` | `wf-spec` idle 40 m with `A design`, then: (1) `working` 1 m then `idle`; (2) `unknown` at 40 m then `idle`; (3) `step.done` at 40 m; (4) `step.blocked` at 40 m; (5) `step.paused` at 40 m; (6) `item.assigned` reassignment at 40 m (and reassigned back) | notifications at minute 45 and at restart + `--stall` | 0 at minute 45 in all 6 cases; fresh measure fires `--stall` after becoming free with an open working step again | example | inner loop | controllability (clock & Herdr): closed by `Deps.Now`/`After`/`Herdr` seams |
| `R3.AC4` | `wf-spec` `done` (300) notified for `A design`; advance 90 m; transition `done` (300) -> `idle` (301); clean shutdown & restart `serve.Run` with `wf-spec` `idle` (301) | notifications across both runs; `state/serve-watch.json` | exactly 1 total notification (0 additional after 90 m, `done->idle`, and restart) | example (finite enumerable transitions: notify, repeat tick, `done->idle`, restart) | inner loop | controllability (clock & Herdr): closed by `Deps.Now`/`After`/`Herdr` seams |
| `R3.AC5` | after `R3.AC4`, transition `idle` (301) -> `done` (302) and advance `--stall`; second run: close `A design`, assign `A tasks` to `wf-spec`, advance `--stall` | notifications recorded | 1 new notification for `idle->done` spell; 1 new notification naming `A tasks` | example | inner loop | controllability (clock & Herdr): closed by `Deps.Now`/`After`/`Herdr` seams |
| `R3.AC6` | `wf-spec2` idle holding `B design` (20:30) and `C requirements` (20:40); advance `--stall` | notifications recorded | 2 notifications: one naming `B design`, one naming `C requirements` | example | inner loop | controllability (clock & Herdr): closed by `Deps.Now`/`After`/`Herdr` seams |
| `R3.AC7` | 3 working agents in `state/panes.tsv`; advance injected clock 60 m with zero status changes | `herdrFake.Calls()` | exactly 6 calls (1 `agent get` + 1 `agent wait` per agent) and 0 `agent list` calls | example | inner loop | controllability (clock & Herdr): closed by `Deps.Now`/`After`/`Herdr` seams |
| `R3.AC8` | start `serve.Run` with 1 agent; append `wf-impl2` to `state/panes.tsv`; assign open step and set `wf-impl2` `idle`; advance `--stall` | `herdrFake.About("wf-impl2")`; notifications | `wf-impl2` watched dynamically and stall notification delivered at `--stall` | example | inner loop | controllability (clock & Herdr): closed by `Deps.Now`/`After`/`Herdr` seams |
| `R3.AC9` | remove `wf-impl2` from `state/panes.tsv` while its `AgentWait` is blocked; advance clock past `--stall` | `herdrFake.Blocked("wf-impl2")`; canceled wait ctx; notifications | `AgentWait` context canceled (`Blocked == false`) and 0 notifications for `wf-impl2` | example | inner loop | controllability (clock & Herdr): closed by `Deps.Now`/`After`/`Herdr` seams |
| `R3.AC10` | fake Herdr returning `exec.ErrNotFound` globally; second run: `herdrFake.Fail("wf-spec")` only with `wf-rev` stalling plus open blocking question and merge request | stderr warnings; notifications; `serve.Run` liveness | stderr warns naming Herdr (and `wf-spec` in per-agent case); process keeps running; `wf-rev` stalls notified in per-agent case; `R4` notifications delivered in both cases | example | inner loop | controllability (Herdr errors & clock): closed by `Deps.Herdr`/`Now`/`After` seams |
| `R3.AC11` | append `round.hold` (and second run `round.closed`); keep `wf-spec` idle with open working step for 90 m | notifications recorded | 0 notifications in both `held` and `closed` runs | example | inner loop | controllability (clock & Herdr): closed by `Deps.Now`/`After`/`Herdr` seams |
| `R3.AC12` | `wf-spec` idle holding open step across 90 m `round.hold`, then `round.resume` | notifications at resume+0 m, resume+44 m, resume+45 m | 0 at resume and +44 m; 1 at `--stall` after `serve` observes `round.resume` | example | inner loop | controllability (clock & Herdr): closed by `Deps.Now`/`After`/`Herdr` seams |
| `R4.AC1` | blocking `question.asked` #4 for `operator` on item `A` (and round-level blocking question #5 for `assistant`); advance to 29 m then 30 m (and `--question-age 5` at 5 m) | notifications recorded | 0 at 29 m; 1 at 30 m naming `4`, `operator`, `A`, `30 min`; round-level omits item; `--question-age 5` fires at 5 m | example | inner loop | controllability (clock): closed by `Deps.Now`/`After` seams |
| `R4.AC2` | non-blocking question open 90 m; blocking question answered (`question.answered`) at 20 m | notifications recorded | 0 notifications | example | inner loop | controllability (clock): closed by `Deps.Now`/`After` seams |
| `R4.AC3` | after notifying question #4, advance 90 m, then restart `serve.Run` with question #4 still open and advance 90 m | notifications across both runs; `state/serve-watch.json` | exactly 1 total notification | example (finite enumerable states: notified in-memory and after restart) | inner loop | controllability (clock): closed by `Deps.Now`/`After` seams |
| `R4.AC4` | `merge.requested` for `B` (`walden-factory`) and two-repo item `M` (`walden-factory`, `walden`); advance to 29 m then 30 m (and `--merge-age 10` at 10 m) | notifications recorded | 0 at 29 m; 1 per open `(item, repo)` at 30 m naming item, repo, `30 min`; `--merge-age 10` fires at 10 m | example | inner loop | controllability (clock): closed by `Deps.Now`/`After` seams |
| `R4.AC5` | 3 open merge requests closed before `--merge-age` by `merge.done`, `item.assigned`, and `item.dropped` respectively | notifications recorded | 0 notifications | example | inner loop | controllability (clock): closed by `Deps.Now`/`After` seams |
| `R4.AC6` | after notifying `B` (`walden-factory`), append second `merge.requested` for `B` (`walden-factory`) against newer commit, advance `--merge-age`, then restart `serve.Run` and advance `--merge-age` | notifications across both runs; `state/serve-watch.json` | exactly 1 total notification | example (finite enumerable transitions: notified, re-checked `merge.requested`, restart) | inner loop | controllability (clock): closed by `Deps.Now`/`After` seams |
| `R4.AC7` | after `R4.AC6`, append `item.assigned` for `B`, then new `merge.requested` for `B` (`walden-factory`), advance `--merge-age` | notifications recorded | 1 new notification naming `B` and `walden-factory` | example | inner loop | controllability (clock): closed by `Deps.Now`/`After` seams |
| `R4.AC8` | factory with no `state/panes.tsv`, no `state/cursors/`, zero waits/agents; blocking question and merge request pass limits | `herdrFake.Calls()`; `os.Stat("state/cursors")`; notifications | 0 Herdr calls; `state/cursors/` absent; both notifications delivered | example (direct isolation scenario covering both R4 alert kinds with no Herdr or cursors) | inner loop | controllability (clock & Herdr): closed by `Deps.Now`/`After`/`Herdr` seams |
| `R4.AC9` | blocking question and open merge request open before `round.hold` (and second run `round.closed`); advance 90 m | notifications recorded | 0 notifications in both `held` and `closed` runs | example | inner loop | controllability (clock): closed by `Deps.Now`/`After` seams |
| `R4.AC10` | blocking question and open merge request open before 90 m `round.hold`, then `round.resume` | notifications at resume+0 m, +29 m, +30 m | 0 at resume and +29 m; both fire at `--question-age` and `--merge-age` after `serve` observes `round.resume` | example | inner loop | controllability (clock): closed by `Deps.Now`/`After` seams |
| `R5.AC1` | deliver notification and cleanly shut down `serve.Run` | `state/serve-watch.json` JSON parse; `os.ReadDir("state")` | valid JSON recording delivered alert; zero `.tmp.*` files left in `state/` | example | inner loop | none |
| `R5.AC2` | write `{{` (and second check `{"version":99}`) to `state/serve-watch.json`; start `serve.Run`, trigger notification, shut down, restart | stderr warning; delivered notification; `state/serve-watch.json`; second-run stderr | warning naming `state/serve-watch.json`; alert delivered; valid JSON written; restart produces zero warnings | example | inner loop | controllability (clock): closed by `Deps.Now`/`After` seams |
| `R5.AC3` | start `serve.Run` before `board/events.jsonl` exists, append cut partial line, complete valid `merge.requested`; second run: corrupt line -> warn -> repair -> alert | stderr warnings (counted); `serve.Run` liveness; notifications | stays running; 1 warning per corrupt fault naming `board/events.jsonl`; alert delivered once valid | example | inner loop | controllability (clock): closed by `Deps.Now`/`After` seams |
| `R5.AC4` | run `serve.Run` (both telemetry enabled and disabled) through startup, alerts, and shutdown with pre-existing `board/events.jsonl`, `board/STATUS.md`, and `state/cursors/assistant.cursor` | bytes and `ModTime` of `board/events.jsonl`, `board/STATUS.md`, and `state/cursors/` before vs after | byte-identical and `ModTime`-identical | example | inner loop | none |
| `R5.AC5` | run 1 (non-silent): `FACTORY_NOTIFY_SILENT` unset + `t.Setenv("HERDR_ENV", "1")` + failing `Herdr` + failing `Desktop` (real `notify.Send`, `Deps.Notify == nil`); run 2 (silent): `t.Setenv("FACTORY_NOTIFY_SILENT", "1")` + real `notify.Send`; each advances past `--merge-age` then another `--merge-age` | fake `Herdr`/`Desktop` call counts; `state/notifications.log` lines; `serve.Run` liveness | run 1: `NotifySound`, `OSAScript`, and `NotifySend` each called once and failed; run 2: 0 external notifier calls; both runs: 1 line in `state/notifications.log` naming item and repo, `serve` stays running, 0 duplicate lines on next tick | example | inner loop | controllability (notifier failures & env): closed by `Deps.Herdr`/`Desktop` seams and `t.Setenv` (two separate runs) |

Gaps and resolutions:
- `R1.AC4`: controllability gap (in-flight telemetry export timing and real Herdr child PIDs) — closed by using `telemetrytest.Collector`'s `Started`/`Release` barrier (released only after sending `SIGTERM`/`SIGINT`, verifying committed `cursors.json`/`lifecycle.json`/`last.json`) and a portable POSIX fake `herdr` script writing `$$` then `exec sleep 60` in `t.TempDir()` (`Verification Plan`). State: **accepted**.
- `R2.AC1`, `R2.AC4`, `R3.AC1`–`R3.AC12`, `R4.AC1`–`R4.AC10`, `R5.AC2`, `R5.AC3`: controllability gap (wall-clock timers, environment settings, and Herdr client calls) — closed by `Deps.Now`, `Deps.After`, `Deps.Zone`, `Deps.LookupEnv`, `Deps.Herdr`, `Deps.OnReady`, and `Deps.OnLoop` seams (`Architecture — Testability seams`). State: **accepted**.
- `R2.AC3`: controllability gap (process env read by `notify.Send` -> `spool.EmitLog` via `os.LookupEnv` bypassing `Deps.LookupEnv`) — closed by `t.Setenv` / `os.Unsetenv` with real `notify.Send` (`Deps.Notify == nil`) alongside `Deps.Now`/`After` (`Verification Plan`). State: **accepted**.
- `R2.AC2`: controllability gap (simultaneous `daemon.lock` startup race) — closed by `Deps.RunTelemetry` seam in `internal/serve/run.go` (`Architecture — Testability seams`) alongside a real-lock test. State: **accepted**.
- `R5.AC5`: controllability gap (desktop and Herdr notifier failures and `FACTORY_NOTIFY_SILENT`) — closed by `Deps.Desktop` and `Deps.Herdr` seams wired into real `notify.Send` plus `t.Setenv` split across two separate runs (non-silent failing notifiers vs silent mode) (`Architecture — Testability seams`, `Verification Plan`). State: **accepted**.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `internal/serve/lock.go` (`AcquireLock`, `ServeLock.Release`), `internal/serve/run.go` (`Run` startup and `SIGTERM`/`SIGINT` shutdown), `internal/cli/serve.go` (`--help`, flag validation, `c.caller("serve")`, `state/` check); proven by `TestServeCLI_R1_AC*` and `TestServe_R1_AC*` including real-process signal/lock tests |
| `R2` | `internal/serve/run.go` (`telemetry.ReadSettings`, `DisabledReason`, `ProbeDaemon`, `lifecycle.RunLoop` goroutine, `DaemonRunningError`, isolated watch loop); proven by `TestServe_R2_AC*` and `TestServeCLI_R2_AC*` against `telemetrytest.Collector` |
| `R3` | `internal/serve/watch.go` (`WatchState.Observe`, `Lose`, `Due`, `Log`, `AlertStall`), `internal/serve/run.go` (`reconcilePanes`, per-agent `watchAgent` `AgentGet` + `AgentWait` goroutines, Herdr error isolation); proven by `TestServeWatch_R3_AC*` and `TestServe_R3_AC*` |
| `R4` | `internal/serve/watch.go` (`OpenMerges`, `LastResumeSeq`, `WatchState.Due`, `Log`, `AlertQuestion`, `AlertMerge`), `internal/serve/run.go` (`pollLog` direct `board/events.jsonl` reader, zero Herdr / zero `state/cursors/` dependency); proven by `TestServeWatch_R4_AC*` and `TestServe_R4_AC*` |
| `R5` | `internal/serve/lock.go` (`WriteAtomic`), `internal/serve/watch.go` (strict `ReadWatchState`), `internal/serve/run.go` (fault-tolerant `pollLog`, read-only log/view/cursor invariant, `internal/notify` integration); proven by `TestServeWatch_R5_AC*` and `TestServe_R5_AC*` |
| `NFR1` | Zero `require` in `go.mod`, injected `Deps.Now`/`After`/`Herdr`/`Desktop`, zero whole-second sleeps, `gofmt -l .`, `go vet ./...`, `go test -race ./...`, `GOOS=darwin go build` |
| `NFR2` | Single `runCtx` cancellation tree (`cancelRun` -> `calls.Wait()` -> `<-telDone` -> persist -> unlock), proven with `-race` and real-process `SIGTERM`/`SIGINT` stress test `TestServeCLI_R1_AC4_RealProcessShutdown` |
| `NFR3` | Early `telemetry.DisabledReason` check skips `ProbeDaemon` and `lifecycle.RunLoop`, leaving `state/telemetry/` absent/untouched (`R2.AC3`) |
| `NFR4` | Independent watch loop goroutine, asynchronous per-agent Herdr goroutines, and direct `board/events.jsonl` reading without Herdr or `state/cursors/` (`R4.AC8`, `R3.AC10`, `R2.AC4`) |
| `NFR5` | Persisted `WatchState` (`Spell.Reported`, `Questions`, `Merges`) written atomically on every notification and on clean shutdown (`R3.AC4`, `R4.AC3`, `R4.AC6`, `R5.AC1`, `R5.AC5`) |
| `NFR6` | Per-agent `watchAgent` calls `AgentGet` once then blocks on `AgentWait` (`24h` timeout) with zero polling and zero `agent list` calls (`R3.AC7`) |
| `NFR7` | Strictly additive footprint (`internal/serve/*`, `internal/cli/serve.go` via `register(...)`) modifying zero existing files (`C1`, `C2`) |
| `C1` | Depends on M's `register(...)` and L's `lifecycle.RunLoop`/`ErrDaemonAlreadyRunning`, merged at `4edc6ed` before drafting design |
| `C2` | Adds only `internal/serve/*` and `internal/cli/serve.go` plus tests; leaves `factory telemetry daemon`, `factory wait`, `factory notify`, and all existing files untouched |
| `C3` | Uses `internal/eventlog`, `internal/board`, `internal/round`, `internal/herdr`, and `internal/notify` directly |
| `C4` | Introduces zero new OTel settings, zero new OTel signals, and zero vendor/machine-specific references |
| `C5` | All tests use `t.TempDir()`, fake Herdr/desktop seams, and `127.0.0.1` only; `tests/lint.sh` passes; full `tests/run.sh` runs at integration |
| `C6` | Does not modify `CHANGELOG.md`, skill docs, or legacy Python scripts |
