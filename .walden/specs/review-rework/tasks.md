---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-14T18:49:56Z
last_modified: 2026-12-14T18:58:57Z
approved_fingerprint: sha256:de72c48a9d7b526eb191a1d4ba61891e827f35acff495dc994263655fe48022c
source_design_approved_at: 2026-12-14T18:09:46Z
source_design_fingerprint: sha256:ba133c2004474d7e81b42dfde91f3351e36210cf1a35f92edbc8de33aec05b58
---

# Implementation Plan

Conventions for all tasks below:

- **Files and isolation (`C1`, `C6`).** This feature adds ONLY `internal/rework/history.go`, `internal/rework/history_test.go`, `internal/rework/report.go`, `internal/rework/report_test.go`, `internal/cli/rework.go`, and `internal/cli/rework_test.go`. Zero files of `internal/costs/*`, `internal/cli/costs*.go` (owned by C), `internal/telemetry/*` (owned by A), `internal/tools/*`, `internal/cli/tools*.go` (owned by T), `.agents/skills/verify-factory/*` (owned by V), `internal/board/*`, `internal/round/*`, `SKILL.md`, `README.md`, `references/`, templates, roles, or `CHANGELOG.md` are edited. Standard library only (`go.mod` keeps zero `require` directives, `C2`).
- **Dependency prerequisite (`C1`).** Tasks 2–4 consume the exported read-only API of `internal/costs` (`ReadAttributed`, `AttributedInput`, `FileStatus`, `ContextStatus`, `Coverage`, `BucketKind`, `BreakdownRow`, `SortBreakdownRows`, `FormatBreakdownCost`, `FormatCoverageLine`, `FormatMissingCostNote`, `FormatTokenFooter`) specified by `factory-costs` (item C, backed by `factory-metrics-and-lifecycle` item A and `.agents/skills/verify-factory/` item V). For revision `rework-rounding`, Tasks 5–7 consume C's exported `internal/costs/rounding.go` (`RoundingEntry`, `SignedRoundingDiff`, `TableRoundingDiffs`, `FormatRoundingNote`, specified in C's approved design `fb89c64` merged at `ee04aac`). Implementation of Tasks 5–7 waits until C's implementation closes and is merged (`git merge --no-ff`) into this worktree; on today's pre-C-code tree, every Go test proof in Tasks 5–6 runs without build errors and fails cleanly on missing test markers (`[no tests to run]`), while the shell regression/hygiene/sensitivity proofs fail cleanly on the `internal/costs/rounding.go` prerequisite guard.
- **Inherited anchor note (design round-0 finding `0.2`).** In `design.md`'s Testability Matrix footprint, `internal/view/machinezone.go#MachineZone` refers to `internal/view/zone.go#MachineZone` (updated only if `design.md` is edited again).
- **Proof costs and end-to-end proof (revision `rework-rounding`).** Task 5 runs fast inner-loop Go unit tests (`< 1 s` each, `-race`, `t.Parallel()`). Task 6 is the end-to-end CLI proof (`TestRework_R4_AC5_CLIRoundingOracleAndReconciliation` driving the compiled binary with an independent `math/big.Rat` decimal oracle, ~3–5 s, `timeout: 5m`, plus `TestRework_E2E_VerifyFactory`, compatibility, and `tests/lint.sh`, `timeout: 5m`). Task 7 runs the portable disposable-copy proof-sensitivity check (~3–5 s, `timeout: 5m`). Full `tests/run.sh` runs once at integration on the merged tree (`C5`).
- **Single-owner field contract.** Use `resp.Timestamp` (owned by `discover.go`, `nil` when missing or invalid) for `History.Classify` rather than `resp.StartNano` (owned by `reader.go` for `PhaseAt`, which falls back to prior `lastTime`); consume `resp.Item` and `s.ItemAttr` from `reader.go`, `s.Agent`, `s.Cost`, `s.HasCostState`, `resp.Subagent`, `resp.Tools`, tokens, and pi `resp.Cost` from `discover.go`, and `StepInterval` directly from `board/events.jsonl` via `board.DecodeLine`/`board.Apply` folded from `seq 1`.
- **Test naming, isolation, and non-vacuous proofs.** Every acceptance criterion `R<n>.AC<m>` has a dedicated Go test named `TestRework_R<n>_AC<m>_<ShortName>` verified with `go test -race -count=1 -v -run '^TestRework_R<n>_AC<m>_'` matching `--- PASS: TestRework_R<n>_AC<m>_`. Expected values are independent hand-worked literals, never computed by the code under test. Every test clears ambient `OTEL_*`/`FACTORY_OTEL_CAPTURE`/`CLAUDE_CONFIG_DIR`/proxy variables (`NO_PROXY=127.0.0.1`), writes only to `t.TempDir()`, never calls `time.Sleep`, marks any real duration constant (`time.Second`, `time.Minute`, `time.Hour`) with `// clock-bound`, reads no real user sessions, and makes no external network requests. Full `tests/run.sh` runs once at integration on the merged tree (`C5`).

- [x] 1. Implement step-interval history folding and holder-plus-boundary rework classification (`internal/rework/history.go`, `internal/rework/history_test.go`)
  - Requirements: `R1.AC4`, `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `R2.AC5`, `R2.AC6`, `R2.AC7`, `R2.AC8`, `NFR1`, `NFR2`, `NFR3`, `C1`, `C2`, `C4`, `C6`
  - Design: Architecture ("Package layout", "Field ownership contract", "Step-interval history and classification"), Options Considered (3, 4), Failure Modes And Tradeoffs, Verification Plan, Testability Matrix (`R1.AC4`, `R2.AC1`–`R2.AC8`)
  - Notes: Create `internal/rework/history.go` exporting `Category` (`CatFirstPass`, `CatFixesRound0`, `CatFixesCodeReview`, `CatFollowUpReview`, `CatRound`, `CatUnclassified`, `CatMixed`), `StepInterval` (`Item`, `Step`, `Holder`, `Category`, `Start`, `End *time.Time`, `EndExclusive bool`), `History`, `ReadHistory(factoryDir string) *History`, `FoldHistory(raw []byte) *History`, `(*History).Intervals(item string) []StepInterval`, and `(*History).Classify(item, agent string, at *time.Time) Category`.
    - `ReadHistory` reads `filepath.Join(factoryDir, "board", "events.jsonl")` strictly read-only via `os.ReadFile` (never locking `state/events.lock`, never writing files, never reading Markdown boards), returning an empty `&History{}` on missing/empty/unreadable file.
    - `FoldHistory` splits `raw` on complete `\n`-terminated lines (ignoring trailing non-`\n`-terminated cut bytes), decodes with `board.DecodeLine`, and validates/applies sequentially via `board.Fold(nil)`/`board.Apply(st, e)`, saving `prevSeq := st.LastSeq`, advancing `st.LastSeq = e.Seq - 1` whenever `e.Seq > st.LastSeq`, and restoring `st.LastSeq = prevSeq` on `board.Apply` error before skipping the line (tolerating both in-place and inserted corrupt lines). Always folds from `seq 1`.
    - Events with `e.Item == nil` (round steps `integration`, `test`, `verify`, integration reviews) produce zero item intervals. Per-item state machine tracks `openIdx`, `hasLastReviewRound`, `lastReviewRound`, and `pendingFollowUpReview`, parsing `e.At` with `time.Parse(time.RFC3339Nano, e.At)` and decoding `e.Data` with `json.NewDecoder` + `UseNumber()`:
      - `item.assigned`: closes any open interval half-open (`End = &at`, `EndExclusive = true`); classifies 7 forward steps (`preparation`, `reproduction`, `requirements`, `design`, `tasks`, `spec`, `implementation`) as `CatFirstPass` and clears `pendingFollowUpReview`; classifies `round0`/`review`/`delta` as `CatFollowUpReview` if `pendingFollowUpReview` else `CatFirstPass` (without clearing `pendingFollowUpReview`, preserving follow-up review across `step.paused` and reassignment); classifies `fixes` as `CatUnclassified` if `!hasLastReviewRound`, `CatFixesRound0` (+ `pendingFollowUpReview = true`) if `lastReviewRound == 0`, or `CatFixesCodeReview` (+ `pendingFollowUpReview = true`) if `lastReviewRound >= 1`.
      - `step.done` / `item.dropped`: closes `openIdx` inclusively (`End = &at`, `EndExclusive = false`); `item.dropped` also clears `pendingFollowUpReview`.
      - `step.paused` / `step.blocked`: leaves `openIdx` open.
      - `review.round`: closes `openIdx` inclusively, sets `hasLastReviewRound = true`, `lastReviewRound = int(round)`, clears `pendingFollowUpReview = false`.
    - `(*History).Classify(item, agent, at)`: returns `CatRound` when `item == ""`; returns `CatUnclassified` when `agent == ""`, `at == nil`, or `h == nil`; otherwise scans `h.intervals[item]` in chronological `seq` order for the first interval with `iv.Holder == agent` and `iv.Contains(*at)` (`!at.Before(iv.Start)` and open-ended, exclusive `< End`, or inclusive `<= End`), returning `iv.Category` on match or `CatUnclassified` otherwise.
    - Add `internal/rework/history_test.go` (`t.Parallel()`, `t.TempDir()`, zero `time.Sleep`, independent hand-worked expected literals):
      - `TestRework_R1_AC4_HistoryCorruptAndCutEvents`: exercises `FoldHistory` and `ReadHistory` on BOTH an in-place corrupt event line (`seq == lineNumber`) and an inserted corrupt event line plus trailing non-`\n`-terminated cut bytes, plus an unreadable `board/events.jsonl/` directory (and `0o000` file when `os.Geteuid() != 0`), verifying valid intervals are preserved and `board/events.jsonl` is untouched.
      - `TestRework_R2_AC1_StepIntervalBoundaries`: verifies `implementation` -> `step.done` -> gap -> `review` -> `review.round` -> `fixes` -> superseding `item.assigned` (half-open `[Start, End)`) -> `item.dropped` (inclusive `[Start, End]`), plus a second item with an open step at EOF, checking exact start, end, `EndExclusive`, step name, holder, and that timestamps in the gap fall outside every interval.
      - `TestRework_R2_AC2_FixesClassification`: three items (`round0` with `round: 0` -> `fixes`; `review` with `round: 1` -> `fixes`; `fixes` with no prior `review.round`) verifying `fixes (round 0)`, `fixes (code review)`, and `(unclassified)` even though `internal/board/apply.go` collapses `Item.Phase` to `spec` or `implementation`.
      - `TestRework_R2_AC3_FollowUpReviewAcrossReassignment`: `round0` after round-0 `fixes`, and `delta` + round-2 `review` after code-review `fixes`, including `step.paused` and reassignment to a second reviewer before closing `review.round`, all classifying as `follow-up review`.
      - `TestRework_R2_AC4_InitialReviewsAndCleanDeltaFirstPass`: initial `round0` on design, first `round0` on tasks after design approval, initial code `review`, and clean `delta` after clean review with no preceding `fixes`, all classifying as `first pass` with zero `fixes` and zero `follow-up review`.
      - `TestRework_R2_AC5_ForwardStepsClearPendingFollowUp`: all 7 forward steps (`preparation`, `reproduction`, `requirements`, `design`, `tasks`, `spec`, `implementation`) classify as `first pass`, and advancing directly from `fixes` to `implementation` clears `pendingFollowUpReview` so the next `review` classifies as `first pass`.
      - `TestRework_R2_AC6_HolderAndBoundaryMatch`: item-attributed response on `X` by `impl1` at `Start`, interior, and inclusive `End` of `X`'s `fixes` (code review) classifies as `fixes (code review)`; at half-open superseding `End` matches the superseding interval only when holder matches; identical-millisecond `step.done` + next `item.assigned` for the same holder deterministically matches interval 1 in chronological `seq` order.
      - `TestRework_R2_AC7_MismatchUnnamedGapMissingTimestampUnclassified`: during `X`'s `fixes` assigned to `impl1`, tests wrong holder (`orchestrator`), unnamed session (`agent == ""`), `impl1` in the gap after `step.done` before next `item.assigned`, and `impl1` with `at == nil`, asserting all four return `(unclassified)`.
      - `TestRework_R2_AC8_PureRoundIsolation`: responses with `item == ""` (including during `integration`, `test`, `verify`, and during the exact wall-clock window of `X`'s `fixes`) return `(round)` and never match any item interval.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R1_AC4_History", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R1_AC4_History"
      covers: ["R1.AC4", "NFR3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R2_AC1_", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R2_AC1_"
      covers: ["R2.AC1"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R2_AC2_", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R2_AC2_"
      covers: ["R2.AC2"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R2_AC3_", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R2_AC3_"
      covers: ["R2.AC3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R2_AC4_", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R2_AC4_"
      covers: ["R2.AC4"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R2_AC5_", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R2_AC5_"
      covers: ["R2.AC5"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R2_AC6_", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R2_AC6_"
      covers: ["R2.AC6"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R2_AC7_", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R2_AC7_"
      covers: ["R2.AC7", "NFR3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R2_AC8_", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R2_AC8_"
      covers: ["R2.AC8", "NFR3"]

- [x] 2. Implement read-only attributed aggregation, two-way reconciliation, and Markdown formatting (`internal/rework/report.go`, `internal/rework/report_test.go`)
  - Requirements: `R1.AC1`, `R1.AC4`, `R1.AC5`, `R3.AC1`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R3.AC6`, `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC4`, `NFR1`, `NFR2`, `NFR3`, `NFR4`, `C1`, `C2`, `C3`, `C4`, `C6`
  - Design: Architecture ("Package layout", "Data flow", "Field ownership contract", "Two-way aggregation and Markdown formatting"), Options Considered (2, 4, 5), Failure Modes And Tradeoffs, Verification Plan, Testability Matrix (`R1.AC1`, `R1.AC4`, `R1.AC5`, `R3.AC1`–`R3.AC6`, `R4.AC1`–`R4.AC4`)
  - Notes: Create `internal/rework/report.go` exporting `Options` (`= costs.Options`), `CostCell`, `CategoryRow`, `ItemRow`, `Report`, `Read(opts Options) (*Report, error)`, `Build(input *costs.AttributedInput, history *History) *Report`, and `Format(w io.Writer, rep *Report) error`.
    - `Read(opts)` calls `input, err := costs.ReadAttributed(opts)` (propagating `*costs.ErrNoSessions` unchanged on zero included sessions), folds `history := ReadHistory(input.AbsTarget)` from `seq 1`, and returns `Build(input, history), nil`. Never reads, locks, creates, or advances `state/telemetry/cursors.json`.
    - `Build(input, history)` accumulates every counted pi response and every included Claude Code session into exactly one `(itemKey, category)` cell of the 2D grid so horizontal item sums, vertical category sums, `## By category` rows, and `factory costs --by item` / `factory costs` totals reconcile structurally:
      - pi (`s.Kind == "pi"`): per counted `resp`, uses `resp.Item` (`BucketNamed` vs `BucketUnattributed{"(round)"}`), `history.Classify(resp.Item, s.Agent, resp.Timestamp)`, and native `*resp.Cost` (default `0.0`, `HasKnownCost = true`, `UnknownSessions = 0`).
      - Claude Code (`s.Kind == "claude"`): uses `s.ItemAttr` for `itemKey` (`BucketNamed`, `(round)`, or `(mixed)`) identical to `factory costs --by item`; determines the session's single rework category from distinct `history.Classify(resp.Item, s.Agent, resp.Timestamp)` values across main-file (`!resp.Subagent`) counted responses (`0` -> `CatRound`, `1` -> that category, `2+` -> `CatMixed`); sums all counted responses (main + folded sub-agents) together with session cost (`s.Cost != nil` -> `HasKnownCost = true, Cost = *s.Cost`; `s.Cost == nil` -> `UnknownSessions = 1`, never `0.00`, zero fabricated per-response Claude costs).
      - Emits `Categories` in fixed order (`first pass`, `fixes (round 0)`, `fixes (code review)`, `follow-up review`) followed by non-empty `(round)`, `(unclassified)`, `(mixed)`, and sorts `Items` by projecting to `costs.BreakdownRow` and calling `costs.SortBreakdownRows` directly.
    - `Format(w, rep)` uses `costs.FormatTokenFooter(rep.CategoryTotal.Output)`, `formatCellCost` (mapping zero-activity empty cells and fixed workflow rows to `costs.FormatBreakdownCost(true, 0, 0)` -> `"0.00"` while keeping unknown-only cells `"?"` and known+unknown `"%.2f +"`), single-space-collapsed Markdown pipes for the 9-column `## By category` and 10-column `## By item` tables, `costs.FormatCoverageLine(rep.Coverage)`, optional `Note: board/events.jsonl is <status>; item and rework step attribution are unavailable (shown under (round)).` when `Context.Events != "" && != costs.FileOK` (never for `Context.Team`), optional `costs.FormatMissingCostNote(rep.Coverage.UnknownSessions)` when `UnknownSessions > 0`, and trailing `footer`.
    - Add `internal/rework/report_test.go` (`t.Parallel()`, `t.TempDir()`, injected `LookupEnv`, zero `time.Sleep`, independent hand-worked expected literals):
      - `TestRework_R1_AC1_DiscoverySymlinksLongPrefixAndTilde`: target with symlinked alias (duplicate session counted once), >200-char Claude path containing `[` and `]`, pi & Claude files under scratch `HOME`/`CLAUDE_CONFIG_DIR` beside another folder's files, and `--cwd`/`--pi-sessions`/`--claude-projects` overrides with `~/`.
      - `TestRework_R1_AC4_ReportCorruptAndUnreadable`: end-to-end `rework.Read` with `bad.jsonl/` directory (plus `0o000` file when `os.Geteuid() != 0`), corrupt JSONL line inside a valid session file, and `board/events.jsonl` holding an in-place corrupt event line (`seq == lineNumber`, matching `round.Folder.ReadLog`) plus trailing cut bytes without `\n`, asserting valid sessions and step intervals are reported cleanly.
      - `TestRework_R1_AC5_ReportSinceFoldsFromSeq1`: `board/events.jsonl` opening `fixes` before `--since` after a code review, with a pre-`--since` pi response (excluded), a post-`--since` pi response (classified as `fixes (code review)`), and a closed Claude session started before `--since` (marked `?` and counted under `started before --since`), testing `costs.ParseSince` cutoff shifts under injected `Europe/Rome` vs `UTC`.
      - `TestRework_R3_AC1_PiPerResponseNativeCosts`: pi spending `0.25` on `X` first `implementation`, `0.05` on `X` code-review `fixes`, and `0.20` on `Y` `implementation` -> `X` `first pass 0.25`, `X` `fixes (code review) 0.05`, `X` total `0.30`, `Y` `first pass 0.20`, `Y` total `0.20`.
      - `TestRework_R3_AC2_ClaudeMixedSessionNoFabricatedPrices`: paired with `R3.AC1`, closed Claude `1.25` across `X` & `Y` (both `first pass`) -> `(mixed) 1.25` in `## By item`, `first pass` in `## By category`, `X 0.30`, `Y 0.20`, `Total 1.75`; second fixture spanning `X` `first pass` and `Y` `fixes (code review)` -> `(mixed) 1.25` in both tables; asserts every Claude `AttributedResponse.Cost == nil`.
      - `TestRework_R3_AC3_ClaudeSingleItemMultiCategoryMixed`: closed Claude `1.00` on `X` across `implementation` and `fixes` -> `X` `Mixed 1.00`, `X` `Known cost (est.) 1.00`, `X` `First pass` & `Fixes (code review)` `0.00`, `(mixed) 1.00` in `## By category`.
      - `TestRework_R3_AC4_UnknownCostsDistinctAndZeroResponseExcluded`: open Claude without `cost-state` during `X`'s `fixes` alone (`?`, never `0.00`) and paired with pi `0.05` (`0.05 +`, `1` unknown); closed Claude started before `--since` (`?`, increments `started before --since`); zero-cost pi (`0.00`, `0` unknown); zero-response session excluded from all rows and coverage.
      - `TestRework_R3_AC5_AbsentEmptyUnreadableEventsNoGuessing`: absent, empty, and unreadable (`board/events.jsonl/` dir + non-root `0o000`) `board/events.jsonl` on sessions with `Item X:` prompts and `wt/repo/core/a.go` paths -> all work under `(round)` with zero `fixes`/`follow-up review`, exact totals and coverage, and factual `Note:`.
      - `TestRework_R3_AC6_AbsentUnreadableTeamTSV`: absent and unreadable (`team.tsv/` dir + non-root `0o000`) `team.tsv` with valid `board/events.jsonl` -> accurate `fixes (round 0)`, `fixes (code review)`, and `follow-up review` classification with zero spurious `team.tsv` note.
      - `TestRework_R4_AC1_ByCategoryLayoutAndReconciliation`: round 0 fix, code-review fix, clean delta, unclassified, round, and mixed Claude session -> exact 9-column header, fixed workflow row order + non-empty special rows + `Total` matching sums and `costs.Read`/`costs.BuildBreakdown`.
      - `TestRework_R4_AC2_ByItemLayoutSortingAndReconciliation`: multi-item fixture (`X` `0.25` + `0.05` = `0.30` never `0.35`, `Y`, `Z`, cost/output/label tie-break, unknown-only item after `0.00`, `(round)`, `(mixed)`) -> exact 10-column header, horizontal sums == row `Known cost (est.)`, vertical sums == `Total` == `## By category`, and row order, `Known cost (est.)`, and `Unknown sessions` match `costs.BuildBreakdown(input, []costs.Dimension{costs.DimItem})` verbatim.
      - `TestRework_R4_AC3_TokenUnitsAndCostCellFormatting`: `1,000,000` (`1.00M` / `millions`) vs `999,999` (`1000.0K` / `thousands`) output token threshold, plus `%.2f`, `%.2f +`, and `?` cost cells.
      - `TestRework_R4_AC4_CoverageMissingCostNoteAndFooter`: 1 open Claude + 1 pre-`--since` Claude prints exact `Coverage:`, `+ 2 session(s) are not in the cost: ...`, and `Tokens in ...` footer; fully costed run omits `+ ...` paragraph while keeping `Coverage:` and footer.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R1_AC1_", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R1_AC1_"
      covers: ["R1.AC1", "C3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R1_AC4_Report", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R1_AC4_Report"
      covers: ["R1.AC4", "NFR3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R1_AC5_Report", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R1_AC5_Report"
      covers: ["R1.AC5"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R3_AC1_", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R3_AC1_"
      covers: ["R3.AC1", "NFR4"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R3_AC2_", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R3_AC2_"
      covers: ["R3.AC2", "NFR4"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R3_AC3_", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R3_AC3_"
      covers: ["R3.AC3", "NFR4"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R3_AC4_", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R3_AC4_"
      covers: ["R3.AC4", "NFR4"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R3_AC5_", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R3_AC5_"
      covers: ["R3.AC5", "NFR3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R3_AC6_", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R3_AC6_"
      covers: ["R3.AC6", "NFR3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R4_AC1_", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R4_AC1_"
      covers: ["R4.AC1", "NFR4"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R4_AC2_", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R4_AC2_"
      covers: ["R4.AC2", "NFR4"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R4_AC3_", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R4_AC3_"
      covers: ["R4.AC3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R4_AC4_", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R4_AC4_"
      covers: ["R4.AC4"]

- [x] 3. Wire self-registering `factory rework` CLI command and CLI/subprocess proofs (`internal/cli/rework.go`, `internal/cli/rework_test.go`)
  - Requirements: `R1.AC2`, `R1.AC3`, `R1.AC5`, `R1.AC6`, `R5.AC1`, `R5.AC2`, `R5.AC3`, `R5.AC4`, `R5.AC5`, `NFR1`, `NFR2`, `NFR3`, `C2`, `C3`, `C4`, `C6`
  - Design: Architecture ("Package layout", "Data flow", "CLI registration and flags"), Options Considered (1), Verification Plan, Testability Matrix (`R1.AC2`, `R1.AC3`, `R1.AC5`, `R1.AC6`, `R5.AC1`–`R5.AC5`)
  - Notes: Create `internal/cli/rework.go` self-registering one command in `init()` via `register(...)` without editing any other CLI registration file (`C6`):
    - `Path: []string{"rework"}`, `Order: 0` (leaving all 43 0.6.0 command help outputs untouched), `Roles: []string{anyone}`, `Example: "factory rework"`, `Args: [2]int{0, 0}`, `Usage: "rework [--since \"YYYY-MM-DD HH:MM\"] [--cwd <dir>] [--pi-sessions <dir>] [--claude-projects <dir>] [--factory <folder>]"`, `Help: "Print round work split into first pass, review fixes, and follow-up review as Markdown."`.
    - Register string flags `--since`, `--cwd`, `--pi-sessions`, `--claude-projects` (inheriting `--factory` from `cli.Main`). Reuse `c.given(name)`, `c.option(name)`, and `c.zone()` (`Env.Zone` else `view.MachineZone()` from `internal/view/zone.go`). Never call `c.caller`, `c.Env.Herdr`, `c.Env.Walden`, `c.log`, or `round.Open`.
    - Validate `--since` via `costs.ParseSince(c.option("since"), zone)` returning `Wrong("%v", err)` on invalid or empty value; reject explicitly empty `--cwd`, `--pi-sessions`, or `--claude-projects` with `Wrong("--%s must not be empty", name)`; set `targetDir := c.Factory` (overridden by `--cwd` when given); call `rework.Read(costs.Options{...})` returning `Refuse("factory rework: %v", err)` on error (exit 1, empty stdout, searched folders on stderr for `*costs.ErrNoSessions`); render with `rework.Format(c.Env.Stdout, rep)` (exit 0, empty stderr).
    - Add `internal/cli/rework_test.go` (clearing ambient `CLAUDE_CONFIG_DIR`/`OTEL_*`/`FACTORY_OTEL_CAPTURE`/proxy vars, setting scratch `HOME` with `t.Setenv`, zero `time.Sleep`, any real duration constant marked `// clock-bound`):
      - `TestRework_R1_AC2_ReadOnlyOfflineAndCursorImmutable`: runs `cli.Main("rework")` with `OTEL_EXPORTER_OTLP_ENDPOINT` pointing to `telemetrytest.NewCollector(t)`, `&herdrtest.Fake{}`, and pre-existing `state/telemetry/cursors.json` (plus a second run with `state/telemetry/` absent), snapshotting bytes and mtimes recursively across the factory folder, `board/events.jsonl`, `cursors.json`, and all session files, asserting byte/mtime identity, absent `state/telemetry/` stays absent, 0 HTTP requests, and 0 Herdr calls.
      - `TestRework_R1_AC3_NoIncludedSessionsRefusal`: empty session folders, session files with zero assistant responses, and `--since` after every response each exit 1 with empty stdout and stderr naming `no session with a response` (`since then` when `--since` given, and absent when omitted) plus searched pi and Claude folders.
      - `TestRework_R1_AC5_CLIMachineZoneAndTZ`: Part 1 compiles `../../cmd/factory` into `t.TempDir()` and runs fresh subprocesses via `exec.Command` (`Env.Zone == nil`, matching `internal/cli/costs_test.go#TestCosts_R4_AC7_MachineZoneAndTZIndependence`) with `TZ=UTC` vs `TZ=Asia/Tokyo` (without `--since` and with `--since` formatted in `view.MachineZone()`), asserting both `TZ` runs are byte-identical and match the hand-worked expected output for `view.MachineZone()` (proving `runRework` uses `c.zone()`/`view.MachineZone()` rather than Go's `time.Local` `sync.Once`); Part 2 runs in-process `cli.Main` with injected `Env.Zone` `Europe/Rome` (winter UTC+1) vs `UTC` confirming `--since` shifts by +1h and `fixes` opened before `--since` still classifies post-`--since` responses as `fixes (code review)`.
      - `TestRework_R1_AC6_InvalidSinceExits2`: `--since yesterday`, `--since 2026-12-13`, `--since "2026-02-30 10:00"`, and `--since ""` each exit 2 with empty stdout and stderr naming `--since`, `YYYY-MM-DD HH:MM`, and `usage: factory rework`.
      - `TestRework_R5_AC1_FactoryFlagOverridesBinaryParent`: `cli.Main("rework", "--factory", otherDir)` from a different `Exe` and working directory without `--cwd` reads sessions and `board/events.jsonl` for `otherDir`.
      - `TestRework_R5_AC2_HelpFlagsWithoutReadingDisk`: `rework --help` and `rework -h` pointing at non-existent factory and session paths exit 0 with empty stderr and stdout starting with `usage: factory rework` listing `--since`, `--cwd`, `--pi-sessions`, `--claude-projects`, and `--factory`.
      - `TestRework_R5_AC3_WrongCallsExit2`: `--json`, `--since` (missing value), `--cwd ""`, `--pi-sessions ""`, `--claude-projects ""`, and `extra` each exit 2 with empty stdout and stderr naming the problem and `usage: factory rework`.
      - `TestRework_R5_AC4_RegistrationAndRoleHelp`: `factory --help` and `factory help <role>` for all 6 roles (`orchestrator`, `spec`, `implementer`, `reviewer`, `tester`, `assistant`) list `rework` with an example accepted by `--help`, alongside `TestCommandRegistration_060Contract`, `TestCommands_R11_AC4_HelpWithExamples`, and `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun`.
      - `TestRework_R5_AC5_AnyoneAccessNoHerdrCalls`: sets `HERDR_PANE_ID` via `t.Setenv("HERDR_PANE_ID", ...)` to a registered agent pane, to foreign pane `w9:p9`, and unsets it via `os.Unsetenv("HERDR_PANE_ID")` (restoring via `t.Setenv`), with `&herdrtest.Fake{}`, asserting exit 0, identical stdout across all 3 callers, and 0 Herdr calls.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R1_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestRework_R1_AC2_"
      covers: ["R1.AC2", "NFR2"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R1_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestRework_R1_AC3_"
      covers: ["R1.AC3", "NFR3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R1_AC5_CLI", "./internal/cli"]
      expect_output: "--- PASS: TestRework_R1_AC5_CLI"
      timeout: 2m
      covers: ["R1.AC5"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R1_AC6_", "./internal/cli"]
      expect_output: "--- PASS: TestRework_R1_AC6_"
      covers: ["R1.AC6"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R5_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestRework_R5_AC1_"
      covers: ["R5.AC1"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R5_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestRework_R5_AC2_"
      covers: ["R5.AC2", "NFR2"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R5_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestRework_R5_AC3_"
      covers: ["R5.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^(TestRework_R5_AC4_.*|TestCommandRegistration_060Contract|TestCommands_R11_AC4_HelpWithExamples|TestCommands_R11_AC5_OnlyWhatTheRoleMayRun)$", "./internal/cli"]
      expect_output: "--- PASS: TestRework_R5_AC4_"
      covers: ["R5.AC4", "C6"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R5_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestRework_R5_AC5_"
      covers: ["R5.AC5", "NFR2"]

- [x] 4. Prove end-to-end offline CLI reconciliation via `verify-factory.sh` and repository gates (`internal/cli/rework_test.go`)
  - Requirements: `R4.AC1`, `R4.AC2`, `NFR1`, `NFR2`, `NFR3`, `NFR4`, `C1`, `C2`, `C4`, `C5`, `C6`
  - Design: Verification Plan (`TestRework_E2E_VerifyFactory` Steps 1–5), Testability Matrix (`R4.AC1`, `R4.AC2`), Requirement Coverage
  - Notes: Add `TestRework_E2E_VerifyFactory` in `internal/cli/rework_test.go` driving the real compiled worktree binary offline through `.agents/skills/verify-factory/scripts/verify-factory.sh` (`launch`, `doctor`, `exec`, `cleanup`) with zero `time.Sleep` and any real duration constant marked `// clock-bound`:
    1. Pre-create fresh sibling `<scratch>` and `<evidence>` directories under `t.TempDir()`. Run `.agents/skills/verify-factory/scripts/verify-factory.sh launch --worktree <repoRoot> --scratch <scratch> --prefix vfr10` preserving host `GOCACHE`/`GOPATH` (clearing ambient `OTEL_*`/`FACTORY_OTEL_CAPTURE`/`HTTP_PROXY`/`HTTPS_PROXY`/`ALL_PROXY`) and `verify-factory.sh doctor --scratch <scratch>` asserting exit `0` and `doctor=OK`.
    2. Seed valid synthetic `board/events.jsonl` directly in `<scratch>/round/board/events.jsonl` using the launched prefix's exact `team.tsv` agent names (`vfr10-implementer`, `vfr10-reviewer`, `vfr10-spec`, `vfr10-orchestrator`, without running `agents up`, verified with `verify-factory.sh exec --scratch <scratch> -- bin/factory log verify` exit `0`) covering:
       - Item `X`: `implementation` (`vfr10-implementer`) -> `step.done` -> `review` round 1 (`vfr10-reviewer`, finding `1.1`) -> `fixes` (`vfr10-implementer`, phase collapses to `implementation` in `internal/board/apply.go`) -> `step.done`;
       - Item `Y`: `implementation` (`vfr10-implementer`) -> `step.done` -> `review` round 1 (`vfr10-reviewer`, clean) -> clean `delta` (`vfr10-reviewer`, round 2 `delta: true`, 0 findings, no preceding `fixes`);
       - Item `Z`: `design` (`vfr10-spec`) -> `step.done` -> `round0` (`vfr10-reviewer`, round 0 finding `0.1`) -> `fixes` (`vfr10-spec`, phase collapses to `spec` in `internal/board/apply.go`) -> `step.done` -> follow-up `round0` (`vfr10-reviewer`, closing `0.1`).
       Seed a pre-existing `<scratch>/round/state/telemetry/cursors.json` and snapshot bytes and mtimes across `<scratch>/round`, `board/events.jsonl`, `state/telemetry/cursors.json`, and all synthetic session files.
    3. Place synthetic sessions under `<scratch>/home/.pi/agent/sessions/<pi-encoded-round>/` and `<scratch>/claude/projects/<claude-encoded-round>/`:
       - pi (`vfr10-implementer`): `0.25` on `X` first `implementation`, `0.05` on `X` `fixes` (code review), `0.16` on `Y` `implementation`;
       - pi (`vfr10-reviewer`): `0.04` on `Y` clean `delta`, `0.02` on `Z` follow-up `round0`;
       - pi (`vfr10-spec`): `0.10` on `Z` `design`, `0.03` on `Z` `fixes` (round 0);
       - pi (`vfr10-orchestrator`): `0.04` with no item attribution chronologically before any `Item Z:` prompt (or in a separate session file) during `X`'s `fixes` window (pure round -> `(round)`, zero added to `X`), plus `0.01` attributed to `Z` during `Z`'s `fixes` window (wrong holder -> `(unclassified)`, placed after the pure-round response or in a separate session file because prompt-based item attribution is sticky across later responses in one session file);
       - closed mixed Claude Code session (`vfr10-implementer`): `1.25` across `X` (`implementation`) and `Y` (`implementation`).
    4. Run offline `verify-factory.sh exec --scratch <scratch> -- bin/factory rework`, `bin/factory costs --by item`, and `bin/factory costs` (telemetry scrubbed/disabled, `HOME=<scratch>/home`, `CLAUDE_CONFIG_DIR=<scratch>/claude`), saving stdout/stderr to `<evidence>`. Assert exit `0`, empty stderr, and exact reconciliation:
       - `## By item`: `X` (`First pass 0.25`, `Fixes (code review) 0.05`, `Known cost (est.) 0.30` — never `0.35`), `Y` (`First pass 0.20`, `Fixes 0.00`, `Follow-up review 0.00`, `Known cost (est.) 0.20`), `Z` (`First pass 0.10`, `Fixes (round 0) 0.03`, `Follow-up review 0.02`, `Unclassified 0.01`, `Known cost (est.) 0.16`), `(round)` (`Round 0.04`, `Known cost (est.) 0.04`), `(mixed)` (`First pass 1.25`, `Known cost (est.) 1.25`), `Total` (`1.95`);
       - `## By category`: `first pass 1.80`, `fixes (round 0) 0.03`, `fixes (code review) 0.05`, `follow-up review 0.02`, `(round) 0.04`, `(unclassified) 0.01`, `Total 1.95`;
       - Every item row's `Known cost (est.)` and `Unknown sessions` match `bin/factory costs --by item` verbatim, and `Total` matches `bin/factory costs` verbatim;
       - `state/telemetry/cursors.json`, `board/events.jsonl`, and all session files are byte- and mtime-identical, and `<scratch>/fake-herdr/calls.log` records zero Herdr calls from `rework`.
    5. Run `verify-factory.sh cleanup --scratch <scratch> --evidence <evidence>` and assert exit `0`, `<scratch>` is removed, zero processes survive, and `<evidence>` files are preserved.
    Verify `internal/rework` under `-race`, clean `gofmt -l`, `go vet`, macOS cross-build (`GOOS=darwin go build -o /dev/null ./cmd/factory`), stdlib-only `go.mod` (zero `require`), zero `time.Sleep` in `internal/rework` and `internal/cli/rework*.go`, and `bash tests/lint.sh`. Leave `internal/costs/*`, `internal/cli/costs*.go`, `internal/telemetry/*`, `internal/tools/*`, `internal/board/*`, `internal/round/*`, docs, roles, templates, and `CHANGELOG.md` untouched (`C6`). Full `tests/run.sh` runs once at integration on the merged tree (`C5`).
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_E2E_VerifyFactory$", "./internal/cli"]
      expect_output: "--- PASS: TestRework_E2E_VerifyFactory"
      timeout: 5m
      covers: ["R4.AC1", "R4.AC2", "NFR2", "NFR4", "C1", "C4"]
    - command: ["sh", "-c", "test -f internal/rework/history.go && test -f internal/rework/history_test.go && test -f internal/rework/report.go && test -f internal/rework/report_test.go && go test -race -count=1 -v ./internal/rework/..."]
      expect_output: "--- PASS: TestRework_R4_AC4_"
      covers: ["NFR1", "NFR3", "NFR4"]
    - command: ["sh", "-c", "test -f internal/rework/history.go && test -f internal/rework/history_test.go && test -f internal/rework/report.go && test -f internal/rework/report_test.go && test -f internal/cli/rework.go && test -f internal/cli/rework_test.go && out=$(gofmt -l internal/rework internal/cli/rework.go internal/cli/rework_test.go) && test -z \"$out\" && go vet ./internal/rework/... ./internal/cli/... ./cmd/factory && GOOS=darwin go build -o /dev/null ./cmd/factory && { grep -qE '^[[:space:]]*require([[:space:]]|\\()' go.mod; rc=$?; test \"$rc\" -eq 1; } && { grep -rn 'time\\.Sleep' internal/rework internal/cli/rework*.go; rc=$?; test \"$rc\" -eq 1; } && bash tests/lint.sh"]
      expect_output: ", 0 failed"
      covers: ["NFR1", "C2", "C5", "C6"]

- [x] 5. Wire signed rounding-difference notes into `rework.Format` and add unit tests (`internal/rework/report.go`, `internal/rework/report_test.go`) (revision `rework-rounding`)
  - Requirements: `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC5`, `R4.AC6`, `R4.AC7`, `R4.AC8`, `R4.AC9`, `R4.AC10`, `NFR1`, `NFR2`, `NFR4`, `C1`, `C6`
  - Design: Architecture ("Revision `rework-rounding` (2026-12-14): outside-the-table signed rounding notes"), Options Considered (6, 7), Failure Modes And Tradeoffs, Verification Plan, Testability Matrix (`R4.AC1`–`R4.AC3`, `R4.AC5`–`R4.AC10`), Shared files
  - Notes: Prerequisite: merge C's completed implementation (`internal/costs/rounding.go`) into this worktree via `git merge --no-ff`. Leave `internal/costs/*`, `internal/cli/costs*.go`, `internal/rework/history.go`, `rework.Read`, `rework.Build`, and `internal/cli/rework.go` completely untouched (`C6`). In `internal/rework/report.go#Format`:
    - For `## By category`, collect each formatted row slice `categoryRowCells(row, formatTokens)` into `catRenderedRows` and compute `catTotalCells := categoryRowCells(catTot, formatTokens)`; immediately after writing the `Total` row, call:
      `_, catColDiffs := costs.TableRoundingDiffs(catHead, catRenderedRows, catTotalCells, nil, -1, []int{3, 4, 5, 6, 8})`
      and when `note := costs.FormatRoundingNote("## By category", nil, catColDiffs); note != ""`, append `\n` + `note` + `\n`.
    - For `## By item`, collect each formatted row slice `itemRowCells(row)` into `itemRenderedRows` and compute `itemTotalCells := itemRowCells(itemTot)`; immediately after writing the `Total` row, call:
      `itemRowDiffs, itemColDiffs := costs.TableRoundingDiffs(itemHead, itemRenderedRows, itemTotalCells, []int{1, 2, 3, 4, 5, 6, 7}, 9, []int{1, 2, 3, 4, 5, 6, 7, 9})`
      (preserving the exact literals `[]int{3, 4, 5, 6, 8}`, `[]int{1, 2, 3, 4, 5, 6, 7},`, and `[]int{1, 2, 3, 4, 5, 6, 7, 9},` for Task 7 proof sensitivity) and when `note := costs.FormatRoundingNote("## By item", itemRowDiffs, itemColDiffs); note != ""`, append `\n` + `note` + `\n`.
    - Add six focused unit tests in `internal/rework/report_test.go` (`t.Parallel()`, zero `time.Sleep`, `// clock-bound` on any `time.(Second|Minute|Hour)` literal; avoid printing expected failure-diagnostic phrases in passing logs):
      - `TestRework_R4_AC5_ByCategoryVerticalRoundingNotes`: two pi responses of `0.014` (and second run `0.016`) on `X` across `first pass` and `fixes (code review)` with rounding token counts across all four token columns (`output: 499940` -> `+0.1K`, `cacheWrite: 140` -> `+0.1K`, `cacheRead: 160` -> `-0.1K`, `input: 140` -> `+0.1K`, `cost: 0.014` -> `+0.01` / `-0.01` on `0.016`) -> verifies `## By category` prints an outside-the-table note (not starting with `Note:`) naming all five rounded columns (`Output +0.1K, Cache written +0.1K, Cache read -0.1K, Input +0.1K, Known cost (est.) +0.01`), zero rounding rows inside the table, and unchanged `Total` cells (failing with a diagnostic naming `Known cost (est.)` if the cost column is dropped).
      - `TestRework_R4_AC6_ByItemHorizontalRoundingNotes`: (a) real `Build` fixtures for item `X` (`0.014 + 0.014 -> +0.01`, `0.016 + 0.016 -> -0.01`), item named `Round` (`0.014` `First pass` + `0.014` `Fixes (code review)` -> `rows Round +0.01, Total +0.01`, failing with a diagnostic naming `rows Round` if horizontal checks are omitted), and `(mixed)` spanning `First pass` + `Mixed` (`+0.01`), keeping `Known cost (est.)` unchanged (`0.03`, matching `costs.BuildBreakdown(..., DimItem)`); (b) direct synthetic `&Report{}` fixture exercising non-zero horizontal rounding across every one of the seven category columns `{1..7}` (including row `(round)`, which real `Build` only populates in column `Round`), so dropping any single column from `[]int{1, 2, 3, 4, 5, 6, 7}` fails the test.
      - `TestRework_R4_AC7_ByItemVerticalAndDualAxisRoundingNotes`: (a) real `Build` fixture with `0.014` on `X` & `Y` `First pass` (`columns First pass +0.01, Known cost (est.) +0.01`, and `0.016` -> `-0.01`); (b) `0.014` on `X` `First pass` + `0.014` on `Y` `Fixes (code review)` -> single note `row Total +0.01; column Known cost (est.) +0.01.`; (c) dual-axis collision with item ID `Round` (`0.014` `First pass` + `0.014` `Fixes (code review)`) + `Y` (`0.014` `First pass`) + pure `(round)` (`0.014`) -> exact single note `Rounding difference in ## By item (displayed total minus sum of displayed known values): rows Round +0.01, Total +0.01; columns First pass +0.01, Known cost (est.) +0.01.` reconciling every row's `Known cost (est.)` and `Unknown sessions` verbatim with `costs.BuildBreakdown(..., DimItem)`; (d) direct synthetic `&Report{}` fixture giving every one of the eight vertical cost columns (`First pass`, `Fixes (round 0)`, `Fixes (code review)`, `Follow-up review`, `Round`, `Unclassified`, `Mixed`, `Known cost (est.)`) a non-zero vertical difference, so dropping any single index from `[]int{1, 2, 3, 4, 5, 6, 7, 9}` fails the test.
      - `TestRework_R4_AC8_OmitZeroRoundingDifferences`: `0.25 + 0.05` exact sum and `0.00 + 0.00` all-zero print zero `Rounding difference` lines for either table; asymmetric fixture where only `## By category` (token diff, exact cost) or only one axis of `## By item` differs names only the affected table and affected rows/columns.
      - `TestRework_R4_AC9_UnknownPartialSpecialBucketsAndSince`: (a) unknown-only `?` run emits zero cost rounding notes on either table while still reconciling `## By category` token columns (`Output +0.1K`); (b) `--since` fixture with `X` having `0.01 +` (`0.014` + open Claude) in `First pass`, `0.01` (`0.014`) in `Fixes (code review)`, and `?` (closed Claude started before `--since`) in `Follow-up review` totaling `0.03 +` reports `+0.01` on `## By category` `Known cost (est.)` and `## By item` rows `X` & `Total` while keeping `?`, `+`, `Unknown sessions`, exact `Coverage:` split, and missing-cost paragraph intact; (c) `0.30 +` and `?` totaling `0.30 +` omits cost rounding note; (d) `(round)` `0.014` + `(mixed)` `0.014` totaling `0.03` (`+0.01`) AND `(round)` `0.014` + `(unclassified)` `0.014` (wrong-holder on `X`) + `(mixed)` `0.014` totaling `0.04` (`+0.01`) without moving cents; (e) synthetic zero-row `&Report{}` and all-`?` table emit zero spurious notes.
      - `TestRework_R4_AC10_KMBoundaryTokenRounding`: multi-category fixtures totaling `999,880` (`499.9K + 499.9K` vs `999.9K` -> `Output +0.1K`), `999,999` (`499.9K + 500.1K` vs `1000.0K` -> omitted), and `1,002,000` (`0.33M * 3` vs `1.00M` -> `Output +0.01M`).
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R4_AC5_ByCategoryVerticalRoundingNotes$", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R4_AC5_ByCategoryVerticalRoundingNotes"
      covers: ["R4.AC1", "R4.AC5", "NFR4"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R4_AC6_ByItemHorizontalRoundingNotes$", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R4_AC6_ByItemHorizontalRoundingNotes"
      covers: ["R4.AC2", "R4.AC6", "NFR4"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R4_AC7_ByItemVerticalAndDualAxisRoundingNotes$", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R4_AC7_ByItemVerticalAndDualAxisRoundingNotes"
      covers: ["R4.AC2", "R4.AC7", "NFR4"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R4_AC8_OmitZeroRoundingDifferences$", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R4_AC8_OmitZeroRoundingDifferences"
      covers: ["R4.AC8"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R4_AC9_UnknownPartialSpecialBucketsAndSince$", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R4_AC9_UnknownPartialSpecialBucketsAndSince"
      covers: ["R4.AC3", "R4.AC9", "NFR4"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R4_AC10_KMBoundaryTokenRounding$", "./internal/rework"]
      expect_output: "--- PASS: TestRework_R4_AC10_KMBoundaryTokenRounding"
      covers: ["R4.AC10"]
    - command: ["sh", "-c", "set -eu; [ -f internal/costs/rounding.go ] || { echo 'missing internal/costs/rounding.go (merge C first)'; exit 1; }; out=$(go test -race -count=1 -v ./internal/rework/... 2>&1) || { printf '%s\\n' \"$out\"; exit 1; }; printf '%s\\n' \"$out\" | grep -Fq -- '--- PASS: TestRework_R3_AC6_AbsentUnreadableTeamTSV' || { printf '%s\\n' \"$out\"; exit 1; }; printf '%s\\n' \"$out\" | grep -Fq -- '--- PASS: TestRework_R4_AC10_KMBoundaryTokenRounding' || { printf '%s\\n' \"$out\"; exit 1; }; echo 'internal/rework rounding regression: pass'"]
      expect_output: "internal/rework rounding regression: pass"
      covers: ["NFR1", "NFR2", "C1", "C6"]

- [x] 6. Prove rendered CLI rework rounding notes with an independent `math/big.Rat` decimal oracle, `costs --by item` reconciliation, read-only/offline guarantees, and tree hygiene (`internal/cli/rework_test.go`) (revision `rework-rounding`)
  - Requirements: `R4.AC5`, `R4.AC6`, `R4.AC7`, `R4.AC8`, `R4.AC9`, `R4.AC10`, `NFR1`, `NFR2`, `NFR4`, `C2`, `C4`, `C5`, `C6`
  - Design: Verification Plan, Testability Matrix (`R4.AC5`–`R4.AC10`), Shared files
  - Notes: Leave `internal/cli/rework.go`, `internal/costs/*`, and `internal/cli/costs*.go` untouched (`C6`). Add `TestRework_R4_AC5_CLIRoundingOracleAndReconciliation` (end-to-end built-binary CLI proof) in `internal/cli/rework_test.go` building `./cmd/factory` into `t.TempDir()`, clearing ambient `OTEL_*`/`CLAUDE_CONFIG_DIR`/proxy env (`NO_PROXY=127.0.0.1`), and verifying every rendered `bin/factory rework` stdout string with a standalone `math/big.Rat` decimal oracle defined inside `rework_test.go` (parsing `## By category` and `## By item` Markdown tables, `Total` rows, and outside-the-table `Rounding difference in ...` lines separating `row`/`rows` from `column`/`columns`, without calling any symbol in `internal/costs/rounding.go`; failing with a diagnostic naming `columns First pass` when vertical column diffs are missing on the dual-axis item-`Round` scenario). Exercise every required case on synthetic fixtures written under `t.TempDir()` (zero dependency on any prior round's files):
    - `0.014 + 0.014` (`+0.01` + all four token columns `Output +0.1K`, `Cache written +0.1K`, `Cache read -0.1K`, `Input +0.1K`) and `0.016 + 0.016` (`-0.01`) across `First pass` and `Fixes (code review)` on `X`;
    - Dual-axis item `Round` (`0.014` `First pass` + `0.014` `Fixes (code review)`) + `Y` (`0.014` `First pass`) + `(round)` (`0.014`) emitting exact single note `rows Round +0.01, Total +0.01; columns First pass +0.01, Known cost (est.) +0.01.`, plus `X` `First pass` `0.014` + `Y` `Fixes (code review)` `0.014` emitting `row Total +0.01; column Known cost (est.) +0.01.`;
    - Verbatim reconciliation of every item row's `Known cost (est.)` and `Unknown sessions` (and `Total`) between `bin/factory rework` and `bin/factory costs --by item` across the multi-item fixtures;
    - Exact sum `0.25 + 0.05` and all-zero `0.00 + 0.00` (zero rounding notes on either table);
    - Unknown-only `?` (zero cost rounding notes on either table, `## By category` token columns still reconciled), `--since` partial (`0.01 +` / `0.01` / `?` vs `0.03 +` -> `+0.01`, exact `Coverage:` split, missing-cost paragraph), `0.30 +` / `?` vs `0.30 +` (omitted), `(round)` `0.014` + `(unclassified)` `0.014` + `(mixed)` `0.014` vs `0.04` (`+0.01`);
    - K/M boundaries: `999,880` (`+0.1K`), `999,999` (omitted), `1,002,000` (`+0.01M`);
    - Strictly read-only and offline (`NFR2`): point `OTEL_EXPORTER_OTLP_ENDPOINT` at a loopback `telemetrytest.NewCollector(t)`, put a recording fake `herdr` on `PATH` (and `&herdrtest.Fake{}` for `cli.Main` checks), snapshot SHA-256 bytes and mtimes of all session files, `board/events.jsonl`, `team.tsv`, and pre-existing `state/telemetry/cursors.json` before and after `bin/factory rework`, asserting zero file/cursor mutations, zero HTTP requests, and zero Herdr calls.
    - Also invoke the independent `math/big.Rat` oracle on `reworkOut` in `TestRework_E2E_VerifyFactory` (asserting zero rounding notes on `reworkOut` while not assuming companion `costs --by item` has zero notes). Mark every non-waited `time.(Second|Minute|Hour)` literal with `// clock-bound`.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestRework_R4_AC5_CLIRoundingOracleAndReconciliation$", "./internal/cli"]
      expect_output: "--- PASS: TestRework_R4_AC5_CLIRoundingOracleAndReconciliation"
      covers: ["R4.AC5", "R4.AC6", "R4.AC7", "R4.AC8", "R4.AC9", "R4.AC10", "NFR2", "NFR4", "C4"]
      timeout: 5m
    - command: ["sh", "-c", "set -eu; [ -f internal/costs/rounding.go ] || { echo 'missing internal/costs/rounding.go (merge C first)'; exit 1; }; grep -Eq '^[[:space:]]*[^/*[:space:]].*costs\\.TableRoundingDiffs\\(' internal/rework/report.go || { echo 'report.go does not call costs.TableRoundingDiffs'; exit 1; }; cli_out=$(go test -race -count=1 -v -run '^(TestRework_E2E_VerifyFactory|TestRework_R1_AC5_CLIMachineZoneAndTZ|TestCommandRegistration_060Contract)$' ./internal/cli 2>&1) || { printf '%s\\n' \"$cli_out\"; exit 1; }; printf '%s\\n' \"$cli_out\" | grep -Fq -- '--- PASS: TestRework_E2E_VerifyFactory' || { printf '%s\\n' \"$cli_out\"; exit 1; }; printf '%s\\n' \"$cli_out\" | grep -Fq -- '--- PASS: TestRework_R1_AC5_CLIMachineZoneAndTZ' || { printf '%s\\n' \"$cli_out\"; exit 1; }; printf '%s\\n' \"$cli_out\" | grep -Fq -- '--- PASS: TestCommandRegistration_060Contract' || { printf '%s\\n' \"$cli_out\"; exit 1; }; costs_out=$(go test -race -count=1 -v ./internal/costs 2>&1) || { printf '%s\\n' \"$costs_out\"; exit 1; }; printf '%s\\n' \"$costs_out\" | grep -Fq -- '--- PASS: TestCosts_' || { printf '%s\\n' \"$costs_out\"; exit 1; }; out=$(gofmt -l .); [ -z \"$out\" ] || { printf '%s\\n' \"$out\"; exit 1; }; go vet ./internal/rework/... ./internal/costs/... ./internal/cli/... ./cmd/factory; GOOS=darwin go build -o /dev/null ./cmd/factory; [ -f go.mod ] || { echo 'missing go.mod'; exit 1; }; if grep -qE '^[[:space:]]*require([[:space:]]|\\()' go.mod; then echo 'go.mod has require'; exit 1; fi; set +e; sleeps=$(grep -rn 'time\\.Sleep' internal/rework internal/cli/rework*.go); src=$?; set -e; [ \"$src\" -le 1 ] || exit 2; [ -z \"$sleeps\" ] || { echo 'time.Sleep found'; printf '%s\\n' \"$sleeps\"; exit 1; }; set +e; hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' internal/rework internal/cli/rework_test.go); rc=$?; set -e; [ \"$rc\" -le 1 ] || exit 2; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$' || true); [ -z \"$bad\" ] || { printf '%s\\n' \"$bad\"; exit 1; }; bash tests/lint.sh"]
      expect_output: ", 0 failed"
      covers: ["NFR1", "C2", "C5", "C6"]
      timeout: 5m

- [x] 7. Verify proof sensitivity of `## By category` and dual-axis `## By item` rounding tests in a disposable copy (revision `rework-rounding`)
  - Requirements: `R4.AC5`, `R4.AC6`, `R4.AC7`, `NFR4`
  - Design: Verification Plan, Testability Matrix (`R4.AC5`–`R4.AC7`)
  - Notes: Portable read-only negative-control check before the first code review: copies `go.mod`, `skill.go`, `SKILL.md`, `cmd`, and `internal` into a temporary directory outside the worktree (leaving the worktree byte-identical), runs with `GOWORK=off`, confirms baseline `--- PASS: <Test>` and that baseline output does not already contain the expected diagnostic string for each named test, and applies three single-literal UTF-8 mutations to `internal/rework/report.go` verifying each named test fails at its expected behavioral assertion: (1) `[]int{3, 4, 5, 6, 8}` -> `[]int{3, 4, 5, 6}` fails `TestRework_R4_AC5_ByCategoryVerticalRoundingNotes` (`## By category` cost column dropped, diagnostic mentions `Known cost (est.)`); (2) `[]int{1, 2, 3, 4, 5, 6, 7},` -> `nil,` fails `TestRework_R4_AC6_ByItemHorizontalRoundingNotes` (`## By item` horizontal axis dropped, diagnostic mentions `rows Round`); (3) `[]int{1, 2, 3, 4, 5, 6, 7, 9},` -> `nil,` fails `TestRework_R4_AC5_CLIRoundingOracleAndReconciliation` (`## By item` vertical axis dropped, diagnostic mentions `columns First pass`).
  - Verification:
    - command: ["sh", "-c", "set -eu; [ -f internal/costs/rounding.go ] || { echo 'missing internal/costs/rounding.go (merge C first)'; exit 1; }; grep -Fq '[]int{3, 4, 5, 6, 8}' internal/rework/report.go || { echo 'missing By category rounding column list'; exit 1; }; grep -Fq '[]int{1, 2, 3, 4, 5, 6, 7},' internal/rework/report.go || { echo 'missing By item row check column list'; exit 1; }; grep -Fq '[]int{1, 2, 3, 4, 5, 6, 7, 9},' internal/rework/report.go || { echo 'missing By item col check column list'; exit 1; }; tmp=$(mktemp -d); trap 'rm -rf \"$tmp\"' EXIT; cp -R go.mod skill.go SKILL.md cmd internal \"$tmp/\"; run_mut() { pkg=\"$1\"; tst=\"$2\"; file=\"$3\"; orig=\"$4\"; mut=\"$5\"; want=\"$6\"; base=$(cd \"$tmp\" && GOWORK=off go test -count=1 -v -run \"^${tst}$\" \"$pkg\" 2>&1) || { echo \"baseline failed: $tst\"; printf '%s\\n' \"$base\"; exit 1; }; printf '%s\\n' \"$base\" | grep -Fq -- \"--- PASS: $tst\" || { echo \"baseline did not run $tst\"; exit 1; }; if printf '%s\\n' \"$base\" | grep -Fq -- \"$want\"; then echo \"baseline already contains diagnostic $want: $tst\"; printf '%s\\n' \"$base\"; exit 1; fi; python3 -c 'import pathlib, sys; p = pathlib.Path(sys.argv[1]); s = p.read_text(encoding=\"utf-8\"); assert s.count(sys.argv[2]) == 1, f\"expected 1 match for {sys.argv[2]!r} in {p}\"; p.write_text(s.replace(sys.argv[2], sys.argv[3], 1), encoding=\"utf-8\")' \"$tmp/$file\" \"$orig\" \"$mut\"; set +e; out=$(cd \"$tmp\" && GOWORK=off go test -count=1 -v -run \"^${tst}$\" \"$pkg\" 2>&1); mrc=$?; set -e; [ \"$mrc\" -ne 0 ] || { echo \"mutation survived: $tst\"; exit 1; }; printf '%s\\n' \"$out\" | grep -Fq -- \"--- FAIL: $tst\" || { echo \"did not reach FAIL in $tst:\"; printf '%s\\n' \"$out\"; exit 1; }; printf '%s\\n' \"$out\" | grep -Fq -- \"$want\" || { echo \"missing expected diagnostic $want in $tst:\"; printf '%s\\n' \"$out\"; exit 1; }; cp \"$file\" \"$tmp/$file\"; }; run_mut ./internal/rework TestRework_R4_AC5_ByCategoryVerticalRoundingNotes internal/rework/report.go '[]int{3, 4, 5, 6, 8}' '[]int{3, 4, 5, 6}' 'Known cost (est.)'; run_mut ./internal/rework TestRework_R4_AC6_ByItemHorizontalRoundingNotes internal/rework/report.go '[]int{1, 2, 3, 4, 5, 6, 7},' 'nil,' 'rows Round'; run_mut ./internal/cli TestRework_R4_AC5_CLIRoundingOracleAndReconciliation internal/rework/report.go '[]int{1, 2, 3, 4, 5, 6, 7, 9},' 'nil,' 'columns First pass'; echo 'proof sensitivity: 3/3 mutations caught'"]
      expect_output: "proof sensitivity: 3/3 mutations caught"
      covers: ["R4.AC5", "R4.AC6", "R4.AC7"]
      timeout: 5m
