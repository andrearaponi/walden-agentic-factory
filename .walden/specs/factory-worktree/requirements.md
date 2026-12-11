---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-10T19:47:07Z
last_modified: 2026-12-10T19:47:07Z
approved_fingerprint: sha256:2568026cbfd2440e50afcce98bbead748e60fd15e07c37fdf47e405bd0e7444c
---

# Requirements Document

<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-04 -->

## Introduction

Stage 3 of the Go runtime replaces the remaining setup, lock, agent, worktree, and notification scripts with subcommands of `bin/factory`. This feature adds two command groups to `bin/factory`:

1. `factory worktree main|add|integration|list`, replacing `scripts/worktree.sh` (creating and updating detached `_main` worktrees, creating item and `_integration` worktrees on unattached local branches with `--no-track`, refusing branch names that already exist locally or on the remote, and listing all worktrees under `wt/`).
2. `factory notify <title> [<body>]`, replacing `scripts/notify.sh` (prefixing the title with the round name when configured, recording every notification in `state/notifications.log`, delivering through Herdr, desktop notification, or terminal bell, and writing the `operator.notify` OpenTelemetry spool version 1 log record when telemetry is enabled).

Removing `scripts/worktree.sh`, `scripts/notify.sh`, `scripts/telemetry-hook.sh`, and their Bash tests, repointing roles and documentation, and revising existing specifications (`script-event-hooks`, `otel-docs-and-integration-tests`, `event-log`, and `factory-close`) belong to a later maintenance item (item E). The design of this feature waits for the design of `factory-lock` (item F) so both features share one spool writer and consistent notification wiring.

In this document:

- *the factory folder* is the folder passed to `--factory`, or else the parent of the directory containing the `factory` executable;
- *a `factory.env` setting* is read from the last matching `KEY=` line of `<factory>/factory.env` using the unquoting rule of `event-log` (stripping leading spaces and tabs, unquoting single- or double-quoted values, stripping inline `#` comments on unquoted values, handling files without a trailing newline, and performing no `$VAR` expansion); a missing `factory.env` yields empty settings;
- *the remote* is the `REMOTE` setting from `factory.env`, defaulting to `origin` when absent or empty;
- *the branch prefix* is the `BRANCH_PREFIX` setting from `factory.env`, defaulting to empty when absent;
- *the round slug* of a string is the string converted to ASCII lowercase, with each run of bytes outside `[a-z0-9._-]` replaced by `-` and leading and trailing `-` removed;
- *a safe path segment* is a non-empty string that does not start with `-`, contains neither `/` nor `\`, contains no NUL byte, and is neither `.` nor `..`;
- *the displayed title* of a notification is `[<ROUND>] <title>` when the `ROUND` setting from `factory.env` is non-empty, and `<title>` unchanged when `ROUND` is absent or empty;
- *the local machine time zone* is the machine's local time zone, independent of a caller's `TZ`, as defined in `board-views`; tests inject a fixed zone;
- *the notifier time limit* is 10 seconds on the injected clock (matching the Herdr time limit in `internal/cli`);
- *telemetry is enabled* when `OTEL_EXPORTER_OTLP_ENDPOINT` is non-empty after trimming whitespace and `OTEL_SDK_DISABLED` is not `true` (case-insensitive), reading each setting from the process environment first (even when empty) and falling back to `factory.env`, as defined in `otel-core-and-exporter`;
- *a refusal* is an exit with status `1`, an error on standard error, and empty standard output;
- *a wrong call* is an exit with status `2`, an error and usage on standard error, and empty standard output, matching `event-log` R10.

<!-- assumed: factory worktree and factory notify follow the binary-wide internal/cli convention of design-go-runtime.md section 6: --help and -h exit 0 on standard output with zero side effects (unlike scripts/notify.sh, which exited 2), and unknown flags or invalid arguments exit 2 on standard error (unlike scripts/worktree.sh, which exited 1). Both --help and rejected calls still write no state/notifications.log entry and no operator.notify telemetry record, preserving script-event-hooks R7.AC5. -->
<!-- assumed: factory worktree and factory notify require only that the target factory folder exists as a directory and do not require board/events.jsonl or team.tsv, because factory worktree main and add run right after factory init before any board events exist and scripts/worktree.sh and scripts/notify.sh read only factory.env when present. -->
<!-- assumed: factory worktree integration refuses when --branch is omitted and ROUND from factory.env produces an empty round slug (such as non-ASCII punctuation only), naming ROUND in factory.env and --branch, rather than creating a branch named "integration-". When ROUND is unset or empty in factory.env, it defaults to "round" as in scripts/worktree.sh. -->
<!-- assumed: factory notify reads ROUND solely from factory.env and adds no prefix when ROUND is absent or empty, matching scripts/notify.sh and script-event-hooks R7.AC2 (rather than falling back to the folder base name). -->
<!-- assumed: factory notify writes the operator.notify spool version 1 log record directly in-process to state/telemetry/events.jsonl without starting bin/telemetry.py, matching internal/checks/telemetry.go and preserving script-event-hooks R1, R2, R7, and R14. -->
<!-- assumed: setting FACTORY_NOTIFY_SILENT=1 in the process environment (never read from factory.env) suppresses external notification delivery (Herdr, osascript, notify-send, and the terminal bell) while still writing state/notifications.log, standard output, and (when telemetry is enabled) the operator.notify spool record with notify.channel "bell", so subprocess test harnesses isolate notifications after scripts/notify.sh is removed. -->
<!-- assumed: factory worktree subcommands and factory notify are listed in factory help orchestrator and factory help assistant (matching SKILL.md) and omitted from other roles' help, while executing for any caller without rejecting by HERDR_PANE_ID so factory lock (item F) can notify from any worker pane and operators or scripts can run worktree list from any shell. -->

## Requirements

### R1 Creating and updating factory worktrees (`factory worktree main`, `add`, `integration`)

**User Story:** As an orchestrator or assistant setting up worktrees for a round, I want `factory worktree` to fetch the operator's checkout without altering it and create isolated worktrees on fresh untracked branches, so that every agent has its own worktree and a bare push never targets the base branch.

#### Acceptance Criteria

1. `R1.AC1` IF the target factory folder does not exist or is not a directory, THEN `factory worktree` SHALL refuse the call (exit 1) naming the folder without invoking `git` or creating any file or directory.
   - Acceptance check: running `factory worktree main`, `add`, `integration`, or `list` with `--factory` pointing at a missing path or a regular file exits 1 with empty stdout, stderr naming the path, and no new directory created.
2. `R1.AC2` IF `<checkout>` is not a git checkout, or the `REMOTE` setting from `factory.env` starts with `-`, THEN `factory worktree main`, `add`, and `integration` SHALL refuse the call (exit 1) naming `<checkout>` or `REMOTE` without creating any worktree.
   - Acceptance check: passing a plain non-git directory or a missing directory as `<checkout>`, or setting `REMOTE=-bad` in `factory.env`, exits 1 with empty stdout, stderr naming the bad checkout or `REMOTE`, and nothing created under `wt/`.
3. `R1.AC3` WHEN `factory worktree main`, `add`, or `integration` runs with a valid `<checkout>`, the system SHALL fetch `<remote>` non-interactively (`GIT_TERMINAL_PROMPT=0` and `/dev/null` standard input) before creating or updating the worktree, and leave `<checkout>` on its current branch with its working tree unchanged.
   - Acceptance check: a new commit pushed to a bare remote (both default `origin` and a custom `REMOTE=upstream` in `factory.env`) after `<checkout>` was cloned is visible to `factory worktree main`, `add`, and `integration`, while `<checkout>` stays on its original branch with an unchanged working tree and `HEAD`.
4. `R1.AC4` IF fetching `<remote>` in `<checkout>` fails, THEN `factory worktree main`, `add`, and `integration` SHALL refuse the call (exit 1) naming `<remote>` and `<checkout>` without creating or modifying any worktree.
   - Acceptance check: pointing `<remote>` at a nonexistent path makes `main`, `add`, and `integration` exit 1 with empty stdout, stderr naming `<remote>` and `<checkout>`, and nothing created or changed under `wt/`.
5. `R1.AC5` WHEN resolving the base ref for `factory worktree main`, `add`, or `integration`, the system SHALL use `--base` when provided, otherwise `refs/remotes/<remote>/HEAD` when set in `<checkout>`, otherwise `<remote>/main`.
   - Acceptance check: a checkout whose `origin/HEAD` points to `origin/trunk` defaults to `origin/trunk`; a checkout without `origin/HEAD` defaults to `origin/main`; passing `--base <ref>` overrides both; passing an unresolvable `--base` exits 1 without creating a worktree or branch.
6. `R1.AC6` WHEN `factory worktree main <repo> <checkout> [--base <ref>]` runs and `wt/<repo>/_main` does not exist, the system SHALL create a detached git worktree at `<factory>/wt/<repo>/_main` on `<base>` and print `worktree: <dst> at <short HEAD> (<base>, detached; nobody works here)` on standard output.
   - Acceptance check: `wt/<repo>/_main` exists with detached `HEAD` equal to `<base>`, no new local branch exists in `<checkout>`, and stdout matches `worktree: <dst> at <short HEAD> (<base>, detached; nobody works here)`.
7. `R1.AC7` WHEN `factory worktree main <repo> <checkout> [--base <ref>]` runs and `<factory>/wt/<repo>/_main` already exists as a git worktree, the system SHALL update it in place to detached `<base>` and print `worktree: <dst> at <short HEAD> (<base>, detached; nobody works here)` on standard output.
   - Acceptance check: after advancing the remote and rerunning `factory worktree main`, `wt/<repo>/_main` has detached `HEAD` at the new commit and stdout prints the new short hash.
8. `R1.AC8` IF `<factory>/wt/<repo>/_main` exists as a regular file, symlink, or non-git directory, or updating it to detached `<base>` fails (such as uncommitted changes in `_main`), THEN `factory worktree main` SHALL refuse the call (exit 1) naming the failure without overwriting the existing file or directory.
   - Acceptance check: placing a regular file or a plain directory at `wt/<repo>/_main`, or modifying a tracked file inside `_main` so checkout conflicts, each make `factory worktree main` exit 1 with empty stdout and preserve the existing content.
9. `R1.AC9` WHEN `factory worktree add <repo> <checkout> <feature> [--base <ref>] [--branch <name>]` runs, the system SHALL choose branch `<name>` when `--branch` is provided, `<BRANCH_PREFIX>/<feature>` when `BRANCH_PREFIX` in `factory.env` is non-empty, or `<feature>` otherwise, create `<factory>/wt/<repo>/<feature>` on that new branch with `--no-track` (no upstream configured), and print `worktree: <dst> on <branch> from <base> (<short HEAD>)` on standard output.
   - Acceptance check: `wt/<repo>/<feature>` checks out the expected branch in all three naming cases (`--branch`, `BRANCH_PREFIX`, default), `git rev-parse --abbrev-ref @{upstream}` fails (no upstream), `<checkout>` stays on its own branch, and stdout matches the required line.
10. `R1.AC10` WHEN `factory worktree integration <repo> <checkout> [--base <ref>] [--branch <name>]` runs, the system SHALL choose branch `<name>` when `--branch` is provided, or `[<BRANCH_PREFIX>/]integration-<round slug>` (using `ROUND` from `factory.env`, defaulting to `round` when unset or empty) otherwise, create `<factory>/wt/<repo>/_integration` on that new branch with `--no-track`, and print `worktree: <dst> on <branch> from <base> (<short HEAD>); local only, never push it` on standard output.
    - Acceptance check: with `ROUND="Test Round 1"` and `BRANCH_PREFIX="wf"`, `wt/<repo>/_integration` checks out `wf/integration-test-round-1` with no upstream; with `ROUND` unset and `BRANCH_PREFIX` empty, it checks out `integration-round`; `--branch custom` overrides both; stdout includes `local only, never push it`.
11. `R1.AC11` IF `factory worktree integration` runs without `--branch` and `ROUND` in `factory.env` produces an empty round slug, THEN the system SHALL refuse the call (exit 1) naming `ROUND` in `factory.env` and `--branch` without creating `<factory>/wt/<repo>/_integration` or any branch.
    - Acceptance check: with `ROUND="---"` and no `--branch`, `factory worktree integration` exits 1 with empty stdout, stderr naming `ROUND` and `--branch`, and nothing created; passing `--branch custom` succeeds.

### R2 Branch, destination, and argument safety (`factory worktree`)

**User Story:** As an operator whose remote keeps merged branches behind, I want `factory worktree` to refuse existing destinations, duplicate local or remote branch names, and unsafe path or option strings before touching git, so that a new worktree never collides with an old pull request or writes outside `wt/`.

#### Acceptance Criteria

1. `R2.AC1` IF `<factory>/wt/<repo>/<feature>` (for `add`) or `<factory>/wt/<repo>/_integration` (for `integration`) already exists as a file, directory, or symlink, THEN `factory worktree` SHALL refuse the call (exit 1) naming that path without creating a branch or altering the existing path.
   - Acceptance check: pre-creating a directory, file, or symlink at the destination path causes `add` and `integration` to exit 1 naming the path, leaving the existing entry intact and creating no new branch in `<checkout>`.
2. `R2.AC2` IF `refs/heads/<branch>` already exists in `<checkout>`, THEN `factory worktree add` and `factory worktree integration` SHALL refuse the call (exit 1) naming `<branch>`, `<checkout>`, and `--branch` without creating any worktree.
   - Acceptance check: creating a second worktree for the same `<checkout>` with an existing local branch name exits 1 with empty stdout, stderr naming the branch, `<checkout>`, and `--branch`, and no destination directory created.
3. `R2.AC3` IF `refs/heads/<branch>` already exists on `<remote>` (checked via `git ls-remote --exit-code <remote> refs/heads/<branch>`), THEN `factory worktree add` and `factory worktree integration` SHALL refuse the call (exit 1) naming `<branch>`, `<remote>`, and `--branch` without creating any worktree or local branch.
   - Acceptance check: when a branch exists only on the bare remote (not in `<checkout>`'s `refs/heads/`), `add` and `integration` exit 1 naming the branch, `<remote>`, and `--branch`, leaving `wt/` unchanged and creating no local branch.
4. `R2.AC4` IF checking `<remote>` for `refs/heads/<branch>` fails with an error other than branch-not-found, THEN `factory worktree add` and `factory worktree integration` SHALL refuse the call (exit 1) naming `<remote>` without creating any worktree or local branch.
   - Acceptance check: simulating a non-2 `ls-remote` error (such as exit 128) causes `add` and `integration` to exit 1 naming `<remote>` with nothing created under `wt/` and no local branch created.
5. `R2.AC5` IF `<repo>` or `<feature>` is not a safe path segment, or `--base` or `--branch` is given an empty value or a value starting with `-`, THEN `factory worktree` SHALL reject the call as a wrong call (exit 2) naming the bad argument or option without invoking `git` or touching disk.
   - Acceptance check: passing `../escape`, `a/b`, `.`, `..`, or `-bad` for `<repo>` or `<feature>`, or `--base ""`, `--base -x`, `--branch ""`, or `--branch -x`, each exit 2 with empty stdout, usage on stderr, and zero filesystem changes.

### R3 Listing factory worktrees (`factory worktree list`)

**User Story:** As an orchestrator or operator inspecting a round, I want `factory worktree list` to show every git worktree under `wt/` with its branch, short commit hash, and uncommitted tracked file count without modifying git state, so that I can see active worktrees at a glance.

#### Acceptance Criteria

1. `R3.AC1` WHEN `factory worktree list` runs, the system SHALL scan `<factory>/wt/<repo>/<name>` in sorted `<repo>` and `<name>` order, skip non-directories and non-git directories, and print one line per git worktree formatted as `%-44s %-44s %s  %s uncommitted\n` showing `wt/<repo>/<name>`, the checked-out branch or `(detached)`, the short `HEAD` hash, and the count of uncommitted tracked paths (`--untracked-files=no`).
   - Acceptance check: with a clean branch worktree, a detached `_main` worktree, a branch worktree containing one modified tracked file and one untracked file, and a plain non-git folder under `wt/`, stdout lists only the three git worktrees in sorted order with `(detached)` for `_main` and `1 uncommitted` (ignoring the untracked file) for the modified worktree.
2. `R3.AC2` WHEN `<factory>/wt` does not exist or contains no valid git worktrees, `factory worktree list` SHALL print empty standard output and exit 0.
   - Acceptance check: running `factory worktree list` on a fresh factory directory with no `wt/` folder, and on one with only empty folders under `wt/`, prints empty stdout and exits 0.
3. `R3.AC3` WHEN any `factory worktree` subcommand runs, the system SHALL acquire no `state/events.lock`, leave `board/` unchanged, write no telemetry spool record, and (`list`) run git with `--no-optional-locks`.
   - Acceptance check: running `worktree main`, `add`, `integration`, and `list` while another process holds `state/events.lock` and with telemetry enabled succeeds, leaves `board/` untouched, leaves `state/telemetry/` untouched, and `list` leaves `.git/index` mtime unchanged.

### R4 Operator notification formatting and log file (`factory notify`)

**User Story:** As an operator running several factories, I want `factory notify` to prefix each notification with the round name, record it in `state/notifications.log`, and print a summary line, so that I know which factory asked and have a timestamped record of every notification.

#### Acceptance Criteria

1. `R4.AC1` IF the target factory folder does not exist or is not a directory, THEN `factory notify` SHALL refuse the call (exit 1) naming the folder with empty standard output, creating no directory, delivering no notification, and writing no telemetry record.
   - Acceptance check: running `factory notify --factory <missing> "title" "body"` exits 1 with empty stdout, stderr naming `<missing>`, no directory created, zero notifier calls, and zero telemetry writes.
2. `R4.AC2` WHEN `factory notify <title> [<body>]` runs on a valid factory folder, the system SHALL form the displayed title as `[<ROUND>] <title>` if the `ROUND` setting in `factory.env` is non-empty, or as `<title>` unchanged if `ROUND` is absent or empty.
   - Acceptance check: with `ROUND="r1"` in `factory.env`, the displayed title is `[r1] title` in `state/notifications.log`, notifier input, stdout, and spool `body`; without `ROUND` (or with `factory.env` missing), all four hold `title` unchanged.
3. `R4.AC3` WHEN `factory notify <title> [<body>]` runs on a valid factory folder, the system SHALL ensure `state/` exists and append one TAB-separated line `<YYYY-MM-DD HH:MM>\t<displayed title>\t<body>\n` (formatted in the local machine time zone from the injected clock) to `<factory>/state/notifications.log`.
   - Acceptance check: calling `factory notify "Alert" "Need OK"` and then `factory notify "Ping"` appends two lines with the injected clock's local `YYYY-MM-DD HH:MM` timestamp, the first ending `\tNeed OK\n` and the second ending `\t\n`.
4. `R4.AC4` WHEN `factory notify <title> [<body>]` runs on a valid factory folder, the system SHALL print `notify: <displayed title> — <body>` on standard output when `<body>` is non-empty and `notify: <displayed title>` when `<body>` is empty.
   - Acceptance check: with non-empty body stdout ends with `notify: [r1] Alert — Need OK\n`; with omitted or empty body stdout ends with `notify: [r1] Alert\n` with no trailing dash.
5. `R4.AC5` IF `state/` or `state/notifications.log` cannot be created or written, THEN `factory notify` SHALL print one warning line on standard error naming `state/notifications.log`, still attempt notification delivery and print the standard output summary, and exit 0.
   - Acceptance check: placing a directory at `state/notifications.log` causes `factory notify "Alert" "body"` to exit 0, print a warning naming `state/notifications.log` on stderr, still call the active notifier, and still print `notify: Alert — body` on stdout.

### R5 Notification channel cascade and test isolation (`factory notify`)

**User Story:** As an operator or test runner, I want `factory notify` to try Herdr first, then desktop notifications, then the terminal bell without ever failing the caller, and to honor an explicit silent switch in tests, so that alerts reach me in production and never interrupt automated test runs.

#### Acceptance Criteria

1. `R5.AC1` WHILE `HERDR_ENV` equals `1` and `FACTORY_NOTIFY_SILENT` is not `1`, WHEN `factory notify` delivers a notification, the system SHALL invoke Herdr through `internal/herdr` (bounded by the notifier time limit) passing `notification show <displayed title> --body <body> --sound request` when `<body>` is non-empty and `notification show <displayed title> --sound request` (omitting `--body`) when `<body>` is empty, and on success record channel `herdr` without invoking desktop notifiers or writing `\a`.
   - Acceptance check: with `HERDR_ENV=1` and a succeeding fake Herdr, `factory notify "t" "b"` sends `notification show` with `--sound request` and `--body b`, `factory notify "t"` omits `--body`, desktop notifiers receive zero calls, stdout has no `\a`, and the channel is `herdr`.
2. `R5.AC2` WHEN `HERDR_ENV` is not `1`, or Herdr is unavailable, fails, or exceeds the notifier time limit (while `FACTORY_NOTIFY_SILENT` is not `1`), `factory notify` SHALL try macOS `osascript` (passing `<displayed title>` and `<body>` as two `argv` items to `on run argv` so untrusted text is never interpolated into AppleScript) and, if `osascript` is unavailable, fails, or exceeds the notifier time limit, Linux `notify-send` (passing `-- <displayed title> <body>`), suppressing their output and recording channel `desktop` on the first one that exits 0.
   - Acceptance check: when Herdr fails or hangs past the notifier time limit (or `HERDR_ENV` is unset) and `osascript` succeeds, `osascript` receives the exact `argv` pair and `notify-send` is not called (channel `desktop`); when `osascript` fails, hangs, or is absent and `notify-send` succeeds, `notify-send` is called and the channel is `desktop`; a title containing quotes or leading `-` is passed as literal data.
3. `R5.AC3` IF Herdr, `osascript`, and `notify-send` are all unavailable, fail, or exceed the notifier time limit (while `FACTORY_NOTIFY_SILENT` is not `1`), THEN `factory notify` SHALL write `\a` to standard output before the summary line, record channel `bell`, and exit 0.
   - Acceptance check: when all three notifiers fail, hang past the notifier time limit, or are absent, stdout starts with `\a` followed by `notify: ...`, channel is `bell`, and exit status is 0.
4. `R5.AC4` WHILE `FACTORY_NOTIFY_SILENT` equals `1` in the process environment (ignoring any value in `factory.env`), WHEN `factory notify` runs, the system SHALL skip Herdr, `osascript`, `notify-send`, and `\a`, still append `state/notifications.log`, print the summary line without `\a`, record channel `bell`, and exit 0.
   - Acceptance check: with `FACTORY_NOTIFY_SILENT=1` and `HERDR_ENV=1`, fake Herdr and fake desktop notifiers receive zero calls, stdout contains no `\a`, `state/notifications.log` receives the line, and when telemetry is enabled the spool record carries `notify.channel` equal to `bell`; putting `FACTORY_NOTIFY_SILENT=1` only in `factory.env` does not silence delivery.

### R6 Notification telemetry spool record (`operator.notify`)

**User Story:** As an operator using OpenTelemetry, I want `factory notify` to append the exact `operator.notify` spool version 1 log record in-process when telemetry is enabled and do nothing when disabled, so that notification counts and channels reach the backend without spawning Python or affecting exit status.

#### Acceptance Criteria

1. `R6.AC1` WHILE telemetry is enabled, WHEN `factory notify <title> [<body>]` runs on a valid factory folder, the system SHALL append in-process (starting zero `bin/telemetry.py` subprocesses and making zero network requests) one spool record version 1 JSON line to `<factory>/state/telemetry/events.jsonl` with `v` equal to `1`, `kind` equal to `"log"`, `time` equal to Unix epoch seconds rounded to 6 decimal places from the injected clock, `body` equal to the displayed title, `severity` equal to `"INFO"`, `attrs` containing `event.name: "operator.notify"` and `notify.channel` (`"herdr"`, `"desktop"`, or `"bell"`), and neither `item` nor `factory.item.id`.
   - Acceptance check: enabling telemetry (including via `factory.env` with an inline `#` comment and no trailing newline), even when invoked from inside an item worktree, produces one JSON line in `state/telemetry/events.jsonl` with those exact fields, zero HTTP requests, zero subprocess invocations of `bin/telemetry.py`, and clean parsing by `scripts/telemetry_record.py` (`parse_line`).
2. `R6.AC2` WHEN `factory notify` appends an `operator.notify` spool record with a non-empty `<body>`, the system SHALL place `<body>` solely under `content["notify.body"]` and not in `body` or `attrs`.
   - Acceptance check: a call with body `marker-123` writes `"content":{"notify.body":"marker-123"}` and does not place `marker-123` in `body` or `attrs`.
3. `R6.AC3` WHEN `factory notify` appends an `operator.notify` spool record with an omitted or empty `<body>`, the system SHALL omit the `content` key from the JSON line.
   - Acceptance check: calls with one argument (`factory notify "title"`) and with an empty second argument (`factory notify "title" ""`) each write a JSON object with no `"content"` key.
4. `R6.AC4` WHILE telemetry is disabled (`OTEL_EXPORTER_OTLP_ENDPOINT` unset or empty, or `OTEL_SDK_DISABLED` equal to `true` case-insensitively, with process environment winning over `factory.env` even when empty), WHEN `factory notify` runs, the system SHALL start zero telemetry subprocesses and neither create nor modify anything under `<factory>/state/telemetry`.
   - Acceptance check: with endpoint unset, with `OTEL_EXPORTER_OTLP_ENDPOINT=""` overriding `factory.env`, and with `OTEL_SDK_DISABLED=TRUE # off` in `factory.env`, a missing `state/telemetry/` stays missing and an existing spool file stays unchanged.
5. `R6.AC5` IF writing `<factory>/state/telemetry/events.jsonl` fails while telemetry is enabled, THEN `factory notify` SHALL print one warning line on standard error naming `state/telemetry` (with no stack trace), keep standard output byte-identical to a telemetry-disabled run, and exit 0.
   - Acceptance check: placing a regular file at `state/telemetry` causes `factory notify "t" "b"` to exit 0, emit stdout byte-identical to a disabled run, and print one stderr line naming `state/telemetry` with no `Traceback` or `goroutine`.
6. `R6.AC6` WHEN `factory notify` exits 2 for wrong arguments, exits 1 for a missing factory folder, or exits 0 for `--help`/`-h`, the system SHALL write no `state/notifications.log` entry and no `operator.notify` spool record, and leave `state/telemetry/` untouched.
   - Acceptance check: with telemetry enabled, calls with no args, empty title `""`, unknown flag, missing `--factory`, and `--help` leave `state/notifications.log` and `state/telemetry/` absent.

### R7 Command-line interface, help, and caller access

**User Story:** As an orchestrator, assistant, or operator using `bin/factory`, I want `factory worktree` and `factory notify` to follow the binary's uniform help, flag, exit-status, and role-listing conventions, so that every command of the binary behaves predictably.

#### Acceptance Criteria

1. `R7.AC1` WHEN `factory worktree --help`, `factory worktree -h`, `factory worktree <subcommand> --help`, `factory worktree <subcommand> -h`, `factory notify --help`, or `factory notify -h` runs, the system SHALL print its usage (`usage: factory worktree ...` or `usage: factory notify ...`) and options on standard output, print nothing on standard error, exit 0, and perform zero filesystem, git, Herdr, desktop, or telemetry side effects.
   - Acceptance check: each help form exits 0 with the matching `usage:` line on stdout, empty stderr, and succeeds even when `--factory` names a missing directory, leaving all files untouched.
2. `R7.AC2` IF `factory worktree` is called with no subcommand, an unknown subcommand, an unknown flag (including `--branch` on `main` or `list`, or `--base` on `list`), or wrong positional argument count, OR `factory notify` is called with no title, an empty title `""`, more than two positional arguments, or an unknown flag, THEN the system SHALL exit 2 with the error and usage on standard error, empty standard output, and zero side effects.
   - Acceptance check: `factory worktree`, `factory worktree bogus`, `factory worktree main app /tmp --branch x`, `factory worktree list extra`, `factory notify`, `factory notify ""`, `factory notify a b c`, and `factory notify --unknown a` each exit 2 with empty stdout, usage on stderr, and zero side effects.
3. `R7.AC3` WHEN `--factory <folder>` is passed to any `factory worktree` subcommand or `factory notify`, the system SHALL operate on `<folder>` instead of the executable's parent directory.
   - Acceptance check: invoking `worktree main`, `add`, `integration`, `list`, and `notify` with `--factory <other>` from another working directory reads `<other>/factory.env` and writes only under `<other>/wt/` or `<other>/state/`.
4. `R7.AC4` The system SHALL list `worktree main`, `worktree add`, `worktree integration`, `worktree list`, and `notify` in `factory --help`, in `factory help orchestrator`, and in `factory help assistant` (each with a valid example that passes `--help`), omit them from `factory help` for `spec`, `implementer`, `reviewer`, and `tester`, and execute all of them for any caller (outside Herdr, from any agent pane, or from a foreign pane) without querying Herdr for caller identity or rejecting the caller by pane.
   - Acceptance check: `factory --help`, `factory help orchestrator`, and `factory help assistant` include all five commands with examples passing `--help`; the other four roles' `factory help` output omits them; running `worktree list` and `notify` from an implementer pane, a foreign pane, and with `HERDR_PANE_ID` unset succeeds without calling `herdr agent list`.

## Non-Functional Requirements

- `NFR1` **Standard library only and portability.** The Go implementation uses only the Go standard library (`go.mod` stays without `require` directives), uses no GNU-only CLI flags, and passes `gofmt -l .`, `go vet ./...`, and `go test ./...` on Linux and macOS. Bridges: all criteria.
- `NFR2` **Fast, deterministic, offline tests.** Every criterion is proven by Go tests using local temporary git repositories, injected clock, time zone, Herdr, and desktop notifier seams, zero network access, and zero whole-second sleeps; any fail-safe deadline literal in `*_test.go` carries the `// clock-bound` marker. Bridges: `R1.AC3`, `R4.AC3`, `R5.AC1`, `R5.AC2`, `R6.AC1`.
- `NFR3` **Command and path safety.** Arguments are never passed through a shell; untrusted `<repo>`, `<feature>`, `--base`, `--branch`, and `REMOTE` values are validated before `git` is invoked; `osascript` receives notification strings as `argv` items rather than interpolated AppleScript; `notify-send` receives `--` before the title. Bridges: `R1.AC2`, `R2.AC5`, `R5.AC2`.
- `NFR4` **Notification and telemetry failure isolation.** Failures in Herdr, desktop notifiers, `state/notifications.log`, or `state/telemetry/events.jsonl` never cause `factory notify` to exit non-zero or alter its summary line on standard output; disabled telemetry touches nothing under `state/telemetry/` and starts zero subprocesses. Bridges: `R4.AC5`, `R5.AC3`, `R6.AC4`, `R6.AC5`.
- `NFR5` **Read-only on round boards and lock-free.** Neither `factory worktree` nor `factory notify` acquires `state/events.lock` or modifies `board/`; `factory worktree list` runs git with `--no-optional-locks`. Bridges: `R3.AC3`.

## Constraints And Dependencies

- `C1` **Design dependency on item F (`factory-lock`).** The design of `factory-worktree` waits for the approved design of `factory-lock` (item F) so both features reuse the same in-process OpenTelemetry spool v1 writer and share a clean in-process notification interface for `factory lock`'s dirty-mark alerts.
- `C2` **Shared CLI and Herdr files.** Adding `worktree` and `notify` to `internal/cli/commands.go`, `internal/cli/perm.go`, `internal/cli/help.go`, and `internal/cli/help_test.go` (`TestCommands_R11_AC5_OnlyWhatTheRoleMayRun`) touches files also updated by items F, H, and I. Extending `internal/herdr` to support `--sound request` and optional `--body` must preserve existing `factory ask` notification behavior and `internal/herdr/herdr_test.go`.
- `C3` **Legacy scripts and stage-0 specs stay intact.** `scripts/worktree.sh`, `scripts/notify.sh`, `scripts/telemetry-hook.sh`, their Bash tests, templates, roles, documentation, and existing specifications (`script-event-hooks`, `otel-docs-and-integration-tests`, `event-log`, `factory-close`) are not removed or modified in this feature (removing legacy scripts and repointing callers belongs to item E). `tests/lint.sh` and existing tests keep passing.
- `C4` **One package for Herdr and public repository hygiene.** Herdr is reached exclusively through `internal/herdr` with a fake in tests. No private path, host name, LAN address, vendor name, or factory script path appears in any tracked file.
- `C5` **Go standard library and no committed binary.** `go.mod` remains dependency-free and no compiled binary is committed.

## Out Of Scope

- Removing `scripts/worktree.sh`, `scripts/notify.sh`, `scripts/telemetry-hook.sh`, `tests/init.test.sh`, or repointing `tests/lib.sh`, `tests/hooks.test.sh`, `tests/telemetry-round.test.sh`, roles, `assets/factory/`, `SKILL.md`, `README.md`, and `references/` to `bin/factory worktree` and `bin/factory notify` (item E).
- Revising existing specifications (`script-event-hooks`, `otel-docs-and-integration-tests`, `event-log`, `factory-close`) to reference `bin/factory worktree` and `bin/factory notify` (item E).
- Changing `factory ask`'s built-in Herdr notification to add round prefixes, `state/notifications.log`, desktop fallbacks, or `operator.notify` telemetry.
- Adding `--needs-answer` or any other unscheduled option from `references/lessons.md` section 12 backlog.
- Removing worktrees or deleting branches (owned by `factory close`).
- Appending events to `board/events.jsonl` from `factory worktree` or `factory notify`.
