---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-19T18:04:14Z
last_modified: 2026-12-19T18:04:14Z
approved_fingerprint: sha256:dc828eb4d91f9b0eb2809a35e7146388dcaab82227a916d17c4974f1df07ef53
source_design_approved_at: 2026-12-11T23:10:57Z
source_design_fingerprint: sha256:320d26df154525dbb6216df20f27202d4fa1c397f339441e6d9643ccc98e0dd4
---

# Implementation Plan

## Core regression checks

For Core rounds, the [migration requirements](../factory-herdr-core/requirements.md) and [implementation plan](../factory-herdr-core/tasks.md) replace the original TUI instructions for the transferred behavior. The original implementation notes below describe the earlier delivery. Keep the other regression checks.

Task 4 checks delivery through local notifiers rather than the removed sound option. Task 5 verifies the operator alert and keeps the title, log, argument, silent-mode, fallback, and telemetry checks. Task 7 still checks the compiled workflow, command safety, timing, and hygiene. Its file list covers the Core boundary and the local notifier. All worktree checks remain unchanged.

The transferred statements are `R5.AC1`, `C2`. The new selectors check their successors. They do not claim proof of superseded behavior in this file. Check coverage with `walden trace factory-worktree`. The Core selectors require their corresponding migration tasks before re-verification.

## Original plan and current verification steps

Conventions of every task below:

- **Task order and dependency on `factory-lock`.** Tasks 1–4 (`internal/git/worktree.go`, `internal/worktree`, and `internal/herdr.Client.NotifySound`) need nothing from `factory-lock` and come first. Before Task 5, merge `factory-lock` (providing `internal/spool`, `internal/cli` `Env.Notify`/`SplitDash`, `internal/cli/cli_split_test.go`, and `internal/lock`) into this branch with `git merge --no-ff` (and re-merge whenever `factory-lock` advances).
- **Shared files and merge order.**
  - `internal/cli/{commands.go,perm.go,help.go,help_test.go}`: shared with `delivery merged`, `factory-lock`, `factory-agents`, and `factory-setup` -> **`delivery merged` first, then `factory-lock`, then `factory-worktree`, then `factory-agents` and `factory-setup`**.
  - `internal/cli/{cli.go,cli_split_test.go}` and `internal/lock/interop_test.go`: shared with `factory-lock` -> **`factory-lock` first, then `factory-worktree`**.
  - `internal/herdr/{herdr.go,herdr_test.go}` and `internal/herdr/herdrtest/fake.go`: shared with `factory-agents` -> **`factory-worktree` first, then `factory-agents`**.
  - Never modify `internal/view`, `internal/git/git.go`, `internal/git/close.go`, `scripts/worktree.sh`, `scripts/notify.sh`, `scripts/telemetry-hook.sh`, `tests/init.test.sh`, `tests/lib.sh`, templates, roles, documentation, earlier specifications, or `CHANGELOG.md`.
- **Test naming and non-vacuous proofs.** Every acceptance criterion `R<n>.AC<m>` has a dedicated Go test named `TestWorktree_R<n>_AC<m>_<ShortName>`, `TestNotify_R<n>_AC<m>_<ShortName>`, or `TestWorktreeNotify_R<n>_AC<m>_<ShortName>` (trailing underscore separates `AC1_` from `AC10_` and `AC11_`), verified with `go test -count=1 -v -run '^Test..._R<n>_AC<m>_'` matching `--- PASS: Test..._R<n>_AC<m>_`. Expected values are hand-written literals or `internal/telemetry` contract outputs (`ParseLine`, `ExportPass`), never computed by the code under test.
- **Read-only, determinism, and timing.** Every test uses `t.TempDir()`, local bare git repositories, injected `Now`/`Zone`/`After`/`Herdr`/`Desktop` seams, offline loopback collectors (`httptest.NewServer`), zero network access, and zero `time.Sleep` calls. Every `time.Second`, `time.Minute`, or `time.Hour` literal in new or modified `*_test.go` files (including injected-clock advances such as `clocktest.Clock.Advance(10 * time.Second)`) carries a `// clock-bound` comment. No task runs `tests/run.sh` or `go test ./...` (the full suite runs once at integration).

- [x] 1. Add non-interactive and lock-free worktree git helpers in `internal/git/worktree.go`
  - Requirements: `R1.AC2`, `R1.AC3`, `R1.AC6`, `R1.AC7`, `R1.AC9`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `R3.AC1`, `R3.AC3`, `NFR1`, `NFR2`, `NFR3`, `NFR5`
  - Design: Architecture ("Git helpers (`internal/git/worktree.go`)")
  - Notes: Create `internal/git/worktree.go` and `internal/git/worktree_test.go` without modifying `internal/git/git.go` or `internal/git/close.go`. Implement `IsGitDir(dir)` (`os.Stat` is dir + `git --no-optional-locks -C <dir> rev-parse --git-dir`), `TopLevelNoLocks(dir)` (`git --no-optional-locks -C <dir> rev-parse --show-toplevel` with `Stdin = nil` and `nonInteractiveEnv()`), `RefExists(dir, fullRef)` (`git -C <dir> show-ref --verify --quiet -- <fullRef>`, exit 0 true / exit 1 false / other error), `RemoteBranchExists(ctx, dir, remote, branch)` (`exec.CommandContext` running `git -C <dir> ls-remote --exit-code -- <remote> refs/heads/<branch>` with `Stdin = nil` and `nonInteractiveEnv()`, exit 0 true / exit 2 false / other exit error such as 128), `WorktreeAddDetached(dir, dst, base)` (`worktree add -q --detach -- <dst> <base>`), `CheckoutDetached(dir, base)` (`checkout -q --detach <base>`), `WorktreeAddBranch(dir, branch, dst, base)` (`worktree add -q --no-track -b <branch> -- <dst> <base>`), `CurrentBranch(dir)` (`--no-optional-locks -C <dir> branch --show-current`), and `DirtyTrackedCount(dir)` (`--no-optional-locks -C <dir> status --porcelain --untracked-files=no`, counting non-empty lines). In `internal/git/worktree_test.go`, test against local bare remotes + clones and verify via fake `git` `PATH` shims that `RemoteBranchExists` sets `GIT_TERMINAL_PROMPT=0` with closed stdin and classifies exit 0 / 2 / 128 accurately, and that `IsGitDir`, `TopLevelNoLocks`, `CurrentBranch`, and `DirtyTrackedCount` pass `--no-optional-locks`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktreeGit_IsGitDirAndTopLevelNoLocks$", "./internal/git"]
      expect_output: "--- PASS: TestWorktreeGit_IsGitDirAndTopLevelNoLocks"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktreeGit_RefAndRemoteBranchExists$", "./internal/git"]
      expect_output: "--- PASS: TestWorktreeGit_RefAndRemoteBranchExists"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktreeGit_WorktreeAddAndCheckout$", "./internal/git"]
      expect_output: "--- PASS: TestWorktreeGit_WorktreeAddAndCheckout"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktreeGit_CurrentBranchAndDirtyTrackedCount$", "./internal/git"]
      expect_output: "--- PASS: TestWorktreeGit_CurrentBranchAndDirtyTrackedCount"

- [x] 2. Implement `internal/worktree` creation, update, validation, and branch/destination safety (`R1`, `R2.AC1`–`R2.AC4`)
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R1.AC4`, `R1.AC5`, `R1.AC6`, `R1.AC7`, `R1.AC8`, `R1.AC9`, `R1.AC10`, `R1.AC11`, `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `R2.AC5`, `NFR1`, `NFR2`, `NFR3`, `NFR5`
  - Design: Architecture ("Worktree engine (`internal/worktree`)"), Failure Modes And Tradeoffs ("Pre-`MkdirAll` validation on unresolvable `--base`", "Symlinked or nested-git directories at `wt/<repo>/_main` and in `worktree list`")
  - Notes: Create `internal/worktree/worktree.go` and `internal/worktree/worktree_test.go`. Export `MainOptions`, `AddOptions`, `IntegrationOptions`, `ValidPathSegment` (rejects `""`, `"."`, `".."`, leading `"-"`, `"/"`, `"\\"`, NUL), `ValidOptionValue` (rejects `""`, leading `"-"`, NUL), `Slug` (ASCII lowercase, runs outside `[a-z0-9._-]` collapsed to `-`, leading/trailing `-` stripped), `Main`, `Add`, and `Integration`. Read `REMOTE` (default `"origin"`, refuse leading `-` or NUL naming `REMOTE`), `BRANCH_PREFIX` (default `""`, refuse leading `-` or NUL naming `BRANCH_PREFIX`), and `ROUND` (default `"round"` when unset/empty) from `(&round.Folder{Dir: absFactory}).Setting(...)` without calling `round.Open` (no `team.tsv` or `board/events.jsonl` required). Verify factory folder exists as a directory before invoking `git` or creating anything (`R1.AC1`); verify `git.IsGitDir(checkout)` (`R1.AC2`); call `git.Fetch(ctx, checkout, remote)` leaving `<checkout>` unchanged (`R1.AC3`, `R1.AC4`); resolve base (`--base` -> `refs/remotes/<remote>/HEAD` -> `<remote>/main`) and validate via `git.Resolve` BEFORE `os.MkdirAll` (`R1.AC5`); implement `Main` create, in-place detached update, and file/symlink/non-git-dir/dirty-`_main` refusals (`R1.AC6`–`R1.AC8`); implement `Add` (`--branch`, `BRANCH_PREFIX`, default, `--no-track`, `R1.AC9`); implement `Integration` (`--branch`, `BRANCH_PREFIX`, `Slug(ROUND)`, empty-slug refusal naming `ROUND` and `--branch`, `--no-track`, `local only, never push it`, `R1.AC10`, `R1.AC11`); enforce `os.Lstat` destination refusal (dir, file, valid/dangling symlink, `R2.AC1`), local `RefExists` refusal (`R2.AC2`), remote `RemoteBranchExists` refusal (`R2.AC3`), and non-2 `ls-remote` error refusal tested via a fake `git` `PATH` shim returning exit 128 on `ls-remote` (`R2.AC4`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktree_ValidateSegmentAndOption$", "./internal/worktree"]
      expect_output: "--- PASS: TestWorktree_ValidateSegmentAndOption"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktree_R1_AC1_", "./internal/worktree"]
      expect_output: "--- PASS: TestWorktree_R1_AC1_"
      covers: ["R1.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktree_R1_AC2_", "./internal/worktree"]
      expect_output: "--- PASS: TestWorktree_R1_AC2_"
      covers: ["R1.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktree_R1_AC3_", "./internal/worktree"]
      expect_output: "--- PASS: TestWorktree_R1_AC3_"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktree_R1_AC4_", "./internal/worktree"]
      expect_output: "--- PASS: TestWorktree_R1_AC4_"
      covers: ["R1.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktree_R1_AC5_", "./internal/worktree"]
      expect_output: "--- PASS: TestWorktree_R1_AC5_"
      covers: ["R1.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktree_R1_AC6_", "./internal/worktree"]
      expect_output: "--- PASS: TestWorktree_R1_AC6_"
      covers: ["R1.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktree_R1_AC7_", "./internal/worktree"]
      expect_output: "--- PASS: TestWorktree_R1_AC7_"
      covers: ["R1.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktree_R1_AC8_", "./internal/worktree"]
      expect_output: "--- PASS: TestWorktree_R1_AC8_"
      covers: ["R1.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktree_R1_AC9_", "./internal/worktree"]
      expect_output: "--- PASS: TestWorktree_R1_AC9_"
      covers: ["R1.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktree_R1_AC10_", "./internal/worktree"]
      expect_output: "--- PASS: TestWorktree_R1_AC10_"
      covers: ["R1.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktree_R1_AC11_", "./internal/worktree"]
      expect_output: "--- PASS: TestWorktree_R1_AC11_"
      covers: ["R1.AC11"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktree_R2_AC1_", "./internal/worktree"]
      expect_output: "--- PASS: TestWorktree_R2_AC1_"
      covers: ["R2.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktree_R2_AC2_", "./internal/worktree"]
      expect_output: "--- PASS: TestWorktree_R2_AC2_"
      covers: ["R2.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktree_R2_AC3_", "./internal/worktree"]
      expect_output: "--- PASS: TestWorktree_R2_AC3_"
      covers: ["R2.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktree_R2_AC4_", "./internal/worktree"]
      expect_output: "--- PASS: TestWorktree_R2_AC4_"
      covers: ["R2.AC4"]

- [x] 3. Implement `internal/worktree.List` and lock-free/read-only invariants (`R3`)
  - Requirements: `R3.AC1`, `R3.AC2`, `R3.AC3`, `NFR1`, `NFR2`, `NFR5`
  - Design: Architecture ("Worktree engine (`internal/worktree`)" item 6), Verification Plan (`R3.AC1`–`R3.AC3`)
  - Notes: Create `internal/worktree/list.go` and `internal/worktree/list_test.go`. Export `ListOptions` and `List(opts)`. Verify factory folder exists as a directory (`R1.AC1`), return nil with empty stdout if `<factory>/wt` is absent (`R3.AC2`), iterate sorted `<repo>` and `<name>` directories (skipping non-directories, symlinks, and plain directories even inside a parent git checkout using `TopLevelNoLocks` + `EvalSymlinks`), read `CurrentBranch` (displaying `"(detached)"` when empty), `DirtyTrackedCount`, and `ShortHead`, and print `%-44s %-44s %s  %d uncommitted\n` (`R3.AC1`). In `TestWorktree_R3_AC3_`, hold `syscall.Flock(LOCK_EX|LOCK_NB)` on `state/events.lock`, enable telemetry in `factory.env`, run `Main`, `Add`, `Integration`, and `List`, assert `board/` and `state/telemetry/` remain untouched, resolve the linked worktree's index via `git --no-optional-locks -C <wt> rev-parse --git-path index`, backdate its mtime (`os.Chtimes`), touch a clean tracked file in `<wt>` so a non-`--no-optional-locks` status call would refresh the index, run `List`, confirm the resolved index mtime is unchanged, and verify with a fake `git` wrapper that every `git` call made by `List` passes `--no-optional-locks`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktree_R3_AC1_", "./internal/worktree"]
      expect_output: "--- PASS: TestWorktree_R3_AC1_"
      covers: ["R3.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktree_R3_AC2_", "./internal/worktree"]
      expect_output: "--- PASS: TestWorktree_R3_AC2_"
      covers: ["R3.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktree_R3_AC3_", "./internal/worktree"]
      expect_output: "--- PASS: TestWorktree_R3_AC3_"
      covers: ["R3.AC3"]

- [x] 4. Extend `internal/herdr` with `NotifySound` on `Client`, `CLI`, and `herdrtest.Fake`
  - Requirements: `R5.AC1`, `NFR1`, `NFR2`, `C2`, `C4`
  - Design: Architecture ("Herdr extension (`internal/herdr`)"), Options Considered (2)
  - Notes: Add `NotifySound(ctx context.Context, title, body, sound string) error` to `herdr.Client` and `herdr.CLI` in `internal/herdr/herdr.go` (passing `notification show <title>`, appending `--body <body>` only when `body != ""`, and appending `--sound <sound>` only when `sound != ""`), keeping existing `Notify(ctx, title, body)` and `TestCommands_C3_HerdrCLI` untouched (`C2`). Implement matching `Fake.NotifySound` in `internal/herdr/herdrtest/fake.go` recording `Call{Method: "notification show", Args: ...}` (honoring `Silent`, `Err`, and `OnCall`, visible in both `Calls()` and `Sent()`). Add `TestWorktree_HerdrCLI_NotifySound` in `internal/herdr/herdr_test.go` (proving exact fake-`herdr` argv with non-empty body, empty body omitting `--body`, failing `herdr`, and cancelled context) and `TestWorktree_HerdrFake_NotifySound` in `internal/herdr/herdrtest/fake_test.go`.
  - Verification:
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreLocalNotificationCascade$", "./internal/notify"]
      expect_output: "--- PASS: TestCoreLocalNotificationCascade ("
      covers: ["NFR2"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreBlockingQuestionAlert$", "./internal/cli"]
      expect_output: "--- PASS: TestCoreBlockingQuestionAlert ("

- [x] 5. Implement `internal/notify` formatting, channel cascade, `FACTORY_NOTIFY_SILENT`, and `operator.notify` spool emission (after merging `factory-lock` for `internal/spool`)
  - Requirements: `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC4`, `R4.AC5`, `R5.AC1`, `R5.AC2`, `R5.AC3`, `R5.AC4`, `R6.AC1`, `R6.AC2`, `R6.AC3`, `R6.AC4`, `R6.AC5`, `NFR1`, `NFR2`, `NFR3`, `NFR4`, `NFR5`, `C1`, `C4`
  - Design: Architecture ("Notification engine (`internal/notify`)"), Options Considered (1, 3), Verification Plan (`R4`–`R6`), Testability Matrix (Gaps 1–4)
  - Notes: Requires `factory-lock`'s `internal/spool` merged into this branch. Create `internal/notify/notify.go`, `internal/notify/desktop.go`, `internal/notify/notify_test.go`, `internal/notify/desktop_test.go`, and `internal/notify/telemetry_test.go`. Export `NotifierLimit = 10 * time.Second`, `DesktopNotifier` (`OSAScript`, `NotifySend`), `OSDesktop{}`, `Options` (`Factory`, `Title`, `Body`, `Stdout`, `Stderr`, `Now`, `Zone`, `After`, `Herdr`, `Desktop`), and `Send(opts)`. Check `os.Stat(opts.Factory)` is a directory before any side effect (`R4.AC1`). Read `ROUND` solely from `(&round.Folder{Dir: absFactory, RealDir: realFactory}).Setting("ROUND")` (`R4.AC2`), format `state/notifications.log` using `now.In(zone).Format("2006-01-02 15:04")` with default `zone = view.MachineZone()` (`R4.AC3` — prove both fixed `+05:45` `Zone` and a subprocess `TZ` check verifying nil `Zone` ignores `TZ`), warn on stderr naming `state/notifications.log` without failing when unwritable (`R4.AC5`), and print `notify: <displayed> — <body>` or `notify: <displayed>` (`R4.AC4`). Check `FACTORY_NOTIFY_SILENT=1` in process env only (`R5.AC4`). Run Herdr (`HERDR_ENV=1`, `NotifySound(..., "request")`, `R5.AC1`), `OSDesktop.OSAScript` (`osascript -e 'on run argv' -e 'display notification (item 2 of argv) with title (item 1 of argv)' -e 'end run' -- <displayed> <body>`, asserting `--` in fake-script contract test with quotes and leading-`-` titles, `R5.AC2`), and `OSDesktop.NotifySend` (`notify-send -- <displayed> <body>`, `R5.AC2`), each bounded by `runWithTimeout(after, NotifierLimit, ...)` (tested with `clocktest.Clock.Advance(10 * time.Second) // clock-bound` under `-race`), falling back to `\a` and channel `"bell"` (`R5.AC3`). Emit `operator.notify` solely through `internal/spool.EmitLog` (no duplicate spool writer, `C1`; `content["notify.body"]` present when non-empty and `content` omitted when empty; `Item` and `SpanID` empty even inside an item worktree; zero telemetry subprocesses; zero HTTP requests to a listening collector; byte-identical stdout + stderr warning naming `state/telemetry` on write error; `R6.AC1`–`R6.AC5`). Contract validation switched to `internal/telemetry.ParseLine` and `ExportPass` against `telemetrytest.NewCollector(t)` in stage-4 revision `telemetry-out` (task 8).
  - Verification:
    - command: ["sh", "-c", "imports=$(go list -f '{{.Imports}}' ./internal/notify) || exit 1; printf '%s\\n' \"$imports\" | grep -q 'github.com/andrearaponi/walden-agentic-factory/internal/spool' || { echo 'internal/notify does not import internal/spool'; exit 1; }; echo 'notify imports internal/spool'"]
      expect_output: "notify imports internal/spool"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestNotify_R4_AC1_", "./internal/notify"]
      expect_output: "--- PASS: TestNotify_R4_AC1_"
      covers: ["R4.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestNotify_R4_AC2_", "./internal/notify"]
      expect_output: "--- PASS: TestNotify_R4_AC2_"
      covers: ["R4.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestNotify_R4_AC3_", "./internal/notify"]
      expect_output: "--- PASS: TestNotify_R4_AC3_"
      covers: ["R4.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestNotify_R4_AC4_", "./internal/notify"]
      expect_output: "--- PASS: TestNotify_R4_AC4_"
      covers: ["R4.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestNotify_R4_AC5_", "./internal/notify"]
      expect_output: "--- PASS: TestNotify_R4_AC5_"
      covers: ["R4.AC5"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreLocalNotificationCascade$", "./internal/notify"]
      expect_output: "--- PASS: TestCoreLocalNotificationCascade ("
      covers: ["R5.AC2", "R5.AC3", "R5.AC4", "NFR4"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestNotify_R5_AC2_", "./internal/notify"]
      expect_output: "--- PASS: TestNotify_R5_AC2_"
      covers: ["R5.AC2"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestNotify_R5_AC3_", "./internal/notify"]
      expect_output: "--- PASS: TestNotify_R5_AC3_"
      covers: ["R5.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestNotify_R5_AC4_", "./internal/notify"]
      expect_output: "--- PASS: TestNotify_R5_AC4_"
      covers: ["R5.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestNotify_R6_AC1_", "./internal/notify"]
      expect_output: "--- PASS: TestNotify_R6_AC1_"
      covers: ["R6.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestNotify_R6_AC2_", "./internal/notify"]
      expect_output: "--- PASS: TestNotify_R6_AC2_"
      covers: ["R6.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestNotify_R6_AC3_", "./internal/notify"]
      expect_output: "--- PASS: TestNotify_R6_AC3_"
      covers: ["R6.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestNotify_R6_AC4_", "./internal/notify"]
      expect_output: "--- PASS: TestNotify_R6_AC4_"
      covers: ["R6.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestNotify_R6_AC5_", "./internal/notify"]
      expect_output: "--- PASS: TestNotify_R6_AC5_"
      covers: ["R6.AC5"]

- [x] 6. Wire `factory worktree` and `factory notify` in `internal/cli`, initialize default `Env.Notify`, fix group `--factory --help`, and update F's lock tests
  - Requirements: `R1.AC1`, `R2.AC5`, `R4.AC1`, `R6.AC6`, `R7.AC1`, `R7.AC2`, `R7.AC3`, `R7.AC4`, `NFR1`, `NFR2`, `NFR3`, `NFR4`, `NFR5`, `C1`, `C2`, `C4`
  - Design: Architecture ("CLI wiring (`internal/cli`)", "Shared files and merge order"), Failure Modes And Tradeoffs ("Group-level `--help` with `--factory`", "Default `Env.Notify` in subprocess tests of `factory lock`")
  - Notes: Create `internal/cli/worktree.go`, `internal/cli/notify.go`, and `internal/cli/worktree_notify_test.go`. In `internal/cli/cli.go`, add `Desktop notify.DesktopNotifier` to `Env`, initialize default `env.Notify` **after** `*factory`, `env.Herdr`, `env.Walden`, and `env.After` are defaulted (routing to `notify.Send` with `Stdout: io.Discard, Stderr: io.Discard` while preserving explicit `env.Notify` overrides), and add the 5-line `mainGroup` `--factory`-only `FlagSet` re-parse so `worktree --factory <missing> --help/-h` exits 0 with zero side effects while `worktree --factory <missing> add`, `worktree --bogus --help`, and `worktree --factory --help` keep exiting 2 with the exact original error. Register `worktreeMainCommand`, `worktreeAddCommand`, `worktreeIntegrationCommand`, `worktreeListCommand`, and `notifyCommand` in `internal/cli/commands.go`, admit `{orchestrator, assistant}` in `internal/cli/perm.go` (without pane rejection in handlers), add the five examples in `internal/cli/help.go`, and update `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` in `internal/cli/help_test.go` for `orchestrator` and `assistant` only. Update `internal/cli/cli_split_test.go` (`TestCLI_SplitDashAndNotifySeam` if it asserts default `c.Env.Notify == nil`) and set `FACTORY_NOTIFY_SILENT=1` in the subprocess env of `TestLock_R4_AC10_Interop050` in `internal/lock/interop_test.go` (when present, and re-verified on re-merge with F). In `internal/cli/worktree_notify_test.go`, prove CLI exit-1 missing-factory refusals (`R1.AC1`, `R4.AC1`), exit-2 argument/option validation with fake `git` sentinel (`R2.AC5`), zero `notifications.log` / `state/telemetry/` writes on exit 2 / exit 1 / `--help` with telemetry enabled (`R6.AC6`), all six help forms with and without `--factory <missing>` plus negative checks (`R7.AC1`), all wrong-call forms (`R7.AC2`), `--factory <other>` from another cwd (`R7.AC3`), role help visibility and caller access across implementer/foreign/unset panes with zero `herdr agent list` calls (`R7.AC4`), and default `Env.Notify` wiring (`TestWorktreeNotify_DefaultEnvNotify`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktreeNotify_CLI_MissingFactory$", "./internal/cli"]
      expect_output: "--- PASS: TestWorktreeNotify_CLI_MissingFactory"
      covers: ["R1.AC1", "R4.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktreeNotify_R2_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestWorktreeNotify_R2_AC5_"
      covers: ["R2.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktreeNotify_R6_AC6_", "./internal/cli"]
      expect_output: "--- PASS: TestWorktreeNotify_R6_AC6_"
      covers: ["R6.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktreeNotify_R7_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestWorktreeNotify_R7_AC1_"
      covers: ["R7.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktreeNotify_R7_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestWorktreeNotify_R7_AC2_"
      covers: ["R7.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktreeNotify_R7_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestWorktreeNotify_R7_AC3_"
      covers: ["R7.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^(TestWorktreeNotify_R7_AC4_|TestCommands_R11_AC4_HelpWithExamples$|TestCommands_R11_AC5_OnlyWhatTheRoleMayRun$)", "./internal/cli"]
      expect_output: "--- PASS: TestWorktreeNotify_R7_AC4_"
      covers: ["R7.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^(TestWorktreeNotify_DefaultEnvNotify$|TestCLI_SplitDashAndNotifySeam$)", "./internal/cli"]
      expect_output: "--- PASS: TestWorktreeNotify_DefaultEnvNotify"
    - command: ["sh", "-c", "[ -f internal/cli/notify.go ] || { echo 'missing internal/cli/notify.go'; exit 1; }; if [ -f internal/lock/interop_test.go ]; then grep -q 'FACTORY_NOTIFY_SILENT=1' internal/lock/interop_test.go || { echo 'missing FACTORY_NOTIFY_SILENT=1 in internal/lock/interop_test.go'; exit 1; }; fi; go test -count=1 ./internal/lock && echo 'lock interop regression: clean'"]
      expect_output: "lock interop regression: clean"
      timeout: 5m

- [x] 7. Prove built-binary end-to-end execution and enforce formatting, stdlib, timing, hygiene, and lint guards
  - Requirements: `NFR1`, `NFR2`, `NFR3`, `NFR4`, `NFR5`, `C1`, `C2`, `C3`, `C4`, `C5`
  - Design: Verification Plan ("End-to-end binary test and repo gates")
  - Notes: Add `TestWorktreeNotify_EndToEnd_Binary` in `internal/cli/worktree_notify_test.go` compiling `./cmd/factory` into `t.TempDir()` and running `factory worktree main`, `factory worktree add`, `factory worktree integration`, `factory worktree list`, and `factory notify` (with `FACTORY_NOTIFY_SILENT=1`, enabled telemetry in `factory.env`, verifying `state/notifications.log`, `wt/` layout, and `state/telemetry/events.jsonl` via `internal/telemetry.ParseLine` in stage-4 revision `telemetry-out`, task 8). Enforce `gofmt -l .`, `go vet ./...`, stdlib-only `go.mod` (`./cmd/factory` depends on `internal/worktree`, `internal/notify`, and `internal/spool`), zero `time.Sleep` and `// clock-bound` on every `time.(Second|Minute|Hour)` in new/modified `*_test.go`, no legacy script references (`worktree.sh`/`notify.sh`/`telemetry-hook.sh`) in new non-test Go files, no tracked compiled binary, and `bash tests/lint.sh`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestWorktreeNotify_EndToEnd_Binary$", "./internal/cli"]
      expect_output: "--- PASS: TestWorktreeNotify_EndToEnd_Binary"
      timeout: 5m
    - command: ["sh", "-c", "for p in internal/git/worktree.go internal/worktree internal/notify internal/cli/worktree.go internal/cli/notify.go; do [ -e \"$p\" ] || { echo \"missing $p\"; exit 1; }; done; out=$(gofmt -l .) && [ -z \"$out\" ] && go vet ./... && GOOS=darwin go vet ./internal/git ./internal/worktree ./internal/notify ./internal/cli && echo 'worktree-notify gofmt and go vet: clean' || { printf '%s\\n' \"$out\"; exit 1; }"]
      expect_output: "worktree-notify gofmt and go vet: clean"
    - command: ["sh", "-c", "! grep -qE '^[[:space:]]*require([[:space:]]|$)' go.mod || { echo 'go.mod has require'; exit 1; }; cmd_deps=$(go list -deps ./cmd/factory) || exit 1; for pkg in internal/worktree internal/notify internal/spool; do printf '%s\\n' \"$cmd_deps\" | grep -qx \"github.com/andrearaponi/walden-agentic-factory/$pkg\" || { echo \"cmd/factory does not depend on $pkg\"; exit 1; }; done; out=$(go list -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' ./internal/worktree ./internal/notify ./cmd/factory) || exit 1; bad=$(printf '%s\\n' \"$out\" | grep -v '^github.com/andrearaponi/walden-agentic-factory' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'worktree-notify: standard library only'"]
      expect_output: "worktree-notify: standard library only"
    - command: ["sh", "-c", "files='internal/git/worktree_test.go internal/worktree internal/herdr internal/notify internal/cli/worktree_notify_test.go internal/cli/help_test.go internal/cli/cli_split_test.go'; for f in $files; do [ -e \"$f\" ] || { echo \"missing $f\"; exit 1; }; done; if [ -f internal/lock/interop_test.go ]; then files=\"$files internal/lock/interop_test.go\"; fi; sleeps=$(grep -rn 'time\\.Sleep' --include='*_test.go' $files); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; if [ -n \"$sleeps\" ]; then printf '%s\\n' \"$sleeps\"; exit 1; fi; hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' $files); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; prod='internal/git/worktree.go internal/worktree internal/notify internal/cli/worktree.go internal/cli/notify.go'; for p in $prod; do [ -e \"$p\" ] || { echo \"missing $p\"; exit 1; }; done; rawref=$(grep -rnE 'worktree[.]sh|notify[.]sh|telemetry-hook[.]sh' --include='*.go' $prod); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; badref=$(printf '%s\\n' \"$rawref\" | grep -v '_test\\.go:' | grep -v '^$'); if [ -n \"$badref\" ]; then printf '%s\\n' \"$badref\"; exit 1; fi; tracked=$(git ls-files) || exit 1; if printf '%s\\n' \"$tracked\" | grep -qxE 'factory|scripts/factory|bin/factory|cmd/factory/factory'; then echo 'a built binary is tracked'; exit 1; fi; echo 'worktree-notify timing and hygiene: clean'"]
      expect_output: "worktree-notify timing and hygiene: clean"
    - command: ["sh", "-c", "for p in internal/git/worktree.go internal/worktree internal/notify internal/cli/worktree.go internal/cli/notify.go; do [ -e \"$p\" ] || { echo \"missing $p\"; exit 1; }; done; bash tests/lint.sh"]
      expect_output: ", 0 failed"

- [x] 8. Switch `internal/notify` and `worktree_notify_test.go` telemetry proofs to `internal/telemetry` and `<factory>/bin/factory` empty-`PATH` sentinel (revision `telemetry-out`)
  - Requirements: `R6.AC1`, `R6.AC2`, `R6.AC3`, `R6.AC4`
  - Design: Architecture (revision `telemetry-out`), Verification Plan, Testability Matrix (`R6.AC1`–`R6.AC4`, Gap 4)
  - Notes: Update `internal/notify/telemetry_test.go`: replace `python3 -B` spool parser and Python exporter subprocess helpers with `internal/telemetry.ParseLine` and `internal/telemetry.ExportPass` (`Options.Sources: []telemetry.Source{}`) against `internal/telemetry/telemetrytest.NewCollector(t)` (both `metadata` and `full` capture for `R6.AC1`–`R6.AC3`), and in `R6.AC1` and `R6.AC4` replace the removed Python sentinel with a failing executable sentinel at `<factory>/bin/factory` using POSIX builtin redirection `: > '<subMarker>'` (never external `touch`, carrying round 0 finding 0.7) alongside `t.Setenv("PATH", "")` (since `Herdr` and `Desktop` are injected fakes). Update `internal/cli/worktree_notify_test.go` (`TestWorktreeNotify_EndToEnd_Binary`) to replace the `python3 -B` spool check with `internal/telemetry.ParseLine`. Preserve `// clock-bound` on all `time.(Second|Minute|Hour)` literals.
  - Verification:
    - command: ["sh", "-c", "if grep -rnE 'python3|telemetry_record|telemetry[.]py' internal/notify/telemetry_test.go internal/cli/worktree_notify_test.go; then exit 1; fi; grep -q 'telemetry\\.ExportPass' internal/notify/telemetry_test.go && grep -q 'Sources:' internal/notify/telemetry_test.go && grep -q 't\\.Setenv(\"PATH\", \"\")' internal/notify/telemetry_test.go && ! grep -q 'touch ' internal/notify/telemetry_test.go && grep -q 'telemetry\\.ParseLine' internal/cli/worktree_notify_test.go && echo 'internal/notify and worktree_notify_test switched to internal/telemetry'"]
      expect_output: "internal/notify and worktree_notify_test switched to internal/telemetry"
      covers: ["R6.AC1", "R6.AC2", "R6.AC3", "R6.AC4"]
    - command: ["sh", "-c", "! grep -qE 'python3|telemetry_record|telemetry[.]py' internal/notify/telemetry_test.go internal/cli/worktree_notify_test.go || exit 1; go test -count=1 -v -run '^TestNotify_R6_AC[1234]_' ./internal/notify && go test -count=1 -v -run '^TestWorktreeNotify_EndToEnd_Binary$' ./internal/cli && out=$(gofmt -l internal/notify internal/cli/worktree_notify_test.go) && [ -z \"$out\" ] && go vet ./internal/notify ./internal/cli && echo 'factory-worktree telemetry-out proofs: pass'"]
      expect_output: "factory-worktree telemetry-out proofs: pass"
      covers: ["R6.AC1", "R6.AC2", "R6.AC3", "R6.AC4"]
      timeout: 5m
