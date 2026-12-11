---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-11T23:10:56Z
last_modified: 2026-12-11T23:10:56Z
approved_fingerprint: sha256:dfc36ecff4867ac140eb037c44ca6e72e985706b091f52fd6aaf9d5c12c54397
source_requirements_approved_at: 2026-12-11T21:29:11Z
source_requirements_fingerprint: sha256:e4852ed002269e1102c178c4c0cff9924c44bc2c42e83e4f3b9c00c65644e5eb
---

# Feature Design

<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-04 -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-10, for the stage-3 revision setup-out -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-11, for the stage-4 revision telemetry-out -->

## Architecture

This feature adds one new internal package (`internal/checks`) for `factory preflight` and `factory validate-ci`, extends `internal/walden` (and `internal/walden/waldentest`) with `ReleaseCheck`, `Validate`, `Version`, and `LookPath`, adds read-only git helpers in `internal/git`, and updates `internal/cli` to open `factory approve` to a holding `spec` agent with `--feature`, read the folded log through `internal/round` (from `factory-status`), and wire `factory preflight` and `factory validate-ci`. It uses only the Go standard library (`go.mod` stays at Go 1.22 with zero `require` directives).

**Revision `setup-out` (stage 3, 2026-12-10).** Stage 3 removes `scripts/factory-init.sh` (replaced by `bin/factory init`, feature `factory-setup`) along with the other stage-3 scripts:
- `internal/checks/preflight.go` updates `isSkill` (`R3.AC4`) from `trackedSet["scripts/factory-init.sh"]` to `trackedSet["scripts/factory-init.sh"] || (trackedSet["SKILL.md"] && hasCmdFactory)` so the skill repository is recognized without `scripts/factory-init.sh` while legacy skill trees remain recognized and non-skill repositories that track `SKILL.md` without `cmd/factory/` are still refused.
- `internal/checks/telemetry.go` is delegated to the shared `internal/spool` package by `factory-lock` while keeping its exported API and tests unchanged.

**Revision `telemetry-out` (stage 4, 2026-12-11).** Stage 4 removes the 17 Python telemetry and session-cost scripts and replaces them with `internal/telemetry` (`bin/factory telemetry export`, `otel-core-and-exporter`):
- No production code in `internal/checks` or `internal/cli` changes.
- Files changed by item E:
  - `internal/checks/preflight_test.go` (`TestChecks_R3_AC4_BinScriptTokenAndSkillExceptions`, `TestChecks_R3_AC4_SkillRepoWithoutFactoryInit`): replace removed telemetry script example filenames with generic `tool.sh` (`bin/tool.sh`, `scripts/tool.sh`, `combined-tool.sh`, `sbin/tool.sh.old`, `<factory>/bin/tool.sh`) alongside `bin/factory` and `bin/helper.sh`.
  - `internal/checks/telemetry_test.go` (`TestChecks_Telemetry_EmitAndSpoolContract`, `R8.AC4`): replace the `python3 -B` spool parser invocation with `internal/telemetry.ParseLine` and `internal/telemetry.ExportPass` (with `Options.Sources: []telemetry.Source{}`) against `internal/telemetry/telemetrytest.NewCollector(t)`.
  - `internal/cli/approve_checks_test.go` (`TestChecks_R8_AC2_ApproveTelemetrySpans`): validate every emitted `walden.approve` spool line with `internal/telemetry.ParseLine` alongside field assertions.
  - `internal/cli/checks_test.go` (`TestChecks_EndToEnd_Binary`): replace the `python3 -B` spool check with `internal/telemetry.ParseLine`.

### Package layout and boundaries

| Package | Responsibility | Consumed by |
| --- | --- | --- |
| `internal/checks` (new) | Delivery preflight (`Preflight`, local-path scanning, Walden release evidence + post-evidence diff, `checks/*.delivery.sh` runner and byte sanitizer), CI-version validation (`ValidateCI`, workflow pin discovery, `Installer` interface + `GoInstaller`), OpenTelemetry spool record v1 span emission (`EmitSpan`, `ItemOfWorktree`, `TelemetryEnabled`, `NewSpanID`), and input validators (`ValidFeatureName`, `ValidVersion`). | `internal/cli` (`approve`, `preflight`, `validate-ci`). |
| `internal/walden` | Adds `ErrUnavailable`, optional `CLI.Path`, and `Client` methods `ReleaseCheck`, `Validate`, `Version`, and `LookPath` so every Walden invocation stays in one package (`C5`). | `internal/cli`, `internal/checks`. |
| `internal/walden/waldentest` | Extends `Fake` with `Unavailable`, `PathBinary`, `ReleaseChecks`, `Validations`, `Versions`, and corresponding `Call` recordings for inner-loop tests without touching existing `Status`/`Approve` behavior. | Tests of `internal/checks` and `internal/cli`. |
| `internal/git` | Adds read-only `--no-optional-locks` helpers: `ShortHead`, `StatusPorcelain`, `TrackedFiles`, `LastCommitForPath`, `RevListCount`, and `DiffNamesExcluding`. | `internal/checks`. |
| `internal/cli` | Extends `approve.go` (`spec` holder permission, `--feature`, `--by` caller check, `internal/round` log reading, `walden.approve` spool span emission, confirmation output), adds `preflight.go` (forwarding `Env.Now`) and `validate_ci.go`, adds `GoInstaller` to `Env`, updates `commands.go`, `perm.go`, `help.go`, `help_test.go`, and `merge_test.go`. | `cmd/factory`. |

Existing packages `internal/board`, `internal/eventlog`, `internal/view`, and `internal/herdr` are not modified. `factory approve` and `internal/checks` read the round log, factory real path, and telemetry settings (`TelemetryEnabled`) through `internal/round` (imported under the alias `roundpkg` in `internal/cli/approve.go` so it does not collide with `func round` in `internal/cli/review_test.go`), using `roundpkg.Open`, `Folder.ReadLog`, `Snapshot.RequireClean`, and `Folder.TelemetryEnabled` defined in `factory-status`.

### Input validators (`internal/checks/validate_input.go`)

```go
package checks

// ValidFeatureName reports whether s matches ^[a-z0-9]+(-[a-z0-9]+)*$.
func ValidFeatureName(s string) bool

// ValidVersion reports whether s is a non-empty version token: does not start
// with '-', is not "." or "..", and uses only [A-Za-z0-9._-].
func ValidVersion(s string) bool
```

Both validators run before any path join, `git`, `walden`, or `go` invocation (`NFR3`).

### Extended Walden port (`internal/walden` and `internal/walden/waldentest`)

```go
package walden

var ErrUnavailable = errors.New("walden binary unavailable")

type Client interface {
	Status(ctx context.Context, worktree, feature string) ([]Document, error)
	Approve(ctx context.Context, worktree, feature, phase string) (string, error)
	ReleaseCheck(ctx context.Context, worktree, feature string) (out string, ok bool, err error)
	Validate(ctx context.Context, binary, worktree, feature string) (out string, ok bool, err error)
	Version(ctx context.Context, binary string) (string, error)
	LookPath() (string, error)
}

type CLI struct {
	Path string // empty: resolve "walden" on PATH
}
```

Key behaviors of `walden.CLI`:

1. `LookPath()` returns `c.Path` when non-empty (failing with `ErrUnavailable` if it does not exist as an executable file), or else `exec.LookPath("walden")` wrapped with `ErrUnavailable` on failure.
2. `ReleaseCheck(ctx, worktree, feature)` resolves the binary via `LookPath()`, runs `<bin> release check` (appending `feature` when non-empty) with `cmd.Dir = worktree` and a single shared `bytes.Buffer` for stdout and stderr (preserving interleaved order with no race). Exit 0 returns `(out, true, nil)`; `*exec.ExitError` returns `(out, false, nil)`; start/lookup failure returns `("", false, fmt.Errorf("%w: ...", ErrUnavailable, ...))`.
3. `Validate(ctx, binary, worktree, feature)` resolves `binary` via `LookPath()` when empty, runs `<bin> validate <feature> --all --json` with `cmd.Dir = worktree` and `CI=true` in `cmd.Env`, returning `(out, true, nil)` on exit 0, `(out, false, nil)` on `*exec.ExitError`, and `ErrUnavailable`-wrapped error on start failure.
4. `Version(ctx, binary)` runs `<bin> version` and returns the first stdout line (trimmed of trailing `\r`).

In `internal/walden/waldentest`:

```go
// Result is a canned outcome for Fake.ReleaseCheck or Fake.Validate.
type Result struct {
	Out string
	OK  bool
	Err error
}
```

`waldentest.Fake` preserves `Call{Method, Dir, Feature, Phase}` zero values for `"status"` and `"approve"` (keeping existing `reflect.DeepEqual` assertions in `internal/cli/approve_test.go` untouched) and adds `Binary string` and `CI bool` to `Call` (populated on `"release-check"`, `"validate"`, `"version"`, and `"lookpath"` calls, with `CI: true` on `"validate"`). It adds five fields with explicit key conventions (existing maps `StatusFails`, `Silent`, `Omit`, and `Refuses` stay keyed by worktree):

- `Unavailable bool`: when true, `LookPath()` returns `("", walden.ErrUnavailable)`, `ReleaseCheck()` returns `("", false, walden.ErrUnavailable)`, and `Validate()` returns `("", false, walden.ErrUnavailable)` when `binary == ""`;
- `PathBinary string`: returned by `LookPath()` when `!Unavailable` (defaults to `"/usr/local/bin/walden"` if empty);
- `ReleaseChecks map[string]Result`: keyed by `feature` (`""` for `--all`); absent key defaults to `Result{Out: "Summary: RELEASABLE\n", OK: true}`;
- `Validations map[string]Result`: keyed by `feature`; absent key defaults to `Result{Out: `{"ok":true}`, OK: true}`;
- `Versions map[string]string`: keyed by `binary`, falling back to `Versions[""]` when `binary` is absent, and `"walden v0.16.1"` when both are absent.

### Read-only git helpers (`internal/git/git.go`)

All six new functions invoke `git --no-optional-locks -C <dir> ...` so read-only checks never refresh `.git/index` (`R3.AC6`, `R6.AC7`):

```go
package git

func ShortHead(dir string) (string, error)                                       // rev-parse --short HEAD
func StatusPorcelain(dir string) ([]string, error)                               // status --porcelain (preserves leading spaces)
func TrackedFiles(dir string) ([]string, error)                                  // ls-files -z
func LastCommitForPath(dir, relPath string) (string, error)                      // log -1 --format=%h -- <relPath> ("" if untracked)
func RevListCount(dir, from, to string) (int, error)                             // rev-list --count <from>..<to> --
func DiffNamesExcluding(dir, from, to, exclude string) ([]string, error)         // diff -z --name-only <from> <to> -- . :(exclude)<exclude>
```

### Extended `factory approve` (`internal/cli/approve.go`, `perm.go`, `help.go`)

1. **Command definition and permissions:**
   - `approveCommand.Usage`: `"approve <item> <phase> [--feature <feature>] [--by operator] [--factory <folder>]"`
   - Flags: `--feature` (`"the Walden feature (default: the item's feature)"`) and `--by` (`"operator, when you carry the operator's word"`).
   - `perm.go`: adds `const specRole = "spec"` (avoiding collision with `func spec` in `internal/cli/approve_test.go`), uses `specRole` in `roles`, and sets `permissions["approve"] = []string{assistant, specRole}`.
   - `help.go`: adds `ofRole[specRole]["approve"] = entry{"approve <item> <phase> [--feature <feature>]", "factory approve A design"}` so `factory help spec` lists `approve` without `--by`, while `factory help assistant` lists `approve` with `--by`, and the other four roles omit `approve` (`R7.AC2`).
2. **Validation and execution pipeline inside `approve(c *Context) (retErr error)`:**
   1. Validate `<phase>` (`phaseArgument` -> exit 2).
   2. If `--feature` was given, validate `checks.ValidFeatureName(c.option("feature"))` (`R1.AC8` -> `Wrong(...)`, exit 2 with usage on stderr).
   3. Validate `--by` value (`c.decider()` -> exit 2 if given and not `"operator"`).
   - *Telemetry arming (`R8.AC1`–`R8.AC3`, `R8.AC6`):* steps 1–3 return `Wrong(...)` before arming telemetry so rejected CLI arguments emit no `walden.approve` span (`R8.AC3`). Once steps 1–3 pass, capture `start := now()` (using `c.Env.Now`, defaulting to `time.Now`) and register a `defer` that emits one `walden.approve` spool span via `checks.EmitSpan(c.Factory, ..., c.Env.Stderr)` unless `retErr` is `wrongCall`: `exit_code` (`0` for `nil`, `2` for `unchecked`, `1` otherwise), `status` (`"ok"` for 0, `"error"` otherwise), `approve.outcome` (`"approved"`/`"refused"`/`"unchecked"`), `walden.phase`, `walden.feature` (initialized from `--feature` when given, populated from `s.item.Feature` right after step 7 when `--feature` was omitted so step-8 non-holder `spec` refusals still carry `walden.feature`), `approve.reason` (on exit 1: first line of `retErr.Error()` with any leading `"factory: "`, `"factory approve: "`, or `"REFUSED "` prefix stripped), `worktree` (absolute path `filepath.EvalSymlinks(w.dir)` falling back to `w.dir`, matching `git.TopLevel` in `Preflight`) and full `commit_sha` (populated only after `ownWorktree` in step 10 and `heads` in step 11 verify git worktrees with commits, selecting the worktree with the lowest `w.repo` in sorted repo order on success or item-level failure, or updating to the specific failing worktree on a worktree-specific refusal/unchecked error), and `item` plus `factory.item.id` (set once `s.item` is resolved in step 7).
   4. Resolve caller and check role via `c.caller("approve")`: foreign panes refuse naming Herdr's agent and `state/panes.tsv` (`R1.AC4`), and roles other than `assistant`/`spec` refuse with exit 1 (`R1.AC3`).
   5. If `c.given("by") && c.actor.name != assistant`, refuse with exit 1 (`R1.AC5`).
   6. Open factory folder and read folded log via `roundpkg.Open(c.Factory)` (`internal/round` imported as `roundpkg` to avoid colliding with `func round` in `internal/cli/review_test.go`) -> `folder.ReadLog()` -> `snap.RequireClean()` (ignoring `board/STATUS.md` and `board/<item>-*.md`, `R2.AC1`; on corrupt log, return `RefuseNext("factory log verify", ...)`).
   7. Resolve item via `c.scope(snap.State, id, "")` (sets `c.show = "factory show " + id`).
   8. If `c.actor.name != assistant` (`spec` role, `R1.AC2`), require `s.item.Step != nil && s.item.Step.Holder == c.actor.name`; otherwise refuse naming the current holder (or stating `<item>` has no open step), ending with `next: factory show <item>`.
   9. Resolve target `feature`: `--feature` when given, else `s.item.Feature`. If empty, refuse naming `<item>` and `--feature` (`R1.AC9`); if invalid, refuse.
   10. Validate every worktree of `s.item` via `ownWorktree(w, folder.RealDir)` for all three phases (`R2.AC2`): rejects any `_`-prefixed base name and any path whose real path is not `wt/<repo>/<name>` under `folder.RealDir`.
   11. Read current `heads` and build `c.again` preserving `--feature <feature>` and `--by <by>` when given (`R2.AC9`).
   12. Check idempotency `a.done()` matching `(earlier.Feature == a.feature && earlier.Phase == a.phase && commitsEqual(earlier.Commits, a.heads))` (`R1.AC7`). When already done: if `assistant`, run `a.answerQuestions(state)` (which returns early unless `a.feature == a.item.Feature`); print confirmation (`R1.AC10`); return `nil` with zero Walden calls.
   13. Check specification documents and round 0 (`a.readByTheReviewer()`, using `a.feature`):
       - Find last round with `r.Round == 0 && r.On == a.phase`. If absent and `a.phase != "requirements"`, refuse (`R2.AC5`).
       - If `round == nil` (`requirements` without a round 0, `R2.AC3`): verify `.walden/specs/<a.feature>/requirements.md` exists on disk in every worktree of `<item>` (refusing naming the document if missing, `R2.AC6`) and return `nil, nil` without requiring `requirements.md` to be committed before approval (matching `scripts/approve.sh` and the spec workflow where `requirements` is approved and then committed in one commit).
       - If `round != nil`: require `Blocker == 0 && Major == 0` (`R2.AC4`, `R2.AC5`), and verify every worktree repo is named in `round.Commits` and resolves via `git.Resolve` (`R2.AC5`). Then for every worktree and every document in `documents(a.phase)` (`requirements.md`; `+ design.md`; `+ tasks.md`) under `.walden/specs/<a.feature>/`, require the file exists on disk, exists in `HEAD`, has `body(disk) == body(HEAD)`, exists at `round.Commits[repo]`, and has `body(disk) == body(roundCommit)` (`R2.AC6`, `R2.AC7`). Unclosed front matter is treated as document body.
   14. Run `a.walden()` using `a.feature`: query `Status` for every worktree with 30-second timeout (`within(a.c, waldenLimit, ...)`) before approving any (`R2.AC8`, exit 2 on failure/timeout/omitted phase doc); skip worktrees where `Status == "approved" && Fresh` (`R2.AC10`); approve remaining worktrees with `Approve` (on refusal, exit 1 naming approved worktrees and `c.again`, `R2.AC9`).
   15. Append one `approval` event (`feature`, `phase`, `commits`, `walden`, with `Actor = c.actor.name` and `Ref = &round.Seq` or `nil` for `requirements` without round 0) (`R1.AC1`, `R1.AC7`, `R2.AC3`).
   16. If `c.actor.name == assistant`, call `a.answerQuestions(state)` (guarded by `a.feature == a.item.Feature` so `--feature <other>` never closes an open approval question for the item's default feature) and `a.promptOrchestrator()`; if `spec`, skip both (`R1.AC6`).
   17. Print confirmation to `c.Env.Stdout` naming `<item>`, `<feature>`, `<phase>`, and that nothing was committed (`R1.AC10`).

### Delivery preflight (`internal/checks/preflight.go`, `delivery.go`)

```go
package checks

type PreflightOptions struct {
	Factory  string           // factory folder path (normalized via filepath.Abs)
	Worktree string           // target worktree directory
	Features []string         // validated feature names (mutually exclusive with All)
	All      bool             // --all
	Walden   walden.Client    // nil: walden.CLI{}
	Home     string           // empty: os.Getenv("HOME")
	User     string           // empty: os.Getenv("USER"), fallback user.Current().Username
	Now      func() time.Time // nil: time.Now (used for delivery.preflight span timestamps)
	Stdout   io.Writer
	Stderr   io.Writer
}

// Preflight runs clean-worktree, local-path, Walden release-check, and
// checks/*.delivery.sh checks, appending one delivery.preflight spool span when
// telemetry is enabled and returning exit status 0 (pass), 1 (refused), or 2 (could not check).
func Preflight(ctx context.Context, opts PreflightOptions) (exitCode int)
```

Execution flow inside `Preflight`:

1. **Entry validation (`R4.AC5`, `R8.AC5`, `NFR3`):** if `opts.Worktree == ""`, `opts.All && len(opts.Features) > 0`, or any entry in `opts.Features` fails `ValidFeatureName`, write an error to `Stderr` and return 2 before arming telemetry or invoking git, Walden, or delivery checks (zero `delivery.preflight` span on rejected arguments). (`internal/cli/preflight.go` also validates these via `Wrong(...)` to emit usage on stderr.)
   - *Telemetry arming (`R8.AC1`, `R8.AC4`, `R8.AC6`):* once Step 1 passes, capture `start := now()` (using `opts.Now`, defaulting to `time.Now`) and register a `defer` that emits one `delivery.preflight` span via `EmitSpan(absFactory, ..., opts.Stderr)` with `exit_code: exitCode`, `status` (`"ok"` on 0, `"error"` otherwise), `delivery.outcome` (`"passed"`/`"refused"`/`"unchecked"`), `delivery.findings: findings`, `delivery.features` (`"--all"` when `opts.All`, space-joined `opts.Features` when non-empty, omitted otherwise), `worktree: top` (when resolved), `commit_sha: fullHead` (when resolved), and `item` plus `factory.item.id` from `ItemOfWorktree(absFactory, realFactory, top)` (when `top` belongs to an item in `board/events.jsonl`).
2. **Worktree check (`R3.AC5`):** `os.Stat(opts.Worktree)` must be a directory; `git.TopLevel(opts.Worktree)` must succeed (`top`); `git.ShortHead(top)` (`headShort`) and `git.Head(top)` (`fullHead`) must succeed. Any failure writes to `Stderr` and returns 2.
3. **Clean worktree check (`R3.AC2`):** `git.StatusPorcelain(top)`. If non-empty, increment `findings`, print `REFUSED uncommitted: <N> path(s) differ from the head. Commit them or remove them: Walden counts each as a change`, and print up to 8 paths formatted with `detail` (`"  "` prefix, truncated at 220 bytes). Continue to remaining checks.
4. **Local-path scan (`R3.AC3`, `R3.AC4`):**
   - Get `tracked, err := git.TrackedFiles(top)` and build `trackedSet`, `hasCmdFactory` (any tracked file equal to `"cmd/factory"` or prefixed `"cmd/factory/"`), and `isSkill := trackedSet["scripts/factory-init.sh"] || (trackedSet["SKILL.md"] && hasCmdFactory)`.
   - Collect fixed-string needles: `home` (non-empty, `!= "/"`), `absFactory` (`!= "/"`), `realFactory` (`!= "/"`).
   - Compile path-token regexes using `const nameClass = "A-Za-z0-9_.-"`:
     - Factory base dir (only when `absFactory != "/"`): `(^|[^` + nameClass + `])` + `QuoteMeta(filepath.Base(absFactory))` + `/`
     - Current user: `/(Users|home)/` + `QuoteMeta(currentUser)` + `([^` + nameClass + `]|$)` (when `currentUser != ""`)
     - Factory `bin/<name>`: list `<absFactory>/bin/` (treating missing `bin/` as zero scripts), skipping dot-prefixed entries (matching Bash's `"$ROOT"/bin/*`) and non-regular files (`os.Stat` + `Mode().IsRegular()`), and skipping `<name>` when `trackedSet["bin/"+name]`, or `isSkill && trackedSet["scripts/"+name]`, or `isSkill && name == "factory" && hasCmdFactory`; combine remaining escaped names into `(^|[^` + nameClass + `])bin/(<names>)([^` + nameClass + `]|$)`.
   - For each tracked file in `tracked`: `os.Lstat(filepath.Join(top, rel))` (skip if missing or non-regular so deleted files and symlinks never fail); read bytes; skip binary files containing NUL (`bytes.IndexByte(data, 0) >= 0`); scan line by line, recording `fmt.Sprintf("%s:%d:%s", rel, lineNo, line)` once per matching line.
   - Sort hits in byte order. If non-empty, increment `findings`, print `REFUSED local paths: <N> line(s) ...`, up to 20 lines via `detail`, and `"  …\n"` when `len(hits) > 20`.
5. **Walden evidence (`R4.AC1`–`R4.AC4`):**
   - Without `--all` and without features: `checked = "the evidence was not checked: no feature named"` (zero Walden calls, `R3.AC1`).
   - With `--all` and no feature subdirectory under `<top>/.walden/specs`: `checked = "no Walden feature in this repository"` (zero Walden calls, `R4.AC1`).
   - Otherwise: verify `opts.Walden.LookPath()` (on `ErrUnavailable` or any error, write `"factory preflight: no walden in PATH: the evidence cannot be checked\n"` to `Stderr` and return 2, `R4.AC4`). Call `opts.Walden.ReleaseCheck(ctx, top, feat)` for each feature (or `""` for `--all`); if `err != nil`, write the error to `Stderr` and return 2.
   - On failure (`!ok`, `R4.AC3`): increment `findings`, print `REFUSED evidence: walden release check <feat|of the repository>: <Summary line>`, print matching `- <name>: ...=FAIL` and `- worktree: [0-9]` lines (or first 6 lines when output has no `- ` list lines) via `detail`, and for each failing feature name call `afterEvidence(top, name)` using `git.LastCommitForPath`, `git.RevListCount`, and `git.DiffNamesExcluding(..., ".walden/evidence")` to report up to 5 changed files (cut at 260 bytes), followed by the guidance line (`Evidence is the last commit of a head...`).
6. **Factory delivery checks (`internal/checks/delivery.go`, `R5.AC1`–`R5.AC5`):**
   - List `<absFactory>/checks/` (treating missing `checks/` as zero delivery checks) for entries matching `!strings.HasPrefix(name, ".") && strings.HasSuffix(name, ".delivery.sh")`, sorted in ASCII byte order (C locale).
   - For each entry:
     - `os.Stat(fullPath)`: if error or `!info.Mode().IsRegular()`, append `<name>` to `unchecked`, report to `Stderr`, and continue (`R5.AC3`).
     - Create temp capture file via `os.CreateTemp("", "factory-preflight-*")` (outside `<worktree>` and `<factory>`, respecting `TMPDIR`), always removed with `os.Remove` after reading (`R3.AC6`, `R5.AC5`).
     - Run `exec.CommandContext(ctx, "bash", append([]string{fullPath}, posArgs...)...)` with `Dir: top`, `Env: withEnv(os.Environ(), "ROOT="+absFactory)`, `Stdin: devNull`, `Stdout: tmpFile`, `Stderr: tmpFile`. Passing an `*os.File` directly passes the raw OS descriptor with no Go pipe-copy goroutine, so `cmd.Wait()` returns immediately when `bash` exits even if a background child holds stdout/stderr open (`R5.AC5`).
     - Close `tmpFile`, read and sanitize raw bytes: strip `0x00..0x08`, `0x0B..0x1F`, and `0x7F`, keep `\t`, `\n`, printable ASCII, and `0x80..0xFF` bytes intact (non-UTF-8 safe), cap at 20,000 sanitized bytes (`R5.AC2`), then remove `tmpFile`. Trim trailing `'\n'` bytes (`bytes.TrimRight(sanitized, "\n")`) before splitting lines on `"\n"` so a 1-line refusal emits no blank detail line (and empty or newline-only output produces zero lines).
     - Non-`*exec.ExitError` start failure (such as missing `bash`): append `<name>` to `unchecked`, report the error to `Stderr`, and continue (`R5.AC3`).
     - Exit 0: append `<name>` to `passedChecks`.
     - Exit 1: increment `findings`, reason = first line cut at 300 bytes (or `"this check of the factory refused the head, and printed no reason"` when zero lines), print `REFUSED <name>: <reason>`, lines 2..12 via `detail` (2-space indent, cut at 220 bytes), and `"  and <M> more line(s), which are not shown\n"` for remaining non-empty lines (`R5.AC2`).
     - Any other exit status: append `<name>` to `unchecked`, report check name and exit status to `Stderr` with up to 4 sanitized lines via `detail` (`R5.AC3`).
7. **Final summary and precedence (`R3.AC1`, `R5.AC3`, `R5.AC4`, `NFR5`):**
   - `findings > 0`: print `factory preflight: <top> @ <headShort>: REFUSED, <findings> finding(s)` and return 1 (takes precedence over `unchecked`).
   - `len(unchecked) > 0`: print `factory preflight: <top> @ <headShort>: not checked. Fix in checks/ of the factory: <unchecked...>` and return 2.
   - Else: print `factory preflight: <top> @ <headShort>: no local path in <N> tracked files; <checked>[; checks of this factory: <passed...>]` and return 0.

### CI-version validation (`internal/checks/validate.go`)

```go
package checks

var ErrGoUnavailable = errors.New("go is not installed")

type Installer interface {
	Install(ctx context.Context, pkg, gobin, logPath string) error
}

type GoInstaller struct {
	GoPath string    // empty: exec.LookPath("go")
	Notice io.Writer // optional: prints installing line to stderr once go is found
}

type ValidateCIOptions struct {
	Factory   string        // factory folder path (normalized via filepath.Abs)
	Worktree  string        // target worktree directory
	Version   string        // optional validated explicit version override
	Walden    walden.Client // nil: walden.CLI{}
	Installer Installer     // nil: GoInstaller{Notice: Stderr}
	Stdout    io.Writer
	Stderr    io.Writer
}

func ValidateCI(ctx context.Context, opts ValidateCIOptions) int
```

Execution flow inside `ValidateCI`:

1. **Entry validation and `.walden/specs` check (`R6.AC6`, `R6.AC1`):**
   - If `opts.Version != "" && !ValidVersion(opts.Version)`, write an error to `Stderr` and return 2 before checking `.walden/specs` or workflows (zero install or Walden calls). (`internal/cli/validate_ci.go` also validates `c.arg(1)` via `ValidVersion` -> `Wrong(...)` whenever `len(c.Args) == 2`, rejecting explicit empty string `""` as well.)
   - Verify `opts.Worktree` is an existing directory (`os.Stat`); if not, write an error to `Stderr` and return 2 (zero install or Walden calls).
   - If `<wt>/.walden/specs` does not exist or is not a directory, print `factory validate-ci: no .walden/specs in <wt>: nothing to validate` and return 0 with zero install or Walden calls.
2. **Pin discovery (`R6.AC2`):** walk `<wt>/.github/workflows` with `filepath.WalkDir`, collect relative slash-separated paths of regular files, sort them with `sort.Strings` (true lexical relative-path order even across nested subdirectories), and scan them in order for the first match of `[A-Za-z0-9._/-]+/cmd/walden@[A-Za-z0-9._-]+`. Split into `module` and `pinnedVer`; reject untrusted workflow pins whose `module` starts with `-` or whose `pinnedVer` fails `ValidVersion(pinnedVer)` (`NFR3`, treating a rejected pin as no usable pin so binary resolution falls back to PATH `walden`). When a valid pin is found, set `ver = opts.Version` if non-empty (already validated in Step 1), else `pinnedVer`.
3. **Binary resolution (`R6.AC2`–`R6.AC4`):**
   - If `module != "" && ver != ""`: check `<factory>/tools/walden-<ver>/walden` (`os.Stat`: regular file with any execute bit `0o111`). If cached, reuse it without invoking `Installer`. Otherwise call `Installer.Install(ctx, module+"@"+ver, toolsDir, toolsLogPath)`:
     - `GoInstaller` resolves `go` first (returning `ErrGoUnavailable` before creating `tools/`), creates `toolsDir`, runs `go install <pkg>` with `GOBIN=<toolsDir>` and `GOFLAGS=-mod=mod` (replacing any ambient `GOBIN`/`GOFLAGS`) and `Stderr` written to `<factory>/tools/walden-<ver>.log`, and verifies `<toolsDir>/walden` is executable.
     - On `ErrGoUnavailable`: warn on `Stderr` (`go is not installed, cannot install the CI's version`).
     - On other error: warn on `Stderr` naming `tools/walden-<ver>.log`.
   - If no CI binary is usable, resolve fallback via `opts.Walden.LookPath()`. If unavailable, write `"factory validate-ci: no walden binary available\n"` to `Stderr` and return 2 (`R6.AC4`). Otherwise fetch `opts.Walden.Version(ctx, pathBin)` (treating errors as `""`) and warn on `Stderr` (`NOT the CI's version: using <pathBin> (<verLine>)`) (`R6.AC3`).
4. **Validation loop (`R6.AC5`):** read `<wt>/.walden/specs` via `os.ReadDir` (sorted lexical order), skipping dot-prefixed entries (matching `scripts/validate-ci-walden.sh`), keeping directory entries (`os.Stat` `IsDir()`), and ignoring plain files. For each directory entry:
   - If the name starts with `'-'` (`NFR3`), record it as failed (`bad++`, append to `failed`, print `--- <name>:` and an invalid-feature-name message) without invoking Walden.
   - Otherwise run `out, ok, err := opts.Walden.Validate(ctx, bin, wt, feature)` (`CI=true`). If `err != nil`, fail closed (`bad++`, append `feature` to `failed`, print `--- <feature>:` and the error line, and continue). If `!ok`, increment `bad`, append `feature` to `failed`, print `--- <feature>:` and up to 12 lines of output, and continue. Otherwise increment `okCount`.
5. **Summary (`R6.AC5`):** resolve `shortHead` via `git.ShortHead(wt)` (falling back to `"?"` outside git), fetch `verLine` via `opts.Walden.Version(ctx, bin)` (treating errors as `""`), print `factory validate-ci: <wt> @ <shortHead> with <verLine>: <ok> valid, <bad> invalid[ (<failed...>)]`, and return 0 when `bad == 0` or 1 when `bad > 0`.

### Telemetry spool writer (`internal/checks/telemetry.go`)

```go
package checks

type Span struct {
	Name   string
	Start  time.Time
	End    time.Time
	SpanID string         // empty: generated via NewSpanID()
	Status string         // "ok" or "error"
	Item   string         // empty: round-level span (omits item and factory.item.id)
	Attrs  map[string]any // attribute map (copied before adding factory.item.id)
}

func TelemetryEnabled(factoryDir string) bool
func NewSpanID() string
func ItemOfWorktree(absFactory, realFactory, worktreeTop string) string
func EmitSpan(factoryDir string, span Span, stderr io.Writer)
```

Key behaviors of `internal/checks/telemetry.go` (`R8.AC1`–`R8.AC7`, `C6`):

1. `TelemetryEnabled(factoryDir)` normalizes `absFactory`/`realFactory` and delegates directly to `(&round.Folder{Dir: absFactory, RealDir: realFactory}).TelemetryEnabled()` (reusing A's `internal/round` implementation: reads environment variables before `<factory>/factory.env`, allows an explicitly empty environment variable to override `factory.env`, checks `OTEL_SDK_DISABLED` case-insensitively, requires non-empty `OTEL_EXPORTER_OTLP_ENDPOINT`, works even when `team.tsv` is absent, and starts zero subprocesses).
2. `ItemOfWorktree(absFactory, realFactory, worktreeTop)` returns `""` early when `worktreeTop == ""`. Otherwise it resolves `realTop` via `filepath.EvalSymlinks` (falling back to `worktreeTop`), checks that `filepath.Rel(realFactory, realTop)` has exact 3 slash segments `wt/<repo>/<name>` with non-empty `<repo>`/`<name>` and `!strings.HasPrefix(name, "_")`, verifies `board/events.jsonl` exists as a regular file (`os.Stat` + `info.Mode().IsRegular()` so a missing or non-regular path never blocks), and reads `(&round.Folder{Dir: absFactory, RealDir: realFactory}).ReadLog()` (never reading `board/STATUS.md`, returning `""` on missing/empty/unreadable log). It iterates `for _, wt := range it.Worktrees` across `snap.State.Items` and returns `it.ID` when `wt.Repo == repo && path.Clean(filepath.ToSlash(wt.Path)) == "wt/"+repo+"/"+name`, or `""` if none matches (no cross-repo basename fallback).
3. `NewSpanID()` reads 8 bytes from `crypto/rand`, hex-encodes them as 16 lowercase hex characters, and replaces `"0000000000000000"` with `"0000000000000001"` so it is never all zero.
4. `EmitSpan(factoryDir, span, stderr)`:
   - Calls `TelemetryEnabled(factoryDir)` first; when `false`, returns immediately without creating `state/telemetry/`, opening any file, starting any process, or sending any network request (`R8.AC1`).
   - Builds a spool record version 1 JSON object (`v: 1`, `kind: "span"`, `name`, `start` and `end` serialized as exact microsecond `json.Number` via `fmt.Sprintf("%d.%06d", us/1e6, us%1e6)` with negative `us` clamped to `0` and `endUs < startUs` clamped to `startUs`, `span_id`, `status`, optional `item`, and `attrs` omitting any empty-string optional attributes and adding `"factory.item.id": span.Item` whenever `span.Item != ""`), matching `internal/telemetry.ParseLine` and `script-event-hooks` R2/R5/R6/R14.
   - Verifies `absFactory` exists as a directory (`info, err := os.Stat(absFactory); err != nil || !info.IsDir()`); if missing or not a directory, prints `"factory telemetry: cannot write state/telemetry: <err>\n"` to `stderr` (if non-nil) and returns without creating `absFactory`.
   - Marshals the object with `json.Marshal`, appends `'\n'`, creates `<absFactory>/state/telemetry` (`0o755`), opens `<absFactory>/state/telemetry/events.jsonl` with `os.O_WRONLY|os.O_APPEND|os.O_CREATE` (`0o644`), writes the entire line in one `f.Write` call (`R8.AC7`, atomic append), and closes the file.
   - On any I/O error (e.g., `state/telemetry` is a regular file or unwritable), prints one line `"factory telemetry: cannot write state/telemetry: <err>\n"` to `stderr` (if non-nil) and returns without affecting exit status or standard output (`R8.AC6`).

### CLI wiring and `factory-commands` test coordination (`internal/cli`)

- `internal/cli/cli.go`: add `GoInstaller checks.Installer` to `Env`.
- `internal/cli/preflight.go`: registers `preflightCommand` (`Args: [2]int{1, math.MaxInt}`, `--all` bool flag); validates non-empty `<worktree>`, `--all` vs feature args, and `checks.ValidFeatureName` via `Wrong(...)` (exit 2 with usage on stderr, `R4.AC5`, `R7.AC4`, `R8.AC5`); never calls `c.resolveActor()` or Herdr (`R7.AC3`); calls `checks.Preflight` forwarding `Now: c.Env.Now` and maps non-zero exit codes via `exitStatus(code)`.
- `internal/cli/validate_ci.go`: registers `validateCICommand` (`Args: [2]int{1, 2}`); validates optional `<version>` via `checks.ValidVersion` (`Wrong(...)`, exit 2, `R6.AC6`); never calls `c.resolveActor()` or Herdr (`R7.AC3`); calls `checks.ValidateCI` and maps non-zero exit codes via `exitStatus(code)`.
- `internal/cli/commands.go`, `perm.go`, `help.go`: register `preflight` and `validate-ci` under `anyone` with examples `factory preflight wt/app/feat-a --all` and `factory validate-ci wt/app/feat-a`; open `approve` to `{assistant, specRole}` with `ofRole[specRole]["approve"]` omitting `--by` (`R7.AC2`).
- **Coordinated updates to stage-1 tests (`C2`):**
  - `internal/cli/merge_test.go` (`TestCommands_R2_AC4_OnlyTheAssistant`): keep `answer`, `decide`, `merge done` asserting refusal for `pOrch` and `pSpec`; for `approve A design`, assert refusal for `pOrch` (`next: factory help orchestrator`), `pImpl` (`next: factory help implementer`), and unassigned `pSpec` (`next: factory show A`), while `noPane` (`assistant`) succeeds.
  - `internal/cli/help_test.go` (`TestCommands_R11_AC5_OnlyWhatTheRoleMayRun`): add `"approve"` to `"spec"`, and add `"preflight"` and `"validate-ci"` to all six roles (alongside `"status"` and `"view"` from A).
  - `internal/cli/help_test.go` (`TestCommands_R12_AC2_TheCommandToRunInstead`, line 236): update `{"R2.AC4", pSpec, args("approve A design"), "factory help spec"}` to `{"R2.AC4", pImpl, args("approve A design"), "factory help implementer"}` because `spec` is now admitted to `approve` (its refusal when not holding `A` points to `factory show A`).

### Shared files and merge order

| File | Also touched by | Merge order |
| --- | --- | --- |
| `internal/round/*` | Defined by A (`factory-status`); imported by B, C, D | **A merges first** (C merges A's branch before implementing) |
| `internal/cli/cli.go`, `commands.go`, `perm.go`, `help.go`, `help_test.go`, `harness_test.go` | A (`status`, `view`), B (`metrics`), C (`approve`, `preflight`, `validate-ci`), D (`close`) | **A merges first** |
| `internal/git/git.go`, `internal/git/git_test.go` | A (`HeadCommit`), C (6 read-only helpers); D places its 8 git helpers (`StatusWithUntracked`, etc.) in separate files `internal/git/close.go` / `close_test.go` with disjoint exported symbols | **A merges first** |
| `internal/cli/merge_test.go` | C only among stage-2 items (updates stage-1 `factory-commands` test for `C2`) | Independent of B, D, M |
| `internal/cli/approve_test.go` | M (`one-marker`) | **Avoided:** C leaves `approve_test.go` untouched and places all new approve tests in `internal/cli/approve_checks_test.go` |
| `internal/checks/preflight.go`, `internal/checks/preflight_test.go`, `internal/checks/telemetry_test.go`, `internal/cli/checks_test.go` | Stage-4 revision `telemetry-out` (item E) updates test files only (after X, S, L, H, C, D integrate) | **X, S, L, H, C, D merge first, then E** |

## Options Considered

1. **Pure-Go tracked-file scanning from `git ls-files -z` vs shelling out to `git grep -F` / `git grep -E`.**
   - Chosen: pure-Go scan over `git.TrackedFiles(top)`.
   - Alternative rejected: running two `git grep` subprocesses and deduplicating output with `sort -u`. Pure Go already needs `git ls-files -z` for the tracked count and the `bin/<name>` / skill exceptions, avoids BSD-vs-GNU regex differences and argv length limits, deduplicates hits per line in one pass, skips binary files cleanly, and executes in milliseconds.
2. **Capturing `checks/*.delivery.sh` output to a temporary `*os.File` vs `os.Pipe()` with a post-exit read deadline.**
   - Chosen: `os.CreateTemp("", "factory-preflight-*")` passed directly to `cmd.Stdout` and `cmd.Stderr`, removed immediately after reading.
   - Alternative rejected: Go pipes with a post-exit deadline (as used in `factory status` for `checks/*.status.sh`). Delivery checks have no execution timeout (`C3`), so a pipe would either block indefinitely on an orphaned background child holding stdout/stderr or risk dropping late output from a slow check. An `*os.File` gives `cmd.Wait()` zero pipe-copy goroutine, returns immediately when `bash` exits (`R5.AC5`), and preserves exact combined output order.
3. **Extending `internal/walden.Client` vs creating a second Walden wrapper inside `internal/checks`.**
   - Chosen: extend `internal/walden.Client` (`ReleaseCheck`, `Validate`, `Version`, `LookPath`) and `waldentest.Fake`.
   - Alternative rejected: running `exec.Command("walden", ...)` directly inside `internal/checks`. That would violate `C5` ("Herdr and Walden are reached exclusively through `internal/herdr` and `internal/walden`, each with a fake in tests") and duplicate subprocess handling.
4. **Adding `--feature` and `spec` holder support to `internal/cli/approve.go` vs creating a separate `internal/checks/approve.go` package.**
   - Chosen: extend existing `internal/cli/approve.go` (consuming `internal/round` for log reading and `internal/checks` for `ValidFeatureName` and `EmitSpan`).
   - Alternative rejected: moving `approve.go` into `internal/checks`. `approve` is tightly coupled to `cli.Context` (`append`, `scope`, `worktrees`, `heads`, `caller`, `deliver`, `within`, `again`); keeping it in `internal/cli` avoids artificial adapter interfaces while `internal/checks` stays focused on `preflight`, `validate-ci`, telemetry spool emission, and validators.
5. **Pure-Go spool record version 1 writer (`internal/checks/telemetry.go` delegating to `internal/spool`) vs spawning a telemetry subprocess.**
   - Chosen: pure-Go spool writer reusing `round.Folder.TelemetryEnabled()` and `round.Folder.ReadLog()`.
   - Alternative rejected: invoking a telemetry emission subprocess. Writing spool record version 1 directly in Go reads items strictly from `board/events.jsonl`, uses injected `Now`, adds zero overhead when disabled, and produces JSON lines accepted verbatim by `internal/telemetry.ParseLine` and `bin/factory telemetry export`.

## Simplicity And Elegance Review

- **Zero changes to `internal/board`, `internal/eventlog`, `internal/view`, or `internal/herdr`.** Reusing `internal/round` (from A) for folded log reading and telemetry settings keeps blast radius minimal.
- **One Walden package and minimal new seams.** Extending `internal/walden.Client` covers all Walden interactions, while only `checks.Installer` (wired through `cli.Env.GoInstaller`) and `PreflightOptions.Home`/`User`/`Now` are added as new seams.
- **No-conflict test layout.** Placing new `approve` tests in `internal/cli/approve_checks_test.go` and new `preflight`/`validate-ci` CLI tests in `internal/cli/checks_test.go` avoids touching `internal/cli/approve_test.go` (edited by item M).
- **Raw-byte sanitizer.** Processing delivery-check output as raw `[]byte` (filtering control bytes, capping at 20,000 bytes, splitting on `\n`, cutting at 300/220 bytes) handles invalid UTF-8 bytes without corruption or extra dependencies.

## Failure Modes And Tradeoffs

- **Stale `factory-commands` evidence on the integrated branch (`C2`).** Updating `TestCommands_R2_AC4_OnlyTheAssistant` (`merge_test.go`), `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun`, and `TestCommands_R12_AC2_TheCommandToRunInstead` (`help_test.go`) reflects the stage-2 contract change opening `factory approve` to a holding `spec` agent. This makes `factory-commands` evidence `stale-code` until re-verified at the final verify chain (where all updated tests pass); revising `factory-commands` spec text itself is out of scope for this item.
- **Orphaned background child in `checks/*.delivery.sh` (`R5.AC5`).** Unlinking the temp capture file immediately after `bash` exits leaves zero files on disk while allowing the orphaned child to finish naturally without blocking `factory preflight` (matching `scripts/preflight-delivery.sh` and `C3`: delivery checks have no timeout and are not killed). Tests clean up spawned background PIDs via `t.Cleanup`.
- **Untrusted workflow pin values (`R6.AC2`, `NFR3`).** A malicious `.github/workflows` file containing `../` or `-flag` in a pinned version or module is rejected by `ValidVersion` and the leading-`-` module check, causing safe fallback to PATH `walden` instead of writing outside `<factory>/tools/` or passing a flag to `go install`.
- **Deleted or symlinked tracked files during dirty-worktree preflight (`R3.AC2`, `R3.AC3`).** `Preflight` uses `os.Lstat` and skips missing or non-regular tracked paths during local-path scanning so a worktree with a deleted tracked file or broken tracked symlink still reports the `uncommitted` finding cleanly without aborting with exit 2.
- **Real `go install` network access (`R6.AC2`, `NFR2`).** Automated tests never hit the Go module proxy; `ValidateCI` tests use a fake `checks.Installer`, and a dedicated offline contract test exercises `checks.GoInstaller` against a stub `go` shell script on `PATH` asserting `GOBIN`, `GOFLAGS=-mod=mod`, argv, and `.log` capture.
- **Strict `--no-optional-locks` git queries (`R3.AC6`, `R6.AC7`).** Every new helper in `internal/git` passes `--no-optional-locks` so read-only checks never modify `.git/index` timestamps inside `<worktree>`.
- **Unwritable telemetry spool or missing `--factory` (`R8.AC6`).** If `absFactory` does not exist or is not a directory, or if `state/telemetry` is a regular file or read-only while telemetry is enabled, `EmitSpan` logs one warning naming `state/telemetry` on `Stderr`, creates nothing for a missing `--factory`, and never alters the command's exit status or standard output.
- **Multi-worktree `walden.approve` span (`R8.AC2`).** Spool record version 1 carries a single `worktree` and `commit_sha` string attribute; for a multi-worktree item, `factory approve` records the failing worktree on refusal/error or the first worktree in sorted repo order on success (identical to single-worktree behavior for single-repo items).

## Verification Plan

Verification runs at three levels, with no whole-suite runs inside individual task proofs (the full suite runs once at integration):

1. **Unit, package, and contract tests (inner loop, `go test -count=1 -v -run ...`):**
   - `internal/git`: tests for `ShortHead`, `StatusPorcelain` (clean, modified, staged, deleted, untracked), `TrackedFiles`, `LastCommitForPath`, `RevListCount`, and `DiffNamesExcluding` (verifying `.git/index` mtime is unchanged).
   - `internal/walden`: contract tests for `CLI.ReleaseCheck`, `CLI.Validate` (verifying `CI=true` and `validate <feature> --all --json`), `CLI.Version`, and `CLI.LookPath` (including `ErrUnavailable` on empty `PATH`), plus `internal/walden/waldentest` tests for the extended `Fake`.
   - `internal/checks`:
     - `ValidFeatureName` and `ValidVersion` boundary cases;
     - `Preflight` tests covering clean worktree, other-user example paths, dirty worktree (modified/staged/deleted/untracked, > 8 paths, continues remaining checks), local paths (`$HOME`, `<factory>`, `<real-factory>`, `<factory-base>/`, `/home/<user>`, `/Users/<user>`, binary NUL skip, > 20 hits + `…`, 220-byte truncation), `bin/<name>` token boundaries and tracked/skill exceptions (including self-check of the repository's tracked files), missing/non-dir/non-git/empty-git exit 2, read-only & lock-free execution under `flock` (disabled and enabled telemetry), Walden evidence (`--all` with no specs, named features, `--all` with features, stale evidence with post-evidence commit/file diff, unknown feature, `ErrUnavailable` exit 2), and `checks/*.delivery.sh` (C-locale order, `ROOT`/`pwd`/args/`/dev/null` stdin, hidden & `.status.sh` ignored, exit 1 reason/300 B/11 lines/220 B/more count/stderr/silent/controls/20 KB/non-UTF-8, broken symlink & dir & exit 2/7/126/127 unchecked exit 2, finding precedence exit 1 over unchecked, background child non-blocking + zero leftover temp files in `TMPDIR`);
     - `ValidateCI` tests covering missing `.walden/specs`, workflow pin discovery in sorted lexical relative-path order, cache hit vs miss, explicit `<version>` override, `GoInstaller` offline contract test with stub `go` script (`GOBIN`, `GOFLAGS=-mod=mod`, `.log`), fallback on missing pin / `ErrGoUnavailable` / install error with `NOT the CI's version` warning, unavailable fallback exit 2, `.walden/specs/*/` sorted validation skipping plain files with `CI=true`, 12-line failure cap, summary line inside and outside git (`?`), invalid worktree/version exit 2, and read-only & lock-free execution under `flock`;
     - `telemetry_test.go`: tests covering disabled telemetry no-op (unset, `factory.env` overridden by empty env var, `OTEL_SDK_DISABLED=true`, `R8.AC1`), `delivery.preflight` spool spans for exit 0/1/2 via env and `factory.env` with `item` and `factory.item.id` resolved solely from `board/events.jsonl` (ignoring conflicting `board/STATUS.md`) and omitted for `_integration`/external repos (`R8.AC4`), no span on rejected arguments (`R8.AC5`), unwritable `state/telemetry` warning preserving exit status and stdout (`R8.AC6`), concurrent whole-line appends under `-race` (`R8.AC7`), and a contract test parsing emitted lines with `internal/telemetry.ParseLine` and exporting through `internal/telemetry.ExportPass` (with `Options.Sources: []telemetry.Source{}`) against `telemetrytest.NewCollector(t)` (`C6`).
   - `internal/cli`:
     - `internal/cli/approve_checks_test.go`: delegated `spec` approval (`R1.AC1`–`R1.AC10`), round 0 & worktree guards for `spec` and `assistant` reading solely from `board/events.jsonl` via `internal/round` (`R2.AC1`–`R2.AC10`), and `walden.approve` telemetry spans (`R8.AC1`, `R8.AC2`, `R8.AC3`, `R8.AC6`);
     - `internal/cli/checks_test.go`: CLI wiring for `factory preflight` and `factory validate-ci`, `--help`/`-h`, wrong calls exit 2, `factory --help` and `factory help <role>` for all 6 roles, any-pane/foreign-pane/no-pane access with zero Herdr calls (`R7.AC1`–`R7.AC4`), and CLI `delivery.preflight` rejected-argument no-span check (`R8.AC5`);
     - Updated stage-1 tests `TestCommands_R2_AC4_OnlyTheAssistant` (`merge_test.go`), `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun`, and `TestCommands_R12_AC2_TheCommandToRunInstead` (`help_test.go`).
2. **Built-binary end-to-end test (`internal/cli`, checkpoint):**
   - `TestChecks_EndToEnd_Binary`: builds `./cmd/factory` into `t.TempDir()`, exercises `factory approve` (as holding `spec` with `--feature`), `factory preflight` (clean, dirty, local-path leak, real `checks/*.delivery.sh`, and stub `walden` on `PATH` with stale evidence), and `factory validate-ci` (workflow pin + cached binary + stub `walden` verifying `CI=true`), verifying read-only tree snapshots (disabled telemetry), valid `walden.approve` and `delivery.preflight` spool spans (enabled telemetry), and exit codes 0, 1, and 2.
3. **Static hygiene guards:**
   - `gofmt -l .` clean, `go vet ./...` passes, stdlib-only check via `go list -deps`, no tracked binary, no private paths, and any fail-safe test deadline marked `// clock-bound`.

### Testability Matrix

**Mode:** review of the drafted design. **Language and tooling:** Go 1.22 (stdlib only; `testing`, `t.TempDir()`, `t.Setenv()`, `internal/clocktest`, `internal/herdr/herdrtest`, `internal/walden/waldentest`). **Footprint:** `internal/cli/approve.go`, `internal/cli/cli.go`, `internal/cli/commands.go`, `internal/cli/perm.go`, `internal/cli/help.go`, `internal/cli/help_test.go`, `internal/cli/merge_test.go`, `internal/cli/harness_test.go`, `internal/git/git.go`, `internal/git/git_test.go`, `internal/walden/walden.go`, `internal/walden/walden_test.go`, `internal/walden/waldentest/fake.go`, plus new package `internal/checks` and new CLI files `internal/cli/preflight.go`, `internal/cli/validate_ci.go`.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | `factory approve A design` from `wf-spec` pane while `wf-spec` holds `tasks` after clean round 0 of `design` | `waldentest.Fake.Approvals()`, appended event, `HEAD`, exit code | Exit 0, `Approve` called per worktree, `actor == "wf-spec"`, `ref == round0.Seq`, `HEAD` unchanged | example | inner loop | `walden.Client` seam (existing) |
| `R1.AC2` | `factory approve A design` from `wf-spec` pane when `A` has no open step, is held by `wf-reviewer`, or held by `wf-spec2` | Exit code, stderr, `waldentest.Fake.Calls()`, log bytes | Exit 1, stderr names holder / no open step and `factory show A`, 0 Walden calls, unchanged log | example | inner loop | none |
| `R1.AC3` | `factory approve A design` from panes of `orchestrator`, `implementer`, `reviewer`, `tester`, and unlisted agent | Exit code, `waldentest.Fake.Calls()`, log bytes | Exit 1, 0 Walden calls, unchanged log | example | inner loop | none |
| `R1.AC4` | `factory approve A design` from pane absent in `panes.tsv` while `herdrtest.Fake` reports `wf4-spec` in it | Exit code, stderr, `waldentest.Fake.Calls()`, log bytes | Exit 1, stderr names `wf4-spec` and `state/panes.tsv`, 0 Walden calls, unchanged log | example | inner loop | `herdr.Client` seam (existing) |
| `R1.AC5` | `factory approve A design --by operator` from holding `wf-spec`, then from `assistant` with open approval question | Exit code, `waldentest.Fake.Calls()`, log events | Exit 1 / 0 Walden calls / unchanged log for `wf-spec`; exit 0 / `by == "operator"` for `assistant` | example | inner loop | none |
| `R1.AC6` | `factory approve A design` with open approval question from holding `wf-spec`, then on fresh fixture from `assistant` | Appended event types, question state, `herdrtest.Fake.Sent()` | Only `approval`, open question, 0 prompts for `wf-spec`; `approval` + `question.answered` + orchestrator prompt for `assistant` | example | inner loop | `herdr.Client` seam (existing) |
| `R1.AC7` | Revision item `M` (no `feature`) with `feat-one` and `feat-two` in round 0; approve `--feature feat-one`, `--feature feat-two`, repeat `--feature feat-one` | `waldentest.Fake.Approvals()`, appended events | First approves/records `feat-one`, second `feat-two`, repeat appends nothing and makes 0 Walden calls | example | inner loop | `walden.Client` seam (existing) |
| `R1.AC8` | `factory approve A design --feature ""`, `--feature -bad`, `--feature a/b`, `--feature bad-`, `--feature a--b` | Exit code, stderr, `waldentest.Fake.Calls()`, log bytes | Exit 2, usage on stderr, 0 Walden calls, unchanged log | example | inner loop | none |
| `R1.AC9` | `factory approve M tasks` without `--feature` on item `M` added with no `feature` | Exit code, stderr, `waldentest.Fake.Calls()`, log bytes | Exit 1 naming `M` and `--feature`, 0 Walden calls, unchanged log | example | inner loop | none |
| `R1.AC10` | Successful `factory approve A design` from `wf-spec` and from `assistant` (and idempotent repeat) | Stdout | Names `A`, feature, `design`, and that nothing was committed | example | inner loop | none |
| `R2.AC1` | `factory approve A design` with `board/STATUS.md` and `board/A-*.md` absent or holding conflicting round 0 lines | Exit code and appended event | Outcome matches `board/events.jsonl` solely | example | inner loop | none |
| `R2.AC2` | Items with `wt/app/_main`, `wt/app/_integration`, `../outside`, and valid worktree under symlinked factory across all 3 phases for `spec` and `assistant` | Exit code, `waldentest.Fake.Calls()`, log bytes | Exit 1 / 0 Walden calls / unchanged log on all bad worktrees and phases; exit 0 under symlinked factory | example | inner loop | none |
| `R2.AC3` | `factory approve A requirements` from holding `wf-spec` with zero `review.round` events | Exit code, `waldentest.Fake.Approvals()`, appended event | Exit 0, `Approve` called, `approval` has `ref == nil` | example | inner loop | none |
| `R2.AC4` | Round 0 on `requirements` with 1 major, then clean round 0 + committed body edit, then clean round 0 on current text | Exit code, `waldentest.Fake.Calls()`, log bytes | Exit 1 / 0 Walden calls while failing or stale; exit 0 after clean round 0 on current text | example | inner loop | none |
| `R2.AC5` | `design`/`tasks` with missing round 0, round 1/delta only, 1 blocker, 1 major, missing repo, unknown SHA | Exit code, `waldentest.Fake.Calls()`, log bytes | Exit 1, 0 Walden calls, unchanged log for all 6 cases | example | inner loop | none |
| `R2.AC6` | Missing `requirements.md` on disk without round 0, and with round 0: uncommitted doc in `HEAD`, uncommitted body edit in `design.md`, committed body edit in `requirements.md` after round 0, `tasks.md` absent from round 0 commit | Exit code, stderr, `waldentest.Fake.Calls()`, log bytes | Exit 1 naming offending document, 0 Walden calls, unchanged log | example | inner loop | none |
| `R2.AC7` | Uncommitted/committed front-matter-only changes, commit to `README.md`, and edit inside unclosed front matter | Exit code and appended event | Exit 0 for front-matter-only and `README.md`; exit 1 for unclosed front matter edit | example | inner loop | none |
| `R2.AC8` | `waldentest.Fake` with `StatusFails`, `Omit`, and `Silent` + `clocktest.Clock` advancing 30 s (`// clock-bound`) | Exit code, stderr, `waldentest.Fake.Approvals()`, log bytes | Exit 2 naming worktree, 0 `Approve` calls, unchanged log | example | inner loop | `walden.Client` + `After` seams (existing) |
| `R2.AC9` | 2-repo item with `waldentest.Fake.Refuses` on second worktree, `--feature feat-one` (and `--by operator`) | Exit code, stderr, log bytes | Exit 1 naming first worktree and rerun command preserving `--feature`/`--by`, unchanged log | example | inner loop | `walden.Client` seam (existing) |
| `R2.AC10` | Clear `Refuses` after `R2.AC9` and rerun `factory approve A design --feature feat-one` | `waldentest.Fake.Approvals()`, appended event | `Approve` called only on second worktree; 1 `approval` event recording both worktrees | example | inner loop | `walden.Client` seam (existing) |
| `R3.AC1` | `factory preflight <wt>` on clean repo with `/home/herdr/...` and `/Users/you/...` | Exit code, stdout, `waldentest.Fake.Calls()` | Exit 0, 0 Walden calls, `<top> @ <short-sha>: no local path in <N> tracked files; the evidence was not checked` | example | inner loop | none |
| `R3.AC2` | Modified, staged, deleted tracked files and untracked file (including > 8 dirty paths alongside local-path hit) | Exit code, stdout | Exit 1, `REFUSED uncommitted:` with count and up to 8 paths, remaining checks still reported | example | inner loop | none |
| `R3.AC3` | Tracked files with `$HOME/...`, `<factory>/...`, `<real-factory>/...`, `../<factory-base>/...`, `/home/<user>/...`, `/Users/<user>/...`, binary NUL + `$HOME`, `/home/other/...`, 25 hits + > 220 B line | Exit code, stdout | Exit 1 with `REFUSED local paths:`, sorted `file:line:` hits (max 20 + `…`, <= 220 B); exit 0 for binary & other user | example | inner loop | `Home` / `User` config fields (accepted) |
| `R3.AC4` | Factory `bin/` files tested against ordinary repo, repo tracking `bin/tool.sh`, skill repo (`SKILL.md` + `cmd/factory/main.go` without `scripts/factory-init.sh`), `SKILL.md` without `cmd/factory/` (refused), legacy `scripts/factory-init.sh` skill repo, untracked `bin/helper.sh`, absolute `<factory>/bin/tool.sh`, longer identifiers | Exit code, stdout | Exact exit 0/1 and `REFUSED local paths: 1 line` per case | example | inner loop | none |
| `R3.AC5` | `factory preflight` on missing path, regular file, non-git dir, and `git init` repo with 0 commits | Exit code, stderr | Exit 2 naming the problem on stderr | example | inner loop | none |
| `R3.AC6` | Passing, refused, and failed `factory preflight` (with telemetry disabled and with telemetry enabled) while test holds `flock` on `state/events.lock` | Non-blocking return and file path/size/mtime snapshots of `<wt>` and `<factory>` | Identical `<wt>` and `<factory>` snapshots when disabled; identical `<wt>` snapshot and only `state/telemetry/events.jsonl` touched in `<factory>` when enabled | example | inner loop | none |
| `R4.AC1` | `factory preflight <wt> --all` on repo without `.walden/specs` and with empty `.walden/specs` | Exit code, stdout, `waldentest.Fake.Calls()` | Exit 0, 0 Walden calls, `no Walden feature in this repository` | example | inner loop | `walden.Client` extension (accepted) |
| `R4.AC2` | `factory preflight <wt> feat-a` and `--all` with fake Walden OK; plus `walden.CLI.ReleaseCheck` with stub script | Exit code, stdout, recorded calls/cwd/argv | `release check feat-a` / `release check` in `<top>`, `walden release check: RELEASABLE for ...` | contract | inner loop | `walden.Client` extension (accepted) |
| `R4.AC3` | Commit `docs/running.md` after `.walden/evidence/feat-a.json` with fake Walden exiting 1 (`Summary: NOT RELEASABLE`, `evidence=FAIL`); plus unknown feature error | Exit code, stdout | Exit 1, `REFUSED evidence:`, `<feat-a>: its evidence is of <sha>; 1 commit(s) after it changed 1 file(s): docs/running.md`, guidance line; error line for unknown feature | example | inner loop | `walden.Client` extension (accepted) |
| `R4.AC4` | `factory preflight <wt> feat-a` and `--all` (with feature) when `walden` unavailable (`Fake{Unavailable: true}` and CLI empty `PATH`) | Exit code, stderr | Exit 2, stderr names `walden` | example | inner loop | `walden.Client` extension (accepted) |
| `R4.AC5` | `factory preflight <wt> feat-a --all`, `factory preflight <wt> -- -bad`, `factory preflight <wt> a/b` | Exit code, stderr, `waldentest.Fake.Calls()`, delivery marker | Exit 2 with usage on stderr, 0 Walden calls, 0 delivery checks | example | inner loop | none |
| `R5.AC1` | `Beta.delivery.sh`, `alpha.delivery.sh`, `gamma.delivery.sh`, `.hidden.delivery.sh`, `other.status.sh`, stdin reader, `$ROOT`/`pwd`/`$*` echo | Exit code, stdout, marker files | Exact order `Beta alpha gamma`, `$ROOT`/`<top>`/args verified, hidden & `.status.sh` skipped, summary clause iff checks exist | example | inner loop | none |
| `R5.AC2` | Exit-1 checks: 15 lines, stderr-only, silent, 400 B line, `\351` non-UTF-8 + `\033[31m`, > 20,000 B | Exit code, stdout | `REFUSED <name>:`, 300 B reason / default reason, 11 detail lines <= 220 B, `and 3 more line(s)`, controls stripped, 20 KB cap, non-UTF-8 safe | example | inner loop | none |
| `R5.AC3` | Broken symlink `gone.delivery.sh`, dir `dir.delivery.sh`, checks exiting 2, 7 (6 stderr lines), 126, 127 | Exit code, stdout, stderr | Exit 2, stderr reports each check + <= 4 sanitized lines, stdout names unchecked checks | example | inner loop | none |
| `R5.AC4` | Exit-7 delivery check alongside exit-1 delivery check (and alongside dirty worktree / local path) | Exit code, stdout, stderr | Both reported, exit 1 with `REFUSED, <N> finding(s)` | example | inner loop | none |
| `R5.AC5` | Delivery check spawning `sleep 60 &` holding stdout/stderr and exiting 0, with `t.Setenv("TMPDIR", scratch)` | Return without blocking, exit code, `os.ReadDir(scratch)` | Exit 0 immediately, 0 leftover temp files (platform control: `TMPDIR`) | example | inner loop | none |
| `R6.AC1` | `factory validate-ci <wt>` on directory lacking `.walden/specs` | Exit code, stdout, fake `Installer` & `walden` calls | Exit 0, `no .walden/specs`, 0 install and 0 validate calls | example | inner loop | none |
| `R6.AC2` | Workflow pin in sorted relative-path order (miss then hit), explicit `v0.17.0`; plus `GoInstaller` with stub `go` script | Recorded `Installer` calls, `waldentest.Fake` `Binary`, stub `go` env/argv/`.log` | Installs `pkg@ver` with `GOBIN` & `GOFLAGS=-mod=mod` and `.log`; second call reuses cache; explicit version overrides | contract | inner loop | `checks.Installer` seam (accepted) |
| `R6.AC3` | Missing pin, `ErrGoUnavailable`, and failing `Installer` with PATH fallback `walden` | Exit code, stderr, `waldentest.Fake.Calls()` | Stderr warns (`NOT the CI's version`; names `tools/walden-<ver>.log` on install fail), validates with fallback binary | example | inner loop | `checks.Installer` + `walden.Client` seams (accepted) |
| `R6.AC4` | No cached CI binary and `walden` unavailable (`Fake{Unavailable: true}` and CLI empty `PATH`) | Exit code, stderr | Exit 2, stderr contains `no walden binary available` | example | inner loop | `walden.Client` extension (accepted) |
| `R6.AC5` | `.walden/specs/` with `alpha` (valid), `beta` (invalid, 20 lines), `gamma` (invalid), `notes.txt` (file), inside and outside git; plus `walden.CLI.Validate` stub script | Exit code, stdout, recorded `CI=true` & argv | Order `alpha`/`beta`/`gamma`, `notes.txt` skipped, `CI=true`, <= 12 lines per fail, summary (`?` outside git), exit 1 / 0 | contract | inner loop | `walden.Client` extension (accepted) |
| `R6.AC6` | Missing path, regular file as `<wt>`, versions `""`, `../evil`, `.`, `..`, `a/b`, `-flag` | Exit code, stderr, `Installer` & `walden` calls | Exit 2 on stderr, 0 install and 0 validate calls | example | inner loop | none |
| `R6.AC7` | `factory validate-ci` while test holds `flock` on `state/events.lock` | Non-blocking return and `<wt>` path/size/mtime snapshot | Identical `<wt>` snapshots before and after | example | inner loop | none |
| `R7.AC1` | `--help` and `-h` on `approve`, `preflight`, `validate-ci` | Exit code, stdout, stderr, folder/worktree snapshots | Exit 0, `usage: factory ...` on stdout, empty stderr, unchanged files | example | inner loop | none |
| `R7.AC2` | `factory --help` and `factory help <role>` for all 6 roles + `--help` on every example | Stdout and exit codes | `preflight` & `validate-ci` in all 6 roles; `approve` in `spec` (no `--by`) and `assistant` (with `--by`), omitted from other 4; all examples pass `--help` | example | inner loop | none |
| `R7.AC3` | `factory preflight` and `factory validate-ci` from `pSpec`, foreign pane `"w9:p9"`, and `noPane` | Exit codes, `herdrtest.Fake.Calls()` | Exit 0 on valid inputs and 0 Herdr calls | example | inner loop | `herdr.Client` seam (existing) |
| `R7.AC4` | Unknown flags, missing args, extra args on `approve`, `preflight`, `validate-ci` | Exit code, stdout, stderr, folder/worktree snapshots | Exit 2, `usage: factory ...` on stderr, empty stdout, unchanged files | example | inner loop | none |
| `R8.AC1` | `factory approve` and `factory preflight` with endpoint unset, `factory.env` endpoint overridden to `""` in env, and `OTEL_SDK_DISABLED=true` | `state/telemetry/` existence and contents | `state/telemetry/` untouched / absent, 0 processes started, 0 network requests | example | inner loop | none |
| `R8.AC2` | `factory approve` with telemetry enabled (env and `factory.env`) for exit 0 (approved), exit 1 (major in round 0), exit 2 (failing `walden status`), and unknown item | `state/telemetry/events.jsonl` JSON lines + `internal/telemetry.ParseLine` | 1 valid spool v1 `walden.approve` line per call with exact `start <= end`, non-zero 16-hex `span_id`, `status`, `exit_code`, `approve.outcome`, `walden.phase`, `walden.feature`, `approve.reason` on exit 1, `worktree`, full `commit_sha`, and `item`/`factory.item.id` (omitted on unknown item) | contract | inner loop | `cli.Env.Now` (existing) |
| `R8.AC3` | `factory approve` with telemetry enabled given missing args, `--help`, `--unknown`, phase `bogus`, `--feature -bad`, `--by nope` | `state/telemetry/events.jsonl` | Absent or unchanged (0 `walden.approve` lines appended) | example | inner loop | none |
| `R8.AC4` | `factory preflight` with telemetry enabled (env and `factory.env`) for exit 0 (clean), exit 1 (2 findings, `feat-a feat-b`), exit 2 (`--all`, delivery check exit 3), item worktree with conflicting `board/STATUS.md`, and `_integration`/external repo | `state/telemetry/events.jsonl` JSON lines + `internal/telemetry.ParseLine` / `ExportPass` (`Sources: []`) | 1 valid spool v1 `delivery.preflight` line per call with exact `start <= end`, non-zero 16-hex `span_id`, `status`, `exit_code`, `delivery.outcome`, `delivery.findings`, `delivery.features`, `worktree`, full `commit_sha`, and `item`/`factory.item.id` from `board/events.jsonl` only (omitted for `_integration`/external repo) | contract | inner loop | `PreflightOptions.Now` (accepted) |
| `R8.AC5` | `factory preflight` with telemetry enabled given no args, `--help`, `--unknown`, `<wt> feat-a --all`, `<wt> a/b` | `state/telemetry/events.jsonl` | Absent or unchanged (0 `delivery.preflight` lines appended) | example | inner loop | none |
| `R8.AC6` | `factory approve` and `factory preflight` (passing and refused) with telemetry enabled and `state/telemetry` replaced by a regular file | Exit code, stdout, stderr | Identical exit code and stdout as disabled telemetry; stderr has 1 warning line naming `state/telemetry` | example | inner loop | none |
| `R8.AC7` | Concurrent goroutines calling `EmitSpan` / `Preflight` on the same factory folder under `go test -race` | Every line of `state/telemetry/events.jsonl` | Exact expected line count, every line valid JSON spool record v1 ending in `\n` with zero interleaving | property | inner loop | none |

#### Gap lines

- `R3.AC3`: controllability gap on ambient `$HOME` and current username. Proposed change: accept `Home` and `User` fields on `internal/checks/preflight.go#PreflightOptions` (defaulting to `os.Getenv("HOME")` and `os.Getenv("USER")` / `user.Current().Username`), alongside `t.Setenv` in CLI tests. **Accepted.**
- `R4.AC1`–`R4.AC4`, `R6.AC3`–`R6.AC5`: controllability gap on external `walden` binary availability, release-check verdicts, `CI=true` validation, and version output. Proposed change: extend `internal/walden/walden.go#Client` with `ReleaseCheck`, `Validate`, `Version`, `LookPath`, and `ErrUnavailable`, implement them in `internal/walden/walden.go#CLI` (verified by offline stub-script contract tests in `internal/walden/walden_test.go`) and `internal/walden/waldentest/fake.go#Fake`. **Accepted.**
- `R6.AC2`, `R6.AC3`: controllability gap on `go install` and network access. Proposed change: introduce `internal/checks/validate.go#Installer` interface and `GoInstaller` adapter (verified by an offline stub-`go` contract test), injected via `internal/checks/validate.go#ValidateCIOptions.Installer` and `internal/cli/cli.go#Env.GoInstaller`. **Accepted.**
- `R8.AC4`: controllability gap on wall-clock timestamps in `checks.Preflight`. Proposed change: add `Now func() time.Time` (nil: `time.Now`) on `internal/checks/preflight.go#PreflightOptions`, forwarded from existing `internal/cli/cli.go#Env.Now`. **Accepted.**
- Characterization check: `internal/cli/approve.go`, `internal/cli/perm.go`, `internal/cli/help.go`, `internal/walden/walden.go`, and `internal/git/git.go` are all already exercised by `approve_test.go`, `help_test.go`, `merge_test.go`, `walden_test.go`, and `git_test.go` (verified by `rg`); no untested existing symbol is modified.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `internal/cli/approve.go` (`spec` holder check, `--feature`, `--by` guard, confirmation output, skipping `answerQuestions`/`promptOrchestrator` for `spec`), `internal/cli/perm.go`, `internal/checks/validate_input.go#ValidFeatureName`; `internal/cli/approve_checks_test.go` (`R1.AC1`–`R1.AC10`) |
| `R2` | `internal/cli/approve.go` (`roundpkg.Open`/`ReadLog`/`RequireClean`, `ownWorktree`, `readByTheReviewer`, `walden` 30 s status check & partial rerun); `internal/cli/approve_checks_test.go` (`R2.AC1`–`R2.AC10`) |
| `R3` | `internal/checks/preflight.go` (clean worktree, pure-Go tracked-file local-path & `bin/<name>` scanning), `internal/git/git.go` (`--no-optional-locks` helpers); `internal/checks/preflight_test.go` (`R3.AC1`–`R3.AC6`) |
| `R4` | `internal/checks/preflight.go` (`.walden/specs` check, `walden.Client.ReleaseCheck`, `afterEvidence` diff), `internal/walden/walden.go`, `internal/cli/preflight.go` (`--all` vs feature arg validation); `internal/checks/preflight_test.go` & `internal/walden/walden_test.go` (`R4.AC1`–`R4.AC5`) |
| `R5` | `internal/checks/delivery.go` (C-locale order, `bash`, `ROOT`, `<top>` cwd, `/dev/null` stdin, temp `*os.File` capture, raw-byte sanitizer, exit 0/1/other precedence); `internal/checks/delivery_test.go` (`R5.AC1`–`R5.AC5`) |
| `R6` | `internal/checks/validate.go` (`.walden/specs` check, workflow pin walk, `tools/walden-<ver>` cache, `Installer`/`GoInstaller`, PATH fallback, `CI=true` validation loop, summary line), `internal/checks/validate_input.go#ValidVersion`, `internal/cli/validate_ci.go`; `internal/checks/validate_test.go` (`R6.AC1`–`R6.AC7`) |
| `R7` | `internal/cli/cli.go`, `commands.go`, `perm.go`, `help.go`, `preflight.go`, `validate_ci.go`, `help_test.go`, `merge_test.go`, `checks_test.go` (`R7.AC1`–`R7.AC4`) |
| `R8` | `internal/checks/telemetry.go` (`TelemetryEnabled`, `ItemOfWorktree`, `NewSpanID`, `EmitSpan`), `internal/cli/approve.go` (`walden.approve`), `internal/checks/preflight.go` (`delivery.preflight`); `internal/checks/telemetry_test.go`, `internal/cli/approve_checks_test.go`, `internal/cli/checks_test.go` (`R8.AC1`–`R8.AC7`) |
| `NFR1` | Go 1.22 stdlib only (`go.mod` no `require`), no GNU-only flags, `gofmt -l .`, `go vet ./...`, `go list -deps` |
| `NFR2` | Injected `clocktest.Clock`, `PreflightOptions.Now`, `herdrtest.Fake`, `waldentest.Fake`, `checks.Installer`, `PreflightOptions.Home`/`User`, offline stub-script contract tests, `// clock-bound` on any fail-safe deadline |
| `NFR3` | `ValidFeatureName`, `ValidVersion`, leading-`-` guard on workflow module pins, no shell interpolation, `--` separators in `git` calls |
| `NFR4` | Lock-free `--no-optional-locks` `preflight` (writing nothing in `<worktree>`, and touching only `state/telemetry/events.jsonl` in `<factory>` when telemetry is enabled) and `validate-ci` (writing only to `<factory>/tools/` on CI binary install), temp capture files in `TMPDIR` removed immediately, `approve` appends nothing to `board/events.jsonl` on exit 1/2 and commits nothing |
| `NFR5` | Fail-closed exit status in `checks.Preflight`: findings (exit 1) take precedence over unchecked delivery checks (exit 2), exit 0 only when zero findings and zero unchecked checks |
| `C1` | Reads folded log and factory real path through `internal/round` defined in `factory-status` (item A); builds on `event-log`, `factory-commands`, and `board-views` |
| `C2` | Coordinated updates to `TestCommands_R2_AC4_OnlyTheAssistant` (`merge_test.go`), `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun`, and `TestCommands_R12_AC2_TheCommandToRunInstead` (`help_test.go`) |
| `C3` | Full `checks/*.delivery.sh` contract preserved in `internal/checks/delivery.go` (`$ROOT`, cwd, positional args, `/dev/null`, exit 0/1/other, 300 B reason, 11 lines at 220 B, 20 KB cap, control stripping, no timeout, C-locale order, non-regular exit 2) |
| `C4` | Existing `scripts/approve.sh`, `scripts/preflight-delivery.sh`, `scripts/validate-ci-walden.sh`, `tests/approve.test.sh`, `tests/preflight.test.sh`, templates, roles, and docs left untouched |
| `C5` | All Herdr and Walden calls remain exclusively in `internal/herdr` and `internal/walden` with fakes; zero local paths, host names, or factory script paths in tracked files |
| `C6` | Pure-Go spool record version 1 writer in `internal/checks/telemetry.go` (delegating to `internal/spool`) reusing `round.Folder.TelemetryEnabled()` and `round.Folder.ReadLog()`, verified against `internal/telemetry.ParseLine` and `ExportPass` with no new environment variables |
