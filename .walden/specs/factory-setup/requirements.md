---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-10T20:02:19Z
last_modified: 2026-12-10T20:02:19Z
approved_fingerprint: sha256:48145d4b02f834946af5c721d12c8ccbb85ab18c20b504f1b4fb6cd06d21a497
---

# Requirements Document

<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-04 -->

## Introduction

Stage 3 of the Go runtime moves the lock and setup scripts into `bin/factory`. This feature adds `factory init` to replace `scripts/factory-init.sh` (round setup, product creation, product overlay, `.skeleton/` three-way merge, and open-round tracking) and `scripts/factory-adopt.py` (adopting an existing round or individual files into a product folder with placeholders restored), while keeping `install.sh` as a short Bash script that builds `./cmd/factory` into `scripts/factory`.

In 0.6.0, `factory init` copies its own executable into `<factory-dir>/bin/factory` instead of compiling Go during round setup, and refuses a product folder whose files reference skill scripts removed in stages 2 and 3. Removing `scripts/factory-init.sh`, `scripts/factory-adopt.py`, their Bash tests (`tests/init.test.sh`, `tests/adopt.test.sh`, `tests/product.test.sh`), and updating existing specifications and callers belong to maintenance item E after items F through I integrate.

In this document:

- *the skill folder* is the directory holding `SKILL.md`, `assets/factory/`, `assets/product/`, and `scripts/`;
- *a factory folder* (or *round folder*) is the working directory of one round created by `factory init`;
- *a product folder* is the persistent directory of a product containing `factory/`, `.skeleton/`, `rounds/`, `README.md`, `LESSONS.md`, `.gitignore`, and `.gitattributes`;
- *a template-backed file* in a product is a regular file `<product>/factory/<rel>` for which `<skill>/assets/factory/<rel>` also exists as a regular file; *a product-own file* has no file at `<skill>/assets/factory/<rel>`;
- *a binary file* is any file whose bytes contain at least one NUL byte (`0x00`); *a text file* contains no NUL byte (including empty files and files with non-UTF-8 single bytes);
- *a conflict marker line* is a line in a text file matching `^(<<<<<<<|>>>>>>>)( |$)` or `^=======$`;
- *the git blob hash* of a file is the 40-character lowercase hexadecimal SHA-1 of `blob <byte-length>\x00<bytes>`;
- *a seen record* in `<product>/.skeleton/.seen` is a line `<git-blob-hash>  <rel>` separated by two ASCII spaces;
- *the round slug* follows the `factory-close` rule: the round name converted to lowercase, runs outside `[a-z0-9._-]` replaced with `-`, leading and trailing `-` trimmed, valid only when non-empty and starting with `[a-z0-9]`;
- *the retired-script catalog* is the fixed table of 15 skill scripts removed across stage 2 (`status.py`, `view.py`, `metrics.py`, `approve.sh`, `preflight-delivery.sh`, `validate-ci-walden.sh`, `close.py`) and stage 3 (`with-lock.sh`, `worktree.sh`, `notify.sh`, `agents.py`, `factory-init.sh`, `factory-adopt.py`, `wait.py`, `telemetry-hook.sh`), each paired with its replacement command or removal note;
- *a removed script* for the active skill folder is any script in the retired-script catalog whose file `<skill>/scripts/<name>` does not exist as a regular file;
- *a skill script* during shadow checking and adoption is `factory`, any entry in `<skill>/scripts/`, or any script in the retired-script catalog;
- *the local machine time zone* is the machine's local time zone, independent of caller `TZ`, matching `board-views` and `factory-close`; tests inject a fixed clock and zone;
- *a refusal* is an exit with status `1`, an error message on standard error, and empty standard output (except `--update-product`, which prints its full report on standard output before exiting `1` on conflict, pending conflict, or older skill); *a wrong call* is an exit with status `2`, an error and usage on standard error, and empty standard output.

<!-- assumed: factory init resolves the skill folder from --skill when passed, otherwise from the parent of the executable's directory (falling back to the symlink-resolved executable's parent's parent when invoked through a symlink). That lets an installed <skill>/scripts/factory init run without extra flags while letting clones and tests pass --skill <dir>. -->
<!-- assumed: treating a catalog script as removed when <skill>/scripts/<name> is absent allows factory init to refuse all 7 stage-2 removed scripts immediately against the pre-item-E repository, prove refusal of all 15 scripts in Go tests with a synthetic skill folder lacking stage-3 scripts, and enforce all 15 against the live skill as soon as item E removes the stage-3 scripts. -->
<!-- assumed: factory init is listed in factory --help and factory help assistant, omitted from factory help for the other five roles, and runs for any caller without checking HERDR_PANE_ID or state/panes.tsv, because setup runs before a round exists. -->
<!-- assumed: user-facing messages and next-step lines printed by factory init name factory init, bin/factory worktree, bin/factory agents, and bin/factory close rather than the stage-3 scripts being retired, so item E does not need to edit factory init output strings. -->
<!-- assumed: --as-it-is never bypasses the removed-script reference refusal in R4, because missing scripts in bin/ fail at runtime. -->

## Requirements

### R1 Command-line interface, modes, skill resolution, and help

**User Story:** As an operator or assistant setting up rounds and products, I want `factory init` to enforce clear modes, option validation, skill-folder lookup, and uniform help output, so that wrong calls fail fast without touching disk.

#### Acceptance Criteria

1. `R1.AC1` WHEN `factory init --help` or `factory init -h` runs, the system SHALL print usage starting with `usage: factory init` and all supported options on standard output, print nothing on standard error, exit 0, and perform no filesystem writes.
   - Acceptance check: both `--help` and `-h` exit 0 with `usage: factory init` and the option list on stdout, empty stderr, and no files or directories created.
2. `R1.AC2` IF `factory init` is given an unknown flag, a flag missing its value, an empty value for `--name`, `--product`, `--new-product`, `--update-product`, `--from`, `--take`, or `--skill`, or more than one positional directory argument, THEN the system SHALL exit 2 with the error and `usage: factory init` on standard error, empty standard output, and no filesystem writes.
   - Acceptance check: passing `--unknown`, `--name ""`, `--product ""`, or two positional directories each exit 2 with empty stdout, stderr naming the error and `usage: factory init`, and nothing created on disk.
3. `R1.AC3` IF `factory init` is given an invalid mode combination (more than one of `--product`, `--new-product`, and `--update-product`; round mode with no positional directory; `--new-product`, `--update-product`, or take mode with a positional directory; `--from` outside `--new-product` or take mode; `--take` without `--from`; take mode without `--product`; or `--update` outside take mode), THEN the system SHALL exit 2 with the error and `usage: factory init` on standard error, empty standard output, and no filesystem writes.
   - Acceptance check: combining `--product` with `--new-product`, running `--new-product P D`, running `--from R D`, running `--take a --product P`, running `--take a --from R` without `--product`, and running `--update` with `--new-product P --from R --take a` each exit 2 with nothing written.
4. `R1.AC4` IF `--name` contains a newline (`\n`) or tab (`\t`), or non-empty `--prefix` contains characters outside ASCII `[a-z0-9-]`, does not start with `[a-z]`, ends with `-`, or exceeds 12 characters, THEN `factory init` SHALL exit 2 with the error and `usage: factory init` on standard error, empty standard output, and no filesystem writes.
   - Acceptance check: `--name` with an embedded newline or tab and `--prefix` values `Bad`, `1a`, `a-`, and `abcdefghijklm` (13 chars) each exit 2 creating nothing; `--prefix ""` and `--prefix wf-r7` (5 chars) are accepted.
5. `R1.AC5` WHEN `factory init` resolves the skill folder, the system SHALL use `--skill` when passed, otherwise the parent of the executable's directory (falling back to the symlink-resolved executable's parent's parent when invoked through a symlink).
   - Acceptance check: invoking `<skill>/scripts/factory init` directly and via a symlink both resolve `<skill>`; invoking a standalone binary with `--skill <dir>` resolves `<dir>`.
6. `R1.AC6` IF `<skill>/assets/factory` in the resolved skill folder is not an existing directory, THEN `factory init` SHALL refuse the call (exit 1) naming the resolved path and `--skill` without creating or modifying any file.
   - Acceptance check: running `factory init` with `--skill` pointing to an empty or missing directory exits 1 with stderr naming that path and `--skill`, leaving the target directory absent.
7. `R1.AC7` WHEN a directory argument passed to `factory init` starts with `-` (as a flag value or after `--`), the system SHALL treat it as a path rather than a flag in filesystem operations and git subprocesses.
   - Acceptance check: creating a product in `-dashed` and a round in `-- -round` both succeed without git or flag errors.
8. `R1.AC8` The system SHALL list `init` in `factory --help` and in `factory help assistant` (with an example that passes `--help`), omit `init` from `factory help` for `orchestrator`, `spec`, `implementer`, `reviewer`, and `tester`, and execute `factory init` for any caller without rejecting the caller by `HERDR_PANE_ID` or requiring `state/panes.tsv`.
   - Acceptance check: `factory --help` and `factory help assistant` include `init` whose example passes `--help`; the other five roles omit `init`; calling `factory init` with `HERDR_PANE_ID` set to a foreign pane and with `HERDR_PANE_ID` unset both succeed.

### R2 Creating and refreshing a round folder and its `bin/` directory

**User Story:** As an operator starting or updating a round, I want `factory init` to create the round layout, substitute the three placeholders safely, copy its own executable and remaining runtime scripts into `bin/`, and keep existing files intact on repeat runs, so that a round starts fast without needing Go installed.

#### Acceptance Criteria

1. `R2.AC1` WHEN `factory init <factory-dir>` runs in round mode without `--product`, the system SHALL create `board`, `roles`, `hooks`, `bin`, `state`, `wt`, `tools`, and `tmp` inside `<factory-dir>`, copy every regular file from `<skill>/assets/factory/` creating parent directories as needed, and print the summary (path, template counts, script count, agent names, next steps, and a note when `<factory-dir>` lies inside a git repository).
   - Acceptance check: after initializing a fresh directory, all eight base directories and every file of `assets/factory/` exist in `<factory-dir>`, and initializing inside a git repo includes the inside-repository note on stdout.
2. `R2.AC2` WHEN `factory init` writes a file from `<skill>/assets/factory/` or `<product>/factory/` into `<factory-dir>`, the system SHALL replace literal `{{FACTORY}}` with the absolute path of `<factory-dir>`, `{{NAME}}` with `--name` (or the base name of `<factory-dir>` when `--name` is omitted), and `{{PREFIX}}` with `<prefix>-` (or empty when `--prefix` is omitted or empty) in empty and text files while preserving non-UTF-8 bytes and unrelated `{{...}}` sequences verbatim, copy binary files byte-for-byte without substitution, preserve the source execute bit (`0o755` vs `0o644`), and write via a same-directory temporary file and atomic rename.
   - Acceptance check: no `{{FACTORY}}`, `{{NAME}}`, or `{{PREFIX}}` remains in copied text files; `hooks/README.md` retains `{{.Id}}`; an ISO-8859-1 file keeps its raw bytes while substituting `{{FACTORY}}`; a file containing `0x00` and literal `{{FACTORY}}` is copied byte-for-byte unchanged; executable sources remain executable.
3. `R2.AC3` WHEN `factory init <factory-dir>` runs again on an existing round folder without `--update-scripts`, the system SHALL leave every existing template file, product file, and `bin/` file unmodified and report the kept count.
   - Acceptance check: editing `PLAN.md` and a file in `bin/` and re-running without `--update-scripts` preserves both edits byte-for-byte and reports `kept > 0`.
4. `R2.AC4` WHEN `<factory-dir>/bin/factory` is absent or `--update-scripts` is passed, `factory init` SHALL copy its own executable (resolving symlinks to copy the binary bytes as a regular file) atomically via a temporary file, mode `0o755`, and rename into `<factory-dir>/bin/factory` without requiring `go` in `PATH` and without interrupting an already-running `<factory-dir>/bin/factory` process.
   - Acceptance check: with `go` absent from `PATH`, `factory init` creates regular executable `bin/factory` matching the running binary; during `--update-scripts` while a child `bin/factory` process is running, the child continues cleanly and the path `bin/factory` holds the updated binary.
5. `R2.AC5` WHEN `factory init` populates `<factory-dir>/bin/`, the system SHALL copy every regular file in `<skill>/scripts/` whose name does not start with `factory-` and is not `factory` atomically with mode `0o755` into `<factory-dir>/bin/<name>` (unless already present and `--update-scripts` is not set), skipping non-regular entries such as a `__pycache__` directory without failing.
   - Acceptance check: with a `__pycache__` directory and `factory-init.sh` present in `<skill>/scripts/`, `factory init` exits 0, copies every other regular script executable into `bin/`, and omits `__pycache__` and `factory-*`.
6. `R2.AC6` WHEN `factory init <factory-dir> --update-scripts` runs on an existing round folder, the system SHALL atomically replace `bin/factory` and every eligible `<skill>/scripts/*` file (restoring deleted files such as `bin/telemetry.py` and `bin/telemetry_*.py`) while leaving existing files outside `bin/` unchanged.
   - Acceptance check: after editing `PLAN.md` and deleting `bin/telemetry.py` and `bin/telemetry_core.py`, running `--update-scripts` restores both scripts executable and equal to `<skill>/scripts/`, refreshes `bin/factory`, and preserves the edit to `PLAN.md`.
7. `R2.AC7` WHILE no telemetry environment variable is set, WHEN `factory init` creates a round folder, the system SHALL produce a `factory.env` with which telemetry is disabled and whose uncommented `OTEL_EXPORTER_OTLP_ENDPOINT` line enables telemetry with the configured collector address.
   - Acceptance check: in a newly initialized round, telemetry config reports telemetry disabled; removing `# ` from the template's `OTEL_EXPORTER_OTLP_ENDPOINT` line with a loopback URL enables telemetry with that URL.

### R3 Round creation with a product (`--product`), pre-flight guards, `state/origin`, and `.open-rounds`

**User Story:** As an operator starting a round from a shared product folder, I want `factory init --product` to overlay the product's files and enforce every safety check before creating the round folder, so that stale templates, conflict markers, shadowed scripts, open rounds, or duplicate round names never start a broken round.

#### Acceptance Criteria

1. `R3.AC1` WHEN `factory init <factory-dir> --product <product-dir>` passes all guards, the system SHALL overlay `<product>/factory/` over `<skill>/assets/factory/` (using `<product>/factory/<rel>` in place of a matching template and adding every product-own file from `<product>/factory/`), apply the placeholder, binary, permission, and non-overwrite rules of `R2.AC2` and `R2.AC3`, print the taken and added counts, and write no committable file in `<product>`.
   - Acceptance check: a round initialized with `--product` receives the product's `PLAN.md` and custom hooks/docs/scripts with placeholders filled, retains untouched skill templates, leaves `<product>` git status clean, and preserves edits on a second run.
2. `R3.AC2` IF `--product <product-dir>` has no `factory/` directory, or `<product>/factory` is a symlink or contains any symlink at any depth, THEN `factory init` SHALL refuse the call (exit 1) naming `<product>` or `<product>/factory` without creating `<factory-dir>`.
   - Acceptance check: passing a directory without `factory/`, a symlinked `factory/`, or a symlink nested inside `factory/docs/` each exit 1 and leave `<factory-dir>` absent.
3. `R3.AC3` IF `<product>/factory/` contains any file whose lowercased relative path begins with `bin/` and whose first component after `bin/` matches (case-insensitively) any skill script (including `factory`, any entry in `<skill>/scripts/`, or any script in the retired-script catalog, whether as a file or a directory containing files), THEN `factory init` SHALL refuse the call (exit 1) naming every offending `factory/<rel>` without creating `<factory-dir>`, even when `--as-it-is` is passed.
   - Acceptance check: `factory/bin/factory`, `factory/bin/telemetry.py`, `factory/bin/status.py` (retired), `factory/bin/telemetry.py/inside` (directory shadow), and `factory/Bin/Telemetry.py` (mixed case) each exit 1 naming the path, with and without `--as-it-is`, and leave `<factory-dir>` absent.
4. `R3.AC4` IF any template-backed text file in `<product>/factory/` contains a conflict marker line (`^(<<<<<<<|>>>>>>>)( |$)` or `^=======$`), THEN `factory init` SHALL refuse the call (exit 1) naming every offending `factory/<rel>` without creating `<factory-dir>`, even when `--as-it-is` is passed, while allowing conflict marker lines in product-own files without a skill template.
   - Acceptance check: conflict markers (including a lone `=======` line) in `factory/PLAN.md` exit 1 even with `--as-it-is` and create no folder; the same markers in `factory/docs/merging.md` (not a template) succeed.
5. `R3.AC5` WHILE `--as-it-is` is not passed, IF any template-backed file `<product>/factory/<rel>` has a `<product>/.skeleton/<rel>` whose bytes differ from `<skill>/assets/factory/<rel>`, THEN `factory init --product` SHALL refuse the call (exit 1) without creating `<factory-dir>`, classifying `factory/<rel>` as older when `<git-blob-hash(src)>  <rel>` appears in `<product>/.skeleton/.seen` and as stale otherwise (naming `--update-product` for stale files, and `--as-it-is` for both).
   - Acceptance check: modifying a skill template causes refusal naming the file and `--update-product` with no folder created; reverting to a template hash recorded in `.seen` causes refusal naming older skill and `--as-it-is` with no folder created.
6. `R3.AC6` WHEN `factory init <factory-dir> --product <product-dir> --as-it-is` runs on a product with stale or older template-backed files, the system SHALL bypass the stale and older checks and copy the product's files as they are.
   - Acceptance check: with a stale template and with an older template recorded in `.seen`, passing `--as-it-is` exits 0 and writes the product's `PLAN.md` into `<factory-dir>`.
7. `R3.AC7` IF `<factory-dir>/state/closed` exists when `--product` is passed, THEN `factory init` SHALL refuse the call (exit 1) quoting the `closed:` timestamp from `state/closed` and naming `state/closed` without modifying any file.
   - Acceptance check: running `factory init <closed-dir> --product <product>` exits 1 with stderr quoting the `closed:` date and leaves `<closed-dir>` unchanged.
8. `R3.AC8` WHILE `--with-open-rounds` is not passed, WHEN `<product>/.open-rounds` exists, `factory init --product` SHALL read its TAB-separated `<folder>\t<round>\t<time>` lines, skip empty folder fields, folders containing `state/closed`, and `<factory-dir>` itself (by real path), print a stderr note for entries whose `<folder>` does not exist on disk without blocking, and refuse (exit 1) naming every remaining open round, `bin/factory close`, and `--with-open-rounds` without creating `<factory-dir>`.
   - Acceptance check: an open unclosed round in `.open-rounds` blocks a second round (exit 1) and creates nothing; a deleted folder prints a stderr note and does not block; a closed folder or re-running on the same folder does not block.
9. `R3.AC9` WHEN `factory init <factory-dir> --product <product-dir> --with-open-rounds` runs while `<product>/.open-rounds` lists another unclosed round, the system SHALL bypass the open-rounds refusal and create `<factory-dir>`.
   - Acceptance check: with an open round recorded in `.open-rounds`, passing `--with-open-rounds` exits 0 and creates the second round folder.
10. `R3.AC10` IF `<factory-dir>` resolves equal to or inside `<product>` by real path, THEN `factory init --product` SHALL refuse the call (exit 1) and remove `<factory-dir>` if newly created.
    - Acceptance check: initializing `<product>/work` or `<product>` with `--product <product>` exits 1 and leaves `<product>/work` absent.
11. `R3.AC11` WHILE `<factory-dir>/state/origin` does not exist, IF the round name produces an empty round slug or `<product>/rounds/<slug>` already exists and is non-empty, THEN `factory init --product` SHALL refuse the call (exit 1) naming the round name (and `rounds/<slug>` and `--name` on collision) and remove `<factory-dir>` if newly created.
    - Acceptance check: `--name "---"` and `--name "r1"` when `<product>/rounds/r1/.round` exists each exit 1 and leave `<factory-dir>` absent; re-running on an existing round that already has `state/origin` does not fail on `rounds/<slug>`.
12. `R3.AC12` WHEN `factory init <factory-dir> --product <product-dir>` succeeds and `<factory-dir>/state/origin` does not exist, the system SHALL atomically write `<factory-dir>/state/origin` with `skill: <version or unknown>`, `product: <abs-product>`, `product-commit: <commit-info>` (handling non-git, no commit yet, short HEAD, parent-repo suffix, and uncommitted-changes suffix), and `made: YYYY-MM-DD HH:MM` in the local machine time zone from the injected clock.
    - Acceptance check: `state/origin` contains all four lines matching the formats consumed by `factory close` and telemetry config, and is not overwritten on a second run.
13. `R3.AC13` WHEN `factory init <factory-dir> --product <product-dir>` succeeds, the system SHALL record `<realpath(factory-dir)>\t<name>\tYYYY-MM-DD HH:MM` in `<product>/.open-rounds` if `<realpath(factory-dir)>` is not already field 1 of an existing line.
    - Acceptance check: `.open-rounds` contains the round's real path, name, and local timestamp after the first run and does not duplicate the line on a second run.

### R4 Refusing product files that name removed scripts

**User Story:** As an operator upgrading a product from an older release of the skill, I want `factory init --product` to refuse any product file that still calls a removed script and list every offending line, so that a round never starts with broken commands in its plan, roles, hooks, or checks.

#### Acceptance Criteria

1. `R4.AC1` The system SHALL maintain the retired-script catalog containing all 7 stage-2 scripts (`status.py`, `view.py`, `metrics.py`, `approve.sh`, `preflight-delivery.sh`, `validate-ci-walden.sh`, `close.py`) and all 8 stage-3 scripts (`with-lock.sh`, `worktree.sh`, `notify.sh`, `agents.py`, `factory-init.sh`, `factory-adopt.py`, `wait.py`, `telemetry-hook.sh`) with their replacement commands, treating a catalog script as removed for the active skill folder solely for names absent as a regular file at `<skill>/scripts/<name>`.
   - Acceptance check: against a skill folder lacking the 7 stage-2 scripts, only those 7 are active as removed; against a skill folder lacking all 15 scripts, all 15 are active as removed.
2. `R4.AC2` WHEN `factory init --product` validates `<product>/factory/`, IF any regular text file in `<product>/factory/` contains a line matching `(^|[^A-Za-z0-9_.-])(bin|scripts)/<removed>([^A-Za-z0-9_.-]|$)` for any removed script, THEN `factory init` SHALL refuse the call (exit 1) before creating `<factory-dir>`, printing every matching `factory/<rel>:<line>: <trimmed line>` in sorted path and line order, naming the replacement for each removed script found (and `--update-product` when a matching file is template-backed), even when `--as-it-is` is passed.
   - Acceptance check: product files referencing `bin/status.py`, a removed stage-3 script under `bin/` (such as `with-lock.sh` when absent from `<skill>/scripts/`), and `scripts/factory-init.sh` (when absent from `<skill>/scripts/`) cause exit 1 with every `factory/<rel>:<line>:` listed, replacement commands shown, and no `<factory-dir>` created, with or without `--as-it-is`.
3. `R4.AC3` WHEN scanning `<product>/factory/` for removed scripts, `factory init` SHALL ignore partial-token matches (such as `sbin/status.py`, `bin/status.py.bak`, or `tools/status.py`), catalog scripts that still exist in `<skill>/scripts/`, and binary files containing `0x00` bytes.
   - Acceptance check: a product containing `sbin/status.py`, `bin/status.py.bak`, `tools/status.py`, and a binary file containing `bin/status.py` after a NUL byte passes the removed-script check and initializes the round.

### R5 Creating a new product folder (`--new-product`)

**User Story:** As an operator starting a product factory, I want `factory init --new-product` to scaffold a clean product repository or build one from an existing round, so that product rules and templates stay tracked with `.skeleton/` history from day one.

#### Acceptance Criteria

1. `R5.AC1` IF `<product>/factory` already exists when `--new-product <product>` runs, THEN `factory init` SHALL refuse the call (exit 1) naming `<product>` without modifying any existing file in `<product>`.
   - Acceptance check: running `--new-product` on an existing product directory exits 1 and leaves `factory/PLAN.md` byte-for-byte unchanged.
2. `R5.AC2` WHEN `factory init --new-product <product>` runs without `--from`, the system SHALL create `factory/`, `.skeleton/`, and `rounds/`, copy `PLAN.md` and `team.tsv` from `<skill>/assets/factory/` into both `factory/` and `.skeleton/`, copy `README.md` and `LESSONS.md` from `<skill>/assets/product/` only when absent, ensure exact lines `local.env` and `.open-rounds` in `.gitignore` and `.skeleton/.seen merge=union` in `.gitattributes` (preserving existing content and adding a leading newline if the file lacked a trailing newline), record every `.skeleton/` file's seen record in `.skeleton/.seen`, and print the summary and next steps.
   - Acceptance check: running `--new-product` creates the full layout, records two seen records in `.skeleton/.seen`, preserves a pre-existing `README.md` and `.gitignore` line without clobbering them, and adds missing entries cleanly.
3. `R5.AC3` IF `--new-product <product> --from <from>` is given a `<from>` that is not an existing directory, or `<product>` resolves equal to or inside `<from>` by real path, THEN `factory init` SHALL refuse the call (exit 1), remove `<product>` if newly created, and leave `<from>` unmodified.
   - Acceptance check: passing a non-existent `--from` or `--new-product <from>/prod --from <from>` exits 1, leaves no `<from>/prod` directory, and leaves `<from>` unchanged.
4. `R5.AC4` WHEN `factory init --new-product <product> --from <from>` (with optional repeatable `--take <path>`) runs and adoption succeeds, the system SHALL write the adopted files and `.skeleton/` copies, create `factory/`, `.skeleton/`, `rounds/`, product pages (`README.md`, `LESSONS.md`, `.gitignore`, `.gitattributes`), and `.skeleton/.seen`, and print the summary with the adoption report.
   - Acceptance check: adopting a round creates the product with all expected pages, `.skeleton/` copies, and `.seen` hashes, and prints the summary with the adoption report.
5. `R5.AC5` IF adoption fails during `factory init --new-product <product> --from <from>`, THEN the system SHALL exit 1 and remove `<product>` if newly created.
   - Acceptance check: running `--new-product <new-dir> --from <dir-missing-PLAN>` exits 1 and leaves `<new-dir>` absent on disk.

### R6 Updating a product with three-way merge (`--update-product`)

**User Story:** As an operator upgrading the skill on an existing product, I want `factory init --update-product` to three-way merge template changes using `.skeleton/` and `.skeleton/.seen`, so that product edits and skill updates combine safely and an older skill never rolls back a newer update.

#### Acceptance Criteria

1. `R6.AC1` IF `--update-product <product>` runs when `<product>/factory` is missing or contains a symlink, `git` is not in `PATH`, `<product>` is not inside a git repository, or `git -C <product> status --porcelain -- factory .skeleton` is non-empty, THEN `factory init` SHALL refuse the call (exit 1) naming the reason without modifying any file in `<product>`.
   - Acceptance check: a non-git product, a product with uncommitted edits in `factory/` or `.skeleton/`, a product with a symlink in `factory/`, and an environment without `git` each exit 1 leaving every file unchanged.
2. `R6.AC2` WHEN `--update-product <product>` walks regular files in `<product>/factory/` in sorted relative path order, the system SHALL skip product-own files without a skill template, record template-backed files already containing a conflict marker line as `STILL IN CONFLICT:` without merging, copy `src` to `.skeleton/<rel>` and append to `.seen` as `seen for the first time` when `.skeleton/<rel>` is absent, ensure `.skeleton/<rel>` is recorded in `.seen` and count `up to date with the skill` when `base == src`, and record `OLDER SKILL for:` without merging when `base != src` and `src` is already recorded in `.skeleton/.seen`.
   - Acceptance check: a later-added template file gets recorded in `.skeleton/` without altering `factory/<rel>`; unchanged files increment the up-to-date count; an older skill template present in `.seen` prints `OLDER SKILL for:` and leaves the git worktree clean; a file with conflict markers prints `STILL IN CONFLICT:` without re-merging.
3. `R6.AC3` WHEN a template-backed file has `base != src` and `src` is not in `.skeleton/.seen`, `--update-product` SHALL invoke `git merge-file -L "this product" -L "the skill, when the product took it" -L "the skill, now" <own> <base> <src>`, and on exit 0 update `.skeleton/<rel>` to `src`, record `src` in `.skeleton/.seen`, and report `factory/<rel>` under `the skill's changes are in:`.
   - Acceptance check: non-overlapping edits in product and skill merge cleanly into `factory/<rel>`, update `.skeleton/<rel>` and `.seen`, and exit 0; a subsequent `--update-product` reports all files up to date.
4. `R6.AC4` WHEN `git merge-file` exits with a conflict count (1 to 127), `--update-product` SHALL update `.skeleton/<rel>` to `src`, record `src` in `.skeleton/.seen`, keep the conflict markers in `factory/<rel>`, report `CONFLICT in:`, and exit 1 after printing the full summary whenever any file is in `CONFLICT in:`, `STILL IN CONFLICT:`, or `OLDER SKILL for:`.
   - Acceptance check: overlapping edits write `<<<<<<< this product` and `>>>>>>> the skill, now` markers into `factory/<rel>`, update `.skeleton/<rel>`, print `CONFLICT in:`, and exit 1; resolving markers and committing lets the next `--update-product` exit 0.
5. `R6.AC5` IF `git merge-file` exits with status >= 128 or fails to execute, THEN `--update-product` SHALL stop and refuse the call (exit 1) naming `factory/<rel>`.
   - Acceptance check: injecting a fatal `git merge-file` failure exits 1 with stderr naming `factory/<rel>`.

### R7 Adopting files from an existing round (`--new-product --from` and `--take`)

**User Story:** As an operator preserving what a round taught, I want `factory init --new-product --from` and `factory init --take [--update] --from --product` to restore placeholders, reject unsafe or round-only files, write atomically with rollback, and report what only a person can decide, so that no machine path, secret, or single-round record leaks into the shared product repository.

#### Acceptance Criteria

1. `R7.AC1` IF `<from>` lacks exact case-sensitive regular non-symlink text files `PLAN.md` or `team.tsv` (readable and <= 2 MiB), THEN adoption SHALL refuse the call (exit 1) naming the missing or unreadable file without writing any file.
   - Acceptance check: missing `PLAN.md`, missing `team.tsv`, binary `PLAN.md`, or symlinked `team.tsv` each exit 1 writing nothing.
2. `R7.AC2` WHILE adopting files from `<from>`, `factory init` SHALL leave every file and directory inside `<from>` unmodified, whether adoption succeeds or fails.
   - Acceptance check: file paths, contents, and permissions inside `<from>` have identical checksums before and after both successful and refused adoption runs.
3. `R7.AC3` WHEN adopting from `<from>`, the system SHALL read `ROUND` and `AGENT_PREFIX` from `factory.env` (using shell-like unquoting) and agent `(name, role)` pairs from `team.tsv` (including `#off ` rows), infer `prefix` from the most frequent matching `name` prefix before `role` (sorted tie-break) when `AGENT_PREFIX` is absent from `factory.env`, and collect `<from>`, `realpath(<from>)`, and any absolute `Factory folder: \`<path>\`` from `PLAN.md` sorted longest-first with boundary matching that excludes `<folder>-suffix` and `<folder>.ext` while matching `<folder>.` at sentence end.
   - Acceptance check: a round without `factory.env` infers prefix from `team.tsv` and reports it; a moved round folder restores the original `Factory folder:` path; `<folder>-designs` and `<folder>.bak` remain unreplaced while `<folder>.` becomes `{{FACTORY}}.`.
4. `R7.AC4` WHEN adopting a file from `<from>`, the system SHALL restore lines matching expanded template lines verbatim, replace round folder paths with `{{FACTORY}}` and known agent names (from templates, `team.tsv`, and `assistant`) with `{{PREFIX}}<word>`, count `$HOME` occurrences and replace `$HOME` with `~` in `.md` files, reset `PLAN.md` title, `## Goal`, and `## Queue` to the skill template (recording extra headings), reset `ROUND=`, `TAB_LABEL=`, and `AGENT_PREFIX=` in `factory.env` (omitting `factory.env` in `--new` mode if identical to template), prepend `{{PREFIX}}` to unprefixed non-comment rows (including `#off `) of `team.tsv` when round prefix is empty, copy binary files verbatim, preserve non-UTF-8 bytes, and preserve the execute bit (`0o755` vs `0o644`).
   - Acceptance check: adopted `PLAN.md`, `team.tsv`, `factory.env`, custom hook, ISO-8859-1 file, binary file, and unprefixed round each match the placeholder, reset, encoding, and permission rules, and a round started from the adopted product fills new placeholders cleanly.
5. `R7.AC5` WHEN `--new-product --from` scans for product-own files, the system SHALL walk `hooks`, `checks`, `docs`, `skills`, `roles`, and direct files of `bin` (skipping dotfiles, `__pycache__`, symlinks, template-backed files, and skill scripts including retired script names), recording encountered symlinks under `not read, because a link leads there:` and skipping refused own files with their reasons under `not taken:`.
   - Acceptance check: custom files in those six folders are adopted, symlinks (file, nested dir, top-level dir) are skipped and reported, `bin/factory` and current or retired skill scripts are ignored, and a private-key or oversized (> 2 MiB) or unreadable own file is skipped and reported under `not taken:`.
6. `R7.AC6` IF any path requested with `--take` (in `--new-product --from` or standalone take mode) is absolute, contains `..`, fails exact case-sensitive non-symlink regular-file lookup in `<from>`, starts with `wt/` or `state/`, equals `RETRO.md` or `board/STATUS.md`, is a skill script (current or retired), is duplicated, targets a symlink or directory or (without `--update`) an existing regular file in `<product>/factory/`, has a nearest existing target ancestor resolving outside `realpath(<product>)`, is unreadable or larger than 2 MiB, or contains `-----BEGIN [A-Z ]*PRIVATE KEY-----`, THEN `factory init` SHALL refuse the entire call (exit 1) listing every refusal without writing any file.
   - Acceptance check: wrong-case paths (`retro.md`, `Roles/monitor.md`, `Bin/telemetry.py`, `State/panes.tsv`), `../` traversal, `RETRO.md`, `state/panes.tsv`, skill scripts, symlinks in source or destination, existing file without `--update` (hinting `--update`), files > 2 MiB, and files containing a private key header (including at 300 KB) all exit 1; pairing one valid `--take` with one refused `--take` writes neither file.
7. `R7.AC7` WHEN `--take <path>` selects a template-backed file (other than `PLAN.md` and `team.tsv`) whose restored text equals the skill template, `factory init` SHALL exit 0 reporting that there is nothing to take and write nothing.
   - Acceptance check: `--take roles/spec.md` when unchanged exits 0, prints that it is as the template of the skill has it, and writes no file in `<product>/factory/` or `<product>/.skeleton/`.
8. `R7.AC8` WHEN `--take <path> --update` targets an existing regular file in `<product>/factory/` that passes all other checks of `R7.AC6`, `factory init` SHALL atomically replace it (updating `.skeleton/<rel>` and `.skeleton/.seen` when template-backed) and report `updated in factory/, as asked:`.
   - Acceptance check: `--take --update` replaces an existing custom script and an existing template-backed file (keeping `.skeleton/` synced) while still refusing skill scripts, `RETRO.md`, and private keys.
9. `R7.AC9` WHEN writing adopted files into `<product>`, the system SHALL write new files without following symlinks, write `--update` and `.skeleton/` replacements via temporary file and atomic rename, and update `.skeleton/<rel>` and `.skeleton/.seen` for every template-backed file.
   - Acceptance check: taking `roles/monitor.md` writes both `factory/roles/monitor.md` and `.skeleton/roles/monitor.md` plus `.seen` so `--update-product` reports up to date.
10. `R7.AC10` IF any write fails while committing adopted files into `<product>`, THEN `factory init` SHALL roll back all newly written files, restore all replaced files with their original bytes and modes, remove newly created empty directories, and exit 1.
    - Acceptance check: a simulated mid-write failure leaves `<product>` with the exact files, contents, modes, and directories it had before the call.
11. `R7.AC11` WHEN adoption succeeds, `factory init` SHALL print the structured adoption report including taken files (individually when <= 8, grouped by folder when > 8), `taken into factory/, as asked:`, `updated in factory/, as asked:`, plan-named untaken round files, `not taken:`, `not read, because a link leads there:`, plan notes (Goal/Queue reset, lines still naming the round name as a whole token, extra sections), prefix fallback notice, `$HOME` counts (marking `.md` files `, now ~`), external `~/` files named in the plan, differing templates with `(+<added> -<removed>)` line counts and a `factory init --take ...` hint, changed skill scripts in `bin/`, and `not read: board/, tmp/, tools/, state/ and wt/`.
    - Acceptance check: adopting a round containing custom files, plan-named round docs, an extra plan section, a round-name mention, a `$HOME` path, a differing role, a changed skill script, and a refused own file emits all corresponding report sections with accurate counts and the `factory init --take` hint.

### R8 `install.sh` builds `./cmd/factory` and stays Bash

**User Story:** As an operator installing the skill from a git checkout, I want `install.sh` to remain a standalone Bash bootstrap that builds `./cmd/factory` from `HEAD` into `scripts/factory`, so that every installed skill ships a ready-to-run binary and `factory init` needs no Go compiler.

#### Acceptance Criteria

1. `R8.AC1` `install.sh` SHALL remain a Bash 3.2+ script that archives `SKILL.md`, `assets`, `references`, and `scripts` from `HEAD`, builds `./cmd/factory` from `HEAD` into `<dest>/scripts/factory` with `GOFLAGS=-mod=readonly`, `GOWORK=off`, `CGO_ENABLED=0`, `-trimpath`, and `-buildvcs=false`, swaps `<dest>` atomically with rollback on failure, and refuses unsafe `<dest>` or Claude symlink targets without modifying them.
   - Acceptance check: running `tests/install.test.sh` against a scratch `HOME` passes all installation, Go build isolation, rollback, and refusal checks without touching the real user `HOME`.
2. `R8.AC2` WHEN `install.sh` checks for uncommitted source changes in the repository, `install.sh` SHALL include `skill.go` alongside `SKILL.md`, `assets`, `references`, `scripts`, `go.mod`, `cmd`, and `internal` in its notice.
   - Acceptance check: modifying `skill.go` without committing causes `install.sh` to print the uncommitted-changes notice while still installing `HEAD`.
3. `R8.AC3` WHEN `scripts/factory init <factory-dir> --name <round> --prefix <prefix>` is invoked from an installation produced by `install.sh` with `go` absent from `PATH`, the command SHALL create `<factory-dir>` with `bin/factory` and runtime scripts such that `<factory-dir>/bin/factory status` exits 0.
   - Acceptance check: installing into a scratch `HOME` with `install.sh`, stripping `go` from `PATH`, running `<dest>/scripts/factory init`, and running `<factory-dir>/bin/factory status` all exit 0.

## Non-Functional Requirements

- `NFR1` **Standard library only and portability.** The Go implementation uses only the Go standard library (`go.mod` has no `require` directives), uses no GNU-only flags in Go or `install.sh`, and passes `gofmt -l .`, `go vet ./...`, `go test ./...`, and `tests/lint.sh` on Linux and macOS. Bridges: all criteria.
- `NFR2` **Fast, deterministic, offline tests.** Every Go criterion is proven by tests with injected clock, time zone, and executable/skill seams using local temporary directories and git repositories, zero network access, and zero whole-second sleeps; any duration constant in `*_test.go` carries the `// clock-bound` marker. Bridges: `R2.AC4`, `R3.AC12`, `R6.AC3`, `R8.AC3`.
- `NFR3` **Safe filesystem operations and symlink resistance.** Round writes, `bin/` updates, `state/origin`, `.open-rounds`, and `--take --update` replacements use same-directory temporary files and atomic rename; symlinks in `<product>/factory/` and adoption sources are never followed; adoption pre-validates all explicit `--take` paths before writing and rolls back completely on mid-write error; untrusted paths are never passed through a shell. Bridges: `R2.AC2`, `R2.AC4`, `R3.AC2`, `R7.AC6`, `R7.AC9`, `R7.AC10`.
- `NFR4` **Encoding fidelity.** Non-UTF-8 single bytes in text files and arbitrary bytes in binary files survive placeholder substitution, product overlay, and adoption without corruption. Bridges: `R2.AC2`, `R4.AC3`, `R7.AC4`.

## Constraints And Dependencies

- `C1` **Sequencing after F's design (`factory-lock`).** Per `PLAN.md` Queue row 7, `factory-setup`'s design phase begins only after `factory-lock` (item F) has its design ready.
- `C2` **Shared CLI registration and `internal/cli/help_test.go`.** Registering `init` in `internal/cli` updates `commands`, `permissions`, `examples`, and `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` in `internal/cli/help_test.go`, which are also updated by items F, G, and H.
- `C3` **Runtime contract compatibility with `factory-close` and stage-4 telemetry.** `state/origin`, `<product>/.open-rounds`, `state/closed`, `<product>/rounds/<slug>` (`SlugOf`), `factory.env`, and `bin/telemetry.py` / `bin/telemetry_*.py` copy semantics remain byte-for-byte compatible with `internal/closing`, `scripts/telemetry_config.py`, `otel-docs-and-integration-tests` (`R1`, `R2`), and `event-log` (`C1`).
- `C4` **Existing `factory-wait` literal-source guard (`factory-wait/tasks.md:373`).** `factory-wait` has an approved proof that fails if any non-test `.go` file under `internal/` or `cmd/` contains the literal substring `wait.py` or `wait-state.json`. The retired-script catalog implementation must satisfy `R4.AC1` without introducing that literal in any non-test `.go` file under `internal/` or `cmd/`.
- `C5` **Legacy scripts, Bash tests, and existing specs stay intact in this item.** `scripts/factory-init.sh`, `scripts/factory-adopt.py`, `tests/init.test.sh`, `tests/adopt.test.sh`, `tests/product.test.sh`, docs, roles, and existing specifications (`otel-docs-and-integration-tests`, `event-log`, `factory-checks`, etc.) are not removed or modified here; removing them and repointing callers belongs to maintenance item E.
- `C6` **No committed binary and public repository hygiene.** No compiled `factory` binary is committed, no `__pycache__` is left in `scripts/`, and no machine-local path, host name, LAN address, or private product name appears in any tracked file.

## Out Of Scope

- Removing `scripts/factory-init.sh`, `scripts/factory-adopt.py`, `tests/init.test.sh`, `tests/adopt.test.sh`, `tests/product.test.sh`, or any other stage-3 script and its Bash tests (item E).
- Updating `SKILL.md`, `README.md`, `references/`, `assets/factory/`, `assets/product/README.md`, `scripts/telemetry.py`, `tests/lint.sh`, or `tests/lib.sh` to call `factory init` instead of `scripts/factory-init.sh` (item E).
- Revising `otel-docs-and-integration-tests`, `event-log`, `factory-checks`, or other existing specifications (item E).
- Rewriting `install.sh` in Go (`install.sh` stays a Bash bootstrap that builds `./cmd/factory`).
- Implementing `factory lock`, `factory worktree`, `factory notify`, or `factory agents` (items F, G, H).
- Implementing stage-4 Go telemetry (`bin/telemetry.py` and `bin/session-costs.py` remain Python and are copied into `<factory-dir>/bin/`).
- Editing `CHANGELOG.md` (reserved for release item R).
