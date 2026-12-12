---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-11T23:10:57Z
last_modified: 2026-12-11T23:10:57Z
approved_fingerprint: sha256:5caad5fe020f1c87eaf66fce31151804e674ce40009818f26ff010e95b5a88c7
source_requirements_approved_at: 2026-12-11T21:29:13Z
source_requirements_fingerprint: sha256:09d708cde4c2d55a7f02cda188870dc50ea5e3b72a258d5fd06bd9c92477aa75
---

# Feature Design

<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-04 -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-11, for the stage-4 revision telemetry-out -->

## Architecture

This feature adds one internal Go package (`internal/metrics`) and registers `factory metrics` in `internal/cli`. It reads `board/events.jsonl` exclusively through the `internal/round` package introduced by `factory-status` (A), and uses only the Go 1.22 standard library (`go.mod` stays without `require` directives).

**Revision `telemetry-out` (stage 4, 2026-12-11).** Stage 4 removes the 17 Python telemetry and session-cost scripts (requirements text updated to cite `bin/factory` and `bin/factory costs`). No code or test files of `internal/metrics` or `internal/cli/metrics*` change; the existing architecture, testability matrix, and proofs stand unchanged.

### Package layout and boundaries

| Package | Responsibility | Consumed by |
| --- | --- | --- |
| `internal/metrics` | Read-only round metrics computation and Markdown formatting: opens the factory folder via `internal/round`, computes log span, decision and open-question counts, operator answer waits, per-item table rows, and summary totals, and formats the Markdown report in the target time zone. | `internal/cli` (`factory metrics`) and future `factory-close` (D). |
| `internal/cli` | Registers `factory metrics` in `metrics.go`, `commands.go`, `perm.go`, and `help.go`, and updates `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` in `help_test.go`. | `cmd/factory`. |

Existing packages `internal/board`, `internal/eventlog`, `internal/view`, and `internal/round` are not modified. `internal/metrics` depends on `internal/round` for folder validation, lock-free log reading, feature labels, and timestamp parsing, on `internal/board` for event and state types, and on `internal/view` for `view.MachineZone`.

### Shared reader reuse (`internal/round`)

`internal/metrics` consumes five exported symbols from `internal/round` as defined in the approved `factory-status` design:

- `round.Open(dir string) (*round.Folder, error)` validates that `<absDir>/team.tsv` exists as a regular file and refuses otherwise with an error naming `<absDir>` and `team.tsv` (`R1.AC4`).
- `(*round.Folder).ReadLog() (*round.Snapshot, error)` reads `board/events.jsonl` without acquiring `state/events.lock`, returns an empty `Snapshot` when the log is absent or empty (`R1.AC2`), returns an error naming `board/events.jsonl` on filesystem read errors (`R1.AC6`), skips trailing cut bytes (`R1.AC3`), and decodes and folds every complete line via `board.DecodeLine` and `board.Apply` (`R1.AC1`).
- `(*round.Snapshot).RequireClean() error` returns `nil` when `len(Report.Problems) == 0` (even when `Report.Cut > 0`, `R1.AC3`) and returns an error naming the first offending line number and `factory log verify` otherwise (`R1.AC5`).
- `round.FeatureLabel(it *board.Item) string` formats `<worktree>` or `<worktree> (Walden: <feature>)` when `it.Feature` is non-empty and differs from the worktree name (`R3.AC1`).
- `round.ParseTime(at string) (time.Time, bool)` parses UTC event timestamps (`YYYY-MM-DDTHH:MM:SS.mmmZ`) into `time.Time`.

### Metrics computation and formatting (`internal/metrics`)

```go
package metrics

type Options struct {
	Zone *time.Location // nil: view.MachineZone()
}

type Report struct {
	HasEvents bool
	LogStart  time.Time // UTC timestamp of first event (valid when HasEvents)
	LogEnd    time.Time // UTC timestamp of last event (valid when HasEvents)

	Decisions       int // count of all question.answered and decision events
	AsRecommended   int // question.answered with Changed == false
	Changed         int // question.answered with Changed == true
	OpenBlocking    int // unanswered questions with Blocking == true
	OpenNonBlocking int // unanswered questions with Blocking == false
	OpenDefaults    int // unanswered questions with Blocking == false and Default != ""

	AnswerWaits []time.Duration // sorted ascending UTC waits from question.asked to question.answered
	Items       []ItemRow       // in item.added order; round steps excluded

	TotalBlocker int // sum of ItemRow.Blocker
	TotalMajor   int // sum of ItemRow.Major
	TotalMinor   int // sum of ItemRow.Minor
	TotalDeltas  int // sum of ItemRow.DeltaPasses
}

type ItemRow struct {
	ID           string
	Feature      string
	AddedAt      time.Time // UTC timestamp of item.added
	HasAddedAt   bool
	ReadyAt      time.Time // UTC timestamp of first merge.requested
	HasReadyAt   bool
	Done         int // step.done + review.round events for this item
	Blocked      int // step.blocked events for this item
	ReviewRounds int // review.round events that are not clean delta passes
	DeltaPasses  int // clean delta passes (delta && round != 0 && blocker+major+minor+nit == 0)
	Blocker      int
	Major        int
	Minor        int
}

func Read(dir string) (*Report, error)
func Compute(snap *round.Snapshot) (*Report, error)
func Format(w io.Writer, rep *Report, opts Options) error
```

#### Pipeline inside `Read`, `Compute`, and `Format`

1. `Read(dir)` calls `round.Open(dir)`, `f.ReadLog()`, and `snap.RequireClean()`, then returns `Compute(snap)`. It acquires no lock, invokes no subprocess, and performs only `os.Stat` and `os.ReadFile` (`R1.AC1` through `R1.AC7`).
2. `Compute(snap)` handles an empty log (`snap == nil || snap.State == nil || len(snap.Events) == 0`) by returning a zero `Report` with `HasEvents: false` and an empty `Items` slice (`R1.AC2`).
3. When `len(snap.Events) > 0`, `Compute` sets `HasEvents: true`, `LogStart` from `snap.Events[0].At`, and `LogEnd` from `snap.Events[len(snap.Events)-1].At` via `round.ParseTime` (`R2.AC1`).
4. `Compute` sets `Decisions = len(snap.State.Decisions)` (which holds one entry per `question.answered` and per `decision` event) and walks `snap.State.Questions` once (`R2.AC2`, `R2.AC3`, `R2.AC4`):
   - Answered questions (`q.Answered != ""`) increment `Changed` if `q.Changed` is true, else `AsRecommended`, and append `answeredAt.Sub(askedAt)` to `AnswerWaits`.
   - Unanswered questions (`q.Answered == ""`) increment `OpenBlocking` if `q.Blocking` is true, else increment `OpenNonBlocking` and, when `q.Default != ""`, increment `OpenDefaults`.
   - `AnswerWaits` is sorted ascending with `slices.Sort`.
5. `Compute` makes one pass over `snap.Events` keyed by exact `*e.Item` (skipping events where `e.Item == nil`, so round steps are excluded, and never inspecting carried prose in `e.Text` or string fields, `R3.AC3`, `R3.AC7`):
   - `item.added`: records `addedAt[*e.Item]` from `round.ParseTime(e.At)`.
   - `step.done`: increments `stepDone[*e.Item]`.
   - `step.blocked`: increments `stepBlocked[*e.Item]`.
   - `step.paused` is ignored for both counts.
6. `Compute` iterates `snap.State.Items` in `item.added` order (including dropped items, excluding `RoundSteps`, `R3.AC1`):
   - Sets `ID: it.ID` and `Feature: round.FeatureLabel(it)`.
   - Sets `AddedAt` / `HasAddedAt` from `addedAt[it.ID]`.
   - Scans `it.Merges` for the first entry with `!m.Done` (`merge.requested`) and sets `ReadyAt` / `HasReadyAt` via `round.ParseTime(m.At)` (`R3.AC2`).
   - Sets `Done = stepDone[it.ID] + len(it.Rounds)` and `Blocked = stepBlocked[it.ID]` (`R3.AC3`).
   - Walks `it.Rounds`: counts a round as a clean delta pass when `r.Delta && r.Round != 0 && (r.Counts.Blocker+r.Counts.Major+r.Counts.Minor+r.Counts.Nit == 0)` and as a review round otherwise (`R3.AC4`). Sums `r.Counts.Blocker`, `r.Counts.Major`, and `r.Counts.Minor` across all rounds without subtracting closed or left findings and without including `Nit` (`R3.AC5`).
   - Accumulates `TotalBlocker`, `TotalMajor`, `TotalMinor`, and `TotalDeltas` directly from the item rows (`R3.AC6`).
7. `Format(w, rep, opts)` resolves `zone := opts.Zone` (defaulting to `view.MachineZone()` when `nil`, `R4.AC2`) and writes the exact Markdown layout of `scripts/metrics.py` (`R4.AC1`):
   - `## Numbers of the round` followed by a blank line.
   - When `rep.HasEvents`, `- Log from <YYYY-MM-DD HH:MM> to <YYYY-MM-DD HH:MM>: <%.1f> hours.` using `LogStart.In(zone)`, `LogEnd.In(zone)`, and UTC `LogEnd.Sub(LogStart).Seconds() / 3600` (`R2.AC1`).
   - `- Operator: <D> decisions recorded: <R> as recommended, <C> changed. Still open: <B> blocking, <N> non-blocking questions, <F> of them decided by default.` (`R2.AC2`).
   - When `len(rep.AnswerWaits) > 0`, `- Answers of the operator: <T> timed; the median came after <%.1f> hours, the longest after <%.1f> hours.` with odd median `waits[mid].Seconds()` and even median `(waits[mid-1].Seconds() + waits[mid].Seconds()) / 2`, divided by `3600` (`R2.AC3`, `R2.AC4`).
   - A blank line, the 12-column Markdown table header and separator, and one row per `ItemRow` with `MM-DD HH:MM` local timestamps (`—` when absent) and UTC `ReadyAt.Sub(AddedAt).Seconds() / 3600` formatted `%.1f` (`—` when absent) (`R3.AC1`, `R3.AC2`).
   - A blank line, `Findings in all reviews: <B> blocker, <M> major, <N> minor.`, and `Delta passes that found nothing: <D>. One that finds something ends as a review round.` (`R3.AC6`).
   - A blank line and `Hours include every wait: for the operator, for a free implementer, for a night. Read them next to the log before drawing conclusions.`.

### CLI integration (`internal/cli`)

- `internal/cli/metrics.go` (new): defines `metricsCommand`:
  - `Path: []string{"metrics"}`
  - `Usage: "metrics [--factory <folder>]"`
  - `Help: "Print the numbers of the round as Markdown."`
  - `Args: [2]int{0, 0}`
  - `Run: runMetrics` (assigned directly, never wrapped in `command(...)`, because `command(...)` calls `c.help()` on refusal, which resolves the actor through Herdr).
  - `runMetrics` calls `metrics.Read(c.Factory)` and returns `Refuse("factory metrics: %v", err)` on error (exit 1, empty stdout, error on stderr, `R1.AC4`, `R1.AC5`, `R1.AC6`). On success, it calls `metrics.Format(c.Env.Stdout, rep, metrics.Options{Zone: c.Env.Zone})` with empty stderr (`R4.AC1`, `R4.AC2`).
  - `cli.Main` handles `--factory` (`R4.AC3`), `--help` and `-h` before reading the folder (`R4.AC4`), and unknown flags or positional arguments with exit 2 and usage on stderr (`R4.AC5`). Because `runMetrics` never calls `c.resolveActor()` or `c.Env.Herdr`, any pane or missing pane succeeds with zero Herdr calls (`R1.AC7`, `R4.AC7`). No change to `internal/cli/cli.go` is required because `cli.Env` already carries `Zone *time.Location`.
- `internal/cli/commands.go`, `internal/cli/perm.go`, `internal/cli/help.go`, `internal/cli/help_test.go`: register `metricsCommand`, add `"metrics": {anyone}` to `permissions`, add `{"metrics", "factory metrics"}` to `examples`, and add `"metrics"` to all six roles in `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` (`R4.AC6`).

### Shared files and merge order

| File | Also touched by | Merge order |
| --- | --- | --- |
| `internal/round/*` (imported, not modified by B) | Created by A (`factory-status`); imported by B, C (`factory-checks`), D (`factory-close`) | **A merges first.** B merges A's branch before implementing. |
| `internal/cli/commands.go`, `perm.go`, `help.go`, `help_test.go` | A (`factory-status`), B (`factory-metrics`), C (`factory-checks`), D (`factory-close`) | **A merges first**, then B merges A's branch and adds `metrics` alongside `status` and `view`. |
| Existing `*_test.go` files of stage 1 | M (`one-marker`, unifying `// clock-bound`) | **Independent.** B modifies only `help_test.go`, which has no sleep or duration constants. Any fail-safe test deadline in B's new tests carries `// clock-bound`. |

## Options Considered

1. **Dedicated `internal/metrics` package vs placing metrics inside `internal/round` or `internal/cli`.**
   - Chosen: dedicated `internal/metrics` package with `Read`, `Compute`, and `Format`.
   - Alternative rejected: placing metrics computation inside `internal/cli/metrics.go` would prevent `factory-close` (D) from calling `metrics.Read` and `metrics.Format` directly in-process when generating the closing retrospective, forcing a subprocess call instead. Putting formatting inside `internal/round` would bloat the shared reader package with report layout logic unrelated to `status`, `approve`, or `preflight`.
2. **Using `Run: runMetrics` directly vs wrapping with `command(runMetrics)` in `internal/cli`.**
   - Chosen: `Run: runMetrics` directly, matching `logVerify`, `version`, `status`, and `view`.
   - Alternative rejected: wrapping with `command(...)` calls `c.help()` -> `c.resolveActor()` on a refusal, which invokes Herdr when `HERDR_PANE_ID` is a foreign pane and would violate `R1.AC7` (zero external processes and zero Herdr calls).
3. **Golden-fixture plus conditional differential test for `R4.AC1` vs unconditional `scripts/metrics.py` invocation.**
   - Chosen: pin the exact expected Markdown report of the `board-views` fixture round in `Europe/Rome` as a golden constant in `internal/metrics/metrics_test.go`, and also execute `scripts/metrics.py` against the generated views whenever `../../scripts/metrics.py` exists on disk.
   - Alternative rejected: unconditionally executing `scripts/metrics.py` in the proof would break `walden verify factory-metrics` at final delivery once item E deletes `scripts/metrics.py`.

## Simplicity And Elegance Review

- **Zero changes to `internal/board`, `internal/eventlog`, `internal/view`, `internal/round`, or `internal/cli/cli.go`.** Reusing `internal/round`'s `Open`, `ReadLog`, `RequireClean`, `FeatureLabel`, and `ParseTime` plus `view.MachineZone` and the existing `cli.Env.Zone` keeps the feature self-contained in two production files (`internal/metrics/metrics.go` and `internal/cli/metrics.go`) plus four 1-line registrations in `internal/cli`.
- **Single-pass computation over folded state and events.** `Compute` reads decisions, questions, and item rounds from `board.State` and collects `item.added` timestamps plus `step.done`/`step.blocked` counts in one linear pass over `Snapshot.Events`. No Markdown parsing, no regular expressions on prose, and no second file read.
- **Minimal test seams.** Only `Options.Zone` (already plumbed through `cli.Env.Zone`) is injected; `metrics.Read` takes a folder path directly, so every other criterion is tested with `t.TempDir()`, `t.Setenv()`, and `herdrtest.Fake`.

## Failure Modes And Tradeoffs

- **Corrupt complete line in `board/events.jsonl` (`R1.AC5`).** Unlike `factory status` (which continues and shows corrupt lines under Attention), `factory metrics` refuses with exit 1 and names the offending line and `factory log verify`, because numeric retrospective totals computed over a broken log would silently misreport the round. Trailing cut bytes without a newline are still safely ignored (`R1.AC3`).
- **Missing `board/events.jsonl` in a 0.3.1 factory (`R1.AC2`).** A factory folder with `team.tsv` and no `board/events.jsonl` exits 0 with the zero-event report; Markdown boards are never read as a fallback.
- **Parity check after `scripts/metrics.py` removal (`R4.AC1`).** While `scripts/metrics.py` exists (through item B's merge), the test proves live byte-for-byte differential parity against `scripts/metrics.py` on the generated views of the `board-views` fixture round. Once item E deletes `scripts/metrics.py`, the same test continues asserting byte-for-byte equality against the pinned golden report so `walden verify factory-metrics` stays green at final delivery.
- **Updating `internal/cli/help_test.go` (`R4.AC6`).** Adding `"metrics"` to `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` touches a file covered by `factory-commands`, making `factory-commands` evidence stale until the final verify chain runs on the integrated release branch (same tradeoff accepted in `factory-status`).

## Verification Plan

Verification runs at three levels, with no whole-suite run inside individual task proofs (the full suite runs once at integration):

1. **Package unit tests (`internal/metrics/metrics_test.go`, inner loop, `go test -count=1 -v -run ... ./internal/metrics`):**
   - Log reading and failure modes: ignores absent or conflicting Markdown boards (`R1.AC1`), missing and 0-byte `board/events.jsonl` produce the exact zero-event report (`R1.AC2`), trailing cut bytes ignored (`R1.AC3`), missing or directory `team.tsv` refused (`R1.AC4`), malformed JSON line and invalid state transition refused naming line number and `factory log verify` (`R1.AC5`), unreadable `board/events.jsonl` directory refused (`R1.AC6`).
   - Round summary: log span across autumn DST fallback in `Europe/Rome` (`2026-10-25`) and single-event `0.0 hours.` (`R2.AC1`); operator decisions (`as recommended`, `changed`, standalone `decision` by operator and assistant) and open questions (`blocking`, `non-blocking`, `decided by default`) (`R2.AC2`); odd and even answer-wait medians and maximum (`R2.AC3`); omission of answer-timing line when zero questions are answered (`R2.AC4`).
   - Per-item table and totals: `item.added` ordering, dropped items, feature labels, round-step exclusion (`R3.AC1`); `First log`, first-of-two `merge.requested`, absent `merge.requested` (`—`), and spring-forward DST span (`R3.AC2`); exact-ID `DONE`/`BLOCKED` counts across `A1`/`A10`/`BA1` excluding `step.paused` (`R3.AC3`); all six review-round / clean-delta-pass cases including `round 0` delta and `nit`-only delta (`R3.AC4`); finding severity sums unaffected by `finding.closed`/`finding.left` and excluding `nit` (`R3.AC5`); summary lines matching item-table column sums while excluding `integration` round-step findings, plus footer note (`R3.AC6`); carried poison prose ignored in all fields (`R3.AC7`).
   - Report layout and parity: exact `board-views` fixture round in `Europe/Rome` (`_ "time/tzdata"`) matching the pinned golden report byte for byte, plus live differential comparison against `scripts/metrics.py` on generated views when `../../scripts/metrics.py` exists (`R4.AC1`), and injected `Europe/Rome` vs `UTC` shifting displayed `HH:MM` without changing computed hours (`R4.AC2`).
2. **CLI integration tests (`internal/cli/metrics_test.go` and `internal/cli/help_test.go`, inner loop, `go test -count=1 -v -run ... ./internal/cli`):**
   - Lock-free read-only execution while `syscall.Flock` holds `state/events.lock`, comparing file paths, sizes, and modification times before and after and asserting zero calls to `herdrtest.Fake` (`R1.AC7`).
   - Refusals (`R1.AC4`, `R1.AC5`, `R1.AC6`) exit 1 with empty stdout and expected stderr words.
   - `--factory <folder>` overrides executable parent folder (`R4.AC3`); `--help` and `-h` exit 0 even with missing `--factory` (`R4.AC4`); `--json`, `--unknown`, and positional `extra` exit 2 with usage on stderr (`R4.AC5`); `factory --help` and `factory help <role>` for all six roles list `metrics` with a valid example (`R4.AC6`); agent pane, foreign pane, and unset `HERDR_PANE_ID` all exit 0 with identical stdout and zero Herdr calls (`R4.AC7`).
3. **Built-binary end-to-end test (`TestMetrics_EndToEnd_Binary` in `internal/cli/metrics_test.go`, checkpoint):**
   - Builds `./cmd/factory` into `t.TempDir()`, runs `factory metrics --factory <dir>` from another working directory (`R4.AC3`), runs child processes with `TZ=UTC` and `TZ=Asia/Tokyo` asserting byte-identical stdout (`R4.AC2`), verifies empty stderr and byte-for-byte fixture output (`R4.AC1`), and verifies factory folder files are untouched while `state/events.lock` is held (`R1.AC7`).
4. **Static hygiene guards:**
   - `gofmt -l .` clean, `go vet ./...` passes, stdlib-only check via `go list -deps` (`NFR1`), no tracked binary, no private paths (`C5`), and timing guard accepting `// clock-bound` (`NFR2`).

### Testability Matrix

**Mode:** review of the drafted design. **Language and tooling:** Go 1.22 (stdlib only; `testing`, `t.TempDir()`, `t.Setenv()`, `time/tzdata`, `syscall.Flock`, `internal/herdr/herdrtest`). **Footprint:** `internal/cli/commands.go`, `internal/cli/perm.go`, `internal/cli/help.go`, `internal/cli/help_test.go`, `internal/cli/cli.go`, `internal/view/zone.go`, `internal/round` (from `factory-status`), plus new files `internal/metrics/metrics.go`, `internal/metrics/metrics_test.go`, `internal/cli/metrics.go`, `internal/cli/metrics_test.go`.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | `metrics.Read` + `Format` on factory with `board/events.jsonl` and absent, then conflicting, Markdown boards | Rendered Markdown stdout | Literal counts and timestamps from `board/events.jsonl` alone | example | inner loop | none |
| `R1.AC2` | `factory metrics` on folder with `team.tsv` and missing, then 0-byte, `board/events.jsonl` | Exit code, stdout, stderr | Exit 0, empty stderr, exact zero-event Markdown report | example | inner loop | none |
| `R1.AC3` | `metrics.Read` + `Format` before and after appending 30 cut bytes without newline to valid log | Exit code and stdout | Exit 0, stdout byte-identical to clean log | example | inner loop | none |
| `R1.AC4` | `factory metrics --factory <dir>` on folder without `team.tsv` and with directory `team.tsv` | Exit code, stdout, stderr | Exit 1, empty stdout, stderr names `<dir>` and `team.tsv` | example | inner loop | none |
| `R1.AC5` | `factory metrics` on log with malformed JSON on line 3 and unknown-item `step.done` on line 4 | Exit code, stdout, stderr | Exit 1, empty stdout, stderr names line number and `factory log verify` | example | inner loop | none |
| `R1.AC6` | `factory metrics` when `board/events.jsonl` is a directory | Exit code, stdout, stderr | Exit 1, empty stdout, stderr names `board/events.jsonl` | example | inner loop | none |
| `R1.AC7` | `factory metrics` with `herdrtest.Fake` while test holds `syscall.Flock` on `state/events.lock` | Exit code, folder tree snapshot (paths, sizes, mtimes), fake Herdr calls | Exit 0, identical tree snapshot, 0 Herdr calls | example | inner loop | none (platform control: `syscall.Flock` and existing `cli.Env.Herdr`) |
| `R2.AC1` | `metrics.Compute` + `Format` in `Europe/Rome` across autumn DST fallback (`00:30Z` to `02:30Z`), and on 1-event log | `- Log from ...` line | Literal `2026-10-25 02:30 to 2026-10-25 03:30: 2.0 hours.` and `0.0 hours.` | example | inner loop | `Options.Zone` seam (accepted) |
| `R2.AC2` | `metrics.Compute` + `Format` on log with 2 answered questions, 2 standalone decisions, 1 open blocking (with default), 2 open non-blocking (1 with default) | `- Operator: ...` line | Literal `4 decisions recorded: 1 as recommended, 1 changed. Still open: 1 blocking, 2 non-blocking questions, 1 of them decided by default.` | example | inner loop | none |
| `R2.AC3` | `metrics.Compute` + `Format` on 3 answered questions (0.5 h, 1.0 h, 6.0 h), then adding a 4th (2.0 h) | `- Answers of the operator: ...` line | Literal `3 timed; ... 1.0 hours, ... 6.0 hours.` and `4 timed; ... 1.5 hours, ... 6.0 hours.` | example | inner loop | none |
| `R2.AC4` | `metrics.Compute` + `Format` on log with 2 standalone decisions and 1 open question | Rendered Markdown lines | Zero lines starting with `- Answers of the operator:` | example | inner loop | none |
| `R3.AC1` | `metrics.Compute` + `Format` on log adding `B`, `A` (distinct feature, dropped), `E` (maintenance), plus `integration` and `test` round steps | Table header and item rows | Exact header and 3 rows in order `B`, `A`, `E` with expected feature labels | example | inner loop | none |
| `R3.AC2` | `metrics.Compute` + `Format` on item with 2 `merge.requested`, item with none, and item crossing spring-forward DST in `Europe/Rome` | `First log`, `Ready`, `Hours` cells | First ready timestamp and `4.5`, `—`/`—`, and true UTC `2.0` across DST | example | inner loop | `Options.Zone` seam (accepted) |
| `R3.AC3` | `metrics.Compute` + `Format` on items `A1` (5 `step.done`, 5 `review.round`, 1 `step.blocked`, 2 `step.paused`), `A10`, and `BA1` | `DONE` and `BLOCKED` cells | `A1` shows `10`/`1`; `A10` and `BA1` keep separate counts | example | inner loop | none |
| `R3.AC4` | `metrics.Compute` + `Format` on item with 6 rounds covering `round 0` finding, `round 0` clean delta, `round 1` finding, `round 2` delta finding, `round 3` delta nit, `round 4` clean delta | `Review rounds` and `Delta passes` cells | `5` and `1` | example | inner loop | none |
| `R3.AC5` | `metrics.Compute` + `Format` on item with 1 blocker, 2 major, 3 minor, 2 nit across 2 rounds followed by `finding.closed` and `finding.left` | `Blocker`, `Major`, `Minor` cells | `1`, `2`, `3` unchanged by close/leave and excluding `nit` | example | inner loop | none |
| `R3.AC6` | `metrics.Compute` + `Format` on items `A` (`0/1/2`, 1 clean delta), `B` (`1/1/1`, 0 clean deltas), and `integration` review (`0/0/1`) | Summary lines and footer below table | `1 blocker, 2 major, 3 minor.`, `1. One that finds something...`, blank line, exact footer | example | inner loop | none |
| `R3.AC7` | `metrics.Compute` + `Format` on two logs differing only by embedded closing lines, ready phrases, and decision marks in carried text | Rendered Markdown stdout | Byte-identical output | example | inner loop | none |
| `R4.AC1` | `factory metrics` in `Europe/Rome` on the `board-views` fixture round | Stdout and stderr | Empty stderr; stdout equals pinned golden report byte for byte (and live `scripts/metrics.py` output while present) | differential | inner loop | `Options.Zone` seam (accepted) |
| `R4.AC2` | Injected `Europe/Rome` vs `UTC` in-process, plus built binary child processes with `TZ=UTC` and `TZ=Asia/Tokyo` | Stdout of both pairs | Injected zone shifts `HH:MM` with identical hours; child processes produce byte-identical stdout | end-to-end | checkpoint | `Options.Zone` seam + child-process `TZ` check because Go caches `time.Local` per process (accepted) |
| `R4.AC3` | `factory metrics --factory <other>` with `Exe` pointing elsewhere and from another working directory | Exit code and stdout | Exit 0, report matches `<other>/board/events.jsonl` | example | inner loop | none |
| `R4.AC4` | `factory metrics --help` and `-h`, including with `--factory <missing>` | Exit code, stdout, stderr | Exit 0, stdout starts with `usage: factory metrics`, empty stderr | example | inner loop | none |
| `R4.AC5` | `factory metrics --json`, `--unknown`, and `extra` | Exit code, stdout, stderr | Exit 2, empty stdout, stderr names problem and `usage: factory metrics` | example | inner loop | none |
| `R4.AC6` | `factory --help` and `factory help <role>` for all 6 roles | Stdout and `--help` check on each example | All 6 roles and `factory --help` list `metrics` with valid example | example | inner loop | none |
| `R4.AC7` | `factory metrics` with `HERDR_PANE_ID` set to agent pane, foreign pane `w9:p9`, and unset | Exit code, stdout, fake Herdr calls | All 3 exit 0 with identical stdout and 0 Herdr calls | example | inner loop | none |

#### Gap lines

- `R2.AC1`, `R3.AC2`, `R4.AC1`, `R4.AC2`: controllability gap on the machine local time zone (`/etc/localtime`). Proposed change: accept `Zone *time.Location` in `internal/metrics/metrics.go#Options` (defaulting to `view.MachineZone()` when `nil`), wired from existing `internal/cli/cli.go#Env.Zone`, and import `_ "time/tzdata"` in tests for `Europe/Rome`. **Accepted.**
- `R4.AC2`: Go caches `time.Local` once per process, so proving independence from the caller's `TZ` environment variable cannot be observed purely in-process. Proposed change: run two child processes of the built `factory` binary with `TZ=UTC` and `TZ=Asia/Tokyo` in `TestMetrics_EndToEnd_Binary` (`internal/cli/metrics_test.go`, checkpoint loop) and assert byte-identical stdout. **Accepted.**

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `internal/metrics` (`Read` delegating to `internal/round.Open`, `ReadLog`, `RequireClean`), `internal/cli/metrics.go` (`runMetrics` without `command(...)` wrapper); unit, CLI, and lock-held tests (`R1.AC1`–`R1.AC7`) |
| `R2` | `internal/metrics` (`Compute` log span, `State.Decisions`/`State.Questions` counters, sorted `AnswerWaits`; `Format` UTC hours and local timestamps) (`R2.AC1`–`R2.AC4`) |
| `R3` | `internal/metrics` (`Compute` single-pass item counts, `round.FeatureLabel`, first `merge.requested`, clean-delta classifier, severity sums, table totals; `Format` 12-column table and footer) (`R3.AC1`–`R3.AC7`) |
| `R4` | `internal/metrics` (`Format` exact layout, `Options.Zone`/`view.MachineZone`), `internal/cli` (`metrics.go`, `commands.go`, `perm.go`, `help.go`, `help_test.go`), built-binary `TZ` test (`R4.AC1`–`R4.AC7`) |
| `NFR1` | Go 1.22 stdlib only (`go.mod` no `require`), `gofmt -l .`, `go vet ./...`, `go list -deps`, `go test ./...` |
| `NFR2` | Deterministic fixture logs, injected `Options.Zone` (`time/tzdata`), zero whole-second sleeps, `// clock-bound` marker for any fail-safe test deadline |
| `NFR3` | Lock-free `round.ReadLog()`, `runMetrics` without Herdr or subprocesses, tree snapshot and `syscall.Flock` test (`R1.AC7`, `R4.AC4`) |
| `NFR4` | `round.Open`, `ReadLog`, and `RequireClean` error forwarding through `Refuse`, plus `cli.Main` wrong-call handling (`R1.AC4`, `R1.AC5`, `R1.AC6`, `R4.AC5`) |
| `C1` | Reuses `internal/round` (from `factory-status`), `internal/board`, `internal/view.MachineZone`, and `internal/cli` without modifying them |
| `C2` | Zero external dependencies in `go.mod` and no committed compiled binary |
| `C3` | Existing `scripts/metrics.py`, `tests/metrics.test.sh`, templates, roles, and docs left untouched; `tests/lint.sh` and existing Go tests stay green |
| `C4` | `.walden/specs/factory-metrics-and-lifecycle/` is not modified |
| `C5` | Prose follows technical-writing and unslop rules; zero private paths, host names, LAN addresses, vendor names, or local factory scripts in tracked files |
