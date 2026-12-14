---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-14T18:09:46Z
last_modified: 2026-12-14T18:09:46Z
approved_fingerprint: sha256:ba133c2004474d7e81b42dfde91f3351e36210cf1a35f92edbc8de33aec05b58
source_requirements_approved_at: 2026-12-14T17:51:47Z
source_requirements_fingerprint: sha256:b96c9f54163c5399988fcc59e410cb6c49011d1e0fb82c90a655a1bc5d5d9be0
---

# Feature Design

## Architecture

<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-13 -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-14, for the revision rework-rounding -->

`review-rework` implements the strictly read-only, offline `bin/factory rework` command using only the Go standard library (`go.mod` stays at `go 1.22` with zero `require`). It builds on the exported read-only attributed-session loader, breakdown helpers, and exact-decimal rounding helpers of `internal/costs` (`factory-costs`, backed by `factory-metrics-and-lifecycle` R21 in `internal/telemetry/sessions/attribution.go` and R13 in `internal/telemetry/lifecycle`), folds ordered step-interval history directly from `board/events.jsonl` via `internal/board` (`board.DecodeLine`, `board.Fold`, `board.Apply`), and registers itself in its own command file through `command-registration` (`internal/cli`).

**Zero file overlap and no upstream contract changes (`C1`, `C6`)**: `review-rework` owns only `.walden/specs/review-rework/*`, `internal/rework/*`, and `internal/cli/rework*.go`. Revision `rework-rounding` edits only `internal/rework/report.go`, `internal/rework/report_test.go`, and `internal/cli/rework_test.go`, leaving `internal/rework/history.go`, `internal/rework/history_test.go`, and `internal/cli/rework.go` unchanged. It makes zero edits to `internal/costs/*`, `internal/cli/costs*.go` (owned by item C), `internal/status/*`, `internal/serve/*`, `internal/round/*` (owned by H and S), `internal/telemetry/*`, `internal/tools/*`, `internal/cli/tools*.go`, `.agents/skills/verify-factory/*` (owned by V), `internal/board/*`, `SKILL.md`, `README.md`, `references/`, templates, roles, or `CHANGELOG.md` (owned by L). Dependency and merge order: **C merges before R** (C's approved `factory-costs` design `fb89c64` merged into `wf11-rework-rounding` via `git merge --no-ff` at `ee04aac`).

### Package layout

| File | Responsibility |
| --- | --- |
| `internal/rework/history.go` | *(unchanged in `rework-rounding`)* Rework `Category` enum (7 disjoint categories), `StepInterval`, `History`, resilient read-only `ReadHistory(factoryDir)` / pure `FoldHistory(raw)` folding `board/events.jsonl` from `seq 1` via `board.DecodeLine`/`board.Apply`, `(*History).Intervals(item)`, and `(*History).Classify(item, agent, at)` |
| `internal/rework/report.go` | *(updated in `rework-rounding`)* `Options` (alias of `costs.Options`), `CostCell`, `CategoryRow`, `ItemRow`, `Report`, `Read(opts)` calling `costs.ReadAttributed(opts)` and `ReadHistory(input.AbsTarget)`, pure `Build(input, history)` computing unrounded two-way reconciled category and item tables, and `Format(w, rep)` rendering `## By category` and `## By item` plus outside-the-table signed rounding-difference notes via `costs.TableRoundingDiffs` and `costs.FormatRoundingNote`, `Coverage:`, absent-context note, optional missing-cost paragraph, and token-unit footer |
| `internal/rework/history_test.go` | *(unchanged in `rework-rounding`)* Unit and file-backed tests covering `R1.AC4`, `R2.AC1`–`R2.AC8` (step intervals, round 0 vs code review vs pre-review `fixes`, follow-up review across reassignment, clean delta, holder/boundary/timestamp matching, round isolation, and corrupt/cut `board/events.jsonl`) |
| `internal/rework/report_test.go` | *(updated in `rework-rounding`)* Unit and file-backed tests covering `R1.AC1`–`R1.AC5`, `R3.AC1`–`R3.AC6`, `R4.AC1`–`R4.AC10` (pi per-response attribution, Claude Code session-level attribution, multi-category single-item `Mixed`, unknown cost `?`/`+` vs `0.00`, absent/unreadable `board/events.jsonl` and `team.tsv`, two-way reconciliation, sorting parity with `factory costs --by item`, signed rounding notes on both tables and both axes, zero omission, unknown/partial/special buckets, K/M boundary precision, coverage, and footer) |
| `internal/cli/rework.go` | *(unchanged in `rework-rounding`)* Self-registering `rework` command (`init()` calling `register(...)`, `Order: 0`, `Roles: []string{anyone}`, flags `--since`, `--cwd`, `--pi-sessions`, `--claude-projects`, inherited `--factory`); parses `--since` via `costs.ParseSince` in `c.zone()`, rejects invalid/empty flags and positional args with exit 2, and delegates to `rework.Read`/`rework.Format` |
| `internal/cli/rework_test.go` | *(updated in `rework-rounding`)* CLI tests via `cli.Main`, independent `math/big.Rat` decimal oracle on rendered CLI stdout strings covering `R4.AC5`–`R4.AC10` and verbatim reconciliation with `factory costs --by item`, plus end-to-end proof `TestRework_E2E_VerifyFactory` driving `.agents/skills/verify-factory/scripts/verify-factory.sh` offline on synthetic sessions and `board/events.jsonl` |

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
       ├─ rework.Build(input, history)                            (pure unrounded two-way aggregation)
       │    ├─ pi: per counted response -> (itemBucket, category) + native Cost
       │    ├─ claude: itemBucket from s.ItemAttr; category from distinct main-file (!Subagent) response
       │    │          categories (1 -> that cat; >=2 -> (mixed); 0 -> (round)); volume + Cost/Unknown together
       │    └─ sorts Items via costs.SortBreakdownRows (exact parity with factory costs --by item)
       │
       └─ rework.Format(Stdout, rep)                              (Markdown renderer)
            ├─ ## By category (4 fixed workflow rows + non-empty (round)/(unclassified)/(mixed) + Total)
            │    └─ optional outside-the-table note via costs.TableRoundingDiffs (cols {3,4,5,6,8})
            │       + costs.FormatRoundingNote("## By category", nil, colDiffs)
            ├─ ## By item (sorted item rows + non-empty (round)/(mixed) + Total)
            │    └─ optional outside-the-table dual-axis note via costs.TableRoundingDiffs
            │       (rows cols {1..7} vs col 9 including Total; cols {1..7,9})
            │       + costs.FormatRoundingNote("## By item", rowDiffs, colDiffs)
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
| Signed rounding differences (`RoundingEntry`, `SignedRoundingDiff`, `TableRoundingDiffs`, `FormatRoundingNote`) | `internal/costs/rounding.go` (item C, `factory-costs` `cost-rounding`) | Pure exact scaled-integer decimal math and single-table dual-axis outside-the-table note wording called directly from `internal/rework/report.go#Format` (`R4.AC5`–`R4.AC10`). |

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
- **`Format(w, rep)` (`R3.AC3`–`R3.AC6`, `R4.AC1`–`R4.AC10`)**:
  - Uses `_, formatTokens, footer := costs.FormatTokenFooter(rep.CategoryTotal.Output)` (`%.2fM` / `"millions"` when `>= 1_000_000`, else `%.1fK` / `"thousands"`).
  - Cost-cell helper `formatCellCost(cell CostCell)`: when `cell.UnknownSessions == 0 && !cell.HasKnownCost` (a zero-activity fixed workflow row or empty category cell in `## By item`), passes `costs.FormatBreakdownCost(true, 0, 0)` -> `"0.00"` (matching `R3.AC3` and `R4.AC3`); otherwise calls `costs.FormatBreakdownCost(cell.HasKnownCost, cell.Cost, cell.UnknownSessions)` (`"%.2f"`, `"%.2f +"`, or `"?"`, never `"0.00"` for unknown sessions).
  - Writes `## By category` (9 columns: `Category`, `Responses`, `Tool calls`, `Output`, `Cache written`, `Cache read`, `Input`, `Unknown sessions`, `Known cost (est.)`) followed by its optional outside-the-table rounding note, and `## By item` (10 columns: `Item`, `First pass`, `Fixes (round 0)`, `Fixes (code review)`, `Follow-up review`, `Round`, `Unclassified`, `Mixed`, `Unknown sessions`, `Known cost (est.)`) followed by its optional outside-the-table dual-axis rounding note, each table row formatted with single-space-collapsed Markdown pipe lines.
  - Writes `\n` + `costs.FormatCoverageLine(rep.Coverage)` + `\n`.
  - When `rep.Context.Events != "" && rep.Context.Events != costs.FileOK`, writes `\nNote: board/events.jsonl is <status>; item and rework step attribution are unavailable (shown under (round)).\n` (`R3.AC5`). Never emits a note or error for `rep.Context.Team` (`R3.AC6`).
  - When `rep.Coverage.UnknownSessions > 0`, writes `\n` + `costs.FormatMissingCostNote(rep.Coverage.UnknownSessions)` + `\n` (omitted when `0`, `R4.AC4`).
  - Ends with `\n` + `footer` + `\n` (`R4.AC4`).

### Revision `rework-rounding` (2026-12-14): outside-the-table signed rounding notes (`internal/rework/report.go`, `R4.AC1`–`R4.AC3`, `R4.AC5`–`R4.AC10`)

Revision `rework-rounding` implements Option A without modifying `internal/rework/history.go`, `rework.Read`, `rework.Build`, `internal/cli/rework.go`, or any file in `internal/costs/*` or `internal/cli/costs*.go`. Unrounded accumulation, attribution, step-interval boundaries, displayed row cells, authoritative `Total` cells, existing display precision (`%.2f`, `%.2f +`, `?`, `%.1fK`, `%.2fM`), row ordering, `Coverage:`, context notes, missing-cost notes, and footers stay unchanged.

#### Upstream rounding contract consumed from C (`internal/costs/rounding.go`)

`internal/rework/report.go#Format` imports `internal/costs` and calls the exact exported API defined in C's approved design (`fb89c64`, merged into this worktree at `ee04aac`):

- `costs.RoundingEntry{Label string, Diff string}`: one non-zero signed difference on a row (`"X"`, `"Round"`, `"(round)"`, `"(mixed)"`, `"Total"`) or column (`"Output"`, `"Cache written"`, `"Cache read"`, `"Input"`, `"First pass"`, ..., `"Known cost (est.)"`).
- `costs.TableRoundingDiffs(headers []string, rows [][]string, totalRow []string, rowCheckColIndices []int, rowTotalColIndex int, colCheckIndices []int) (rowDiffs []costs.RoundingEntry, colDiffs []costs.RoundingEntry)`: delegates cell arithmetic to `costs.SignedRoundingDiff` (exact scaled-integer decimal parsing of `"%.2f"`, `"%.2f +"`, `"?"`, `""`, `"%.1fK"`, `"%.2fM"` with zero `float64`), skipping `"?"` and `""` components without converting them to zero, returning absent on `"?"`/`""` totals, zero known components, unit mismatch, or zero delta, and skipping out-of-range indices safely.
- `costs.FormatRoundingNote(tableHeading string, rowDiffs, colDiffs []costs.RoundingEntry) string`: returns `""` when both slices have zero non-empty entries, and otherwise formats one sentence never starting with `"Note:"`:
  `Rounding difference in <tableHeading> (displayed total minus sum of displayed known values): <axes>.`
  where the row axis formats as `"row <Label> <Diff>"` (1 entry) or `"rows <L1> <D1>, <L2> <D2>"` (2+ entries), the column axis formats as `"column <Label> <Diff>"` (1 entry) or `"columns <L1> <D1>, <L2> <D2>"` (2+ entries), and both axes are joined with `"; "` when both are present.

#### Wiring in `internal/rework/report.go#Format`

1. **`## By category` vertical check (`R4.AC5`, `R4.AC8`, `R4.AC9`, `R4.AC10`)**:
   As `Format` writes `rep.Categories`, it collects each rendered row slice `cells := categoryRowCells(row, formatTokens)` into `catRenderedRows := make([][]string, 0, len(rep.Categories))` and renders `catTotalCells := categoryRowCells(catTot, formatTokens)`. Immediately after writing the `Total` row, it invokes:
   ```go
   _, catColDiffs := costs.TableRoundingDiffs(catHead, catRenderedRows, catTotalCells, nil, -1, []int{3, 4, 5, 6, 8})
   if note := costs.FormatRoundingNote("## By category", nil, catColDiffs); note != "" {
   	buf.WriteByte('\n')
   	buf.WriteString(note)
   	buf.WriteByte('\n')
   }
   ```
   - Selected column indices `{3, 4, 5, 6, 8}` correspond to `Output`, `Cache written`, `Cache read`, `Input`, and `Known cost (est.)`. Exact integer columns `{1, 2, 7}` (`Responses`, `Tool calls`, `Unknown sessions`) are never rounded.
   - Token columns automatically carry the exact unit and decimal precision selected by `costs.FormatTokenFooter(rep.CategoryTotal.Output)` (`%.1fK` below `1,000,000` output tokens vs `%.2fM` at or above `1,000,000`, `R4.AC3`, `R4.AC10`).
   - Example rendered line:
     `Rounding difference in ## By category (displayed total minus sum of displayed known values): column Known cost (est.) +0.01.`

2. **`## By item` dual-axis check (`R4.AC6`, `R4.AC7`, `R4.AC8`, `R4.AC9`)**:
   As `Format` writes `rep.Items`, it collects each rendered row slice `cells := itemRowCells(row)` into `itemRenderedRows := make([][]string, 0, len(rep.Items))` and renders `itemTotalCells := itemRowCells(itemTot)`. Immediately after writing the `Total` row, it invokes:
   ```go
   itemRowDiffs, itemColDiffs := costs.TableRoundingDiffs(
   	itemHead,
   	itemRenderedRows,
   	itemTotalCells,
   	[]int{1, 2, 3, 4, 5, 6, 7},
   	9,
   	[]int{1, 2, 3, 4, 5, 6, 7, 9},
   )
   if note := costs.FormatRoundingNote("## By item", itemRowDiffs, itemColDiffs); note != "" {
   	buf.WriteByte('\n')
   	buf.WriteString(note)
   	buf.WriteByte('\n')
   }
   ```
   - Horizontal check (`rowCheckColIndices = {1, 2, 3, 4, 5, 6, 7}`, `rowTotalColIndex = 9`): checks every rendered data row (named items including column-header collisions such as `Round`, `(round)`, `(mixed)`) AND `itemTotalCells` (`Total`) across all seven category columns (`First pass`, `Fixes (round 0)`, `Fixes (code review)`, `Follow-up review`, `Round`, `Unclassified`, `Mixed`) against `Known cost (est.)`.
   - Vertical check (`colCheckIndices = {1, 2, 3, 4, 5, 6, 7, 9}`): checks all seven category columns plus `Known cost (est.)` across `itemRenderedRows` against `itemTotalCells`. Exact integer column `8` (`Unknown sessions`) is not rounded.
   - Example rendered dual-axis line (with item ID `Round` colliding with column header `Round`):
     `Rounding difference in ## By item (displayed total minus sum of displayed known values): rows Round +0.01, Total +0.01; columns First pass +0.01, Known cost (est.) +0.01.`

3. **Boundary invariants preserved by this wiring**:
   - **Unknown-only cells and totals (`?`)**: any unknown-only row or column has `HasKnownCost == false && UnknownSessions > 0`, so `formatCellCost` renders `"?"` (never `"0.00"`). `costs.SignedRoundingDiff` excludes `"?"` components and returns `("", false)` whenever `total` is `"?"`, suppressing cost rounding notes on unknown-only rows/tables while still reconciling `## By category` token columns `{3, 4, 5, 6}` (`R4.AC9`).
   - **Inactive fixed rows and empty item-category cells**: `formatCellCost` renders zero-activity cells (`!HasKnownCost && UnknownSessions == 0`) as `"0.00"`, which add `0` to the displayed known sum without masking any real difference or turning any `"?"` into `"0.00"`.
   - **Partial (`%.2f +`) and special buckets (`(round)`, `(unclassified)`, `(mixed)`)**: `costs.SignedRoundingDiff` strips `" +"` from known partial cells and includes all visible numeric cells across named and special rows/columns (`R4.AC9`).
   - **Zero-row synthetic `&Report{}`**: `catRenderedRows` and `itemRenderedRows` are empty slices; vertical checks see zero known components and return empty diffs, and `Total`'s horizontal check (`0.00` vs seven `0.00` cells) is zero, emitting zero spurious notes (`R4.AC8`, `R4.AC9`).
   - **No collision with absent-context `Note:` lines**: `FormatRoundingNote` begins with `"Rounding difference in "`, never `"Note:"`, keeping `TestRework_R3_AC6_AbsentUnreadableTeamTSV` (`!strings.Contains(md, "Note:")`) clean even on runs with rounding differences.
   - **Reconciliation with `factory costs --by item` and `factory costs`**: no table cell, `Total` cell, or `Unknown sessions` cell changes; every item total and unknown count stays verbatim identical (`R4.AC1`, `R4.AC2`, `R4.AC7`).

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
6. **Chosen: call C's exported `costs.TableRoundingDiffs` and `costs.FormatRoundingNote` directly from `internal/rework/report.go#Format` over re-implementing decimal rounding or note wording in `internal/rework` (`rework-rounding`).** Guarantees identical Option A arithmetic, wording, zero-omission, and unknown-exclusion rules between `factory costs --by` and `factory rework` with zero duplicated parsing code and zero edits to `internal/costs/*` (`C1`, `C6`).
7. **Chosen: check `itemTotalCells` (`Total`) horizontally alongside data rows in the single dual-axis `costs.TableRoundingDiffs` call on `## By item`, over checking only data rows or emitting separate horizontal and vertical paragraphs (`rework-rounding`, `R4.AC6`, `R4.AC7`).** Catches cases where individual item rows have zero horizontal difference while row `Total` differs horizontally across categories (e.g., `X` `First pass` `0.014` + `Y` `Fixes (code review)` `0.014`), and emits one concise outside-the-table sentence labeling `row(s)` distinctly from `column(s)` without any `Note:` prefix.

## Simplicity And Elegance Review

- Two focused production files in `internal/rework` (`history.go` for pure `FoldHistory`/`Classify`, `report.go` for pure `Build`/`Format` plus `Read`) and one thin CLI adapter `internal/cli/rework.go`, with zero edits to any other package or document.
- Revision `rework-rounding` touches only one production function (`internal/rework/report.go#Format`), adding two direct calls to C's stateless `costs.TableRoundingDiffs` / `costs.FormatRoundingNote` without altering `history.go`, `Build`, `Read`, or `internal/cli/rework.go`.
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
- **Item ID matching a column header (e.g., `Round`, `Mixed`, or `Total`) (`R4.AC6`, `R4.AC7`)**: `internal/board/fields.go#nameForm` permits any valid item name such as `Round`. Because `costs.FormatRoundingNote` labels the two axes explicitly (`row`/`rows` versus `column`/`columns`, separated by `"; "`), operators and the independent decimal oracle distinguish row `Round` from column `Round` and row `Total` from column `Known cost (est.)` without ambiguity.
- **Horizontal difference on `## By item` `Total` with zero per-item row differences (`R4.AC6`, `R4.AC7`)**: when `X` spends `0.014` in `First pass` and `Y` spends `0.014` in `Fixes (code review)`, neither `X` nor `Y` has a horizontal difference, yet `Total` (`0.01 + 0.01` vs `0.03`) has `+0.01` horizontally alongside column `Known cost (est.)` `+0.01` vertically; passing `itemTotalCells` as `totalRow` to `costs.TableRoundingDiffs` covers both automatically in one note.
- **Unknown-only (`?`) runs and synthetic zero-row `&Report{}` (`R4.AC9`)**: `formatCellCost` renders unknown-only totals as `"?"` (never `"0.00"`), and `costs.SignedRoundingDiff` returns absent for `"?"`/`""` totals and for zero known components, preventing false cost rounding notes while still reconciling `## By category` token columns `{3, 4, 5, 6}` on unknown-only runs.
- **Existing fixture token rounding in `TestRework_R1_AC5_CLIMachineZoneAndTZ`**: the full (no-`--since`) fixture has `100 + 50 = 150` input tokens (`0.1K + 0.1K` vs `0.1K`, diff `-0.1K`), which emits the exact same `Input -0.1K` rounding note under `TZ=UTC` and `TZ=Asia/Tokyo`, while the `--since` exact-string fixture holds one 50-token response (`0.1K` vs `0.1K`, zero diff) and remains byte-identical.
- **Independent decimal oracle independence (`R4.AC5`–`R4.AC10`)**: production rounding uses C's scaled `int64` parser (`internal/costs/rounding.go`), while CLI tests in `internal/cli/rework_test.go` parse rendered Markdown stdout independently with Go stdlib `math/big.Rat` without calling any `internal/costs` rounding function.

## Verification Plan

All 35 acceptance criteria of `review-rework` are proven in offline, deterministic, `-race`-clean Go tests with zero `time.Sleep` and zero real sessions, remote endpoints, or Herdr calls:
- **`internal/rework/history_test.go`** *(unchanged)*: tests named `TestRework_R1_AC4_*` and `TestRework_R2_AC1_*`..`TestRework_R2_AC8_*` proving `FoldHistory`, `ReadHistory`, `Intervals`, and `Classify` across ordered step boundaries (inclusive `step.done`/`review.round`/`item.dropped`, half-open superseding `item.assigned`, open-ended EOF, gaps between closed steps and next assignments), `fixes (round 0)` vs `fixes (code review)` vs pre-review `fixes` -> `(unclassified)`, `follow-up review` across pause and reassignment until closing `review.round` or forward step, initial reviews and clean `delta` -> `first pass`, forward steps clearing pending follow-up review, holder-plus-boundary matching vs wrong-holder/unnamed/out-of-window/missing-timestamp -> `(unclassified)`, pure round isolation -> `(round)`, and `FoldHistory` resilience to both in-place (`seq == lineNumber`) and inserted corrupt lines plus trailing cut bytes in `board/events.jsonl`.
- **`internal/rework/report_test.go`** *(updated in `rework-rounding`)*: existing tests named `TestRework_R1_AC1_*`..`TestRework_R1_AC5_*`, `TestRework_R3_AC1_*`..`TestRework_R3_AC6_*`, and `TestRework_R4_AC1_*`..`TestRework_R4_AC4_*`, plus new unit and file-backed tests `TestRework_R4_AC5_*`..`TestRework_R4_AC10_*` proving:
  - `R4.AC5`: `## By category` vertical cost differences (`0.014 + 0.014 -> +0.01`, `0.016 + 0.016 -> -0.01`) and token differences across `Output`/`Cache written`/`Cache read`/`Input`, outside-the-table placement, non-`Note:` prefix, and unchanged table/`Total` cells;
  - `R4.AC6`: `## By item` horizontal differences across all 7 categories on named item `X`, item named `Round`, `(round)`, `(mixed)`, and `Total` (`+0.01` and `-0.01`), keeping `Known cost (est.)` authoritative and unchanged;
  - `R4.AC7`: `## By item` vertical differences across items on all 8 cost columns (`First pass`, `Fixes (round 0)`, `Fixes (code review)`, `Follow-up review`, `Round`, `Unclassified`, `Mixed`, `Known cost (est.)`), dual-axis single note with simultaneous `rows Round +0.01, Total +0.01; columns First pass +0.01, Known cost (est.) +0.01` (item `Round` with two `0.014` responses across `First pass` + `Fixes (code review)`, item `Y` with `0.014` in `First pass`, and pure `(round)` with `0.014`), and exact reconciliation of `Known cost (est.)` and `Unknown sessions` with `costs.BuildBreakdown(..., []Dimension{DimItem})`;
  - `R4.AC8`: zero differences omitted per table (`0.25 + 0.05 = 0.30`, all-zero `0.00 + 0.00`, and asymmetric fixtures where only one table or one axis has a non-zero difference);
  - `R4.AC9`: unknown-only `?` run (no cost rounding note on either table while `## By category` token columns still reconcile), `--since` fixture (`0.01 +` from `0.014` + open Claude in `First pass`, `0.01` from `0.014` in `Fixes (code review)`, `?` from pre-`--since` Claude in `Follow-up review`, totaling `0.03 +` -> row `+0.01` with exact `Coverage:` split and missing-cost paragraph), `0.30 +` and `?` totaling `0.30 +` (omitted), `(round)` `0.014` + `(mixed)` `0.014` (`+0.01`) and `(round)` `0.014` + `(unclassified)` `0.014` (wrong-holder on `X`) + `(mixed)` `0.014` totaling `0.04` (`+0.01`), and synthetic zero-row `&Report{}` / all-`?` table (zero spurious notes);
  - `R4.AC10`: K-to-M boundary in `## By category`: `999,880` (`499.9K + 499.9K` vs `999.9K` -> `+0.1K`), `999,999` (`499.9K + 500.1K` vs `1000.0K` -> omitted), and `1,002,000` (`0.33M * 3` vs `1.00M` -> `+0.01M`).
- **`internal/cli/rework_test.go`** *(updated in `rework-rounding`)*: existing tests proving `R1.AC2`, `R1.AC3`, `R1.AC5`, `R1.AC6`, `R5.AC1`–`R5.AC5`, and `TestRework_E2E_VerifyFactory`, plus new CLI tests `TestRework_R4_AC5_*`..`TestRework_R4_AC10_*` driving `cli.Main("rework", ...)` alongside `cli.Main("costs", "--by", "item", ...)` and verifying every rendered CLI stdout string with an independent Go stdlib `math/big.Rat` decimal oracle (parsing Markdown `| ... |` tables and `Rounding difference in ...` lines without calling any `internal/costs` rounding function), asserting:
  - exact 1-to-1 match between oracle-computed non-zero horizontal/vertical differences and printed `row(s)`/`column(s)` entries on both `## By category` and `## By item` (including item ID `Round` colliding with column header `Round`, and zero rounding rows/columns inside any table);
  - verbatim reconciliation of every item row's `Known cost (est.)` and `Unknown sessions` (and `Total`) between `factory rework` and `factory costs --by item`;
  - unchanged source files and pre-existing `state/telemetry/cursors.json` bytes and mtimes, zero HTTP requests to a listening loopback `telemetrytest.NewCollector`, and zero calls to `&herdrtest.Fake{}`.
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
     - Every item row's `Known cost (est.)` and `Unknown sessions` match `bin/factory costs --by item` verbatim, `Total` matches `bin/factory costs` verbatim, and the independent `math/big.Rat` decimal oracle confirms zero spurious rounding notes on the exact-sum fixture;
     - `state/telemetry/cursors.json`, `board/events.jsonl`, and all session files are byte- and mtime-identical, and `<scratch>/fake-herdr/calls.log` records zero Herdr calls from `rework`.
  5. Runs `verify-factory.sh cleanup --scratch <scratch> --evidence <evidence>` and asserts `<scratch>` is removed, zero processes survive, and `<evidence>` files are preserved.
- **Characterization check**: the only existing Go symbol modified by revision `rework-rounding` is `internal/rework/report.go#Format`. Search (`rg -n "Format\(" internal/rework/report_test.go internal/cli/rework_test.go`) confirms `Format` is already exercised by `internal/rework/report_test.go#formatMarkdown` across `TestRework_R1_AC1`..`TestRework_R4_AC4` (including `TestRework_R3_AC6_AbsentUnreadableTeamTSV` checking `!strings.Contains(md, "Note:")`) and by `internal/cli/rework_test.go` (`TestRework_R1_AC2`, `TestRework_R1_AC5`, `TestRework_R5_AC1`, `TestRework_R5_AC5`, `TestRework_E2E_VerifyFactory`), so no separate characterization proof is needed; existing `TestCommandRegistration_060Contract`, `TestCommands_R11_AC4_HelpWithExamples`, and `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` pin all existing registration and 0.6.0 contracts.
- **Repository gates**: `gofmt -l .` empty, `go vet ./...`, `go test -race ./internal/rework/... ./internal/cli/...`, `GOOS=darwin go build -o /dev/null ./cmd/factory`, zero `require` in `go.mod`, and `bash tests/lint.sh`. Full `tests/run.sh` runs once at integration (`C5`).

### Testability Matrix

Mode: **review of the drafted design** (updated for revision `rework-rounding`). Language and toolchain: **Go 1.22** (`go.mod`, toolchain Go 1.26, stdlib only). Footprint: `internal/rework/history.go` (existing, unchanged), `internal/rework/report.go` (existing, updated `#Format` calling C's rounding helpers), `internal/cli/rework.go` (existing, unchanged), `internal/costs/costs.go` (`Options`, `ErrNoSessions`, `ParseSince`, existing, read-only), `internal/costs/breakdown.go` (`ReadAttributed`, `AttributedInput`, `FileStatus`, `ContextStatus`, `Coverage`, `BucketKind`, `BreakdownRow`, `SortBreakdownRows`, `FormatBreakdownCost`, `FormatCoverageLine`, `FormatMissingCostNote`, `FormatTokenFooter`, existing, read-only), `internal/costs/rounding.go` (`RoundingEntry`, `SignedRoundingDiff`, `TableRoundingDiffs`, `FormatRoundingNote`, specified by C at `fb89c64` and merged at `ee04aac`, read-only), `internal/telemetry/sessions/attribution.go` (`AttributedSession`, `AttributedResponse`, `DimensionAttribution`, `AttributionNone`/`AttributionValue`/`AttributionMixed`, existing, read-only), `internal/board/{line,apply,check,types}.go` (`DecodeLine`, `Fold`, `Apply`, `Event`, existing, read-only), `internal/view/machinezone.go#MachineZone` (existing, read-only), `internal/cli/{cli,commands,help,perm}.go` and `internal/cli/{register_test,help_test}.go` (existing, read-only), `.agents/skills/verify-factory/scripts/verify-factory.sh` (existing, read-only), `internal/herdr/herdrtest` and `internal/telemetry/telemetrytest` (existing test doubles). Seam search hints across `internal/rework/{history,report}.go` and `internal/cli/rework.go` returned one ambient hit (`os.ReadFile` in `history.go:64`, already parameterized by `factoryDir` and backed by pure `FoldHistory`); `report.go#Format` is pure.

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
| `R4.AC1` | fixture with round 0 fix, code-review fix, clean delta, unclassified, round, and mixed Claude session (`internal/rework/report.go#Build`, `#Format`, unit + `TestRework_E2E_VerifyFactory`) | `## By category` stdout & stderr | exact 9-column header, fixed workflow row order + non-empty special rows + `Total` (exact integer sums and rounded authoritative unrounded token/cost sums matching `factory costs`, no cent distribution); empty stderr | example + end-to-end | inner loop + checkpoint (`verify-factory.sh`) | observability (real binary offline CLI reconciliation): closed by `TestRework_E2E_VerifyFactory` |
| `R4.AC2` | multi-item fixture with `X` (`0.25` + `0.05` = `0.30`), `Y`, `Z`, tie-breaking cost/output/label, unknown-only item, `(round)`, `(mixed)` (`internal/rework/report.go#Build`, `#Format`, unit + `TestRework_E2E_VerifyFactory`) | `## By item` vs `## By category` vs `factory costs --by item` | exact 10-column header; deterministic sort; unrounded horizontal sums == row `Known cost (est.)` (never `0.35` on `X`); unrounded vertical sums == `Total` == `## By category`; item totals & unknown counts match `factory costs --by item` verbatim | example + end-to-end | inner loop + checkpoint (`verify-factory.sh`) | observability (real binary CLI reconciliation): closed by `TestRework_E2E_VerifyFactory` |
| `R4.AC3` | fixtures at `1,000,000` and `999,999` total output tokens; cells with costed-only, costed+unknown, and unknown-only (`internal/rework/report.go#Format`) | formatted token and cost cells | `%.2fM` at `1,000,000`, `%.1fK` at `999,999`; `%.2f`, `%.2f +`, and `?` (never converting `?` to `0.00`) | example | inner loop | none |
| `R4.AC4` | run with 1 open Claude + 1 pre-`--since` Claude session; second fully costed run (`internal/rework/report.go#Format`) | `Coverage:`, missing-cost paragraph, footer | exact `Coverage:` split; `+ 2 session(s) are not in the cost: ...` present then omitted; `Tokens in <millions|thousands>...` footer present in both | example | inner loop | none |
| `R4.AC5` | `cli.Main("rework")` on two pi responses of `0.014` (`0.01 + 0.01` vs `0.03`) and second run `0.016` (`0.02 + 0.02` vs `0.03`) across `first pass` and `fixes (code review)` plus token rounding discrepancies, with `telemetrytest.Collector` and file/cursor snapshot (`internal/rework/report.go#Format`, `internal/costs/rounding.go`) | rendered `## By category` table and outside-the-table `Rounding difference in ## By category ...` line; file/cursor snapshot; collector requests | `+0.01` (`-0.01` on `0.016`) for `Known cost (est.)` and exact signed `K`/`M` for affected token columns; no `Note:` prefix; zero rounding rows inside table; `math/big.Rat` oracle matches every printed diff; 0 file/cursor writes and 0 HTTP requests | differential | inner loop | oracle (independent decimal math): closed by `math/big.Rat` oracle parsing rendered CLI stdout |
| `R4.AC6` | `cli.Main("rework")` with two pi responses of `0.014` (and second run `0.016`) on item `X` (and on item `Round` matching column header `Round`) across `First pass` and `Fixes (code review)` (`internal/rework/report.go#Format`, `internal/costs/rounding.go`) | rendered `## By item` table and outside-the-table `Rounding difference in ## By item ...` line | labels row `X` (or `Round`) and row `Total` distinctly from columns with `+0.01` (`-0.01` on `0.016`); no `Note:` prefix; item `Known cost (est.)` stays `0.03` matching `factory costs --by item`; `math/big.Rat` oracle matches unambiguously | differential | inner loop | oracle (independent decimal math): closed by `math/big.Rat` oracle parsing rendered CLI stdout |
| `R4.AC7` | `cli.Main("rework")` + `cli.Main("costs", "--by", "item")` on (a) `0.014` on `X` & `Y` `First pass` (and `0.016` variant), (b) `0.014` on `X` `First pass` + `0.014` on `Y` `Fixes (code review)`, and (c) item `Round` (`0.014` `First pass` + `0.014` `Fixes (code review)`) + `Y` (`0.014` `First pass`) + `(round)` (`0.014`) (`internal/rework/report.go#Format`, `internal/costs/rounding.go`) | rendered `## By item` table, single dual-axis rounding note, and `factory costs --by item` stdout | one outside-the-table note (no `Note:` prefix) labeling `row(s)` apart from `column(s)` (e.g., `rows Round +0.01, Total +0.01; columns First pass +0.01, Known cost (est.) +0.01`); `Known cost (est.)` & `Unknown sessions` match `factory costs --by item` verbatim; `math/big.Rat` oracle matches every row and column diff | differential | inner loop | oracle (independent decimal math): closed by `math/big.Rat` oracle parsing rendered CLI stdout |
| `R4.AC8` | `cli.Main("rework")` on `0.25 + 0.05` exact-sum fixture, `0.00 + 0.00` all-zero fixture, and asymmetric fixture where only one table/axis differs (`internal/rework/report.go#Format`) | full CLI stdout | zero `Rounding difference` lines on exact-sum and all-zero fixtures; only the affected table and affected rows/columns named on asymmetric fixture | example | inner loop | none |
| `R4.AC9` | `cli.Main("rework")` on (a) unknown-only `?` run, (b) `--since` with `X` having `0.01 +` (`0.014` + open Claude) in `First pass`, `0.01` (`0.014`) in `Fixes (code review)`, and `?` (pre-`--since` Claude) in `Follow-up review` totaling `0.03 +`, (c) `0.30 +` and `?` totaling `0.30 +`, (d) `(round)` `0.014` + `(mixed)` `0.014` (and `(round)` `0.014` + `(unclassified)` `0.014` + `(mixed)` `0.014`), and (e) synthetic zero-row `&Report{}` / all-`?` table (`internal/rework/report.go#Format`) | rendered tables, rounding notes, `Coverage:`, missing-cost note, context note, footer | (a) no cost note on either table while `## By category` token columns still reconcile; (b) row `X` `+0.01` with exact `?`/`+`/`Coverage:` split & missing-cost note; (c) no cost note; (d) `+0.01` across special buckets without moving cents; (e) zero spurious notes; verified by `math/big.Rat` oracle | differential | inner loop | oracle (independent decimal math): closed by `math/big.Rat` oracle parsing rendered CLI stdout |
| `R4.AC10` | `cli.Main("rework")` on multi-category fixtures totaling `999,880` (`499.9K + 499.9K` vs `999.9K`), `999,999` (`499.9K + 500.1K` vs `1000.0K`), and `1,002,000` (`0.33M * 3` vs `1.00M`) output tokens (`internal/rework/report.go#Format`) | rendered `## By category` token cells and rounding note | `999,880` prints `+0.1K` for `Output`; `999,999` omits `Output` rounding note; `1,002,000` prints `+0.01M` for `Output`; verified by `math/big.Rat` oracle | differential | inner loop | oracle (independent decimal math): closed by `math/big.Rat` oracle parsing rendered CLI stdout |
| `R5.AC1` | `cli.Main("rework", "--factory", otherDir)` from different `Exe` and working dir without `--cwd` | exit 0; stdout | reads sessions and `board/events.jsonl` for `otherDir` | example | inner loop | none |
| `R5.AC2` | `cli.Main("rework", "--help")` and `cli.Main("rework", "-h")` pointing at non-existent factory/session paths | exit 0; stdout; stderr | stdout starts with `usage: factory rework` listing all 5 flags; empty stderr; zero reads of session folders or `board/events.jsonl` | example | inner loop | none |
| `R5.AC3` | `cli.Main("rework", ...)` with `--json`, `--since`, `--cwd ""`, `--pi-sessions ""`, `--claude-projects ""`, `extra` | exit 2; stdout; stderr | empty stdout; stderr names problem and `usage: factory rework` | example | inner loop | none |
| `R5.AC4` | `factory --help`, `factory help <role>` for all 6 roles, `TestCommandRegistration_060Contract`, and `TestCommands_R11_AC4_HelpWithExamples` | stdout; test pass | `rework` listed in all 7 help views with valid example; all 43 0.6.0 command contracts unchanged | example | inner loop | none |
| `R5.AC5` | `cli.Main("rework")` with `HERDR_PANE_ID` set to agent pane, foreign pane `w9:p9`, and unset, with `&herdrtest.Fake{}` | exit 0; stdout; fake Herdr calls | identical stdout across all 3 callers; 0 Herdr calls | example | inner loop | controllability (Herdr/pane): closed by `t.Setenv("HERDR_PANE_ID", ...)` / `os.Unsetenv("HERDR_PANE_ID")` + `herdrtest.Fake` |

**Gaps and accepted design controls** (accepted by delegation on 2026-12-13 and 2026-12-14):
- `R1.AC1` — controllability (`HOME`/`CLAUDE_CONFIG_DIR`): reuse `costs.Options.LookupEnv` (`internal/rework/report.go#Read`) and `t.Setenv` in CLI tests — **accepted**.
- `R1.AC2` — controllability/observability (network, Herdr, filesystem): verify against `telemetrytest.NewCollector`, `&herdrtest.Fake{}`, and recursive pre/post byte & mtime snapshot (`internal/cli/rework_test.go`) — **accepted**.
- `R1.AC4`, `R3.AC5`, `R3.AC6` — controllability (UID 0 `chmod 000` bypass): include directory-in-place unreadable entries (`bad.jsonl/`, `board/events.jsonl/`, `team.tsv/`) plus non-root `0o000` checks guarded by `os.Geteuid() != 0` (`internal/rework/history_test.go`, `internal/rework/report_test.go`) — **accepted**.
- `R1.AC5` — controllability (time zone & Go `time.Local` `sync.Once`): run fresh compiled-binary subprocesses (`exec.Command` with `Env.Zone == nil`, matching `internal/cli/costs_test.go#TestCosts_R4_AC7_MachineZoneAndTZIndependence`) with `TZ=UTC` vs `TZ=Asia/Tokyo` checked against `view.MachineZone()`, alongside the in-process `Env.Zone` `Europe/Rome` vs `UTC` check via `costs.ParseSince(text, zone)` — **accepted**.
- `R4.AC1`, `R4.AC2` — observability (compiled binary offline CLI reconciliation): `TestRework_E2E_VerifyFactory` in `internal/cli/rework_test.go` driving `.agents/skills/verify-factory/scripts/verify-factory.sh` (`launch`, `doctor`, `exec`, `cleanup`) — **accepted**.
- `R4.AC5`, `R4.AC6`, `R4.AC7`, `R4.AC9`, `R4.AC10` — oracle (verifying signed rounding differences on rendered CLI output without trusting `internal/costs/rounding.go`): independent decimal oracle in `internal/cli/rework_test.go` using Go stdlib `math/big.Rat` parsing rendered Markdown `| ... |` tables and `Rounding difference in ...` lines directly from CLI stdout (Verification Plan) — **accepted**.
- `R5.AC5` — controllability (Herdr/pane): verify via `t.Setenv("HERDR_PANE_ID", ...)` / `os.Unsetenv("HERDR_PANE_ID")` and `&herdrtest.Fake{}` in `internal/cli/rework_test.go` (matching `internal/cli/costs_test.go`, since `internal/cli/actor.go` reads `HERDR_PANE_ID` directly) — **accepted**.

No proposed change was rejected. No criterion is unverifiable.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `internal/rework/report.go#Read` delegating to `costs.ReadAttributed` (discovery, symlinks, >200-char prefix, read-only cursor-free access, `*costs.ErrNoSessions`, `--since`), `internal/rework/history.go#ReadHistory`/`FoldHistory` (resilient read-only `board/events.jsonl` fold from `seq 1`), and `internal/cli/rework.go#runRework` (`--since` validation in `c.zone()`), proven by `TestRework_R1_AC1_*`..`TestRework_R1_AC6_*` |
| `R2` | `internal/rework/history.go#FoldHistory` (ordered `StepInterval` state machine from `board.DecodeLine`/`board.Apply` for round 0 `fixes`, code-review `fixes`, pre-review `fixes`, `follow-up review` across reassignment, clean `delta`, and forward steps) and `(*History).Classify` (item + `resp.Timestamp` boundary + exact `s.Agent == iv.Holder`, round isolation), proven by `TestRework_R2_AC1_*`..`TestRework_R2_AC8_*` |
| `R3` | `internal/rework/report.go#Build` and `#Format` (pi per-response native costs, Claude Code per-session item and category buckets with zero fabricated prices, single-item multi-category `Mixed`, unknown `?`/`+` vs `0.00`, zero-response exclusion, absent/unreadable `board/events.jsonl` `(round)` + `Note:`, absent/unreadable `team.tsv` without error), proven by `TestRework_R3_AC1_*`..`TestRework_R3_AC6_*` |
| `R4` | `internal/rework/report.go#Build` and `#Format` (`## By category`, `## By item`, `costs.SortBreakdownRows`, `formatCellCost`, `costs.TableRoundingDiffs`, `costs.FormatRoundingNote`, `costs.FormatCoverageLine`, `costs.FormatMissingCostNote`, `costs.FormatTokenFooter`, two-way unrounded horizontal/vertical reconciliation with `factory costs --by item` and `factory costs`, outside-the-table signed rounding notes on vertical columns and dual-axis rows/columns, zero omission, unknown/partial/special buckets, K/M boundary precision), proven by `TestRework_R4_AC1_*`..`TestRework_R4_AC10_*` and `TestRework_E2E_VerifyFactory` |
| `R5` | `internal/cli/rework.go#init` and `#runRework` (`--factory`, `--help`/`-h`, flag/positional exit 2 validation, standalone `register(...)` with `Order: 0` and `Roles: []string{anyone}`, zero Herdr/actor calls), proven by `TestRework_R5_AC1_*`..`TestRework_R5_AC5_*`, `TestCommandRegistration_060Contract`, and `TestCommands_R11_AC4_HelpWithExamples` |
| `NFR1` | Go stdlib only (`go.mod` without `require`), no GNU-only flags, injected time zones, zero whole-second sleeps (`// clock-bound` on any deadline constant), checked by `gofmt -l`, `go vet`, `go test -race`, `GOOS=darwin go build`, and `tests/lint.sh` |
| `NFR2` | Strictly read-only file reads (`os.ReadFile`, `costs.ReadAttributed`), pure stateless rounding calls (`costs.TableRoundingDiffs`, `costs.FormatRoundingNote`), zero writes/locks/network/subprocesses/cursor reads, proven by `TestRework_R1_AC2_*`, `TestRework_R4_AC5_*`..`TestRework_R4_AC7_*`, `TestRework_R5_AC2_*`, `TestRework_R5_AC5_*`, and `TestRework_E2E_VerifyFactory` |
| `NFR3` | Resilient skipping of unreadable entries, corrupt session JSONL, corrupt/cut `board/events.jsonl` lines, and absent/unreadable context without guessing, proven by `TestRework_R1_AC3_*`, `TestRework_R1_AC4_*`, `TestRework_R2_AC7_*`, `TestRework_R2_AC8_*`, `TestRework_R3_AC5_*`, and `TestRework_R3_AC6_*` |
| `NFR4` | 2D `(itemKey, category)` unrounded matrix aggregation, `costs.SortBreakdownRows` quantized strict weak ordering, zero fabricated Claude Code per-response costs, distinct `(round)`/`(unclassified)`/`(mixed)`/unknown buckets, and exact outside-the-table rounding notes without moving cents or altering `Total`, proven by `TestRework_R3_AC1_*`..`TestRework_R3_AC4_*`, `TestRework_R4_AC1_*`..`TestRework_R4_AC10_*`, and `TestRework_E2E_VerifyFactory` |
| `C1` | Consumes exported `internal/costs` (`ReadAttributed`, `SortBreakdownRows`, formatters, and `rounding.go` helpers `RoundingEntry`, `TableRoundingDiffs`, `FormatRoundingNote`) and `internal/board` (`DecodeLine`, `Fold`, `Apply`) after merging C (`factory-costs` approved design `fb89c64`) at `ee04aac`, owning only `internal/rework/*` and `internal/cli/rework*.go` |
| `C2` | Go standard library only (`go.mod` verified without `require`); no compiled binary committed |
| `C3` | Zero new environment variables; reuses `HOME` and `CLAUDE_CONFIG_DIR` via `costs.ReadAttributed` |
| `C4` | Synthetic test fixtures created in `t.TempDir()` only; zero private paths, host names, LAN IPs, real sessions, or vendor names |
| `C5` | `gofmt -l .`, `go vet ./...`, `-race` Go tests of `internal/rework` and `internal/cli`, and `tests/lint.sh`; full `tests/run.sh` deferred to integration |
| `C6` | Zero edits to `internal/telemetry/*`, `internal/tools/*`, `internal/costs/*`, `internal/cli/costs*.go`, `internal/status/*`, `internal/serve/*`, `internal/round/*`, `.agents/skills/verify-factory/*`, docs, templates, roles, `CHANGELOG.md`, or existing contract/parity tests |

### Shared files

**Round `wf-r11` shared files and merge order (revision `rework-rounding`, item R):**

- **Merge order:** **C (`factory-costs`) merges before R (`review-rework`)**. C's approved design (`fb89c64`) was merged into `wt/walden-factory/wf11-rework-rounding` via `git merge --no-ff` at `ee04aac`. R refreshes by merging C again after C's implementation/fixes before R's implementation and ready gate.
- **Owned exclusively by R (`rework-rounding`):**
  - `.walden/specs/review-rework/*`
  - `internal/rework/report.go` *(updated `#Format`)*
  - `internal/rework/report_test.go` *(updated with `R4.AC5`–`R4.AC10` unit tests)*
  - `internal/cli/rework_test.go` *(updated with `R4.AC5`–`R4.AC10` CLI tests and independent `math/big.Rat` decimal oracle)*
  - *(Owned by R, unchanged in `rework-rounding`: `internal/rework/history.go`, `internal/rework/history_test.go`, `internal/cli/rework.go`)*
- **Explicitly untouched by R:**
  - `internal/costs/*` and `internal/cli/costs*.go` (owned exclusively by item C; R consumes `internal/costs` read-only)
  - `internal/status/*`, `internal/serve/*`, `internal/round/*` (owned by items H and S; zero overlap with R)
  - `.agents/skills/verify-factory/*` (owned by item V; R drives `verify-factory.sh` read-only)
  - `internal/telemetry/*`, `internal/tools/*`, `SKILL.md`, `README.md`, `references/`, templates, roles, and `CHANGELOG.md` (owned by item L)
- **Read-only upstream contract consumed from C (`internal/costs`):**
  - `internal/costs/rounding.go`: `RoundingEntry`, `SignedRoundingDiff`, `TableRoundingDiffs`, `FormatRoundingNote`
  - `internal/costs/breakdown.go`: `ReadAttributed`, `AttributedInput`, `FileStatus`, `ContextStatus`, `Coverage`, `BucketKind`, `BreakdownRow`, `SortBreakdownRows`, `FormatBreakdownCost`, `FormatCoverageLine`, `FormatMissingCostNote`, `FormatTokenFooter`
  - `internal/costs/costs.go`: `Options`, `ErrNoSessions`, `ParseSince`
