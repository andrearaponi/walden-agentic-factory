---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-12T00:05:35Z
last_modified: 2026-12-12T00:05:35Z
approved_fingerprint: sha256:60b83b7d7194f19520c7b93f606cdc8c95bf608a01e5cc3833c1a7401a4336bb
source_design_approved_at: 2026-12-11T23:10:56Z
source_design_fingerprint: sha256:dfc36ecff4867ac140eb037c44ca6e72e985706b091f52fd6aaf9d5c12c54397
---

# Implementation Plan

Conventions of every task below:

- **Starting point and dependencies.** Before Task 1, merge item A's branch (`factory-status`, at `7b66f55` after review fixes, providing `internal/round` plus A's registrations in `internal/cli` and `internal/git`) into `wt/walden-factory/factory-checks` with `git merge --no-ff`, and record the merge on both boards with `bin/factory note`.
- **Shared files with A, B, D, and M.**
  - `internal/round/*`: owned by A, imported read-only by C (aliased as `roundpkg` in `internal/cli/approve.go` to avoid colliding with `func round` in `review_test.go`).
  - `internal/cli/{cli.go,commands.go,perm.go,help.go,help_test.go,harness_test.go}`: shared with A (merges first), B, and D; `perm.go` uses `const specRole = "spec"` to avoid colliding with `func spec` in `approve_test.go`.
  - `internal/git/{git.go,git_test.go}`: shared with A (`HeadCommit`) and C (6 `--no-optional-locks` helpers); D places its 8 git helpers (`StatusWithUntracked`, etc.) in separate `internal/git/close.go` / `close_test.go` with disjoint exported symbols.
  - `internal/cli/merge_test.go` and `internal/cli/help_test.go`: coordinated `C2` updates (`TestCommands_R2_AC4_OnlyTheAssistant`, `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun`, `TestCommands_R12_AC2_TheCommandToRunInstead`); `factory-commands` evidence is re-verified at final verify.
  - `internal/cli/approve_test.go`: untouched by C (avoids overlap with M `one-marker`); all new `approve` tests go in `internal/cli/approve_checks_test.go`.
  - Never modify `internal/board`, `internal/eventlog`, `internal/view`, `internal/herdr`, `internal/round`, `scripts/approve.sh`, `scripts/preflight-delivery.sh`, `scripts/validate-ci-walden.sh`, `tests/approve.test.sh`, `tests/preflight.test.sh`, or `CHANGELOG.md` (record the changelog line in C's board under Implementation).
- **Test naming and non-vacuous proofs.** Each acceptance criterion has a dedicated Go test named `TestChecks_R<n>_AC<m>_<ShortName>` (trailing underscore separates `AC1_` from `AC10_`), verified with `go test -count=1 -v -run '^TestChecks_R<n>_AC<m>_'` matching `--- PASS: TestChecks_R<n>_AC<m>_`. Expected values are hand-written literals, never computed by the code under test.
- **Read-only, determinism, and timing.** Every test uses `t.TempDir()`, offline fakes/stub scripts, zero network access, and zero `time.Sleep` calls. Any `time.Second`, `time.Minute`, or `time.Hour` constant in new or modified `*_test.go` files carries `// clock-bound`. No task runs `tests/run.sh` or `go test ./...` (the full suite runs once at integration).

- [x] 1. Extend `internal/git` with `--no-optional-locks` helpers and `internal/walden` + `waldentest` with `ReleaseCheck`, `Validate`, `Version`, and `LookPath`
  - Requirements: `R3.AC2`, `R3.AC6`, `R4.AC2`, `R4.AC3`, `R4.AC4`, `R6.AC3`, `R6.AC4`, `R6.AC5`, `R6.AC7`, `NFR1`, `NFR2`, `NFR3`, `C5`
  - Design: Architecture ("Extended Walden port (`internal/walden` and `internal/walden/waldentest`)", "Read-only git helpers (`internal/git/git.go`)"), Options Considered (3)
  - Notes: Add `ShortHead`, `StatusPorcelain`, `TrackedFiles`, `LastCommitForPath`, `RevListCount`, and `DiffNamesExcluding` to `internal/git/git.go` (every command passing `--no-optional-locks`, tested in `internal/git/git_test.go` including unchanged `.git/index` mtime and leading status columns). Extend `internal/walden/walden.go` with `ErrUnavailable`, `CLI.Path`, and `Client` methods `ReleaseCheck` (single shared `bytes.Buffer` for stdout/stderr), `Validate` (`CI=true`, `validate <feature> --all --json`), `Version`, and `LookPath`. Extend `internal/walden/waldentest/fake.go` with `Result{Out, OK, Err}`, `Call.Binary`, `Call.CI`, `Unavailable`, `PathBinary`, `ReleaseChecks` (keyed by feature / `""` for `--all`), `Validations` (keyed by feature), and `Versions` (keyed by binary with `""` fallback), preserving `Call` zero values for `"status"`/`"approve"`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_GitReadOnlyHelpers$", "./internal/git"]
      expect_output: "--- PASS: TestChecks_GitReadOnlyHelpers"
    - command: ["go", "test", "-count=1", "-v", "-run", "^(TestChecks_WaldenCLI_ReleaseCheckAndLookPath|TestCommands_C3_WaldenCLI)$", "./internal/walden"]
      expect_output: "--- PASS: TestChecks_WaldenCLI_ReleaseCheckAndLookPath"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_WaldenCLI_ValidateAndVersion$", "./internal/walden"]
      expect_output: "--- PASS: TestChecks_WaldenCLI_ValidateAndVersion"
    - command: ["go", "test", "-count=1", "-v", "-run", "^(TestChecks_WaldenFake_Extensions|TestCommands_NFR2_WaldenFake)$", "./internal/walden/waldentest"]
      expect_output: "--- PASS: TestChecks_WaldenFake_Extensions"

- [x] 2. Implement `internal/checks` input validators and pure-Go OpenTelemetry spool writer
  - Requirements: `R8.AC1`, `R8.AC6`, `R8.AC7`, `NFR1`, `NFR2`, `NFR3`, `NFR4`, `C1`, `C6`
  - Design: Architecture ("Input validators (`internal/checks/validate_input.go`)", "Telemetry spool writer (`internal/checks/telemetry.go`)"), Options Considered (5)
  - Notes: Create `internal/checks/validate_input.go` (`ValidFeatureName`, `ValidVersion`) and `internal/checks/telemetry.go` (`Span`, `TelemetryEnabled` delegating to `round.Folder.TelemetryEnabled()`, `ItemOfWorktree` returning `""` early on empty `worktreeTop`, checking `os.Stat` + `IsRegular()` on `board/events.jsonl` before `ReadLog()`, iterating `[]board.Worktree` for exact `wt.Repo == repo && path.Clean(filepath.ToSlash(wt.Path)) == "wt/"+repo+"/"+name` with zero cross-repo basename fallback, `NewSpanID`, and `EmitSpan`). `EmitSpan` returns immediately when disabled, omits empty-string optional attributes, serializes `start`/`end` as exact microsecond `json.Number` (`fmt.Sprintf("%d.%06d", us/1e6, us%1e6)` clamped `>= 0` and `end >= start`), checks `os.Stat(absFactory)` is a directory before `os.MkdirAll` (so missing `--factory` warns on `stderr` without creating the directory), appends via `os.O_WRONLY|os.O_APPEND|os.O_CREATE` in one `f.Write`, and prints `"factory telemetry: cannot write state/telemetry: ..."` on I/O error. Contract check switched to `internal/telemetry.ParseLine` and `ExportPass` in stage-4 revision `telemetry-out` (task 10).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_InputValidators$", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_InputValidators"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_Telemetry_DisabledAndItemLookup$", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_Telemetry_DisabledAndItemLookup"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_Telemetry_EmitAndSpoolContract$", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_Telemetry_EmitAndSpoolContract"
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestChecks_R8_AC7_", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R8_AC7_"
      covers: ["R8.AC7"]

- [x] 3. Implement `internal/checks` delivery preflight core (`R3`, `R4`)
  - Requirements: `R3.AC1`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R3.AC6`, `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC4`, `R4.AC5`, `NFR1`, `NFR2`, `NFR3`, `NFR4`, `NFR5`, `C1`, `C5`, `C6`
  - Design: Architecture ("Delivery preflight (`internal/checks/preflight.go`, `delivery.go`)", steps 1–5 and 7), Options Considered (1)
  - Notes: Implement `PreflightOptions` (`Factory`, `Worktree`, `Features`, `All`, `Walden`, `Home`, `User`, `Now`, `Stdout`, `Stderr`) and `Preflight`: Step 1 rejects `opts.Worktree == ""`, `opts.All && len(opts.Features) > 0`, or invalid `ValidFeatureName` with exit 2 BEFORE arming telemetry; deferred `delivery.preflight` span emission using `opts.Now` and `ItemOfWorktree` (reading solely from `board/events.jsonl`, ignoring conflicting `board/STATUS.md`, omitting `item`/`factory.item.id` for `_integration` and external repos); Step 2 worktree validation (`TopLevel`, `ShortHead`, `Head`); Step 3 uncommitted check (up to 8 paths, continues remaining checks); Step 4 pure-Go tracked-file scan (`absFactory != "/"`, dot-file skip in `bin/`, missing `bin/` -> 0 scripts, `os.Lstat` skip on deleted/symlinked tracked files, NUL binary skip, sorted hits capped at 20 + `…` at 220 B, `bin/<name>` token boundaries and tracked/skill exceptions); Step 5 Walden evidence (`--all` without specs, `LookPath`/`ReleaseCheck` error -> exit 2, `afterEvidence` diff up to 5 files at 260 B). Verify read-only & lock-free execution under `syscall.Flock` on `state/events.lock` for both disabled and enabled telemetry (`R3.AC6`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R3_AC1_", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R3_AC1_"
      covers: ["R3.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R3_AC2_", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R3_AC2_"
      covers: ["R3.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R3_AC3_", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R3_AC3_"
      covers: ["R3.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R3_AC4_", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R3_AC4_"
      covers: ["R3.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R3_AC5_", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R3_AC5_"
      covers: ["R3.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R3_AC6_", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R3_AC6_"
      covers: ["R3.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R4_AC1_", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R4_AC1_"
      covers: ["R4.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R4_AC2_", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R4_AC2_"
      covers: ["R4.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R4_AC3_", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R4_AC3_"
      covers: ["R4.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R4_AC4_", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R4_AC4_"
      covers: ["R4.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R4_AC5_", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R4_AC5_"
      covers: ["R4.AC5"]

- [x] 4. Implement `checks/*.delivery.sh` runner, raw-byte sanitizer (`internal/checks/delivery.go`), and `delivery.preflight` telemetry span proofs
  - Requirements: `R5.AC1`, `R5.AC2`, `R5.AC3`, `R5.AC4`, `R5.AC5`, `R8.AC1`, `R8.AC4`, `R8.AC5`, `R8.AC6`, `NFR1`, `NFR2`, `NFR3`, `NFR4`, `NFR5`, `C3`, `C6`
  - Design: Architecture ("Delivery preflight (`internal/checks/preflight.go`, `delivery.go`)", step 6), Options Considered (2)
  - Notes: Implement `internal/checks/delivery.go` and connect it to `Preflight` step 6: treat missing `checks/` as zero checks; sort `!strings.HasPrefix(name, ".") && strings.HasSuffix(name, ".delivery.sh")` in ASCII byte order; treat non-regular files and non-`*exec.ExitError` start failures as unchecked (exit 2); capture stdout+stderr via `os.CreateTemp("", "factory-preflight-*")` passed directly to `cmd.Stdout`/`cmd.Stderr` (never via Go pipes, always removed immediately after reading so orphaned background children never block `cmd.Wait()`); sanitize raw bytes (strip `0x00..0x08`, `0x0B..0x1F`, `0x7F`, keep `0x80..0xFF` non-UTF-8 intact, cap at 20,000 bytes, `bytes.TrimRight(sanitized, "\n")` before splitting); format exit 1 findings (300 B reason / default reason, lines 2..12 at 220 B, `and M more line(s)`), exit != 0/1 unchecked (up to 4 lines on stderr), and finding precedence (exit 1 over exit 2). In `TestChecks_R5_AC5_`, isolate `TMPDIR` via `t.Setenv("TMPDIR", scratch)`, verify zero leftover temp files, and terminate the spawned background PID in `t.Cleanup`. With step 6 connected, prove `delivery.preflight` telemetry (`R8.AC1`, `R8.AC4` including exit-2 unchecked via a delivery check exiting 3 with `--all`, `R8.AC5`, and `R8.AC6`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R5_AC1_", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R5_AC1_"
      covers: ["R5.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R5_AC2_", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R5_AC2_"
      covers: ["R5.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R5_AC3_", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R5_AC3_"
      covers: ["R5.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R5_AC4_", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R5_AC4_"
      covers: ["R5.AC4"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestChecks_R5_AC5_", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R5_AC5_"
      covers: ["R5.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R8_AC1_PreflightDisabled$", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R8_AC1_PreflightDisabled"
      covers: ["R8.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R8_AC4_", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R8_AC4_"
      covers: ["R8.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R8_AC5_", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R8_AC5_"
      covers: ["R8.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R8_AC6_PreflightUnwritable$", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R8_AC6_PreflightUnwritable"
      covers: ["R8.AC6"]

- [x] 5. Implement CI-version validation and `GoInstaller` (`internal/checks/validate.go`)
  - Requirements: `R6.AC1`, `R6.AC2`, `R6.AC3`, `R6.AC4`, `R6.AC5`, `R6.AC6`, `R6.AC7`, `NFR1`, `NFR2`, `NFR3`, `NFR4`, `C5`
  - Design: Architecture ("CI-version validation (`internal/checks/validate.go`)")
  - Notes: Implement `ErrGoUnavailable`, `Installer`, `GoInstaller`, `ValidateCIOptions`, and `ValidateCI`: Step 1 validates `opts.Version` (if non-empty and `!ValidVersion(opts.Version)`, exit 2 BEFORE checking `.walden/specs` or workflows) and `opts.Worktree` directory, returning 0 when `.walden/specs` is absent; Step 2 walks `.github/workflows` sorted by slash-separated relative path (`sort.Strings`), rejecting untrusted workflow pins with leading `-` module or invalid `pinnedVer`; Step 3 reuses cached `<factory>/tools/walden-<ver>/walden` or invokes `Installer.Install` (test `GoInstaller` offline with a stub `go` script verifying `GOBIN`, `GOFLAGS=-mod=mod`, `tools/walden-<ver>.log`, and `ErrGoUnavailable` before creating `tools/`), falling back to `LookPath()` + `Version()` (error -> `""`) with `NOT the CI's version` warning, or exit 2 when unavailable; Step 4 validates sorted non-dot directories under `.walden/specs/` (failing closed on leading `-` dir names and `Validate` `err != nil`, passing `CI=true`, 12-line cap per failure, summary line with `?` outside git); Step 5 verifies read-only worktree snapshot and zero `state/events.lock` contention under `syscall.Flock`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R6_AC1_", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R6_AC1_"
      covers: ["R6.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R6_AC2_", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R6_AC2_"
      covers: ["R6.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R6_AC3_", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R6_AC3_"
      covers: ["R6.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R6_AC4_", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R6_AC4_"
      covers: ["R6.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R6_AC5_", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R6_AC5_"
      covers: ["R6.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R6_AC6_", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R6_AC6_"
      covers: ["R6.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R6_AC7_", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R6_AC7_"
      covers: ["R6.AC7"]

- [x] 6. Extend `factory approve` in `internal/cli` for holding `spec`, `--feature`, `internal/round`, and `walden.approve` telemetry
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R1.AC4`, `R1.AC5`, `R1.AC6`, `R1.AC7`, `R1.AC8`, `R1.AC9`, `R1.AC10`, `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `R2.AC5`, `R2.AC6`, `R2.AC7`, `R2.AC8`, `R2.AC9`, `R2.AC10`, `R8.AC1`, `R8.AC2`, `R8.AC3`, `R8.AC6`, `NFR2`, `NFR3`, `NFR4`, `C1`, `C2`, `C5`, `C6`
  - Design: Architecture ("Extended `factory approve` (`internal/cli/approve.go`, `perm.go`, `help.go`)"), Options Considered (4)
  - Notes: Update `internal/cli/approve.go` (importing `internal/round` as `roundpkg`), `internal/cli/perm.go` (`const specRole = "spec"`, `permissions["approve"] = []string{assistant, specRole}`), `internal/cli/help.go` (`ofRole[specRole]["approve"]` without `--by`), and `internal/cli/merge_test.go` (`TestCommands_R2_AC4_OnlyTheAssistant` per `C2`). Leave `internal/cli/approve_test.go` untouched and place all new tests in `internal/cli/approve_checks_test.go`. Implement all 17 pipeline steps: `--feature` validated via `checks.ValidFeatureName`, deferred `walden.approve` telemetry armed after steps 1–3 (using `c.Env.Now`, `walden.feature` populated from `s.item.Feature` right after step 7 when omitted, absolute `filepath.EvalSymlinks(w.dir)` falling back to `w.dir` and full `commit_sha` populated only after steps 10–11 in lowest sorted `w.repo` order or specific failing worktree, stripping `"factory: "`/`"factory approve: "`/`"REFUSED "` for `approve.reason`), `spec` holder check (`s.item.Step.Holder == c.actor.name`), `roundpkg.Open`/`ReadLog`/`RequireClean`, `ownWorktree` across all 3 phases, `requirements` without round 0 checking disk existence in every worktree of `<item>`, `a.feature == a.item.Feature` guard on `answerQuestions`, skipping `answerQuestions`/`promptOrchestrator` for `spec`, and confirmation stdout naming item, feature, phase, and that nothing was committed.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R1_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R1_AC1_"
      covers: ["R1.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R1_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R1_AC2_"
      covers: ["R1.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^(TestChecks_R1_AC3_|TestCommands_R2_AC4_OnlyTheAssistant$)", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R1_AC3_"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R1_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R1_AC4_"
      covers: ["R1.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R1_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R1_AC5_"
      covers: ["R1.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R1_AC6_", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R1_AC6_"
      covers: ["R1.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R1_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R1_AC7_"
      covers: ["R1.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R1_AC8_", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R1_AC8_"
      covers: ["R1.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R1_AC9_", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R1_AC9_"
      covers: ["R1.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R1_AC10_", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R1_AC10_"
      covers: ["R1.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R2_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R2_AC1_"
      covers: ["R2.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R2_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R2_AC2_"
      covers: ["R2.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R2_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R2_AC3_"
      covers: ["R2.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R2_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R2_AC4_"
      covers: ["R2.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R2_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R2_AC5_"
      covers: ["R2.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R2_AC6_", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R2_AC6_"
      covers: ["R2.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R2_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R2_AC7_"
      covers: ["R2.AC7"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestChecks_R2_AC8_", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R2_AC8_"
      covers: ["R2.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R2_AC9_", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R2_AC9_"
      covers: ["R2.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R2_AC10_", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R2_AC10_"
      covers: ["R2.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R8_AC1_ApproveDisabled$", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R8_AC1_ApproveDisabled"
      covers: ["R8.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R8_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R8_AC2_"
      covers: ["R8.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R8_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R8_AC3_"
      covers: ["R8.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R8_AC6_ApproveUnwritable$", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R8_AC6_ApproveUnwritable"
      covers: ["R8.AC6"]

- [x] 7. Wire `factory preflight` and `factory validate-ci` in `internal/cli`, update `help_test.go`, and verify CLI forwarding, help, and caller access
  - Requirements: `R4.AC5`, `R6.AC6`, `R7.AC1`, `R7.AC2`, `R7.AC3`, `R7.AC4`, `R8.AC5`, `C2`, `C5`
  - Design: Architecture ("CLI wiring and `factory-commands` test coordination (`internal/cli`)", "Shared files and merge order")
  - Notes: Add `GoInstaller checks.Installer` to `Env` in `internal/cli/cli.go`, add `internal/cli/preflight.go` (validating non-empty `<worktree>`, `--all` vs feature args, and `checks.ValidFeatureName` via `Wrong(...)` so usage is printed on stderr, forwarding `c.Env.Now`, `c.Env.Walden`, `Stdout`, `Stderr` with zero Herdr calls) and `internal/cli/validate_ci.go` (validating `c.arg(1)` via `checks.ValidVersion` -> `Wrong(...)` whenever `len(c.Args) == 2`, explicitly rejecting empty string `""`, forwarding `c.Env.GoInstaller`, `c.Env.Walden`, `Stdout`, `Stderr` with zero Herdr calls), register both in `commands.go`, `perm.go` (`anyone`), and `help.go` (examples `factory preflight wt/app/feat-a --all` and `factory validate-ci wt/app/feat-a`), and update `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` and `TestCommands_R12_AC2_TheCommandToRunInstead` in `internal/cli/help_test.go` (`C2`). Add `internal/cli/checks_test.go` proving: CLI `R4.AC5` wrong-arg rejections (`<wt> feat-a --all`, `<wt> -- -bad`, `<wt> a/b` exiting 2 with `usage: factory preflight` on stderr and zero Walden/delivery calls), CLI `R6.AC6` invalid-arg rejections (`<wt> ""`, `../evil`, `.`, `..`, `a/b`, `-- -flag`, and missing/non-dir `<wt>` exiting 2 with error on stderr and zero install/Walden calls), `--help`/`-h` (`R7.AC1`), `factory --help` + `factory help <role>` for all 6 roles (`R7.AC2`), any-pane/foreign-pane/no-pane access with zero Herdr calls plus explicit `c.Env.Now`, `c.Env.Walden`, and `c.Env.GoInstaller` forwarding (`R7.AC3`), wrong calls exit 2 (`R7.AC4`), and CLI `factory preflight` rejected arguments emitting zero `delivery.preflight` spans (`R8.AC5`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R4_AC5_CLIPreflightWrongArgs$", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R4_AC5_CLIPreflightWrongArgs"
      covers: ["R4.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R6_AC6_CLIValidateCIInvalidArgs$", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R6_AC6_CLIValidateCIInvalidArgs"
      covers: ["R6.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R7_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R7_AC1_"
      covers: ["R7.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^(TestChecks_R7_AC2_|TestCommands_R11_AC5_OnlyWhatTheRoleMayRun$|TestCommands_R11_AC4_HelpWithExamples$|TestCommands_R12_AC2_TheCommandToRunInstead$)", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R7_AC2_"
      covers: ["R7.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R7_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R7_AC3_"
      covers: ["R7.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R7_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R7_AC4_"
      covers: ["R7.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R8_AC5_CLIPreflightRejected$", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_R8_AC5_CLIPreflightRejected"
      covers: ["R8.AC5"]

- [x] 8. Prove built-binary end-to-end execution and enforce Go tree hygiene and lint guards
  - Requirements: `NFR1`, `NFR2`, `NFR3`, `NFR4`, `NFR5`, `C1`, `C2`, `C3`, `C4`, `C5`, `C6`
  - Design: Verification Plan ("Built-binary end-to-end test", "Static hygiene guards")
  - Notes: Add `TestChecks_EndToEnd_Binary` in `internal/cli/checks_test.go` building `./cmd/factory` into `t.TempDir()`, running real `factory approve` (as holding `spec` with `--feature`), `factory preflight` (clean, dirty, local-path leak, real `checks/*.delivery.sh`, and stub `walden` on `PATH` with stale evidence), and `factory validate-ci` (workflow pin + cached binary + stub `walden` verifying `CI=true`), verifying read-only tree snapshots when telemetry is disabled, valid `walden.approve` and `delivery.preflight` spool spans when telemetry is enabled (parsed via `internal/telemetry.ParseLine` in stage-4 revision `telemetry-out`, task 10), and exit codes 0, 1, and 2. Enforce `gofmt`, `go vet`, stdlib-only dependencies (`go.mod` zero `require`, `./cmd/factory` depends on `internal/checks`), `// clock-bound` and no `time.Sleep` across all new/modified test files (including `internal/cli/harness_test.go`), absence of legacy stage-2 `bin/` script literals and bare legacy script names in non-test Go files, no tracked compiled binary, and `bash tests/lint.sh`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_EndToEnd_Binary$", "./internal/cli"]
      expect_output: "--- PASS: TestChecks_EndToEnd_Binary"
      timeout: 5m
    - command: ["sh", "-c", "for p in internal/checks internal/cli/preflight.go internal/cli/validate_ci.go; do [ -e \"$p\" ] || { echo \"missing $p\"; exit 1; }; done; out=$(gofmt -l .) && [ -z \"$out\" ] && go vet ./... && echo 'checks gofmt and go vet: clean' || { printf '%s\\n' \"$out\"; exit 1; }"]
      expect_output: "checks gofmt and go vet: clean"
    - command: ["sh", "-c", "! grep -qE '^[[:space:]]*require([[:space:]]|$)' go.mod || { echo 'go.mod has require'; exit 1; }; cmd_deps=$(go list -deps ./cmd/factory) || exit 1; printf '%s\\n' \"$cmd_deps\" | grep -qx 'github.com/andrearaponi/walden-agentic-factory/internal/checks' || { echo 'cmd/factory does not depend on internal/checks'; exit 1; }; out=$(go list -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' ./internal/checks ./cmd/factory) || exit 1; bad=$(printf '%s\\n' \"$out\" | grep -v '^github.com/andrearaponi/walden-agentic-factory' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'checks: standard library only'"]
      expect_output: "checks: standard library only"
    - command: ["sh", "-c", "files='internal/checks internal/git/git_test.go internal/walden/walden_test.go internal/walden/waldentest/fake_test.go internal/cli/approve_checks_test.go internal/cli/checks_test.go internal/cli/harness_test.go internal/cli/help_test.go internal/cli/merge_test.go'; for f in $files; do [ -e \"$f\" ] || { echo \"missing $f\"; exit 1; }; done; sleeps=$(grep -rn 'time\\.Sleep' --include='*_test.go' $files); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; if [ -n \"$sleeps\" ]; then printf '%s\\n' \"$sleeps\"; exit 1; fi; hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' $files); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'checks timing: clean'"]
      expect_output: "checks timing: clean"
    - command: ["sh", "-c", "all='internal/checks internal/cli/preflight.go internal/cli/validate_ci.go internal/cli/approve_checks_test.go internal/cli/checks_test.go'; for f in $all; do [ -e \"$f\" ] || { echo \"missing $f\"; exit 1; }; done; hits=$(grep -rnE 'approve[.]sh|preflight-delivery[.]sh|validate-ci-walden[.]sh' --include='*.go' internal/checks internal/cli/preflight.go internal/cli/validate_ci.go); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '_test\\.go:' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; binhits=$(grep -rnE 'bin/(close|metrics|status|view|approve|preflight-delivery|validate-ci-walden)[.]' --include='*.go' $all internal/cli/approve.go); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; if [ -n \"$binhits\" ]; then printf '%s\\n' \"$binhits\"; exit 1; fi; files=$(git ls-files) || exit 1; if printf '%s\\n' \"$files\" | grep -qxE 'factory|scripts/factory|bin/factory|cmd/factory/factory'; then echo 'a built binary is tracked'; exit 1; fi; echo 'checks hygiene: clean'"]
      expect_output: "checks hygiene: clean"
    - command: ["sh", "-c", "for p in internal/checks internal/cli/preflight.go internal/cli/validate_ci.go; do [ -e \"$p\" ] || { echo \"missing $p\"; exit 1; }; done; bash tests/lint.sh"]
      expect_output: "0 failed"

- [x] 9. Recognize the skill repository via `SKILL.md` + `cmd/factory/` without `scripts/factory-init.sh` (revision `setup-out`)
  - Requirements: `R3.AC4`, `C1`
  - Design: Architecture (revision `setup-out`, "Delivery preflight (`internal/checks/preflight.go`, `delivery.go`)" step 4), Testability Matrix (`R3.AC4`), Shared files
  - Notes: Update `internal/checks/preflight.go` (`R3.AC4`) from `isSkill := trackedSet["scripts/factory-init.sh"]` to `isSkill := trackedSet["scripts/factory-init.sh"] || (trackedSet["SKILL.md"] && hasCmdFactory)` so `factory preflight` continues to recognize the skill repository once `scripts/factory-init.sh` is removed while keeping legacy skill trees recognized and non-skill repositories that track `SKILL.md` without `cmd/factory/` refused. Add exact-anchored test `TestChecks_R3_AC4_SkillRepoWithoutFactoryInit` in `internal/checks/preflight_test.go` (using generic `tool.sh` example script names in stage-4 revision `telemetry-out`, task 10). Keep `TestChecks_R3_AC4_BinScriptTokenAndSkillExceptions` green and do not edit `internal/checks/telemetry.go` (delegated to `internal/spool` by `factory-lock`). Mark any duration constant in `*_test.go` with `// clock-bound`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R3_AC4_SkillRepoWithoutFactoryInit$", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R3_AC4_SkillRepoWithoutFactoryInit"
      covers: ["R3.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestChecks_R3_AC4_BinScriptTokenAndSkillExceptions$", "./internal/checks"]
      expect_output: "--- PASS: TestChecks_R3_AC4_BinScriptTokenAndSkillExceptions"
      covers: ["R3.AC4"]
    - command: ["sh", "-c", "out=$(gofmt -l internal/checks) && [ -z \"$out\" ] && go vet ./internal/checks && echo 'internal/checks: gofmt and go vet clean' || { printf '%s\\n' \"$out\"; exit 1; }"]
      expect_output: "internal/checks: gofmt and go vet clean"
      covers: ["C1"]

- [ ] 10. Switch `factory-checks` telemetry and preflight tests to `internal/telemetry` and generic helper script names (revision `telemetry-out`)
  - Requirements: `R3.AC4`, `R8.AC2`, `R8.AC4`, `C6`
  - Design: Architecture (revision `telemetry-out`), Verification Plan, Testability Matrix (`R3.AC4`, `R8.AC2`, `R8.AC4`)
  - Notes: Update `internal/checks/preflight_test.go` (`TestChecks_R3_AC4_BinScriptTokenAndSkillExceptions` and `TestChecks_R3_AC4_SkillRepoWithoutFactoryInit`) replacing removed telemetry script example names with generic `tool.sh` (`bin/tool.sh`, `scripts/tool.sh`, `combined-tool.sh`, `sbin/tool.sh.old`, `<factory>/bin/tool.sh`) alongside `bin/factory` and `bin/helper.sh`. Update `internal/checks/telemetry_test.go` (`TestChecks_Telemetry_EmitAndSpoolContract`, `R8.AC4`) to validate spool lines with `internal/telemetry.ParseLine` and `internal/telemetry.ExportPass` (`Options.Sources: []telemetry.Source{}`) against `telemetrytest.NewCollector(t)`. Update `internal/cli/approve_checks_test.go` (`TestChecks_R8_AC2_ApproveTelemetrySpans`, carrying round 0 finding 0.4) to validate every emitted `walden.approve` spool line with `internal/telemetry.ParseLine`. Update `internal/cli/checks_test.go` (`TestChecks_EndToEnd_Binary`) to replace the `python3 -B` spool check with `internal/telemetry.ParseLine`. Mark any `time.(Second|Minute|Hour)` literal with `// clock-bound`.
  - Verification:
    - command: ["sh", "-c", "if grep -rnE 'python3|telemetry_record|telemetry[.]py' internal/checks/preflight_test.go internal/checks/telemetry_test.go internal/cli/approve_checks_test.go internal/cli/checks_test.go; then exit 1; fi; grep -q 'telemetry\\.ParseLine' internal/checks/telemetry_test.go && grep -q 'Sources:' internal/checks/telemetry_test.go && grep -q 'telemetry\\.ParseLine' internal/cli/approve_checks_test.go && grep -q 'telemetry\\.ParseLine' internal/cli/checks_test.go && echo 'factory-checks tests switched to internal/telemetry'"]
      expect_output: "factory-checks tests switched to internal/telemetry"
      covers: ["R3.AC4", "R8.AC2", "R8.AC4", "C6"]
    - command: ["sh", "-c", "! grep -qE 'python3|telemetry_record|telemetry[.]py' internal/checks/preflight_test.go internal/checks/telemetry_test.go || exit 1; go test -count=1 -v -run '^(TestChecks_R3_AC4_|TestChecks_Telemetry_EmitAndSpoolContract$|TestChecks_R8_AC4_)' ./internal/checks && echo 'internal/checks telemetry-out proofs: pass'"]
      expect_output: "internal/checks telemetry-out proofs: pass"
      covers: ["R3.AC4", "R8.AC4", "C6"]
      timeout: 5m
    - command: ["sh", "-c", "grep -q 'telemetry\\.ParseLine' internal/cli/approve_checks_test.go && ! grep -q 'telemetry_record' internal/cli/checks_test.go || exit 1; go test -count=1 -v -run '^(TestChecks_R8_AC2_ApproveTelemetrySpans$|TestChecks_EndToEnd_Binary$)' ./internal/cli && out=$(gofmt -l internal/checks internal/cli) && [ -z \"$out\" ] && go vet ./internal/checks ./internal/cli && echo 'factory-checks CLI telemetry-out proofs: pass'"]
      expect_output: "factory-checks CLI telemetry-out proofs: pass"
      covers: ["R8.AC2", "C6"]
      timeout: 5m
