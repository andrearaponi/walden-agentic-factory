---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-13T15:58:23Z
last_modified: 2026-12-13T16:13:20Z
approved_fingerprint: sha256:07f9eeb13c34a248cdbcc414151d17ef91c0abcda0617bd5e201233484c971e7
source_design_approved_at: 2026-12-13T15:27:22Z
source_design_fingerprint: sha256:7b264a1f092db6a46b3a330c7ddf58edbfdb3a4cda5b6dbe55d7870801e0b9f7
---

# Implementation Plan

Conventions for all tasks below:

- **Files and isolation.** All new code lives in `internal/tools/read.go`, `internal/tools/report.go`, `internal/tools/tools_test.go`, `internal/cli/tools.go`, and `internal/cli/tools_test.go`. Zero files in `internal/telemetry/sessions/`, `internal/costs/`, existing `internal/cli/*`, docs (`SKILL.md`, `README.md`, `references/`, roles, templates), or `CHANGELOG.md` are edited (`C1`, `C7`). Standard library only (`go.mod` keeps zero `require` directives, `C2`).
- **Verify skill prerequisite.** `.agents/skills/verify-factory/scripts/verify-factory.sh` is already merged into this worktree and executed read-only by `TestCLITools_E2E_VerifyFactory` (`C6`).
- **Round-0 design review minors carried forward (`0.7`, `0.8`).**
  - `0.7`: In `TestCLITools_E2E_VerifyFactory`, create `<evidence>` (`os.MkdirAll(evidence, 0o755)`) and write captured `doctor` and report artifacts into `<evidence>` before calling `verify-factory.sh cleanup --scratch <scratch> --evidence <evidence>`, and explicitly unset ambient `OTEL_SDK_DISABLED` and proxy variables (`HTTP_PROXY`, `HTTPS_PROXY`, `ALL_PROXY`, `http_proxy`, `https_proxy`, `all_proxy`) on Sub-run (a) (`--allow-loopback-otel`) so telemetry would genuinely fire if `factory tools` mistakenly exported.
  - `0.8`: In `TestTools_R2_AC1_PiToolCallsAndDurationFallback`, use 4 completed `toolCall` parts (one each for `durationMs > 0`, `durationMs == 0`, negative `durationMs`, and absent `durationMs` falling back to `max(0, end - callTime)`) and assert 2 responses and 4 completed calls.
- **Test naming, clock discipline, and non-vacuous proofs.** Every acceptance criterion `R<n>.AC<m>` has a dedicated Go test named `TestTools_R<n>_AC<m>_<ShortName>` or `TestCLITools_R<n>_AC<m>_<ShortName>` verified with `go test -count=1 -v -run '^Test(Tools|CLITools)_R<n>_AC<m>_'` matching `--- PASS: Test...`. Expected values are independent hand-worked literals, never computed by the code under test. No test calls `time.Sleep`, reads real user sessions, or contacts a non-loopback endpoint. Every test line naming `time.Second`, `time.Minute`, or `time.Hour` ends with `// clock-bound` (`NFR1`). Full `tests/run.sh` runs once at integration (`C5`).

- [x] 1. Build `internal/tools` session discovery, path resolution, and streaming pi/Claude tool-call reader (`internal/tools/read.go`, `internal/tools/tools_test.go`)
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R1.AC6`, `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `R2.AC5`, `NFR1`, `NFR4`, `C1`, `C2`, `C3`, `C4`
  - Design: Architecture ("Package layout", "Data types and key algorithms (`internal/tools`)"), Options Considered (1, 2, 4), Failure Modes And Tradeoffs, Verification Plan
  - Notes: Create `internal/tools/read.go` exporting `Options` (`TargetDir`, `PiSessionsDir`, `ClaudeProjectsDir`, `Since *time.Time`, `LookupEnv func(string) (string, bool)`), `Interval`, `ToolCallRecord`, `SessionSummary`, `ErrNoSessions`, `ExpandTilde(path string, lookupEnv func(string) (string, bool)) string`, `ResolvePaths(target string, lookupEnv func(string) (string, bool)) (absPath, realPath string, err error)` (calling `ExpandTilde(target, lookupEnv)` before `filepath.Abs`, then prefix-walk symlink resolution matching `os.path.realpath` even when the target leaf does not exist), `ParseSince(text string, zone *time.Location)` (strict `len(text) == 16`, `2006-01-02 15:04`, nil `zone` defaulting to `view.MachineZone()`), `ReadSessionFile(kind, path string, since *time.Time) (SessionSummary, bool, error)`, and `Read(opts Options) ([]SessionSummary, []string, error)`. Reuse only already-exported `sessions.DiscoverFolders`, `sessions.DiscoverFiles`, `sessions.CommandTokens`, `sessions.CommandKind`, `sessions.ToolFailure`, `sessions.ParseISOSeconds`, `sessions.ParseMSSeconds`, `sessions.RatToNanos`, and `view.MachineZone()`. Stream JSONL via `bufio.NewReaderSize(f, 64*1024)` + `ReadBytes('\n')` (handling EOF without trailing newline and lines > 64 KB) + `json.Decoder` with `UseNumber()`, never reading or touching `state/telemetry/`. Store the latest non-empty session name in `SessionSummary.Agent` and leave `SessionSummary.Agent == ""` for unnamed sessions (per `design.md`; `Aggregate` applies the 19-rune pi / 8-rune Claude fallback in Task 2). Implement local `extractText(content any) string` matching `sessions.textParts` (plain string or `[]{type:"text", text:"..."}` joined with `"\n"`), discard raw command and result text immediately after `sessions.CommandKind` / `sessions.ToolFailure(..., nil)`, skip any Claude line with `isSidechain: true` at the very top before `agentName`/`assistant`/`user`, bypass `msgCounted` for missing/`null`/empty `message.id`, and apply pi timestamp precedence (`message.timestamp` ms/ISO first, then outer ISO) with `durationMs` >= 0 verbatim, negative clamped to 0, and absent/non-numeric falling back to `max(0, end - callTime)`. Add unit tests in `internal/tools/tools_test.go` using `t.TempDir()` and injected `Options.LookupEnv`:
    - `R1.AC1`: pi and Claude sessions in encoded factory folders beside another path's folder, a `subagents/` file, and an `isSidechain: true` line carrying a distinct `agentName`; second run with `CLAUDE_CONFIG_DIR` set to a custom directory and third run with `CLAUDE_CONFIG_DIR=""` falling back to `<HOME>/.claude/projects/`.
    - `R1.AC2`: symlinked target folder with one session under the link-path folder, one under the real-path folder, and a symlinked duplicate session file counted once.
    - `R1.AC3`: target path whose encoded Claude folder name exceeds 200 characters and contains `[` and `]` inside a projects folder holding a matching `<first200>-suffix` subfolder (plus a non-matching sibling).
    - `R1.AC6`: unreadable session folder (regular file at the pi folder path causing `ENOTDIR` for every UID, plus a `0o000` folder when `os.Geteuid() != 0`), directory `bad.jsonl`, unreadable `0o000` file (when non-root), corrupt JSON line, JSON array line, a >70 KB result line, and an EOF line without trailing newline beside valid session entries.
    - `R2.AC1` (finding `0.8`): pi session with 2 assistant responses, 4 completed `toolCall` parts (`durationMs > 0`, `durationMs == 0` kept verbatim without fallback, negative `durationMs` clamped to 0, and absent `durationMs` falling back to `max(0, end - callTime)`), `message.timestamp` precedence over outer ISO (and outer ISO fallback), and 1 `toolCall` with empty `id` ignored -> asserts 2 responses, 4 completed calls, exact hand-worked durations/intervals, plus subtest covering missing-timestamp `HasInterval` rules (`end == nil && callTime != nil` vs both `nil`).
    - `R2.AC2`: Claude file with 1 multiline response sharing one `message.id` across 3 `assistant` lines with 3 distinct `tool_use` parts + 1 duplicate `tool_use` with an already-seen `id` + 3 `tool_result` parts (including a clock-skew result earlier than `tool_use` clamped to 0), plus 2 assistant lines with missing/`null` `message.id` (counting individually), a `<synthetic>` model line, and an `isSidechain: true` line with a distinct `agentName` -> asserts 3 responses, 3 calls (never 4 or 6), main `agentName`, and exact non-negative intervals.
    - `R2.AC3`: completed calls across BOTH pi (`toolResult` with array-form `message.content` text blocks and `isError: true`) and Claude Code (`tool_result` with `is_error: true`) covering success, `command_exit_nonzero`, `lock_busy` (exit 75), `edit_mismatch`, and `command_timeout` -> asserts exact `Failed`, `TimedOut`, and `ErrorType` values on both CLIs.
    - `R2.AC4`: shell calls across BOTH pi `bash` (`arguments["command"]`) and Claude `Bash` (`input["command"]`) covering `wait`, `lock` (precedence over `test`: `bin/factory lock suite -- tests/run.sh`), `poll`, `proofs`, `test`, `walden`, `herdr`, `git`, `other`, unclosed quote `echo "x`, and non-string command, plus non-shell `read` and `Edit` (`CmdKind == ""`).
    - `R2.AC5`: session with 1 completed `bash` call and 1 `bash` call lacking its result -> asserts 1 completed call and `Unresolved == 1`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTools_R1_AC1_", "./internal/tools"]
      expect_output: "--- PASS: TestTools_R1_AC1_"
      covers: ["R1.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTools_R1_AC2_", "./internal/tools"]
      expect_output: "--- PASS: TestTools_R1_AC2_"
      covers: ["R1.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTools_R1_AC3_", "./internal/tools"]
      expect_output: "--- PASS: TestTools_R1_AC3_"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTools_R1_AC6_", "./internal/tools"]
      expect_output: "--- PASS: TestTools_R1_AC6_"
      covers: ["R1.AC6", "NFR4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTools_R2_AC1_", "./internal/tools"]
      expect_output: "--- PASS: TestTools_R2_AC1_"
      covers: ["R2.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTools_R2_AC2_", "./internal/tools"]
      expect_output: "--- PASS: TestTools_R2_AC2_"
      covers: ["R2.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTools_R2_AC3_", "./internal/tools"]
      expect_output: "--- PASS: TestTools_R2_AC3_"
      covers: ["R2.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTools_R2_AC4_", "./internal/tools"]
      expect_output: "--- PASS: TestTools_R2_AC4_"
      covers: ["R2.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTools_R2_AC5_", "./internal/tools"]
      expect_output: "--- PASS: TestTools_R2_AC5_"
      covers: ["R2.AC5"]

- [x] 2. Implement pure aggregation, consecutive repetition, interval-union durations, and Markdown report formatting (`internal/tools/report.go`, `internal/tools/tools_test.go`)
  - Requirements: `R2.AC6`, `R3.AC1`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC4`, `R4.AC5`, `R4.AC6`, `NFR3`, `NFR4`
  - Design: Architecture ("Package layout", "Data types and key algorithms (`internal/tools`)"), Options Considered (3, 4), Verification Plan
  - Notes: Create `internal/tools/report.go` exporting `Report`, `AgentRow`, `KindRow`, `ToolRow`, `FailureRow`, `MergedDuration(intervals []Interval) time.Duration`, `Aggregate(summaries []SessionSummary, searchedFolders []string) *Report`, and `Format(w io.Writer, rep *Report) error`. Keep `Aggregate` strictly pure (never mutate caller's `summaries` or `SessionSummary.Calls`), using a local per-session repeat cursor keyed by `"cmd:"+c.CmdKind` for shell calls and `"tool:"+c.Tool` for non-shell calls (resetting at each session boundary). Resolve each session's `Agent` label inside `Aggregate` from the latest non-empty `SessionSummary.Agent`, falling back to up to the first 19 runes of `SessionSummary.File` (pi) or 8 runes (Claude Code) when `SessionSummary.Agent == ""` (`R2.AC6`), and render it in the `Agent` column of `## By agent`. Compute `MergedDuration` by copying and filtering `EndNano > StartNano`, sorting by `(StartNano, EndNano)`, and sweeping with `if iv.EndNano > curEnd { curEnd = iv.EndNano }` so nested intervals keep the outer end. Format durations with `fmt.Sprintf("%.1fs", d.Seconds())`, sort deterministically (`Calls desc`, then primary name `asc`, then `CLI asc` for `## By agent`), omit `## Failures` when `Total.Failed == 0`, omit `+ <n> tool call(s)...` when `Total.Unresolved == 0`, and always print the neutral footer explaining that summed duration is not elapsed round time and no cost per tool is estimated. Add unit tests in `internal/tools/tools_test.go` using independent hand-worked expected values:
    - `R2.AC6`: exercise `Read` -> `Aggregate` -> `Format` over a pi session renamed by a second `session_info` line, an unnamed pi session (asserting `SessionSummary.Agent == ""` from `Read` and the 19-rune basename prefix in `Report` and the rendered `## By agent` `Agent` column), a named Claude session (`agentName`), and an unnamed Claude session (asserting `SessionSummary.Agent == ""` from `Read` and the 8-rune basename prefix in `Report` and the rendered `## By agent` `Agent` column).
    - `R3.AC1`: session 1 sequence `test, test, test, read, test, wait, wait` plus session 2 starting with `wait` (and a non-shell tool named `test` or `wait` if verifying `cmd:`/`tool:` prefix isolation) -> asserts `test` 4 calls / 2 repeated, `read` 1 / 0, `wait` 3 / 1, AND asserts via deep copy that `Aggregate` did not mutate the caller's `SessionSummary` slice.
    - `R3.AC2`: overlapping `[10:00:00, 10:00:10]` + `[10:00:05, 10:00:15]` (`20.0s` / `15.0s`), nested `[10:00:00, 10:00:20]` + `[10:00:05, 10:00:10]` (`25.0s` / `20.0s`), two concurrent agents each running `wait` on `[10:00:00, 10:05:00]` (Total `600.0s` / `300.0s`), and two sequential calls `10.0s` + `5.0s` (`15.0s` / `15.0s`).
    - `R3.AC3`: rendered report contains no header or label describing summed duration as elapsed round time, and its footer explicitly states that summed duration adds individual call durations across concurrent calls and agents and is not elapsed round time.
    - `R3.AC4`: end-to-end `Read` -> `Aggregate` -> `Format` over pi sessions with `usage.cost.total` and Claude sessions with `cost-state` plus repeated calls -> asserts zero `$`, `USD`, or cost column, and neutral repeat wording with no `waste`, `redundant`, or `inefficient` labels.
    - `R3.AC5`: `Read` -> `Aggregate` -> `Format` over sessions embedding distinct unique marker strings and `Bearer` / `ghp_` secrets in prompt text, shell commands, file paths, tool arguments, and succeeded/failed tool results -> asserts zero marker strings anywhere in the formatted report.
    - `R4.AC1`: mixed pi + Claude fixture including a session with responses and zero tool calls -> asserts exact 11-column `## By agent` header, `Calls desc / Agent asc / CLI asc` sort order (including tie-breakers), `Total` row with empty `CLI`, `Calls == Succeeded + Failed`, and `Timeouts <= Failed` on every row.
    - `R4.AC2`: fixture with `wait`, `lock`, `test`, `other` shell calls plus non-shell `read` calls -> asserts exact 8-column `## By command kind` header, shell calls only, sort order, and `Total` reconciliation; second fixture with zero shell calls -> asserts header plus zero `Total` row.
    - `R4.AC3`: mixed shell and non-shell calls across agents -> asserts exact 8-column `## By tool` header, sort order, and `Total` row identical to `## By agent`'s `Total` across `Calls`, `Succeeded`, `Failed`, `Timeouts`, `Repeated`, `Summed duration`, and `Merged duration`.
    - `R4.AC4`: fixture with 2 `command_exit_nonzero`, 1 `command_timeout`, and 1 `lock_busy` -> asserts `## Failures` header `| Error type | Calls |`, sorted rows, and `Total` = 4; all-success fixture -> asserts `## Failures` does not appear.
    - `R4.AC5`: fixture with 2 unresolved calls -> asserts `+ 2 tool call(s) without a result yet are not included in the counts or durations.` appears before the duration footer; fixture with 0 unresolved calls -> asserts no line starting with `+ `.
    - `R4.AC6`: durations of 0 ms, 650 ms, 12500 ms, and 300000 ms format as `0.0s`, `0.7s`, `12.5s`, and `300.0s`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTools_R2_AC6_", "./internal/tools"]
      expect_output: "--- PASS: TestTools_R2_AC6_"
      covers: ["R2.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTools_R3_AC1_", "./internal/tools"]
      expect_output: "--- PASS: TestTools_R3_AC1_"
      covers: ["R3.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTools_R3_AC2_", "./internal/tools"]
      expect_output: "--- PASS: TestTools_R3_AC2_"
      covers: ["R3.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTools_R3_AC3_", "./internal/tools"]
      expect_output: "--- PASS: TestTools_R3_AC3_"
      covers: ["R3.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTools_R3_AC4_", "./internal/tools"]
      expect_output: "--- PASS: TestTools_R3_AC4_"
      covers: ["R3.AC4", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTools_R3_AC5_", "./internal/tools"]
      expect_output: "--- PASS: TestTools_R3_AC5_"
      covers: ["R3.AC5", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTools_R4_AC1_", "./internal/tools"]
      expect_output: "--- PASS: TestTools_R4_AC1_"
      covers: ["R4.AC1", "NFR4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTools_R4_AC2_", "./internal/tools"]
      expect_output: "--- PASS: TestTools_R4_AC2_"
      covers: ["R4.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTools_R4_AC3_", "./internal/tools"]
      expect_output: "--- PASS: TestTools_R4_AC3_"
      covers: ["R4.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTools_R4_AC4_", "./internal/tools"]
      expect_output: "--- PASS: TestTools_R4_AC4_"
      covers: ["R4.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTools_R4_AC5_", "./internal/tools"]
      expect_output: "--- PASS: TestTools_R4_AC5_"
      covers: ["R4.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTools_R4_AC6_", "./internal/tools"]
      expect_output: "--- PASS: TestTools_R4_AC6_"
      covers: ["R4.AC6"]

- [x] 3. Wire self-registering `factory tools` CLI command (`internal/cli/tools.go`, `internal/cli/tools_test.go`)
  - Requirements: `R1.AC4`, `R1.AC5`, `R1.AC7`, `R2.AC7`, `R2.AC8`, `R5.AC1`, `R5.AC2`, `R5.AC3`, `R5.AC4`, `R5.AC5`, `NFR2`
  - Design: Architecture ("Package layout", "Data types and key algorithms (`internal/tools`)"), Failure Modes And Tradeoffs, Verification Plan
  - Notes: Create `internal/cli/tools.go` self-registering `tools` via `register(...)` in `init()` with `Roles: []string{anyone}`, `Example: "factory tools"`, `Args: [2]int{0, 0}`, unset `Order`/`HelpOrder` (preserving all 0.6.0 help contracts), and flags `--since`, `--cwd`, `--pi-sessions`, `--claude-projects` (inheriting `--factory`). Reuse `c.given(name)`, `c.option(name)`, and `c.zone()` from `internal/cli/args.go` and `internal/cli/cli.go`, returning `Wrong(...)` (exit 2) for invalid `--since` or empty `--cwd`/`--pi-sessions`/`--claude-projects` values and `Refuse(...)` (exit 1) for `*tools.ErrNoSessions` or format errors. Never call `c.caller`, `c.Env.Herdr`, `c.Env.Walden`, `c.log`, `round.Open`, or any telemetry/cursor package. Add tests in `internal/cli/tools_test.go` (isolating `HOME`, clearing ambient `CLAUDE_CONFIG_DIR`/`OTEL_*`/proxy vars with `t.Setenv`, and asserting empty `stderr` on every successful run):
    - `R1.AC4`: `--cwd` overriding `--factory` and `Exe` parent (even for a directory without `team.tsv` or `board/events.jsonl`), plus `--cwd ~/...`, `--pi-sessions ~/...`, and `--claude-projects ~/...` each expanding a leading `~` / `~/` via `HOME` (exercising `ResolvePaths`'s `ExpandTilde` on `--cwd` as well as `DiscoverFolders`'s tilde expansion on `--pi-sessions` and `--claude-projects`).
    - `R1.AC5`: empty session folders, zero-response session files, and `--since` after all responses each exit 1 with empty stdout and stderr stating `no session with a response` (`since then` iff `--since` is given) and listing every searched pi and Claude folder.
    - `R1.AC7`: in-process `cli.Main("tools")` against a scratch factory folder containing pre-existing **invalid JSON** in `state/telemetry/cursors.json` (proving `cursors.json` is never parsed or touched), a loopback `127.0.0.1:0` `httptest.NewServer` in `OTEL_EXPORTER_OTLP_ENDPOINT`, and `&herdrtest.Fake{}` -> asserts exit 0, full Markdown report on stdout, empty stderr, byte- and mtime-identical factory/cursors/session files, 0 HTTP requests, and 0 Herdr calls; second run with `state/telemetry/` absent asserts it remains absent.
    - `R2.AC7`: compile `./cmd/factory` into `t.TempDir()`, choose a `--since` boundary formatted in `view.MachineZone()` with synthetic responses placed between the UTC and `Asia/Tokyo` interpretations (plus one at the boundary, one before it, and one with an invalid timestamp), and run subprocesses with `TZ=UTC` and `TZ=Asia/Tokyo` -> asserts exit 0, empty stderr, byte-identical stdout matching the `view.MachineZone()` cutoff (not `time.Local`); also run in-process `cli.Main` with injected `Env.Zone` set to `Europe/Rome` (winter date) vs `time.UTC`, proving the cutoff shifts by 1 hour.
    - `R2.AC8`: `--since yesterday`, `--since 2026-12-13`, `--since "2026-02-30 10:00"`, and `--since ""` each exit 2 with empty stdout and stderr naming `--since`, `YYYY-MM-DD HH:MM`, and `usage: factory tools`.
    - `R5.AC1`: `factory tools --factory <other>` from a different working directory and binary path looks up and reports `<other>` sessions.
    - `R5.AC2`: `factory tools --help` and `factory tools -h` with no session folders exit 0, write empty stderr, and print stdout starting with `usage: factory tools` and listing `--since`, `--cwd`, `--pi-sessions`, `--claude-projects`, and `--factory`.
    - `R5.AC3`: `--json`, `--since` (no value), `--cwd ""`, `--pi-sessions ""`, `--claude-projects ""`, and positional `extra` each exit 2 with empty stdout and stderr naming the problem and `usage: factory tools`.
    - `R5.AC4`: `factory --help` and `factory help <role>` for all 6 roles (`orchestrator`, `spec`, `implementer`, `reviewer`, `tester`, `assistant`) list `tools` with an example accepted by `--help`, while `TestCommandRegistration_060Contract`, `TestCommands_R11_AC4_HelpWithExamples`, and `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` stay green.
    - `R5.AC5`: calling `factory tools` with `HERDR_PANE_ID` set to a registered agent pane, to a foreign pane, and unset each exit 0 with identical stdout, empty stderr, and 0 calls on `&herdrtest.Fake{}`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCLITools_R1_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestCLITools_R1_AC4_"
      covers: ["R1.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCLITools_R1_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestCLITools_R1_AC5_"
      covers: ["R1.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCLITools_R1_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestCLITools_R1_AC7_"
      covers: ["R1.AC7", "NFR2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCLITools_R2_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestCLITools_R2_AC7_"
      covers: ["R2.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCLITools_R2_AC8_", "./internal/cli"]
      expect_output: "--- PASS: TestCLITools_R2_AC8_"
      covers: ["R2.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCLITools_R5_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestCLITools_R5_AC1_"
      covers: ["R5.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCLITools_R5_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestCLITools_R5_AC2_"
      covers: ["R5.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCLITools_R5_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestCLITools_R5_AC3_"
      covers: ["R5.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^(TestCLITools_R5_AC4_.*|TestCommandRegistration_060Contract|TestCommands_R11_AC4_HelpWithExamples|TestCommands_R11_AC5_OnlyWhatTheRoleMayRun)$", "./internal/cli"]
      expect_output: "--- PASS: TestCLITools_R5_AC4_"
      covers: ["R5.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCLITools_R5_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestCLITools_R5_AC5_"
      covers: ["R5.AC5"]

- [x] 4. Add worktree-binary end-to-end verification (`verify-factory.sh`), race checks, cross-platform build, and repository gates (`internal/cli/tools_test.go`)
  - Requirements: `R1.AC7`, `R2.AC2`, `R3.AC5`, `R5.AC1`, `NFR1`, `NFR2`, `NFR3`, `NFR4`, `C1`, `C2`, `C3`, `C4`, `C5`, `C6`, `C7`
  - Design: Verification Plan, Testability Matrix, Requirement Coverage, Shared files
  - Notes: Add `TestCLITools_E2E_VerifyFactory` to `internal/cli/tools_test.go` driving `.agents/skills/verify-factory/scripts/verify-factory.sh` in `t.TempDir()`:
    1. Allocate fresh non-existent sibling paths `scratch := filepath.Join(tmp, "scratch")` and `evidence := filepath.Join(tmp, "evidence")`, create `evidence` via `os.MkdirAll(evidence, 0o755)` before cleanup (finding `0.7`), and register a `t.Cleanup` fallback calling `verify-factory.sh cleanup` if an earlier assertion fails.
    2. Run `verify-factory.sh launch --worktree <repoRoot> --scratch <scratch> --prefix vftools` (preserving host `GOCACHE`/`GOPATH` in `cmd.Env` for fast `go build`) and `verify-factory.sh doctor --scratch <scratch>`, writing doctor output to `<evidence>/doctor.txt` and asserting exit 0 and `doctor=OK`.
    3. Resolve `<scratch>/round` with `filepath.EvalSymlinks` (matching `pwd -P`) and write synthetic fixtures after `launch` under separate pi (`--<trimmed-with-dashes>--`) and Claude Code (`-<non-alnum-as-dash>`) folders: (a) a multiline Claude Code response sharing 1 `message.id` across 3 lines with 3 distinct `tool_use` parts (`input["command"]` on `Bash`: `wait`, `lock`, `test`), 1 duplicate `tool_use` `id`, 3 `tool_result` parts (success, `lock_busy` exit 75, `command_timeout`), an `isSidechain: true` line carrying a distinct `agentName`, and `cost-state`; (b) a pi session with `bash` calls (`arguments["command"]`) including overlapping and nested intervals (`[10:00:00, 10:00:20]` + `[10:00:05, 10:00:10]`), array-form `toolResult.message.content` text blocks (`isError: true` producing `command_timeout` and `edit_mismatch`), a non-shell `read` call, 1 unresolved pending `bash` call, `usage.cost.total`, and unique secret/raw-content markers (`Bearer`, `ghp_`, command/path/prompt/result sentinels).
    4. **Sub-run (a) — enabled loopback OTLP endpoint + past-EOF `cursors.json` (`R1.AC7`, finding `0.7`)**: start a loopback `127.0.0.1:0` `httptest.NewServer` counting requests via `atomic.Int64`, seed `<scratch>/round/state/telemetry/cursors.json` with past-EOF byte offsets, snapshot bytes and modification times of `cursors.json` and all fixtures, and run `verify-factory.sh exec --scratch <scratch> --allow-loopback-otel -- bin/factory tools --cwd <scratch>/round --pi-sessions <piDir> --claude-projects <claudeDir>` with `OTEL_EXPORTER_OTLP_ENDPOINT=<col.URL>` and ambient `OTEL_SDK_DISABLED`, `HTTP_PROXY`, `HTTPS_PROXY`, `ALL_PROXY`, `http_proxy`, `https_proxy`, `all_proxy` explicitly removed from `cmd.Env`. Save stdout to `<evidence>/subrun-a.out` and assert exit 0, empty stderr, exact Markdown tables (1 multiline Claude response -> 3 calls, sidechain `agentName` absent, `Merged duration < Summed duration`, `## Failures`, unresolved `+ 1` note, neutral footer, zero `$`/`USD`/waste words and zero secret/raw-content markers in stdout or stderr), 0 HTTP requests at the collector, byte- and mtime-identical `cursors.json` and fixtures, and zero fake-Herdr calls (`fake-herdr/calls.log` absent or empty). Also exercise `--factory <scratch>/round` via `<scratch>/bin/factory` from `<scratch>` (whose parent is `<scratch>`, not `<scratch>/round`) confirming identical stdout (`R5.AC1`).
    5. **Sub-run (b) — offline exec with `state/telemetry/` absent (`R1.AC7`)**: remove `<scratch>/round/state/telemetry/` and run offline `verify-factory.sh exec --scratch <scratch> -- bin/factory tools --cwd <scratch>/round --pi-sessions <piDir> --claude-projects <claudeDir>` (without `--allow-loopback-otel`). Save stdout to `<evidence>/subrun-b.out` and assert exit 0, empty stderr, byte-identical stdout to Sub-run (a), and `<scratch>/round/state/telemetry/` stays absent.
    6. Run `verify-factory.sh cleanup --scratch <scratch> --evidence <evidence>` and assert exit 0, `cleanup: ok`, `<scratch>` removed, and `<evidence>/doctor.txt`, `<evidence>/subrun-a.out`, `<evidence>/subrun-b.out` preserved and non-empty.
    Then run `-race` across `internal/tools/...` and `TestCLITools_*` + `TestCommandRegistration_*` in `internal/cli`, confirm all five new files exist, clean `gofmt -l .`, `go vet`, `GOOS=darwin go build -o /dev/null ./cmd/factory`, zero `require` in `go.mod`, zero `time.Sleep`, zero unmarked `time.Second`/`time.Minute`/`time.Hour` without `// clock-bound`, and `bash tests/lint.sh`. Full `tests/run.sh` runs once at integration on the merged tree (`C5`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCLITools_E2E_VerifyFactory$", "./internal/cli"]
      expect_output: "--- PASS: TestCLITools_E2E_VerifyFactory"
      timeout: 5m
      covers: ["R1.AC7", "R2.AC2", "R3.AC5", "R5.AC1", "NFR2", "NFR3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "./internal/tools/..."]
      expect_output: "--- PASS: TestTools_R4_AC1_"
      covers: ["NFR1", "NFR3", "NFR4"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^(TestCLITools_|TestCommandRegistration_).*", "./internal/cli"]
      expect_output: "--- PASS: TestCLITools_R2_AC7_"
      timeout: 5m
      covers: ["NFR1", "NFR2"]
    - command: ["sh", "-c", "test -f internal/tools/read.go && test -f internal/tools/report.go && test -f internal/tools/tools_test.go && test -f internal/cli/tools.go && test -f internal/cli/tools_test.go && out=$(gofmt -l .) && test -z \"$out\" && go vet ./internal/tools/... ./internal/cli/... ./cmd/factory && GOOS=darwin go build -o /dev/null ./cmd/factory && test -f go.mod && { grep -qE '^[[:space:]]*require([[:space:]]|\\()' go.mod; rc=$?; test \"$rc\" -eq 1; } && { grep -rn 'time\\.Sleep' internal/tools internal/cli/tools*.go; rc=$?; test \"$rc\" -eq 1; } && awk '/time\\.(Second|Minute|Hour)/ && !/\\/\\/ clock-bound/ { print FILENAME \":\" FNR \": \" $0; bad=1 } END { exit bad }' internal/tools/tools_test.go internal/cli/tools_test.go && bash tests/lint.sh"]
      expect_output: ", 0 failed"
      covers: ["NFR1"]
