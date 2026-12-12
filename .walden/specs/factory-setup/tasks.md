---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-12T00:05:35Z
last_modified: 2026-12-12T01:42:33Z
approved_fingerprint: sha256:eb6c205ee22d02f14d8c3af8aabfa2cfdfa26082c1c7aac1274256dfe8905af3
source_design_approved_at: 2026-12-11T23:10:57Z
source_design_fingerprint: sha256:361d45a2ef4642442beea9fd10660c2936fc81d60c9e0be0e9c15527d27a3214
---

# Implementation Plan

Conventions of every task below:

- **Starting point and dependencies.** `factory-setup` uses none of `factory-lock`'s additions (`C1` — confirmed in `design.md`), so implementation starts directly on branch `factory-setup` with no branch merges. Reuses `closing.SlugOf`, `view.MachineZone`, `git.TopLevel`, and `git.ShortHead` directly without modifying `internal/closing`, `internal/view`, `internal/round`, `internal/git/git.go`, `internal/git/close.go`, or `internal/cli/cli.go`.
- **Files.** New: `internal/git/setup.go`, `internal/git/setup_test.go`, `internal/setup/*.go`, `internal/setup/*_test.go`, `internal/cli/init.go`, and `internal/cli/init_test.go`. Updated: `internal/cli/commands.go`, `internal/cli/perm.go`, `internal/cli/help.go`, `internal/cli/help_test.go` (shared with K1, F, G, H; merge order `K1 -> F -> G -> H -> I`), and `install.sh` line 224 (adding `skill.go` to the uncommitted-changes check; carries round 0 nit 0.8). Never modify `scripts/factory-init.sh`, `scripts/factory-adopt.py`, `tests/init.test.sh`, `tests/adopt.test.sh`, `tests/product.test.sh`, `tests/install.test.sh`, `tests/lib.sh`, `skill.go`, existing `.walden/specs/*`, or `CHANGELOG.md` (`C5`; record the changelog line in the item's board under Implementation).
- **Test naming and non-vacuous proofs.** Each acceptance criterion has a dedicated Go test named `TestSetup_R<n>_AC<m>_<ShortName>` (in `internal/setup`) or `TestInit_R1_AC<m>_<ShortName>` (in `internal/cli`), run with `go test -count=1 -v -run '^Test..._R<n>_AC<m>_'` and matching `--- PASS: Test..._R<n>_AC<m>_` (trailing underscore separates `AC1_` from `AC10_`–`AC13_`). Expected values are hand-written literals (never computed by the code under test).
- **Synthetic skill compatibility.** Tests for `R2.AC5`, `R2.AC6`, `R4.AC1`, `R4.AC2`, `R4.AC3`, and `R7.AC11` use synthetic `<skill>` directories inside `t.TempDir()` whenever asserting presence or absence of retired scripts, so every proof passes both before and after stage-4 script removal.
- **Read-only, determinism, and timing.** Every test works in `t.TempDir()`, preserves `GOCACHE` before overriding `HOME` to a scratch directory (never touching the real user `$HOME` or real installations), restores any `chmod 000` permissions in `t.Cleanup`, makes zero network requests, and uses zero `time.Sleep` calls. Every `time.Second`, `time.Minute`, or `time.Hour` constant in new or modified `*_test.go` files carries `// clock-bound`. No task runs `tests/run.sh` or `go test ./...` (the whole suite runs once at integration).

- [x] 1. Add setup-specific git helpers (`internal/git/setup.go`) and core `internal/setup` foundations (skill resolution, byte/atomic helpers, retired-script catalog and scanner)
  - Requirements: `R1.AC5`, `R1.AC6`, `R4.AC1`, `NFR1`, `NFR2`, `NFR3`, `NFR4`, `C4`
  - Design: Architecture ("Package layout", "Core options and seams (`internal/setup/setup.go`)", "Skill folder resolution", "Byte-exact helpers and atomic writes", "Retired-script catalog and product scanner (`internal/setup/retired.go`)"), Options Considered (1, 2, 4)
  - Notes: Add `internal/git/setup.go` and `internal/git/setup_test.go` in `package git` without editing `git.go` or `close.go`: implement `InRepo(dir)`, `StatusPorcelainPaths(dir string, paths ...string)` (passing `--` before paths), and `MergeFile(own, base, src, labelOwn, labelBase, labelSrc string) (int, error)` (passing `--` before `own, base, src`, returning `(0..127, nil)` for clean/conflict merges and `(code, err)` for `< 0` or `>= 128`). Create `internal/setup/setup.go` with `Mode`, `ErrUpdateIssues`, `Options` (seams `Executable`, `Now`, `Zone`, `Home`, `MergeFile`, `BeforeWrite`), `ResolveSkill`, `ValidPrefix`, `ValidRoundName`, `isBinary`, `hasConflictMarker`, `gitBlobHash` (`crypto/sha1`, matching `git hash-object --no-filters`), `atomicWriteFile`, `copyExecutable` (`filepath.EvalSymlinks`, same-dir temp file, `0o755`, `os.Rename`), `resolveRealOrAncestor`, `isSameOrInside`, and `validateProductFactory`. Create `internal/setup/retired.go` with the 15-entry `RetiredCatalog` (7 stage-2 + 8 stage-3) storing `Stem` and `Ext` separately so zero non-test `.go` files under `internal/` or `cmd/` (including comments) contain the literal guarded by `factory-wait/tasks.md:373` (`C4`), `ActiveRemovedScripts(skillDir)`, `SkillScriptNames(skillDir)`, `isSkillScript(rel, skillDir)` (matching the first path component after lowercased `bin/` against `SkillScriptNames`), and `ScanRemovedScripts(productDir, skillDir)` using the left-to-right byte scanner without consuming surrounding delimiters (advancing to the end of `<name>` so adjacent single-separator references such as `bin/status.py bin/close.py` and `bin/status.py,bin/close.py` are all captured). In `TestSetup_R4_AC1_RetiredCatalogActiveSubset`, test both a synthetic skill folder with the 8 stage-3 scripts present (7 active) and a synthetic skill folder lacking all 15 scripts (15 active).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetupGit_InRepo$", "./internal/git"]
      expect_output: "--- PASS: TestSetupGit_InRepo"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetupGit_StatusPorcelainPaths$", "./internal/git"]
      expect_output: "--- PASS: TestSetupGit_StatusPorcelainPaths"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetupGit_MergeFile$", "./internal/git"]
      expect_output: "--- PASS: TestSetupGit_MergeFile"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_ResolveSkill$", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_ResolveSkill"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R4_AC1_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R4_AC1_"
      covers: ["R4.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_ScanRemovedScripts$", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_ScanRemovedScripts"

- [x] 2. Implement round creation, placeholder substitution, `bin/` self-copy, `--update-scripts`, and telemetry defaults (`internal/setup/round.go`)
  - Requirements: `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `R2.AC5`, `R2.AC6`, `R2.AC7`, `NFR1`, `NFR2`, `NFR3`, `NFR4`, `C3`
  - Design: Architecture ("Round mode (`internal/setup/round.go`)", "Byte-exact helpers and atomic writes"), Verification Plan
  - Notes: Implement `runRound` (non-`--product` flow) in `internal/setup/round.go` and tests in `internal/setup/round_test.go`: create `board`, `roles`, `hooks`, `bin`, `state`, `wt`, `tools`, `tmp`; walk `<skill>/assets/factory` in lexical order with `putFile` (byte-exact `bytes.ReplaceAll` for `{{FACTORY}}`, `{{NAME}}`, `{{PREFIX}}` preserving ISO-8859-1 bytes and unrelated `{{.Id}}`, verbatim binary copy, `0o755`/`0o644` bit, atomic same-dir rename, non-overwrite on repeat runs); populate `bin/` tolerating missing `<skill>/scripts/` (`os.ErrNotExist`), checking entries with `os.Stat` (`IsRegular` so `__pycache__/` is skipped without failing), excluding `factory-*` and `factory`, and self-copying `Executable` into `bin/factory` via `copyExecutable` without `go` in `PATH`; print summary including inside-git-repo note and next steps naming `bin/factory worktree` and `bin/factory agents`. In `TestSetup_R2_AC4_SelfCopyNoGoAndRunningProcess`, build two tiny Go stand-in binaries in `t.TempDir()` (printing `"ready\n"` and waiting on stdin EOF — zero sleeps), invoke `setup.Run` with `go` stripped from `PATH` and symlinked `Executable`, start the child `bin/factory`, run `--update-scripts` with the second stand-in, close stdin, and assert the child exits 0 while disk `bin/factory` holds the updated bytes. In `TestSetup_R2_AC5_BinCopySkipsNonRegularAndFactoryDash`, use a synthetic skill dir containing `__pycache__/`, `factory-init.sh`, `factory`, and regular helper scripts. In `TestSetup_R2_AC7_TelemetryEnvDefaultAndEnable`, unset caller OTel env vars with `os.Unsetenv` (restored in `t.Cleanup`, not `t.Setenv(k, "")` because `round.Folder.TelemetrySetting` uses `os.LookupEnv`) and verify `round.Folder.TelemetryEnabled()` and `internal/telemetry.FormatStatus` (switched in stage-4 revision `telemetry-out`, task 8) before and after uncommenting `OTEL_EXPORTER_OTLP_ENDPOINT` with a loopback URL.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R2_AC1_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R2_AC1_"
      covers: ["R2.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R2_AC2_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R2_AC2_"
      covers: ["R2.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R2_AC3_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R2_AC3_"
      covers: ["R2.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R2_AC4_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R2_AC4_"
      covers: ["R2.AC4"]
      timeout: 5m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R2_AC5_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R2_AC5_"
      covers: ["R2.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R2_AC6_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R2_AC6_"
      covers: ["R2.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R2_AC7_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R2_AC7_"
      covers: ["R2.AC7"]

- [x] 3. Implement `--product` overlay, pre-flight guards, retired-script refusal, `state/origin`, and `.open-rounds`
  - Requirements: `R3.AC1`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R3.AC6`, `R3.AC7`, `R3.AC8`, `R3.AC9`, `R3.AC10`, `R3.AC11`, `R3.AC12`, `R3.AC13`, `R4.AC2`, `R4.AC3`, `NFR1`, `NFR2`, `NFR3`, `NFR4`, `C3`
  - Design: Architecture ("Round mode (`internal/setup/round.go`)", "Retired-script catalog and product scanner (`internal/setup/retired.go`)"), Verification Plan
  - Notes: Complete `--product` support in `internal/setup/round.go` (plus `.skeleton/.seen` helpers in `internal/setup/product.go`) and add `internal/setup/product_round_test.go` and `internal/setup/retired_test.go`. Run every pre-flight guard before creating `<factory-dir>` in unbypassable-first order: `validateProductFactory` (`R3.AC2`), `isSameOrInside(absDir, absProduct)` (`R3.AC10`), `shadows` via `isSkillScript` (`R3.AC3`, never bypassed by `--as-it-is`), `unresolved` conflict markers on template-backed files only (`R3.AC4`, never bypassed by `--as-it-is`), `ScanRemovedScripts` (`R4.AC2`–`R4.AC3`, never bypassed by `--as-it-is`), `older`/`stale` (`R3.AC5`–`R3.AC6`), `<absDir>/state/closed` (`R3.AC7`), `<product>/.open-rounds` (`R3.AC8`–`R3.AC9`), and `closing.SlugOf(name)` / non-empty `rounds/<slug>` when `state/origin` is absent (`R3.AC11`). Overlay `<product>/factory/` over `<skill>/assets/factory/` and copy product-own files leaving `<product>` git status clean (`R3.AC1`). Write `state/origin` atomically when absent (`R3.AC12`) using `git.TopLevel` (treating any error as `"not a repository"`), `git.ShortHead`, `filepath.EvalSymlinks(top) != filepath.EvalSymlinks(absProduct)` so symlinked parents never add a false parent-repo suffix, `git.StatusPorcelainPaths(absProduct, ".")`, and `Now().In(Zone)` (`TestSetup_R3_AC12_` must explicitly test a symlinked parent dir, non-git, empty git, clean commit, parent-repo subdir, dirty git, non-overwrite on repeat, and format compatibility with `closing` and `internal/telemetry.BaseCommit` in stage-4 revision `telemetry-out`, task 8). Atomically append `<realpath>\t<name>\tYYYY-MM-DD HH:MM` to `<product>/.open-rounds` without duplicating existing entries (`R3.AC13`). In `TestSetup_R4_AC2_` and `TestSetup_R4_AC3_`, test stage-2, stage-3, and stage-4 retired scripts (expanded to 32 entries in task 8) against controlled synthetic skill trees.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R3_AC1_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R3_AC1_"
      covers: ["R3.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R3_AC2_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R3_AC2_"
      covers: ["R3.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R3_AC3_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R3_AC3_"
      covers: ["R3.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R3_AC4_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R3_AC4_"
      covers: ["R3.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R3_AC5_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R3_AC5_"
      covers: ["R3.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R3_AC6_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R3_AC6_"
      covers: ["R3.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R3_AC7_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R3_AC7_"
      covers: ["R3.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R3_AC8_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R3_AC8_"
      covers: ["R3.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R3_AC9_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R3_AC9_"
      covers: ["R3.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R3_AC10_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R3_AC10_"
      covers: ["R3.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R3_AC11_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R3_AC11_"
      covers: ["R3.AC11"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R3_AC12_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R3_AC12_"
      covers: ["R3.AC12"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R3_AC13_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R3_AC13_"
      covers: ["R3.AC13"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R4_AC2_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R4_AC2_"
      covers: ["R4.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R4_AC3_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R4_AC3_"
      covers: ["R4.AC3"]

- [x] 4. Implement `--new-product` (without `--from`) and `--update-product` three-way merge (`internal/setup/product.go`)
  - Requirements: `R5.AC1`, `R5.AC2`, `R6.AC1`, `R6.AC2`, `R6.AC3`, `R6.AC4`, `R6.AC5`, `NFR1`, `NFR2`, `NFR3`
  - Design: Architecture ("Product modes (`internal/setup/product.go`)"), Options Considered (2), Failure Modes And Tradeoffs
  - Notes: Implement `runNewProduct` (fresh scaffold path; `--from` wired in Task 5) and `runUpdateProduct` in `internal/setup/product.go`, with tests in `internal/setup/product_test.go`. For `--new-product`: refuse existing symlink or non-directory at `<product>` (`os.Lstat`) and existing `<product>/factory` without modifying files (`R5.AC1`); create `factory/`, `.skeleton/`, and `rounds/` (ensure `ensureProductPages` also creates `<product>/rounds/` so both `--new-product` paths guarantee `rounds/`, carrying round 0 finding 0.7), copy `PLAN.md` and `team.tsv` to `factory/` and `.skeleton/`, copy `README.md` and `LESSONS.md` only when absent, ensure exact lines `local.env` and `.open-rounds` in `.gitignore` and `.skeleton/.seen merge=union` in `.gitattributes` (preserving existing content and adding a leading newline if missing), call `noteBases` to populate `.skeleton/.seen`, and print summary and next steps naming `factory init` (`R5.AC2`). For `--update-product`: validate `validateProductFactory`, `exec.LookPath("git")`, `git.InRepo`, and empty `git.StatusPorcelainPaths(absProduct, "factory", ".skeleton")` (`R6.AC1`); walk `<product>/factory/` in sorted relative path order handling product-own skip, `STILL IN CONFLICT:`, `seen for the first time`, `up to date with the skill`, and `OLDER SKILL for:` (`R6.AC2`); run `MergeFile` (`git.MergeFile` default) for clean merges updating `.skeleton/` and `.seen` (`R6.AC3`), conflict exit `1..127` updating `.skeleton/` and `.seen` and returning `ErrUpdateIssues` after printing the full summary (`R6.AC4`), and fatal exit `< 0` / `>= 128` or error (tested via `Options.MergeFile` seam) stopping immediately naming `factory/<rel>` (`R6.AC5`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R5_AC1_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R5_AC1_"
      covers: ["R5.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R5_AC2_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R5_AC2_"
      covers: ["R5.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R6_AC1_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R6_AC1_"
      covers: ["R6.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R6_AC2_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R6_AC2_"
      covers: ["R6.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R6_AC3_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R6_AC3_"
      covers: ["R6.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R6_AC4_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R6_AC4_"
      covers: ["R6.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R6_AC5_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R6_AC5_"
      covers: ["R6.AC5"]

- [x] 5. Implement the adoption engine (`internal/setup/adopt.go`) and wire `--new-product --from` and `--take [--update]`
  - Requirements: `R5.AC3`, `R5.AC4`, `R5.AC5`, `R7.AC1`, `R7.AC2`, `R7.AC3`, `R7.AC4`, `R7.AC5`, `R7.AC6`, `R7.AC7`, `R7.AC8`, `R7.AC9`, `R7.AC10`, `R7.AC11`, `NFR1`, `NFR2`, `NFR3`, `NFR4`
  - Design: Architecture ("Product modes (`internal/setup/product.go`)", "Adoption engine (`internal/setup/adopt.go`)"), Options Considered (3), Failure Modes And Tradeoffs
  - Notes: Implement `internal/setup/adopt.go`, wire `--new-product --from` and `runTake` in `internal/setup/product.go`, and add `internal/setup/adopt_test.go` plus `TestSetup_R5_AC3_`–`R5_AC5_` in `internal/setup/product_test.go`. For `--new-product --from`: validate `<from>` dir and refuse `isSameOrInside(absProduct, absFrom)` before creating `<product>` (`R5.AC3`), run transactional `adopt`, ensure `<product>/rounds/` exists alongside `ensureProductPages` and `noteBases` (carrying round 0 finding 0.7; `TestSetup_R5_AC4_` explicitly asserts `<product>/rounds/` exists and exercises `--new-product --from --take` on a non-existent `<product>` behind a symlinked parent), and remove newly created `<product>` on any failure (`R5.AC5`). For `runTake` (`ModeTake`): run `validateProductFactory(absProduct)` (refusing missing `factory/` and any unrelated symlink inside `factory/`), validate `<from>` dir, run transactional `adopt` (including `.skeleton/.seen` backup/rollback and zero writes when `--take` selects only unmodified templates per `R7.AC7`), and print `factory-init: <absProduct>`, the adoption report, and `Read what was taken, and commit it with the operator's OK.`. In `adopt.go`: enforce exact case-sensitive non-symlink regular text `PLAN.md` and `team.tsv` <= 2 MiB (`R7.AC1`); keep `<from>` strictly read-only (`R7.AC2`); parse `factory.env` with shell-like unquoting, infer prefix from `team.tsv` when `AGENT_PREFIX` is absent, and match longest-first `folders` with `<folder>-suffix`/`<folder>.ext` exclusion and `<folder>.` match (`R7.AC3`); run raw `[]byte` placeholder restoration preserving ISO-8859-1 bytes, binary verbatim copy, execute bit, `$HOME` -> `~` in `.md` (via `Options.Home`), `PLAN.md`/`factory.env`/`team.tsv` resets (`R7.AC4`); discover `ownFiles` across `hooks`, `checks`, `docs`, `skills`, `roles`, and direct `bin` skipping symlinks and `isSkillScript` (`R7.AC5`); pre-validate all explicit `--take` paths before any write using `!isSameOrInside(resolveRealOrAncestor(target), resolveRealOrAncestor(absProduct))` and scanning raw bytes for `-----BEGIN [A-Z ]*PRIVATE KEY-----` including 300 KB files (`R7.AC6`; skip only the `chmod 000` sub-assertion when `os.Geteuid() == 0`, restoring perms in `t.Cleanup`); handle unchanged template no-op (`R7.AC7`), `--take --update` (`R7.AC8`), `O_CREAT|O_EXCL|O_NOFOLLOW` writes + atomic replacements + `.skeleton/`/`.skeleton/.seen` sync (`R7.AC9`), `BeforeWrite` mid-write rollback restoring files, modes, `.skeleton/.seen`, and removing created dirs (`R7.AC10`), and the full structured report with LCS line diff `(+<added> -<removed>)`, `factory init --take` hint, and `changedScripts` excluding `factory` and `factory-*` (tested with a modified synthetic helper script such as `tool.sh` and a modified `bin/factory`, `R7.AC11`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R5_AC3_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R5_AC3_"
      covers: ["R5.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R5_AC4_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R5_AC4_"
      covers: ["R5.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R5_AC5_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R5_AC5_"
      covers: ["R5.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R7_AC1_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R7_AC1_"
      covers: ["R7.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R7_AC2_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R7_AC2_"
      covers: ["R7.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R7_AC3_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R7_AC3_"
      covers: ["R7.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R7_AC4_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R7_AC4_"
      covers: ["R7.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R7_AC5_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R7_AC5_"
      covers: ["R7.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R7_AC6_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R7_AC6_"
      covers: ["R7.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R7_AC7_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R7_AC7_"
      covers: ["R7.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R7_AC8_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R7_AC8_"
      covers: ["R7.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R7_AC9_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R7_AC9_"
      covers: ["R7.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R7_AC10_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R7_AC10_"
      covers: ["R7.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R7_AC11_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R7_AC11_"
      covers: ["R7.AC11"]

- [x] 6. Wire `factory init` into `internal/cli`, update `assistant` help, and verify CLI flags, modes, skill resolution, leading-dash paths, and caller access
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R1.AC4`, `R1.AC5`, `R1.AC6`, `R1.AC7`, `R1.AC8`, `C2`, `NFR1`, `NFR2`
  - Design: Architecture ("CLI contract (`internal/cli/init.go`)", "Shared files and merge order")
  - Notes: Add `internal/cli/init.go` (`initCommand` with `Run: runInit` directly, never calling `c.caller`, never reading `state/panes.tsv`, and never calling `c.Env.Herdr`) without editing `internal/cli/cli.go`. Register all 12 flags (`--name`, `--prefix`, `--from`, `--skill`, repeatable `list` flags `--product`, `--new-product`, `--update-product`, `--take`, and bool flags `--update-scripts`, `--as-it-is`, `--with-open-rounds`, `--update`), enforce the validation order of `R1.AC2`–`R1.AC4`, wire `c.Env.Exe`, `c.Env.Now`, `c.Env.Zone`, `c.Env.Stdout`, and `c.Env.Stderr` into `setup.Options`, map `errors.Is(err, setup.ErrUpdateIssues)` to `exitStatus(1)` and other errors to `Refuse("factory-init: %v", err)`. Register `initCommand` in `internal/cli/commands.go`, add `"init": {assistant}` in `internal/cli/perm.go`, add `{"init", "factory init ./my-round --name my-round --prefix r1"}` in `internal/cli/help.go`, and add `"init"` to `assistant` in `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` of `internal/cli/help_test.go`. Add `internal/cli/init_test.go` proving `R1.AC1` through `R1.AC8` through `cli.Main`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestInit_R1_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestInit_R1_AC1_"
      covers: ["R1.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestInit_R1_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestInit_R1_AC2_"
      covers: ["R1.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestInit_R1_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestInit_R1_AC3_"
      covers: ["R1.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestInit_R1_AC4_", "./internal/cli"]
      expect_output: "--- PASS: TestInit_R1_AC4_"
      covers: ["R1.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestInit_R1_AC5_", "./internal/cli"]
      expect_output: "--- PASS: TestInit_R1_AC5_"
      covers: ["R1.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestInit_R1_AC6_", "./internal/cli"]
      expect_output: "--- PASS: TestInit_R1_AC6_"
      covers: ["R1.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestInit_R1_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestInit_R1_AC7_"
      covers: ["R1.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^(TestInit_R1_AC8_|TestCommands_R11_AC4_HelpWithExamples$|TestCommands_R11_AC5_OnlyWhatTheRoleMayRun$)", "./internal/cli"]
      expect_output: "--- PASS: TestInit_R1_AC8_"
      covers: ["R1.AC8"]

- [x] 7. Update `install.sh` dirty-tree notice for `skill.go`, prove `install.sh` and installed-binary end-to-end flow without Go, and enforce static, timing, C4, and lint guards
  - Requirements: `R8.AC1`, `R8.AC2`, `R8.AC3`, `NFR1`, `NFR2`, `NFR3`, `NFR4`, `C1`, `C2`, `C3`, `C4`, `C5`, `C6`
  - Design: Architecture ("Package layout", "Shared files and merge order"), Verification Plan ("`install.sh` and installed-binary end-to-end", "Static & repository gates")
  - Notes: Update `install.sh` line 224 (carrying round 0 nit 0.8) to include `skill.go` alongside `${PARTS[@]} go.mod cmd internal` in the `git status --porcelain` uncommitted-changes notice; leave `tests/install.test.sh` and all other Bash tests, legacy scripts, `tests/lib.sh`, `skill.go`, and existing specs untouched (`C5`). Add `internal/setup/install_test.go` (preserving `GOCACHE` before setting scratch `HOME`, never touching the real `$HOME` or real installations). Both tests stage the current working tree into a fresh `git init` + `commit` scratch repository in `t.TempDir()` by copying `SKILL.md`, `assets`, `references`, `scripts`, `install.sh`, `go.mod`, `cmd`, `internal`, and root `*.go` while excluding any untracked `scripts/factory` (matching `tests/install.test.sh:269-277`), so tests validate the working tree before commit and fail if a working-tree edit breaks the fix: `TestSetup_R8_AC2_InstallNoticesDirtySkillGo` stages that scratch repo, edits `skill.go` in the scratch repo without committing so `Version()` would return a distinct sentinel version, runs `bash install.sh --no-claude` with scratch `HOME`, verifies the uncommitted-changes notice on stdout, and runs `<dest>/scripts/factory version` asserting it prints the committed version rather than the dirty edit; `TestSetup_R8_AC3_InstalledInitWithoutGo` stages that scratch repo, installs into scratch `HOME` with `bash install.sh --no-claude`, constructs a `PATH` without `go`, runs `<dest>/scripts/factory init <round-dir> --name r-e2e --prefix e2e`, and runs `<round-dir>/bin/factory status` with `HERDR_ENV` and OTel env vars (`OTEL_*`, `FACTORY_OTEL_CAPTURE`) unset expecting exit 0 and `e2e-orchestrator`. Enforce `tests/install.test.sh`, `gofmt`, `go vet`, stdlib-only dependencies (`go.mod` + `go list -deps ./cmd/factory`), `// clock-bound` and zero `time.Sleep`, the `factory-wait/tasks.md:373` literal-source guard (`C4`), no tracked compiled binary or `scripts/__pycache__` (`C6`), and `bash tests/lint.sh`.
  - Verification:
    - command: ["sh", "-c", "[ -f internal/setup/install_test.go ] || { echo 'missing internal/setup/install_test.go'; exit 1; }; bash tests/install.test.sh"]
      expect_output: ", 0 failed"
      covers: ["R8.AC1"]
      timeout: 5m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R8_AC2_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R8_AC2_"
      covers: ["R8.AC2"]
      timeout: 5m
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R8_AC3_", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R8_AC3_"
      covers: ["R8.AC3"]
      timeout: 5m
    - command: ["sh", "-c", "for p in internal/git/setup.go internal/setup internal/cli/init.go; do [ -e \"$p\" ] || { echo \"missing $p\"; exit 1; }; done; out=$(gofmt -l .) && [ -z \"$out\" ] && go vet ./... && echo 'setup gofmt and go vet: clean' || { printf '%s\\n' \"$out\"; exit 1; }"]
      expect_output: "setup gofmt and go vet: clean"
    - command: ["sh", "-c", "! grep -qE '^[[:space:]]*require([[:space:]]|$)' go.mod || { echo 'go.mod has require'; exit 1; }; cmd_deps=$(go list -deps ./cmd/factory) || exit 1; printf '%s\\n' \"$cmd_deps\" | grep -qx 'github.com/andrearaponi/walden-agentic-factory/internal/setup' || { echo 'cmd/factory does not depend on internal/setup'; exit 1; }; out=$(go list -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' ./internal/setup ./cmd/factory) || exit 1; bad=$(printf '%s\\n' \"$out\" | grep -v '^github.com/andrearaponi/walden-agentic-factory' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'setup: standard library only'"]
      expect_output: "setup: standard library only"
    - command: ["sh", "-c", "files='internal/git/setup_test.go internal/setup internal/cli/init_test.go internal/cli/help_test.go'; for f in $files; do [ -e \"$f\" ] || { echo \"missing $f\"; exit 1; }; done; sleeps=$(grep -rn 'time\\.Sleep' --include='*_test.go' $files); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; if [ -n \"$sleeps\" ]; then printf '%s\\n' \"$sleeps\"; exit 1; fi; hits=$(grep -rnE 'time\\.(Second|Minute|Hour)' --include='*_test.go' $files); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '// clock-bound' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; echo 'setup timing: clean'"]
      expect_output: "setup timing: clean"
    - command: ["sh", "-c", "for f in internal/setup/retired.go internal/cli/init.go; do [ -f \"$f\" ] || { echo \"missing $f\"; exit 1; }; done; hits=$(grep -rlE 'wait-state\\.json|wait\\.py' --include='*.go' internal cmd); rc=$?; [ \"$rc\" -le 1 ] || { echo 'grep failed'; exit 2; }; bad=$(printf '%s\\n' \"$hits\" | grep -v '_test\\.go$' | grep -v '^$'); if [ -n \"$bad\" ]; then printf '%s\\n' \"$bad\"; exit 1; fi; tracked=$(git ls-files) || exit 1; if printf '%s\\n' \"$tracked\" | grep -qxE 'factory|scripts/factory|bin/factory|cmd/factory/factory'; then echo 'a built binary is tracked'; exit 1; fi; if printf '%s\\n' \"$tracked\" | grep -qE '^scripts/.*(__pycache__|\\.pyc$)'; then echo 'python cache tracked in scripts/'; exit 1; fi; echo 'setup C4 and hygiene: clean'"]
      expect_output: "setup C4 and hygiene: clean"
    - command: ["sh", "-c", "for p in internal/git/setup.go internal/setup internal/cli/init.go internal/setup/install_test.go; do [ -e \"$p\" ] || { echo \"missing $p\"; exit 1; }; done; bash tests/lint.sh"]
      expect_output: ", 0 failed"

- [x] 8. Expand `RetiredCatalog` to 32 scripts, adapt `install.sh` and tests for zero tracked files in `scripts/`, and switch setup telemetry tests to `internal/telemetry` (revision `telemetry-out`)
  - Requirements: `R2.AC5`, `R2.AC6`, `R2.AC7`, `R3.AC1`, `R3.AC3`, `R3.AC12`, `R4.AC1`, `R4.AC2`, `R4.AC3`, `R7.AC5`, `R7.AC6`, `R7.AC8`, `R7.AC11`, `R8.AC1`, `R8.AC2`, `R8.AC3`, `C3`, `C4`
  - Design: Architecture (revision `telemetry-out`, "Retired-script catalog and product scanner"), Verification Plan, Testability Matrix (`R2.AC6`, `R2.AC7`, `R3.AC3`, `R3.AC12`, `R4.AC1`, `R4.AC2`, `R8.AC1`–`R8.AC3`)
  - Notes: (1) In `internal/setup/retired.go`, add all 17 stage-4 `RetiredScript` entries (storing `Stem` and `Ext` separately so `C4` stays clean): `telemetry.py` -> `"bin/factory telemetry"`, `session-costs.py` -> `"bin/factory costs"`, and the 15 `telemetry_*.py` modules -> `"removed (telemetry runs inside bin/factory telemetry)"` (32 entries total). (2) In `install.sh`, split `PARTS` into required `CORE_PARTS=(SKILL.md assets references)` plus optional `scripts` when `git -C "$ROOT" cat-file -e HEAD:scripts` succeeds; refuse with exit 1 (`install: the commit you are on has neither scripts nor cmd/factory`) when both `HEAD:scripts` and `HEAD:cmd/factory` are absent; archive `ARCHIVE_PARTS` (`CORE_PARTS` plus `scripts` when present); run `mkdir -p "$work/new/scripts"` before building `./cmd/factory` into `$work/new/scripts/factory` when `command_source=yes`; keep `SKILL.md assets references scripts go.mod skill.go cmd internal` in the uncommitted-changes notice. (3) In `tests/install.test.sh` (carrying round 0 finding 0.6), synthesize an executable placeholder `scripts/placeholder.sh` in the legacy pre-Go clone fixture when `$SKILL/scripts` is absent, copy `$SKILL/scripts` only when `[ -d "$SKILL/scripts" ]` in Go-commit fixtures, update `committed()` to archive `scripts` only when `HEAD:scripts` exists (creating empty `$SCRATCH/committed/scripts` when diffing `$DEST` after moving out `scripts/factory`), and in `clone-go` around lines 262–265 first assert the neither-`scripts`-nor-`cmd/factory` refusal (exit 1, existing copy untouched) right after `git rm -r cmd go.mod`, then commit a placeholder executable `scripts/example.sh` before checking that a pre-Go commit installs without `go` (exit 0, `$DEST/scripts/factory` gone). (4) In `internal/setup/install_test.go:102` (`stageWorkingTreeRepo`), guard `copyTreeForInstallTest` on `scripts` with `if _, err := os.Stat(filepath.Join(srcRoot, "scripts")); err == nil`. (5) In `internal/setup/round_test.go`, delete `TestSetup_OtelDocs_R2_AllTelemetryModules` (lines 481–538, superseded by item D), update `TestSetup_R2_AC5_` and `TestSetup_R2_AC6_` to verify `bin/factory` plus synthetic helper scripts in `<skill>/scripts/`, and update `TestSetup_R2_AC7_` to verify via `round.Folder.TelemetryEnabled()` and `internal/telemetry.FormatStatus`. (6) In `internal/setup/product_round_test.go`, `adopt_test.go`, `retired_test.go`, and `setup_test.go`, replace literal removed `bin/` telemetry paths with synthetic `tool.sh`/`Bin/factory` or dynamically joined `Stem`+`Ext`, update `TestSetup_R3_AC12_` to check `internal/telemetry.BaseCommit(r3)`, and add `TestSetup_R4_AC1_Stage4RetiredCatalog` proving 7 stage-2, 15 stage-2+3, and all 32 stage-2+3+4 entries plus `R4.AC2` refusal on stage-4 scripts. (7) Preserve `// clock-bound` on all duration literals; note item E deletes all 17 Python scripts and their 7 test files once C, D, and V integrate.
  - Verification:
    - command: ["sh", "-c", "if grep -rnE 'python3|telemetry_config|TestSetup_OtelDocs' internal/setup; then exit 1; fi; if grep -rnEi 'bin/(telemetry|session-costs)[._]' internal/setup; then exit 1; fi; grep -q 'neither scripts nor cmd/factory' install.sh || exit 1; grep -q 'mkdir -p \"\\$work/new/scripts\"' install.sh || exit 1; grep -q 'os\\.Stat.*scripts' internal/setup/install_test.go || exit 1; hits=$(grep -rlE 'wait-state\\.json|wait\\.py' --include='*.go' internal cmd); rc=$?; [ \"$rc\" -le 1 ] || exit 2; bad=$(printf '%s\\n' \"$hits\" | grep -v '_test\\.go$' | grep -v '^$'); [ -z \"$bad\" ] || { printf '%s\\n' \"$bad\"; exit 1; }; echo 'factory-setup telemetry-out static guards: clean'"]
      expect_output: "factory-setup telemetry-out static guards: clean"
      covers: ["R4.AC1", "R8.AC1", "R8.AC2", "C3", "C4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R4_AC1_Stage4RetiredCatalog$", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R4_AC1_Stage4RetiredCatalog"
      covers: ["R4.AC1", "R4.AC2", "R4.AC3"]
    - command: ["sh", "-c", "! grep -qE 'python3|TestSetup_OtelDocs' internal/setup/*_test.go || exit 1; go test -count=1 -v -run '^(TestSetup_R2_AC[567]_|TestSetup_R3_AC1_|TestSetup_R3_AC3_|TestSetup_R3_AC12_|TestSetup_R4_AC[123]_|TestSetup_R7_AC[568]_|TestSetup_R7_AC11_|TestSetup_R8_AC[23]_)' ./internal/setup && out=$(gofmt -l internal/setup) && [ -z \"$out\" ] && go vet ./internal/setup && echo 'factory-setup Go telemetry-out proofs: pass'"]
      expect_output: "factory-setup Go telemetry-out proofs: pass"
      covers: ["R2.AC5", "R2.AC6", "R2.AC7", "R3.AC1", "R3.AC3", "R3.AC12", "R4.AC1", "R4.AC2", "R4.AC3", "R7.AC5", "R7.AC6", "R7.AC8", "R7.AC11", "R8.AC2", "R8.AC3", "C3"]
      timeout: 5m
    - command: ["sh", "-c", "grep -q 'neither scripts nor cmd/factory' install.sh || { echo 'install.sh not updated for optional scripts/'; exit 1; }; bash tests/install.test.sh"]
      expect_output: ", 0 failed"
      covers: ["R8.AC1"]
      timeout: 5m

- [x] 9. Remove the 17 Python scripts and 7 test files, update remaining callers/lint/tests, and enforce the stage-4 retirement gate (revision `telemetry-out`)
  - Requirements: `R4.AC1`, `R4.AC2`, `R8.AC1`, `R8.AC3`, `C4`
  - Design: Architecture (revision `telemetry-out`, "Retired-script catalog and product scanner"), Verification Plan
  - Notes: Executed once D (`otel-docs-and-integration-tests`, and V if in the round) are integrated and merged into `telemetry-out`. (1) Remove all 17 tracked Python files under `scripts/` (`telemetry.py`, `session-costs.py`, and the 15 `telemetry_*.py` modules) and all 7 legacy telemetry test files under `tests/` (`telemetry.test.sh`, `sessions.test.sh`, `lifecycle.test.sh`, `hooks.test.sh`, `session-costs.test.sh`, `telemetry-round.test.sh`, `mock-collector.py`) so `git ls-files scripts` is empty. (2) Update remaining callers, docs, lint, and tests outside D's scope (never editing `CHANGELOG.md`): `assets/factory/factory.env` (telemetry comment naming `bin/factory telemetry`), `assets/factory/PLAN.md` (naming `bin/factory costs` and `bin/factory telemetry`), `SKILL.md` (preflight line without runtime `python3`; Scripts table dropping removed Python rows and documenting `costs` and `telemetry` on `bin/factory`; step 7 naming `bin/factory costs`), `CONTRIBUTING.md` (version constant moved to embedded `SKILL.md` via `skill.go`), `README.md` (`bin/factory costs` in place of the removed session-costs script, plus any remaining pre-D lines), `references/agent-clis.md` (`bin/factory costs` and `internal/telemetry/sessions` in place of the removed session-costs script), `references/lessons.md` (line 341 updated to `bin/factory costs`, matching items 20 and 22, so `tests/lint.sh`'s `bin/` document check passes cleanly), `tests/lint.sh` (tolerating empty/missing `scripts/` for `find`, Python syntax check, `bin/` script check, and `R4.AC5`'s `os.listdir("scripts")` guarded with `if os.path.isdir("scripts") else []`, and splitting any literal `"bin/" "telemetry.py"` in D's `R3.AC9`/`R3.AC13` checks), `tests/lint.test.sh` (creating `mkdir -p "$TREE/scripts"` in `copy()` before copying `"$FACTORY_BIN"`, guarding `$SKILL/scripts` copy when absent, synthesizing/removing the line 40 broken-Python check, and splitting `"bin/""telemetry.py"` in `R4.AC5` while preserving the exact emitted stdout line asserted by D), `tests/formats.test.sh` (dropping the superseded R5 telemetry/mock-collector section owned by D), `tests/servers.test.sh` (dropping the removed mock-collector check while keeping `bin/factory view`), and any remaining doc/role hits after D/V merge (preserving role line limits). (3) Add `TestSetup_R4_AC1_LiveRepoAll32Removed` in `internal/setup/retired_test.go` asserting `ActiveRemovedScripts(repoRoot(t))` returns all 32 entries against the live repository tree. (4) Enforce the PLAN.md row 9 preflight gate: zero tracked lines match `bin/(telemetry|session-costs|telemetry_[a-z_]+).py` outside the explicit intentional files listed on item E's board (`CHANGELOG.md`, frozen `internal/lock/testdata/with-lock-0.5.0.sh`, H's pre-E boundary files `.walden/specs/script-event-hooks/` and `internal/cli/hooks_telemetry_test.go`, and D's `.walden/specs/otel-docs-and-integration-tests/`).
  - Verification:
    - command: ["sh", "-c", "tracked=$(git ls-files scripts) || exit 2; [ -z \"$tracked\" ] || { printf 'scripts still tracked:\\n%s\\n' \"$tracked\"; exit 1; }; for f in telemetry.test.sh sessions.test.sh lifecycle.test.sh hooks.test.sh session-costs.test.sh telemetry-round.test.sh mock-collector.py; do [ ! -e \"tests/$f\" ] || { echo \"still exists: tests/$f\"; exit 1; }; done; echo 'all 17 scripts and 7 test files removed'"]
      expect_output: "all 17 scripts and 7 test files removed"
      covers: ["R4.AC1", "R8.AC1", "R8.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestSetup_R4_AC1_LiveRepoAll32Removed$", "./internal/setup"]
      expect_output: "--- PASS: TestSetup_R4_AC1_LiveRepoAll32Removed"
      covers: ["R4.AC1", "R4.AC2"]
    - command: ["sh", "-c", "[ -z \"$(git ls-files scripts)\" ] || { echo 'scripts still tracked'; exit 1; }; bash tests/lint.sh && bash tests/servers.test.sh && bash tests/formats.test.sh && echo 'lint, servers, and formats: 0 failed'"]
      expect_output: "lint, servers, and formats: 0 failed"
      covers: ["R8.AC1", "R8.AC3", "C4"]
      timeout: 5m
    - command: ["sh", "-c", "[ -z \"$(git ls-files scripts)\" ] || { echo 'scripts still tracked'; exit 1; }; bash tests/lint.test.sh"]
      expect_output: ", 0 failed"
      covers: ["R8.AC1", "C4"]
      timeout: 5m
    - command: ["sh", "-c", "[ -z \"$(git ls-files scripts)\" ] || { echo 'scripts still tracked'; exit 1; }; hits=$(git grep -nE '(^|[^A-Za-z0-9_.-])bin/(telemetry|session-costs|telemetry_[a-z_]+)[.]py([^A-Za-z0-9_.-]|$)'); rc=$?; [ \"$rc\" -le 1 ] || exit 2; bad=$(printf '%s\\n' \"$hits\" | grep -vE '^((CHANGELOG\\.md|internal/lock/testdata/with-lock-0\\.5\\.0\\.sh|internal/cli/hooks_telemetry_test\\.go):|\\.walden/specs/(script-event-hooks|otel-docs-and-integration-tests)/)' | grep -v '^$'); [ -z \"$bad\" ] || { printf 'unexpected removed-script references:\\n%s\\n' \"$bad\"; exit 1; }; echo 'stage-4 retirement gate: clean'"]
      expect_output: "stage-4 retirement gate: clean"
      covers: ["R4.AC1", "R4.AC2", "C4"]
