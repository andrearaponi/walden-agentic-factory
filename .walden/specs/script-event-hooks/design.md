---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-11T19:49:14Z
last_modified: 2026-12-11T19:49:14Z
approved_fingerprint: sha256:afca7061edc3217dd5158068b89d77cc382b23dbc57a0d38f92197ec050cd51f
source_requirements_approved_at: 2026-12-11T18:32:37Z
source_requirements_fingerprint: sha256:f969dcfa43c71d8e4242527ff50c05a134cf75798f250f5b6c0cfd39b655d3e3
---

# Feature Design

<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-09, for the stage-2 revision readers-out -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-10, for the stage-3 revision setup-out -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-11, for the stage-4 revision go-script-event-hooks -->

## Architecture

Stage 4 removes the last runtime dependency on `scripts/telemetry_emit.py` (`bin/telemetry.py --emit` and `--now`), ports git commit discovery (`R11`, `R14.AC2`, `state/telemetry/commits.txt`) from `scripts/telemetry_sampler.py` into Go, decides the spool boundary (C5 of `otel-core-and-exporter`), and proves all 121 criteria (`R1` to `R15`) in Go against `internal/telemetry` (`bin/factory telemetry export`) with zero edits to item X's files (`internal/telemetry/*.go`, `internal/cli/telemetry.go`, `internal/telemetry/telemetrytest/*`).

### Decision on the spool (C5 of `otel-core-and-exporter`, `design-go-runtime.md` §12): Option H1 chosen

**Chosen: Option H1 (keep `internal/spool` writing spool record version 1 to `state/telemetry/events.jsonl`, and migrate `factory close`'s `round.closed` log to `internal/spool.EmitLog`).**

Why Option H1 over Option H2 (moving hooked command records into `board/events.jsonl` via an event-log `Source`):
1. Five of the six hooked commands (`factory lock`, `factory approve`, `factory preflight`, `factory notify`, `factory agents`) already write spool record version 1 lines directly in-process via `internal/spool` (`O_APPEND` single write, zero locks, zero subprocesses).
2. `factory lock` must run without `team.tsv`, without `board/events.jsonl`, and without taking `state/events.lock` (including under heavy contention such as 8x25 concurrent runs). `factory preflight` and `factory close` are explicitly read-only on `board/` (so a round can be closed twice or closed when `board/events.jsonl` is damaged). Moving those records into `board/events.jsonl` would require taking `state/events.lock`, re-rendering Markdown views on operational/refused commands, and expanding `internal/board` with seven telemetry-only event types.
3. Under Option H1, `R1.AC1` (zero writes when telemetry is disabled) and `R2.AC5` to `R2.AC7` (unwritable `state/telemetry` isolates failure without affecting command exit status or stdout) hold naturally because `state/telemetry/events.jsonl` is isolated from `board/events.jsonl`.
4. `otel-core-and-exporter` (item X) already implements `exportSpool` and `DerivedMetrics` on `state/telemetry/events.jsonl`, and item D's parity proof compares 0.6.0 Python and Go on one recorded `state/telemetry/events.jsonl`.
5. **Collector parity**: every span name (`lock.run`, `walden.approve`, `delivery.preflight`), log `event.name` (`lock.incident`, `operator.notify`, `agent.lifecycle`, `round.closed`, `factory.git.commit`), attribute, content key, severity, status, trace placement, derived lock histogram (`factory.lock.wait.duration`, `factory.lock.held.duration`), and derived code counter (`factory.code.lines_added`, `factory.code.lines_deleted`, `factory.code.files_changed`) arrives at the collector identical to 0.6.0 (except `telemetry.sdk.language = "go"`, decided by the operator on 2026-12-11). Zero collector-visible differences are introduced.

```
factory lock / notify / agents ──(internal/spool)──────────────► state/telemetry/events.jsonl
factory approve / preflight ─────(internal/checks -> spool)────► state/telemetry/events.jsonl
factory close ───────────────────(internal/closing -> spool)───► state/telemetry/events.jsonl
                                                                        │
bin/factory telemetry export (item X, under export.lock)                ▼
  1. exportSpool (events.jsonl) ──► /v1/{traces,logs,metrics} + DerivedMetrics (lock histograms R10)
  2. registered Source Order=15: internal/telemetry/commits (item H, linked via internal/cli/telemetry_commits.go)
       scan wt/<repo>/<name> (not _main, not .*) + board/events.jsonl (item & single holder)
       ──► Post /v1/logs (factory.git.commit R11, R14.AC2)
       ──► pass.PostDerivedMetrics (factory.code.* counters R12)
       ──► pass.SaveCursors() + append SHAs to state/telemetry/commits.txt (only after 2xx)
```

### Component 1: In-process `round.closed` in `internal/closing/telemetry.go` (`R9.AC1` to `R9.AC3`)

In `internal/closing/telemetry.go#closeTelemetry`:
- Replace the `exec.Command(program, "--emit", "log", "round.closed", ...)` block with an in-process call to `spool.EmitLog`:
  ```go
  if enabled {
      nowFn := opts.Now
      if nowFn == nil {
          nowFn = time.Now
      }
      spool.EmitLog(f.Dir, spool.Log{
          EventName: "round.closed",
          Time:      nowFn(),
          Body:      "round closed",
          Severity:  "INFO",
          Attrs: map[string]any{
              "close.worktrees.needed":   res.Needed,
              "close.worktrees.unneeded": res.Unneeded,
              "close.worktrees.removed":  res.Removed,
          },
      }, opts.Stderr)
  }
  ```
- Exact wire parity: `v = 1`, `kind = "log"`, `time` to 6 decimals, `body = "round closed"`, `severity = "INFO"`, no `item`, no `factory.item.id`, integer attributes `close.worktrees.needed`, `close.worktrees.unneeded`, and `close.worktrees.removed`.
- Failure isolation (`R2.AC5` to `R2.AC7`): if `state/telemetry` is unwritable (such as a regular file), `spool.EmitLog` writes one warning line naming `state/telemetry` to `opts.Stderr` and returns without altering exit status `0` or stdout.
- Zero calls to `bin/telemetry.py --emit` or `--now` remain anywhere in the Go codebase.
- **Boundary with item E (`telemetry-out`)**: `internal/closing/telemetry.go` keeps calling `bin/telemetry.py --stop` and `bin/telemetry.py --final` (and `internal/agents/telemetry.go` keeps calling `bin/telemetry.py --daemon`) until item E switches them to `bin/factory telemetry stop`, `bin/factory telemetry export --final`, and `bin/factory telemetry daemon` (after item L lands), deletes `scripts/telemetry*.py` and `tests/hooks.test.sh`, and revises `factory-close` and `factory-agents`.
- **Existing tests updated in H to stay green until item E**:
  - `internal/closing/r6_test.go` (`TestClose_R6_AC1_EmitRoundClosedCounts`): assert zero `--emit` calls on the stand-in `bin/telemetry.py`, read the appended `round.closed` JSON line from `state/telemetry/events.jsonl` verifying exact counts/body/omitted `item`, and keep the `--final` assertion intact.
  - `internal/cli/close_test.go` (`TestClose_EndToEnd_Binary`): assert zero `--emit` calls in `telLog`, verify the appended `round.closed` JSON lines in `state/telemetry/events.jsonl` for both runs, and keep the `--final` assertions intact.
  - `tests/hooks.test.sh` (`c_R1_AC2`): update the enabled contrast for `close` to verify zero `--emit` calls, one `round.closed` spool record written directly in Go, and `--final` still called on `bin/telemetry.py`.

### Component 2: Git commit discovery subpackage `internal/telemetry/commits` (`R11`, `R12`, `R14.AC2`)

New subpackage `internal/telemetry/commits` (standard library only, imports `internal/telemetry` and `internal/round`) linked into `bin/factory` via one blank-import wiring file `internal/cli/telemetry_commits.go` (`package cli; import _ "github.com/andrearaponi/walden-agentic-factory/internal/telemetry/commits"`), editing zero existing files in `internal/telemetry/` or `internal/cli/`.

- **Registration (`init()`)**: calls `telemetry.RegisterSource(NewSource())` with `Name() = "commits"` and `Order() = 15` (after L's `Order = 10`, before S's `Order = 20`).
- **Boundary with item L (`factory-metrics-and-lifecycle`)**: H's `internal/telemetry/commits` is the sole owner of worktree git commit scanning, `state/telemetry/commits.txt`, `factory.git.commit` logs (`R11`, `R14.AC2`), and triggering `factory.code.*` counters (`R12`). L owns event-log-driven gauges, `item.phase` spans, board logs, and the daemon loop (which invokes `telemetry.ExportPass`, automatically executing H's registered `commits` source on every daemon cycle). L does not port `_commit_records` or touch `commits.txt`.
- **`Source` no-op invariant**: when `<factory>/wt/` does not exist, has no healthy non-`_main` worktrees, or has no new unrecorded commits, `Export` returns `nil` with zero HTTP requests and without creating `commits.txt`.
- **Worktree discovery (`worktreeFolders`)**:
  - Scans `<factory>/wt/<repo>/<name>` in sorted lexicographical order by `<repo>` then `<name>`.
  - Skips names starting with `.` and `"_main"` at both `<repo>` and `<name>` levels (matching `scripts/telemetry_sampler.py:227-229`), and skips non-directories (`os.Stat` -> `IsDir()`).
  - Includes `wt/<repo>/_integration` (whose item is `""`, placing its commits in the round trace with no `factory.item.id` and no `agent.name`).
- **Git execution (`readWorktree`)**:
  - Default `runGit` executes `git` with a clean environment (copy of `os.Environ()` with `GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`, `GIT_COMMON_DIR`, `GIT_OBJECT_DIRECTORY` removed and `GIT_OPTIONAL_LOCKS=0` added), `Stdin = nil`, stderr discarded, and `context.WithTimeout(ctx, gitTimeout)` (`gitTimeout = 30 * time.Second`, matching 0.6.0 `GIT_SECONDS = 30`, injectable on `Source` alongside `runGit` for fast unit tests).
  - Step 1: `git -C <folder> rev-parse --show-toplevel --symbolic-full-name HEAD`. Requires at least 2 lines and `evalSymlinks(lines[0]) == evalSymlinks(folder)`. Branch is `strings.TrimPrefix(lines[1], "refs/heads/")` when `lines[1]` has prefix `"refs/heads/"`, else `""` (detached HEAD omits `vcs.ref.head.name`, `R11.AC4`).
  - Step 2: `git -C <folder> rev-list --first-parent --max-count=1000 HEAD --not --remotes` (`CommitLimit = 1000`, matching 0.6.0 `COMMIT_LIMIT = 1000`) -> `own` commit ID set.
  - Step 3: `git -c log.showSignature=false -C <folder> log --no-color --no-renames --max-count=1000 --format=%x1e%H%x1f%P%x1f%ct%x1f%s --numstat HEAD --not --remotes`.
  - **Chunk parser (`parseCommits`)**: scans bytes for record separator `0x1e` ONLY when immediately followed by `([0-9a-f]{40}|[0-9a-f]{64})\x1f` (so a literal `0x1e` byte inside a commit subject never splits a record, matching `scripts/telemetry_sampler.py:252`). Splits header on `\x1f` (max 4 fields: 40/64-hex hash, space-separated parent hashes with `merge = len(parents) > 1`, non-empty ASCII-digit committer Unix timestamp `sec` bounded by `sec <= math.MaxUint64/1_000_000_000`, UTF-8-normalized subject). Parses remaining `\t`-separated 3-field numstat lines (`files++`, ASCII-digit `added` and `deleted`, treating binary `"-"` as 0 lines added/deleted, `R11.AC7`).
  - **Broken worktree isolation (`R11.AC13`)**: if any git step fails or fails to parse on a worktree, that worktree is skipped silently without failing the export cycle, and all other worktrees continue normally.
- **First-parent worktree ownership (`R11.AC9`)**:
  - Reads every healthy worktree first.
  - Pass 1 (`ownOnly = true`): in sorted worktree order, assigns `owner[commitID] = wt` for each commit in `wt.own` not yet owned.
  - Pass 2 (`ownOnly = false`): in sorted worktree order, assigns `owner[commitID] = wt` for any remaining commit not yet owned.
  - Thus a commit from `wt/repo/feat` merged into `wt/repo/_integration` before any export stays attributed to `wt/repo/feat`.
- **Item and single-holder attribution from `board/events.jsonl` (`R11.AC9`, `R11.AC10`, `R14.AC2`)**:
  - Reads `board/events.jsonl` once via `(&round.Folder{Dir: abs, RealDir: real}).ReadLog()` (missing/damaged log yields empty state without failing export).
  - Derives `wt/<repo>/<name>` from `filepath.Rel(pass.Config.RealFactory, evalSymlinks(wt.Top))` (matching `internal/spool/spool.go:75-86` and `scripts/telemetry_emit.py:24-30`), rejecting paths outside `RealFactory` or where `name` starts with `"_"`, then matches against `it.Worktrees` (`wt.Repo == repo && path.Clean(filepath.ToSlash(wt.Path)) == "wt/"+repo+"/"+name`), identical to `internal/spool.ItemOfWorktree`.
  - Resolves `agent.name` (`R11.AC10`): when the owning `board.Item` has `it.Step != nil` and its trimmed `Holder` holds exactly one non-empty agent token (no comma/multiple holders), sets `agent.name = holder`; otherwise omits `agent.name`.
- **Record construction and batch export (`R11`, `R12`, `R14.AC2`)**:
  - For each worktree in path order, iterates `wt.commits` oldest-first (`i = len-1` down to `0`), keeping commits where `owner[id] == wt` and `id` is not in `recorded` (`commits.txt`, keeping only valid 40- or 64-character lowercase hex lines matching `scripts/telemetry_sampler.py:316`).
  - Builds one `telemetry.Record` per new commit: `Kind: "log"`, `TimeNano: sec * 1_000_000_000`, `Severity: "INFO"`, `Body: "commit " + id[:12]`, `Item: item`, `Attrs: {"event.name": "factory.git.commit", "vcs.ref.head.revision": id, "worktree": wt.Top, "factory.git.merge": merge}` plus optional `"vcs.ref.head.name"`, non-merge `"factory.git.files_changed"`/`"factory.git.lines_added"`/`"factory.git.lines_deleted"`, optional `"factory.item.id"`, optional `"agent.name"`, and `Content: {"factory.git.subject": subject}` ONLY when `subject != ""` (omitting `factory.git.subject` when empty, matching `scripts/telemetry_sampler.py:213-215,301-302`).
  - Posts logs in chunks bounded by both `telemetry.BatchRecords` (500) and `telemetry.BatchBytes` (4 MiB, measuring UTF-8 `subject` weight capped at `telemetry.MaxText` and always taking at least one record per chunk) via `telemetry.ToLog` + `telemetry.Payload("logs", ...)` + `telemetry.Post(ctx, "logs", ...)`.
  - On 2xx for a chunk's logs, calls `pass.PostDerivedMetrics(ctx, chunk)` to export `factory.code.lines_added`, `factory.code.lines_deleted`, and `factory.code.files_changed` (`R12`) and update `pass.Cursors.Series`.
  - On 2xx for both logs and derived metrics: calls `pass.SaveCursors()` (propagating any error before touching `commits.txt`), then appends the chunk's commit SHAs (`id + "\n"`) in one `O_APPEND` `Write` to `filepath.Join(pass.StateDir, "commits.txt")` and propagates any `OpenFile`/`Write`/`Close` error (`R11.AC12`).
  - On any non-2xx failure (logs or metrics): returns the error immediately WITHOUT appending to `commits.txt` and WITHOUT updating `pass.Cursors.Series`, so the next export retries cleanly (`R11.AC12`, `R12.AC4`).
  - If `commits.txt` exists but cannot be read (`os.ReadFile` returns an error other than `fs.ErrNotExist`), returns `nil` without emitting commits (matching `scripts/telemetry_sampler.py:306-316`, never duplicating commits).

### Component 3: Existing five hooked commands and `R10`/`R13`/`R15`

- `internal/spool` (`TelemetryEnabled`, `NewSpanID`, `ItemOfWorktree`, `PaneAgent`, `EmitSpan`, `EmitLog`), `internal/lock` (`R3`, `R4`, `R13`, `R14.AC1`, `R15`), `internal/checks` (`R5`, `R6`, `R14.AC1`), `internal/notify` (`R7`), and `internal/agents` (`R8`) remain unchanged.
- `internal/telemetry` (item X) already exports all spool records and derives `factory.lock.wait.duration` and `factory.lock.held.duration` (`R10`) from `lock.run` spans.
- H adds Go integration tests in `internal/telemetry/commits/hooks_integration_test.go` (or `internal/cli/hooks_telemetry_test.go`) exercising all six hooked commands (`lock`, `approve`, `preflight`, `notify`, `agents`, `close`) through `bin/factory telemetry export` / `internal/telemetry.ExportPass` against `telemetrytest.Collector` so every AC of `script-event-hooks` is proven in Go without `scripts/telemetry.py` or `tests/hooks.test.sh` (surviving item E).

### Files changed by item H

| File | Change |
| --- | --- |
| `internal/closing/telemetry.go` | Replace `bin/telemetry.py --emit log round.closed` with in-process `spool.EmitLog` (keeping `--stop` and `--final` until item E) |
| `internal/closing/r6_test.go` | Update `TestClose_R6_AC1_EmitRoundClosedCounts` to assert zero `--emit` calls and verify the `round.closed` spool record directly |
| `internal/cli/close_test.go` | Update `TestClose_EndToEnd_Binary` to assert zero `--emit` calls and verify the `round.closed` spool record directly |
| `tests/hooks.test.sh` | Update `c_R1_AC2` enabled `close` contrast (zero `--emit` calls, in-process `round.closed` record, `--final` still called) until item E removes `tests/hooks.test.sh` |
| `internal/telemetry/commits/commits.go` | New subpackage implementing `Source` (`Name="commits"`, `Order=15`) for `R11`, `R12`, `R14.AC2` and `state/telemetry/commits.txt` |
| `internal/telemetry/commits/commits_test.go` | Go proofs for `R11.AC1` to `R11.AC13`, `R12.AC1` to `R12.AC4`, `R14.AC2`, `0x1e` subject edge case, and `Source` no-op invariant |
| `internal/cli/telemetry_commits.go` | Blank-import wiring (`import _ ".../internal/telemetry/commits"`) linking `commits` into `bin/factory` with zero edits to X's files |
| `internal/cli/hooks_telemetry_test.go` | End-to-end Go proofs wiring all six hooked commands (`lock`, `approve`, `preflight`, `notify`, `agents`, `close`) through `bin/factory telemetry export` (`R1`, `R2`, `R3`, `R4`, `R5`, `R6`, `R7`, `R8`, `R9`, `R10`, `R14`) |

Zero files of item X (`internal/telemetry/*.go`, `internal/cli/telemetry.go`, `internal/telemetry/telemetrytest/*`) are modified.

## Options Considered

1. **Chosen: Option H1 (keep `internal/spool` + in-process `round.closed`) over Option H2 (event-log `Source` writing command hooks to `board/events.jsonl`).** Option H1 keeps `factory lock`, `factory preflight`, `factory notify`, `factory agents`, and `factory close` completely free of `state/events.lock` contention and `board/` mutations, keeps `R1`/`R2` failure isolation cleanly under `state/telemetry/`, preserves `factory close`'s read-only `board/` invariant, avoids inventing seven telemetry-only event types in `internal/board`, and delivers 100% identical OTLP output to 0.6.0. Option H2 rejected for those reasons.
2. **Chosen: dedicated `internal/telemetry/commits` subpackage (`Order = 15`, blank-imported by `internal/cli/telemetry_commits.go`) over putting commit scanning inside item L or editing X's `internal/telemetry/export.go`.** Keeps X's files completely untouched (zero merge conflict with X, S, or L), cleanly separates git worktree scanning (`R11`/`R12`, owned by H) from event-log gauges/phases/daemon (owned by L), and runs automatically in every `factory telemetry export` and L daemon pass.
3. **Chosen: append commit SHAs to `state/telemetry/commits.txt` ONLY after HTTP 2xx for both `/v1/logs` and `/v1/metrics` (`R11.AC12`) over appending before export (as 0.6.0 `--sample` did).** Improves durability on collector outages (failed batches retry both logs and code counters without losing commits) while keeping `commits.txt` separate from `cursors.json` so a damaged `cursors.json` never double-counts commits, with zero collector-visible difference on accepted exports.
4. **Chosen: update `internal/closing/telemetry.go` for `round.closed` only and leave `--stop`, `--final`, and `internal/agents/telemetry.go` `--daemon` to item E.** Matches Queue rows 5 and 9 (`PLAN.md`): L has not merged `factory telemetry daemon`/`stop` yet, so switching `--stop`/`--final`/`--daemon` belongs cleanly to item E once L is integrated.

## Simplicity And Elegance Review

- Replaces the entire 221-line `scripts/telemetry_emit.py` with one 14-line `spool.EmitLog` call in `internal/closing/telemetry.go` (reusing the exact `internal/spool` already used by the other five hooked commands).
- Ports the 135-line git commit scanner from `scripts/telemetry_sampler.py` into one clean Go file `internal/telemetry/commits/commits.go` (~220 lines) with zero external dependencies, reusing `internal/round.Folder.ReadLog()` and X's `telemetry.ToLog`, `telemetry.Payload`, `telemetry.Post`, `pass.PostDerivedMetrics`, and `pass.SaveCursors`.
- Links into `bin/factory` via a 5-line blank-import file `internal/cli/telemetry_commits.go` touching zero files of X, S, L, C, or V.
- Zero global mutable test state; `Source` carries injectable `runGit` and `gitTimeout` fields for deterministic offline unit tests.

## Failure Modes And Tradeoffs

- **Partial failure between `/v1/logs` (200) and `/v1/metrics` (503) in `commits`:** `commits.txt` is not appended and `cursors.Series` is not updated, so the next export resends the `factory.git.commit` logs and retries `factory.code.*` counters (at-least-once delivery, matching NFR3 of `otel-core-and-exporter`).
- **`commits.txt` unreadable:** returns `nil` without emitting commits (never duplicates all historical commits in the repo).
- **`commits.txt` deleted manually:** next export re-discovers unpushed commits on worktrees and counts them again; documented behavior matching 0.6.0.
- **Broken or timing-out git worktree (`R11.AC13`):** each git invocation is bounded by `gitTimeout` (30s) and failures on one worktree skip only that worktree without failing healthy worktrees or the export cycle.
- **Multi-holder legacy state (`R11.AC10`):** `board/events.jsonl` enforces at most one open step holder per item; checking `len(strings.Fields(strings.ReplaceAll(holder, ",", " "))) == 1` also guards against any malformed multi-holder string.
- **`factory-close` R6 AC1 interim alignment before item E:** H updates `internal/closing/r6_test.go` and `internal/cli/close_test.go` so `go test ./...` passes when H switches `round.closed` from `--emit` to `spool.EmitLog` (keeping `// clock-bound` on any `time.(Second|Minute|Hour)` constants in those files as required by `factory-close`), and item E revises `factory-close/requirements.md` (R6 AC1 and AC3 to AC9) together when switching `--stop` and `--final`.
- **`R13` and `R15` (`internal/lock`):** already implemented and proven in Go under `factory-lock` (`internal/lock` + `internal/cli/lock_test.go`); H preserves all existing Go proofs without duplicating them.

## Verification Plan

All 121 acceptance criteria (`R1.AC1` to `R15.AC7`) are proven by fast, deterministic, offline Go tests (zero `scripts/telemetry.py` dependency, surviving item E):
- **Existing Go unit/integration tests reused directly (already on branch):**
  - `internal/lock` (`TestLock_R1_AC*`, `R4_AC*`, `R5_AC*`, `R6_AC*`, `R7_AC*`) covering `R13.AC1` to `R13.AC16`, `R15.AC1` to `R15.AC7`, and lock-level `R3`/`R4` spool emission.
  - `internal/checks` (`TestChecks_R8_*`), `internal/cli` (`TestChecks_R8_AC1_ApproveDisabled`, `TestChecks_R8_AC2_ApproveTelemetrySpans`, `TestChecks_R8_AC3_ApproveRejectedNoSpan`, `TestChecks_R8_AC6_ApproveUnwritable`), `internal/notify` (`TestNotify_R6_*`), `internal/agents` (`TestAgents_R6_*`), and `internal/closing` (`TestClose_R6_*`) covering command-level hook behavior and `R9.AC4` and `R9.AC6` to `R9.AC8`.
- **New Go tests added by item H:**
  - `internal/telemetry/commits/commits_test.go` (`TestHooks_R11_AC1_` to `TestHooks_R11_AC13_`, `TestHooks_R12_AC1_` to `TestHooks_R12_AC4_`, `TestHooks_R14_AC2_`, `TestHooks_CommitsNoOpAndTimeout`): tests real isolated git worktrees (bare `origin` in `t.TempDir()`, `GIT_CONFIG_NOSYSTEM=1`, `GIT_CONFIG_GLOBAL=/dev/null`, explicit `GIT_COMMITTER_DATE`) through `telemetry.ExportPass` against `telemetrytest.Collector`.
  - `internal/cli/hooks_telemetry_test.go` (`TestHooks_R1_AC*`, `R2_AC*`, `R3_AC*`, `R4_AC*`, `R5_AC*`, `R6_AC*`, `R7_AC*`, `R8_AC*`, `R9_AC1_` to `R9_AC3_`, `R9_AC5_`, `R10_AC*`, `R14_AC1_`, `R14_AC3_`): exercises all six hooked Go commands (`lock`, `approve`, `preflight`, `notify`, `agents`, `close`) exported through `bin/factory telemetry export` (`internal/telemetry`) against `telemetrytest.Collector`, proving full round-trip OTLP parity, zero `--emit`/`--now` subprocesses, derived `R10` lock histograms, and `R14` `factory.item.id`. Every test isolates `HOME` and `CLAUDE_CONFIG_DIR` to `t.TempDir()` and filters collector assertions to the hooked record and metric names (`lock.run`, `lock.incident`, `walden.approve`, `delivery.preflight`, `operator.notify`, `agent.lifecycle`, `round.closed`, `factory.lock.*`) so post-integration runs with L (`Order=10`) and S (`Order=20`) blank-imported into `internal/cli/` remain isolated. `TestHooks_R9_AC5_` writes pending `lock`/`notify` records, installs a stand-in `bin/telemetry.py` that delegates `--final` to the compiled `bin/factory telemetry export --final` (no `scripts/telemetry.py` dependency, surviving item E when `closing` switches directly to `bin/factory telemetry`), runs `bin/factory close`, and asserts `telemetrytest.Collector` received both the pending records and `round.closed` before `close` returned. `TestHooks_R3_AC5_`, `TestHooks_R3_AC6_`, and `TestHooks_R10_AC4_` drive `internal/lock.Execute` with an injected `clocktest.Clock` (`lock.Options.Now`/`After`, zero real sleeps), and `TestHooks_R10_AC4_` also checks exact bucket boundaries (`wait_ms=1000`, `hold_ms=5000`) and multi-cycle series continuity (`b.start == a.time`).
- **Repository gates:** `gofmt -l .`, `go vet ./...`, `GOOS=darwin go build -o /dev/null ./cmd/factory`, stdlib-only `go.mod`, zero `time.Sleep` in new `*_test.go`, `bash tests/lint.sh`, and `bash tests/hooks.test.sh` (checked before close; omitted from post-item-E Walden proofs so `walden verify script-event-hooks` survives item E's deletion of `tests/hooks.test.sh`).

### Testability Matrix

Mode: **review of the drafted design**. Language and toolchain: **Go 1.22** (`go.mod`, toolchain Go 1.26, stdlib only). Footprint: `internal/closing/telemetry.go` (modified), `internal/closing/r6_test.go` (modified), `internal/cli/close_test.go` (modified), `tests/hooks.test.sh` (modified, `c_R1_AC2`), `internal/telemetry/commits/commits.go` (new), `internal/cli/telemetry_commits.go` (new), `internal/spool/spool.go` (existing, read), `internal/lock/*` (existing, read), `internal/checks/*` (existing, read), `internal/notify/*` (existing, read), `internal/agents/*` (existing, read), `internal/round/round.go` (existing, read), `internal/telemetry/*` (item X, read).

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | unset, empty-env-over-`factory.env`, `OTEL_SDK_DISABLED=true` (both absent and pre-existing `state/telemetry/`); run all 6 hooked commands + enabled contrast | `state/telemetry/` snapshot before/after | absent stays absent and existing stays identical while disabled; enabled contrast writes spool | example | inner loop | none |
| `R1.AC2` | stand-in `bin/telemetry.py` recording calls; run all 6 disabled, then all 6 enabled | stand-in call log | 0 calls disabled; 0 `--emit`/`--now` calls enabled | example | inner loop | none |
| `R1.AC3` | run Go test suites of all 6 hooked commands with `OTEL_*` unset | `go test` exit status | all pass with exit 0 | example | inner loop | none |
| `R2.AC1` | run all 6 hooked commands enabled, then `factory telemetry export` | collector requests; stand-in call log | every span/log received; 0 `--emit`/`--now` calls | example | inner loop | none |
| `R2.AC2` | factory without `state/telemetry/`; run `factory lock` enabled + `export` | `state/telemetry/` + collector spans | directory created; 1 `lock.run` span received | example | inner loop | none |
| `R2.AC3` | 8x25 concurrent `factory lock` calls (3 KB cmd, `full`) + `export` (`-race`) | spool line count; collector spans | 200 whole lines; 200 `lock.run` spans | example | inner loop | none |
| `R2.AC4` | collector listening; run 5 non-close hooked commands enabled | `collector.Requests()` | `0` requests | example | inner loop | none |
| `R2.AC5` | `state/telemetry` as regular file; run all 6 hooked commands enabled vs disabled | exit status of each command | identical exit status (e.g. `lock` exits 7, `close` exits 0) | example | inner loop | none: platform control (regular file fails `MkdirAll` even as root) |
| `R2.AC6` | same runs as `R2.AC5` | stdout of each command | byte-identical stdout | example | inner loop | none |
| `R2.AC7` | same runs as `R2.AC5` | stderr of each command | line naming `state/telemetry`, no `Traceback`/`goroutine` | example | inner loop | none |
| `R2.AC8` | endpoint only in `factory.env`; run `lock` and `notify` + `export` | collector requests | 1 `lock.run` span and 1 `operator.notify` log received | example | inner loop | none |
| `R2.AC9` | `board/events.jsonl` assigns `wt/repo/feat` to `B`; run `lock`, `approve`, `preflight` + `export` | received `traceId`s | all equal `TraceID(rid, "B")` | example | inner loop | none |
| `R2.AC10` | `lock` outside git and in unowned worktree + `export` | received `traceId`s | both equal `TraceID(rid, "")` | example | inner loop | none |
| `R2.AC11` | `lock`, `approve`, `preflight` with timestamps bracketed before/after + `export` | `startTimeUnixNano`, `endTimeUnixNano` | within bracket (+/- 10 ms) and `start <= end` | example | inner loop | none |
| `R3.AC1` | `factory lock plain -- true` + `export` | collector spans | 1 `lock.run` span | example | inner loop | none |
| `R3.AC2` | same run | `lock.resource` attr | `"plain"` | example | inner loop | none |
| `R3.AC3` | `lock` exit 0, exit 7, `--run-timeout` 124 + `export` | `exit_code` attrs | `0`, `7`, `124` | example | inner loop | none |
| `R3.AC4` | same three runs | `status.code` | `1`, `2`, `2` | example | inner loop | none |
| `R3.AC5` | free lock, waited lock, wait-timeout lock driven with injected `clocktest.Clock` (`lock.Options.Now`/`After`, zero real sleeps) + `export` | `wait_ms` attr | exact injected wait duration | example | inner loop | none |
| `R3.AC6` | held lock driven with injected `clocktest.Clock` (`lock.Options.Now`/`After`, zero real sleeps) + `export` | `hold_ms` attr | exact injected hold duration | example | inner loop | none |
| `R3.AC7` | `--run-timeout` vs normal runs + `export` | `timed_out` attr | `true`; `false` | example | inner loop | none |
| `R3.AC8` | failing post hook vs succeeding post hook + `export` | `dirty` attr | `true`; `false` | example | inner loop | none |
| `R3.AC9` | `lock` in `wt/repo/feat/sub` vs outside git + `export` | `worktree` attr | `<factory>/wt/repo/feat`; absent | example | inner loop | none |
| `R3.AC10` | `lock` in git worktree + `export` | `commit_sha` attr | equals `git rev-parse HEAD` | example | inner loop | none |
| `R3.AC11` | `lock` with marked command in `full` vs `metadata` + `export` | `command` attr; raw body | present in `full`; absent in `metadata` | example | inner loop | none |
| `R3.AC12` | wait timeout (75), dirty (76), waiter SIGTERM (143) + `export` | `exit_code`, `hold_ms` | `75`, `76`, `143`; `hold_ms` absent | example | inner loop | none |
| `R3.AC13` | holder killed by `SIGTERM`/`SIGHUP` + `export` | `lock.run` `exit_code` | `143` / `129` | example | inner loop | none |
| `R3.AC14` | `lock --recover`, `--clear`, invalid args + `export` | collector spans | `0` `lock.run` spans | example | inner loop | none |
| `R3.AC15` | waited, timed-out, free, dirty, stale-dead-lock runs + `export` | `lock.contended` | `true`, `true`, `false`, `false`, `false` | example | inner loop | none |
| `R3.AC16` | exits 0, 7, 75, 76, 124, pre-fail 70, hold/wait signal, cmd exit 75 + `export` | `lock.outcome` | exact 9 expected outcomes | example | inner loop | none |
| `R3.AC17` | `state/panes.tsv` maps `p-7` -> `wf-impl`; `HERDR_PANE_ID=p-7`, `p-9`, unset + `export` | `agent.name` | `"wf-impl"`; absent; absent | example | inner loop | none |
| `R3.AC18` | `wf-rev` waits behind `wf-impl` in same factory + `export` | `lock.holder.agent` | `"wf-impl"` on `wf-rev`; absent on `wf-impl` | example | inner loop | none |
| `R3.AC19` | same with `wf-impl` in `wt/repo/feat` (item `B`) vs outside git + `export` | `lock.holder.item` | `"B"`; absent | example | inner loop | none |
| `R3.AC20` | waiter behind second factory's holder sharing `LOCK_DIR` + `export` | `lock.holder.*` | `other_factory=true`; no agent/item | example | inner loop | none |
| `R3.AC21` | waited and free runs + `export` | `wait_ms + hold_ms` vs span duration | within 2 ms | example | inner loop | none |
| `R4.AC1` | timeout, dirty, failed recover, ok recover, clear + `export` | incident log count vs `incidents.log` | equal (5 logs) | example | inner loop | none |
| `R4.AC2` | same 5 runs | `lock.resource`, `lock.incident` | exact resource and 5 kinds | example | inner loop | none |
| `R4.AC3` | same 5 runs | `severityText` | `WARN` for first 3; `INFO` for last 2 | example | inner loop | none |
| `R4.AC4` | timeout incident with marked cmd in `full` vs `metadata` + `export` | `lock.incident.detail`; raw body | present in `full`; absent in `metadata` | example | inner loop | none |
| `R4.AC5` | run-mode timeout incident + `export` | log `spanId`, `traceId` | equal to its `lock.run` span | example | inner loop | none |
| `R5.AC1` | approved, refused, unchecked `approve` calls + `export` | `walden.approve` spans | 3 spans | example | inner loop | none |
| `R5.AC2` | `approve` for feature `feat`, phase `design` + `export` | `walden.feature`, `walden.phase` | `"feat"`, `"design"` | example | inner loop | none |
| `R5.AC3` | approved (0), refused (1), unchecked (2) + `export` | `exit_code`, `status.code` | `(0,1)`, `(1,2)`, `(2,2)` | example | inner loop | none |
| `R5.AC4` | same 3 calls | `approve.outcome` | `"approved"`, `"refused"`, `"unchecked"` | example | inner loop | none |
| `R5.AC5` | refused `approve` + `export` | `approve.reason` | first refusal line without prefix | example | inner loop | none |
| `R5.AC6` | approved call on `wt/repo/feat` + `export` | `worktree`, `commit_sha` | `<factory>/wt/repo/feat`, `HEAD` | example | inner loop | none |
| `R5.AC7` | `approve` with missing/bad args + `export` | collector spans | `0` `walden.approve` spans | example | inner loop | none |
| `R6.AC1` | clean and refused `preflight` + `export` | `delivery.preflight` spans | 2 spans | example | inner loop | none |
| `R6.AC2` | clean (0) and refused (1) + `export` | `exit_code`, `status.code` | `(0,1)`, `(1,2)` | example | inner loop | none |
| `R6.AC3` | clean, refused, unchecked (check exit 3) + `export` | `delivery.outcome` | `"passed"`, `"refused"`, `"unchecked"` | example | inner loop | none |
| `R6.AC4` | refused with 2 `REFUSED` lines vs clean + `export` | `delivery.findings` | `2`; `0` | example | inner loop | none |
| `R6.AC5` | `preflight` with `feat-a feat-b`, `--all`, none + `export` | `delivery.features` | `"feat-a feat-b"`, `"--all"`, absent | example | inner loop | none |
| `R6.AC6` | clean `preflight` on `wt/repo/feat` + `export` | `worktree`, `commit_sha` | `<factory>/wt/repo/feat`, `HEAD` | example | inner loop | none |
| `R6.AC7` | `preflight` with missing/unknown args + `export` | collector spans | `0` `delivery.preflight` spans | example | inner loop | none |
| `R7.AC1` | `factory notify "title" "body"` (fake notifier) + `export` | collector logs | 1 `operator.notify` log | example | inner loop | none |
| `R7.AC2` | same with `ROUND=r1` | log `body` | `"[r1] title"` | example | inner loop | none |
| `R7.AC3` | marked body in `full` vs `metadata` + `export` | `notify.body`; raw body | present in `full`; absent in `metadata` | example | inner loop | none |
| `R7.AC4` | fake Herdr vs failing Herdr/desktop (bell) + `export` | `notify.channel` | `"herdr"`; `"bell"` | example | inner loop | none |
| `R7.AC5` | `notify` no args and `--help` + `export` | collector logs | `0` logs | example | inner loop | none |
| `R8.AC1` | `agents up` (2 agents) + `agents add` (1) with fake Herdr + `export` | `agent.lifecycle` logs | 3 logs with `agent.action="start"` | example | inner loop | none |
| `R8.AC2` | same run | `agent.name`, `role`, `kind`, `pane` | match `team.tsv` and `state/panes.tsv` | example | inner loop | none |
| `R8.AC3` | `agents remove` + `export` | `agent.lifecycle` log | `agent.action="remove"`, `agent.name` | example | inner loop | none |
| `R8.AC4` | failing fake Herdr `agent start` + `export` | `agent.lifecycle` log | `action="start-failed"`, `severity="ERROR"`, `agent.name` | example | inner loop | none |
| `R8.AC5` | `agents list`, `kinds`, `up --dry-run`, `add --dry-run` + `export` | collector logs | `0` logs | example | inner loop | none |
| `R9.AC1` | `factory close` exit 0 with fixed `Options.Now` + `export` | stand-in calls; collector logs | 0 `--emit` calls; 1 `round.closed` log (`body="round closed"`, round `traceId`, no item) | example | inner loop | controllability (clock): closed by existing `closing.Options.Now` |
| `R9.AC2` | `factory close` with 1 needed, 2 unneeded, 0 removed + `export` | `close.worktrees.*` attrs | `intValue` `1`, `2`, `0` | example | inner loop | none |
| `R9.AC3` | `close` exit 1 (no product) and exit 2 (`--bogus`) + `export` | collector logs | `0` `round.closed` logs | example | inner loop | none |
| `R9.AC4` | `close` with held `daemon.lock` (enabled and disabled) | stand-in `--stop` call | `--stop` invoked in both (`internal/closing/r6_test.go`) | example | inner loop | none |
| `R9.AC5` | pending `lock`/`notify` records + `factory close` with stand-in `bin/telemetry.py` delegating `--final` to compiled `bin/factory telemetry export --final` (`TestHooks_R9_AC5_`) | `telemetrytest.Collector` logs and spans when `close` returns | both pending records and `round.closed` received before `close` returns | example | inner loop | none |
| `R9.AC6` | `close` with failing, timed-out, missing exporter | exit status | `0` (`internal/closing/r6_test.go`) | example | inner loop | none |
| `R9.AC7` | same 3 runs | stderr; stdout | 1 stderr line naming `not all exported`, no stack trace; identical stdout | example | inner loop | none |
| `R9.AC8` | `OTEL_EXPORTER_OTLP_TIMEOUT=500`, blocked exporter, `clocktest.Clock` | elapsed bound; process group | terminated at `5.5s` on fake clock; child `ESRCH` (`internal/closing/r6_test.go`) | example | inner loop | none |
| `R10.AC1` | 3 `factory lock` calls + `export` | `factory.lock.wait.duration` | count sum 3, value sum matches `wait_ms/1000` within `0.003` | example | inner loop | none |
| `R10.AC2` | 2 held + 1 wait-timeout `factory lock` + `export` | `factory.lock.held.duration` | count sum 2, value sum matches `hold_ms/1000` within `0.002` | example | inner loop | none |
| `R10.AC3` | `res-a` by `wf-impl` in item `B` and `res-b` unattributed + `export` | histogram point attrs | `(res-a, completed, B, wf-impl)` and `(res-b, completed)` | example | inner loop | none |
| `R10.AC4` | lock wait/hold driven with injected `clocktest.Clock` (including exact bucket boundaries `wait_ms=1000`, `hold_ms=5000`, and two export cycles) + `export` | `aggregationTemporality`, `explicitBounds`, `bucketCounts`, `startTimeUnixNano` | `1`, exact 12 bounds, exact boundary bucket counts, and `b.start == a.time` across cycles | example | inner loop | none |
| `R10.AC5` | 2 calls -> `export` -> 1 call -> `export`; 503 then 200 retry | histogram counts across cycles | total 3; single count on 200 after 503 | example | inner loop | controllability (503 retry): closed by `telemetrytest.Collector` status queue |
| `R10.AC6` | `walden.approve` only + `export` | `/v1/metrics` | 0 `factory.lock.*` metrics | example | inner loop | none |
| `R11.AC1` | isolated repo `wt/repo/feat` with 2 unpushed commits + `export` | `/v1/logs` | 2 `factory.git.commit` logs | example | inner loop | controllability (git env): closed by isolated bare `origin` + clean git config |
| `R11.AC2` | commit with fixed `GIT_COMMITTER_DATE` + `export` | `timeUnixNano` | equals exact committer Unix timestamp * 1e9 | example | inner loop | none |
| `R11.AC3` | commit in `wt/repo/feat` + `export` | `vcs.ref.head.revision` | equals `git rev-parse HEAD` | example | inner loop | none |
| `R11.AC4` | branch `feat` vs detached `HEAD` + `export` | `vcs.ref.head.name` | `"feat"`; absent | example | inner loop | none |
| `R11.AC5` | commit in `wt/repo/feat` + `export` | `worktree` attr | `<factory>/wt/repo/feat` | example | inner loop | none |
| `R11.AC6` | `git merge --no-ff` vs regular commit + `export` | `factory.git.merge` | `true`; `false` | example | inner loop | none |
| `R11.AC7` | commit adding 3-line file, deleting 2 lines, adding binary file + `export` | `files_changed`, `lines_added`, `lines_deleted` | `3`, `3`, `2` | example | inner loop | none |
| `R11.AC8` | merge commit of `R11.AC6` + `export` | diff count attrs | all three absent | example | inner loop | none |
| `R11.AC9` | `board/events.jsonl` maps `wt/repo/feat` -> `B`; commit on `feat`, merged into `_integration`, plus `_integration` commit + `export` | `traceId`s | `B` for `feat` commit (even after merge); round for `_integration` commit | example | inner loop | none |
| `R11.AC10` | item `B` open step held by `wf-impl` vs no holder vs `_integration` + `export` | `agent.name` | `"wf-impl"`; absent; absent | example | inner loop | none |
| `R11.AC11` | multi-line commit message (subject marker + body marker), empty subject, and subject containing `0x1e` byte in `full` vs `metadata` + `export`; `references/running.md` check | `factory.git.subject`; raw body; `references/running.md` | subject marker only (no body marker) in `full` (empty omitted, `0x1e` + next commit intact); absent in `metadata`; `references/running.md` names first line under `full` | example | inner loop | none |
| `R11.AC12` | 2nd `export`; merge into `wt/repo/other`; 503-logs/200 retry; partial 200-logs/503-metrics retry; unreadable `commits.txt`; corrupt `cursors.json` reset | `commits.txt`; `/v1/logs`; `/v1/metrics` | 0 dupes; merge only; unchanged on full or partial 503 then written on 200; unreadable `commits.txt` skips safely; survives `cursors.json.bad` | example | inner loop | controllability (503 retry): closed by `telemetrytest.Collector` status queue |
| `R11.AC13` | broken `.git` worktree beside healthy worktree + `export` (plus injected timeout test) | exit status; `/v1/logs`; stderr | `0`; healthy commit exported; no stack trace | example | inner loop | controllability (git failure/timeout): closed by broken `.git` dir + `Source.runGit`/`gitTimeout` seam |
| `R12.AC1` | 2 commits (3+5 added, 2+0 deleted, 1+2 files) + `export` | `factory.code.*` metrics | sums `8`, `2`, `3` | example | inner loop | none |
| `R12.AC2` | item `B` (`wf-impl`) commits + `_integration` commit + `export` | point attrs | `(B, wf-impl)` and none | example | inner loop | none |
| `R12.AC3` | same run | `sum.isMonotonic`, `aggregationTemporality` | `true`, `1` | example | inner loop | none |
| `R12.AC4` | commit 1 -> `export` -> commit 2 -> `export`; 503 then 200 retry | cumulative `factory.code.lines_added` | exact sum across cycles; no double count | example | inner loop | controllability (503 retry): closed by `telemetrytest.Collector` status queue |
| `R13.AC1` | `internal/lock#TestLock_R4_AC8_` (`--timeout 1 --poll 30`) | exit; elapsed | `75`; within 1s of limit | example | inner loop | none |
| `R13.AC2` | `internal/lock#TestLock_R4_AC8_` (command marker absent) | marker file | absent | example | inner loop | none |
| `R13.AC3` | `internal/lock#TestLock_R4_AC9_` (holder releases before timeout) | exit; marker | `0`; created | example | inner loop | none |
| `R13.AC4` | `internal/lock#TestLock_R1_AC3_` (invalid `--timeout`/`--poll`) | exit; holder lock | `2`; untouched | example | inner loop | none |
| `R13.AC5` | `internal/lock#TestLock_R1_AC3_` | stderr | `^with-lock: .*<option>` | example | inner loop | none |
| `R13.AC6` | `internal/lock#TestLock_R5_AC2_` (`--run-timeout` stops group) | exit; child pid | `124`; dead | example | inner loop | none |
| `R13.AC7` | `internal/lock#TestLock_R5_AC2_` (post hook checks child pid) | post hook report | child dead before post hook | example | inner loop | none |
| `R13.AC8` | `internal/lock#TestLock_R5_AC2_` (`SIGTERM`-ignoring child) | exit; child pid | `124`; `SIGKILL`ed after 5s | example | inner loop | none |
| `R13.AC9` | `internal/lock#TestLock_R5_AC4_` (`SIGTERM`/`SIGHUP` on `--run-timeout`) | exit; post hook report | `143`/`129`; child dead before post hook | example | inner loop | none |
| `R13.AC10` | `internal/lock#TestLock_R5_AC1_` (`exit 7`, `true` before limit) | exit status | `7`, `0` | example | inner loop | none |
| `R13.AC11` | `internal/lock#TestLock_R5_AC1_` (piped stdin with `--run-timeout`) | stdout | `[]` | example | inner loop | none |
| `R13.AC12` | `internal/lock#TestLock_R5_AC6_` (`SIGKILL` holder, live child group) | later call exit | `75`; command not run | example | inner loop | none |
| `R13.AC13` | `internal/lock#TestLock_R5_AC7_` (child ends) | later call exit | `0` (no hooks) / `76` (with `post-owed`) | example | inner loop | none |
| `R13.AC14` | `internal/lock#TestLock_R5_AC6_` | stderr | `with-lock:` + `process group <pgid>` | example | inner loop | none |
| `R13.AC15` | `internal/lock#TestLock_R6_AC8_` (`--clear` on live orphan group) | exit; lock dir | `1`; intact | example | inner loop | none |
| `R13.AC16` | `internal/lock#TestLock_R5_AC1_` + `TestLock_R6_AC4_` (`--recover` after early exit) | exit; `.dirty` | `0`; removed | example | inner loop | none |
| `R14.AC1` | `lock.run`, `lock.incident`, `walden.approve`, `delivery.preflight` for item `B` + `export` | `factory.item.id`, `traceId` | `"B"` and `TraceID(rid, "B")` on all 4 | example | inner loop | none |
| `R14.AC2` | `factory.git.commit` for `wt/repo/feat` (item `B`), including merged into `_integration` + `export` | `factory.item.id` | `"B"` | example | inner loop | none |
| `R14.AC3` | `lock` outside any git worktree, `lock` in an unowned worktree, `notify`, `agents`, `close`, and `_integration` commit + `export` | `factory.item.id` | absent on all 6 | example | inner loop | none |
| `R15.AC1` | `internal/lock#TestLock_R4_AC3_` (3 waiters FIFO) | execution order | `W1`, `W2`, `W3` | example | inner loop | none |
| `R15.AC2` | `internal/lock#TestLock_R4_AC3_` (re-request behind waiter) | execution order | `chain`, `waiter`, `chain` | example | inner loop | none |
| `R15.AC3` | `internal/lock#TestLock_R4_AC4_` (killed/timed-out earlier waiters) | next waiter exit | `0` | example | inner loop | none |
| `R15.AC4` | `internal/lock#TestLock_R4_AC6_` (folder watch prompt takeover) | elapsed after release | `< 1s` (`< poll + 1s`) | example | inner loop | none |
| `R15.AC5` | `internal/lock#TestLock_R4_AC3_` (free resource with dead queue) | exit; elapsed | `0`; immediate | example | inner loop | none |
| `R15.AC6` | `internal/lock#TestLock_R4_AC10_` / `TestLock_R4_AC3_` (shared `LOCK_DIR` across 2 factories) | execution order | factory 2 first | example | inner loop | none |
| `R15.AC7` | `internal/lock#TestLock_R4_AC7_` (3rd waiter stderr) | stderr | `; 2 calls wait before this one` | example | inner loop | none |

Gap lines:

- `R2.AC5` to `R2.AC7`: filesystem controllability on root CI runners (`chmod 0555` ignored by root). Platform control: create `state/telemetry` as a regular file so `os.MkdirAll` fails with `ENOTDIR` even as root (Architecture, "Component 1"). State: **accepted**.
- `R9.AC1`: clock controllability for `round.closed` timestamp. Seam: reuse existing `closing.Options.Now` (Architecture, "Component 1"). State: **accepted**.
- `R10.AC5`, `R11.AC12`, `R12.AC4`: collector failure/retry controllability. Platform control: reuse item X's `telemetrytest.Collector` status queue (`503`, then `200`, Verification Plan). State: **accepted**.
- `R11.AC1` to `R11.AC13`, `R12.AC1` to `R12.AC4`: git environment isolation. Platform control: isolated bare `origin` + worktrees in `t.TempDir()` with `GIT_CONFIG_NOSYSTEM=1`, `GIT_CONFIG_GLOBAL=/dev/null`, and explicit committer dates (Verification Plan). State: **accepted**.
- `R11.AC13`: git failure and timeout controllability without a 30-second wall sleep. Platform control (broken `.git` file) plus injectable `Source.runGit` and `Source.gitTimeout` fields on `internal/telemetry/commits.Source` (Architecture, "Component 2"). State: **accepted**.

No proposed change was rejected. No criterion is unverifiable.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `internal/spool.TelemetryEnabled`, disabled early exits in all 6 hooked commands, zero `--emit`/`--now` calls; `TestHooks_R1_AC*` |
| `R2` | `internal/spool` (`O_APPEND` single write, `MkdirAll`, error isolation, `ItemOfWorktree` from `board/events.jsonl`), `internal/closing/telemetry.go` `spool.EmitLog`; `TestHooks_R2_AC*` |
| `R3` | `internal/lock` `lock.run` span exported via `internal/telemetry`; `TestHooks_R3_AC*` + `internal/lock#TestLock_R7_*` |
| `R4` | `internal/lock` `lock.incident` logs exported via `internal/telemetry`; `TestHooks_R4_AC*` + `internal/lock#TestLock_R7_AC6_` |
| `R5` | `internal/checks` `walden.approve` span exported via `internal/telemetry`; `TestHooks_R5_AC*` + `internal/checks` tests |
| `R6` | `internal/checks` `delivery.preflight` span exported via `internal/telemetry`; `TestHooks_R6_AC*` + `internal/checks` tests |
| `R7` | `internal/notify` `operator.notify` log exported via `internal/telemetry`; `TestHooks_R7_AC*` + `internal/notify` tests |
| `R8` | `internal/agents` `agent.lifecycle` log exported via `internal/telemetry`; `TestHooks_R8_AC*` + `internal/agents` tests |
| `R9` | `internal/closing/telemetry.go` (`spool.EmitLog` `round.closed`, `--stop`, bounded `--final`); `TestHooks_R9_AC1_` to `R9_AC3_`, `R9_AC5_` + `internal/closing/r6_test.go` |
| `R10` | `internal/telemetry#DerivedMetrics` (`factory.lock.wait.duration`, `factory.lock.held.duration`); `TestHooks_R10_AC*` |
| `R11` | `internal/telemetry/commits` (`Source` `Order=15`, `commits.txt`, `board/events.jsonl` item/holder, first-parent ownership, `0x1e`-safe parser); `TestHooks_R11_AC*` |
| `R12` | `internal/telemetry/commits` -> `pass.PostDerivedMetrics` (`factory.code.lines_added`, `_deleted`, `files_changed`); `TestHooks_R12_AC*` |
| `R13` | `internal/lock` (`factory-lock` limits and orphan process group guard); `internal/lock#TestLock_R1_AC3_`, `R4_AC8_`, `R4_AC9_`, `R5_AC*`, `R6_AC4_`, `R6_AC8_` |
| `R14` | `factory.item.id` on `lock.run`, `lock.incident`, `walden.approve`, `delivery.preflight`, `factory.git.commit` (and omitted on round records); `TestHooks_R14_AC*` |
| `R15` | `internal/lock` (`factory-lock` FIFO wait queue and 0.5.0 interop); `internal/lock#TestLock_R4_AC1_` to `R4_AC10_` |
| `NFR1` | Go standard library only (`go.mod` zero `require`, Bash 3.2 only for product hooks), `gofmt`, `go vet`, `GOOS=darwin go build`, `tests/lint.sh` |
| `NFR2` | Zero files/subprocesses/network when disabled (`TestHooks_R1_AC*`) |
| `NFR3` | Unwritable `state/telemetry` and failed export never alter exit status or stdout (`TestHooks_R2_AC5_` to `R2_AC7_`, `internal/closing/r6_test.go`) |
| `NFR4` | Non-blocking local `O_APPEND` writes; bounded close export (`TestHooks_R2_AC3_`, `R2_AC4_`, `TestClose_R6_AC8_`) |
| `NFR5` | All records exported cleanly by `internal/telemetry` with 0.6.0 OTLP parity (`TestHooks_R2_AC1_`, `R10`, `R11`, `R12`) |
| `NFR6` | Content keys (`command`, `lock.incident.detail`, `notify.body`, `factory.git.subject`) exported in `full` only (`TestHooks_R3_AC11_`, `R4_AC4_`, `R7_AC3_`, `R11_AC11_`) |
| `NFR7` | Commit logs use committer time; lock spans capture first-found holder (`TestHooks_R3_AC18_`, `R3_AC19_`, `R11_AC2_`) |
| `NFR8` | Low-cardinality attributes on lock histograms and code counters (`TestHooks_R10_AC3_`, `R12_AC2_`) |
| `NFR9` | Lock timeout, process-group kill before post hook, orphan group guard (`internal/lock` `R13` proofs) |
| `NFR10` | FIFO wait queue across factories (`internal/lock` `R15` proofs) |
| `C1` | Built on merged `otel-core-and-exporter` (item X @ `a95ce86`); zero edits to X's files |
| `C2` | Option H1 chosen (`internal/spool` + in-process `round.closed` + `internal/telemetry/commits`); zero `--emit`/`--now` calls |
| `C3` | No new environment variable added |
| `C4` | Offline tests in `t.TempDir()` with fake Herdr/Walden, `FACTORY_NOTIFY_SILENT=1`, and loopback `telemetrytest.Collector` |
| `C5` | `gofmt`, `go vet`, `go test ./...`, `tests/lint.sh`, and updated `tests/hooks.test.sh` pass; full `tests/run.sh` at integration |
| `C6` | No vendor, host, user path, LAN IP, private name, or local factory script path in any tracked file |
| `C7` | Leaves `--daemon`/`--stop`/`--final` switch, Python removal, and `factory-close`/`factory-agents` spec revisions to item E |
| `C8` | Commit tests use isolated bare `origin` repos in `t.TempDir()` |
| `C9` | `references/running.md` section 11 keeps `factory.git.commit`, lock histograms, and code counters (untouched by H) |
| `C10` | `R13` limits preserved in `internal/lock` |
| `C11` | `factory.item.id` resolved from `board/events.jsonl` on all item-scoped records |
| `C12` | `R15` FIFO queue preserved in `internal/lock` |

### Shared files

Queue integration order: `M -> X -> S, L, H, C, V -> D -> E -> R` (`A` already merged).

- **`internal/closing/telemetry.go`, `internal/closing/r6_test.go`, `internal/cli/close_test.go`**: edited by H first (replacing only `bin/telemetry.py --emit` for `round.closed` with `spool.EmitLog`), and later by E (`telemetry-out`, switching `--stop` and `--final` to `bin/factory telemetry` and revising `factory-close`). H merges before E.
- **`internal/agents/telemetry.go`**: untouched by H; E switches `--daemon` from `bin/telemetry.py` to `bin/factory telemetry daemon`.
- **`tests/hooks.test.sh`**: minimal update in H (`c_R1_AC2` enabled `close` contrast) so `tests/run.sh` stays green until E deletes `tests/hooks.test.sh` and the 17 Python files. H merges before E.
- **`internal/cli/`**: H adds two new files only (`internal/cli/telemetry_commits.go` and `internal/cli/hooks_telemetry_test.go`), touching zero files of X (`telemetry.go`), L (`telemetry_daemon.go`), S (`telemetry_sessions.go`), C, or V.
- **`internal/telemetry/`**: X merges first (already merged into H at `a95ce86`); H adds only subpackage `internal/telemetry/commits/` with zero edits to X's files and zero overlap with S (`internal/telemetry/sessions/`) or L (`internal/telemetry/lifecycle/`).
