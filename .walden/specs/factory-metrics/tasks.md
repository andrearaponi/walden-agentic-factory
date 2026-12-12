---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-12T00:05:35Z
last_modified: 2026-12-12T00:05:35Z
approved_fingerprint: sha256:a6ec863a42616f6e6113f40d807968b873782ccb5e9354ecebfe3de13dec0b3c
source_design_approved_at: 2026-12-11T23:10:57Z
source_design_fingerprint: sha256:5caad5fe020f1c87eaf66fce31151804e674ce40009818f26ff010e95b5a88c7
---

# Implementation Plan

Conventions of every task below:

- **Starting point and dependency.** This plan starts on the implementation of `factory-status` (item A): merge A's branch into this worktree with `git merge --no-ff` before task 1 and record the merge on both boards. `internal/round` (`Open`, `ReadLog`, `RequireClean`, `FeatureLabel`, `ParseTime`) and A's registrations in `internal/cli` come from there.
- **Files.** New: `internal/metrics/metrics.go`, `internal/metrics/metrics_test.go` (plus optional `internal/metrics/testdata/`), `internal/cli/metrics.go`, and `internal/cli/metrics_test.go`. Updated: `internal/cli/commands.go`, `internal/cli/perm.go`, `internal/cli/help.go`, and `internal/cli/help_test.go` (`TestCommands_R11_AC5_OnlyWhatTheRoleMayRun`). Never modify `internal/board`, `internal/eventlog`, `internal/view`, `internal/round`, `internal/cli/cli.go`, `scripts/metrics.py`, `tests/metrics.test.sh`, `.walden/specs/factory-metrics-and-lifecycle/`, or `CHANGELOG.md` (write the changelog line in the item's board under Implementation).
- **Review round 0 notes incorporated:**
  - *0.1 (`TestMetrics_EndToEnd_Binary` time zone):* Compare both `TZ=UTC` and `TZ=Asia/Tokyo` child-process runs against a hand-written expected report whose displayed timestamps use `view.MachineZone()` (matching `TestWait_R9_AC1_MachineZone` in `internal/cli/inbox_test.go`, including the positive control confirming that the chosen `TZ` changes `time.Local` away from `view.MachineZone()`), never hardcoding `Europe/Rome` for the built binary so the test works both locally and on UTC CI.
  - *0.2 (`Compute` invalid-timestamp handling):* Whenever `round.ParseTime(at)` returns `false` on any event, question, or merge timestamp (for example, a regex-valid but calendar-invalid timestamp such as `2026-99-99T00:00:00.000Z` that passes `board.DecodeLine` and `board.Apply`), `Compute` returns a non-nil error naming the invalid timestamp and `factory log verify`, instead of formatting zero `time.Time{}` (`0001-01-01 00:00`). Cover this case in `TestMetrics_R1_AC5_`.
  - *0.3 (`R4.AC1` fixture log without touching `internal/view` or naming removed scripts):* Construct (or store under `internal/metrics/testdata/`) the 63-event `board-views` fixture log directly inside `internal/metrics` without modifying `internal/view` (preserving `board-views` task 7's history guard). Optionally verify its generated views via exported `view.Render` against `../../internal/view/testdata/round/kept/`. Pin the expected Markdown report in `Europe/Rome` (`_ "time/tzdata"`) as a hand-written golden constant, and when `../../scripts/metrics.py` exists on disk also run a live differential check by copying it into a scratch path built with `filepath.Join(dir, "bin", "metrics.py")` so no tracked file contains a literal path to the legacy binary name.
- **Test naming and non-vacuous proofs.** Each criterion has a Go test function named `TestMetrics_R<n>_AC<m>_<ShortName>` in `internal/metrics` or `internal/cli` (with trailing underscore keeping `AC1_` separate from `AC10_`), verified with `go test -count=1 -v -run '^TestMetrics_R<n>_AC<m>_'` matching `--- PASS: TestMetrics_R<n>_AC<m>_`. Expected values are hand-written literals (or `view.MachineZone()` formatting of known fixed instants in `TestMetrics_EndToEnd_Binary`), never computed by `internal/metrics`.
- **Read-only and timing.** Every test runs in `t.TempDir()`, builds any binary into `t.TempDir()`, makes zero network calls, and never calls `time.Sleep`. Any `time.Second`, `time.Minute`, or `time.Hour` constant in `internal/metrics/*_test.go`, `internal/cli/metrics_test.go`, or `internal/cli/help_test.go` (such as an expected wait duration or fail-safe test deadline) carries `// clock-bound`. No task runs `tests/run.sh` or `go test ./...` (the full suite runs once at integration).

- [x] 1. Implement `internal/metrics` log reading, invalid-timestamp handling, and round summary (`Read`, `Compute`, `Format`)
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R1.AC4`, `R1.AC5`, `R1.AC6`, `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `NFR1`, `NFR2`, `NFR4`, `C1`, `C2`
  - Design: Architecture ("Shared reader reuse (`internal/round`)", "Metrics computation and formatting (`internal/metrics`)")
  - Notes: Create `internal/metrics/metrics.go` and `internal/metrics/metrics_test.go`. `Read(dir)` delegates to `round.Open`, `ReadLog`, and `RequireClean`, then calls `Compute(snap)`. `Compute(snap)` returns an error naming the bad timestamp and `factory log verify` whenever `round.ParseTime` returns `false` (finding 0.2), computes `LogStart`/`LogEnd`, decision/open-question counters, and sorted UTC `AnswerWaits`. `Format(w, rep, opts)` defaults `opts.Zone` to `view.MachineZone()` and formats the header, log span (UTC hours `%.1f`, local `YYYY-MM-DD HH:MM`), operator summary, and optional answer-wait median/longest line (omitted when 0 answered). Tests import `_ "time/tzdata"` for `Europe/Rome` DST checks.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestMetrics_R1_AC1_", "./internal/metrics"]
      expect_output: "--- PASS: TestMetrics_R1_AC1_"
      covers: ["R1.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestMetrics_R1_AC2_", "./internal/metrics"]
      expect_output: "--- PASS: TestMetrics_R1_AC2_"
      covers: ["R1.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestMetrics_R1_AC3_", "./internal/metrics"]
      expect_output: "--- PASS: TestMetrics_R1_AC3_"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestMetrics_R1_AC4_", "./internal/metrics"]
      expect_output: "--- PASS: TestMetrics_R1_AC4_"
      covers: ["R1.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestMetrics_R1_AC5_", "./internal/metrics"]
      expect_output: "--- PASS: TestMetrics_R1_AC5_"
      covers: ["R1.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestMetrics_R1_AC6_", "./internal/metrics"]
      expect_output: "--- PASS: TestMetrics_R1_AC6_"
      covers: ["R1.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestMetrics_R2_AC1_", "./internal/metrics"]
      expect_output: "--- PASS: TestMetrics_R2_AC1_"
      covers: ["R2.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestMetrics_R2_AC2_", "./internal/metrics"]
      expect_output: "--- PASS: TestMetrics_R2_AC2_"
      covers: ["R2.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestMetrics_R2_AC3_", "./internal/metrics"]
      expect_output: "--- PASS: TestMetrics_R2_AC3_"
      covers: ["R2.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestMetrics_R2_AC4_", "./internal/metrics"]
      expect_output: "--- PASS: TestMetrics_R2_AC4_"
      covers: ["R2.AC4"]

- [x] 2. Implement per-item table, review/delta/severity totals, and golden/differential fixture parity in `internal/metrics`
  - Requirements: `R3.AC1`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R3.AC6`, `R3.AC7`, `R4.AC1`, `NFR2`
  - Design: Architecture ("Metrics computation and formatting (`internal/metrics`)"), Options Considered (item 3), Verification Plan
  - Notes: Complete `Compute` and `Format` for the 12-column per-item table (`item.added` order including dropped items, excluding round steps, `round.FeatureLabel`, first `merge.requested`, UTC `Hours`, exact-ID `DONE`/`BLOCKED` excluding `step.paused`, clean delta classifier `delta && round != 0 && blocker+major+minor+nit == 0`, severity sums unaffected by close/leave and excluding `nit`), summary lines equal to item-table column sums, footer note, and carried-prose immunity. For `R4.AC1` (finding 0.3), build or store the 63-event `board-views` fixture log inside `internal/metrics` without modifying `internal/view`, compare against the pinned `Europe/Rome` golden report byte for byte, and conditionally diff against `../../scripts/metrics.py` when present on disk using `filepath.Join(dir, "bin", "metrics.py")`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestMetrics_R3_AC1_", "./internal/metrics"]
      expect_output: "--- PASS: TestMetrics_R3_AC1_"
      covers: ["R3.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestMetrics_R3_AC2_", "./internal/metrics"]
      expect_output: "--- PASS: TestMetrics_R3_AC2_"
      covers: ["R3.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestMetrics_R3_AC3_", "./internal/metrics"]
      expect_output: "--- PASS: TestMetrics_R3_AC3_"
      covers: ["R3.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestMetrics_R3_AC4_", "./internal/metrics"]
      expect_output: "--- PASS: TestMetrics_R3_AC4_"
      covers: ["R3.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestMetrics_R3_AC5_", "./internal/metrics"]
      expect_output: "--- PASS: TestMetrics_R3_AC5_"
      covers: ["R3.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestMetrics_R3_AC6_", "./internal/metrics"]
      expect_output: "--- PASS: TestMetrics_R3_AC6_"
      covers: ["R3.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestMetrics_R3_AC7_", "./internal/metrics"]
      expect_output: "--- PASS: TestMetrics_R3_AC7_"
      covers: ["R3.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestMetrics_R4_AC1_", "./internal/metrics"]
      expect_output: "--- PASS: TestMetrics_R4_AC1_"
      covers: ["R4.AC1"]

- [x] 3. Wire `factory metrics` in `internal/cli`, register permissions and role help, and verify CLI refusals and lock-free read-only execution
  - Requirements: `R1.AC2`, `R1.AC4`, `R1.AC5`, `R1.AC6`, `R1.AC7`, `R4.AC3`, `R4.AC4`, `R4.AC5`, `R4.AC6`, `R4.AC7`, `NFR3`, `NFR4`, `C1`, `C3`
  - Design: Architecture ("CLI integration (`internal/cli`)", "Shared files and merge order"), Options Considered (item 2), Verification Plan ("CLI integration tests")
  - Notes: Add `internal/cli/metrics.go` (`Run: runMetrics` directly, never wrapped in `command(...)`, passing `metrics.Options{Zone: c.Env.Zone}` and refusing via `Refuse("factory metrics: %v", err)`), register `metricsCommand` in `internal/cli/commands.go`, add `"metrics": {anyone}` in `internal/cli/perm.go`, add `{"metrics", "factory metrics"}` in `internal/cli/help.go`, and update `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` in `internal/cli/help_test.go`. Add `internal/cli/metrics_test.go` proving: (1) `TestMetrics_CLI_RefusalsAndEmpty` covering CLI empty-round behavior (`R1.AC2`), CLI refusals for missing/non-factory folder (`R1.AC4`), corrupt complete line (`R1.AC5`), and unreadable log (`R1.AC6`) exiting 1 with empty stdout and expected stderr words (plus `c.Env.Zone` forwarding in `runMetrics`); (2) lock-free read-only execution under `syscall.Flock` on `state/events.lock` with 0 `herdrtest.Fake` calls on both success and foreign-pane refusal (`R1.AC7`); (3) `--factory` (`R4.AC3`), `--help`/`-h` (`R4.AC4`), wrong calls exit 2 (`R4.AC5`), `factory --help` and `factory help <role>` for all 6 roles alongside `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` (`R4.AC6`), and any-pane / foreign-pane / no-pane access (`R4.AC7`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestMetrics_CLI_RefusalsAndEmpty$", "./internal/cli"]
      expect_output: "--- PASS: TestMetrics_CLI_RefusalsAndEmpty"
      covers: ["R1.AC2", "R1.AC4", "R1.AC5", "R1.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestMetrics_R1_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestMetrics_R1_AC7_"
      covers: ["R1.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestMetrics_R4_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestMetrics_R4_AC3_"
      covers: ["R4.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestMetrics_R4_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestMetrics_R4_AC4_"
      covers: ["R4.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestMetrics_R4_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestMetrics_R4_AC5_"
      covers: ["R4.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^(TestMetrics_R4_AC6_|TestCommands_R11_AC5_OnlyWhatTheRoleMayRun$)", "./internal/cli"]
      expect_output: "--- PASS: TestMetrics_R4_AC6_"
      covers: ["R4.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestMetrics_R4_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestMetrics_R4_AC7_"
      covers: ["R4.AC7"]

- [x] 4. Prove built-binary `TZ` independence and end-to-end execution, and enforce Go hygiene and lint guards
  - Requirements: `R4.AC2`, `NFR1`, `NFR2`, `NFR3`, `C2`, `C3`, `C4`, `C5`
  - Design: Verification Plan ("Built-binary end-to-end test", "Static hygiene guards")
  - Notes: Add `TestMetrics_R4_AC2_` in `internal/metrics/metrics_test.go` (proving `Europe/Rome` vs `UTC` shifts displayed `HH:MM` while keeping computed hours unchanged) and `TestMetrics_EndToEnd_Binary` in `internal/cli/metrics_test.go` (building `./cmd/factory` into `t.TempDir()`, proving `TZ=UTC` and `TZ=Asia/Tokyo` child runs with a `time.Local` positive control both match a hand-written expected report using `view.MachineZone()` per finding 0.1, checking `--factory` from another cwd, empty stderr, and read-only folder snapshot while `state/events.lock` is held). Verify stdlib-only dependencies (`go.mod` has no `require` and `./cmd/factory` imports `internal/metrics`), `gofmt -l .`, `go vet ./...`, timing guard (`// clock-bound` across `internal/metrics`, `internal/cli/metrics_test.go`, and `internal/cli/help_test.go`), absence of any literal path to the removed legacy script in metrics files, no tracked compiled binary, and `bash tests/lint.sh`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestMetrics_R4_AC2_", "./internal/metrics"]
      expect_output: "--- PASS: TestMetrics_R4_AC2_"
      covers: ["R4.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestMetrics_EndToEnd_Binary$", "./internal/cli"]
      expect_output: "--- PASS: TestMetrics_EndToEnd_Binary"
      covers: ["R4.AC2"]
      timeout: 5m
    - command: ["sh", "-c", "! grep -qE '^[[:space:]]*require([[:space:]]|$)' go.mod || { echo 'go.mod has require'; exit 1; }; cmd_deps=$(go list -deps ./cmd/factory) || exit 1; printf '%s\\n' \"$cmd_deps\" | grep -qx 'github.com/andrearaponi/walden-agentic-factory/internal/metrics' || { echo 'cmd/factory does not depend on internal/metrics'; exit 1; }; out=$(go list -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' ./internal/metrics ./cmd/factory) || exit 1; bad=$(printf '%s\\n' \"$out\" | grep -v '^github.com/andrearaponi/walden-agentic-factory' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'metrics: standard library only'"]
      expect_output: "metrics: standard library only"
    - command: ["sh", "-c", "test -f internal/metrics/metrics.go && test -f internal/cli/metrics.go && test -f internal/cli/metrics_test.go || { echo 'missing metrics sources'; exit 1; }; out=$(gofmt -l .) && [ -z \"$out\" ] && go vet ./... && echo 'metrics gofmt and go vet: clean' || { printf '%s\\n' \"$out\"; exit 1; }"]
      expect_output: "metrics gofmt and go vet: clean"
    - command: ["sh", "-c", "test -f internal/metrics/metrics_test.go && test -f internal/cli/metrics.go && test -f internal/cli/metrics_test.go || { echo 'missing metrics tests'; exit 1; }; sleeps=$(grep -rn 'time\\.Sleep' --include='*_test.go' internal/metrics internal/cli/metrics_test.go internal/cli/help_test.go); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; if [ -n \"$sleeps\" ]; then printf '%s\\n' \"$sleeps\"; exit 1; fi; hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' internal/metrics internal/cli/metrics_test.go internal/cli/help_test.go); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; legacy=$(grep -rnE 'bin/metrics[.]py' internal/metrics internal/cli/metrics.go internal/cli/metrics_test.go); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; if [ -n \"$legacy\" ]; then printf '%s\\n' \"$legacy\"; exit 1; fi; files=$(git ls-files) || exit 1; if printf '%s\\n' \"$files\" | grep -qxE 'factory|scripts/factory|bin/factory|cmd/factory/factory'; then echo 'a built binary is tracked'; exit 1; fi; echo 'metrics hygiene: clean'"]
      expect_output: "metrics hygiene: clean"
    - command: ["sh", "-c", "test -f internal/metrics/metrics.go && test -f internal/cli/metrics.go || { echo 'missing metrics sources'; exit 1; }; bash tests/lint.sh"]
      expect_output: "0 failed"
