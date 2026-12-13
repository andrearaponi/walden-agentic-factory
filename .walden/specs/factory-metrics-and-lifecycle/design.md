---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-13T15:34:22Z
last_modified: 2026-12-13T15:34:22Z
approved_fingerprint: sha256:ba2b956bb6d6d0f72751bcdff76da5c7a5ef01f67c0c9c1e17a088b9b61be9e7
source_requirements_approved_at: 2026-12-13T14:58:46Z
source_requirements_fingerprint: sha256:0882b10a6b57b8880dfc351786a7884e699ae37512f11a4ff1bb15fad24a053f
---

# Feature Design

<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-11, for the stage-4 revision go-lifecycle-and-daemon -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-13, for the revision cost-attribution -->

## Architecture

Stage 4 moved factory lifecycle telemetry and the telemetry daemon into Go using the Go standard library only (`go.mod` stays at `go 1.22` with zero `require`). The `cost-attribution` revision extends that Go pipeline with lifetime response-target attribution on `factory.cost.usd` (`R17`) and a shared read-only offline attribution API (`R21`), making targeted changes in `internal/telemetry/otlp.go`, `internal/telemetry/sessions/`, `internal/telemetry/lifecycle/sample.go`, and `internal/cli/telemetry_bridge.go`.

The Markdown-rebuilding code (`telemetry_board.py` and `telemetry_phases.py`) was not ported: `board/events.jsonl` is folded directly via `internal/board` (`board.DecodeLine` and `board.Apply`) with a persisted sequence cursor, so event-derived gauges (`factory.items`, `factory.questions.blocking`, `factory.questions.non_blocking`), `item.phase` spans, and board logs (`operator.question`, `operator.decision`, `review.finding.opened`, `review.finding.closed`, `retro.signal`) carry exact UTC event timestamps `e.At`, and `board/events.jsonl` itself provides the append-only phase timeline with no separate `phases.jsonl` file. Live machine gauges (`factory.agents`, `factory.lock.held_seconds`, `factory.disk.free_gb`, `factory.disk.min_free_gb`, `factory.attention.count`) and `factory.attention` logs come from calling `internal/status.Read` in-process during each live sample.

### Package layout

| File | Responsibility |
| --- | --- |
| `internal/telemetry/lifecycle/state.go` | `LifecycleState` (`state/telemetry/lifecycle.json`, strict 4-key schema), `LoadLifecycle` and `UpdateLifecycle` (serialized under short-lived `state/telemetry/lifecycle.lock`, corrupt/invalid JSON renamed to `lifecycle.json.bad`, `R9.AC3`, atomic `telemetry.WriteWhole`), `LockSample` (`state/telemetry/sample.lock`, `R9.AC4`), `NormalizePhase`, `PhaseSpanID` (exact integer `formatSec6`), `GaugeKey` |
| `internal/telemetry/lifecycle/events.go` | `PhaseTimeline`, `PhaseTransition`, `FoldTimeline` (`R12`, direct read-only `\n`-line fold via `board.DecodeLine`/`board.Apply` with sequence-gap tolerance), `PhaseAt` (`R13`), `PhaseEntryAt` (`R14`), `EventSource` implementing `telemetry.Source` (`Name() == "lifecycle"`, `Order() == 10`) registered via `telemetry.RegisterSource`, emitting event-derived gauges (`R3.AC1`, `R3.AC3`, `R3.AC4`, `R3.AC11`), `item.phase` spans (`R4`), and board logs (`R5`–`R7`, `R14`) at exact UTC event timestamps `e.At` |
| `internal/telemetry/lifecycle/sample.go` | `LiveSampleOptions`, `RunSample` (in-process `internal/status.Read` bounded by 60 s on injected clock, `R2`, `R3.AC2`, `R3.AC5`–`R3.AC12`, `R8`), plus standalone helpers `AttachSessionPhase` (`R13`), `ClaudeCostSnapshot`, `ClaudeCostDelta`, `ClaudeCostSnapshotFromTotals`, `MixedClaudeCostSnapshotFromTotals`, and `EmitResponseMetrics` (`R15`–`R18`) |
| `internal/telemetry/lifecycle/daemon.go` | Exported reusable `RunLoop(ctx, factoryDir, LoopOptions)` (shared by the standalone daemon AND `factory serve`), `StartDaemon` (`StartOptions`), `StopDaemon` (`StopOptions`), `TryLockDaemon` (`state/telemetry/daemon.lock`), `WritePID`/`RemovePID` (`state/telemetry/daemon.pid`), `DaemonLog` (`state/telemetry/daemon.log`) (`R2.AC4`, `R2.AC9`, `R20`) |
| `internal/cli/telemetry_daemon.go` | Imports `internal/telemetry/lifecycle` (linking `EventSource` `Order=10` into `bin/factory`) and registers `factory telemetry daemon [--interval <sec>] [--sample-interval <sec>] [--foreground]`, `factory telemetry stop`, and `factory telemetry sample` via `register(...)` |
| `internal/cli/telemetry_bridge.go` | Wires `sessions.RegisterPhaseResolver(lifecycle.PhaseResolver)` and `sessions.RegisterResponseMetricsHook(...)` (passing `Agent`, `Item`, `Mixed`, `WhenNano`, `Amount` to `lifecycle.EmitResponseMetrics`) |

`internal/agents/telemetry.go`, `internal/closing/telemetry.go`, `references/running.md`, `SKILL.md`, and `CHANGELOG.md` stay untouched in this revision (`C6`, `C9`, `C11`).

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

### Boundaries with `script-event-hooks`, `agent-session-tracing`, `factory-serve`, and `factory-costs`

- **Boundary with `script-event-hooks`**: `internal/telemetry/commits` (`Order: 15`, blank-imported by `internal/cli/telemetry_commits.go`) owns `factory.git.commit`, `state/telemetry/commits.txt`, and code counters. `lifecycle.RunLoop` invokes `telemetry.ExportPass` so commits export automatically. `RunSample` appends live-state gauge and `factory.attention` spool lines to `state/telemetry/events.jsonl` without sending HTTP requests (`R2.AC2`), and `ExportPass` delivers them through `exportSpool`.
- **Boundary with `agent-session-tracing`**: `internal/telemetry/lifecycle` has zero imports of `internal/telemetry/sessions` (no import cycle). `internal/cli/telemetry_bridge.go` wires `sessions.RegisterPhaseResolver(lifecycle.PhaseResolver)` and `sessions.RegisterResponseMetricsHook(...)` (converting `*sessions.ClaudeCostSnapshot` to `*lifecycle.ClaudeCostSnapshot`, including `Mixed`) in `init()`.
- **Boundary with `factory-serve`**: `lifecycle.RunLoop(ctx, factoryDir, opts)` is an exported blocking function called in-process by `factory serve` alongside its watches, while `factory telemetry daemon` and `factory telemetry stop` stay standalone commands sharing `state/telemetry/daemon.lock` and `daemon.pid`.
- **Boundary with `factory-status` and `factory-close`**: `internal/status/telemetry.go` reads `state/telemetry/daemon.lock`, `daemon.pid`, `cursors.json`, and `last.json` in the exact formats preserved here (`C12`).

### Revision `cost-attribution` (2026-12-13): session item attribution and read-only offline attribution (`R17`, `R21`)

In 0.8.0, `internal/telemetry/sessions/export.go#buildClaudeCostSnapshot` attributed an ended Claude Code session's entire `cost-state` total to `s.Last.Item` (the item of the session's last response, and `""` whenever `held.id == ""` cleared `s.Last`). This revision replaces last-response attribution with lifetime response-target attribution on `factory.cost.usd` and exposes the shared read-only attribution API for `factory-costs` (`C`) and `review-rework` (`R`) without touching telemetry cursors.

#### Files changed or added by `cost-attribution`

| File | Responsibility |
| --- | --- |
| `internal/telemetry/sessions/state.go` | Adds optional backward-compatible `CostItems *[]string` (`json:"cost_items,omitempty"`) to `SessionState` (`nil`/omitted on pi; initialized to `&[]string{}` in `NewSessionState("claude")` so every new Claude cursor marshals `"cost_items":[]` even after a pre-response compaction), deep-copied in `CopyState`; adds `MaxCostItems = 256`, `(*SessionState).RecordCostItem(item string)` (deduplicating unique targets in sorted order, capped at `MaxCostItems` for bounded `cursors.json`, `NFR5`), and `ClassifySessionItem(targets []string) (item string, mixed bool)`; updates `parseSessionShape` and `LoadState` for strict validation and 0.8.0 cursor upgrade seeding |
| `internal/telemetry/sessions/reader.go` | Adds `Mixed bool` to `ClaudeCostSnapshot`; calls `r.S.RecordCostItem(item)` inside `FinalizeHeld()` for every finalized Claude Code response (including responses without `message.id`), reusing package-internal `matchPromptItem` and `chooseItem` shared with `attribution.go` |
| `internal/telemetry/sessions/export.go` | Updates `buildClaudeCostSnapshot` to call `ClassifySessionItem(s.costItemsSlice())` instead of reading `s.Last.Item`, populating `Item` and `Mixed` on `ClaudeCostSnapshot` |
| `internal/telemetry/sessions/attribution.go` *(new)* | Implements `R21`: `AttributionClass` (`AttributionNone`, `AttributionValue`, `AttributionMixed`), `DimensionAttribution`, `ClassifyDimension`, `AttributedResponse`, `AttributedSession`, `ReadAttributedOptions`, `AttributedReport`, and `ReadAttributed` strictly read-only without opening or locking `state/telemetry/` |
| `internal/telemetry/otlp.go` | Keeps `CostRecord(agent, item, whenNano, amount)` unchanged; adds `MixedCostRecord(agent, whenNano, amount)` setting `Item: ""` and `Attrs["factory.cost.attribution"] = "mixed"`; adds `"factory.cost.attribution"` to the `pointAttributes` key list in `ResponseMetrics` for `factory.cost.usd` (omitted when absent, preserving exact 0.6.0/0.8.0 parity on every unambiguous point) |
| `internal/telemetry/lifecycle/sample.go` | Adds `Mixed bool` to `lifecycle.ClaudeCostSnapshot`, adds `MixedClaudeCostSnapshotFromTotals`, and updates `EmitResponseMetrics` to build `telemetry.MixedCostRecord` when `endedClaude.Mixed` is true (always forcing `Item: ""`) and `telemetry.CostRecord` otherwise |
| `internal/cli/telemetry_bridge.go` | Copies `Mixed: endedClaude.Mixed` when adapting `*sessions.ClaudeCostSnapshot` to `*lifecycle.ClaudeCostSnapshot` |

Files explicitly NOT touched by `cost-attribution`: `internal/telemetry/sessions/discover.go` and `internal/telemetry/sessions/commands.go` (avoiding any merge overlap with item T `tool-efficiency`), `internal/costs/*` and `internal/cli/costs*.go` (owned by item C `factory-costs`), `internal/cli/telemetry_parity_test.go` and its `testdata/telemetry-parity/` reference captures (`C13`), and `CHANGELOG.md` (delivery step).

#### Session attribution classification and cursor rules (`R17.AC6`, `R17.AC9`–`R17.AC12`, `R21.AC1`–`R21.AC5`)

One pure function governs both OTLP `factory.cost.usd` attribution (`R17`) and all four offline breakdown dimensions (`R21`):

```go
const MaxCostItems = 256

type AttributionClass string

const (
	AttributionNone  AttributionClass = "none"
	AttributionValue AttributionClass = "value"
	AttributionMixed AttributionClass = "mixed"
)

type DimensionAttribution struct {
	Class AttributionClass
	Value string // non-empty iff Class == AttributionValue
}

func ClassifyDimension(values []string) DimensionAttribution
func ClassifySessionItem(targets []string) (item string, mixed bool)
```

Deduplicating `values` (where `""` represents pure round, no phase, missing model, or unassigned role):
- 0 distinct values, or `{""}` -> `AttributionNone` (for `ClassifySessionItem`: `item = ""`, `mixed = false`, pure round work, omitting both `factory.item.id` and `factory.cost.attribution`);
- `{v}` with `v != ""` -> `AttributionValue{Value: v}` (for `ClassifySessionItem`: `item = v`, `mixed = false`, emitting `factory.item.id = v` and omitting `factory.cost.attribution`);
- 2 or more distinct values (e.g., `{"X", "Y"}` or `{"X", ""}`) -> `AttributionMixed` (for `ClassifySessionItem`: `item = ""`, `mixed = true`, omitting `factory.item.id` and emitting `factory.cost.attribution = "mixed"`).

**`SessionState.CostItems *[]string` persistence, validation, and 0.8.0 cursor upgrade (`state.go`)**:
- `NewSessionState("claude")` initializes `CostItems` to `&[]string{}` (marshaling `"cost_items":[]` in `cursors.json`); `NewSessionState("pi")` leaves `CostItems == nil` (omitted by `omitempty`, zero change to pi cursors).
- Why pointer-to-slice (`*[]string`): in `reader.go`, a Claude `compact_boundary` before the first response calls `r.inSession("", ...)` and inserts `Traces[""]` with zero responses. Marshaling `"cost_items":[]` distinguishes a fresh/compaction-only session (key present -> empty slice, NOT seeded from `Traces[""]`) from a genuine 0.6.0/0.8.0 legacy cursor (key absent -> seeded once on load). Thus a pre-response compaction followed by responses on item `X` stays `["X"]` (single item `X`, `R17.AC6`).
- `(*SessionState).RecordCostItem(item string)` deduplicates unique targets in sorted order and stops adding beyond `MaxCostItems` (256; once `len >= 2` the session is already permanently mixed), keeping `cursors.json` bounded (`NFR5`).
- `parseSessionShape`: on `"current"` and `"hierarchy"` shapes for `kind == "claude"`, `"cost_items"` is optional. When present in JSON, it MUST be a non-null JSON array of strings of length at most `MaxCostItems` (`null`, non-arrays, non-string elements, or oversized arrays fail validation and reset that file's cursor cleanly); when valid on `"current"` shape, `LoadState` returns `upgraded == false` (preserving `TestSessions_StateLoadAndUpgrade` in `state_test.go`).
- When `"cost_items"` is absent from JSON on any loaded Claude Code cursor (`"first"`, `"hierarchy"`, or `"current"` shape from 0.6.0/0.8.0): `LoadState` initializes `CostItems = &[]string{}` and seeds it from all keys of `Stretch`, all keys of `Traces`, `derefStr(Turn.Item)` whenever `Turn != nil` (explicitly recording `""` when `Turn.Item == nil`, because `reader.go` encodes pure-round `""` as `nil`), and `derefStr(Last.Item)` whenever `Last != nil` (explicitly recording `""` when `Last.Item == nil`, covering `"first"` shape upgrades where `Traces`/`Stretch`/`Turn` are empty).

**Cross-cycle, restart, and reopening semantics (`R17.AC11`) and monotonic vs cursor-free invariant (`R21.AC1`, `NFR11`)**:
- Every finalized Claude Code response calls `r.S.RecordCostItem(item)` (rolled back automatically on `ReadSessionBatch` checkpoint rollback via `CopyState`).
- When an exporter restarts and an already-mixed session reopens with a higher `totalCostUSD` (`1.25 -> 2.00`), `LoadState` restores `CostItems` and `CostAdded`, `CostToAdd` computes only the positive delta (`0.75`), and `ResponseMetrics` emits `0.75` on the same `factory.cost.attribution = "mixed"` series with delta continuity (`startTimeUnixNano == previous timeUnixNano` from `Cursors.Series`).
- When a session that previously exported a monotonic delta as single-item (`X` at `1.00`) or pure-round is reopened with a response in another trace target (`Y` at `1.75`), `CostItems` grows to `["X", "Y"]`, previously exported monotonic points stay untouched, and only the new positive delta (`0.75`) is emitted on the mixed series (`factory.cost.attribution = "mixed"`, no `factory.item.id`).
- **Exact reconciliation invariant between monotonic OTLP (`R17`) and cursor-free `ReadAttributed` (`R21`)**: both views ALWAYS agree on total known cost across all closed sessions, and ALWAYS agree per bucket (`X`, `Y`, `round`, `mixed`) on every closed session that did not change attribution class after an earlier `factory.cost.usd` export (including reopening an already-mixed session `1.25 -> 2.00` and any cursor-deleted OTLP replay from byte 0). Only when a session changes attribution class after an earlier monotonic export (`R17.AC11` case c: `X` at `1.00` then reopened on `Y` at `1.75`) do per-bucket views differ by design (monotonic OTLP keeps `X = 1.00, mixed = 0.75, total = 1.75`; cursor-free `ReadAttributed` reads byte 0..EOF without `cursors.json` and reports `mixed = 1.75, total = 1.75`; recorded in operator question 6).
- When `board/events.jsonl` is absent, unreadable, or has no items (`R17.AC12`), `ReadItems` returns an empty map so every response gets `item == ""`, `CostItems` is `[""]`, and `ClassifySessionItem` returns `("", false)` without guessing.

#### Shared read-only offline attribution API (`internal/telemetry/sessions/attribution.go`, `R21`)

```go
type AttributedResponse struct {
	Timestamp  *time.Time // discover.go timestamp (drives --since, First, Last)
	StartNano  uint64     // reader.go start instant (drives opts.PhaseAt / R13.AC1; 0 on subagents)
	Model      string     // discover.go display model ("-" when missing; normalized to "" for ModelAttr)
	Item       string     // reader.go item attribution ("" for round trace, agent-session-tracing R4)
	ItemSource string     // "prompt", "path", "holder", or ""
	Phase      string     // "" when Subagent, Item == "", StartNano == 0, or no phase at StartNano (R13.AC1)
	Output     int64      // discover.go raw output / output_tokens
	CacheWrite int64      // discover.go raw cacheWrite / cache_creation_input_tokens
	CacheRead  int64      // discover.go raw cacheRead / cache_read_input_tokens
	Input      int64      // discover.go raw uncached input / input_tokens (never adding cache tokens)
	Tools      int        // discover.go count of all toolCall / tool_use parts regardless of id
	Cost       *float64   // pi native per-response cost (non-nil, 0.0 when omitted); ALWAYS nil for Claude Code
	Subagent   bool       // true when read from <stem>/subagents/*.jsonl
}

type AttributedSession struct {
	Kind         string // "pi" or "claude"
	Path         string
	File         string
	Agent        string
	Role         string // from team.tsv via ReadRoles, or ""
	Started      *time.Time
	First        *time.Time
	Last         *time.Time
	Responses    []AttributedResponse
	Compactions  int
	Cost         *float64 // nil when unknown (Claude without numeric cost-state, untimestamped under --since, or Started < Since)
	HasCostState bool     // true when Claude main file had a valid numeric cost-state (distinguishes open vs started-before-since for C)
	ItemAttr     DimensionAttribution
	PhaseAttr    DimensionAttribution
	ModelAttr    DimensionAttribution
	RoleAttr     DimensionAttribution
}

type ReadAttributedOptions struct {
	Discover         DiscoverOptions
	Since            *time.Time
	IncludeSubagents bool
	PhaseAt          func(item string, startNano uint64) string // e.g. lifecycle.PhaseResolver(absFactory)
}

type AttributedReport struct {
	Sessions        []AttributedSession
	SearchedFolders []string
}

func ReadAttributed(absFactory, realFactory string, opts ReadAttributedOptions) *AttributedReport
```

**Single ownership rule (`discover.go` vs `reader.go`)**:
- **`discover.go` (`ReadUsage` / `factory-costs`) owns** discovery, line reading, UTF-8 sanitization, `--since` filtering, zero-response session exclusion, and every usage, token, tool-count, compaction, timestamp, and cost field that `bin/factory costs` displays or sums, so `factory costs --by` in C reconciles with default `factory costs` without editing `attribution.go`.
- **`reader.go` (`agent-session-tracing` R4) + `opts.PhaseAt` (`R13.AC1`) + `ReadRoles` own** every item, phase, role, and dimension-classification field (`Item`, `ItemSource`, `StartNano`, `Phase`, `Role`, `ItemAttr`, `PhaseAttr`, `ModelAttr`, `RoleAttr`).
- **Two explicit `R21` invariants beyond `ReadUsage`**: (a) in the main Claude Code file (`index == 0`), `"isSidechain": true` lines are skipped to match `reader.go` / `R17` (`agent-session-tracing` R1 AC4), whereas in `<stem>/subagents/*.jsonl` (`index > 0`) `"isSidechain": true` lines are NOT skipped (matching `discover.go` / `factory-costs` R2 AC3; `ReadUsage` itself does not filter `isSidechain` on `index == 0`); (b) under `opts.Since != nil`, any non-synthetic Claude Code assistant response without a valid timestamp forces `Cost = nil` (`R21.AC5`) so an untimestamped pre-window session cannot charge its full `totalCostUSD` to post-`--since` responses.

**Complete field-by-field ownership contract**:

| Struct & Field | Owner | Exact Rule |
| --- | --- | --- |
| `AttributedReport.SearchedFolders` | `discover.go` | Deduplicated folder paths in `DiscoverFolders` order (same as `costs.Read`). |
| `AttributedReport.Sessions` | `discover.go` | Sorted `DiscoverFiles` order; unreadable main files skipped; sessions with `len(Responses) == 0` after `--since` excluded (`factory-costs` R2 AC6); unreadable sub-agent files skipped without dropping the main file. |
| `AttributedSession.Kind`, `Path`, `File` | `discover.go` | From `DiscoverFiles` (`"pi"` or `"claude"`, resolved symlink path, `filepath.Base(path)`). |
| `AttributedSession.Agent` | `discover.go` / `reader.go` | Latest non-empty `session_info.name` (pi) or main-file `agentName` (Claude Code; sub-agent `agentName` ignored). |
| `AttributedSession.Role` | `ReadRoles` (`R21`) | `roles[Agent]` from `ReadRoles(absFactory)`; `""` when `team.tsv` is absent/empty/unreadable or agent is unlisted (`R21.AC3`). |
| `AttributedSession.Started` | `discover.go` | Earliest valid non-synthetic assistant `Timestamp` across main file AND folded sub-agents before `--since` filtering (`factory-costs` R3 AC3–AC4); `nil` on pi (matching `ReadUsage`) and when no Claude assistant response has a valid timestamp. |
| `AttributedSession.First`, `Last` | `discover.go` | Min/max non-nil `Timestamp` across counted `Responses` (`discover.go#countResponseUsage`). |
| `AttributedSession.Compactions` | `discover.go` | Count of `type == "compaction"` (pi) or `type == "system" && subtype == "compact_boundary"` (Claude, main + folded sub-agents) passing `usageInside(at, opts.Since)`. |
| `AttributedSession.HasCostState` | `discover.go` (`R21`) | `false` on pi; on Claude Code, `true` iff main file's final `cost-state` line had a valid finite numeric `totalCostUSD` (`usageFloat64`, sub-agent `cost-state` ignored), exposing the open vs started-before-`--since` split to C. |
| `AttributedSession.Cost` | `discover.go` + `R21.AC5` | pi: always non-nil `*float64` equal to the sum of counted `AttributedResponse.Cost` (`0.0` when omitted). Claude Code: main-file final numeric `cost-state` when `opts.Since == nil`, or when `opts.Since != nil && !hasUntimestampedAssistant && Started != nil && !Started.Before(*opts.Since)`; else `nil` (unknown, distinct from `0.00`). |
| `AttributedSession.ItemAttr`, `PhaseAttr` | `reader.go` + `PhaseAt` (`R21`) | `ClassifyDimension` independently over main-file (`!Subagent`) counted responses' `Item` and `Phase`, so two phases of one item `X` yield `ItemAttr = {AttributionValue, "X"}` and `PhaseAttr = {AttributionMixed}` (`R21.AC4`). |
| `AttributedSession.ModelAttr` | `discover.go` + `R21` | `ClassifyDimension` over all counted responses' `Model` (main + folded sub-agents), normalizing `""` and `"-"` to `""` so missing models yield `AttributionNone` rather than `AttributionValue{"-"}`. |
| `AttributedSession.RoleAttr` | `ReadRoles` (`R21`) | `ClassifyDimension([]string{Role})` (`AttributionValue{Role}` when `Role != ""`, else `AttributionNone`). |
| `AttributedResponse.Timestamp` | `discover.go` | Parsed via `parseUsageTime`: outer `event["timestamp"]` else `msg["timestamp"]` for pi; first counted line's `event["timestamp"]` for Claude Code. Drives `--since`, `Started`, `First`, and `Last`. |
| `AttributedResponse.StartNano` | `reader.go` (`R13.AC1`) | pi: `ParseMSSeconds(msg["timestamp"])` else `ParseISOSeconds(event["timestamp"])` else prior line's `lastTime` (`agent-session-tracing` R2 AC11). Claude main file: prior non-queued main-file line's `lastTime` else response's first line `ParseISOSeconds(event["timestamp"])` (R2 AC12). `0` when unavailable or `Subagent == true`. Feeds `opts.PhaseAt` only. |
| `AttributedResponse.Model` | `discover.go` | pi: `msg["model"]` else latest `model_change.modelId`, else `"-"`. Claude: first counted line's `msg["model"]` (lines with `<` prefix skipped as synthetic), else `"-"`. Matches `UsageSummary.Models` keys. |
| `AttributedResponse.Output`, `CacheWrite`, `CacheRead`, `Input` | `discover.go` | Parsed via `usageInt64` from the first counted line's `usage` (never clobbered by later lines of the same `message.id` omitting `usage`): pi `output`/`cacheWrite`/`cacheRead`/`input`; Claude `output_tokens`/`cache_creation_input_tokens`/`cache_read_input_tokens`/`input_tokens`. `Input` is raw uncached input (never summing cache tokens). |
| `AttributedResponse.Tools` | `discover.go` | Count of every `toolCall` (pi) or `tool_use` (Claude) part in `msg["content"]` regardless of `id`, accumulated across all in-window lines sharing a Claude `message.id` (contiguous or non-contiguous via per-file `seenIdx` keyed by `fmt.Sprintf("%T:%v", rawID, rawID)`). |
| `AttributedResponse.Cost` | `discover.go` (`R21.AC5`) | pi: always non-nil `*float64` from `usage["cost"]` (or `usage["cost"]["total"]`, defaulting to `0.0` when omitted or non-numeric). Claude Code: always `nil` (`agent-session-tracing` R2 AC6). |
| `AttributedResponse.Subagent` | `discover.go` | `false` for pi and Claude main file (`index == 0`); `true` for folded `<stem>/subagents/*.jsonl` (`index > 0`, sorted by filename, when `opts.IncludeSubagents == true`). |
| `AttributedResponse.Item`, `ItemSource` | `reader.go` (`R4`) | Resolved via package-internal `matchPromptItem` + `chooseItem`: (1) sticky prompt item, (2) unique worktree match via `extractWorktreeNames` on `arguments`/`input` of `id`-bearing `toolCall`/`tool_use` parts (accumulated across contiguous lines of a Claude `message.id`), (3) unique `Holder == Agent` from `ReadItems`. Always `("", "")` on sub-agents or when `board/events.jsonl` is absent/empty/unreadable (`R21.AC3`). |
| `AttributedResponse.Phase` | `opts.PhaseAt` (`R13.AC1`) | `opts.PhaseAt(Item, StartNano)` when `!Subagent && Item != "" && StartNano != 0 && opts.PhaseAt != nil`; else `""`. |

**Parsing and isolation mechanics**:
1. **Zero import cycle & strictly read-only (`R21.AC2`)**: `sessions` keeps zero dependency on `lifecycle`; callers pass `PhaseAt: lifecycle.PhaseResolver(absFactory)`. Calls only `DiscoverFolders`, `DiscoverFiles`, `ReadItems`, `ReadRoles`, `opts.PhaseAt`, and read-only `os.Open`. Never touches `state/telemetry/` or `cursors.json`.
2. **Line scanning & UTF-8 (`discover.go`)**: reuses `forEachUsageEvent` (reading `\n`-terminated lines AND non-empty final EOF lines without trailing `\n`, sanitizing invalid UTF-8 bytes with `strings.ToValidUTF8`, and decoding strict JSON objects with `UseNumber()`).
3. **Sticky prompts, `QueuedPromptText`, and multi-line Claude `message.id`**: tracks sticky prompt item (`matchPromptItem`) and `lastTime` from byte 0 before `--since` filtering; buffers `QueuedPromptText` attachments and applies them ONLY after finalizing any currently held Claude Code response (`reader.go#TakeQueued`, `agent-session-tracing` R4 AC10); and holds contiguous lines of a Claude `message.id` to accumulate `id`-bearing `tool_use` worktree paths before `chooseItem` while keeping the first counted line's `Timestamp`, `Model`, and `usage` (never overwritten by later lines omitting `usage`) and accumulating `Tools` across all in-window lines of that `message.id` via per-file `seenIdx`.
4. **Sub-agent folding**: `<stem>/subagents/*.jsonl` (`index > 0`, when `opts.IncludeSubagents == true`) keeps `"isSidechain": true` lines, deduplicates `message.id` independently per file, ignores sub-agent `agentName` and `cost-state`, and emits responses with `Subagent: true`, `Item: ""`, `ItemSource: ""`, `StartNano: 0`, `Phase: ""`, `Cost: nil` that contribute to `Responses`, `Tools`, tokens, `Compactions`, `Started`, `First`, `Last`, and `ModelAttr`.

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
- **`ClaudeCostSnapshot`**, **`ClaudeCostDelta`**, **`ClaudeCostSnapshotFromTotals`**, **`MixedClaudeCostSnapshotFromTotals`**, and **`EmitResponseMetrics`**:
  - `ClaudeCostSnapshot` (`Agent string`, `Item string`, `Mixed bool`, `WhenNano uint64`, `Amount float64`) matches `sessions.ClaudeCostSnapshot` field-for-field so `internal/cli/telemetry_bridge.go` copies all five fields (including `Mixed`) directly with zero round-trips.
  - `ClaudeCostDelta(cost, costAdded *string) (float64, bool)`: returns `(0, false)` when `cost == nil`; defaults `costAdded == nil` to `"0"`; validates finite decimal syntax on both strings via `parseRat` (strict decimal pattern `^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?$` + finite `strconv.ParseFloat` check before `(*big.Rat).SetString`, rejecting fractions `"1/2"`, hex `"0x10"`, `"n/a"`, `"NaN"`, `"Inf"`), computes `delta = cost - costAdded` in `math/big.Rat`, and returns `(deltaFloat, true)` iff `delta.Sign() > 0` (`R17.AC5`–`R17.AC8`).
  - `ClaudeCostSnapshotFromTotals(agent, item string, whenNano uint64, cost, costAdded *string) *ClaudeCostSnapshot`: returns `nil` when `whenNano == 0` or `!ok` from `ClaudeCostDelta`; otherwise returns `&ClaudeCostSnapshot{Agent: agent, Item: item, Mixed: false, WhenNano: whenNano, Amount: amount}`.
  - `MixedClaudeCostSnapshotFromTotals(agent string, whenNano uint64, cost, costAdded *string) *ClaudeCostSnapshot`: returns `nil` when `whenNano == 0` or `!ok` from `ClaudeCostDelta`; otherwise returns `&ClaudeCostSnapshot{Agent: agent, Item: "", Mixed: true, WhenNano: whenNano, Amount: amount}` (`R17.AC9`–`R17.AC11`).
  - `EmitResponseMetrics(ctx context.Context, pass *telemetry.ExportContext, records []telemetry.Record, endedClaude *ClaudeCostSnapshot) (costAdded bool, err error)`: when `endedClaude != nil && endedClaude.WhenNano != 0 && !math.IsNaN(endedClaude.Amount) && !math.IsInf(endedClaude.Amount, 0) && endedClaude.Amount > 0`, builds `telemetry.MixedCostRecord(endedClaude.Agent, endedClaude.WhenNano, endedClaude.Amount)` (`gen_ai.provider.name = "anthropic"`, `agent.name`, `factory.cost.attribution = "mixed"`, no `factory.item.id`, no `gen_ai.request.model`) if `endedClaude.Mixed` is true, or `telemetry.CostRecord(endedClaude.Agent, endedClaude.Item, endedClaude.WhenNano, endedClaude.Amount)` (`gen_ai.provider.name = "anthropic"`, `agent.name`, optional `factory.item.id`, no `gen_ai.request.model`, no `factory.cost.attribution`) otherwise (else `costRec == nil`); calls X's `pass.PostResponseMetrics(ctx, records, costRec)` (which builds `gen_ai.client.token.usage` with `TokenBounds` and uncleaned `gen_ai.token.type`, `gen_ai.client.operation.duration` with `DurationBounds`, and monotonic delta `factory.cost.usd` with `asDouble` clamping negative values to 0, skips posting when empty `R18.AC2`, and updates `pass.Cursors.Series` only after 2xx `R18.AC1`); returns `(costRec != nil, nil)` on success.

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
4. **Chosen: keep `internal/telemetry/lifecycle` free of any import of `internal/telemetry/sessions` (exporting `PhaseResolver` and `EmitResponseMetrics`, wired in `internal/cli/telemetry_bridge.go`) over creating a circular import.** Keeps both telemetry subpackages cleanly layered and testable standalone across all 112 active ACs.
5. **Chosen: `factory telemetry daemon --foreground` spawned by `StartDaemon` + exported `lifecycle.RunLoop` over an extra hidden subcommand or separate `serve` loop.** Gives `factory serve` the exact same single-instance `daemon.lock` loop and provides a clean process boundary for real-signal stress testing (`R20.AC6`).
6. **Chosen: `internal/telemetry/commits` (`Order: 15`) owns `factory.git.commit` / `commits.txt` while `lifecycle.RunLoop` runs `ExportPass`.** Zero duplication of commit scanning.
7. **Chosen (`cost-attribution`): omit `factory.item.id` and add `factory.cost.attribution` = `mixed` only on mixed Claude Code `factory.cost.usd` points over adding an attribution attribute to all points or placing a sentinel value in `factory.item.id`.** Preserves exact 0.6.0 and 0.8.0 OTLP parity on every unambiguous single-item and pure-round point (`C13`, zero changes to `telemetry_parity_test.go` or its reference captures), prevents collision with real item IDs, and keeps mixed work cleanly distinct from pure round work.
8. **Chosen (`cost-attribution`): persist optional `CostItems *[]string` (`cost_items`, initialized to `&[]string{}` for Claude Code and `nil` for pi) in `SessionState` (`state/telemetry/cursors.json`) and add `MixedCostRecord` beside `CostRecord` over modifying `CostRecord`'s signature or re-scanning session files on every closing pass.** Preserves incremental O(appended bytes) export across restarts and reopenings (`R17.AC11`), distinguishes pre-response compaction cursors (`"cost_items":[]`) from legacy 0.8.0 cursors (key absent -> seeded once from `Stretch`/`Traces`/`Turn`/`Last`), caps unique entries at `MaxCostItems` (`NFR5`), and keeps all existing `CostRecord` callers and tests unchanged.
9. **Chosen (`cost-attribution`): place `R21`'s shared read-only attribution API in a new file `internal/telemetry/sessions/attribution.go` with a `PhaseAt` callback seam over modifying `discover.go` or importing `lifecycle` inside `sessions`.** Keeps zero import cycle between `sessions` and `lifecycle`, reuses `reader.go`'s exact `matchPromptItem` and `chooseItem` helpers, and keeps A's files completely disjoint from item T (`tool-efficiency`).

## Simplicity And Elegance Review

- Four focused files in `internal/telemetry/lifecycle` (`state.go`, `events.go`, `sample.go`, `daemon.go`), one registration file `internal/cli/telemetry_daemon.go`, and one read-only attribution file `internal/telemetry/sessions/attribution.go` alongside minimal targeted edits for `CostItems`/`Mixed` in `sessions/{state,reader,export}.go`, `telemetry/otlp.go`, `lifecycle/sample.go`, and `cli/telemetry_bridge.go`.
- Single `ClassifyDimension` function powers both OTLP `factory.cost.usd` mixed classification (`R17`) and all four offline breakdown dimensions (`R21`), while `attribution.go` reuses package-internal `forEachUsageEvent`/`parseUsageTime`/`usageInt64`/`usageFloat64` (`discover.go`) for all usage fields and `matchPromptItem`/`chooseItem` (`reader.go`) for all attribution fields under one explicit ownership table.
- Single `FoldTimeline` function powers `item.phase` spans (`R4`), phase timeline (`R12`), session span phase lookup (`R13`), board log `spanId`/`factory.item.phase` enrichment (`R14`), and `R21`'s `PhaseAt` callback via `lifecycle.PhaseResolver`.
- Single `RunLoop` function powers both `factory telemetry daemon` and `factory serve`, sharing one `daemon.lock` and one `daemon.pid`.
- Zero global mutable state in `RunLoop`, `RunSample`, `EventSource`, or `ReadAttributed`, keeping every Go test `-race`-clean.

## Failure Modes And Tradeoffs

- **Live `internal/status.Read` hangs or fails (`R2.AC6`–`R2.AC9`)**: canceled at 60 s on `opts.After`; no live gauges or Attention logs written; `EventSource` still exports `board/events.jsonl` records; `RunSample` exits 1 naming `factory status`, while `RunLoop` logs once and retries at the next sample interval.
- **In-flight export during `SIGTERM` (`R20.AC6`)**: `RunLoop` gives the active `ExportPass` a bounded shutdown grace (`OTEL_EXPORTER_OTLP_TIMEOUT + 2s`) so `cursors.json` is never half-written, while `StopDaemon` waits up to `OTEL_EXPORTER_OTLP_TIMEOUT + 5s` before escalating to `SIGKILL` (+ 5 s).
- **Concurrent `factory status` probing `daemon.lock` during `StartDaemon`**: `StartDaemon` waits up to 10 s for the child's PID to appear; a microsecond probe does not fail startup.
- **Corrupt `state/telemetry/lifecycle.json` (`R9.AC3`)**: renamed to `lifecycle.json.bad`; `EventSource` re-exports from `seq 1` with identical deterministic `item.phase` `spanId`s (`R4.AC8`), preserving at-least-once semantics.
- **Corrupt or trailing cut line in `board/events.jsonl` (`R9.AC5`, `R12.AC4`)**: skipped by `FoldTimeline`'s line-by-line `board.DecodeLine`/`board.Apply` scan (tolerating both in-place and inserted corrupt lines and any read error on `board/events.jsonl`) without modifying `board/events.jsonl`; valid events export cleanly.
- **Negative or non-growing Claude `cost-state` (`R17.AC7`, `R17.AC8`)**: only positive deltas (`Cost - CostAdded > 0`) emit to monotonic `factory.cost.usd`; non-numeric totals emit nothing.
- **Single-item or pure-round Claude Code session reopened on a different target (`R17.AC11`, `R21.AC1`, operator question 6)**: because `factory.cost.usd` is a monotonic delta sum (`isMonotonic: true`), previously exported points are never subtracted; once a second distinct attribution target appears, only the new positive cost delta is emitted on the `factory.cost.attribution = "mixed"` series (no `factory.item.id`), leaving the collector at e.g. `X = 1.00, mixed = 0.75, total = 1.75`. Because cursor-free `ReadAttributed` (`R21`) never reads `state/telemetry/cursors.json`, it classifies the full closed file from byte 0 as `mixed = 1.75, total = 1.75` (matching a cursor-deleted OTLP replay). Both views always agree on total known cost and agree per bucket on every closed session that did not change attribution class after an earlier export (including reopening an already-mixed session `1.25 -> 2.00`).
- **Pre-response compaction and upgrading an 0.8.0 `cursors.json` without `cost_items` (`R17.AC6`)**: `SessionState.CostItems` is `*[]string` initialized to `&[]string{}` for Claude Code so new cursors marshal `"cost_items":[]` and never get re-seeded from a pre-response compaction's `Traces[""]`. Only legacy 0.6.0/0.8.0 cursors lacking the `cost_items` JSON key trigger one-time seeding from `Stretch`, `Traces`, `Turn` (explicitly seeding `""` when `Turn.Item == nil`), and `Last` (explicitly seeding `""` when `Last.Item == nil`).
- **Absent, empty, or unreadable `board/events.jsonl` or `team.tsv` (`R17.AC12`, `R21.AC3`)**: `ReadItems` and `ReadRoles` return empty maps without failing, so all responses classify with empty item, empty phase, and empty role without guessing from prompt text or worktree paths.
- **Board log in an item's final open phase**: carries the deterministic `spanId` of that phase's `item.phase` span (which is never exported while the item stays in that phase; accepted by Out Of Scope).

## Verification Plan

All 112 active acceptance criteria of `factory-metrics-and-lifecycle` are proven in Go tests (`internal/telemetry/lifecycle/*_test.go`, `internal/telemetry/sessions/*_test.go`, `internal/telemetry/*_test.go`, and `internal/cli/*_test.go`) against `telemetrytest.Collector` on `127.0.0.1` with injected `Now`, `After`, `StatusRead`, `LookupEnv`, and fake Herdr/disk seams (zero whole-second sleeps, `-race`-clean):
- **Package unit & integration tests**:
  - `internal/telemetry/lifecycle/*_test.go`: named `TestLifecycle_R<n>_AC<m>_<ShortName>`, covering `R1`–`R18` (including updated `R17.AC6`, `R17.AC9`–`R17.AC12` mixed/round/delta/restart/absent-log behavior).
  - `internal/telemetry/sessions/attribution_test.go` *(new)*: named `TestSessionAttribution_R17_AC*` and `TestSessionAttribution_R21_AC*` (disjoint from existing `agent-session-tracing` `TestSessions_R17_AC*` tests in `diagnostics_test.go`), proving `ClassifyDimension`, `ClassifySessionItem`, `SessionState.CostItems` persistence, pre-response compaction staying single-item `X` (`"cost_items":[]`), bounded deduplication at `MaxCostItems`, strict `parseSessionShape` validation (including `upgraded == false` on `"current"` shape), 0.8.0 cursor upgrade seeding (including `Turn.Item == nil` and `Last.Item == nil`), `ReadAttributed` with `lifecycle.PhaseResolver`, a **differential check comparing `ReadAttributed` against `ReadUsage`** on shared pi and Claude Code fixtures (covering raw uncached `Input`, id-less `toolCall`/`tool_use`, pi outer-vs-inner `Timestamp`, multi-line Claude `message.id` where a later line omits `usage` and adds `tool_use` parts, invalid UTF-8 bytes, EOF `cost-state` without `\n`, `<stem>/subagents/*.jsonl` with `isSidechain: true`, and `--since` filtering, asserting exact agreement on `Responses`, `Tools`, `Output`, `CacheWrite`, `CacheRead`, `Input`, `Models`, `Compactions`, `Started`, `First`, `Last`, and `Cost`), main-file `isSidechain: true` skipping against `reader.go`, `QueuedPromptText` flush order, untimestamped Claude responses under `--since`, multi-phase single-item attribution (`R21.AC4`), unknown vs zero vs mixed costs (`R21.AC5`), cursor-free read-only access (`R21.AC2`), and absent/unreadable context (`R21.AC3`).
  - `internal/telemetry/metrics_state_test.go`: proves `MixedCostRecord` and `ResponseMetrics` emit `factory.cost.attribution` = `mixed` without `factory.item.id` while leaving non-mixed points unchanged.
- **CLI & real-process tests (`internal/cli/telemetry_daemon_test.go`, `internal/cli/telemetry_cost_attribution_test.go`, `internal/cli/telemetry_parity_test.go`)**:
  - Existing `TestTelemetryDaemon_R20_AC*` proves real-process daemon lifecycle and `SIGTERM`/`SIGKILL` shutdown.
  - Existing `TestOtelDocs_R8_AC1_ResourceAndScopeParity` through `TestOtelDocs_R8_AC5_OfflineNoPython` (`internal/cli/telemetry_parity_test.go`) run untouched against `testdata/telemetry-parity/python-0.6.0/` to verify zero parity drift on unambiguous single-item sessions (`C13`).
  - New `TestTelemetryCostAttribution_E2E_VerifyFactory` (`internal/cli/telemetry_cost_attribution_test.go`) drives the real worktree CLI binary through `.agents/skills/verify-factory/scripts/verify-factory.sh` (`launch`, `doctor`, `exec --allow-loopback-otel`, offline `exec -- bin/factory costs`, and `cleanup`) against a loopback `127.0.0.1:0` `telemetrytest.Collector` with `FACTORY_OTEL_CAPTURE=metadata`:
    1. Creates fresh sibling directories `scratch := filepath.Join(tmp, "scratch")` and `evidence := filepath.Join(tmp, "evidence")` under `t.TempDir()` (satisfying V's `.verify-factory-scratch` sentinel check). Runs `verify-factory.sh launch` preserving host `GOCACHE`/`GOPATH` (so `go build` uses the Go cache cleanly) and `verify-factory.sh doctor` asserting `doctor=OK` and exit 0. Writes synthetic `board/events.jsonl` (items `X` and `Y` with phases `implementation` and `fixes`) directly inside `<scratch>/round/board/` without running `agents up` (avoiding any detached `serve` loop racing with manual export cycles).
    2. Places synthetic pi (0.25 on `X` implementation, 0.05 on `X` `fixes`, 0.20 on `Y`) and Claude Code (1.25 across `X` and `Y`) sessions under `<scratch>/home` and `<scratch>/claude`. Runs `verify-factory.sh exec --scratch <scratch> --allow-loopback-otel -- bin/factory telemetry export` and `--final` with `HOME=<scratch>/home`, `CLAUDE_CONFIG_DIR=<scratch>/claude`, `OTEL_EXPORTER_OTLP_ENDPOINT=<col.URL>`, `FACTORY_OTEL_CAPTURE=metadata`, `NO_PROXY=127.0.0.1`, and ambient `OTEL_SDK_DISABLED`/`HTTP_PROXY`/`HTTPS_PROXY`/`ALL_PROXY` cleared. Verifies mock collector `factory.cost.usd` sums (`X` = 0.30, `Y` = 0.20, `mixed` = 1.25 with `factory.cost.attribution = "mixed"` and no `factory.item.id`, total = 1.75), verifies zero `factory.cost.estimated_usd` on every Claude Code `gen_ai.chat` span and on every `agent.turn` and `agent.session` span of both CLIs, and verifies pi's `gen_ai.chat` span costs (0.50) are already included in `factory.cost.usd` (never double-counted on both metrics and spans).
    3. Runs offline `verify-factory.sh exec --scratch <scratch> -- bin/factory costs --cwd <scratch>/round --pi-sessions ... --claude-projects ...` (telemetry scrubbed/disabled) and `sessions.ReadAttributed` on the exact same scratch round; verifies `total = 1.75` and `X = 0.30, Y = 0.20, mixed = 1.25` reconciliation while `state/telemetry/cursors.json` stays byte- and mtime-identical.
    4. Reopens the mixed Claude Code session at `cost-state` 2.00 and runs a fresh CLI invocation (`telemetry export --final`, proving restart persistence); verifies only `0.75` is added on the `mixed` series with delta continuity (`startTimeUnixNano == previous timeUnixNano`, cumulative `total = 2.50`), runs another fresh `telemetry export --final` (restart #2) asserting `0` new points (`total` stays `2.50`), and re-runs offline `bin/factory costs` and `sessions.ReadAttributed` asserting both local CLI and collector report `X = 0.30, Y = 0.20, mixed = 2.00, total = 2.50` while `state/telemetry/cursors.json` stays byte- and mtime-identical.
    5. Runs `verify-factory.sh cleanup --scratch <scratch> --evidence <evidence>` and verifies scratch is removed, zero processes survive, and evidence directory is preserved.
- **Characterization check**: all existing modified symbols (`SessionState`/`LoadState`/`CopyState`, `FinalizeHeld`, `buildClaudeCostSnapshot`, `ResponseMetrics`, `EmitResponseMetrics`, `telemetry_bridge.go`) are already characterized by `TestSessions_StateLoadAndUpgrade`, `TestSessions_Hooks_PhaseAndResponseMetrics`, `TestLifecycle_R17_AC*`, `TestTelemetry_ResponseMetrics_TokenTypesUnredacted`, and `TestOtelDocs_R8_AC1_ResourceAndScopeParity`..`TestOtelDocs_R8_AC5_OfflineNoPython`.
- **Repository gates**: `gofmt -l .` empty, `go vet ./...`, `go test -race ./internal/telemetry/... ./internal/cli/...`, `GOOS=darwin go build -o /dev/null ./cmd/factory`, zero `require` in `go.mod`, and `bash tests/lint.sh`. Full `tests/run.sh` runs at integration on the merged tree (`C6`).

### Testability Matrix

Mode: **review of the drafted design**. Language and toolchain: **Go 1.22** (`go.mod`, toolchain Go 1.26, stdlib only). Footprint: `internal/telemetry/lifecycle/{state,events,sample,daemon}.go`, `internal/cli/{telemetry_daemon,telemetry_bridge}.go`, `internal/telemetry/sessions/{state,reader,export}.go`, `internal/telemetry/sessions/attribution.go` (new), `internal/telemetry/otlp.go`, `internal/telemetry/telemetrytest/collector.go`, `internal/board/{line,apply}.go`, `internal/status/status.go#Read` and `#ParseEnvLimits`, `internal/cli/commands.go#register`, `.agents/skills/verify-factory/scripts/verify-factory.sh`.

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
| `R17.AC6` | ended Claude session with all responses on item `C` (spanning `spec` and `implementation`, plus a pre-response `compact_boundary` persisting `"cost_items":[]`), vs ended pure-round session (and zero-response session) | `/v1/metrics` `factory.cost.usd` attributes | `anthropic`, `t-impl`, `factory.item.id`=`C`, no `gen_ai.request.model`, no `factory.cost.attribution`; round omits both `factory.item.id` and `factory.cost.attribution` | example | inner loop | none |
| `R17.AC7` | pass 1 `Cost:"1.25", CostAdded:nil`, pass 2 `Cost:"2.0", CostAdded:"1.25"`, pass 3 `Cost:"2.0", CostAdded:"2.0"`, pass 4 `Cost:"1.5", CostAdded:"2.0"` | `factory.cost.usd` values and OTLP delta timestamps | `1.25`, then `0.75` with `b.startTimeUnixNano == a.timeUnixNano` and `b.timeUnixNano > b.startTimeUnixNano`; then none; none | example | inner loop | none |
| `R17.AC8` | `Cost: nil`, `Cost: "n/a"`, `Cost: "1/2"`, `Cost: "0x10"`, and `WhenNano: 0` | error; metric names | nil; token points sent, no `factory.cost.usd` | example | inner loop | none |
| `R17.AC9` | synthetic pi (0.25 `X` impl, 0.05 `X` fixes, 0.20 `Y`) + ended Claude (1.25 across `X` and `Y`) driven via `verify-factory.sh` CLI export & `--final` + package test | `/v1/metrics` `factory.cost.usd` and `/v1/traces` `gen_ai.chat`, `agent.turn`, `agent.session` at loopback collector | `X`=0.30, `Y`=0.20, `factory.cost.attribution`=`mixed` (no `factory.item.id`)=1.25, total=1.75; 0 `factory.cost.estimated_usd` on Claude `gen_ai.chat` and on all `agent.turn`/`agent.session` spans | end-to-end | inner loop | controllability/observability (worktree CLI + loopback collector): closed by `verify-factory.sh` + `telemetrytest.Collector` |
| `R17.AC10` | ended Claude sessions: round then `X`, and `X` then round, beside pure-round and single-item `X` | `/v1/metrics` `factory.cost.usd` attributes | both mixed sessions carry `factory.cost.attribution`=`mixed` and no `factory.item.id`, distinct from pure round and `X` | example | inner loop | none |
| `R17.AC11` | (a) cycle 1 `X`, restart, cycle 2 `Y` + `cost-state` 1.25; (b) restart, reopen mixed at 2.00 -> restart, export again + re-run offline CLI/ReadAttributed; (c) end on `X` at 1.00, restart, reopen with `Y` at 1.75; (d) 0.8.0 cursor upgrade (incl. `Turn`/`Last` `Item==nil`) | `/v1/metrics` `factory.cost.usd` values, delta continuity, `cursors.json`, and offline `costs`/`ReadAttributed` | 1.25 mixed; +0.75 mixed (`b.startTimeUnixNano == a.timeUnixNano`, total 2.50 agreeing with offline CLI), then 0 points; 1.00 `X` then +0.75 mixed without altering prior points | end-to-end | inner loop | controllability (cross-cycle restart persistence): closed by persisted `SessionState.CostItems *[]string` in `cursors.json` + fresh CLI invocations |
| `R17.AC12` | `board/events.jsonl` absent, then empty, with Claude prompts `Item X: start`, `Item Y: start` and `cost-state` 1.25 | exit code; `/v1/metrics` `factory.cost.usd` | exit 0; 1.25 with `anthropic` and `agent.name`, neither `factory.item.id` nor `factory.cost.attribution` | example | inner loop | none |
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
| `R21.AC1` | `sessions.ReadAttributed` (`PhaseAt: lifecycle.PhaseResolver`) vs collector on `R17.AC9` closed fixture (1.75 and after mixed reopen 2.50), plus **differential check vs `sessions.ReadUsage`** on shared pi/Claude fixtures (raw uncached `Input`, id-less `toolCall`/`tool_use`, pi outer-vs-inner `Timestamp`, multi-line Claude `message.id` with later line omitting `usage`, invalid UTF-8, EOF `cost-state` without `\n`, sub-agent `isSidechain: true`, `--since`), plus main-file `isSidechain: true` skipping and `QueuedPromptText` flush order | `*sessions.AttributedReport` vs collector `factory.cost.usd` sums and vs `sessions.ReadUsage` summaries | `X`=0.30, `Y`=0.20, `mixed`=1.25 (1.75), then `mixed`=2.00 (2.50) matching collector; multi-model Claude classifies `ModelAttr` as `mixed`; every usage field (`Responses`, `Tools`, `Output`, `CacheWrite`, `CacheRead`, `Input`, `Models`, `Compactions`, `Started`, `First`, `Last`, `Cost`) matches `ReadUsage` identically | differential | inner loop | controllability (phase lookup without import cycle): closed by `ReadAttributedOptions.PhaseAt` seam |
| `R21.AC2` | `sessions.ReadAttributed` with `OTEL_EXPORTER_OTLP_ENDPOINT` set + existing `cursors.json`, and with `state/telemetry/` absent + telemetry disabled | snapshot (bytes/mtime) of `state/telemetry/` and sessions; `collector.Requests()` | byte- and mtime-identical; absent stays absent; 0 HTTP requests | example | inner loop | none |
| `R21.AC3` | `sessions.ReadAttributed` with `board/events.jsonl` and `team.tsv` absent, empty, and unreadable on session holding `Item X:` and `wt/repo/core/a.go` | returned `*sessions.AttributedReport` | readable sessions returned; `Item==""`, `Phase==""`, `Role==""`, `AttributionNone` without guessing | example | inner loop | none |
| `R21.AC4` | `board/events.jsonl` `spec@t0`, `implementation@t1` on `X`; closed Claude session (1.00) with responses at `t0+10s` and `t1+10s`; `ReadAttributed` | `AttributedSession.ItemAttr`, `PhaseAttr`, per-response `Phase` | `ItemAttr={Value,"X"}`, `PhaseAttr={Mixed}`, response phases `spec` and `implementation` | example | inner loop | none |
| `R21.AC5` | `ReadAttributed` on open Claude (no `cost-state`), closed Claude before `--since` (incl. pre-`--since` sub-agent), untimestamped Claude under `--since`, closed mixed Claude (`1.25`), and `0.00`/omitted-cost pi session | `AttributedSession.Cost`, `HasCostState`, and `ItemAttr` | `nil` for open, pre-`--since`, and untimestamped Claude; `*1.25` + `Mixed` for mixed Claude; `*0.0` (non-nil) for pi | example | inner loop | none |

Gap lines:

- `R2.AC4`, `R2.AC9`, `R20.AC5`: controllability gap (daemon interval and retry loop without whole-second test sleeps). Proposed change: injectable `LoopOptions.Now`, `LoopOptions.After`, `LoopOptions.Sample`, and `LoopOptions.Export` in `internal/telemetry/lifecycle/daemon.go` (Architecture, "Daemon and reusable export loop"). State: **accepted**.
- `R2.AC6`, `R2.AC8`: controllability gap (provoking `internal/status` failure and 60-second timeout without sleeping 60 s). Proposed change: injectable `LiveSampleOptions.StatusRead` and `LiveSampleOptions.After` in `internal/telemetry/lifecycle/sample.go` (Architecture, "Live status sampling"). State: **accepted**.
- `R3.AC2`, `R3.AC5`, `R3.AC7`, `R3.AC12`: controllability gap (Herdr agent statuses, clock, disk free GB, and `FACTORY_LOW_DISK_GB` env). Proposed change: `LiveSampleOptions.Now`, `LiveSampleOptions.LookupEnv`, and `LiveSampleOptions.StatusOpts` (`Herdr`, `DiskFree`) in `internal/telemetry/lifecycle/sample.go` (Architecture, "Live status sampling"). State: **accepted**.
- `R9.AC4`: controllability gap (proving concurrent `RunSample` on `sample.lock`, concurrent `ExportPass` on `export.lock`, and concurrent `RunSample` + `ExportPass` on `lifecycle.lock` without sleeps). Proposed change: channel gate inside injected `LiveSampleOptions.StatusRead` plus `telemetrytest.Collector` `Started`/`Release` channels (Architecture, "Live status sampling" and "Lifecycle state"). State: **accepted**.
- `R13.AC1`–`R13.AC3`, `R15.AC1`–`R18.AC2`: dependency boundary (`internal/telemetry/lifecycle` stays free of any import of `internal/telemetry/sessions`). Proposed change: `lifecycle` exports `ReadPhaseTimeline`/`AttachSessionPhase` (`R13`) and `EmitResponseMetrics`/`ClaudeCostSnapshot`/`ClaudeCostDelta`/`ClaudeCostSnapshotFromTotals`/`MixedClaudeCostSnapshotFromTotals` (`R15`–`R18`) bridged to `sessions` via `internal/cli/telemetry_bridge.go` (Architecture, "Boundaries with `script-event-hooks`, `agent-session-tracing`, `factory-serve`, and `factory-costs`"). State: **accepted**.
- `R17.AC9`, `R17.AC11`: controllability and observability gap (driving the real worktree CLI binary across export cycles, restarts, and offline `costs` against synthetic sessions and a loopback mock collector without touching real Herdr, live agents, or personal session folders). Proposed change: isolated end-to-end test in `internal/cli/telemetry_cost_attribution_test.go` using `.agents/skills/verify-factory/scripts/verify-factory.sh` (`launch`, `doctor`, `exec --allow-loopback-otel`, offline `exec`, `cleanup`) with `telemetrytest.NewCollector` on `127.0.0.1:0`, plus persisted `SessionState.CostItems *[]string` in `internal/telemetry/sessions/state.go` (Architecture, "Revision `cost-attribution`"; Verification Plan). State: **accepted**.
- `R20.AC2`, `R20.AC3`, `R20.AC4`, `R20.AC6`, `R20.AC8`: observability and real-signal controllability gap (proving detached process lifecycle, `daemon.lock` mutual exclusion, and real `SIGTERM` graceful stop during an in-flight export + fast `SIGKILL` escalation, runnable under repeated load runs at code review). Proposed change: compiled-binary test in `internal/cli/telemetry_daemon_test.go` running real `bin/factory telemetry daemon` and `bin/factory telemetry stop` against `telemetrytest.Collector` (`Started`/`Release` channels) plus injectable `StopOptions.Grace`/`KillGrace` (Verification Plan). State: **accepted**.
- `R21.AC1`: controllability gap (resolving `board/events.jsonl` phases inside `internal/telemetry/sessions/attribution.go` without creating an import cycle with `internal/telemetry/lifecycle`). Proposed change: `ReadAttributedOptions.PhaseAt func(item string, startNano uint64) string` callback seam in `internal/telemetry/sessions/attribution.go`, wired by callers to `lifecycle.PhaseResolver` (Architecture, "Shared read-only offline attribution API"). State: **accepted**.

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
| `R17` | `SessionState.CostItems *[]string`, `ClassifySessionItem` (`sessions/state.go`), `FinalizeHeld` (`sessions/reader.go`), `buildClaudeCostSnapshot` (`sessions/export.go`), `MixedCostRecord`/`ResponseMetrics` (`otlp.go`), `EmitResponseMetrics` (`lifecycle/sample.go`), `telemetry_bridge.go`; `TestLifecycle_R17_AC*`, `TestSessionAttribution_R17_AC*`, `TestTelemetryCostAttribution_E2E_VerifyFactory` |
| `R18` | `Series` persisted only after 2xx in X's `PostResponseMetrics`; no-op when empty; `TestLifecycle_R18_AC*` |
| `R20` | `RunLoop`, `StartDaemon`, `StopDaemon` (`daemon.go`), `internal/cli/telemetry_daemon.go`, X's `FormatStatus` (`ProbeDaemon`), real-process signal/lock test; `TestTelemetryDaemon_R20_AC*` |
| `R21` | `ClassifyDimension`, `ReadAttributed`, `AttributedReport` (`internal/telemetry/sessions/attribution.go`) wired with `lifecycle.PhaseResolver`; `TestSessionAttribution_R21_AC*`, `TestTelemetryCostAttribution_E2E_VerifyFactory` |
| `NFR1` | Go standard library only (`go.mod` zero `require`), `gofmt`, `go vet`, `GOOS=darwin go build`, `-race`, injected clock/Herdr seams |
| `NFR2` | Disabled early exit before `EnsureState` or `status.Read`; `TestLifecycle_R1_AC1`, `R1.AC4`, `R20.AC1` |
| `NFR3` | Live status errors isolated from event-log export and daemon loop; `bin/factory status --json` format 1 untouched |
| `NFR4` | Board and Attention texts in `Content` only; `LifecycleState` keeps hashes and `last_seq` only |
| `NFR5` | `last_seq` deduplication, zero-closing once, no `phases.jsonl` file |
| `NFR6` | All signals routed through `internal/telemetry` OTLP encoders, `Cleaner`, and `Post` |
| `NFR7` | 60 s `LiveSampleOptions.Timeout` on `After`; `StopDaemon` bounded by `OTEL_EXPORTER_OTLP_TIMEOUT + 5s` |
| `NFR8` | Exact UTC `e.At` timestamps and `FoldTimeline` from `board/events.jsonl` |
| `NFR9` | Low-cardinality point attributes on `factory.agents` and response metrics (including fixed `factory.cost.attribution` = `mixed`) |
| `NFR10` | `daemon.lock` single-instance guard, clean in-flight shutdown without final roots, reusable `RunLoop` for `factory serve` |
| `NFR11` | Cursor-free offline `ReadAttributed` reconciling total known cost and per-bucket closed sessions with `factory.cost.usd` without fabricating per-response Claude costs (`TestSessionAttribution_R21_AC*`, `TestTelemetryCostAttribution_E2E_VerifyFactory`) |
| `C1` | Uses `internal/telemetry` and `telemetrytest.Collector` |
| `C2` | No new env vars; `--interval`/`--sample-interval` flags; exported `lifecycle.RunLoop` for `factory serve` |
| `C3` | `internal/telemetry/{lifecycle,sessions}` + `internal/cli/telemetry_daemon.go`, `telemetry_bridge.go`; reads `board/events.jsonl` and `internal/status` in-process |
| `C4` | Scratch temp dirs, fake Herdr/disk, `127.0.0.1` `telemetrytest.Collector` only |
| `C5` | `bin/factory status --json` format 1 untouched |
| `C6` | `gofmt`, `go vet`, `go test -race`, `tests/lint.sh`; full `tests/run.sh` at integration |
| `C7` | No vendor, host, user path, LAN IP, private name, or committed binary |
| `C8` | Coordinates with `agent-session-tracing` (`factory.item` parent and `PhaseResolver` bridge) |
| `C9` | `factory-agents` and `factory-close` keep their own specifications |
| `C10` | Coordinates with `agent-session-tracing` and `otel-core-and-exporter` (`EmitResponseMetrics` bridge) |
| `C11` | Docs/parity deferred to `otel-docs-and-integration-tests`; `CHANGELOG.md` to delivery |
| `C12` | Preserves `daemon.lock`, `daemon.pid`, `cursors.json`, `last.json` contracts for `internal/status/telemetry.go` |
| `C13` | `telemetry_parity_test.go` and `testdata/telemetry-parity/` untouched; unambiguous `factory.cost.usd` points keep exact 0.6.0/0.8.0 attributes; `ReadAttributed` never touches `cursors.json` |
| `C14` | Merged `verify-factory` (V) into `cost-attribution` before design; CLI E2E proof drives `.agents/skills/verify-factory/scripts/verify-factory.sh` |

### Shared files

Round integration order for `cost-attribution`: `V` (merged first into `cost-attribution`) -> `A` (`cost-attribution`, merged before `C`) -> `C` (`cost-breakdown`, merged before `R`) -> `R` (`review-rework`); `T` (`tool-efficiency`) is file-disjoint from `A`.

- **Owned by `A` (`factory-metrics-and-lifecycle`, branch `cost-attribution`)**:
  - `.walden/specs/factory-metrics-and-lifecycle/{requirements,design,tasks}.md`
  - `internal/telemetry/sessions/state.go`, `reader.go`, `export.go`, and new file `internal/telemetry/sessions/attribution.go` (plus `attribution_test.go`)
  - `internal/telemetry/otlp.go` (plus `metrics_state_test.go`)
  - `internal/telemetry/lifecycle/sample.go` (plus `response_test.go`)
  - `internal/cli/telemetry_bridge.go` and new `internal/cli/telemetry_cost_attribution_test.go`
- **Coordination with `V` (`verify-factory`)**: `V` owns `.agents/skills/verify-factory/*`, merged into `cost-attribution` before this design; `A` reads and runs `.agents/skills/verify-factory/scripts/verify-factory.sh` without editing it.
- **Coordination with `T` (`tool-efficiency`)**: `T` owns `.walden/specs/tool-efficiency/*`, `internal/tools/*`, and `internal/cli/tools*.go`, consuming only already-exported functions of `internal/telemetry/sessions/{discover,commands}.go`. `A` does not edit `discover.go` or `commands.go`, keeping zero file overlap with `T`.
- **Coordination with `C` (`factory-costs`, branch `cost-breakdown`) and `R` (`review-rework`)**: `A` merges before `C` (and `C` before `R`). `C` owns `.walden/specs/factory-costs/*`, `internal/costs/*`, and `internal/cli/costs*.go`, and consumes `A`'s `sessions.ReadAttributed`, `sessions.AttributedReport`, `sessions.DimensionAttribution`, and `lifecycle.PhaseResolver` without editing `A`'s files. `R` builds on `C`.
- **Untouched by `A`**: `internal/cli/telemetry_parity_test.go`, `internal/cli/testdata/telemetry-parity/*`, `internal/costs/*`, `internal/cli/costs*.go`, `references/running.md`, `SKILL.md`, and `CHANGELOG.md`.
