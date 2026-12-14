---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-14T18:25:41Z
last_modified: 2026-12-14T18:34:01Z
approved_fingerprint: sha256:4f1ddd463436646dcd08a6a32e4c665188e83aee6564f460c1dcbfbbe684bb6b
source_design_approved_at: 2026-12-14T17:47:52Z
source_design_fingerprint: sha256:55586f93144ba2ec2d83e2c9328b2c64b084591f2713ddc4a0ae723d0e38269b
---

# Implementation Plan

Conventions for all tasks below:

- **Files and isolation.** Tasks 1–4 (completed) created `internal/costs/costs.go`, `internal/costs/costs_test.go`, `internal/cli/costs.go`, and `internal/cli/costs_test.go`. Tasks 5–7 (revision `cost-breakdown`) keep `internal/costs/costs.go` and `internal/costs/costs_test.go` completely untouched, add ONLY `internal/costs/breakdown.go` and `internal/costs/breakdown_test.go`, and update ONLY `internal/cli/costs.go` and `internal/cli/costs_test.go`. Zero files of `internal/telemetry/*` (`cost-attribution`), `internal/tools/*` (`tool-efficiency`), `.agents/skills/verify-factory/*` (`verify-factory`), docs (`SKILL.md`, `README.md`, `references/`, roles, templates), or `CHANGELOG.md` are edited (`C1`, `C6`). Standard library only (`go.mod` keeps zero `require` directives, `C2`).
- **Dependency prerequisite.** Tasks 5–7 depend on `verify-factory` (V, merged) and `factory-metrics-and-lifecycle` (A, `cost-attribution`, supplying `internal/telemetry/sessions.ReadAttributed`, `DimensionAttribution`, and `internal/telemetry/lifecycle.PhaseResolver`). Implementation of Tasks 5–7 starts only after A closes implementation and is merged into this worktree (`C1`).
- **Round-0 design review minors carried forward (`0.1`, `0.2`).**
  - Reuse `internal/view/zone.go#MachineZone` (not `machinezone.go`), reuse `c.given(name)` and `c.option(name)` from `internal/cli/args.go` in `internal/cli/costs.go` instead of adding a duplicate `flagVisited` helper, omit unused `Zone` from `costs.Options` (passing `zone` directly to `ParseSince(text, zone)` and `Format(w, rep, zone)` so zero dead fields exist), and reference exact lines of `scripts/session-costs.py` (`when` 45–55, pi compaction 100, Claude `compact_boundary` 131, `isinstance(recorded, ...)` 153, `glob.glob` 167/225, `minutes`/`--since` 170–171/203, flag parsing 192–209, symlink loop 212–228, `most_common` 267, space collapse 270).
  - Strengthen all seven named proofs (`R1.AC6` unreadable session folder, `R2.AC1` missing-model before `model_change` plus timestamp override/epoch-ms fallback, `R2.AC2` two lines without `message.id`, `R2.AC3` per-file `message.id` reuse plus sub-agent tool/compaction folding, `R3.AC4` sub-agent-only pre-`--since` response, `R4.AC1` same-agent equal-output CLI tie-break, `R4.AC7` `view.MachineZone()` oracle and `--since` under both `TZ` values with a winter timestamp).
- **Test naming, isolation, and non-vacuous proofs.** Every acceptance criterion `R<n>.AC<m>` has a dedicated Go test named `TestCosts_R<n>_AC<m>_<ShortName>` verified with `go test -count=1 -v -run '^TestCosts_R<n>_AC<m>_'` matching `--- PASS: TestCosts_R<n>_AC<m>_`. Expected values are independent hand-worked literals, never computed by the code under test. Every test clears ambient `OTEL_*`/`FACTORY_OTEL_CAPTURE`/`CLAUDE_CONFIG_DIR`/proxy variables (`NO_PROXY=127.0.0.1`), writes only to `t.TempDir()`, never calls `time.Sleep`, marks any real duration constant (`time.Second`, `time.Minute`, `time.Hour`) with `// clock-bound`, reads no real user sessions, and makes no external network requests. Full `tests/run.sh` runs once at integration on the merged tree (`C5`).
- **Revision `cost-rounding` (Tasks 8–11) proof costs, isolation, and carried design notes (`0.6`, `0.7`):**
  - Tasks 8 and 9 run fast inner-loop Go unit tests (`< 1 s` each). Task 10 runs the built-binary end-to-end CLI proof `TestCosts_R6_AC8_CLIRoundingOracleAndReadOnly` (with an independent `math/big.Rat` decimal oracle on rendered CLI strings, ~3–5 s, `timeout: 5m`) plus `TestCosts_E2E_VerifyFactory`, `internal/rework` compatibility, and `tests/lint.sh`. Task 11 verifies proof sensitivity in a disposable temporary copy (~2–4 s, `timeout: 5m`) before the first code review.
  - Revision `cost-rounding` edits ONLY `internal/costs/rounding.go` (new), `internal/costs/rounding_test.go` (new), `internal/costs/breakdown.go`, `internal/costs/breakdown_test.go`, and `internal/cli/costs_test.go`. `internal/costs/costs.go`, `internal/costs/costs_test.go`, `internal/cli/costs.go`, `internal/rework/*`, and `internal/cli/rework*.go` stay untouched (`C6`).
  - Finding `0.6`: in `internal/costs/rounding.go`, `SignedRoundingDiff` checks `trimmed == "" || trimmed == "?"` before calling `parseDisplayValue` so any malformed component (`"0.015"`, `"bad"`, `"1.+2"`, `"+0.01"`) makes the difference absent `("", false)` rather than being silently skipped like `"?"`, and `parseDisplayValue` validates ASCII digits `'0'..'9'` and an optional leading `'-'` explicitly (rejecting leading `'+'` and preserving `"-0.01"` -> `-1`).
  - Finding `0.7`: the two pre-existing inherited anchors in `design.md` (`internal/view/machinezone.go` -> `internal/view/zone.go`; `flagVisited` -> `c.given("since")`) are already superseded in code and will be corrected only if `design.md` is revised again.

- [x] 1. Build `internal/costs` session discovery, path resolution, and pi/Claude usage reading (`costs.go`, `costs_test.go`)
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R1.AC6`, `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `R2.AC5`, `R2.AC6`, `R2.AC7`, `R2.AC8`, `NFR1`, `NFR3`, `C1`, `C2`, `C3`, `C4`
  - Design: Architecture ("Package layout", "Core package API", "Path resolution and session discovery", "Aggregation and Markdown formatting"), Failure Modes And Tradeoffs, Verification Plan
  - Notes: Create `internal/costs/costs.go` exporting `Options` (`TargetDir`, `PiSessionsDir`, `ClaudeProjectsDir`, `Since *time.Time`, `LookupEnv func(string) (string, bool)` — omitting unused `Zone` per finding `0.2`), `Row`, `Report`, `ErrNoSessions`, `ExpandTilde`, `ResolvePaths` (prefix-walk `EvalSymlinks` matching `os.path.realpath` even when the target leaf does not exist on disk), `Read` (strictly read-only delegation to `sessions.DiscoverFolders`, `sessions.DiscoverFiles`, and `sessions.ReadUsage` with `IncludeSubagents: true`, skipping unreadable entries and zero-response sessions, returning `*ErrNoSessions` with deduplicated searched folders), and `Aggregate` (agent label fallback: first 19 Unicode runes for pi, first 8 Unicode runes for Claude Code). Add `internal/costs/costs_test.go` with `t.Parallel()`, `t.TempDir()`, and injected `Options.LookupEnv`:
    - `R1.AC1`: scratch factory path containing a dot, pi & Claude files under scratch `HOME` beside another path's files, a second run with `CLAUDE_CONFIG_DIR` set to a custom directory, and a third run with `CLAUDE_CONFIG_DIR=""` (set to empty string) falling back to `<HOME>/.claude/projects/`.
    - `R1.AC2`: symlinked factory path with one session in link-path folder, one in real-path folder, and a symlinked duplicate session file counted once, plus a non-existent target leaf under a symlinked parent (e.g. `symlinkDir/removed-round`) verifying `ResolvePaths`'s prefix-walk `EvalSymlinks` finds sessions under the resolved real path.
    - `R1.AC3`: use BOTH a target path containing `[` and `]` whose encoded Claude name exceeds 200 chars AND a `ClaudeProjectsDir` containing `[` and `]` (e.g. `projects[1]`) holding two matching subfolders (`<first200>-hash1`, `<first200>-hash2`, each with a valid session file) plus a non-matching sibling subfolder, asserting both matching sessions are found and the non-matching sibling is ignored (killing both `filepath.Glob` and single-match truncation).
    - `R1.AC6` (finding `0.1`): test BOTH an unreadable session folder (a regular file at the pi session folder path causing `ENOTDIR` for every UID, plus a `0o000` folder when `os.Geteuid() != 0`, while the Claude folder holds a valid session) AND an unreadable session file (`bad.jsonl` directory for every UID plus a `0o000` file when `os.Geteuid() != 0`) beside a valid session file containing a corrupt JSON line and a JSON array line.
    - `R2.AC1` (finding `0.1`): pi session with `user` message, `compaction`, and 3 assistant messages: (1) BEFORE `model_change`, a message with missing `message.model` (proving `-` fallback, not inherited `model_change.modelId`) whose outer line `timestamp` overrides a different `message.timestamp`; (2) after `model_change` (`big`), a message with `cost: {"total": 1.5}`, `toolCall` parts, and ISO-8601 line `timestamp`; (3) a message with numeric `cost: 2.5`, per-message `model` override, and NO outer line `timestamp` falling back to numeric epoch-ms `message.timestamp`.
    - `R2.AC2` (finding `0.1`): Claude file with 2-line response sharing `message.id` `m1` (text on line 1, `tool_use` on line 2), `m2` with 2 `tool_use` blocks, TWO distinct assistant lines without `message.id` (killing `seen[""]` bugs), a `<synthetic>` assistant line (excluded), and a `system` `compact_boundary` line.
    - `R2.AC3` (finding `0.1`): Claude `s1.jsonl` + `s1/subagents/agent-a1.jsonl` with `isSidechain: true`, REUSING `message.id` `m1` already present in `s1.jsonl` (killing shared cross-file `seen` maps), plus a sub-agent `tool_use`, a sub-agent `system` `compact_boundary`, and different `agentName` and `cost-state` inside the sub-agent file (confirming `1` session under parent's `agentName`, sub-agent response/tokens/tools/compaction/model folded, sub-agent `agentName`/`cost-state` ignored).
    - `R2.AC4`–`R2.AC8`: pi `session_info` rename and Claude `agentName`; unnamed 19-rune pi and 8-rune Claude fallbacks; zero-response session with user message + compaction + `cost-state` excluded from all counts; two Claude `cost-state` lines (taking last numeric `totalCostUSD`, ignoring boolean `totalCostUSD`); open Claude session (`Cost == nil`) alone and paired vs zero-cost pi session (`Cost == 0.00`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R1_AC1_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R1_AC1_"
      covers: ["R1.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R1_AC2_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R1_AC2_"
      covers: ["R1.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R1_AC3_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R1_AC3_"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R1_AC6_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R1_AC6_"
      covers: ["R1.AC6", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R2_AC1_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R2_AC1_"
      covers: ["R2.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R2_AC2_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R2_AC2_"
      covers: ["R2.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R2_AC3_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R2_AC3_"
      covers: ["R2.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R2_AC4_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R2_AC4_"
      covers: ["R2.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R2_AC5_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R2_AC5_"
      covers: ["R2.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R2_AC6_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R2_AC6_"
      covers: ["R2.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R2_AC7_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R2_AC7_"
      covers: ["R2.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R2_AC8_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R2_AC8_"
      covers: ["R2.AC8"]

- [x] 2. Implement `--since` parsing, grouping, and Markdown table formatting (`internal/costs/costs.go`, `internal/costs/costs_test.go`)
  - Requirements: `R3.AC1`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC4`, `R4.AC5`, `R4.AC6`, `NFR4`
  - Design: Architecture ("`--since` parsing", "Aggregation and Markdown formatting", "Parity with `scripts/session-costs.py`"), Verification Plan
  - Notes: Complete `ParseSince(text string, zone *time.Location)` (defaulting nil `zone` to `view.MachineZone()` from `internal/view/zone.go`, strict `len(text) == 16` + `time.ParseInLocation("2006-01-02 15:04", text, zone)`), row sorting (`Output` desc, `Agent` asc, `CLI` asc), model sorting (count desc, model name asc), `Format(w io.Writer, rep *Report, zone *time.Location)` (14 columns, `>= 1_000_000` `%.2fM` vs `< 1_000_000` `%.1fK`, `Cost (est.)` formatting `%.2f` / `%.2f +` / `?` with `-0.00` normalized to `0.00`, multi-space collapse matching `scripts/session-costs.py:270`, optional `+ <missing> session(s)...` paragraph, trailing `Tokens in <millions|thousands>. ...` paragraph). Add unit tests in `internal/costs/costs_test.go` with hand-worked expected literals (never calling Python or code under test to compute expectations):
    - `R3.AC1`–`R3.AC3`: `--since` inclusive boundary (`>=`), earlier responses/compactions and invalid timestamps excluded, sessions with zero post-cutoff responses dropped, pi per-response cost sum after `--since`, closed Claude session whose earliest response across main + sub-agents is `>= --since` includes `totalCostUSD`.
    - `R3.AC4` (finding `0.1`): test BOTH a closed Claude session whose main file has a response before `--since` and responses after `--since`, AND a closed Claude session whose main-file responses are all `>= --since` while its sub-agent (`subagents/agent-a1.jsonl`) has a response BEFORE `--since` (both must report unknown cost `?`/`+`).
    - `R4.AC1` (finding `0.1`): assert byte-for-byte stdout parity against hand-worked golden Markdown literals for the full mixed pi + Claude + sub-agent + unnamed fixture from `tests/session-costs.test.sh` (including `| Total | | | ... |` spacing), plus equal-count model alphabetical tie-break, equal-output different-agent tie-break, AND same-agent equal-output rows across both CLIs asserting `(same, claude)` precedes `(same, pi)`.
    - `R4.AC2`–`R4.AC6`: exact threshold fixtures (`1,000,000 -> 1.00M`, `999,999 -> 1000.0K`, `500,000 -> 500.0K`), matching `Tokens in millions.` / `Tokens in thousands.` footer, cost cells (`4.25`, `4.00 +`, `?`, and `Total`), `+ 1 session(s) ...` / `+ 2 session(s) ...` footer when uncosted sessions exist, and absence of `+ ` paragraph when all sessions are costed.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R3_AC1_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R3_AC1_"
      covers: ["R3.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R3_AC2_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R3_AC2_"
      covers: ["R3.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R3_AC3_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R3_AC3_"
      covers: ["R3.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R3_AC4_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R3_AC4_"
      covers: ["R3.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R4_AC1_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R4_AC1_"
      covers: ["R4.AC1", "NFR4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R4_AC2_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R4_AC2_"
      covers: ["R4.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R4_AC3_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R4_AC3_"
      covers: ["R4.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R4_AC4_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R4_AC4_"
      covers: ["R4.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R4_AC5_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R4_AC5_"
      covers: ["R4.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R4_AC6_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R4_AC6_"
      covers: ["R4.AC6"]

- [x] 3. Wire self-registering `factory costs` CLI command (`internal/cli/costs.go`, `internal/cli/costs_test.go`)
  - Requirements: `R1.AC4`, `R1.AC5`, `R1.AC7`, `R3.AC5`, `R4.AC7`, `R5.AC1`, `R5.AC2`, `R5.AC3`, `R5.AC4`, `R5.AC5`, `NFR2`
  - Design: Architecture ("CLI registration and flags"), Options Considered (3, 4), Verification Plan
  - Notes: Create `internal/cli/costs.go` registering `costs` via `register(...)` in `init()` with `Roles: []string{anyone}`, `Example: "factory costs"`, `Args: [2]int{0, 0}`, unset `Order`/`HelpOrder`, and flags `--since`, `--cwd`, `--pi-sessions`, `--claude-projects` (inheriting `--factory`). Reuse `c.given(name)` and `c.option(name)` from `internal/cli/args.go` (finding `0.2`) so `--since ""` and explicitly empty path flags exit 2 with `Wrong(...)`, and resolve `zone := c.zone()` (defaulting to `view.MachineZone()` from `internal/view/zone.go`). Never call `c.caller`, `c.Env.Herdr`, `c.Env.Walden`, `c.log`, or `round.Open`. Add `internal/cli/costs_test.go` (clearing ambient `CLAUDE_CONFIG_DIR`/`OTEL_*`/proxy vars and setting scratch `HOME` with `t.Setenv`):
    - `R1.AC4`: `--cwd` overriding `--factory` and `Exe` parent (including a directory without `team.tsv` and `~/...`), plus `--pi-sessions ~/...` and `--claude-projects ~/...`.
    - `R1.AC5`: empty folders, zero-response files, and `--since` after all responses (including a >200-char missing Claude prefix) each exit 1 with empty stdout and stderr naming `no session with a response` (`since then` when `--since` given, and asserting stderr does not contain `since then` when `--since` is omitted) and listing pi & Claude folders.
    - `R1.AC7`: snapshot bytes and modification times across the factory folder and session folders before/after `cli.Main("costs")`, point `OTEL_EXPORTER_OTLP_ENDPOINT` at `telemetrytest.NewCollector(t)`, inject `&herdrtest.Fake{}`, and assert zero file changes, `state/telemetry/` still absent, zero HTTP requests, and zero Herdr calls.
    - `R3.AC5`: `--since yesterday`, `--since 2026-11-20`, `--since "2026-02-30 10:00"`, and `--since ""` each exit 2 with empty stdout and stderr naming `--since`, `YYYY-MM-DD HH:MM`, and `usage: factory costs`.
    - `R4.AC7` (finding `0.1`): compile `./cmd/factory` into `t.TempDir()` and run subprocesses with `TZ=UTC` and `TZ=Asia/Tokyo` (both without `--since` and with `--since` formatted in `view.MachineZone()`), asserting that both `TZ` runs are byte-identical AND match the hand-worked expected report formatted in `view.MachineZone()` (matching `internal/cli/metrics_test.go:482-529`); also run in-process `cli.Main` with `Env.Zone` set to `time.FixedZone("CET", 3600)` (or `Europe/Rome` on winter date `2026-11-20`) vs `time.UTC` asserting +1h shift on `From`, `To`, and `--since` with identical token/cost sums, plus a row with no valid response timestamp printing empty `From`/`To`.
    - `R5.AC1`–`R5.AC5`: `--factory <other>` overrides binary parent; `--help` and `-h` exit 0 with empty stderr and all five options listed when no session folder exists; `--json`, `--since` (missing value), an explicitly empty path flag (e.g. `--cwd ""`), and `extra` exit 2 with empty stdout and `usage: factory costs` on stderr; `factory --help` and `factory help <role>` for all 6 roles list `costs` with valid example alongside M's `TestCommandRegistration_060Contract` and `help_test.go` checks; `HERDR_PANE_ID` set to registered agent pane, foreign pane, and unset all exit 0 with identical output and 0 Herdr calls.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R1_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestCosts_R1_AC4_"
      covers: ["R1.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R1_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestCosts_R1_AC5_"
      covers: ["R1.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R1_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestCosts_R1_AC7_"
      covers: ["R1.AC7", "NFR2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R3_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestCosts_R3_AC5_"
      covers: ["R3.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R4_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestCosts_R4_AC7_"
      covers: ["R4.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R5_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestCosts_R5_AC1_"
      covers: ["R5.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R5_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestCosts_R5_AC2_"
      covers: ["R5.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R5_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestCosts_R5_AC3_"
      covers: ["R5.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^(TestCosts_R5_AC4_.*|TestCommandRegistration_060Contract|TestCommands_R11_AC4_HelpWithExamples|TestCommands_R11_AC5_OnlyWhatTheRoleMayRun)$", "./internal/cli"]
      expect_output: "--- PASS: TestCosts_R5_AC4_"
      covers: ["R5.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCosts_R5_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestCosts_R5_AC5_"
      covers: ["R5.AC5"]

- [x] 4. Run end-to-end feature scenario, race checks, cross-platform build, and repository gates
  - Requirements: `NFR1`, `NFR2`, `NFR3`, `NFR4`, `C1`, `C2`, `C3`, `C4`, `C5`, `C6`
  - Design: Verification Plan, Requirement Coverage
  - Notes: Verify the entire `internal/costs` package and all `TestCosts_*` + `TestCommandRegistration_*` contract tests under `-race`, confirm all four implementation and test files exist, clean `gofmt -l .`, `go vet` (including `./cmd/factory`), macOS cross-build, zero `require` in `go.mod`, zero `time.Sleep` in `internal/costs` and `internal/cli/costs*.go`, and `tests/lint.sh`, and leave `scripts/session-costs.py`, `tests/session-costs.test.sh`, docs, roles, templates, and `CHANGELOG.md` untouched (`C6`). Full `tests/run.sh` runs at integration on the merged tree (`C5`).
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "./internal/costs/..."]
      expect_output: "--- PASS: TestCosts_R4_AC1_"
      covers: ["NFR1", "NFR3", "NFR4"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^(TestCosts_|TestCommandRegistration_).*", "./internal/cli"]
      expect_output: "--- PASS: TestCosts_R4_AC7_"
      covers: ["NFR1", "NFR2"]
    - command: ["sh", "-c", "test -f internal/costs/costs.go && test -f internal/costs/costs_test.go && test -f internal/cli/costs.go && test -f internal/cli/costs_test.go && out=$(gofmt -l .) && test -z \"$out\" && go vet ./internal/costs/... ./internal/cli/... ./cmd/factory && GOOS=darwin go build -o /dev/null ./cmd/factory && test -f go.mod && { grep -qE '^[[:space:]]*require([[:space:]]|\\()' go.mod; rc=$?; test \"$rc\" -eq 1; } && { grep -rn 'time\\.Sleep' internal/costs internal/cli/costs*.go; rc=$?; test \"$rc\" -eq 1; } && bash tests/lint.sh"]
      expect_output: ", 0 failed"
      covers: ["NFR1"]

- [x] 5. Implement read-only breakdown attribution, coverage, deterministic sorting, and Markdown formatters (`internal/costs/breakdown.go`, `internal/costs/breakdown_test.go`)
  - Requirements: `R6.AC1`, `R6.AC2`, `R6.AC3`, `R6.AC4`, `R6.AC5`, `R6.AC6`, `R6.AC7`, `NFR2`, `NFR3`, `NFR4`, `NFR5`, `C1`, `C2`, `C3`, `C4`, `C6`
  - Design: Architecture ("Package layout", "Revision `cost-breakdown` (2026-12-13): opt-in breakdowns and attributed loader", "Exported breakdown and downstream API", "Dimension parsing", "Read-only attributed loader and context inspection", "Independent per-dimension aggregation", "Breakdown Markdown formatting"), Options Considered (2, 3, 4, 5, 6), Failure Modes And Tradeoffs, Verification Plan, Testability Matrix (`R6.AC1`–`R6.AC7`), Shared files
  - Notes: Leave `internal/costs/costs.go` and `internal/costs/costs_test.go` completely untouched (reusing package-private `normalizeZero` and `formatTableLine`) and leave `internal/telemetry/*` untouched (`C1`, `C6`). Create `internal/costs/breakdown.go` exporting the exact API designed for both `factory costs --by` and downstream `review-rework` (item R): `FileStatus` (`FileOK`, `FileAbsent`, `FileEmpty`, `FileUnreadable`), `ContextStatus`, `Coverage`, `AttributedInput`, `Dimension` (`DimItem`, `DimPhase`, `DimRole`, `DimModel`), `BucketKind` (`BucketNamed`, `BucketUnattributed`, `BucketMixed`), `BreakdownRow`, `BreakdownTable`, `BreakdownReport`, `ParseDimensions`, `ReadAttributed`, `ComputeCoverage`, `BuildBreakdown`, `SortBreakdownRows`, `FormatBreakdownCost`, `FormatCoverageLine`, `FormatMissingCostNote`, `FormatTokenFooter`, and `FormatBreakdown`.
    - `ParseDimensions(raw)`: splits on `,`, trims ASCII spaces, rejects empty `raw`, empty segments (`,`, `item,`), and any unknown token with `--by takes a comma-separated list of item, phase, role, model, or all, not %q`; expands `all` in-place to `DimItem, DimPhase, DimRole, DimModel` and deduplicates repeated dimensions in first-seen order.
    - `ReadAttributed(opts)`: resolves `absPath, realPath` via `ResolvePaths`; inspects `board/events.jsonl` (`requireUTF8: false`) and `team.tsv` (`requireUTF8: true`, matching `sessions.ReadRoles`) strictly read-only (`ENOENT`/`ENOTDIR` -> `FileAbsent`, other read error or invalid UTF-8 when required -> `FileUnreadable`, empty/whitespace-only -> `FileEmpty`, else `FileOK`); calls `sessions.ReadAttributed(absPath, realPath, sessions.ReadAttributedOptions{Discover: discOpts, Since: opts.Since, IncludeSubagents: true, PhaseAt: lifecycle.PhaseResolver(absPath)})`; returns `&ErrNoSessions{Since: opts.Since != nil, Folders: attrRep.SearchedFolders}` when zero sessions are included; populates `Coverage` via `ComputeCoverage` (mutually exclusive partition: `Cost != nil` -> `CostedSessions`, else `!HasCostState` -> `OpenWithoutCostState` and `HasCostState` -> `StartedBeforeSince`). Never opens, stats, locks, creates, or writes anything under `state/telemetry/`.
    - `BuildBreakdown(input, dims)`: builds one `BreakdownTable` per dimension independently, keying buckets by `bucketKey{kind, label}` (special labels `(round)`/`(none)`/`(unassigned)`/`(unknown)` and `(mixed)` cannot collide with real names). Attributes pi responses individually with native `*resp.Cost` (default `0.0`, `HasKnownCost: true`, never incrementing `UnknownSessions`). Attributes each Claude Code session's counted responses, tool calls, tokens (main + folded sub-agents), and session cost together to A's `DimensionAttribution` (`ItemAttr`, `PhaseAttr`, `RoleAttr`, `ModelAttr`), setting `HasKnownCost: true` when `s.Cost != nil` and incrementing `UnknownSessions` when `s.Cost == nil` (never adding `0.00` for an unknown price; zero fabricated per-response Claude costs). Sums every column into `Total` (`Total.HasKnownCost` true iff any row has `HasKnownCost`).
    - `SortBreakdownRows(rows)`: orders `BucketNamed` < `BucketUnattributed` < `BucketMixed`; within `BucketNamed`, `HasKnownCost == true` before `false` (`0.00` before `?`), descending quantized cost key `math.Round(normalizeZero(cost)*1e9)` (transitive strict weak ordering treating IEEE-754 addition drift such as `0.10+0.20` vs `0.30` as tied across all permutations), descending `Output`, ascending `Label`.
    - `FormatBreakdown(w, rep)`: selects one shared token unit from `FormatTokenFooter(totalOutput)` (`>= 1_000_000` -> `%.2fM` / `millions`, else `%.1fK` / `thousands`); writes `## By <dimension>` + 9-column table (`<Item|Phase|Role|Model>`, `Responses`, `Tool calls`, `Output`, `Cache written`, `Cache read`, `Input`, `Unknown sessions`, `Known cost (est.)`) using `formatTableLine` and `FormatBreakdownCost`; writes `Coverage:` via `FormatCoverageLine`; writes factual context `Note:` line(s) only when a requested dimension depends on `board/events.jsonl` (`item`/`phase`) or `team.tsv` (`role`) AND its `FileStatus != "" && != FileOK`; writes `FormatMissingCostNote` iff `UnknownSessions > 0`; ends with `FormatTokenFooter`.
    - Add `internal/costs/breakdown_test.go` (`t.Parallel()`, `t.TempDir()`, injected `LookupEnv`, zero `time.Sleep`, independent hand-worked expected literals):
      - `TestCosts_R6_AC1_ParseDimensionsAndFormatStructure`: `ParseDimensions` (`item`, `item,phase`, `item,item`, `all`, `phase,all`), section order, token unit threshold (`1,000,000` -> `1.00M` / `millions`, `999,999` -> `1000.0K` / `thousands`), footer, pre-existing `state/telemetry/cursors.json` byte- and mtime-identical, absent `state/telemetry/` stays absent, and explicit coverage of all downstream symbols exported for `review-rework` (`C6`).
      - `TestCosts_R6_AC2_ParseDimensionsInvalid`: `""`, `"agent"`, `"item,unknown"`, `","`, `"item,"`, `" , "` each return an error naming `--by`, `item`, `phase`, `role`, `model`, and `all`.
      - `TestCosts_R6_AC3_ItemBreakdownClosedReopenAndRound`: closed pi (`0.25` `X` impl, `0.05` `X` fixes, `0.20` `Y`) + closed mixed Claude (`1.25` across `X` & `Y`) -> `X = 0.30`, `Y = 0.20`, `(mixed) = 1.25`, `Total = 1.75`; second run with pure-round Claude (`0.40`) keeps `(round) = 0.40` separate from `(mixed) = 1.25` (`Total = 2.15`); reopening mixed Claude at `2.00` updates `(mixed) = 2.00` and `Total = 2.50`.
      - `TestCosts_R6_AC4_IndependentPhaseRoleModelBreakdowns`: closed Claude (`1.00`) spanning `spec` and `implementation` of `X` with 2 models (main + sub-agent) and a `team.tsv` role (plus an unlisted agent -> `(unassigned)` and a multi-phase/multi-model pi session) -> `X = 1.00` in `## By item`, `(mixed) = 1.00` in `## By phase` (never solely final phase), role = `1.00` in `## By role`, `(mixed) = 1.00` in `## By model`, every table's `Total` matches, and every Claude `AttributedResponse.Cost == nil`.
      - `TestCosts_R6_AC5_UnknownCostsAndCoverageSplit`: costed pi (`0.30` on `X`), open Claude without `cost-state` on `X`, closed mixed Claude (`1.25` across `X` & `Y`), closed Claude started before `--since` on `Z`, plus open mixed Claude -> `X = 0.30 +` (`1` unknown), `(mixed) = 1.25 +` (`1` unknown) and `1.25` (`0` unknown) cases, `Z = ?` (`1` unknown, never `0.00`), exact `Coverage:` line (`open without cost-state` vs `started before --since`), `FormatBreakdownCost` edge cases (`""`, `"?"`, `"0.30 +"`, `"0.30"`, `-0.0 -> "0.00"`), and `+ <N> session(s) ...` paragraph present iff `UnknownSessions > 0`.
      - `TestCosts_R6_AC6_AbsentEmptyUnreadableContextNoGuessing`: absent, empty, and unreadable `board/events.jsonl` and `team.tsv` (directory in place of each file for every UID, invalid UTF-8 `team.tsv`, plus `0o000` files when `os.Geteuid() != 0`) on sessions with `Item X:` prompts and `wt/repo/core/a.go` paths -> `(round)`, `(none)`, `(unassigned)` (never `X`), exact totals preserved, factual `Note:` lines printed for affected requested dimensions, and zero spurious notes for `--by model` or zero-value `FileStatus("")`.
      - `TestCosts_R6_AC7_DeterministicSortingAndReconciliation`: tests `SortBreakdownRows` over all 6 permutations of `[{A, 1.0000000015, 100}, {B, 1.0000000008, 200}, {C, 1.0000000000, 300}]` (proving transitive strict weak ordering -> 1 unique order), IEEE-754 decimal addition drift (`0.10+0.20` vs `0.30`), `0.00` pi before named `?`, special unattributed bucket before `(mixed)`, and exact column-by-column reconciliation with `Total` across all four dimensions.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCosts_R6_AC1_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R6_AC1_"
      covers: ["R6.AC1", "NFR2", "C6"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCosts_R6_AC2_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R6_AC2_"
      covers: ["R6.AC2"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCosts_R6_AC3_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R6_AC3_"
      covers: ["R6.AC3", "NFR5", "C1", "C3", "C4"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCosts_R6_AC4_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R6_AC4_"
      covers: ["R6.AC4", "NFR5"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCosts_R6_AC5_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R6_AC5_"
      covers: ["R6.AC5", "NFR5"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCosts_R6_AC6_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R6_AC6_"
      covers: ["R6.AC6", "NFR3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCosts_R6_AC7_", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R6_AC7_"
      covers: ["R6.AC7", "NFR4"]

- [x] 6. Wire `--by` flag, usage, and opt-in breakdown dispatch in `internal/cli/costs.go` (`internal/cli/costs_test.go`)
  - Requirements: `R4.AC1`, `R5.AC2`, `R5.AC3`, `R5.AC4`, `R6.AC1`, `R6.AC2`, `R6.AC5`, `R6.AC6`, `NFR2`, `NFR3`, `NFR4`, `NFR5`, `C6`
  - Design: Architecture ("CLI registration and flags", "Revision `cost-breakdown` (2026-12-13): opt-in breakdowns and attributed loader"), Options Considered (7), Verification Plan, Testability Matrix (`R5.AC2`, `R5.AC3`, `R5.AC4`, `R6.AC1`, `R6.AC2`, `R6.AC5`, `R6.AC6`), Shared files
  - Notes: Update `internal/cli/costs.go` without modifying any other CLI registration file (`C6`):
    - Update `Usage` to ``costs [--by <dimensions>] [--since "YYYY-MM-DD HH:MM"] [--cwd <dir>] [--pi-sessions <dir>] [--claude-projects <dir>] [--factory <folder>]``.
    - Register `"by"` in `Flags` (`"break down usage and cost by item, phase, role, model, or all (comma-separated)"`).
    - In `runCosts`: keep the `--by` omitted path calling `costs.Read(opts)` and `costs.Format(c.Env.Stdout, rep, zone)` completely unchanged (`R4.AC1`); when `c.given("by")`, call `dims, err := costs.ParseDimensions(c.option("by"))` returning `Wrong("%v", err)` before reading any folder (`R6.AC2`), then `input, err := costs.ReadAttributed(opts)` returning `Refuse("factory costs: %v", err)` on error (`R1.AC5`), then `brep := costs.BuildBreakdown(input, dims)` and `costs.FormatBreakdown(c.Env.Stdout, brep)` (`R6.AC1`). Never call `c.caller`, `c.Env.Herdr`, `c.Env.Walden`, `c.log`, or `round.Open`.
    - In `internal/cli/costs_test.go`: strengthen existing `TestCosts_R5_AC2_HelpFlags` to also assert `--by` and `TestCosts_R5_AC3_WrongCallsExit2` to also assert `costs --by` (missing value) exits 2, and add four new tests (clearing ambient `CLAUDE_CONFIG_DIR`/`OTEL_*`/proxy vars):
      - `TestCosts_R5_AC2_HelpIncludesBy`: runs `costs --help` and `costs -h` without session folders asserting exit 0, empty stderr, stdout starting with `usage: factory costs` and listing all six options (`--by`, `--since`, `--cwd`, `--pi-sessions`, `--claude-projects`, `--factory`), plus `costs --by` (missing value) exiting 2 with empty stdout and `usage: factory costs` on stderr (`R5.AC3`).
      - `TestCosts_R6_AC1_CLIByFlagOfflineAndCursorImmutable`: runs `cli.Main` with `--by item`, `--by item,phase`, `--by item,item`, `--by all`, and without `--by` (confirming exact default 14-column agent table of `R4.AC1`), against both pre-existing `state/telemetry/cursors.json` and absent `state/telemetry/`, with `OTEL_EXPORTER_OTLP_ENDPOINT` pointing to `telemetrytest.NewCollector(t)` and `&herdrtest.Fake{}`, asserting exit 0, empty stderr, expected `## By <dim>` order, `Coverage:` line, byte- and mtime-identical `cursors.json` (or absent `state/telemetry/`) and session files, 0 HTTP requests, and 0 Herdr calls; also confirms `--by item` with no included sessions exits 1 with empty stdout and searched folders on stderr (`R1.AC5`).
      - `TestCosts_R6_AC2_CLIByInvalidExits2`: runs `cli.Main` with `--by ""`, `--by agent`, `--by item,unknown`, `--by ,`, and `--by item,`, asserting exit 2, empty stdout, and stderr naming `--by`, `item`, `phase`, `role`, `model`, `all`, and `usage: factory costs`.
      - `TestCosts_R6_AC6_CLIAbsentAndUnreadableContext`: runs `cli.Main` with `--by all` and `--by model` on a target folder with missing `board/events.jsonl` and `team.tsv`, and a second run with unreadable directories (`board/events.jsonl/`, `team.tsv/`, plus `0o000` files when `os.Geteuid() != 0`), asserting exit 0, `(round)`/`(none)`/`(unassigned)` without guessing `X`, exact totals, factual `Note:` lines on `--by all`, and no spurious note on `--by model`.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCosts_R5_AC2_HelpIncludesBy$", "./internal/cli"]
      expect_output: "--- PASS: TestCosts_R5_AC2_HelpIncludesBy"
      covers: ["R5.AC2", "R5.AC3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCosts_R6_AC1_CLIByFlagOfflineAndCursorImmutable$", "./internal/cli"]
      expect_output: "--- PASS: TestCosts_R6_AC1_CLIByFlagOfflineAndCursorImmutable"
      covers: ["R6.AC1", "R4.AC1", "R6.AC5", "NFR2", "NFR4", "NFR5"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCosts_R6_AC2_CLIByInvalidExits2$", "./internal/cli"]
      expect_output: "--- PASS: TestCosts_R6_AC2_CLIByInvalidExits2"
      covers: ["R6.AC2"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCosts_R6_AC6_CLIAbsentAndUnreadableContext$", "./internal/cli"]
      expect_output: "--- PASS: TestCosts_R6_AC6_CLIAbsentAndUnreadableContext"
      covers: ["R6.AC6", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^(TestCosts_R5_AC2_HelpIncludesBy|TestCosts_R5_AC4_RegistrationAndRoleHelp|TestCommandRegistration_060Contract|TestCommands_R11_AC4_HelpWithExamples|TestCommands_R11_AC5_OnlyWhatTheRoleMayRun)$", "./internal/cli"]
      expect_output: "--- PASS: TestCosts_R5_AC2_HelpIncludesBy"
      covers: ["R5.AC4", "C6"]

- [x] 7. Prove end-to-end CLI and OTLP collector reconciliation via `verify-factory.sh` and repository gates (`internal/cli/costs_test.go`)
  - Requirements: `R6.AC3`, `R6.AC4`, `R6.AC5`, `NFR1`, `NFR2`, `NFR5`, `C1`, `C2`, `C4`, `C5`, `C6`
  - Design: Verification Plan (`TestCosts_E2E_VerifyFactory` Steps 1–4), Testability Matrix (`R6.AC3`), Shared files
  - Notes: Add `TestCosts_E2E_VerifyFactory` in `internal/cli/costs_test.go` driving the real worktree CLI binary through `.agents/skills/verify-factory/scripts/verify-factory.sh` (`launch`, `doctor`, `exec`, `exec --allow-loopback-otel`, `cleanup`) against a loopback mock OTLP/HTTP collector (`telemetrytest.NewCollector(t)` on `127.0.0.1:0`) with zero `time.Sleep` and any real duration constant marked `// clock-bound`:
    1. Pre-create fresh sibling `<scratch>` and `<evidence>` directories under `t.TempDir()`, run `.agents/skills/verify-factory/scripts/verify-factory.sh launch --worktree <repoRoot> --scratch <scratch>` preserving host `GOCACHE`/`GOPATH` (clearing ambient `OTEL_*`/`FACTORY_OTEL_CAPTURE`/`HTTP_PROXY`/`HTTPS_PROXY`/`ALL_PROXY`), and run `verify-factory.sh doctor --scratch <scratch>` asserting exit `0` and `doctor=OK`. Seed valid synthetic `board/events.jsonl` directly under `<scratch>/round/board/` without starting `agents up` (passing `bin/factory log verify`, with `X` transitioning `spec` -> `implementation` -> `review` round 1 -> `fixes`, and `Y` in `implementation`, matching `internal/board/apply.go`) and update `<scratch>/round/team.tsv` to match the synthetic agent names. Place the synthetic pi session (`0.25` on `X` first implementation, `0.05` on `X` post-review `fixes`, `0.20` on `Y` implementation) under `<scratch>/home/.pi/agent/sessions/<encoded-round>/...` and the closed mixed Claude Code session (`1.25` across `X` and `Y`) under `<scratch>/claude/projects/<encoded-round>/...` so offline `bin/factory costs` and `bin/factory telemetry export` discover and read the exact same session files via `HOME=<scratch>/home` and `CLAUDE_CONFIG_DIR=<scratch>/claude`.
    2. Run offline `bin/factory costs --by all` and default `bin/factory costs` via `verify-factory.sh exec --scratch <scratch>` (without `--allow-loopback-otel`, telemetry disabled) with `HOME=<scratch>/home` and `CLAUDE_CONFIG_DIR=<scratch>/claude`: assert `state/telemetry/` is not created, collector receives `0` requests, `## By item` reports `X = 0.30`, `Y = 0.20`, `(mixed) = 1.25`, `Total = 1.75`, every breakdown (`item`, `phase`, `role`, `model`) reconciles independently to `Total = 1.75` (with both of `X`'s pi responses attributed to phase `"implementation"` matching `internal/board/apply.go`, never asserting a phase named `"fixes"`), `Coverage:` reports `2/2 included sessions costed (0 unknown: 0 open without cost-state, 0 started before --since).`, and default `bin/factory costs` reconciles to `Total = 1.75`.
    3. Run `bin/factory telemetry export` followed by `bin/factory telemetry export --final` via `verify-factory.sh exec --scratch <scratch> --allow-loopback-otel` with `HOME=<scratch>/home`, `CLAUDE_CONFIG_DIR=<scratch>/claude`, `OTEL_EXPORTER_OTLP_ENDPOINT=<col.URL>`, `FACTORY_OTEL_CAPTURE=metadata`, `NO_PROXY=127.0.0.1`, and ambient `OTEL_SDK_DISABLED`, `HTTP_PROXY`, `HTTPS_PROXY`, and `ALL_PROXY` cleared. Assert collector `factory.cost.usd` matches `X = 0.30`, `Y = 0.20`, `factory.cost.attribution=mixed` (no `factory.item.id`) = `1.25`, `Total = 1.75`; assert zero `factory.cost.estimated_usd` on every Claude Code `gen_ai.chat` span and on every `agent.turn`/`agent.session` span of both CLIs (`agent-session-tracing` R2 AC6); and assert pi's `gen_ai.chat` span costs (`0.50`) match pi's `factory.cost.usd` subtotal rather than being added on top (no double-counting across metrics and spans). Snapshot `state/telemetry/cursors.json` bytes and mtime, re-run offline `bin/factory costs --by all` (telemetry disabled), and assert `cursors.json` is byte- and mtime-identical.
    4. Reopen the mixed Claude Code session by appending a new response on `Y` and `cost-state` `totalCostUSD: 2.00`, run a fresh `bin/factory telemetry export --final` subprocess (process restart loading `cursors.json`, same isolated loopback env with cleared `OTEL_SDK_DISABLED`/proxy vars): assert ONLY `+0.75` is emitted on the mixed series with `startTimeUnixNano == previous timeUnixNano` and cumulative collector total is `2.50`. Run a second fresh `bin/factory telemetry export --final` subprocess: assert `0` new points are emitted and cumulative collector total stays `2.50`. Re-run offline `bin/factory costs --by all` (telemetry disabled) asserting `X = 0.30`, `Y = 0.20`, `(mixed) = 2.00`, `Total = 2.50` across all four breakdowns without touching `cursors.json`. Save captured outputs to `<evidence>` and run `verify-factory.sh cleanup --scratch <scratch> --evidence <evidence>` asserting exit `0`, `<scratch>` is removed, zero processes survive, and `<evidence>` is preserved.
    Verify `internal/costs` under `-race`, clean `gofmt -l`, `go vet`, macOS cross-build (`GOOS=darwin go build -o /dev/null ./cmd/factory`), stdlib-only `go.mod` (zero `require`), zero `time.Sleep` in `internal/costs` and `internal/cli/costs*.go`, and `bash tests/lint.sh`. Leave `internal/costs/costs.go`, `internal/costs/costs_test.go`, `internal/telemetry/*`, `internal/tools/*`, docs, roles, templates, and `CHANGELOG.md` untouched (`C6`). Full `tests/run.sh` runs once at integration on the merged tree (`C5`).
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCosts_E2E_VerifyFactory$", "./internal/cli"]
      expect_output: "--- PASS: TestCosts_E2E_VerifyFactory"
      timeout: 5m
      covers: ["R6.AC3", "R6.AC4", "R6.AC5", "NFR2", "NFR5", "C1", "C4"]
    - command: ["sh", "-c", "test -f internal/costs/breakdown.go && test -f internal/costs/breakdown_test.go && go test -race -count=1 -v ./internal/costs/..."]
      expect_output: "--- PASS: TestCosts_R6_AC7_"
      covers: ["NFR1", "NFR3", "NFR4", "NFR5"]
    - command: ["sh", "-c", "test -f internal/costs/costs.go && test -f internal/costs/costs_test.go && test -f internal/costs/breakdown.go && test -f internal/costs/breakdown_test.go && test -f internal/cli/costs.go && test -f internal/cli/costs_test.go && out=$(gofmt -l internal/costs internal/cli/costs.go internal/cli/costs_test.go) && test -z \"$out\" && go vet ./internal/costs/... ./internal/cli/... ./cmd/factory && GOOS=darwin go build -o /dev/null ./cmd/factory && { grep -qE '^[[:space:]]*require([[:space:]]|\\()' go.mod; rc=$?; test \"$rc\" -eq 1; } && { grep -rn 'time\\.Sleep' internal/costs internal/cli/costs*.go; rc=$?; test \"$rc\" -eq 1; } && bash tests/lint.sh"]
      expect_output: ", 0 failed"
      covers: ["NFR1", "C2", "C5", "C6"]

- [x] 8. Implement shared exact-decimal rounding helpers and single-table dual-axis note formatter (`internal/costs/rounding.go`, `internal/costs/rounding_test.go`) (revision `cost-rounding`)
  - Requirements: `R6.AC12`, `NFR1`, `NFR2`, `NFR3`, `NFR4`, `C2`, `C6`
  - Design: Architecture ("Revision `cost-rounding` (2026-12-14): shared exact-decimal rounding helpers and outside-the-table notes"), Options Considered (8, 9), Failure Modes And Tradeoffs, Testability Matrix (`R6.AC12`), Shared files
  - Notes: Create `internal/costs/rounding.go` exporting `RoundingEntry{Label, Diff string}`, `SignedRoundingDiff(total string, components []string) (string, bool)`, `TableRoundingDiffs(headers []string, rows [][]string, totalRow []string, rowCheckColIndices []int, rowTotalColIndex int, colCheckIndices []int) (rowDiffs, colDiffs []RoundingEntry)`, and `FormatRoundingNote(tableHeading string, rowDiffs, colDiffs []RoundingEntry) string`. Pure stateless Go stdlib only (zero `float64`, zero filesystem/env/network access):
    - `parseDisplayValue(raw string) (scaled int64, kind decimalKind, ok bool)` (carrying finding `0.6`): trims ASCII whitespace; rejects `""` and `"?"`; detects trailing `" +"` (USD, 2 decimals), `"K"` (thousands, 1 decimal), `"M"` (millions, 2 decimals), or plain USD (2 decimals); tracks optional leading `'-'` explicitly (rejecting `'+'` anywhere in whole or frac); validates every byte of `whole` (length >= 1) and `frac` (length == decimals) is an ASCII digit `'0'..'9'`; parses exact `int64` without `float64`, scaling `whole*scale + frac` and negating when `neg` (so `"-0.01"` yields `-1`, never `+1`).
    - `SignedRoundingDiff`: parses `total` (`if !totalOK { return "", false }`); iterates `components`, skipping ONLY `trimmed == "" || trimmed == "?"` (never converting `"?"` to `0`) and returning `("", false)` on ANY malformed component or unit mismatch (`k != totalKind`); guards `if knownCount == 0 { return "", false }`; computes `delta := totalVal - sum`; returns `("", false)` when `delta == 0` (never emitting `+0.00`, `-0.00`, `+0.0K`, `+0.00M`); formats exact signed `+`/`-` output (`+0.01`, `-0.01`, `+0.1K`, `-0.01M`).
    - `TableRoundingDiffs`: checks bounds on every row/column index (no panics on short rows or out-of-range indices); checks each row in `rows` and `totalRow` horizontally when `len(rowCheckColIndices) > 0 && rowTotalColIndex >= 0`, and each column in `colCheckIndices` vertically across `rows` against `totalRow`.
    - `FormatRoundingNote`: drops entries with empty trimmed `Label` or `Diff`; returns `""` when both slices are empty; formats `"row <L> <D>"` / `"rows <L1> <D1>, ..."` and `"column <L> <D>"` / `"columns <L1> <D1>, ..."` joined by `"; "` inside `"Rounding difference in <tableHeading> (displayed total minus sum of displayed known values): <axes>."` (never starting with `"Note:"`).
    - Add `internal/costs/rounding_test.go` (`t.Parallel()`, zero `time.Sleep`) with `TestCosts_R6_AC12_RoundingHelpersAndDualAxisNote` asserting: USD `+0.01` / `-0.01` / `0.01 +`, token `+0.1K` / `-0.01M`, zero omission (`0.25 + 0.05`, `0.00 + 0.00`), absent cases (`"?"` total, `""` total, empty slice `[]` against `"1.00"` with diagnostic naming `"1.00"`, all-`"?"` `["?"]` against `"0.01"`), malformed component rejection paired with a valid known component (`["0.50", "0.015"]`, `["0.50", "bad"]`, `["0.50", "1.+2"]`, `["0.50", "+0.01"]` against `"1.00"`, each returning `("", false)` rather than `("+0.50", true)`), negative-value sign preservation (`SignedRoundingDiff("-0.03", []string{"-0.01", "-0.01"}) -> ("-0.01", true)` and `SignedRoundingDiff("0.00", []string{"-0.01", "0.01"}) -> ("", false)`), unit mismatch (`["0.1K"]` vs `"0.01M"`), out-of-bounds `TableRoundingDiffs` safety, and full dual-axis `TableRoundingDiffs` -> `FormatRoundingNote` round-trip on a rendered table whose data row `Round` and `totalRow` `Total` have `+0.01` horizontal differences and whose columns `Round` (`-0.01`) and `Known cost (est.)` (`+0.01`) have vertical differences, asserting both returned slices and the formatted note (`rows Round +0.01, Total +0.01; columns Round -0.01, Known cost (est.) +0.01.`, zero `"Note:"` prefix).
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCosts_R6_AC12_RoundingHelpersAndDualAxisNote$", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R6_AC12_RoundingHelpersAndDualAxisNote"
      covers: ["R6.AC12", "NFR2", "NFR3", "C6"]

- [x] 9. Wire signed rounding-difference notes into `FormatBreakdown` and add unit tests (`internal/costs/breakdown.go`, `internal/costs/breakdown_test.go`) (revision `cost-rounding`)
  - Requirements: `R6.AC4`, `R6.AC5`, `R6.AC7`, `R6.AC8`, `R6.AC9`, `R6.AC10`, `R6.AC11`, `NFR4`, `NFR5`, `C6`
  - Design: Architecture ("Wiring inside `FormatBreakdown`"), Failure Modes And Tradeoffs, Verification Plan, Testability Matrix (`R6.AC7`–`R6.AC11`)
  - Notes: Leave `internal/costs/costs.go`, `internal/costs/costs_test.go`, `internal/cli/costs.go`, `internal/rework/*`, and `internal/cli/rework*.go` completely untouched (`C6`). In `internal/costs/breakdown.go#FormatBreakdown`, collect each table's rendered data row cells and `totalCells` as the table is written, then call `TableRoundingDiffs(head, renderedRows, totalCells, nil, -1, []int{3, 4, 5, 6, 8})` and `FormatRoundingNote("## By "+string(tbl.Dimension), nil, colDiffs)`: when non-empty, append `\n<note>\n` immediately after that table's `Total` row (leaving all row cells, authoritative `Total` cells, `Coverage:`, `Note:` context lines, missing-cost paragraph, and token footer untouched). Add four focused unit tests in `internal/costs/breakdown_test.go` (`t.Parallel()`, zero `time.Sleep`, `// clock-bound` on any `time.(Second|Minute|Hour)` literal):
    - `TestCosts_R6_AC8_BreakdownSignedRoundingNotes`: two distinct pi agents sharing one `team.tsv` role (`implementer`) recording `0.014` each (and second run `0.016` each) on different models and phases of `X` with rounding token counts across all four token columns (`output: 499940` -> `+0.1K`, `cacheWrite: 140` -> `+0.1K`, `cacheRead: 160` -> `-0.1K`, `input: 140` -> `+0.1K`) -> `## By phase` and `## By model` print outside-the-table notes naming all five rounded columns (`Output +0.1K, Cache written +0.1K, Cache read -0.1K, Input +0.1K, Known cost (est.) +0.01`, or `-0.01` on `0.016`), `## By item` and `## By role` print no rounding note, zero rounding rows inside tables, and authoritative `Total` cells (`0.03`, `999.9K`, `0.3K`, `0.3K`, `0.3K`) stay unchanged.
    - `TestCosts_R6_AC9_ZeroDiffAndDefaultCostsUnchanged`: `0.25 + 0.05` exact sum and `0.00 + 0.00` all-zero print zero `Rounding difference` lines on `--by all`; calling `costs.Format` (default report without `--by`) on the two-agent `0.014 + 0.014` fixture renders two `0.01` agent rows against `Total` `0.03` with zero rounding note (byte-identical to `R4.AC1`).
    - `TestCosts_R6_AC10_UnknownPartialRoundMixedAndSince`: (a) unknown-only `?` table omits cost rounding note while still reconciling rounded token columns; (b) `--since` run with `0.01 +` (`0.014` pi + open Claude without `cost-state`), `0.01` (`0.014` pi), and `?` (closed Claude started before `--since`) vs `Total` `0.03 +` prints `+0.01` for `Known cost (est.)` while preserving `?`, `+`, `Unknown sessions`, exact `Coverage:` split, and missing-cost paragraph; (c) `0.30 +` and `?` vs `0.30 +` omits cost rounding note; (d) `(round)` `0.014` + `(mixed)` `0.014` vs `0.03` prints `+0.01` for `Known cost (est.)`.
    - `TestCosts_R6_AC11_KMBoundaryTokenRounding`: fixtures totaling `999,880` (`499.9K + 499.9K` vs `999.9K` -> `+0.1K`), `999,999` (`499.9K + 500.1K` vs `1000.0K` -> omitted), and `1,002,000` (`0.33M * 3` vs `1.00M` -> `+0.01M`) output tokens.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCosts_R6_AC8_BreakdownSignedRoundingNotes$", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R6_AC8_BreakdownSignedRoundingNotes"
      covers: ["R6.AC4", "R6.AC7", "R6.AC8", "NFR4", "NFR5"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCosts_R6_AC9_ZeroDiffAndDefaultCostsUnchanged$", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R6_AC9_ZeroDiffAndDefaultCostsUnchanged"
      covers: ["R6.AC9", "NFR4"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCosts_R6_AC10_UnknownPartialRoundMixedAndSince$", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R6_AC10_UnknownPartialRoundMixedAndSince"
      covers: ["R6.AC5", "R6.AC10", "NFR5"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCosts_R6_AC11_KMBoundaryTokenRounding$", "./internal/costs"]
      expect_output: "--- PASS: TestCosts_R6_AC11_KMBoundaryTokenRounding"
      covers: ["R6.AC11", "NFR4"]
    - command: ["sh", "-c", "test -f internal/costs/rounding.go && go test -race -count=1 -v ./internal/costs/..."]
      expect_output: "--- PASS: TestCosts_R6_AC6_AbsentEmptyUnreadableContextNoGuessing"
      covers: ["R6.AC6", "NFR1"]

- [x] 10. Prove rendered CLI rounding notes with an independent `math/big.Rat` decimal oracle, read-only/offline guarantees, end-to-end compatibility, and tree hygiene (`internal/cli/costs_test.go`) (revision `cost-rounding`)
  - Requirements: `R6.AC8`, `R6.AC9`, `R6.AC10`, `R6.AC11`, `NFR1`, `NFR2`, `NFR4`, `NFR5`, `C2`, `C4`, `C5`, `C6`
  - Design: Verification Plan, Testability Matrix (`R6.AC8`–`R6.AC11`), Shared files
  - Notes: Leave `internal/cli/costs.go` untouched (`C6`). Add `TestCosts_R6_AC8_CLIRoundingOracleAndReadOnly` (built-binary end-to-end CLI proof) in `internal/cli/costs_test.go` building `./cmd/factory` into `t.TempDir()`, clearing ambient `OTEL_*`/`CLAUDE_CONFIG_DIR`/proxy env (`NO_PROXY=127.0.0.1`), and verifying rendered CLI stdout with a standalone `math/big.Rat` decimal oracle defined inside `costs_test.go` (parsing `## By <dim>` headings, `| ... |` Markdown table rows, `Total` row, and outside-the-table `Rounding difference in ...` lines without calling any symbol in `internal/costs/rounding.go`). Exercise every required case on synthetic fixtures written under `t.TempDir()` (zero dependency on any prior round's files):
    - Two distinct pi agents sharing `implementer` role on `0.014 + 0.014` with rounding token counts across all four token columns (`output: 499940`, `cacheWrite: 140`, `cacheRead: 160`, `input: 140` -> all five rounded columns `Output +0.1K`, `Cache written +0.1K`, `Cache read -0.1K`, `Input +0.1K`, `Known cost (est.) +0.01` reported in `## By phase` and `## By model`; omitted in `## By item` and `## By role`; default `factory costs` without `--by` renders two `0.01` rows vs `Total` `0.03` with zero rounding note) and `0.016 + 0.016` (`-0.01`);
    - Exact sum `0.25 + 0.05` and all-zero `0.00 + 0.00` (zero rounding notes);
    - Unknown-only `?` (no cost rounding note, token columns reconciled), `--since` with `0.01 +` / `0.01` / `?` (started-before-`--since` closed Claude session) vs `Total` `0.03 +` (`+0.01` + exact `Coverage:` split + missing-cost note), `0.30 +` / `?` vs `0.30 +` (omitted), and `(round)` `0.014` + `(mixed)` `0.014` vs `0.03` (`+0.01`);
    - K/M boundaries: `999,880` (`+0.1K`), `999,999` (`499.9K + 500.1K` vs `1000.0K`, omitted), and `1,002,000` (`0.33M * 3` vs `1.00M`, `+0.01M`);
    - Strictly read-only and offline (`NFR2`): point `OTEL_EXPORTER_OTLP_ENDPOINT` at a loopback `telemetrytest.NewCollector(t)`, snapshot SHA-256 bytes and mtimes of all session files, `board/events.jsonl`, `team.tsv`, and pre-existing `state/telemetry/cursors.json` before and after running `bin/factory costs --by all` and `bin/factory costs`, asserting zero file/cursor mutations and zero HTTP requests.
    - Also assert the `math/big.Rat` oracle agrees with rendered `--by all` output in `TestCosts_E2E_VerifyFactory`. Mark every non-waited `time.(Second|Minute|Hour)` literal with `// clock-bound`.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCosts_R6_AC8_CLIRoundingOracleAndReadOnly$", "./internal/cli"]
      expect_output: "--- PASS: TestCosts_R6_AC8_CLIRoundingOracleAndReadOnly"
      covers: ["R6.AC8", "R6.AC9", "R6.AC10", "R6.AC11", "NFR2", "NFR4", "NFR5", "C4"]
      timeout: 5m
    - command: ["sh", "-c", "set -eu; test -f internal/costs/rounding.go && test -f internal/costs/rounding_test.go || { echo 'missing rounding files'; exit 1; }; cli_out=$(go test -race -count=1 -v -run '^(TestCosts_E2E_VerifyFactory|TestCommandRegistration_060Contract)$' ./internal/cli 2>&1) || { printf '%s\\n' \"$cli_out\"; exit 1; }; printf '%s\\n' \"$cli_out\" | grep -Fq -- '--- PASS: TestCosts_E2E_VerifyFactory' || { printf '%s\\n' \"$cli_out\"; exit 1; }; printf '%s\\n' \"$cli_out\" | grep -Fq -- '--- PASS: TestCommandRegistration_060Contract' || { printf '%s\\n' \"$cli_out\"; exit 1; }; rew_out=$(go test -race -count=1 -v ./internal/rework 2>&1) || { printf '%s\\n' \"$rew_out\"; exit 1; }; printf '%s\\n' \"$rew_out\" | grep -Fq -- '--- PASS: TestRework_' || { printf '%s\\n' \"$rew_out\"; exit 1; }; out=$(gofmt -l .); [ -z \"$out\" ] || { printf '%s\\n' \"$out\"; exit 1; }; go vet ./internal/costs/... ./internal/cli/... ./internal/rework/... ./cmd/factory; GOOS=darwin go build -o /dev/null ./cmd/factory; [ -f go.mod ] || { echo 'missing go.mod'; exit 1; }; if grep -qE '^[[:space:]]*require([[:space:]]|\\()' go.mod; then echo 'go.mod has require'; exit 1; fi; set +e; sleeps=$(grep -rn 'time\\.Sleep' internal/costs internal/cli/costs*.go); src=$?; set -e; [ \"$src\" -le 1 ] || exit 2; [ -z \"$sleeps\" ] || { echo 'time.Sleep found'; printf '%s\\n' \"$sleeps\"; exit 1; }; set +e; hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' internal/costs internal/cli/costs_test.go); rc=$?; set -e; [ \"$rc\" -le 1 ] || exit 2; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$' || true); [ -z \"$bad\" ] || { printf '%s\\n' \"$bad\"; exit 1; }; bash tests/lint.sh"]
      expect_output: ", 0 failed"
      covers: ["NFR1", "C2", "C5", "C6"]
      timeout: 5m

- [x] 11. Verify proof sensitivity of `SignedRoundingDiff` and `FormatBreakdown` rounding tests in a disposable copy (revision `cost-rounding`)
  - Requirements: `R6.AC8`, `R6.AC12`, `NFR4`
  - Design: Verification Plan, Testability Matrix (`R6.AC8`, `R6.AC12`)
  - Notes: Portable read-only negative-control check before the first code review: copies `go.mod`, `skill.go`, `SKILL.md`, `cmd`, and `internal` into a temporary directory outside the worktree (leaving the worktree byte-identical), runs with `GOWORK=off`, confirms baseline `--- PASS: <Test>` and that baseline output does not already contain the expected diagnostic string for each named test, and applies three single-literal UTF-8 mutations verifying each named test fails at its expected behavioral assertion: (1) `internal/costs/rounding.go` (`delta := totalVal - sum` -> `delta := sum - totalVal`) fails `TestCosts_R6_AC12_RoundingHelpersAndDualAxisNote` (sign flipped, diagnostic mentions `+0.01`); (2) `internal/costs/rounding.go` (`if knownCount == 0 {` -> `if false && knownCount == 0 {`) fails `TestCosts_R6_AC12_RoundingHelpersAndDualAxisNote` (zero-known-components guard removed, diagnostic mentions `1.00`); (3) `internal/costs/breakdown.go` (`[]int{3, 4, 5, 6, 8}` -> `[]int{3, 4, 5, 6}`) fails `TestCosts_R6_AC8_CLIRoundingOracleAndReadOnly` (cost column omitted from rounding check, diagnostic mentions `Known cost (est.)`).
  - Verification:
    - command: ["sh", "-c", "set -eu; [ -f internal/costs/rounding.go ] || { echo 'missing internal/costs/rounding.go'; exit 1; }; grep -Fq '[]int{3, 4, 5, 6, 8}' internal/costs/breakdown.go || { echo 'missing breakdown rounding column list'; exit 1; }; tmp=$(mktemp -d); trap 'rm -rf \"$tmp\"' EXIT; cp -R go.mod skill.go SKILL.md cmd internal \"$tmp/\"; run_mut() { pkg=\"$1\"; tst=\"$2\"; file=\"$3\"; orig=\"$4\"; mut=\"$5\"; want=\"$6\"; base=$(cd \"$tmp\" && GOWORK=off go test -count=1 -v -run \"^${tst}$\" \"$pkg\" 2>&1) || { echo \"baseline failed: $tst\"; printf '%s\\n' \"$base\"; exit 1; }; printf '%s\\n' \"$base\" | grep -Fq -- \"--- PASS: $tst\" || { echo \"baseline did not run $tst\"; exit 1; }; if printf '%s\\n' \"$base\" | grep -Fq -- \"$want\"; then echo \"baseline already contains diagnostic $want: $tst\"; printf '%s\\n' \"$base\"; exit 1; fi; python3 -c 'import pathlib, sys; p = pathlib.Path(sys.argv[1]); s = p.read_text(encoding=\"utf-8\"); assert s.count(sys.argv[2]) == 1, f\"expected 1 match for {sys.argv[2]!r} in {p}\"; p.write_text(s.replace(sys.argv[2], sys.argv[3], 1), encoding=\"utf-8\")' \"$tmp/$file\" \"$orig\" \"$mut\"; set +e; out=$(cd \"$tmp\" && GOWORK=off go test -count=1 -v -run \"^${tst}$\" \"$pkg\" 2>&1); mrc=$?; set -e; [ \"$mrc\" -ne 0 ] || { echo \"mutation survived: $tst\"; exit 1; }; printf '%s\\n' \"$out\" | grep -Fq -- \"--- FAIL: $tst\" || { echo \"did not reach FAIL in $tst:\"; printf '%s\\n' \"$out\"; exit 1; }; printf '%s\\n' \"$out\" | grep -Fq -- \"$want\" || { echo \"missing expected diagnostic $want in $tst:\"; printf '%s\\n' \"$out\"; exit 1; }; cp \"$file\" \"$tmp/$file\"; }; run_mut ./internal/costs TestCosts_R6_AC12_RoundingHelpersAndDualAxisNote internal/costs/rounding.go 'delta := totalVal - sum' 'delta := sum - totalVal' '+0.01'; run_mut ./internal/costs TestCosts_R6_AC12_RoundingHelpersAndDualAxisNote internal/costs/rounding.go 'if knownCount == 0 {' 'if false && knownCount == 0 {' '1.00'; run_mut ./internal/cli TestCosts_R6_AC8_CLIRoundingOracleAndReadOnly internal/costs/breakdown.go '[]int{3, 4, 5, 6, 8}' '[]int{3, 4, 5, 6}' 'Known cost (est.)'; echo 'proof sensitivity: 3/3 mutations caught'"]
      expect_output: "proof sensitivity: 3/3 mutations caught"
      covers: ["R6.AC8", "R6.AC12"]
      timeout: 5m
