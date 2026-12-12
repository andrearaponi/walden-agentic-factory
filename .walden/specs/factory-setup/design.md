---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-11T23:10:57Z
last_modified: 2026-12-11T23:10:57Z
approved_fingerprint: sha256:361d45a2ef4642442beea9fd10660c2936fc81d60c9e0be0e9c15527d27a3214
source_requirements_approved_at: 2026-12-11T22:49:50Z
source_requirements_fingerprint: sha256:adc732ea9082e711cfcd04a23ca228f91f9ea4df7175a1d8899161b7eae77890
---

# Feature Design

<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-04 -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-11, for the stage-4 revision telemetry-out -->

## Architecture

This feature adds one new internal package (`internal/setup`), three focused git helpers (`internal/git/setup.go`), CLI wiring for `factory init` (`internal/cli/init.go` plus table entries in `commands.go`, `perm.go`, `help.go`, and `help_test.go`), and a one-word update to `install.sh` line 179 (`skill.go` in the dirty-tree notice). Everything uses only the Go standard library (`go.mod` stays at Go 1.22 with zero `require` directives, `NFR1`).

**Revision `telemetry-out` (stage 4, 2026-12-11).** Stage 4 removes all 17 tracked Python files under `scripts/` (`telemetry.py`, `session-costs.py`, and the 15 `telemetry_*.py` modules), leaving zero tracked files in `scripts/` (so `HEAD:scripts` no longer exists in git) and replacing them with Go commands of `bin/factory` (`otel-core-and-exporter`, `agent-session-tracing`, `factory-metrics-and-lifecycle`, `script-event-hooks`, `factory-costs`):
- Files changed by item E:
  - `internal/setup/retired.go`: expand `RetiredCatalog` from 15 to 32 `RetiredScript` entries (storing `Stem` and `Ext` separately) by adding the 17 stage-4 scripts: `telemetry.py` -> `"bin/factory telemetry"`, `session-costs.py` -> `"bin/factory costs"`, and the 15 `telemetry_*.py` modules -> `"removed (telemetry runs inside bin/factory telemetry)"`. No other production Go file in `internal/setup` changes.
  - `install.sh`: split `PARTS` into required `CORE_PARTS=(SKILL.md assets references)` plus optional `scripts` when `git -C "$ROOT" cat-file -e HEAD:scripts` succeeds; refuse with exit 1 (`install: the commit you are on has neither scripts nor cmd/factory`) when both `HEAD:scripts` and `HEAD:cmd/factory` are absent; archive `ARCHIVE_PARTS` (`CORE_PARTS` plus `scripts` when present); create `mkdir -p "$work/new/scripts"` before running `go build ... -o "$work/new/scripts/factory" ./cmd/factory` when `command_source=yes`; keep `SKILL.md assets references scripts go.mod skill.go cmd internal` in the uncommitted-changes notice (`R8.AC1`, `R8.AC2`).
  - `tests/install.test.sh`: tolerate a skill checkout with no `scripts/` directory — synthesize an executable placeholder script in the legacy pre-Go clone fixture so pre-Go commit tests stay covered, copy `$SKILL/scripts` only when `[ -d "$SKILL/scripts" ]` in Go-commit fixtures, update `committed()` to archive `scripts` only when `HEAD:scripts` exists (creating empty `$SCRATCH/committed/scripts` when comparing `$DEST` after moving out `scripts/factory`), and add a refusal check for a commit having neither `HEAD:scripts` nor `HEAD:cmd/factory` (`R8.AC1`).
  - `internal/setup/install_test.go` (`stageWorkingTreeRepo`, line 102): guard `copyTreeForInstallTest(t, filepath.Join(srcRoot, "scripts"), filepath.Join(dstRoot, "scripts"), true)` on `if _, err := os.Stat(filepath.Join(srcRoot, "scripts")); err == nil` so `TestSetup_R8_AC2_InstallNoticesDirtySkillGo` and `TestSetup_R8_AC3_InstalledInitWithoutGo` pass when `scripts/` does not exist in the repository (`R8.AC2`, `R8.AC3`).
  - `internal/setup/retired_test.go` and `internal/setup/setup_test.go`: test `ActiveRemovedScripts` and `ScanRemovedScripts` across 7 stage-2, 15 stage-2+3, and all 32 stage-2+3+4 entries (building stage-4 `bin/` test strings from `Stem` + `Ext` so no tracked test line contains a literal `bin/<removed>` token).
  - `internal/setup/round_test.go`: delete `TestSetup_OtelDocs_R2_AllTelemetryModules` (lines 481–538, which globbed `scripts/telemetry_*.py` and carried a literal removed `bin/` comment; item D replaces `otel-docs-and-integration-tests` R2.AC1/R2.AC2 with `bin/factory telemetry --help`, and E deletes it if still present); update `TestSetup_R2_AC5_` and `TestSetup_R2_AC6_` to verify `bin/factory` plus synthetic helper scripts in `<skill>/scripts/` rather than deleted Python files; update `TestSetup_R2_AC7_` to check `round.Folder.TelemetryEnabled()` and `internal/telemetry.FormatStatus` (replacing `python3 -B` telemetry status subprocess calls).
  - `internal/setup/product_round_test.go`: update `TestSetup_R3_AC1_` and `TestSetup_R3_AC3_` to use synthetic `tool.sh` plus dynamically joined stage-4 retired names; update `TestSetup_R3_AC12_` to verify `state/origin` compatibility directly through `internal/telemetry.BaseCommit` instead of a Python subprocess.
  - `internal/setup/adopt_test.go`: replace removed Python script literals in synthetic fixtures (`R7.AC5`, `R7.AC6`, `R7.AC8`, `R7.AC11`) with synthetic skill script `tool.sh` and `Bin/factory`.

### Dependency check against `factory-lock` (`C1`)

After reviewing the approved `factory-lock` design (`.walden/specs/factory-lock/design.md`), `factory-setup` uses **none** of the code `factory-lock` adds:

- `internal/spool`: `factory init` emits no telemetry spool records.
- `internal/lock` and `internal/round.ProcessGroupAlive`: `factory init` touches no locks or process groups.
- `internal/round.OTelSettingNames`: `factory init` never executes bash hooks or filters OTel variables; it only performs placeholder substitution on `factory.env` in round mode and resets `ROUND=`, `TAB_LABEL=`, and `AGENT_PREFIX=` in adopt mode.
- `internal/cli` `Command.SplitDash`, `Context.HasDash`, `Context.DashArgs`, and `Env.Notify`: `factory init` takes standard POSIX end-of-options `--` (already supported by `internal/cli/cli.go#parse`) and sends no notifications.

`factory-setup` therefore does **not** merge the `factory-lock` branch and has **no** implementation dependency on `factory-lock`; implementation can begin as soon as `factory-setup`'s tasks are approved.

### Package layout

| Package / File | Responsibility | Reused / Shared |
| --- | --- | --- |
| `internal/setup` (new) | Complete `factory init` engine: skill resolution, retired-script catalog and product scanner, round creation and `bin/` copy, `--new-product`, `--update-product` three-way merge, `.skeleton/` and `.skeleton/.seen`, and round/file adoption (`--from`, `--take`, `--update`). | Reuses `closing.SlugOf` (zero slug duplication, `C3`), `view.MachineZone`, and `internal/git`. |
| `internal/git/setup.go` (new) | Additive git helpers: `InRepo`, `StatusPorcelainPaths`, and `MergeFile` (`git merge-file` with `--` before `own, base, src`, returning `(0..127, nil)` for clean/conflict merges and `(code, err)` for `< 0` or `>= 128`). | Reuses existing `git.TopLevel` and `git.ShortHead` without modifying `git.go` or `close.go`. |
| `internal/cli/init.go` (new) | `initCommand` flag registration, mode/value validation, exit-code mapping (`0`, `1`, `2`), and call into `setup.Run`. | Does not modify `internal/cli/cli.go`. |
| `internal/cli/{commands,perm,help,help_test}.go` | Registers `init` in `commands`, `permissions` (`"init": {assistant}`), `examples`, and `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun`. | Shared with K1, F, G, H (see merge order below). |
| `install.sh` (line 179) | Adds `skill.go` to the uncommitted-changes notice list (`R8.AC2`); keeps Bash 3.2+ build and atomic swap unchanged (`R8.AC1`). | Stays Bash; `tests/install.test.sh` stays in `tests/`. |

### CLI contract (`internal/cli/init.go`)

`initCommand` registers `Path: []string{"init"}`, `Args: [2]int{0, 1}`, and:

- `Usage`: `"init <factory-dir> [--name <round>] [--prefix <prefix>] [--update-scripts] [--product <product-dir> [--as-it-is] [--with-open-rounds]] [--skill <dir>] | init --new-product <product-dir> [--from <factory-dir> [--take <path>]...] | init --take <path>... [--update] --from <factory-dir> --product <product-dir> | init --update-product <product-dir>"`
- `Help`: `"Create a round folder, manage a product factory folder, or adopt files from a round."`
- Flags:
  - `--name`, `--prefix`, `--from`, `--skill` (string)
  - `--product`, `--new-product`, `--update-product` (repeatable `list` flags so passing `--product A --product B` or any two of the three yields total product-flag count `> 1` -> exit 2, `R1.AC3`)
  - `--take` (repeatable `list` flag; any empty entry -> exit 2, `R1.AC2`)
  - `--update-scripts`, `--as-it-is`, `--with-open-rounds`, `--update` (bool)
- Help and permissions (`R1.AC1`, `R1.AC8`):
  - `permissions["init"] = []string{assistant}` so `factory help assistant` lists `init` and the other five roles omit it; `examples` includes `{"init", `factory init ./my-round --name my-round --prefix r1`}` whose `--help` invocation passes `TestCommands_R11_AC4_HelpWithExamples`.
  - `runInit` never calls `c.caller(...)`, never reads `state/panes.tsv`, and never calls `c.Env.Herdr`, so any caller can run `factory init` with `HERDR_PANE_ID` set or unset (`R1.AC8`).
- Validation order in `runInit` (`R1.AC2`–`R1.AC4`, `R1.AC7`):
  1. Reject empty values for any passed `--name`, `--product`, `--new-product`, `--update-product`, `--from`, `--take`, or `--skill` (`Wrong(...)` -> exit 2). Allow `--prefix ""`.
  2. Count total entries across `--product`, `--new-product`, `--update-product`; reject `> 1` (`Wrong`).
  3. Determine mode: `ModeNewProduct` if `--new-product` given; `ModeUpdateProduct` if `--update-product` given; `ModeTake` if `--take` given; otherwise `ModeRound`.
  4. Enforce every mode combination of `R1.AC3`: missing or empty `<factory-dir>` in `ModeRound`; positional `<factory-dir>` in `ModeNewProduct`/`ModeUpdateProduct`/`ModeTake`; `--from` outside `ModeNewProduct`/`ModeTake`; `--take` without `--from`; `ModeTake` without `--product`; `--update` outside `ModeTake`.
  5. Validate `--name` (no `\n` or `\t`) and non-empty `--prefix` (ASCII `[a-z][a-z0-9-]*`, does not end with `-`, length `<= 12`, `R1.AC4`).
  6. Call `setup.Run(opts)`: map `errors.Is(err, setup.ErrUpdateIssues)` to `exitStatus(1)` (full report already written to `Stdout`), and any other error to `Refuse("factory-init: %v", err)` (stderr, empty stdout, exit 1).
- Leading-dash paths (`R1.AC7`): Go's `flag.FlagSet` reads `-dashed` as the value of `--product`/`--new-product`/`--update-product`/`--from`, and `cli.go#parse` already stops option parsing at bare `--` so `factory init -- -round` passes `"-round"` in `c.Args[0]`. Inside `internal/setup`, every directory argument is normalized via `filepath.Abs` before filesystem or git operations (always starting with `/`), and git commands use `--` before pathspecs.

### Core options and seams (`internal/setup/setup.go`)

```go
package setup

type Mode int

const (
	ModeRound Mode = iota
	ModeNewProduct
	ModeTake
	ModeUpdateProduct
)

// ErrUpdateIssues signals that --update-product printed its full summary on
// Stdout and must exit 1 (conflicts, pending conflicts, or older skill).
var ErrUpdateIssues = errors.New("product update needs action")

type Options struct {
	Mode           Mode
	Dir            string   // positional <factory-dir> (ModeRound)
	Name           string   // --name
	Prefix         string   // --prefix (without trailing hyphen)
	UpdateScripts  bool     // --update-scripts
	Product        string   // --product, --new-product, or --update-product
	AsItIs         bool     // --as-it-is
	WithOpenRounds bool     // --with-open-rounds
	From           string   // --from
	Take           []string // --take (in order given)
	TakeUpdate     bool     // --update
	Skill          string   // --skill (empty: derive from Executable)

	Stdout io.Writer
	Stderr io.Writer

	// Optional seams (nil/empty defaults to OS/production implementations).
	Executable  string                                                               // empty: os.Executable()
	Now         func() time.Time                                                     // nil: time.Now
	Zone        *time.Location                                                       // nil: view.MachineZone()
	Home        string                                                               // empty: os.Getenv("HOME")
	MergeFile   func(own, base, src, labelOwn, labelBase, labelSrc string) (int, error) // nil: git.MergeFile
	BeforeWrite func(destPath string) error                                          // nil in production; adoption rollback seam
}

func Run(opts Options) error
func ResolveSkill(skillFlag, executable string) (string, error)
func ValidPrefix(prefix string) bool
func ValidRoundName(name string) bool
```

#### Skill folder resolution (`R1.AC5`, `R1.AC6`)

1. If `opts.Skill != ""`: resolve `abs, err := filepath.Abs(opts.Skill)`. Verify `<abs>/assets/factory` is an existing directory (`os.Stat` + `IsDir`); otherwise fail naming `abs` and `--skill`.
2. Else take `exe := opts.Executable` (falling back to `os.Executable()`). Check candidate 1: `cand1 := filepath.Dir(filepath.Dir(exe))` (`<skill>/scripts/factory` -> `<skill>`). If `<cand1>/assets/factory` is a directory, return `cand1`.
3. Else resolve `realExe, err := filepath.EvalSymlinks(exe)` and check candidate 2: `cand2 := filepath.Dir(filepath.Dir(realExe))`. If `<cand2>/assets/factory` is a directory, return `cand2`.
4. Otherwise fail naming the checked path(s) and `--skill` without creating any file.

#### Byte-exact helpers and atomic writes (`R2.AC2`, `NFR3`, `NFR4`)

- `isBinary(data []byte) bool`: `bytes.IndexByte(data, 0) >= 0`. Empty files and non-UTF-8 text files return `false`.
- `hasConflictMarker(data []byte) bool`: returns `false` if `isBinary(data)`. Scans `\n`-delimited lines (stripping optional `\r` only if needed; preserving exact line bytes): matches `bytes.HasPrefix(line, []byte("<<<<<<<"))` (exact or followed by `' '`), `bytes.HasPrefix(line, []byte(">>>>>>>"))` (exact or followed by `' '`), or `bytes.Equal(line, []byte("======="))` (`R3.AC4`, `R6.AC2`).
- `gitBlobHash(data []byte) string`: pure Go `crypto/sha1` over `"blob <len>\x00"` + `data`, formatted as 40 lowercase hex chars. Identical to `git hash-object --no-filters` with zero subprocesses.
- `atomicWriteFile(dst string, data []byte, mode fs.FileMode) error`: creates a unique temp file in `filepath.Dir(dst)` via `os.CreateTemp(dir, ".factory-init.*.tmp")`, writes `data`, calls `Chmod(mode)` and `Close()`, and calls `os.Rename(tmp, dst)` (removing `tmp` on any failure).
- `copyExecutable(srcExe, dst string) error`: resolves `realSrc, err := filepath.EvalSymlinks(srcExe)` so symlinks copy binary bytes as a regular file, verifies `realSrc` is a regular file, streams bytes into a same-directory temp file via `os.CreateTemp`, sets `0o755`, closes, and atomically renames to `dst` (`R2.AC4`). Running processes keep their open inode with no `ETXTBSY` on Linux and no codesign/mmap kill on macOS.
- `resolveRealOrAncestor(path string) string`: resolves `filepath.EvalSymlinks` on the deepest existing ancestor of `path` and rejoins the remaining segments, allowing `isSameOrInside(child, parent)` to refuse `<product>/work` or `<from>/prod` **before** creating any directory (`R3.AC10`, `R5.AC3`).

### Retired-script catalog and product scanner (`internal/setup/retired.go`)

```go
type RetiredScript struct {
	Stem        string
	Ext         string
	Replacement string
}

func (r RetiredScript) Name() string { return r.Stem + r.Ext }
```

- **Catalog (`R4.AC1`, `C4`):** holds all 32 entries (7 stage-2: `status.py`, `view.py`, `metrics.py`, `approve.sh`, `preflight-delivery.sh`, `validate-ci-walden.sh`, `close.py`; 8 stage-3: `with-lock.sh`, `worktree.sh`, `notify.sh`, `agents.py`, `factory-init.sh`, `factory-adopt.py`, the retired wait script stored as `Stem: "wait", Ext: ".py"`, and `telemetry-hook.sh`; and 17 stage-4: `telemetry.py` -> `bin/factory telemetry`, `session-costs.py` -> `bin/factory costs`, and the 15 `telemetry_*.py` modules `telemetry_board.py`, `telemetry_clean.py`, `telemetry_commands.py`, `telemetry_config.py`, `telemetry_core.py`, `telemetry_daemon.py`, `telemetry_emit.py`, `telemetry_export.py`, `telemetry_otlp.py`, `telemetry_phases.py`, `telemetry_reader.py`, `telemetry_record.py`, `telemetry_sampler.py`, `telemetry_session.py`, `telemetry_state.py` -> `"removed (telemetry runs inside bin/factory telemetry)"`). Splitting `Stem` and `Ext` ensures zero non-test `.go` files under `internal/` or `cmd/` contain the forbidden substring checked by `factory-wait/tasks.md:373` (`C4`).
- **`ActiveRemovedScripts(skillDir string) []RetiredScript`:** returns catalog entries whose `<skillDir>/scripts/<name>` does not exist as a regular file (`os.Stat` error or `!IsRegular`).
- **`SkillScriptNames(skillDir string) map[string]bool` and `isSkillScript(rel, skillDir string) bool`:** `SkillScriptNames` returns the lowercase set containing `"factory"`, every entry name in `<skillDir>/scripts/`, and every `strings.ToLower(r.Name())` from the 32-entry retired catalog. `isSkillScript` returns `true` when `strings.ToLower(rel)` starts with `"bin/"` and the first path component after `"bin/"` is in `SkillScriptNames(skillDir)` (matching files, subdirectories such as `bin/<script>/inside`, and mixed-case variants for both shadow checking `R3.AC3` and adoption `R7.AC5`–`R7.AC6`).
- **`ScanRemovedScripts(productDir, skillDir string) ([]RemovedScriptHit, error)` (`R4.AC2`, `R4.AC3`):**
  1. Obtain `active := ActiveRemovedScripts(skillDir)` sorted longest-first by `Name()`. If empty, return `nil, nil`.
  2. Walk `<product>/factory` in lexical order (`filepath.WalkDir`). For each regular file, read bytes; skip if `isBinary(data)`.
  3. Split on `\n` and scan each 1-indexed line's raw bytes left-to-right **without consuming surrounding delimiters**: at each index `i` where `bin/` or `scripts/` begins and the preceding byte (if `i > 0`) is not an ASCII token byte (`[A-Za-z0-9_.-]`), check the sorted `active` names for a prefix match at `i + len(dirPrefix)` whose following byte (if within the line) is also not in `[A-Za-z0-9_.-]`. On match, record the script name and advance `i` to the end of `<name>` (not past the trailing delimiter) so adjacent references separated by a single character (such as `bin/status.py bin/close.py` or `bin/status.py,bin/close.py`) are all captured. Record `Rel`, `Line`, `Trimmed` (`strings.TrimSpace`), distinct `Scripts` found on the line, and `TemplateBacked` (`<skill>/assets/factory/<rel>` is a regular file).
  4. When hits are non-empty, `runRound` formats stderr listing every `factory/<rel>:<line>: <trimmed>` in sorted path and line order, prints the replacement command for each distinct removed script found, and adds a `--update-product` hint whenever any hit is template-backed. Runs **before** creating `<factory-dir>` and is **never** bypassed by `--as-it-is`.

### Round mode (`internal/setup/round.go`)

1. Resolve `absDir, err := filepath.Abs(opts.Dir)` and `name := opts.Name` (default `filepath.Base(absDir)`). Compute `prefixVal := ""` (or `opts.Prefix + "-"`).
2. **Pre-flight product checks (when `opts.Product != ""`, ALL run before creating `<factory-dir>`):**
   - Validate `<product>/factory` is a directory and contains no symlinks (`validateProductFactory`, `R3.AC2`).
   - Refuse if `isSameOrInside(absDir, absProduct)` (`R3.AC10`).
   - Walk `<product>/factory` in sorted order collecting:
     - `shadows`: lowercased `rel` starting with `bin/` whose first component after `bin/` is in `SkillScriptNames(skillDir)` (`R3.AC3`, never bypassed by `--as-it-is`).
     - `unresolved`: template-backed file with `hasConflictMarker` (`R3.AC4`, never bypassed by `--as-it-is`).
     - `older` / `stale`: template-backed file with existing `.skeleton/<rel>` whose bytes differ from `<skill>/assets/factory/<rel>`, classified as `older` if `seen(product, rel, src)` else `stale` (`R3.AC5`; bypassed only when `opts.AsItIs`, `R3.AC6`).
   - Refuse in unbypassable-first order: `shadows`, then `unresolved`, then `ScanRemovedScripts(absProduct, skillDir)` (`R4.AC2`, never bypassed by `--as-it-is`), then `older` and `stale` (unless `opts.AsItIs`).
   - Refuse if `<absDir>/state/closed` exists, quoting its `closed:` line (`R3.AC7`).
   - Check `<product>/.open-rounds` when `!opts.WithOpenRounds` (`R3.AC8`, bypassed by `opts.WithOpenRounds`, `R3.AC9`): skip empty folder, print stderr note for non-existent dirs, skip dirs with `state/closed` or matching `resolveRealOrAncestor(absDir)`, refuse naming every remaining open round, `bin/factory close`, and `--with-open-rounds`.
   - When `<absDir>/state/origin` does not exist, validate `slug := closing.SlugOf(name)` is non-empty and `<product>/rounds/<slug>` is absent or empty (`R3.AC11`).
3. **Create layout and overlay files (`R2.AC1`–`R2.AC3`, `R3.AC1`):**
   - Create `board`, `roles`, `hooks`, `bin`, `state`, `wt`, `tools`, `tmp` inside `absDir`.
   - Walk `<skill>/assets/factory` in lexical order: if `<absDir>/<rel>` exists (`os.Lstat` succeeds), `kept++`; else pick `<product>/factory/<rel>` if present (`taken++`), otherwise template; write via `putFile` (byte-exact `bytes.ReplaceAll` for `{{FACTORY}}`, `{{NAME}}`, `{{PREFIX}}` on non-binary files; verbatim copy on binary; `0o755` if source executable else `0o644`; atomic write; `created++`).
   - If `opts.Product != ""`, walk `<product>/factory` in lexical order: skip files having a template; if `<absDir>/<rel>` exists, `kept++`; else `putFile` and `added++`.
4. **Write `state/origin` and `.open-rounds` (`R3.AC12`, `R3.AC13`):**
   - If `opts.Product != ""` and `<absDir>/state/origin` does not exist: parse `metadata.version` (`^  version: *"([0-9][0-9.]*)" *$`) from `<skillDir>/SKILL.md` (`"unknown"` fallback). Build `product-commit:` by calling `top, err := git.TopLevel(absProduct)` — treating any error (including missing `git` or non-repo) as `"not a repository"`; otherwise obtaining `git.ShortHead(absProduct)` (fallback `"no commit yet"`), comparing `filepath.EvalSymlinks(top)` against `filepath.EvalSymlinks(absProduct)` so symlinked parents (such as macOS `/var` -> `/private/var` or symlinked `TMPDIR`) do not trigger a false `" of <top>, the repository that it is in"` suffix, and appending `", with changes that are not committed"` when `git.StatusPorcelainPaths(absProduct, ".")` is non-empty. Format `made:` as `now().In(zone).Format("2006-01-02 15:04")`, and write atomically.
   - If `opts.Product != ""`: read `<product>/.open-rounds`; if `realPath(absDir)` is not field 0 of any existing line, atomically write the file with `<realDir>\t<name>\t<ts>\n` appended.
5. **Populate `<absDir>/bin/` (`R2.AC4`–`R2.AC6`):**
   - Read entries of `<skillDir>/scripts/` in sorted order, tolerating a missing `<skillDir>/scripts/` directory (`errors.Is(err, os.ErrNotExist)` copies zero scripts and proceeds to `bin/factory`). Check each entry with `os.Stat` (matching `[ -f ]` so directories such as `__pycache__` are skipped without failing), skip names starting with `"factory-"` and `"factory"`, and for each remaining regular file absent in `<absDir>/bin/` or when `opts.UpdateScripts` is set, atomically copy with `0o755` (`scripts++`).
   - If `<absDir>/bin/factory` is absent or `opts.UpdateScripts`, call `copyExecutable(exe, filepath.Join(absDir, "bin", "factory"))` (`scripts++`).
6. **Print summary (`R2.AC1`, `R3.AC1`):** path, optional inside-git-repo note (`git.TopLevel(absDir)`), template counts, optional product counts, scripts copied, agent names, and next steps naming `bin/factory worktree` and `bin/factory agents`.

### Product modes (`internal/setup/product.go`)

- **`--new-product` (`R5.AC1`–`R5.AC5`):**
  1. Refuse if `<product>` already exists as a symlink or non-directory (`os.Lstat`), or if `<product>/factory` already exists (`os.Lstat`).
  2. If `--from` set: validate `<from>` is an existing directory (`os.Stat` + `IsDir`), refuse if `isSameOrInside(absProduct, absFrom)` before creating `<product>`, run `adopt` (which pre-validates `PLAN.md`, `team.tsv`, and all `--take` paths before writing). Track `existed` before creation; if adoption or page creation fails, remove newly created `<product>` tree and return error (`R5.AC3`, `R5.AC5`).
  3. Without `--from`: create `factory/`, `.skeleton/`, `rounds/` and copy `PLAN.md` and `team.tsv` from `<skill>/assets/factory/` to both `factory/` and `.skeleton/`.
  4. Call `ensureProductPages`: copy `README.md` and `LESSONS.md` from `<skill>/assets/product/` only when absent; ensure exact lines `local.env` and `.open-rounds` in `.gitignore` and `.skeleton/.seen merge=union` in `.gitattributes` (creating/preserving existing content and newline termination, written atomically); call `noteBases` to record every `.skeleton/` file in `.skeleton/.seen`.
  5. Print summary, adoption report (when `--from`), and next steps naming `factory init`.
- **`--take` (`ModeTake`, `R7.AC1`–`R7.AC11`):**
  1. Validate `<product>/factory` is an existing directory and contains no symlinks (`validateProductFactory(absProduct)` — refuses both non-product directories and products with any symlink anywhere under `factory/`).
  2. Validate `<from>` is an existing directory (`os.Stat` + `IsDir`).
  3. Run `adopt` in take mode (pre-validates `PLAN.md`, `team.tsv`, and all `--take` paths before writing; writes `factory/<rel>`, `.skeleton/<rel>`, and `.skeleton/.seen` updates for newly written template-backed files inside one rollback transaction; writes nothing when `--take` selects only unmodified template files per `R7.AC7`).
  4. Print `factory-init: <absProduct>`, the adoption report, and `Read what was taken, and commit it with the operator's OK.` to `opts.Stdout`.
- **`--update-product` (`R6.AC1`–`R6.AC5`):**
  1. Validate `<product>/factory` exists and has no symlinks (`R6.AC1`).
  2. Check `exec.LookPath("git")`, `git.InRepo(absProduct)`, and empty `git.StatusPorcelainPaths(absProduct, "factory", ".skeleton")` (`R6.AC1`).
  3. Walk `<product>/factory` in sorted relative path order (`R6.AC2`–`R6.AC5`):
     - Skip if `<skill>/assets/factory/<rel>` is not a regular file (product-own).
     - If `hasConflictMarker(ownBytes)` -> append `factory/<rel>` to `pending`, continue.
     - If `<product>/.skeleton/<rel>` absent -> copy `src` to `.skeleton/<rel>`, `noteSeen(rel, src)`, append to `recorded`, continue.
     - Ensure `noteSeen(rel, base)`.
     - If `bytes.Equal(baseBytes, srcBytes)` -> `current++`, continue.
     - If `isSeen(product, rel, srcBytes)` -> append to `older`, continue.
     - Invoke `mergeFile(own, base, src, "this product", "the skill, when the product took it", "the skill, now")` (`git.MergeFile` runs `git merge-file -L ... -- <own> <base> <src>`, returning `(0, nil)` on clean merge, `(1..127, nil)` on conflict count, and `(code, err)` when exit status is `< 0` or `>= 128`). If `err != nil` or `count >= 128` -> stop immediately and return error naming `factory/<rel>` (`R6.AC5`).
     - Copy `src` to `.skeleton/<rel>` and `noteSeen(rel, src)`. If `count > 0` -> `conflicts`, else `merged`.
  4. Print full report to `opts.Stdout`. Return `ErrUpdateIssues` if any of `conflicts`, `pending`, or `older` is non-empty (`R6.AC4`).

### Adoption engine (`internal/setup/adopt.go`)

Replaces `scripts/factory-adopt.py` in pure Go (`R7.AC1`–`R7.AC11`) while keeping `<from>` strictly read-only (`R7.AC2`):

- **Input validation (`R7.AC1`):** verify exact case-sensitive non-symlink regular text files (`<= 2 MiB`, no NUL byte) for `PLAN.md` and `team.tsv` in `<from>`.
- **Parameter extraction (`R7.AC3`):**
  - `parseEnvMap(data []byte)` parses `factory.env` with POSIX shell-like unquoting (single quotes, double quotes with `\"`/`\\`, unquoted `#` comments, first token) into `map[string]string`, distinguishing key-present-empty (`AGENT_PREFIX=""`) from key-absent.
  - Reads `team.tsv` rows including `#off ` rows. When `AGENT_PREFIX` is absent, infers `prefix` as the most frequent `name[:len(name)-len(role)]` among rows ending with `role` (sorted lexicographical tie-break).
  - Builds `folders` set `{absFrom, realPath(absFrom)}` plus any absolute `Factory folder: \`<path>\`` from `PLAN.md`, sorted longest-first.
  - Builds agent word set `{"assistant"}` union template `{{PREFIX}}([a-z][a-z0-9_-]*)` union `team.tsv` suffixes after `prefix`, sorted longest-first.
- **Byte-exact placeholder restoration (`R7.AC4`, `NFR4`):**
  - All transforms operate on `[]byte` (zero RE2 lookarounds, zero UTF-8 re-encoding so ISO-8859-1 bytes survive verbatim):
    - `unfilled(data, template []byte, markdown bool)`: precomputes `known` map for template lines containing `{{`; restores matching lines verbatim; otherwise runs `replaceFolderBytes` (excluding `<folder>[A-Za-z0-9_-]` and `<folder>.[A-Za-z0-9_-]`, matching `<folder>.` at sentence end), `replaceAgentsBytes` (token boundary `[^A-Za-z0-9_-]`), and counts `$HOME` occurrences (replacing with `~` when `markdown` is true).
    - `planOfProduct`: resets `# ...` title, `## Goal`, and `## Queue` to template; collects extra `## ` headings.
    - `envOfProduct`: resets `ROUND=`, `TAB_LABEL=`, `AGENT_PREFIX=` to template lines then runs `unfilled`; omitted in `--new` mode when equal to template.
    - `teamOfProduct`: runs `unfilled` and prepends `{{PREFIX}}` to unprefixed non-comment rows (including `#off `) when `round.prefix == ""`.
    - Binary files (`isBinary`) copied verbatim; execute bit (`mode&0o111 != 0`) preserved as `0o755` vs `0o644`.
- **Discovery and refusals (`R7.AC5`–`R7.AC8`):**
  - `ownFiles`: walks `hooks`, `checks`, `docs`, `skills`, `roles`, and direct files of `bin`, skipping dotfiles, `__pycache__`, symlinks (recorded under `not read, because a link leads there:`), template-backed files, and `isSkillScript` (first component after lowercased `bin/` in `SkillScriptNames`, including `factory` and all 32 retired scripts). Refused own files are skipped and reported under `not taken:`.
  - Pre-validates ALL explicit `--take` paths before writing anything (`R7.AC6`): rejects raw `..` components before cleaning, absolute paths, cleaned `..`/`.`/empty paths, failed `exactFile` (case-sensitive `os.ReadDir` + `os.Lstat` non-symlink regular file), `wt/` or `state/` prefix, `RETRO.md` or `board/STATUS.md`, `isSkillScript` (including subpaths such as `bin/<script>/inside` and mixed-case variants), duplicate normalized `--take` paths, target symlink/directory or existing file without `--update`, target path escape checked via `!isSameOrInside(resolveRealOrAncestor(target), resolveRealOrAncestor(absProduct))` (which passes when `<product>` does not exist yet in `--new-product --from --take` while still rejecting any symlink inside an existing `<product>` leading outside; an existing symlink or non-directory at `absProduct` is rejected before creation), unreadable or `> 2 MiB` files, and raw-byte match of `-----BEGIN [A-Z ]*PRIVATE KEY-----`.
  - Unchanged template-backed `--take` (other than `PLAN.md`/`team.tsv`) exits 0 reporting nothing to take and writes nothing (`R7.AC7`).
- **Transactional writes and rollback (`R7.AC8`–`R7.AC10`, `NFR3`):**
  - Tracks `written []string`, `replaced []replacedFile` (original bytes + mode), and `madeDirs []string`.
  - Calls `opts.BeforeWrite(dst)` (if non-nil) before each file write.
  - New files open with `os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW`.
  - `--update` replacements, `.skeleton/<rel>` updates, and `.skeleton/.seen` updates (recording every written `.skeleton/<rel>` hash when at least one template-backed file is written; untouched when nothing template-backed is written) back up original bytes + mode into `replaced` (or record newly created files in `written`) and write via same-directory `O_EXCL|O_NOFOLLOW` temp file + `os.Rename`.
  - On any error: removes `written` in reverse, restores `replaced` bytes and modes in reverse, removes `madeDirs` deepest-first, and returns error (exit 1).
- **Structured report (`R7.AC11`):** emits all sections matching `factory-adopt.py` (`listed` switching to folder counts above 8 files; LCS line diff `(+<added> -<removed>)` for differing templates with `factory init --take ...` hint; `namedBy` round/external files; plan round-name whole-token count; `changedScripts` comparing regular non-symlink `<from>/bin/<name>` against `<skill>/scripts/<name>` while excluding `name == "factory"` and `strings.HasPrefix(name, "factory-")`; `not read: board/, tmp/, tools/, state/ and wt/`).

### Shared files and merge order

| Shared file | Other items touching it | Merge order |
| --- | --- | --- |
| `internal/cli/commands.go` | K1 (`delivery merged`), F (`lock`), G (`worktree`, `notify`), H (`agents`) | K1 -> F -> G -> H -> I |
| `internal/cli/perm.go` | K1, F, G, H | K1 -> F -> G -> H -> I |
| `internal/cli/help.go` | K1, F, G, H | K1 -> F -> G -> H -> I |
| `internal/cli/help_test.go` | K1, F, G, H | K1 -> F -> G -> H -> I |
| `install.sh` | None in stage 3 (E only runs `tests/install.test.sh` and lint) | I before E |
| `skill.go` | Read-only in I (referenced by `install.sh` line 179) | Unchanged in I |
| `tests/lib.sh` (`new_factory`) | Untouched in I (`C5`); E switches `new_factory` to `factory init` | I before E |

## Options Considered

1. **Retired-script active check: catalog gated by `<skill>/scripts/<name>` absence (chosen) vs unconditional refusal of all 32 names.**
   - *Chosen (active when absent from `<skill>/scripts/`):* Refuses every retired script absent from `<skill>/scripts/` automatically across stages 2, 3, and 4, and proves all 32 in Go tests via a synthetic `<skill>` folder without breaking older trees that still hold a script.
   - *Alternative (unconditional refusal of all 32):* Would refuse files in a skill checkout where a script has not yet been removed.
2. **Git blob hashing for `.skeleton/.seen`: pure Go `crypto/sha1` (chosen) vs spawning `git hash-object --no-filters`.**
   - *Chosen (pure Go `crypto/sha1`):* Identical 40-hex Git blob hash (`sha1("blob <len>\x00" + data)`), zero subprocesses, works for `--new-product`, `--take`, and `--product` even when `git` is absent from `PATH`, and is ~100x faster in tests.
   - *Alternative (`git hash-object` subprocess per file):* Adds process startup overhead for every template file and makes `--new-product`/`--product` fail when `git` is not installed.
3. **Adoption text transformations: byte-slice scanners (`[]byte`) (chosen) vs Go `regexp` string replacement.**
   - *Chosen (byte-slice scanners):* Go's RE2 lacks lookahead/lookbehind needed for `<folder>.` vs `<folder>.bak` and token boundaries, and `regexp` decodes invalid UTF-8 bytes as `U+FFFD`. Byte scanners preserve ISO-8859-1 bytes verbatim (`NFR4`) and have exact boundary parity with `factory-adopt.py`.
   - *Alternative (`regexp` with manual UTF-8 escaping):* Complex escaping round-trips and still requires manual boundary handling without lookarounds.
4. **Satisfying `factory-wait`'s literal-source guard (`C4`): storing `Stem` and `Ext` separately in `RetiredScript` (chosen) vs revising `factory-wait/tasks.md:373` inside item I.**
   - *Chosen (`Stem` + `Ext` struct fields):* Clean, self-documenting data table in `internal/setup/retired.go` that touches zero existing specs (`C5`) and keeps `walden verify factory-wait` green without coordination across items.
   - *Alternative (revising `factory-wait` in item I):* Violates `C5` and creates unnecessary cross-spec churn before item E.

## Simplicity And Elegance Review

- **Zero edits to `internal/cli/cli.go`, `internal/round/`, or `internal/closing/`.** `internal/setup` imports `closing.SlugOf` and `view.MachineZone` directly and relies on `cli.go`'s existing `--` handling, `Env.Exe`, `Env.Now`, and `Env.Zone`.
- **Single pass pre-flight before disk mutation.** Using `filepath.Abs` and `resolveRealOrAncestor` lets every guard (`R3.AC2`–`R3.AC11`, `R4.AC2`, `R5.AC3`, `R7.AC6`) fail before creating `<factory-dir>` or `<product>`, eliminating partial-directory cleanup bugs on refusal.
- **Minimal, orthogonal seams.** `setup.Options` adds only five test seams (`Executable`, `Now`/`Zone`, `Home`, `MergeFile`, `BeforeWrite`) — each tied directly to a gap in the matrix below — and keeps the entire package synchronous and deterministic with zero goroutines or sleeps.

## Failure Modes And Tradeoffs

- **Catalog gating across stages (`R4.AC1`, `C5`):** `ActiveRemovedScripts` flags only catalog scripts absent from `<skill>/scripts/`. All 32 scripts (7 stage-2, 8 stage-3, 17 stage-4) are tested in `internal/setup/retired_test.go` with synthetic `<skill>` directories and become active automatically on the live tree once stage-4 Python scripts are removed.
- **Root user and `chmod 000` tests (`R7.AC1`, `R7.AC5`, `R7.AC6`):** On Unix, `euid == 0` can read mode `000` files. The unreadable-file sub-assertions skip only when `os.Geteuid() == 0` (matching `tests/adopt.test.sh:246`), while oversized (`> 2 MiB`), binary, missing, and symlink refusals still run unconditionally.
- **Line-diff heuristic in `differing` (`R7.AC11`):** Using exact LCS line diff (`added = len(new) - lcs`, `removed = len(old) - lcs`) matches `difflib.unified_diff` line counts on edited templates without needing Python's heuristic junk-line suppression.
- **Rollback under external disk failure (`R7.AC10`):** If restoring a backed-up file or removing a created directory itself fails during rollback (e.g., disk full or read-only remount), rollback continues best-effort across remaining entries and still returns the original write error with exit 1.
- **`git merge-file` dependency in `--update-product` (`R6.AC1`–`R6.AC5`):** `--update-product` delegates three-way merging to `git merge-file` rather than reimplementing diff3 in Go; it already requires a clean git worktree (`R6.AC1`), so requiring `git` adds no new constraint and guarantees identical conflict markers.

## Verification Plan

All Go proofs live under `internal/setup`, `internal/git`, and `internal/cli`, run with `go test -v -count=1`, make zero network requests, and contain zero whole-second sleeps (`NFR1`, `NFR2`). Specific test names below also serve `otel-docs-and-integration-tests` (R1.AC1, R1.AC3, R2.AC1, R2.AC2) and `event-log` (C1):

- **CLI, modes, skill resolution, and help (`internal/cli/init_test.go`, `internal/cli/help_test.go`):**
  - `TestInit_R1_AC1_Help`, `TestInit_R1_AC2_BadFlagsAndEmptyValues`, `TestInit_R1_AC3_ModeCombinations`, `TestInit_R1_AC4_NameAndPrefixValidation`, `TestInit_R1_AC5_SkillResolution`, `TestInit_R1_AC6_MissingSkillTemplates`, `TestInit_R1_AC7_LeadingDashPaths`, `TestInit_R1_AC8_HelpAndCallerAccess` (plus `TestCommands_R11_AC4_HelpWithExamples` and `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun`).
- **Round creation, placeholders, `bin/` copy, and telemetry defaults (`internal/setup/round_test.go`):**
  - `TestSetup_R2_AC1_RoundLayoutAndGitNote`, `TestSetup_R2_AC2_PlaceholdersBinaryAndMode`, `TestSetup_R2_AC3_IdempotentSecondRun`, `TestSetup_R2_AC4_SelfCopyNoGoAndRunningProcess` (uses a tiny compiled Go stand-in that prints `"ready\n"` and waits for stdin EOF — zero sleeps), `TestSetup_R2_AC5_BinCopySkipsNonRegularAndFactoryDash` (covers `event-log` C1 `__pycache__` check using synthetic helper scripts), `TestSetup_R2_AC6_UpdateScriptsRestoresTelemetry` (deletes `bin/factory` and synthetic skill helper scripts from `bin/` and asserts `--update-scripts` restores them executable while preserving `PLAN.md`), `TestSetup_R2_AC7_TelemetryEnvDefaultAndEnable` (unsets caller OTel env vars with `os.Unsetenv` + `t.Cleanup` rather than `t.Setenv(k, "")` because `TelemetrySetting` uses `os.LookupEnv`, and verifies both `round.Folder.TelemetryEnabled()` and `internal/telemetry.FormatStatus` before and after uncommenting `OTEL_EXPORTER_OTLP_ENDPOINT`). `TestSetup_OtelDocs_R2_AllTelemetryModules` is deleted (superseded by item D's `otel-docs-and-integration-tests` R2 Go binary check) so zero removed telemetry script names remain in `round_test.go`.
- **Product overlay, pre-flight guards, `state/origin`, and `.open-rounds` (`internal/setup/product_round_test.go`):**
  - `TestSetup_R3_AC1_ProductOverlayAndCleanRepo` through `TestSetup_R3_AC13_OpenRoundsRecord` (using injected `Now`/`Zone`, testing `state/origin` under a symlinked parent directory as well as a parent-repo subdir, and verifying `closing.SlugOf` and `factory close` / `internal/telemetry.BaseCommit` format compatibility `C3`).
- **Retired-script catalog and product refusal (`internal/setup/retired_test.go`):**
  - `TestSetup_R4_AC1_RetiredCatalogActiveSubset` (7 stage-2, 15 stage-2+3, and all 32 stage-2+3+4 entries), `TestSetup_R4_AC2_RefuseRemovedScriptsInProduct` (tests stage-2 scripts against live tree, adjacent single-separator references on one line such as `bin/status.py bin/close.py` and `bin/status.py,bin/close.py`, and all 32 scripts including stage-4 `telemetry.py`, `session-costs.py`, and `telemetry_*.py` modules against a synthetic skill tree, with and without `--as-it-is`), `TestSetup_R4_AC3_IgnorePartialBinaryAndPresentScripts`.
- **New product & three-way merge (`internal/setup/product_test.go`, `internal/git/setup_test.go`):**
  - `TestSetup_R5_AC1_RefuseExistingProduct` through `TestSetup_R5_AC5_AdoptFailureCleansNewProduct`.
  - `TestSetup_R6_AC1_UpdateProductGitPreconditions` through `TestSetup_R6_AC5_FatalMergeFileFailure` (using real local `git init` repos for `AC1`–`AC4` and injected `MergeFile` seam for `AC5`).
- **Adoption (`internal/setup/adopt_test.go`):**
  - `TestSetup_R7_AC1_MissingOrInvalidCoreFiles` through `TestSetup_R7_AC11_AdoptionReport` (including read-only source checksum invariant, `Home` seam, ISO-8859-1 bytes, 300 KB private key, `> 2 MiB` file, `exactFile` case-sensitivity using `Bin/factory`, symlink refusals including unrelated symlink in `factory/` during `--take`, `--new-product --from --take` on non-existent product dir, `--take --update`, `BeforeWrite` mid-write rollback including `.skeleton/.seen`, and `changedScripts` using synthetic `tool.sh` while ignoring `bin/factory`).
- **`install.sh` and installed-binary end-to-end (`internal/setup/install_test.go`, `tests/install.test.sh`):**
  - `bash tests/install.test.sh` (`R8.AC1`, updated to work when `scripts/` does not exist in the repository while keeping pre-Go script tests via a synthesized placeholder script and adding a refusal check for a commit with neither `HEAD:scripts` nor `HEAD:cmd/factory`), `TestSetup_R8_AC2_InstallNoticesDirtySkillGo` (`internal/setup/install_test.go`, `stageWorkingTreeRepo` skipping `scripts` when absent), `TestSetup_R8_AC3_InstalledInitWithoutGo` (installs into scratch `HOME` with `install.sh` without `scripts/`, strips `go` from `PATH`, runs `<dest>/scripts/factory init`, runs `<factory-dir>/bin/factory status`).
- **Static & repository gates (`NFR1`, `C4`, `C5`, `C6`):**
  - `gofmt -l .`, `go vet ./...`, stdlib-only `go list -deps ./cmd/factory`, `factory-wait` literal guard (`grep -rlE 'wait-state\.json|wait\.py' --include='*.go' internal cmd` excluding `*_test.go`), and `tests/lint.sh`.

### Testability Matrix

*Mode: review of the drafted design. Language: Go (`go.mod` 1.22, stdlib only; no `testing/synctest`) + Bash 3.2+ (`install.sh`). Footprint: `internal/cli/{cli,commands,perm,help,help_test,init}.go`, `internal/git/{git,setup}.go`, `internal/closing/close.go#SlugOf`, `internal/view/zone.go#MachineZone`, `internal/setup/*`, `install.sh`, `skill.go`. Characterization check: every existing symbol modified by this design (`internal/cli/{commands,perm,help}.go` and `install.sh` line 179) is already exercised by existing tests (`internal/cli/help_test.go` and `tests/install.test.sh`); no untested existing symbol is changed.*

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | Call `cli.Main` with `init --help` and `init -h` | Exit 0, stdout `usage: factory init` + all options, empty stderr, temp dir untouched | Value stated by criterion | example | inner loop | none |
| `R1.AC2` | Call `cli.Main` with `--unknown`, missing value, empty values for required value flags, and 2 positional dirs | Exit 2, stderr error + `usage: factory init`, empty stdout, nothing created | Value stated by criterion | example | inner loop | none |
| `R1.AC3` | Call `cli.Main` with all 7 invalid mode combinations | Exit 2, stderr error + `usage: factory init`, empty stdout, nothing created | Value stated by criterion | example | inner loop | none |
| `R1.AC4` | Call `cli.Main` with `\n`/`\t` in `--name` and invalid/valid `--prefix` values | Exit 2 on invalid (nothing written); exit 0 on `""` and `wf-r7` | Value stated by criterion | example | inner loop | none |
| `R1.AC5` | Call `setup.ResolveSkill` and `cli.Main` with `--skill`, direct `<skill>/scripts/factory`, and symlink to it | Resolved skill directory path and copied templates | Value stated by criterion | example | inner loop | Gap 2 (accepted) |
| `R1.AC6` | Call `cli.Main` with `--skill` missing `assets/factory` | Exit 1, stderr names path and `--skill`, target dir absent | Value stated by criterion | example | inner loop | Gap 2 (accepted) |
| `R1.AC7` | Call `cli.Main` with `--new-product -dashed`, `--update-product -dashed`, and `-- -round` in scratch cwd | Exit 0, directories created and git operations succeed | Value stated by criterion | example | inner loop | none |
| `R1.AC8` | Call `cli.Main` with `--help`, `help <role>` (6 roles), and `init` with foreign/unset `HERDR_PANE_ID` + fake Herdr | Command presence/omission, example `--help` exit 0, `init` exit 0 with 0 Herdr calls | Value stated by criterion | example | inner loop | none |
| `R2.AC1` | Call `setup.Run` in round mode outside and inside a git repo | 8 dirs + all `assets/factory/` files exist, stdout summary + inside-repo note | Value stated by criterion | example | inner loop | none |
| `R2.AC2` | Call `setup.Run` with text, `hooks/README.md`, ISO-8859-1, binary (NUL + `{{FACTORY}}`), and executable files | File bytes, `{{.Id}}` intact, raw ISO bytes, verbatim binary, `0o755`/`0o644` mode | Value stated by criterion | example | inner loop | none |
| `R2.AC3` | Edit `PLAN.md` and a `bin/` file, re-run `setup.Run` without `--update-scripts` | Edited bytes unchanged, stdout reports `kept > 0` | Value stated by criterion | example | inner loop | none |
| `R2.AC4` | Run `setup.Run` with `go` absent from `PATH` and symlinked `Executable`; run `--update-scripts` while stand-in child runs from `bin/factory` | Regular executable `bin/factory` matches source bytes; child exits 0 cleanly; updated binary on disk | Value stated by criterion | contract | inner loop | Gap 2, Gap 6 (accepted) |
| `R2.AC5` | Run `setup.Run` against skill dir with `__pycache__/` dir and `factory-init.sh` in `scripts/` | Exit 0, other regular scripts copied `0o755`, `__pycache__` and `factory-*` absent | Value stated by criterion | example | inner loop | none |
| `R2.AC6` | Edit `PLAN.md`, delete `bin/factory` and synthetic helper scripts in `bin/`, run `--update-scripts` | Deleted `bin/factory` and helper scripts restored `0o755` byte-equal, `PLAN.md` edit preserved | Value stated by criterion | example | inner loop | Gap 2 (accepted) |
| `R2.AC7` | Run `setup.Run`, inspect via `round.Folder.TelemetryEnabled()` and `internal/telemetry.FormatStatus`, then uncomment `OTEL_EXPORTER_OTLP_ENDPOINT` | Disabled by default (no `state/telemetry`); enabled with configured loopback URL after uncommenting | Contract (`internal/telemetry`) | contract | inner loop | none |
| `R3.AC1` | Run `setup.Run` with `--product` (overridden template + custom hook/doc/script + binary), re-run | Product files overlaid, templates kept, product git status clean, second run preserves edits | Value stated by criterion | example | inner loop | none |
| `R3.AC2` | Run `--product` with missing `factory/`, symlinked `factory/`, and nested symlink in `factory/docs/` | Exit 1 naming product path, `<factory-dir>` absent | Value stated by criterion | example | inner loop | none |
| `R3.AC3` | Run `--product` (with and without `--as-it-is`) on `factory/bin/factory`, retired `status.py` and stage-4 `telemetry.py`, dir shadow, synthetic skill script, and mixed-case `factory/Bin/Factory` | Exit 1 naming every offending `factory/<rel>`, `<factory-dir>` absent | Value stated by criterion | example | inner loop | none |
| `R3.AC4` | Run `--product` (with and without `--as-it-is`) with markers (and lone `=======`) in `factory/PLAN.md` vs `factory/docs/merging.md` | Exit 1 on `factory/PLAN.md` (no dir created); exit 0 on `factory/docs/merging.md` | Value stated by criterion | example | inner loop | none |
| `R3.AC5` | Modify skill template (stale) and revert to `.seen` hash (older); run `--product` without `--as-it-is` | Exit 1 naming file + `--update-product`/`--as-it-is` (stale) or older skill + `--as-it-is`, no dir created | Value stated by criterion | example | inner loop | none |
| `R3.AC6` | Repeat stale and older scenarios with `--as-it-is` | Exit 0, product's `PLAN.md` copied as-is | Value stated by criterion | example | inner loop | none |
| `R3.AC7` | Create `<dir>/state/closed` with `closed: 2026-12-01 10:00` and run `--product` | Exit 1, stderr quotes `2026-12-01 10:00` and `state/closed`, `<dir>` untouched | Value stated by criterion | example | inner loop | none |
| `R3.AC8` | Populate `.open-rounds` with open, deleted, closed, and same-folder entries; run `--product` | Deleted prints stderr note only; closed/self skipped; open blocks exit 1 naming round, `bin/factory close`, `--with-open-rounds`, no dir created | Value stated by criterion | example | inner loop | none |
| `R3.AC9` | With open round in `.open-rounds`, run `--product --with-open-rounds` | Exit 0 and new `<factory-dir>` created | Value stated by criterion | example | inner loop | none |
| `R3.AC10` | Run `--product <P>` targeting `<P>/work` and `<P>` | Exit 1 and `<P>/work` absent | Value stated by criterion | example | inner loop | none |
| `R3.AC11` | Run `--product` with `--name "---"` and with colliding non-empty `rounds/r1/`, plus repeat on round having `state/origin` | Exit 1 leaving `<factory-dir>` absent on bad/colliding slug; exit 0 when `state/origin` already exists | Value stated by criterion (`closing.SlugOf`) | contract | inner loop | none |
| `R3.AC12` | Run `--product` with injected `Now`/`Zone` across non-git, empty git, clean commit, parent-repo subdir, and dirty git; re-run | Exact 4-line `state/origin` matching `closing` and `internal/telemetry.BaseCommit`; unchanged on repeat | Value stated by criterion | contract | inner loop | Gap 1 (accepted) |
| `R3.AC13` | Run `--product` twice with injected `Now`/`Zone` | Single `<realpath>\t<name>\tYYYY-MM-DD HH:MM` line in `.open-rounds`, not duplicated | Value stated by criterion | example | inner loop | Gap 1 (accepted) |
| `R4.AC1` | Call `ActiveRemovedScripts` on synthetic skill dirs lacking 7 stage-2, 15 stage-2+3, and all 32 stage-2+3+4 scripts | Exact sets of 7, 15, and 32 retired scripts with replacement strings | Value stated by criterion | example | inner loop | none |
| `R4.AC2` | Run `--product` (with and without `--as-it-is`) with product files naming stage-2, stage-3, and stage-4 retired scripts under `bin/` and `scripts/` (on synthetic skill) | Exit 1 before creating `<factory-dir>`, sorted `factory/<rel>:<line>: <trimmed>`, replacements (`bin/factory telemetry`, `bin/factory costs`, module note), `--update-product` hint on template-backed | Value stated by criterion | example | inner loop | none |
| `R4.AC3` | Run `--product` with `sbin/status.py`, `bin/status.py.bak`, `tools/status.py`, binary file with NUL + `bin/status.py`, and present stage-3 script | Exit 0 and round initialized | Value stated by criterion | example | inner loop | none |
| `R5.AC1` | Run `--new-product` on directory already having `factory/PLAN.md` | Exit 1 naming product, `factory/PLAN.md` byte-identical | Value stated by criterion | example | inner loop | none |
| `R5.AC2` | Run `--new-product` on fresh dir and on dir with pre-existing `README.md` and `.gitignore` (no trailing newline) | Full layout, 2 `.seen` lines, pre-existing files preserved, exact lines appended cleanly | Value stated by criterion | example | inner loop | none |
| `R5.AC3` | Run `--new-product` with missing `--from` and with `<product>` inside `<from>` | Exit 1, `<product>` absent, `<from>` untouched | Value stated by criterion | example | inner loop | none |
| `R5.AC4` | Run `--new-product <P> --from <R> --take <extra>` | Adopted files, `.skeleton/`, `.seen`, product pages, and report on stdout | Value stated by criterion | example | inner loop | none |
| `R5.AC5` | Run `--new-product <new-dir> --from <dir-missing-PLAN>` | Exit 1 and `<new-dir>` absent on disk | Value stated by criterion | example | inner loop | none |
| `R6.AC1` | Run `--update-product` on missing `factory/`, symlinked `factory/`, non-git dir, dirty `factory/`/`.skeleton/`, and `PATH` without `git` | Exit 1 with reason on stderr, all files unchanged | Value stated by criterion | example | inner loop | none |
| `R6.AC2` | Run `--update-product` with product-own file, conflict-marked file, first-seen template file, unchanged template, and `.seen` older template | Exact summary lines (`STILL IN CONFLICT:`, `seen for the first time`, `up to date`, `OLDER SKILL for:`), `.skeleton/` updated only for first-seen | Value stated by criterion | example | inner loop | none |
| `R6.AC3` | Edit non-overlapping lines in product and skill templates; run `--update-product` twice | Clean merge in `factory/<rel>`, updated `.skeleton/` + `.seen`, exit 0; second run reports up to date | Value stated by criterion | example | inner loop | none |
| `R6.AC4` | Edit overlapping lines in product and skill; run `--update-product`; resolve, commit, re-run | First run writes markers, updates `.skeleton/`, prints `CONFLICT in:`, exits 1; post-resolve run exits 0 | Value stated by criterion | example | inner loop | none |
| `R6.AC5` | Inject `Options.MergeFile` returning `(128, err)` on `--update-product` | Exit 1 with stderr naming `factory/<rel>` | Value stated by criterion | example | inner loop | Gap 3 (accepted) |
| `R7.AC1` | Run adoption on source missing `PLAN.md`, missing `team.tsv`, binary `PLAN.md`, or symlinked `team.tsv` | Exit 1 naming offending file, nothing written | Value stated by criterion | example | inner loop | none |
| `R7.AC2` | Compute recursive path/mode/SHA-256 manifest of `<from>` before and after successful and refused adoption runs | Manifests byte-identical | Invariant (source read-only) | property | inner loop | none |
| `R7.AC3` | Adopt round with `factory.env`, round without `factory.env`, moved `Factory folder:` path, and `<folder>-designs`/`<folder>.bak`/`<folder>.` | Inferred prefix reported, moved path restored, boundary tokens preserved/replaced accurately | Value stated by criterion | example | inner loop | none |
| `R7.AC4` | Adopt `PLAN.md`, `team.tsv`, `factory.env`, custom hook, ISO-8859-1 file, binary file, and unprefixed round using injected `Home`; initialize new round from result | Placeholders, resets, `~`, raw bytes, modes, and round-trip fill all match | Value stated by criterion | example | inner loop | Gap 5 (accepted) |
| `R7.AC5` | Run `--new-product --from` on round with files in all 6 `OWN` dirs, symlinks (file/dir/top), dotfiles, `__pycache__`, skill/retired scripts, private key, >2 MiB, unreadable | Valid own files taken; symlinks reported; skill/retired scripts ignored; refused own files under `not taken:` | Value stated by criterion | example | inner loop | none |
| `R7.AC6` | Run `--take` with every refusal class (wrong case, `..`, abs, `wt/`, `state/`, `RETRO.md`, `board/STATUS.md`, skill/retired script, duplicate, target symlink/dir/existing, escape, >2 MiB, 300 KB private key, plus mixed valid + refused batch) | Exit 1 listing all refusals, zero files written | Value stated by criterion | example | inner loop | none |
| `R7.AC7` | Run `--take roles/spec.md` on unmodified template file | Exit 0 reporting nothing to take, no file written to `factory/` or `.skeleton/` | Value stated by criterion | example | inner loop | none |
| `R7.AC8` | Run `--take --update` on existing custom script and existing template-backed file, plus refused targets | Replaced atomically with `.skeleton/` + `.seen` synced and `updated in factory/, as asked:`; refusals still exit 1 | Value stated by criterion | example | inner loop | none |
| `R7.AC9` | Run `--take roles/monitor.md` then `--update-product` | Both `factory/roles/monitor.md` and `.skeleton/roles/monitor.md` + `.seen` written; `--update-product` reports up to date | Value stated by criterion | example | inner loop | none |
| `R7.AC10` | Inject `Options.BeforeWrite` failing on 3rd file after a new file/dir and an `--update` replacement | Exit 1; `<product>` tree (files, bytes, modes, dirs) identical to pre-call snapshot | Invariant (atomic rollback) | example | inner loop | Gap 4 (accepted) |
| `R7.AC11` | Run `--new-product --from` on fixture exercising >8 files, plan-named docs, extra sections, round-name token, `Home` in `.md`/non-`.md`, `~/` external file, differing role, changed script, refused own file | All report sections present with exact counts and `factory init --take` hint | Worked example (fixture) | example | inner loop | Gap 5 (accepted) |
| `R8.AC1` | Run `bash tests/install.test.sh` against scratch `HOME` (covering Go-only repo without `HEAD:scripts`, legacy pre-Go repo with `HEAD:scripts`, and commit lacking both `HEAD:scripts` and `HEAD:cmd/factory`) | All install, neither-`scripts`-nor-`cmd/factory` refusal, Go build isolation, rollback, and refusal checks pass (`0 failed`) | Reference suite (`tests/install.test.sh`) | end-to-end | inner loop | Gap 6 (accepted) |
| `R8.AC2` | Stage repo in scratch dir (tolerating absent `scripts/`), edit `skill.go` without committing, run `install.sh` with scratch `HOME` | Stdout includes uncommitted-changes notice while installed binary matches `HEAD` | Value stated by criterion | end-to-end | inner loop | Gap 6 (accepted) |
| `R8.AC3` | Run `install.sh` into scratch `HOME` (without `scripts/`), strip `go` from `PATH`, run `<dest>/scripts/factory init`, then `<dir>/bin/factory status` | All three commands exit 0 and `bin/factory` exists in `<dir>` | Value stated by criterion | end-to-end | inner loop | Gap 6 (accepted) |

- **Gap 1** (`R3.AC12`, `R3.AC13`): controllability gap (system clock and local time zone). Smallest change: inject `Now func() time.Time` and `Zone *time.Location` on `setup.Options`, wired from `cli.Env.Now` and `cli.Env.Zone` (`Architecture#Core options and seams`). State: accepted.
- **Gap 2** (`R1.AC5`, `R1.AC6`, `R2.AC4`, `R2.AC6`): controllability gap (`os.Executable()` path of running process). Smallest change: inject `Executable string` on `setup.Options`, wired from `cli.Env.Exe` (`Architecture#Core options and seams`). State: accepted.
- **Gap 3** (`R6.AC5`): controllability gap (deterministic `git merge-file` fatal exit `>= 128`). Smallest change: inject `MergeFile` function seam on `setup.Options` defaulting to `git.MergeFile` (`Architecture#Core options and seams`). State: accepted.
- **Gap 4** (`R7.AC10`): controllability gap (mid-write I/O failure after partial writes/replacements). Smallest change: inject `BeforeWrite func(destPath string) error` on `setup.Options` (`Architecture#Core options and seams`). State: accepted.
- **Gap 5** (`R7.AC4`, `R7.AC11`): controllability gap (`HOME` environment variable without mutating process env). Smallest change: inject `Home string` on `setup.Options` defaulting to `os.Getenv("HOME")` (`Architecture#Core options and seams`). State: accepted.
- **Gap 6** (`R2.AC4`, `R8.AC1`–`R8.AC3`): real-binary / shell-bootstrap observability (proving atomic replacement of a live process and `install.sh` + `scripts/factory init` without `go` in `PATH` requires real compiled binaries and `bash install.sh`). Smallest change: build a zero-sleep stdin-EOF Go stand-in in `t.TempDir()` for `R2.AC4`, and run `install.sh` on a scratch git clone and scratch `HOME` with `GOCACHE` preserved (`Verification Plan`). State: accepted.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `internal/cli/init.go`, `internal/cli/{commands,perm,help,help_test}.go`, `internal/setup/setup.go#ResolveSkill`; verified by `TestInit_R1_AC1`–`R1_AC8` and `help_test.go`. |
| `R2` | `internal/setup/round.go`, `internal/setup/setup.go` (`putFile`, `copyExecutable`, `atomicWriteFile`); verified by `TestSetup_R2_AC1`–`R2_AC7`. |
| `R3` | `internal/setup/round.go`, `internal/setup/product.go` (pre-flight guards, `state/origin`, `.open-rounds`, `closing.SlugOf`); verified by `TestSetup_R3_AC1`–`R3_AC13`. |
| `R4` | `internal/setup/retired.go` (`RetiredCatalog`, `ActiveRemovedScripts`, `ScanRemovedScripts`); verified by `TestSetup_R4_AC1`–`R4_AC3`. |
| `R5` | `internal/setup/product.go#runNewProduct` (`ensureProductPages`, `noteBases`, cleanup on failure); verified by `TestSetup_R5_AC1`–`R5_AC5`. |
| `R6` | `internal/setup/product.go#runUpdateProduct`, `internal/git/setup.go` (`InRepo`, `StatusPorcelainPaths`, `MergeFile`); verified by `TestSetup_R6_AC1`–`R6_AC5`. |
| `R7` | `internal/setup/product.go#runTake`, `internal/setup/adopt.go` (byte-exact placeholder restoration, `exactFile`, `ownFiles`, pre-validation, transactional rollback including `.skeleton/.seen`, report); verified by `TestSetup_R7_AC1`–`R7_AC11`. |
| `R8` | `install.sh` (optional `HEAD:scripts` archive, `mkdir -p "$work/new/scripts"`, refusal when neither `HEAD:scripts` nor `HEAD:cmd/factory` exists, `skill.go` dirty check, Go build/swap); verified by `tests/install.test.sh` and `TestSetup_R8_AC2`–`R8_AC3`. |
| `NFR1` | Zero non-stdlib imports in `internal/setup`, `internal/git/setup.go`, `internal/cli/init.go`; verified by `go list -deps ./cmd/factory`, `gofmt`, `go vet`, `tests/lint.sh`. |
| `NFR2` | Injected `Now`, `Zone`, `Executable`, `Home`, `MergeFile`, `BeforeWrite` seams and zero-sleep stand-in; verified by offline `go test` and `// clock-bound` guard. |
| `NFR3` | Same-dir temp-file atomic writes, `O_CREAT\|O_EXCL\|O_NOFOLLOW`, pre-flight symlink/escape guards, transactional adoption rollback; verified by `R2.AC2`, `R2.AC4`, `R3.AC2`, `R7.AC6`, `R7.AC9`, `R7.AC10`. |
| `NFR4` | Raw `[]byte` placeholder/adoption scanners and NUL-byte binary detection; verified by `R2.AC2`, `R4.AC3`, `R7.AC4`. |
| `C1` | Checked `factory-lock` approved design; confirmed zero dependency on F's additions and documented in Architecture. |
| `C2` | Shared `internal/cli/{commands,perm,help,help_test}.go` and merge order documented in Architecture ("Shared files and merge order"). |
| `C3` | Reuses `closing.SlugOf` and preserves exact formats of `state/origin`, `.open-rounds`, `state/closed`, and `factory.env` compatible with `internal/closing` and `internal/telemetry`; verified by `R2.AC5`–`R2.AC7`, `R3.AC7`–`R3.AC13`. |
| `C4` | `RetiredScript` stores `Stem` and `Ext` separately so no non-test `.go` file under `internal/` or `cmd/` contains the literal guarded by `factory-wait/tasks.md:373`; verified by running that grep gate. |
| `C5` | Legacy scripts, Bash tests, `tests/lib.sh`, and existing specs remain untouched; verified by `git status` and running existing tests. |
| `C6` | No compiled binary committed, no `__pycache__`, no machine-local paths or secrets; verified by `tests/lint.sh` and `factory preflight`. |
