---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-11T21:14:56Z
last_modified: 2026-12-11T21:14:56Z
approved_fingerprint: sha256:be452593e1ec1490c1ac0fcf994c8fbe033d70ec7b75bc883fbaff0d9535e4b3
source_design_approved_at: 2026-12-11T20:39:25Z
source_design_fingerprint: sha256:44a7d65f30732a737a71ce9d207aa1231727ed59ccd2b1003346a891b2f4e82d
---

# Implementation Plan

Conventions for all tasks below:

- **Files and isolation.** All new code lives in `internal/costs/costs.go`, `internal/costs/costs_test.go`, `internal/cli/costs.go`, and `internal/cli/costs_test.go`. Zero files of `command-registration`, `otel-core-and-exporter`, `agent-session-tracing`, legacy Python (`scripts/session-costs.py`, `tests/session-costs.test.sh`), docs (`SKILL.md`, `README.md`, `references/`, roles, templates), or `CHANGELOG.md` are edited (`C1`, `C6`). Standard library only (`go.mod` keeps zero `require` directives, `C2`).
- **Dependency prerequisite.** Implementation starts after `agent-session-tracing` (item S) closes implementation and is merged into this worktree, supplying `internal/telemetry/sessions` (`DiscoverFolders`, `DiscoverFiles`, `ReadUsage`, `FileRef`, `DiscoverOptions`, `UsageSummary`, `ReadUsageOptions`).
- **Round-0 design review minors carried forward (`0.1`, `0.2`).**
  - Reuse `internal/view/zone.go#MachineZone` (not `machinezone.go`), reuse `c.given(name)` and `c.option(name)` from `internal/cli/args.go` in `internal/cli/costs.go` instead of adding a duplicate `flagVisited` helper, omit unused `Zone` from `costs.Options` (passing `zone` directly to `ParseSince(text, zone)` and `Format(w, rep, zone)` so zero dead fields exist), and reference exact lines of `scripts/session-costs.py` (`when` 45–55, pi compaction 100, Claude `compact_boundary` 131, `isinstance(recorded, ...)` 153, `glob.glob` 167/225, `minutes`/`--since` 170–171/203, flag parsing 192–209, symlink loop 212–228, `most_common` 267, space collapse 270).
  - Strengthen all seven named proofs (`R1.AC6` unreadable session folder, `R2.AC1` missing-model before `model_change` plus timestamp override/epoch-ms fallback, `R2.AC2` two lines without `message.id`, `R2.AC3` per-file `message.id` reuse plus sub-agent tool/compaction folding, `R3.AC4` sub-agent-only pre-`--since` response, `R4.AC1` same-agent equal-output CLI tie-break, `R4.AC7` `view.MachineZone()` oracle and `--since` under both `TZ` values with a winter timestamp).
- **Test naming and non-vacuous proofs.** Every acceptance criterion `R<n>.AC<m>` has a dedicated Go test named `TestCosts_R<n>_AC<m>_<ShortName>` verified with `go test -count=1 -v -run '^TestCosts_R<n>_AC<m>_'` matching `--- PASS: TestCosts_R<n>_AC<m>_`. Expected values are independent hand-worked literals matching `scripts/session-costs.py` and `tests/session-costs.test.sh` (portable after telemetry removal deletes Python files), never computed by the code under test. No test calls `time.Sleep`, reads real user sessions, or touches the network. Full `tests/run.sh` runs once at integration (`C5`).

- [ ] 1. Build `internal/costs` session discovery, path resolution, and pi/Claude usage reading (`costs.go`, `costs_test.go`)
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

- [ ] 2. Implement `--since` parsing, grouping, and Markdown table formatting (`internal/costs/costs.go`, `internal/costs/costs_test.go`)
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

- [ ] 3. Wire self-registering `factory costs` CLI command (`internal/cli/costs.go`, `internal/cli/costs_test.go`)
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

- [ ] 4. Run end-to-end feature scenario, race checks, cross-platform build, and repository gates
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
