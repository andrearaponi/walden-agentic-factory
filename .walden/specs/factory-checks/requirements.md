---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-09T22:10:57Z
last_modified: 2026-12-09T22:10:57Z
approved_fingerprint: sha256:f657c357d48451cb310a122cb350c28ba180709ea04c03ff3c8209ecd3b727cf
---

# Requirements Document

<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-04 -->

## Introduction

Stage 1 (`event-log`, `factory-commands`, `board-views`, and `factory-wait`) moved round state into `board/events.jsonl` and introduced `factory approve` for the assistant while keeping `scripts/approve.sh` for the spec agent's delegated approvals, `scripts/preflight-delivery.sh` for delivery readiness checks, and `scripts/validate-ci-walden.sh` for CI-version Walden validation. Stage 2 replaces those three scripts with Go commands of `bin/factory` so no runtime reader parses Markdown boards.

This feature extends `factory approve` so the spec agent can run delegated approvals and revisions with explicit `--feature` selection, adds `factory preflight` (with the factory's `checks/*.delivery.sh` delivery checks), and adds `factory validate-ci`.

In this document:

- *the factory folder*, *the log* (`board/events.jsonl`), *the state*, *an open step*, *a commit map*, and *the phase* (`requirements`, `design`, or `tasks`) have the meanings given in `event-log`;
- *the actor*, *the role of the actor*, *a foreign pane*, *a worktree of the item*, *the specification documents of a phase*, *the body* of a document (the text below its closed YAML front matter, or the whole file if front matter never closes), and *the round 0 of a phase* have the meanings given in `factory-commands`;
- *a valid feature name* is a non-empty string matching `^[a-z0-9]+(-[a-z0-9]+)*$` (kebab-case without `/` or leading `-`);
- *a path token* in tracked-file scanning is a match bounded at its start and end by start-of-line, end-of-line, or a character outside `[A-Za-z0-9_.-]`, so a longer identifier or file name does not match;
- *a delivery check* is an entry in `checks/` of the factory folder whose base name ends with `.delivery.sh` and does not start with `.`;
- *a refusal* is an exit with status 1; *a wrong call* or *could not check* is an exit with status 2, matching `event-log` R10 and `factory-commands` R8.

<!-- assumed: a spec agent may run factory approve only when it holds the open step of the item, matching the one-writer-per-worktree rule of the factory and preventing a second spec agent or an unassigned caller from modifying another holder's worktree. The assistant holds no open step and keeps its existing permission to approve any item. -->
<!-- assumed: when a spec agent runs factory approve, it appends an approval event with its own agent name as actor, writes no question.answered event (only the assistant answers questions), and sends no Herdr prompt to the orchestrator (the spec agent still holds the open step and closes it with factory done after committing the approval). -->
<!-- assumed: factory approve adds optional --feature <feature> so revision items whose Walden feature differs from the item's default feature, or multi-feature revision items added without a single feature, can approve each revised feature individually at the same worktree commit. -->
<!-- assumed: factory preflight is strictly read-only and appends no event to board/events.jsonl; delivery events and OpenTelemetry span emission remain out of scope for stage 2. -->
<!-- assumed: --help and -h on factory approve, factory preflight, and factory validate-ci exit 0 with usage on standard output, following the uniform command-line rule of event-log R10 rather than the legacy exit 2 of scripts/preflight-delivery.sh and scripts/validate-ci-walden.sh. -->

## Requirements

### R1 Delegated approval and feature selection in `factory approve`

**User Story:** As a spec agent holding an item under delegated approval, I want to run `factory approve` (including for revisions with explicit feature names), so that every phase approval uses the event log and enforces the same checks without `scripts/approve.sh`.

#### Acceptance Criteria

1. `R1.AC1` WHEN an agent whose role in `team.tsv` is `spec` holds the open step of `<item>` and runs `factory approve <item> <phase>`, the system SHALL run every approval check of `factory approve`, call Walden to approve `<phase>` in every worktree of `<item>` where `<phase>` is not already approved and fresh, append one `approval` event whose `actor` is that agent's name, and leave every worktree's `HEAD` unchanged.
   - Acceptance check: with `wf-spec` holding step `tasks` on item `A` after a clean round 0 of `design`, running `factory approve A design` from `wf-spec`'s pane calls fake Walden to approve `design` in every worktree of `A`, appends one `approval` event with `actor` equal to `wf-spec` and `ref` equal to that round 0's `seq`, leaves `HEAD` unchanged, and exits 0.
2. `R1.AC2` IF an agent whose role is `spec` runs `factory approve <item> <phase>` while it does not hold the open step of `<item>`, THEN the system SHALL refuse the call (exit 1) with a message naming the current holder (or stating that `<item>` has no open step) and `factory show <item>`, call no Walden, and append nothing.
   - Acceptance check: when `A` has no open step, or is held by `wf-reviewer` or a second spec agent `wf-spec2`, running `factory approve A design` from `wf-spec`'s pane exits 1, names the holder (or lack of open step) and `factory show A`, records zero fake Walden calls, and leaves the log unchanged.
3. `R1.AC3` IF an actor whose role is neither `assistant` nor `spec` runs `factory approve`, THEN the system SHALL refuse the call (exit 1), call no Walden, and append nothing.
   - Acceptance check: running `factory approve A design` from panes of `orchestrator`, `implementer`, `reviewer`, `tester`, and an agent with no row in `team.tsv` each exit 1, record zero fake Walden calls, and leave the log unchanged.
4. `R1.AC4` IF a caller from a foreign pane runs `factory approve`, THEN the system SHALL refuse the call (exit 1) with a message naming the agent reported by Herdr and `state/panes.tsv`, call no Walden, and append nothing.
   - Acceptance check: with fake Herdr reporting `wf4-spec` in a pane absent from `state/panes.tsv`, running `factory approve A design` from that pane exits 1, names `wf4-spec` and `state/panes.tsv`, records zero fake Walden calls, and leaves the log unchanged.
5. `R1.AC5` IF a caller whose actor is not `assistant` passes `--by` to `factory approve`, THEN the system SHALL refuse the call (exit 1), call no Walden, and append nothing.
   - Acceptance check: running `factory approve A design --by operator` from `wf-spec`'s pane while `wf-spec` holds `A` exits 1, records zero fake Walden calls, and leaves the log unchanged; running the same command as `assistant` succeeds and records `by` as `operator` on any answered approval question.
6. `R1.AC6` WHEN a `spec` agent succeeds with `factory approve <item> <phase>`, the system SHALL append no `question.answered` event and send no Herdr prompt to the orchestrator, while `assistant` continues to answer matching open approval questions and prompt the orchestrator.
   - Acceptance check: with an open approval question for `A` `design`, `wf-spec` holding `A` running `factory approve A design` appends only `approval`, leaves the question open, and records zero Herdr prompts; `assistant` running `factory approve A design` appends `approval` and `question.answered` and prompts the orchestrator.
7. `R1.AC7` WHEN `factory approve <item> <phase>` is given `--feature <feature>`, the system SHALL validate, approve with Walden, and record `<feature>` in place of the item's default feature, and treat an earlier `approval` in the log as already done only when its `feature`, `phase`, and `commits` all match.
   - Acceptance check: on a revision item `M` added with no `feature` containing two features `feat-one` and `feat-two` both read in a clean round 0 of `tasks`, `factory approve M tasks --feature feat-one` approves and records `feat-one`, `factory approve M tasks --feature feat-two` at the same `HEAD` approves and records `feat-two`, and repeating `factory approve M tasks --feature feat-one` at the same `HEAD` appends nothing and calls no Walden.
8. `R1.AC8` IF `factory approve` is given a `--feature` value that is not a valid feature name, THEN the system SHALL treat the call as a wrong call (exit 2) without calling Walden or appending.
   - Acceptance check: passing `--feature ""`, `--feature -bad`, or `--feature a/b` to `factory approve A design` each exit 2 with usage on standard error, record zero fake Walden calls, and leave the log unchanged.
9. `R1.AC9` IF `factory approve` is called without `--feature` on an item that has no `feature`, THEN the system SHALL refuse the call (exit 1) with a message naming the item and `--feature`, call no Walden, and append nothing.
   - Acceptance check: running `factory approve M tasks` without `--feature` on an item whose `item.added` has no `feature` exits 1 naming `M` and `--feature`, records zero fake Walden calls, and leaves the log unchanged.
10. `R1.AC10` WHEN `factory approve` succeeds, the system SHALL print a confirmation on standard output naming the item, the feature, the phase, and that nothing was committed.
    - Acceptance check: after `factory approve A design` succeeds from `wf-spec` and from `assistant`, standard output names `A`, the feature, `design`, and states that nothing was committed.

### R2 Preservation of round 0 and worktree guards in `factory approve`

**User Story:** As the operator, I want delegated approvals through `factory approve` to keep every guard of `scripts/approve.sh` and read round 0 strictly from `board/events.jsonl`, so that no unread or modified specification is approved in any worktree.

#### Acceptance Criteria

1. `R2.AC1` WHEN `factory approve` checks an item's worktrees and round 0, the system SHALL read the round state from `board/events.jsonl` and ignore `board/STATUS.md` and item Markdown board files.
   - Acceptance check: with `board/STATUS.md` and `board/A-*.md` absent or holding conflicting round 0 lines, `factory approve` decides solely from `board/events.jsonl`.
2. `R2.AC2` IF any worktree of `<item>` has a base directory name starting with `_`, or its real path is not `wt/<repo>/<name>` under the real path of the factory folder, THEN `factory approve` SHALL refuse the call (exit 1) for every phase (`requirements`, `design`, `tasks`), call no Walden, and append nothing.
   - Acceptance check: for both `spec` and `assistant`, an item with worktree `wt/app/_main`, `wt/app/_integration`, or a path resolving outside `wt/<repo>/<name>` exits 1 for all three phases with zero Walden calls and an unchanged log; a factory folder reached through a symbolic link whose worktree lives under its `wt/<repo>/<name>` is accepted.
3. `R2.AC3` WHEN `factory approve <item> requirements` runs and `board/events.jsonl` has no round 0 on `requirements` for `<item>`, the system SHALL approve `requirements` without requiring a round 0 and append an `approval` event with no `ref`.
   - Acceptance check: with no `review.round` in the log, `wf-spec` holding `A` approves `requirements` and appends `approval` with `ref` equal to `null`.
4. `R2.AC4` IF `board/events.jsonl` has a round 0 on `requirements` for `<item>` that found any blocker or major, or whose read text differs from the committed body of `requirements.md`, THEN `factory approve <item> requirements` SHALL refuse the call (exit 1), call no Walden, and append nothing.
   - Acceptance check: after a round 0 on `requirements` with 1 major, `wf-spec` holding `A` is refused with zero Walden calls until a clean round 0 on `requirements` at the current text is recorded.
5. `R2.AC5` IF `factory approve` is called for `design` or `tasks` and `board/events.jsonl` has no round 0 on that phase (including when only code reviews or delta passes exist), or the last round 0 on that phase found any blocker or major, or the last round 0 omits a commit for a repository of `<item>` or names a commit absent from that repository, THEN `factory approve` SHALL refuse the call (exit 1), call no Walden, and append nothing.
   - Acceptance check: for `wf-spec` holding `A`, missing round 0, round 1 review or delta only, round 0 with 1 blocker, round 0 with 1 major, round 0 omitting one repository of a two-repository item, and round 0 naming a non-existent SHA each exit 1 with zero Walden calls and an unchanged log.
6. `R2.AC6` IF any specification document of `<phase>` (`requirements.md`; plus `design.md` for `design`; plus `tasks.md` for `tasks`) is missing on disk in any worktree of `<item>`, or when `<phase>` has a round 0 is uncommitted in `HEAD`, has uncommitted body text differing from `HEAD`, or has body text differing from the commit named by the last round 0 on `<phase>`, THEN `factory approve` SHALL refuse the call (exit 1) naming that document, call no Walden, and append nothing.
   - Acceptance check: for `wf-spec` holding `A`, a missing `requirements.md` on disk (even without a round 0) and, when a round 0 exists, an uncommitted body edit in `design.md`, a committed body edit in `requirements.md` after round 0 of `design`, and a `tasks.md` absent from the round 0 commit each exit 1 naming the document with zero Walden calls and an unchanged log.
7. `R2.AC7` WHEN only YAML front matter of a specification document changed (committed or uncommitted) or commits after round 0 touched only files outside the specification documents of `<phase>`, `factory approve` SHALL accept the specification text as matching round 0.
   - Acceptance check: for `wf-spec` holding `A`, uncommitted or committed front-matter-only changes in `requirements.md` or `design.md` and a commit modifying `README.md` are accepted without refusal, while unclosed front matter is treated as document body.
8. `R2.AC8` IF `walden status <feature> --json` is unavailable, fails, does not answer within 30 seconds on the injected clock, or omits the phase document in any worktree of `<item>`, THEN `factory approve` SHALL exit 2 naming that worktree, call no Walden approval, and append nothing.
   - Acceptance check: for `wf-spec` holding `A`, failing status, missing phase document in status output, and a 30-second timeout on the injected clock each exit 2 naming the worktree, record zero `Approve` calls, and leave the log unchanged.
9. `R2.AC9` IF `walden review approve` refuses in a worktree of `<item>`, THEN `factory approve` SHALL exit 1 naming any worktrees already approved and the rerun command (preserving `--feature` and `--by` when given), and append nothing.
   - Acceptance check: on a two-repository item with `--feature feat-one`, refusal in the second worktree exits 1 naming the first worktree and `factory approve A design --feature feat-one` with no `approval` event appended.
10. `R2.AC10` WHEN `factory approve` is rerun after fixing a partial multi-worktree refusal, the system SHALL skip worktrees whose `walden status` already reports `<phase>` as approved and fresh, approve the remaining worktrees, and append one `approval` event.
    - Acceptance check: after fixing the second worktree from `R2.AC9` and rerunning `factory approve A design --feature feat-one`, fake Walden receives `Approve` only for the second worktree and the log gains one `approval` event recording both worktrees.

### R3 `factory preflight`: clean worktree and local-path checks

**User Story:** As an orchestrator or assistant preparing a head for ready or push, I want `factory preflight` to reject dirty worktrees and tracked files containing local machine or factory paths, so that machine-specific paths never enter a pull request.

#### Acceptance Criteria

1. `R3.AC1` WHEN `factory preflight <worktree>` runs on a clean git worktree with no forbidden local path, no features, no `--all`, and no failing delivery check, the system SHALL exit 0 and print a summary naming the worktree top-level folder, short `HEAD` SHA, tracked file count, and that the evidence was not checked.
   - Acceptance check: running `factory preflight <wt>` on a clean repository containing example paths of other users (`/home/herdr/...`, `/Users/you/...`) exits 0, records zero Walden calls, and prints `<top> @ <short-sha>: no local path in <N> tracked files; the evidence was not checked`.
2. `R3.AC2` IF `<worktree>` has any modified tracked file, staged change, deleted tracked file, or untracked file, THEN `factory preflight` SHALL record an uncommitted finding showing the count of dirty paths and up to 8 paths, continue running the remaining checks, and exit 1.
   - Acceptance check: modifying a tracked file or creating an untracked file each cause `factory preflight <wt>` to exit 1 with `REFUSED uncommitted:` naming the dirty count and path, while still reporting any local-path or delivery-check findings in the same run.
3. `R3.AC3` IF any non-binary tracked file of `<worktree>` contains `$HOME` (when non-empty and not `/`), the factory folder path or its resolved real path (when not `/`), the factory folder's base name followed by `/` as a path token, or `/(Users|home)/<current-user>` as a path token, THEN `factory preflight` SHALL record a local-path finding showing the unique matching line count and up to 20 sorted `file:line:text` lines (truncated at 220 bytes, with `…` when more than 20 match) and exit 1.
   - Acceptance check: committed files containing `$HOME/dev/tool.sh`, `<factory>/tmp/e2e`, `../<factory-base>/tmp/logs`, or `/home/<current-user>/src` (or `/Users/<current-user>/src`) each exit 1 with `REFUSED local paths:` and the `file:line:` hit; a binary file containing NUL bytes and `$HOME`, or a file referencing another user `/home/other/src`, exits 0; 25 matching lines show 20 hits followed by `…`.
4. `R3.AC4` IF any non-binary tracked file of `<worktree>` contains `bin/<name>` as a path token for a regular file `<name>` in `<factory>/bin/`, THEN `factory preflight` SHALL record a local-path finding and exit 1, EXCEPT when `<worktree>` tracks `bin/<name>`, or when `<worktree>` tracks `scripts/factory-init.sh` and either tracks `scripts/<name>` or `<name>` equals `factory` and `<worktree>` tracks at least one file under `cmd/factory`.
   - Acceptance check: referencing `bin/with-lock.sh` in an ordinary repository exits 1 (while `combined-with-lock.sh` and `sbin/with-lock.sh.old` exit 0); tracking `bin/with-lock.sh` makes it exit 0; in a repository tracking `scripts/factory-init.sh`, referencing `bin/with-lock.sh` with `scripts/with-lock.sh` tracked and referencing `bin/factory` with `cmd/factory/main.go` tracked exit 0, while referencing an untracked `bin/wait.py` or an absolute `<factory>/bin/with-lock.sh` exits 1.
5. `R3.AC5` IF `<worktree>` does not exist, is not a directory, is not inside a git worktree, or has no commit (`HEAD`), THEN `factory preflight` SHALL exit 2 with an error message on standard error naming the problem.
   - Acceptance check: a missing path, a non-git folder, and a newly initialized git repository with zero commits each exit 2 with an informative message on standard error.
6. `R3.AC6` WHEN `factory preflight` runs, the system SHALL take no log lock and create, modify, and remove no file in `<worktree>` or the factory folder.
   - Acceptance check: file paths, sizes, and modification times across `<worktree>` and `<factory>` are identical before and after passing, refused, and failed `factory preflight` runs, even while another process holds `state/events.lock`.

### R4 `factory preflight`: Walden evidence checks

**User Story:** As an orchestrator or assistant checking delivery readiness, I want `factory preflight` to verify Walden release evidence for named features or the whole repository and explain what changed after stale evidence, so that stale evidence is caught before ready or push.

#### Acceptance Criteria

1. `R4.AC1` WHEN `factory preflight <worktree> --all` runs on a worktree whose `.walden/specs` directory is missing or has no feature subdirectory, the system SHALL pass the evidence check without invoking Walden and report `no Walden feature in this repository`.
   - Acceptance check: running `factory preflight <wt> --all` on a repository without `.walden/specs` or with an empty `.walden/specs` exits 0, records zero fake Walden calls, and prints `no Walden feature in this repository`.
2. `R4.AC2` WHEN `factory preflight <worktree>` is given one or more `<feature>` arguments, or `--all` on a worktree with at least one feature in `.walden/specs`, the system SHALL run `walden release check` in the worktree top-level folder (once per named feature, or once with no feature argument for `--all`) and report `walden release check: RELEASABLE for ...` when every check passes.
   - Acceptance check: with fake Walden returning exit 0, `factory preflight <wt> feat-a` calls `release check` for `feat-a` and prints `walden release check: RELEASABLE for feat-a`; `factory preflight <wt> --all` calls `release check` with no feature argument and prints `walden release check: RELEASABLE for the repository`.
3. `R4.AC3` IF `walden release check` refuses a feature or the repository, THEN `factory preflight` SHALL record an evidence finding with Walden's `Summary:` line, print failing feature and worktree lines (or the first 6 lines when output has no `- ` list lines), report for each failing feature the commit SHA of `.walden/evidence/<feature>.json` plus the commit count and up to 5 files changed after it outside `.walden/evidence`, print guidance that evidence is the last commit of a head, and exit 1.
   - Acceptance check: committing `docs/running.md` after `.walden/evidence/feat-a.json` with fake Walden exiting 1 and printing `Summary: NOT RELEASABLE` and `- feat-a: ... evidence=FAIL` makes `factory preflight` exit 1 with `REFUSED evidence:`, `<feat-a>: its evidence is of <sha>; 1 commit(s) after it changed 1 file(s): docs/running.md`, and the guidance line; an unknown feature error from fake Walden exits 1 showing that error line.
4. `R4.AC4` IF Walden evidence checking is requested (`<feature>` given, or `--all` with features present) and the `walden` binary cannot be found or started, THEN `factory preflight` SHALL exit 2 with an error on standard error stating that `walden` is unavailable.
   - Acceptance check: with Walden unavailable, `factory preflight <wt> feat-a` exits 2 with standard error naming `walden`.
5. `R4.AC5` IF `factory preflight` is given both `--all` and one or more `<feature>` arguments, or a `<feature>` argument that is not a valid feature name, THEN the system SHALL treat the call as a wrong call (exit 2) with usage on standard error and run no Walden or delivery checks.
   - Acceptance check: `factory preflight <wt> feat-a --all`, `factory preflight <wt> -- -bad`, and `factory preflight <wt> a/b` each exit 2 with usage on standard error and zero Walden calls.

### R5 `factory preflight`: factory delivery checks (`checks/*.delivery.sh`)

**User Story:** As a product maintainer using custom `checks/*.delivery.sh` scripts, I want `factory preflight` to run every delivery check with the documented environment, argument, output, and exit-code contract, so that product rules continue to gate delivery unchanged.

#### Acceptance Criteria

1. `R5.AC1` WHEN `<factory>/checks/` contains delivery checks, `factory preflight` SHALL run each regular file in ASCII byte order (C locale) with `bash`, working directory set to the worktree top-level folder, `ROOT` set to the factory folder path, standard input connected to `/dev/null`, and the feature arguments or `--all` passed as positional arguments, while ignoring dot-prefixed entries and non-`.delivery.sh` files.
   - Acceptance check: with `Beta.delivery.sh`, `alpha.delivery.sh`, `gamma.delivery.sh`, `.hidden.delivery.sh`, and `other.status.sh`, only `Beta`, `alpha`, and `gamma` run in that exact order, observing `$ROOT`, `$(pwd -P)` equal to `<top>`, and `feat-a` or `--all`; a check reading stdin does not starve later checks; passing checks appear in the summary line as `checks of this factory: Beta alpha gamma`, and no such clause appears when zero checks exist.
2. `R5.AC2` IF a delivery check exits with status 1, THEN `factory preflight` SHALL record a finding formatted as `REFUSED <name>: <reason>` using the first line of sanitized combined output cut at 300 bytes (or `"this check of the factory refused the head, and printed no reason"` when empty), print lines 2 through 12 indented by 2 spaces cut at 220 bytes, report `  and <N> more line(s), which are not shown` for remaining non-empty lines, and exit 1.
   - Acceptance check: a check printing 15 lines and exiting 1 shows line 1 as reason, lines 2 through 12 indented, and `and 3 more line(s), which are not shown`; a check writing only to standard error uses that line as reason; a silent exit 1 uses the default reason; a 400-byte first line is cut at 300 bytes; control bytes `0x00` through `0x08`, `0x0B` through `0x1F`, and `0x7F` are removed, output is capped at 20,000 bytes, and non-UTF-8 bytes do not truncate following lines.
3. `R5.AC3` IF a `checks/<name>.delivery.sh` entry is not a regular file (such as a directory or broken symbolic link) or exits with a status other than 0 and 1, THEN `factory preflight` SHALL report that check on standard error (with up to 4 sanitized output lines for a non-zero exit), continue running remaining checks, and exit 2 naming the unchecked checks when zero findings were recorded.
   - Acceptance check: a broken symlink `gone.delivery.sh`, a directory `dir.delivery.sh`, and checks exiting 2, 7, 126, or 127 each exit 2 with `not checked. Fix in checks/ of the factory: <name>`.
4. `R5.AC4` IF `factory preflight` records both at least one finding and at least one unchecked delivery check, THEN `factory preflight` SHALL exit 1.
   - Acceptance check: with one delivery check exiting 7 and another exiting 1 (or with an uncommitted file or local path), `factory preflight` reports both and exits 1 with the `REFUSED, <N> finding(s)` summary line.
5. `R5.AC5` WHEN a delivery check spawns a background child process that inherits standard output or standard error and exits before that child finishes, `factory preflight` SHALL return without waiting for the child process and remove any temporary capture file it created.
   - Acceptance check: a check spawning a long-running background process holding stdout and stderr open and exiting 0 finishes without waiting for that process and leaves no temporary capture file behind.

### R6 `factory validate-ci`

**User Story:** As an assistant preparing a pull request, I want `factory validate-ci` to validate every specification in a worktree using the Walden version pinned by that repository's CI workflows, so that CI validation failures are caught locally before pushing.

#### Acceptance Criteria

1. `R6.AC1` WHEN `factory validate-ci <worktree>` runs on a directory that has no `.walden/specs` directory, the system SHALL print that there is nothing to validate and exit 0 without installing or invoking Walden.
   - Acceptance check: running `factory validate-ci <wt>` on a folder without `.walden/specs` exits 0, prints `no .walden/specs`, and records zero install or validate calls.
2. `R6.AC2` WHEN `<worktree>/.github/workflows` contains a pin matching `[A-Za-z0-9._/-]+/cmd/walden@[A-Za-z0-9._-]+`, `factory validate-ci <worktree> [<version>]` SHALL take the first match in sorted lexical relative-path order (using `<version>` instead of the pinned version when given), reuse `<factory>/tools/walden-<ver>/walden` when it already exists and is executable, and otherwise install `<module>@<ver>` into `<factory>/tools/walden-<ver>` via `go install` with `GOBIN=<factory>/tools/walden-<ver>` and `GOFLAGS=-mod=mod`, writing installer stderr to `<factory>/tools/walden-<ver>.log`.
   - Acceptance check: with a workflow pinning `example.com/w/cmd/walden@v0.16.1` and no cached binary, the fake installer is called once for `example.com/w/cmd/walden@v0.16.1` with `GOBIN=<factory>/tools/walden-v0.16.1`; a second call reuses the cached binary without invoking the installer; passing explicit `v0.17.0` installs and uses `tools/walden-v0.17.0/walden`.
3. `R6.AC3` IF no CI pin is found in `.github/workflows`, or `go` is unavailable, or `go install` fails, THEN `factory validate-ci` SHALL print a warning on standard error (naming `tools/walden-<ver>.log` when installation fails) and validate using the `walden` binary in PATH with a warning that it is not the CI version.
   - Acceptance check: with no workflow pin, with `go` unavailable, and with a failing `go install`, each warns on standard error (naming `NOT the CI's version`) and validates with the fallback `walden` binary.
4. `R6.AC4` IF `factory validate-ci` falls back to PATH and no `walden` binary is available, THEN the system SHALL exit 2 with an error on standard error stating that no `walden` binary is available.
   - Acceptance check: with no cached CI binary and no fallback `walden`, `factory validate-ci <wt>` exits 2 with standard error containing `no walden binary available`.
5. `R6.AC5` WHEN `factory validate-ci` has a usable Walden binary, the system SHALL validate every subdirectory of `<worktree>/.walden/specs/` in sorted lexical order (ignoring non-directory entries) by running `walden validate <feature> --all --json` with `CI=true` in the environment, continuing past failures, printing `--- <feature>:` and up to 12 lines of output for each failure, printing a summary line with `<worktree>`, short `HEAD` SHA (or `?` outside git), Walden version line, valid count, invalid count, and failed feature names, and exiting 0 when zero fail or 1 when any fail.
   - Acceptance check: with directories `alpha` (valid), `beta` (invalid), `gamma` (invalid), and a plain file `notes.txt` under `.walden/specs/`, fake Walden receives `validate` with `CI=true` for `alpha`, `beta`, and `gamma` in order (skipping `notes.txt`), stdout shows `--- beta:` and `--- gamma:` (at most 12 lines each) and `1 valid, 2 invalid` naming `beta` and `gamma`, and exit code is 1; when all three pass, exit code is 0 and stdout shows `3 valid, 0 invalid`.
6. `R6.AC6` IF `<worktree>` does not exist or is not a directory, or `<version>` is empty, starts with `-`, equals `.` or `..`, or contains characters outside `[A-Za-z0-9._-]`, THEN `factory validate-ci` SHALL exit 2 with an error on standard error without installing or running Walden.
   - Acceptance check: a missing path, a regular file as `<worktree>`, and versions `../evil`, `a/b`, and `-flag` each exit 2 with zero install or validate calls.
7. `R6.AC7` WHEN `factory validate-ci` runs, the system SHALL take no log lock in `<factory>` and create, modify, and remove no file in `<worktree>`.
   - Acceptance check: file paths, sizes, and modification times inside `<worktree>` are identical before and after `factory validate-ci`, and `factory validate-ci` completes while another process holds `state/events.lock`.

### R7 Command-line consistency, help, and caller access

**User Story:** As an agent or operator running factory commands, I want `factory approve`, `factory preflight`, and `factory validate-ci` to follow the binary's help, usage, and role-listing conventions, so that every role sees the exact commands it may run.

#### Acceptance Criteria

1. `R7.AC1` WHEN `--help` or `-h` is given to `factory approve`, `factory preflight`, or `factory validate-ci`, the system SHALL print its usage and options on standard output and exit 0 without modifying the factory folder or worktree.
   - Acceptance check: all six invocations exit 0, print `usage: factory ...` on standard output, print nothing on standard error, and leave the factory folder and worktree unchanged.
2. `R7.AC2` The system SHALL list `preflight` and `validate-ci` in `factory --help` and in `factory help <role>` for all six roles (`orchestrator`, `spec`, `implementer`, `reviewer`, `tester`, `assistant`), list `approve` in `factory help spec` (omitting `--by`) and `factory help assistant` (including `--by`), and omit `approve` from `factory help` for `orchestrator`, `implementer`, `reviewer`, and `tester`.
   - Acceptance check: `factory --help` lists `approve`, `preflight`, and `validate-ci`; `factory help <role>` for every role lists the exact commands admitted for that role, each with a valid example that passes `--help`.
3. `R7.AC3` WHEN any caller (from any agent pane, a foreign pane, or without a pane) runs `factory preflight` or `factory validate-ci`, the system SHALL execute the command without requiring a specific role and without calling Herdr.
   - Acceptance check: running `factory preflight` and `factory validate-ci` from an agent pane, a foreign pane, and without `HERDR_PANE_ID` each exit 0 on valid inputs and record zero fake Herdr calls.
4. `R7.AC4` IF `factory approve`, `factory preflight`, or `factory validate-ci` is given an unknown option, lacks a required positional argument, or receives an extra positional argument, THEN the system SHALL treat the call as a wrong call (exit 2) and print its usage on standard error without modifying the factory folder or worktree.
   - Acceptance check: `factory preflight`, `factory preflight <wt> --unknown`, `factory validate-ci`, and `factory validate-ci <wt> v0.16.1 extra` each exit 2 with `usage: factory ...` on standard error and empty standard output.

## Non-Functional Requirements

- `NFR1` **Standard library only and portability.** The Go implementation uses only the Go standard library (`go.mod` has no `require`), uses no GNU-only CLI flags, and passes `gofmt -l .`, `go vet ./...`, and `go test ./...` on Linux and macOS. Bridges: all criteria.
- `NFR2` **Fast, deterministic, offline tests.** Every criterion is proven by Go tests that inject the clock, Herdr, Walden, and installer seams, use temporary git repositories, make zero network requests, and never sleep for whole seconds; any deadline constant in `*_test.go` carries the `// clock-bound` marker. Bridges: `R2.AC8`, `R5.AC5`, `R6.AC2`, `R6.AC3`, `R6.AC5`.
- `NFR3` **Untrusted input is carried, never interpreted as shell or flags.** Arguments, feature names, version strings, and tracked file content are never passed through a shell (product delivery checks `checks/<name>.delivery.sh` are executed directly with `bash` by argv) and are validated or separated with `--` before invoking `git`, `walden`, or `go`. Bridges: `R1.AC8`, `R3.AC3`, `R3.AC4`, `R4.AC5`, `R5.AC1`, `R6.AC6`.
- `NFR4` **Read-only checks and atomic approval writes.** `factory preflight` writes nothing in `<worktree>` or `<factory>`; `factory validate-ci` writes nothing in `<worktree>` (writing only to `<factory>/tools/` when installing a pinned CI binary); `factory approve` commits nothing and appends no event on exit 1 or exit 2. Bridges: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R1.AC5`, `R2.AC8`, `R2.AC9`, `R3.AC6`, `R6.AC7`.
- `NFR5` **Delivery-gate fail-closed security.** As required by `SECURITY.md`, `factory preflight` never returns exit 0 when any check fails or cannot check, and a refusal (exit 1) takes precedence over an unchecked delivery check (exit 2). Bridges: `R3.AC2`, `R3.AC3`, `R3.AC4`, `R4.AC3`, `R4.AC4`, `R5.AC2`, `R5.AC3`, `R5.AC4`.

## Constraints And Dependencies

- `C1` **Dependencies on stage 1 and item A (`factory-status`).** Builds on `event-log`, `factory-commands`, and `board-views` on the base branch, and reads the folded log and factory folder metadata through the shared read-only package defined by `factory-status` (item A). Design of `factory-checks` waits for item A's approved design merged into this worktree.
- `C2` **Interaction with `factory-commands` R2.AC4 and R11.AC5.** In stage 1 (`0.4.0`), `factory-commands` R2.AC4 restricted `factory approve` to `assistant` and R11.AC5 omitted `approve` from `factory help spec` because `scripts/approve.sh` remained for the spec agent (`factory-commands` C4). Replacing `scripts/approve.sh` extends `factory approve` to a `spec` agent holding the item (`R1.AC1`, `R7.AC2`), while `answer`, `decide`, `merge done`, and `--by` remain `assistant`-only. Existing tests `TestCommands_R2_AC4_OnlyTheAssistant` (`internal/cli/merge_test.go`), `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` (`internal/cli/help_test.go`), and `TestCommands_R12_AC2_TheCommandToRunInstead` (`internal/cli/help_test.go`, line 236) assert the stage-1 restriction and require coordinated update (and revision of `factory-commands` if verified on the merged tree).
- `C3` **Preserved product contract (`checks/*.delivery.sh`).** The `checks/*.delivery.sh` contract in `design-go-runtime.md` §10 and `assets/factory/checks/README.md` (`$ROOT`, worktree cwd, positional args, `/dev/null` stdin, exit 0, 1, or other, 300-byte reason, 11 detail lines, 20,000-byte output cap, control-byte stripping, no timeout, C-locale order, non-regular-file exit 2) stays unchanged.
- `C4` **Legacy scripts stay until item E.** `scripts/approve.sh`, `scripts/preflight-delivery.sh`, `scripts/validate-ci-walden.sh`, `tests/approve.test.sh`, `tests/preflight.test.sh`, templates, roles, and docs are not removed or repointed in this feature; `tests/lint.sh` and existing tests keep passing.
- `C5` **One package per external CLI and public repository hygiene.** Herdr and Walden are reached exclusively through `internal/herdr` and `internal/walden`, each with a fake in tests. No private paths, host names, LAN addresses, vendor names, or local factory script paths appear in any tracked file.

## Out Of Scope

- Removing `scripts/approve.sh`, `scripts/preflight-delivery.sh`, `scripts/validate-ci-walden.sh`, `tests/approve.test.sh`, `tests/preflight.test.sh`, and updating `scripts/factory-init.sh`, `tests/lint.sh`, roles, `assets/factory/PLAN.md`, `SKILL.md`, `README.md`, and `references/` (item E).
- Emitting OpenTelemetry spans (`walden.approve`, `delivery.preflight`) to `state/telemetry/events.jsonl` or OTLP (stage 4).
- Appending `delivery.preflight` events to `board/events.jsonl` during `factory preflight`.
- `factory status` and `factory view` (item A), `factory metrics` (item B), and `factory close` (item D).
- Scanning git commit messages for local paths in `factory preflight`.
- Modifying `factory-commands` specification files in this phase (the interaction is documented in `C2` for design and integration coordination).
