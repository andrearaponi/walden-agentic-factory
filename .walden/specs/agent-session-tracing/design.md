---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-11T19:40:15Z
last_modified: 2026-12-11T19:40:15Z
approved_fingerprint: sha256:e3e646537369372ed85a1a421d110cb7598ad19e93160469e7bd771a00a1b5d3
source_requirements_approved_at: 2026-12-11T19:29:37Z
source_requirements_fingerprint: sha256:f2c6e4c1f3683744e80fd89ab9be7bfc699067eeb9148783aaee61a619dcdc57
---

# Feature Design

## Architecture

Stage 4 moves the agent session reader, cursor state, shell command analysis, and session span exporter from Python (`scripts/telemetry_reader.py`, `scripts/telemetry_session.py`, `scripts/telemetry_commands.py`) into Go using the Go standard library only (`go.mod` stays at `go 1.22` with zero `require`). It builds directly on `otel-core-and-exporter` (`internal/telemetry`) without modifying any file of `otel-core-and-exporter` or `command-registration`.

<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-11, for the stage-4 revision go-session-reader -->

This feature adds a `sessions` subpackage under `internal/telemetry` and a single blank-import wiring file in `internal/cli/`:

```
factory.item  (factory.round in the trace of the round)          sent by X's ExportRoots (--final)
└─ agent.session    one per session file, trace and stretch      sent when the session file has ended
   ├─ agent.turn    one per response                             sent when the turn is complete
   │  ├─ gen_ai.chat       the call of the model                 sent when the response is complete
   │  └─ agent.tool_call   each tool call                        sent when its result is read
   └─ agent.compaction                                           sent when it is read
non-session spans without a parent_span_id -> children of factory.item, or of factory.round (X's PlaceSpoolSpan)
```

A span is sent once and never updated, so a parent whose end is not known yet is sent after its children. Every parent identifier is derived from what the reader already knows when the child is built ("Identifiers"), so the child carries it before the parent exists.

### Package layout

| File | Responsibility |
| --- | --- |
| `internal/telemetry/sessions/discover.go` | Shared session-folder encoding (`DiscoverFolders`, `DiscoverFiles`), and read-only session usage summary API (`ReadUsage`, `UsageSummary`, `ReadUsageOptions`) reused by `factory-costs` (`bin/factory costs`) without exporting |
| `internal/telemetry/sessions/state.go` | `SessionState`, `PendingCall`, `LastResponse`, `OpenTurn`, `OpenSession`, `AskEntry`, `QueuedPrompt`, `DispatchRun`, `LoadState` (validating and upgrading 0.6.0 `current`, `hierarchy`, and `first` cursor shapes), `CopyState`, `ReadItems` (from `board/events.jsonl` via `internal/round`), `ReadRoles` (`team.tsv` including `#off `), `ReadPanes` (`state/panes.tsv`), exact `ParseISOSeconds`/`ParseMSSeconds`/`FormatDecimal` |
| `internal/telemetry/sessions/commands.go` | POSIX shell lexer (`CommandTokens` with here-doc and comment stripping matching Python `shlex`), `SimpleCommands`, `Program`, `CommandKind` (`R17`), `DispatchRuns` (`R13`), `CallSkills` (`R18`), `ToolFailure` (`R14`), `ModelFailure` (`R15`), `QueuedPromptText`, `SkillPromptName` |
| `internal/telemetry/sessions/reader.go` | `Reader` (`Feed`, `FinalizeHeld`, `CompleteTurn`, `CloseSessions`), `Context`, pi and Claude Code line handlers, queued prompts, compactions, scope, optional extension hooks (`RegisterPhaseResolver`, `RegisterResponseMetricsHook`) for `factory-metrics-and-lifecycle` |
| `internal/telemetry/sessions/export.go` | `Source` (`Name() == "sessions"`, `Order() == 20`), `init()` registering via `telemetry.RegisterSource`, `ReadSessionBatch`, `ReadToClose`, `HasEnded`, `ClosingPass` |
| `internal/cli/telemetry_sessions.go` | Blank-import wiring (`package cli; import _ ".../internal/telemetry/sessions"`) linking the `sessions` source into `bin/factory` with zero edits to existing CLI or `internal/telemetry` files |

Legacy Python files (`scripts/telemetry*.py`, `scripts/session-costs.py`), `tests/sessions.test.sh`, `references/running.md`, and `internal/closing/telemetry.go` stay untouched in this revision (`C5`, `C8`).

```
~/.pi/agent/sessions/--<folder>--/*.jsonl ──┐
<config>/projects/<folder>/*.jsonl ─────────┤  from SourceCursor.Offset, complete \n lines only
                                            ▼
X: exportSpool ─► S (Order=20):
                  1. ReadSessionBatch  ─ prompts -> sticky item, prompt offset, asked prompt
                                       ─ responses -> gen_ai.chat; turn opens
                                       ─ tool calls -> pending -> result -> agent.tool_call; turn grows
                                       ─ next prompt/response -> agent.turn
                                       ─ compactions -> agent.compaction
                  2. ClosingPass       ─ ended files (or all files when final):
                                         open turn -> agent.turn; open traces -> agent.session
               ─► X: ExportRoots       ─ final only, once: factory.item per item, factory.round
                                            ▼
     []telemetry.Record (in memory) ─► pass.PostRecords ─► Cleaner ─► OTLP JSON ─► POST /v1/traces
                                                                                      │ all 2xx?
     state/telemetry/cursors.json ◄── yes: SourceCursor.Session + TreeState via pass.SaveCursors()
```

The records of a session never go through `state/telemetry/events.jsonl`: they are built in memory as `telemetry.Record` values and posted through `pass.PostRecords`, so what an agent wrote never touches `state/telemetry/`, and a file's cursor moves only after every HTTP request of its batch returns 2xx (`R7.AC4`, `NFR4`, `NFR5`).

### Export cycle integration and extension hooks

`internal/telemetry/sessions/export.go` defines `sessionSource` implementing `telemetry.Source`:
- `Name() string` returns `"sessions"`.
- `Order() int` returns `20` (after L's event-log cursor source at `Order: 10` and H's optional source at `Order: 15`, and before X's `ExportRoots`).
- `init()` calls `telemetry.RegisterSource(sessionSource{})`.
- **`Source` no-op invariant**: when no session folders exist (`R1.AC5`), or no session file has bytes past its cursor and no session file has ended (with `final == false`), `sessionSource.Export(ctx, pass, final)` returns `nil` making zero HTTP requests and zero `pass.SaveCursors()` writes (unless upgrading an earlier cursor shape in place).
- While telemetry is disabled, `telemetry.ExportPass` returns `nil` before invoking any `Source` or creating `state/telemetry/` (`R1.AC7`, `R11.AC2`, `NFR2`).
- Carry-over of `Tree.Final` and emission of `factory.item`/`factory.round` roots are executed by X's `telemetry.ExportPass` (`R10.AC1`, `R10.AC2`, `R10.AC8`, `R10.AC11`, `R11.AC3`). S calls `pass.WidenTree(records)` and `pass.KeepDispatches(dispatches)` before `pass.SaveCursors()` for every delivered session batch and closing pass, so X's `ExportRoots` computes exact extents across both non-session spans and session spans (`R10.AC5`, `R10.AC6`, `R10.AC9`).

Two optional nil-by-default hooks in `internal/telemetry/sessions` let `factory-metrics-and-lifecycle` (item L) attach `factory.item.phase` and emit `gen_ai.client.*` / `factory.cost.usd` without editing S's files:

```go
type ClaudeCostSnapshot struct {
	Agent    string
	Item     string
	WhenNano uint64
	Amount   float64
}

func RegisterPhaseResolver(fn func(factoryDir string) func(item string, startNano uint64) string)
func RegisterResponseMetricsHook(fn func(ctx context.Context, pass *telemetry.ExportContext, records []telemetry.Record, endedClaude *ClaudeCostSnapshot) (costAdded bool, err error))
```

- **Registration rules**: both functions store the callback under a package `sync.Mutex` (intended for package `init()` wiring; replacing a previous hook or passing `nil` to clear is allowed for tests, and reads copy the function pointer once per pass so active exports never race).
- **`RegisterPhaseResolver`**: when registered, `Context` calls it once per pass and attaches `factory.item.phase` to every session span of an item. When nil (S standalone), no `factory.item.phase` attribute is added (matching S's Out Of Scope).
- **`RegisterResponseMetricsHook`**: when registered, called right after `pass.PostRecords` succeeds for each session batch (with `endedClaude == nil`) and each closing-pass file. In `ClosingPass`, `endedClaude` is non-nil ONLY for Claude Code files where `costToAdd(state) > 0` (exact `math/big.Rat` difference `Cost - CostAdded > 0`) AND `state.Time != nil`; its fields are `Agent` (dereferenced `state.Agent`), `Item` (`state.Last.Item` when `state.Last != nil`, else `""`), `WhenNano` (exact nanoseconds of `state.Time`), and `Amount` (`float64` of `costToAdd`). For pi files, or when `costToAdd <= 0` or `state.Time == nil`, `endedClaude` is `nil`. When the hook is nil (S standalone), zero response metrics are posted; when non-nil and returning `costAdded == true`, `ClosingPass` sets `state.CostAdded = state.Cost` and calls `pass.SaveCursors()` even when `len(reader.Records) == 0` (for example, a Claude file closed on an earlier `--final` that later wrote `cost-state`), persisting both `Sources[path]` and `Cursors.Series` atomically.

### Session folders and shared `factory-costs` API (`R1`, `C2`, `C3`)

`internal/telemetry/sessions/discover.go` is the single implementation of session-folder discovery and read-only session line reading shared by telemetry export and `factory-costs` (`bin/factory costs`):

```go
type FileRef struct {
	Kind string // "pi" or "claude"
	Path string
}

type DiscoverOptions struct {
	LookupEnv         func(string) (string, bool) // nil: os.LookupEnv
	PiSessionsDir     string                      // overrides <home>/.pi/agent/sessions when non-empty
	ClaudeProjectsDir string                      // overrides <claudeConfig>/projects when non-empty
}

func DiscoverFolders(absFactory, realFactory string, opts DiscoverOptions) []FileRef
func DiscoverFiles(absFactory, realFactory string, opts DiscoverOptions) []FileRef

type UsageSummary struct {
	Kind        string
	File        string // filepath.Base(path), matching scripts/session-costs.py
	Agent       string
	Models      map[string]int
	First       *time.Time
	Last        *time.Time
	Started     *time.Time // earliest response timestamp ignoring Since
	Responses   int
	Tools       int
	Compactions int
	Output      int64
	CacheWrite  int64
	CacheRead   int64
	Input       int64
	Cost        *float64 // non-nil (>= 0.0) for pi; nil for Claude when uncosted or Started < Since
}

type ReadUsageOptions struct {
	Since            *time.Time
	IncludeSubagents bool // true for factory costs; false for telemetry export
}

func ReadUsage(kind, path string, opts ReadUsageOptions) (UsageSummary, error)
```

Folder discovery rules (`DiscoverFolders` and `DiscoverFiles`):
- *Factory paths*: `[absFactory]` when `absFactory == realFactory`, else `[absFactory, realFactory]` (`R1.AC3`).
- *Home and config*: `home` from `lookupEnv("HOME")` (falling back to `os.UserHomeDir()` when unset); `claudeConfig` from `lookupEnv("CLAUDE_CONFIG_DIR")` when non-empty (expanding leading `~` or `~/` with `home`), else `filepath.Join(home, ".claude")` (`R1.AC2`, `C3`).
- *pi folder*: `filepath.Join(piBase, "--"+strings.ReplaceAll(strings.Trim(path, "/"), "/", "-")+"--")` (`R1.AC1`).
- *Claude Code folder*: `encoded` replaces every Unicode rune not in ASCII `[A-Za-z0-9-]` with `'-'`. When `len(encoded) <= 200`, `filepath.Join(projects, encoded)`; when `len(encoded) > 200`, `os.ReadDir(projects)` sorted entries starting with `encoded[:200]`, falling back to `[]string{filepath.Join(projects, encoded[:200])}` when no entry matches (matching `scripts/session-costs.py` so `factory costs` prints the 200-char folder prefix on stderr when exit 1, while `DiscoverFiles` ignores missing folders cleanly; no `filepath.Glob`, so `[` or `]` in a factory path never acts as a pattern, `R1.AC2`).
- *Files*: `os.ReadDir(folder)` entries whose name ends with `.jsonl`, joined to `folder`, deduplicated by `filepath.EvalSymlinks` (falling back to `filepath.Clean`) preserving first-seen kind, sorted by path (`R1.AC4`). Subdirectories such as `subagents/` are never read by `DiscoverFiles`.
- Missing folders yield zero files (`R1.AC5`). Any error listing a folder (`EACCES`), opening, statting, or reading a file (`EACCES`, `EISDIR` on a directory named `bad.jsonl`, or a file removed mid-pass) skips that folder or file without failing the cycle (`R1.AC6`).
- Every file is opened strictly read-only (`os.Open`) and never written, moved, locked, or touched (`R1.AC8`, `NFR3`).
- **`ReadUsage` (`factory-costs` parity)**: reads session files strictly read-only with zero writes to `state/telemetry/` and zero network calls, preserving exact `scripts/session-costs.py` rules where they differ from incremental telemetry export:
  - Sets `UsageSummary.File = filepath.Base(path)`.
  - Reads through `bufio.Reader.ReadBytes('\n')` parsing a final line at `io.EOF` even without a trailing `\n`, and strips invalid UTF-8 bytes via `strings.ToValidUTF8(line, "")` (matching Python `open(..., encoding="utf-8", errors="ignore")`).
  - Does NOT skip `"isSidechain": true` lines, so Claude Code subagent files under `<stem>/subagents/*.jsonl` are counted when `IncludeSubagents` is true (scanning sorted subagent `.jsonl` files while reading `agentName` and `cost-state` from the main file only).
  - For pi: prefers outer event `timestamp` before `message.timestamp` (`at = eventTS else messageTS`); accepts scalar `usage.cost` alongside `usage.cost.total`; records `Models["-"]` when model is absent; initializes `Cost` to non-nil `0.0` and adds response costs inside `Since`.
  - For Claude Code: ignores `model` starting with `"<"`; records `Models["-"]` when model is absent; updates `Started` (earliest response timestamp) BEFORE applying `Since` filtering; counts `tool_use` content parts BEFORE per-file `message.id` deduplication on the first part; sets `Cost` to `float64(recorded)` only when `recorded` is numeric and `Started` satisfies `Since` (`Since == nil || (Started != nil && !Started.Before(*Since))`), leaving `Cost == nil` otherwise.

### The cursor of a session file (`R7`, `NFR5`, `NFR6`)

`Cursors.Sources` in `state/telemetry/cursors.json` (`internal/telemetry/state.go`) stores one `telemetry.SourceCursor` per source, keyed for session files by their resolved absolute path (`FileRef.Path`). `SourceCursor.Session` (`json.RawMessage`) holds the exact 0.6.0 `session` JSON object (marshaled with non-nil slices/maps so Go never writes `null` where 0.6.0 writes `[]` or `{}`):

```json
{"offset": 12345, "generation": 0,
 "session": {"kind": "pi", "conversation": "s-one", "agent": "wf-spec",
             "model": "m-one", "provider": "p-one",
             "item": "C", "prompt": 11800, "time": "1767225601.25", "first": "1767225500.0",
             "asked": ["<16 hex>", 1767225600250000000],
             "calls": [{"id": "toolu_x", "parent": "<16 hex>", "item": "C", "source": "prompt",
                        "scope": "item", "name": "bash", "start": "1767225602.5", "line": 12001,
                        "dispatch": [["wf-spec", "<16 hex>"], ["wf-impl", null]],
                        "kind": "herdr", "skills": []}],
             "last": {"id": "msg-one", "span": "<16 hex>", "item": "C", "source": "prompt"},
             "turn": {"id": "msg-one", "span": "<16 hex>", "item": "C", "source": "prompt",
                      "scope": "item", "start": 1767225601250000000, "end": 1767225609000000000,
                      "skills": []},
             "traces": {"C": {"start": 1767225501000000000, "end": 1767225609000000000,
                              "asks": [["<16 hex>", 1767225600250000000]], "skills": []}},
             "stretch": {"C": 0}, "cwd": "/factory/wt/repo/core",
             "cmodel": "m-one", "skill": null, "queued": []}}
```

Go struct fields (`internal/telemetry/sessions/state.go`):
- `Kind` (`"pi"` or `"claude"`), `Conversation`, `Agent`, `Model`, `Provider`, `Item`, `Cwd`, `CModel`, `Skill` (`*string`, marshaling `null` when absent).
- `Prompt` (`*int64`, byte offset `< offset`, or `null`).
- `Time`, `First` (`*string`, exact decimal seconds text matching `^-?\d+(\.\d+)?$`).
- `Asked` (`*AskEntry`: 2-element JSON array `[hex16, uint64]` or `null`).
- `Calls` (`[]PendingCall`, capped at `MaxCalls = 256`, oldest dropped first; each holds `ID`, `Parent`, `Item`, `Source`, `Scope`, `Name`, `Start`, `Line`, `Dispatch []DispatchRun` capped at `MaxRuns = 16` where `DispatchRun` uses custom `MarshalJSON`/`UnmarshalJSON` as a 2-element JSON array `[agent, digestOrNull]` mapping `""` <-> `null`, `Kind *string`, `Skills []string` capped at `MaxCallSkills = 4`).
- `Last` (`*LastResponse`: `ID`, `Span`, `Item`, `Source`, Claude Code only).
- `Turn` (`*OpenTurn`: `ID`, `Span`, `Item`, `Source`, `Scope`, `Start *uint64`, `End *uint64`, `Skills []string` capped at `MaxSkills = 32`).
- `Traces` (`map[string]*OpenSession`: `Start *uint64`, `End *uint64`, `Asks []AskEntry` capped at `MaxAsks = 64`, `Skills []string` capped at `MaxSkills = 32`).
- `Stretch` (`map[string]int`: count of `agent.session` spans delivered per trace key, `R9.AC7`).
- `Queued` (`[]QueuedPrompt`: 4-element JSON array `[offset, timeNanoOrNull, hex16, itemOrNull]`, capped at `MaxQueued = 16`).
- Claude Code sessions also preserve optional `Cost *string` and `CostAdded *string` (initialized to `"0"` for new Claude sessions, marshaled with `omitempty` so `pi` sessions never emit either key, validated as finite decimal strings via `math/big.Rat` including scientific notation such as `"1.5e-5"`, and requiring `cost_added` to be non-null whenever present, matching `COST_FIELDS` and `_valid_session` of 0.6.0).

The state in `Session` is the complete reader state at `offset`: reading from `offset` produces identical records to reading from byte 0 (`R7.AC1`, `NFR6`), except for targeted `os.File.Seek` rereads in `full` capture for `Prompt` and pending call `Line`.

Entries are persisted via `pass.SaveCursors()` (`WriteWhole`) ONLY after every HTTP request of the batch receives 2xx (`R7.AC4`). A file whose size is smaller than `offset` resets to `offset = 0`, `generation++`, and fresh `NewSessionState(kind)` (`R7.AC7`), saved on the first accepted batch. A file whose size equals `offset` with no pending upgrade is not opened in phase 1 (the closing pass inspects its cursor entry).

**Validating and upgrading 0.6.0 cursor entries (`LoadState`).** `LoadState(ctx, rawSession, path, kind, offset)` validates the exact JSON key sets and field types of three known shapes, matching `scripts/telemetry_session.py#load_state`:
1. `current` (19 fields, plus optional `cost`/`cost_added` for `claude`): accepted directly.
2. `hierarchy` (16 fields of `session-trace-hierarchy`, plus optional `cost`/`cost_added` for `claude`): upgraded in place with `cmodel = model` (pi) or `null`, `skill = null`, `queued = []`, and `kind = null`, `skills = []` on calls/turn/traces.
3. `first` (10 fields of first version): upgraded to `hierarchy` (reading `first` once from `[0, offset)` via `firstTime`; an OS error from `firstTime` skips the file cleanly without resetting `offset`, and each upgraded pending call receives `scope = "item"` if `call.Item != nil`, else `"integration"` if `ctx.Roles[state.Agent] == "tester"`, else `"round"`), then to `current`.
Any other malformed or unknown `Session` object returns `(nil, false)`: `exportSession` resets ONLY that file to `offset = 0` (keeping `generation` and without renaming `cursors.json` to `.bad`), so other sources' cursors stay intact and re-exported spans carry the same deterministic identifiers (`R7.AC5`).

`TreeState` (`final`, `roots_sent`, `extents`, `round`, `dispatches`) lives on `pass.Cursors.Tree` (defined and validated by `otel-core-and-exporter`).

### Reading a session file (`internal/telemetry/sessions/reader.go`)

`ReadSessionBatch` reads complete `\n`-terminated lines from `offset` using `bufio.Reader.ReadBytes('\n')` (never `bufio.Scanner`, avoiding the 64 KiB line cap; a trailing line without `\n` leaves `offset` before it, `R7.AC6`). Each line is rejected if `!utf8.Valid(raw)`, then decoded via `json.NewDecoder` with `UseNumber()` into `map[string]any` (rejecting non-objects, trailing tokens, `NaN`, and `Infinity`, `R7.AC6`). Missing or wrong-typed fields are treated as absent; a line never returns an error.

`Context` holds what the cycle reads once: `Full` (`cfg.CaptureFull`), `Cleaner` (`cfg.Cleaner`), `RoundID` (`cfg.RoundID`), `RoundTrace` (`telemetry.TraceID(rid, "")`), `RoundSpan` (`telemetry.RoundSpanID(rid)`), `Items` (from `board/events.jsonl` via `internal/round`), `Roles` (from `team.tsv`), `Panes` (from `state/panes.tsv`), `PhaseAt` (from optional registered `PhaseResolver`, nil when S runs standalone), and `Dispatches []telemetry.Dispatch` collected during this cycle.

Numbers and exact times (`state.go`):
- A *count* (token count, `durationMs`, `tokensBefore`, `preTokens`, `postTokens`) is a `json.Number` with optional `-` followed by ASCII digits only (no `.`/`e`/`E`) fitting in `int64`. For token attributes, absent/invalid/negative counts as `0`.
- A *number* (`usage.cost.total`, `message.timestamp`, `totalCostUSD`) is a `json.Number` that parses as a finite `float64` (and exact decimal via `math/big.Rat` for times).
- **ISO 8601 timestamps** (`ParseISOSeconds`): matches `^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2})(\.\d{1,9})?(Z|[+-]\d{2}:\d{2})?$`; empty zone or `"Z"` becomes `"+00:00"`; whole seconds from `time.Parse` must be `>= 0` (1970+); fractional digits combine with whole seconds as an exact decimal string (`"1767225601.250"`) and convert to `uint64` nanoseconds via `math/big.Rat` with zero floating-point rounding.
- **Pi millisecond timestamps** (`ParseMSSeconds`): non-negative `json.Number` divided by `1000` via `math/big.Rat` -> exact decimal seconds / `uint64` nanoseconds.

**pi lines** (`type`):
- `session` -> `conversation = id`, `cwd = cwd` (when non-empty string).
- `session_info` with non-empty `name` -> `agent`.
- `model_change` -> `model = modelId`, `cmodel = modelId`, `provider = provider`.
- `compaction` -> `agent.compaction` record (`R2.AC14`, `R16`).
- `message` with object `message`:
  - `role == "user"` -> complete open turn, then `prompt(start, text, msTime else moment)`, then extract pi `<skill name="...">` (`R18.AC2`).
  - `role == "assistant"` -> complete open turn, then `piResponse` (`gen_ai.chat`, open turn, pending `toolCall` parts, `R2.AC1`).
  - `role == "toolResult"` -> clear `prompt` and `skill`; pop pending call matching `toolCallId`, emit `agent.tool_call`, widen open turn (`R3.AC1`).

**Claude Code lines** (`type`), skipping every line whose `isSidechain` is `true`:
- any line with non-empty `sessionId` -> `conversation`; `agentName` -> `agent`; `cwd` -> `cwd`.
- `assistant` with object `message` whose `model` does not start with `"<"` -> `claudePart` ("Claude Code responses"). Two parts belong to the same response only when both carry the same non-empty string `message.id`.
- `user` with `content` list holding any `tool_result` part -> clear `prompt` and `skill`; handle every `tool_result` part (`claudeResult`); ignore any sibling text on that line.
- `user` with string `content`, or list `content` with no `tool_result` and at least one `text` part -> `takeQueued()`, `finalizeHeld()`, `completeTurn()`, then `prompt(start, text, moment, summary: isCompactSummary == true)`.
- `system` with `subtype == "compact_boundary"` -> `agent.compaction` record using `compactMetadata` (`preTokens`, `postTokens`, `durationMs`).
- `cost-state` -> update `state.Cost` from `totalCostUSD` (used by `factory-metrics-and-lifecycle` via `ResponseMetricsHook`; ignored when hook is nil).
- `attachment` matching `QueuedPromptText` (`attachment.type == "queued_command"`, `attachment.commandMode == "prompt"`, string `attachment.prompt`) -> `queue(...)` ("Queued prompts").

Every non-queued line with a valid `timestamp` sets `state.Time` after handling, and sets `state.First` when `state.First == nil`.

### Claude Code responses (`R2.AC1`, `R2.AC5`, `R2.AC12`, `R2.AC13`)

A Claude Code response may span multiple `assistant` lines with `tool_result` lines interleaved between parts. A response is *held* from its first line until:
1. an `assistant` line of another response (different or absent `message.id`);
2. a prompt (regular or queued taking effect);
3. EOF when `now.Sub(modTime) >= 60*time.Second` (`now` from `pass.Options.Now`, defaulting to `time.Now`, `R2.AC13`), or when forced in `ReadToClose`.

Tool results and `system` lines do not end a held response (`R2.AC13`). On the first line of a new response, the reader calls `takeQueued()`, `finalizeHeld()`, `completeTurn()`, records `checkpoint = {offset: start, state: CopyState(s), recordCount: len(records)}`, records `begin = state.Time` (falling back to `moment`, `R2.AC12`), and sets `state.CModel` immediately (so a `compact_boundary` arriving while held knows the model, `R16.AC3`). Each subsequent part appends `tool_use` calls (deduplicated by call ID), worktree names, and (in `full` capture) `thinking`/`text` parts, updating `usage`, `model`, and `end`. On `finalizeHeld()`:
- emits `gen_ai.chat` using the last part's `usage` and `model` (`R2.AC5`) and `end` (`R2.AC12`);
- opens the turn; immediately emits `agent.tool_call` for any `tool_result` captured while held (widening the turn) and pends remaining calls;
- sets `state.Last` when `id != ""`.

At EOF while held and `now.Sub(modTime) < 60*time.Second` (not forced), `ReadSessionBatch` rolls back to `checkpoint` (`records[:checkpoint.recordCount]`, `checkpoint.offset`, `checkpoint.state`). A late part matching `state.Last.ID` after delivery adds its `tool_use` parts as pending calls ONLY if the open turn is still `state.Last.Span`, ignoring usage and texts (`R2.AC5`, `R7.AC1`).

### Turns (`R8`)

Completing a response opens `state.Turn` with the `gen_ai.chat` start/end nanos. Every `agent.tool_call` whose `ParentSpanID == turn.Span` widens `turn.Start` (min) and `turn.End` (max) (`R8.AC4`). `completeTurn()` runs before any new prompt/response or in `ReadToClose`:
- drops every pending call in `state.Calls` with `call.Parent == turn.Span` (`R8.AC5`, `R10.AC9`);
- emits `agent.turn` (parent = `sessionSpan(item)`, attributes = `gen_ai.conversation.id`, agent/item/scope attrs, `factory.skills.loaded`, link to round when `item != ""`, no token or cost attributes, `R8.AC6`, `R8.AC7`);
- merges `turn.Skills` into `traces[key].Skills` and widens `traces[key]` start/end;
- sets `state.Turn = nil`.

### Sessions and closing pass (`R9`)

Every `agent.turn` and `agent.compaction` widens `state.Traces[key]` (`key = item` or `""`) and sets `ParentSpanID = sessionSpan(key)` using `state.Stretch[key]` (`R9.AC3`, `R9.AC4`).

**When a session file has ended (`HasEnded`).** After phase 1 reads all discovered files, `ClosingPass` builds an index of loaded cursor states for discovered files. A file *has ended* when another discovered file has the same non-empty `Agent` and a non-nil `First` strictly greater than this file's `Time` (`R9.AC1`, `R9.AC2`, compared via exact `big.Rat`). A file with `Agent == ""` or `Time == nil` ends only when `final == true`.

**`ClosingPass`** collects every indexed file where `(final || HasEnded(...))` and the file has open work (`turn != nil`, `len(traces) > 0`, `offset < fileSize`, or pending Claude cost when hook is registered). In sorted path order:
1. **Read all closing files first** via `ReadToClose` (forced EOF: `takeQueued()`, `finalizeHeld()`, `completeTurn()`), adding any dispatches to `ctx.Dispatches` so cross-file dispatches within the closing pass link properly (`R13`).
2. For each reader in order: call `CloseSessions(append(ctx.Dispatches, pass.Cursors.Tree.Dispatches...))` emitting one `agent.session` per sorted key in `traces` and incrementing `stretch[key]`; call `pass.PostRecords`, optional `ResponseMetricsHook`, `pass.WidenTree`, `pass.KeepDispatches`, and `pass.SaveCursors()`. On any HTTP failure, return the error immediately without advancing cursors (`R7.AC4`).

### The roots, final export, non-session spans, and scope (`R10`, `R11`, `R12`)

- **Roots and `--final` (`R10`, `R11`)**: `internal/cli/telemetry.go` (item X) provides `factory telemetry export [--final]` and `factory telemetry status`. Incompatible invocations (`factory telemetry status --final`, `factory telemetry export --final status`) exit 2 with usage on stderr and send zero requests (`R11.AC4`). Failed final exports exit 1 (`R11.AC6`) while preserving `cursors.Tree.Final = true` so the next normal `factory telemetry export` finishes the closing pass and roots with identical span IDs (`R11.AC3`). X's `ExportRoots` emits `factory.item` (one per non-empty key of `Tree.Extents`, linked to `factory.round`) and `factory.round` (`RoundSpanID`, `Tree.Round` or `[now, now]`) once, setting `Tree.RootsSent = true` and `Tree.Final = false` (`R10.AC1`–`R10.AC2`, `R10.AC5`–`R10.AC8`, `R10.AC11`).
- **Non-session spans (`R10.AC4`, `R12.AC1`, `R12.AC2`, `R12.AC5`)**: X's `PlaceSpoolSpan` sets `factory.scope` (`item` or `round`) and assigns `ItemSpanID` / `RoundSpanID` as `ParentSpanID` when `!rec.NamesParent` (leaving invalid explicit `parent_span_id` parentless, preserving `otel-core-and-exporter#R3.AC8`). If H adds an event-log `Source` at `Order: 15`, it applies the same rule.
- **Scope (`R12`)**: decided when a response completes and stored on `OpenTurn` and `PendingCall`:
  1. `"item"` when `item != ""` (`R12.AC2`);
  2. else `"integration"` when `ctx.Roles[agent] == "tester"` (`R12.AC3`);
  3. else, for `gen_ai.chat`, `agent.turn`, and `agent.tool_call`, `"integration"` when extracted worktree names of the response contain `"_integration"` (`R12.AC4`);
  4. else `"round"` (`R12.AC5`).
  `agent.session` and `agent.compaction` use rules 1, 2, and 4. `factory.item` is `"item"` and `factory.round` is `"round"`.

### Dispatch links and POSIX shell lexer (`R13`, `internal/telemetry/sessions/commands.go`)

A prompt is matched to a dispatch by its agent and its time, with the text hash choosing only between two simultaneous dispatches (`R13.AC2`).

**Reading a shell command (`CommandTokens`).** When a tool call becomes pending and its arguments hold a string `command`, the command is parsed once if it is a shell tool call (`bash`/`Bash`) or contains `"herdr"`:
1. *Strip here-documents (`stripHeredocs`)*: scan line by line; find `<<` neither preceded nor followed by `<` (so `<<<` here-strings do not open a heredoc), optional `-`, optional spaces/tabs, and delimiter (`'...'`, `"..."`, or bare with optional leading `\`). Push `(stripTabs, word)` onto a FIFO queue; drop subsequent lines until a line (after `strings.TrimLeft(line, "\t")` if `stripTabs`) equals `word`.
2. *Strip comments (`stripComments`)*: single-pass character scanner tracking `'...'`, `"..."` (handling `\"` and `\\`), outside-quote `\\\n` continuations (which do NOT consume a following `#`), and outside-quote `\` escapes followed by any character other than `\n`, which ALSO consume any immediately following `#` characters as literal word text (matching Python `\\[^\n]\#*`, so `echo a\ #b; git log` and `echo a\;#b; git log` keep `#b; git log` intact); otherwise, outside quotes, a `#` at index 0 or immediately after whitespace or one of `;`, `&`, `|`, `(`, `)`, `<`, `>` strips from `#` up to (excluding) `\n`.
3. *POSIX tokenization (`tokenizeShell`)*: exact equivalent of Python `shlex.shlex(text, posix=True, punctuation_chars="();<>|&\n")` with `whitespace = " \t\r"`, `whitespace_split = True`, `commenters = ""`:
   - `' '`, `'\t'`, `'\r'` separate tokens.
   - Consecutive characters in `();<>|&\n` form a single punctuation token (`&&`, `||`, `;\n`, `>>`), splitting adjacent words (`>b` -> `>`, `b`).
   - Inside `'...'`: literal until closing `'`; unclosed quote returns error (`nil` tokens).
   - Inside `"..."`: `\` escapes ONLY `"` and `\` (matching Python `shlex` POSIX mode: `\$` and `\\\n` inside double quotes keep both `\` and the next character); unclosed quote returns error.
   - Outside quotes: `\` escapes any following character (including whitespace/punctuation); trailing bare `\` at EOF returns error.
   - Empty quotes (`""`, `''`) emit an empty-string word token `""`; adjacent quoted/unquoted spans concatenate into one word.
   - Any error returns `nil` tokens -> `kind = "other"`, zero dispatches, zero skills (`R17.AC3`).

**`DispatchRuns(tokens, pwd)`**: splits tokens on every punctuation token into command word slices; tracks a local variable table starting with `PWD = pwd` (pi `session.cwd`; Claude Code `cwd` of the line holding the `tool_use` part); handles `cd <dir>` by expanding `target` only when `len(words) == 2 && words[1] != "-"`: if `target != ""` and `filepath.IsAbs(target)`, sets `PWD = filepath.Clean(target)`; else if `target != ""` and `PWD` is present in `table`, sets `PWD = filepath.Clean(filepath.Join(PWD, target))`; otherwise `delete(table, "PWD")`. Handles `export`/`NAME=value` assignments; scans each `herdr agent prompt` (first word `"herdr"` or ending in `"/herdr"`), skipping `-`-prefixed tokens, expanding `$NAME`/`${NAME}` against the local table (never process env; rejecting unknown variables or residual `$`/`` ` ``). Stores up to `MaxRuns = 16` pairs `[agent, sha16(strings.TrimSpace(text)) or null]` on `PendingCall.Dispatch`. When the call's result produces `agent.tool_call`, each entry yields a `telemetry.Dispatch` added to `ctx.Dispatches` and (after 2xx) to `pass.Cursors.Tree.Dispatches` via `pass.KeepDispatches`.

**Prompts and dispatch matching.** Every prompt (except a Claude Code `user` line with `isCompactSummary == true`) sets `state.Asked = &AskEntry{Digest: sha16(strings.TrimSpace(text)), TimeNano: nanos}`. The next completed response appends `Asked` to `traces[key].Asks` (capped at `MaxAsks = 64`) and clears it. In `CloseSessions` (`sessionLinks`), each ask matches dispatches whose `Agent == state.Agent` and `StartNano <= ask.TimeNano <= EndNano`: if multiple qualify, deduplicate digest-matching dispatches by `SpanID` BEFORE checking `len(same) == 1`; if `len(same) == 1` pick that dispatch, else pick the dispatch with the latest `StartNano` (breaking ties by keeping the first match, `>`), deduplicating emitted links by `SpanID` in ask order (`R13.AC1`–`R13.AC4`).

### Prompts and item attribution from `board/events.jsonl` (`R4`)

`ReadItems(absFactory, realFactory)` reads `board/events.jsonl` ONCE per export cycle through `(&round.Folder{Dir: absFactory, RealDir: realFactory}).ReadLog()` (never reading `board/STATUS.md`, never taking `state/events.lock`). Missing, empty, or unreadable `board/events.jsonl` yields an empty item map without error (`R4.AC8`). For each `it` in `snap.State.Items`:
- `ID`: `it.ID`
- `Worktrees`: set of `path.Base(filepath.ToSlash(wt.Path))` for each `wt` in `it.Worktrees`
- `Holder`: `it.Step.Holder` when `it.Step != nil`

Prompt text (string or `text` parts joined with `"\n"`) is inspected in both capture modes (exported only in `full`, `R6.AC1`):
1. `^\s*Item ([A-Za-z0-9._-]+):` -> if `<id>` is in `ctx.Items`, set sticky `state.Item` (`R4.AC1`).
2. Otherwise scan for `"board/" + id + "-"` not preceded by `[A-Za-z0-9._-]` (explicit byte check, no regex lookbehind): if **exactly one** item in `ctx.Items` matches, set `state.Item` (`R4.AC2`).
3. Otherwise keep previous `state.Item` (`R4.AC3`).

Item choice (`choose(worktreeNames)`) on response completion:
1. Sticky `state.Item` if still present in `ctx.Items` -> `(item, "prompt")` (`R4.AC1`–`R4.AC3`).
2. Matches of `wt/[A-Za-z0-9._-]+/([A-Za-z0-9._-]+)` scanned iteratively advancing `pos = absStart + 1` whenever the left boundary check (`absStart == 0 || !isIDChar(s[absStart-1])`) fails (never `FindAllStringSubmatchIndex` + post-filter, so `wt/repo/core` inside `"awt/wt/repo/core"` is found) across tool-call argument JSON texts: if **exactly one** item's `Worktrees` intersects those names -> `(item, "path")` (`R4.AC4`).
3. If `state.Agent != ""` and **exactly one** item has `Holder == state.Agent` -> `(item, "holder")` (`R4.AC5`).
4. Otherwise `("", "")` -> round trace (`R4.AC6`).

Compactions use rules 1, 3, and 4 (`R4.AC9`).

### Records and identifiers (`R2`, `R3`, `R5`, `R6`, `R7.AC5`, `R9.AC8`)

Every record is a `telemetry.Record` (`Kind: "span"`) handed directly to `pass.PostRecords` (which invokes `telemetry.ToSpan` with `Cleaner` and `CaptureFull`).

**Identifiers** (byte-for-byte identical to 0.6.0 via `telemetry.SHA(..., 16)`):
- `session = kind + "/" + strings.TrimSuffix(filepath.Base(path), ".jsonl")`
- `agent.turn`: `telemetry.SHA("agent.turn\x00" + session + "\x00" + rid, 16)` (`rid` = pi `id` or Claude `message.id`, else `fmt.Sprintf("@%d:%d", generation, offset)`)
- `gen_ai.chat`: `telemetry.SHA("gen_ai.chat\x00" + session + "\x00" + rid, 16)`
- `agent.tool_call`: `telemetry.SHA("agent.tool_call\x00" + session + "\x00" + callID, 16)`
- `agent.compaction`: `telemetry.SHA("agent.compaction\x00" + session + "\x00" + entryID, 16)` (`entryID` = pi `id` or Claude `uuid`, else `fmt.Sprintf("@%d:%d", generation, offset)`)
- `agent.session`: `telemetry.SHA(fmt.Sprintf("agent.session\x00%s\x00%s\x00%d", session, key, stretch), 16)`
- `factory.item`: `telemetry.ItemSpanID(roundID, item)`
- `factory.round`: `telemetry.RoundSpanID(roundID)`

**Span attributes summary:**
- **`gen_ai.chat`** (parent = `agent.turn`, `R2`, `R8.AC3`, `R15`): `gen_ai.operation.name = "chat"`, `gen_ai.provider.name` (pi `message.provider` else `state.Provider`; Claude `"anthropic"`), `gen_ai.request.model`, `gen_ai.response.model` (pi `responseModel` else `model` with `factory.model.inferred = true`; Claude `message.model`, `R2.AC3`, `R2.AC16`), `gen_ai.response.id`, `gen_ai.conversation.id`, integer `gen_ai.usage.output_tokens`, `gen_ai.usage.cache_read.input_tokens`, `gen_ai.usage.cache_creation.input_tokens`, `gen_ai.usage.input_tokens` (sum of uncached + cache read + cache write, `R2.AC4`), `float64` `factory.cost.estimated_usd` for pi (accepting both `usage.cost.total` and scalar `usage.cost`, so integers like `2` still marshal as OTLP `doubleValue`, `R2.AC6`), optional `error.type` and `Status`/`StatusMessage` (`R15`). All session span timestamps (`gen_ai.chat`, `agent.tool_call`, `agent.compaction`, `agent.turn`, `agent.session`) clamp `if start > end { start = end }` (clamping `start` down to `end`, never raising `end`, matching `scripts/telemetry_reader.py#times`). In-memory prompt/argument caches truncate at `MAX_KEPT = 262144` bytes on a UTF-8 rune boundary.
- **`agent.turn`** (parent = `agent.session`, `R8`): `gen_ai.conversation.id`, optional `factory.skills.loaded` (`R18.AC2`), agent/item/scope attrs, link to `factory.round` when `item != ""` (`R5`), no token or cost attributes (`R8.AC7`), no content.
- **`agent.tool_call`** (parent = `agent.turn`, `R3`, `R14`, `R17`, `R18`): `gen_ai.operation.name = "execute_tool"`, `gen_ai.tool.name`, `gen_ai.tool.call.id`, `factory.cmd.kind` on shell calls (`R17`), `factory.skill.name` on skill-loading calls (`R18.AC1`), `Status: "error"` + `error.type` + `factory.tool.timed_out` + optional `process.exit_code` + `StatusMessage` on failed calls (`R14`).
- **`agent.compaction`** (parent = `agent.session`, `R2.AC14`, `R16`): `gen_ai.operation.name = "compaction"`, `gen_ai.conversation.id`, `gen_ai.request.model = state.CModel`, `factory.compaction.tokens_before` / `factory.compaction.tokens_after`, pi token/cost attrs when `usage` is present, agent/item/scope attrs.
- **`agent.session`** (parent = `factory.item` or `factory.round`, `R9`, `R10.AC3`, `R13`, `R18`): `gen_ai.conversation.id`, `factory.item.id` (when `key != ""`), `factory.skills.loaded`, agent/scope attrs, dispatch `Links`.
- **Agent attributes** (`R2.AC7`–`R2.AC10`): `agent.kind` (`"pi"`/`"claude"`), `agent.name` and `gen_ai.agent.name`, `agent.role` from `ReadRoles` (`team.tsv` including `#off ` rows with >= 3 TAB columns), `agent.pane` from `ReadPanes` (`state/panes.tsv` with >= 3 TAB columns).
- **Content** (only when `cfg.CaptureFull`, `R6`): `gen_ai.chat` carries `factory.prompt` (reread via `Seek` if from prior cycle), `factory.thinking`, `factory.completion`; `agent.tool_call` carries `gen_ai.tool.call.arguments` (compact JSON via `MarshalJSONNoEscape`) and `gen_ai.tool.call.result`. Empty strings omitted. In `metadata` mode `Record.Content` is empty (`R6.AC1`, `R6.AC6`, `NFR4`).

### Batches (`R7`)

`ReadSessionBatch` stops when `len(records) >= telemetry.BatchRecords` (500) or `contentBytes >= telemetry.BatchBytes` (4 MiB, each text capped at `telemetry.MaxText`), never splitting inside a held Claude Code response: if a response is held when the limit hits and `checkpoint.recordCount > 0`, it returns `records[:checkpoint.recordCount]` and `checkpoint.offset`/`checkpoint.state` with `done = false`. After `pass.PostRecords` (and optional `ResponseMetricsHook`) succeeds with 2xx, `exportSession` calls `pass.WidenTree`, `pass.KeepDispatches`, updates `pass.Cursors.Sources[path]`, and calls `pass.SaveCursors()`. On failure it returns immediately leaving `cursors.json` unchanged (`R7.AC4`).

### Tool call diagnostics (`R14`, `R15`, `R16`, `R17`, `R18`)

- **Queued prompts (`R4.AC10`, `R13.AC5`)**: Claude `attachment` lines (`type == "queued_command"`, `commandMode == "prompt"`, string `prompt`) append `[offset, timeNano, sha16(trim(text)), promptItem(text)]` to `state.Queued` (max 16) without updating `state.Time` or `state.First`. `takeQueued()` applies them in order right before the next prompt, next response's first line, or `ReadToClose`, so intervening `tool_result` lines stay inside their open turn and the following response starts at the last `tool_result`, while dispatch linking uses the queued prompt's original `timestamp`.
- **Shell command kinds (`R17`)**: `SimpleCommands` drops redirections (punctuation starting with `<`/`>` plus next word) and splits on all other punctuation tokens. `Program` skips shell keywords (`!`, `if`, `then`, `elif`, `else`, `while`, `until`, `do`, `{`; `for` has no program), `NAME=...` assignments, wrappers (`env` with flags/assignments, `command`, `exec`, `nohup`, `time` with `-p`, `timeout` with flags + 1 duration word), and unwraps `bash`/`sh`/`python`/`python3` scripts (preserving `-m <mod>`, leaving `-c` as interpreter). Kind priority: `wait` (`factory wait` or `wait.py`), `lock` (`factory lock` or `with-lock.sh`), `poll` (`sleep`), `proofs` (`run-proofs.py`), `test` (`*.test.sh`, `tests/run.sh`, `tests/lint.sh`, `pytest`, `bats`, or `go`/`cargo`/`npm`/`pnpm`/`yarn`/`make` followed by `test`), `walden`, `herdr`, `git`, else `other`. Stored on `PendingCall.Kind` (legacy `null` -> `"other"`).
- **Tool call failures (`R14`)**: on `isError`/`is_error == true`, strip `<tool_use_error>` / `</tool_use_error>`, split on `\n`, `strings.TrimRightFunc(..., unicode.IsSpace)`, drop empty lines. Detect pi status line (last line starting with `Command exited with code `, `Command timed out after `, `Command aborted`, `Command terminated`) and Claude status line (first line matching `^Exit code (-?\d+)$`). Extract exit code (<= 18 digits). Match error type in exact 0.6.0 precedence (`command_timeout`, `lock_busy` matching `with-lock: \S.* is still held after \d+s` with exit 75, `command_exit_nonzero`, `aborted`, per-CLI `edit_mismatch`/`permission_denied`/`aborted`/`invalid_input`, else `unknown`). Status message: fixed text in `metadata` mode; in `full` mode, replace multiline PEM private-key blocks with `[REDACTED]` first, choose last non-empty non-status line (else status line, else fixed message), run `cfg.Cleaner.Basic`, then slice to at most 256 Unicode runes (`R14.AC4`–`R14.AC6`).
- **Model failures (`R15`)**: pi `stopReason == "error"` -> `model_error`, `"aborted"` -> `aborted`, else `output == 0 && responseID == ""` -> `empty_model_response`. Fixed message in `metadata` mode; in `full` mode, PEM-stripped first non-empty line of pi `errorMessage` cleaned via `cfg.Cleaner.Basic` and sliced to 256 runes (`R15.AC4`, `R15.AC5`).
- **Compactions (`R16`)**: `state.CModel` updated on pi `model_change` and first line of any pi/Claude response. `end = moment` (else `state.Time`); `start = max(0, end - durationMs)` when `durationMs` is a non-negative count (`R16.AC6`), else `state.Time` before the line (`R16.AC7`), with `if start > end { start = end }`.
- **Skills (`R18`)**: validated against `^[A-Za-z0-9._:-]{1,128}$`. Loaded from Claude `Skill` (`skill` arg), pi `read` (`path`) / Claude `Read` (`file_path`) matching `.../skills/<name>/SKILL.md`, shell `cat`/`head`/`sed`/`less`/`more`/`nl` words matching `.../skills/<name>/SKILL.md` (max 4 per call -> `factory.skill.name` = first), and pi user prompts starting with `<skill name="<name>"`. Merged deduplicated in first-seen order into `turn.Skills` and `traces[key].Skills` (max 32 -> comma-joined `factory.skills.loaded`).

### Test harness

All 125 acceptance criteria are proven in Go tests (offline, deterministic, `-race`-clean, zero whole-second sleeps):
- **`internal/telemetry/sessions/*_test.go`**: tests named `TestSessions_R<n>_AC<m>_<ShortName>` using `telemetrytest.NewCollector(t)` on `127.0.0.1`, `t.TempDir()` scratch `HOME`/`CLAUDE_CONFIG_DIR`/factory folders, `board/events.jsonl` fixtures built with `eventlog.Append` (or JSONL helpers), injected `telemetry.Options{LookupEnv, Now}`, and independent hand-worked literal oracles and independent `crypto/sha256` span/trace ID formulas.
- **`internal/cli/telemetry_sessions_test.go`**: proves CLI wiring via `internal/cli/telemetry_sessions.go` (`cli.Main` invoking `factory telemetry export`, `factory telemetry export --final`, disabled `--final`, exit-2 incompatible modes `R11.AC4`, 503 exit-1 `R11.AC6`, carry-over `R11.AC3`, and a compiled-binary check).
- **`internal/telemetry/sessions/discover_test.go`**: additionally proves the shared `DiscoverFolders`, `DiscoverFiles`, and `ReadUsage` (`Since`, `IncludeSubagents`) API for item C (`factory-costs`).
- Legacy `tests/sessions.test.sh` remains untouched and passing until item E removes Python telemetry (`C5`).

## Options Considered

1. **Chosen: subpackage `internal/telemetry/sessions` + blank-import file `internal/cli/telemetry_sessions.go` (Option A) over placing session files directly in `internal/telemetry`.** Keeps `internal/telemetry` small and avoids merge conflicts with X, L, and H; matches X's `RegisterSource` architecture (`Order: 20`) and keeps `factory-costs` cleanly importing `internal/telemetry/sessions` without pulling in CLI or daemon code.
2. **Chosen: two nil-by-default extension hooks (`RegisterPhaseResolver`, `RegisterResponseMetricsHook`) on `sessions` over hard-coding L's phase timeline or response metrics inside S.** Keeps S standalone and compliant with S's Out Of Scope while allowing L (`internal/telemetry/lifecycle`) to attach `factory.item.phase` and emit `gen_ai.client.*` / `factory.cost.usd` without editing S's files or creating import cycles.
3. **Chosen: shared `DiscoverFolders`/`DiscoverFiles`/`ReadUsage` API in `internal/telemetry/sessions/discover.go` over duplicating session parsing in `factory-costs`.** Guarantees `bin/factory costs` and telemetry export share one exact folder encoder (including the 200-char Claude prefix rule without glob), one timestamp parser, and one `<synthetic>` / `agentName` / `cost-state` rule.
4. **Chosen: reading items from `board/events.jsonl` via `internal/round.Folder.ReadLog()` over parsing `board/STATUS.md`.** Follows `event-log`'s single-reader architecture, matches `internal/spool.ItemOfWorktree`, supports multi-worktree items, and produces identical item attribution on any `bin/factory` round.
5. **Chosen: hand-written POSIX shell tokenizer matching Python `shlex` over shelling out or adding an external parser library.** Zero external dependencies (`NFR1`), linear-time, handles Python `shlex`'s exact double-quote escape (`\"`/`\\` only) and punctuation-run rules for 100% parity on `R13`, `R17`, and `R18`.
6. **Chosen: `bufio.Reader.ReadBytes('\n')` + `json.Decoder.UseNumber()` + `math/big.Rat` over `bufio.Scanner` + `float64`.** Handles multi-megabyte session lines without hitting `bufio.Scanner`'s 64 KiB limit and preserves exact nanosecond timestamps and integer token counts.
7. **Preserved from 0.6.0**: turn-per-response (`agent.turn`), session-per-file-and-trace (`agent.session`), derived parent identifiers, `cursors.json` 0.6.0 `session` schema with `first`/`hierarchy` upgrade, and deferred queued-prompt handling (`R4.AC10`, `R13.AC5`).

## Simplicity And Elegance Review

- Five cohesive files in `internal/telemetry/sessions` (`discover.go`, `state.go`, `commands.go`, `reader.go`, `export.go`) plus a 6-line blank-import file `internal/cli/telemetry_sessions.go` — zero edits to any existing Go, Python, or doc file.
- One shell command parse per pending call serves dispatches (`R13`), command kind (`R17`), and skills (`R18`); one session line scanner serves both incremental telemetry export and `factory-costs` `ReadUsage`.
- All parent span IDs are pure SHA-256 functions of already-known values, eliminating any cross-pass span lookup table.
- Zero global mutable state in `Reader` or `Context` (hooks registered once at `init()`), so parallel Go tests run cleanly under `go test -race`.

## Failure Modes And Tradeoffs

- **Parents arrive after children** (`agent.session` on newer file or `--final`, `factory.item`/`factory.round` on `--final`): accepted by requirements (Out Of Scope).
- **Deleted session file with open turn/session**: `DiscoverFiles` no longer sees it; children stay without their closing `agent.session`.
- **Tool call result after turn completed / killed mid-call**: dropped when `completeTurn()` clears pending calls for that turn (`R8.AC5`, `R10.AC9`).
- **Claude Code response pausing > 60 seconds**: delivered early; late parts add `tool_use` calls only while that response's turn is still open, ignoring usage and texts (`R2.AC5`, `R7.AC1`).
- **Damaged `SourceCursor.Session` JSON**: resets only that session file to offset 0 (keeping `generation` and preserving all other sources in `cursors.json`); deterministic span IDs prevent duplicates in backends (`R7.AC5`).
- **Dispatches with `<<` inside quoted text, `--timeout 5` options on `herdr`, or variables outside the command**: matches 0.6.0 exact behavior (`R13` falls back to time-window / latest-start matching).
- **Commands given as code strings** (`bash -c "..."`, `python3 -c`, `npm run test`): classified as `other`, matching 0.6.0 (`R17`).
- **Precomputed Claude Code compactions** (`durationMs` ~15 ms) and **manual pi `/compact` after idle**: matches 0.6.0 (`R16.AC6`, `R16.AC7`).
- **Session file without valid timestamps**: lines producing no valid start/end emit no span and advance the cursor so a bad line never stalls the file.
- **Root test runners (`R1.AC6`)**: `chmod 000` is ignored by UID 0, so the test always includes a directory named `bad.jsonl` (fails `os.Open`/`Read` for every UID) and runs `0o000` checks when `os.Geteuid() != 0`.

## Verification Plan

All 125 acceptance criteria of `agent-session-tracing` are proven in Go tests (`internal/telemetry/sessions/*_test.go` and `internal/cli/telemetry_sessions_test.go`) against `telemetrytest.Collector` on `127.0.0.1` with injected `Options.LookupEnv` and `Options.Now` (zero whole-second sleeps, `-race`-clean):
- Expected values are independent hand-worked literals, independent `crypto/sha256` formulas, and invariants verified directly over received OTLP JSON spans — never computed by the code under test.
- Repository gates: `gofmt -l .` empty, `go vet ./...`, `go test -race ./internal/telemetry/sessions/... ./internal/cli/...`, `GOOS=darwin go build -o /dev/null ./cmd/factory`, zero `require` in `go.mod`, and `bash tests/lint.sh`. Full `tests/run.sh` runs at integration on the merged tree (`C5`).
- No characterization proofs are needed because S adds new files (`internal/telemetry/sessions/*`, `internal/cli/telemetry_sessions.go`) and modifies zero existing Go or Python symbols.

### Testability Matrix

Mode: **review of the drafted design**. Language and toolchain: **Go 1.22** (`go.mod`, toolchain Go 1.26, stdlib only). Footprint: `internal/telemetry/sessions/{discover,state,commands,reader,export}.go` (new), `internal/cli/telemetry_sessions.go` (new), `internal/telemetry` (`ExportContext`, `Record`, `Link`, `Cursors`, `SourceCursor`, `TreeState`, `Dispatch`, `Options`, `RegisterSource`, `SHA`, `TraceID`, `RoundSpanID`, `ItemSpanID`, `PlaceSpoolSpan`, `ExportRoots`, existing in X), `internal/telemetry/telemetrytest/collector.go` (existing in X), `internal/cli/telemetry.go` (existing in X), `internal/round/round.go#ReadLog` and `internal/board` (existing, read).

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | `Options.LookupEnv` scratch `HOME`; pi file with 2 responses in factory folder; `ExportPass` | `collector.Spans()` | 2 `gen_ai.chat` | example | inner loop | controllability (`HOME`): closed by `DiscoverOptions.LookupEnv` |
| `R1.AC2` | Claude file with 2 responses under `$HOME/.claude/projects`, then second factory with `CLAUDE_CONFIG_DIR` (including > 200-char factory path) | spans per run | 2 `gen_ai.chat` each | example | inner loop | controllability (`HOME`/`CLAUDE_CONFIG_DIR`): closed by `DiscoverOptions.LookupEnv` |
| `R1.AC3` | factory reached via symlink `l[1]`; one pi file per folder; `ExportPass` via symlink | `gen_ai.response.id` of `gen_ai.chat` | both files' ids | example | inner loop | none |
| `R1.AC4` | pi/Claude files of another path; Claude `subagents/` file; Claude `"isSidechain": true` line inside the factory's own session file beside a non-sidechain line; one factory file | response ids received | only the non-sidechain response of the factory file | example | inner loop | none |
| `R1.AC5` | empty scratch `HOME`, no `CLAUDE_CONFIG_DIR`; one spool span; `ExportPass` | error; spans | nil; the spool span only | example | inner loop | none |
| `R1.AC6` | readable file beside directory `bad.jsonl`; when `os.Geteuid() != 0`, `0o000` file and folder | error; spans; `last.json` | nil; readable file's `gen_ai.chat`; `"ok": true` | example | inner loop | controllability (root `chmod 000`): closed by `bad.jsonl` directory + non-root `0o000` |
| `R1.AC7` | session files; endpoint unset (disabled), then enabled contrast with same files; `ExportPass` | `collector.Requests()`; `state/telemetry/` | 0 requests and untouched when disabled; spans received when enabled | example | inner loop | none |
| `R1.AC8` | session files; normal export, final export, repeated export | bytes and `ModTime` of each file | identical before and after | example | inner loop | none |
| `R2.AC1` | pi file with 3 responses; Claude response over 3 parts + prompt; Claude parts around `tool_result`; 2 Claude lines without `message.id` | `gen_ai.chat` counts | 3; 1; 1 with both tool calls under its turn; 2 | example | inner loop | none |
| `R2.AC2` | pi `m-one`, `p-one`, session `s-one`; Claude `c-model` | 4 attributes of `gen_ai.chat` | `chat`, `p-one`, `m-one`, `s-one`; `anthropic`, `c-model` | example | inner loop | none |
| `R2.AC3` | pi `responseModel` `m-two`; Claude response | `gen_ai.response.model`, `factory.model.inferred` | `m-two` and absent; `message.model` | example | inner loop | none |
| `R2.AC4` | pi usage 4/196/1305/5824; Claude same | 4 `intValue`s on `gen_ai.chat` | `"196"`, `"1305"`, `"5824"`, `"7133"` | example | inner loop | none |
| `R2.AC5` | Claude 3-part response (50 output tokens each); response released by idle, then late part with `tool_use` + result | output tokens; spans | `"50"`; 1 `gen_ai.chat`, late tool call under its `agent.turn` | example | inner loop | none |
| `R2.AC6` | pi cost `0.033317`; pi integer cost `2`; Claude response | `factory.cost.estimated_usd` | `doubleValue` `0.033317`; `doubleValue` `2`; absent | example | inner loop | none |
| `R2.AC7` | pi file and Claude file; `--final` | `agent.kind` on the four span names | `pi`; `claude` | example | inner loop | none |
| `R2.AC8` | pi `wf-spec`; Claude `wf-impl`; unnamed pi file; `--final` | `agent.name`, `gen_ai.agent.name` on each span name | the names; absent | example | inner loop | none |
| `R2.AC9` | `team.tsv` gives `wf-spec` role `spec` (and `#off ` row gives `wf-off` role `reviewer`); agent without row; `--final` | `agent.role` on session, turn, chat | `spec`, `reviewer`; absent | example | inner loop | none |
| `R2.AC10` | `state/panes.tsv` gives `wf-spec` pane `p-7`; `--final` | `agent.pane` on session, turn, chat | `p-7`; absent | example | inner loop | none |
| `R2.AC11` | pi response at T ms, `durationMs` 6758; one without; one with `-5` | `gen_ai.chat` start, end nanos | exact literals; end = start for the other two | example | inner loop | none |
| `R2.AC12` | Claude prompt at T0 (`+00:00`), parts to T1 (`Z`, 9 digits); response on line 1 at T2 | `gen_ai.chat` start, end | exact literals T0, T1; T2 | example | inner loop | none |
| `R2.AC13` | Claude file ending with a part; append part 2 and `system`; append prompt; second file with `Options.Now` advanced +61 s past mtime | `gen_ai.chat` per run | 0; 0; 1 with both parts; 1 | example | inner loop | controllability (60 s idle clock): closed by `Options.Now` seam |
| `R2.AC14` | pi `compaction` with `usage`; Claude `compact_boundary` | `agent.compaction` spans | with tokens; without | example | inner loop | none |
| `R2.AC15` | pi `responseId` `r-one`, one without; Claude `msg-one` | `gen_ai.response.id` | `r-one`; absent; `msg-one` | example | inner loop | none |
| `R2.AC16` | pi response of `m-one` without `responseModel`; one with neither model nor `model_change` | `gen_ai.response.model`, `factory.model.inferred` | `m-one`, `true`; neither | example | inner loop | none |
| `R3.AC1` | pi response with 2 calls and 2 results; same in Claude | `agent.tool_call` spans | 2 each | example | inner loop | none |
| `R3.AC2` | same; `--final` | `parentSpanId`, `traceId` | `agent.turn` `spanId` and `traceId`, test's `crypto/sha256` formula | example | inner loop | none |
| `R3.AC3` | call of `bash` id `toolu_x` | attributes | `execute_tool`, `bash`, `toolu_x` | example | inner loop | none |
| `R3.AC4` | pi result at T, `durationMs` 615; one without | start, end | `(T-615)*1e6`, `T*1e6`; start = end | example | inner loop | none |
| `R3.AC5` | Claude `tool_use` at T0, result at T1 | start, end | T0, T1 | example | inner loop | none |
| `R3.AC6` | pi `isError`; Claude `is_error`; results without | `status.code` | 2; 2; not 2 | example | inner loop | none |
| `R3.AC7` | pi call without result; export; append result; export | spans per run | `gen_ai.chat`, no tool call; 1 tool call | example | inner loop | none |
| `R4.AC1` | `board/events.jsonl` items `A`, `C`; `Item C: read the board`, 2 responses, prompt | `traceId` of chat and turn | independent SHA-256 `trace_id(round, "C")` | example | inner loop | none |
| `R4.AC2` | `go on with board/A-core.md`; `board/A-otel-core-and-exporter.md`; one naming `A-x` and `C-y` | `traceId` | A's; A's; round's | example | inner loop | none |
| `R4.AC3` | `Item C: start`, response, `continue`, response, `Item A: start`, response | `traceId`s | C, C, A | example | inner loop | none |
| `R4.AC4` | `board/events.jsonl` item `A` worktree `wt/repo/core`; call reading `wt/repo/core/x.go`; one naming two worktrees | `traceId` | A's; round's | example | inner loop | none |
| `R4.AC5` | `board/events.jsonl` `wf-impl` holder of `B` only; then of `B` and `D` | `traceId` | B's; round's | example | inner loop | none |
| `R4.AC6` | unnamed session, nothing naming an item | `traceId` | round's | example | inner loop | none |
| `R4.AC7` | sessions of `R4.AC1`, `R4.AC4`, `R4.AC5`, `R4.AC6`; `--final` | `factory.item.id`, `factory.item.source` on turn, chat, tool call | item and `prompt`/`path`/`holder`; neither | example | inner loop | none |
| `R4.AC8` | `board/events.jsonl` absent, then empty; `Item C: go`, response | `traceId`; error | round's; nil | example | inner loop | none |
| `R4.AC9` | compaction after `Item C: start`; compaction in unnamed session | `traceId` | C's; round's | example | inner loop | none |
| `R4.AC10` | Claude session: `Item A: start`; response with two `tool_use` at T0; first `tool_result` at T1; queued prompt `Item C: also this` at `Tq < T1` plus a `commandMode: "bash"` attachment (ignored); second `tool_result` at T2; second response at T3 (including cross-cycle `full` capture `Seek` reread of queued prompt as `factory.prompt`) | `traceId` of turns/chats/calls; start of second `gen_ai.chat`; `factory.prompt` | first turn + both calls in A; second turn + chat in C; start T2 (literal), not Tq; `commandMode: "bash"` ignored; `factory.prompt` holds queued prompt text | example | inner loop | none |
| `R5.AC1` | session of `R4.AC1` | `links` of `agent.turn` | 1: round `traceId`, independent `round_span_id` | example | inner loop | none |
| `R5.AC2` | two sessions, two runs | link `spanId`s | equal | example | inner loop | none |
| `R5.AC3` | session of `R4.AC6` | `links` of `agent.turn` | absent or empty | example | inner loop | none |
| `R6.AC1` | 5 markers; capture unset, then `metadata`; `--final` | every raw body | no marker | example | inner loop | none |
| `R6.AC2` | same, `full`; response after tool result; Claude thinking + text on two lines | `gen_ai.chat` attrs; turn/session bodies | markers, one per attr; none on second; none on turn/session | example | inner loop | none |
| `R6.AC3` | same, `full` | tool call attrs | argument and result markers | example | inner loop | none |
| `R6.AC4` | `full`; `Bearer` and `ghp_` tokens built from pieces | raw bodies | tokens absent, `[REDACTED]` present | example | inner loop | none |
| `R6.AC5` | `full`; 70000-byte result | bytes; `truncated` | <= 65536; `true` on tool span only | example | inner loop | none |
| `R6.AC6` | `metadata`; call reading `wt/repo/core/marker-file.go`; `--final` | raw bodies; `traceId` | no `marker-file`; item's trace | example | inner loop | none |
| `R7.AC1` | 2 responses, export, append 1, export; Claude file of 300 responses with 1 call each; 10-field `first` cursor + append 1; 16-field `hierarchy` cursor + append 1 | second run's `gen_ai.chat`; ids; request count | 1; each `spanId` once across >= 2 requests; only appended response's | example | inner loop | none |
| `R7.AC2` | first exporter exports 2 responses, stops; append 1; fresh exporter runs normal export then `--final` | `spanId`s across all requests | each once; 3 `gen_ai.chat`, 3 `agent.turn` | example | inner loop | controllability (restart without daemon): closed by two independent `ExportPass`/`cli.Main` runs reloading `cursors.json` |
| `R7.AC3` | check of `R3.AC7` | second run's spans | 1 tool call, 0 `gen_ai.chat` | example | inner loop | none |
| `R7.AC4` | `Collector` 503 on pass 1, 200 on pass 2 | ids of both | every chat and tool call again, identical ids | example | inner loop | none: platform control (`telemetrytest.Collector`) |
| `R7.AC5` | `--final`; delete `cursors.json`; `--final`; then damaged `session` object | turn and chat `spanId`s | equal both times and to test's `crypto/sha256` formulas | example | inner loop | none |
| `R7.AC6` | response, non-JSON line, `NaN` line, response without `\n`; append `\n` | `gen_ai.chat` per run | 1; 1 | example | inner loop | none |
| `R7.AC7` | export; replace with shorter file and new response | spans | new response's `gen_ai.chat` | example | inner loop | none |
| `R8.AC1` | pi and Claude sessions: prompt, response+call, result, second response; `--final` | `agent.turn` count | 2 each | example | inner loop | none |
| `R8.AC2` | pi file ending with response, call, result; normal export; append prompt; normal export | span names per run | chat + tool call, no turn; 1 turn, once | example | inner loop | none |
| `R8.AC3` | session of `R8.AC1` | chat `parentSpanId`, `traceId` | its turn's, test's formula | example | inner loop | none |
| `R8.AC4` | pi response at T (1000 ms), result at T+5000 (3000 ms); Claude last result 40 s after first line | turn start, end | T, T+5000 ms; result's time | example | inner loop | none |
| `R8.AC5` | pi response with call and no result, then prompt; then result appended | turn times; tool calls | chat's times; none, even after result appended | example | inner loop | none |
| `R8.AC6` | pi response in `s-one` | `gen_ai.conversation.id` of turn | `s-one` | example | inner loop | none |
| `R8.AC7` | pi response with tokens and cost | turn and chat attrs | none on turn; present on chat | example | inner loop | none |
| `R9.AC1` | pi file all after `Item C:`; Claude file after `Item C:` and `Item A:`; `--final` | `agent.session` per trace | 1 in C; 1 in C and 1 in A | example | inner loop | none |
| `R9.AC2` | one file of `wf-x`; export; add later file of `wf-x`; export | `agent.session` per run | none; first file's only | example | inner loop | none |
| `R9.AC3` | sessions of `R9.AC1` with compaction | turn and compaction `parentSpanId` | session `spanId` of their trace, test's formula | example | inner loop | none |
| `R9.AC4` | first turn from T0, last turn to T1 | session start, end | T0, T1 (literals) | example | inner loop | none |
| `R9.AC5` | pi `s-one`; Claude `sessionId` | `gen_ai.conversation.id` of session | `s-one`; `sessionId` | example | inner loop | none |
| `R9.AC6` | sessions of `R9.AC1`, one in round | `factory.item.id` of session | `C`; absent | example | inner loop | none |
| `R9.AC7` | `--final`; append prompt and response; `--final` | sessions of second run | 1, new `spanId` (stretch 1 formula), parent of new turn; first not re-sent | example | inner loop | none |
| `R9.AC8` | `--final`; remove `cursors.json`; `--final` | session `spanId` | equal and to test's formula | example | inner loop | none |
| `R10.AC1` | spans for `A` and `C` (spool and session); normal export, then `--final` | `factory.item` per run | none; 1 for A and 1 for C, none for B | example | inner loop | none |
| `R10.AC2` | session of `R5.AC1`; normal export, then `--final` | `factory.round` | none; `traceId` and `spanId` equal turn's link | example | inner loop | none |
| `R10.AC3` | sessions in C and in round; `--final` | session `parentSpanId` | `factory.item` of C; `factory.round` | example | inner loop | none |
| `R10.AC4` | spool spans with item `A`, without item, with valid `parent_span_id`, and with invalid `parent_span_id`; `--final` | non-session spans' `parentSpanId` | A's root; round root; given one; absent | example | inner loop | none |
| `R10.AC5` | non-session span of `A` from T0; session turn of `A` ending at T1 | `factory.item` start, end | T0, T1 | example | inner loop | none |
| `R10.AC6` | spans of `A` and of round | `factory.round` start, end | min start and max end computed by test from received spans | example | inner loop | none |
| `R10.AC7` | round of `R10.AC5` | `factory.item.id` | `A` | example | inner loop | none |
| `R10.AC8` | `--final` twice | second run's roots | none | example | inner loop | none |
| `R10.AC9` | scratch round: pi + Claude sessions, 2 items, calls, compaction, non-session spans; `--final`; plus negative contrast on test's `outside(spans)` helper shifting a child past its parent | every received span with received parent | count outside parent = 0 (and 1 on shifted contrast), computed by test | example | inner loop | none |
| `R10.AC10` | round of `R10.AC9` | spans without `parentSpanId` per item trace | exactly 1 (`factory.item`), every span reaches it | example | inner loop | none |
| `R10.AC11` | round of `R10.AC5` | `links` of `factory.item` | 1, `factory.round`'s ids | example | inner loop | none |
| `R11.AC1` | session with held turn and session; `cli.Main("telemetry", "export", "--final")` | exit; spans | 0; that `agent.turn` and `agent.session` | example | inner loop | observability (CLI wiring): closed by `internal/cli/telemetry_sessions_test.go` |
| `R11.AC2` | endpoint unset with pre-existing `state/telemetry/other` file, then enabled contrast with same files; `cli.Main("telemetry", "export", "--final")` | exit; requests; `state/telemetry/` | 0, 0 requests, `state/telemetry/other` unchanged when disabled; spans sent when enabled | example | inner loop | none |
| `R11.AC3` | `export --final` at 503; `export` at 200 | spans on 200 | turn, session, roots, first attempt's ids, once each | example | inner loop | none |
| `R11.AC4` | `cli.Main("telemetry", "status", "--final")` and `cli.Main("telemetry", "export", "--final", "status")` | exit; stderr; requests | 2; usage; 0 requests | example | inner loop | none |
| `R11.AC6` | `cli.Main("telemetry", "export", "--final")` at 503 | exit; stderr | 1; single sanitized line | example | inner loop | none |
| `R12.AC1` | the round of `R10.AC9` | `factory.scope` on every span | one of the three values | example | inner loop | none |
| `R12.AC2` | spans of item `C`; a spool span of `A` | `factory.scope` | `item` | example | inner loop | none |
| `R12.AC3` | `team.tsv` gives `wf-tester` role `tester`; its session in the round, plus upgrading a 10-field `first` cursor for `wf-tester` with a pending call | `factory.scope` on its spans and upgraded pending call | `integration` | example | inner loop | none |
| `R12.AC4` | orchestrator response whose call runs in `wt/repo/_integration`, then one without a path | `factory.scope` of turn, chat, call | `integration`; `round` | example | inner loop | none |
| `R12.AC5` | `factory.round`; spool span without item; orchestrator session | `factory.scope` | `round` | example | inner loop | none |
| `R13.AC1` | orchestrator `bash` call `B=$PWD`, a line end, then `herdr agent prompt wf-spec "Item C: read $B/board"`, its `tool_use` at T0 and its result at T2; a `wf-spec` prompt at T1 holding the expanded path; a later file of each agent | `links` of the `wf-spec` session | one: the call's `traceId` and `spanId`, test's formula | example | inner loop | none |
| `R13.AC2` | a call to `wf-impl` around the prompt; a call to `wf-spec` whose result is before the prompt; one that starts after it; a `wf-spec` compaction summary inside a call's window, followed by a response; two calls to `wf-spec` around the prompt, the earlier with the prompt's text (written `$B/board` with `B=$PWD` on the line before, the `tool_use` line's `cwd` being `/f`, and its `tool_result` line, between the call and the completion of the response, carrying another `cwd`); two around it whose texts differ; a call whose command writes a here-document and then, after its closing word, runs `herdr agent prompt wf-spec` | `links` | none; none; none; none; the earlier, by its text; the later; one, to that call | example | inner loop | none |
| `R13.AC3` | two dispatched prompts in one file in trace C; one orchestrator call whose command is `herdr agent prompt wf-spec "Item C: a"; herdr agent prompt wf-impl "Item C: b"`, with a `wf-spec` prompt and a `wf-impl` prompt inside its window | `links` | two, to the two calls; the `wf-spec` session and the `wf-impl` session each one link, both to that one call | example | inner loop | none |
| `R13.AC4` | a typed prompt, no call | `links` | absent or empty | example | inner loop | none |
| `R13.AC5` | orchestrator call `herdr agent prompt wf-spec "Item C: also this"` from T0 to T2; a Claude `wf-spec` file whose queued prompt has `timestamp` T1 and follows a `tool_result` at T3 > T2, then a response; later files of both agents | `links` of the `wf-spec` session in C | one, the call's ids, test's formula | example | inner loop | none |
| `R14.AC1` | nine failed results with the texts of the check (pi, Claude Code, `with-lock`); and Claude `Permission for this command was denied by a built-in Claude Code safety check …`, `Blocked: sleep 30 followed by: …`, `File content (31550 tokens) exceeds maximum allowed tokens (25000)`, a pi `edit` result `Could not find edits[1] in f.txt`, a Claude `Bash` result `Exit code 1` whose last line is `Command timed out after 2m` and one whose first line is `Exit code 1` and last line `done` | `error.type` of each tool call | the nine types of the check; `permission_denied`, `permission_denied`, `invalid_input`, `edit_mismatch`, `command_timeout`, `command_exit_nonzero` | example | inner loop | none |
| `R14.AC2` | pi `Command exited with code 2`; Claude `Exit code 1`; pi timeout | `process.exit_code` | `intValue` 2; 1; absent | example | inner loop | none |
| `R14.AC3` | the timeout and the exit 2 of `R14.AC1` | `factory.tool.timed_out` | `true`; `false` | example | inner loop | none |
| `R14.AC4` | the results of `R14.AC1` with marker texts in their outputs; `metadata` | `status.message`; every body | the nine fixed messages; no marker | example | inner loop | none |
| `R14.AC5` | `full`; `building\nFAIL: marker-x\n\nCommand exited with code 1`; a lone timeout line; a last line of 300 characters | `status.message` | `FAIL: marker-x`; the line; its first 256, sliced by the test | example | inner loop | none |
| `R14.AC6` | `full`; a last line with a `ghp_` token built from pieces; a line of 240 characters `a` followed by a `ghp_` token of 36 characters built from pieces; a multiline PEM private-key block inside a failed result | `status.message`; every body | `[REDACTED]`; the 240 characters then `[REDACTED]`; `[REDACTED]` with no inner key line leaking; no body holds `ghp_` with the token's first 12 characters | example | inner loop | none |
| `R14.AC7` | pi `bash` result not an error ending `Command exited with code 0`, beside a failed tool call contrast in the same run | its tool call span | no `error.type`, `process.exit_code`, `factory.tool.timed_out`, `status.message` on ok span; present on failed contrast | example | inner loop | none |
| `R15.AC1` | pi response `stopReason` `error` | `status.code`, `error.type` of its chat | 2, `model_error` | example | inner loop | none |
| `R15.AC2` | pi `stopReason` `aborted`, `output` 0, no `responseId` | same | 2, `aborted` | example | inner loop | none |
| `R15.AC3` | pi `stop`, `output` 0, no `responseId`; one with a `responseId` | same | 2, `empty_model_response`; neither | example | inner loop | none |
| `R15.AC4` | the three of `R15.AC1` to `R15.AC3`, `errorMessage` holding a marker; `metadata` | `status.message`; every body | `model error`, `aborted`, `empty model response`; no marker | example | inner loop | none |
| `R15.AC5` | `full`; `stopReason` `error`, `errorMessage` `marker-e: overloaded`; an `errorMessage` whose first line is 240 characters `a` followed by a `ghp_` token of 36 characters built from pieces | `status.message`; every body | `marker-e: overloaded`; the 240 characters then `[REDACTED]`, and no body holds `ghp_` with the token's first 12 characters | example | inner loop | none |
| `R15.AC6` | the responses of `R2.AC1` beside a failed model response contrast in the same run | `status.code`, `error.type` | not 2 and absent on ok responses; 2 and `error.type` on failed contrast | example | inner loop | none |
| `R16.AC1` | pi `compaction`; Claude `compact_boundary` | `gen_ai.operation.name` of `agent.compaction` | `compaction` | example | inner loop | none |
| `R16.AC2` | the same in `s-one` and in a Claude `sessionId` | `gen_ai.conversation.id` | `s-one`; the `sessionId` | example | inner loop | none |
| `R16.AC3` | pi compaction after a response of `m-one`; Claude after `c-model`, with a response held at the boundary; a compaction on line 1 | `gen_ai.request.model` | `m-one`; `c-model`; absent | example | inner loop | none |
| `R16.AC4` | pi `tokensBefore` 180000; Claude `preTokens` 170000 | `factory.compaction.tokens_before` | `intValue` 180000; 170000 | example | inner loop | none |
| `R16.AC5` | Claude `postTokens` 9000; a pi compaction | `factory.compaction.tokens_after` | 9000; absent | example | inner loop | none |
| `R16.AC6` | Claude boundary at T, `durationMs` 41000 | start, end nanos | literals T − 41000 ms, T | example | inner loop | none |
| `R16.AC7` | pi compaction at T1 after a line at T0; one on line 1 at T2 | start, end | literals T0, T1; T2, T2 | example | inner loop | none |
| `R17.AC1` | `bash` calls with the commands of the check (`bin/factory wait --limit 300`, legacy `wait.py`, `cd wt/r/x && ../../../bin/factory lock suite -- tests/run.sh`, legacy `with-lock.sh`, `sleep`, `run-proofs.py`, `.test.sh`, `walden`, `herdr`, `git`, `bin/factory status`, `ls -la`) plus lexer/comment/wrapper/heredoc edge cases (`echo a\ #b; git log`, `ls;# git log`, `f=${w##*:}; git log`, `env -i A=1 timeout --kill-after=5 30 git log`, `python3 -B -m pytest -q`, `bash -lc "git status"`, `cat <<EOF\ngit status\nEOF`, `for git in a b; do echo; done`, Claude `Bash`, and cross-cycle pending call keeping `kind`) | `factory.cmd.kind` | `wait`, `wait`, `lock`, `lock`, `poll`, `proofs`, `test`, `walden`, `herdr`, `git`, `other`, `other`; and `git`, `other`, `git`, `git`, `test`, `other`, `other`, `other`, expected Claude `Bash` kind, and preserved `kind` across cycles | example | inner loop | none |
| `R17.AC2` | `git status; sleep 5; bin/factory wait`; legacy `git status; sleep 5; wait.py`; `while ! git fetch; do sleep 30; done` | `factory.cmd.kind` | `wait`; `wait`; `poll` | example | inner loop | none |
| `R17.AC3` | `echo "unclosed`; a `command` that is a number | `factory.cmd.kind` | `other` | example | inner loop | none |
| `R17.AC4` | pi `read`; Claude `Edit` | attributes of their tool calls | no `factory.cmd.kind` | example | inner loop | none |
| `R18.AC1` | Claude `Skill` `walden`; pi `read` of `/x/skills/walden-testability/SKILL.md`, Claude `Read` of `/x/.claude/skills/other/SKILL.md`; pi `bash` `cat /x/skills/walden/SKILL.md`; pi `read` of `README.md`; Claude `Read` of `/x/wt/repo/feat/SKILL.md`; pi `bash` `cat /x/wt/repo/feat/SKILL.md`; Claude `Skill` `x/y z` | `factory.skill.name` | `walden`, `walden-testability`, `other`, `walden`; absent; absent; absent; absent | example | inner loop | none |
| `R18.AC2` | pi prompt `<skill name="walden">…`, then reads of the `SKILL.md` of `walden-testability` and `walden`; a turn without a skill; `--final` | `factory.skills.loaded` of `agent.turn` | `walden,walden-testability`; absent | example | inner loop | none |
| `R18.AC3` | a session whose first turn loads `walden`, second `walden-testability` and `walden`; one loading none; `--final` | `factory.skills.loaded` of `agent.session` | `walden,walden-testability`; absent | example | inner loop | none |

Gap lines:

- `R1.AC1`, `R1.AC2`: controllability gap (`HOME` and `CLAUDE_CONFIG_DIR` from process env would read real user sessions and block `t.Parallel()`). Proposed change: `DiscoverOptions.LookupEnv` wired from `pass.Options.LookupEnv` (defaulting to `os.LookupEnv`) in `internal/telemetry/sessions/discover.go` (Architecture, "Session folders and shared `factory-costs` API"). State: **accepted**.
- `R1.AC6`: controllability gap (`chmod 000` is ignored when tests run as UID 0). Proposed change: platform control — always include a directory named `bad.jsonl` (fails `os.Open`/`Read` for every UID) plus `0o000` file and folder checks guarded by `os.Geteuid() != 0` (Architecture, "Session folders and shared `factory-costs` API"). State: **accepted**.
- `R2.AC13`: controllability gap (60-second idle hold threshold without whole-second test sleep). Proposed change: compare file `ModTime` against `pass.Options.Now()` (defaulting to `time.Now`) in `internal/telemetry/sessions/export.go` (Architecture, "Claude Code responses"). State: **accepted**.
- `R7.AC2`: controllability gap (testing stop/restart deduplication before L adds the Go daemon). Proposed change: run two independent `telemetry.ExportPass` / `cli.Main` invocations reloading `cursors.json` from disk (Verification Plan). State: **accepted**.
- `R7.AC4`, `R11.AC3`, `R11.AC6`: controllability gap (collector HTTP 503 failure and retry). Platform control: X's `telemetrytest.Collector` status queue (`503`, then `200`). State: **accepted**.
- `R11.AC1`, `R11.AC4`: observability gap (proving `internal/cli/telemetry_sessions.go` blank-import links `sessions` into `bin/factory` and incompatible flags exit 2). Proposed change: `internal/cli/telemetry_sessions_test.go` running `cli.Main` plus a compiled-binary test (Architecture, "Test harness"). State: **accepted**.
- `R7.AC5`, `R9.AC8`, `R5.AC1`, `R10.AC2`, `R10.AC3`, `R13.AC1`: oracle gap (span ID formulas). Proposed change: design pins exact SHA-256 formulas ("Records and identifiers") and tests compute expected IDs independently with `crypto/sha256`. State: **accepted**.
- `R14.AC6`, `R15.AC5`: edge-case oracle (secret crossing 256-rune status message cut). Proposed change: clean with `cfg.Cleaner.Basic` (after PEM stripping) BEFORE slicing to 256 runes ("Tool call diagnostics"), verified with a 240-char prefix + 36-char `ghp_` token. State: **accepted**.
- `R4.AC10`, `R13.AC5`: edge-case stimulus (queued prompt interleaved with `tool_result` lines). Proposed change: defer queued prompts to `takeQueued()` before next response/prompt or `ReadToClose`, verifying second `tool_result` stays in item A and next response starts at T2, not Tq ("Tool call diagnostics"). State: **accepted**.
- `R7.AC1`, `R13.AC2`, `R14.AC1`, `R16.AC3`, `R18.AC1`: edge-case regressions preserved from 0.6.0 (upgrading 10-field `first` and 16-field `hierarchy` cursor entries; multi-line `$B=$PWD` and here-doc dispatches; full CLI error text table; `cmodel` set on held Claude response's first line; worktree root `SKILL.md` and invalid skill name `x/y z` rejected). State: **accepted**.

No proposed change was rejected. No criterion is unverifiable.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `DiscoverFolders`, `DiscoverFiles` (`discover.go`), disabled early exit in X's `ExportPass`; `TestSessions_R1_AC*` |
| `R2` | `Reader` (`reader.go`), `ParseISOSeconds`/`ParseMSSeconds` (`state.go`), held Claude responses, `gen_ai.chat`/`agent.compaction`/agent attrs, `ModelFailure`; `TestSessions_R2_AC*` |
| `R3` | `PendingCall` (`state.go`), `emitCall` (`reader.go`); `TestSessions_R3_AC*` |
| `R4` | `ReadItems` from `board/events.jsonl` (`state.go`), `promptItem`/`choose`/`takeQueued` (`reader.go`); `TestSessions_R4_AC*` |
| `R5` | `telemetry.RoundSpanID`, turn `Links` (`reader.go`); `TestSessions_R5_AC*` |
| `R6` | `CaptureFull` gating, `Seek` rereads, X's `Cleaner` and caps (`reader.go`); `TestSessions_R6_AC*` |
| `R7` | `SourceCursor.Session`, `LoadState` (with `first`/`hierarchy` upgrade), `ReadSessionBatch`, checkpoints, deterministic IDs (`state.go`, `export.go`); `TestSessions_R7_AC*` |
| `R8` | `OpenTurn`, `widenTurn`, `completeTurn` (`reader.go`); `TestSessions_R8_AC*` |
| `R9` | `OpenSession`, `Stretch`, `HasEnded`, `ClosingPass`, `CloseSessions` (`reader.go`, `export.go`); `TestSessions_R9_AC*` |
| `R10` | `pass.WidenTree`, X's `ExportRoots` and `PlaceSpoolSpan`, tree timing invariants (`export.go`); `TestSessions_R10_AC*` |
| `R11` | `internal/cli/telemetry_sessions.go` + X's `factory telemetry export [--final]`, `Tree.Final` carry-over (former R11 AC5 retired, owned by `factory-close` R6 AC8); `TestSessions_R11_AC*` |
| `R12` | `scope` (`reader.go`) + X's `PlaceSpoolSpan`; `TestSessions_R12_AC*` |
| `R13` | `CommandTokens`, `DispatchRuns`, `sessionLinks`, `pass.KeepDispatches`, queued prompts (`commands.go`, `reader.go`); `TestSessions_R13_AC*` |
| `R14` | `ToolFailure` (`commands.go`), PEM-first redaction + 256-rune cut; `TestSessions_R14_AC*` |
| `R15` | `ModelFailure` (`commands.go`), inferred `gen_ai.response.model`; `TestSessions_R15_AC*` |
| `R16` | `CModel`, `compaction` (`reader.go`); `TestSessions_R16_AC*` |
| `R17` | `CommandTokens`, `SimpleCommands`, `Program`, `CommandKind` (`commands.go`); `TestSessions_R17_AC*` |
| `R18` | `CallSkills`, `SkillPromptName`, `turn.Skills`, `traces[key].Skills` (`commands.go`, `reader.go`); `TestSessions_R18_AC*` |
| `NFR1` | Go standard library only (`go.mod` zero `require`), `gofmt`, `go vet`, `GOOS=darwin go build`, `-race`, injected `Options.Now` (zero whole-second sleeps) |
| `NFR2` | Disabled check in X's `ExportPass` runs before any `Source`; `TestSessions_R1_AC7`, `R11.AC2` |
| `NFR3` | Strictly read-only `os.Open`; `TestSessions_R1_AC8` |
| `NFR4` | `Content` populated only in `full`, dispatches store only hash, failed results store fixed message in `metadata` and cleaned 256-rune line in `full`; `TestSessions_R6_AC*`, `R14.AC4`, `R14.AC6`, `R15.AC4`, `R17.AC1` |
| `NFR5` | Cursors and tree saved only after 2xx, deterministic IDs, `Stretch`, `RootsSent`, `Tree.Final`; `TestSessions_R7_AC*`, `R9.AC7`, `R10.AC8`, `R11.AC3`, `R11.AC6` |
| `NFR6` | Incremental reads from `SourceCursor.Offset`; `TestSessions_R7_AC1`, `R7.AC3`, `R2.AC13` |
| `NFR7` | Parent start/end derived from children, single `factory.item` root per item trace; `TestSessions_R8.AC4`, `R9.AC4`, `R10.AC5`, `R10.AC6`, `R10.AC9`, `R10.AC10` |
| `C1` | Merged `otel-core-and-exporter` (`a95ce86`); reuses `internal/telemetry` and `telemetrytest.Collector` without modifying X's files |
| `C2` | New `internal/telemetry/sessions` package + `internal/cli/telemetry_sessions.go`; exposes `DiscoverFolders`/`DiscoverFiles`/`ReadUsage` for `factory-costs` and hooks for `factory-metrics-and-lifecycle` |
| `C3` | `HOME` and `CLAUDE_CONFIG_DIR` only, shared with `bin/factory costs` (`factory-costs`) |
| `C4` | Scratch `t.TempDir()` `HOME`/`CLAUDE_CONFIG_DIR`, made-up JSONL lines, secret samples built from pieces |
| `C5` | `gofmt`, `go vet`, `go test -race`, `tests/lint.sh`; legacy Python and `tests/sessions.test.sh` untouched until item E; full `tests/run.sh` at integration |
| `C6` | No vendor, host, user path, LAN IP, private name, or committed binary |
| `C7` | Byte-for-byte collector parity with 0.6.0 (only `telemetry.sdk.language = go` from X) |
| `C8` | Docs/parity deferred to `otel-docs-and-integration-tests` (D); Python removal and `internal/closing/telemetry.go` switch deferred to E; `CHANGELOG.md` to R |

### Shared files

Queue integration order: `M -> X -> S -> L -> H -> C -> V -> D -> E -> R` (`A` already merged).

- **`internal/cli/`**: M (`command-registration`, merged first) and X (`otel-core-and-exporter`, merged into S at `a95ce86`) provide self-registering commands. S adds ONLY `internal/cli/telemetry_sessions.go` (blank-import wiring) and `internal/cli/telemetry_sessions_test.go`, touching zero files of M, X, L, H, C, or V.
- **`internal/telemetry/`**: created by X (merged before S). S adds subpackage `internal/telemetry/sessions/` and edits zero files of X. L (`factory-metrics-and-lifecycle`, merged after S) hooks into S via `sessions.RegisterPhaseResolver` and `sessions.RegisterResponseMetricsHook` without editing S's files; C (`factory-costs`, merged after S) imports `internal/telemetry/sessions` (`DiscoverFolders`, `DiscoverFiles`, `ReadUsage`) without editing S's files.
- **`scripts/telemetry*.py`, `scripts/session-costs.py`, `tests/sessions.test.sh`, `references/running.md`, `internal/closing/telemetry.go`, `CHANGELOG.md`**: untouched by S. D (`otel-docs-and-integration-tests`, after X, S, L, H) updates docs and adds the 0.6.0-Python-vs-Go parity proof; E (`telemetry-out`, after D) removes the 17 Python files and `tests/sessions.test.sh` and switches `internal/closing/telemetry.go`; R (`release-0-7-0`, last) writes `0.7.0` and `CHANGELOG.md`.
