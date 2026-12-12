---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-12T11:48:10Z
last_modified: 2026-12-12T11:52:14Z
approved_fingerprint: sha256:b9efc080a3adacbb1a95a38f74c4d3784c9cf7d307407c888c474f1204dc8069
source_design_approved_at: 2026-12-12T11:05:42Z
source_design_fingerprint: sha256:313eabbab8cd14a0a01b291a54afa19efdd03a73f3033511a5239be83cb61d72
---

# Implementation Plan

Conventions for all tasks below (stage-4 revision `go-telemetry-docs-and-parity` and revision `stale-telemetry-text`):

- **Files and boundaries (`C1`, `C2`, `C8`, `C9`).** Stage 4 (`go-telemetry-docs-and-parity`, tasks 1 to 7) edited `SKILL.md`, `README.md`, `references/running.md`, `references/agent-clis.md`, `tests/lint.sh`, `tests/lint.test.sh`, `tests/formats.test.sh`, `internal/cli/telemetry_bridge.go`, `internal/setup/otel_docs_test.go`, `internal/cli/telemetry_formats_test.go`, `internal/cli/telemetry_round_test.go`, `internal/cli/telemetry_parity_test.go`, and `internal/cli/testdata/telemetry-parity/`. Revision `stale-telemetry-text` (task 8) edits ONLY `tests/lint.sh` (Block 1 `R4.AC5`) and `tests/lint.test.sh` (`R4.AC5`), with zero Go code, doc, or fixture changes. Zero edits to `scripts/`, `internal/telemetry/`, `internal/agents/telemetry.go`, `internal/closing/telemetry.go`, `assets/factory/roles/`, `CHANGELOG.md`, or `go.mod`. Does not depend on `factory-serve` or `factory-costs`.
- **No legacy `bin/` literals (`C9`, telemetry-removal preflight gate).** Where prose refers to the 0.6.0 Python exporter, name `scripts/telemetry.py` or "the Python exporter of 0.6.0". In `tests/lint.sh`, construct the legacy script string as `"bin/" + "telemetry.py"` so `tests/lint.sh` stayed preflight-clean after telemetry removal deleted `scripts/telemetry.py` in 0.7.0.
- **Standard library, offline, isolated, read-only (`NFR1`, `NFR2`, `NFR3`).** Go code and tests use only the Go standard library (`go.mod` stays without `require`), reach only `127.0.0.1` via `internal/telemetry/telemetrytest.Collector`, scrub all eight OTel and proxy env vars (`NO_PROXY=127.0.0.1`), use scratch `HOME`, `CLAUDE_CONFIG_DIR`, `LOCK_DIR`, and `TZ=UTC`, compute expected `round_id`, `traceId`, `RoundSpanID`, `ItemSpanID`, and `PhaseSpanID` independently via `crypto/sha256` without calling `internal/telemetry` ID helpers, scan decoded `req.Body` JSON (never raw gzip bytes), build runtime secrets from split string pieces, and leave no process or repository modification behind.
- **No whole-suite proof.** Full `tests/run.sh` runs once at integration on the merged tree, not in any task here (`C5`).
- **Question 3 Option A (operator, 2026-12-12).** `board-log-structured-text` is the third named entry in `internal/cli/testdata/telemetry-parity/allowed-diffs.json`, allowing Go's structured `data.question` and `data.answer` for `operator.question.text` and `question.answered` `operator.decision.text` in `full` capture while enforcing exact Go-side `board/events.jsonl` equality, keeping bare `decision` unwaived, and rejecting any leak of either attribute in `metadata` capture.
- **Proofs run before review.** Stage-4 tasks 1 to 7 were verified on their approved design tree (`2b4d216`); for revision `stale-telemetry-text`, both proof steps of task 8 were run on today's tree (`1f1fb01`): step 1 exited 1 on `tests/lint.sh:302-303` (`stale exemption in tests/lint.sh`), and step 2 ran `bash tests/lint.test.sh` (44 s) and failed because the new `an unlisted telemetry_*.py file in scripts/ is caught` and `the lint names telemetry_extra.py` checks are not yet implemented.

- [x] 1. Wire the `sessions` + `lifecycle` integration bridge (`internal/cli/telemetry_bridge.go`) and add Go setup proofs (`internal/setup/otel_docs_test.go`)
  - Requirements: `R1.AC1`, `R1.AC3`, `R2.AC1`, `R2.AC2`, `NFR1`, `NFR2`, `C1`, `C2`
  - Design: Architecture ("Integration bridge (`internal/cli/telemetry_bridge.go`)", "Go setup tests (`internal/setup/otel_docs_test.go`: `R1.AC1`, `R1.AC3`, `R2.AC1`, `R2.AC2`)"), Verification Plan
  - Notes:
    - Create `internal/cli/telemetry_bridge.go` in package `cli` whose `init()` calls `sessions.RegisterPhaseResolver(lifecycle.PhaseResolver)` and `sessions.RegisterResponseMetricsHook(...)` forwarding `*sessions.ClaudeCostSnapshot` to `lifecycle.EmitResponseMetrics(ctx, pass, records, snap)` without modifying `internal/telemetry/sessions` or `internal/telemetry/lifecycle`. Verify existing `./internal/cli` and `./internal/telemetry/...` tests remain green with the bridge registered.
    - Create `internal/setup/otel_docs_test.go` compiling `./cmd/factory` into `t.TempDir()` and passing it as `setup.Options.Executable` (zero Python execution; do not edit existing tests in `internal/setup/round_test.go`):
      - `TestOtelDocs_R1_AC1_DefaultDisabled`: scrub all eight OTel env vars (`unsetEnvForTest` / scrubbed `cmd.Env`), run `setup.Run(ModeRound)`, execute `<dir>/bin/factory telemetry status`, assert exit 0, stdout contains `disabled` and `OTEL_EXPORTER_OTLP_ENDPOINT`, and `<dir>/state/telemetry` does not exist.
      - `TestOtelDocs_R1_AC3_TemplateUncommentEnables`: scrub all eight OTel env vars, start `telemetrytest.NewCollector(t)`, read the `# OTEL_EXPORTER_OTLP_ENDPOINT=...` line from `assets/factory/factory.env`, strip leading `#` and replace its value with `col.URL`, append to `<dir>/factory.env`, execute `<dir>/bin/factory telemetry status`, assert exit 0, stdout contains `enabled` and `col.URL`.
      - `TestOtelDocs_R2_AC1_InitCopiesExecutableFactoryWithTelemetry`: run `setup.Run(ModeRound)`, assert `<dir>/bin/factory` exists with execute bit (`mode&0o111 != 0`), and run `<dir>/bin/factory telemetry --help`, asserting exit 0 and stdout lists `export`, `status`, `daemon`, `stop`, and `sample`.
      - `TestOtelDocs_R2_AC2_UpdateScriptsRestoresFactory`: delete `<dir>/bin/factory`, run `setup.Run(ModeRound, UpdateScripts: true)`, assert `<dir>/bin/factory` is restored executable and `<dir>/bin/factory telemetry --help` lists all five subcommands.
  - Verification:
    - command: ["sh", "-c", "test -f internal/cli/telemetry_bridge.go && grep -Fq RegisterPhaseResolver internal/cli/telemetry_bridge.go && grep -Fq RegisterResponseMetricsHook internal/cli/telemetry_bridge.go && go test -count=1 -run '^(TestTelemetry_|TestSessions_)' ./internal/cli && echo telemetry-bridge-wired"]
      expect_output: "telemetry-bridge-wired"
      covers: ["C1", "C2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R1_AC1_", "./internal/setup"]
      expect_output: "--- PASS: TestOtelDocs_R1_AC1_"
      covers: ["R1.AC1", "NFR2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R1_AC3_", "./internal/setup"]
      expect_output: "--- PASS: TestOtelDocs_R1_AC3_"
      covers: ["R1.AC3", "NFR2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R2_AC1_", "./internal/setup"]
      expect_output: "--- PASS: TestOtelDocs_R2_AC1_"
      covers: ["R2.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R2_AC2_", "./internal/setup"]
      expect_output: "--- PASS: TestOtelDocs_R2_AC2_"
      covers: ["R2.AC2"]

- [x] 2. Update telemetry documentation (`SKILL.md`, `README.md`, `references/running.md` section 11, `references/agent-clis.md`) and `tests/formats.test.sh`
  - Requirements: `R3.AC1`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R3.AC6`, `R3.AC7`, `R3.AC8`, `R3.AC9`, `R3.AC10`, `R3.AC11`, `R3.AC12`, `NFR4`, `NFR5`, `C2`, `C3`, `C4`, `C5`, `C6`, `C8`, `C9`
  - Design: Architecture ("Documents (`R1`, `R3`)", "Shared files and merge order", "Lint checks (`tests/lint.sh`, `tests/lint.test.sh`, `tests/formats.test.sh`)"), Verification Plan
  - Notes:
    - `SKILL.md`: update only the `` | `bin/factory` | `` row of `## Scripts` to name `telemetry export`, `telemetry daemon`, `telemetry stop`, `telemetry status`, and `telemetry sample`. Keep the existing telemetry paragraph under `## Scripts` (`R3.AC2`) and keep the legacy script rows intact for telemetry removal (`C9`). Do not change any rule under "What holds a factory together" (`C3`).
    - `README.md`: update `## Telemetry` to name `bin/factory telemetry` and the Go standard library (zero external packages), preserving `OTEL_EXPORTER_OTLP_ENDPOINT`, `FACTORY_OTEL_CAPTURE`, `metadata`, `full`, redaction/caps summary, operator decisions, and the relative link to `references/running.md` (`R3.AC3`).
    - `references/running.md`, `## 11. Telemetry`: update to the five Go commands (`bin/factory telemetry export [--final]`, `status`, `daemon`, `stop`, `sample`), `bin/factory agents up`, `bin/factory status`, `bin/factory close`, `` `telemetry.sdk.language` is `go` ``, event-log timestamps from `board/events.jsonl` (`factory.item.phase.entry_seen` = `true`), the 38-row catalog table (`| Name | Kind | Written by | Trace |`) with Go commands/sources only (zero mentions of the legacy Python exporter), and the 13-row files table (`| File | What it is for |`) including `lifecycle.lock` and omitting `phases.jsonl` and `phases.lock` from both prose and table. Preserve every phrase checked by `internal/telemetry/docs_test.go` (`gen_ai.usage.input_tokens` and cache token accounting, `gen_ai.agent.name` alias, all 8 resource attributes, `<user>`/`/home/`/`/Users/`/session folders, `4 KB`/`2 KB`/`64 KB`/`truncated`/`factory.attr.truncated_fields`/`original_bytes`). Follow `technical-writing` and `unslop` (no em/en dashes, curly quotes, or slop words; wrap every `bin/factory telemetry` mention in backticks).
    - `references/agent-clis.md`: update only the two `Telemetry.` bullets (section 2 pi and section 3 Claude Code) to name `bin/factory telemetry` alongside `~/.pi/agent/sessions/` and `~/.claude/projects/` + `CLAUDE_CONFIG_DIR`.
    - `tests/formats.test.sh`: add `| telemetry` to the backticked `bin/factory` group-command `case ${words[0]} in` so all backticked `bin/factory telemetry <subcmd>` commands in the updated docs validate against `--help`.
    - Do not edit `CHANGELOG.md`, `assets/factory/roles/`, `assets/factory/factory.env`, `assets/factory/PLAN.md`, or `references/interview.md`.
  - Verification:
    - command: ["sh", "-c", "row=$(grep -E '^\\| `bin/factory` \\|' SKILL.md); for sub in 'telemetry export' 'telemetry daemon' 'telemetry stop' 'telemetry status' 'telemetry sample'; do printf '%s\\n' \"$row\" | grep -Fq \"$sub\" || { echo \"missing $sub\"; exit 1; }; done; echo 'SKILL.md bin/factory row names Go telemetry subcommands'"]
      expect_output: "SKILL.md bin/factory row names Go telemetry subcommands"
      covers: ["R3.AC1", "R3.AC2"]
    - command: ["sh", "-c", "awk '/^## Telemetry/{f=1} f&&/^## /&&!/^## Telemetry/{exit} f' README.md | grep -Fq 'bin/factory telemetry' && echo 'README.md Telemetry names bin/factory telemetry'"]
      expect_output: "README.md Telemetry names bin/factory telemetry"
      covers: ["R3.AC3"]
    - command: ["sh", "-c", "sec=$(awk '/^## 11\\. Telemetry/{f=1} f&&/^## /&&!/^## 11\\. Telemetry/{exit} f' references/running.md); printf '%s\\n' \"$sec\" | grep -Eq '`telemetry\\.sdk\\.language`[^.]*`go`' && printf '%s\\n' \"$sec\" | grep -Fq 'board/events.jsonl' && printf '%s\\n' \"$sec\" | grep -Fq '`lifecycle.lock`' && ! printf '%s\\n' \"$sec\" | grep -Eq 'phases\\.(jsonl|lock)' && echo 'running.md section 11 updated to Go telemetry'"]
      expect_output: "running.md section 11 updated to Go telemetry"
      covers: ["R3.AC4", "R3.AC5", "R3.AC6", "R3.AC7", "R3.AC8", "R3.AC9", "R3.AC10"]
    - command: ["sh", "-c", "pi=$(awk '/^## 2\\. pi/{f=1} f&&/^## /&&!/^## 2\\. pi/{exit} f' references/agent-clis.md); cl=$(awk '/^## 3\\. Claude Code/{f=1} f&&/^## /&&!/^## 3\\. Claude Code/{exit} f' references/agent-clis.md); printf '%s\\n' \"$pi\" | grep -Fq 'bin/factory telemetry' && printf '%s\\n' \"$cl\" | grep -Fq 'bin/factory telemetry' && echo 'agent-clis.md names bin/factory telemetry'"]
      expect_output: "agent-clis.md names bin/factory telemetry"
      covers: ["R3.AC11", "R3.AC12"]
    - command: ["sh", "-c", "grep -Eq 'item \\| review \\| finding \\| merge \\| log \\| worktree \\| agents \\| delivery \\| telemetry' tests/formats.test.sh && bash tests/formats.test.sh"]
      expect_output: " passed, 0 failed"
      covers: ["C5"]
      timeout: 10m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R8_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R8_AC5_DocsAttributeCapsAndTruncation"
      covers: ["R3.AC7", "NFR5"]

- [x] 3. Update `tests/lint.sh` and `tests/lint.test.sh` to read settings from Go source and check `bin/factory telemetry` usage
  - Requirements: `R1.AC2`, `R1.AC4`, `R1.AC5`, `R1.AC6`, `R3.AC1`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R3.AC6`, `R3.AC7`, `R3.AC8`, `R3.AC9`, `R3.AC10`, `R3.AC11`, `R3.AC12`, `R3.AC13`, `R3.AC14`, `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC4`, `R4.AC5`, `R4.AC6`, `NFR1`, `NFR4`, `NFR5`, `C5`, `C7`, `C8`
  - Design: Architecture ("Lint checks (`tests/lint.sh`, `tests/lint.test.sh`, `tests/formats.test.sh`)"), Verification Plan
  - Notes:
    - In `tests/lint.sh`:
      - Move `LINT_FACTORY` build/resolution above the telemetry block so both the telemetry check and the agent CLI kinds check reuse one binary without rebuilding.
      - Replace `if [ -f scripts/telemetry.py ]; then` with `if [ -f internal/telemetry/config.go ] || [ -f scripts/telemetry.py ]; then`, passing `"$LINT_FACTORY"` as `sys.argv[1]`.
      - Update `settings_of_source()` to read `internal/telemetry/config.go` first (extracting unique `values["((?:FACTORY_)?OTEL_[A-Z0-9_]+)"]` literals inside `func ReadSettings`), falling back to `scripts/telemetry*.py` AST only when `internal/telemetry/config.go` is absent. Emit `telemetry settings are read from internal/telemetry/config.go (otel-docs-and-integration-tests R4.AC1)` when read from Go source.
      - Replace `usage_options()` with `telemetry_usage(factory_bin)` querying `[factory_bin, "telemetry", "--help"]` for subcommands (`daemon`, `export`, `sample`, `status`, `stop`) and `[factory_bin, "telemetry", sub, "--help"]` for per-subcommand flags (`| {"--help", "-h"}`). Scan every `bin/factory telemetry` in `DOCS` (cutting at `` ` ``, `bin/`, `;`, `,`, `.`+space/EOL, `)`, or EOL; stripping optional `[`/`]` brackets; allowing empty `rest`, `<...>` placeholders, and top-level `--help`/`-h`; failing with `<file>: <token>` on unknown subcommand and `<file>: <option>` on unknown or wrong-subcommand flag). Label `R4.AC3` as `the subcommands and options the documents give bin/factory telemetry are in its usage (otel-docs-and-integration-tests R4.AC3)`.
      - Update Block 2 checks: `R3.AC1` (`bin/factory` row names the 5 telemetry subcommands, label `the Scripts table of SKILL.md names the telemetry subcommands of bin/factory`), `R3.AC6` (all Go telemetry commands + `board/events.jsonl` + regex `re.search(r"`telemetry\.sdk\.language`[^.\n]*`go`", RUNNING)`, label `the telemetry section says how the Go telemetry commands and daemon are run`), `R3.AC9` (no `"bin/" + "telemetry.py"` in `Written by`), `R3.AC10` (11 required files including `lifecycle.lock` and neither `phases.jsonl` nor `phases.lock`, label `the files table of the telemetry section names the Go state files`), `R3.AC11` (`bin/factory telemetry` + `~/.pi/agent/sessions/`), `R3.AC12` (`bin/factory telemetry` + `~/.claude/projects/` + `CLAUDE_CONFIG_DIR`), `R3.AC13` (`OTEL_EXPORTER_OTLP_ENDPOINT` + (`bin/factory telemetry` or `"bin/" + "telemetry.py"`)); emit one combined summary line `all telemetry document and lint checks hold (otel-docs-and-integration-tests R3.AC13)` at the end of the telemetry block only when every check in Block 1, Block 2, and `NFR5` had zero failures. Keep `R3.AC14` version check unchanged.
    - In `tests/lint.test.sh`:
      - In `copy()`, also copy `internal/telemetry/config.go` into `"$TREE/internal/telemetry/config.go"` (when present in `$SKILL`), without copying `cmd/factory` so `lint.sh` keeps using prebuilt `"$TREE/scripts/factory"`.
      - Under `R4.AC1`, keep the foreign variable and star-family contrast cases and add a `C7` case that removes `"$TREE"/scripts/telemetry*.py`, appends `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` to `README.md`, and verifies `tests/lint.sh` still catches it on `R4.AC1` naming the variable without `scripts/telemetry.py`.
      - Under `R4.AC3`, update cases to `bin/factory telemetry export --flush` (caught, names `--flush`), `bin/factory telemetry bogus` (caught, names `bogus`), and contrast `Run bin/factory telemetry, then bin/factory status --json.` (not flagged on `R4.AC3`).
      - Keep `R4.AC2`, `R4.AC4`, `R4.AC5`, Block 2 (`R3.AC4`), `R3.AC13`, and `NFR5` cases, and print one closing line `all Go telemetry lint failure cases hold (otel-docs-and-integration-tests R4.AC6)` right before `finish` only when every telemetry case (`R4.AC1` to `R4.AC6`, `C7`, `R3.AC13`, `NFR5`) passed.
  - Verification:
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    telemetry settings are read from internal/telemetry/config.go (otel-docs-and-integration-tests R4.AC1)"
      covers: ["R1.AC2", "R4.AC1", "R4.AC2", "R4.AC4", "R4.AC5", "NFR4", "C7"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    the subcommands and options the documents give bin/factory telemetry are in its usage (otel-docs-and-integration-tests R4.AC3)"
      covers: ["R4.AC3"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    the Scripts table of SKILL.md names the telemetry subcommands of bin/factory (otel-docs-and-integration-tests R3.AC1)"
      covers: ["R3.AC1", "R3.AC2", "R3.AC3"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    the telemetry section says how the Go telemetry commands and daemon are run (otel-docs-and-integration-tests R3.AC6)"
      covers: ["R3.AC4", "R3.AC5", "R3.AC6", "R3.AC7", "R3.AC8", "R3.AC9"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    the files table of the telemetry section names the Go state files (otel-docs-and-integration-tests R3.AC10)"
      covers: ["R3.AC10", "R3.AC11", "R3.AC12"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    all telemetry document and lint checks hold (otel-docs-and-integration-tests R3.AC13)"
      covers: ["R1.AC4", "R1.AC5", "R1.AC6", "R3.AC13", "NFR5"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: "ok    SKILL.md and CHANGELOG.md give the same version, "
      covers: ["R3.AC14", "C5", "C8"]
    - command: ["bash", "tests/lint.test.sh"]
      expect_output: "ok    all Go telemetry lint failure cases hold (otel-docs-and-integration-tests R4.AC6)"
      covers: ["R4.AC1", "R4.AC2", "R4.AC3", "R4.AC4", "R4.AC5", "R4.AC6", "R3.AC13", "R3.AC14", "NFR1", "NFR4", "NFR5", "C7"]
      timeout: 15m

- [x] 4. Add Go template-contract tests (`internal/cli/telemetry_formats_test.go`: `R5.AC1` to `R5.AC8`)
  - Requirements: `R5.AC1`, `R5.AC2`, `R5.AC3`, `R5.AC4`, `R5.AC5`, `R5.AC6`, `R5.AC7`, `R5.AC8`, `NFR1`, `NFR2`, `NFR3`
  - Design: Architecture ("Go template-contract tests (`internal/cli/telemetry_formats_test.go`: `R5.AC1` to `R5.AC8`)"), Verification Plan
  - Notes:
    - Create `internal/cli/telemetry_formats_test.go` running completely offline in Go against `telemetrytest.NewCollector(t)` (zero Python execution; isolated scratch `HOME`, `CLAUDE_CONFIG_DIR`, `LOCK_DIR`, `TZ=UTC`, proxy and OTel env vars scrubbed, `NO_PROXY=127.0.0.1`, fake `herdr`).
    - Compute expected `round_id` and `traceId` independently in the test file using `crypto/sha256` from the published formulas (`NFR3`).
    - Implement one dedicated test per criterion:
      - `TestOtelDocs_R5_AC1_RolePromptAttribution`: extract the spec prompt from `assets/factory/roles/orchestrator.md`, fill `<id>`=`A1` and `<feature>`=`feat-a`, write pi session, export, assert `agent.turn` and `gen_ai.chat` spans have computed `traceId(A1)` and `factory.item.source` = `prompt`.
      - `TestOtelDocs_R5_AC2_AskQuestionLog`: `bin/factory ask --item A1` (question 1), export, assert one `operator.question` log with `operator.question.number` = `"1"` and `traceId(A1)`.
      - `TestOtelDocs_R5_AC3_DefaultQuestionLog`: `bin/factory ask --item A1` non-blocking with `default` set, export, assert `operator.question` log with `operator.question.by_default` = `true`.
      - `TestOtelDocs_R5_AC4_DecisionWaitSeconds`: `cli.Run` `ask` at `2026-11-20T10:00:00Z` and `answer` at `2026-11-20T16:00:00Z` via injected `Env.Now`, export, assert `operator.decision` log with `wait_seconds` = `21600` and `operator.decision.outcome` = `as recommended`.
      - `TestOtelDocs_R5_AC5_ReviewFindingLog`: `bin/factory review submit A1` with finding `0.1`, `minor`, `t-implementer`, export, assert `review.finding.opened` log with all four attributes.
      - `TestOtelDocs_R5_AC6_SignalLog`: `bin/factory signal` as `t-spec` with `--source board/A1`, export, assert `retro.signal` log with `retro.who` = `t-spec` and `retro.source` = `board/A1`.
      - `TestOtelDocs_R5_AC7_AllStatusTemplatePhases`: parse `Phases:` from `assets/factory/board/STATUS.md`, build a canonical `board/events.jsonl` covering every listed phase (verified with `bin/factory log verify`), export, assert `factory.items` points include every normalized phase (`_` for space, none `other`).
      - `TestOtelDocs_R5_AC8_LockWorktreeTrace`: run `bin/factory lock fmt -- true` inside `wt/app/feat-a` owned by `A1`, export, assert `lock.run` span has computed `traceId(A1)`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R5_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R5_AC1_"
      covers: ["R5.AC1", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R5_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R5_AC2_"
      covers: ["R5.AC2", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R5_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R5_AC3_"
      covers: ["R5.AC3", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R5_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R5_AC4_"
      covers: ["R5.AC4", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R5_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R5_AC5_"
      covers: ["R5.AC5", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R5_AC6_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R5_AC6_"
      covers: ["R5.AC6", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R5_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R5_AC7_"
      covers: ["R5.AC7", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R5_AC8_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R5_AC8_"
      covers: ["R5.AC8", "NFR3"]

- [x] 5. Add Go end-to-end round tests, `full` capture mode (`internal/cli/telemetry_round_test.go`: `R6.AC1` to `R6.AC9`, `R7.AC2` to `R7.AC4`)
  - Requirements: `R6.AC1`, `R6.AC2`, `R6.AC3`, `R6.AC4`, `R6.AC5`, `R6.AC6`, `R6.AC7`, `R6.AC8`, `R6.AC9`, `R7.AC2`, `R7.AC3`, `R7.AC4`, `NFR1`, `NFR2`, `NFR3`
  - Design: Architecture ("Go end-to-end round tests (`internal/cli/telemetry_round_test.go`: `R6.AC1` to `R6.AC10`, `R7.AC1` to `R7.AC6`)"), Verification Plan
  - Notes:
    - Create `internal/cli/telemetry_round_test.go` compiling `./cmd/factory` once per process (`sync.Once`) and running the 10-step round in mode `full` against `telemetrytest.NewCollector(t)` (zero Python execution; right after `factory init`, `telemetry_round_test.go` strips any `telemetry*.py` files inside `<scratch>/factory/bin/` via `filepath.Glob(filepath.Join(factoryDir, "bin", "telemetry*.py"))`, which prevented Python startup before 0.7.0 and is now a post-0.7.0 no-op).
    - Step 1 runs `bin/factory agents up` and `bin/factory telemetry daemon --interval 0.2 --sample-interval 60` (recording daemon pid in `t.Cleanup`). Step 2 runs `r-ok` (with command marker + runtime-built `Bearer` token), `r-timeout` (`--run-timeout 1 -- sleep 30`, exit 124), and `r-dirty` (failing post hook). Step 3 runs `bin/factory approve A requirements` (against JSON stand-in `walden`) and `bin/factory preflight`. Step 4 runs `bin/factory notify` with `FACTORY_NOTIFY_SILENT` unset against stand-in `herdr`/`osascript`/`notify-send`. Step 5 asks blocking Q1 (`A`, with question marker + runtime-built `ghp_` token) and non-blocking Q2 (`B`), then runs `bin/factory telemetry sample`. Step 6 assigns `A` to `round0`, answers Q1 (with decision marker), submits review finding (with finding marker), and logs a signal (with signal marker). Step 7 writes pi and Claude Code sessions atomically with timestamps after step 6's `item.assigned`, including Claude Code's trailing prompt and runtime-built `sk-` key. Step 8 holds `r-held` synchronized via `$R/held` and `$R/release` while running `bin/factory telemetry sample`. Step 9 runs `bin/factory agents remove t-reviewer`. Step 10 runs `bin/factory close --product`, `bin/factory telemetry stop`, and `bin/factory telemetry export --final` (all exit 0 in `full` mode).
    - Scan decoded `req.Body` JSON (never raw gzip bytes) for all `R7` marker, secret, and path assertions. In `R6.AC9`, verify every received span name, log `event.name`, and metric name is in the `| Name | Kind | Written by | Trace |` catalog table of `references/running.md`, AND verify the negative contrast check removing `agent.compaction` from an in-memory copy fails and names `agent.compaction`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R6_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R6_AC1_"
      covers: ["R6.AC1", "NFR2", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R6_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R6_AC2_"
      covers: ["R6.AC2", "NFR2", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R6_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R6_AC3_"
      covers: ["R6.AC3", "NFR2", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R6_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R6_AC4_"
      covers: ["R6.AC4", "NFR2", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R6_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R6_AC5_"
      covers: ["R6.AC5", "NFR2", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R6_AC6_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R6_AC6_"
      covers: ["R6.AC6", "NFR2", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R6_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R6_AC7_"
      covers: ["R6.AC7", "NFR2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R6_AC8_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R6_AC8_"
      covers: ["R6.AC8", "NFR2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R6_AC9_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R6_AC9_"
      covers: ["R6.AC9", "NFR2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R7_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R7_AC2_"
      covers: ["R7.AC2", "NFR2", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R7_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R7_AC3_"
      covers: ["R7.AC3", "NFR2", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R7_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R7_AC4_"
      covers: ["R7.AC4", "NFR2", "NFR3"]

- [x] 6. Add Go end-to-end round tests, `metadata` (+ HTTP 503 retry) and `off` modes (`internal/cli/telemetry_round_test.go`: `R6.AC10`, `R7.AC1`, `R7.AC5`, `R7.AC6`)
  - Requirements: `R6.AC10`, `R7.AC1`, `R7.AC5`, `R7.AC6`, `NFR1`, `NFR2`, `NFR3`
  - Design: Architecture ("Go end-to-end round tests (`internal/cli/telemetry_round_test.go`: `R6.AC1` to `R6.AC10`, `R7.AC1` to `R7.AC6`)"), Verification Plan
  - Notes:
    - Extend `internal/cli/telemetry_round_test.go` with modes `metadata` and `off`:
      - **`metadata` mode (`R6.AC10`, `R7.AC1`):** pre-queue 500 x HTTP 503 via `col.SetStatuses`, start daemon with `--interval 5 --sample-interval 60`, run steps 1 to 10 where step 10's `bin/factory telemetry export --final` is expected to exit 1 (`Refuse`) while persisting `cursors.Tree.Final = true`; snapshot `n503 := len(col.Requests())` asserting `0 < n503 < 500`; clear `col.SetStatuses()` to 200; run `bin/factory telemetry export` (exit 0). `TestOtelDocs_R6_AC10_Retry503ExactOnce` asserts every `spanId` seen in any request appears in exactly one request of `col.Requests()[n503:]` and that 200-answered spans cover all 10 span names of `R6.AC1` plus `factory.round`. `TestOtelDocs_R7_AC1_MetadataOmitsMarkers` scans decoded `req.Body` JSON across all requests and asserts zero of the 9 markers appear.
      - **`off` mode (`R7.AC5`, `R7.AC6`):** run steps 1 to 10 with `OTEL_EXPORTER_OTLP_ENDPOINT` unset while `col` listens. `TestOtelDocs_R7_AC5_OffSendsZeroRequests` asserts `len(col.Requests()) == 0` and then runs a positive contrast call with the endpoint set verifying `len(col.Requests()) > 0`. `TestOtelDocs_R7_AC6_OffCreatesNoStateOrDaemon` asserts `state/telemetry` does not exist and no daemon lock/pid exists, then runs a positive contrast call with the endpoint set verifying `state/telemetry/events.jsonl` is created.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R6_AC10_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R6_AC10_"
      covers: ["R6.AC10", "NFR2", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R7_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R7_AC1_"
      covers: ["R7.AC1", "NFR2", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R7_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R7_AC5_"
      covers: ["R7.AC5", "NFR2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R7_AC6_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R7_AC6_"
      covers: ["R7.AC6", "NFR2"]

- [x] 7. Capture the 0.6.0 Python parity baseline (`internal/cli/testdata/telemetry-parity/`) and implement offline Go parity proofs (`internal/cli/telemetry_parity_test.go`: `R8.AC1` to `R8.AC5`)
  - Requirements: `R8.AC1`, `R8.AC2`, `R8.AC3`, `R8.AC4`, `R8.AC5`, `NFR1`, `NFR2`, `NFR3`, `NFR4`, `C5`, `C6`
  - Design: Architecture ("0.6.0-Python-vs-Go parity proof (`internal/cli/telemetry_parity_test.go` and `internal/cli/testdata/telemetry-parity/`: `R8.AC1` to `R8.AC5`)"), Verification Plan
  - Notes:
    - Create the portable recorded round under `internal/cli/testdata/telemetry-parity/round/` (`factory.env`, `state/origin`, `state/panes.tsv`, `team.tsv`, `board/events.jsonl`, `state/telemetry/events.jsonl.tmpl`, `sessions/pi/s1.jsonl.tmpl`, `sessions/claude/c1.jsonl.tmpl`, `git-commit.json`), obeying both fixture constraints from the design:
      - `c1.jsonl.tmpl` carries `"agentName": "t-reviewer"` on its JSONL records and places its initial user prompt timestamp inside `[start, end]` of the `herdr agent prompt t-reviewer` `agent.tool_call` in `s1.jsonl.tmpl` so both 0.6.0 Python and Go emit the dispatch link;
      - all committed fixture strings avoid common host/CI usernames (`runner`, `root`, `admin`, `ubuntu`, `user`, `test`, etc. as whole words >= 3 chars) and contain zero real paths, secrets, or vendor names (`{{FACTORY}}`, `{{HOME}}`, `{{SECRET_BEARER}}`, `{{SECRET_KEY}}` expanded only at materialization time).
    - Run the one-time 0.6.0 Python capture protocol exactly as specified in `design.md` (with `TZ=UTC` throughout; stepped clock at event time + 30 s across matching 0.6.0 generated boards; sampling `review.finding.closed` before leaving `round_0`; materializing `wt/app/feat` from `git-commit.json` right before the final `implementation` checkpoint's `--sample`; direct board-only `bin/factory status --json` shim returning only `items` and `waiting` without forwarding `FACTORY_LOW_DISK_GB=bad` to Go `status`, while Python `--sample` sees `FACTORY_LOW_DISK_GB=bad`; appending materialized `events.jsonl.tmpl` and materializing pi/Claude sessions after the final `--sample`; running `scripts/telemetry.py --once` and `--final`) to generate and commit `internal/cli/testdata/telemetry-parity/python-0.6.0/metadata.json` and `full.json`.
    - Commit `internal/cli/testdata/telemetry-parity/allowed-diffs.json` with the three decided entries: `sdk-language`, `event-log-timestamps`, and `board-log-structured-text` (`scope.board_log_attrs`: `["operator.question.text", "operator.decision.text"]`, decision: Question 3, operator, 2026-12-12).
    - Implement `internal/cli/telemetry_parity_test.go` (`compareParity` + five tests, zero `python3` execution and zero reads of `scripts/telemetry*.py`):
      - `TestOtelDocs_R8_AC1_ResourceAndScopeParity`: verifies exact resource key sets, run-bound formulas (`round_id`, `os.type`, `host.arch`, `SKILL.md` version), `telemetry.sdk.language` = `go`, identical non-run-bound resource attributes, and `scope.name` = `"walden-agentic-factory"`.
      - `TestOtelDocs_R8_AC2_NamesTopologyAndSpanIDs`: verifies exact span/log/metric name multisets/sets, trace/parent/link topology (including `agent.session` dispatch link), exact session `spanId` equality, `lock.incident` `spanId == lock.run` `spanId`, empty `spanId` on non-span-bound logs, board-log `spanId` phase binding, and independent `RoundSpanID`/`ItemSpanID` formulas.
      - `TestOtelDocs_R8_AC3_RecordParity`: runs independent `t.Run("metadata", ...)` and `t.Run("full", ...)` subtests and reports every diff returned by `compareParity` (collect-all, never stopping at the first error), comparing every span, log, and metric point (exact deterministic nanosecond timestamps, span `kind`, `status`, log `body`/`severityText`/`severityNumber`, attribute keys/types/values, redaction, truncation, metric units, `asInt` vs `asDouble`, histogram/sum/gauge values) while enforcing exact Go-side `board/events.jsonl` and root-extent invariants on every waived field: under `event-log-timestamps` (as designed) and under `board-log-structured-text` (gated strictly on `e.ID == "board-log-structured-text"` and `CaptureMode == "full"`, waiving Python-vs-Go value equality only on `operator.question`'s `operator.question.text` and `question.answered`'s `operator.decision.text`, asserting Go equals exact `data.question`/`data.answer` from `board/events.jsonl`, keeping bare `decision` unwaived against both 0.6.0 Python and `data.decision`, and asserting both attributes stay absent in `metadata` capture).
      - `TestOtelDocs_R8_AC4_UnlistedDifferenceFails`: runs all twelve negative mutations against a passing Go snapshot (`(a)` `lock.outcome`, `(b)` dropped `agent.compaction`, `(c)` `telemetry.sdk.name`, `(d)` `lock.run` `startTimeUnixNano`, `(e)` `asInt`->`asDouble`, `(f)` `item.phase` `startTimeUnixNano`/`entry_seen=false`, `(g)` `operator.decision` `wait_seconds=0`, `(h)` `review.finding.closed` `resolution_seconds=999999`, `(i)` corrupted `operator.question.text` in `full` capture, `(j)` corrupted `question.answered` `operator.decision.text` in `full` capture, `(k)` corrupted bare `decision` `operator.decision.text` in `full` capture, and `(l)` injected `operator.question.text` or `operator.decision.text` leak in `metadata` capture) and asserts `compareParity` catches every one naming the exact mutated field or missing record.
      - `TestOtelDocs_R8_AC5_OfflineNoPython`: statically checks `internal/cli/telemetry_parity_test.go` contains zero `python3` or `scripts/telemetry` references and runs the offline Go parity comparison completely in Go across both `metadata` and `full` captures.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R8_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R8_AC1_"
      covers: ["R8.AC1", "NFR2", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R8_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R8_AC2_"
      covers: ["R8.AC2", "NFR2", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R8_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R8_AC3_"
      covers: ["R8.AC3", "NFR2", "NFR3", "NFR4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R8_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R8_AC4_"
      covers: ["R8.AC4", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestOtelDocs_R8_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestOtelDocs_R8_AC5_"
      covers: ["R8.AC5", "NFR1", "NFR2"]
    - command: ["sh", "-c", "test -f internal/cli/testdata/telemetry-parity/python-0.6.0/metadata.json && test -f internal/cli/testdata/telemetry-parity/python-0.6.0/full.json && test -f internal/cli/testdata/telemetry-parity/allowed-diffs.json && test -z \"$(gofmt -l .)\" && go vet ./... && dirs=tests && { [ ! -d scripts ] || dirs=\"scripts $dirs\"; } && found=$(find $dirs \\( -name __pycache__ -o -name '*.pyc' \\)) && test -z \"$found\" && case \"${HOME:-}\" in ''|/) exit 1;; esac && { out=$(git grep --untracked -n -I -F -e \"$HOME/\" -- SKILL.md README.md CHANGELOG.md references assets tests internal/cli/testdata/telemetry-parity); rc=$?; test \"$rc\" -eq 1 && test -z \"$out\"; } && { out=$(git grep --untracked -n -I -E '(^|[^0-9])192[.]168[.][0-9]' -- SKILL.md README.md CHANGELOG.md references assets tests internal/cli/testdata/telemetry-parity); rc=$?; test \"$rc\" -eq 1 && test -z \"$out\"; } && echo parity-fixtures-and-tree-clean"]
      expect_output: "parity-fixtures-and-tree-clean"
      covers: ["NFR1", "C5", "C6"]

- [x] 8. Remove the retired `scripts/telemetry_*.py` exemption from `tests/lint.sh` and `tests/lint.test.sh` (revision `stale-telemetry-text`)
  - Requirements: `R4.AC5`, `R4.AC6`, `NFR1`, `C2`, `C5`, `C7`, `C9`
  - Design: Architecture ("Lint checks (`tests/lint.sh`, `tests/lint.test.sh`, `tests/formats.test.sh`)"), Verification Plan, Testability Matrix (`R4.AC5`, `R4.AC6`), Shared files and merge order
  - Notes:
    - In `tests/lint.sh` (Block 1, `R4.AC5`): remove `and not re.fullmatch(r"telemetry_[a-z0-9_]+\.py", name)` and its 3-line comment so every script in `scripts/` that is not `factory-*` must have a row in `SKILL.md`'s `## Scripts` table.
    - In `tests/lint.test.sh` (`R4.AC5`): keep the `scripts/extra.sh` failure case; remove `LEGACY_TEL` and the obsolete `telemetry_extra.sh` / `telemetry_extra.py.sh` / exempt `telemetry_extra.py` block; replace it with a negative case writing executable `scripts/telemetry_extra.py` and asserting `caught "an unlisted telemetry_*.py file in scripts/ is caught ($OTEL R4.AC5)" "every script that is not factory-\* is in the Scripts table"` and `expect_grep "the lint names telemetry_extra.py ($OTEL R4.AC5)" "telemetry_extra\.py" "$SCRATCH/lint.out"`.
    - Zero Go code, doc, or fixture changes; Bash 3.2 portable (`bash -n` and `shellcheck` pass inside `tests/lint.sh`).
  - Verification:
    - command: ["sh", "-c", "if grep -nE 'telemetry_\\[a-z0-9_\\]\\+' tests/lint.sh; then echo 'stale exemption in tests/lint.sh'; exit 1; fi; if grep -nE 'LEGACY_TEL|exactly the modules' tests/lint.test.sh; then echo 'stale exemption test in tests/lint.test.sh'; exit 1; fi; bash tests/lint.sh || exit 1; echo 'R4.AC5 exemption removed and lint.sh passes'"]
      expect_output: "R4.AC5 exemption removed and lint.sh passes"
      covers: ["R4.AC5", "C2", "C7", "C9"]
    - command: ["sh", "-c", "out=$(bash tests/lint.test.sh 2>&1) || { printf '%s\\n' \"$out\"; exit 1; }; printf '%s\\n' \"$out\" | grep -Fq 'ok    an unlisted telemetry_*.py file in scripts/ is caught (otel-docs-and-integration-tests R4.AC5)' || { echo 'missing caught assertion for telemetry_extra.py'; exit 1; }; printf '%s\\n' \"$out\" | grep -Fq 'ok    the lint names telemetry_extra.py (otel-docs-and-integration-tests R4.AC5)' || { echo 'missing naming assertion for telemetry_extra.py'; exit 1; }; echo 'R4.AC5 telemetry_extra.py caught and named'"]
      expect_output: "R4.AC5 telemetry_extra.py caught and named"
      covers: ["R4.AC5", "R4.AC6", "NFR1", "C5"]
      timeout: 15m
