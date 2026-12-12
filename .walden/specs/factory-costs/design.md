---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-11T20:39:25Z
last_modified: 2026-12-11T20:39:25Z
approved_fingerprint: sha256:44a7d65f30732a737a71ce9d207aa1231727ed59ccd2b1003346a891b2f4e82d
source_requirements_approved_at: 2026-12-11T19:21:45Z
source_requirements_fingerprint: sha256:35068922b142a865d90183e0ee7820776be0debd1c78f4a4566d20131cee3b24
---

# Feature Design

## Architecture

`factory-costs` adds the read-only `bin/factory costs` command using only the Go standard library (`go.mod` stays at `go 1.22` with zero `require`). It reuses the shared session-folder discovery and read-only session reader exported by `agent-session-tracing` (`internal/telemetry/sessions`) and registers itself through the per-file `register(...)` contract of `command-registration` (`internal/cli`), editing zero existing Go, Python, test, or documentation files (`C1`, `C2`, `C6`).

<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-11 -->

### Package layout

| File | Responsibility |
| --- | --- |
| `internal/costs/costs.go` | Read-only cost reader, aggregation, `--since` parser, tilde/path resolution, and Markdown table formatter (`Options`, `Row`, `Report`, `ErrNoSessions`, `ParseSince`, `ExpandTilde`, `ResolvePaths`, `Read`, `Aggregate`, `Format`) |
| `internal/costs/costs_test.go` | Unit and file-backed tests for discovery, tilde/symlink/>200-char/unreadable handling, pi/Claude/sub-agent usage reading, `--since`, grouping, sorting, units, cost markers, and footer notes |
| `internal/cli/costs.go` | Self-registering `costs` command (`init()` calling `register(...)`, `Roles: []string{anyone}`, flags `--since`, `--cwd`, `--pi-sessions`, `--claude-projects`, plus inherited `--factory`) |
| `internal/cli/costs_test.go` | CLI tests via `cli.Main` and a compiled binary covering `--factory`, `--help`/`-h`, wrong calls, role help & 0.6.0 registration contract, caller permissions (zero Herdr calls), read-only/offline guarantees, and `TZ` independence |

Data flow follows the same separation as `internal/metrics` + `internal/cli/metrics.go`:

```
cli.Main("costs", ...)
  │  validates flags (--since visited check, --cwd, --pi-sessions, --claude-projects, --factory)
  │  resolves zone = Env.Zone (nil -> view.MachineZone()); never calls caller(), Herdr, or round.ReadLog()
  ▼
costs.Read(Options)
  ├─ ResolvePaths(TargetDir)           -> absPath, realPath (prefix-walk EvalSymlinks for missing leaves)
  ├─ sessions.DiscoverFolders(...)     -> deduplicated searched folder list (for ErrNoSessions stderr)
  ├─ sessions.DiscoverFiles(...)       -> deduplicated *.jsonl paths (no glob, excludes subagents/)
  ├─ sessions.ReadUsage(kind, path, {Since, IncludeSubagents: true})
  │     skips unreadable files (err != nil) and zero-response sessions (Responses == 0)
  └─ Aggregate(summaries, folders)     -> grouped by (agent, cli), sorted Output desc / Agent asc / CLI asc
  ▼
costs.Format(Stdout, rep, zone)
  └─ Markdown table (14 columns, space-collapsed) + optional "+ N session(s)..." note + "Tokens in ..." line
```

### Core package API (`internal/costs/costs.go`)

```go
type Options struct {
	TargetDir         string                      // target folder (--cwd else --factory else binary parent)
	PiSessionsDir     string                      // optional --pi-sessions override
	ClaudeProjectsDir string                      // optional --claude-projects override
	Since             *time.Time                  // optional --since cutoff instant
	Zone              *time.Location              // nil: view.MachineZone()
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
- **Strictly read-only and offline (`R1.AC7`, `NFR2`)**: `costs.Read` opens files strictly read-only via `sessions.ReadUsage`, never touches `state/telemetry/`, never reads `team.tsv`/`state/panes.tsv`/`board/events.jsonl`, makes zero HTTP requests even when `OTEL_EXPORTER_OTLP_ENDPOINT` is set, and invokes zero external processes.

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

### CLI registration and flags (`internal/cli/costs.go`, `R5`)

`internal/cli/costs.go` registers one command in `init()` via M's `register(...)` with `Order: 0` (placing `costs` after the 0.6.0 ordered commands in `factory --help` and before `help` in `factory help <role>`, sorted alphabetically among post-0.6.0 commands):
- `Path`: `[]string{"costs"}`
- `Usage`: `costs [--since "YYYY-MM-DD HH:MM"] [--cwd <dir>] [--pi-sessions <dir>] [--claude-projects <dir>] [--factory <folder>]`
- `Help`: `"Print what each agent of the round used and cost as Markdown."`
- `Roles`: `[]string{anyone}` (admits all six roles: `orchestrator`, `spec`, `implementer`, `reviewer`, `tester`, `assistant`, `R5.AC4`)
- `Example`: `"factory costs"`
- `Args`: `[2]int{0, 0}` (any positional argument exits 2 with usage on stderr, `R5.AC3`)
- `Flags`: registers string flags `--since`, `--cwd`, `--pi-sessions`, `--claude-projects` (`--factory` is inherited from `cli.Main`, `R5.AC1`, `R5.AC2`)
- `Run`:
  - Never calls `c.caller`, `c.Env.Herdr`, `c.Env.Walden`, `c.log`, or `round.Open` (`R1.AC4`, `R1.AC7`, `R5.AC5`).
  - Resolves `zone := c.Env.Zone`; if `nil`, `view.MachineZone()`.
  - Checks `flagVisited` on `--since` -> `costs.ParseSince` -> `Wrong(...)` on error (`R3.AC5`).
  - Checks `flagVisited` on `--cwd`, `--pi-sessions`, `--claude-projects`: rejects an explicitly passed empty string `""` with `Wrong("--<name> must not be empty")`; otherwise uses `--cwd` (or `c.Factory` when omitted) as `TargetDir` (`R1.AC4`, `R5.AC1`).
  - Runs `costs.Read` -> `Refuse("factory costs: %v", err)` on error (exit 1, empty stdout, stderr listing searched folders, `R1.AC5`).
  - Runs `costs.Format(c.Env.Stdout, rep, zone)` -> exit 0, empty stderr (`R4.AC1`).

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

1. **Chosen: dedicated `internal/costs` package + thin `internal/cli/costs.go` command (matching `internal/metrics` + `internal/cli/metrics.go`) over putting all aggregation and formatting inside `internal/cli/costs.go`.** Keeps business logic, `Options.LookupEnv`, and `Format` independently testable with `t.Parallel()` and zero CLI/process-env coupling, while `internal/cli/costs.go` stays a short registration and flag adapter.
2. **Chosen: delegate folder discovery and JSONL usage reading to `internal/telemetry/sessions` (`DiscoverFolders`, `DiscoverFiles`, `ReadUsage`) over duplicating session parsing in `internal/costs`.** Guarantees `bin/factory costs` and `bin/factory telemetry export` stay in sync on folder encoding (including >200-char Claude prefixes without glob), symlinks, and CLI session schemas (`C1`, `C3`).
3. **Chosen: `view.MachineZone()` via `Env.Zone` over `time.Local`.** Keeps `From`, `To`, and `--since` consistent with `board-views`, `factory-metrics`, `factory-wait`, `factory-status`, and `factory-close` regardless of caller `TZ` (`R3.AC1`, `R4.AC7`), while letting tests inject `time.UTC` or `Europe/Rome` deterministically.
4. **Chosen: `flagVisited` check on `--since` over testing `sinceStr != ""`.** Necessary so `--since ""` is distinguished from omitted `--since` and exits 2 (`R3.AC5`).

## Simplicity And Elegance Review

- Two small implementation files (`internal/costs/costs.go` and `internal/cli/costs.go`) with zero edits to any existing Go, Python, or doc file.
- `internal/costs` has no mutable package state and injects `LookupEnv` and `Zone` through `Options`, so all package tests run in parallel under `-race`.
- Zero external processes, zero file writes, zero network calls, and zero locking anywhere in the call path.
- Reuses `sessions.DiscoverFolders`/`DiscoverFiles`/`ReadUsage` and `view.MachineZone()` directly instead of re-implementing session parsing or timezone detection.

## Failure Modes And Tradeoffs

- **Missing target folder on disk (`--cwd` pointing to a removed factory)**: `ResolvePaths` walks up parent directories for `EvalSymlinks` and preserves the trailing segments so sessions still on disk are discovered even if the factory folder was removed or moved.
- **Unreadable folder or file (`EACCES`, `EISDIR` on `bad.jsonl`, deleted mid-read)**: skipped without aborting the report (`R1.AC6`, `NFR3`). If no readable session with a response remains, exits 1 listing every searched folder (`R1.AC5`).
- **Root test runners (`R1.AC6`)**: `chmod 000` is bypassed by UID 0, so tests always include a directory named `bad.jsonl` (fails `os.Open`/`Read` for every UID) and guard `0o000` file assertions with `os.Geteuid() != 0`.
- **Claude Code open session or session started before `--since`**: `cost-state` is absent or covers the whole session, so `ReadUsage` returns `Cost == nil` and `Format` renders `?` or `%.2f +` with the `+ N session(s)...` footer rather than guessing from a price table (`R2.AC8`, `R3.AC4`, `R4.AC4`, `R4.AC5`, Out Of Scope).
- **Equal-count model ties (`R4.AC1`)**: sorted alphabetically ascending rather than by file/dict insertion order, trading strict insertion-order replication for cross-run determinism (`NFR4`).

## Verification Plan

All 32 acceptance criteria of `factory-costs` are proven in offline, deterministic, `-race`-clean Go tests with zero `time.Sleep`:
- **`internal/costs/costs_test.go`**: tests named `TestCosts_R<n>_AC<m>_<ShortName>` using `t.TempDir()`, injected `Options.LookupEnv` and `Options.Zone`, synthetic pi and Claude Code JSONL fixtures (including sub-agent files), and hand-worked expected Markdown table/row literals (portable after item E removes `scripts/session-costs.py`).
- **`internal/cli/costs_test.go`**: tests named `TestCosts_R<n>_AC<m>_<ShortName>` running `cli.Main` (with `t.Setenv("HOME", scratchHome)` and cleared `CLAUDE_CONFIG_DIR`/`OTEL_*`/proxy vars, injected `&herdrtest.Fake{}`, and `telemetrytest.NewCollector(t)` for `R1.AC7`) plus compiled-binary subprocess checks for `R4.AC7` (`TZ=UTC` vs `TZ=Asia/Tokyo` byte-identical output) and end-to-end verification.
- Repository gates: `gofmt -l`, `go vet`, `go test -race`, `GOOS=darwin go build -o /dev/null ./cmd/factory`, zero `require` in `go.mod`, `TestCommandRegistration_060Contract`, and `bash tests/lint.sh`. Full `tests/run.sh` runs once at integration (`C5`).
- No characterization proofs are needed because `factory-costs` adds only new files and modifies zero existing symbols.

### Testability Matrix

Mode: **review of the drafted design**. Language and toolchain: **Go 1.22** (`go.mod`, toolchain Go 1.26, stdlib only). Footprint: `internal/costs/costs.go` (new), `internal/cli/costs.go` (new), `internal/telemetry/sessions/discover.go` (`DiscoverFolders`, `DiscoverFiles`, `ReadUsage`, `FileRef`, `DiscoverOptions`, `UsageSummary`, `ReadUsageOptions`, specified by S), `internal/view/machinezone.go#MachineZone` (existing), `internal/cli/{cli,commands,help,perm}.go` and `internal/cli/{register_test,help_test}.go` (existing, read-only), `internal/herdr/herdrtest` and `internal/telemetry/telemetrytest` (existing test doubles).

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
| `R3.AC1` | `--since "2026-11-20 12:30"` with responses & compactions before, at exact minute, after, and with invalid timestamp | formatted table | keeps >= cutoff only; drops earlier and invalid-ts responses/compactions; drops sessions with 0 kept | example | inner loop | controllability (time zone): closed by `Options.Zone` / `Env.Zone` |
| `R3.AC2` | pi session spanning `--since` with per-response costs before and after | `Cost (est.)` cell | sum of post-`--since` response costs only | example | inner loop | none |
| `R3.AC3` | closed Claude session whose earliest response (incl. sub-agents) is >= `--since` | `Cost (est.)` cell | includes `totalCostUSD` | example | inner loop | none |
| `R3.AC4` | closed Claude session with response before `--since` and responses after `--since` | row tokens & `Cost (est.)` cell | post-`--since` tokens included; cost is `?` (or `+`) | example | inner loop | none |
| `R3.AC5` | `cli.Main` with `--since yesterday`, `--since 2026-11-20`, `--since "2026-02-30 10:00"`, `--since ""` | exit code; stdout; stderr | exit 2; empty stdout; stderr names `--since`, `YYYY-MM-DD HH:MM`, `usage: factory costs` | example | inner loop | none |
| `R4.AC1` | full mixed pi + Claude + sub-agent + unnamed fixture matching `tests/session-costs.test.sh`, plus equal-count model tie & equal-output agent tie | full stdout; stderr | byte-for-byte match against hand-worked expected Markdown table (header, 14-col separator, sorted rows, alphabetical model tie-break, `| Total | | | ... |`), empty stderr | example | inner loop | oracle (post-E parity): closed by hand-worked golden literals matching `scripts/session-costs.py` |
| `R4.AC2` | fixtures with total output = `1,000,000`, `999,999`, and `500,000` | token cells | `1.00M` for `1,000,000`; `1000.0K` for `999,999`; `500.0K` for `500,000` | example | inner loop | none |
| `R4.AC3` | runs in millions and in thousands | final paragraph of stdout | blank line + exact `Tokens in millions.` / `Tokens in thousands.` sentence | example | inner loop | none |
| `R4.AC4` | all-costed row, mixed costed/uncosted row, uncosted-only row, and `Total` | `Cost (est.)` cells | `4.25`, `4.00 +`, `?`, and `Total` matching rule | example | inner loop | none |
| `R4.AC5` | fixture with 1 uncosted Claude session (and one with 2) | paragraph between table and `Tokens in` | blank line + exact `+ 1 session(s) are not in the cost: ...` text | example | inner loop | none |
| `R4.AC6` | all-costed fixture (pi only, and closed Claude only) | full stdout | no line starting with `+ ` | example | inner loop | none |
| `R4.AC7` | compiled binary run in child processes with `TZ=UTC` vs `TZ=Asia/Tokyo`; in-process `Env.Zone` `Europe/Rome` vs `UTC`; session with no valid response timestamp | stdout bytes; `From`/`To` cells | `TZ` runs byte-identical; `Europe/Rome` shifts `From`/`To`/`--since` by +1h with identical sums; no-ts row has empty `From`/`To` | example | inner loop | controllability (`Zone` & `TZ`): closed by `Options.Zone`/`Env.Zone` + compiled-binary `TZ` subprocess check |
| `R5.AC1` | `cli.Main` with `--factory <other>` from a different `Exe` path and no `--cwd` | exit 0; stdout | reads sessions encoded for `<other>` | example | inner loop | none |
| `R5.AC2` | `cli.Main` with `costs --help` and `costs -h`, no session folders present | exit 0; stdout; stderr | empty stderr; stdout starts with `usage: factory costs` and lists all 5 options | example | inner loop | none |
| `R5.AC3` | `cli.Main` with `costs --json`, `costs --since`, `costs extra` | exit 2; stdout; stderr | empty stdout; stderr names problem and `usage: factory costs` | example | inner loop | none |
| `R5.AC4` | `factory --help`, `factory help <role>` for all 6 roles, `TestCommandRegistration_060Contract`, `TestCommands_R11_AC4_HelpWithExamples`, `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` | stdout; test results | `costs` listed in top help and all 6 role helps with valid example; 0.6.0 contract untouched | example | inner loop | observability (CLI wiring): closed by `internal/cli/costs_test.go` + existing M contract tests |
| `R5.AC5` | `cli.Main` with `HERDR_PANE_ID` set to registered agent pane, foreign pane, and unset, with `&herdrtest.Fake{}` | exit 0; stdout; fake Herdr calls | identical report for all 3; 0 Herdr calls | example | inner loop | none |

Gap lines:

- `R1.AC1`, `R1.AC4`: controllability gap (`HOME` and `CLAUDE_CONFIG_DIR` from process env would read real user sessions and block `t.Parallel()`). Proposed change: `Options.LookupEnv` in `internal/costs/costs.go` passed to `sessions.DiscoverOptions.LookupEnv` and `ExpandTilde` (Architecture, "Core package API"); platform control `t.Setenv` in `internal/cli/costs_test.go`. State: **accepted**.
- `R1.AC6`: controllability gap (`chmod 000` is ignored under UID 0). Proposed change: platform control — always include a directory named `bad.jsonl` (fails `os.Open`/`Read` for every UID) plus a `0o000` unreadable file check guarded by `os.Geteuid() != 0` (Verification Plan). State: **accepted**.
- `R1.AC7`: controllability/observability gap (proving zero HTTP requests, zero Herdr calls, and zero FS mutations). Proposed change: platform control — point `OTEL_EXPORTER_OTLP_ENDPOINT` at `telemetrytest.NewCollector(t)`, inject `&herdrtest.Fake{}` via `cli.Env.Herdr`, and snapshot file paths/bytes/mtimes before and after (Verification Plan). State: **accepted**.
- `R3.AC1`, `R4.AC7`: controllability gap (testing machine timezone independently of host OS and caller `TZ`). Proposed change: `Options.Zone` (nil -> `view.MachineZone()`) wired from `cli.Env.Zone` in `internal/costs/costs.go` and `internal/cli/costs.go` for deterministic `Europe/Rome` vs `UTC` tests, plus a compiled-binary subprocess test comparing `TZ=UTC` and `TZ=Asia/Tokyo` (Architecture, Verification Plan). State: **accepted**.
- `R4.AC1`: oracle gap (exact parity with `scripts/session-costs.py` must stay runnable after `scripts/session-costs.py` is removed in item E). Proposed change: hand-worked golden Markdown literals matching `tests/session-costs.test.sh` embedded directly in `internal/costs/costs_test.go` (Verification Plan). State: **accepted**.
- `R5.AC4`: observability gap (proving per-file registration preserves 0.6.0 help outputs while adding `costs` to all 6 roles). Proposed change: platform control — `internal/cli/costs_test.go` asserting `factory --help` and `factory help <role>` for all 6 roles alongside M's `TestCommandRegistration_060Contract` and `help_test.go` contract tests (Verification Plan). State: **accepted**.

No proposed change was rejected. No criterion is unverifiable.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `ExpandTilde`, `ResolvePaths`, `costs.Read`, `sessions.DiscoverFolders`/`DiscoverFiles`, `ErrNoSessions`; `TestCosts_R1_AC*` |
| `R2` | `sessions.ReadUsage` (`IncludeSubagents: true`), `costs.Aggregate` agent labeling and zero-response filtering; `TestCosts_R2_AC*` |
| `R3` | `costs.ParseSince`, `flagVisited` check in `internal/cli/costs.go`, `sessions.ReadUsage` `Since` and Claude `Started` gating; `TestCosts_R3_AC*` |
| `R4` | `costs.Aggregate`, `costs.Format` (grouping, sorting, `Models` tie-break, `M`/`K` threshold, cost markers, space collapse, footer notes, `Zone`/`view.MachineZone()`); `TestCosts_R4_AC*` |
| `R5` | `internal/cli/costs.go` (`register(...)`, `Roles: []string{anyone}`, flags, `Wrong`/`Refuse`, zero `caller()`/Herdr calls); `TestCosts_R5_AC*` |
| `NFR1` | Go standard library only (`go.mod` zero `require`), `gofmt`, `go vet`, `GOOS=darwin go build`, `-race`, injected `Options.Zone` (zero `time.Sleep`) |
| `NFR2` | Read-only `os.Open` via `sessions.ReadUsage`, zero writes/locks/network/subprocesses; `TestCosts_R1_AC7_`, `R5.AC2`, `R5.AC5` |
| `NFR3` | Graceful skipping of unreadable dirs/files and corrupt/non-object JSONL lines; `TestCosts_R1_AC5_`, `R1.AC6` |
| `NFR4` | Exact table/unit/rounding/footer parity with `scripts/session-costs.py` and deterministic sorting/model tie-breaking; `TestCosts_R2_AC*`, `R3.AC*`, `R4.AC*` |
| `C1` | Merged `command-registration` and `agent-session-tracing` (`f47e527`); consumes `register(...)` and `internal/telemetry/sessions` without editing M, X, or S files |
| `C2` | Standard library only (`go.mod` zero `require`); no committed binary |
| `C3` | `HOME` and `CLAUDE_CONFIG_DIR` only, shared with `agent-session-tracing` |
| `C4` | Synthetic JSONL fixtures in `t.TempDir()`, no real sessions, paths, secrets, hosts, or vendors |
| `C5` | `gofmt`, `go vet`, `go test -race`, `tests/lint.sh`; full `tests/run.sh` at integration |
| `C6` | Legacy `scripts/session-costs.py`, `tests/session-costs.test.sh`, docs, roles, templates, and `CHANGELOG.md` left untouched |

### Shared files

Queue integration order: `M -> X -> S -> L -> H -> C -> V -> D -> E -> R` (`A` already merged).

- **`internal/cli/`**: M (`command-registration`, merged first), X (`otel-core-and-exporter`), S (`agent-session-tracing`, merged into C at `f47e527`), L, H, and V each add their own command/wiring file. C adds ONLY `internal/cli/costs.go` and `internal/cli/costs_test.go`, editing zero files of M, X, S, L, H, or V.
- **Role help outputs (`factory --help`, `factory help <role>`)**: M's `TestCommandRegistration_060Contract` and `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` automatically admit post-0.6.0 commands registered via `register(...)` without editing `help_test.go` or `testdata/0.6.0/`. `costs` appears alphabetically alongside other post-0.6.0 commands (`telemetry export`, `telemetry status`, etc.) for all six roles (`anyone`), leaving every 0.6.0 command help output unchanged.
- **`internal/telemetry/sessions/`**: owned by S (merged before C). C imports `DiscoverFolders`, `DiscoverFiles`, and `ReadUsage` without modifying any file of S.
- **`scripts/session-costs.py`, `tests/session-costs.test.sh`, `SKILL.md`, `README.md`, `references/`, roles, templates, `CHANGELOG.md`**: untouched by C (`C6`). D (`otel-docs-and-integration-tests`, after X, S, L, H) updates telemetry command docs; E (`telemetry-out`, after X, S, L, H, C, D) removes `scripts/session-costs.py` and `tests/session-costs.test.sh` and points guides/templates at `bin/factory costs`; R (`release-0-7-0`, last) writes `0.7.0` and `CHANGELOG.md`.
