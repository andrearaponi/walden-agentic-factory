---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-12T10:43:49Z
last_modified: 2026-12-12T10:43:49Z
approved_fingerprint: sha256:1b5eb4da0a525e62271ced40e1932cfd5185b1db13c93c223061f8576f7f649b
---

# Requirements Document

<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-04 -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-10, for the stage-3 revision setup-out -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-11, for the stage-4 revision telemetry-out -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-12, for the revision agents-up-serve -->

## Introduction

Stage 1 (`event-log`, `factory-commands`, `board-views`, and `factory-wait`) moved round state into `board/events.jsonl` and generated Markdown views so the 0.3.1 Python and Bash readers could keep running. Stage 2 replaces those Markdown readers with Go commands of `bin/factory` that read `board/events.jsonl` directly through the state function of `event-log`.

This feature adds `factory close [--product <product-dir>] [--remove-merged]`, replacing the behavior of `scripts/close.py`. It keeps the round's retrospective, plan, and metrics report in the product's factory folder with local machine paths removed, lists every worktree under `wt/` as either still needed or no longer needed by reading item status from `board/events.jsonl` rather than `board/STATUS.md`, removes unneeded worktrees only across a two-run operator confirmation when no factory agent is running and the log is readable, records close state and clears the round from the product's `.open-rounds`, and preserves the OpenTelemetry close hooks using in-process spool emission and the Go telemetry commands of `bin/factory`.

The existing specifications `script-event-hooks` (R9), `agent-session-tracing` (R11.AC5), and `factory-metrics-and-lifecycle` (R19) govern how closing a round interacts with telemetry and open Claude Code sessions. Those behaviors stay active in `factory close` (`R6`).

**Revision `setup-out` (stage 3, 2026-12-10).** Stage 3 removes `scripts/agents.py` and `scripts/worktree.sh`, replacing them with `bin/factory agents` (`factory-agents`) and `bin/factory worktree` (`factory-worktree`). `R4.AC5` and `R6.AC6` now print `bin/factory agents remove <name>` in place of `agents.py remove <name>`, and the user-facing branch-retention notice under `R4.AC10` names `bin/factory worktree` in place of `worktree.sh`.

**Revision `telemetry-out` (stage 4, 2026-12-11).** Stage 4 removes the Python telemetry scripts and moves the telemetry exporter and daemon into `bin/factory` (`otel-core-and-exporter`, `factory-metrics-and-lifecycle`, `script-event-hooks`). `factory close` now appends the `round.closed` log record directly in-process via `internal/spool` (`R6.AC1`), stops any running daemon via `<factory>/bin/factory telemetry stop` (`R6.AC3`, `R6.AC4`), and runs the bounded final export via `<factory>/bin/factory telemetry export --final` (`R6.AC8`, `R6.AC9`, with failure guidance naming `bin/factory telemetry export`).

**Revision `agents-up-serve` (2026-12-12).** Trial of 0.7.0 showed that with telemetry disabled `factory close` did not stop a running `factory serve` process because `serve` held only `state/serve.lock` and not `state/telemetry/daemon.lock`. Now that `factory agents up` starts `factory serve` detached whether telemetry is enabled or disabled (`factory-agents`, `factory-serve`), `factory close` stops any running `factory serve` holding `state/serve.lock` in both cases (`R6.AC10`, `R6.AC11`) before checking for a standalone telemetry daemon and running final export, while still leaving `state/telemetry/` untouched when telemetry is disabled (`R6.AC5`, `NFR4`). All other requirements of `factory-close` stay unchanged.

In this document:

- *the factory folder*, *the log* (`board/events.jsonl`), *an event*, *a cut line*, *the state*, and *the state function* have the meanings defined in `event-log`;
- *the local machine time zone* is the machine's local time zone, independent of a caller's `TZ`, as defined in `board-views`; tests inject a fixed zone;
- *the round name* is the value of `ROUND` from `factory.env` (using the unquoting rule of `event-log`), falling back to `round` from `log.opened` when present, and then to the base name of the factory folder;
- *the round slug* is the round name converted to lowercase, with each run of characters outside `[a-z0-9._-]` replaced by `-` and leading and trailing `-` removed; a slug is valid only when it is non-empty and starts with `[a-z0-9]`;
- *an over phase* is `delivered`, `merged`, `done`, or `dropped`; *a not-over item* is an item in the folded log whose phase is not an over phase;
- *a readable log* means `board/events.jsonl` exists as a readable regular file, contains at least one valid complete event, and has zero invalid complete lines; a trailing cut line is ignored;
- *the lock folder* is `LOCK_DIR` from `factory.env` (expanding a leading `~` to `$HOME`), or else `$XDG_STATE_HOME/agentic-factory/locks`, or else `$HOME/.local/state/agentic-factory/locks`;
- *telemetry is enabled* when `OTEL_EXPORTER_OTLP_ENDPOINT` is non-empty after trimming whitespace and `OTEL_SDK_DISABLED` is not `true` (case-insensitive), reading each setting from the process environment first (even when empty) and falling back to `factory.env`, as defined in `otel-core-and-exporter`;
- *the OTLP timeout* is `OTEL_EXPORTER_OTLP_TIMEOUT` read by the same rule as a positive integer in milliseconds, defaulting to 10000 milliseconds (10 seconds);
- *a running agent of this factory* is an agent recorded in `state/panes.tsv` that Herdr lists with the same name and the same pane identifier;
- *a Claude Code agent of this factory* is an agent whose non-comment row in `team.tsv` has at least three TAB-separated columns with `claude` in the third column;
- *an open Claude Code session* of a Claude Code agent is the newest `*.jsonl` file directly inside the factory's Claude Code session folders (ordered by modification time, then path) whose last non-empty `agentName` field equals that agent and that contains no JSON line with `"type": "cost-state"`;
- *a refusal* is an exit with status `1`, an error on standard error, and empty standard output; *a wrong call* is an exit with status `2`, an error and usage on standard error, and empty standard output, matching `event-log` R10.

<!-- assumed: factory close is a reader of board/events.jsonl and does not append a round.closed event to board/events.jsonl. That preserves re-closing a round multiple times (first list, second --remove-merged, later after retrospective), closing when board/events.jsonl is absent or damaged, and resuming a round after deleting state/closed. The round.closed log is still emitted to the OpenTelemetry spool when telemetry is enabled (R6.AC1). -->
<!-- assumed: factory close generates numbers.txt through factory metrics rather than scripts/metrics.py so that numbers.txt reads board/events.jsonl and keeps working and passing delivery preflight after item E removes scripts/metrics.py. -->
<!-- assumed: user-facing messages and help text of factory close name factory close, factory metrics, bin/factory agents, bin/factory worktree, and bin/factory telemetry instead of legacy scripts removed across stages 2 to 4. -->
<!-- assumed: factory close is listed under factory help assistant and runs for any caller without rejecting foreign panes, because the operator or assistant runs it from a shell inside or outside Herdr. -->
<!-- assumed: when a not-over item declares a worktree in board/events.jsonl, matching compares the cleaned relative path wt/<repo>/<name> (and repo plus base name). A worktree declared by an over item is owned by that item and is not treated as an unowned worktree even if another not-over item has a missing worktree. -->

## Requirements

### R1 Factory validation, product resolution, and round identity

**User Story:** As an operator closing a round, I want `factory close` to verify the factory folder, product target, and round identity before copying any files, so that one round never overwrites another round's record in a shared product repository.

#### Acceptance Criteria

1. `R1.AC1` IF the target factory folder lacks a regular file `team.tsv` or a directory `board`, THEN `factory close` SHALL refuse the call (exit 1) naming the folder without creating or modifying any file and without invoking any telemetry command or writing any telemetry record.
   - Acceptance check: running `factory close --factory <dir> --product <product>` on a directory missing `team.tsv`, on one where `team.tsv` is a directory, and on one missing `board/` each exit 1 with empty stdout, stderr naming `<dir>`, no files written in `<dir>` or `<product>`, and zero telemetry calls.
2. `R1.AC2` WHEN `factory close` resolves the product folder, the system SHALL use the path given to `--product`, falling back to the `product: <dir>` line of `state/origin` when `--product` is omitted.
   - Acceptance check: a round initialized with `state/origin` closes into its recorded product without `--product`; passing `--product <other>` closes into `<other>` instead.
3. `R1.AC3` IF neither `--product` nor `state/origin` provides a non-empty product path, THEN `factory close` SHALL refuse the call (exit 1) stating that `--product` is needed, without writing `state/closed`.
   - Acceptance check: a plain round without `state/origin` run without `--product` exits 1 naming `--product`, writes no `state/closed`, and succeeds when `--product <product>` is passed.
4. `R1.AC4` IF the resolved product path does not exist or has no `factory/` directory, THEN `factory close` SHALL refuse the call (exit 1) naming the product path without creating or modifying any file.
   - Acceptance check: passing `--product` pointing at a missing path and at an empty directory without `factory/` each exit 1 naming that path and leave `state/closed` absent.
5. `R1.AC5` IF the round name does not produce a valid round slug, THEN `factory close` SHALL refuse the call (exit 1) naming the round name and `ROUND` in `factory.env`, without creating or modifying any file.
   - Acceptance check: rounds with `ROUND="—"` and `ROUND="."` each exit 1 naming `ROUND` in `factory.env`, create nothing under `<product>/rounds/`, and leave `state/closed` absent.
6. `R1.AC6` WHEN closing a round, `factory close` SHALL reuse the round mark from `state/id` (creating `state/` and writing a new 16-character lowercase hexadecimal mark atomically when absent) and write `<product>/rounds/<slug>/.round` with that mark.
   - Acceptance check: closing a round with no `state/id` creates `state/id` with 16 hex characters and writes the same mark to `<product>/rounds/<slug>/.round`; closing the same round a second time reuses the same mark.
7. `R1.AC7` IF `<product>/rounds/<slug>` already exists, is non-empty, and its `.round` content does not equal this folder's `state/id`, THEN `factory close` SHALL refuse the call (exit 1) naming `<product>/rounds/<slug>` and `ROUND` in `factory.env`, leaving `<product>/rounds/<slug>` untouched and `state/closed` absent.
   - Acceptance check: closing a second factory folder with the same round name against the same product exits 1, preserves the first round's kept files unchanged, and writes no `state/closed` in the second folder.
8. `R1.AC8` IF `state/`, `state/id`, or `state/close.checkouts` cannot be created or written, THEN `factory close` SHALL refuse the call (exit 1) naming the file or folder, keeping nothing in `<product>/rounds/<slug>`, leaving `state/closed` absent, and leaving `<product>/.open-rounds` unchanged.
   - Acceptance check: making `state/` unwritable or placing a directory at `state/close.checkouts` makes `factory close` exit 1, creates no `<product>/rounds/<slug>`, writes no `state/closed`, and leaves the round's entry in `<product>/.open-rounds`.

### R2 Keeping round artifacts and scrubbing local paths

**User Story:** As an operator sharing a product factory repository, I want `factory close` to copy `RETRO.md`, `PLAN.md`, and `numbers.txt` into `<product>/rounds/<slug>/` with all machine-local paths removed, so that no local filesystem paths leak into the shared repository.

#### Acceptance Criteria

1. `R2.AC1` WHEN `factory close` runs, the system SHALL collect unique absolute `(repo, path)` operator checkout pairs from (a) every git worktree under `wt/<repo>/<name>` via `git worktree list --porcelain`, (b) any prior `state/close.checkouts` file, and (c) every Markdown table in `PLAN.md` whose second header cell contains `checkout` (case-insensitive, stripping `*` and `` ` `` from cell 1 or using `a repository` when empty, and taking the backtick-quoted or plain absolute path from cell 2 with trailing `/` stripped), and atomically write those pairs as `repo<TAB>path` lines to `state/close.checkouts` before writing kept files.
   - Acceptance check: a round whose `wt/` worktrees were removed before closing still scrubs checkouts named in `PLAN.md` (backticked repo, trailing slash, empty repo cell becoming `a repository`, skipping non-path cells and tables without a `checkout` column); a round closed again after its `wt/` worktrees are removed still scrubs checkouts remembered in `state/close.checkouts`.
2. `R2.AC2` WHEN `factory close` writes `RETRO.md`, `PLAN.md`, or `numbers.txt` into `<product>/rounds/<slug>/`, the system SHALL replace (longest path first, ignoring empty strings and `/`): the factory folder path, its real path, and any absolute path in a `Factory folder: \`<path>\`` line of `PLAN.md` with `<the folder of the round>`; each known checkout path and its real path with `<the checkout of <repo>>`; and `$HOME` with `~`.
   - Acceptance check: kept copies of `RETRO.md`, `PLAN.md`, and `numbers.txt` contain `<the folder of the round>`, `<the checkout of app>`, and `~` in place of the factory path, checkout path, and `$HOME`, with zero occurrences of those raw local paths.
3. `R2.AC3` WHEN `RETRO.md` or `PLAN.md` exists in the factory folder, `factory close` SHALL atomically write its scrubbed copy to `<product>/rounds/<slug>/`, overwriting any earlier copy, and list the kept filenames on standard output.
   - Acceptance check: after editing `RETRO.md` and closing again, `<product>/rounds/<slug>/RETRO.md` holds the updated scrubbed text and stdout lists `RETRO.md` and `PLAN.md` under `kept in <kept>:`.
4. `R2.AC4` IF `RETRO.md` or `PLAN.md` does not exist in the factory folder, THEN `factory close` SHALL remove any earlier kept copy of that file from `<product>/rounds/<slug>/`, print a notice that nothing of it is kept, and still close the round.
   - Acceptance check: removing `RETRO.md` after a first close and closing again deletes `<product>/rounds/<slug>/RETRO.md`, prints `RETRO.md is not in this folder: nothing of it is kept`, and exits 0.
5. `R2.AC5` WHEN `RETRO.md` is kept, `factory close` SHALL print a notice stating that `RETRO.md` has no action if and only if its `## Actions` table contains no non-empty data row beyond the `Action` header and separator rows.
   - Acceptance check: a close with the template's empty `## Actions` table prints `RETRO.md has no action`; adding a filled action row and closing again omits that line.
6. `R2.AC6` WHEN `factory close` runs, the system SHALL generate the round's metrics report via `factory metrics` and atomically write its scrubbed output to `<product>/rounds/<slug>/numbers.txt`.
   - Acceptance check: after closing a round with a valid log, `<product>/rounds/<slug>/numbers.txt` exists, contains the scrubbed `factory metrics` output, and `numbers.txt` is listed under `kept in <kept>:`.
7. `R2.AC7` IF generating the metrics report fails, THEN `factory close` SHALL remove any earlier `<product>/rounds/<slug>/numbers.txt`, print a notice on standard output naming the failure reason, and still close the round.
   - Acceptance check: when metrics generation fails after an earlier close kept `numbers.txt`, the second close exits 0, removes `<product>/rounds/<slug>/numbers.txt`, and prints `numbers.txt was not kept:` with the failure reason.
8. `R2.AC8` WHEN `factory close` finishes keeping artifacts, the system SHALL leave `<product>` uncommitted and print a line naming `<product>` and stating that it has uncommitted changes to review and commit with the operator's OK.
   - Acceptance check: `<product>` HEAD commit is unchanged (when `<product>` is a git repo) and stdout ends with a line naming `<product>` and stating it has changes that are not committed.

### R3 Inspecting worktrees under `wt/` from the event log, git, and locks

**User Story:** As an operator reviewing what a round left on disk, I want `factory close` to inspect every entry under `wt/` using `board/events.jsonl`, git state, and live lock holders, so that no worktree with unmerged work, active items, or running commands is marked unneeded.

#### Acceptance Criteria

1. `R3.AC1` WHEN `factory close` scans `wt/<repo>/<name>` in sorted `<repo>` and `<name>` order (including symlinks and symlinked repo folders), the system SHALL mark an entry as staying whenever (a) its resolved real path cannot be determined or differs from `<realFactory>/wt/<repo>/<name>` (reached through a link), (b) `git rev-parse --show-toplevel` fails or resolves to a different directory (not a git worktree), or (c) `<path>/.git` is a directory (standalone repository).
   - Acceptance check: a symlinked worktree, a worktree inside a symlinked repo folder, a plain folder, and a `git clone` inside `wt/app/` are each reported as `stays` with the corresponding reason and are never marked unneeded.
2. `R3.AC2` WHEN inspecting the first valid git worktree of a `<repo>`, `factory close` SHALL run `git fetch -q <remote>` (where `<remote>` is `REMOTE` from `factory.env` or `origin`) at most once per `<repo>` with `GIT_TERMINAL_PROMPT=0`, `/dev/null` stdin, and a 60-second timeout.
   - Acceptance check: two worktrees under `wt/app/` trigger at most one fetch for `app`, and fetch runs non-interactively with the 60-second timeout.
3. `R3.AC3` IF `git fetch -q <remote>` fails or times out for a `<repo>`, THEN `factory close` SHALL print one warning line naming `<repo>` and `<remote>` and continue inspecting its worktrees with local refs.
   - Acceptance check: an unreachable or timed-out remote prints one warning naming `app` and `origin` and completes inspection of `wt/app/*` using local refs.
4. `R3.AC4` IF `refs/remotes/<remote>/HEAD` does not resolve to a valid commit for a worktree, THEN `factory close` SHALL mark that worktree as staying because the default branch of `<remote>` is not known.
   - Acceptance check: a worktree whose remote has no `origin/HEAD` is reported as `stays` stating that the default branch of `origin` is not known.
5. `R3.AC5` WHEN inspecting a git worktree against its remote default branch `<base>`, `factory close` SHALL mark it as staying and report each applicable condition whenever it has: (a) one or more uncommitted or untracked paths (checking `--untracked-files=normal` regardless of `status.showUntrackedFiles=no`), (b) one or more files marked `skip-worktree` or `assume-unchanged` (`git ls-files -v` lines starting with `S` or lowercase ASCII letter), or (c) commits ahead of `<base>` whose work is not already in `<base>` (counting ahead commits as squashed and already in `<base>` only when `git merge-tree --write-tree <base> HEAD` succeeds and equals `<base>^{tree}`).
   - Acceptance check: worktrees with an unmerged commit, with an untracked file under `status.showUntrackedFiles=no`, and with a `skip-worktree` file each stay with counts in stdout; a worktree whose two commits were squash-merged into `<base>` is not kept by those commits.
6. `R3.AC6` WHEN `factory close` checks whether an item is over, the system SHALL read item status solely from `board/events.jsonl` through the state function of `event-log` (ignoring `board/STATUS.md`), keeping every `_`-prefixed worktree whenever at least one item in the log is not over, and keeping every worktree declared by a not-over item with a reason naming that item ID and its phase (or `without a phase` when empty).
   - Acceptance check: with `board/STATUS.md` claiming every item is `delivered` while `board/events.jsonl` has item `D1` at `integrated` (worktree `wt/lib/feat-d`) and item `B1` at `delivered` (worktree `wt/api/feat-b`), `wt/lib/feat-d`, `wt/app/_main`, and `wt/app/_integration` stay naming `D1` and the 1 open item, while `wt/api/feat-b` is not kept by the log; items at `queued`, `spec`, `round 0`, `implementation`, `review`, `ready`, and `integrated` keep their worktrees, whereas `delivered` and `dropped` items do not.
7. `R3.AC7` WHEN a worktree under `wt/` is declared by no item in `board/events.jsonl` and at least one not-over item in the log has a declared worktree that does not exist under `wt/`, `factory close` SHALL mark that worktree as staying and name that not-over item as its possible owner.
   - Acceptance check: with only item `Z9` at `implementation` (declaring `wt/app/panel-rework`, absent on disk) in `board/events.jsonl` and `wt/api/feat-b` on disk, `wt/api/feat-b` stays naming `Z9`; when `B1` (`delivered`) explicitly declares `wt/api/feat-b`, `wt/api/feat-b` is not held back by `Z9`.
8. `R3.AC8` WHEN any `<resource>.lock` in the lock folder has a live owner process (including one owned by another user) whose `head` file line 1 resolves to the same real path as a worktree, `factory close` SHALL mark that worktree as staying and name `<resource>`.
   - Acceptance check: with a `<resource>.lock` whose `owner` names a live PID and `head` line 1 names `wt/api/feat-b` (even without `root` or `commit`), `wt/api/feat-b` stays naming `<resource>`; with a dead PID, it does not stay for the lock.
9. `R3.AC9` WHEN nothing keeps a worktree, `factory close` SHALL list it as not needed any more, state either that everything in it is in `<base>` or that its `<N>` commits are not in `<base>` while merging them changes nothing (after a squash), and list up to 6 git-ignored paths (`git status --porcelain --untracked-files=normal --ignored`) plus `, and <K> more` when more than 6 exist.
   - Acceptance check: an unneeded worktree with 8 ignored files reports the first 6 and `, and 2 more`; a squash-merged unneeded worktree reports its ahead commit count and that merging them changes nothing.
10. `R3.AC10` WHEN `factory close` finishes inspecting `wt/`, the system SHALL print `worktrees of wt/: <needed> still needed, <unneeded> not needed and still there, <removed> removed`, remove no worktree when `--remove-merged` is absent, and print operator `--remove-merged` guidance whenever `--remove-merged` is absent and unneeded count is greater than 0.
    - Acceptance check: running `factory close` without `--remove-merged` leaves every worktree on disk, prints the exact counts, and prints the `--remove-merged` guidance line when unneeded count is greater than 0.

### R4 Two-run confirmation and safe worktree removal (`--remove-merged`)

**User Story:** As an operator, I want `--remove-merged` to delete only the exact worktrees I just reviewed, only when the log is readable and no agent is running, and without ever corrupting a worktree or deleting a branch whose commits are not in the base.

#### Acceptance Criteria

1. `R4.AC1` WHEN `--remove-merged` is passed and removal is permitted, `factory close` SHALL remove an unneeded worktree only when `state/close.list` from the previous run holds the exact `(shown, tip, ignored)` record for it.
   - Acceptance check: after a first run lists `wt/api/feat-b` in `state/close.list`, running `factory close --remove-merged` removes `wt/api/feat-b` when neither its `HEAD` nor its ignored-file list changed.
2. `R4.AC2` IF `--remove-merged` is passed and an unneeded worktree was absent from the previous `state/close.list` or its `HEAD` commit or ignored-file list changed since, THEN `factory close` SHALL leave it on disk, report that it was not on the previous list or changed since, and write its current entry to the new `state/close.list`.
   - Acceptance check: a newly unneeded worktree and a previously listed worktree in which a new ignored file appeared each stay on disk on the first `--remove-merged`, are recorded in `state/close.list`, and are removed on the following `--remove-merged` once unchanged.
3. `R4.AC3` IF `--remove-merged` is passed while `board/events.jsonl` is not a readable log (missing, empty, unreadable, or containing any invalid complete line, ignoring a trailing cut line), THEN `factory close` SHALL remove zero worktrees, still keep artifacts and mark closed, and print a line stating that nothing was removed because `board/events.jsonl` could not be read or has invalid events (naming `factory log verify` for invalid events).
   - Acceptance check: with a previously listed unneeded worktree, missing `board/events.jsonl`, empty `board/events.jsonl`, and `board/events.jsonl` with a corrupt line each leave the worktree on disk under `--remove-merged` and print why nothing was removed; a valid log with a trailing cut line still allows removal.
4. `R4.AC4` IF `--remove-merged` is passed while `state/panes.tsv` records at least one agent and either `HERDR_ENV` is not `1` or `herdr agent list` fails or exceeds 20 seconds, THEN `factory close` SHALL remove zero worktrees and print the recorded agent names and that Herdr could not be asked.
   - Acceptance check: with `t-impl` and `t-rev` in `state/panes.tsv`, running `factory close --remove-merged` outside Herdr, with a failing fake Herdr, and with a hanging fake Herdr (past 20 seconds on the injected clock) each leave listed worktrees intact and name `t-impl` and `t-rev`.
5. `R4.AC5` IF `--remove-merged` is passed while any agent recorded in `state/panes.tsv` is listed by Herdr in its recorded pane, THEN `factory close` SHALL remove zero worktrees and print those running agent names and how to stop them (`bin/factory agents remove <name>`).
   - Acceptance check: when fake Herdr lists `t-impl` in its recorded pane alongside `t-rev` in a foreign pane and an unrecorded agent, removal is blocked naming only `t-impl` and `bin/factory agents remove`.
6. `R4.AC6` WHEN `--remove-merged` is passed and the log is readable with either no agents recorded in `state/panes.tsv` (making zero Herdr calls) or none of the recorded agents listed by Herdr in their recorded panes (ignoring agents in other panes or unrecorded names), `factory close` SHALL permit removal of confirmed unneeded worktrees.
   - Acceptance check: when fake Herdr lists no matching agent in its recorded pane, or when `state/panes.tsv` is empty outside Herdr (zero fake Herdr calls), listed worktrees are removed.
7. `R4.AC7` IF the worktree root or any non-symlink subdirectory of an eligible worktree cannot be read or searched or is non-empty and cannot be written by the current user (walking without following symlinks and allowing empty read-only subdirectories and symlinks), THEN `factory close` SHALL leave the worktree registered in git and untouched on disk without invoking `git worktree remove` and report the blocking folder relative to `wt/<repo>/`.
   - Acceptance check: an unneeded worktree with a `000` subdirectory, and then a `555` worktree root, each stay registered in `git worktree list` and intact on disk with stdout naming the blocking folder; once writable, the worktree (containing an empty `555` directory and a symlink to a read-only external directory) is removed without altering the external symlink target.
8. `R4.AC8` WHEN removing an eligible worktree that passes the permission check, `factory close` SHALL run `git -C <checkout> worktree remove <path>` without `--force`.
   - Acceptance check: a normal unneeded worktree is removed via `git worktree remove`, and a git-locked worktree is refused by git rather than force-removed.
9. `R4.AC9` IF `git worktree remove` exits non-zero, THEN `factory close` SHALL inspect `git worktree list --porcelain` and report either that git unregistered the worktree while leaving its files behind to remove by hand (never saying nothing was removed) or that git did not remove it and nothing of it was removed.
   - Acceptance check: a locked worktree fails cleanly with `nothing of it was removed` and remains registered; a simulated halfway removal (worktree metadata deleted while files remain and git exits 1) reports that git took it off its list and files remain to remove by hand, without claiming nothing was removed.
10. `R4.AC10` WHEN a worktree is removed, `factory close` SHALL delete its local branch (with `git branch -q -D`) if and only if the worktree was on a branch, its directory name does not start with `_`, the branch name equals `(<BRANCH_PREFIX>/)?<name>`, `ahead == 0` (not squashed), `refs/heads/<branch>` still points to `tip`, and `tip` is an ancestor of `<base>`, leaving every other branch intact (stating why) and keeping the operator's checkout on its current branch.
    - Acceptance check: removing `wt/app/feat-a` (merged, matching name) deletes branch `feat-a`; removing `wt/lib/feat-g` (custom branch `special-g`), `wt/app/_main` (branch `main`), `wt/app/_integration` (branch `integration-...`), and `wt/sq/feat-e` (squashed, `ahead == 2`) each keep their branches in their checkouts, and the operator's checkout stays on `operator-work`.

### R5 Recording close state and updating `.open-rounds`

**User Story:** As an operator starting the next round, I want closing a round to mark it closed locally and remove it from `<product>/.open-rounds` without touching other open rounds or the event log, so that the next round can start cleanly.

#### Acceptance Criteria

1. `R5.AC1` WHEN worktree inspection and removal finish, `factory close` SHALL atomically write remaining unneeded worktree entries to `state/close.list` and atomically write `state/closed` containing `closed: YYYY-MM-DD HH:MM` (in the local machine time zone), `product: <product>`, and `kept: <kept>`.
   - Acceptance check: after `factory close` succeeds, `state/closed` holds the local-zone timestamp from the injected clock, the absolute product path, and `<product>/rounds/<slug>`, and `state/close.list` holds one `shown<TAB>tip<TAB>ignored` line per remaining unneeded worktree.
2. `R5.AC2` IF writing `state/close.list` or `state/closed` fails, THEN `factory close` SHALL refuse the call (exit 1) naming the failing file and leave `<product>/.open-rounds` unchanged.
   - Acceptance check: placing a directory at `state/closed` makes `factory close` exit 1 naming `state/closed` and leaves the round's entry in `<product>/.open-rounds`.
3. `R5.AC3` WHEN `state/closed` has been written and `<product>/.open-rounds` exists, `factory close` SHALL atomically rewrite `<product>/.open-rounds` removing every line whose first TAB-separated field matches the factory folder or its real path while keeping all other lines intact.
   - Acceptance check: closing round one removes its line (whether recorded via symlink or real path) while preserving round two's line.
4. `R5.AC4` IF rewriting `<product>/.open-rounds` fails, THEN `factory close` SHALL exit 1 naming `<product>/.open-rounds`.
   - Acceptance check: making `<product>/.open-rounds` unwritable causes `factory close` to exit 1 with stderr naming `.open-rounds`.
5. `R5.AC5` WHEN `factory close` runs on a round, the system SHALL acquire no `state/events.lock`, leave all files in `board/` unchanged, and allow closing an already-closed round again to rewrite kept copies anew.
   - Acceptance check: `board/events.jsonl` and any files in `board/` have identical bytes and modification times before and after `factory close` (even while another process holds `state/events.lock`), and running `factory close` twice in a row succeeds both times.

### R6 Stopping `factory serve` and telemetry close lifecycle

**User Story:** As an operator running rounds with or without OpenTelemetry, I want `factory close` to stop any running `factory serve` (whether telemetry is enabled or disabled), emit the `round.closed` log, stop any standalone telemetry daemon, name running Claude Code agents whose sessions are still open, and run a bounded final export without ever failing the close.

#### Acceptance Criteria

1. `R6.AC1` WHILE telemetry is enabled, WHEN `factory close` closes the round (exit 0), the system SHALL append in-process (starting zero telemetry emission subprocesses and making zero network requests for emission) one spool record version 1 JSON line to `<factory>/state/telemetry/events.jsonl` with `v` equal to `1`, `kind` equal to `"log"`, `time` equal to Unix epoch seconds rounded to 6 decimal places from the injected clock, `body` equal to `"round closed"`, `severity` equal to `"INFO"`, `attrs` containing `event.name: "round.closed"` and integer `close.worktrees.needed`, `close.worktrees.unneeded`, and `close.worktrees.removed` matching the three summary counts, and neither `item` nor `factory.item.id` (printing one warning line naming `state/telemetry` on standard error without changing exit status 0 or standard output if writing fails).
   - Acceptance check: a successful close with 1 needed, 2 unneeded, and 0 removed appends one valid spool record version 1 `round.closed` line with counts `1`, `2`, `0`, body `"round closed"`, severity `"INFO"`, and no item attribute (parsed by `internal/telemetry.ParseLine`), invoking zero emission subprocesses; replacing `state/telemetry` with a regular file prints one warning naming `state/telemetry` on stderr while keeping exit 0 and stdout unchanged.
2. `R6.AC2` IF `factory close` exits 1 or 2, THEN the system SHALL invoke no telemetry command, stop no running `factory serve`, and write no `round.closed` telemetry record.
   - Acceptance check: a close failing with exit 1 (no product) or exit 2 (unknown flag) invokes zero telemetry commands, leaves any running `factory serve` undisturbed, and writes no spool line.
3. `R6.AC3` WHEN `factory close` closes the round and a process holds a lock on `state/telemetry/daemon.lock` (checked read-only without creating the file), the system SHALL invoke `<factory>/bin/factory telemetry stop` with a timeout of `otlpTimeout + 15` seconds whether telemetry is enabled or disabled.
   - Acceptance check: with a process holding `flock` on `state/telemetry/daemon.lock`, both telemetry-enabled and telemetry-disabled closes invoke `<factory>/bin/factory telemetry stop`.
4. `R6.AC4` IF `<factory>/bin/factory telemetry stop` fails, times out, or cannot be executed while a daemon holds `daemon.lock`, THEN `factory close` SHALL print one warning line on standard error and still exit 0.
   - Acceptance check: a failing, hanging, or missing `<factory>/bin/factory` for `telemetry stop` while `daemon.lock` is held prints one warning on stderr and exits 0.
5. `R6.AC5` WHILE telemetry is disabled and no process holds `state/telemetry/daemon.lock`, WHEN `factory close` closes the round, the system SHALL invoke no telemetry command and leave `state/telemetry/` untouched.
   - Acceptance check: with `OTEL_EXPORTER_OTLP_ENDPOINT` unset (or `OTEL_SDK_DISABLED=true`) and no daemon lock held, a stand-in `<factory>/bin/factory` records zero telemetry calls and a missing `state/telemetry/` stays missing.
6. `R6.AC6` WHILE telemetry is enabled, after stopping any daemon and before the final export, `factory close` SHALL reuse its single Herdr check (making no second Herdr call and sending zero `herdr agent prompt` calls) and print on standard error one line for each running Claude Code agent of this factory whose open Claude Code session has no `"type": "cost-state"` line, naming the agent and stating that its cost reaches the export after stopping it (`bin/factory agents remove <name>`) and running `factory close --remove-merged` again, printing no line for stopped agents, non-`claude` agents, agents whose newest session file has a `cost-state` line, or while telemetry is disabled.
   - Acceptance check: with `t-impl` (`claude`, running, newest file open), `t-spec` (`claude`, running, newest file open), `t-rev` (`claude`, running, newest file ends with `cost-state` even though an older file is open), and `t-pi` (`pi`, running), stderr has one line each for `t-impl` and `t-spec`, none for `t-rev` or `t-pi`, fake Herdr receives at most one `agent list` call and zero `agent prompt` calls, and disabling telemetry suppresses all such lines.
7. `R6.AC7` WHILE telemetry is enabled, IF `state/panes.tsv` records at least one Claude Code agent of this factory and Herdr could not be queried (`HERDR_ENV` not `1` or Herdr failed), THEN `factory close` SHALL print on standard error one line stating that Herdr could not be asked which agents run and the cost of sessions still running may be missing from the export, printing no such line when no recorded agent is a Claude Code agent.
   - Acceptance check: outside Herdr and with a failing fake Herdr, a factory with a recorded `claude` agent prints that line once and no per-agent session line; a factory with only a recorded `pi` agent prints neither.
8. `R6.AC8` WHILE telemetry is enabled, after naming open sessions, `factory close` SHALL invoke `<factory>/bin/factory telemetry export --final` with a timeout of `otlpTimeout + 5` seconds, terminating its process group if the timeout expires so no child process remains running.
   - Acceptance check: a successful close runs `<factory>/bin/factory telemetry export --final`; with `OTEL_EXPORTER_OTLP_TIMEOUT=500` and a stand-in `<factory>/bin/factory` that sleeps on `telemetry export --final`, the stand-in is terminated within the bound on the clock and is no longer running when `factory close` returns.
9. `R6.AC9` IF `<factory>/bin/factory telemetry export --final` fails, times out, or cannot be executed, THEN `factory close` SHALL print one line on standard error stating that the telemetry of the round was not all exported (naming `bin/factory telemetry export` to send the rest, with no stack trace), keep standard output identical to a telemetry-disabled run, and exit 0.
   - Acceptance check: with `<factory>/bin/factory telemetry export --final` exiting 1, timing out, or `<factory>/bin/factory` absent, `factory close` exits 0, prints one line naming `not all exported` and `bin/factory telemetry export` on stderr with no stack trace, and emits stdout byte-identical to the same close with telemetry disabled.
10. `R6.AC10` WHEN `factory close` closes the round (exit 0) and a process holds a lock on `state/serve.lock` (checked read-only without creating the file), the system SHALL stop `factory serve` whether telemetry is enabled or disabled — sending `SIGTERM`, waiting up to `otlpTimeout + 5` seconds for `state/serve.lock` to be released (escalating to `SIGKILL` with a bounded wait if still held), and removing `state/serve.pid` — before checking for a standalone telemetry daemon and running final export, while leaving `state/telemetry/` untouched when telemetry is disabled.
    - Acceptance check: with a running `factory serve` (in one run with telemetry disabled and in a second run with telemetry enabled), `factory close` exits 0 after `factory serve` has exited cleanly, leaves `state/serve.pid` absent and `state/serve.lock` unlocked (and `state/telemetry/` absent when disabled, or `state/telemetry/daemon.pid` absent and `daemon.lock` unlocked before final export when enabled).
11. `R6.AC11` IF stopping a running `factory serve` holding `state/serve.lock` fails (for example because `state/serve.pid` is missing or unreadable, or `state/serve.lock` remains held after timeout and `SIGKILL`), THEN `factory close` SHALL print one warning line on standard error naming `factory serve`, keep standard output unchanged, and still exit 0.
    - Acceptance check: with `state/serve.lock` held while `state/serve.pid` is missing (and in a second case while a stubborn holder ignores `SIGTERM` past the injected timeout), `factory close` prints one warning line on stderr naming `factory serve`, preserves stdout byte-for-byte, and exits 0.

### R7 Command-line interface, help, and caller access

**User Story:** As an operator or assistant running `bin/factory`, I want `factory close` to follow the binary's uniform help, flag, exit-status, and role-listing conventions, so that it behaves consistently with all other factory commands.

#### Acceptance Criteria

1. `R7.AC1` WHEN `factory close --help` or `factory close -h` runs, the system SHALL print its usage and options starting with `usage: factory close` on standard output (noting that while telemetry is enabled, open Claude Code sessions are named and their cost reaches the export of the second run after stopping the agents), print nothing on standard error, exit 0, and perform no filesystem or process side effects.
   - Acceptance check: both `--help` and `-h` exit 0 with `usage: factory close` and the open-session note on stdout, empty stderr, and succeed even when `--factory` names a missing directory.
2. `R7.AC2` IF `factory close` is given an unknown flag, `--product` without a value, or any unexpected positional argument, THEN the system SHALL exit 2 with the error and `usage: factory close` on standard error, empty standard output, and no filesystem or telemetry side effects.
   - Acceptance check: `factory close --everything`, `factory close --product`, and `factory close extra` each exit 2 with empty stdout, stderr naming the problem and `usage: factory close`, and zero files written or telemetry calls made.
3. `R7.AC3` WHEN `factory close` is given `--factory <folder>`, the system SHALL operate on `<folder>` instead of the executable's parent directory.
   - Acceptance check: running `factory close --factory <other> --product <product>` from another working directory closes `<other>` and leaves the default directory untouched.
4. `R7.AC4` The system SHALL list `close` in `factory --help` and in `factory help assistant` (with a valid example that passes `--help`), omit `close` from `factory help` for `orchestrator`, `spec`, `implementer`, `reviewer`, and `tester`, and execute `factory close` for any caller (outside Herdr, from an agent pane, or from a foreign pane) without rejecting the caller by pane.
   - Acceptance check: `factory --help` and `factory help assistant` include `close` with an example passing `--help`; the other five roles' `factory help` output omits `close`; running `factory close` from an agent pane, a foreign pane, and with `HERDR_PANE_ID` unset each succeed.

## Non-Functional Requirements

- `NFR1` **Standard library only and portability.** The Go implementation uses only the Go standard library (`go.mod` stays without `require` directives), uses no GNU-only CLI flags, and passes `gofmt -l .`, `go vet ./...`, and `go test ./...` on Linux and macOS. Bridges: all criteria.
- `NFR2` **Fast, deterministic, offline tests.** Every criterion is proven by Go tests with injected clock, time zone, Herdr, and command/metrics seams using local temporary git repositories, zero network access, and no whole-second sleeps; any deadline constant in `*_test.go` carries the `// clock-bound` marker. Bridges: `R3.AC2`, `R4.AC4`, `R5.AC1`, `R6.AC3`, `R6.AC8`.
- `NFR3` **Safe file and worktree operations.** All writes to `state/id`, `state/close.checkouts`, `state/close.list`, `state/closed`, `<product>/rounds/<slug>/*`, and `<product>/.open-rounds` are atomic (write temporary file in the same directory and rename); symlinks under `wt/` are never followed for inspection or removal; `git worktree remove` is never called with `--force`; untrusted paths and arguments are never passed through a shell. Bridges: `R1.AC6`, `R2.AC1`, `R2.AC3`, `R3.AC1`, `R4.AC7`, `R4.AC8`, `R5.AC1`, `R5.AC3`.
- `NFR4` **Telemetry and `factory serve` failure isolation, and zero telemetry cost when disabled.** Telemetry hooks and stopping `factory serve` never alter `factory close`'s exit status or standard output, never send prompts to agents, and touch nothing under `state/telemetry/` when telemetry is disabled and no daemon holds `daemon.lock`. Bridges: `R6.AC3`, `R6.AC4`, `R6.AC5`, `R6.AC6`, `R6.AC8`, `R6.AC9`, `R6.AC10`, `R6.AC11`.
- `NFR5` **Read-only on round boards and session files.** `factory close` never acquires `state/events.lock`, never modifies `board/`, and never modifies or locks Claude Code session files. Bridges: `R5.AC5`, `R6.AC6`.

## Constraints And Dependencies

- `C1` **Dependencies on stage 1, item A (`factory-status`), and item B (`factory-metrics`).** Builds on `event-log`, `factory-commands`, and `board-views` on the base branch; reads the folded log, `factory.env` settings, `team.tsv`, `state/panes.tsv`, telemetry settings, and lock holders through the shared `internal/round` package introduced by `factory-status` (item A); generates `numbers.txt` through `factory metrics` introduced by `factory-metrics` (item B). Design of `factory-close` waits for item A's approved design merged into this worktree.
- `C2` **Shared CLI test (`internal/cli/help_test.go`).** Adding `close` to `factory help assistant` updates `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` in `internal/cli/help_test.go`, which is also updated by items A, B, and C.
- `C3` **Legacy scripts and stage-0 specs stay intact.** `scripts/close.py`, `tests/close.test.sh`, templates, roles, documentation, and existing specifications (`script-event-hooks`, `agent-session-tracing`, `factory-metrics-and-lifecycle`) are not removed or modified in this feature (removing legacy scripts and repointing callers belongs to item E). `tests/lint.sh` and existing tests keep passing.
- `C4` **One package for Herdr and public repository hygiene.** Herdr is reached exclusively through `internal/herdr` with a fake in tests. No private path, host name, LAN address, vendor name, or legacy `bin/` invocation of any script removed in stage 2 appears in any tracked file or user-facing string.
- `C5` **Go standard library and no committed binary.** `go.mod` remains dependency-free and no compiled binary is committed.

## Out Of Scope

- Removing `scripts/close.py` and `tests/close.test.sh`, and updating `scripts/factory-init.sh`, `tests/lint.sh`, roles, `assets/factory/PLAN.md`, `SKILL.md`, `README.md`, and `references/` to call `bin/factory close` (item E).
- Implementing the OpenTelemetry exporter or daemon commands themselves (governed by `otel-core-and-exporter` and `factory-metrics-and-lifecycle`).
- Appending a `round.closed` event to `board/events.jsonl` during `factory close`.
- Stopping running agents or sending `/clear` or prompts to agents from `factory close`.
- Committing changes inside `<product>` automatically.
- Modifying `script-event-hooks`, `agent-session-tracing`, or `factory-metrics-and-lifecycle` specifications.
- Keeping `board/events.jsonl` in `<product>/rounds/<slug>/` (decided against in `design-go-runtime.md` §14 decision 6).
