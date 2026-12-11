---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-11T20:33:14Z
last_modified: 2026-12-11T21:05:55Z
approved_fingerprint: sha256:8bcff2c2471a85ce1e240002058540f9341b753c78b5cff475eff89946ccaa97
source_design_approved_at: 2026-12-11T19:49:14Z
source_design_fingerprint: sha256:afca7061edc3217dd5158068b89d77cc382b23dbc57a0d38f92197ec050cd51f
---

# Implementation Plan

Conventions for all tasks below:

- **Files and isolation.** Stage 4 (`go-script-event-hooks`, Option H1) edits ONLY `internal/closing/telemetry.go` (replacing `bin/telemetry.py --emit` for `round.closed` with in-process `spool.EmitLog`, keeping `--stop` and `--final` until item E), `internal/closing/r6_test.go`, `internal/cli/close_test.go`, and `tests/hooks.test.sh` (`c_R1_AC2`, pre-close check); and adds ONLY `internal/telemetry/commits/commits.go`, `internal/telemetry/commits/commits_test.go`, `internal/cli/telemetry_commits.go`, and `internal/cli/hooks_telemetry_test.go`. Zero files of `otel-core-and-exporter` (`internal/telemetry/*.go`, `internal/cli/telemetry.go`, `internal/telemetry/telemetrytest/*`), `internal/agents/telemetry.go`, `scripts/telemetry*.py`, `references/running.md`, or `CHANGELOG.md` are modified. Standard library only (`go.mod` has no `require`).
- **Test naming and non-vacuous proofs.** Every new Go test is named `TestHooks_R<n>_AC<m>_<ShortName>` (the trailing `_` distinguishes e.g. `R1_AC1_` from `R1_AC10_` and `R3_AC1_` from `R3_AC10_`), verified with `go test -count=1 -v -run '^TestHooks_R<n>_AC<m>_'` matching `--- PASS: TestHooks_R<n>_AC<m>_`. Expected values are independent literals, `git rev-parse HEAD` read by the test, independent SHA-256 `RoundID`/`TraceID` computations, and literal OTLP bucket bounds (`0.1..3600`), never computed by the code under test.
- **Post-integration isolation.** Every test in `internal/cli/hooks_telemetry_test.go` clears ambient `OTEL_*`/`FACTORY_OTEL_CAPTURE`/proxy variables (`NO_PROXY=127.0.0.1`), isolates `HOME` and `CLAUDE_CONFIG_DIR` to `t.TempDir()`, sets `FACTORY_NOTIFY_SILENT=1` (or injects fake notifiers/Herdr/Walden), and filters collector assertions to the hooked record and metric names (`lock.run`, `lock.incident`, `walden.approve`, `delivery.preflight`, `operator.notify`, `agent.lifecycle`, `round.closed`, `factory.lock.*`) so post-integration runs with `lifecycle` (`Order=10`) and `sessions` (`Order=20`) blank-imported into `internal/cli/` remain isolated.
- **Zero sleeps and clock bounds.** New tests never call `time.Sleep`: lock timing tests (`R3.AC5`, `R3.AC6`, `R10.AC4`) drive `internal/lock.Execute` with an injected `clocktest.Clock` (`lock.Options.Now`/`After`), commit timeout tests inject `Source.runGit`/`Source.gitTimeout`, and any `time.(Second|Minute|Hour)` constant in `internal/closing/*_test.go` or `internal/cli/close_test.go` carries `// clock-bound` (as required by `factory-close`).
- **Post-item-E survival.** Every `Verification:` command below is portable and survives item E's deletion of `scripts/telemetry*.py` and `tests/hooks.test.sh` (no proof runs `tests/hooks.test.sh` or `scripts/telemetry.py`). Tests that run `factory close` followed by `factory telemetry export` (`R9.AC1`, `R9.AC2`, `R2.AC1`, `R14.AC3`, `TestHooks_EndToEnd_Binary`) MUST NOT reset `collector` between `close` and `telemetry export`, and non-binary tests without `<scratch>/bin/factory` must tolerate `close`'s missing-exporter stderr warning so they stay green both before and after item E switches `internal/closing/telemetry.go` directly to `bin/factory telemetry export --final`. Before closing `implementation`, the implementer also runs `bash tests/hooks.test.sh` to confirm the legacy Bash suite stays green with the updated `c_R1_AC2` check while Python remains; full `tests/run.sh` runs once at integration.
- **Shared files and dependency.** `otel-core-and-exporter` (`internal/telemetry` + `telemetrytest.Collector`) is merged into this worktree before implementation; re-merge X if X changes in code review before closing implementation.

- [x] 1. Emit `round.closed` in-process via `spool.EmitLog` in `internal/closing/telemetry.go` and add `R9` collector-export proofs
  - Requirements: `R9.AC1`, `R9.AC2`, `R9.AC3`, `R9.AC4`, `R9.AC5`, `R9.AC6`, `R9.AC7`, `R9.AC8`, `NFR3`, `NFR4`, `C2`, `C7`
  - Design: Architecture ("Decision on the spool", "Component 1: In-process `round.closed` in `internal/closing/telemetry.go`"), Failure Modes And Tradeoffs, Verification Plan, Testability Matrix (`R9.AC1`–`R9.AC8`)
  - Notes: In `internal/closing/telemetry.go#closeTelemetry`, replace the `exec.Command(program, "--emit", "log", "round.closed", ...)` block with an in-process `spool.EmitLog(f.Dir, spool.Log{EventName: "round.closed", Time: nowFn(), Body: "round closed", Severity: "INFO", Attrs: map[string]any{"close.worktrees.needed": res.Needed, "close.worktrees.unneeded": res.Unneeded, "close.worktrees.removed": res.Removed}}, opts.Stderr)` call (keeping `bin/telemetry.py --stop` and `--final` until item E). Update `internal/closing/r6_test.go` (`TestClose_R6_AC1_EmitRoundClosedCounts`) and `internal/cli/close_test.go` (`TestClose_EndToEnd_Binary`) to assert zero `--emit` calls on the stand-in `bin/telemetry.py`, parse the appended `round.closed` JSON line(s) from `state/telemetry/events.jsonl` verifying exact `close.worktrees.{needed,unneeded,removed}` integer counts, `body == "round closed"`, `severity == "INFO"`, omitted `item`, and `--final` invocation (preserving `// clock-bound` on any `time.(Second|Minute|Hour)` constants per `factory-close`). Update `tests/hooks.test.sh` (`c_R1_AC2`) enabled `close` contrast to verify zero `--emit` calls, one `round.closed` spool record written directly in Go, and `--final` still called on `bin/telemetry.py` (checked manually with `bash tests/hooks.test.sh R1.AC2` before close; omitted from `Verification:` so proofs survive item E). Create `internal/cli/hooks_telemetry_test.go` with isolated scratch-factory helpers (`t.TempDir()`, `HOME`/`CLAUDE_CONFIG_DIR` isolated, `NO_PROXY=127.0.0.1`, `FACTORY_NOTIFY_SILENT=1`, hooked-name collector filter) and add: (a) `TestHooks_R9_AC1_CloseEmitsRoundClosedInProcess` (stand-in `bin/telemetry.py` records 0 `--emit`/`--now` calls, `factory telemetry export` delivers 1 `round.closed` log with `body == "round closed"`, round `traceId` from independent SHA-256, no `factory.item.id`, exact injected `Now` timestamp); (b) `TestHooks_R9_AC2_CloseWorktreeCounts` (1 needed, 2 unneeded, 0 removed -> collector receives `intValue` `"1"`, `"2"`, `"0"`); (c) `TestHooks_R9_AC3_CloseFailureNoRecord` (exit 1 no product, exit 2 `--bogus` -> 0 `round.closed` logs at collector); (d) `TestHooks_R9_AC5_CloseExportsPendingAndRoundClosed` (writes pending `lock.run` + `operator.notify` records, compiles `./cmd/factory` into `<scratch>/bin/factory`, installs stand-in `<scratch>/bin/telemetry.py` delegating `--final` to `<scratch>/bin/factory telemetry export --final` with zero `scripts/telemetry.py` dependency so it passes both before and after item E, runs `<scratch>/bin/factory close` with no daemon against `telemetrytest.Collector` answering 200, and asserts the collector already received both pending records and `round.closed` before `close` returned). Keep existing `internal/closing` guards for `R9.AC4`, `R9.AC6`, `R9.AC7`, and `R9.AC8` green.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R9_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R9_AC1_"
      covers: ["R9.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R9_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R9_AC2_"
      covers: ["R9.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R9_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R9_AC3_"
      covers: ["R9.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R9_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R9_AC5_"
      covers: ["R9.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC1_EmitRoundClosedCounts$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC1_EmitRoundClosedCounts"
      covers: ["R9.AC1", "R9.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC3_DaemonStopEnabledAndDisabled$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC3_DaemonStopEnabledAndDisabled"
      covers: ["R9.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC9_FinalExportFailuresIsolateStdoutAndExitZero$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC9_FinalExportFailuresIsolateStdoutAndExitZero"
      covers: ["R9.AC6", "R9.AC7", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC8_FinalExportBoundedKillsProcessGroup$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC8_FinalExportBoundedKillsProcessGroup"
      covers: ["R9.AC8", "NFR4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_EndToEnd_Binary$", "./internal/cli"]
      expect_output: "--- PASS: TestClose_EndToEnd_Binary"
      covers: ["R9.AC1", "R9.AC2"]
    - command: ["sh", "-c", "if grep -rnE -- '\"--emit\"|\"--now\"' internal/closing/telemetry.go; then exit 1; fi; echo 'no telemetry.py --emit in closing'"]
      expect_output: "no telemetry.py --emit in closing"
      covers: ["C2", "C7"]

- [x] 2. Implement git commit discovery subpackage (`internal/telemetry/commits`) and blank-import wiring (`internal/cli/telemetry_commits.go`)
  - Requirements: `R11.AC1`, `R11.AC2`, `R11.AC3`, `R11.AC4`, `R11.AC5`, `R11.AC6`, `R11.AC7`, `R11.AC8`, `R11.AC9`, `R11.AC10`, `R11.AC11`, `R11.AC12`, `R11.AC13`, `R12.AC1`, `R12.AC2`, `R12.AC3`, `R12.AC4`, `R14.AC2`, `NFR5`, `NFR6`, `NFR7`, `NFR8`, `C1`, `C8`, `C11`
  - Design: Architecture ("Component 2: Git commit discovery subpackage `internal/telemetry/commits`"), Options Considered (2, 3), Failure Modes And Tradeoffs, Verification Plan, Testability Matrix (`R11.AC1`–`R12.AC4`, `R14.AC2`)
  - Notes: Create `internal/telemetry/commits/commits.go` (stdlib only, importing `internal/telemetry` and `internal/round`) implementing `telemetry.Source` (`Name() = "commits"`, `Order() = 15`), registered via `telemetry.RegisterSource(NewSource())` in `init()`, with injectable `runGit` and `gitTimeout` (default `30 * time.Second`, `CommitLimit = 1000` on both `rev-list --first-parent --max-count=1000` and `log --max-count=1000`, matching 0.6.0 `COMMIT_LIMIT = 1000` and `GIT_SECONDS = 30`). Pin every design detail: (a) walk `<factory>/wt/<repo>/<name>` sorted, skipping `.` and `"_main"` at BOTH `<repo>` and `<name>` levels and non-directories, including `_integration`; (b) clean git env (`GIT_DIR`/`GIT_WORK_TREE`/`GIT_INDEX_FILE`/`GIT_COMMON_DIR`/`GIT_OBJECT_DIRECTORY` stripped, `GIT_OPTIONAL_LOCKS=0`), `Stdin = nil`, stderr discarded, `context.WithTimeout(ctx, gitTimeout)`; (c) `rev-parse --show-toplevel --symbolic-full-name HEAD` checking `evalSymlinks(top) == evalSymlinks(folder)`, stripping `refs/heads/` else empty branch (`R11.AC4`); (d) `0x1e` chunk split ONLY before `([0-9a-f]{40}|[0-9a-f]{64})\x1f`, non-empty ASCII-digit `%ct` bounded by `sec <= math.MaxUint64/1_000_000_000`, binary numstat `"-"` as 0 lines added/deleted (`R11.AC7`), skipping any failing/unparseable/timed-out worktree without failing export (`R11.AC13`); (e) two-pass first-parent worktree ownership (`ownOnly = true`, then `false`) in path order (`R11.AC9`); (f) item and single-holder attribution solely from `board/events.jsonl` via `(&round.Folder{Dir, RealDir}).ReadLog()` (never `board/STATUS.md`), deriving `wt/<repo>/<name>` via `filepath.Rel(pass.Config.RealFactory, evalSymlinks(wt.Top))` (rejecting outside-factory symlinks and `_`-prefixed names) and setting `agent.name` only when `it.Step != nil` has a single non-empty holder token (`R11.AC9`, `R11.AC10`, `R14.AC2`); (g) populate `Content["factory.git.subject"]` ONLY when `subject != ""` (omitting when empty); chunk logs by BOTH `telemetry.BatchRecords` (500) and `telemetry.BatchBytes` (4 MiB, UTF-8 `subject` weight capped at `telemetry.MaxText`, taking >= 1 record per chunk); load `commits.txt` filtering strictly to 40/64-char lowercase hex lines (returning `nil` with zero emissions on unreadable `commits.txt`); after 2xx logs call `pass.PostDerivedMetrics(ctx, chunk)`; after 2xx for both logs and metrics call `pass.SaveCursors()` (propagating error before writing `commits.txt`) then append chunk SHAs in one `O_APPEND` `Write` to `state/telemetry/commits.txt` (propagating `OpenFile`/`Write`/`Close` errors); preserve `Source` no-op invariant (zero requests and no `commits.txt` created when `wt/` absent or no new commits). Create `internal/cli/telemetry_commits.go` (`package cli; import _ "github.com/andrearaponi/walden-agentic-factory/internal/telemetry/commits"`), editing zero existing files in `internal/telemetry/` or `internal/cli/`. Add `TestHooks_CommitsCLIWiring` in `internal/cli/hooks_telemetry_test.go` running `cli.Main("telemetry", "export")` on a scratch factory with a new unpushed commit in `wt/repo/feat` and asserting `telemetrytest.Collector` receives `factory.git.commit` + `factory.code.*` (failing if `internal/cli/telemetry_commits.go` is missing or empty). Add `internal/telemetry/commits/commits_test.go` using isolated bare `origin` repos in `t.TempDir()` (`GIT_CONFIG_NOSYSTEM=1`, `GIT_CONFIG_GLOBAL=/dev/null`, explicit `GIT_COMMITTER_DATE`) through `telemetry.ExportPass` against `telemetrytest.Collector`: cover `R11.AC1`–`R11.AC13` (including branch differing from folder name `topic/renamed` vs detached `HEAD` in `R11.AC4`; single holder vs no open step vs multi-holder string vs `_integration` in `R11.AC10`; multi-line commit message with subject+body markers, empty subject omission, `0x1e` subject byte + next commit intact, and `references/running.md` first-line `full`-content check in `R11.AC11`; 2nd export, merge into `wt/repo/other`, full 503->200 retry, partial 200-logs/503-metrics retry, unreadable `commits.txt`, and `cursors.json.bad` survival in `R11.AC12`; broken `.git` + injected `gitTimeout` in `R11.AC13`), `R12.AC1`–`R12.AC4` (including exact units `{line}`/`{line}`/`{file}` and `startTimeUnixNano < timeUnixNano` in `R12.AC3`; non-overlapping multi-cycle series `a.timeUnixNano <= b.startTimeUnixNano < b.timeUnixNano` and 503->200 retry in `R12.AC4`), `R14.AC2`, `TestHooks_CommitsNoOpAndSymlinkGuard` (proving `Source` no-op, `Name() == "commits"`, `Order() == 15`, outside-factory symlink non-attribution, and `wt/_main/feat`, `wt/.hidden/feat`, `wt/repo/_main`, `wt/repo/.hidden` with unpushed commits emitting 0 logs), and `TestHooks_CommitsBatchAndEdgeGuards` (proving default `NewSource()` invokes wrapped `runGit` with `--max-count=1000` on BOTH `rev-list` and `log` and a `~30s` `ctx.Deadline()`; stub `runGit` splits 501 commits into 2 `/v1/logs` posts `500+1` and splits 65 commits with 65 KiB subjects into 2 `/v1/logs` posts `64+1`; empty and `uint64`-overflowing `%ct` skip cleanly; `commits.txt` ignores invalid/uppercase lines while honoring valid 40- and 64-char lowercase hex lines; and `pass.SaveCursors()` / unwritable `commits.txt` errors propagate without appending `commits.txt`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R11_AC1_", "./internal/telemetry/commits"]
      expect_output: "--- PASS: TestHooks_R11_AC1_"
      covers: ["R11.AC1", "C1", "C8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R11_AC2_", "./internal/telemetry/commits"]
      expect_output: "--- PASS: TestHooks_R11_AC2_"
      covers: ["R11.AC2", "NFR7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R11_AC3_", "./internal/telemetry/commits"]
      expect_output: "--- PASS: TestHooks_R11_AC3_"
      covers: ["R11.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R11_AC4_", "./internal/telemetry/commits"]
      expect_output: "--- PASS: TestHooks_R11_AC4_"
      covers: ["R11.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R11_AC5_", "./internal/telemetry/commits"]
      expect_output: "--- PASS: TestHooks_R11_AC5_"
      covers: ["R11.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R11_AC6_", "./internal/telemetry/commits"]
      expect_output: "--- PASS: TestHooks_R11_AC6_"
      covers: ["R11.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R11_AC7_", "./internal/telemetry/commits"]
      expect_output: "--- PASS: TestHooks_R11_AC7_"
      covers: ["R11.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R11_AC8_", "./internal/telemetry/commits"]
      expect_output: "--- PASS: TestHooks_R11_AC8_"
      covers: ["R11.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R11_AC9_", "./internal/telemetry/commits"]
      expect_output: "--- PASS: TestHooks_R11_AC9_"
      covers: ["R11.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R11_AC10_", "./internal/telemetry/commits"]
      expect_output: "--- PASS: TestHooks_R11_AC10_"
      covers: ["R11.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R11_AC11_", "./internal/telemetry/commits"]
      expect_output: "--- PASS: TestHooks_R11_AC11_"
      covers: ["R11.AC11", "NFR6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R11_AC12_", "./internal/telemetry/commits"]
      expect_output: "--- PASS: TestHooks_R11_AC12_"
      covers: ["R11.AC12", "NFR5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R11_AC13_", "./internal/telemetry/commits"]
      expect_output: "--- PASS: TestHooks_R11_AC13_"
      covers: ["R11.AC13"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R12_AC1_", "./internal/telemetry/commits"]
      expect_output: "--- PASS: TestHooks_R12_AC1_"
      covers: ["R12.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R12_AC2_", "./internal/telemetry/commits"]
      expect_output: "--- PASS: TestHooks_R12_AC2_"
      covers: ["R12.AC2", "NFR8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R12_AC3_", "./internal/telemetry/commits"]
      expect_output: "--- PASS: TestHooks_R12_AC3_"
      covers: ["R12.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R12_AC4_", "./internal/telemetry/commits"]
      expect_output: "--- PASS: TestHooks_R12_AC4_"
      covers: ["R12.AC4", "NFR5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R14_AC2_", "./internal/telemetry/commits"]
      expect_output: "--- PASS: TestHooks_R14_AC2_"
      covers: ["R14.AC2", "C11"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_CommitsNoOpAndSymlinkGuard$", "./internal/telemetry/commits"]
      expect_output: "--- PASS: TestHooks_CommitsNoOpAndSymlinkGuard"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_CommitsBatchAndEdgeGuards$", "./internal/telemetry/commits"]
      expect_output: "--- PASS: TestHooks_CommitsBatchAndEdgeGuards"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_CommitsCLIWiring$", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_CommitsCLIWiring"
      covers: ["R11.AC1", "C1", "C8"]

- [x] 3. Add Go collector-export proofs for disabled no-op, spool atomicity, error isolation, and item trace placement (`R1`, `R2`)
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `R2.AC5`, `R2.AC6`, `R2.AC7`, `R2.AC8`, `R2.AC9`, `R2.AC10`, `R2.AC11`, `NFR2`, `NFR3`, `NFR4`, `NFR5`, `C3`, `C4`
  - Design: Architecture ("Decision on the spool", "Component 3"), Verification Plan, Testability Matrix (`R1.AC1`–`R2.AC11`)
  - Notes: In `internal/cli/hooks_telemetry_test.go`, add `TestHooks_R1_AC1_`–`R1_AC3_` and `TestHooks_R2_AC1_`–`R2_AC11_` exercising all six hooked Go commands (`lock`, `approve`, `preflight`, `notify`, `agents`, `close`) via `cli.Main` / package entry points and exporting through `bin/factory telemetry export` (`internal/telemetry`) against `telemetrytest.Collector` (filtering collector assertions to the hooked record/metric names): (a) `R1.AC1`: unset, empty-env-over-`factory.env`, and `OTEL_SDK_DISABLED=true`, verifying BOTH absent `state/telemetry/` stays absent AND pre-existing `state/telemetry/` stays byte-identical, plus an enabled contrast writing spool; (b) `R1.AC2`: stand-in `bin/telemetry.py` records 0 calls across all 6 commands while disabled and 0 `--emit`/`--now` calls across all 6 while enabled, asserting all 6 enabled commands actually wrote their spool records so 0 `--emit` calls cannot pass vacuously; (c) `R1.AC3`: compare exact exit status and stdout across all 6 hooked commands (including non-empty stdout and non-zero exit cases) across no-endpoint baseline, empty-env-over-`factory.env`, and `OTEL_SDK_DISABLED=true`, AND run the Go test suites of all hooked command packages (`./internal/lock`, `./internal/checks`, `./internal/notify`, `./internal/agents`, `./internal/closing`) with every `OTEL_*` and `FACTORY_OTEL_CAPTURE` variable unset; (d) `R2.AC1`: all 6 hooked commands enabled (without resetting `collector` between `close` and `telemetry export`) -> `telemetry export` delivers `lock.run`, `walden.approve`, `delivery.preflight`, `operator.notify`, `agent.lifecycle`, and `round.closed` with 0 `--emit`/`--now` calls; (e) `R2.AC2`: missing `state/telemetry/` created on `factory lock` -> 1 `lock.run` span exported; (f) `R2.AC3`: 8x25 concurrent `factory lock` calls (3000-byte command in `full` capture, run with `-race`) leave 200 whole spool lines and export 200 `lock.run` spans; (g) `R2.AC4`: 5 non-close hooked commands enabled against listening collector each actually write their spool records while sending 0 HTTP requests; (h) `R2.AC5`, `R2.AC6`, `R2.AC7`: create `state/telemetry` as a regular file (`ENOTDIR` even as root), verify exit status (including `lock` exit 7 and `close` exit 0), byte-identical non-empty stdout vs disabled runs on `approve`/`preflight`/`notify`/`agents`/`close` (and command-only stdout on `lock`), and stderr line naming `state/telemetry` without `Traceback`/`goroutine` for all 6 commands; (i) `R2.AC8`: endpoint only in `factory.env` -> `lock` and `notify` export; (j) `R2.AC9`, `R2.AC10`: `board/events.jsonl` maps `wt/repo/feat` -> item `B`, verifying independent SHA-256 `TraceID(rid, "B")` on `lock`/`approve`/`preflight` and `TraceID(rid, "")` on `lock` outside git and in unowned worktree; (k) `R2.AC11`: microsecond clock bracket (+/- 10 ms, `start <= end`) on `lock.run`, `walden.approve`, and `delivery.preflight`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R1_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R1_AC1_"
      covers: ["R1.AC1", "NFR2", "C3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R1_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R1_AC2_"
      covers: ["R1.AC2", "NFR2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R1_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R1_AC3_"
      covers: ["R1.AC3", "NFR2", "NFR3"]
    - command: ["sh", "-c", "for v in $(env | sed -n 's/^\\(OTEL_[A-Za-z0-9_]*\\)=.*/\\1/p') FACTORY_OTEL_CAPTURE; do unset \"$v\"; done; go test -count=1 ./internal/lock ./internal/checks ./internal/notify ./internal/agents ./internal/closing && echo 'R1.AC3 suites ok'"]
      expect_output: "R1.AC3 suites ok"
      covers: ["R1.AC3", "NFR2", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R2_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R2_AC1_"
      covers: ["R2.AC1", "NFR5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R2_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R2_AC2_"
      covers: ["R2.AC2"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestHooks_R2_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R2_AC3_"
      covers: ["R2.AC3", "NFR4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R2_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R2_AC4_"
      covers: ["R2.AC4", "NFR4", "C4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R2_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R2_AC5_"
      covers: ["R2.AC5", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R2_AC6_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R2_AC6_"
      covers: ["R2.AC6", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R2_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R2_AC7_"
      covers: ["R2.AC7", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R2_AC8_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R2_AC8_"
      covers: ["R2.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R2_AC9_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R2_AC9_"
      covers: ["R2.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R2_AC10_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R2_AC10_"
      covers: ["R2.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R2_AC11_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R2_AC11_"
      covers: ["R2.AC11"]

- [x] 4. Add Go collector-export proofs for `lock.run` spans, `lock.incident` logs, and `R10` lock histograms (`R3`, `R4`, `R10`)
  - Requirements: `R3.AC1`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R3.AC6`, `R3.AC7`, `R3.AC8`, `R3.AC9`, `R3.AC10`, `R3.AC11`, `R3.AC12`, `R3.AC13`, `R3.AC14`, `R3.AC15`, `R3.AC16`, `R3.AC17`, `R3.AC18`, `R3.AC19`, `R3.AC20`, `R3.AC21`, `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC4`, `R4.AC5`, `R10.AC1`, `R10.AC2`, `R10.AC3`, `R10.AC4`, `R10.AC5`, `R10.AC6`, `NFR6`, `NFR7`, `NFR8`
  - Design: Architecture ("Component 3"), Verification Plan, Testability Matrix (`R3.AC1`–`R4.AC5`, `R10.AC1`–`R10.AC6`)
  - Notes: In `internal/cli/hooks_telemetry_test.go`, add `TestHooks_R3_AC1_`–`R3_AC21_`, `TestHooks_R4_AC1_`–`R4_AC5_`, and `TestHooks_R10_AC1_`–`R10_AC6_`, exporting via `bin/factory telemetry export` against `telemetrytest.Collector` and asserting OTLP JSON payloads: (a) `R3.AC5`, `R3.AC6`, and `R10.AC4` drive `internal/lock.Execute` with an injected `clocktest.Clock` (`lock.Options.Now`/`After`, zero real sleeps), asserting exact injected `wait_ms` and `hold_ms`, all 12 literal `explicitBounds` `[0.1, 1, 5, 15, 30, 60, 120, 300, 600, 900, 1800, 3600]`, exact bucket-boundary placement (`wait_ms = 1000`, `hold_ms = 5000`, plus 2 s wait in `(1, 5]`), and multi-cycle series continuity (`b.startTimeUnixNano == a.timeUnixNano`); (b) `R3.AC12`, `R3.AC13`, `R3.AC16` cover wait-timeout (75), dirty (76), waiter `SIGTERM` (143, no `hold_ms`, `interrupted`), holder `SIGTERM`/`SIGHUP` (143/129, `interrupted`), pre-hook failure (`failed`), and command `sh -c 'exit 75'` under lock (`failed`) — all 9 outcomes of `R3.AC16`; (c) `R3.AC15`, `R3.AC17`–`R3.AC20` cover `lock.contended` (including dead stale lock -> `false`), `state/panes.tsv` + `HERDR_PANE_ID`, same-factory holder agent/item, and second-factory shared `LOCK_DIR` (`lock.holder.other_factory = true`, no holder agent/item); (d) `R3.AC21` checks `|wait_ms + hold_ms - (end-start)/1e6| <= 2` on waited and free runs; (e) `R4.AC1`–`R4.AC5` cover all 5 incident kinds (`timed-out`, `dirty`, `recover-failed`, `recovered`, `cleared`), `WARN` vs `INFO`, `lock.incident.detail` `full` vs `metadata` gating, and matching `spanId`/`traceId` with `lock.run`; (f) `R10.AC1`–`R10.AC6` verify wait/held histogram sums vs span `wait_ms`/`hold_ms`, low-cardinality point attributes, 503->200 retry via `Collector.QueueStatus(503, 200)`, and absence of `factory.lock.*` metrics when only `walden.approve` exports.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R3_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R3_AC1_"
      covers: ["R3.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R3_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R3_AC2_"
      covers: ["R3.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R3_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R3_AC3_"
      covers: ["R3.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R3_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R3_AC4_"
      covers: ["R3.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R3_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R3_AC5_"
      covers: ["R3.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R3_AC6_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R3_AC6_"
      covers: ["R3.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R3_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R3_AC7_"
      covers: ["R3.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R3_AC8_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R3_AC8_"
      covers: ["R3.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R3_AC9_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R3_AC9_"
      covers: ["R3.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R3_AC10_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R3_AC10_"
      covers: ["R3.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R3_AC11_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R3_AC11_"
      covers: ["R3.AC11", "NFR6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R3_AC12_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R3_AC12_"
      covers: ["R3.AC12"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R3_AC13_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R3_AC13_"
      covers: ["R3.AC13"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R3_AC14_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R3_AC14_"
      covers: ["R3.AC14"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R3_AC15_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R3_AC15_"
      covers: ["R3.AC15"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R3_AC16_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R3_AC16_"
      covers: ["R3.AC16"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R3_AC17_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R3_AC17_"
      covers: ["R3.AC17"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R3_AC18_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R3_AC18_"
      covers: ["R3.AC18", "NFR7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R3_AC19_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R3_AC19_"
      covers: ["R3.AC19", "NFR7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R3_AC20_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R3_AC20_"
      covers: ["R3.AC20"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R3_AC21_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R3_AC21_"
      covers: ["R3.AC21"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R4_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R4_AC1_"
      covers: ["R4.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R4_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R4_AC2_"
      covers: ["R4.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R4_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R4_AC3_"
      covers: ["R4.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R4_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R4_AC4_"
      covers: ["R4.AC4", "NFR6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R4_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R4_AC5_"
      covers: ["R4.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R10_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R10_AC1_"
      covers: ["R10.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R10_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R10_AC2_"
      covers: ["R10.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R10_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R10_AC3_"
      covers: ["R10.AC3", "NFR8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R10_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R10_AC4_"
      covers: ["R10.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R10_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R10_AC5_"
      covers: ["R10.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R10_AC6_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R10_AC6_"
      covers: ["R10.AC6"]

- [x] 5. Add Go collector-export proofs for `approve`, `preflight`, `notify`, `agents`, and `factory.item.id` (`R5`, `R6`, `R7`, `R8`, `R14.AC1`, `R14.AC3`)
  - Requirements: `R5.AC1`, `R5.AC2`, `R5.AC3`, `R5.AC4`, `R5.AC5`, `R5.AC6`, `R5.AC7`, `R6.AC1`, `R6.AC2`, `R6.AC3`, `R6.AC4`, `R6.AC5`, `R6.AC6`, `R6.AC7`, `R7.AC1`, `R7.AC2`, `R7.AC3`, `R7.AC4`, `R7.AC5`, `R8.AC1`, `R8.AC2`, `R8.AC3`, `R8.AC4`, `R8.AC5`, `R14.AC1`, `R14.AC3`, `NFR6`, `C11`
  - Design: Architecture ("Component 3"), Verification Plan, Testability Matrix (`R5.AC1`–`R8.AC5`, `R14.AC1`, `R14.AC3`)
  - Notes: In `internal/cli/hooks_telemetry_test.go`, add `TestHooks_R5_AC1_`–`R5_AC7_`, `TestHooks_R6_AC1_`–`R6_AC7_`, `TestHooks_R7_AC1_`–`R7_AC5_`, `TestHooks_R8_AC1_`–`R8_AC5_`, `TestHooks_R14_AC1_`, and `TestHooks_R14_AC3_`, driving each hooked Go command with fake Walden/Herdr/desktop notifiers through `bin/factory telemetry export` against `telemetrytest.Collector`: (a) `R5.AC1`–`R5.AC7`: approved/refused/unchecked `walden.approve` spans, `walden.feature`/`walden.phase`, `exit_code`/`status.code`, `approve.outcome`, `approve.reason` (first refusal line without prefix), `worktree`/`commit_sha`, and zero spans on bad args; (b) `R6.AC1`–`R6.AC7`: clean/refused/unchecked `delivery.preflight` spans, `exit_code`/`status.code`, `delivery.outcome`, `delivery.findings` count of `REFUSED` lines, `delivery.features` (`feat-a feat-b`, `--all`, omitted), `worktree`/`commit_sha`, and zero spans on bad args; (c) `R7.AC1`–`R7.AC5`: `operator.notify` log, `[r1] title` body from `factory.env` `ROUND`, `notify.body` in `full` capture only, `notify.channel` (`herdr` vs `bell` — `TestHooks_R7_AC4_` MUST unset `FACTORY_NOTIFY_SILENT` because `internal/notify/notify.go` short-circuits directly to `"bell"` when `FACTORY_NOTIFY_SILENT=1`, and inject a fake `Herdr` + failing fake `DesktopNotifier` so both `"herdr"` and `"bell"` channels are genuinely exercised with zero OS notifications), and zero logs on missing title/`--help`; (d) `R8.AC1`–`R8.AC5`: `agent.lifecycle` logs (`start` on `up`/`add` carrying `agent.name`/`role`/`kind`/`pane` matching `team.tsv` and `state/panes.tsv`, `remove`, `start-failed` with `ERROR` severity), and zero logs on `list`/`kinds`/`--dry-run`; (e) `R14.AC1`: `lock.run`, `lock.incident`, `walden.approve`, and `delivery.preflight` for item `B` (`wt/repo/feat` in `board/events.jsonl`) each carry `factory.item.id = "B"` and `TraceID(rid, "B")`; (f) `R14.AC3`: all 6 unowned/round records (`lock` outside git, `lock` in an unowned worktree, `notify`, `agents add`, `close`, and `_integration` commit) omit `factory.item.id`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R5_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R5_AC1_"
      covers: ["R5.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R5_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R5_AC2_"
      covers: ["R5.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R5_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R5_AC3_"
      covers: ["R5.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R5_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R5_AC4_"
      covers: ["R5.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R5_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R5_AC5_"
      covers: ["R5.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R5_AC6_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R5_AC6_"
      covers: ["R5.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R5_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R5_AC7_"
      covers: ["R5.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R6_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R6_AC1_"
      covers: ["R6.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R6_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R6_AC2_"
      covers: ["R6.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R6_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R6_AC3_"
      covers: ["R6.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R6_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R6_AC4_"
      covers: ["R6.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R6_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R6_AC5_"
      covers: ["R6.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R6_AC6_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R6_AC6_"
      covers: ["R6.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R6_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R6_AC7_"
      covers: ["R6.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R7_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R7_AC1_"
      covers: ["R7.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R7_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R7_AC2_"
      covers: ["R7.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R7_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R7_AC3_"
      covers: ["R7.AC3", "NFR6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R7_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R7_AC4_"
      covers: ["R7.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R7_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R7_AC5_"
      covers: ["R7.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R8_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R8_AC1_"
      covers: ["R8.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R8_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R8_AC2_"
      covers: ["R8.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R8_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R8_AC3_"
      covers: ["R8.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R8_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R8_AC4_"
      covers: ["R8.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R8_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R8_AC5_"
      covers: ["R8.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R14_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R14_AC1_"
      covers: ["R14.AC1", "C11"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestHooks_R14_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_R14_AC3_"
      covers: ["R14.AC3", "C11"]

- [x] 6. Verify preserved `factory lock` limits and FIFO queue (`R13`, `R15`), compiled-binary end-to-end scenario, and repository quality gates
  - Requirements: `R13.AC1`, `R13.AC2`, `R13.AC3`, `R13.AC4`, `R13.AC5`, `R13.AC6`, `R13.AC7`, `R13.AC8`, `R13.AC9`, `R13.AC10`, `R13.AC11`, `R13.AC12`, `R13.AC13`, `R13.AC14`, `R13.AC15`, `R13.AC16`, `R15.AC1`, `R15.AC2`, `R15.AC3`, `R15.AC4`, `R15.AC5`, `R15.AC6`, `R15.AC7`, `NFR1`, `NFR9`, `NFR10`, `C5`, `C6`, `C9`, `C10`, `C12`
  - Design: Architecture ("Files changed by item H"), Verification Plan, Testability Matrix (`R13.AC1`–`R13.AC16`, `R15.AC1`–`R15.AC7`), Shared files
  - Notes: Add `TestHooks_EndToEnd_Binary` in `internal/cli/hooks_telemetry_test.go` compiling `./cmd/factory` into `t.TempDir()` and running a full end-to-end scenario in an isolated scratch factory (with fake Walden/Herdr, `HOME`/`CLAUDE_CONFIG_DIR` isolated, `FACTORY_NOTIFY_SILENT=1`, and an isolated bare `origin` + `wt/repo/feat` owned by item `B` with a new commit): run all 6 hooked commands (`lock`, `approve`, `preflight`, `notify`, `agents`, `close`) with zero `--emit`/`--now` calls, run `bin/factory telemetry export` against `telemetrytest.Collector`, verify all hooked spans/logs (`lock.run`, `walden.approve`, `delivery.preflight`, `operator.notify`, `agent.lifecycle`, `round.closed`, `factory.git.commit`), `factory.lock.*` histograms, `factory.code.*` counters, `factory.item.id = "B"`, and zero duplicate commit logs on a second export. Run all preserved Go proofs for `R13` (`./internal/cli#TestLock_R1_AC3_WholeSecondsValidation` for `R13.AC4`/`R13.AC5`, and `./internal/lock#TestLock_R4_AC8_`/`R4_AC9_`/`R5_AC*`/`R6_AC4_`/`R6_AC8_`) and `R15` (`./internal/lock#TestLock_R4_AC3_`/`R4_AC4_`/`R4_AC6_`/`R4_AC7_`/`R4_AC10_`), plus repository quality gates (`gofmt`, `go vet`, `GOOS=darwin go build`, stdlib-only `go.mod`, zero `time.Sleep` in new `*_test.go`, `references/running.md` catalog check `C9`, `TestCommandRegistration_060Contract`, and `tests/lint.sh`). Before closing `implementation`, also run `bash tests/hooks.test.sh` to confirm the legacy Bash suite stays green with the updated `c_R1_AC2` check until item E removes it; full `tests/run.sh` runs once at integration.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestHooks_EndToEnd_Binary$", "./internal/cli"]
      expect_output: "--- PASS: TestHooks_EndToEnd_Binary"
      covers: ["NFR1", "NFR5", "C5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC8_WaitTimeoutExactness$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC8_WaitTimeoutExactness"
      covers: ["R13.AC1", "R13.AC2", "NFR9", "C10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC9_AcquireBeforeTimeout$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC9_AcquireBeforeTimeout"
      covers: ["R13.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R1_AC3_WholeSecondsValidation$", "./internal/cli"]
      expect_output: "--- PASS: TestLock_R1_AC3_WholeSecondsValidation"
      covers: ["R13.AC4", "R13.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R5_AC2_RunTimeoutKillsProcessGroup$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R5_AC2_RunTimeoutKillsProcessGroup"
      covers: ["R13.AC6", "R13.AC7", "R13.AC8", "NFR9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R5_AC4_SignalsDuringHold$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R5_AC4_SignalsDuringHold"
      covers: ["R13.AC9", "NFR9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R5_AC1_RunTimeoutFastExitAndEmptyStdin$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R5_AC1_RunTimeoutFastExitAndEmptyStdin"
      covers: ["R13.AC10", "R13.AC11", "R13.AC16"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R5_AC6_OrphanedGroupHoldsLock$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R5_AC6_OrphanedGroupHoldsLock"
      covers: ["R13.AC12", "R13.AC14", "NFR9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R5_AC7_OrphanedGroupReleaseOrDirty$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R5_AC7_OrphanedGroupReleaseOrDirty"
      covers: ["R13.AC13", "NFR9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R6_AC8_ClearRefusesLiveHolderOrGroup$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R6_AC8_ClearRefusesLiveHolderOrGroup"
      covers: ["R13.AC15", "NFR9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R6_AC4_RecoverHappyPath$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R6_AC4_RecoverHappyPath"
      covers: ["R13.AC16"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC3_FIFOOrderAndMonotonicTurns$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC3_FIFOOrderAndMonotonicTurns"
      covers: ["R15.AC1", "R15.AC2", "R15.AC5", "NFR10", "C12"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC4_DeadAndOwnPIDEviction$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC4_DeadAndOwnPIDEviction"
      covers: ["R15.AC3", "NFR10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC6_FolderWatchHandOver$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC6_FolderWatchHandOver"
      covers: ["R15.AC4", "NFR10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC10_Interop050$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC10_Interop050"
      covers: ["R15.AC6", "NFR10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestLock_R4_AC7_PacedStderrMessages$", "./internal/lock"]
      expect_output: "--- PASS: TestLock_R4_AC7_PacedStderrMessages"
      covers: ["R15.AC7"]
    - command: ["sh", "-c", "test -f internal/telemetry/commits/commits.go && test -f internal/telemetry/commits/commits_test.go && test -f internal/cli/telemetry_commits.go && test -f internal/cli/hooks_telemetry_test.go && out=$(gofmt -l internal/telemetry/commits internal/cli/telemetry_commits.go internal/cli/hooks_telemetry_test.go internal/closing/telemetry.go internal/closing/r6_test.go internal/cli/close_test.go) && test -z \"$out\" && echo 'gofmt ok'"]
      expect_output: "gofmt ok"
      covers: ["NFR1", "C5"]
    - command: ["sh", "-c", "go vet ./internal/telemetry/commits/... ./internal/closing/... ./internal/cli/... ./cmd/factory && GOOS=darwin go build -o /dev/null ./cmd/factory && echo 'vet and darwin build ok'"]
      expect_output: "vet and darwin build ok"
      covers: ["NFR1", "C5"]
    - command: ["sh", "-c", "if grep -qE '^require([[:space:]]|\\()' go.mod; then exit 1; fi; echo 'stdlib only ok'"]
      expect_output: "stdlib only ok"
      covers: ["NFR1"]
    - command: ["sh", "-c", "test -f internal/telemetry/commits/commits_test.go && test -f internal/cli/hooks_telemetry_test.go && { grep -rn 'time\\.Sleep' internal/telemetry/commits/commits_test.go internal/cli/hooks_telemetry_test.go internal/closing/r6_test.go internal/cli/close_test.go; rc=$?; test \"$rc\" -eq 1; } && echo 'no time.Sleep ok'"]
      expect_output: "no time.Sleep ok"
      covers: ["NFR1"]
    - command: ["sh", "-c", "f=references/running.md; grep -qF 'factory.git.commit' \"$f\" && grep -qF 'factory.lock.wait.duration' \"$f\" && grep -qF 'factory.lock.held.duration' \"$f\" && grep -qF 'factory.code.lines_added' \"$f\" && grep -qF 'factory.code.lines_deleted' \"$f\" && grep -qF 'factory.code.files_changed' \"$f\" && echo 'catalog names ok'"]
      expect_output: "catalog names ok"
      covers: ["C9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommandRegistration_060Contract$", "./internal/cli"]
      expect_output: "--- PASS: TestCommandRegistration_060Contract"
      covers: ["C5"]
    - command: ["bash", "tests/lint.sh"]
      expect_output: ", 0 failed"
      covers: ["NFR1", "C5", "C6"]
