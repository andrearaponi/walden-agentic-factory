---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-12T12:09:01Z
last_modified: 2026-12-12T12:09:01Z
approved_fingerprint: sha256:e3494981f0deb999a28beb5310d710d34850273acef6cc64e96b9a19ce892985
source_design_approved_at: 2026-12-12T11:39:31Z
source_design_fingerprint: sha256:246a9cd6b340d4cb1982d48f72710a9f036ea69fb74b3df2d505a1d9248dbba3
---

# Implementation Plan

Conventions of every task below:

- **Starting point and dependencies.** Before Task 1, merge item A's branch (`factory-status`, providing `internal/round`) and item B's branch (`factory-metrics`, providing `factory metrics` in `internal/cli` for `R2.AC6`, `R2.AC7`, and `TestClose_EndToEnd_Binary`) into `wt/walden-factory/factory-close` with `git merge --no-ff` once each has `DONE <item> implementation`, and record each merge on both boards. Item D does **not** depend on item C (`factory-checks`): D's 8 git helpers live in new `internal/git/close.go` with exported names disjoint from C (`StatusWithUntracked` vs C's `StatusPorcelain`).
- **Files.** New: `internal/git/close.go`, `internal/git/close_test.go`, `internal/closing/*.go`, `internal/closing/*_test.go`, `internal/cli/close.go`, and `internal/cli/close_test.go`. Updated: `internal/cli/commands.go`, `internal/cli/perm.go`, `internal/cli/help.go`, and `internal/cli/help_test.go` (`TestCommands_R11_AC5_OnlyWhatTheRoleMayRun`). Never modify `internal/board`, `internal/eventlog`, `internal/view`, `internal/herdr`, `internal/round`, `internal/git/git.go`, `internal/git/git_test.go`, `internal/cli/cli.go`, `scripts/close.py`, `tests/close.test.sh`, stage-0 specs (`script-event-hooks`, `agent-session-tracing`, `factory-metrics-and-lifecycle`), or `CHANGELOG.md` (record the changelog line in the item's board under Implementation).
- **Test naming and non-vacuous proofs.** Each acceptance criterion has a dedicated Go test named `TestClose_R<n>_AC<m>_<ShortName>` (with trailing underscore keeping `AC1_` separate from `AC10_`), run with `go test -count=1 -v -run '^TestClose_R<n>_AC<m>_'` and matching `--- PASS: TestClose_R<n>_AC<m>_`. Expected values are hand-written literals (or `view.MachineZone()` formatting of known instants in `TestClose_EndToEnd_Binary`), never computed by the code under test.
- **Read-only, determinism, and timing.** Every test uses `t.TempDir()`, local bare git repositories, zero network access, and zero `time.Sleep` calls (restoring any `chmod 000`/`555` permissions in `t.Cleanup`). Every `time.Second`, `time.Minute`, or `time.Hour` constant in new or modified `*_test.go` files carries `// clock-bound`. No task runs `tests/run.sh` or `go test ./...` (the whole suite runs once at integration).

- [x] 1. Add close-specific git helpers in `internal/git/close.go`
  - Requirements: `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R3.AC9`, `R4.AC8`, `R4.AC10`, `NFR1`, `NFR2`, `NFR3`
  - Design: Architecture ("Package layout and boundaries", "Git helpers (`internal/git/close.go`)"), Options Considered (2)
  - Notes: Add `internal/git/close.go` and `internal/git/close_test.go` in `package git` without editing `git.go` or `git_test.go`. Implement `Fetch(ctx, dir, remote)` (`git -C <dir> fetch -q -- <remote>`, `Stdin: nil`, `GIT_TERMINAL_PROMPT=0`, `Setpgid: true`, `syscall.Kill(-pid, syscall.SIGKILL)` + reap on `ctx.Done()`), `WorktreeList(dir)`, `SymbolicRefShort(dir, ref)` (`ErrNotFound` on exit 1), `StatusWithUntracked(dir, ignored)` (`--porcelain --untracked-files=normal`, adding `--ignored` when true, trimming only trailing newline, preserving leading status columns), `AheadCount(dir, base)`, `OverlookedCount(dir)` (`ls-files -v` counting `'S'` and `'a'..'z'`), `WorktreeRemove(checkout, path)` (`worktree remove -- <path>`, never `--force`), and `DeleteBranch(checkout, branch)` (`branch -q -D -- <branch>`).
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCloseGit_Fetch$", "./internal/git"]
      expect_output: "--- PASS: TestCloseGit_Fetch"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCloseGit_WorktreeListAndSymbolicRef$", "./internal/git"]
      expect_output: "--- PASS: TestCloseGit_WorktreeListAndSymbolicRef"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCloseGit_StatusWithUntracked$", "./internal/git"]
      expect_output: "--- PASS: TestCloseGit_StatusWithUntracked"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCloseGit_AheadAndOverlooked$", "./internal/git"]
      expect_output: "--- PASS: TestCloseGit_AheadAndOverlooked"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCloseGit_WorktreeRemoveAndDeleteBranch$", "./internal/git"]
      expect_output: "--- PASS: TestCloseGit_WorktreeRemoveAndDeleteBranch"

- [x] 2. Implement `internal/closing` validation, checkout discovery, path scrubbing, and artifact keeping
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R1.AC4`, `R1.AC5`, `R1.AC6`, `R1.AC7`, `R1.AC8`, `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `R2.AC5`, `R2.AC6`, `R2.AC7`, `R2.AC8`, `NFR1`, `NFR2`, `NFR3`, `C1`, `C4`
  - Design: Architecture ("Close engine (`internal/closing`)", steps 1–6, "Atomic file helper (`NFR3`)"), Options Considered (1)
  - Notes: Create `internal/closing` (`Options`, `Result`, `Run`, `SlugOf`, `HasAction`, `atomicWrite` with `0o644` temp file + `os.Rename`). Implement step 1 (regular `team.tsv`, `board/` dir, `round.Open`, zero files written and zero telemetry calls on refusal), step 2 (`os.Stat` + `IsRegular` guard before `f.ReadLog()`, no lock, `roundName := f.Round(state)`), step 3 (`--product` -> `state/origin`, `<product>/factory/` dir, `SlugOf`), step 4 (`state/id` 16 lowercase hex chars, `<kept>/.round` conflict guard), step 5 (checkout discovery from `wt/<repo>/<name>` via `git.WorktreeList`, prior `state/close.checkouts`, and `PLAN.md` tables using `strings.TrimPrefix(line, "|")` so `|| \`/path\` |` yields `"a repository"`, written atomically to `state/close.checkouts` before keeping files), and step 6 (longest-first scrubber mapping `f.Dir`, `f.RealDir`, `Factory folder:` line, checkouts + real paths, and `strings.TrimRight(os.Getenv("HOME"), "/")`; keeping/deleting `RETRO.md` with `HasAction` and `PLAN.md`; `Options.Metrics` -> `numbers.txt` or deletion + notice on failure; uncommitted `<product>` reminder). Restore `chmod 555` permissions in `t.Cleanup` in `TestClose_R1_AC8_`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R1_AC1_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R1_AC1_"
      covers: ["R1.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R1_AC2_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R1_AC2_"
      covers: ["R1.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R1_AC3_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R1_AC3_"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R1_AC4_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R1_AC4_"
      covers: ["R1.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R1_AC5_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R1_AC5_"
      covers: ["R1.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R1_AC6_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R1_AC6_"
      covers: ["R1.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R1_AC7_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R1_AC7_"
      covers: ["R1.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R1_AC8_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R1_AC8_"
      covers: ["R1.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R2_AC1_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R2_AC1_"
      covers: ["R2.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R2_AC2_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R2_AC2_"
      covers: ["R2.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R2_AC3_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R2_AC3_"
      covers: ["R2.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R2_AC4_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R2_AC4_"
      covers: ["R2.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R2_AC5_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R2_AC5_"
      covers: ["R2.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R2_AC6_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R2_AC6_"
      covers: ["R2.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R2_AC7_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R2_AC7_"
      covers: ["R2.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R2_AC8_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R2_AC8_"
      covers: ["R2.AC8"]

- [x] 3. Implement `wt/` worktree inspection from `board/events.jsonl`, git state, and live lock holders
  - Requirements: `R3.AC1`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R3.AC6`, `R3.AC7`, `R3.AC8`, `R3.AC9`, `R3.AC10`, `NFR1`, `NFR2`, `NFR3`, `C1`
  - Design: Architecture ("Close engine (`internal/closing`)", steps 7–8)
  - Notes: Scan `wt/<repo>/<name>` in sorted order (entering symlinked `<repo>` and including symlinked `<name>`). Reject links (`EvalSymlinks != <realFactory>/wt/<repo>/<name>`), non-git dirs (`TopLevel`), and standalone `.git` dirs (`R3.AC1`). Fetch at most once per `<repo>` via `Options.Fetch` bounded by `Options.After(60 * time.Second)` (`clocktest.Clock` in tests), printing one warning and continuing on error/timeout (`R3.AC2`, `R3.AC3`). Check `refs/remotes/<remote>/HEAD` (`R3.AC4`), `StatusWithUntracked(path, false)`, `OverlookedCount`, `AheadCount`, and squash detection requiring `err == nil && len(conflicts) == 0 && treeErr == nil && baseTree != "" && mergedTree == baseTree` (`R3.AC5` — include a modify/delete conflict case where `<base>` modifies `f.txt` and `HEAD` deletes `f.txt`, proving it stays needed). Build item ownership guarded by `snap != nil && snap.State != nil` solely from `board/events.jsonl` ignoring `board/STATUS.md` (covering all open phases vs `delivered`/`dropped`, `_` worktrees, lost not-over items vs over-item ownership, plus a direct helper/synthetic-state check for empty phase `"" -> "without a phase"`, `R3.AC6`, `R3.AC7`). Check live locks via `round.ReadLockHead` + `round.ProcessAlive` (`R3.AC8`), list up to 6 ignored paths + `, and <K> more` with `"?"` fallback on error (`R3.AC9`), and print the exact summary line and `--remove-merged` guidance (`R3.AC10`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R3_AC1_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R3_AC1_"
      covers: ["R3.AC1"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestClose_R3_AC2_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R3_AC2_"
      covers: ["R3.AC2"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestClose_R3_AC3_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R3_AC3_"
      covers: ["R3.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R3_AC4_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R3_AC4_"
      covers: ["R3.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R3_AC5_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R3_AC5_"
      covers: ["R3.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R3_AC6_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R3_AC6_"
      covers: ["R3.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R3_AC7_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R3_AC7_"
      covers: ["R3.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R3_AC8_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R3_AC8_"
      covers: ["R3.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R3_AC9_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R3_AC9_"
      covers: ["R3.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R3_AC10_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R3_AC10_"
      covers: ["R3.AC10"]

- [x] 4. Implement two-run confirmation, safe worktree and branch removal, and atomic close state
  - Requirements: `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC4`, `R4.AC5`, `R4.AC6`, `R4.AC7`, `R4.AC8`, `R4.AC9`, `R4.AC10`, `R5.AC1`, `R5.AC2`, `R5.AC3`, `R5.AC4`, `R5.AC5`, `NFR1`, `NFR2`, `NFR3`, `NFR5`, `C1`, `C4`
  - Design: Architecture ("Close engine (`internal/closing`)", steps 7–9), Options Considered (3)
  - Notes: Implement single `checkAgents` using `f.Panes()`, `opts.HerdrEnv`, `opts.Herdr.Agents` bounded by `opts.After(20 * time.Second)` (`clocktest.Clock` in `TestClose_R4_AC4_`, 0 Herdr calls when `panes.tsv` is empty). Gate removal on `opts.RemoveMerged && logReadable && agentsKnown && len(running) == 0`, matching exact `(shown, tip, ignored)` from prior `state/close.list`, retaining unremoved, new, changed, and failed-removal entries in `nextList`, and setting `Result.Unneeded = unneeded - removed`. Implement `stuck(path)` via `syscall.Access` (`R_OK|X_OK`, `W_OK`) walking without following symlinks (allowing empty read-only subdirs and symlinks; restore permissions in `t.Cleanup`). Invoke `opts.WorktreeRemove` (default `git.WorktreeRemove`, never `--force`), compare `evalOrClean(path)` against `evalOrClean` of `git.WorktreeList(checkout)` on error to distinguish halfway unregistration vs clean refusal (`R4.AC9`), and delete local branch via `git.DeleteBranch` only when all `R4.AC10` conditions hold. Atomically write `state/close.list`, `state/closed` (`opts.Now().In(opts.Zone)` independent of `TZ`), and `<product>/.open-rounds` (matching direct and symlink paths, leaving `.open-rounds` untouched if `state/close.list`/`state/closed` fail; for `R5.AC4` test unwritable `<product>` with pre-created writable `<product>/rounds/<slug>`, restoring permissions in `t.Cleanup`). Prove zero `state/events.lock` contention (while holding `syscall.Flock`) and unchanged `board/` files across repeated closes (`R5.AC5`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R4_AC1_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R4_AC1_"
      covers: ["R4.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R4_AC2_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R4_AC2_"
      covers: ["R4.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R4_AC3_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R4_AC3_"
      covers: ["R4.AC3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestClose_R4_AC4_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R4_AC4_"
      covers: ["R4.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R4_AC5_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R4_AC5_"
      covers: ["R4.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R4_AC6_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R4_AC6_"
      covers: ["R4.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R4_AC7_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R4_AC7_"
      covers: ["R4.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R4_AC8_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R4_AC8_"
      covers: ["R4.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R4_AC9_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R4_AC9_"
      covers: ["R4.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R4_AC10_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R4_AC10_"
      covers: ["R4.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R5_AC1_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R5_AC1_"
      covers: ["R5.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R5_AC2_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R5_AC2_"
      covers: ["R5.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R5_AC3_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R5_AC3_"
      covers: ["R5.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R5_AC4_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R5_AC4_"
      covers: ["R5.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R5_AC5_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R5_AC5_"
      covers: ["R5.AC5"]

- [x] 5. Implement post-close telemetry lifecycle and read-only Claude Code open-session reporting
  - Requirements: `R6.AC1`, `R6.AC3`, `R6.AC4`, `R6.AC5`, `R6.AC6`, `R6.AC7`, `R6.AC8`, `R6.AC9`, `NFR1`, `NFR2`, `NFR4`, `NFR5`, `C4`
  - Design: Architecture ("Close engine (`internal/closing`)", step 10), Options Considered (4)
  - Notes: Run step 10 only after step 9 succeeds, writing only to `opts.Stderr` and never altering exit status `0` or `opts.Stdout`. Check `f.TelemetryEnabled()` and `parseOTLPTimeout(f.TelemetrySetting("OTEL_EXPORTER_OTLP_TIMEOUT"))` (default 10000 ms). Emit `round.closed` with `Result.Needed`, `Result.Unneeded` (`unneeded - removed`), and `Result.Removed` (`TestClose_R6_AC1_` proves both `removed == 0` and `--remove-merged` with `removed > 0`, and zero item attribute). Probe `state/telemetry/daemon.lock` read-only (`O_RDONLY` + `syscall.Flock(LOCK_EX|LOCK_NB)`), invoking `--stop` bounded by `otlpTimeout + 15s` via `opts.After` whether enabled or disabled (`R6.AC3`, `R6.AC4`), and returning immediately with 0 calls when disabled and unlocked (`R6.AC5`). Reuse step 7's single Herdr result (zero second Herdr call, zero prompts) with `f.Team()` to scan direct `*.jsonl` files under `CLAUDE_CONFIG_DIR` (expanding leading `~`/`~/`) or `$HOME/.claude/projects` using `bufio.Reader.ReadString('\n')` (covering >64 KB lines and EOF-terminated `cost-state` lines without trailing `\n`) (`R6.AC6`), printing the Herdr-unreachable cost warning only when a `claude` agent is recorded and still proceeding to `--final` (`R6.AC7`). Run `--final` bounded by `otlpTimeout + 5s` via `opts.After` with explicit `os.Pipe()` + `Setpgid: true` + `SIGKILL(-pid)` -> close -> `wg.Wait()` -> reap (`R6.AC8`, verifying child `ESRCH` under `-race`) and stderr-only warning with byte-identical stdout on failure/timeout/missing (`R6.AC9`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC1_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC1_"
      covers: ["R6.AC1"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestClose_R6_AC3_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC3_"
      covers: ["R6.AC3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestClose_R6_AC4_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC4_"
      covers: ["R6.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC5_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC5_"
      covers: ["R6.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC6_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC6_"
      covers: ["R6.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC7_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC7_"
      covers: ["R6.AC7"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestClose_R6_AC8_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC8_"
      covers: ["R6.AC8"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestClose_R6_AC9_", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC9_"
      covers: ["R6.AC9"]

- [x] 6. Wire `factory close` into `internal/cli`, update `assistant` help, and verify CLI flags, caller access, and in-process `factory metrics`
  - Requirements: `R1.AC1`, `R2.AC6`, `R2.AC7`, `R6.AC2`, `R7.AC1`, `R7.AC2`, `R7.AC3`, `R7.AC4`, `C1`, `C2`, `C4`
  - Design: Architecture ("CLI integration (`internal/cli`)", "Shared files and merge order")
  - Notes: Add `internal/cli/close.go` (`closeCommand` with `Run: runClose` directly, never wrapped in `command(...)` and never rejecting panes, wiring `closing.Options` from existing `c.Env` fields plus `os.Getenv("HERDR_ENV") == "1"` and in-process `Main(subEnv)` invoking `factory metrics --factory <dir>`, wrapping `closing.Run` errors via `Refuse("close: %v", err)`). Register `closeCommand` in `internal/cli/commands.go`, add `"close": {assistant}` in `internal/cli/perm.go`, add `{"close", "factory close"}` in `internal/cli/help.go`, and add `"close"` to `assistant` in `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` of `internal/cli/help_test.go` without editing `internal/cli/cli.go`. Add `internal/cli/close_test.go` proving: CLI exit-1 refusal for invalid factory (`R1.AC1`), live in-process `factory metrics` wiring for `R2.AC6` (valid log -> scrubbed `numbers.txt`) and `R2.AC7` (corrupt log -> prior `numbers.txt` removed with notice, exit 0), zero telemetry calls on both exit 1 (no product) and exit 2 (`--everything`) (`R6.AC2`), `--help`/`-h` with open-session note and missing `--factory` (`R7.AC1`), wrong flags/args exit 2 (`R7.AC2`), `--factory <other>` override (`R7.AC3`), and `factory --help`, `factory help <role>` for all 6 roles, and agent/foreign/no-pane caller access (`R7.AC4`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_CLI_WiringAndRefusals$", "./internal/cli"]
      expect_output: "--- PASS: TestClose_CLI_WiringAndRefusals"
      covers: ["R1.AC1", "R2.AC6", "R2.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestClose_R6_AC2_"
      covers: ["R6.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R7_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestClose_R7_AC1_"
      covers: ["R7.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R7_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestClose_R7_AC2_"
      covers: ["R7.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R7_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestClose_R7_AC3_"
      covers: ["R7.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^(TestClose_R7_AC4_|TestCommands_R11_AC5_OnlyWhatTheRoleMayRun$|TestCommands_R11_AC4_HelpWithExamples$)", "./internal/cli"]
      expect_output: "--- PASS: TestClose_R7_AC4_"
      covers: ["R7.AC4"]

- [x] 7. Prove built-binary end-to-end execution and enforce Go tree hygiene and lint guards
  - Requirements: `NFR1`, `NFR2`, `NFR3`, `NFR4`, `NFR5`, `C1`, `C2`, `C3`, `C4`, `C5`
  - Design: Verification Plan ("Built-binary end-to-end test", "Static and hygiene guards")
  - Notes: Add `TestClose_EndToEnd_Binary` in `internal/cli/close_test.go` building `./cmd/factory` into `t.TempDir()`, running real `factory close` and `factory close --remove-merged` on a round with local bare remotes, worktrees, `board/events.jsonl` (with conflicting `board/STATUS.md`), `PLAN.md`, `RETRO.md`, `state/origin`, `<product>/.open-rounds`, and a stand-in `<factory>/bin/factory` (updated in stage-4 revision `telemetry-out`, task 9), verifying scrubbed `RETRO.md`, `PLAN.md`, and `numbers.txt` (via real `factory metrics`), two-run worktree and branch removal, `state/closed` formatted in `view.MachineZone()`, `.open-rounds` update, unchanged `board/`, and telemetry hooks. Enforce `gofmt`, `go vet`, stdlib-only dependencies (`go.mod` + `go list -deps ./cmd/factory`), `// clock-bound` and no `time.Sleep` across all new/modified test files, absence of legacy stage-2 `bin/` script literals and bare legacy script names in non-test Go code, no tracked compiled binary, and `bash tests/lint.sh`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_EndToEnd_Binary$", "./internal/cli"]
      expect_output: "--- PASS: TestClose_EndToEnd_Binary"
      timeout: 5m
    - command: ["sh", "-c", "for p in internal/git/close.go internal/closing internal/cli/close.go; do [ -e \"$p\" ] || { echo \"missing $p\"; exit 1; }; done; out=$(gofmt -l .) && [ -z \"$out\" ] && go vet ./... && echo 'close gofmt and go vet: clean' || { printf '%s\\n' \"$out\"; exit 1; }"]
      expect_output: "close gofmt and go vet: clean"
    - command: ["sh", "-c", "! grep -qE '^[[:space:]]*require([[:space:]]|$)' go.mod || { echo 'go.mod has require'; exit 1; }; cmd_deps=$(go list -deps ./cmd/factory) || exit 1; printf '%s\\n' \"$cmd_deps\" | grep -qx 'github.com/andrearaponi/walden-agentic-factory/internal/closing' || { echo 'cmd/factory does not depend on internal/closing'; exit 1; }; out=$(go list -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' ./internal/closing ./cmd/factory) || exit 1; bad=$(printf '%s\\n' \"$out\" | grep -v '^github.com/andrearaponi/walden-agentic-factory' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'close: standard library only'"]
      expect_output: "close: standard library only"
    - command: ["sh", "-c", "files='internal/git/close_test.go internal/closing internal/cli/close_test.go internal/cli/help_test.go'; for f in $files; do [ -e \"$f\" ] || { echo \"missing $f\"; exit 1; }; done; sleeps=$(grep -rn 'time\\.Sleep' --include='*_test.go' $files); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; if [ -n \"$sleeps\" ]; then printf '%s\\n' \"$sleeps\"; exit 1; fi; hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' $files); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'close timing: clean'"]
      expect_output: "close timing: clean"
    - command: ["sh", "-c", "all='internal/git/close.go internal/git/close_test.go internal/closing internal/cli/close.go internal/cli/close_test.go'; for f in $all; do [ -e \"$f\" ] || { echo \"missing $f\"; exit 1; }; done; hits=$(grep -rnE 'close[.]py|metrics[.]py' --include='*.go' internal/git/close.go internal/closing internal/cli/close.go); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '_test\\.go:' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; binhits=$(grep -rnE 'bin/(close|metrics|status|view|approve|preflight-delivery|validate-ci-walden)[.]' --include='*.go' $all); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; if [ -n \"$binhits\" ]; then printf '%s\\n' \"$binhits\"; exit 1; fi; files=$(git ls-files) || exit 1; if printf '%s\\n' \"$files\" | grep -qxE 'factory|scripts/factory|bin/factory|cmd/factory/factory'; then echo 'a built binary is tracked'; exit 1; fi; echo 'close hygiene: clean'"]
      expect_output: "close hygiene: clean"
    - command: ["sh", "-c", "for p in internal/git/close.go internal/closing internal/cli/close.go; do [ -e \"$p\" ] || { echo \"missing $p\"; exit 1; }; done; bash tests/lint.sh"]
      expect_output: "0 failed"

- [x] 8. Update running-agent, branch-retention, and open-session notices to `bin/factory agents` and `bin/factory worktree` (revision `setup-out`)
  - Requirements: `R4.AC5`, `R4.AC10`, `R6.AC6`, `C4`
  - Design: Architecture (revision `setup-out`, "Close engine (`internal/closing`)" step 10), Testability Matrix (`R4.AC5`, `R4.AC10`, `R6.AC6`), Shared files
  - Notes: Update `internal/closing/worktrees.go` (`R4.AC5` running-agent refusal notice `bin/agents.py remove <name>` -> `bin/factory agents remove <name>`, and `R4.AC10` branch-retention notice `bin/worktree.sh` -> `bin/factory worktree`), `internal/closing/telemetry.go` (`R6.AC6` open Claude Code session notice `bin/agents.py remove %s` -> `bin/factory agents remove %s`), and the asserted strings in `internal/closing/r4_r5_test.go` (`TestClose_R4_AC5_RunningRecordedAgentBlocksRemoval`, `TestClose_R4_AC10_BranchDeletionRules`) and `internal/closing/r6_test.go` (`TestClose_R6_AC6_OpenClaudeSessionsSingleHerdrReadOnly`). Mark any new duration constant with `// clock-bound`.
  - Verification:
    - command: ["sh", "-c", "if grep -nE 'bin/(agents\\.py|worktree\\.sh)' internal/closing/worktrees.go internal/closing/telemetry.go internal/closing/r4_r5_test.go internal/closing/r6_test.go; then exit 1; fi; echo 'internal/closing uses bin/factory agents and bin/factory worktree'"]
      expect_output: "internal/closing uses bin/factory agents and bin/factory worktree"
      covers: ["R4.AC5", "R4.AC10", "R6.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R4_AC5_RunningRecordedAgentBlocksRemoval$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R4_AC5_RunningRecordedAgentBlocksRemoval"
      covers: ["R4.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R4_AC10_BranchDeletionRules$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R4_AC10_BranchDeletionRules"
      covers: ["R4.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC6_OpenClaudeSessionsSingleHerdrReadOnly$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC6_OpenClaudeSessionsSingleHerdrReadOnly"
      covers: ["R6.AC6"]
    - command: ["sh", "-c", "out=$(gofmt -l internal/closing) && [ -z \"$out\" ] && go vet ./internal/closing && echo 'internal/closing: gofmt and go vet clean' || { printf '%s\\n' \"$out\"; exit 1; }"]
      expect_output: "internal/closing: gofmt and go vet clean"
      covers: ["C4"]

- [x] 9. Switch `factory close` daemon stop and final export to `bin/factory telemetry` and align `R6` tests (revision `telemetry-out`)
  - Requirements: `R1.AC1`, `R6.AC1`, `R6.AC2`, `R6.AC3`, `R6.AC4`, `R6.AC5`, `R6.AC7`, `R6.AC8`, `R6.AC9`, `NFR4`
  - Design: Architecture (revision `telemetry-out`, "Close engine (`internal/closing`)" step 10), Verification Plan, Testability Matrix (`R6.AC1`–`R6.AC9`)
  - Notes: Keep item H's in-process `spool.EmitLog` for `round.closed` (`R6.AC1`). Update `internal/closing/telemetry.go`: set `program := filepath.Join(f.Dir, "bin", "factory")`, change `runBoundedCommand` start-error string to `"no bin/factory"`, invoke `runBoundedCommand(..., program, "telemetry", "stop")` (`R6.AC3`, `R6.AC4`), invoke `runBoundedCommand(..., program, "telemetry", "export", "--final")` (`R6.AC8`), and update the failure warning to `close: the telemetry of the round was not all exported (%s); bin/factory telemetry export sends the rest\n` (`R6.AC9`). Update `internal/closing/r1_r2_test.go` (`TestClose_R1_AC1_`) moving the sentinel to `<dir>/bin/factory` and asserting `state/telemetry/` stays absent on refusal. Update `internal/closing/r6_test.go`: move `installStandinTelemetry` to `<dir>/bin/factory`; in `TestClose_R6_AC1_EmitRoundClosedCounts` validate every `round.closed` line with `internal/telemetry.ParseLine` and `ExportPass` (`Options.Sources: []telemetry.Source{}`) against `telemetrytest.NewCollector(t)`, verify `"telemetry export --final"` was invoked with zero emission subprocesses, and add an unwritable `state/telemetry` (regular file) subcheck asserting one stderr line naming `state/telemetry` while keeping exit 0 and unchanged stdout; update `R6.AC3`, `R6.AC4`, `R6.AC5`, `R6.AC7`, `R6.AC8`, and `R6.AC9` tests to match `"telemetry stop"`, `"telemetry export --final"`, `no bin/factory`, and `bin/factory telemetry export`. Update `internal/cli/close_test.go`: in `TestClose_R6_AC2_ZeroTelemetryCallsOnExit1AndExit2` (carrying round 0 finding 0.8), `TestClose_R7_AC2_WrongCallsExit2`, and `TestClose_EndToEnd_Binary`, move the sentinel/stand-in to `<dir>/bin/factory`, assert `os.Stat(filepath.Join(dir, "state", "telemetry"))` returns `os.ErrNotExist` in `TestClose_R6_AC2_ZeroTelemetryCallsOnExit1AndExit2`, assert `"telemetry export --final"` in `TestClose_EndToEnd_Binary`, and validate both `round.closed` spool lines with `internal/telemetry.ParseLine`. Preserve `// clock-bound` on every `time.(Second|Minute|Hour)` literal.
  - Verification:
    - command: ["sh", "-c", "if grep -rnE 'telemetry[.]py|\"--once\"' internal/closing/telemetry.go internal/closing/r1_r2_test.go internal/closing/r6_test.go internal/cli/close_test.go; then exit 1; fi; if grep -n '\"--stop\"' internal/closing/telemetry.go; then exit 1; fi; grep -q '\"no bin/factory\"' internal/closing/telemetry.go && grep -q '\"telemetry\", \"stop\"' internal/closing/telemetry.go && grep -q '\"telemetry\", \"export\", \"--final\"' internal/closing/telemetry.go && grep -q 'bin/factory telemetry export sends the rest' internal/closing/telemetry.go && grep -q 'telemetry\\.ParseLine' internal/closing/r6_test.go && grep -q 'telemetry\\.ExportPass' internal/closing/r6_test.go && grep -q 'Sources:' internal/closing/r6_test.go && grep -q 'telemetry\\.ParseLine' internal/cli/close_test.go && echo 'internal/closing switched to bin/factory telemetry'"]
      expect_output: "internal/closing switched to bin/factory telemetry"
      covers: ["R1.AC1", "R6.AC1", "R6.AC3", "R6.AC8", "R6.AC9", "NFR4"]
    - command: ["sh", "-c", "! grep -q 'telemetry[.]py' internal/closing/telemetry.go internal/closing/r1_r2_test.go internal/closing/r6_test.go || exit 1; go test -race -count=1 -v -run '^(TestClose_R1_AC1_|TestClose_R6_AC[1345789]_)' ./internal/closing && echo 'internal/closing telemetry-out proofs: pass'"]
      expect_output: "internal/closing telemetry-out proofs: pass"
      covers: ["R1.AC1", "R6.AC1", "R6.AC3", "R6.AC4", "R6.AC5", "R6.AC7", "R6.AC8", "R6.AC9", "NFR4"]
      timeout: 5m
    - command: ["sh", "-c", "! grep -q 'telemetry[.]py' internal/cli/close_test.go && grep -q 'telemetry\\.ParseLine' internal/cli/close_test.go || exit 1; go test -count=1 -v -run '^(TestClose_R6_AC2_ZeroTelemetryCallsOnExit1AndExit2$|TestClose_R7_AC2_|TestClose_EndToEnd_Binary$)' ./internal/cli && out=$(gofmt -l internal/closing internal/cli/close_test.go) && [ -z \"$out\" ] && go vet ./internal/closing ./internal/cli && echo 'factory-close CLI telemetry-out proofs: pass'"]
      expect_output: "factory-close CLI telemetry-out proofs: pass"
      covers: ["R6.AC2", "R6.AC1", "R6.AC8"]
      timeout: 5m

- [ ] 10. Stop running `factory serve` in `factory close` with telemetry enabled or disabled (revision `agents-up-serve`)
  - Requirements: `R6.AC2`, `R6.AC5`, `R6.AC10`, `R6.AC11`, `NFR1`, `NFR2`, `NFR4`, `C5`
  - Design: Architecture (revision `agents-up-serve`, "Close engine (`internal/closing`)" step 10), Testability Matrix (`R6.AC2`, `R6.AC5`, `R6.AC10`, `R6.AC11`)
  - Notes: Depends on `factory-serve` tasks 6 and 7. Update `internal/closing/telemetry.go` to import `internal/serve`; in `closeTelemetry`, right after optional `round.closed` emission and BEFORE checking `daemonHoldsLock(f.Dir)`, probe `serve.ProbeServe(filepath.Join(f.Dir, "state"))` strictly read-only (never creating `state/` or `state/serve.lock`) and when held call `serve.Stop(ctx, f.Dir, serve.StopOptions{Now: opts.Now, After: afterFn})`; on error print `close: factory serve did not stop (%s)\n` on `opts.Stderr` and continue without changing stdout or exit 0. Add tests in `internal/closing/r6_test.go` and `internal/cli/close_test.go`:
    - `TestClose_R6_AC10_StopsServeBothTelemetryModes`: compile `./cmd/factory`, start detached `factory serve --detach` with scrubbed `HERDR_ENV`/`HERDR_PANE_ID`, isolated `HOME`/`XDG_STATE_HOME`/`LOCK_DIR`/`NO_PROXY=127.0.0.1`, and `FACTORY_NOTIFY_SILENT=1` (note: `f.defaultOpts` injects a frozen `Now` with real `After: nil`, so reset `opts.Now = nil` in this real-process test so `serve.Stop`'s deadline loop uses real wall time); run 1 (telemetry disabled): `closing.Run` exits 0, `serve` is dead (`ESRCH`), `state/serve.pid` absent, `state/serve.lock` unlocked, `state/telemetry/` stays absent; run 2 (telemetry enabled against `telemetrytest.Collector`): `closing.Run` exits 0, `serve` is dead (`ESRCH`), `state/serve.pid` and `state/telemetry/daemon.pid` absent, both locks unlocked cleanly before `telemetry export --final` delivers `round.closed` and roots.
    - `TestClose_R6_AC11_ServeStopFailureWarningAndExitZero`: (a) held `state/serve.lock` with missing `state/serve.pid`; (b) held `state/serve.lock` with a reaped dead child PID advanced past `otlpTimeout + 5s + 5s` on `clocktest.Clock`; both exit 0 with stdout byte-identical to a clean run and one warning line on stderr naming `factory serve`.
    - `TestClose_R6_AC2_Exit1And2LeaveServeRunning`: with compiled `factory serve --detach` running, `factory close` exiting 1 (no product) and exiting 2 (`--everything`) leave `serve` alive and `state/serve.lock` held (stopped in `t.Cleanup`).
    - Mark every `time.(Second|Minute|Hour)` literal with `// clock-bound`.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestClose_R6_AC10_StopsServeBothTelemetryModes$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC10_StopsServeBothTelemetryModes"
      covers: ["R6.AC10", "R6.AC5", "NFR4"]
      timeout: 5m
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestClose_R6_AC11_ServeStopFailureWarningAndExitZero$", "./internal/closing"]
      expect_output: "--- PASS: TestClose_R6_AC11_ServeStopFailureWarningAndExitZero"
      covers: ["R6.AC11", "NFR4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestClose_R6_AC2_Exit1And2LeaveServeRunning$", "./internal/cli"]
      expect_output: "--- PASS: TestClose_R6_AC2_Exit1And2LeaveServeRunning"
      covers: ["R6.AC2"]
      timeout: 5m
    - command: ["sh", "-c", "grep -q 'serve\\.ProbeServe' internal/closing/telemetry.go || exit 1; grep -q 'serve\\.Stop' internal/closing/telemetry.go || exit 1; hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' internal/closing/r6_test.go internal/cli/close_test.go); rc=$?; [ \"$rc\" -le 1 ] || exit 2; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); [ -z \"$bad\" ] || { printf '%s\\n' \"$bad\"; exit 1; }; test -z \"$(gofmt -l internal/closing internal/cli/close_test.go)\" && go vet ./internal/closing ./internal/cli && echo 'factory-close agents-up-serve proofs: pass'"]
      expect_output: "factory-close agents-up-serve proofs: pass"
      covers: ["NFR1", "NFR2"]
