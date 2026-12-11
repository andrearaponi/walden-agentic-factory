---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-11T20:01:50Z
last_modified: 2026-12-11T20:01:50Z
approved_fingerprint: sha256:356cded0bdf280daabc7de8160cd76ea6fccd6a2f1920b7bfc746a757c6f1529
source_requirements_approved_at: 2026-12-11T19:41:52Z
source_requirements_fingerprint: sha256:febfd6c549299b09bebd1b4cb296a140cdc84ed0b29d0c9203418a7185dcf035
---

# Feature Design

<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-11, for the stage-4 revision go-lifecycle-and-daemon -->

## Architecture

Stage 4 moves factory lifecycle telemetry and the telemetry daemon from Python (`scripts/telemetry_sampler.py`, `scripts/telemetry_board.py`, `scripts/telemetry_phases.py`, `scripts/telemetry_daemon.py`) into Go using the Go standard library only (`go.mod` stays at `go 1.22` with zero `require`). It builds directly on `otel-core-and-exporter` (`internal/telemetry`) without modifying any file of `otel-core-and-exporter` or `command-registration`.

The Markdown-rebuilding code (`telemetry_board.py` and `telemetry_phases.py`) is not ported: `board/events.jsonl` is folded directly via `internal/board` (`board.DecodeLine` and `board.Apply`) with a persisted sequence cursor, so event-derived gauges (`factory.items`, `factory.questions.blocking`, `factory.questions.non_blocking`), `item.phase` spans, and board logs (`operator.question`, `operator.decision`, `review.finding.opened`, `review.finding.closed`, `retro.signal`) carry exact UTC event timestamps `e.At`, and `board/events.jsonl` itself provides the append-only phase timeline with no separate `phases.jsonl` file. Live machine gauges (`factory.agents`, `factory.lock.held_seconds`, `factory.disk.free_gb`, `factory.disk.min_free_gb`, `factory.attention.count`) and `factory.attention` logs come from calling `internal/status.Read` in-process during each live sample.

### Package layout

| File | Responsibility |
| --- | --- |
| `internal/telemetry/lifecycle/state.go` | `LifecycleState` (`state/telemetry/lifecycle.json`, strict 4-key schema), `LoadLifecycle` and `UpdateLifecycle` (serialized under short-lived `state/telemetry/lifecycle.lock`, corrupt/invalid JSON renamed to `lifecycle.json.bad`, `R9.AC3`, atomic `telemetry.WriteWhole`), `LockSample` (`state/telemetry/sample.lock`, `R9.AC4`), `NormalizePhase`, `PhaseSpanID` (exact integer `formatSec6`), `GaugeKey` |
| `internal/telemetry/lifecycle/events.go` | `PhaseTimeline`, `PhaseTransition`, `FoldTimeline` (`R12`, direct read-only `\n`-line fold via `board.DecodeLine`/`board.Apply` with sequence-gap tolerance), `PhaseAt` (`R13`), `PhaseEntryAt` (`R14`), `EventSource` implementing `telemetry.Source` (`Name() == "lifecycle"`, `Order() == 10`) registered via `telemetry.RegisterSource`, emitting event-derived gauges (`R3.AC1`, `R3.AC3`, `R3.AC4`, `R3.AC11`), `item.phase` spans (`R4`), and board logs (`R5`–`R7`, `R14`) at exact UTC event timestamps `e.At` |
| `internal/telemetry/lifecycle/sample.go` | `LiveSampleOptions`, `RunSample` (in-process `internal/status.Read` bounded by 60 s on injected clock, `R2`, `R3.AC2`, `R3.AC5`–`R3.AC12`, `R8`), plus standalone helpers `AttachSessionPhase` (`R13`), `ClaudeCostSnapshot`, `ClaudeCostDelta`, `ClaudeCostSnapshotFromTotals`, and `EmitResponseMetrics` (`R15`–`R18`) |
| `internal/telemetry/lifecycle/daemon.go` | Exported reusable `RunLoop(ctx, factoryDir, LoopOptions)` (shared by the standalone daemon AND `factory serve`), `StartDaemon` (`StartOptions`), `StopDaemon` (`StopOptions`), `TryLockDaemon` (`state/telemetry/daemon.lock`), `WritePID`/`RemovePID` (`state/telemetry/daemon.pid`), `DaemonLog` (`state/telemetry/daemon.log`) (`R2.AC4`, `R2.AC9`, `R20`) |
| `internal/cli/telemetry_daemon.go` | Imports `internal/telemetry/lifecycle` (linking `EventSource` `Order=10` into `bin/factory`) and registers `factory telemetry daemon [--interval <sec>] [--sample-interval <sec>] [--foreground]`, `factory telemetry stop`, and `factory telemetry sample` via item M's `register(...)`, modifying zero existing CLI or `internal/telemetry` files |

Legacy Python files (`scripts/telemetry*.py`, `scripts/session-costs.py`), `tests/lifecycle.test.sh`, `internal/agents/telemetry.go`, `internal/closing/telemetry.go`, `references/running.md`, and `SKILL.md` stay untouched in this revision (`C6`, `C9`, `C11`).

```
bin/factory telemetry daemon [--interval 5] [--sample-interval 60]
  └─ spawns detached `bin/factory telemetry daemon --foreground ...` (Setsid, daemon.lock, daemon.pid)
       └─ lifecycle.RunLoop(ctx, factoryDir, opts)  ◄── also called in-process by `factory serve` (item V)
            ├─ at start & every --sample-interval (60 s):
            │    RunSample ─► sample.lock ─► internal/status.Read (60 s cap)
            │              ─► appends live gauges + factory.attention to state/telemetry/events.jsonl
            │              ─► UpdateLifecycle (lifecycle.lock: LivePoints, Attention -> WriteWhole)
            └─ every --interval (5 s):
                 telemetry.ExportPass (under export.lock):
                   ├─ X: exportSpool (events.jsonl, incl. live sample records + lock/code metrics)
                   ├─ L (Order=10): EventSource ─► board/events.jsonl from LastSeq
                   │                ─► item.phase spans, board logs (R5-R7, R14), event gauges (R3)
                   │                ─► UpdateLifecycle (lifecycle.lock: LastSeq -> WriteWhole)
                   ├─ H (Order=15): commits Source ─► wt/ new commits + commits.txt (owned by H)
                   └─ S (Order=20): sessions Source ─► pi/Claude spans (and L hooks when bridged)
```

### Boundaries with H (`script-event-hooks`), S (`agent-session-tracing`), V (`factory-serve`), and E (`telemetry-out`)

- **Boundary with H (`script-event-hooks`)**: H owns `factory.git.commit` (`script-event-hooks#R11`), `state/telemetry/commits.txt`, and the code counters (`script-event-hooks#R12`) via its own `internal/telemetry/commits` subpackage (`Source` at `Order: 15`, blank-imported by `internal/cli/telemetry_commits.go`). L does NOT port `_commit_records` or touch `commits.txt`. Because L's `RunLoop` invokes `telemetry.ExportPass`, H's `commits` source runs automatically inside the daemon loop with zero duplication. H also keeps `state/telemetry/events.jsonl` active (Option H1), so `RunSample` appends live-state gauge and `factory.attention` spool record v1 lines there without sending HTTP requests (`R2.AC2`), and `ExportPass` delivers them through X's `exportSpool`.
- **Boundary with S (`agent-session-tracing`)**: L does NOT depend on S's branch and has zero imports of `internal/telemetry/sessions`. L builds and passes all 103 proofs standalone:
  - `lifecycle.ReadPhaseTimeline(factoryDir)` + `lifecycle.AttachSessionPhase(timeline, &rec)` proves `R13.AC1`–`R13.AC3` directly on session `telemetry.Record` values through `telemetry.ExportPass` and `telemetrytest.Collector`.
  - `lifecycle.ClaudeCostDelta`, `lifecycle.ClaudeCostSnapshotFromTotals`, and `lifecycle.EmitResponseMetrics(ctx, pass, records, endedClaude)` prove `R15.AC1`–`R18.AC2` directly on `gen_ai.chat` `telemetry.Record` fixtures and `ClaudeCostSnapshot` values through `pass.PostResponseMetrics` and `telemetry.CostRecord`.
  - **How S and L meet at integration** (Queue order `M -> X -> S -> L -> H -> C -> V -> D -> E -> R`, where S is merged before L): `lifecycle.ClaudeCostSnapshot` matches S's `sessions.ClaudeCostSnapshot` (`Agent`, `Item`, `WhenNano`, `Amount`) field-for-field. Once both S and L are in the same tree (either when L merges S before delivery or in item D `otel-docs-and-integration-tests` when combining X+S+L+H), a 12-line bridge file `internal/cli/telemetry_lifecycle_sessions.go` imports both `internal/telemetry/sessions` and `internal/telemetry/lifecycle` and wires `sessions.RegisterPhaseResolver(lifecycle.PhaseResolver)` and `sessions.RegisterResponseMetricsHook(...)` (converting `*sessions.ClaudeCostSnapshot` via direct struct conversion `lifecycle.ClaudeCostSnapshot(*ended)` with zero float-to-string-to-Rat round-trips) in `init()`, touching zero files of X, S, or L.
- **Boundary with V (`factory-serve`)**: `lifecycle.RunLoop(ctx, factoryDir, opts)` is an exported blocking function that acquires `state/telemetry/daemon.lock`, writes `state/telemetry/daemon.pid`, runs the sample + export loop until `ctx` cancels, finishes any in-flight export pass cleanly, removes `daemon.pid`, and releases `daemon.lock`. `factory serve` calls `lifecycle.RunLoop` in a goroutine alongside its watches, while `factory telemetry daemon` and `factory telemetry stop` stay standalone commands so Python can leave even without V.
- **Boundary with E (`telemetry-out`)**: `internal/agents/telemetry.go` (`factory agents up`) and `internal/closing/telemetry.go` (`factory close`) keep invoking the Python script until E switches them to `bin/factory telemetry` and removes the Python scripts and tests. `internal/status/telemetry.go` already reads `state/telemetry/daemon.lock`, `daemon.pid`, `cursors.json`, and `last.json` in the exact format L preserves (`C12`).

### Event-log source (`Order: 10`, `R3.AC1`, `R3.AC3`, `R3.AC4`, `R4`–`R7`, `R9`, `R12`–`R14`)

`internal/telemetry/lifecycle/events.go` registers `eventSource` (`Name() == "lifecycle"`, `Order() == 10`) via `telemetry.RegisterSource` in `init()`.

**`Source` no-op invariant and resilient read-only log scan**:
1. Read `filepath.Join(cfg.Factory, "board", "events.jsonl")` strictly read-only via `os.ReadFile` (never acquiring `state/events.lock`, never modifying `board/events.jsonl`, ignoring `board/STATUS.md`, `R9.AC5`, `R12.AC3`–`R12.AC5`). If `os.ReadFile` returns ANY error (`ENOENT`, `EISDIR`, `EACCES`, etc.) or empty bytes, return `nil` immediately with **zero HTTP requests and zero file writes** (`R9.AC5`).
2. Split into complete `\n`-terminated lines (ignoring any trailing non-`\n`-terminated cut bytes, `R9.AC5`, `R12.AC4`) and fold in one pass using `event-log`'s exact `board.DecodeLine` and `board.Apply` validator without editing `internal/round/round.go`. For each complete line: decode via `board.DecodeLine(line)`; on decode error, skip. Before calling `board.Apply(st, e)`, save `prevSeq := st.LastSeq` and, whenever `e.Seq > st.LastSeq`, set `st.LastSeq = e.Seq - 1`; if `board.Apply(st, e)` returns an error, restore `st.LastSeq = prevSeq` and skip. Unlike `round.Folder.ReadLog()` (which assigns `state.LastSeq = int64(lineIndex)` and fails on unreadable files), this tolerates BOTH in-place corrupted lines (sequence gaps such as `seq 3` -> `seq 5`) AND inserted corrupt/invalid lines (such as `seq 3`, `not json`, `seq 4`, `R12.AC4`) while still validating every event with `board.Apply` (`R6.AC9`, `R9.AC5`).
3. If zero valid events were applied, return `nil` immediately with zero HTTP requests.
4. Load `LifecycleState` via `LoadLifecycle(pass.StateDir, true)` (acquires short-lived `state/telemetry/lifecycle.lock` for the microsecond read/optional `.bad` rename, then releases it immediately, `R9.AC3`).
5. Let `maxSeq` be the last valid event's `Seq`. If `maxSeq < state.LastSeq` (log was replaced/truncated), treat effective cursor as `0`. If `maxSeq <= state.LastSeq`, return `nil` immediately with **zero HTTP requests** (`Source` no-op invariant).

**Single-pass deterministic fold from `seq 1`** (`FoldTimeline` + record emission for `e.Seq > lastSeq`):
Walking valid events from `seq 1` rebuilds the complete phase timeline and in-memory open state (items and their entry timestamps, open question asked timestamps/items/blocking flags, open findings keyed by `findingKey{item, id}`, phase counts, question counts) in milliseconds without any separate `phases.jsonl` file (`R12.AC1`–`R12.AC3`). Every event timestamp `e.At` is parsed via `time.Parse(time.RFC3339Nano, e.At)` into exact UTC `uint64` nanoseconds (`R3.AC10`, `R4.AC4`, `R5.AC4`, `R5.AC10`, `R6.AC6`, `R7.AC3`).

- **Phase normalization (`NormalizePhase`)**: strips `*`, `` ` ``, `_`, collapses whitespace, lowercases, matches the prefix from `queued`, `preparation`, `reproduction`, `spec`, `round 0`, `implementation`, `review`, `delta`, `ready`, `integrated`, `delivered`, `merged`, `done`, `dropped` (else `other`), and replaces space with `_` (`round 0` -> `round_0`).
- **`PhaseSpanID(roundID, item string, enterNano uint64, phase string) string`**: `telemetry.SHA("item.phase\x00" + roundID + "\x00" + item + "\x00" + formatSec6(enterNano) + "\x00" + phase, 16)` where `formatSec6(enterNano)` uses exact integer arithmetic `fmt.Sprintf("%d.%06d", enterNano/1_000_000_000, (enterNano%1_000_000_000)/1_000)` (never `float64` `%.6f`, avoiding 1 µs rounding drift on 16-digit timestamps; deterministic across resets, `R4.AC8`, `R14.AC3`).
- **`PhaseTimeline` (`R12`, `R13`, `R14`)**: records `PhaseTransition{TimeNano, Item, From, To}` whenever an event puts an item into a normalized phase different from its previous phase (`item.added` enters `queued` with `From == ""`; intra-phase events such as `spec (requirements)` -> `spec (design)` record no transition, `R12.AC2`). `PhaseEntryAt(item, nano)` binary-searches the item's transitions for the last transition with `TimeNano <= nano`.
- **Per-event records emitted when `e.Seq > lastSeq`**:
  - **Phase transitions (`R4`) & `factory.items` (`R3.AC1`, `R3.AC11`)**: whenever applying `e` adds an item or changes any item's normalized phase (including `delivery.merged` moving multiple `integrated` items to `delivered` in one event), emit one `item.phase` span for each item that left a previous phase `prev` (entered at `prevAt`): `StartNano = prevAt`, `EndNano = max(eNano, prevAt)`, `SpanID = PhaseSpanID(rid, item, prevAt, prev)`, `ParentSpanID = telemetry.ItemSpanID(rid, item)` (`R4.AC7`), `Item = item` (`R4.AC5`), `Attrs = {"factory.item.id": item, "factory.item.phase": prev, "factory.item.next_phase": next, "factory.item.phase.entry_seen": true, "factory.scope": "item"}` (`R4.AC1`–`R4.AC9`). Also emit `factory.items` (`{item}`) gauge points at `eNano` for every phase with count > 0 plus one zero-closing point (`0`) at `eNano` for any phase whose count dropped from > 0 to 0 (`R3.AC1`, `R3.AC11`).
  - **Questions & decisions (`R3.AC3`, `R3.AC4`, `R5`, `R14`)**:
    - On `log.opened`: emit `factory.questions.blocking = 0` and `factory.questions.non_blocking = 0` (`{question}`) at `eNano`.
    - On `question.asked`: emit ONLY `factory.questions.blocking` when `blocking == true`, or ONLY `factory.questions.non_blocking` when `blocking == false`, with the updated open count at `eNano` (`R3.AC3`, `R3.AC4`); emit `operator.question` log (`INFO`, `body = "question " + numStr`, `TimeNano = eNano`, `Item = e.Item`, `Attrs = {"event.name": "operator.question", "operator.question.number": numStr, "operator.question.blocking": blocking, "operator.question.by_default": defaultText != ""}`, `Content = {"operator.question.text": questionText}`) enriched with `R14` item/phase/`SpanID` when `Item != ""`.
    - On `question.answered`: emit ONLY `factory.questions.blocking` when the answered question had `blocking == true`, or ONLY `factory.questions.non_blocking` when `blocking == false`, with the updated open count at `eNano` (`R3.AC3`, `R3.AC4`); emit `operator.decision` log (`INFO`, `body = "decision of question " + numStr`, `TimeNano = eNano`, `Item = askedItem`, `Attrs = {"event.name": "operator.decision", "operator.question.number": numStr, "wait_seconds": nonNegWholeSec(eNano, askedNano), "operator.decision.outcome": outcome}`, `Content = {"operator.decision.text": answerText}`, where `outcome` is `"changed"` if `changed == true` else `"as recommended"` and `nonNegWholeSec(end, start)` returns `max(int64(0), (int64(end)-int64(start))/1_000_000_000)` without `uint64` underflow, `R5.AC8`) enriched with `R14` when `askedItem != ""`.
    - On `decision`: emit `operator.decision` log (`INFO`, `body = "decision"`, `TimeNano = eNano`, `Item = ""` preserving 0.6.0 `R5.AC11` parity, `Attrs = {"event.name": "operator.decision"}`, `Content = {"operator.decision.text": decisionText}`).
  - **Findings (`R6`, `R14`)**: open findings are keyed by `findingKey{item, id}` (avoiding collisions across items or integration reviews with `item == ""`) and store `{Severity, Owner, Round, Title, OpenedNano}`.
    - On `review.round`: for each entry in `findings`, record `openFindings[findingKey{e.Item, id}]` and emit `review.finding.opened` (`TimeNano = eNano`, `Item = e.Item`, `body = "finding " + id + " opened"`, `Severity = "WARN"` if `blocker`/`major` else `"INFO"`, `Attrs = {"event.name": "review.finding.opened", "review.finding.id": id, "review.finding.severity": sev, "review.finding.owner": owner, "review.finding.state": "open", "review.round": roundInt}`, `Content = {"review.finding.text": title}`) with `R14` enrichment when `Item != ""`. For each ID in `closes`, look up and delete `openFindings[findingKey{e.Item, id}]` and emit `review.finding.closed` (`TimeNano = eNano`, `Item = e.Item`, `body = "finding " + id + " closed"`, `Severity = "INFO"`, `Attrs = {"event.name": "review.finding.closed", "review.finding.id": id, "review.finding.severity": open.Severity, "review.finding.owner": open.Owner, "review.finding.state": "closed", "review.round": open.Round, "review.finding.resolution_seconds": nonNegWholeSec(eNano, open.OpenedNano)}`, `Content = {"review.finding.text": open.Title}`) with `R14` enrichment when `Item != ""` (`R6.AC2`, `R6.AC3`, `R6.AC5`, `R6.AC7`, `R6.AC8`).
    - On `finding.closed` / `finding.left`: look up and delete `openFindings[findingKey{e.Item, id}]` and emit `review.finding.closed` with the exact same attributes, `body = "finding " + id + " closed"`, `Severity = "INFO"`, `review.finding.state = "closed"` or `"left"`, `review.finding.resolution_seconds = nonNegWholeSec(eNano, open.OpenedNano)`, `Content = {"review.finding.text": open.Title}`, and `R14` enrichment when `Item != ""`.
    - Invalid finding transitions in `board/events.jsonl` are rejected and skipped by `board.Apply`, emitting zero logs (`R6.AC9`).
  - **Signals (`R7`)**:
    - On `signal`: emit `retro.signal` (`INFO`, `TimeNano = eNano`, `Item = ""`, `body = "signal from " + e.Actor`, `Attrs = {"event.name": "retro.signal", "retro.who": e.Actor, "retro.source": source}`, `Content = {"retro.fact": fact}`).
  - **`R14` enrichment helper**: for any board log with `Item != ""`, sets `Attrs["factory.item.id"] = Item`; if `entry, ok := timeline.PhaseEntryAt(Item, TimeNano); ok`, sets `Attrs["factory.item.phase"] = entry.To` and `SpanID = PhaseSpanID(rid, Item, entry.TimeNano, entry.To)` (`R14.AC1`–`R14.AC4`).

**Delivery and cursor advance**: spans post via `pass.PostRecords(ctx, spans, 0)`, logs post in chunks (`<= BatchRecords` / `BatchBytes`) via `telemetry.Post(ctx, "logs", telemetry.Payload("logs", otlpLogs, cfg), cfg)`, and metrics post in chunks via `telemetry.Post(ctx, "metrics", telemetry.Payload("metrics", otlpMetrics, cfg), cfg)`. ONLY after every HTTP request returns 2xx does `eventSource` call `pass.WidenTree(spans)`, `pass.SaveCursors()`, and `UpdateLifecycle(pass.StateDir, func(s *LifecycleState) { s.LastSeq = maxSeq })` (acquiring short-lived `state/telemetry/lifecycle.lock`, re-loading current `lifecycle.json`, updating ONLY `LastSeq`, and writing via `telemetry.WriteWhole` — never acquiring `sample.lock`, so `ExportPass` never stalls behind `status.Read` and never clobbers `RunSample`'s `LivePoints`/`Attention`, `R9.AC1`, `R9.AC4`). On any HTTP failure, `LastSeq` stays unchanged so the next cycle retries cleanly with identical deterministic IDs.

### Live status sampling (`R2`, `R3.AC2`, `R3.AC5`–`R3.AC12`, `R8`)

`internal/telemetry/lifecycle/sample.go` implements in-process live machine sampling with zero subprocesses:

```go
type LiveSampleOptions struct {
	LookupEnv  func(string) (string, bool)                                                       // nil: os.LookupEnv
	Now        func() time.Time                                                                  // nil: time.Now
	After      func(time.Duration) <-chan time.Time                                              // nil: time.After
	Zone       *time.Location                                                                    // nil: view.MachineZone()
	Timeout    time.Duration                                                                     // <= 0: 60s (NFR7)
	StatusRead func(ctx context.Context, dir string, opts status.Options) (*status.Result, error) // nil: status.Read
	StatusOpts *status.Options                                                                   // optional overrides (Herdr, DiskFree, HerdrEnv, Audience)
}
```

`RunSample(ctx context.Context, factoryDir string, opts LiveSampleOptions) (count int, disabled bool, err error)`:
1. Checks `telemetry.ReadSettings` + `telemetry.DisabledReason`: when disabled, returns `(0, true, nil)` touching nothing under `state/telemetry/` (`R1.AC1`, `R1.AC4`, `NFR2`).
2. Calls `telemetry.EnsureState(stateDir)` and acquires exclusive `flock` on `state/telemetry/sample.lock` (serializing concurrent `RunSample` calls only; never acquired by `EventSource`, `R9.AC4`).
3. Loads `LifecycleState` via `LoadLifecycle(stateDir, true)` (briefly holds `state/telemetry/lifecycle.lock` for the read and optional `.bad` rename, then releases `lifecycle.lock` before `status.Read`, `R9.AC3`).
4. Reads `moment := now()` (`R3.AC10`). Populates `statusOpts := status.DefaultOptions()`, parses `checkSec, lowDiskGB, lockStaleMin, err := status.ParseEnvLimits(getenv)` (where `getenv` wraps `opts.LookupEnv`; invalid value fails the status reading cleanly per `R2.AC6`), sets `statusOpts.CheckSeconds = checkSec`, `statusOpts.LowDiskGB = lowDiskGB` (`R3.AC12`), `statusOpts.LockStaleMin = lockStaleMin`, `statusOpts.HerdrEnv = (getenv("HERDR_ENV") == "1")`, `statusOpts.WithTelemetry = false`, `statusOpts.Now = now`, `statusOpts.After = after`, `statusOpts.Zone = zone`, and then overlays any non-nil/explicit test overrides from `opts.StatusOpts` (`Herdr`, `DiskFree`, `Audience`, and `HerdrEnv` if true).
5. Runs `statusRead(statusCtx, factoryDir, statusOpts)` with `Timeout` (default 60 seconds, bounded via `opts.After(timeout)` canceling `statusCtx` on expiry so a hanging status check stops cleanly with zero leaked goroutines, `R2.AC6`, `NFR7`).
6. On failure or timeout: writes zero live gauges and zero `factory.attention` logs, preserves `LivePoints` and `Attention`, and returns `(0, false, fmt.Errorf("factory status failed (%s)", why))` (`R2.AC6`, `R2.AC8`). Event-log export in `EventSource` is completely independent and unaffected (`R2.AC7`).
7. On success:
   - Builds spool record v1 lines at `moment`:
     - `factory.agents` (`{agent}`): one point per `a` in `data.Agents`, attrs `agent.name`, `agent.role` (when non-empty), `agent.status`, integer value `1` (`R3.AC2`);
     - `factory.lock.held_seconds` (`s`): one point per `r` in `data.Resources` with `r.State == "held"` whose `r.Owner` field 2 parses as UTC `2006-01-02T15:04:05Z` or `2006-01-02T15:04:05` (`R3.AC5`, `R3.AC6`), attrs `lock.resource = r.Name`, `lock.held_by = r.By`, value `max(0.0, round3(moment - since))` formatted as a JSON number with an explicit decimal point (e.g. `120.0`, appending `".0"` when neither `'.'` nor `'e'`/`'E'` is present) so X's `ToMetric` classifies it as `asDouble` (matching `scripts/telemetry_sampler.py:201,372`);
     - `factory.disk.free_gb` (`GBy`): `data.DiskFreeGB` formatted with an explicit decimal point (`asDouble`, `R3.AC7`);
     - `factory.disk.min_free_gb` (`GBy`): integer `lowDiskGB` (`R3.AC12`);
     - `factory.attention.count` (`{line}`): integer `len(data.Attention)` (`R3.AC8`).
   - **Zero-closing (`R3.AC11`)**: for every `GaugeKey` in `state.LivePoints` absent from `currentLivePoints`, emits one gauge record at `moment` with value `0` (integer) or `0.0` (decimal-point `asDouble` for `factory.lock.held_seconds` and `factory.disk.free_gb`) and its table unit (`R3.AC9`).
   - **Attention logs (`R8.AC1`–`R8.AC3`)**: hashes each line of `data.Attention` with `telemetry.SHA(line, 32)` (deduplicated within the sample). For each hash not in `state.Attention`, emits one `factory.attention` log (`WARN`, `body = "attention"`, `item = ""`, `content = {"factory.attention.text": line}`) at `moment`.
   - Appends the JSON lines atomically (`O_WRONLY|O_APPEND|O_CREAT`, one `Write` per line) to `state/telemetry/events.jsonl` WITHOUT sending any HTTP request (`R2.AC2`), then calls `UpdateLifecycle(stateDir, func(s *LifecycleState) { s.LivePoints = currentLivePoints; s.Attention = currentHashes })` (microsecond `lifecycle.lock`, preserving `EventSource`'s `LastSeq` and writing via `telemetry.WriteWhole`).

### Session phase attachment (`R13`) and response metrics (`R15`–`R18`)

- **`ReadPhaseTimeline(factoryDir string) *PhaseTimeline`** and **`AttachSessionPhase(timeline *PhaseTimeline, rec *telemetry.Record)`**: looks up `timeline.PhaseAt(rec.Item, rec.StartNano)` and sets `rec.Attrs["factory.item.phase"] = phase` when non-empty (omitting it when `rec.Item == ""` or no phase existed at `rec.StartNano`, `R13.AC1`–`R13.AC3`). **`PhaseResolver(factoryDir string) func(item string, startNano uint64) string`** adapts this directly to S's `RegisterPhaseResolver` hook at integration.
- **`ClaudeCostSnapshot`**, **`ClaudeCostDelta`**, **`ClaudeCostSnapshotFromTotals`**, and **`EmitResponseMetrics`**:
  - `ClaudeCostSnapshot` (`Agent string`, `Item string`, `WhenNano uint64`, `Amount float64`) matches S's `sessions.ClaudeCostSnapshot` field-for-field so the S-L bridge converts directly (`lifecycle.ClaudeCostSnapshot(*ended)`) with zero round-trips.
  - `ClaudeCostDelta(cost, costAdded *string) (float64, bool)`: returns `(0, false)` when `cost == nil`; defaults `costAdded == nil` to `"0"` (`scripts/telemetry_session.py:224`); validates finite decimal syntax on both strings via `parseRat` (strict decimal pattern `^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?$` + finite `strconv.ParseFloat` check before `(*big.Rat).SetString`, rejecting fractions `"1/2"`, hex `"0x10"`, `"n/a"`, `"NaN"`, `"Inf"`), computes `delta = cost - costAdded` in `math/big.Rat`, and returns `(deltaFloat, true)` iff `delta.Sign() > 0` (`R17.AC5`–`R17.AC8`).
  - `ClaudeCostSnapshotFromTotals(agent, item string, whenNano uint64, cost, costAdded *string) *ClaudeCostSnapshot`: returns `nil` when `whenNano == 0` (`scripts/telemetry_otlp.py:264`) or `!ok` from `ClaudeCostDelta`; otherwise returns `&ClaudeCostSnapshot{Agent: agent, Item: item, WhenNano: whenNano, Amount: amount}`.
  - `EmitResponseMetrics(ctx context.Context, pass *telemetry.ExportContext, records []telemetry.Record, endedClaude *ClaudeCostSnapshot) (costAdded bool, err error)`: builds `costRec := telemetry.CostRecord(endedClaude.Agent, endedClaude.Item, endedClaude.WhenNano, endedClaude.Amount)` (`gen_ai.provider.name = "anthropic"`, `agent.name`, optional `factory.item.id`, no `gen_ai.request.model`) when `endedClaude != nil && endedClaude.WhenNano != 0 && !math.IsNaN(endedClaude.Amount) && !math.IsInf(endedClaude.Amount, 0) && endedClaude.Amount > 0` (else `costRec == nil`); calls X's `pass.PostResponseMetrics(ctx, records, costRec)` (which builds `gen_ai.client.token.usage` with `TokenBounds` and uncleaned `gen_ai.token.type`, `gen_ai.client.operation.duration` with `DurationBounds`, and monotonic delta `factory.cost.usd` with `asDouble` clamping negative values to 0, skips posting when empty `R18.AC2`, and updates `pass.Cursors.Series` only after 2xx `R18.AC1`); returns `(costRec != nil, nil)` on success.

### Lifecycle state (`state/telemetry/lifecycle.json`, `R9`)

```json
{"version": 1,
 "last_seq": 42,
 "live_points": [["factory.agents", {"agent.name": "t-spec", "agent.role": "spec", "agent.status": "working"}]],
 "attention": ["<32-hex-sha256>"]}
```

- Keeps only `last_seq`, live gauge series keys (`live_points`), and 32-hex Attention hashes — zero free text from boards or Attention (`NFR4`), and no unused `event_points` field (`EventSource` rebuilds phase counts from `seq 1`).
- **Three-lock concurrency model (`R9.AC4`)**: `state/telemetry/export.lock` (owned by X) serializes concurrent `ExportPass` calls; `state/telemetry/sample.lock` serializes concurrent `RunSample` calls only; and `state/telemetry/lifecycle.lock` is a short-lived exclusive `flock` held ONLY during microsecond `LoadLifecycle` and `UpdateLifecycle` (never across `status.Read` or HTTP `Post`). On every save, `UpdateLifecycle` re-loads `lifecycle.json` under `lifecycle.lock` and mutates ONLY the caller's owned fields (`EventSource`: `LastSeq`; `RunSample`: `LivePoints` and `Attention`) before `telemetry.WriteWhole`, eliminating lost updates, `.bad` rename races, and `ExportPass` stalls behind slow `status.Read` calls.
- **`LoadLifecycle(stateDir, setAside)` strict schema (`R9.AC3`)**: acquires `lifecycle.lock` for the read/rename, parses with `json.NewDecoder` + `DisallowUnknownFields()` and checks for EOF (rejecting trailing tokens), and validates the exact 4-key schema: `version` present and equal to `1`, `last_seq` present and non-negative integer, `live_points` present non-null array of 2-element `[nonEmptyMetricName, map[string]string]` entries, and `attention` present non-null array of strings (rejecting legacy 0.6.0 `{"version":1,"items":[]}`, negative `last_seq`, unknown keys, missing keys, or malformed entries). On any violation when `setAside == true`, renames `lifecycle.json` to `lifecycle.json.bad` under `lifecycle.lock` and returns a fresh empty `LifecycleState`.

### Daemon and reusable export loop (`R2.AC4`, `R2.AC9`, `R20`)

`internal/telemetry/lifecycle/daemon.go` provides:

```go
var ErrDaemonAlreadyRunning = errors.New("telemetry daemon already running")

type LoopOptions struct {
	Interval       time.Duration                        // <= 0: 5s
	SampleInterval time.Duration                        // <= 0: 60s
	Now            func() time.Time                     // nil: time.Now
	After          func(time.Duration) <-chan time.Time // nil: time.After
	Zone           *time.Location                       // nil: view.MachineZone()
	Log            io.Writer                            // nil: open state/telemetry/daemon.log
	Export         func(ctx context.Context) error      // nil: telemetry.ExportPass(ctx, factoryDir, false, telOpts)
	Sample         func(ctx context.Context) error      // nil: RunSample(ctx, factoryDir, sampleOpts)
	TelemetryOpts  telemetry.Options
	SampleOpts     LiveSampleOptions
	OnTick         func()                               // test hook after each loop iteration
}

type StartOptions struct {
	Interval       time.Duration                        // <= 0: 5s
	SampleInterval time.Duration                        // <= 0: 60s
	Executable     string                               // "": os.Executable()
	StartTimeout   time.Duration                        // <= 0: 10s (// clock-bound)
	PollInterval   time.Duration                        // <= 0: 50ms
	Now            func() time.Time                     // nil: time.Now
	After          func(time.Duration) <-chan time.Time // nil: time.After
	TelemetryOpts  telemetry.Options
}

type StopOptions struct {
	Grace         time.Duration                        // <= 0: 5s (added to TimeoutMS)
	KillGrace     time.Duration                        // <= 0: 5s (wait after SIGKILL)
	PollInterval  time.Duration                        // <= 0: 50ms
	Now           func() time.Time                     // nil: time.Now
	After         func(time.Duration) <-chan time.Time // nil: time.After
	TelemetryOpts telemetry.Options
}

func RunLoop(ctx context.Context, factoryDir string, opts LoopOptions) error
func StartDaemon(ctx context.Context, factoryDir string, opts StartOptions) (stdout string, err error)
func StopDaemon(ctx context.Context, factoryDir string, opts StopOptions) (stdout string, err error)
```

- **`RunLoop`** (shared by `factory telemetry daemon --foreground` AND `factory serve` item V):
  1. When `opts.Export == nil && opts.Sample == nil` (default production callbacks), checks `telemetry.ReadSettings` + `telemetry.DisabledReason`: if disabled, returns `nil` immediately without calling `EnsureState` or touching `state/telemetry/` (`R1.AC1`, `R20.AC1`).
  2. Ensures `state/telemetry/`, acquires non-blocking exclusive `flock` on `state/telemetry/daemon.lock` (returning `ErrDaemonAlreadyRunning` if already held, `R20.AC3`), and atomically writes `<pid>\n` to `state/telemetry/daemon.pid` (`R20.AC2`, `R20.AC4`).
  3. Defers cleanup: removes `daemon.pid` only if its content still equals `os.Getpid()`, then unlocks and closes `daemon.lock`.
  4. Initializes `nextSample := now()` (so the first live sample runs immediately at startup, `R2.AC4`, `R20.AC2`) and `lastSampleOK, lastExportOK *bool` for state-transition logging (`scripts/telemetry_daemon.py:92-104`).
  5. Each iteration:
     - If `ctx.Err() != nil`, breaks cleanly.
     - If `!now().Before(nextSample)`: records `began := now()`, runs `Sample(ctx)`. Immediately checks `if ctx.Err() != nil { break }` (suppressing spurious `context.Canceled` logging and preventing a fresh `Export` from starting after `SIGTERM` arrived during `status.Read`, `R20.AC6`). Otherwise, if `ok` differs from `lastSampleOK`, logs `<YYYY-MM-DD HH:MM:SS> sample ok` or `<YYYY-MM-DD HH:MM:SS> sample failed: <cleaned>` to `Log` (`daemon.log`) and updates `lastSampleOK` (`R2.AC9`, `R20.AC5`), then sets `nextSample = began.Add(sampleInterval)`.
     - Runs `Export(exportCtx)` where `exportCtx, cancelExport := context.WithCancel(context.WithoutCancel(ctx))` and a watcher goroutine (cleaned up via a `done` channel + `defer cancelExport()` with zero leaks) starts the shutdown grace timer (`time.Duration(timeoutMS)*time.Millisecond + 2*time.Second` via `afterFn`) ONLY upon `<-ctx.Done()` (never from pass start, so legitimate multi-batch exports while running are never aborted, while `SIGTERM` lets an in-flight export batch finish cleanly without corrupting `cursors.json` and NEVER runs `--final` roots, `R20.AC6`). If `ok` differs from `lastExportOK`, logs `<YYYY-MM-DD HH:MM:SS> export ok` or `<YYYY-MM-DD HH:MM:SS> export failed: <cleaned>` to `Log` and updates `lastExportOK` (`R20.AC5`).
     - Calls `opts.OnTick` if non-nil.
     - Computes `wait := min(interval, max(0, nextSample.Sub(now())))` and waits in `select { case <-ctx.Done(): return nil; case <-afterFn(wait): }`.
- **`StartDaemon`** (`R20.AC1`–`R20.AC4`):
  - If disabled (`DisabledReason != ""`): returns `("", nil)` touching nothing under `state/telemetry/` (`R20.AC1`).
  - Probes `daemon.lock` (creating `state/telemetry/` via `EnsureState`). If already held: returns `fmt.Sprintf("telemetry: a daemon runs (pid %s)\n", pidOrUnknown)` (`R20.AC3`). If unlocked (even with stale `daemon.pid`, `R20.AC4`), closes probe fd, opens `state/telemetry/daemon.log` (`O_WRONLY|O_APPEND|O_CREAT`), and spawns `exe` (`os.Executable()`, overridable in `StartOptions.Executable`) with args `["telemetry", "daemon", "--foreground", "--interval", ..., "--sample-interval", ..., "--factory", absFactory]`, `Stdin: nil`, `Stdout/Stderr: logFile`, `SysProcAttr: &syscall.SysProcAttr{Setsid: true}`.
  - Polls up to `StartTimeout` (default 10 s, `// clock-bound`, via `opts.After` / `opts.PollInterval`) until `telemetry.ReadPID(stateDir) == child.Pid` (returning `"telemetry: daemon started (pid <N>)\n"`) or child exits 0 while another daemon acquired the lock (returning `"telemetry: a daemon runs (pid <N>)\n"`). If the child fails to start, terminates it and returns error `daemon did not start (see state/telemetry/daemon.log)`.
- **`StopDaemon`** (`R20.AC6`, `R20.AC7`):
  - Probes `daemon.lock` strictly read-only (`O_RDONLY` + `LOCK_EX|LOCK_NB`, never creating `state/telemetry/`). If missing (`ENOENT`) or unlocked: removes any stale `daemon.pid` (without creating dirs) and returns `"telemetry: no daemon runs\n"`, `nil` (works whether telemetry is enabled or disabled, `R20.AC7`).
  - If locked: reads `pid := telemetry.ReadPID(stateDir)` (error if unknown), sends `syscall.Kill(pid, syscall.SIGTERM)` (ignoring `syscall.ESRCH`, `scripts/telemetry_daemon.py:156-160`), waits via `opts.After` polling up to `time.Duration(timeoutMS)*time.Millisecond + grace` (default `grace = 5*time.Second`, `R20.AC6`, `NFR7`) for `daemon.lock` to become acquirable; if still held, sends `syscall.Kill(pid, syscall.SIGKILL)` (ignoring `syscall.ESRCH`) and waits up to `killGrace` (default `5*time.Second`). Removes `daemon.pid`, closes lock fd, returns `"telemetry: daemon stopped (pid <N>)\n"`, `nil`.
- **Status (`R20.AC8`)**: X's `factory telemetry status` (`internal/telemetry/export.go#FormatStatus`) already probes `daemon.lock` read-only via `telemetry.ProbeDaemon` and prints `daemon: running (pid <N>)` or `daemon: not running` without touching `state/telemetry/`.

### Command line (`internal/cli/telemetry_daemon.go`, `R2.AC5`, `R20`)

Registered via M's `register(...)` with `Roles: []string{assistant}` and no `Order`/`HelpOrder` (leaving all 0.6.0 golden help files and agent role help outputs unchanged). Every subcommand wires `c.Env.Now`, `c.Env.After`, `c.Env.Zone`, and `c.Env.Herdr` into its `lifecycle` options:
- `factory telemetry daemon [--interval <seconds>] [--sample-interval <seconds>] [--foreground] [--factory <folder>]` (`Args: [2]int{0, 0}`): parses `--interval` (default `5.0`) and `--sample-interval` (default `60.0`) requiring finite floats `> 0` (else exit 2 with usage on stderr, `R2.AC5`, `R20.AC9`) and clamping huge finite positive floats (`secs >= float64(math.MaxInt64)/float64(time.Second)`) to `time.Duration(math.MaxInt64)` before `time.Duration` conversion so `int64` overflow can never yield a negative duration. With `--foreground`: checks `telemetry.DisabledReason` first (exiting 0 with zero `state/telemetry/` writes when disabled, `R1.AC1`, `R20.AC1`), passes `Log: c.Env.Stdout` into `LoopOptions` (avoiding double-opening `daemon.log` when spawned by `StartDaemon`), installs `signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)`, runs `lifecycle.RunLoop`, and translates `errors.Is(err, lifecycle.ErrDaemonAlreadyRunning)` to `nil` (exit 0) so a concurrent `StartDaemon` lock race resolves cleanly to `telemetry: a daemon runs (pid <N>)` (`R20.AC3`, while direct Go callers of `RunLoop` such as `factory serve` still receive `ErrDaemonAlreadyRunning`). Without `--foreground`, runs `lifecycle.StartDaemon`.
- `factory telemetry stop [--factory <folder>]` (`Args: [2]int{0, 0}`): runs `lifecycle.StopDaemon` (no `--interval`/`--sample-interval` accepted -> exit 2, `R20.AC9`).
- `factory telemetry sample [--factory <folder>]` (`Args: [2]int{0, 0}`): runs `count, disabled, err := lifecycle.RunSample(...)` (no `--interval`/`--sample-interval` accepted -> exit 2, `R2.AC5`); when `disabled`, prints nothing on stdout and exits 0 (`R1.AC1`, `R1.AC4`, `scripts/telemetry.py:130-137`); when `err != nil`, returns `Refuse("telemetry: %s", cleaned)` naming `factory status` on stderr (exit 1, `R2.AC8`); otherwise prints `telemetry: sample taken (<N> records)\n` on stdout (exit 0). Because `c.Env.Herdr` and `c.Env.After` are wired into `RunSample`, `R2.AC8` exercises all three failure cases (invalid `FACTORY_LOW_DISK_GB`, missing `team.tsv`, and hanging 60 s `status.Read` via `HERDR_ENV=1` + blocking fake `Herdr` + fast 60 s `After`) directly through `cli.Main` without editing `internal/cli/cli.go`.

## Options Considered

1. **Chosen: fold `board/events.jsonl` directly from `seq 1` with a `last_seq` cursor over keeping `state/telemetry/phases.jsonl` and Markdown parsers.** Eliminates ~456 lines of Markdown-rebuilding code, gives exact millisecond event timestamps (`design-go-runtime.md` §12), guarantees identical replay phases after cursor reset (`R13.AC3`), and keeps `board/events.jsonl` strictly read-only.
2. **Chosen: split event-derived gauges (`factory.items`, `factory.questions.*` in `EventSource` at `Order: 10`) from live machine gauges (`factory.agents`, `factory.lock.held_seconds`, `factory.disk.*`, `factory.attention.*` in `RunSample` / `RunLoop`).** Satisfies both exact event times on log-backed state AND X's `Source` no-op invariant (`factory telemetry export` never calls Herdr or emits periodic snapshot gauges, `R2.AC3`).
3. **Chosen: call `internal/status.Read` in-process (bounded by 60 s on injected `After`) over spawning `bin/factory status --json`.** Faster, zero subprocess overhead, testable with fake Herdr/disk/clock seams in milliseconds with zero 60-second sleeps (`NFR1`, `NFR7`).
4. **Chosen: keep L free of any import of `internal/telemetry/sessions` (exporting `PhaseResolver` and `EmitResponseMetrics`, bridged by a 12-line `internal/cli/telemetry_lifecycle_sessions.go` once S and L meet) over making L depend on S.** Matches Queue independence (L depends only on X, not S), lets L build and prove all 103 ACs standalone, and avoids any merge conflict or import cycle.
5. **Chosen: `factory telemetry daemon --foreground` spawned by `StartDaemon` + exported `lifecycle.RunLoop` over an extra hidden subcommand or separate `serve` loop.** Gives `factory serve` (item V) the exact same single-instance `daemon.lock` loop, keeps `factory telemetry daemon` standalone so Python can leave without V, and provides a clean process boundary for real-signal stress testing (`R20.AC6`).
6. **Chosen: H owns `factory.git.commit` / `commits.txt` (`internal/telemetry/commits`, `Order: 15`) while L's `RunLoop` runs `ExportPass`.** Zero duplication of commit scanning between L and H.

## Simplicity And Elegance Review

- Four focused files in `internal/telemetry/lifecycle` (`state.go`, `events.go`, `sample.go`, `daemon.go`) plus one registration file `internal/cli/telemetry_daemon.go` — zero edits to any existing Go, Python, or doc file.
- Single `FoldTimeline` function powers `item.phase` spans (`R4`), phase timeline (`R12`), session span phase lookup (`R13`), and board log `spanId`/`factory.item.phase` enrichment (`R14`).
- Single `RunLoop` function powers both `factory telemetry daemon` and `factory serve` (`V`), sharing one `daemon.lock` and one `daemon.pid`.
- Zero global mutable state in `RunLoop`, `RunSample`, or `EventSource`, keeping every Go test `-race`-clean.

## Failure Modes And Tradeoffs

- **Live `internal/status.Read` hangs or fails (`R2.AC6`–`R2.AC9`)**: canceled at 60 s on `opts.After`; no live gauges or Attention logs written; `EventSource` still exports `board/events.jsonl` records; `RunSample` exits 1 naming `factory status`, while `RunLoop` logs once and retries at the next sample interval.
- **In-flight export during `SIGTERM` (`R20.AC6`)**: `RunLoop` gives the active `ExportPass` a bounded shutdown grace (`OTEL_EXPORTER_OTLP_TIMEOUT + 2s`) so `cursors.json` is never half-written, while `StopDaemon` waits up to `OTEL_EXPORTER_OTLP_TIMEOUT + 5s` before escalating to `SIGKILL` (+ 5 s).
- **Concurrent `factory status` probing `daemon.lock` during `StartDaemon`**: `StartDaemon` waits up to 10 s for the child's PID to appear; a microsecond probe does not fail startup.
- **Corrupt `state/telemetry/lifecycle.json` (`R9.AC3`)**: renamed to `lifecycle.json.bad`; `EventSource` re-exports from `seq 1` with identical deterministic `item.phase` `spanId`s (`R4.AC8`), preserving at-least-once semantics.
- **Corrupt or trailing cut line in `board/events.jsonl` (`R9.AC5`, `R12.AC4`)**: skipped by `FoldTimeline`'s line-by-line `board.DecodeLine`/`board.Apply` scan (tolerating both in-place and inserted corrupt lines and any read error on `board/events.jsonl`) without modifying `board/events.jsonl`; valid events export cleanly.
- **Negative or non-growing Claude `cost-state` (`R17.AC7`, `R17.AC8`)**: only positive deltas (`Cost - CostAdded > 0`) emit to monotonic `factory.cost.usd`; non-numeric totals emit nothing.
- **Board log in an item's final open phase**: carries the deterministic `spanId` of that phase's `item.phase` span (which is never exported while the item stays in that phase; accepted by Out Of Scope).
- **S and L integration bridge**: standalone L tests prove `R13` and `R15`–`R18` through `AttachSessionPhase` and `EmitResponseMetrics`; the 12-line bridge `internal/cli/telemetry_lifecycle_sessions.go` wires S's live session reader to L once S and L are merged together (verified end-to-end by D's full-round parity proof).

## Verification Plan

All 103 active acceptance criteria of `factory-metrics-and-lifecycle` are proven in Go tests (`internal/telemetry/lifecycle/*_test.go` and `internal/cli/telemetry_daemon_test.go`) against `telemetrytest.Collector` on `127.0.0.1` with injected `Now`, `After`, `StatusRead`, `LookupEnv`, and fake Herdr/disk seams (zero whole-second sleeps, `-race`-clean):
- **Package unit & integration tests (`internal/telemetry/lifecycle/*_test.go`)**: named `TestLifecycle_R<n>_AC<m>_<ShortName>`, using independent literal expected values and independent `crypto/sha256` `item.phase` `spanId` formulas.
- **CLI & real-process signal/lock tests (`internal/cli/telemetry_daemon_test.go`)**: tests `cli.Main` for `telemetry daemon`, `telemetry stop`, `telemetry sample`, `telemetry status`, exit-2 invalid flags (`R2.AC5`, `R20.AC9`), disabled no-op (`R1.AC1`, `R1.AC4`, `R20.AC1`), AND compiles `./cmd/factory` into `t.TempDir()` to prove real-process daemon start, `daemon.lock` single-instance exclusion, `SIGTERM` stop during both idle and blocked in-flight export (`telemetrytest.Collector` `Started`/`Release`), `SIGKILL` escalation on a `SIGTERM`-ignoring holder, and `daemon.pid` cleanup (`R20.AC2`, `R20.AC3`, `R20.AC6`, `R20.AC7`, `R20.AC8`). This real-command test (`TestTelemetryDaemon_R20_AC6_RealProcessStopAndLock`) is directly runnable under repeated load runs at code review.
- **Repository gates**: `gofmt -l .` empty, `go vet ./...`, `go test -race ./internal/telemetry/lifecycle/... ./internal/cli/...`, `GOOS=darwin go build -o /dev/null ./cmd/factory`, zero `require` in `go.mod`, and `bash tests/lint.sh`. Full `tests/run.sh` runs at integration on the merged tree (`C6`).
- No characterization proofs are needed because L adds new files (`internal/telemetry/lifecycle/*`, `internal/cli/telemetry_daemon.go`) and modifies zero existing Go or Python symbols.

### Testability Matrix

Mode: **review of the drafted design**. Language and toolchain: **Go 1.22** (`go.mod`, toolchain Go 1.26, stdlib only). Footprint: `internal/telemetry/lifecycle/{state,events,sample,daemon}.go` (new), `internal/cli/telemetry_daemon.go` (new), `internal/telemetry` (`ExportContext`, `Record`, `Link`, `Cursors`, `Options`, `RegisterSource`, `ExportPass`, `PostRecords`, `PostResponseMetrics`, `CostRecord`, `ToLog`, `ToMetric`, `Payload`, `Post`, `WriteWhole`, `EnsureState`, `ProbeDaemon`, `ReadPID`, `SHA`, `TraceID`, `ItemSpanID`, `RoundSpanID`, existing in X), `internal/telemetry/telemetrytest/collector.go` (existing in X), `internal/board` (`DecodeLine`, `Apply`, `Fold`, existing, read), `internal/status/status.go#Read` and `#ParseEnvLimits` (existing, read), `internal/cli/commands.go#register` (existing, read).

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | endpoint unset and `OTEL_SDK_DISABLED=true`; `board/events.jsonl` populated; `RunSample`, `StartDaemon`, and `cli.Main("telemetry", "daemon", "--foreground")` (with and without `state/telemetry/`); contrast: same factory with endpoint set | recursive snapshot of `state/telemetry/`; `collector.Requests()` | byte-identical, absent stays absent, 0 requests when disabled; `state/telemetry/` created and populated when enabled | example | inner loop | none |
| `R1.AC4` | runs of `R1.AC1` via `cli.Main("telemetry", "sample")`, `cli.Main("telemetry", "daemon")`, and `cli.Main("telemetry", "daemon", "--foreground")` | exit status; stdout | 0; empty stdout on disabled sample/daemon | example | inner loop | none |
| `R2.AC1` | scratch factory with agents, held lock, dirty resource; `RunSample`, then `ExportPass` | `events.jsonl` lines; `/v1/metrics` and `/v1/logs` at collector | all 5 live gauges + `factory.attention` log delivered | example | inner loop | none |
| `R2.AC2` | listening collector; standalone `RunSample` / `cli.Main("telemetry", "sample")` | `events.jsonl`; `collector.Requests()` | records appended; 0 HTTP requests | example | inner loop | none |
| `R2.AC3` | scratch factory with `board/events.jsonl`, fake Herdr; single `ExportPass` | fake Herdr call count; `/v1/metrics`; `/v1/traces` and `/v1/logs` | 0 Herdr calls; ALL 5 live-state gauges absent (`factory.agents`, `factory.lock.held_seconds`, `factory.disk.free_gb`, `factory.disk.min_free_gb`, `factory.attention.count`); positive contrast: event-log records WERE exported | example | inner loop | none |
| `R2.AC4` | `RunLoop` with injected `Now`/`After` and `--sample-interval 1` across 3.5 s, then default 60 s across 3 s | sample timestamps recorded | 3–4 samples spaced >= 1 s; then 1 initial sample only | example | inner loop | controllability (timer): closed by `LoopOptions.Now`/`After` seam |
| `R2.AC5` | `cli.Main` with `telemetry export --sample-interval 1`, `telemetry daemon --sample-interval 0`, `--sample-interval nan` | exit; stderr; `daemon.lock` | 2; usage; no daemon running | example | inner loop | none |
| `R2.AC6` | `LiveSampleOptions.StatusRead` returning error, invalid `FACTORY_LOW_DISK_GB=abc`, and blocking past 60 s on injected `After` | `events.jsonl`; canceled ctx | 0 live gauges and 0 `factory.attention` logs; hanging call canceled at 60 s | example | inner loop | controllability (status failure & 60 s clock): closed by `LiveSampleOptions.StatusRead`/`After` seam |
| `R2.AC7` | failing `StatusRead` + `board/events.jsonl` with phase change, question, decision, finding, signal; `ExportPass` | collector spans/logs/metrics | `item.phase`, `operator.question`, `operator.decision`, `review.finding.opened`, `retro.signal`, and event gauges delivered | example | inner loop | none |
| `R2.AC8` | `cli.Main("telemetry", "sample")` on each failure of `R2.AC6` | exit; stderr | 1; 1 line naming `factory status`, no `goroutine` stack trace | example | inner loop | none |
| `R2.AC9` | `RunLoop` with `StatusRead` failing tick 1 and succeeding tick 2 on injected `Now`/`After` | loop alive; collector metrics | daemon stays running; tick 2 live gauges delivered | example | inner loop | controllability (timer/status): closed by `LoopOptions` seams |
| `R3.AC1` | `board/events.jsonl` putting 2 items in `spec` and 1 in `round 0` (plus unit check of `NormalizePhase("waiting") == "other"`) | `factory.items` points and `timeUnixNano` | `spec`=2, `round_0`=1 at exact event `at`; `other` | example | inner loop | none |
| `R3.AC2` | `team.tsv` with `t-spec`/`spec`, `t-impl`/`implementer`, `t-rev`/`reviewer`; fake Herdr `t-spec` `working`, `t-impl` `idle`; sample; `t-spec` -> `idle`; sample | `factory.agents` points | (`t-spec`,`spec`,`working`,1), (`t-impl`,`implementer`,`idle`,1), (`t-rev`,`reviewer`,`not running`,1); then (`t-spec`,`spec`,`working`,0) and (`t-spec`,`spec`,`idle`,1) | example | inner loop | controllability (Herdr): closed by `StatusOpts.Herdr` fake |
| `R3.AC3` | `board/events.jsonl` `log.opened`, 2 blocking `question.asked`, 1 non-blocking, then 2 `question.answered` | `factory.questions.blocking` points and `timeUnixNano` | 0, 1, 2, 1, 0 at exact event timestamps | example | inner loop | none |
| `R3.AC4` | same `board/events.jsonl` | `factory.questions.non_blocking` points and `timeUnixNano` | 0 at `log.opened`, 1 at non-blocking `question.asked` | example | inner loop | none |
| `R3.AC5` | lock `x.lock/owner` dated `now - 120s` in scratch lock dir; `RunSample` with fixed `Now` | `factory.lock.held_seconds` point | `lock.resource=x`, `lock.held_by=this factory`, value `120` | example | inner loop | controllability (clock): closed by `LiveSampleOptions.Now` seam |
| `R3.AC6` | held lock with `owner` = `unsigned` | live gauge metrics | no `factory.lock.held_seconds`; other live gauges present | example | inner loop | none |
| `R3.AC7` | `StatusOpts.DiskFree` returning `42.5` | `factory.disk.free_gb` point | `42.5` | example | inner loop | controllability (disk): closed by `StatusOpts.DiskFree` seam |
| `R3.AC8` | dirty resource + `FACTORY_LOW_DISK_GB=100000` (above disk free); then neither | `factory.attention.count` | 2; 0 | example | inner loop | none |
| `R3.AC9` | event-log export + live sample producing all 8 metrics | `unit` of each metric | exact 8 units from R3 table | example | inner loop | none |
| `R3.AC10` | event-log events at distinct `e.At` + live sample at injected `Now` | `timeUnixNano` of every point | event gauges match exact `e.At`; all live gauges equal injected `Now` | example | inner loop | none |
| `R3.AC11` | export cycle 1 puts only item in `spec`, cycle 2 moves it `spec` -> `review` at `t1` and appends another event at `t2` (proving cross-cycle folding from `seq 1`); held lock released before next live sample | `factory.items`, `factory.lock.held_seconds` | `spec`=0 once at `t1` (not `t2`); lock=`0.0` (`asDouble`) once on next sample (not the one after) | example | inner loop | none |
| `R3.AC12` | `LiveSampleOptions.LookupEnv` with `FACTORY_LOW_DISK_GB=35`, unset, and `""` | `factory.disk.min_free_gb` and unit | 35, 20, 20; `GBy` | example | inner loop | controllability (env): closed by `LiveSampleOptions.LookupEnv` seam |
| `R4.AC1` | `board/events.jsonl`: `item.added` (`queued`), `assign requirements` (`spec`), `assign design` (`spec`), `assign round0` (`round_0`); two export cycles | `item.phase` spans per cycle | 2 (`queued`, `spec`) in cycle 1, 0 for `design`, 0 in cycle 2 | example | inner loop | none |
| `R4.AC2` | add `assign implementation` | `factory.item.phase` | `queued`, `spec`, `round_0` | example | inner loop | none |
| `R4.AC3` | spans of `R4.AC1` | `factory.item.next_phase` | `spec`, `round_0` | example | inner loop | none |
| `R4.AC4` | `A` enters `spec` at `t1` and `round_0` at `t2` in `board/events.jsonl` | `startTimeUnixNano`, `endTimeUnixNano` | exact UTC nanos of `t1` and `t2` | example | inner loop | none |
| `R4.AC5` | span of `R4.AC1` | `traceId` | independent SHA-256 `trace_id(round, "A")` | example | inner loop | none |
| `R4.AC6` | spans of `R4.AC1` | `factory.item.phase.entry_seen` | `boolValue: true` on every span | example | inner loop | none |
| `R4.AC7` | spans of `R4.AC1` + `ExportPass(..., final=true)` | `parentSpanId` of `item.phase` vs `factory.item` `spanId` | equal, matching independent SHA-256 | example | inner loop | none |
| `R4.AC8` | export `board/events.jsonl`; corrupt `lifecycle.json` to `not json`; export again | `spanId`, `startTimeUnixNano`, `endTimeUnixNano` of both exports | byte-identical | example | inner loop | none |
| `R4.AC9` | span of `R4.AC1` | `factory.item.id` | `"A"` | example | inner loop | none |
| `R5.AC1` | `board/events.jsonl` with 1 blocking + 1 non-blocking `question.asked`; two cycles | `operator.question` logs per cycle | 2; 0 | example | inner loop | none |
| `R5.AC2` | same | `operator.question.number`, `.blocking` | `"1"`/`true`, `"2"`/`false` | example | inner loop | none |
| `R5.AC3` | non-blocking `question.asked` with `"default": "A"` vs blocking without | `operator.question.by_default` | `true`; `false` | example | inner loop | none |
| `R5.AC4` | `question.asked` at `2026-12-04T09:30:12.345Z` | `timeUnixNano` | exact UTC nanos of `2026-12-04T09:30:12.345Z` | example | inner loop | none |
| `R5.AC5` | `question.asked` with `item: "A"` vs no item | `traceId` | item `A`'s; round's | example | inner loop | none |
| `R5.AC6` | `question.asked` with marker; `full` vs `metadata` | `operator.question.text`; raw bodies | marker present in `full`; absent in `metadata` | example | inner loop | none |
| `R5.AC7` | `question.answered` (q3) + bare `decision`; two cycles | `operator.decision` logs; `operator.question.number` | 2 then 0; `"3"` on first, absent on second | example | inner loop | none |
| `R5.AC8` | q3 asked `09:30:00Z`, answered `10:15:00Z`; bare `decision` | `wait_seconds` | `intValue: "2700"`; absent on bare `decision` | example | inner loop | none |
| `R5.AC9` | `question.answered` `changed: false`, `changed: true`, bare `decision` | `operator.decision.outcome` | `as recommended`; `changed`; absent | example | inner loop | none |
| `R5.AC10` | `question.answered` at `2026-12-04T10:15:05.500Z` | `timeUnixNano` | exact UTC nanos | example | inner loop | none |
| `R5.AC11` | answer to q3 of item `A`, answer to round question, bare `decision` (with and without `item`) | `traceId` | item `A`'s; round's; round's | example | inner loop | none |
| `R5.AC12` | answer and decision with marker; `full` vs `metadata` | `operator.decision.text`; raw bodies | marker present in `full`; absent in `metadata` | example | inner loop | none |
| `R6.AC1` | `review.round` on item `A` with findings `0.1`, `0.2`; two cycles | `review.finding.opened` logs; `traceId` | 2 then 0; item `A`'s | example | inner loop | none |
| `R6.AC2` | finding `1.2` (`major`, `wf-impl`), closed by `finding.closed`, `0.2` left by `finding.left` | 4 finding attrs | `1.2`/`major`/`wf-impl`/`open`; `closed`; `left` | example | inner loop | none |
| `R6.AC3` | `review.round` `closes: ["0.1"]`; `finding.left` for `0.2` | `review.finding.closed` logs | 1 for `0.1` (none for `0.2`); 1 for `0.2` (`left`) | example | inner loop | none |
| `R6.AC4` | opened `blocker`, opened `major`, closed `major`, opened `minor` | `severityText` | `WARN`, `WARN`, `INFO`, `INFO` | example | inner loop | none |
| `R6.AC5` | finding `title` with marker; `full` vs `metadata` | `review.finding.text`; raw bodies | marker on open+close in `full`; absent in `metadata` | example | inner loop | none |
| `R6.AC6` | `review.round` at `t1`, `finding.closed` at `t2` | `timeUnixNano` | exact UTC nanos of `t1` and `t2` | example | inner loop | none |
| `R6.AC7` | finding `0.1` opened `10:00:00Z`, closed `10:05:30Z` | `review.finding.resolution_seconds` | `intValue: "330"` | example | inner loop | none |
| `R6.AC8` | findings of round 0 (`0.1`) and round 1 (`1.2`) | `review.round` | `intValue: "0"`, `"1"` | example | inner loop | none |
| `R6.AC9` | invalid `finding.left` line after `0.1` already closed in `board/events.jsonl` | finding logs | 0 logs for invalid line; valid events around it export | example | inner loop | none |
| `R7.AC1` | 2 `signal` events in `board/events.jsonl`; two cycles | `retro.signal` logs; `traceId` | 2 then 0; round's | example | inner loop | none |
| `R7.AC2` | `signal` by `wf-spec`, source `board/D` | `retro.who`, `retro.source` | `wf-spec`, `board/D` | example | inner loop | none |
| `R7.AC3` | `signal` at `2026-12-04T11:00:00.500Z` | `timeUnixNano` | exact UTC nanos | example | inner loop | none |
| `R7.AC4` | `signal` `fact` with marker; `full` vs `metadata` | `retro.fact`; raw bodies | marker in `full`; absent in `metadata` | example | inner loop | none |
| `R8.AC1` | dirty resource; `RunSample` + `ExportPass` | `factory.attention` logs | 1, `WARN`, round `traceId` | example | inner loop | none |
| `R8.AC2` | sample still dirty; cleared; dirty again | `factory.attention` logs per sample | 0, 0, 1 | example | inner loop | none |
| `R8.AC3` | dirty resource marker; `full` vs `metadata` | `factory.attention.text`; raw bodies | marker in `full`; absent in `metadata` | example | inner loop | none |
| `R9.AC1` | populated `board/events.jsonl`; 2 export cycles; append 1 event; 3rd cycle | records per cycle | all in 1; 0 in 2; only new event in 3 | example | inner loop | none |
| `R9.AC2` | fresh factory with 2 questions, 2 decisions, 3 findings, 2 signals in `board/events.jsonl` | logs per kind | 2, 2, 3, 2 | example | inner loop | none |
| `R9.AC3` | `lifecycle.json` = `not json`, then legacy/wrong schema `{"version":1,"items":[]}`, then `{"version":1,"last_seq":-1,"live_points":[],"attention":[]}` | error; `lifecycle.json.bad`; exported logs; new file | nil; `.bad` holds old text; all events exported; valid 4-key file | example | inner loop | none |
| `R9.AC4` | (a) 2 concurrent `RunSample` goroutines on `sample.lock` (channel gate in `StatusRead`), (b) 2 concurrent `ExportPass` goroutines on `export.lock` (`Collector` `Started`/`Release`), and (c) concurrent `RunSample` + `ExportPass` | emitted Attention logs; board logs; final `lifecycle.json` | 1 Attention log; each board event exported once; both `last_seq` and `live_points`/`attention` preserved with zero lost updates (`-race` clean) | example | inner loop | controllability (concurrency): closed by channel gate in `StatusRead` and `Collector` `Started`/`Release` |
| `R9.AC5` | missing `board/events.jsonl`, empty file, unreadable directory/`0o000` `board/events.jsonl`, in-place corrupt line (seq gap), and inserted `not json` + trailing cut line beside valid events | error; exported logs; `board/events.jsonl` bytes | nil; valid events + live gauges exported; log unchanged | example | inner loop | none |
| `R12.AC1` | `board/events.jsonl`: `item.added` (`t0`), `assign requirements` (`t1`), `assign design` (`t2`), `assign round0` (`t3`) | `FoldTimeline` transitions | 3 transitions: `""->queued@t0`, `queued->spec@t1`, `spec->round_0@t3` | example | inner loop | none |
| `R12.AC2` | `assign design` and `assign tasks` inside `spec` | transitions; `item.phase` spans | 0 transitions; 0 spans | example | inner loop | none |
| `R12.AC3` | export cycles + live samples on populated `board/events.jsonl` | `board/events.jsonl` bytes/mtime; `state/telemetry/phases.jsonl` | unchanged; `phases.jsonl` absent | example | inner loop | none |
| `R12.AC4` | `not json` line between transitions + trailing cut line | error; `PhaseAt`; `board/events.jsonl` | nil; valid phases resolved; log untouched | example | inner loop | none |
| `R12.AC5` | `board/STATUS.md` edited to different phase while `board/events.jsonl` unchanged | exported `item.phase` and `factory.item.phase` | matches `board/events.jsonl`, ignores `STATUS.md` | example | inner loop | none |
| `R13.AC1` | `board/events.jsonl` `spec@t0`, `implementation@t1`, `integrated@t2`; session `Record`s at `t0+10s`, `t1+10s`; `AttachSessionPhase` + `ExportPass` | `factory.item.phase` on received spans | `spec`, `implementation`; never `integrated` | example | inner loop | none |
| `R13.AC2` | no `board/events.jsonl`, and span starting before `t0` | `factory.item.phase` | absent on both | example | inner loop | none |
| `R13.AC3` | export while `implementation`, advance log to `integrated`, delete `cursors.json`/`lifecycle.json`, replay | `factory.item.phase` per `spanId` | identical in both exports | example | inner loop | none |
| `R14.AC1` | finding `0.1`, question, decision of item `A`; round-level question | `factory.item.id` | `"A"` on the 3; absent on round question | example | inner loop | none |
| `R14.AC2` | finding opened in `round_0`, closed in `implementation` | `factory.item.phase` | `round_0`; `implementation` | example | inner loop | none |
| `R14.AC3` | logs of `R14.AC2` + exported `item.phase` spans | opening log `spanId` vs `round_0` and `spec` `item.phase` `spanId` | equals `round_0` span's and independent SHA-256; differs from `spec` | example | inner loop | none |
| `R14.AC4` | board log of item `A` with timestamp before `A`'s first transition | `factory.item.phase`; `spanId` | both absent | example | inner loop | none |
| `R15.AC1` | `gen_ai.chat` record (input 7133, output 196, cacheRead 1305, cacheWrite 5824); `EmitResponseMetrics` | `gen_ai.client.token.usage` points | `input` count 1 sum 7133; `output` count 1 sum 196 | example | inner loop | none |
| `R15.AC2` | same record | `cache_read`, `cache_creation` points | sums 1305 and 5824, count 1 each | example | inner loop | none |
| `R15.AC3` | same (`t-spec`, item `A`) + round-level record | point attributes | `chat`, `pi`, model, `t-spec`, `A`, unredacted `gen_ai.token.type`; second omits `factory.item.id` | example | inner loop | none |
| `R15.AC4` | same record | `unit`, `aggregationTemporality`, `explicitBounds`, `bucketCounts` | `{token}`, 1, exact 14 bounds; 196 in `(64, 256]` bucket | example | inner loop | none |
| `R16.AC1` | 1 response (2500 ms), then 2 responses (2500 ms + 500 ms) same agent/model/item | `gen_ai.client.operation.duration` | count 1 sum 2.5; count 2 sum 3.0 | example | inner loop | none |
| `R16.AC2` | response of `t-spec` on item `A` | attributes | `chat`, `pi`, model, `t-spec`, `A` | example | inner loop | none |
| `R16.AC3` | same response | `unit`, temporality, bounds, bucket | `s`, 1, exact 14 bounds; 2.5 in `(1.28, 2.56]` bucket | example | inner loop | none |
| `R17.AC1` | 2 pi `gen_ai.chat` records with `factory.cost.estimated_usd` `0.033317` and `0.010000` | `factory.cost.usd` | 1 point `asDouble` `0.043317` (to 6 places) | example | inner loop | none |
| `R17.AC2` | same (`t-spec`, item `A`) | attributes | `pi`, model, `t-spec`, `A` | example | inner loop | none |
| `R17.AC3` | same | metric kind, `isMonotonic`, temporality, `unit` | `sum`, `true`, `1`, `{USD}` | example | inner loop | none |
| `R17.AC4` | Claude `gen_ai.chat` records without `factory.cost.estimated_usd`, `endedClaude == nil` | metric names | `gen_ai.client.token.usage` present; `factory.cost.usd` absent | example | inner loop | none |
| `R17.AC5` | `ClaudeCostSnapshotFromTotals("t-impl", "", t, ptr("1.25"), nil)` on ended session vs `nil` while open | `factory.cost.usd` | none while open; `1.25` when ended | example | inner loop | none |
| `R17.AC6` | ended Claude session on item `C` vs round | point attributes | `anthropic`, `t-impl`, `C`, no `gen_ai.request.model`; round omits `factory.item.id` | example | inner loop | none |
| `R17.AC7` | pass 1 `Cost:"1.25", CostAdded:nil`, pass 2 `Cost:"2.0", CostAdded:"1.25"`, pass 3 `Cost:"2.0", CostAdded:"2.0"`, pass 4 `Cost:"1.5", CostAdded:"2.0"` | `factory.cost.usd` values and OTLP delta timestamps | `1.25`, then `0.75` with `b.startTimeUnixNano == a.timeUnixNano` and `b.timeUnixNano > b.startTimeUnixNano`; then none; none | example | inner loop | none |
| `R17.AC8` | `Cost: nil`, `Cost: "n/a"`, `Cost: "1/2"`, `Cost: "0x10"`, and `WhenNano: 0` | error; metric names | nil; token points sent, no `factory.cost.usd` | example | inner loop | none |
| `R18.AC1` | 503 on pass 1, 200 on pass 2; `Series` continuity and dedup across passes | accepted `/v1/metrics` counts and `cursors.Series` | `Series` unchanged on 503; exact count once on 200 | example | inner loop | none |
| `R18.AC2` | empty `records` and `endedClaude == nil` | `/v1/metrics` requests | 0 requests | example | inner loop | none |
| `R20.AC1` | endpoint unset and `OTEL_SDK_DISABLED=true`; `cli.Main("telemetry", "daemon")` | exit; `state/telemetry/`; `daemon.lock` | 0; untouched; no daemon | example | inner loop | none |
| `R20.AC2` | compiled `bin/factory telemetry daemon --interval 0.1 --sample-interval 60`; append event | exit; stdout; `daemon.lock`/`daemon.pid`; collector | 0; `telemetry: daemon started (pid N)`; lock held; event arrives | end-to-end | inner loop | observability (real detached daemon): closed by compiled-binary test |
| `R20.AC3` | second `bin/factory telemetry daemon` while first runs | exit; stdout; running daemons | 0; `telemetry: a daemon runs (pid N)` matching first; 1 daemon | end-to-end | inner loop | none |
| `R20.AC4` | stale `daemon.pid` with unlocked `daemon.lock`; `bin/factory telemetry daemon` | exit; `daemon.pid` | 0; new running daemon PID written | end-to-end | inner loop | none |
| `R20.AC5` | `RunLoop` with collector 503 then 200 and failing then passing sample | `daemon.log`; collector | failure logged once; daemon stays alive and delivers on 200 | example | inner loop | controllability (timer/collector): closed by `LoopOptions` + `Collector` |
| `R20.AC6` | real `bin/factory telemetry daemon` blocked mid-export on `Collector.Started`/`Release`; `bin/factory telemetry stop` sends real `SIGTERM` (plus stuck-process `SIGKILL` check using fast `StopOptions.Grace`/`KillGrace`) | exit; stdout; `daemon.lock`/`daemon.pid`; collector spans | 0; `telemetry: daemon stopped (pid N)`; lock released, pid removed; in-flight batch finished; 0 `factory.round`/`factory.item` roots | end-to-end | inner loop | controllability (real SIGTERM & stress): closed by compiled-binary test + `Collector.Started`/`Release` + `StopOptions` |
| `R20.AC7` | `bin/factory telemetry stop` with no `state/telemetry/` (enabled & disabled), and with stale `daemon.pid` | exit; stdout; `state/telemetry/` | 0; `telemetry: no daemon runs`; absent stays absent; stale pid removed | example | inner loop | none |
| `R20.AC8` | `bin/factory telemetry status` while daemon runs and after stop | stdout; `state/telemetry/` snapshot | `daemon: running (pid N)` then `daemon: not running`; folder untouched | end-to-end | inner loop | none |
| `R20.AC9` | `--interval 0`, `--interval -1`, `--interval nan`, `--sample-interval 0`, `telemetry daemon stop`, `telemetry stop --interval 1` | exit; stderr; daemon state | 2; usage on stderr; daemon unchanged | example | inner loop | none |

Gap lines:

- `R2.AC4`, `R2.AC9`, `R20.AC5`: controllability gap (daemon interval and retry loop without whole-second test sleeps). Proposed change: injectable `LoopOptions.Now`, `LoopOptions.After`, `LoopOptions.Sample`, and `LoopOptions.Export` in `internal/telemetry/lifecycle/daemon.go` (Architecture, "Daemon and reusable export loop"). State: **accepted**.
- `R2.AC6`, `R2.AC8`: controllability gap (provoking `internal/status` failure and 60-second timeout without sleeping 60 s). Proposed change: injectable `LiveSampleOptions.StatusRead` and `LiveSampleOptions.After` in `internal/telemetry/lifecycle/sample.go` (Architecture, "Live status sampling"). State: **accepted**.
- `R3.AC2`, `R3.AC5`, `R3.AC7`, `R3.AC12`: controllability gap (Herdr agent statuses, clock, disk free GB, and `FACTORY_LOW_DISK_GB` env). Proposed change: `LiveSampleOptions.Now`, `LiveSampleOptions.LookupEnv`, and `LiveSampleOptions.StatusOpts` (`Herdr`, `DiskFree`) in `internal/telemetry/lifecycle/sample.go` (Architecture, "Live status sampling"). State: **accepted**.
- `R9.AC4`: controllability gap (proving concurrent `RunSample` on `sample.lock`, concurrent `ExportPass` on `export.lock`, and concurrent `RunSample` + `ExportPass` on `lifecycle.lock` without sleeps). Proposed change: channel gate inside injected `LiveSampleOptions.StatusRead` plus `telemetrytest.Collector` `Started`/`Release` channels (Architecture, "Live status sampling" and "Lifecycle state"). State: **accepted**.
- `R13.AC1`–`R13.AC3`, `R15.AC1`–`R18.AC2`: dependency boundary (L builds and passes standalone without S's branch). Proposed change: L exports `ReadPhaseTimeline`/`AttachSessionPhase` (`R13`) and `EmitResponseMetrics`/`ClaudeCostSnapshot`/`ClaudeCostDelta`/`ClaudeCostSnapshotFromTotals` (`R15`–`R18`) tested directly on `telemetry.Record` fixtures through `telemetry.ExportPass` and `telemetrytest.Collector`, bridged to S via `internal/cli/telemetry_lifecycle_sessions.go` once both branches meet (Architecture, "Boundaries with H, S, V, and E"). State: **accepted**.
- `R20.AC2`, `R20.AC3`, `R20.AC4`, `R20.AC6`, `R20.AC8`: observability and real-signal controllability gap (proving detached process lifecycle, `daemon.lock` mutual exclusion, and real `SIGTERM` graceful stop during an in-flight export + fast `SIGKILL` escalation, runnable under repeated load runs at code review). Proposed change: compiled-binary test in `internal/cli/telemetry_daemon_test.go` running real `bin/factory telemetry daemon` and `bin/factory telemetry stop` against `telemetrytest.Collector` (`Started`/`Release` channels) plus injectable `StopOptions.Grace`/`KillGrace` (Verification Plan). State: **accepted**.

No proposed change was rejected. No criterion is unverifiable.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | Disabled early exit in `RunSample`, `StartDaemon`, `RunLoop`, and `telemetry daemon --foreground` (R1 AC2 -> `factory-agents`, R1 AC3 -> `factory-status`); `TestLifecycle_R1_AC*` |
| `R2` | `RunSample` (`sample.go`), 60 s `After` timeout, `RunLoop` (`daemon.go`), `internal/cli/telemetry_daemon.go` (`telemetry sample`, `--sample-interval` validation); `TestLifecycle_R2_AC*` |
| `R3` | `EventSource` (`events.go`: `factory.items`, `factory.questions.*` at exact `e.At` + zero-closing), `RunSample` (`sample.go`: `factory.agents`, `factory.lock.held_seconds`, `factory.disk.*`, `factory.attention.count` + zero-closing); `TestLifecycle_R3_AC*` |
| `R4` | `EventSource` (`events.go`), `FoldTimeline`, `PhaseSpanID`, `item.phase` spans with `factory.item.id` and `ParentSpanID = ItemSpanID`; `TestLifecycle_R4_AC*` |
| `R5` | `EventSource` (`events.go`: `question.asked`, `question.answered`, `decision` at exact `e.At`; R5.AC13–R5.AC15 reserved); `TestLifecycle_R5_AC*` |
| `R6` | `EventSource` (`events.go`: `review.round`, `finding.closed`, `finding.left` at exact `e.At`, `resolution_seconds`); `TestLifecycle_R6_AC*` |
| `R7` | `EventSource` (`events.go`: `signal` -> `retro.signal` at exact `e.At`); `TestLifecycle_R7_AC*` |
| `R8` | `RunSample` (`sample.go`: deduplicated `factory.attention` logs with `factory.attention.text` content); `TestLifecycle_R8_AC*` |
| `R9` | `LifecycleState` (`state.go`: `last_seq`, strict 4-key schema, `.bad` rename, `sample.lock` + `lifecycle.lock` split ownership), `FoldTimeline` unreadable/corrupt/cut-line tolerance; `TestLifecycle_R9_AC*` |
| `R12` | `FoldTimeline` (`events.go`), read-only on `board/events.jsonl`, zero `phases.jsonl`, ignores `board/STATUS.md`; `TestLifecycle_R12_AC*` |
| `R13` | `ReadPhaseTimeline`, `AttachSessionPhase`, `PhaseResolver` (`sample.go`, `events.go`); `TestLifecycle_R13_AC*` |
| `R14` | `R14` enrichment helper (`events.go`: `factory.item.id`, `factory.item.phase`, `PhaseSpanID`); `TestLifecycle_R14_AC*` |
| `R15` | `EmitResponseMetrics` (`sample.go`) + X's `PostResponseMetrics` (`gen_ai.client.token.usage`, unredacted `gen_ai.token.type`, `TokenBounds`); `TestLifecycle_R15_AC*` |
| `R16` | `EmitResponseMetrics` + X's `PostResponseMetrics` (`gen_ai.client.operation.duration`, `DurationBounds`); `TestLifecycle_R16_AC*` |
| `R17` | `EmitResponseMetrics` + `ClaudeCostSnapshot`/`ClaudeCostDelta`/`ClaudeCostSnapshotFromTotals` + X's `CostRecord`/`PostResponseMetrics` (`factory.cost.usd`, monotonic delta `asDouble`); `TestLifecycle_R17_AC*` |
| `R18` | `Series` persisted only after 2xx in X's `PostResponseMetrics`; no-op when empty; `TestLifecycle_R18_AC*` |
| `R20` | `RunLoop`, `StartDaemon`, `StopDaemon` (`daemon.go`), `internal/cli/telemetry_daemon.go`, X's `FormatStatus` (`ProbeDaemon`), real-process signal/lock test; `TestTelemetryDaemon_R20_AC*` |
| `NFR1` | Go standard library only (`go.mod` zero `require`), `gofmt`, `go vet`, `GOOS=darwin go build`, `-race`, injected clock/Herdr seams |
| `NFR2` | Disabled early exit before `EnsureState` or `status.Read`; `TestLifecycle_R1_AC1`, `R1.AC4`, `R20.AC1` |
| `NFR3` | Live status errors isolated from event-log export and daemon loop; `bin/factory status --json` format 1 untouched |
| `NFR4` | Board and Attention texts in `Content` only; `LifecycleState` keeps hashes and `last_seq` only |
| `NFR5` | `last_seq` deduplication, zero-closing once, no `phases.jsonl` file |
| `NFR6` | All signals routed through `internal/telemetry` OTLP encoders, `Cleaner`, and `Post` |
| `NFR7` | 60 s `LiveSampleOptions.Timeout` on `After`; `StopDaemon` bounded by `OTEL_EXPORTER_OTLP_TIMEOUT + 5s` |
| `NFR8` | Exact UTC `e.At` timestamps and `FoldTimeline` from `board/events.jsonl` |
| `NFR9` | Low-cardinality point attributes on `factory.agents` and response metrics |
| `NFR10` | `daemon.lock` single-instance guard, clean in-flight shutdown without final roots, reusable `RunLoop` for `factory serve` |
| `C1` | Merged `otel-core-and-exporter` (`a95ce86`); reuses `internal/telemetry` and `telemetrytest.Collector` without modifying X's files |
| `C2` | No new env vars; `--interval`/`--sample-interval` flags; exported `lifecycle.RunLoop` for `factory serve` |
| `C3` | `internal/telemetry/lifecycle` + `internal/cli/telemetry_daemon.go`; reads `board/events.jsonl` and `internal/status` in-process |
| `C4` | Scratch temp dirs, fake Herdr/disk, `127.0.0.1` `telemetrytest.Collector` only |
| `C5` | `bin/factory status --json` format 1 untouched |
| `C6` | `gofmt`, `go vet`, `go test -race`, `tests/lint.sh`; legacy Python and `tests/lifecycle.test.sh` untouched until E; full `tests/run.sh` at integration |
| `C7` | No vendor, host, user path, LAN IP, private name, or committed binary |
| `C8` | Coordinates with `agent-session-tracing` (`factory.item` parent and `PhaseResolver` bridge) |
| `C9` | `internal/agents/telemetry.go` and `internal/closing/telemetry.go` untouched until E |
| `C10` | Coordinates with `agent-session-tracing` and `otel-core-and-exporter` (`EmitResponseMetrics` bridge) |
| `C11` | Docs/parity deferred to D; `CHANGELOG.md` to R |
| `C12` | Preserves `daemon.lock`, `daemon.pid`, `cursors.json`, `last.json` contracts for `internal/status/telemetry.go` |

### Shared files

Queue integration order: `M -> X -> S -> L -> H -> C -> V -> D -> E -> R` (`A` already merged).

- **`internal/cli/`**: M (`command-registration`, merged first) and X (`otel-core-and-exporter`, merged into L at `a95ce86`) provide self-registering commands. L adds ONLY `internal/cli/telemetry_daemon.go` (registering `telemetry daemon`, `telemetry stop`, `telemetry sample` and linking `lifecycle` `Order=10`) and `internal/cli/telemetry_daemon_test.go`, touching zero files of M, X, S, H, C, or V. Once S and L meet (after S merges before L, or in D), a 12-line bridge file `internal/cli/telemetry_lifecycle_sessions.go` wires S's hooks to L with zero edits to existing files.
- **`internal/telemetry/`**: created by X (merged before L). L adds subpackage `internal/telemetry/lifecycle/` and edits zero files of X. S (`Order: 20`) and H (`Order: 15`, `internal/telemetry/commits`) add separate subpackages; V (`factory-serve`, after L) imports `internal/telemetry/lifecycle` (`RunLoop`) without editing L's files.
- **`scripts/telemetry*.py`, `tests/lifecycle.test.sh`, `internal/agents/telemetry.go`, `internal/closing/telemetry.go`, `references/running.md`, `SKILL.md`, `CHANGELOG.md`**: untouched by L. H updates `internal/closing/telemetry.go` for in-process `round.closed` only; D updates docs and adds the 0.6.0-Python-vs-Go parity proof; E removes the 17 Python files and `tests/lifecycle.test.sh` and switches `internal/agents/telemetry.go` and `internal/closing/telemetry.go` to `bin/factory telemetry`; R writes `0.7.0` and `CHANGELOG.md`.
