---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-12T11:39:30Z
last_modified: 2026-12-12T11:39:30Z
approved_fingerprint: sha256:91d134a6dbb1d827e93a5aea8b0eae2c9654b2ecdd6951d7121a6ad649591033
source_requirements_approved_at: 2026-12-12T11:23:53Z
source_requirements_fingerprint: sha256:bac9f8b3bb055ab9c27af252f152cb938acadb3048ffd42502e4fda0ed90a110
---

# Feature Design

<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-11 -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-12, for the revision agents-up-serve -->

## Architecture

`factory serve` is the long-lived process of a running factory round (foreground by default, detached via `--detach`, stopped via `--stop`). It uses the Go standard library only (`go.mod` stays at `go 1.22` with zero `require` directives). `factory telemetry daemon` and `factory telemetry stop` remain standalone commands for manual export without watches.

**Revision `agents-up-serve` (2026-12-12).** Extends `internal/serve/` and `internal/cli/serve.go` with detached startup (`--detach`), clean stop (`--stop`), read-only lock probing (`ProbeServe`), and PID cleanup (`RemoveServePID`), and documents the `factory serve` lifecycle across `SKILL.md`, `references/running.md` (sections 10 and 11), `assets/factory/PLAN.md`, and `README.md` (`R6`). New detached/stop logic lives in a dedicated file `internal/serve/lifecycle.go` (tests in `internal/serve/lifecycle_test.go`) to keep changes disjoint from `watch.go` and `run.go`. Note on package boundaries: because `internal/serve/run.go` already imports `internal/status` (for `lifecycle.LiveSampleOptions.StatusOpts`), `internal/status` cannot import `internal/serve` without a Go import cycle; therefore `internal/closing` imports `internal/serve` directly (`ProbeServe`, `Stop`), while `internal/status` probes `state/serve.lock` and `state/serve.pid` directly read-only using the identical `O_RDONLY` + `Flock` contract (matching `internal/status/telemetry.go#probeTelemetryDaemon`).

### Package layout

| File | Responsibility |
| --- | --- |
| `internal/serve/lock.go` | Single-instance locking (`state/serve.lock` via non-blocking `flock`, `state/serve.pid` atomic write and PID-checked removal), `AlreadyRunningError`, `DaemonRunningError`, `ErrServeAlreadyRunning`, `ProbeServe` (read-only `O_RDONLY` lock probe), `ReadServePID`, `RemoveServePID`, `tryLockServe`, and `WriteAtomic` (unique temp file + `Sync` + `Close` + `Rename`) (`R1.AC1`–`R1.AC5`, `R1.AC8`–`R1.AC13`, `R2.AC2`, `R5.AC1`) |
| `internal/serve/lifecycle.go` (new) | Detached startup (`StartOptions`, `StartDetached` launching a `Setsid` child with output appended to `state/serve.log`, checking `ReadServePID == childPID` before `ProbeServe` and `telemetry.ReadPID == childPID` before `ProbeDaemon` to avoid startup lock contention) and bounded clean stop (`StopOptions`, `Stop` sending `SIGTERM`, waiting `OTEL_EXPORTER_OTLP_TIMEOUT + Grace`, escalating to `SIGKILL` + `KillGrace`, removing `state/serve.pid`, and handling not-running without creating `state/`) (`R1.AC8`–`R1.AC13`, `NFR2`, `NFR3`) |
| `internal/serve/watch.go` | Pure deterministic watch state machine (`WatchState`, schema `version: 1`): strict JSON decode/validation (`DisallowUnknownFields` + EOF + field checks), free-spell tracking matching `factory-wait`, open merge-request extraction `OpenMerges(events, state)`, `round.resume` floor handling, due-alert evaluation `Due`, deduplication `MarkNotified`, and alert message formatting `AlertMessage` (`R3.AC1`–`R3.AC6`, `R3.AC11`–`R3.AC12`, `R4.AC1`–`R4.AC10`, `R5.AC1`–`R5.AC2`) |
| `internal/serve/run.go` | `Config`, `Deps`, and `Run(ctx, cfg, deps)`: validates `state/`, acquires `state/serve.lock`, checks telemetry enabled/disabled and probes `state/telemetry/daemon.lock`, runs `lifecycle.RunLoop` in its own goroutine when enabled, watches `board/events.jsonl` and `state/panes.tsv` read-only on `LogInterval` (default 200 ms), manages one per-agent Herdr goroutine (`AgentGet` once + `AgentWait` loop) per watched agent with dynamic add/remove and error isolation, delivers alerts via `internal/notify`, persists `state/serve-watch.json`, and coordinates clean `SIGTERM`/`SIGINT` shutdown (`R1`–`R5`, `NFR1`–`NFR7`) |
| `internal/cli/serve.go` | Registers `factory serve` via `command-registration`'s `register(...)` in `init()` with `Roles: []string{assistant}`, `Example: "factory serve"`, `Args: [2]int{0, 0}`, and unset `Order`/`HelpOrder`; validates flags (`--detach`, `--stop`, `--interval`, `--sample-interval`, `--stall`, `--question-age`, `--merge-age`) rejecting `--stop` combined with `--detach` or any loop/watch option, enforces assistant-only caller permission via `c.caller("serve")`, dispatches to `serve.Run`, `serve.StartDetached`, or `serve.Stop`, and maps refusal errors to exit status 1 (`R1.AC1`–`R1.AC13`, `R2.AC2`, `C1`, `C2`) |
| Skill docs (`SKILL.md`, `references/running.md`, `assets/factory/PLAN.md`, `README.md`) | Documents that `bin/factory agents up` starts `bin/factory serve` detached (with telemetry enabled or disabled), `bin/factory status` reports whether it runs, `bin/factory close` stops it in both cases, `bin/factory serve --detach` restarts it, and `bin/factory telemetry daemon` remains standalone (`R6.AC1`–`R6.AC3`) |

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

- **Depends on M (`command-registration`), X (`otel-core-and-exporter`), and L (`factory-metrics-and-lifecycle`):** already on `origin/main` (`5f51e3f`). Leaves `internal/wait`, `internal/notify`, `internal/herdr`, `internal/eventlog`, `internal/board`, `internal/round`, `internal/telemetry/lifecycle`, and `internal/cli/cli.go` untouched (`C2`, `C3`).
- **Shared files with other items of round `wf-r9`:**

| Shared file | Other Queue item | Merge order and conflict avoidance |
| --- | --- | --- |
| `.walden/specs/factory-serve/{requirements,design,tasks}.md` | **F** (`final-verify-step`, revises round steps in `factory-serve`) | **S merges first** (S has no dependencies and merges as soon as ready; F waits on W for implementation and is first to leave if the time box is at risk). S edits `R1.AC5`/`R1.AC7`–`R1.AC13`, `R6`, and `internal/serve/lifecycle.go` (new file), keeping `watch.go`, `run.go`, and `R3` untouched so F's round-step changes stay disjoint. |
| `references/running.md` | **T** (`skill-lessons`, edits section 3 "The operator's questions") | **T merges first** (text-only maintenance, integrated early). S edits only sections 10 ("Stopping and resuming") and 11 ("Telemetry") — completely disjoint sections. |
| `assets/factory/PLAN.md` | **T** (`skill-lessons`, edits the Final verify line under `## Integration and delivery`) | **T merges first**. S adds the `bin/factory serve` lifecycle paragraph under `## Team` — completely disjoint section. |
| `SKILL.md` | **R** (`release-0-8-0`, updates front matter `version` only) | **S merges first** (R is last). S does not touch front matter `version` or `CHANGELOG.md`. |
| `tests/lint.sh`, `tests/lint.test.sh` | **O** (`script-event-hooks`, `otel-docs-and-integration-tests`) | **No overlap:** S does not edit `tests/lint.sh` or `tests/lint.test.sh` and preserves every `otel-docs-and-integration-tests` check in `tests/lint.sh`. |

### Detached startup and clean stop (`internal/serve/lifecycle.go`, `R1.AC8`–`R1.AC13`)

1. **`ProbeServe(stateDir)` and `tryLockServe(stateDir, create)` (`internal/serve/lock.go`)**:
   - `ProbeServe(stateDir)` opens `filepath.Join(stateDir, "serve.lock")` with `os.O_RDONLY` (never `O_CREATE`, never creates `state/`). Returns `false` if missing or unreadable; otherwise tries `LOCK_EX|LOCK_NB`, returning `true` on `EWOULDBLOCK`/`EAGAIN` and unlocking + returning `false` on success.
   - `RemoveServePID(stateDir, expectedPID)` removes `state/serve.pid` when `expectedPID == 0` or `ReadServePID(stateDir) == expectedPID`, ignoring `ENOENT`.
2. **`StartDetached(ctx, StartOptions)` (`R1.AC8`–`R1.AC10`)**:
   - Validates `filepath.Join(absFactory, "state")` is an existing directory without creating it (`R1.AC5`).
   - Probes `tryLockServe(stateDir, false)`:
     - If `errors.Is(err, ErrServeAlreadyRunning)`: returns `serve: already running (pid <N|unknown>)\n` with `nil` error (`R1.AC9`, leaving `serve.pid` and the running instance undisturbed).
     - If `err == nil`: immediately unlocks (`LOCK_UN`) and closes the returned lock file descriptor BEFORE spawning the child (matching `internal/telemetry/lifecycle/daemon.go#StartDaemon`, so restarts after a clean stop never contend with the child's `AcquireLock`).
     - If `errors.Is(err, fs.ErrNotExist)`: continues (no lock file exists yet).
     - Any other error (such as `EACCES`): returns `"", err` immediately.
   - Evaluates `telemetry.ReadSettings` + `telemetry.DisabledReason`: if telemetry is enabled, calls `telemetry.ProbeDaemon(telStateDir)` read-only and returns `*DaemonRunningError{PID: telemetry.ReadPID(telStateDir)}` if held (`R1.AC10`, leaving `serve.pid` absent and `serve.lock` unlocked). If disabled, touches nothing under `state/telemetry/` (`NFR3`).
   - Opens `filepath.Join(stateDir, "serve.log")` (`O_WRONLY|O_APPEND|O_CREATE`, `0o644`), launches `exe` (`opts.Executable`, else `os.Executable()`) with foreground args `serve --factory <absFactory>` plus any valid positive options from `opts.Config` (omitting `<= 0` for `--interval`/`--sample-interval`, and omitting `< time.Minute` for `--stall`/`--question-age`/`--merge-age` so zero or sub-minute `Config` fields never pass `--stall 0` / exit 2 under `R1.AC7`), `Stdin = nil`, `Stdout = logFile`, `Stderr = logFile`, `Env` set to `os.Environ()` with `HERDR_PANE_ID` stripped (preserving `HERDR_ENV` and all other environment variables so the detached child neither performs a redundant 10 s `herdr agent list` call nor fails `c.caller("serve")` after the parent `factory serve --detach` already enforced `R1.AC5`), and `SysProcAttr{Setsid: true}`, then closes the parent's `logFile` handle.
   - Polls on `nowFn`/`afterFn(pollInterval)` until `nowFn().Add(startTimeout)` (default `10s`, poll `25ms`):
     - **Contention-free readiness check:** evaluates `ReadServePID(stateDir) == childPID && ProbeServe(stateDir)` AND (`!telEnabled` || (`telemetry.ReadPID(telStateDir) == childPID && telemetry.ProbeDaemon(telStateDir)`)) — checking `ReadServePID`/`telemetry.ReadPID` strictly BEFORE `ProbeServe`/`ProbeDaemon` so the parent never contends with the child's startup `flock` acquisition (preserving `wf-r8` finding 1.1). When ready, calls `cmd.Process.Release()` and returns `serve: started (pid <childPID>)\n`, `nil` (`R1.AC8`).
     - **Early exit check (`syscall.Wait4(childPID, &ws, syscall.WNOHANG, nil)`):** if reaped before ready, returns `serve: already running (pid <N|unknown>)\n` (`nil` error) if another `serve` now holds `serve.lock`, returns `*DaemonRunningError` if telemetry is enabled and a standalone daemon holds `daemon.lock`, or breaks to fail with `did not start (see state/serve.log)` (`R1.AC10`).
   - On timeout or cancellation while `!reaped`: sends `SIGTERM` to `-childPID` (the child's process group created by `Setsid: true`, so any grandchildren spawned by a hanging child script are terminated too), polls `Wait4(WNOHANG)` up to `reapGrace` (default `2s` on `nowFn`/`afterFn`), escalates to `SIGKILL` on `-childPID` + blocking `Wait4(childPID, &ws, 0, nil)`, calls `RemoveServePID(stateDir, childPID)`, and returns `did not start (see state/serve.log)` (`R1.AC10`).
3. **`Stop(ctx, factoryDir, StopOptions)` (`R1.AC11`–`R1.AC13`)**:
   - Probes `tryLockServe(stateDir, false)` read-only (never creating `state/` or `state/telemetry/`): on `fs.ErrNotExist` or unlocked, calls `RemoveServePID(stateDir, 0)` (no-op when absent), unlocks if opened, and returns `serve: not running\n`, `nil` (`R1.AC12`).
   - When locked: reads `pid := ReadServePID(stateDir)`. If `pid <= 0`, returns error naming unknown PID without removing `state/serve.pid` (`R1.AC13`).
   - Computes `termWait = time.Duration(cfg.TimeoutMS)*time.Millisecond + grace` (default `10s + 5s = 15s`, reading `OTEL_EXPORTER_OTLP_TIMEOUT` via `telemetry.ReadSettings`/`NewConfig`).
   - Sends `SIGTERM` to `pid` (ignoring `ESRCH`), polls `tryLockServe(stateDir, false)` until unlocked or `termWait` expires on `nowFn`/`afterFn`; if still held, sends `SIGKILL` and polls up to `killGrace` (default `5s`).
   - If still held after `killGrace`, returns `serve (pid <pid>) did not stop` without removing `state/serve.pid` (`R1.AC13`).
   - Otherwise calls `RemoveServePID(stateDir, 0)`, releases the lock fd, and returns `serve: stopped (pid <pid>)\n`, `nil` (`R1.AC11`).

### Skill documentation updates (`R6.AC1`–`R6.AC3`)

- **`SKILL.md` (`R6.AC1`):** Step 3 ("Build the factory") updates `bin/factory agents up` comment and adds one sentence noting it starts `bin/factory serve` detached (with telemetry enabled or disabled) for watches and optional telemetry export; Step 4 ("Run the round") notes that `serve` notifies the operator independently, `bin/factory status` reports whether it runs, and `bin/factory serve --detach` restarts it after a stop; Step 7 (step 6) notes that `bin/factory close` stops `bin/factory serve` (and any telemetry daemon). Front matter `version` and "What holds a factory together" rules stay untouched.
- **`references/running.md` and `README.md` (`R6.AC2`):** `references/running.md` section 10 ("Stopping and resuming") adds `bin/factory serve --detach` for restarting `serve` after a stop/restart alongside `bin/factory agents up`; section 11 ("Telemetry", "**The daemon and commands.**") updates the text to state that `bin/factory agents up` starts `bin/factory serve` detached whether telemetry is enabled or disabled (running watches in both cases and the export loop when enabled), `bin/factory status` shows whether `serve` runs (plus `telemetry:` when enabled), `bin/factory close` stops `serve` and any standalone telemetry daemon in both cases and flushes with `--final`, `bin/factory serve --detach` and `bin/factory serve --stop` (written as two separate backticked command spans so `tests/formats.test.sh` validates each flag against `factory serve --help`) start and stop `serve` manually, and `bin/factory telemetry daemon` remains standalone for export without watches — preserving every token checked by `tests/lint.sh` (`otel-docs-and-integration-tests` R3 AC6 and NFR5: no em/en dashes, curly quotes, or unslop words). `README.md` Telemetry section updates the matching sentence cleanly. Section 3 of `references/running.md` is untouched (item T).
- **`assets/factory/PLAN.md` (`R6.AC3`):** adds one concise paragraph under `## Team` stating that `bin/factory agents up` starts `bin/factory serve` detached (with telemetry enabled or disabled) for stalled-holder, waiting-question, and waiting-merge-request watches (and telemetry export with telemetry enabled), `bin/factory status` shows whether it runs, `bin/factory close` stops it, and `bin/factory serve --detach` starts it again after a stop or machine restart. Leaves `## Goal` telemetry line, `## Decisions reserved to the operator`, and `## Integration and delivery` Final verify line untouched (item T and `tests/lint.sh`).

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

### Command line (`internal/cli/serve.go`, `R1.AC5`–`R1.AC13`, `C1`, `C2`)

- Registers `serve` in `init()` via `register(...)` with:
  - `Path: []string{"serve"}`
  - `Usage: "serve [--detach | --stop] [--interval <seconds>] [--sample-interval <seconds>] [--stall <minutes>] [--question-age <minutes>] [--merge-age <minutes>] [--factory <folder>]"`
  - `Help: "Run the telemetry export loop and operator watches (foreground by default, --detach for background, --stop to stop)."`
  - `Roles: []string{assistant}`, `Example: "factory serve"`, `Args: [2]int{0, 0}`
- Validates `--detach` and `--stop` first: if `--stop` is combined with `--detach` or any given loop/watch option (`--interval`, `--sample-interval`, `--stall`, `--question-age`, `--merge-age`), returns `Wrong(...)` (exit 2 with usage on stderr, touching no file, `R1.AC7`).
- When `!stop`, parses `--interval` (default `5`), `--sample-interval` (default `60`) as finite floats `> 0` (clamping huge finite floats `>= float64(math.MaxInt64)/float64(time.Second)` to `time.Duration(math.MaxInt64)` and clamping sub-nanosecond positive finite floats whose `time.Duration` conversion truncates to `<= 0` to `time.Nanosecond`, so valid tiny floats never silently fall back to the 5 s / 60 s defaults), and `--stall` (default `45`), `--question-age` (default `30`), `--merge-age` (default `30`) via `c.number(..., 1440)`. Any invalid flag, unknown flag, or positional argument returns `Wrong(...)` (exit 2 with usage on stderr, touching no file, `R1.AC7`). `--help` is handled by `cli.Main` (exit 0, usage on stdout, touching no file, `R1.AC6`).
- Calls `c.caller("serve")` to refuse agent panes (naming the actor) and foreign panes (naming `state/panes.tsv`) with exit 1 before touching any file (`R1.AC5`). Note that when invoked by the assistant with `HERDR_PANE_ID` unset, `c.caller("serve")` makes zero Herdr calls (`R4.AC8`).
- Dispatches by mode:
  - `--stop`: calls `serve.Stop(context.Background(), c.Factory, serve.StopOptions{Now: c.Env.Now, After: c.Env.After})`, writes output on `c.Env.Stdout`, or returns `Refuse("factory serve: %v", err)` (`R1.AC11`–`R1.AC13`).
  - `--detach`: resolves `exe` from `c.Env.Exe` when it points to an existing non-directory file (matching `internal/cli/telemetry_daemon.go`, else `""` -> `os.Executable()`), calls `serve.StartDetached(context.Background(), serve.StartOptions{Config: cfg, Now: c.Env.Now, After: c.Env.After, Executable: exe})`, writes output on `c.Env.Stdout`, or maps `*serve.DaemonRunningError` to `Refuse("%v", err)` and other errors to `Refuse("factory serve: %v", err)` (`R1.AC8`–`R1.AC10`).
  - Foreground (default): arms `signals := c.Env.Signals` (or `signal.Notify(own, SIGTERM, SIGINT)`) and calls `serve.Run(...)` as before.

### Testability seams (`Config`, `Deps`, `StartOptions`, `StopOptions`)

`serve.Config`, `serve.Deps`, `serve.StartOptions`, and `serve.StopOptions` carry the seams needed so every time-, signal-, Herdr-, notifier-, lifecycle-, and telemetry-dependent criterion runs deterministically in milliseconds with zero whole-second sleeps (`NFR1`):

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

type StartOptions struct {
	Config       Config
	Now          func() time.Time                     // nil: time.Now
	After        func(time.Duration) <-chan time.Time // nil: time.After
	LookupEnv    func(string) (string, bool)          // nil: os.LookupEnv
	Executable   string                               // empty: os.Executable()
	StartTimeout time.Duration                        // <= 0: 10s
	ReapGrace    time.Duration                        // <= 0: 2s
	PollInterval time.Duration                        // <= 0: 25ms
}

type StopOptions struct {
	Now          func() time.Time                     // nil: time.Now
	After        func(time.Duration) <-chan time.Time // nil: time.After
	LookupEnv    func(string) (string, bool)          // nil: os.LookupEnv
	Grace        time.Duration                        // <= 0: 5s (added to OTEL_EXPORTER_OTLP_TIMEOUT)
	KillGrace    time.Duration                        // <= 0: 5s
	PollInterval time.Duration                        // <= 0: 25ms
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
5. **Chosen (`agents-up-serve`): `--detach` and `--stop` flags on `factory serve` with `StartDetached`/`Stop` in `internal/serve/lifecycle.go` over turning `serve` into a command group (`serve start`/`serve stop`) or having `agents up` daemonize `serve` itself.**
   - *Why:* keeps `factory serve` foreground by default (100% backwards-compatible with `R1.AC1`–`R1.AC7`), gives the assistant clean one-line commands (`bin/factory serve --detach` and `bin/factory serve --stop`), centralizes `Setsid` + startup-readiness polling + bounded `SIGTERM`/`SIGKILL` shutdown in `internal/serve/lifecycle.go` (reused by `factory close`), and avoids touching `watch.go`/`run.go` (clean merge with F).
6. **Chosen (`agents-up-serve`): `internal/status` probing `state/serve.lock` directly read-only over importing `internal/serve` from `internal/status`.**
   - *Why:* `internal/serve/run.go` already imports `internal/status` for `lifecycle.LiveSampleOptions.StatusOpts`, so importing `internal/serve` from `internal/status` would create a Go import cycle. Probing `state/serve.lock` with `O_RDONLY` + `Flock` directly in `internal/status/serve.go` mirrors `internal/status/telemetry.go#probeTelemetryDaemon` cleanly with zero cycle, while `internal/serve` exports `ProbeServe` and `Stop` for `internal/closing` and `internal/cli`.

## Simplicity And Elegance Review

- Four focused files in `internal/serve/` (`lock.go`, `lifecycle.go`, `watch.go`, `run.go`) and one thin CLI wrapper (`internal/cli/serve.go`), with detached startup and stop isolated in `lifecycle.go` so `watch.go` and `run.go` remain untouched (clean merge with item F).
- Pure `WatchState` in `internal/serve/watch.go` isolates all stall-spell, blocking-question, merge-request, and `round.resume` logic from concurrency, timers, filesystem polling, and Herdr, making 22 of the 47 ACs provable as fast, deterministic table/example tests and keeping `run.go` solely a coordinator.
- Single `runCtx` cancellation tree (driven by a dedicated signal-watcher goroutine) shuts down every per-agent Herdr child process and `lifecycle.RunLoop` in deterministic order (`cancelRun` -> `calls.Wait()` -> `if telDone != nil { <-telDone }` -> persist `serve-watch.json` -> release `serve.pid`/`serve.lock`).
- Reuses `lifecycle.RunLoop`, `telemetry.ReadSettings`/`DisabledReason`/`ProbeDaemon`/`ReadPID`, `eventlog.Log.Read`, `board.Fold`, `round.Folder.Panes`, `internal/herdr`, and `internal/notify` directly with zero duplicated protocol or OTLP code.
- `StartDetached` checks `ReadServePID == childPID` and `telemetry.ReadPID == childPID` before probing `serve.lock`/`daemon.lock`, eliminating startup lock contention under load.

## Failure Modes And Tradeoffs

- **Simultaneous start of `factory serve` and `factory telemetry daemon`:** `telemetry.ProbeDaemon` catches an already-running standalone daemon synchronously before printing stdout; if both race for `daemon.lock` at the exact same microsecond, `lifecycle.RunLoop` returns `ErrDaemonAlreadyRunning`, which causes `serve.Run` to stop watches, clean up `serve.pid`/`serve.lock`, and exit 1 naming the running daemon PID and `factory telemetry stop` (`R2.AC2`). Accepted tradeoff: in that microsecond race only, the startup line may already have been printed before the refusal on stderr.
- **Process killed with `SIGKILL` (unclean crash):** `serve.pid` and `daemon.pid` may remain on disk, and in-memory `done -> idle` transitions since the last notification are not persisted. On the next start, OS-released `flock` locks allow `factory serve` to overwrite stale PID files cleanly (`R1.AC3`), and `state/serve-watch.json` retains every previously delivered notification because notifications persist atomically immediately upon delivery (`R5.AC1`).
- **Corrupt or schema-invalid `state/serve-watch.json` (`R5.AC2`):** `factory serve` warns once on stderr, falls back to empty state, and overwrites the file atomically on the next write. Accepted tradeoff: an alert previously delivered before the file became corrupt may fire once more after recovery.
- **Malformed `board/events.jsonl` (`R5.AC3`):** `factory serve` warns once per fault on stderr and pauses watch evaluation on the faulted log while keeping the telemetry loop and process alive, resuming automatically as soon as `board/events.jsonl` becomes valid again.
- **Herdr absent or failing (`R3.AC10`):** global absence disables agent watching with one stderr warning; per-agent failure disables only that agent with one stderr warning and calls `watch.Lose(name)`. In both cases, `R4` (questions and merge requests) and telemetry continue unaffected.
- **External notification channel failure or `FACTORY_NOTIFY_SILENT=1` (`R5.AC5`):** `internal/notify` always appends to `state/notifications.log` first and swallows external delivery errors; `serve` marks the alert notified and persists `state/serve-watch.json` so failing desktop/Herdr channels never cause notification storms.
- **Long-lived `herdr agent wait` timeout:** `AgentWaitTimeout` defaults to `24h`; if a real `herdr` process returns `herdr.ErrTimeout` after 24 hours of silence, `watchAgent` silently re-issues `AgentWait` without warning and without calling `AgentGet`.

## Verification Plan

All 47 acceptance criteria are proven in Go tests (`internal/serve/watch_test.go`, `internal/serve/run_test.go`, `internal/serve/lifecycle_test.go`, `internal/cli/serve_test.go`) with `-race`, zero whole-second sleeps, injected `Now`/`After`/fake `Herdr`/fake `Desktop` seams, `telemetrytest.Collector` on `127.0.0.1`, and `bash tests/lint.sh` + static doc checks for `R6`:

- **Pure state-machine unit tests (`internal/serve/watch_test.go`):** named `TestServeWatch_R<n>_AC<m>_<ShortName>`, covering stall rules, free-spell transitions (`done -> idle` vs `idle -> done`), multi-step independence, blocking/non-blocking questions, open merge requests (`merge.requested` re-checks, multi-repo independence, `merge.done`/`item.assigned`/`item.dropped`, reassignment + new request), `held`/`closed`/`round.resume` floor behavior, notification text formatting, and strict `serve-watch.json` schema validation.
- **Coordinator & loop tests (`internal/serve/run_test.go`):** named `TestServe_R<n>_AC<m>_<ShortName>`, using an injectable manual clock (`Now` + fake `After`), `herdrtest.Fake`, `telemetrytest.Collector` on `127.0.0.1`, and `t.TempDir()` scratch factories to prove locking (`serve.lock`/`serve.pid`/stale PID), telemetry enabled/disabled (via `t.Setenv`/`os.Unsetenv` with real `notify.Send` so `spool.EmitLog` is proven too)/503-retry/sample-failure/daemon-conflict, exact 2-call Herdr steady state (0 `agent list`), dynamic `panes.tsv` add/remove/pane-change, Herdr missing/per-agent failure isolation, log resilience (missing/empty/cut/corrupt/repaired), read-only non-interference (`board/events.jsonl`, `board/STATUS.md`, `state/cursors/`), failing external notifiers (non-silent) AND `FACTORY_NOTIFY_SILENT=1` in separate runs, and clean shutdown + restart persistence.
- **Detached lifecycle & stop tests (`internal/serve/lifecycle_test.go`):** named `TestServe_R1_AC<m>_<ShortName>`, proving `StartDetached` failing/hanging child + grandchild cleanup using short real-clock options (`StartTimeout: 100ms`, `ReapGrace: 50ms`, `PollInterval: 5ms`, zero whole-second sleeps, avoiding `clocktest.Clock` deadlock against asynchronous kernel `Wait4` reaping, `R1.AC10`), `Stop` `SIGKILL` escalation against a `SIGTERM`-ignoring child using short real-clock options (`OTEL_EXPORTER_OTLP_TIMEOUT=50`, `Grace: 50ms`, `KillGrace: 500ms`, `PollInterval: 5ms`, matching `internal/cli/telemetry_daemon_test.go`, `R1.AC11`), `Stop` not-running and stale-PID cleanup without creating `state/` (`R1.AC12`), and `Stop` error paths on unreadable `serve.pid` and stuck lock past `termWait + killGrace` driven deterministically on `clocktest.Clock` (`R1.AC13`).
- **CLI & real-process signal/detach tests (`internal/cli/serve_test.go`):** named `TestServeCLI_R<n>_AC<m>_<ShortName>`, testing `cli.Main` for `--help` (`R1.AC6`), invalid flags, `--stop` flag conflicts, and extra args (`R1.AC7`), caller refusals across foreground/`--detach`/`--stop` (`R1.AC5`), `factory telemetry status` interoperability (`R2.AC1`), AND compiling `./cmd/factory` into `t.TempDir()` to prove real-process `serve.lock`/`serve.pid` exclusion (`R1.AC1`, `R1.AC2`), standalone daemon lock refusal (`R2.AC2`, `R1.AC10`), real `SIGTERM` + `SIGINT` shutdown (`R1.AC4`, `NFR2`), real `factory serve --detach` (`Setsid` session, `serve: started (pid <N>)`, `state/serve.log`, telemetry disabled leaving `state/telemetry/` absent vs telemetry enabled holding `daemon.lock`, `R1.AC8`), idempotent second `factory serve --detach` (`serve: already running (pid <N|unknown>)`, `R1.AC9`), and real `factory serve --stop` (`serve: stopped (pid <N>)` with telemetry disabled and with telemetry enabled during an in-flight collector batch, `R1.AC11`, plus `serve: not running` when absent, `R1.AC12`). Both `TestServeCLI_R1_AC4_RealProcessShutdown` and `TestServeCLI_R1_AC8_DetachAndStopRealProcess` are directly runnable under repeated load runs at code review.
- **Documentation & repository gates (`R6.AC1`–`R6.AC3`):** targeted checks verifying `SKILL.md`, `references/running.md` (sections 10 & 11), `README.md` (Telemetry), and `assets/factory/PLAN.md` document `bin/factory agents up` starting `bin/factory serve` detached, `bin/factory status`, `bin/factory close`, `bin/factory serve --detach`, and standalone `bin/factory telemetry daemon`, alongside `bash tests/lint.sh`, `gofmt -l .`, `go vet ./...`, `go test -race ./internal/serve/... ./internal/cli/...`, `GOOS=darwin go build -o /dev/null ./cmd/factory`, and zero `require` in `go.mod`. Full `tests/run.sh` runs at integration on the merged tree (`C5`).

### Testability Matrix

Mode: **review of the drafted design (updated for revision `agents-up-serve`)**. Language and toolchain: **Go 1.22** (`go.mod`, toolchain Go 1.26, stdlib only). Footprint: `internal/serve/{lock,lifecycle,watch,run}.go`, `internal/cli/serve.go`, `SKILL.md`, `references/running.md`, `assets/factory/PLAN.md`, `README.md`, plus read-only imports from `internal/cli`, `internal/telemetry`, `internal/telemetry/lifecycle`, `internal/eventlog`, `internal/board`, `internal/round`, `internal/herdr`, `internal/notify`, and `internal/status`.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | compiled `factory serve` started in scratch factory with `state/` and no lock holder | stdout startup line; `state/serve.pid`; `flock` probe on `state/serve.lock`; process stays alive until `SIGTERM` | stdout names child PID; `serve.pid` equals child PID; `serve.lock` held | end-to-end (real OS PID, `flock`, and signal lifecycle) | inner loop | none |
| `R1.AC2` | second `factory serve` while first holds `state/serve.lock` (with valid `serve.pid`, and in a second check with unreadable/missing `serve.pid`) | exit code; stderr; `state/serve.pid`; first process liveness | exit 1; stderr names first PID (or `unknown`) and `kill <pid>`; `serve.pid` unchanged; first stays running | end-to-end (cross-process `flock` exclusion) | inner loop | none |
| `R1.AC3` | stale PID written to `state/serve.pid` with `state/serve.lock` unlocked; start `factory serve` | exit after clean stop; `state/serve.pid` while running; `serve.lock` | starts cleanly and overwrites `serve.pid` with new PID | example | inner loop | none |
| `R1.AC4` | compiled `factory serve` with watched agents (fake `herdr` writing `$$` then `exec sleep 60`) and an in-flight export batch held by `telemetrytest.Collector` `Started`/`Release`; wait `<-Started`, send `SIGTERM` (and in second run `SIGINT`), then close `Release` | exit code; `kill(childPID, 0)`; `state/telemetry/cursors.json`, `lifecycle.json`, `last.json`; collector trace/log/metric payloads; `state/serve-watch.json`; `serve.pid` & `daemon.pid`; `flock` probes on `serve.lock` & `daemon.lock` | exit 0; all Herdr children `ESRCH`; in-flight cycle committed (`cursors.json` offset and/or `lifecycle.json` `last_seq` advanced, `tree.roots_sent == false`, `tree.final == false`, `last.json` `ok == true`) with zero `factory.round`/`factory.item` roots; valid `serve-watch.json`; both PID files absent; both locks unlocked | end-to-end (real OS signals, child process reaping, committed export, and lock release) | inner loop | controllability (in-flight export timing & Herdr child PIDs): closed by `telemetrytest.Collector` `Started`/`Release` (released after signal) and temp-dir fake `herdr` using `exec sleep` |
| `R1.AC5` | `cli.Main("serve", ...)` (foreground, `--detach`, `--stop`) with `HERDR_PANE_ID` of `wf-spec`, foreign pane reported by fake Herdr, and assistant in folder missing `state/` (foreground and `--detach`) | exit code; stderr; recursive directory snapshot | exit 1; stderr names `wf-spec`, `state/panes.tsv`, or `state/`; zero files created or modified | example | inner loop | none |
| `R1.AC6` | `cli.Main("serve", "--help")` in scratch factory | exit code; stdout; recursive directory snapshot | exit 0; stdout begins with `usage: factory serve`; zero files touched | example | inner loop | none |
| `R1.AC7` | `cli.Main("serve", ...)` with `--interval 0`, `--interval nan`, `--sample-interval -1`, `--stall 0`, `--question-age 1441`, `--merge-age 0`, `--stop --detach`, `--stop --interval 1`, `--stop --sample-interval 1`, `--stop --stall 10`, `--stop --question-age 10`, `--stop --merge-age 10`, `--unknown`, and extra positional arg | exit code; stderr; recursive directory snapshot | exit 2; stderr contains `usage: factory serve`; zero files touched | example | inner loop | none |
| `R1.AC8` | compiled `factory serve --detach` with telemetry disabled and in a second run with telemetry enabled against `telemetrytest.Collector` | exit code; stdout; child session/pgid (`syscall.Getpgid(pid) == pid`); `state/serve.lock`/`serve.pid`/`serve.log`; `state/telemetry/` | exit 0; stdout `serve: started (pid <N>)`; child alive in own session holding `serve.lock` with `serve.pid == <N>`; `serve.log` written; disabled leaves `state/telemetry/` absent; enabled holds `daemon.lock` with `daemon.pid == <N>` | end-to-end (real OS `Setsid` session, `flock`, and process lifecycle) | inner loop | controllability (`StartOptions.Executable`/`Now`/`After` seams for startup/timeout paths) |
| `R1.AC9` | run compiled `factory serve --detach` twice while first runs, and third time after removing `state/serve.pid` | exit codes; stdout; `state/serve.pid`; first process liveness | second exits 0 printing `serve: already running (pid <N>)` leaving `serve.pid` unchanged; third exits 0 printing `serve: already running (pid unknown)`; first stays alive | end-to-end (cross-process `flock` exclusion) | inner loop | none |
| `R1.AC10` | (a) standalone daemon holds `daemon.lock`, run `factory serve --detach`; (b) `StartDetached` with failing script and hanging child+grandchild script with short real-clock options (`StartTimeout: 100ms`, `ReapGrace: 50ms`, `PollInterval: 5ms`) | exit code/error; stdout; stderr; `serve.pid`/`serve.lock`; daemon liveness; unready child & grandchild `kill(pid, 0)` | (a) exit 1, empty stdout, stderr names daemon PID + `factory telemetry stop`, `serve.pid` absent, `serve.lock` unlocked, daemon undisturbed; (b) error naming `state/serve.log`, child & grandchild `ESRCH`, `serve.lock` unlocked | contract | inner loop | controllability (child binary & startup/reap bounds): closed by `StartOptions.Executable`/`StartTimeout`/`ReapGrace`/`PollInterval` seams |
| `R1.AC11` | (a) compiled `factory serve --stop` against detached `serve` (telemetry disabled, and telemetry enabled with `telemetrytest.Collector` `Started`/`Release`); (b) `serve.Stop` against `SIGTERM`-ignoring child with short real-clock options (`OTEL_EXPORTER_OTLP_TIMEOUT=50`, `Grace: 50ms`, `KillGrace: 500ms`, `PollInterval: 5ms`) | exit code; stdout; `serve.pid`/`daemon.pid`; `serve.lock`/`daemon.lock`; collector payloads; child `kill(pid, 0)` | exit 0 printing `serve: stopped (pid <N>)`; waits for `Release` before returning; 0 final roots; PIDs absent and locks unlocked; stubborn child killed via `SIGKILL` (`ESRCH`) | end-to-end (real OS signals, `flock` release, and `SIGKILL` escalation) | inner loop | controllability (grace timeouts): closed by `StopOptions.Grace`/`KillGrace`/`PollInterval` seams |
| `R1.AC12` | `factory serve --stop` in folder without `state/`, with `state/` unlocked, and with stale `state/serve.pid` (telemetry enabled and disabled) | exit code; stdout; directory listing of factory and `state/` | exit 0 printing `serve: not running`; stale `serve.pid` removed; zero directories or files created | example | inner loop | none |
| `R1.AC13` | `serve.Stop` / `factory serve --stop` while `state/serve.lock` is held with (a) missing/malformed `state/serve.pid`, (b) valid reaped PID while test holds `flock` past `termWait + killGrace` on `clocktest.Clock` | exit code/error; stdout; stderr; `state/serve.pid` preservation | exit 1, empty stdout, stderr names cause, existing `state/serve.pid` preserved | example | inner loop | controllability (grace timeouts): closed by `StopOptions.Now`/`After`/`Grace`/`KillGrace` seams |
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
| `R6.AC1` | inspect `SKILL.md` workflow sections and run `bash tests/lint.sh` | `SKILL.md` contents; `tests/lint.sh` exit code and output | `SKILL.md` names `bin/factory serve` alongside `bin/factory agents up`, `bin/factory status`, `bin/factory serve --detach`, and `bin/factory close`; `tests/lint.sh` exits 0 | example | inner loop | none |
| `R6.AC2` | inspect `references/running.md` (sections 10 & 11) and `README.md` (Telemetry) and run `bash tests/lint.sh` | document contents; `tests/lint.sh` exit code and output | documents state `agents up` starts `serve` detached (enabled or disabled), `status` reports it, `close` stops it, `serve --detach` restarts it, `telemetry daemon` stays standalone; `tests/lint.sh` passes all checks | example | inner loop | none |
| `R6.AC3` | inspect `assets/factory/PLAN.md` and run `bash tests/lint.sh` | `assets/factory/PLAN.md` contents; `tests/lint.sh` exit code and output | `PLAN.md` names `bin/factory agents up`, `bin/factory serve`, `bin/factory status`, `bin/factory close`, and `bin/factory serve --detach`; `tests/lint.sh` passes all checks | example | inner loop | none |

Gaps and resolutions:
- `R1.AC4`: controllability gap (in-flight telemetry export timing and real Herdr child PIDs) — closed by using `telemetrytest.Collector`'s `Started`/`Release` barrier (released only after sending `SIGTERM`/`SIGINT`, verifying committed `cursors.json`/`lifecycle.json`/`last.json`) and a portable POSIX fake `herdr` script writing `$$` then `exec sleep 60` in `t.TempDir()` (`Verification Plan`). State: **accepted**.
- `R1.AC8`, `R1.AC10`: controllability gap (detached child binary, startup readiness timeout, and process-group reap cleanup) — closed by `StartOptions.Executable`, `StartOptions.StartTimeout`, `StartOptions.ReapGrace`, `StartOptions.PollInterval`, `StartOptions.Now`, and `StartOptions.After` in `internal/serve/lifecycle.go` (`Architecture — Detached startup and clean stop`, `Testability seams`), using short real-clock options for real-child hang cleanup alongside a compiled-binary `Setsid` test. State: **accepted**.
- `R1.AC11`, `R1.AC13`: controllability gap (`SIGTERM` grace and `SIGKILL` escalation timeouts without whole-second waits) — closed by `StopOptions.Now`, `StopOptions.After`, `StopOptions.Grace`, `StopOptions.KillGrace`, and `StopOptions.PollInterval` in `internal/serve/lifecycle.go` (`Architecture — Detached startup and clean stop`, `Testability seams`), using short real-clock options for real-child `SIGKILL` escalation (`R1.AC11`) and `clocktest.Clock` for deterministic stuck-lock timeout verification (`R1.AC13`). State: **accepted**.
- `R2.AC1`, `R2.AC4`, `R3.AC1`–`R3.AC12`, `R4.AC1`–`R4.AC10`, `R5.AC2`, `R5.AC3`: controllability gap (wall-clock timers, environment settings, and Herdr client calls) — closed by `Deps.Now`, `Deps.After`, `Deps.Zone`, `Deps.LookupEnv`, `Deps.Herdr`, `Deps.OnReady`, and `Deps.OnLoop` seams (`Architecture — Testability seams`). State: **accepted**.
- `R2.AC3`: controllability gap (process env read by `notify.Send` -> `spool.EmitLog` via `os.LookupEnv` bypassing `Deps.LookupEnv`) — closed by `t.Setenv` / `os.Unsetenv` with real `notify.Send` (`Deps.Notify == nil`) alongside `Deps.Now`/`After` (`Verification Plan`). State: **accepted**.
- `R2.AC2`: controllability gap (simultaneous `daemon.lock` startup race) — closed by `Deps.RunTelemetry` seam in `internal/serve/run.go` (`Architecture — Testability seams`) alongside a real-lock test. State: **accepted**.
- `R5.AC5`: controllability gap (desktop and Herdr notifier failures and `FACTORY_NOTIFY_SILENT`) — closed by `Deps.Desktop` and `Deps.Herdr` seams wired into real `notify.Send` plus `t.Setenv` split across two separate runs (non-silent failing notifiers vs silent mode) (`Architecture — Testability seams`, `Verification Plan`). State: **accepted**.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `internal/serve/lock.go` (`AcquireLock`, `ServeLock.Release`, `ProbeServe`, `ReadServePID`, `RemoveServePID`), `internal/serve/lifecycle.go` (`StartDetached`, `Stop`), `internal/serve/run.go` (`Run` startup and `SIGTERM`/`SIGINT` shutdown), `internal/cli/serve.go` (`--help`, `--detach`, `--stop`, flag validation, `c.caller("serve")`, `state/` check); proven by `TestServeCLI_R1_AC*` and `TestServe_R1_AC*` including real-process signal/detach/stop tests |
| `R2` | `internal/serve/run.go` (`telemetry.ReadSettings`, `DisabledReason`, `ProbeDaemon`, `lifecycle.RunLoop` goroutine, `DaemonRunningError`, isolated watch loop); proven by `TestServe_R2_AC*` and `TestServeCLI_R2_AC*` against `telemetrytest.Collector` |
| `R3` | `internal/serve/watch.go` (`WatchState.Observe`, `Lose`, `Due`, `Log`, `AlertStall`), `internal/serve/run.go` (`reconcilePanes`, per-agent `watchAgent` `AgentGet` + `AgentWait` goroutines, Herdr error isolation); proven by `TestServeWatch_R3_AC*` and `TestServe_R3_AC*` |
| `R4` | `internal/serve/watch.go` (`OpenMerges`, `LastResumeSeq`, `WatchState.Due`, `Log`, `AlertQuestion`, `AlertMerge`), `internal/serve/run.go` (`pollLog` direct `board/events.jsonl` reader, zero Herdr / zero `state/cursors/` dependency); proven by `TestServeWatch_R4_AC*` and `TestServe_R4_AC*` |
| `R5` | `internal/serve/lock.go` (`WriteAtomic`), `internal/serve/watch.go` (strict `ReadWatchState`), `internal/serve/run.go` (fault-tolerant `pollLog`, read-only log/view/cursor invariant, `internal/notify` integration); proven by `TestServeWatch_R5_AC*` and `TestServe_R5_AC*` |
| `R6` | `SKILL.md` (Steps 3, 4, 7), `references/running.md` (sections 10 & 11), `README.md` (Telemetry), and `assets/factory/PLAN.md` (`## Team`); verified by `R6.AC1`–`R6.AC3` doc assertions and `bash tests/lint.sh` |
| `NFR1` | Zero `require` in `go.mod`, injected `Deps`/`StartOptions`/`StopOptions` seams, zero whole-second sleeps, `gofmt -l .`, `go vet ./...`, `go test -race ./...`, `GOOS=darwin go build` |
| `NFR2` | Single `runCtx` cancellation tree (`cancelRun` -> `calls.Wait()` -> `<-telDone` -> persist -> unlock) and contention-free `StartDetached`/`Stop`, proven with `-race` and real-process `SIGTERM`/`SIGINT`/detach/stop tests |
| `NFR3` | Early `telemetry.DisabledReason` check skips `ProbeDaemon` and `lifecycle.RunLoop`, leaving `state/telemetry/` absent/untouched across foreground, `--detach`, and `--stop` (`R1.AC8`, `R1.AC12`, `R2.AC3`) |
| `NFR4` | Independent watch loop goroutine, asynchronous per-agent Herdr goroutines, and direct `board/events.jsonl` reading without Herdr or `state/cursors/` (`R4.AC8`, `R3.AC10`, `R2.AC4`) |
| `NFR5` | Persisted `WatchState` (`Spell.Reported`, `Questions`, `Merges`) written atomically on every notification and on clean shutdown (`R3.AC4`, `R4.AC3`, `R4.AC6`, `R5.AC1`, `R5.AC5`) |
| `NFR6` | Per-agent `watchAgent` calls `AgentGet` once then blocks on `AgentWait` (`24h` timeout) with zero polling and zero `agent list` calls (`R3.AC7`) |
| `NFR7` | `factory telemetry daemon`, `factory wait`, and `factory notify` remain intact and standalone; `internal/serve` exposes `ProbeServe`, `ReadServePID`, `StartDetached`, and `Stop` (`C2`) |
| `C1` | Depends on M's `register(...)` and L's `lifecycle.RunLoop`/`ErrDaemonAlreadyRunning`, already on `origin/main` |
| `C2` | Exposes `ProbeServe`, `ReadServePID`, `StartDetached`, and `Stop` in `internal/serve/` (reused by `internal/cli/serve.go` and `internal/closing`; `internal/status` probes `state/serve.lock` directly read-only to avoid a Go import cycle), leaving `factory telemetry daemon`, `factory wait`, and `factory notify` intact |
| `C3` | Uses `internal/eventlog`, `internal/board`, `internal/round`, `internal/herdr`, and `internal/notify` directly |
| `C4` | Introduces zero new OTel settings, zero new OTel signals, and zero vendor/machine-specific references; collector payloads unchanged |
| `C5` | All tests use `t.TempDir()`, fake Herdr/desktop seams, and `127.0.0.1` only; `tests/lint.sh` passes; full `tests/run.sh` runs at integration |
| `C6` | Updates `SKILL.md`, `references/running.md`, `assets/factory/PLAN.md`, and `README.md` under `R6` without editing `CHANGELOG.md` |
