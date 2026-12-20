---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-19T18:04:13Z
last_modified: 2026-12-19T18:04:13Z
approved_fingerprint: sha256:698377bc7ecc71623953dc9c387e1eeb665389fa2e313fc87e8d2e201d12a709
source_design_approved_at: 2026-12-12T11:39:30Z
source_design_fingerprint: sha256:0cd766d71de3d585ad8ef189fda1419fccba3d41908cd4cf05bcbc565d831f2e
---

# Implementation Plan

## Core regression checks

For Core rounds, the [migration requirements](../factory-herdr-core/requirements.md) and [implementation plan](../factory-herdr-core/tasks.md) replace the original TUI instructions for the transferred behavior. The original implementation notes below describe the earlier delivery. Keep the other regression checks.

Tasks 1 to 4 check the public Core protocol, durable reservation, readiness, and recovery instead of tab geometry, blind retries, and pane rows. In task 6 the hygiene and build checks follow the new files. Keep the row, setting, skill, prefix, role help, and service tests. In task 8 the no-service assertion still covers the dry run, not the retired tab preview. Verify the replacement checks on the same tree as their implementation.

The transferred statements are `R3.AC1`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R3.AC6`, `R3.AC7`, `R3.AC8`, `R4.AC4`, `R4.AC6`, `R4.AC7`, `R4.AC8`, `R5.AC1`, `R5.AC2`, `R5.AC3`, `R5.AC4`, `C2`, `C3`. The new selectors check their successors. They do not claim proof of superseded behavior in this file. Check coverage with `walden trace factory-agents`. The Core selectors require their corresponding migration tasks before re-verification.

## Original plan and current verification steps

Conventions of every task below:

- **Task order relative to `factory-lock` (item F).** Tasks 1 through 4 need nothing from F (`internal/herdr`, `internal/herdr/herdrtest`, and `internal/agents` core subcommands using `internal/round.Folder.Setting` already on `origin/main`) and can be implemented first. Task 5 (`R6` telemetry spool records and daemon start) imports `internal/spool` (`TelemetryEnabled`, `EmitLog`) from F and starts after merging F's branch into `factory-agents` (recording the merge commit on both H's and F's boards). Task 6 wires `internal/cli`, runs the compiled binary end-to-end test, and enforces repository gates.
- **Shared files and merge order.**
  - `internal/herdr/herdr.go` and `internal/herdr/herdrtest/fake.go`: G (`NotifySound`, after `Notify`) merges first, then H (H appends its 5 lifecycle methods after `AgentWait`, wraps `CLI.run` errors in `CommandError`, and places new lifecycle implementations and tests in `internal/herdr/panes.go`, `internal/herdr/panes_test.go`, `internal/herdr/herdrtest/panes.go`, and `internal/herdr/herdrtest/panes_test.go`, leaving `internal/herdr/herdr_test.go` untouched).
  - `internal/cli/cli.go`: F first (`SplitDash`, `Env.Notify`), then G (`Env.Desktop`, default `Env.Notify`, `mainGroup` `--factory` help), then H (identical 5-line `mainGroup` `--factory` help hunk).
  - `internal/cli/{commands.go,perm.go,help.go,help_test.go}`: K1 first, then F, then G, then H, then I.
  - Never modify or delete `scripts/agents.py`, `tests/agents.test.sh`, `tests/lint.sh`, templates, roles, documentation, earlier specifications, or `CHANGELOG.md` (item E removes the scripts and updates docs/lint; item R writes `CHANGELOG.md`; record H's changelog line on H's board under Implementation).
- **Test naming and non-vacuous proofs.** Every acceptance criterion `R<n>.AC<m>` has a dedicated Go test named `TestAgents_R<n>_AC<m>_<ShortName>` (trailing underscore separates criteria unambiguously), verified with `go test -count=1 -v -run '^TestAgents_R<n>_AC<m>_'` matching `--- PASS: TestAgents_R<n>_AC<m>_`. Expected values are hand-written literals or `internal/telemetry` / compiled `bin/factory` contract outputs, never computed by the code under test.
- **Read-only, determinism, environment isolation, and timing.** Every test uses `t.TempDir()`, clears ambient environment variables via `t.Setenv` (`OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_SDK_DISABLED`, `HERDR_ENV`, `HERDR_PANE_ID`, `HERDR_WORKSPACE_ID`, `HOME`, `CLAUDE_CONFIG_DIR`), runs purely in Go with zero Python subprocesses, makes zero network requests and zero calls to a real Herdr, and contains zero `time.Sleep` calls (drive retries and daemon timeouts with `internal/clocktest.Clock`). Every `time.Second`, `time.Minute`, or `time.Hour` literal in new or modified `*_test.go` files carries `// clock-bound`. No task runs `tests/run.sh` or `go test ./...` (the full suite runs once at integration).

- [x] 1. Extend `internal/herdr` and `internal/herdr/herdrtest` with pane/agent lifecycle methods and `CommandError` stdout fallback
  - Requirements: `R3.AC5`, `R3.AC7`, `R5.AC2`, `R5.AC4`, `NFR1`, `NFR2`, `C2`
  - Design: Architecture ("Herdr lifecycle extension (`internal/herdr` and `internal/herdr/herdrtest`)", "Shared files and merge order"), Options Considered (3)
  - Notes: Independent of F. In `internal/herdr/herdr.go`, append `TabCreate`, `PaneLayout`, `PaneSplit`, `AgentStart`, and `PaneClose` to `Client` after `AgentWait`; define `CommandError{Subcmd, Output string; Err error}` with `Error()` preserving the exact `"herdr <subcmd>: <err>: <output>"` (or `"herdr <subcmd>: <err>"`) format and `Unwrap() error` preserving `errors.Is(err, exec.ErrNotFound)` and `fs.ErrNotExist`. In `CLI.run`, after checking `errorCode(stderr.Bytes())` for `ErrNotFound` and `ErrTimeout`, capture `message := strings.TrimSpace(stderr.String())` falling back to `strings.TrimSpace(stdout.String())` when empty and return `&CommandError{Subcmd: args[0] + " " + args[1], Output: message, Err: err}`. Create `internal/herdr/panes.go` with `Tab`, `Rect`, `LayoutPane`, and `CLI` methods emitting exact argv (`tab create --workspace <ws> --cwd <cwd> --label <label> [--no-focus]`, `pane layout --pane <id>`, `pane split --pane <id> --direction <dir> --cwd <cwd> [--no-focus]`, `agent start <name> --kind <kind> --pane <id> --timeout <ms> [-- <extra...>]`, `pane close <id>`) and refusing empty `tab_id` or `pane_id`. In `internal/herdr/herdrtest/fake.go`, add optional fields (`DefaultRect herdr.Rect`, `AgentsErr error`, `TabCreateErr error`, `PaneSplitErr error`, `StartFunc`, plus internal `nextID` and `panes`), and return a mutex-guarded copy of `f.List` in `Agents` (checking `f.AgentsErr` after `f.receive`). Create `internal/herdr/herdrtest/panes.go` implementing stateful `TabCreate` (default `240x60`), `PaneLayout`, `PaneSplit` (halving `Width` on `"right"` or `Height` on `"down"`), `AgentStart` (`StartFunc` or default rejecting duplicate live names/unknown panes and appending an `idle` agent), `PaneClose` (deleting the pane and removing live agents in that pane), and test helpers `Restart()`, `Lose(name)`, `AddStranger(name, status)`, routing every method through `f.receive`. Leave `internal/herdr/herdr_test.go` unmodified; add `internal/herdr/panes_test.go` (`TestHerdr_PanesAndCommandError`, testing exact argv, JSON decoding, empty-ID refusal, `CommandError` stderr vs stdout fallback, and `exec.ErrNotFound` unwrapping) and `internal/herdr/herdrtest/panes_test.go` (`TestHerdrtest_PanesLifecycle`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCoreWireGenerationOne$", "./internal/herdr"]
      expect_output: "--- PASS: TestCoreWireGenerationOne ("
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCoreProtocolRefusals$", "./internal/herdr"]
      expect_output: "--- PASS: TestCoreProtocolRefusals ("
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreFakeIndependentSessions$", "./internal/herdr/herdrtest"]
      expect_output: "--- PASS: TestCoreFakeIndependentSessions ("
      covers: ["NFR2"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreControlTargetFence$", "./internal/herdr"]
      expect_output: "--- PASS: TestCoreControlTargetFence ("

- [x] 2. Implement `internal/agents` core parsing, known CLIs, skill filtering, and pane geometry (`team.go`, `kinds.go`, `panes.go`)
  - Requirements: `R1.AC2`, `R1.AC3`, `R1.AC4`, `R1.AC5`, `R1.AC6`, `R1.AC7`, `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `R2.AC5`, `R2.AC6`, `R2.AC7`, `R3.AC5`, `R5.AC5`, `NFR1`, `NFR2`, `NFR3`, `C3`
  - Design: Architecture ("`team.tsv`, known CLIs, skills, and command builder (`internal/agents/team.go`, `kinds.go`)", "Panes and layout geometry (`internal/agents/panes.go`)"), Options Considered (1, 2)
  - Notes: Independent of F. Create `internal/agents/team.go` (`Row`, `Team`, `ValidName`, `LoadTeam`, atomic `WriteTeam`, `RowText`, POSIX `ParseShellWords`, POSIX `shlex.quote`-compatible `ShellQuote` with safe-char set `^[A-Za-z0-9_@%+=:,./-]+$`, and `validateFactory`), `internal/agents/kinds.go` (`KindInfo`, `KnownKinds` returning `"claude"` and `"pi"` with non-nil empty `[]string{}` for `pi`, `Kinds(stdout, asJSON)` in sorted key order, `checkKind` unconditionally consuming the token following any `known.FileOptions` flag so `--settings --append-system-prompt-file {role_file}` is also refused, per-token `{role_file}`/`{name}`/`{factory}` substitution, `<[^<>\s][^<>]*>` rejection, `wantedSkills`, `resolvePiSkill` applying `expandHome` to `CLAUDE_CONFIG_DIR` and deduplicating `--skill <path>` against accumulated output `out` as well as `--no-skills`/`-ns`, `discoverClaudeSkills` scanning `skills/*/SKILL.md`, `skills/synced/*/*/SKILL.md` with `^---\r?\n([\s\S]*?)\r?\n---` and `(?m)^name:[ \t]*["']?([^"'\r\n]+)` replacing the folder basename only when `strings.TrimSpace(match[1]) != ""`, and `commands/*.md` first-wins, `--settings` stripping/JSON-object merging with operator `skillOverrides` precedence, and atomic `state/settings/<name>.json` write when `write == true`), and `internal/agents/panes.go` (`PaneRecord`, `LoadPanes` ignoring lines with `< 3` TAB-separated columns, atomic sorted 3-column `SavePanes`, `SplitDirection`, and deterministic sorted `allocatePane`). Add `internal/agents/team_kinds_panes_test.go` covering `TestAgents_TeamAndShellWords` (quoting/splitting, `ValidName`, atomic `WriteTeam`), `TestAgents_PanesAndSplitGeometry` (3-column atomic `SavePanes`, `<3`-column skip, `SplitDirection` boundaries `80`/`30`/`2.2*height`, deterministic `allocatePane` splitting and `<label> +` overflow), and `TestAgents_R5_AC5_KindsOutput` (sorted plain output and valid JSON with `"claude"` and `"pi"`, `"file_options": []` for `pi`, zero filesystem/Herdr calls).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_TeamAndShellWords$", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_TeamAndShellWords"
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreRegisterPersistence$", "./internal/round"]
      expect_output: "--- PASS: TestCoreRegisterPersistence ("
      covers: ["NFR3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreRoundMutationLock$", "./internal/round"]
      expect_output: "--- PASS: TestCoreRoundMutationLock ("
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R5_AC5_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R5_AC5_"
      covers: ["R5.AC5"]

- [x] 3. Implement `Up` and `List` in `internal/agents/agents.go` (`R1.AC3`–`R1.AC7`, `R2`, `R3`, `R5.AC1`, `R5.AC3`)
  - Requirements: `R1.AC3`, `R1.AC4`, `R1.AC5`, `R1.AC6`, `R1.AC7`, `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `R2.AC5`, `R2.AC6`, `R2.AC7`, `R3.AC1`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R3.AC6`, `R3.AC7`, `R3.AC8`, `R5.AC1`, `R5.AC3`, `NFR1`, `NFR2`, `NFR3`, `C3`
  - Design: Architecture ("Subcommand engine and telemetry daemon (`internal/agents/agents.go`)"), Failure Modes And Tradeoffs, Verification Plan
  - Notes: Independent of F (uses `internal/round.Folder.Setting` already on `origin/main`; telemetry spool emission and daemon launch are added in Task 5 after merging F's `internal/spool`). Create `internal/agents/agents.go` exporting `StartAttempts`, `RetryDelay`, `StartTimeout`, `DaemonTimeout`, `Options` (`Factory`, `Stdout`, `Stderr`, `Now`, `After`, `Herdr`, `StartDaemon`), `Up`, and `List`, plus internal `liveAgents`, `ours`, `foreign`, `tabLabel` (`TAB_LABEL` > `ROUND` > folder basename), `formatHerdrDetail` (extracting `ce.Output` when `errors.As(err, &ce)` with non-empty `ce.Output`, else `err.Error()`, with rune-safe 400-character truncation), and `startAgent` (4 attempts separated by `3 * time.Second` on `opts.After`, early stop on nil or live entry with readiness warning on stderr, immediate failure on `exec.ErrNotFound`/`fs.ErrNotExist`, fallback role prompt via `Prompt` iff `{role_file}` absent from raw `row.Args`, `started  %-26s %-13s %s\n` on stdout). In live `Up`, pre-validate every enabled row and foreign clashes before creating tabs/panes/files, refuse outside Herdr or when any enabled row is `ours` (advising `factory agents add NAME`), prune dead (`!ours`) stale entries from `panes`, save 3-column `state/panes.tsv` before each `startAgent`, keep `team.tsv` unmodified, and print `List` on stdout after all enabled rows start. Add `internal/agents/up_list_test.go` (clearing ambient OTel/Herdr/HOME/CLAUDE_CONFIG_DIR env vars in its helper via `t.Setenv`) proving every AC below with `herdrtest.Fake` and `clocktest.Clock` (including `R2.AC2` duplicate `walden, walden`, `walden, ~/.agents/skills/walden`, and pre-existing `--skill <path>` in `row.Args`; `R2.AC4` `skills/*`, `skills/synced/*/*` front matter `name:` and empty `name:` fallback, `commands/*.md`, operator `skillOverrides` precedence; `R3.AC5` `OnCall` spying on `agent start` to prove `state/panes.tsv` is already written; `R3.AC6` attempt-3 success after two 3-second fake-clock ticks with zero wall sleep and `-race`; `R3.AC7` 500-char stdout-only `herdr.CLI` error and `herdr.ErrTimeout` fallback truncated to 400 runes).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R1_AC3_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R1_AC3_"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R1_AC4_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R1_AC4_"
      covers: ["R1.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R1_AC5_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R1_AC5_"
      covers: ["R1.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R1_AC6_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R1_AC6_"
      covers: ["R1.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R1_AC7_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R1_AC7_"
      covers: ["R1.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R2_AC1_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R2_AC1_"
      covers: ["R2.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R2_AC2_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R2_AC2_"
      covers: ["R2.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R2_AC3_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R2_AC3_"
      covers: ["R2.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R2_AC4_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R2_AC4_"
      covers: ["R2.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R2_AC5_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R2_AC5_"
      covers: ["R2.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R2_AC6_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R2_AC6_"
      covers: ["R2.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R2_AC7_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R2_AC7_"
      covers: ["R2.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCoreStaticPlanAndSkills$", "./internal/agents"]
      expect_output: "--- PASS: TestCoreStaticPlanAndSkills ("
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCoreDryRunBoundaries$", "./internal/agents"]
      expect_output: "--- PASS: TestCoreDryRunBoundaries ("
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreBatchPreflight$", "./internal/agents"]
      expect_output: "--- PASS: TestCoreBatchPreflight ("
      covers: ["NFR3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreOrderedLaunchAndBinding$", "./internal/agents"]
      expect_output: "--- PASS: TestCoreOrderedLaunchAndBinding ("
      covers: ["R1.AC5"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreReadinessAndFallback$", "./internal/agents"]
      expect_output: "--- PASS: TestCoreReadinessAndFallback ("
      covers: ["NFR2"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreUncertainLaunchRecovery$", "./internal/agents"]
      expect_output: "--- PASS: TestCoreUncertainLaunchRecovery ("
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCoreRosterAndUnresolvedRows$", "./internal/agents"]
      expect_output: "--- PASS: TestCoreRosterAndUnresolvedRows ("

- [x] 4. Implement `Add` and `Remove` in `internal/agents/agents.go` (`R1.AC2`, `R4`, `R5.AC2`, `R5.AC4`)
  - Requirements: `R1.AC2`, `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC4`, `R4.AC5`, `R4.AC6`, `R4.AC7`, `R4.AC8`, `R5.AC2`, `R5.AC4`, `NFR1`, `NFR2`, `NFR3`, `C3`
  - Design: Architecture ("Subcommand engine and telemetry daemon (`internal/agents/agents.go`)"), Verification Plan
  - Notes: Independent of F. Add `Add(ctx, opts, name, like, dryRun)` and `Remove(ctx, opts, name, force)` plus `fullName` (reading `AGENT_PREFIX` via `round.Folder.Setting`) to `internal/agents/agents.go`. In `Add`: resolve existing row (stripping `#off ` when disabled, ignoring `--like`) or clone `--like` row preserving `role`, `kind`, `skills` pointer presence/value, and `args` (validating `ValidName` and trimming trailing blank lines before appending `RowText(row)` + `""`); pre-validate `buildCommand(..., write=false)` and foreign/ours clashes before touching Herdr or disk; on `--dry-run`, print `would split the largest pane of the factory and run:` and shell-quoted command without writing anything; on live `Add`, require `HERDR_ENV == "1"`, allocate pane via `allocatePane`, save 3-column `state/panes.tsv` before `startAgent`, and call `WriteTeam` only after `startAgent` succeeds (no `List` table). In `Remove`: validate factory folder and `LoadTeam` FIRST before touching Herdr, require `HERDR_ENV == "1"`, resolve `name` against `state/panes.tsv` keys, refuse if unrecorded or `ours` with `Status == "working"` without `--force`; if foreign took the name, print `agents: the name <name> now belongs to another agent (pane <other>): nothing is closed\n` to `opts.Stderr` and send zero `PaneClose` calls, else call `PaneClose` ignoring errors; delete from `panes` and save `state/panes.tsv`, prefix enabled matching row(s) in `team.tsv` with `#off ` and call `WriteTeam`, print `removed  <name> (its row in team.tsv is off; \`factory agents add <name>\` brings it back)\n` to `opts.Stdout`. Add `internal/agents/add_remove_test.go` (clearing ambient env vars via `t.Setenv`) proving `R1.AC2` (loading all row forms and preserving comments/blank lines across `Add` and `Remove` rewrites), `R4.AC1`–`R4.AC8`, `R5.AC2` (missing `herdr` across `List`, `Up`, `Add`, and `Remove` using both `AgentsErr = exec.ErrNotFound` and real `herdr.CLI{}` with empty `PATH`), and `R5.AC4` (`TabCreate` and `PaneSplit` 500-char stdout-only failure truncated to 400 runes across `Up` and `Add` using a fake `herdr` script with `herdr.CLI{}`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R1_AC2_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R1_AC2_"
      covers: ["R1.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R4_AC1_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R4_AC1_"
      covers: ["R4.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R4_AC2_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R4_AC2_"
      covers: ["R4.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R4_AC3_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R4_AC3_"
      covers: ["R4.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCoreDryRunBoundaries$", "./internal/agents"]
      expect_output: "--- PASS: TestCoreDryRunBoundaries ("
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R4_AC5_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R4_AC5_"
      covers: ["R4.AC5"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreAddPublication$", "./internal/agents"]
      expect_output: "--- PASS: TestCoreAddPublication ("
      covers: ["R4.AC1", "R4.AC5"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreRemoveOwnershipAndForce$", "./internal/agents"]
      expect_output: "--- PASS: TestCoreRemoveOwnershipAndForce ("
      covers: ["NFR3"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestCoreConfirmedRetirement$", "./internal/agents"]
      expect_output: "--- PASS: TestCoreConfirmedRetirement ("

- [x] 5. Wire `agent.lifecycle` spool records (reusing F's `internal/spool`) and bounded telemetry daemon launch (`R6`)
  - Requirements: `R6.AC1`, `R6.AC2`, `R6.AC3`, `R6.AC4`, `R6.AC5`, `R6.AC6`, `R6.AC7`, `R6.AC8`, `R6.AC9`, `NFR1`, `NFR2`, `NFR4`, `C1`, `C4`
  - Design: Architecture ("Package layout and reuse from `factory-lock` and `factory-worktree`", "Subcommand engine and telemetry daemon (`internal/agents/agents.go`)"), Options Considered (4), Failure Modes And Tradeoffs, Verification Plan
  - Notes: Create `internal/agents/telemetry.go` and wire it into `Up`, `Add`, and `Remove` in `internal/agents/agents.go`: (1) emit `agent.lifecycle` spool record version 1 lines via `internal/spool.EmitLog` (zero telemetry emission subprocesses, empty `Item` so neither `item` nor `factory.item.id` is emitted): `start` (`Severity: "INFO"`, `agent.name`, `agent.role`, `agent.kind`, `agent.pane`) on start success, `start-failed` (`Severity: "ERROR"`, `agent.name`, `agent.role`, `agent.kind`, `agent.pane`) after 4 failed attempts, and `remove` (`Severity: "INFO"`, `agent.name`, `agent.pane` captured before deleting from `panes`, omitting `agent.role` and `agent.kind`) on `Remove` success; never emit on `List`, `Kinds`, `--dry-run`, or pre-start refusals; (2) after `Up` starts every enabled row and prints `List`, if `spool.TelemetryEnabled(absFactory)` is true, run `opts.StartDaemon` (default `osStartDaemon`), bounded by `opts.After(30 * time.Second)` with process-group kill on timeout and single-line warning on failure (switched to `<absFactory>/bin/factory telemetry daemon` in stage-4 revision `telemetry-out`, task 7). Add `internal/agents/telemetry_test.go` proving `R6.AC1`–`R6.AC9`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R6_AC1_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R6_AC1_"
      covers: ["R6.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R6_AC2_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R6_AC2_"
      covers: ["R6.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R6_AC3_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R6_AC3_"
      covers: ["R6.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R6_AC4_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R6_AC4_"
      covers: ["R6.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R6_AC5_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R6_AC5_"
      covers: ["R6.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R6_AC6_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R6_AC6_"
      covers: ["R6.AC6"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestAgents_R6_AC7_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R6_AC7_"
      covers: ["R6.AC7"]
      timeout: 2m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R6_AC8_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R6_AC8_"
      covers: ["R6.AC8"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestAgents_R6_AC9_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R6_AC9_"
      covers: ["R6.AC9"]

- [x] 6. Wire `factory agents` into `internal/cli`, prove CLI contract and compiled binary end-to-end, and enforce repo gates (`R1.AC1`, `R5.AC5`, `R7`, `NFR1`–`NFR5`, `C2`, `C4`, `C5`)
  - Requirements: `R1.AC1`, `R5.AC5`, `R7.AC1`, `R7.AC2`, `R7.AC3`, `R7.AC4`, `NFR1`, `NFR2`, `NFR3`, `NFR4`, `NFR5`, `C2`, `C4`, `C5`
  - Design: Architecture ("CLI wiring (`internal/cli`)", "Shared files and merge order"), Failure Modes And Tradeoffs, Verification Plan
  - Notes: Update `internal/cli/cli.go#mainGroup` with the exact 5-line `--factory` group-help re-parse (when `parse(newFlagSet(), rest)` returns a non-`flag.ErrHelp` error, re-parse `rest` with a `--factory`-only `FlagSet`; if that returns `flag.ErrHelp`, print group usage and command list on stdout and exit 0 without touching `--factory`, else return the original exit-2 `wrong(...)` error; identical to item G so both merge cleanly). Create `internal/cli/agents.go` defining `agentsUpCommand`, `agentsAddCommand` (rejecting `--like ""` via `c.Flags.Visit` with `Wrong("--like needs the name of an agent of team.tsv")`), `agentsRemoveCommand`, `agentsListCommand`, and `agentsKindsCommand`, wrapping `internal/agents` errors as `Refuse("agents: %v", err)` (exit 1, empty stdout), calling neither `c.caller` nor `eventlog`, and adding zero fields to `internal/cli.Env`. Register all five commands in `internal/cli/commands.go`, add `"agents up": {assistant}`, `"agents add": {assistant}`, `"agents remove": {assistant}`, `"agents list": {anyone}`, `"agents kinds": {assistant}` in `internal/cli/perm.go`, add their five examples in `internal/cli/help.go` (right after `close`, before `help`), and update `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` in `internal/cli/help_test.go`. Create `internal/cli/agents_test.go` proving: `TestAgents_R1_AC1_` (`cli.Main` for `up`, `add`, `remove`, `list` with `--factory` missing, regular file, and dir without `team.tsv`, exit 1, empty stdout, `agents: ` stderr, 0 Herdr calls, 0 writes); `TestAgents_R5_AC5_CLIKinds` (`agents kinds` and `agents kinds --json` with `--factory /nonexistent` and `herdrtest.Fake`, 0 Herdr/fs/telemetry calls); `TestAgents_R7_AC1_` (all six `--help`/`-h` forms both bare and with `--factory /no/such/dir`, plus negative exit-2 checks on `agents --factory /no/such/dir up` and `agents --bogus --help`); `TestAgents_R7_AC2_` (every invalid invocation exiting 2 with empty stdout and zero side effects); `TestAgents_R7_AC3_` (`--factory <other>` from another cwd); `TestAgents_R7_AC4_` (`factory --help`, `factory help <role>` for all 6 roles, running from implementer pane, foreign pane, unset `HERDR_PANE_ID`, and while `flock` holds `state/events.lock`, leaving `board/` unchanged); and `TestAgents_EndToEndBinary` (compiling `./cmd/factory` into `t.TempDir()` and running `agents kinds --json`, `agents up --dry-run`, `agents up`, `agents list`, `agents add`, and `agents remove` against a fake `herdr` on `PATH` with `HERDR_ENV=1`). Enforce `gofmt`, `go vet ./...`, `GOOS=darwin go build -o /dev/null ./cmd/factory`, stdlib-only `go.mod` (`./cmd/factory` depends on `internal/agents` and `internal/spool`), zero `time.Sleep` and `// clock-bound` on all `time.(Second|Minute|Hour)` in new/modified `*_test.go`, no tracked compiled binary, and `bash tests/lint.sh`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R1_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestAgents_R1_AC1_"
      covers: ["R1.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R5_AC5_CLIKinds$", "./internal/cli"]
      expect_output: "--- PASS: TestAgents_R5_AC5_CLIKinds"
      covers: ["R5.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R7_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestAgents_R7_AC1_"
      covers: ["R7.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R7_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestAgents_R7_AC2_"
      covers: ["R7.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_R7_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestAgents_R7_AC3_"
      covers: ["R7.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^(TestAgents_R7_AC4_|TestCommands_R11_AC4_HelpWithExamples$|TestCommands_R11_AC5_OnlyWhatTheRoleMayRun$)", "./internal/cli"]
      expect_output: "--- PASS: TestAgents_R7_AC4_"
      covers: ["R7.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestAgents_EndToEndBinary$", "./internal/cli"]
      expect_output: "--- PASS: TestAgents_EndToEndBinary"
      timeout: 2m
    - command: ["sh", "-c", "for p in internal/herdr/core.go internal/herdr/connection.go internal/herdr/herdrtest/core.go internal/round/terminals.go internal/agents/agents.go internal/cli/agents.go; do [ -e \"$p\" ] || { echo \"missing $p\"; exit 1; }; done; out=$(gofmt -l .) && [ -z \"$out\" ] && go vet ./... && GOOS=darwin go build -o /dev/null ./cmd/factory && echo 'agents gofmt, go vet, darwin build: clean' || { printf '%s\\n' \"$out\"; exit 1; }"]
      expect_output: "agents gofmt, go vet, darwin build: clean"
    - command: ["sh", "-c", "! grep -qE '^[[:space:]]*require([[:space:]]|$)' go.mod || { echo 'go.mod has require'; exit 1; }; cmd_deps=$(go list -deps ./cmd/factory) || exit 1; printf '%s\\n' \"$cmd_deps\" | grep -qx 'github.com/andrearaponi/walden-agentic-factory/internal/agents' || { echo 'cmd/factory does not depend on internal/agents'; exit 1; }; printf '%s\\n' \"$cmd_deps\" | grep -qx 'github.com/andrearaponi/walden-agentic-factory/internal/spool' || { echo 'cmd/factory does not depend on internal/spool'; exit 1; }; out=$(go list -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' ./internal/herdr ./internal/agents ./cmd/factory) || exit 1; bad=$(printf '%s\\n' \"$out\" | grep -v '^github.com/andrearaponi/walden-agentic-factory' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'agents: standard library only'"]
      expect_output: "agents: standard library only"
    - command: ["sh", "-c", "files='internal/herdr internal/round/terminals_test.go internal/agents internal/cli/agents_test.go internal/cli/help_test.go'; for f in $files; do [ -e \"$f\" ] || { echo \"missing $f\"; exit 1; }; done; sleeps=$(grep -rn 'time\\.Sleep' --include='*_test.go' $files); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; if [ -n \"$sleeps\" ]; then printf '%s\\n' \"$sleeps\"; exit 1; fi; hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' $files); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; tracked=$(git ls-files) || exit 1; if printf '%s\\n' \"$tracked\" | grep -qxE 'factory|scripts/factory|bin/factory|cmd/factory/factory'; then echo 'a built binary is tracked'; exit 1; fi; echo 'agents timing and hygiene: clean'"]
      expect_output: "agents timing and hygiene: clean"
    - command: ["sh", "-c", "for p in internal/agents/agents.go internal/cli/agents.go; do [ -e \"$p\" ] || { echo \"missing $p\"; exit 1; }; done; bash tests/lint.sh"]
      expect_output: "0 failed"

- [x] 7. Switch telemetry launch to `bin/factory` and telemetry tests to `internal/telemetry` (revision `telemetry-out`)
  - Requirements: `R6.AC1`, `R6.AC2`, `R6.AC3`, `R6.AC4`, `R6.AC7`, `R6.AC8`, `R6.AC9`, `NFR4`, `C3`
  - Design: Architecture (revision `telemetry-out`), Verification Plan, Testability Matrix (`R6.AC1`–`R6.AC9`)
  - Notes: Completed in stage 4 (`telemetry-out`): removed Python telemetry sentinel/subprocess references from `internal/agents/telemetry.go` and `internal/agents/telemetry_test.go`, switched spool contract checks to `internal/telemetry.ParseLine` and `ExportPass` (`Options.Sources: []telemetry.Source{}`), and switched launch binary to `<absFactory>/bin/factory` (`no bin/factory`). Revision `agents-up-serve` (task 8) supersedes the `"telemetry", "daemon"` subcommand launch with `"serve", "--detach", "--factory"` unconditionally; this completed task retains the surviving stage-4 invariants (zero Python telemetry, `"no bin/factory"`, `internal/telemetry` spool validation, and `R6.AC2`–`R6.AC4` contract tests).
  - Verification:
    - command: ["sh", "-c", "if grep -rnE 'python3|telemetry_record|telemetry[.]py|--daemon' internal/agents/telemetry.go internal/agents/telemetry_test.go; then exit 1; fi; grep -q '\"no bin/factory\"' internal/agents/telemetry.go && grep -q 'telemetry\\.ParseLine' internal/agents/telemetry_test.go && grep -q 'telemetry\\.ExportPass' internal/agents/telemetry_test.go && grep -q 'Sources:' internal/agents/telemetry_test.go && grep -q 't\\.Setenv(\"PATH\", \"\")' internal/agents/telemetry_test.go && echo 'internal/agents free of legacy Python telemetry'"]
      expect_output: "internal/agents free of legacy Python telemetry"
      covers: ["R6.AC1", "R6.AC2", "R6.AC3", "R6.AC4", "NFR4"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestAgents_R6_AC[234]_", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R6_AC4_"
      covers: ["R6.AC2", "R6.AC3", "R6.AC4"]
      timeout: 5m

- [x] 8. Switch live `factory agents up` to launch `bin/factory serve --detach` unconditionally (revision `agents-up-serve`)
  - Requirements: `R3.AC2`, `R6.AC1`, `R6.AC7`, `R6.AC8`, `R6.AC9`, `R7.AC3`, `NFR1`, `NFR2`, `NFR4`, `C5`
  - Design: Architecture (revision `agents-up-serve`, "Subcommand engine and `factory serve` startup"), Verification Plan, Testability Matrix (`R3.AC2`, `R6.AC1`, `R6.AC7`–`R6.AC9`)
  - Notes: Depends on `factory-serve` tasks 6 and 7. Update `internal/agents/agents.go`: rename `Options.StartDaemon` to `Options.StartServe` and call `launchServe(ctx, absFactory, opts)` after `List(ctx, opts)` in live `Up`. Update `internal/agents/telemetry.go`: replace `launchTelemetryDaemon`/`osStartDaemon` with `launchServe`/`osStartServe` without the `if !spool.TelemetryEnabled(absFactory)` early return, executing `<absFactory>/bin/factory serve --detach --factory <absFactory>` with `Stdin = nil`, inherited env (`HERDR_ENV=1`), `SysProcAttr{Setpgid: true}`, separate pipes, and 30-second timeout kill on `opts.After(DaemonTimeout)`; print stdout verbatim on success and `agents: factory serve did not start (%s): bin/factory serve --detach starts it\n` on stderr on failure/missing/timeout while still returning `nil` (exit 0). Update `internal/agents/telemetry_test.go` (remembering to update `opts.StartDaemon` -> `opts.StartServe` in `TestAgents_R6_AC2_StartLifecycleSpoolRecords` and to use a POSIX `sh` fake `herdr`, never `python3`, so completed Task 7 step 1 stays green):
    - `TestAgents_R6_AC1_DisabledTelemetryNoStateWithServe` (replacing `TestAgents_R6_AC1_DisabledTelemetryIsNoOp`, still matching Task 5's `^TestAgents_R6_AC1_`): with telemetry disabled (unset, empty env override, `OTEL_SDK_DISABLED=TRUE`), `up` invokes only `serve --detach --factory <absFactory>` (zero `telemetry daemon` calls, `state/telemetry/` stays absent, proven with stub and real compiled `<factory>/bin/factory` using POSIX `sh` fake `herdr` on `PATH` and isolated `HOME`/`XDG_STATE_HOME`/`LOCK_DIR`/`HERDR_PANE_ID`, stopped via `serve --stop` in `t.Cleanup`), and `add`/`remove`/`list`/`kinds` invoke nothing.
    - `TestAgents_R6_AC7_UpStartsServeBothModes`: stub `<factory>/bin/factory` verifies exact args `serve --detach --factory <absFactory>`, `HERDR_ENV=1`, and verbatim stdout (`serve: started (pid N)` and `serve: already running (pid N)`) in BOTH telemetry-enabled and telemetry-disabled modes.
    - `TestAgents_R6_AC7_RealBinaryGoServe`: real compiled `./cmd/factory` at `<factory>/bin/factory` with POSIX `sh` fake `herdr` on `PATH` and isolated `HOME`/`CLAUDE_CONFIG_DIR`/`XDG_STATE_HOME`/`LOCK_DIR`/`HERDR_PANE_ID`/`NO_PROXY=127.0.0.1` proves detached `serve` holds `state/serve.lock` in BOTH modes, exports `agent.lifecycle` for `t-orch` to `telemetrytest.Collector` when enabled, and leaves `state/telemetry/` absent when disabled (stopped via `<factory>/bin/factory serve --stop` in `t.Cleanup`).
    - `TestAgents_R6_AC8_OnlyLiveUpStartsServe`: sentinel `<factory>/bin/factory` records 0 calls across `up --dry-run` (`R3.AC2`), refused `up`, failed `up`, `add`, `remove`, `list`, `kinds` in BOTH telemetry-enabled and telemetry-disabled modes.
    - `TestAgents_R6_AC9_ServeFailureIsolationAndTimeoutKill`: missing `<factory>/bin/factory`, failing script (stderr line and empty stderr), and hanging child-spawning script killed at 30 s on `clocktest.Clock` each exit 0 with team started and exact warning `agents: factory serve did not start (...): bin/factory serve --detach starts it` in BOTH telemetry modes.
    - Update `internal/cli/agents_test.go`: in `TestAgents_R7_AC3_FactoryFlagOverridesExeParent`, plant stub `<other>/bin/factory` verifying `serve --detach --factory <other>`; in `TestAgents_EndToEndBinary`, place compiled binary at `<dir>/bin/factory`, scrub `HERDR_PANE_ID`, isolate `XDG_STATE_HOME`/`LOCK_DIR`, assert `serve: started (pid ` on `agents up` stdout and `serve: running (pid ` on `factory status`, and stop via `serve --stop --factory <dir>` in `t.Cleanup`. Mark every `time.(Second|Minute|Hour)` literal with `// clock-bound`.
  - Verification:
    - command: ["sh", "-c", "if grep -rnE 'StartDaemon|osStartDaemon|launchTelemetryDaemon|bin/factory telemetry daemon starts it|\"telemetry\", \"daemon\"' internal/agents/agents.go internal/agents/telemetry.go; then exit 1; fi; grep -q 'StartServe' internal/agents/agents.go && grep -q '\"serve\", \"--detach\", \"--factory\"' internal/agents/telemetry.go && grep -q 'bin/factory serve --detach starts it' internal/agents/telemetry.go && echo 'internal/agents switched to bin/factory serve --detach'"]
      expect_output: "internal/agents switched to bin/factory serve --detach"
      covers: ["R6.AC7", "R6.AC9", "NFR4"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestAgents_R6_AC1_DisabledTelemetryNoStateWithServe$", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R6_AC1_DisabledTelemetryNoStateWithServe"
      covers: ["R6.AC1"]
      timeout: 5m
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestAgents_R6_AC7_UpStartsServeBothModes$", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R6_AC7_UpStartsServeBothModes"
      covers: ["R6.AC7"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestAgents_R6_AC7_RealBinaryGoServe$", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R6_AC7_RealBinaryGoServe"
      covers: ["R6.AC1", "R6.AC7", "NFR4"]
      timeout: 5m
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestAgents_R6_AC8_OnlyLiveUpStartsServe$", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R6_AC8_OnlyLiveUpStartsServe"
      covers: ["R6.AC8"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestAgents_R6_AC9_ServeFailureIsolationAndTimeoutKill$", "./internal/agents"]
      expect_output: "--- PASS: TestAgents_R6_AC9_ServeFailureIsolationAndTimeoutKill"
      covers: ["R6.AC9", "NFR4"]
      timeout: 5m
    - command: ["sh", "-c", "grep -q 'serve: started' internal/cli/agents_test.go || exit 1; go test -count=1 -v -run '^(TestAgents_R7_AC3_FactoryFlagOverridesExeParent$|TestAgents_EndToEndBinary$)' ./internal/cli || exit 1; hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' internal/agents/*_test.go internal/cli/agents_test.go); rc=$?; [ \"$rc\" -le 1 ] || exit 2; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); [ -z \"$bad\" ] || { printf '%s\\n' \"$bad\"; exit 1; }; test -z \"$(gofmt -l internal/agents internal/cli/agents_test.go)\" && go vet ./internal/agents ./internal/cli && echo 'factory-agents agents-up-serve proofs: pass'"]
      expect_output: "factory-agents agents-up-serve proofs: pass"
      covers: ["R7.AC3", "NFR1", "NFR2"]
      timeout: 5m
