---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-13T16:46:42Z
last_modified: 2026-12-13T16:46:42Z
approved_fingerprint: sha256:ca804e6a85b910028b37cbaacbc66ddd8c74f03a589f13310952692ee2f190dc
source_requirements_approved_at: 2026-12-13T15:15:55Z
source_requirements_fingerprint: sha256:b560b50508091d66a36366b68d57849fbc68ee28bed6ff341656f0681959694c
---

# Feature Design

## Architecture

<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-13 -->

`review-rework` implements the strictly read-only, offline `bin/factory rework` command using only the Go standard library (`go.mod` stays at `go 1.22` with zero `require`). It builds on the exported read-only attributed-session loader and breakdown helpers of `internal/costs` (`factory-costs`, backed by `factory-metrics-and-lifecycle` R21 in `internal/telemetry/sessions/attribution.go` and R13 in `internal/telemetry/lifecycle`), folds ordered step-interval history directly from `board/events.jsonl` via `internal/board` (`board.DecodeLine`, `board.Fold`, `board.Apply`), and registers itself in its own command file through `command-registration` (`internal/cli`).

**Zero file overlap and no upstream contract changes (`C1`, `C6`)**: `review-rework` adds only `.walden/specs/review-rework/*`, `internal/rework/*`, and `internal/cli/rework*.go`. It requires zero edits to `internal/costs/*`, `internal/cli/costs*.go` (owned by C), `internal/telemetry/*` (owned by A), `internal/tools/*`, `internal/cli/tools*.go` (owned by T), `.agents/skills/verify-factory/*` (owned by V), `internal/board/*`, `SKILL.md`, `README.md`, `references/`, templates, roles, or `CHANGELOG.md`. Dependency and merge order: `V -> A -> C -> R` (`cost-breakdown @ a3aad52` carrying `cost-attribution @ b6d18c3` and `verify-factory @ c8fdd55` merged into `review-rework` at `30ab8ce`).

### Package layout

| File | Responsibility |
| --- | --- |
| `internal/rework/history.go` | *(new)* Rework `Category` enum (7 disjoint categories), `StepInterval`, `History`, resilient read-only `ReadHistory(factoryDir)` / pure `FoldHistory(raw)` folding `board/events.jsonl` from `seq 1` via `board.DecodeLine`/`board.Apply`, `(*History).Intervals(item)`, and `(*History).Classify(item, agent, at)` |
| `internal/rework/report.go` | *(new)* `Options` (alias of `costs.Options`), `CostCell`, `CategoryRow`, `ItemRow`, `Report`, `Read(opts)` calling `costs.ReadAttributed(opts)` and `ReadHistory(input.AbsTarget)`, pure `Build(input, history)` computing two-way reconciled category and item tables, and `Format(w, rep)` rendering Markdown tables, `Coverage:`, absent-context note, optional missing-cost paragraph, and token-unit footer |
| `internal/rework/history_test.go` | *(new)* Unit and file-backed tests covering `R1.AC4`, `R2.AC1`–`R2.AC8` (step intervals, round 0 vs code review vs pre-review `fixes`, follow-up review across reassignment, clean delta, holder/boundary/timestamp matching, round isolation, and corrupt/cut `board/events.jsonl`) |
| `internal/rework/report_test.go` | *(new)* Unit and file-backed tests covering `R1.AC1`–`R1.AC5`, `R3.AC1`–`R3.AC6`, `R4.AC1`–`R4.AC4` (pi per-response attribution, Claude Code session-level attribution, multi-category single-item `Mixed`, unknown cost `?`/`+` vs `0.00`, absent/unreadable `board/events.jsonl` and `team.tsv`, two-way reconciliation, sorting parity with `factory costs --by item`, token-unit threshold, coverage, and footer) |
| `internal/cli/rework.go` | *(new)* Self-registering `rework` command (`init()` calling `register(...)`, `Order: 0`, `Roles: []string{anyone}`, flags `--since`, `--cwd`, `--pi-sessions`, `--claude-projects`, inherited `--factory`); parses `--since` via `costs.ParseSince` in `c.zone()`, rejects invalid/empty flags and positional args with exit 2, and delegates to `rework.Read`/`rework.Format` |
| `internal/cli/rework_test.go` | *(new)* CLI tests via `cli.Main` and end-to-end proof `TestRework_E2E_VerifyFactory` driving `.agents/skills/verify-factory/scripts/verify-factory.sh` offline on synthetic sessions and `board/events.jsonl`, verifying exact reconciliation with `bin/factory costs --by item` and `bin/factory costs`, zero Herdr/network calls, and immutable `state/telemetry/cursors.json` |

### Data flow

```
cli.Main("rework", ...)
  │  validates flags (--since, --cwd, --pi-sessions, --claude-projects, --factory)
  │  resolves zone = Env.Zone (nil -> view.MachineZone()); never calls caller(), Herdr, or round.Open()
  │
  └─ rework.Read(costs.Options{TargetDir, PiSessionsDir, ClaudeProjectsDir, Since, LookupEnv})
       ├─ costs.ReadAttributed(opts)                              (owned by C -> A's sessions.ReadAttributed)
       │    ├─ ResolvePaths(TargetDir)                            -> AbsTarget, RealTarget
       │    ├─ inspectContextFile(board/events.jsonl & team.tsv)  -> ContextStatus (ok/absent/empty/unreadable)
       │    ├─ sessions.ReadAttributed(AbsTarget, RealTarget, {Discover, Since, IncludeSubagents: true,
       │    │                                                  PhaseAt: lifecycle.PhaseResolver(AbsTarget)})
       │    └─ ComputeCoverage(Sessions)                          -> Coverage (costed / open / before-since)
       │    (strictly read-only; never reads, locks, creates, or advances state/telemetry/cursors.json)
       │
       ├─ rework.ReadHistory(input.AbsTarget)                     (owned by R -> internal/board)
       │    └─ os.ReadFile(board/events.jsonl) -> FoldHistory from seq 1 (independent of --since)
       │         via board.DecodeLine + board.Apply (skipping corrupt/invalid lines & trailing cut bytes)
       │         -> per-item ordered []StepInterval (Item, Step, Holder, Category, Start, End, EndExclusive)
       │
       ├─ rework.Build(input, history)                            (pure two-way aggregation)
       │    ├─ pi: per counted response -> (itemBucket, category) + native Cost
       │    ├─ claude: itemBucket from s.ItemAttr; category from distinct main-file (!Subagent) response
       │    │          categories (1 -> that cat; >=2 -> (mixed); 0 -> (round)); volume + Cost/Unknown together
       │    └─ sorts Items via costs.SortBreakdownRows (exact parity with factory costs --by item)
       │
       └─ rework.Format(Stdout, rep)                              (Markdown renderer)
            ├─ ## By category (4 fixed workflow rows + non-empty (round)/(unclassified)/(mixed) + Total)
            ├─ ## By item (sorted item rows + non-empty (round)/(mixed) + Total)
            ├─ Coverage: via costs.FormatCoverageLine
            ├─ optional Note: when Context.Events != "" && != FileOK (never on team.tsv)
            ├─ optional missing-cost paragraph via costs.FormatMissingCostNote (when UnknownSessions > 0)
            └─ token-unit & list-price footer via costs.FormatTokenFooter
```

### Field ownership contract

`review-rework` reads session usage and attribution through `costs.ReadAttributed` (backed by A's `sessions.ReadAttributed`) and reads step intervals directly from `board/events.jsonl` via `internal/board`. No field has two competing parsers:

| Field / Concept | Single Authoritative Owner | Exact Rule Used by `internal/rework` |
| --- | --- | --- |
| `input.AbsTarget`, `input.RealTarget` | `costs.ResolvePaths` (`internal/costs/costs.go`) | Locates `filepath.Join(input.AbsTarget, "board", "events.jsonl")` for `ReadHistory`. |
| `input.SearchedFolders`, `*costs.ErrNoSessions` | `sessions.DiscoverFolders` (`discover.go`) via `costs.ReadAttributed` | Returned directly when zero included sessions exist (`R1.AC3`). |
| `input.Context.Events` | `costs.inspectContextFile` (`internal/costs/breakdown.go`) | Drives the absent/empty/unreadable `board/events.jsonl` note (`R3.AC5`). `input.Context.Team` is ignored (`R3.AC6`). |
| `input.Coverage` | `costs.ComputeCoverage` (`internal/costs/breakdown.go`) | Drives `Coverage:` and the missing-cost paragraph (`R4.AC4`) via `costs.FormatCoverageLine` and `costs.FormatMissingCostNote`. |
| `s.Kind`, `s.Agent` | `discover.go` / `reader.go` (`sessions.ReadAttributed`) | `"pi"` vs `"claude"`; raw recorded agent name (`""` when unnamed; sub-agent `agentName` ignored). Exact equality `s.Agent != "" && s.Agent == iv.Holder` gates step-interval matching (`R2.AC6`, `R2.AC7`). |
| `s.Cost`, `s.HasCostState` | `discover.go` + `factory-metrics-and-lifecycle` R21 AC5 (`sessions.ReadAttributed`) | Claude Code session total (`nil` when unknown: open without `cost-state`, untimestamped under `--since`, or `Started < Since`). Never fabricated per response (`agent-session-tracing` R2 AC6). |
| `s.ItemAttr` | `reader.go` (`R4`) via `ClassifyDimension` (`sessions.ReadAttributed`) | Sole owner of each Claude Code session's `## By item` bucket (`BucketNamed`, `(round)`, or `(mixed)`), guaranteeing identical item-row totals with `factory costs --by item` (`R3.AC2`, `R3.AC3`, `R4.AC2`). |
| `resp.Item` | `reader.go` (`agent-session-tracing` R4) via `sessions.ReadAttributed` | Sole owner of per-response item attribution (`""` for pure round work or absent `board/events.jsonl`, `R2.AC8`, `R3.AC5`). `rework` never re-parses prompts or worktree paths. |
| `resp.Timestamp` | `discover.go` (`parseUsageTime`) via `sessions.ReadAttributed` | Sole timestamp used by `History.Classify` against `StepInterval` boundaries (`R2.AC6`, `R2.AC7`). `rework` deliberately uses `resp.Timestamp` (the response's own timestamp, `nil` when missing or invalid) rather than `resp.StartNano` (owned by `reader.go` solely for `opts.PhaseAt`, which falls back to an earlier line's `lastTime` and would misclassify an untimestamped response or a response after an earlier prompt). |
| `resp.Subagent` | `discover.go` via `sessions.ReadAttributed` | Main-file (`!resp.Subagent`) counted responses determine Claude Code's rework category (matching `s.ItemAttr` scope); all counted responses (main + folded sub-agents) sum into `Responses`, `Tools`, and token columns. |
| `resp.Tools`, `Output`, `CacheWrite`, `CacheRead`, `Input`, pi `resp.Cost` | `discover.go` via `sessions.ReadAttributed` | Summed directly without modification (`R3.AC1`, `R4.AC1`, `NFR4`), guaranteeing exact volume and cost reconciliation with `factory costs`. |
| `StepInterval` (`Item`, `Step`, `Holder`, `Category`, `Start`, `End`, `EndExclusive`) | `internal/rework/history.go` via `board.DecodeLine` + `board.Apply` | Folded from `seq 1` of `board/events.jsonl` (ignoring `Item.Phase` alone and independent of `--since`, `R1.AC5`, `R2.AC1`–`R2.AC5`). |

### Step-interval history and classification (`internal/rework/history.go`, `R1.AC4`, `R1.AC5`, `R2`)

```go
type Category string

const (
	CatFirstPass       Category = "first pass"
	CatFixesRound0     Category = "fixes (round 0)"
	CatFixesCodeReview Category = "fixes (code review)"
	CatFollowUpReview  Category = "follow-up review"
	CatRound           Category = "(round)"
	CatUnclassified    Category = "(unclassified)"
	CatMixed           Category = "(mixed)"
)

type StepInterval struct {
	Item         string
	Step         string
	Holder       string // item.assigned data.to (exact agent name)
	Category     Category
	Start        time.Time
	End          *time.Time // nil when still open at EOF of board/events.jsonl
	EndExclusive bool       // true on superseding item.assigned ([Start, End)); false on step.done/review.round/item.dropped ([Start, End])
}

type History struct {
	intervals map[string][]StepInterval // per item ID, in chronological board/events.jsonl order
}

func ReadHistory(factoryDir string) *History
func FoldHistory(raw []byte) *History
func (h *History) Intervals(item string) []StepInterval
func (h *History) Classify(item, agent string, at *time.Time) Category
```

- **Resilient read-only scan (`R1.AC4`, `R1.AC5`, `R3.AC5`)**: `ReadHistory` reads `filepath.Join(factoryDir, "board", "events.jsonl")` strictly read-only via `os.ReadFile` (never acquiring `state/events.lock`, never writing files, never reading Markdown boards). On any read error or empty bytes it returns an empty `&History{}`. `FoldHistory` splits `raw` into complete `\n`-terminated lines (ignoring any trailing non-`\n`-terminated cut bytes), decodes each line with `board.DecodeLine`, and validates/applies sequentially through `board.Fold(nil)` / `board.Apply(st, e)`. To tolerate both in-place corrupt lines (sequence gaps) and inserted invalid lines while preserving `board.Apply` validation, it saves `prevSeq := st.LastSeq`, advances `st.LastSeq = e.Seq - 1` whenever `e.Seq > st.LastSeq`, and restores `st.LastSeq = prevSeq` on any `board.Apply` error before skipping that line (matching `internal/telemetry/lifecycle/events.go#readAndApplyEvents`). Folding always starts from `seq 1`, independent of `--since` (`R1.AC5`). Note on upstream boundary: `costs.ReadAttributed` resolves known item IDs via `sessions.ReadItems` (`round.Folder.ReadLog` in `internal/round/round.go`), which follows `event-log`'s in-place corruption model (setting `state.LastSeq = int64(lineIndex)`, so item discovery survives in-place corrupt lines that preserve `seq == lineNumber`, whereas an extra inserted corrupt line shifts line numbers and causes `ReadItems` to skip later `item.added` events). Because `review-rework` does not edit `internal/round/` or `internal/telemetry/` (`C1`, `C6`), `FoldHistory` itself tolerates both in-place and inserted corrupt lines while end-to-end `rework.Read` preserves item attribution across in-place corrupt lines (`seq == lineNumber`) plus trailing cut bytes.
- **Per-item state machine (`R2.AC1`–`R2.AC5`)**: events with `e.Item == nil` (including round steps `integration`, `test`, `verify`, and integration reviews) produce zero item intervals (`R2.AC8`). For each item ID, `FoldHistory` tracks `openIdx int` (`-1` when no step is open), `hasLastReviewRound bool`, `lastReviewRound int`, and `pendingFollowUpReview bool`, parsing `e.At` with `time.Parse(time.RFC3339Nano, e.At)` (UTC) and decoding `e.Data` with `json.NewDecoder` + `UseNumber()`:
  1. **`item.assigned`**:
     - If `openIdx >= 0`, closes the prior open interval half-open before the superseding assignment: `End = &at`, `EndExclusive = true` (`[Start, at)`).
     - Reads `step := data["step"]` and `holder := data["to"]`, then classifies the new interval:
       - Forward steps (`preparation`, `reproduction`, `requirements`, `design`, `tasks`, `spec`, `implementation`): `Category = CatFirstPass`, `pendingFollowUpReview = false` (`R2.AC5`).
       - Review steps (`round0`, `review`, `delta`): `Category = CatFollowUpReview` if `pendingFollowUpReview` (`R2.AC3`), else `Category = CatFirstPass` (`R2.AC4`). Does NOT clear `pendingFollowUpReview`, so pausing and reassigning a follow-up review to another reviewer before a closing `review.round` keeps every reassignment interval in `follow-up review`.
       - `fixes`: if `!hasLastReviewRound` -> `Category = CatUnclassified` (leaves `pendingFollowUpReview` unchanged); if `lastReviewRound == 0` -> `Category = CatFixesRound0` and `pendingFollowUpReview = true`; if `lastReviewRound >= 1` -> `Category = CatFixesCodeReview` and `pendingFollowUpReview = true` (`R2.AC2`).
     - Appends `StepInterval{Item: itemID, Step: step, Holder: holder, Category: cat, Start: at}` with `openIdx = len(list) - 1`.
  2. **`step.done`**: closes `openIdx` inclusively (`End = &at`, `EndExclusive = false`, `openIdx = -1`, `R2.AC1`).
  3. **`step.paused`, `step.blocked`**: leaves `openIdx` open (matching `internal/board/apply.go` and `R2.AC1`, `R2.AC3`).
  4. **`review.round`**: closes `openIdx` inclusively (`End = &at`, `EndExclusive = false`, `openIdx = -1`), sets `hasLastReviewRound = true`, `lastReviewRound = int(round)`, and clears `pendingFollowUpReview = false` (`R2.AC2`, `R2.AC3`, `R2.AC4`).
  5. **`item.dropped`**: closes `openIdx` inclusively (`End = &at`, `EndExclusive = false`, `openIdx = -1`) and clears `pendingFollowUpReview = false` (`R2.AC1`).
- **Holder-plus-boundary matching (`History.Classify`, `R2.AC6`–`R2.AC8`)**:
  - `item == ""` -> `CatRound` (never matched to any item step interval by wall-clock time, `R2.AC8`).
  - `agent == ""` or `at == nil` or `h == nil` -> `CatUnclassified` (`R2.AC7`).
  - Scans `h.intervals[item]` in chronological `seq` order for the first interval where `iv.Holder == agent` AND `iv.Contains(*at)`:
    - `!at.Before(iv.Start)` AND (`iv.End == nil` OR (`iv.EndExclusive && at.Before(*iv.End)`) OR (`!iv.EndExclusive && !at.After(*iv.End)`)).
  - Returns `iv.Category` on match (`R2.AC6`); otherwise returns `CatUnclassified` (`R2.AC7`). Gaps between a closed step (`step.done`/`review.round`) and the next `item.assigned` fall outside every interval and yield `(unclassified)`.

### Two-way aggregation and Markdown formatting (`internal/rework/report.go`, `R3`, `R4`)

```go
type Options = costs.Options

type CostCell struct {
	HasKnownCost    bool
	Cost            float64
	UnknownSessions int
}

type CategoryRow struct {
	Category        Category
	Responses       int
	Tools           int
	Output          int64
	CacheWrite      int64
	CacheRead       int64
	Input           int64
	HasKnownCost    bool
	Cost            float64
	UnknownSessions int
}

type ItemRow struct {
	Label           string
	Kind            costs.BucketKind
	Output          int64 // tie-breaking key matching factory costs --by item
	Categories      map[Category]CostCell
	HasKnownCost    bool
	Cost            float64
	UnknownSessions int
}

type Report struct {
	Categories      []CategoryRow // 4 fixed workflow rows + non-empty (round), (unclassified), (mixed)
	CategoryTotal   CategoryRow   // Category: "Total"
	Items           []ItemRow     // sorted identically to factory costs --by item
	ItemTotal       ItemRow       // Label: "Total"
	Coverage        costs.Coverage
	Context         costs.ContextStatus
	SearchedFolders []string
}

func Read(opts Options) (*Report, error)
func Build(input *costs.AttributedInput, history *History) *Report
func Format(w io.Writer, rep *Report) error
```

- **`Read(opts)` (`R1.AC1`–`R1.AC5`)**: calls `input, err := costs.ReadAttributed(opts)` (propagating `*costs.ErrNoSessions` unchanged on zero included sessions), folds `history := ReadHistory(input.AbsTarget)` from `seq 1`, and returns `Build(input, history), nil`.
- **`Build(input, history)` (`R3.AC1`–`R3.AC4`, `R4.AC1`–`R4.AC2`)**:
  - **pi sessions (`s.Kind == "pi"`)**: for each counted `resp` in `s.Responses`, resolves item bucket (`BucketNamed{resp.Item}` or `BucketUnattributed{"(round)"}`), resolves `cat := history.Classify(resp.Item, s.Agent, resp.Timestamp)`, reads native cost (`*resp.Cost`, defaulting to `0.0` if nil, `HasKnownCost = true`, `UnknownSessions = 0`), and accumulates `Responses`, `Tools`, tokens, and cost simultaneously into `catRows[cat]`, `catTotal`, `itemRows[itemKey]` (both `Categories[cat]` and row total), and `itemTotal` (both `Categories[cat]` and table total).
  - **Claude Code sessions (`s.Kind == "claude"`)**:
    - Resolves `itemKey` from A's `s.ItemAttr` (`AttributionValue` -> `BucketNamed{Value}`, `AttributionNone` -> `BucketUnattributed{"(round)"}`, `AttributionMixed` -> `BucketMixed{"(mixed)"}`), identical to `factory costs --by item`.
    - Computes the session's single rework category across main-file (`!resp.Subagent`) counted responses by collecting distinct `history.Classify(resp.Item, s.Agent, resp.Timestamp)` values: `0` distinct (e.g., sub-agent-only window where `s.ItemAttr` is `AttributionNone`) -> `CatRound`; `1` distinct -> that category; `2+` distinct (e.g., `first pass` and `fixes (code review)` on item `X`, or `first pass` and `fixes (code review)` across `X` and `Y`) -> `CatMixed` (`R3.AC2`, `R3.AC3`).
    - Sums `Responses = len(s.Responses)`, `Tools`, `Output`, `CacheWrite`, `CacheRead`, `Input` across all counted responses (main + folded sub-agents) and pairs them with the session's cost (`HasKnownCost = true, Cost = *s.Cost` when `s.Cost != nil`; `HasKnownCost = false, UnknownSessions = 1` when `s.Cost == nil`, never `0.00`, `R3.AC4`).
    - Accumulates volume + cost/unknown together into `catRows[cat]`, `catTotal`, `itemRows[itemKey]` (`Categories[cat]`, `Output`, and row total), and `itemTotal` (`Categories[cat]`, `Output`, and table total).
  - **Two-way reconciliation guarantee (`R4.AC1`, `R4.AC2`, `NFR4`)**: every counted pi response and every included Claude Code session lands in exactly one `(itemKey, cat)` cell of the 2D grid. Therefore:
    1. Every row of `## By item` reconciles horizontally: summing its 7 category cells yields its `Known cost (est.)` and `Unknown sessions` (never adding a rework subset on top of an item's total).
    2. Every category column of `## By item` reconciles vertically to `ItemTotal.Categories[cat]` AND equals the corresponding `CategoryRow` of `## By category`.
    3. Every row of `## By item` has identical `Label`, `Kind`, `Output`, `UnknownSessions`, `HasKnownCost`, and `Cost` to `factory costs --by item`, and `CategoryTotal` reconciles identically with `factory costs`.
  - **Row selection and deterministic ordering (`R4.AC1`, `R4.AC2`, `NFR4`)**:
    - `rep.Categories` emits `first pass`, `fixes (round 0)`, `fixes (code review)`, `follow-up review` in that fixed order, followed by each of `(round)`, `(unclassified)`, `(mixed)` that is non-empty (`Responses > 0 || UnknownSessions > 0 || HasKnownCost`).
    - `rep.Items` projects each `ItemRow` to `costs.BreakdownRow{Label, Kind, Output, HasKnownCost, Cost, UnknownSessions}` and calls `costs.SortBreakdownRows` directly, inheriting C's transitive quantized strict weak ordering (`BucketNamed` -> `BucketUnattributed` -> `BucketMixed`; within `BucketNamed`: `HasKnownCost == true` before `false`, descending `math.Round(normalizeZero(cost)*1e9)`, descending `Output`, ascending `Label`).
- **`Format(w, rep)` (`R3.AC3`–`R3.AC6`, `R4.AC1`–`R4.AC4`)**:
  - Uses `_, formatTokens, footer := costs.FormatTokenFooter(rep.CategoryTotal.Output)` (`%.2fM` / `"millions"` when `>= 1_000_000`, else `%.1fK` / `"thousands"`).
  - Cost-cell helper `formatCellCost(cell CostCell)`: when `cell.UnknownSessions == 0 && !cell.HasKnownCost` (a zero-activity fixed workflow row or empty category cell in `## By item`), passes `costs.FormatBreakdownCost(true, 0, 0)` -> `"0.00"` (matching `R3.AC3` and `R4.AC3`); otherwise calls `costs.FormatBreakdownCost(cell.HasKnownCost, cell.Cost, cell.UnknownSessions)` (`"%.2f"`, `"%.2f +"`, or `"?"`, never `"0.00"` for unknown sessions).
  - Writes `## By category` (9 columns: `Category`, `Responses`, `Tool calls`, `Output`, `Cache written`, `Cache read`, `Input`, `Unknown sessions`, `Known cost (est.)`) and `## By item` (10 columns: `Item`, `First pass`, `Fixes (round 0)`, `Fixes (code review)`, `Follow-up review`, `Round`, `Unclassified`, `Mixed`, `Unknown sessions`, `Known cost (est.)`), each formatted with single-space-collapsed Markdown pipe lines.
  - Writes `\n` + `costs.FormatCoverageLine(rep.Coverage)` + `\n`.
  - When `rep.Context.Events != "" && rep.Context.Events != costs.FileOK`, writes `\nNote: board/events.jsonl is <status>; item and rework step attribution are unavailable (shown under (round)).\n` (`R3.AC5`). Never emits a note or error for `rep.Context.Team` (`R3.AC6`).
  - When `rep.Coverage.UnknownSessions > 0`, writes `\n` + `costs.FormatMissingCostNote(rep.Coverage.UnknownSessions)` + `\n` (omitted when `0`, `R4.AC4`).
  - Ends with `\n` + `footer` + `\n` (`R4.AC4`).

### CLI registration and flags (`internal/cli/rework.go`, `R1.AC5`, `R1.AC6`, `R5`)

`internal/cli/rework.go` self-registers one command in `init()` via `register(...)` with `Order: 0` (placing `rework` after 0.6.0 ordered commands in `factory --help` and before `help` in `factory help <role>`, sorted alphabetically among post-0.6.0 commands, leaving all 43 0.6.0 command help outputs untouched):
- `Path`: `[]string{"rework"}`
- `Usage`: ``rework [--since "YYYY-MM-DD HH:MM"] [--cwd <dir>] [--pi-sessions <dir>] [--claude-projects <dir>] [--factory <folder>]``
- `Help`: `"Print round work split into first pass, review fixes, and follow-up review as Markdown."`
- `Roles`: `[]string{anyone}` (admits all six roles: `orchestrator`, `spec`, `implementer`, `reviewer`, `tester`, `assistant`, `R5.AC4`, `R5.AC5`)
- `Example`: `"factory rework"`
- `Args`: `[2]int{0, 0}` (any positional argument exits 2 with usage on stderr, `R5.AC3`)
- `Flags`: registers string flags `--since`, `--cwd`, `--pi-sessions`, `--claude-projects` (`--factory` is inherited from `cli.Main`, `R5.AC1`, `R5.AC2`)
- `Run` (`runRework`):
  - Never calls `c.caller`, `c.Env.Herdr`, `c.Env.Walden`, `c.log`, or `round.Open` (`R1.AC2`, `R5.AC2`, `R5.AC5`).
  - Resolves `zone := c.zone()` (`Env.Zone` else `view.MachineZone()`).
  - Checks `c.given("since")` -> `costs.ParseSince(c.option("since"), zone)` -> `Wrong("%v", err)` on invalid or empty `--since` (`R1.AC5`, `R1.AC6`).
  - Rejects explicitly empty `--cwd`, `--pi-sessions`, or `--claude-projects` with `Wrong("--%s must not be empty", name)` (`R5.AC3`).
  - Sets `targetDir := c.Factory` (overridden by `--cwd` when given, `R5.AC1`).
  - Calls `rework.Read(costs.Options{...})` -> `Refuse("factory rework: %v", err)` on error (exit 1, empty stdout, stderr listing searched folders on `*costs.ErrNoSessions`, `R1.AC3`), then `rework.Format(c.Env.Stdout, rep)` -> exit 0, empty stderr (`R4.AC1`).

## Options Considered

1. **Chosen: standalone read-only command `factory rework` in `internal/rework/*` + `internal/cli/rework.go` over adding a flag or dimension to `internal/costs/*` and `internal/cli/costs.go`.** Keeps file ownership completely disjoint from item C (`factory-costs`, `C1`, `C6`), mirrors sibling read-only reporting commands (`factory costs`, `factory tools`, `factory metrics`), and gives rework its own two-table layout (`## By category` + `## By item`) without crowding `factory costs --by`.
2. **Chosen: build on `costs.ReadAttributed`, `costs.SortBreakdownRows`, `costs.FormatBreakdownCost`, `costs.FormatCoverageLine`, `costs.FormatMissingCostNote`, and `costs.FormatTokenFooter` over duplicating session discovery, attribution, coverage, or formatting in `internal/rework`.** Guarantees exact reconciliation with `factory costs --by item` and default `factory costs` (`R4.AC1`, `R4.AC2`, `NFR4`) with zero edits to `internal/costs/*` or `internal/telemetry/*`.
3. **Chosen: fold `board/events.jsonl` directly via `board.DecodeLine`/`board.Apply` into ordered `StepInterval`s over reading `Item.Phase` (`PhaseTimeline`) or Markdown boards.** `internal/board/apply.go#enter` collapses `fixes` into `spec` or `implementation`, so `Item.Phase` alone cannot separate `fixes` from authoring/implementation or follow-up reviews from initial reviews and clean deltas (`R2.AC1`–`R2.AC5`).
4. **Chosen: match responses to step intervals using `resp.Timestamp` (owned by `discover.go`) plus `resp.Item` (owned by `reader.go`) plus exact `s.Agent == iv.Holder` over matching by wall-clock time alone or using `resp.StartNano`.** Matching by time alone pulls in unrelated orchestrator, tester, or wrong-holder activity (`R2.AC7`, `R2.AC8`). Using `resp.Timestamp` ensures untimestamped responses (`resp.Timestamp == nil`) classify as `(unclassified)` rather than inheriting an earlier line's `lastTime` from `resp.StartNano`, and ensures a response emitted inside `fixes` is not shifted back into an earlier step by an old prior line.
5. **Chosen: attribute pi per response and Claude Code per session (keeping volume, cost, and unknown count together in the session's single item and category buckets, using `(mixed)` for multi-category sessions) over splitting Claude Code responses across categories or fabricating per-response prices.** Preserves `agent-session-tracing` R2 AC6 (zero fabricated Claude Code prices), ensures every row's volume and cost describe the same work, keeps `## By item` identical to `factory costs --by item`, and keeps a single-item multi-category Claude Code session on that item's `Mixed` cell rather than misattributing it to only `fixes` or `first pass` (`R3.AC2`, `R3.AC3`).

## Simplicity And Elegance Review

- Two focused production files in `internal/rework` (`history.go` for pure `FoldHistory`/`Classify`, `report.go` for pure `Build`/`Format` plus `Read`) and one thin CLI adapter `internal/cli/rework.go`, with zero edits to any other package or document.
- Every counted pi response and every included Claude Code session lands in one exact `(itemKey, category)` cell of a 2D matrix, making horizontal item reconciliation, vertical category reconciliation, and parity with `factory costs` structural invariants rather than post-hoc fixups.
- Zero global mutable state, zero locks, zero file writes, zero network calls, zero cursor reads/writes, and zero external processes anywhere in `internal/rework` or `internal/cli/rework.go`, keeping all unit tests `-race`-clean and parallelizable.
- Reusing `costs.SortBreakdownRows` directly guarantees identical strict weak ordering to `factory costs --by item` with zero duplicated sorting code.

## Failure Modes And Tradeoffs

- **Agent renamed, unnamed session, or out-of-window activity (`R2.AC7`)**: strict holder-plus-boundary matching (`s.Agent != "" && s.Agent == iv.Holder` and `resp.Timestamp` inside active interval) classifies mismatched, unnamed, untimestamped, or between-step responses as `(unclassified)` rather than guessing by wall-clock proximity. Accepted tradeoff (operator question 7): real work done outside an assigned step or under a renamed agent stays visibly accounted for in `(unclassified)` instead of silently inflating `fixes` or `first pass`.
- **Single-item Claude Code session spanning `first pass` and `fixes` (`R3.AC3`)**: without per-response Claude Code prices (`agent-session-tracing` R2 AC6), the session's total cannot be split between `first pass` and `fixes`; keeping it on the item's `Mixed` column and in `## By category`'s `(mixed)` row preserves exact item and round totals without fabricating prices or attributing the whole session to its last step.
- **Absent, empty, or unreadable `board/events.jsonl` (`R3.AC5`)**: `ReadAttributed` returns empty `Item` on all responses and `ReadHistory` returns an empty `History`, so all work lands cleanly under `(round)` with exact totals, coverage, and a factual `Note:` line; `factory rework` never guesses items or rework steps from prompt text or worktree paths.
- **Absent or unreadable `team.tsv` (`R3.AC6`)**: rework classification depends only on `board/events.jsonl` and recorded session agent names (`s.Agent`), never on `team.tsv`, so absent/unreadable `team.tsv` exits 0 with accurate rework classification and zero spurious notes.
- **Corrupt JSONL lines, trailing cut bytes, or unreadable session entries (`R1.AC4`, `NFR3`)**: unreadable session files/folders and corrupt session lines are skipped by `costs.ReadAttributed`; corrupt/invalid event lines and trailing non-`\n`-terminated cut bytes in `board/events.jsonl` are skipped by `FoldHistory` while preserving sequence-gap resilience, leaving `board/events.jsonl` untouched. Because `costs.ReadAttributed` resolves item IDs through `sessions.ReadItems` (`round.Folder.ReadLog`), which follows `event-log`'s in-place corruption model (`seq == lineNumber`), end-to-end `rework.Read` preserves item attribution across in-place corrupt lines and trailing cut bytes without editing `internal/round/` (`C1`, `C6`).
- **Root test runners (`R1.AC4`, `R3.AC5`, `R3.AC6`)**: because UID 0 bypasses `chmod 000`, unreadable-entry tests always include a directory in place of the file (`bad.jsonl/`, `board/events.jsonl/`, `team.tsv/`, failing `os.Open`/`os.ReadFile` with `EISDIR` for every UID) alongside non-root `0o000` checks guarded by `os.Geteuid() != 0`.
- **Same-millisecond `step.done` + next `item.assigned` boundary (`R2.AC1`, `R2.AC6`)**: superseding assignments without `step.done` close the prior interval half-open (`[Start, End)`), preventing overlap. If `step.done` closes interval 1 at `t` and a new `item.assigned` opens interval 2 at the exact same millisecond `t`, distinct holders disambiguate via `iv.Holder == agent`; for the same holder at identical millisecond `t`, chronological `seq` order deterministically matches interval 1 (the step whose response emitted `step.done` at `t`).
- **Pre-`--since` step openings and Claude Code cost eligibility (`R1.AC5`, `R3.AC4`)**: `ReadHistory` always folds `board/events.jsonl` from `seq 1` so a `fixes` step opened before `--since` still classifies post-`--since` responses accurately, while `costs.ReadAttributed` still excludes pre-`--since` responses and marks Claude Code sessions started before `--since` as unknown (`?` / `+`) on `Coverage:`.

## Verification Plan

All 29 acceptance criteria of `review-rework` are proven in offline, deterministic, `-race`-clean Go tests with zero `time.Sleep` and zero real sessions, remote endpoints, or Herdr calls:
- **`internal/rework/history_test.go`** *(new)*: tests named `TestRework_R1_AC4_*` and `TestRework_R2_AC1_*`..`TestRework_R2_AC8_*` proving `FoldHistory`, `ReadHistory`, `Intervals`, and `Classify` across ordered step boundaries (inclusive `step.done`/`review.round`/`item.dropped`, half-open superseding `item.assigned`, open-ended EOF, gaps between closed steps and next assignments), `fixes (round 0)` vs `fixes (code review)` vs pre-review `fixes` -> `(unclassified)`, `follow-up review` across pause and reassignment until closing `review.round` or forward step, initial reviews and clean `delta` -> `first pass`, forward steps clearing pending follow-up review, holder-plus-boundary matching vs wrong-holder/unnamed/out-of-window/missing-timestamp -> `(unclassified)`, pure round isolation -> `(round)`, and `FoldHistory` resilience to both in-place (`seq == lineNumber`) and inserted corrupt lines plus trailing cut bytes in `board/events.jsonl`.
- **`internal/rework/report_test.go`** *(new)*: tests named `TestRework_R1_AC1_*`..`TestRework_R1_AC5_*`, `TestRework_R3_AC1_*`..`TestRework_R3_AC6_*`, and `TestRework_R4_AC1_*`..`TestRework_R4_AC4_*` proving discovery/symlink/>200-char prefix/`~/` overrides via `costs.ReadAttributed`, end-to-end `rework.Read` resilience with unreadable session entries, corrupt session JSONL lines, and an in-place corrupt line (keeping `seq == lineNumber`) plus trailing cut bytes in `board/events.jsonl`, `--since` folding `board/events.jsonl` from `seq 1` with fixed injected time zones, pi per-response native cost attribution (`X` `0.25` + `0.05` = `0.30`, `Y` `0.20`), Claude Code session-level attribution (`1.25` mixed across `X`/`Y`, single-item multi-category `Mixed` `1.00`, zero fabricated per-response prices), unknown cost `?`/`+` vs `0.00` and zero-response exclusion, absent/empty/unreadable `board/events.jsonl` (`(round)` + `Note:`, no guessing from prompts or worktree paths), absent/unreadable `team.tsv` (exit 0, accurate classification), two-way horizontal/vertical reconciliation, deterministic item ordering matching `factory costs --by item`, `1,000,000` vs `999,999` token unit threshold, `Coverage:` split, missing-cost paragraph omission/inclusion, and footer formatting.
- **`internal/cli/rework_test.go`** *(new)*: tests named `TestRework_R1_AC2_*`, `TestRework_R1_AC3_*`, `TestRework_R1_AC5_*`, `TestRework_R1_AC6_*`, `TestRework_R5_AC1_*`..`TestRework_R5_AC5_*` via `cli.Main` and compiled-binary subprocesses (verifying `--factory`, `--cwd`, `--since` TZ independence by running fresh compiled-binary subprocesses via `exec.Command` with `Env.Zone == nil` under `TZ=UTC` vs `TZ=Asia/Tokyo` checked against `view.MachineZone()`, matching `internal/cli/costs_test.go#TestCosts_R4_AC7_MachineZoneAndTZIndependence`, alongside an in-process `Env.Zone` `Europe/Rome` vs `UTC` check, invalid/empty flags exit 2, empty stderr on success, `--help`/`-h` without reading session folders or `board/events.jsonl`, `anyone` access across agent pane / foreign pane / unset `HERDR_PANE_ID` via `t.Setenv("HERDR_PANE_ID", ...)` / `os.Unsetenv("HERDR_PANE_ID")` with zero Herdr calls, zero HTTP requests to a listening `telemetrytest.NewCollector`, immutable `state/telemetry/cursors.json`, and `TestCommandRegistration_060Contract` / `factory --help` / `factory help <role>` for all six roles), plus the end-to-end proof `TestRework_E2E_VerifyFactory`.
- **End-to-end CLI proof (`TestRework_E2E_VerifyFactory` in `internal/cli/rework_test.go`)**: drives the real compiled worktree binary offline through `.agents/skills/verify-factory/scripts/verify-factory.sh` (`launch`, `doctor`, `exec`, `cleanup`):
  1. Pre-creates fresh sibling `<scratch>` and `<evidence>` directories under `t.TempDir()`. Runs `verify-factory.sh launch --worktree <repoRoot> --scratch <scratch> --prefix vfr10` preserving host `GOCACHE`/`GOPATH` and `verify-factory.sh doctor --scratch <scratch>` asserting exit `0` and `doctor=OK`.
  2. Seeds valid synthetic `board/events.jsonl` directly in `<scratch>/round/board/events.jsonl` using the launched prefix's exact `team.tsv` agent names (`vfr10-implementer`, `vfr10-reviewer`, `vfr10-spec`, `vfr10-orchestrator`, without running `agents up`, verified with `verify-factory.sh exec --scratch <scratch> -- bin/factory log verify` exit `0`) covering:
     - Item `X`: `implementation` (`vfr10-implementer`) -> `step.done` -> `review` round 1 (`vfr10-reviewer`, finding `1.1`) -> `fixes` (`vfr10-implementer`, phase collapses to `implementation` in `internal/board/apply.go`) -> `step.done`;
     - Item `Y`: `implementation` (`vfr10-implementer`) -> `step.done` -> `review` round 1 (`vfr10-reviewer`, clean) -> clean `delta` (`vfr10-reviewer`, round 2 `delta: true`, 0 findings, no preceding `fixes`);
     - Item `Z`: `design` (`vfr10-spec`) -> `step.done` -> `round0` (`vfr10-reviewer`, round 0 finding `0.1`) -> `fixes` (`vfr10-spec`, phase collapses to `spec` in `internal/board/apply.go`) -> `step.done` -> follow-up `round0` (`vfr10-reviewer`, closing `0.1`).
     Seeds a pre-existing `<scratch>/round/state/telemetry/cursors.json` and snapshots bytes and mtimes across `<scratch>/round`, `board/events.jsonl`, `state/telemetry/cursors.json`, and all synthetic session files.
  3. Places synthetic sessions under `<scratch>/home/.pi/agent/sessions/<pi-encoded-round>/` and `<scratch>/claude/projects/<claude-encoded-round>/`:
     - pi (`vfr10-implementer`): `0.25` on `X` first `implementation`, `0.05` on `X` `fixes` (code review), `0.16` on `Y` `implementation`;
     - pi (`vfr10-reviewer`): `0.04` on `Y` clean `delta`, `0.02` on `Z` follow-up `round0`;
     - pi (`vfr10-spec`): `0.10` on `Z` `design`, `0.03` on `Z` `fixes` (round 0);
     - pi (`vfr10-orchestrator`): `0.04` with no item attribution chronologically before any `Item Z:` prompt (or in a separate session file) during `X`'s `fixes` window (pure round -> `(round)`, zero added to `X`), plus `0.01` attributed to `Z` during `Z`'s `fixes` window (wrong holder -> `(unclassified)`, placed after the pure-round response or in a separate session file because prompt-based item attribution is sticky across later responses in one session file);
     - closed mixed Claude Code session (`vfr10-implementer`): `1.25` across `X` (`implementation`) and `Y` (`implementation`).
  4. Runs offline `verify-factory.sh exec --scratch <scratch> -- bin/factory rework`, `bin/factory costs --by item`, and `bin/factory costs` (telemetry scrubbed/disabled, `HOME=<scratch>/home`, `CLAUDE_CONFIG_DIR=<scratch>/claude`), saving stdout/stderr to `<evidence>`. Asserts exit `0`, empty stderr, and exact reconciliation:
     - `## By item`: `X` (`First pass 0.25`, `Fixes (code review) 0.05`, `Known cost (est.) 0.30` — never `0.35`), `Y` (`First pass 0.20`, `Fixes 0.00`, `Follow-up review 0.00`, `Known cost (est.) 0.20`), `Z` (`First pass 0.10`, `Fixes (round 0) 0.03`, `Follow-up review 0.02`, `Unclassified 0.01`, `Known cost (est.) 0.16`), `(round)` (`Round 0.04`, `Known cost (est.) 0.04`), `(mixed)` (`First pass 1.25`, `Known cost (est.) 1.25`), `Total` (`1.95`);
     - `## By category`: `first pass 1.80`, `fixes (round 0) 0.03`, `fixes (code review) 0.05`, `follow-up review 0.02`, `(round) 0.04`, `(unclassified) 0.01`, `Total 1.95`;
     - Every item row's `Known cost (est.)` and `Unknown sessions` match `bin/factory costs --by item` verbatim, and `Total` matches `bin/factory costs` verbatim;
     - `state/telemetry/cursors.json`, `board/events.jsonl`, and all session files are byte- and mtime-identical, and `<scratch>/fake-herdr/calls.log` records zero Herdr calls from `rework`.
  5. Runs `verify-factory.sh cleanup --scratch <scratch> --evidence <evidence>` and asserts `<scratch>` is removed, zero processes survive, and `<evidence>` files are preserved.
- **Characterization check**: `review-rework` modifies zero existing Go symbols (all new files `internal/rework/{history,report}.go` and `internal/cli/rework.go`), so no extra characterization proofs are needed; existing `TestCommandRegistration_060Contract`, `TestCommands_R11_AC4_HelpWithExamples`, and `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` pin all existing registration and 0.6.0 contracts.
- **Repository gates**: `gofmt -l .` empty, `go vet ./...`, `go test -race ./internal/rework/... ./internal/cli/...`, `GOOS=darwin go build -o /dev/null ./cmd/factory`, zero `require` in `go.mod`, and `bash tests/lint.sh`. Full `tests/run.sh` runs once at integration (`C5`).

### Testability Matrix

Mode: **review of the drafted design**. Language and toolchain: **Go 1.22** (`go.mod`, toolchain Go 1.26, stdlib only). Footprint: `internal/rework/history.go` (new), `internal/rework/report.go` (new), `internal/cli/rework.go` (new), `internal/costs/costs.go` (`Options`, `ErrNoSessions`, `ParseSince`, existing, read-only), `internal/costs/breakdown.go` (`ReadAttributed`, `AttributedInput`, `FileStatus`, `ContextStatus`, `Coverage`, `BucketKind`, `BreakdownRow`, `SortBreakdownRows`, `FormatBreakdownCost`, `FormatCoverageLine`, `FormatMissingCostNote`, `FormatTokenFooter`, specified by C, read-only), `internal/telemetry/sessions/attribution.go` (`AttributedSession`, `AttributedResponse`, `DimensionAttribution`, `AttributionNone`/`AttributionValue`/`AttributionMixed`, specified by A, read-only), `internal/board/{line,apply,check,types}.go` (`DecodeLine`, `Fold`, `Apply`, `Event`, existing, read-only), `internal/view/zone.go#MachineZone` (existing, read-only), `internal/cli/{cli,commands,help,perm}.go` and `internal/cli/{register_test,help_test}.go` (existing, read-only), `.agents/skills/verify-factory/scripts/verify-factory.sh` (merged from V, read-only), `internal/herdr/herdrtest` and `internal/telemetry/telemetrytest` (existing test doubles).

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | scratch target with symlinked alias, >200-char Claude path containing `[` and `]`, pi & Claude files under `HOME`/`CLAUDE_CONFIG_DIR` beside another folder's files, and `--cwd`/`--pi-sessions`/`--claude-projects` with `~/` | `Report` and formatted stdout | only target folder's sessions reported; duplicate symlinked file counted once | example | inner loop | controllability (`HOME`/`CLAUDE_CONFIG_DIR`): closed by `costs.Options.LookupEnv` / `t.Setenv` |
| `R1.AC2` | `cli.Main("rework")` with `OTEL_EXPORTER_OTLP_ENDPOINT` pointing to `telemetrytest.NewCollector`, `&herdrtest.Fake{}`, pre-existing `state/telemetry/cursors.json` (and second run without `state/telemetry/`), pre/post recursive snapshot | file bytes & mtimes; `state/telemetry/` absence; collector requests; fake Herdr calls | all bytes/mtimes identical; absent `state/telemetry/` stays absent; 0 HTTP requests; 0 Herdr calls | example | inner loop | controllability/observability (network/Herdr/FS): closed by platform controls (`telemetrytest.Collector`, `herdrtest.Fake`, file snapshot) |
| `R1.AC3` | empty folders; zero-response session file; `--since` after every response | exit 1; stdout; stderr | empty stdout; stderr names `no session with a response` (`since then` with `--since`) and lists searched pi and Claude folders | example | inner loop | none |
| `R1.AC4` | `bad.jsonl/` dir (and `0o000` file when `os.Geteuid() != 0`), valid session with corrupt JSONL line, and `board/events.jsonl` with an in-place corrupt event line (`seq == lineNumber`) plus trailing cut bytes without `\n` (plus inserted corrupt line tested on `FoldHistory` directly) | exit 0; stdout | skips bad entries/lines/cut bytes; reports valid sessions and valid step intervals | example | inner loop | controllability (root `chmod 000`): closed by `bad.jsonl/` dir + non-root `0o000` |
| `R1.AC5` | `board/events.jsonl` opening `fixes` before `--since` after code review; pi response after `--since` + pre-`--since` response + Claude session started before `--since`; fresh compiled-binary subprocesses (`Env.Zone == nil`) with `TZ=UTC` vs `TZ=Asia/Tokyo`, plus in-process injected `Env.Zone` `Europe/Rome` vs `UTC` | stdout bytes; category & coverage counts | post-`--since` pi response classifies as `fixes (code review)`, pre-`--since` excluded, Claude marked unknown; subprocess `TZ=UTC` vs `TZ=Asia/Tokyo` runs are byte-identical and match `view.MachineZone()`; injected zone shifts cutoff | example | inner loop | controllability (time zone & Go `time.Local` `sync.Once`): closed by fresh compiled-binary subprocesses under `TZ=UTC` vs `TZ=Asia/Tokyo` (`Env.Zone == nil`, matching `costs_test.go`) plus `Env.Zone` / `costs.ParseSince` seam |
| `R1.AC6` | `cli.Main("rework", "--since", bad)` for `yesterday`, `2026-12-13`, `2026-02-30 10:00`, `""` | exit 2; stdout; stderr | empty stdout; stderr names `--since`, `YYYY-MM-DD HH:MM`, and `usage: factory rework` | example | inner loop | none |
| `R2.AC1` | `board/events.jsonl` with `implementation`, `step.done`, gap, `review`, `review.round`, `fixes`, superseding `item.assigned`, `item.dropped`, and an open step at EOF | `History.Intervals` | exact start, inclusive/half-open/open-ended end, step name, and holder; gap lies outside every interval | example | inner loop | none |
| `R2.AC2` | 3 items: `round0` (`round: 0`) -> `fixes`; `review` (`round: 1`) -> `fixes`; `fixes` with no prior `review.round` | `History.Intervals` `Category` | `fixes (round 0)`, `fixes (code review)`, and `(unclassified)` respectively | example | inner loop | none |
| `R2.AC3` | `round0` after round-0 `fixes`; `delta` and round-2 `review` after code-review `fixes`, including `step.paused` + reassignment to second reviewer before `review.round` | `History.Intervals` `Category` | all classify as `follow-up review` | example | inner loop | none |
| `R2.AC4` | initial `round0` on design, first `round0` on tasks after design approval, initial code `review`, and clean `delta` after clean review with no `fixes` | `History.Intervals` `Category` | all classify as `first pass` with zero `fixes` and zero `follow-up review` | example | inner loop | none |
| `R2.AC5` | `preparation`, `reproduction`, `requirements`, `design`, `tasks`, `spec`, `implementation` (including advancing from `fixes` directly into `implementation` then initial `review`) | `History.Intervals` `Category` | all 7 forward steps classify as `first pass` and clear pending follow-up review so subsequent `review` is `first pass` | example | inner loop | none |
| `R2.AC6` | item-attributed response on `X` by `impl1` with valid `resp.Timestamp` inside `[assigned, done]` of `X`'s `fixes` (code review) | `History.Classify` and `Report` | classifies as `fixes (code review)` | example | inner loop | none |
| `R2.AC7` | during `X`'s `fixes` assigned to `impl1`: response on `X` by `orchestrator`, unnamed session (`Agent == ""`), `impl1` after `step.done` in gap before next assign, and `impl1` with `Timestamp == nil` (even after timestamped prompt) | `History.Classify` and `Report` | all 4 classify as `(unclassified)` | example | inner loop | none |
| `R2.AC8` | orchestrator and tester responses with `Item == ""` during exact wall-clock window of `X`'s `fixes` | `History.Classify` and `Report` | classify as `(round)`; zero responses and zero cost added to `X` or `fixes (code review)` | example | inner loop | none |
| `R3.AC1` | pi session spending `0.25` on `X` `implementation`, `0.05` on `X` code-review `fixes`, and `0.20` on `Y` `implementation` | `Report` and formatted stdout | `X` `first pass` `0.25`, `X` `fixes (code review)` `0.05`, `X` total `0.30`; `Y` `first pass` `0.20`, `Y` total `0.20` | example | inner loop | none |
| `R3.AC2` | closed Claude session `1.25` across `X` & `Y` (both `first pass`) paired with `R3.AC1`; second fixture spanning `X` `first pass` & `Y` `fixes (code review)` | `## By category` and `## By item` | first: `(mixed)` `1.25` in `## By item`, `first pass` in `## By category`, `X` `0.30`, `Y` `0.20`, `Total` `1.75`; second: `(mixed)` in both tables; zero fabricated per-response Claude costs | example | inner loop | none |
| `R3.AC3` | closed single-item Claude session `1.00` on `X` across `implementation` and `fixes` | `## By item` row `X` and `## By category` | `X` `Mixed` `1.00`, `X` `Known cost (est.)` `1.00`, `X` `First pass` & `Fixes (code review)` `0.00`; `(mixed)` `1.00` in `## By category` | example | inner loop | none |
| `R3.AC4` | open Claude session during `X` `fixes` alone and paired with pi `0.05`; closed Claude started before `--since`; zero-cost pi (`0.00`); zero-response session | cost cells, `Unknown sessions`, `Coverage:` | `?` alone (never `0.00`), `0.05 +` paired; pre-`--since` `?` increments `started before --since`; pi `0.00` has `0` unknown; zero-response session absent | example | inner loop | none |
| `R3.AC5` | absent, empty, and unreadable (`board/events.jsonl/` dir + non-root `0o000`) `board/events.jsonl` on sessions with `Item X:` prompts and `wt/repo/core/a.go` paths | exit 0; stdout | all work under `(round)` with zero `fixes`/`follow-up review`; exact totals & coverage preserved; factual `Note:` printed | example | inner loop | controllability (root `chmod 000`): closed by `board/events.jsonl/` dir + non-root `0o000` |
| `R3.AC6` | absent and unreadable (`team.tsv/` dir + non-root `0o000`) `team.tsv` with valid `board/events.jsonl` | exit 0; stdout | classifies `fixes (round 0)`, `fixes (code review)`, and `follow-up review` accurately with no spurious `team.tsv` note | example | inner loop | controllability (root `chmod 000`): closed by `team.tsv/` dir + non-root `0o000` |
| `R4.AC1` | fixture with round 0 fix, code-review fix, clean delta, unclassified, round, and mixed Claude session (unit + `TestRework_E2E_VerifyFactory`) | `## By category` stdout & stderr | exact 9-column header, fixed workflow row order + non-empty special rows + `Total` matching sums & `factory costs`; empty stderr | example + end-to-end | inner loop + checkpoint (`verify-factory.sh`) | observability (real binary offline CLI reconciliation): closed by `TestRework_E2E_VerifyFactory` |
| `R4.AC2` | multi-item fixture with `X` (`0.25` + `0.05` = `0.30`), `Y`, `Z`, tie-breaking cost/output/label, unknown-only item, `(round)`, `(mixed)` (unit + `TestRework_E2E_VerifyFactory`) | `## By item` vs `## By category` vs `factory costs --by item` | exact 10-column header; deterministic sort; horizontal sums == row `Known cost (est.)` (never `0.35` on `X`); vertical sums == `Total` == `## By category`; item totals & unknown counts match `factory costs --by item` verbatim | example + end-to-end | inner loop + checkpoint (`verify-factory.sh`) | observability (real binary CLI reconciliation): closed by `TestRework_E2E_VerifyFactory` |
| `R4.AC3` | fixtures at `1,000,000` and `999,999` total output tokens; cells with costed-only, costed+unknown, and unknown-only | formatted token and cost cells | `%.2fM` at `1,000,000`, `%.1fK` at `999,999`; `%.2f`, `%.2f +`, and `?` | example | inner loop | none |
| `R4.AC4` | run with 1 open Claude + 1 pre-`--since` Claude session; second fully costed run | `Coverage:`, missing-cost paragraph, footer | exact `Coverage:` split; `+ 2 session(s) are not in the cost: ...` present then omitted; `Tokens in <millions|thousands>...` footer present in both | example | inner loop | none |
| `R5.AC1` | `cli.Main("rework", "--factory", otherDir)` from different `Exe` and working dir without `--cwd` | exit 0; stdout | reads sessions and `board/events.jsonl` for `otherDir` | example | inner loop | none |
| `R5.AC2` | `cli.Main("rework", "--help")` and `cli.Main("rework", "-h")` pointing at non-existent factory/session paths | exit 0; stdout; stderr | stdout starts with `usage: factory rework` listing all 5 flags; empty stderr; zero reads of session folders or `board/events.jsonl` | example | inner loop | none |
| `R5.AC3` | `cli.Main("rework", ...)` with `--json`, `--since`, `--cwd ""`, `--pi-sessions ""`, `--claude-projects ""`, `extra` | exit 2; stdout; stderr | empty stdout; stderr names problem and `usage: factory rework` | example | inner loop | none |
| `R5.AC4` | `factory --help`, `factory help <role>` for all 6 roles, `TestCommandRegistration_060Contract`, and `TestCommands_R11_AC4_HelpWithExamples` | stdout; test pass | `rework` listed in all 7 help views with valid example; all 43 0.6.0 command contracts unchanged | example | inner loop | none |
| `R5.AC5` | `cli.Main("rework")` with `HERDR_PANE_ID` set to agent pane, foreign pane `w9:p9`, and unset, with `&herdrtest.Fake{}` | exit 0; stdout; fake Herdr calls | identical stdout across all 3 callers; 0 Herdr calls | example | inner loop | controllability (Herdr/pane): closed by `t.Setenv("HERDR_PANE_ID", ...)` / `os.Unsetenv("HERDR_PANE_ID")` + `herdrtest.Fake` |

**Gaps and accepted design controls** (accepted by delegation on 2026-12-13):
- `R1.AC1` — controllability (`HOME`/`CLAUDE_CONFIG_DIR`): reuse `costs.Options.LookupEnv` (`internal/rework/report.go#Read`) and `t.Setenv` in CLI tests — **accepted**.
- `R1.AC2` — controllability/observability (network, Herdr, filesystem): verify against `telemetrytest.NewCollector`, `&herdrtest.Fake{}`, and recursive pre/post byte & mtime snapshot (`internal/cli/rework_test.go`) — **accepted**.
- `R1.AC4`, `R3.AC5`, `R3.AC6` — controllability (UID 0 `chmod 000` bypass): include directory-in-place unreadable entries (`bad.jsonl/`, `board/events.jsonl/`, `team.tsv/`) plus non-root `0o000` checks guarded by `os.Geteuid() != 0` (`internal/rework/history_test.go`, `internal/rework/report_test.go`) — **accepted**.
- `R1.AC5` — controllability (time zone & Go `time.Local` `sync.Once`): run fresh compiled-binary subprocesses (`exec.Command` with `Env.Zone == nil`, matching `internal/cli/costs_test.go#TestCosts_R4_AC7_MachineZoneAndTZIndependence`) with `TZ=UTC` vs `TZ=Asia/Tokyo` checked against `view.MachineZone()`, alongside the in-process `Env.Zone` `Europe/Rome` vs `UTC` check via `costs.ParseSince(text, zone)` — **accepted**.
- `R4.AC1`, `R4.AC2` — observability (compiled binary offline CLI reconciliation): add `TestRework_E2E_VerifyFactory` in `internal/cli/rework_test.go` driving `.agents/skills/verify-factory/scripts/verify-factory.sh` (`launch`, `doctor`, `exec`, `cleanup`) — **accepted**.
- `R5.AC5` — controllability (Herdr/pane): verify via `t.Setenv("HERDR_PANE_ID", ...)` / `os.Unsetenv("HERDR_PANE_ID")` and `&herdrtest.Fake{}` in `internal/cli/rework_test.go` (matching `internal/cli/costs_test.go`, since `internal/cli/actor.go` reads `HERDR_PANE_ID` directly) — **accepted**.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `internal/rework/report.go#Read` delegating to `costs.ReadAttributed` (discovery, symlinks, >200-char prefix, read-only cursor-free access, `*costs.ErrNoSessions`, `--since`), `internal/rework/history.go#ReadHistory`/`FoldHistory` (resilient read-only `board/events.jsonl` fold from `seq 1`), and `internal/cli/rework.go#runRework` (`--since` validation in `c.zone()`), proven by `TestRework_R1_AC1_*`..`TestRework_R1_AC6_*` |
| `R2` | `internal/rework/history.go#FoldHistory` (ordered `StepInterval` state machine from `board.DecodeLine`/`board.Apply` for round 0 `fixes`, code-review `fixes`, pre-review `fixes`, `follow-up review` across reassignment, clean `delta`, and forward steps) and `(*History).Classify` (item + `resp.Timestamp` boundary + exact `s.Agent == iv.Holder`, round isolation), proven by `TestRework_R2_AC1_*`..`TestRework_R2_AC8_*` |
| `R3` | `internal/rework/report.go#Build` and `#Format` (pi per-response native costs, Claude Code per-session item and category buckets with zero fabricated prices, single-item multi-category `Mixed`, unknown `?`/`+` vs `0.00`, zero-response exclusion, absent/unreadable `board/events.jsonl` `(round)` + `Note:`, absent/unreadable `team.tsv` without error), proven by `TestRework_R3_AC1_*`..`TestRework_R3_AC6_*` |
| `R4` | `internal/rework/report.go#Build` and `#Format` (`## By category`, `## By item`, `costs.SortBreakdownRows`, `formatCellCost`, `costs.FormatCoverageLine`, `costs.FormatMissingCostNote`, `costs.FormatTokenFooter`, two-way horizontal/vertical reconciliation with `factory costs --by item` and `factory costs`), proven by `TestRework_R4_AC1_*`..`TestRework_R4_AC4_*` and `TestRework_E2E_VerifyFactory` |
| `R5` | `internal/cli/rework.go#init` and `#runRework` (`--factory`, `--help`/`-h`, flag/positional exit 2 validation, standalone `register(...)` with `Order: 0` and `Roles: []string{anyone}`, zero Herdr/actor calls), proven by `TestRework_R5_AC1_*`..`TestRework_R5_AC5_*`, `TestCommandRegistration_060Contract`, and `TestCommands_R11_AC4_HelpWithExamples` |
| `NFR1` | Go stdlib only (`go.mod` without `require`), no GNU-only flags, injected time zones, zero whole-second sleeps (`// clock-bound` on any deadline constant), checked by `gofmt -l`, `go vet`, `go test -race`, `GOOS=darwin go build`, and `tests/lint.sh` |
| `NFR2` | Strictly read-only file reads (`os.ReadFile`, `costs.ReadAttributed`), zero writes/locks/network/subprocesses/cursor reads, proven by `TestRework_R1_AC2_*`, `TestRework_R5_AC2_*`, `TestRework_R5_AC5_*`, and `TestRework_E2E_VerifyFactory` |
| `NFR3` | Resilient skipping of unreadable entries, corrupt session JSONL, corrupt/cut `board/events.jsonl` lines, and absent/unreadable context without guessing, proven by `TestRework_R1_AC3_*`, `TestRework_R1_AC4_*`, `TestRework_R2_AC7_*`, `TestRework_R2_AC8_*`, `TestRework_R3_AC5_*`, and `TestRework_R3_AC6_*` |
| `NFR4` | 2D `(itemKey, category)` matrix aggregation, `costs.SortBreakdownRows` quantized strict weak ordering, zero fabricated Claude Code per-response costs, distinct `(round)`/`(unclassified)`/`(mixed)`/unknown buckets, proven by `TestRework_R3_AC1_*`..`TestRework_R3_AC4_*`, `TestRework_R4_AC1_*`..`TestRework_R4_AC4_*`, and `TestRework_E2E_VerifyFactory` |
| `C1` | Consumes exported `internal/costs` (`ReadAttributed`, `SortBreakdownRows`, formatters) and `internal/board` (`DecodeLine`, `Fold`, `Apply`) after merging C (`cost-breakdown @ a3aad52` carrying A `b6d18c3` and V `c8fdd55`) at `30ab8ce`, adding only `internal/rework/*` and `internal/cli/rework*.go` |
| `C2` | Go standard library only (`go.mod` verified without `require`); no compiled binary committed |
| `C3` | Zero new environment variables; reuses `HOME` and `CLAUDE_CONFIG_DIR` via `costs.ReadAttributed` |
| `C4` | Synthetic test fixtures created in `t.TempDir()` only; zero private paths, host names, LAN IPs, real sessions, or vendor names |
| `C5` | `gofmt -l .`, `go vet ./...`, `-race` Go tests of `internal/rework` and `internal/cli`, and `tests/lint.sh`; full `tests/run.sh` deferred to integration |
| `C6` | Zero edits to `internal/telemetry/*`, `internal/tools/*`, `internal/costs/*`, `internal/cli/costs*.go`, docs, templates, roles, `CHANGELOG.md`, or existing contract/parity tests |
