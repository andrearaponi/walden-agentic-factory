---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-14T17:47:52Z
last_modified: 2026-12-14T17:47:52Z
approved_fingerprint: sha256:55586f93144ba2ec2d83e2c9328b2c64b084591f2713ddc4a0ae723d0e38269b
source_requirements_approved_at: 2026-12-14T17:32:06Z
source_requirements_fingerprint: sha256:a26d195085147d1cf2701da086e555b47ffb28d5e161707eae2198b34f5295b0
---

# Feature Design

## Architecture

`factory-costs` implements the read-only `bin/factory costs` command using only the Go standard library (`go.mod` stays at `go 1.22` with zero `require`). It reuses the shared session-folder discovery, read-only session reader, and read-only attribution API of `internal/telemetry/sessions` (`agent-session-tracing` and `factory-metrics-and-lifecycle` R21), the read-only phase timeline resolver of `internal/telemetry/lifecycle` (`factory-metrics-and-lifecycle` R13), and the per-file `register(...)` contract of `command-registration` (`internal/cli`), leaving `internal/telemetry/*`, `internal/tools/*`, `SKILL.md`, `README.md`, `references/`, templates, roles, and `CHANGELOG.md` untouched (`C1`, `C2`, `C6`).

<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-11 -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-13, for the revision cost-breakdown -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-14, for the revision cost-rounding -->

### Package layout

| File | Responsibility |
| --- | --- |
| `internal/costs/costs.go` | *(unchanged)* Default read-only cost reader, agent/CLI aggregation, `--since` parser, tilde/path resolution, and 14-column Markdown table formatter (`Options`, `Row`, `Report`, `ErrNoSessions`, `ParseSince`, `ExpandTilde`, `ResolvePaths`, `Read`, `Aggregate`, `Format`) |
| `internal/costs/costs_test.go` | *(unchanged)* Unit and file-backed tests covering `R1`–`R4` default report behavior |
| `internal/costs/breakdown.go` | Opt-in `--by` dimension parser (`ParseDimensions`), read-only attributed-session loader (`ReadAttributed`, `AttributedInput`, `ContextStatus`, `Coverage`, `ComputeCoverage`), independent per-dimension breakdown aggregation (`BuildBreakdown`, `SortBreakdownRows`), and Markdown breakdown/coverage/footer formatters (`FormatBreakdown`, `FormatBreakdownCost`, `FormatCoverageLine`, `FormatMissingCostNote`, `FormatTokenFooter`), calling `TableRoundingDiffs` and `FormatRoundingNote` per table |
| `internal/costs/breakdown_test.go` | Unit and file-backed tests covering `R6.AC1`–`R6.AC11` (`ParseDimensions`, `ReadAttributed`, `BuildBreakdown`, `FormatBreakdown`, sorting, coverage split, absent/empty/unreadable context, signed rounding notes, and zero cursor side effects) |
| `internal/costs/rounding.go` | *(new in `cost-rounding`)* Shared pure read-only exact-decimal rounding-difference calculator and single-table dual-axis outside-the-table note formatter (`RoundingEntry`, `SignedRoundingDiff`, `TableRoundingDiffs`, `FormatRoundingNote`), owned by C and reused by `review-rework` (item R) across both vertical columns and horizontal rows (`R6.AC12`, `C6`) |
| `internal/costs/rounding_test.go` | *(new in `cost-rounding`)* Direct unit tests covering `R6.AC12` (USD `%.2f`/`%.2f +`/`?`/`""`, token `%.1fK`/`%.2fM`, absent cases `?`/`""`/`[]`/`["?"]`, unit mismatches, zero omission, and single-table dual-axis row/column formatting) |
| `internal/cli/costs.go` | *(unchanged in `cost-rounding`)* Self-registering `costs` command (`init()` calling `register(...)`, `Roles: []string{anyone}`, flags `--by`, `--since`, `--cwd`, `--pi-sessions`, `--claude-projects`, plus inherited `--factory`); dispatches omitted `--by` to `costs.Read`/`costs.Format` and `--by` to `costs.ParseDimensions`/`costs.ReadAttributed`/`costs.BuildBreakdown`/`costs.FormatBreakdown` |
| `internal/cli/costs_test.go` | CLI tests via `cli.Main`, compiled binary, independent `math/big.Rat` decimal oracle on rendered CLI strings, and `.agents/skills/verify-factory/scripts/verify-factory.sh` covering `R1`–`R6` |

Data flow follows the same separation as `internal/metrics` + `internal/cli/metrics.go`:

```
cli.Main("costs", ...)
  │  validates flags (--by, --since, --cwd, --pi-sessions, --claude-projects, --factory)
  │  resolves zone = Env.Zone (nil -> view.MachineZone()); never calls caller(), Herdr, or round.Open()
  │
  ├─ when --by is omitted (default, R4.AC1):
  │    costs.Read(Options) -> sessions.DiscoverFolders/DiscoverFiles/ReadUsage -> Aggregate
  │    └─ costs.Format(Stdout, rep, zone) -> unchanged 14-column agent table + notes + footer
  │
  └─ when --by <dimensions> is given (opt-in, R6):
       costs.ParseDimensions(raw) -> validated, deduplicated []Dimension (exit 2 on invalid/empty)
       costs.ReadAttributed(Options)
         ├─ ResolvePaths(TargetDir)                -> absPath, realPath
         ├─ inspectContextFile(board/events.jsonl) -> ContextStatus.Events (ok/absent/empty/unreadable)
         ├─ inspectContextFile(team.tsv)           -> ContextStatus.Team   (ok/absent/empty/unreadable)
         ├─ sessions.ReadAttributed(absPath, realPath, {Discover, Since, IncludeSubagents: true,
         │                                              PhaseAt: lifecycle.PhaseResolver(absPath)})
         │     strictly read-only; never reads or advances state/telemetry/cursors.json
         └─ ComputeCoverage(rep.Sessions)          -> costed / open-without-cost-state / started-before-since
       costs.BuildBreakdown(input, dims)           -> one independently reconciled BreakdownTable per dim
       costs.FormatBreakdown(Stdout, brep)         -> ## By <dim> table(s) + Coverage + context Note(s)
                                                      + optional missing-cost note + token-unit footer
```

### Core package API (`internal/costs/costs.go`)

```go
type Options struct {
	TargetDir         string                      // target folder (--cwd else --factory else binary parent)
	PiSessionsDir     string                      // optional --pi-sessions override
	ClaudeProjectsDir string                      // optional --claude-projects override
	Since             *time.Time                  // optional --since cutoff instant
	LookupEnv         func(string) (string, bool) // nil: os.LookupEnv
}

type Row struct {
	Agent       string
	CLI         string // "pi", "claude", or "" for Total
	Models      map[string]int
	Sessions    int
	Costed      int
	Cost        float64
	First       *time.Time
	Last        *time.Time
	Responses   int
	Tools       int
	Compactions int
	Output      int64
	CacheWrite  int64
	CacheRead   int64
	Input       int64
}

type Report struct {
	Rows            []Row    // sorted by Output desc, Agent asc, CLI asc
	Total           Row
	SearchedFolders []string // deduplicated searched folder paths in discovery order
}

type ErrNoSessions struct {
	Since   bool
	Folders []string
}
```

### Path resolution and session discovery (`R1`, `R2`, `R3`)

- **`ExpandTilde(path, lookupEnv)` (`R1.AC4`)**: if `path == "~"` or `strings.HasPrefix(path, "~/")`, looks up `HOME` via `lookupEnv` (falling back to `os.UserHomeDir()` when unset or empty) and joins the suffix; otherwise returns `path` unchanged. Applied to `TargetDir` (`--cwd`), `PiSessionsDir` (`--pi-sessions`), and `ClaudeProjectsDir` (`--claude-projects`).
- **`ResolvePaths(target, lookupEnv)` (`R1.AC2`, `R1.AC4`)**: expands leading `~`/`~/` on `target`, computes `absPath, err := filepath.Abs(expanded)`, then computes `realPath` by walking up parent directories from `absPath` until `filepath.EvalSymlinks(prefix)` succeeds and re-appending any non-existent trailing segments (falling back to `absPath` if none resolves). This matches Python `os.path.realpath` even when the target folder was moved or removed while its session files remain on disk, including macOS `/var` -> `/private/var` ancestor symlinks.
- **Delegation to `internal/telemetry/sessions` (`C1`, `R1.AC1`–`R1.AC3`, `R1.AC6`, `R1.AC7`, `R2.AC1`–`R2.AC8`, `R3.AC1`–`R3.AC4`)**:
  - Builds `discOpts := sessions.DiscoverOptions{LookupEnv: opts.LookupEnv, PiSessionsDir: ExpandTilde(opts.PiSessionsDir, opts.LookupEnv), ClaudeProjectsDir: ExpandTilde(opts.ClaudeProjectsDir, opts.LookupEnv)}`.
  - Calls `sessions.DiscoverFolders(absPath, realPath, discOpts)` and deduplicates `(ref.Kind, ref.Path)` preserving order to obtain `searchedFolders` (including the 200-char Claude prefix fallback when `len(encoded) > 200` and no folder matches, so `ErrNoSessions` prints both pi and Claude searched folders on stderr, `R1.AC5`).
  - Calls `sessions.DiscoverFiles(absPath, realPath, discOpts)`, which uses `os.ReadDir` + `strings.HasPrefix` (never `filepath.Glob`, so `[` and `]` stay literal, `R1.AC3`), deduplicates files by `filepath.EvalSymlinks` preserving first-seen kind (`R1.AC2`), skips missing or unreadable folders (`R1.AC6`), and never reads `subagents/` as standalone sessions.
  - For each discovered `FileRef`, calls `sessions.ReadUsage(ref.Kind, ref.Path, sessions.ReadUsageOptions{Since: opts.Since, IncludeSubagents: true})`. If `ReadUsage` returns an error (e.g., `EISDIR` on a directory named `bad.jsonl` or `EACCES` on a `000` file), skips that file without failing the run (`R1.AC6`, `NFR3`). If `summary.Responses == 0`, skips that session (`R2.AC6`).
  - If zero sessions have `Responses > 0`, returns `&ErrNoSessions{Since: opts.Since != nil, Folders: searchedFolders}` (`R1.AC5`). Its `Error()` formats:
    ```
    no session with a response[ since then] in:
      <folder1>
      <folder2>
    ```
- **Strictly read-only and offline (`R1.AC7`, `R6.AC1`, `NFR2`)**: `costs.Read` opens files strictly read-only via `sessions.ReadUsage`, never touches `state/telemetry/`, never reads `team.tsv`/`state/panes.tsv`/`board/events.jsonl`, makes zero HTTP requests even when `OTEL_EXPORTER_OTLP_ENDPOINT` is set, and invokes zero external processes. When `--by` is given, `costs.ReadAttributed` reads `board/events.jsonl` and `team.tsv` strictly read-only (never `state/panes.tsv`, never `state/telemetry/cursors.json`), keeping the same zero-write, zero-lock, zero-network, and zero-subprocess guarantees.

### `--since` parsing (`R3.AC1`, `R3.AC5`)

- **`ParseSince(text, zone)`**: resolves `zone` to `view.MachineZone()` when `nil`. Validates `len(text) == 16` and parses with `time.ParseInLocation("2006-01-02 15:04", text, zone)`. Rejects empty strings, missing time parts, non-calendar dates such as `"2026-02-30 10:00"`, leading/trailing spaces, and single-digit fields with error `--since takes a local time as "YYYY-MM-DD HH:MM", not %q`.
- In `internal/cli/costs.go`, `flagVisited(c.Flags, "since")` (using `c.Flags.Visit`) distinguishes `--since` omitted from `--since ""`, so `--since ""` returns `Wrong(...)` with exit status 2 (`R3.AC5`).

### Aggregation and Markdown formatting (`R2.AC4`–`R2.AC5`, `R4`)

- **Agent label (`R2.AC4`, `R2.AC5`)**: `summary.Agent` when non-empty; otherwise the first 19 Unicode runes of `summary.File` (`filepath.Base(path)`) for `"pi"`, or the first 8 Unicode runes for `"claude"`.
- **Grouping and totals (`R4.AC1`)**: groups included sessions by `groupKey{agent, cli}` and accumulates each session into both its group `Row` and `Report.Total`: `Sessions++`, `Models[m] += n`, `Responses`, `Tools`, `Compactions`, `Output`, `CacheWrite`, `CacheRead`, `Input`, `First = min(non-nil)`, `Last = max(non-nil)`, and when `summary.Cost != nil`: `Costed++` and `Cost += *summary.Cost`.
- **Row ordering (`R4.AC1`)**: sorts `Report.Rows` by `Output` descending, then `Agent` ascending, then `CLI` ascending (`"claude" < "pi"`).
- **Models cell (`R4.AC1`, `NFR4`)**: sorts the row's `Models` entries by response count descending, breaking equal-count ties alphabetically by model name ascending, joined by `", "`.
- **Token units (`R4.AC2`, `R4.AC3`)**: if `rep.Total.Output >= 1_000_000`, selects `unit = "millions"` and formats every token cell (`Output`, `Cache written`, `Cache read`, `Input`) with `fmt.Sprintf("%.2fM", float64(n)/1e6)`; otherwise selects `unit = "thousands"` and formats with `fmt.Sprintf("%.1fK", float64(n)/1e3)`.
- **Time cells (`R4.AC7`)**: formats `First` and `Last` in `zone` (`view.MachineZone()` when `nil`) with `t.In(zone).Format("2006-01-02 15:04")`, or `""` when `nil`.
- **Cost cell (`R4.AC4`)**:
  - `row.Costed == 0`: `"?"` when `row.Sessions > 0`, else `""`;
  - `row.Costed < row.Sessions`: `fmt.Sprintf("%.2f +", normalizeZero(row.Cost))`;
  - `row.Costed == row.Sessions`: `fmt.Sprintf("%.2f", normalizeZero(row.Cost))`.
- **Table lines and whitespace collapse (`R4.AC1`)**:
  - Header: `Agent`, `CLI`, `Models`, `Sessions`, `From`, `To`, `Responses`, `Tool calls`, `Output`, `Cache written`, `Cache read`, `Input`, `Compactions`, `Cost (est.)`.
  - Separator: 14 `"---"` cells.
  - Each agent row, then `Total` row (`Agent = "Total"`, `CLI = ""`, `Models = ""`).
  - Each line is joined as `"| " + strings.Join(cells, " | ") + " |"` and every run of multiple ASCII spaces (` +`) is collapsed to a single space `" "` (so `| Total |  |  |` becomes `| Total | | |` and empty `From`/`To` collapse cleanly), matching `scripts/session-costs.py:268` byte-for-byte.
- **Footer notes (`R4.AC3`, `R4.AC5`, `R4.AC6`)**:
  - When `missing := rep.Total.Sessions - rep.Total.Costed; missing > 0`, writes:
    `\n+ %d session(s) are not in the cost: Claude Code writes the cost of a session when the session ends, and for the whole session. A session still open, or one that started before --since, has none here. ? means that none of the agent's sessions has one.\n`
  - Omitted when `missing == 0` (`R4.AC6`).
  - Always ends with:
    `\nTokens in %s. The cost is what each CLI estimated at list prices: with a subscription it is an equivalent, not a bill.\n`

### CLI registration and flags (`internal/cli/costs.go`, `R5`, `R6.AC1`–`R6.AC2`)

`internal/cli/costs.go` registers one command in `init()` via M's `register(...)` with `Order: 0` (placing `costs` after the 0.6.0 ordered commands in `factory --help` and before `help` in `factory help <role>`, sorted alphabetically among post-0.6.0 commands):
- `Path`: `[]string{"costs"}`
- `Usage`: ``costs [--by <dimensions>] [--since "YYYY-MM-DD HH:MM"] [--cwd <dir>] [--pi-sessions <dir>] [--claude-projects <dir>] [--factory <folder>]``
- `Help`: `"Print what each agent of the round used and cost as Markdown."`
- `Roles`: `[]string{anyone}` (admits all six roles: `orchestrator`, `spec`, `implementer`, `reviewer`, `tester`, `assistant`, `R5.AC4`)
- `Example`: `"factory costs"`
- `Args`: `[2]int{0, 0}` (any positional argument exits 2 with usage on stderr, `R5.AC3`)
- `Flags`: registers string flags `--by`, `--since`, `--cwd`, `--pi-sessions`, `--claude-projects` (`--factory` is inherited from `cli.Main`, `R5.AC1`, `R5.AC2`)
- `Run`:
  - Never calls `c.caller`, `c.Env.Herdr`, `c.Env.Walden`, `c.log`, or `round.Open` (`R1.AC4`, `R1.AC7`, `R5.AC5`).
  - Resolves `zone := c.zone()` (using `c.Env.Zone`, falling back to `view.MachineZone()`).
  - Checks `c.given("since")` -> `costs.ParseSince` -> `Wrong(...)` on error (`R3.AC5`).
  - Checks `c.given` on `--cwd`, `--pi-sessions`, `--claude-projects`: rejects an explicitly passed empty string `""` with `Wrong("--<name> must not be empty")`; otherwise uses `--cwd` (or `c.Factory` when omitted) as `TargetDir` (`R1.AC4`, `R5.AC1`).
  - If `c.given("by")`:
    - Calls `dims, err := costs.ParseDimensions(c.option("by"))` -> `Wrong("%v", err)` on empty or invalid dimensions before reading any folder (exit 2, empty stdout, stderr naming `--by`, allowed dimensions, and `usage: factory costs`, `R6.AC2`).
    - Runs `input, err := costs.ReadAttributed(opts)` -> `Refuse("factory costs: %v", err)` on error (exit 1, empty stdout, stderr listing searched folders when zero included sessions exist, `R1.AC5`).
    - Builds `brep := costs.BuildBreakdown(input, dims)` and writes `costs.FormatBreakdown(c.Env.Stdout, brep)` -> exit 0, empty stderr (`R6.AC1`).
  - Otherwise (`--by` omitted): runs the unchanged `costs.Read(opts)` + `costs.Format(c.Env.Stdout, rep, zone)` path -> exact default 14-column agent table (`R4.AC1`).

### Revision `cost-breakdown` (2026-12-13): opt-in breakdowns and attributed loader (`internal/costs/breakdown.go`, `R6`)

This revision keeps `internal/costs/costs.go` completely unchanged (preserving the default 14-column report and all `R1`–`R4` tests byte-for-byte) and places all opt-in breakdown logic and shared downstream helpers in `internal/costs/breakdown.go`. It consumes A's read-only API (`sessions.ReadAttributed`, `sessions.AttributedReport`, `sessions.AttributedSession`, `sessions.AttributedResponse`, `sessions.DimensionAttribution`, `sessions.AttributionNone`/`AttributionValue`/`AttributionMixed`, and `lifecycle.PhaseResolver`) without editing any file in `internal/telemetry/*` (`C1`, `C6`): zero contract changes in A are required. Importing `internal/telemetry/lifecycle` in `internal/costs` introduces no import cycle (neither `sessions` nor `lifecycle` imports `internal/costs`).

#### Exported breakdown and downstream API (`internal/costs/breakdown.go`)

```go
type FileStatus string

const (
	FileOK         FileStatus = "ok"
	FileAbsent     FileStatus = "absent"
	FileEmpty      FileStatus = "empty"
	FileUnreadable FileStatus = "unreadable"
)

type ContextStatus struct {
	Events FileStatus // board/events.jsonl
	Team   FileStatus // team.tsv
}

type Coverage struct {
	TotalSessions        int
	CostedSessions       int
	UnknownSessions      int
	OpenWithoutCostState int
	StartedBeforeSince   int
}

type AttributedInput struct {
	AbsTarget       string
	RealTarget      string
	Sessions        []sessions.AttributedSession
	SearchedFolders []string
	Context         ContextStatus
	Coverage        Coverage
	Since           bool
}

type Dimension string

const (
	DimItem  Dimension = "item"
	DimPhase Dimension = "phase"
	DimRole  Dimension = "role"
	DimModel Dimension = "model"
)

type BucketKind int

const (
	BucketNamed        BucketKind = iota // real item, phase, role, or model
	BucketUnattributed                   // (round), (none), (unassigned), or (unknown)
	BucketMixed                          // (mixed)
)

type BreakdownRow struct {
	Label           string
	Kind            BucketKind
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

type BreakdownTable struct {
	Dimension Dimension
	Rows      []BreakdownRow
	Total     BreakdownRow
}

type BreakdownReport struct {
	Dimensions      []Dimension
	Tables          []BreakdownTable
	Coverage        Coverage
	Context         ContextStatus
	SearchedFolders []string
}

func ParseDimensions(raw string) ([]Dimension, error)
func ReadAttributed(opts Options) (*AttributedInput, error)
func ComputeCoverage(sess []sessions.AttributedSession) Coverage
func BuildBreakdown(input *AttributedInput, dims []Dimension) *BreakdownReport
func SortBreakdownRows(rows []BreakdownRow)
func FormatBreakdownCost(hasKnownCost bool, cost float64, unknownSessions int) string
func FormatCoverageLine(cov Coverage) string
func FormatMissingCostNote(unknownSessions int) string
func FormatTokenFooter(totalOutput int64) (unit string, formatTokens func(int64) string, footer string)
func FormatBreakdown(w io.Writer, rep *BreakdownReport) error
```

`review-rework` (item R) imports `internal/costs` directly and reuses `ReadAttributed` (`AttributedInput`, `ContextStatus`, `Coverage`), `SortBreakdownRows`, `FormatBreakdownCost`, `FormatCoverageLine`, `FormatMissingCostNote`, and `FormatTokenFooter` without modifying `internal/costs/*` or duplicating session discovery, attribution, coverage, or formatting logic (`C6`).

#### Dimension parsing (`ParseDimensions`, `R6.AC1`, `R6.AC2`)

- Splits `raw` on `","`, trims surrounding ASCII spaces from each segment, and rejects empty `raw`, any empty segment (such as `","` or `"item,"`), or any token outside `"item"`, `"phase"`, `"role"`, `"model"`, and `"all"` with error:
  `--by takes a comma-separated list of item, phase, role, model, or all, not %q`
- Expands `"all"` in-place to `DimItem, DimPhase, DimRole, DimModel` and deduplicates repeated dimensions while preserving first-seen order (e.g., `"item,item"` -> `[item]`; `"phase,all"` -> `[phase, item, role, model]`).

#### Read-only attributed loader and context inspection (`ReadAttributed`, `R6.AC1`, `R6.AC5`, `R6.AC6`)

- Resolves `absPath, realPath, err := ResolvePaths(opts.TargetDir, lookup)` and builds `sessions.DiscoverOptions` identically to `costs.Read`.
- Inspects `filepath.Join(absPath, "board", "events.jsonl")` and `filepath.Join(absPath, "team.tsv")` strictly read-only via `inspectContextFile(path, requireUTF8)`:
  - `os.ReadFile(path)` returning `os.ErrNotExist` (or `syscall.ENOTDIR`) -> `FileAbsent`;
  - any other `os.ReadFile` error (`EISDIR`, `EACCES`, etc.), or `!utf8.Valid(data)` when `requireUTF8` is true (`team.tsv`, matching `sessions.ReadRoles`) -> `FileUnreadable`;
  - `len(bytes.TrimSpace(data)) == 0` -> `FileEmpty`;
  - otherwise -> `FileOK`.
- Calls `sessions.ReadAttributed(absPath, realPath, sessions.ReadAttributedOptions{Discover: discOpts, Since: opts.Since, IncludeSubagents: true, PhaseAt: lifecycle.PhaseResolver(absPath)})`. Never reads, locks, creates, or advances `state/telemetry/cursors.json` (`R6.AC1`, `NFR2`).
- If `len(attrRep.Sessions) == 0`, returns `&ErrNoSessions{Since: opts.Since != nil, Folders: attrRep.SearchedFolders}` (`R1.AC5`).
- Computes `Coverage` via `ComputeCoverage(attrRep.Sessions)` (`R6.AC5`):
  - `TotalSessions = len(sess)`
  - For each included session: if `s.Cost != nil`, `CostedSessions++`; else `UnknownSessions++`, incrementing `OpenWithoutCostState` when `!s.HasCostState` and `StartedBeforeSince` when `s.HasCostState` (exact, mutually exclusive, exhaustive partition: `OpenWithoutCostState + StartedBeforeSince == UnknownSessions` and `CostedSessions + UnknownSessions == TotalSessions`).

#### Independent per-dimension aggregation (`BuildBreakdown`, `R6.AC3`, `R6.AC4`, `R6.AC7`)

For each requested `dim` in `dims`, `BuildBreakdown` builds one `BreakdownTable` independently over `input.Sessions`, keying rows by `bucketKey{kind BucketKind, label string}` (preventing any literal value from colliding with special buckets):

- **Special unattributed label per dimension**: `DimItem` -> `"(round)"`, `DimPhase` -> `"(none)"`, `DimRole` -> `"(unassigned)"`, `DimModel` -> `"(unknown)"`; mixed label on all dimensions -> `"(mixed)"`.
- **pi sessions (`s.Kind == "pi"`)**: attributes each counted `resp` in `s.Responses` individually so pi's native per-response costs stay on each response's work (`R6.AC3`, `R6.AC4`, `NFR5`):
  - `DimItem`: `BucketNamed{resp.Item}` when `resp.Item != ""`, else `BucketUnattributed{"(round)"}`.
  - `DimPhase`: `BucketNamed{resp.Phase}` when `resp.Phase != ""`, else `BucketUnattributed{"(none)"}`.
  - `DimRole`: `BucketNamed{s.Role}` when `s.Role != ""`, else `BucketUnattributed{"(unassigned)"}`.
  - `DimModel`: `BucketNamed{resp.Model}` when `resp.Model != "" && resp.Model != "-"`, else `BucketUnattributed{"(unknown)"}`.
  - Adds `Responses += 1`, `Tools += resp.Tools`, `Output/CacheWrite/CacheRead/Input`, sets `HasKnownCost = true`, and adds `*resp.Cost` (or `0.0` if nil). Never increments `UnknownSessions`.
- **Claude Code sessions (`s.Kind == "claude"`)**: keeps the session's responses, tool calls, tokens, and session cost (known or unknown) together in the single bucket given by A's `DimensionAttribution` (`s.ItemAttr`, `s.PhaseAttr`, `s.RoleAttr`, or `s.ModelAttr`), preserving `agent-session-tracing` R2 AC6 (zero fabricated per-response costs) and ensuring volume and cost describe the same work:
  - `AttributionValue` -> `BucketNamed{attr.Value}`;
  - `AttributionNone` -> `BucketUnattributed{specialLabel(dim)}`;
  - `AttributionMixed` -> `BucketMixed{"(mixed)"}`.
  - Sums `Responses = len(s.Responses)`, `Tools`, `Output`, `CacheWrite`, `CacheRead`, `Input` across all counted responses in `s.Responses` (main file + folded sub-agents).
  - If `s.Cost != nil`: sets `HasKnownCost = true` and adds `Cost += *s.Cost`; else increments `UnknownSessions++` (never adding `0.00` as a known cost, `R6.AC5`).
- **Multi-phase single-item reconciliation (`R6.AC4`)**: because A computes `ItemAttr`, `PhaseAttr`, `RoleAttr`, and `ModelAttr` independently, a closed Claude Code session spending `1.00` across `spec` and `implementation` of item `X` with two models has `ItemAttr = Value("X")`, `PhaseAttr = Mixed`, `RoleAttr = Value(role)`, and `ModelAttr = Mixed`. `BuildBreakdown` therefore places `1.00` under `X` in `## By item`, `(mixed)` in `## By phase`, `role` in `## By role`, and `(mixed)` in `## By model`, with `Total = 1.00` in every table.
- **Exact reconciliation with OTLP `factory.cost.usd` (`R6.AC3`, `NFR5`)**: because `## By item` consumes A's `ClassifyDimension` / `ItemAttr` and pi's native per-response costs, it reconciles identically with OTLP `factory.cost.usd` (`X`, `Y`, `(round)`, `(mixed)`, `Total`) on every closed session that did not change attribution class after an earlier monotonic export (including reopening an already-mixed session `1.25 -> 2.00`). Only when a previously exported single-item or pure-round Claude Code session is later reopened on a different target does monotonic OTLP keep the earlier point on its original series while cursor-free `factory costs --by item` classifies the whole file as `(mixed)` with the exact same `Total` (documented in `factory-metrics-and-lifecycle` design).
- **Totals and sorting (`R6.AC7`)**: `Total` sums `Responses`, `Tools`, `Output`, `CacheWrite`, `CacheRead`, `Input`, `Cost`, and `UnknownSessions` across all rows of the table, with `Total.HasKnownCost = true` iff any row has `HasKnownCost == true` (equivalently `Coverage.CostedSessions > 0`). `SortBreakdownRows` orders `BucketNamed` before `BucketUnattributed` before `BucketMixed`; within `BucketNamed`, orders `HasKnownCost == true` before `false` (so `0.00` sorts before `?`), then descending quantized cost key `math.Round(normalizeZero(cost)*1e9)` (a transitive strict weak ordering that treats IEEE-754 decimal addition drift such as `0.10+0.20` vs `0.30` as equal across all permutations), then descending `Output`, then ascending `Label`.

#### Breakdown Markdown formatting (`FormatBreakdown`, `R6.AC1`, `R6.AC5`–`R6.AC7`)

- Selects one shared token unit across all tables in the report from `FormatTokenFooter(totalOutput)`: `%.2fM` / `"millions"` when `totalOutput >= 1_000_000`, else `%.1fK` / `"thousands"` (`R4.AC2`, `R4.AC3`, `R6.AC1`).
- For each `table` in `rep.Tables` (separated by one blank line):
  - Writes `## By <dimension>\n\n` where `<dimension>` is `item`, `phase`, `role`, or `model`.
  - Writes the 9-column header (`<Item|Phase|Role|Model>`, `Responses`, `Tool calls`, `Output`, `Cache written`, `Cache read`, `Input`, `Unknown sessions`, `Known cost (est.)`), 9-column `---` separator, each sorted `BreakdownRow`, and the `Total` row using `formatTableLine` and `FormatBreakdownCost(hasKnownCost, cost, unknownSessions)`:
    - `!hasKnownCost && unknownSessions > 0` -> `"?"` (never `"0.00"`);
    - `hasKnownCost && unknownSessions > 0` -> `fmt.Sprintf("%.2f +", normalizeZero(cost))`;
    - `hasKnownCost && unknownSessions == 0` -> `fmt.Sprintf("%.2f", normalizeZero(cost))`;
    - `!hasKnownCost && unknownSessions == 0` -> `""`.
- After the last table, writes a blank line followed by `FormatCoverageLine(rep.Coverage)`:
  `Coverage: <costed>/<total> included sessions costed (<unknown> unknown: <open> open without cost-state, <before> started before --since).`
- Context notes (`R6.AC6`):
  - If `item` or `phase` was requested and `rep.Context.Events != "" && rep.Context.Events != FileOK`: writes `\nNote: board/events.jsonl is <status>; item and phase attribution are unavailable (shown under (round) and (none)).\n`.
  - If `role` was requested and `rep.Context.Team != "" && rep.Context.Team != FileOK`: writes `\nNote: team.tsv is <status>; role attribution is unavailable (shown under (unassigned)).\n`.
  - When only `model` is requested, absent `board/events.jsonl` or `team.tsv` produces no spurious note. Treating empty zero-value `FileStatus("")` as no note also keeps direct `FormatBreakdown` unit calls safe.
- Missing-cost paragraph (`R4.AC5`, `R4.AC6`, `R6.AC5`): when `rep.Coverage.UnknownSessions > 0`, writes `\n` + `FormatMissingCostNote(rep.Coverage.UnknownSessions)` (exact wording of `R4.AC5`); omitted when `UnknownSessions == 0`.
- Ends with `\n` + token-unit/list-price footer from `FormatTokenFooter` (exact wording of `R4.AC3`).

### Revision `cost-rounding` (2026-12-14): shared exact-decimal rounding helpers and outside-the-table notes (`internal/costs/rounding.go`, `R6.AC8`–`R6.AC12`, `C6`)

Revision `cost-rounding` implements Option A without modifying `internal/costs/costs.go`, `internal/costs/costs_test.go`, `internal/cli/costs.go`, `internal/rework/*`, or `internal/cli/rework*.go`. Unrounded accumulation in `BuildBreakdown`, displayed row cells, authoritative `Total` cells, existing display precision (`%.2f`, `%.2f +`, `?`, `%.1fK`, `%.2fM`), and default `factory costs` without `--by` stay byte-identical.

#### Exported contract for `factory costs --by` and `review-rework` (`internal/costs/rounding.go`)

`review-rework` (item R) merges C's branch before its design and implementation and relies directly on these exported symbols:

```go
// RoundingEntry is one non-zero signed rounding difference on a single row or column.
type RoundingEntry struct {
	Label string // row label (e.g. "X", "Round", "Total") or column header (e.g. "Known cost (est.)", "Output")
	Diff  string // exact signed difference (e.g. "+0.01", "-0.01", "+0.1K", "-0.01M")
}

// SignedRoundingDiff returns the exact signed decimal difference
// (displayed total - sum of displayed known components) in the same displayed
// unit and precision for rendered USD ("%.2f", "%.2f +", "?", "") and token
// ("%.1fK", "%.2fM") display strings.
//
// Returns ("", false) when:
//   - total is "?", "", or malformed;
//   - components has zero parseable known values (empty slice or all "?"/"");
//   - any known component uses a different displayed unit than total;
//   - the exact integer difference is zero.
func SignedRoundingDiff(total string, components []string) (string, bool)

// TableRoundingDiffs computes all non-zero signed rounding differences for one
// rendered table across optional horizontal rows and optional vertical columns.
//
//   - headers: column header strings (used as Labels for colDiffs).
//   - rows: rendered data rows (excluding totalRow); column 0 is each row's Label.
//   - totalRow: rendered Total row (also checked horizontally when rowCheckColIndices
//     is non-empty and rowTotalColIndex is in range).
//   - rowCheckColIndices / rowTotalColIndex: when len(rowCheckColIndices) > 0 and
//     rowTotalColIndex >= 0, checks each row in rows (and totalRow if present)
//     horizontally across rowCheckColIndices against rowTotalColIndex.
//   - colCheckIndices: when len(colCheckIndices) > 0 and len(totalRow) > 0, checks
//     each selected column index vertically across rows against totalRow.
//
// Out-of-bounds indices are skipped safely without panicking.
func TableRoundingDiffs(
	headers []string,
	rows [][]string,
	totalRow []string,
	rowCheckColIndices []int,
	rowTotalColIndex int,
	colCheckIndices []int,
) (rowDiffs []RoundingEntry, colDiffs []RoundingEntry)

// FormatRoundingNote formats one outside-the-table rounding-difference sentence
// for tableHeading (for example "## By phase", "## By category", or "## By item").
//
// Returns "" when both rowDiffs and colDiffs have zero non-empty entries.
// Never starts with "Note:".
func FormatRoundingNote(tableHeading string, rowDiffs, colDiffs []RoundingEntry) string
```

#### Exact scaled-integer arithmetic (`parseDisplayValue` and `SignedRoundingDiff`)

- `parseDisplayValue(raw string) (scaled int64, kind decimalKind, ok bool)` trims whitespace and returns `ok = false` on `""` or `"?"` (never converting `?` to `0`).
- Unit detection:
  - Trailing `" +"` -> strip `" +"`, trim space, `decimalUSD` (`decimals = 2`, `scale = 100`, suffix `""`).
  - Trailing `"K"` -> strip `"K"`, `decimalK` (`decimals = 1`, `scale = 10`, suffix `"K"`).
  - Trailing `"M"` -> strip `"M"`, `decimalM` (`decimals = 2`, `scale = 100`, suffix `"M"`).
  - Otherwise -> `decimalUSD` (`decimals = 2`, `scale = 100`, suffix `""`).
- Exact parsing uses integer digits only (`whole.frac` with `len(frac) == decimals`, parsed with `strconv.ParseInt`, zero `float64` operations).
- `SignedRoundingDiff` parses `total`, sums all parseable known `components` (skipping `"?"` and `""`, returning `("", false)` on unit mismatch), returns `("", false)` when `knownCount == 0` (covering `[]` and `["?"]`), computes `delta := totalVal - sum`, returns `("", false)` when `delta == 0` (never emitting `+0.00`, `-0.00`, `+0.0K`, or `+0.00M`), and formats `delta` with an explicit `+` or `-` sign in the exact unit and precision (`+0.01`, `-0.01`, `+0.1K`, `-0.01M`).

#### Single-table dual-axis wording (`FormatRoundingNote`)

- Filters out any `RoundingEntry` with empty trimmed `Label` or `Diff`; returns `""` when nothing remains.
- Formats each axis explicitly so row labels and column headers can never be confused (even when an item ID equals `"Round"`, `"Mixed"`, or `"Total"`):
  - Rows part: `"row <Label> <Diff>"` for 1 entry, or `"rows <L1> <D1>, <L2> <D2>"` for 2+ entries.
  - Columns part: `"column <Label> <Diff>"` for 1 entry, or `"columns <L1> <D1>, <L2> <D2>"` for 2+ entries.
  - Joined with `"; "` when both axes are non-empty.
- Final sentence:
  `Rounding difference in <tableHeading> (displayed total minus sum of displayed known values): <axes>.`
  - Example (columns only, `factory costs --by phase`):
    `Rounding difference in ## By phase (displayed total minus sum of displayed known values): column Known cost (est.) +0.01.`
  - Example (dual axis, `review-rework` `## By item`):
    `Rounding difference in ## By item (displayed total minus sum of displayed known values): rows Round +0.01, Total +0.01; columns Round -0.01, Known cost (est.) +0.01.`
- Starts with `Rounding difference in `, never `Note:`, so `R6.AC6` context-note checks (`!strings.Contains(..., "Note:")` in `internal/costs/breakdown_test.go`) never collide.

#### Wiring inside `FormatBreakdown` (`internal/costs/breakdown.go`)

- As `FormatBreakdown` writes each `## By <dimension>` table, it collects the rendered data rows `renderedRows [][]string` and `totalCells []string` (already formatted with `formatTokens` and `FormatBreakdownCost`).
- Immediately after writing the table's `Total` row, it calls:
  ```go
  _, colDiffs := TableRoundingDiffs(head, renderedRows, totalCells, nil, -1, []int{3, 4, 5, 6, 8})
  if note := FormatRoundingNote("## By "+string(tbl.Dimension), nil, colDiffs); note != "" {
  	buf.WriteByte('\n')
  	buf.WriteString(note)
  	buf.WriteByte('\n')
  }
  ```
- Columns `{3, 4, 5, 6, 8}` are `Output`, `Cache written`, `Cache read`, `Input`, and `Known cost (est.)`. Exact integer columns (`Responses`, `Tool calls`, `Unknown sessions`) are not rounded.
- When `colDiffs` is empty (zero differences, unknown-only cost total with exact token sums, or synthetic 0-row tables with `Rows: nil`), `FormatRoundingNote` returns `""` and nothing is printed.
- `internal/costs/costs.go` (`Format`) is untouched, keeping default `factory costs` without `--by` byte-identical (`R6.AC9`).

### Parity with `scripts/session-costs.py`

On all valid session fixtures with matching time zone (including every table assertion of `tests/session-costs.test.sh`), `factory costs` produces byte-for-byte identical stdout to `scripts/session-costs.py`. Every intentional departure from `scripts/session-costs.py` is dictated by the approved requirements of `factory-costs`:

1. **`scripts/session-costs.py:169,189` (`minutes` and `--since` `.astimezone()`)**: Python uses process local time affected by caller's `TZ`; `factory costs` uses `Env.Zone` defaulting to `view.MachineZone()` independent of caller's `TZ` (`R3.AC1`, `R4.AC7`).
2. **`scripts/session-costs.py:265` (`row["models"].most_common()`)**: Python breaks equal-count model ties by insertion order; `factory costs` breaks equal-count ties alphabetically ascending for deterministic output (`R4.AC1`, `NFR4`).
3. **`scripts/session-costs.py:157,205` (`glob.glob`)**: Python interprets `[` and `]` in paths as glob patterns; `factory costs` uses `sessions.DiscoverFolders`/`DiscoverFiles` (`os.ReadDir` + prefix match, `R1.AC3`).
4. **`scripts/session-costs.py:180-196` (flag parsing, help, `--factory`, `--cwd` tilde, error prefix)**: Python prints `__doc__` to stdout on unknown flags, has no `--factory`, accepts single-digit `strptime` dates, does not `expanduser` `--cwd`, and prefixes errors with `session-costs:`; `factory costs` follows `internal/cli`'s contract (supports `--factory`, exits 2 with usage on stderr and empty stdout on wrong calls, strictly requires `YYYY-MM-DD HH:MM`, expands leading `~`/`~/` on `--cwd` as well as `--pi-sessions`/`--claude-projects`, and prefixes refusals with `factory costs:`, `R1.AC4`, `R1.AC5`, `R3.AC5`, `R5.AC1`–`R5.AC3`).
5. **`scripts/session-costs.py:124` (`isinstance(recorded, (int, float))`)**: Python treats `bool` as `int`; Go JSON decoding accepts only numeric `totalCostUSD` (`R2.AC7`).
6. **`scripts/session-costs.py:199-208` (symlink file deduplication & unreadable files)**: Python deduplicates `(reader, folder)` only and lets `OSError` crash; `sessions.DiscoverFiles` deduplicates underlying files by `EvalSymlinks` (`R1.AC2`) and `costs.Read` skips unreadable folders/files (`R1.AC6`, `NFR3`).

### Note for `agent-session-tracing` (item S)

`factory-costs` consumes `sessions.DiscoverFolders`, `sessions.DiscoverFiles`, `sessions.ReadUsage`, `sessions.FileRef`, `sessions.DiscoverOptions`, `sessions.UsageSummary`, and `sessions.ReadUsageOptions` exactly as specified in `.walden/specs/agent-session-tracing/design.md`, requiring zero changes to S's API. Implementation reminder for S's `ReadUsage`: ensure `when()` parses both ISO-8601 strings (with `Z`, offset, or naive UTC) and numeric epoch milliseconds (int or float, rejecting booleans), and ensure pi `compaction` and Claude `compact_boundary` lines respect `opts.Since` (matching `scripts/session-costs.py:42-52,90,113`).

## Options Considered

1. **Chosen: dedicated `internal/costs` package + thin `internal/cli/costs.go` command (matching `internal/metrics` + `internal/cli/metrics.go`) over putting all aggregation and formatting inside `internal/cli/costs.go`.** Keeps business logic, `Options.LookupEnv`, and formatters independently testable with `t.Parallel()` and zero CLI/process-env coupling, while `internal/cli/costs.go` stays a short registration and flag adapter.
2. **Chosen: keep `internal/costs/costs.go` untouched and add `internal/costs/breakdown.go` over modifying `costs.Read`/`costs.Format`.** Preserves default `factory costs` (without `--by`) and all existing `R1`–`R4` tests byte-for-byte with zero risk of regression while reusing package-private `normalizeZero` and `formatTableLine`.
3. **Chosen: delegate folder discovery, JSONL usage reading, and offline attribution to `internal/telemetry/sessions` (`DiscoverFolders`, `DiscoverFiles`, `ReadUsage`, `ReadAttributed`) and `internal/telemetry/lifecycle` (`PhaseResolver`) over duplicating session or board parsing in `internal/costs`.** Guarantees `bin/factory costs --by` and `bin/factory telemetry export` share one attribution engine and reconcile identically (`C1`, `C3`, `NFR5`) without modifying any file of item A (`internal/telemetry/*`).
4. **Chosen: inspect `board/events.jsonl` and `team.tsv` read-only inside `costs.ReadAttributed` (`ContextStatus`) over asking A to change `AttributedReport`.** Avoids a contract change in A while giving both `factory costs --by` (`R6.AC6`) and `review-rework` (item R) exact `absent`/`empty`/`unreadable` context diagnostics.
5. **Chosen: per-response attribution for pi and per-session attribution (volume + cost together) for Claude Code over splitting Claude Code responses across rows while putting cost in `(mixed)`.** Keeps every row's response/tool/token counts and cost describing the exact same work, preserves `agent-session-tracing` R2 AC6 (zero fabricated Claude Code per-response prices), and makes every numeric column (including `Unknown sessions`) strictly additive with `Total` (`R6.AC3`, `R6.AC4`, `R6.AC7`).
6. **Chosen: export `ReadAttributed`, `SortBreakdownRows`, `FormatBreakdownCost`, `FormatCoverageLine`, `FormatMissingCostNote`, and `FormatTokenFooter` in `internal/costs/breakdown.go` over keeping them package-private.** Lets `review-rework` (item R) build directly on C's attribution loader, coverage split, row sorting, and footer conventions with zero duplication and zero edits to `internal/costs/*` (`C6`).
7. **Chosen: `view.MachineZone()` via `Env.Zone` over `time.Local`, and `c.given(...)` visited checks on `--by` and `--since` over testing non-empty strings.** Keeps `From`, `To`, and `--since` independent of caller `TZ` (`R3.AC1`, `R4.AC7`) and distinguishes omitted `--by`/`--since` from explicitly empty `--by ""`/`--since ""` (exit 2, `R3.AC5`, `R6.AC2`).
8. **Chosen: exact scaled `int64` arithmetic parsed directly from rendered display strings (`internal/costs/rounding.go`) over `float64` subtraction on rounded numbers (`cost-rounding`).** Binary `float64` subtraction introduces drift (such as `0.03 - 0.02 = 0.009999999999999998`) and can disagree with `fmt.Sprintf` round-half-to-even output; parsing the already-rendered cells as exact scaled integers guarantees 100% agreement with the rendered CLI text and with an independent `math/big.Rat` decimal oracle.
9. **Chosen: one dual-axis `Rounding difference in <tableHeading> ...: rows ...; columns ....` sentence per affected table over `Note:`-prefixed lines or separate per-axis paragraphs (`cost-rounding`, `R6.AC12`).** Avoids collision with `R6.AC6` context-note `Note:` assertions, disambiguates row labels from column headers even when an item ID matches a column name (such as `Round` or `Total`), and keeps `review-rework` `## By item` concise with a single outside-the-table note.

## Simplicity And Elegance Review

- `internal/costs/costs.go` stays unchanged; all revision `cost-breakdown` logic lives in one cohesive new file `internal/costs/breakdown.go` plus a small `--by` dispatch branch in `internal/cli/costs.go`, with zero edits to `internal/telemetry/*`, `internal/tools/*`, docs, or templates.
- `internal/costs` has no mutable package state and injects `LookupEnv` through `Options` (and `Zone` in `Format`/`ParseSince`), so all package tests run in parallel under `-race`.
- Zero external processes, zero file writes, zero network calls, zero cursor reads or writes, and zero locking anywhere in the call path.
- One pure aggregation function (`BuildBreakdown`) handles all four dimensions uniformly using A's `DimensionAttribution` and one shared sorting/formatting contract reused by item R (`review-rework`).
- All signed rounding-difference math and wording live in one pure, stateless file (`internal/costs/rounding.go`) with zero `float64`, zero filesystem/env access, and direct reuse by both `FormatBreakdown` (vertical columns) and `review-rework` (vertical columns and horizontal rows).

## Failure Modes And Tradeoffs

- **Missing target folder on disk (`--cwd` pointing to a removed factory)**: `ResolvePaths` walks up parent directories for `EvalSymlinks` and preserves the trailing segments so sessions still on disk are discovered even if the factory folder was removed or moved.
- **Unreadable folder or file (`EACCES`, `EISDIR` on `bad.jsonl`, deleted mid-read)**: skipped without aborting the report (`R1.AC6`, `NFR3`). If no readable session with a response remains, exits 1 listing every searched folder (`R1.AC5`).
- **Absent, empty, or unreadable `board/events.jsonl` or `team.tsv` under `--by` (`R6.AC6`)**: `ReadAttributed` never fails or guesses item/phase/role; sessions fall back to `(round)`, `(none)`, and `(unassigned)` with exact totals preserved, and `FormatBreakdown` prints factual `Note:` line(s) for the affected requested dimensions.
- **Root test runners (`R1.AC6`, `R6.AC6`)**: `chmod 000` is bypassed by UID 0, so unreadable-file tests always include a directory in place of the file (`bad.jsonl`, `board/events.jsonl/`, `team.tsv/` — failing `os.Open`/`os.ReadFile` with `EISDIR` for every UID) and guard `0o000` file assertions with `os.Geteuid() != 0`.
- **Claude Code open session or session started before `--since` (`R2.AC8`, `R3.AC4`, `R4.AC4`, `R4.AC5`, `R6.AC5`)**: `cost-state` is absent or covers the whole session, so `Cost` is `nil` (never `0.00`), rows render `?` or `%.2f +` with `Unknown sessions`, and `Coverage:` partitions unknown sessions into open without `cost-state` (`!HasCostState`) vs started before `--since` (`HasCostState && Cost == nil`).
- **Mixed Claude Code session with unknown cost (`R6.AC5`)**: an open mixed Claude Code session lands in `(mixed)` with `Unknown sessions = 1` and `Known cost (est.) = ?` (or `1.25 +` when paired with a closed mixed session), keeping known shared amounts distinct from unknown amounts.
- **Monotonic OTLP vs cursor-free breakdown on class-changing session reopen (`R6.AC3`, `NFR5`)**: when a previously exported single-item or pure-round Claude Code session is reopened on a second item, monotonic OTLP (`factory-metrics-and-lifecycle` R17) retains the earlier point on its original series and emits only the new positive delta as `mixed`, whereas cursor-free `factory costs --by item` reads the full file without consulting `cursors.json` and places the full session total under `(mixed)`; both views always agree on the round `Total` and agree per bucket for all non-class-changing sessions (including reopening an already-mixed session `1.25 -> 2.00`).
- **Equal-count model ties (`R4.AC1`) and equal-cost breakdown ties (`R6.AC7`)**: model ties break alphabetically ascending; breakdown cost keys are quantized with `math.Round(normalizeZero(cost)*1e9)` before comparison, giving a transitive strict weak ordering that treats equal decimal sums (e.g., `0.10+0.20` vs `0.30`) as tied and breaks ties by descending `Output` then ascending `Label` for cross-run determinism (`NFR4`).
- **Synthetic zero-row tables and all-`?` component slices (`R6.AC12`)**: existing `R6.AC6` unit tests pass synthetic `BreakdownTable` values with `Rows: nil` and `Total` cost `1.00`. Returning absent (`"", false`) whenever `knownCount == 0` (empty component slice or all `?`) or when `total` is `?` or `""` prevents bogus `+1.00` notes and guarantees `?` is never treated as `0.00`.
- **Unit mismatch or out-of-bounds indices in `TableRoundingDiffs` (`R6.AC12`, `NFR3`)**: if a caller mixes `K` and `M` cells or passes an out-of-range column index, `SignedRoundingDiff` returns `("", false)` and `TableRoundingDiffs` skips out-of-range indices without panicking.
- **Independent oracle independence (`R6.AC8`–`R6.AC11`)**: production code parses cells into scaled `int64`, while CLI tests parse rendered Markdown stdout independently using `math/big.Rat` rationals so test expectations never call production rounding code.

## Verification Plan

All 44 acceptance criteria of `factory-costs` are proven in offline, deterministic, `-race`-clean Go tests with zero `time.Sleep`:
- **`internal/costs/costs_test.go`** *(unchanged)*: tests named `TestCosts_R<n>_AC<m>_<ShortName>` proving `R1`–`R4` default 14-column behavior using `t.TempDir()`, injected `Options.LookupEnv` and `Zone`, synthetic pi and Claude Code JSONL fixtures (including sub-agent files), and hand-worked expected Markdown table/row literals.
- **`internal/costs/rounding_test.go`** *(new in `cost-rounding`)*: tests named `TestCosts_R6_AC12_*` proving `SignedRoundingDiff`, `TableRoundingDiffs`, and `FormatRoundingNote` across USD (`%.2f`, `%.2f +`, `?`, `""`), token (`%.1fK`, `%.2fM`), absent boundary cases (`?` total, `""` total, `[]` against `"1.00"`, `["?"]` against `"0.01"`), unit mismatch, zero omission, and single-table dual-axis row/column formatting (including `Round` and `Total` row labels beside `Round` and `Known cost (est.)` column headers, verifying zero `Note:` prefix).
- **`internal/costs/breakdown_test.go`**: tests named `TestCosts_R6_AC<m>_<ShortName>` proving `R6.AC1`–`R6.AC11`: `ParseDimensions`, `ReadAttributed`, `ComputeCoverage`, `BuildBreakdown`, `SortBreakdownRows`, `FormatBreakdown`, independent reconciliation across `item`, `phase`, `role`, and `model`, multi-phase single-item attribution, missing-cost markers (`?` / `+`, never `0.00`), coverage split, tie-breaking, and signed rounding-difference notes (`0.014 + 0.014 -> +0.01`, `0.016 + 0.016 -> -0.01`, `0.25 + 0.05` omitted, all-zero omitted, unknown-only `?`, partial `+` under `--since`, `(round)` + `(mixed)`, and K/M boundaries `999,880` / `999,999` / `1,002,000`).
- **`internal/cli/costs_test.go`**: existing tests proving `R1`–`R5`, `R6.AC1`–`R6.AC7`, and `TestCosts_E2E_VerifyFactory` (asserting any real token rounding note such as `+0.1K` `Input` reconciles with the oracle), plus new CLI tests `TestCosts_R6_AC8_*` through `TestCosts_R6_AC11_*` running an independent `math/big.Rat` decimal oracle directly on the rendered CLI stdout strings (including the two-agent same-role `0.014 + 0.014` and `0.016 + 0.016` fixtures, default `factory costs` without `--by` byte-identity with no rounding note, `--since` with started-before-`--since` `?` session, `(round)` + `(mixed)`, K/M boundary precision, unchanged source files and `state/telemetry/cursors.json` bytes/mtimes, and zero network requests to a loopback `telemetrytest.Collector`).
- **End-to-end CLI and collector reconciliation proof (`TestCosts_E2E_VerifyFactory` in `internal/cli/costs_test.go`)**: drives the real worktree binary through `.agents/skills/verify-factory/scripts/verify-factory.sh` (`launch`, `doctor`, `exec`, `exec --allow-loopback-otel`, `cleanup`) against a loopback mock OTLP/HTTP collector (`telemetrytest.NewCollector(t)` on `127.0.0.1:0`):
  1. Pre-creates fresh sibling `<scratch>` and `<evidence>` directories under `t.TempDir()`, runs `verify-factory.sh launch --worktree <repoRoot> --scratch <scratch>` preserving host `GOCACHE`/`GOPATH` and `verify-factory.sh doctor --scratch <scratch>` asserting exit `0` and `doctor=OK`. Seeds valid synthetic `board/events.jsonl` directly under `<scratch>/round/board/` without starting `agents up` (passing `bin/factory log verify`, with `X` transitioning `spec` -> `implementation` -> `review` round 1 -> `fixes`, and `Y` in `implementation`, matching `internal/board/apply.go`) and updates `<scratch>/round/team.tsv` to match the synthetic agent names. Places the synthetic pi session (`0.25` on `X` first implementation, `0.05` on `X` post-review `fixes`, `0.20` on `Y` implementation) under `<scratch>/home/.pi/agent/sessions/<encoded-round>/...` and the closed mixed Claude Code session (`1.25` across `X` and `Y`) under `<scratch>/claude/projects/<encoded-round>/...` so both offline `bin/factory costs` and `bin/factory telemetry export` discover and read the exact same session files via `HOME=<scratch>/home` and `CLAUDE_CONFIG_DIR=<scratch>/claude`.
  2. Runs offline `bin/factory costs --by all` and default `bin/factory costs` via `verify-factory.sh exec --scratch <scratch>` (without `--allow-loopback-otel`, telemetry disabled) with `HOME=<scratch>/home` and `CLAUDE_CONFIG_DIR=<scratch>/claude`: asserts `state/telemetry/` is not created, collector receives `0` requests, `## By item` reports `X = 0.30`, `Y = 0.20`, `(mixed) = 1.25`, `Total = 1.75`, every breakdown (`item`, `phase`, `role`, `model`) reconciles independently to `Total = 1.75` (with both of `X`'s pi responses attributed to phase `"implementation"` matching `internal/board/apply.go`), and default `bin/factory costs` reconciles to `Total = 1.75`.
  3. Runs `bin/factory telemetry export` followed by `bin/factory telemetry export --final` via `verify-factory.sh exec --scratch <scratch> --allow-loopback-otel` with `HOME=<scratch>/home`, `CLAUDE_CONFIG_DIR=<scratch>/claude`, `OTEL_EXPORTER_OTLP_ENDPOINT=<col.URL>`, `FACTORY_OTEL_CAPTURE=metadata`, `NO_PROXY=127.0.0.1`, and ambient `OTEL_SDK_DISABLED`, `HTTP_PROXY`, `HTTPS_PROXY`, and `ALL_PROXY` cleared (so Claude Code's `cost-state` is exported via `ClosingPass` on `--final` and ambient host env never disables or proxies loopback delivery). Confirms collector `factory.cost.usd` matches `X = 0.30`, `Y = 0.20`, `factory.cost.attribution=mixed` (no `factory.item.id`) = `1.25`, `Total = 1.75`; asserts zero `factory.cost.estimated_usd` on every Claude Code `gen_ai.chat` span and on every `agent.turn`/`agent.session` span of both CLIs (`agent-session-tracing` R2 AC6); and asserts pi's `gen_ai.chat` span costs (`0.50`) match pi's `factory.cost.usd` subtotal rather than being added on top (no double-counting across metrics and spans). Snapshots `state/telemetry/cursors.json` bytes and mtime, runs offline `bin/factory costs --by all` again (with `HOME=<scratch>/home`, `CLAUDE_CONFIG_DIR=<scratch>/claude`, telemetry disabled), and asserts `cursors.json` is byte- and mtime-identical.
  4. Reopens the mixed Claude Code session by appending a new response on `Y` and `cost-state` `totalCostUSD: 2.00`, runs a fresh `bin/factory telemetry export --final` subprocess (process restart loading `cursors.json`, with the same isolated `HOME`/`CLAUDE_CONFIG_DIR`/loopback env and cleared `OTEL_SDK_DISABLED`/proxy vars): asserts ONLY `+0.75` is emitted on the mixed series with `startTimeUnixNano == previous timeUnixNano` and cumulative collector total is `2.50`. Runs a second fresh `bin/factory telemetry export --final` subprocess: asserts `0` new points are emitted and cumulative collector total stays `2.50`. Re-runs offline `bin/factory costs --by all` (telemetry disabled) asserting `X = 0.30`, `Y = 0.20`, `(mixed) = 2.00`, `Total = 2.50` across all breakdowns without touching `cursors.json`, and runs `verify-factory.sh cleanup --scratch <scratch> --evidence <evidence>` asserting `<scratch>` is removed, zero processes survive, and `<evidence>` is preserved.
- Repository gates: `gofmt -l`, `go vet`, `go test -race`, `GOOS=darwin go build -o /dev/null ./cmd/factory`, zero `require` in `go.mod`, `TestCommandRegistration_060Contract`, and `bash tests/lint.sh`. Full `tests/run.sh` runs once at integration (`C5`).
- Characterization check: `internal/costs/costs.go` and `internal/cli/costs.go` are unchanged in `cost-rounding`; the only existing symbol edited is `internal/costs/breakdown.go#FormatBreakdown`, which is already directly exercised by `internal/costs/breakdown_test.go` (`TestCosts_R6_AC1_*` through `TestCosts_R6_AC7_*`, including 0-row synthetic tables at lines 1104–1162) and `internal/cli/costs_test.go` (`TestCosts_E2E_VerifyFactory`), so no extra characterization proof is needed.

### Testability Matrix

Mode: **review of the drafted design** (updated for revision `cost-rounding`). Language and toolchain: **Go 1.22** (`go.mod`, toolchain Go 1.26, stdlib only). Footprint: `internal/costs/costs.go` (existing, unchanged), `internal/costs/breakdown.go` (existing, calling rounding helpers in `FormatBreakdown`), `internal/costs/rounding.go` (new), `internal/cli/costs.go` (existing, unchanged), `internal/telemetry/sessions/discover.go` (`DiscoverFolders`, `DiscoverFiles`, `ReadUsage`, `FileRef`, `DiscoverOptions`, `UsageSummary`, `ReadUsageOptions`, existing, read-only), `internal/telemetry/sessions/attribution.go` (`ReadAttributed`, `ReadAttributedOptions`, `AttributedReport`, `AttributedSession`, `AttributedResponse`, `DimensionAttribution`, `AttributionNone`/`AttributionValue`/`AttributionMixed`, existing, read-only), `internal/telemetry/lifecycle/sample.go#PhaseResolver` (existing, read-only), `internal/view/machinezone.go#MachineZone` (existing, read-only), `internal/cli/{cli,commands,help,perm}.go` and `internal/cli/{register_test,help_test}.go` (existing, read-only), `.agents/skills/verify-factory/scripts/verify-factory.sh` (existing, read-only), `internal/herdr/herdrtest` and `internal/telemetry/telemetrytest` (existing test doubles).

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | scratch factory path containing a dot; pi & Claude files under scratch `HOME` beside another path's files; second run with `CLAUDE_CONFIG_DIR` via `Options.LookupEnv` | `Report` and formatted stdout | only factory's sessions in each run; Claude read from `CLAUDE_CONFIG_DIR` | example | inner loop | controllability (`HOME`/`CLAUDE_CONFIG_DIR`): closed by `Options.LookupEnv` |
| `R1.AC2` | symlinked factory path; one file in link folder, one in real folder, plus symlinked duplicate session file | `Report.Rows` and `Sessions` count | both distinct files included; duplicate symlinked file counted once | example | inner loop | none |
| `R1.AC3` | target path with encoded Claude name > 200 chars containing `[` and `]`; session under `<first200>-hash/` | `Report.Rows` | session found and counted | example | inner loop | none |
| `R1.AC4` | `cli.Main` with `--cwd` (directory without `team.tsv`, also `~/...`), `--pi-sessions ~/...`, `--claude-projects ~/...` | exit 0; stdout | overrides `--factory` and defaults, reads only specified dirs | example | inner loop | controllability (`HOME`): closed by `Options.LookupEnv` / `t.Setenv` |
| `R1.AC5` | empty folders; zero-response session file; `--since` after all responses (including >200-char missing Claude prefix) | exit 1; stdout; stderr | empty stdout; stderr names `no session with a response` (`since then` with `--since`) and lists pi & Claude folders | example | inner loop | none |
| `R1.AC6` | `bad.jsonl` dir (and `0o000` file when `os.Geteuid() != 0`) beside valid file with corrupt JSON + JSON array lines | exit 0; stdout | skips bad entries/lines; reports valid session's responses | example | inner loop | controllability (root `chmod 000`): closed by `bad.jsonl` dir + non-root `0o000` |
| `R1.AC7` | `cli.Main` with `OTEL_EXPORTER_OTLP_ENDPOINT` pointing to `telemetrytest.Collector`, `&herdrtest.Fake{}`, file snapshot before/after | file bytes/mtimes; `state/telemetry/`; collector requests; fake Herdr calls | all identical; `state/telemetry/` absent; 0 HTTP requests; 0 Herdr calls | example | inner loop | controllability/observability (network/Herdr/FS): closed by platform controls (`telemetrytest.Collector`, `herdrtest.Fake`, file snapshot) |
| `R2.AC1` | pi file with `model_change`, user msg, 2 assistant msgs (one `cost.total` object + `toolCall` + ISO ts, one numeric `cost` + per-msg `model` + epoch-ms ts, one missing model -> `-`), and `compaction` | formatted row | exact hand-worked responses, tools, 4 token cols, compactions, models, `From`, `To`, cost | example | inner loop | none |
| `R2.AC2` | Claude file with 2-line response sharing `message.id` `m1` (text + `tool_use`), `m2` with 2 `tool_use`, line without `message.id`, `<synthetic>` line, `compact_boundary` | formatted row | 3 responses (`m1` once, `m2`, no-id), 3 tool calls, `m1` tokens once, 1 compaction, `<synthetic>` excluded | example | inner loop | none |
| `R2.AC3` | Claude `s1.jsonl` + `s1/subagents/agent-a1.jsonl` with `isSidechain: true`, model `claude-small`, different `agentName` and `cost-state` | formatted row | `1` session under parent's `agentName`; sub-agent response/tokens/model folded; sub-agent `agentName`/`cost-state` ignored | example | inner loop | none |
| `R2.AC4` | pi session with two `session_info` lines (renamed); Claude session with `agentName` `t-reviewer` | row `Agent` cell | second pi name; `t-reviewer` | example | inner loop | none |
| `R2.AC5` | unnamed pi `2026-11-20T10-00-00_abc.jsonl`; unnamed Claude `feedc0de-1111-2222-3333-444455556666.jsonl` | row `Agent` cell | `2026-11-20T10-00-00` (19 chars); `feedc0de` (8 chars) | example | inner loop | none |
| `R2.AC6` | session with only user msg, compaction, `cost-state`, and session with only responses before `--since` beside a valid session | table rows, `Total`, footer | excluded from rows, `Sessions`, `Compactions`, and uncosted count | example | inner loop | none |
| `R2.AC7` | closed Claude session with two `cost-state` lines (and a boolean `totalCostUSD` contrast) | `Cost (est.)` cell | last numeric `totalCostUSD`; boolean ignored | example | inner loop | none |
| `R2.AC8` | open Claude session (no `cost-state`) alone and paired with closed session; pi session with zero-cost response | `Cost (est.)` cell | `?` alone, `4.00 +` paired; pi prints `0.00` | example | inner loop | none |
| `R3.AC1` | `--since "2026-11-20 12:30"` with responses & compactions before, at exact minute, after, and with invalid timestamp | formatted table | keeps >= cutoff only; drops earlier and invalid-ts responses/compactions; drops sessions with 0 kept | example | inner loop | controllability (time zone): closed by `Zone` parameter / `Env.Zone` |
| `R3.AC2` | pi session spanning `--since` with per-response costs before and after | `Cost (est.)` cell | sum of post-`--since` response costs only | example | inner loop | none |
| `R3.AC3` | closed Claude session whose earliest response (incl. sub-agents) is >= `--since` | `Cost (est.)` cell | includes `totalCostUSD` | example | inner loop | none |
| `R3.AC4` | closed Claude session with response before `--since` and responses after `--since` | row tokens & `Cost (est.)` cell | post-`--since` tokens included; cost is `?` (or `+`) | example | inner loop | none |
| `R3.AC5` | `cli.Main` with `--since yesterday`, `--since 2026-11-20`, `--since "2026-02-30 10:00"`, `--since ""` | exit code; stdout; stderr | exit 2; empty stdout; stderr names `--since`, `YYYY-MM-DD HH:MM`, `usage: factory costs` | example | inner loop | none |
| `R4.AC1` | default `factory costs` (without `--by`) on mixed pi + Claude + sub-agent + unnamed fixture, plus equal-count model tie & equal-output agent tie | full stdout; stderr | byte-for-byte match against hand-worked expected 14-col Markdown table, empty stderr | example | inner loop | oracle (post-E parity): closed by hand-worked golden literals matching `scripts/session-costs.py` |
| `R4.AC2` | fixtures with total output = `1,000,000`, `999,999`, and `500,000` | token cells | `1.00M` for `1,000,000`; `1000.0K` for `999,999`; `500.0K` for `500,000` | example | inner loop | none |
| `R4.AC3` | runs in millions and in thousands | final paragraph of stdout | blank line + exact `Tokens in millions.` / `Tokens in thousands.` sentence | example | inner loop | none |
| `R4.AC4` | all-costed row, mixed costed/uncosted row, uncosted-only row, and `Total` | `Cost (est.)` cells | `4.25`, `4.00 +`, `?`, and `Total` matching rule | example | inner loop | none |
| `R4.AC5` | fixture with 1 uncosted Claude session (and one with 2) | paragraph between table and `Tokens in` | blank line + exact `+ 1 session(s) are not in the cost: ...` text | example | inner loop | none |
| `R4.AC6` | all-costed fixture (pi only, and closed Claude only) | full stdout | no line starting with `+ ` | example | inner loop | none |
| `R4.AC7` | compiled binary run in child processes with `TZ=UTC` vs `TZ=Asia/Tokyo`; in-process `Env.Zone` `Europe/Rome` vs `UTC`; session with no valid response timestamp | stdout bytes; `From`/`To` cells | `TZ` runs byte-identical; `Europe/Rome` shifts `From`/`To`/`--since` by +1h with identical sums; no-ts row has empty `From`/`To` | example | inner loop | controllability (`Zone` & `TZ`): closed by `Zone` parameter / `Env.Zone` + compiled-binary `TZ` subprocess check |
| `R5.AC1` | `cli.Main` with `--factory <other>` from a different `Exe` path and no `--cwd` | exit 0; stdout | reads sessions encoded for `<other>` | example | inner loop | none |
| `R5.AC2` | `cli.Main` with `costs --help` and `costs -h`, no session folders present (`internal/cli/costs.go#init`) | exit 0; stdout; stderr | empty stderr; stdout starts with `usage: factory costs` and lists all 6 options (`--by`, `--since`, `--cwd`, `--pi-sessions`, `--claude-projects`, `--factory`) | example | inner loop | none |
| `R5.AC3` | `cli.Main` with `costs --json`, `costs --since`, `costs --by`, `costs extra` | exit 2; stdout; stderr | empty stdout; stderr names problem and `usage: factory costs` | example | inner loop | none |
| `R5.AC4` | `factory --help`, `factory help <role>` for all 6 roles, `TestCommandRegistration_060Contract`, `TestCommands_R11_AC4_HelpWithExamples`, `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` | stdout; test results | `costs` listed in top help and all 6 role helps with valid example; 0.6.0 contract untouched | example | inner loop | observability (CLI wiring): closed by `internal/cli/costs_test.go` + existing M contract tests |
| `R5.AC5` | `cli.Main` with `HERDR_PANE_ID` set to registered agent pane, foreign pane, and unset, with `&herdrtest.Fake{}` | exit 0; stdout; fake Herdr calls | identical report for all 3; 0 Herdr calls | example | inner loop | none |
| `R6.AC1` | `cli.Main` (`internal/cli/costs.go#runCosts`) with `--by item`, `--by item,phase`, `--by item,item`, `--by all`, and without `--by`; pre-existing `state/telemetry/cursors.json` + absent `state/telemetry/` run; `OTEL_EXPORTER_OTLP_ENDPOINT` pointing to `telemetrytest.Collector` | exit 0; stdout sections/units/footer; stderr; `cursors.json` & session file snapshot; collector requests | deduplicated `## By <dim>` tables in first-seen order; exact default 14-col table when `--by` omitted; `cursors.json` & session files untouched; 0 HTTP requests | example | inner loop | controllability/observability (cursor immutability & zero network): closed by platform controls (`telemetrytest.Collector`, file bytes/mtime snapshot) |
| `R6.AC2` | `cli.Main` (`internal/costs/breakdown.go#ParseDimensions`) with `--by ""`, `--by agent`, `--by item,unknown`, `--by ,`, `--by item,` | exit code; stdout; stderr | exit 2; empty stdout; stderr names `--by`, `item`, `phase`, `role`, `model`, `all`, and `usage: factory costs` | example | inner loop | none |
| `R6.AC3` | closed pi (`0.25` X impl, `0.05` X fixes, `0.20` Y) + mixed Claude (`1.25` across X & Y, reopened at `2.00`) + pure-round Claude (`0.40`) via `costs.ReadAttributed`/`BuildBreakdown` AND via `verify-factory.sh` + loopback mock OTLP collector across `telemetry export` / `telemetry export --final` cycles & restart with isolated `HOME`/`CLAUDE_CONFIG_DIR` and scrubbed `OTEL_SDK_DISABLED`/proxy vars | `## By item` stdout rows & `Total`; collector `factory.cost.usd`, `gen_ai.chat`, and `agent.turn`/`agent.session` spans | `X = 0.30`, `Y = 0.20`, `(mixed) = 1.25`, `Total = 1.75` (`(round) = 0.40` separate); reopen -> `--final` emits only `+0.75` (`startTimeUnixNano == previous timeUnixNano`), second `--final` emits `0`, CLI & collector `(mixed) = 2.00`, `Total = 2.50`; 0 fabricated Claude or `agent.turn`/`agent.session` span cost; pi span costs (`0.50`) not double-counted | end-to-end | checkpoint | controllability/observability (compiled binary + OTLP export parity + isolation): closed by platform controls (`verify-factory.sh` + `telemetrytest.NewCollector` on `127.0.0.1:0` + isolated `HOME`/`CLAUDE_CONFIG_DIR` & cleared `OTEL_SDK_DISABLED`/proxy env) |
| `R6.AC4` | closed Claude session (`1.00`) spanning `spec` and `implementation` of `X` with 2 models (main + sub-agent), `team.tsv` role (and unlisted agent), plus pi spanning 2 phases/models (`internal/costs/breakdown.go#BuildBreakdown`) | `## By item`, `## By phase`, `## By role`, `## By model` tables & `AttributedResponse.Cost` | `X = 1.00` in item, `(mixed) = 1.00` in phase (never solely final phase), role = `1.00` in role, `(mixed) = 1.00` in model; every `Total = 1.00`; nil Claude per-response cost | example | inner loop | none |
| `R6.AC5` | costed pi (`0.30` on `X`), open Claude without `cost-state` on `X`, closed mixed Claude (`1.25` across `X` & `Y`), closed Claude starting before `--since` on `Z`, plus open mixed Claude (`internal/costs/breakdown.go#ComputeCoverage`, `FormatBreakdown`) | row `Unknown sessions` & `Known cost (est.)`, `Coverage:` line, `+ N session(s)...` paragraph | `X` = `0.30 +` (`1` unknown), `(mixed)` = `1.25` (`0` unknown), `Z` = `?` (`1` unknown, never `0.00`); exact `Coverage:` costed/total, open-without-cost-state, started-before-`--since` counts | example | inner loop | none |
| `R6.AC6` | `cli.Main --by all` (and `--by model`) on sessions with `Item X:` prompts & `wt/repo/core/a.go` paths when `board/events.jsonl` and `team.tsv` are absent, empty, or unreadable (dir + non-root `0o000`, `internal/costs/breakdown.go#ReadAttributed`) | exit 0; breakdown rows & `Total`; `Note:` lines | all work under `(round)`, `(none)`, `(unassigned)` (never `X`); exact totals preserved; factual `Note:` printed for affected dimensions; no spurious note for `--by model` | example | inner loop | controllability (root `chmod 000`): closed by dir in place of `events.jsonl`/`team.tsv` + non-root `0o000` |
| `R6.AC7` | fixture with tied known costs (`0.10+0.20` vs `0.30`) and multi-permutation tie ordering, `0.00` pi, unknown-only Claude `?`, round/unattributed work, and mixed work (`internal/costs/breakdown.go#SortBreakdownRows`, `BuildBreakdown`) | row order across permutations and column sums vs `Total` across all 4 dimensions | deterministic strict weak order via quantized `math.Round(normalizeZero(cost)*1e9)` keys (named costed desc -> `0.00` -> named `?` -> special unattributed -> `(mixed)` -> `Total`); integer columns exact and rounded columns show authoritative unrounded sums | example | inner loop | none |
| `R6.AC8` | `cli.Main --by all` on 2 distinct pi agents sharing 1 `team.tsv` role recording `0.014` each (and second run `0.016` each) on different models and phases of `X` plus token rounding discrepancies, with `telemetrytest.Collector` and file/cursor snapshot (`internal/costs/breakdown.go#FormatBreakdown`, `rounding.go`) | rendered CLI stdout tables and outside-the-table `Rounding difference in ...` lines; file/cursor snapshot; collector requests | `## By phase` & `## By model` print `+0.01` (`-0.01` on `0.016`); `## By item` & `## By role` print no cost rounding note; token columns reconciled; independent `math/big.Rat` oracle on rendered stdout matches every printed difference; 0 rounding rows inside tables; 0 file/cursor writes and 0 HTTP requests | differential | inner loop | oracle (independent decimal math): closed by `math/big.Rat` oracle parsing rendered CLI stdout |
| `R6.AC9` | `cli.Main --by all` on `0.25 + 0.05` exact-sum fixture and `0.00 + 0.00` all-zero fixture; default `cli.Main` (without `--by`) on the two-agent `0.014 + 0.014` fixture (`internal/costs/costs.go#Format`, `breakdown.go#FormatBreakdown`) | full CLI stdout | zero `Rounding difference` lines on exact-sum and all-zero `--by all`; default `factory costs` without `--by` shows two `0.01` rows vs `Total` `0.03` and stays byte-identical with zero rounding note | example | inner loop | none |
| `R6.AC10` | `cli.Main --by item` on (a) unknown-only `?` table, (b) `--since` with `0.01 +` (`0.014` + open Claude) + `0.01` (`0.014`) + `?` (started-before-`--since` Claude) vs `Total` `0.03 +`, (c) `0.30 +` and `?` vs `0.30 +`, and (d) `(round)` `0.014` + `(mixed)` `0.014` vs `0.03` (`internal/costs/breakdown.go#FormatBreakdown`, `rounding.go`) | rendered CLI stdout tables, rounding notes, `Coverage:`, missing-cost note, footer | (a) no cost rounding note (tokens still reconciled); (b) `+0.01` for `Known cost (est.)` with exact `?`/`+`/`Unknown sessions`/`Coverage:` split; (c) no cost rounding note; (d) `+0.01` for `Known cost (est.)`; verified by `math/big.Rat` oracle | differential | inner loop | oracle (independent decimal math): closed by `math/big.Rat` oracle parsing rendered CLI stdout |
| `R6.AC11` | `cli.Main --by item` on fixtures totaling `999,880` (`499.9K + 499.9K` vs `999.9K`), `999,999` (`499.9K + 500.1K` vs `1000.0K`), and `1,002,000` (`0.33M * 3` vs `1.00M`) output tokens (`internal/costs/breakdown.go#FormatBreakdown`, `rounding.go`) | rendered CLI stdout token cells and rounding notes | `999,880` prints `+0.1K` for `Output`; `999,999` omits `Output` rounding note; `1,002,000` prints `+0.01M` for `Output`; verified by `math/big.Rat` oracle | differential | inner loop | oracle (independent decimal math): closed by `math/big.Rat` oracle parsing rendered CLI stdout |
| `R6.AC12` | direct calls to `costs.SignedRoundingDiff`, `costs.TableRoundingDiffs`, and `costs.FormatRoundingNote` (`internal/costs/rounding.go`) on USD/token strings, zero diffs, `?` total, `""` total, `[]` vs `"1.00"`, `["?"]` vs `"0.01"`, unit mismatch, and single-table dual-axis rows (`Round`, `Total`) + columns (`Round`, `Known cost (est.)`) | returned `(diff, ok)`, `(rowDiffs, colDiffs)`, and formatted note string | exact `+0.01`, `-0.01`, `+0.1K`, `-0.01M`; `("", false)` for zero, `?`, `""`, `[]`, `["?"]`, mismatch; single sentence naming table, `rows ...; columns ...`, never starting with `Note:` | contract | inner loop | none |

Gap lines:

- `R1.AC1`, `R1.AC4`: controllability gap (`HOME` and `CLAUDE_CONFIG_DIR` from process env would read real user sessions and block `t.Parallel()`). Proposed change: `Options.LookupEnv` in `internal/costs/costs.go` passed to `sessions.DiscoverOptions.LookupEnv` and `ExpandTilde` (Architecture, "Core package API"); platform control `t.Setenv` in `internal/cli/costs_test.go`. State: **accepted**.
- `R1.AC6`, `R6.AC6`: controllability gap (`chmod 000` is ignored under UID 0). Proposed change: platform control — always include directories in place of unreadable files (`bad.jsonl`, `board/events.jsonl/`, `team.tsv/`, failing `os.Open`/`os.ReadFile` for every UID) plus `0o000` unreadable file checks guarded by `os.Geteuid() != 0` (Verification Plan). State: **accepted**.
- `R1.AC7`, `R6.AC1`: controllability/observability gap (proving zero HTTP requests, zero Herdr calls, and zero FS or `cursors.json` mutations). Proposed change: platform control — point `OTEL_EXPORTER_OTLP_ENDPOINT` at `telemetrytest.NewCollector(t)`, inject `&herdrtest.Fake{}` via `cli.Env.Herdr`, and snapshot file paths/bytes/mtimes (including pre-existing `state/telemetry/cursors.json`) before and after (Verification Plan). State: **accepted**.
- `R3.AC1`, `R4.AC7`: controllability gap (testing machine timezone independently of host OS and caller `TZ`). Proposed change: `Zone` parameter (`nil` -> `view.MachineZone()`) wired from `cli.Env.Zone` in `internal/costs/costs.go` and `internal/cli/costs.go` for deterministic `Europe/Rome` vs `UTC` tests, plus a compiled-binary subprocess test comparing `TZ=UTC` and `TZ=Asia/Tokyo` (Architecture, Verification Plan). State: **accepted**.
- `R4.AC1`: oracle gap (exact parity with `scripts/session-costs.py` must stay runnable after `scripts/session-costs.py` is removed). Proposed change: hand-worked golden Markdown literals matching `tests/session-costs.test.sh` embedded directly in `internal/costs/costs_test.go` (Verification Plan). State: **accepted**.
- `R5.AC4`: observability gap (proving per-file registration preserves 0.6.0 help outputs while adding `costs` to all 6 roles). Proposed change: platform control — `internal/cli/costs_test.go` asserting `factory --help` and `factory help <role>` for all 6 roles alongside M's `TestCommandRegistration_060Contract` and `help_test.go` contract tests (Verification Plan). State: **accepted**.
- `R6.AC3`: controllability/observability gap (proving compiled worktree `bin/factory costs --by all` reconciles with real `bin/factory telemetry export` / `telemetry export --final` cycles, process restart, and `cursors.json` immutability without touching live Herdr or collectors, and without ambient `OTEL_SDK_DISABLED` or proxy env interfering). Proposed change: platform control — `TestCosts_E2E_VerifyFactory` in `internal/cli/costs_test.go` driving `.agents/skills/verify-factory/scripts/verify-factory.sh` (`launch`, `doctor`, `exec`, `exec --allow-loopback-otel`, `cleanup`) against `telemetrytest.NewCollector(t)` on `127.0.0.1:0` with isolated `HOME`/`CLAUDE_CONFIG_DIR`, `NO_PROXY=127.0.0.1`, and ambient `OTEL_SDK_DISABLED`/proxy vars cleared (Verification Plan; inner-loop unit tests in `internal/costs/breakdown_test.go` also prove `R6.AC3` directly). State: **accepted**.
- `R6.AC8`, `R6.AC10`, `R6.AC11`: oracle gap (verifying signed rounding differences on rendered CLI output without trusting `internal/costs/rounding.go`). Proposed change: independent decimal oracle in `internal/cli/costs_test.go` using Go stdlib `math/big.Rat` parsing Markdown `| ... |` tables and `Rounding difference in ...` lines directly from rendered CLI stdout (Verification Plan). State: **accepted**.

No proposed change was rejected. No criterion is unverifiable.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `ExpandTilde`, `ResolvePaths`, `costs.Read`, `costs.ReadAttributed`, `sessions.DiscoverFolders`/`DiscoverFiles`, `ErrNoSessions`; `TestCosts_R1_AC*` |
| `R2` | `sessions.ReadUsage` (`IncludeSubagents: true`), `costs.Aggregate` agent labeling and zero-response filtering; `TestCosts_R2_AC*` |
| `R3` | `costs.ParseSince`, `c.given("since")` check in `internal/cli/costs.go`, `sessions.ReadUsage` and `sessions.ReadAttributed` `Since` and Claude `Started` gating; `TestCosts_R3_AC*` |
| `R4` | `costs.Aggregate`, `costs.Format` (unchanged default 14-column report when `--by` is omitted: grouping, sorting, `Models` tie-break, `M`/`K` threshold, cost markers, space collapse, footer notes, `Zone`/`view.MachineZone()`); `TestCosts_R4_AC*` |
| `R5` | `internal/cli/costs.go` (`register(...)`, `Roles: []string{anyone}`, flags including `--by`, `Wrong`/`Refuse`, zero `caller()`/Herdr calls); `TestCosts_R5_AC*` |
| `R6` | `internal/costs/breakdown.go` (`ParseDimensions`, `ReadAttributed`, `ComputeCoverage`, `BuildBreakdown`, `SortBreakdownRows`, `FormatBreakdown`), `internal/costs/rounding.go` (`RoundingEntry`, `SignedRoundingDiff`, `TableRoundingDiffs`, `FormatRoundingNote`), `internal/cli/costs.go` (`--by` dispatch); `TestCosts_R6_AC*` and `TestCosts_E2E_VerifyFactory` |
| `NFR1` | Go standard library only (`go.mod` zero `require`), `gofmt`, `go vet`, `GOOS=darwin go build`, `-race`, injected `Zone` (zero `time.Sleep`) |
| `NFR2` | Read-only `os.Open`/`os.ReadFile` via `sessions.ReadUsage`, `sessions.ReadAttributed`, `lifecycle.PhaseResolver`, and `inspectContextFile`; pure stateless `rounding.go`; zero writes/locks/network/subprocesses/cursor mutations; `TestCosts_R1_AC7_`, `R5.AC2`, `R5.AC5`, `R6.AC1`, `R6.AC8`, `R6.AC12` |
| `NFR3` | Graceful skipping of unreadable dirs/files, corrupt/non-object JSONL lines, and absent/empty/unreadable `board/events.jsonl` or `team.tsv`; safe bounds/parse handling in `rounding.go`; `TestCosts_R1_AC5_`, `R1.AC6`, `R6.AC6`, `R6.AC12` |
| `NFR4` | Unchanged default 14-column output (`internal/costs/costs.go` untouched) and deterministic breakdown sorting, authoritative totals, and exact outside-the-table rounding notes (`SortBreakdownRows`, `rounding.go`); `TestCosts_R2_AC*`, `R3.AC*`, `R4.AC*`, `R6.AC7`–`R6.AC12` |
| `NFR5` | Independent breakdown reconciliation against round totals via `ReadAttributed` and exact outside-the-table rounding notes without moving cents or changing `Total`, `(mixed)` distinct from `(round)`/`(none)`/`(unassigned)`/`(unknown)` and from unknown `?`/`+`, zero fabricated Claude Code per-response prices, offline without telemetry; `TestCosts_R6_AC*`, `TestCosts_E2E_VerifyFactory` |
| `C1` | Depends on `command-registration`, `agent-session-tracing`, `factory-metrics-and-lifecycle`, and `.agents/skills/verify-factory/`, all already present on `origin/main`; revision `cost-rounding` has no pending upstream merge dependency |
| `C2` | Standard library only (`go.mod` zero `require`); no committed binary |
| `C3` | `HOME` and `CLAUDE_CONFIG_DIR` only, shared with `agent-session-tracing` |
| `C4` | Synthetic JSONL fixtures in `t.TempDir()`, no real sessions, paths, secrets, hosts, or vendors |
| `C5` | `gofmt`, `go vet`, `go test -race`, `tests/lint.sh`; full `tests/run.sh` at integration |
| `C6` | `internal/telemetry/*`, `internal/tools/*`, `internal/rework/*`, `internal/cli/rework*.go`, `SKILL.md`, `README.md`, `references/`, roles, templates, and `CHANGELOG.md` left untouched; `internal/costs/breakdown.go` and `internal/costs/rounding.go` export `ReadAttributed`, `AttributedInput`, `ContextStatus`, `Coverage`, `SortBreakdownRows`, `FormatBreakdownCost`, `FormatCoverageLine`, `FormatMissingCostNote`, `FormatTokenFooter`, `RoundingEntry`, `SignedRoundingDiff`, `TableRoundingDiffs`, and `FormatRoundingNote` for `review-rework` (item R) |

### Shared files

**Round `wf-r11` shared files and merge order (revision `cost-rounding`, item C):**

- **Merge order:** **C merges before R (`review-rework`)**. C has no pending upstream merge dependency (`origin/main` already contains all `C1` dependencies). Before R's design, proofs, and implementation, R merges C's branch (`git merge --no-ff`) to consume C's exported rounding API.
- **Owned exclusively by C (`cost-rounding`):**
  - `.walden/specs/factory-costs/*`
  - `internal/costs/rounding.go` *(new)* and `internal/costs/rounding_test.go` *(new)*
  - `internal/costs/breakdown.go` and `internal/costs/breakdown_test.go`
  - `internal/cli/costs_test.go`
- **Explicitly untouched by C:**
  - `internal/costs/costs.go` and `internal/costs/costs_test.go` (default `factory costs` without `--by` stays byte-identical)
  - `internal/cli/costs.go` (no CLI flag or help text change)
  - `internal/rework/*` and `internal/cli/rework*.go` (owned exclusively by item R)
  - `internal/round/*`, `internal/status/*`, `internal/serve/*` (owned by H and S; zero overlap with C)
  - `internal/telemetry/*`, `internal/tools/*`, `.agents/skills/verify-factory/*`, `SKILL.md`, `README.md`, `references/`, roles, templates, and `CHANGELOG.md` (untouched by C; V owns the verify skill audit and L owns release/changelog)
- **Exported contract consumed read-only by R (`review-rework`, merged after C):**
  - `internal/costs/rounding.go`: `RoundingEntry`, `SignedRoundingDiff`, `TableRoundingDiffs`, `FormatRoundingNote`
  - `internal/costs/breakdown.go`: `ReadAttributed`, `AttributedInput`, `FileStatus`, `ContextStatus`, `Coverage`, `ComputeCoverage`, `BucketKind`, `BreakdownRow`, `SortBreakdownRows`, `FormatBreakdownCost`, `FormatCoverageLine`, `FormatMissingCostNote`, `FormatTokenFooter`
  - `internal/costs/costs.go`: `Options`, `ErrNoSessions`, `ParseSince`, `ResolvePaths`, `ExpandTilde`
