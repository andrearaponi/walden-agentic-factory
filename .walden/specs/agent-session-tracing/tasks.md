---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-11T20:12:16Z
last_modified: 2026-12-11T20:45:28Z
approved_fingerprint: sha256:ea88856e88f59213cebe4f381959f5b39766becdfe970b9faea19321c13b368a
source_design_approved_at: 2026-12-11T19:40:15Z
source_design_fingerprint: sha256:e3e646537369372ed85a1a421d110cb7598ad19e93160469e7bd771a00a1b5d3
---

# Implementation Plan

Conventions for all tasks below:

- **Files and isolation.** All new code lives in `internal/telemetry/sessions/` (`discover.go`, `state.go`, `commands.go`, `reader.go`, `export.go`) and `internal/cli/telemetry_sessions.go` (plus `*_test.go` files). Zero existing Go files (`internal/telemetry/*`, `internal/cli/commands.go`, `internal/cli/telemetry.go`, `internal/closing/telemetry.go`), legacy Python files (`scripts/telemetry*.py`, `scripts/session-costs.py`, `tests/sessions.test.sh`), docs (`references/running.md`, `CONTRIBUTING.md`, `SKILL.md`), `CHANGELOG.md`, or `tests/lint.sh` are edited. Standard library only (`go.mod` has no `require`).
- **Task order front-loads shared APIs.** Task 1 builds `discover.go` (the shared `DiscoverFolders`, `DiscoverFiles`, and `ReadUsage` API reused by `factory-costs`) and `state.go` (cursor structs, 0.6.0 `first`/`hierarchy`/`current` upgrade, `ReadItems` from `board/events.jsonl`, `ReadRoles`, `ReadPanes`, exact decimal/ISO/ms time parsers). Task 2 builds `commands.go` (POSIX shell lexer, command kind, dispatch extraction, skills, tool/model failure classifiers). Tasks 3 to 7 build and prove `reader.go` and `export.go` (including the `RegisterPhaseResolver` and `RegisterResponseMetricsHook` hooks for `factory-metrics-and-lifecycle`) against `telemetrytest.Collector` on `127.0.0.1`. Task 8 adds `internal/cli/telemetry_sessions.go` and proves CLI final export (`R11`), a compiled-binary end-to-end round, and repository gates.
- **Test naming and non-vacuous proofs.** Every acceptance criterion `R<n>.AC<m>` has a dedicated Go test named `TestSessions_R<n>_AC<m>_<ShortName>` (the trailing `_` separates e.g. `R1_AC1_` from `R1_AC10_`), verified with `go test -count=1 -v -run '^TestSessions_R<n>_AC<m>_'` matching `--- PASS: TestSessions_R<n>_AC<m>_`. Expected values are independent hand-worked literals, independent `crypto/sha256` formulas, and invariants verified directly over received OTLP JSON spans — never computed by the code under test.
- **No sleeps, offline, read-only, secret-scanner safe.** Every test binds only to `127.0.0.1` via `telemetrytest.Collector`, isolates `HOME` and `CLAUDE_CONFIG_DIR` via `Options.LookupEnv` (in `internal/telemetry/sessions`) or `t.Setenv` with cleared `OTEL_*`/`FACTORY_OTEL_CAPTURE`/proxy variables and `NO_PROXY=127.0.0.1` (in `internal/cli/telemetry_sessions_test.go`), writes only to `t.TempDir()`, injects clocks via `Options.Now` (zero `time.Sleep`), and builds secret samples at run time from string pieces (`"Bear" + "er "`, `"gh" + "p_"`, `"-----BEGIN " + "PRIVATE KEY-----"`) so no tracked line looks like a real token.
- **Post-item-E survival.** Every proof command stays portable and valid after the legacy Python telemetry scripts and `tests/sessions.test.sh` leave the repository; full `tests/run.sh` runs once at integration on the merged tree (`C5`).

- [x] 1. Build shared session discovery and `factory-costs` API (`discover.go`) and cursor/metadata/time primitives (`state.go`)
  - Requirements: `NFR1`, `C1`, `C2`, `C3`, `C4`
  - Design: Architecture ("Package layout", "Session folders and shared `factory-costs` API", "The cursor of a session file", "Reading a session file", "Prompts and item attribution from `board/events.jsonl`")
  - Notes: Create `internal/telemetry/sessions/discover.go` exporting `FileRef`, `DiscoverOptions`, `DiscoverFolders`, `DiscoverFiles`, `UsageSummary`, `ReadUsageOptions`, and `ReadUsage`. Pin all `scripts/session-costs.py` parity rules: (a) pi folder `--<trimmed slash-to-dash>--` and Claude folder replacing every rune outside ASCII `[A-Za-z0-9-]` with `'-'`; (b) when `len(encoded) > 200`, match sorted `os.ReadDir(projects)` entries starting with `encoded[:200]` without `filepath.Glob` and fall back to `[]string{filepath.Join(projects, encoded[:200])}` when none matches (`DiscoverFiles` ignores missing folders cleanly); (c) deduplicate symlinks by `EvalSymlinks` preserving first-seen kind and exclude `subagents/`; (d) `ReadUsage` sets `UsageSummary.File = filepath.Base(path)`, reads via `bufio.Reader.ReadBytes('\n')` including a final EOF line without `\n` and `strings.ToValidUTF8(line, "")`, does NOT skip `"isSidechain": true` so `<stem>/subagents/*.jsonl` lines count when `IncludeSubagents` is true (reading `agentName` and `cost-state` from the main file only), prefers pi outer `timestamp` before `message.timestamp`, accepts scalar `usage.cost` alongside `usage.cost.total`, records `Models["-"]` when model is absent, initializes pi `Cost` to non-nil `0.0`, skips Claude models starting with `<`, updates Claude `Started` before `Since` filtering, counts Claude `tool_use` parts before per-file `message.id` deduplication, leaves Claude `Cost == nil` when uncosted or `Started < Since`, and makes zero writes to `state/telemetry/` and zero HTTP calls. Create `internal/telemetry/sessions/state.go` with `SessionState`, `PendingCall`, `LastResponse`, `OpenTurn`, `OpenSession`, `AskEntry`, `QueuedPrompt`, `DispatchRun` (custom `MarshalJSON`/`UnmarshalJSON` as 2-element JSON array `[agent, digestOrNull]` mapping `""` <-> `null`), `NewSessionState`, `CopyState`, `LoadState` (validating and upgrading 0.6.0 `current` 19-field, `hierarchy` 16-field, and `first` 10-field shapes — assigning `scope = "integration"` to upgraded pending calls of `tester` agents and skipping cleanly on `firstTime` OS errors without resetting offset; validating optional Claude-only `Cost`/`CostAdded` via `math/big.Rat` accepting scientific notation like `"1.5e-5"` while rejecting non-decimal rational/hex inputs such as `"1/2"` and `"0x10"`, requiring non-null `cost_added` when present, omitting both keys on `pi` via `omitempty`; returning `(nil, false)` on damaged `session` objects), `ReadItems` (reading `board/events.jsonl` via `(&round.Folder{Dir: absFactory, RealDir: realFactory}).ReadLog()` without locking or reading `board/STATUS.md`), `ReadRoles` (`team.tsv` including `#off ` rows with >= 3 TAB columns), `ReadPanes` (`state/panes.tsv` with >= 3 TAB columns), and exact `ParseISOSeconds`/`ParseMSSeconds`/`FormatDecimal` using `math/big.Rat`. Add `internal/telemetry/sessions/discover_test.go` and `internal/telemetry/sessions/state_test.go`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_DiscoverAndReadUsage_CostsAPI$", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_DiscoverAndReadUsage_CostsAPI"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_StateLoadAndUpgrade$", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_StateLoadAndUpgrade"

- [x] 2. Build POSIX shell lexer, command classifier, dispatch extractor, skill detector, and failure classifiers (`commands.go`)
  - Requirements: `NFR1`, `C4`
  - Design: Architecture ("Dispatch links and POSIX shell lexer", "Tool call diagnostics"), Options Considered (5)
  - Notes: Create `internal/telemetry/sessions/commands.go` implementing: (a) `stripHeredocs` (ignoring `<<<` here-strings, supporting `<<-` tab stripping, quoted and bare/backslash delimiters, FIFO queue); (b) `stripComments` (single-pass scanner tracking `'...'`, `"..."` with `\"`/`\\`, outside-quote `\\\n` continuations that do NOT consume `#`, and outside-quote `\` + non-`\n` consuming any immediately following `#` characters to match Python `\\[^\n]\#*`, so `echo a\ #b; git log`, `echo a\ ##b; git log`, and `echo a\;#b; git log` keep `#b; git log` intact while `echo a\\ #b; git log` and `echo a\\\n#b; git log` strip it); (c) `tokenizeShell` matching Python `shlex.shlex(..., posix=True, punctuation_chars="();<>|&\n")` (`whitespace = " \t\r"`, `\"`/`\\` only inside double quotes so `\$` and `\\\n` stay verbatim inside `"..."`, empty `""`/`''` emitting `""`, unclosed quote or trailing `\` returning error); (d) `CommandTokens`, `SimpleCommands`, `Program`, `CommandKind` (`wait`, `lock`, `poll`, `proofs`, `test`, `walden`, `herdr`, `git`, `other`); (e) `DispatchRuns(tokens, pwd)` handling `cd <dir>` by expanding `target` only when `len(words) == 2 && words[1] != "-"`, setting `PWD = filepath.Clean(target)` when `target != "" && filepath.IsAbs(target)`, else `filepath.Clean(filepath.Join(PWD, target))` when `target != ""` and `PWD` is present, else `delete(table, "PWD")`; (f) `CallSkills` and `SkillPromptName` validating `^[A-Za-z0-9._:-]{1,128}$` and requiring `.../skills/<name>/SKILL.md` (rejecting worktree-root `SKILL.md`); (g) `ToolFailure` (exact 0.6.0 error-type precedence, exit-code extraction <= 18 digits, fixed messages in `metadata`, PEM-block replacement with `[REDACTED]` then last non-empty non-status line then `Cleaner.Basic` then 256-rune slice in `full`); (h) `ModelFailure` (`model_error`, `aborted`, `empty_model_response`, PEM + first line + `Cleaner.Basic` + 256-rune slice in `full`); (i) `QueuedPromptText`. Add `internal/telemetry/sessions/commands_test.go` with direct hand-worked parity tests covering every round-0 lexer, `cd`, kind, skill, and failure edge case.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_Commands_LexerAndComments$", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_Commands_LexerAndComments"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_Commands_DispatchRunsCD$", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_Commands_DispatchRunsCD"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_Commands_KindSkillsFailures$", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_Commands_KindSkillsFailures"

- [x] 3. Implement session `Reader` and `Source` (`Order=20`) core and prove discovery, model calls, and tool calls (`R1`, `R2`, `R3`)
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R1.AC4`, `R1.AC5`, `R1.AC6`, `R1.AC7`, `R1.AC8`, `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `R2.AC5`, `R2.AC6`, `R2.AC7`, `R2.AC8`, `R2.AC9`, `R2.AC10`, `R2.AC11`, `R2.AC12`, `R2.AC13`, `R2.AC14`, `R2.AC15`, `R2.AC16`, `R3.AC1`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R3.AC6`, `R3.AC7`, `NFR2`, `NFR3`, `NFR6`
  - Design: Architecture ("Export cycle integration and extension hooks", "Reading a session file", "Claude Code responses", "Turns", "Sessions and closing pass", "Records and identifiers", "Batches"), Verification Plan
  - Notes: Create `internal/telemetry/sessions/reader.go` (`Context`, `Reader`, pi and Claude Code handlers, held Claude responses with 60 s `Options.Now` idle release and checkpoint rollback, `gen_ai.chat`, `agent.tool_call`, `agent.compaction`, `agent.turn`, `agent.session`, downward `if start > end { start = end }` clamp across all session spans, UTF-8-safe `MAX_KEPT = 262144` truncation, pi scalar `usage.cost` alongside `usage.cost.total`, `ClaudeCostSnapshot`, mutex-guarded `RegisterPhaseResolver` and `RegisterResponseMetricsHook`) and `internal/telemetry/sessions/export.go` (`sessionSource` `Name() == "sessions"`, `Order() == 20`, `init()` calling `telemetry.RegisterSource`, `ReadSessionBatch`, `ReadToClose`, `HasEnded`, `ClosingPass` with zero-record `pass.SaveCursors()` when `costAdded == true`). Add `internal/telemetry/sessions/export_core_test.go` observing received OTLP JSON spans at `telemetrytest.Collector` for all 31 ACs of `R1`–`R3`: include >200-char Claude folder in `R1.AC2`, Claude in-file `"isSidechain": true` beside non-sidechain line in `R1.AC4`, `bad.jsonl` directory + non-root `0o000` in `R1.AC6`, disabled + enabled contrast with same files in `R1.AC7`, `#off ` role row in `R2.AC9`, integer and scalar pi cost in `R2.AC6`, injected `Options.Now` +61 s hold release in `R2.AC13`, and independent `crypto/sha256` span ID formulas in `R3.AC2`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R1_AC1_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R1_AC1_"
      covers: ["R1.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R1_AC2_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R1_AC2_"
      covers: ["R1.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R1_AC3_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R1_AC3_"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R1_AC4_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R1_AC4_"
      covers: ["R1.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R1_AC5_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R1_AC5_"
      covers: ["R1.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R1_AC6_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R1_AC6_"
      covers: ["R1.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R1_AC7_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R1_AC7_"
      covers: ["R1.AC7", "NFR2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R1_AC8_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R1_AC8_"
      covers: ["R1.AC8", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R2_AC1_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R2_AC1_"
      covers: ["R2.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R2_AC2_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R2_AC2_"
      covers: ["R2.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R2_AC3_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R2_AC3_"
      covers: ["R2.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R2_AC4_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R2_AC4_"
      covers: ["R2.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R2_AC5_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R2_AC5_"
      covers: ["R2.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R2_AC6_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R2_AC6_"
      covers: ["R2.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R2_AC7_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R2_AC7_"
      covers: ["R2.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R2_AC8_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R2_AC8_"
      covers: ["R2.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R2_AC9_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R2_AC9_"
      covers: ["R2.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R2_AC10_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R2_AC10_"
      covers: ["R2.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R2_AC11_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R2_AC11_"
      covers: ["R2.AC11"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R2_AC12_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R2_AC12_"
      covers: ["R2.AC12"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R2_AC13_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R2_AC13_"
      covers: ["R2.AC13", "NFR6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R2_AC14_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R2_AC14_"
      covers: ["R2.AC14"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R2_AC15_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R2_AC15_"
      covers: ["R2.AC15"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R2_AC16_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R2_AC16_"
      covers: ["R2.AC16"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R3_AC1_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R3_AC1_"
      covers: ["R3.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R3_AC2_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R3_AC2_"
      covers: ["R3.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R3_AC3_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R3_AC3_"
      covers: ["R3.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R3_AC4_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R3_AC4_"
      covers: ["R3.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R3_AC5_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R3_AC5_"
      covers: ["R3.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R3_AC6_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R3_AC6_"
      covers: ["R3.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R3_AC7_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R3_AC7_"
      covers: ["R3.AC7"]

- [x] 4. Prove item attribution from `board/events.jsonl` (`R4`), round links (`R5`), and content capture and redaction (`R6`)
  - Requirements: `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC4`, `R4.AC5`, `R4.AC6`, `R4.AC7`, `R4.AC8`, `R4.AC9`, `R4.AC10`, `R5.AC1`, `R5.AC2`, `R5.AC3`, `R6.AC1`, `R6.AC2`, `R6.AC3`, `R6.AC4`, `R6.AC5`, `R6.AC6`, `NFR4`
  - Design: Architecture ("Prompts and item attribution from `board/events.jsonl`", "Records and identifiers", "Tool call diagnostics"), Verification Plan
  - Notes: Add `internal/telemetry/sessions/attribution_capture_test.go` observing received OTLP JSON spans and raw HTTP request bodies at `telemetrytest.Collector` for all 19 ACs of `R4`–`R6`: (a) construct `board/events.jsonl` fixtures with `eventlog.Append` / JSONL helpers (zero `board/STATUS.md` files needed); (b) in `R4.AC4`, include `"awt/wt/repo/core"` verifying iterative `pos = absStart + 1` worktree overlap scanning finds `"core"`; (c) in `R4.AC10`, include interleaved `tool_result` lines at `T1`/`T2`, queued prompt at `Tq < T1`, ignored `commandMode: "bash"` attachment, and a cross-cycle `full` capture `Seek` reread confirming `factory.prompt` carries the queued prompt text while the second response starts at `T2`; (d) in `R6.AC4`, construct `Bearer` and `ghp_` samples from string pieces at run time; (e) in `R6.AC5`, test both >65536-byte text truncation and UTF-8-safe `MAX_KEPT` boundary handling.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R4_AC1_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R4_AC1_"
      covers: ["R4.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R4_AC2_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R4_AC2_"
      covers: ["R4.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R4_AC3_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R4_AC3_"
      covers: ["R4.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R4_AC4_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R4_AC4_"
      covers: ["R4.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R4_AC5_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R4_AC5_"
      covers: ["R4.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R4_AC6_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R4_AC6_"
      covers: ["R4.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R4_AC7_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R4_AC7_"
      covers: ["R4.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R4_AC8_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R4_AC8_"
      covers: ["R4.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R4_AC9_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R4_AC9_"
      covers: ["R4.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R4_AC10_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R4_AC10_"
      covers: ["R4.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R5_AC1_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R5_AC1_"
      covers: ["R5.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R5_AC2_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R5_AC2_"
      covers: ["R5.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R5_AC3_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R5_AC3_"
      covers: ["R5.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R6_AC1_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R6_AC1_"
      covers: ["R6.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R6_AC2_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R6_AC2_"
      covers: ["R6.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R6_AC3_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R6_AC3_"
      covers: ["R6.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R6_AC4_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R6_AC4_"
      covers: ["R6.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R6_AC5_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R6_AC5_"
      covers: ["R6.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R6_AC6_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R6_AC6_"
      covers: ["R6.AC6", "NFR4"]

- [x] 5. Prove incremental cursors and exactly-once delivery (`R7`), turns (`R8`), sessions (`R9`), and L extension hooks
  - Requirements: `R7.AC1`, `R7.AC2`, `R7.AC3`, `R7.AC4`, `R7.AC5`, `R7.AC6`, `R7.AC7`, `R8.AC1`, `R8.AC2`, `R8.AC3`, `R8.AC4`, `R8.AC5`, `R8.AC6`, `R8.AC7`, `R9.AC1`, `R9.AC2`, `R9.AC3`, `R9.AC4`, `R9.AC5`, `R9.AC6`, `R9.AC7`, `R9.AC8`, `NFR5`
  - Design: Architecture ("Export cycle integration and extension hooks", "The cursor of a session file", "Turns", "Sessions and closing pass", "Batches"), Verification Plan
  - Notes: Add `internal/telemetry/sessions/lifecycle_tree_test.go` observing received OTLP JSON spans and `state/telemetry/cursors.json` for all 22 ACs of `R7`–`R9` plus the L integration hook contract (`TestSessions_Hooks_PhaseAndResponseMetrics`): (a) in `R7.AC1`, cover incremental append, a 300-response Claude file splitting across >= 2 batches without breaking a held response, upgrading a 10-field `first` cursor, and upgrading a 16-field `hierarchy` cursor; (b) in `R7.AC5`, verify deterministic IDs after deleting `cursors.json` AND single-file reset on damaged `session` object without renaming `cursors.json` to `.bad` or resetting other sources; (c) in `R8.AC5`, verify a tool result appended after turn completion is ignored; (d) in `TestSessions_Hooks_PhaseAndResponseMetrics`, prove `RegisterPhaseResolver` attaches `factory.item.phase`, `RegisterResponseMetricsHook` receives `endedClaude == nil` on batch passes, pi files, `costToAdd <= 0`, or `state.Time == nil`, receives populated `ClaudeCostSnapshot{Agent, Item, WhenNano, Amount}` when `costToAdd > 0 && state.Time != nil`, and persists `state.CostAdded = state.Cost` via `pass.SaveCursors()` on a zero-span closing pass (after a Claude file closed on an earlier `--final` later appends `cost-state`), then clears hooks cleanly under `defer`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R7_AC1_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R7_AC1_"
      covers: ["R7.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R7_AC2_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R7_AC2_"
      covers: ["R7.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R7_AC3_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R7_AC3_"
      covers: ["R7.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R7_AC4_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R7_AC4_"
      covers: ["R7.AC4", "NFR5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R7_AC5_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R7_AC5_"
      covers: ["R7.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R7_AC6_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R7_AC6_"
      covers: ["R7.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R7_AC7_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R7_AC7_"
      covers: ["R7.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R8_AC1_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R8_AC1_"
      covers: ["R8.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R8_AC2_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R8_AC2_"
      covers: ["R8.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R8_AC3_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R8_AC3_"
      covers: ["R8.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R8_AC4_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R8_AC4_"
      covers: ["R8.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R8_AC5_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R8_AC5_"
      covers: ["R8.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R8_AC6_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R8_AC6_"
      covers: ["R8.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R8_AC7_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R8_AC7_"
      covers: ["R8.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R9_AC1_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R9_AC1_"
      covers: ["R9.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R9_AC2_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R9_AC2_"
      covers: ["R9.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R9_AC3_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R9_AC3_"
      covers: ["R9.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R9_AC4_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R9_AC4_"
      covers: ["R9.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R9_AC5_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R9_AC5_"
      covers: ["R9.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R9_AC6_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R9_AC6_"
      covers: ["R9.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R9_AC7_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R9_AC7_"
      covers: ["R9.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R9_AC8_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R9_AC8_"
      covers: ["R9.AC8"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestSessions_Hooks_PhaseAndResponseMetrics$", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_Hooks_PhaseAndResponseMetrics"

- [x] 6. Prove trace roots (`R10`), span scopes (`R12`), and cross-session dispatch links (`R13`)
  - Requirements: `R10.AC1`, `R10.AC2`, `R10.AC3`, `R10.AC4`, `R10.AC5`, `R10.AC6`, `R10.AC7`, `R10.AC8`, `R10.AC9`, `R10.AC10`, `R10.AC11`, `R12.AC1`, `R12.AC2`, `R12.AC3`, `R12.AC4`, `R12.AC5`, `R13.AC1`, `R13.AC2`, `R13.AC3`, `R13.AC4`, `R13.AC5`, `NFR7`
  - Design: Architecture ("The roots, final export, non-session spans, and scope", "Dispatch links and POSIX shell lexer"), Verification Plan
  - Notes: Add `internal/telemetry/sessions/roots_scope_dispatch_test.go` observing received OTLP JSON spans at `telemetrytest.Collector` for all 21 ACs of `R10`, `R12`, and `R13`: (a) in `R10.AC9`, assert `outside(spans) == 0` on the full scratch round AND assert the negative contrast (shifting one child past its parent yields `outside(shifted) == 1`); (b) in `R12.AC3`, cover both an active `wf-tester` session and upgrading a 10-field `first` cursor for `wf-tester` with a pending call whose span receives `factory.scope = "integration"`; (c) in `R13.AC1`/`R13.AC2`, cover `$B=$PWD` + `cd /abs` + `tool_use` `cwd` vs `tool_result` `cwd`, `isCompactSummary`, heredoc before `herdr`, earlier text-matching call vs later start, and `SpanID` dedup before `len(same) == 1` (same dispatch present in both `ctx.Dispatches` and `Tree.Dispatches`) with `>` tie-break; (d) in `R13.AC3`, cover both two separate dispatch calls and one shell command invoking `herdr agent prompt` for two different agents.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R10_AC1_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R10_AC1_"
      covers: ["R10.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R10_AC2_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R10_AC2_"
      covers: ["R10.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R10_AC3_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R10_AC3_"
      covers: ["R10.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R10_AC4_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R10_AC4_"
      covers: ["R10.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R10_AC5_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R10_AC5_"
      covers: ["R10.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R10_AC6_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R10_AC6_"
      covers: ["R10.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R10_AC7_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R10_AC7_"
      covers: ["R10.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R10_AC8_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R10_AC8_"
      covers: ["R10.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R10_AC9_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R10_AC9_"
      covers: ["R10.AC9", "NFR7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R10_AC10_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R10_AC10_"
      covers: ["R10.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R10_AC11_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R10_AC11_"
      covers: ["R10.AC11"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R12_AC1_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R12_AC1_"
      covers: ["R12.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R12_AC2_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R12_AC2_"
      covers: ["R12.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R12_AC3_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R12_AC3_"
      covers: ["R12.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R12_AC4_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R12_AC4_"
      covers: ["R12.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R12_AC5_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R12_AC5_"
      covers: ["R12.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R13_AC1_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R13_AC1_"
      covers: ["R13.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R13_AC2_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R13_AC2_"
      covers: ["R13.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R13_AC3_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R13_AC3_"
      covers: ["R13.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R13_AC4_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R13_AC4_"
      covers: ["R13.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R13_AC5_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R13_AC5_"
      covers: ["R13.AC5"]

- [x] 7. Prove tool failure diagnostics (`R14`), model failures (`R15`), compactions (`R16`), command kinds (`R17`), and skills (`R18`)
  - Requirements: `R14.AC1`, `R14.AC2`, `R14.AC3`, `R14.AC4`, `R14.AC5`, `R14.AC6`, `R14.AC7`, `R15.AC1`, `R15.AC2`, `R15.AC3`, `R15.AC4`, `R15.AC5`, `R15.AC6`, `R16.AC1`, `R16.AC2`, `R16.AC3`, `R16.AC4`, `R16.AC5`, `R16.AC6`, `R16.AC7`, `R17.AC1`, `R17.AC2`, `R17.AC3`, `R17.AC4`, `R18.AC1`, `R18.AC2`, `R18.AC3`
  - Design: Architecture ("Tool call diagnostics"), Verification Plan
  - Notes: Add `internal/telemetry/sessions/diagnostics_test.go` observing received OTLP JSON spans and raw HTTP bodies at `telemetrytest.Collector` for all 27 ACs of `R14`–`R18`: (a) in `R14.AC1`, cover all nine check cases plus Claude safety check, `Blocked:`, token-limit `invalid_input`, pi `edits[1]`, Claude `Exit code 1` + timeout, and Claude `Exit code 1` + `done`; (b) in `R14.AC6` and `R15.AC5`, include both a 240-char prefix + 36-char `ghp_` token (built from pieces) crossing the 256-rune boundary and (for `R14.AC6`) a multiline PEM private-key block (built from pieces) asserting `status.message == "[REDACTED]"` with zero leaked key lines; (c) in `R14.AC7` and `R15.AC6`, include a failed tool call / failed model response in the same run as contrast; (d) in `R16.AC3`, include a Claude `compact_boundary` arriving while a response is held; (e) in `R17.AC1`, include every command of the check plus `echo a\ #b; git log`, `ls;# git log`, `f=${w##*:}; git log`, `env -i A=1 timeout --kill-after=5 30 git log`, `python3 -B -m pytest -q`, `bash -lc "git status"`, `cat <<EOF\ngit status\nEOF`, `for git in a b; do echo; done`, Claude `Bash`, and a cross-cycle pending call preserving `kind`; (f) in `R18.AC1`, reject `README.md`, worktree-root `SKILL.md` (both read and `cat`), and invalid skill name `x/y z`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R14_AC1_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R14_AC1_"
      covers: ["R14.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R14_AC2_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R14_AC2_"
      covers: ["R14.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R14_AC3_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R14_AC3_"
      covers: ["R14.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R14_AC4_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R14_AC4_"
      covers: ["R14.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R14_AC5_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R14_AC5_"
      covers: ["R14.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R14_AC6_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R14_AC6_"
      covers: ["R14.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R14_AC7_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R14_AC7_"
      covers: ["R14.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R15_AC1_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R15_AC1_"
      covers: ["R15.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R15_AC2_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R15_AC2_"
      covers: ["R15.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R15_AC3_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R15_AC3_"
      covers: ["R15.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R15_AC4_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R15_AC4_"
      covers: ["R15.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R15_AC5_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R15_AC5_"
      covers: ["R15.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R15_AC6_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R15_AC6_"
      covers: ["R15.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R16_AC1_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R16_AC1_"
      covers: ["R16.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R16_AC2_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R16_AC2_"
      covers: ["R16.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R16_AC3_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R16_AC3_"
      covers: ["R16.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R16_AC4_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R16_AC4_"
      covers: ["R16.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R16_AC5_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R16_AC5_"
      covers: ["R16.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R16_AC6_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R16_AC6_"
      covers: ["R16.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R16_AC7_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R16_AC7_"
      covers: ["R16.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R17_AC1_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R17_AC1_"
      covers: ["R17.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R17_AC2_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R17_AC2_"
      covers: ["R17.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R17_AC3_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R17_AC3_"
      covers: ["R17.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R17_AC4_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R17_AC4_"
      covers: ["R17.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R18_AC1_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R18_AC1_"
      covers: ["R18.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R18_AC2_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R18_AC2_"
      covers: ["R18.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R18_AC3_", "./internal/telemetry/sessions"]
      expect_output: "--- PASS: TestSessions_R18_AC3_"
      covers: ["R18.AC3"]

- [x] 8. Wire `internal/cli/telemetry_sessions.go`, prove CLI final export (`R11`), compiled-binary end-to-end round, and repository quality gates
  - Requirements: `R11.AC1`, `R11.AC2`, `R11.AC3`, `R11.AC4`, `R11.AC6`, `NFR1`, `C5`, `C6`, `C7`, `C8`
  - Design: Architecture ("Package layout", "The roots, final export, non-session spans, and scope", "Test harness"), Shared files, Verification Plan
  - Notes: Create `internal/cli/telemetry_sessions.go` (`package cli; import _ "github.com/andrearaponi/walden-agentic-factory/internal/telemetry/sessions"`) linking the `sessions` source into `bin/factory` with zero edits to any existing file. Create `internal/cli/telemetry_sessions_test.go` (using `t.Setenv` to point `HOME` at `t.TempDir()`, clear `CLAUDE_CONFIG_DIR`/`OTEL_*`/`FACTORY_OTEL_CAPTURE`/proxy vars, and set `NO_PROXY=127.0.0.1`) proving: (a) `R11.AC1` (`cli.Main` running `telemetry export --final` flushes held `agent.turn` and `agent.session`); (b) `R11.AC2` (disabled `--final` exits 0, sends 0 requests, leaves pre-existing `state/telemetry/other` untouched, plus enabled contrast with the same files); (c) `R11.AC3` (`export --final` at 503 followed by normal `export` at 200 delivers `agent.turn`, `agent.session`, `factory.item`, and `factory.round` with the first attempt's `spanId`s once each); (d) `R11.AC4` (`telemetry status --final` and `telemetry export --final status` exit 2 with usage on stderr and 0 requests); (e) `R11.AC6` (`telemetry export --final` at 503 exits 1 with a single sanitized line on stderr; former R11 AC5 is retired here and owned by `factory-close` R6 AC8); and (f) `TestSessions_EndToEnd_Binary` compiling `./cmd/factory` into `t.TempDir()` and running a realistic multi-agent scratch round (`board/events.jsonl`, `team.tsv`, `state/panes.tsv`, spool spans, pi & Claude Code sessions, dispatches, queued prompt, compaction, failed tool call, skills, normal `export` then `export --final`) against `telemetrytest.Collector`, asserting complete tree containment, single root per item, dispatch links, scopes, and zero leaks. Before closing `implementation`, also run `bash tests/sessions.test.sh` to confirm the legacy Python suite stays green until the Python telemetry scripts leave the repository (omitted from `Verification:` below so proofs stay portable after removal; full `tests/run.sh` runs once at integration).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R11_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestSessions_R11_AC1_"
      covers: ["R11.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R11_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestSessions_R11_AC2_"
      covers: ["R11.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R11_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestSessions_R11_AC3_"
      covers: ["R11.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R11_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestSessions_R11_AC4_"
      covers: ["R11.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSessions_R11_AC6_", "./internal/cli"]
      expect_output: "--- PASS: TestSessions_R11_AC6_"
      covers: ["R11.AC6"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestSessions_EndToEnd_Binary$", "./internal/cli"]
      expect_output: "--- PASS: TestSessions_EndToEnd_Binary"
    - command: ["sh", "-c", "out=$(go test -race -count=1 ./internal/telemetry/sessions) && printf '%s\\n' \"$out\" && printf '%s\\n' \"$out\" | grep -qE '^ok[[:space:]]+github\\.com/andrearaponi/walden-agentic-factory/internal/telemetry/sessions[[:space:]]' && echo 'race ok'"]
      expect_output: "race ok"
      covers: ["NFR1"]
    - command: ["sh", "-c", "test -f internal/cli/telemetry_sessions.go && go test -count=1 -v -run '^TestCommandRegistration_' ./internal/cli"]
      expect_output: "--- PASS: TestCommandRegistration_060Contract"
    - command: ["sh", "-c", "test -d internal/telemetry/sessions && test -f internal/cli/telemetry_sessions.go && test -f internal/cli/telemetry_sessions_test.go && out=$(gofmt -l internal/telemetry/sessions internal/cli/telemetry_sessions.go internal/cli/telemetry_sessions_test.go) && test -z \"$out\" && echo 'gofmt ok'"]
      expect_output: "gofmt ok"
      covers: ["NFR1"]
    - command: ["sh", "-c", "go vet ./internal/telemetry/sessions/... ./internal/cli/... ./cmd/factory && GOOS=darwin go build -o /dev/null ./cmd/factory && echo 'vet and darwin build ok'"]
      expect_output: "vet and darwin build ok"
      covers: ["NFR1"]
    - command: ["sh", "-c", "test -d internal/telemetry/sessions && ! grep -qE '^require([[:space:]]|\\()' go.mod && echo 'stdlib only ok'"]
      expect_output: "stdlib only ok"
      covers: ["NFR1"]
    - command: ["sh", "-c", "test -d internal/telemetry/sessions && test -f internal/cli/telemetry_sessions_test.go && { grep -rn 'time\\.Sleep' internal/telemetry/sessions internal/cli/telemetry_sessions_test.go; rc=$?; test \"$rc\" -eq 1; } && echo 'no time.Sleep ok'"]
      expect_output: "no time.Sleep ok"
      covers: ["NFR1"]
    - command: ["sh", "-c", "test -f internal/cli/telemetry_sessions.go && bash tests/lint.sh"]
      expect_output: ", 0 failed"
