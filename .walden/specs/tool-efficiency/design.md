---
walden_schema_version: v1alpha1
status: in-review
approved_at: 
last_modified: 2026-12-13T14:45:58Z
approved_fingerprint: 
source_requirements_approved_at: 
source_requirements_fingerprint: 
---

# Feature Design

<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-13 -->

## Architecture

`tool-efficiency` adds a read-only, offline CLI reporting command (`bin/factory tools`) implemented purely with the Go standard library (`go.mod` keeps zero `require` directives). It reuses the existing exported session discovery, command classification (`factory.cmd.kind`), failure classification (`error.type`), and timestamp parsing primitives in `internal/telemetry/sessions` without modifying any file in `internal/telemetry/sessions/`, `internal/costs/`, or any existing `internal/cli/` command file.

### Package layout

| File | Responsibility |
| --- | --- |
| `internal/tools/read.go` *(new)* | Strictly read-only, offline session discovery and streaming JSONL reader (`Options`, `ToolCallRecord`, `SessionSummary`, `Read`, `ReadSessionFile`, `ExpandTilde`, `ResolvePaths`, `ParseSince`, `ErrNoSessions`). Calls already-exported `sessions.DiscoverFolders`, `sessions.DiscoverFiles`, `sessions.CommandTokens`, `sessions.CommandKind`, `sessions.ToolFailure`, `sessions.ParseISOSeconds`, `sessions.ParseMSSeconds`, `sessions.RatToNanos`, and `view.MachineZone()` without touching `state/telemetry/` or `cursors.json`. |
| `internal/tools/report.go` *(new)* | Pure deterministic aggregation (`Aggregate`), interval-union calculation (`MergedDuration`), consecutive same-kind repetition counting, sorting, self-reconciling table totals, and Markdown rendering (`Format`, `Report`, `AgentRow`, `KindRow`, `ToolRow`, `FailureRow`). |
| `internal/cli/tools.go` *(new)* | Self-registers `factory tools [--since "YYYY-MM-DD HH:MM"] [--cwd <dir>] [--pi-sessions <dir>] [--claude-projects <dir>] [--factory <folder>]` via `register(...)` (`Roles: []string{anyone}`, `Args: [2]int{0, 0}`, no `Order`/`HelpOrder`) so all 0.6.0 help contracts stay intact. |
| `internal/tools/tools_test.go` *(new)* | Unit and integration tests `TestTools_R<n>_AC<m>_*` covering `R1`–`R4`. |
| `internal/cli/tools_test.go` *(new)* | CLI tests `TestCLITools_R5_AC*` and worktree-binary end-to-end proof `TestCLITools_E2E_VerifyFactory` driving `.agents/skills/verify-factory/scripts/verify-factory.sh`. |

```
bin/factory tools [--since ...] [--cwd ...] [--pi-sessions ...] [--claude-projects ...] [--factory ...]
  └─ internal/cli/tools.go#runTools (Roles: anyone; zero Herdr calls; zone = c.zone())
       ├─ tools.ParseSince(--since, zone)   (strict YYYY-MM-DD HH:MM -> exit 2 on bad input)
       ├─ tools.Read(opts)                  (read-only; never opens/creates/locks state/telemetry/)
       │    ├─ sessions.DiscoverFolders / DiscoverFiles (top-level *.jsonl only; symlink & >200-char dedup)
       │    └─ ReadSessionFile(kind, path, opts.Since)  (streaming bufio.Reader + json.UseNumber)
       │         ├─ pi: assistant messages, toolCall(id) <-> toolResult(toolCallId), durationMs / [end-dur, end]
       │         ├─ claude: non-sidechain non-<synthetic> assistant grouped by message.id,
       │         │          deduped tool_use(id) <-> tool_result(tool_use_id), [use_ts, max(use_ts, res_ts)]
       │         ├─ shell calls (bash / Bash): sessions.CommandKind(sessions.CommandTokens(cmd)) -> raw cmd discarded
       │         └─ failed calls (isError / is_error): sessions.ToolFailure(kind, tool, text, nil) -> raw text discarded
       ├─ tools.Aggregate(summaries, searchedFolders)
       │    ├─ consecutive same-kind repeat scan per session (cmd:<kind> vs tool:<name>)
       │    ├─ group By agent (agent, cli), By command kind (shell only), By tool (all), Failures (error.type)
       │    └─ SummedDuration (sum) + MergedDuration (sorted interval union) per row and Total
       └─ tools.Format(stdout, rep)         (Markdown tables, %.1fs durations, unresolved note, neutral footer)
```

### Data types and key algorithms (`internal/tools`)

```go
type Options struct {
	TargetDir         string                      // --cwd else --factory else binary parent
	PiSessionsDir     string                      // optional --pi-sessions override
	ClaudeProjectsDir string                      // optional --claude-projects override
	Since             *time.Time                  // optional --since cutoff instant
	LookupEnv         func(string) (string, bool) // nil: os.LookupEnv
	Zone              *time.Location              // nil: view.MachineZone()
}

type Interval struct {
	StartNano uint64
	EndNano   uint64
}

type ToolCallRecord struct {
	Tool        string        // gen_ai.tool.name (e.g. bash, Bash, read, Edit)
	CmdKind     string        // factory.cmd.kind for shell calls ("" for non-shell tools)
	Failed      bool
	TimedOut    bool          // true iff Failed && ErrorType == "command_timeout"
	ErrorType   string        // metadata-only error.type when Failed, else ""
	Duration    time.Duration // clamped >= 0
	Interval    Interval
	HasInterval bool
	Repeated    bool          // set by Aggregate: consecutive same-key call in session
}

type SessionSummary struct {
	Kind       string // "pi" or "claude"
	File       string // filepath.Base(path)
	Agent      string // latest non-empty agent name, or ""
	Responses  int    // counted responses
	Calls      []ToolCallRecord
	Unresolved int    // tool calls in counted responses with no matching result
}
```

- **Streaming read with zero raw content retention (`R1.AC6`, `R2.AC1`–`R2.AC5`, `R3.AC5`)**: `ReadSessionFile` reads each file with `bufio.NewReaderSize(f, 64*1024)` + `ReadBytes('\n')` (handling EOF without trailing newline) and `json.Decoder` with `UseNumber()`, skipping unreadable files/directories and non-object/corrupt JSONL lines. Raw command strings and error result texts are passed immediately to `sessions.CommandTokens`/`sessions.CommandKind` and `sessions.ToolFailure(..., nil)` and never stored in `ToolCallRecord` or `SessionSummary`.
- **Multiline Claude Code deduplication (`R2.AC2`)**: non-sidechain `assistant` lines whose `message.model` does not start with `<` are tracked per `message.id` in `msgCounted map[string]bool`. Only the first line of each distinct non-null `message.id` evaluates `--since` and increments `Responses`; subsequent lines sharing that `message.id` reuse `msgCounted[id]` without incrementing `Responses`. Within counted responses, `tool_use` blocks with non-empty `id` are deduplicated by `seenCallIDs[id]` so streaming duplicates never inflate call counts, and `tool_result` blocks only resolve matching pending `tool_use_id` entries (never adding extra calls).
- **Consecutive repetition (`R3.AC1`)**: for each session's completed `Calls` (in result completion order), `classificationKey(c)` returns `"cmd:" + c.CmdKind` when `c.CmdKind != ""` and `"tool:" + c.Tool` otherwise (preventing collisions between a shell command kind and a non-shell tool of the same name). Call `i` has `Repeated = true` iff `i > 0` and `classificationKey(Calls[i]) == classificationKey(Calls[i-1])`. State resets at every session boundary.
- **Overlapping duration union (`R3.AC2`, `R3.AC3`)**: `MergedDuration(intervals []Interval) time.Duration` filters intervals with `EndNano > StartNano`, sorts ascending by `(StartNano, EndNano)`, and merges overlapping or adjacent intervals (`iv.StartNano <= curEnd`) in O(n log n). Each row and each `Total` row computes `MergedDuration` over the intervals of all calls in that row/total (so two concurrent agents waiting on `[10:00, 10:05]` show `Summed duration = 600.0s` and `Merged duration = 300.0s`).
- **Deterministic sorting, formatting, and footer (`R3.AC3`–`R3.AC5`, `R4.AC1`–`R4.AC6`)**:
  - Agent label: latest non-empty `Agent`, else up to first 19 runes of `File` (pi) or 8 runes (Claude Code) (`R2.AC6`).
  - `## By agent`: `| Agent | CLI | Sessions | Responses | Calls | Succeeded | Failed | Timeouts | Repeated | Summed duration | Merged duration |`, sorted by `Calls desc, Agent asc, CLI asc`, with `Total` row (empty `CLI`).
  - `## By command kind`: `| Kind | Calls | Succeeded | Failed | Timeouts | Repeated | Summed duration | Merged duration |`, shell tool calls only, sorted by `Calls desc, Kind asc`, with `Total` row (`0` row when zero shell calls exist).
  - `## By tool`: `| Tool | Calls | Succeeded | Failed | Timeouts | Repeated | Summed duration | Merged duration |`, all completed tool calls, sorted by `Calls desc, Tool asc`, with `Total` row identical to `## By agent`'s `Total`.
  - `## Failures` (emitted iff `Total.Failed > 0`): `| Error type | Calls |`, sorted by `Calls desc, Error type asc`, with `Total` row equal to `Total.Failed`.
  - Durations formatted via `fmt.Sprintf("%.1fs", d.Seconds())` (`R4.AC6`).
  - Optional unresolved note (iff `Total.Unresolved > 0`): `+ <n> tool call(s) without a result yet are not included in the counts or durations.`
  - Permanent neutral footer: `Summed duration adds individual call durations across concurrent calls and agents; it is not elapsed round time. Merged duration is the union of call intervals. Timeouts are included in Failed. No cost per tool is estimated, and repeated counts are factual observations of consecutive same-kind calls within a session.`

## Options Considered

1. **Chosen: standalone `internal/tools` package calling already-exported `internal/telemetry/sessions` functions over extending `internal/telemetry/sessions/discover.go` or `reader.go`.** Keeps zero file overlap with item A (`cost-attribution`) and item C (`cost-breakdown`), avoids adding cursor/telemetry complexity to a purely read-only local report, and allows T to merge independently of A.
2. **Chosen: self-contained `ExpandTilde`/`ResolvePaths`/`ParseSince` in `internal/tools/read.go` over importing `internal/costs`.** Keeps T completely decoupled from C's upcoming `internal/costs` revision (`factory-costs`) with only ~40 lines of trivial standard-library path/time logic.
3. **Chosen: report both `Summed duration` and `Merged duration` (interval union) over reporting only summed duration with a disclaimer.** Makes overlapping concurrent calls and simultaneous waits quantitatively observable in the tables themselves while the footer reinforces that summed duration is not elapsed round time (`R3.AC2`, `R3.AC3`).
4. **Chosen: count only completed tool calls (with matching results) in counts/durations and report unresolved pending calls in a footer note over counting unresolved calls as 0s successes.** Keeps 1:1 parity with `agent.tool_call` spans (`agent-session-tracing` R3 AC7) and guarantees `Calls == Succeeded + Failed` on every row.

## Simplicity And Elegance Review

- Only three new production files (`internal/tools/read.go`, `internal/tools/report.go`, `internal/cli/tools.go`) and zero edits to existing files.
- Reuses `sessions.CommandTokens`, `sessions.CommandKind`, `sessions.ToolFailure`, `sessions.DiscoverFolders`, and `sessions.DiscoverFiles` verbatim, guaranteeing 100% classification parity with `agent.tool_call` spans without duplicating shell lexing or failure regexes.
- Zero global mutable state, zero locks, zero file writes, zero network calls, zero subprocesses in production code.

## Failure Modes And Tradeoffs

- **Unreadable session folder, directory named `*.jsonl`, or corrupt/non-object JSONL line (`R1.AC6`)**: skipped gracefully without aborting other sessions or lines; if zero sessions have a counted response, `Read` returns `*ErrNoSessions` so `factory tools` exits 1 listing all searched folders (`R1.AC5`).
- **Clock skew (`tool_result` timestamp earlier than `tool_use` timestamp)**: clamped to 0 duration (`endNano = startNano`) so summed and merged durations are never negative.
- **Tool call with missing result in an open or interrupted session (`R2.AC5`, `R4.AC5`)**: excluded from completed counts/durations and reported explicitly in the `+ <n> tool call(s) without a result yet...` footer note.
- **Large JSONL lines (e.g., 100 KB+ tool output)**: read safely via `bufio.Reader.ReadBytes('\n')` instead of `bufio.Scanner` (no 64 KB buffer limit error), and discarded immediately after metadata classification so memory stays bounded and raw content never leaks (`R3.AC5`).
- **Sub-agent files (`subagents/*.jsonl`) and `isSidechain: true` lines**: excluded to match `agent.tool_call` scope (`agent-session-tracing` R1 AC4); accepted tradeoff documented in Out Of Scope and question 4.
- **Invalid `--since` or unknown/empty CLI options (`R2.AC8`, `R5.AC3`)**: rejected with exit status 2, empty stdout, and usage on stderr before touching the filesystem.

## Verification Plan

All 31 acceptance criteria of `tool-efficiency` are proven in Go tests (`internal/tools/tools_test.go` and `internal/cli/tools_test.go`, zero whole-second sleeps, `-race`-clean, synthetic fixtures only, offline with live export disabled):
- **Package unit & integration tests (`internal/tools/tools_test.go`)**: named `TestTools_R<n>_AC<m>_<ShortName>`, covering discovery, symlink deduplication, >200-char Claude prefix with `[` / `]`, `--cwd`/`--pi-sessions`/`--claude-projects` with `~`, no-sessions refusal, corrupt/unreadable tolerance, read-only cursor preservation, pi `toolCall`/`toolResult`, multiline Claude response (1 response, 3 distinct `tool_use` + duplicate `id` + 3 `tool_result`), all failure types and timeouts, all `factory.cmd.kind` categories, unresolved calls, agent naming/fallback, `--since` timezone isolation, consecutive repetition across kinds/sessions, overlapping `Summed duration` vs `Merged duration`, neutrality (no cost per tool / no waste), zero raw content leakage, and table layout/sorting/reconciliation (`R1`–`R4`).
- **CLI & help contract tests (`internal/cli/tools_test.go`)**: named `TestCLITools_R5_AC<m>_<ShortName>`, proving `--factory`, `--help`/`-h`, exit-2 invalid flags/args, isolated command registration and 0.6.0 help contract preservation (`TestCommandRegistration_060Contract`), and `anyone` role access from registered pane, foreign pane, and unset `HERDR_PANE_ID` with zero Herdr calls.
- **Worktree-binary end-to-end CLI proof (`TestCLITools_E2E_VerifyFactory` in `internal/cli/tools_test.go`)**: drives `.agents/skills/verify-factory/scripts/verify-factory.sh` (`launch`, `doctor`, offline `exec -- bin/factory tools`, `cleanup`) in `t.TempDir()` on synthetic pi + multiline Claude sessions (3 distinct `tool_use` in 1 response, success, timeout, `lock_busy`, `edit_mismatch`, overlapping waits/calls, `wait`/`lock`/`test`/`other`, unresolved call, embedded secret/content markers, and pre-existing `state/telemetry/cursors.json`), proving build identity (`doctor=OK`), exact report tables and footer, zero raw content/cost/waste, byte- and mtime-identical `cursors.json`, and clean teardown with evidence preserved.
- **Characterization check**: T adds only new files (`internal/tools/*`, `internal/cli/tools*.go`) and modifies zero existing symbols; no characterization proofs are needed.
- **Repository gates**: `gofmt -l .` empty, `go vet ./...`, `go test -race ./internal/tools/... ./internal/cli/...`, `GOOS=darwin go build -o /dev/null ./cmd/factory`, zero `require` in `go.mod`, and `bash tests/lint.sh`. Full `tests/run.sh` runs at integration on the merged tree (`C5`).

### Testability Matrix

Mode: **review of the drafted design**. Language and toolchain: **Go 1.22** (`go.mod`, toolchain Go 1.26, stdlib only). Footprint: `internal/tools/read.go` (new), `internal/tools/report.go` (new), `internal/cli/tools.go` (new), `internal/telemetry/sessions/discover.go` (`DiscoverFolders`, `DiscoverFiles`, existing, read), `internal/telemetry/sessions/commands.go` (`CommandTokens`, `CommandKind`, `ToolFailure`, existing, read), `internal/telemetry/sessions/state.go` (`ParseISOSeconds`, `ParseMSSeconds`, `RatToNanos`, existing, read), `internal/view/zone.go#MachineZone` (existing, read), `internal/cli/commands.go#register` (existing, read), `.agents/skills/verify-factory/scripts/verify-factory.sh` (existing from V, read).

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | synthetic pi + Claude sessions in encoded factory folders + other path + `subagents/` + `isSidechain: true`, and second run with `CLAUDE_CONFIG_DIR` | returned `*tools.Report` and CLI stdout | only main factory session calls counted; `CLAUDE_CONFIG_DIR` respected | example | inner loop | controllability (env): closed by `Options.LookupEnv` seam |
| `R1.AC2` | symlinked target folder with 1 file under link folder, 1 under real folder, and duplicate resolved file | `Report.AgentRows` sessions/responses/calls | both included; shared file counted once | example | inner loop | none |
| `R1.AC3` | target path with encoded Claude name > 200 chars containing `[` and `]` + suffix folder | `Report` | session found and reported without glob errors | example | inner loop | none |
| `R1.AC4` | `--cwd`, `--pi-sessions ~/...`, `--claude-projects ~/...` on folder without `team.tsv` or `board/events.jsonl` | `Report.SearchedFolders` and rows | overrides respected with `~` expanded via `HOME` | example | inner loop | controllability (env): closed by `Options.LookupEnv` seam |
| `R1.AC5` | empty folders, zero-response session file, and `--since` after all responses | exit code; stdout; stderr | exit 1; empty stdout; stderr lists searched folders (and `since then`) | example | inner loop | none |
| `R1.AC6` | directory `bad.jsonl` + unreadable `0o000` file (non-root) + corrupt JSON line + JSON array line beside valid session | exit code; stdout | exit 0; valid session reported | example | inner loop | none |
| `R1.AC7` | `factory tools` with `OTEL_EXPORTER_OTLP_ENDPOINT` pointing at loopback collector + pre-existing `cursors.json`, and second run with `state/telemetry/` absent and telemetry disabled | snapshot (bytes/mtime) of factory, `state/telemetry/`, sessions; collector requests; fake Herdr calls | byte- and mtime-identical; absent stays absent; 0 HTTP requests; 0 Herdr calls | end-to-end | inner loop | controllability (env/CLI): closed by `Options.LookupEnv` + `verify-factory.sh` offline exec |
| `R2.AC1` | pi session with 2 assistant responses, 3 completed `toolCall`s (`durationMs` + fallback), and 1 `toolCall` with empty `id` | `Report` responses, calls, durations | 2 responses, 3 calls, exact summed/merged durations | example | inner loop | none |
| `R2.AC2` | multiline Claude response sharing 1 `message.id` across 3 lines with 3 distinct `tool_use`s + 1 duplicate `tool_use` `id` + 3 `tool_result`s + `<synthetic>` + `isSidechain` | `Report` responses, calls, durations | 1 response, 3 calls (never 4 or 6), exact `[use, result]` durations | end-to-end | inner loop | observability (CLI output): closed by `TestTools_R2_AC2` + `verify-factory.sh` E2E |
| `R2.AC3` | completed calls covering success, `command_exit_nonzero`, `lock_busy` (exit 75), `edit_mismatch`, `command_timeout` | `Succeeded`, `Failed`, `Timeouts`, `Failures` table | 5 calls, 1 succeeded, 4 failed, 1 timeout, exact per-`error.type` counts | example | inner loop | none |
| `R2.AC4` | shell calls for `wait`, `lock`, `poll`, `proofs`, `test`, `walden`, `herdr`, `git`, `other`, unclosed quote, non-string command + non-shell `read`/`Edit` | `## By command kind` and `## By tool` | exact 9 `factory.cmd.kind` mappings; non-shell tools only in `## By tool` | example | inner loop | none |
| `R2.AC5` | session with 1 completed `bash` call and 1 `bash` call missing its result | `Calls`, `Unresolved`, footer | 1 completed call, 1 unresolved in footer | example | inner loop | none |
| `R2.AC6` | renamed pi session (`session_info` twice), unnamed pi session, named Claude session, unnamed Claude session | `Agent` column | latest name; 19-char pi prefix; 8-char Claude prefix | example | inner loop | none |
| `R2.AC7` | responses before and at/after `--since` with `TZ=UTC` vs `TZ=Asia/Tokyo` subprocesses and injected `Europe/Rome` vs `UTC` `Zone` | stdout bytes; included responses/calls | `TZ`-invariant bytes; injected `Zone` shifts cutoff accurately | example | inner loop | controllability (timezone): closed by `Options.Zone` / `cli.Env.Zone` seam |
| `R2.AC8` | `--since yesterday`, `--since 2026-12-13`, `--since "2026-02-30 10:00"`, `--since ""` | exit code; stdout; stderr | exit 2; empty stdout; stderr names `--since`, `YYYY-MM-DD HH:MM`, `usage: factory tools` | example | inner loop | none |
| `R3.AC1` | session 1 sequence `test, test, test, read, test, wait, wait` + session 2 starting with `wait` | `Repeated` counts by kind and tool | `test`: 4 calls / 2 repeated; `read`: 1 / 0; `wait`: 3 / 1 | example | inner loop | none |
| `R3.AC2` | overlapping `[10:00:00,10:00:10]` + `[10:00:05,10:00:15]`, concurrent agents `[10:00,10:05]` x 2, sequential `10s` + `5s` | `Summed duration`, `Merged duration` | `20.0s` / `15.0s`; Total `600.0s` / `300.0s`; `15.0s` / `15.0s` | example | inner loop | none |
| `R3.AC3` | rendered Markdown report | table headers and footer text | no "elapsed round time" label on summed duration; footer states summed duration is not elapsed round time | example | inner loop | none |
| `R3.AC4` | pi sessions with `usage.cost.total` + Claude sessions with `cost-state` + repeated calls | stdout | zero `$`/`USD`/cost column; neutral repeat text with no waste/redundant judgment | example | inner loop | none |
| `R3.AC5` | unique marker strings + `Bearer`/`ghp_` secrets in prompts, commands, paths, tool args, and tool results | stdout and stderr | 0 marker strings in stdout or stderr | end-to-end | inner loop | none |
| `R4.AC1` | mixed pi + Claude fixture including 0-call session with responses | `## By agent` table, sort order, `Total`, stderr | exact 11 columns, `Calls desc / Agent asc / CLI asc`, `Calls==Succeeded+Failed`, `Timeouts<=Failed`, empty stderr | example | inner loop | none |
| `R4.AC2` | fixture with `wait`/`lock`/`test`/`other` + `read`, and second fixture with 0 shell calls | `## By command kind` table | exact 8 columns, shell calls only, `Total` reconciles; 0-call fixture shows `Total` 0 | example | inner loop | none |
| `R4.AC3` | mixed shell and non-shell calls across agents | `## By tool` `Total` vs `## By agent` `Total` | identical `Calls`, `Succeeded`, `Failed`, `Timeouts`, `Repeated`, `Summed duration`, `Merged duration` | example | inner loop | none |
| `R4.AC4` | fixture with failures (`command_exit_nonzero`, `command_timeout`, `lock_busy`), then all-success fixture | `## Failures` section | present with sorted rows and `Total==Failed`; omitted when `Failed==0` | example | inner loop | none |
| `R4.AC5` | fixture with 2 unresolved calls, then 0 unresolved calls | footer `+ ` line | `+ 2 tool call(s) without a result yet...` present; omitted when 0 | example | inner loop | none |
| `R4.AC6` | calls of 0 ms, 650 ms, 12500 ms, 300000 ms | formatted duration cells | `0.0s`, `0.7s`, `12.5s`, `300.0s` | example | inner loop | none |
| `R5.AC1` | `factory tools --factory <other>` from different cwd and binary path | stdout | reports `<other>` sessions | end-to-end | inner loop | none |
| `R5.AC2` | `factory tools --help` and `factory tools -h` with no session folders | exit code; stdout; stderr | exit 0; empty stderr; stdout starts with `usage: factory tools` and lists all 5 options | example | inner loop | none |
| `R5.AC3` | `--json`, `--since` (no value), `--cwd ""`, `extra` positional arg | exit code; stdout; stderr | exit 2; empty stdout; stderr names error and `usage: factory tools` | example | inner loop | none |
| `R5.AC4` | `factory --help`, `factory help <role>` for all 6 roles, `TestCommandRegistration_060Contract` | stdout; contract tests | `tools` listed for all 6 roles with valid example; 0.6.0 contracts unchanged | example | inner loop | none |
| `R5.AC5` | `factory tools` from registered pane, foreign pane, and `HERDR_PANE_ID` unset | exit code; stdout; fake Herdr calls | exit 0; identical stdout; 0 Herdr calls | example | inner loop | none |

Gap lines:

- `R1.AC1`, `R1.AC4`, `R1.AC7`: controllability gap (`HOME`, `CLAUDE_CONFIG_DIR`, `OTEL_EXPORTER_OTLP_ENDPOINT` environment isolation). Proposed change: `tools.Options.LookupEnv` seam in `internal/tools/read.go` (Architecture, "Data types and key algorithms"). State: **accepted**.
- `R2.AC7`: controllability gap (local machine time zone independent of caller `TZ`). Proposed change: `tools.Options.Zone` (wired from `cli.Env.Zone`) seam in `internal/tools/read.go` (Architecture, "Data types and key algorithms"). State: **accepted**.
- `R1.AC7`, `R2.AC2`, `R3.AC5`, `R5.AC1`: end-to-end worktree CLI controllability and observability gap (proving the compiled worktree binary offline with synthetic sessions, build identity check, cursor immutability, and clean teardown). Proposed change: `TestCLITools_E2E_VerifyFactory` in `internal/cli/tools_test.go` driving `.agents/skills/verify-factory/scripts/verify-factory.sh` (`launch`, `doctor`, offline `exec`, `cleanup`) (Verification Plan). State: **accepted**.

No proposed change was rejected. No criterion is unverifiable.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `internal/tools/read.go` (`Read`, `ExpandTilde`, `ResolvePaths`, `ErrNoSessions`, `sessions.DiscoverFolders`/`DiscoverFiles`); `TestTools_R1_AC*`, `TestCLITools_E2E_VerifyFactory` |
| `R2` | `internal/tools/read.go` (`ReadSessionFile`, `ParseSince`, `sessions.CommandTokens`/`CommandKind`/`ToolFailure`, multiline Claude dedup, unresolved count); `TestTools_R2_AC*`, `TestCLITools_E2E_VerifyFactory` |
| `R3` | `internal/tools/report.go` (`Aggregate`, `MergedDuration`, consecutive repeat classification, neutral footer, zero raw content/cost); `TestTools_R3_AC*`, `TestCLITools_E2E_VerifyFactory` |
| `R4` | `internal/tools/report.go` (`Format`, 4 Markdown tables, sorting, reconciliation, `%.1fs` formatting, unresolved footer note); `TestTools_R4_AC*`, `TestCLITools_E2E_VerifyFactory` |
| `R5` | `internal/cli/tools.go` (`register`, `runTools`, `anyone` role, flag validation); `TestCLITools_R5_AC*`, `TestCommandRegistration_060Contract` |
| `NFR1` | Go standard library only (`go.mod` zero `require`), `gofmt`, `go vet`, `GOOS=darwin go build`, `-race`, injected `Zone`/`LookupEnv` seams |
| `NFR2` | Strictly read-only file reads, zero writes/locks under `state/telemetry/`, zero network/Herdr calls; `TestTools_R1_AC7`, `TestCLITools_R5_AC2`, `R5_AC5`, `TestCLITools_E2E_VerifyFactory` |
| `NFR3` | Metadata-only `ToolCallRecord` discarding raw commands/results immediately, no cost column, neutral repeat wording; `TestTools_R3_AC3`–`R3_AC5` |
| `NFR4` | `bufio.Reader` resilient line skipping, deterministic sorting and total reconciliation; `TestTools_R1_AC5`, `R1_AC6`, `R4_AC1`–`R4_AC6` |
| `C1` | Reuses exported `internal/telemetry/sessions` functions without editing `internal/telemetry/sessions/*` or `internal/costs/*` |
| `C2` | Go standard library only, no committed binary |
| `C3` | Uses existing `HOME` and `CLAUDE_CONFIG_DIR` only |
| `C4` | Synthetic test fixtures in `t.TempDir()` only |
| `C5` | `gofmt`, `go vet`, `go test -race`, `tests/lint.sh`; full `tests/run.sh` at integration |
| `C6` | Merged `verify-factory` (V) into `tool-efficiency` before design; `TestCLITools_E2E_VerifyFactory` drives `verify-factory.sh` |
| `C7` | `CHANGELOG.md`, `telemetry_parity_test.go`, and 0.6.0 help contracts untouched |

### Shared files

- **Owned exclusively by `T` (`tool-efficiency`, branch `tool-efficiency`)**:
  - `.walden/specs/tool-efficiency/{requirements,design,tasks}.md`
  - `internal/tools/read.go`, `internal/tools/report.go`, `internal/tools/tools_test.go`
  - `internal/cli/tools.go`, `internal/cli/tools_test.go`
- **Coordination with `V` (`verify-factory`)**: `V` owns `.agents/skills/verify-factory/*`, merged into `tool-efficiency` (`0ab7d42`) before this design; `T` executes `.agents/skills/verify-factory/scripts/verify-factory.sh` read-only without editing it.
- **Zero overlap with `A` (`cost-attribution`), `C` (`cost-breakdown`), and `R` (`review-rework`)**: `T` touches zero files in `internal/telemetry/`, `internal/costs/`, or existing `internal/cli/*` files. `T` can integrate independently of `A`, `C`, and `R` once `V` is merged.
