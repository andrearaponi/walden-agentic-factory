---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-12T11:39:31Z
last_modified: 2026-12-12T11:39:31Z
approved_fingerprint: sha256:246a9cd6b340d4cb1982d48f72710a9f036ea69fb74b3df2d505a1d9248dbba3
source_requirements_approved_at: 2026-12-12T10:43:49Z
source_requirements_fingerprint: sha256:1b5eb4da0a525e62271ced40e1932cfd5185b1db13c93c223061f8576f7f649b
---

# Feature Design

<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-04 -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-10, for the stage-3 revision setup-out -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-11, for the stage-4 revision telemetry-out -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-12, for the revision agents-up-serve -->

## Architecture

This feature adds one internal Go package (`internal/closing`), adds close-specific git helpers in a new file (`internal/git/close.go`), and registers `factory close` in `internal/cli`. It uses only the Go standard library (`go.mod` stays at Go 1.22 with zero `require` directives).

**Revision `setup-out` (stage 3, 2026-12-10).** Stage 3 removes `scripts/agents.py` and `scripts/worktree.sh`, replacing them with `bin/factory agents` (`factory-agents`) and `bin/factory worktree` (`factory-worktree`):
- `internal/closing/worktrees.go` updates the running-agent refusal notice (`R4.AC5`) from `agents.py remove <name>` to `bin/factory agents remove <name>`, and updates the branch-retention notice (`R4.AC10`) from `worktree.sh` to `bin/factory worktree`.
- `internal/closing/telemetry.go` updates the open Claude Code session notice (`R6.AC6`) from `agents.py remove %s` to `bin/factory agents remove %s`.
- `internal/closing/r4_r5_test.go` (`TestClose_R4_AC5_`, `TestClose_R4_AC10_`) and `internal/closing/r6_test.go` (`TestClose_R6_AC6_`) update their asserted strings to match.

**Revision `telemetry-out` (stage 4, 2026-12-11).** Stage 4 removed the Python telemetry scripts and moved the exporter and daemon into `bin/factory`, switching `internal/closing/telemetry.go` to `<f.Dir>/bin/factory telemetry stop` and `telemetry export --final` alongside in-process `spool.EmitLog` for `round.closed`.

**Revision `agents-up-serve` (2026-12-12).** Stops any running `factory serve` holding `state/serve.lock` whether telemetry is enabled or disabled (`R6.AC10`, `R6.AC11`):
- Files changed by item S:
  - `internal/closing/telemetry.go`: imports `internal/serve` (verified acyclic: `internal/closing` -> `internal/serve` -> `internal/status`, and `internal/serve` does not import `internal/closing`). In `closeTelemetry`, right after optional `round.closed` emission and BEFORE checking `daemonHoldsLock(f.Dir)`, checks `serve.ProbeServe(filepath.Join(f.Dir, "state"))` strictly read-only (never creates `state/` or `state/serve.lock`). When held, calls `serve.Stop(ctx, f.Dir, serve.StopOptions{Now: opts.Now, After: afterFn})` (bounded by `OTEL_EXPORTER_OTLP_TIMEOUT + 5s` then `SIGKILL` + `5s`). On error, prints `close: factory serve did not stop (%s)\n` on `opts.Stderr` and continues without changing stdout or exit 0 (`R6.AC11`). When `serve` was running with telemetry enabled and stopped cleanly, `state/telemetry/daemon.lock` is already unlocked so `telemetry stop` is not redundantly invoked; when a standalone telemetry daemon runs instead, `daemonHoldsLock(f.Dir)` remains `true` and runs `<f.Dir>/bin/factory telemetry stop` (`R6.AC3`); when telemetry is disabled, `state/telemetry/` stays completely untouched (`R6.AC5`, `R6.AC10`). No other production file in `internal/closing` changes.
  - `internal/closing/r6_test.go` and `internal/cli/close_test.go`: add tests for `R6.AC10` (real compiled `factory serve --detach` with scrubbed `HERDR_ENV`/`HERDR_PANE_ID`, isolated `HOME`/`XDG_STATE_HOME`/`LOCK_DIR`/`NO_PROXY=127.0.0.1`, and `FACTORY_NOTIFY_SILENT=1` stopped by `factory close` both with telemetry disabled leaving `state/telemetry/` absent and with telemetry enabled releasing `daemon.lock` cleanly before `telemetry export --final`), `R6.AC11` (held `state/serve.lock` with missing `state/serve.pid`, and held `state/serve.lock` with a reaped child PID advanced past `otlpTimeout + 5s + 5s` on `clocktest.Clock`, each printing one stderr warning naming `factory serve` with unchanged stdout and exit 0), and update `R6.AC2` to confirm exit-1/exit-2 closes leave a running `factory serve` undisturbed.
- **No shared modified files with other Queue items:** no other item in round `wf-r9` edits `internal/closing/*` or `internal/cli/close_test.go`. (Shared files of item S with F, T, O, and R are listed in `factory-serve/design.md`.)

### Package layout and boundaries

| Package / File | Responsibility | Consumed by |
| --- | --- | --- |
| `internal/round` (from item A, untouched) | Read-only factory folder loader (`Open`, `ReadLog`, `Setting`, `TelemetrySetting`, `TelemetryEnabled`, `Round`, `LockDir`, `Team`, `Panes`, `IsOver`, `ReadLockHead`, `ProcessAlive`). | `internal/closing`. |
| `internal/git/close.go` (new file in `internal/git`) | Close-specific git commands: `Fetch`, `WorktreeList`, `SymbolicRefShort`, `StatusWithUntracked`, `AheadCount`, `OverlookedCount`, `WorktreeRemove`, `DeleteBranch`. Reuses existing `TopLevel`, `Head`, `Resolve`, `Tree`, `MergeTree`, `IsAncestor` from `internal/git/git.go` without editing `git.go` (disjoint exported names from items A and C in `package git`). | `internal/closing`. |
| `internal/closing` (new package) | Round close workflow: factory/product/slug/round-mark validation, checkout discovery and path scrubbing, keeping `RETRO.md`/`PLAN.md`/`numbers.txt`, scanning and inspecting `wt/` against `board/events.jsonl` + git + locks, single Herdr check, two-run confirmation and safe worktree/branch removal, atomic `state/*` and `.open-rounds` writes, and bounded telemetry close hooks (including read-only Claude Code open-session reporting). | `internal/cli` (`factory close`). |
| `internal/cli/close.go` (new) + `commands.go`, `perm.go`, `help.go`, `help_test.go` | Registers `factory close` for `assistant` in help (`R7.AC4`), runs without caller pane rejection, wires `closing.Options` from existing `cli.Env` fields (no changes to `cli.go`), and runs `factory metrics` in-process via `cli.Main` for `numbers.txt`. | `cmd/factory`. |

Existing packages `internal/board`, `internal/eventlog`, `internal/view`, `internal/herdr`, `internal/round`, `internal/git/git.go`, and `internal/cli/cli.go` are not modified. Keeping `internal/view` untouched preserves `board-views` task 7's commit-history guard. Placing new git helpers in `internal/git/close.go` with exported names disjoint from items A and C and avoiding changes to `internal/cli/cli.go` eliminates merge conflicts and symbol collisions with items A and C.

### Git helpers (`internal/git/close.go`)

New exported functions in `package git` (no shell invocation; all non-interactive with `GIT_TERMINAL_PROMPT=0` and `/dev/null` stdin):

```go
package git

func Fetch(ctx context.Context, dir, remote string) error
func WorktreeList(dir string) ([]string, error)
func SymbolicRefShort(dir, ref string) (string, error)
func StatusWithUntracked(dir string, ignored bool) ([]string, error)
func AheadCount(dir, base string) (int, error)
func OverlookedCount(dir string) (int, error)
func WorktreeRemove(checkout, path string) error
func DeleteBranch(checkout, branch string) error
```

Key behaviors of `internal/git/close.go`:

1. `Fetch(ctx, dir, remote)` runs `git -C <dir> fetch -q -- <remote>` with `Stdin: nil` (`/dev/null`), `Env: append(os.Environ(), "GIT_TERMINAL_PROMPT=0")`, and `SysProcAttr: &syscall.SysProcAttr{Setpgid: true}`. On `ctx.Done()`, it kills the process group (`syscall.Kill(-pid, syscall.SIGKILL)`) and reaps the child so no hanging fetch process survives (`R3.AC2`, `R3.AC3`, `NFR3`).
2. `WorktreeList(dir)` runs `git -C <dir> worktree list --porcelain` and returns every path from lines starting with `"worktree "` in porcelain order (element `0` is the main operator checkout).
3. `SymbolicRefShort(dir, ref)` runs `git -C <dir> symbolic-ref -q --short <ref>`, returning `("", ErrNotFound)` on exit 1 (missing `refs/remotes/<remote>/HEAD` or detached `HEAD`).
4. `StatusWithUntracked(dir, ignored)` runs `git -C <dir> status --porcelain --untracked-files=normal` (adding `--ignored` when `ignored` is true). It trims only the trailing newline and preserves leading status columns on every non-empty line, overriding any `status.showUntrackedFiles=no` config (`R3.AC5`, `R3.AC9`). Named distinctly from item C's `StatusPorcelain(dir string)` in `internal/git/git.go`.
5. `AheadCount(dir, base)` runs `git -C <dir> rev-list --count <base>..HEAD` and parses the non-negative count.
6. `OverlookedCount(dir)` runs `git -C <dir> ls-files -v` and counts lines whose first byte is `'S'` (`skip-worktree`) or lowercase ASCII `'a'..'z'` (`assume-unchanged`) (`R3.AC5`).
7. `WorktreeRemove(checkout, path)` runs `git -C <checkout> worktree remove -- <path>` without `--force` (`R4.AC8`, `NFR3`).
8. `DeleteBranch(checkout, branch)` runs `git -C <checkout> branch -q -D -- <branch>` (`R4.AC10`).

### Close engine (`internal/closing`)

```go
package closing

type Options struct {
	Product        string                                                // from --product; empty falls back to state/origin
	RemoveMerged   bool                                                  // from --remove-merged
	Now            func() time.Time                                      // nil: time.Now
	After          func(time.Duration) <-chan time.Time                  // nil: time.After
	Zone           *time.Location                                        // nil: view.MachineZone()
	Herdr          herdr.Client                                          // nil: herdr.CLI{}
	HerdrEnv       bool                                                  // true only when HERDR_ENV == "1"
	Metrics        func(ctx context.Context, dir string) (string, error) // nil: returns error
	Fetch          func(ctx context.Context, dir, remote string) error   // nil: git.Fetch
	WorktreeRemove func(checkout, path string) error                     // nil: git.WorktreeRemove
	Stdout         io.Writer                                             // nil: io.Discard
	Stderr         io.Writer                                             // nil: io.Discard
}

type Result struct {
	Round    string
	Product  string
	KeptDir  string
	Needed   int // still needed
	Unneeded int // not needed and still there (total unneeded minus Removed)
	Removed  int // removed in this run
}

func Run(ctx context.Context, dir string, opts Options) (*Result, error)
func SlugOf(name string) string
func HasAction(retro string) bool
```

#### Step-by-step execution pipeline in `closing.Run`

1. **Factory validation (`R1.AC1`):** Resolve `absDir` (`filepath.Abs(dir)`). Verify `<absDir>/team.tsv` exists as a regular file (`os.Stat` + `info.Mode().IsRegular()`) and `<absDir>/board` exists as a directory (`os.Stat` + `info.IsDir()`), then open `f, err := round.Open(absDir)`. On failure, return a refusal error naming `absDir` before creating or modifying any file and without invoking any telemetry command or writing any telemetry record.
2. **Read log once without locking (`R1.AC5`, `R3.AC6`, `R4.AC3`, `R5.AC5`):** `os.Stat` `board/events.jsonl` first; skip calling `f.ReadLog()` if `os.Stat` fails or `!info.Mode().IsRegular()` (so a FIFO or non-regular path never blocks). Otherwise call `snap, logErr := f.ReadLog()` (which acquires no `state/events.lock`). Determine `(logReadable, logReason)`:
   - missing, non-regular, or `logErr != nil` -> `logReadable = false`, `logReason = "board/events.jsonl could not be read, so no item is known to be over"`;
   - `len(snap.Report.Problems) > 0` -> `logReadable = false`, `logReason = "board/events.jsonl has invalid events (run factory log verify), so no item is known to be over"`;
   - `len(snap.Events) == 0` -> `logReadable = false`, `logReason = "board/events.jsonl is empty, so no item is known to be over"`;
   - otherwise (`>= 1` valid complete event and `0` invalid complete lines, ignoring any trailing cut line `snap.Report.Cut > 0`) -> `logReadable = true`.
   Compute `roundName := f.Round(state)` (where `state` is `snap.State` when `snap != nil && snap.State != nil`, else `nil`: `ROUND` from `factory.env` -> `log.opened` `round` -> `filepath.Base(f.Dir)`).
3. **Product and slug validation (`R1.AC2`–`R1.AC5`):**
   - Resolve `product`: use `opts.Product` when non-empty; otherwise match `(?m)^product: (.+)$` in `state/origin` (trimmed). If still empty, refuse stating `--product` is needed.
   - Verify `<product>/factory` is a directory (`os.Stat` + `info.IsDir()`), else refuse naming `product`. Normalize `product` via `filepath.Abs`.
   - Compute `slug := SlugOf(roundName)` (lowercase, replace each run outside `[a-z0-9._-]` with `-`, trim leading/trailing `-`; valid iff non-empty and starts with `[a-z0-9]`). If empty, refuse naming `roundName` and `ROUND` in `factory.env`.
4. **Round mark and conflict guard (`R1.AC6`–`R1.AC8`):**
   - Read trimmed `state/id`. Ensure `state/` exists (`os.MkdirAll`). If `mark == ""`, generate 8 random bytes via `crypto/rand.Read`, hex-encode to 16 lowercase hex chars, and atomically write `mark + "\n"` to `state/id`. Any error refuses naming `state/` or `state/id` with nothing written under `<product>`.
   - Set `kept := filepath.Join(product, "rounds", slug)`. If `kept` exists as a directory, `os.ReadDir(kept)` is non-empty, and trimmed `<kept>/.round` does not equal `mark`, refuse naming `kept` and `ROUND` in `factory.env` without touching `kept` or writing `state/closed`.
5. **Checkout discovery and `state/close.checkouts` (`R1.AC8`, `R2.AC1`):**
   - Collect unique `(repo, path)` pairs in order from: (a) every `wt/<repo>/<name>` via `git.WorktreeList` (element 0), (b) existing `state/close.checkouts` (`repo\tpath`), and (c) every Markdown table in `PLAN.md` whose second header cell contains `"checkout"` (case-insensitive, splitting each `|`-prefixed row after stripping only a single leading `|` via `strings.TrimPrefix(line, "|")` so `|| \`/path\` |` yields an empty cell 1 -> `"a repository"`, stripping `*` and `` ` `` from cell 1, and taking the backtick-quoted or plain absolute path from cell 2 with trailing `/` stripped).
   - Atomically write `state/close.checkouts` (`repo\tpath\n`) before keeping any artifact. Any error refuses naming `state/close.checkouts` with nothing written under `<product>` and `.open-rounds` untouched.
6. **Keep artifacts and scrub local paths (`R2.AC2`–`R2.AC7`):**
   - Build `scrub(text)`: map `f.Dir`, `f.RealDir`, and any absolute path in `(?m)^Factory folder: \`([^`\n]+)\`` of `PLAN.md` (trailing `/` stripped) to `"<the folder of the round>"`; map each `(repo, path)` and `evalOrKeep(path)` to `"<the checkout of " + repo + ">"` (without overwriting existing keys); map `$HOME` with trailing `/` stripped (`strings.TrimRight(os.Getenv("HOME"), "/")`) to `"~"`. Sort keys longest-first (tie-breaking lexically), ignoring `""` and `"/"`, and apply `strings.ReplaceAll`.
   - Ensure `kept` exists (`os.MkdirAll`) and atomically write `mark + "\n"` to `<kept>/.round`.
   - For `RETRO.md` and `PLAN.md`: if readable, atomically write `scrub(text)` to `<kept>/<file>` and record `<file>` in `keptNames` (for `RETRO.md`, if `!HasAction(text)`, record the no-action notice `R2.AC5`); if absent, remove any prior `<kept>/<file>` (`os.Lstat` + `os.Remove`) and record `<file> is not in this folder: nothing of it is kept` (`R2.AC4`).
   - Call `opts.Metrics(ctx, f.Dir)`: on success, atomically write `scrub(out)` to `<kept>/numbers.txt` and add `"numbers.txt"` to `keptNames` (`R2.AC6`); on error, remove any prior `<kept>/numbers.txt` and record `numbers.txt was not kept: factory metrics failed (<last line, max 160 runes>)` (`R2.AC7`).
   - Print `close: <roundName>`, `  kept in <kept>: <keptNames>`, and each notice on `opts.Stdout`.
7. **Single Herdr check and lock holders (`R3.AC8`, `R4.AC4`–`R4.AC6`, `R6.AC6`–`R6.AC7`):**
   - Call `checkAgents(ctx, f, opts)` **once**, returning `(agentsKnown, running, recorded)`:
     - Read `panes, _ := f.Panes()`. If `len(panes) == 0`, return `(true, nil, nil)` with zero Herdr calls (`R4.AC6`).
     - `recorded` = sorted keys of `panes`. If `!opts.HerdrEnv`, return `(false, nil, recorded)` with zero Herdr calls (`R4.AC4`).
     - Run `opts.Herdr.Agents(herdrCtx)` bounded by `opts.After(20 * time.Second)` (cancelling `herdrCtx` on timeout). On error or timeout, return `(false, nil, recorded)` (`R4.AC4`).
     - Collect sorted `running` names where `a.Name != ""` and `panes[a.Name] == a.PaneID` (ignoring foreign panes and unrecorded agents, `R4.AC5`, `R4.AC6`).
   - Read live lock holders via `round.ReadLockHead(lockDir, name)` and `round.ProcessAlive(pid)` for every sorted `<name>.lock` entry in `f.LockDir()` (`R3.AC8`): whenever `ok && round.ProcessAlive(pid)` (which treats `EPERM` as alive for another user's process), map `evalOrClean(worktree) -> name`.
8. **Inspect `wt/` and optionally remove confirmed worktrees (`R3.AC1`–`R3.AC10`, `R4.AC1`–`R4.AC10`):**
   - Scan `wt/<repo>/<name>` in sorted `<repo>` and `<name>` order (entering `<repo>` whenever `os.Stat` is a directory, including symlinked `<repo>`, and including `<name>` whenever `os.Stat` is a directory or `os.Lstat` is a symlink).
   - Build item-ownership index guarded by `if snap != nil && snap.State != nil` from `snap.State.Items` (never reading `board/STATUS.md`, `R3.AC6`):
     - For each item `it` in `snap.State.Items`, normalize every declared `w` in `it.Worktrees` (`clean := filepath.ToSlash(filepath.Clean(w.Path))`). A scanned worktree `(shown, repo, name)` matches `w` iff `clean == shown || (w.Repo == repo && filepath.Base(clean) == name)`.
     - Mark every worktree matched by ANY item (over or not-over) as owned (`declaredByAny[shown] = true`).
     - Collect `openItems` for every item with `!round.IsOver(it.Phase)` (`where` is `"at " + phase` or `"without a phase"` when empty).
     - Collect `lostOpenItems` for every not-over item that has at least one declared worktree matching no scanned entry under `wt/` (`R3.AC7`).
   - Read prior `state/close.list` into `listed[shown] = [2]string{tip, ignored}` (3 TAB-separated fields).
   - `mayRemove := opts.RemoveMerged && logReadable && agentsKnown && len(running) == 0`.
   - For each worktree `(shown, repo, name, path)`:
     - Check (a) `filepath.EvalSymlinks(path) == filepath.Join(f.RealDir, "wt", repo, name)` (link check, `R3.AC1`); (b) `git.TopLevel(path)` resolves to `realPath` (git worktree check, `R3.AC1`); (c) `<path>/.git` is not a directory (standalone repo check, `R3.AC1`).
     - On first valid git worktree of `repo`, run `opts.Fetch(fetchCtx, path, remote)` (with `remote := f.Setting("REMOTE")` or `"origin"`, bounded by `opts.After(60 * time.Second)`). On error/timeout, print one warning line naming `repo` and `remote` and continue with local refs (`R3.AC2`, `R3.AC3`).
     - Resolve `base` via `git.SymbolicRefShort(path, "refs/remotes/"+remote+"/HEAD")` and verify `git.Resolve(path, base)` (`R3.AC4`).
     - Check uncommitted/untracked (`git.StatusWithUntracked(path, false)`), `tip` (`git.Head`), `ahead` (`git.AheadCount`), `overlooked` (`git.OverlookedCount`), and squash when `ahead > 0`: call `mergedTree, conflicts, err := git.MergeTree(path, base, "HEAD")` and `baseTree, treeErr := git.Tree(path, base)`, counting the commits as squashed into `<base>` **only** when `err == nil && len(conflicts) == 0 && treeErr == nil && baseTree != "" && mergedTree == baseTree` (`R3.AC5` — modify/delete conflicts where `git merge-tree` exits 1 with `mergedTree == baseTree` and non-empty `conflicts` stay needed).
     - Check log ownership: if `strings.HasPrefix(name, "_")` and `len(openItems) > 0`, stay naming open item count (`R3.AC6`); else if matched by a not-over item, stay naming its ID and phase (`R3.AC6`); else if `!declaredByAny[shown]` and `len(lostOpenItems) > 0`, stay naming the first lost not-over item (`R3.AC7`).
     - Check live lock holder `locks[realPath]` (`R3.AC8`).
     - If any reason applies, print `  <shown>: stays. <reasons>` and increment `needed`.
     - Otherwise, increment `unneeded`, compute `ignored` via `git.StatusWithUntracked(path, true)` (filtering `"!! "`, stripping trailing `"/"`, up to 6 items + `, and <K> more`; falling back to `"?"` if the git call fails, `R3.AC9`).
     - Attempt removal iff `mayRemove` and `listed[shown]` matches `(tip, ignored)` (`R4.AC1`):
       - Run `removeWorktree`: look up `checkout := git.WorktreeList(path)[0]`, read `branch` (`git.SymbolicRefShort(path, "HEAD")`), run permission pre-check `stuck(path)` (`R4.AC7` — checks `syscall.Access` with POSIX `R_OK|X_OK` and `W_OK` on root and non-symlink subdirectories without following symlinks, allowing empty read-only subdirs), and if clear call `opts.WorktreeRemove(checkout, path)` without `--force` (`R4.AC8`).
       - On non-zero removal error, resolve `evalOrClean(path)` and every entry of `git.WorktreeList(checkout)` with `evalOrClean` (`filepath.EvalSymlinks` falling back to `filepath.Clean`, handling macOS `/var` -> `/private/var`) to distinguish halfway unregistration (`git took it off its list ... Remove it by hand`) from clean refusal (`nothing of it was removed`) (`R4.AC9`).
       - On successful removal, increment `removed` and delete `branch` via `git.DeleteBranch(checkout, branch)` iff `branch != ""`, `!strings.HasPrefix(name, "_")`, `branch == made` (`(<BRANCH_PREFIX>/)?<name>`), `ahead == 0`, `git.Resolve(checkout, "refs/heads/"+branch) == tip`, and `git.IsAncestor(checkout, tip, base)` (`R4.AC10`).
     - If removal was not attempted (`!mayRemove` or not on previous list / changed since, `R4.AC2`) **or** `removeWorktree` returned `false` (`stuck(path)` in `R4.AC7`, locked worktree / error in `R4.AC8`–`R4.AC9`), leave on disk and append `shown\ttip\tignored` to `nextList` so retry runs stay listed (`R5.AC1`).
   - Set `stillThere := unneeded - removed` (stored in `Result.Unneeded = stillThere`), print summary line `  worktrees of wt/: <needed> still needed, <stillThere> not needed and still there, <removed> removed` (`R3.AC10`), followed by guidance or the exact refusal-to-remove explanation (`!removing && unneeded > 0`, `removing && !logReadable`, `removing && !agentsKnown`, `removing && len(running) > 0`).
9. **Record close state and update `.open-rounds` (`R5.AC1`–`R5.AC5`):**
   - Atomically write `state/close.list` and `state/closed` (`closed: YYYY-MM-DD HH:MM` formatted with `opts.Now().In(opts.Zone)`, `product: <product>`, `kept: <kept>`). On error, refuse naming the failing file and leave `<product>/.open-rounds` unchanged (`R5.AC2`).
   - If `<product>/.open-rounds` exists (`os.ReadFile`, skipping only `fs.ErrNotExist`), remove every line whose first TAB field equals `f.Dir` or `f.RealDir` (directly or after `EvalSymlinks`), preserving all other lines, and atomically write `<product>/.open-rounds` (`R5.AC3`). On read/write error, refuse naming `<product>/.open-rounds` (`R5.AC4`).
   - Print the uncommitted-product reminder (`R2.AC8`).
10. **Telemetry close lifecycle (`R6.AC1`–`R6.AC9`):**
    Runs ONLY after step 9 succeeds (never on exit 1 or 2, `R6.AC2`), writes ONLY to `opts.Stderr` (keeping `opts.Stdout` byte-identical to telemetry-disabled runs, `R6.AC9`), and never changes exit status `0`:
    - `program := filepath.Join(f.Dir, "bin", "factory")`, `enabled := f.TelemetryEnabled()`, `otlpTimeout := parseOTLPTimeout(f.TelemetrySetting("OTEL_EXPORTER_OTLP_TIMEOUT"))` (positive integer ms, default `10000` ms).
    - If `enabled`, append `round.closed` in-process via `internal/spool.EmitLog` (landed by `script-event-hooks`, using `opts.Now` defaulting to `time.Now`, `Body: "round closed"`, `Severity: "INFO"`, `Item: ""`, integer attrs `close.worktrees.needed`, `close.worktrees.unneeded`, and `close.worktrees.removed` equal to `Result.Needed`, `Result.Unneeded`, and `Result.Removed`, printing one warning naming `state/telemetry` on `opts.Stderr` without altering exit 0 or stdout if writing fails, `R6.AC1`).
    - Probe `state/telemetry/daemon.lock` read-only (`os.OpenFile(..., os.O_RDONLY, 0)` + `syscall.Flock(fd, LOCK_EX|LOCK_NB)`, unlocking immediately if acquired; never creates the file or directory, `R6.AC3`, `R6.AC5`). If held, run `<factory>/bin/factory telemetry stop` with timeout `otlpTimeout + 15s` (process-group kill on timeout); on failure/timeout/missing (`no bin/factory`), print one warning line on `opts.Stderr` (`R6.AC4`).
    - If `!enabled`, return `nil` immediately (`R6.AC5` — zero telemetry calls when disabled and no daemon lock held).
    - Name open Claude Code sessions (`R6.AC6`, `R6.AC7`) reusing `(agentsKnown, running, recorded)` from step 7 (zero second Herdr call, zero prompts):
      - Identify Claude Code agents from `f.Team()` (`len(m.Columns) >= 3 && m.Kind == "claude" && m.Name != ""`).
      - If `!agentsKnown`: if any Claude Code agent is in `recorded`, print the single Herdr-unreachable cost warning on `opts.Stderr`, skipping session-file scanning (and still proceeding to `<factory>/bin/factory telemetry export --final` below for `R6.AC8`).
      - If `agentsKnown`: for Claude Code agents in `running`, scan direct `*.jsonl` files in the factory's Claude Code session folders (`CLAUDE_CONFIG_DIR` with leading `~`/`~/` expanded to `$HOME`, or `$HOME/.claude`, joined with `projects`, matching `f.Dir` and `f.RealDir` encoded with `[^A-Za-z0-9-]` -> `-`, prefix-matching at 200 chars) read-only using `bufio.Reader.ReadString('\n')` (no 64 KB line-length limit; processing any non-empty `line` returned alongside `io.EOF` so an EOF-terminated `cost-state` line is not dropped), parsing only lines containing `"agentName"` or `"cost-state"`, tracking newest `(modTimeNano, path)` per agent. For each running Claude Code agent whose newest file has no `"type": "cost-state"`, print one line on `opts.Stderr` naming the agent, `bin/factory agents remove <name>`, and `factory close --remove-merged`.
    - Run `<factory>/bin/factory telemetry export --final` with timeout `otlpTimeout + 5s` (`R6.AC8`) using explicit `os.Pipe()` + `Setpgid: true` + `opts.After(timeout)` (on timeout: `syscall.Kill(-pid, syscall.SIGKILL)` -> close read ends -> `wg.Wait()` -> reap; on normal exit: 50 ms read deadline -> `wg.Wait()` -> close read ends, race-free under `-race`). On failure/timeout/missing (`no bin/factory`), print one line on `opts.Stderr` naming `not all exported` and `bin/factory telemetry export` (`R6.AC9`).

#### Atomic file helper (`NFR3`)

`atomicWrite(path, text string) error` creates a temporary file in `filepath.Dir(path)` via `os.CreateTemp`, writes `text`, closes it, sets mode `0o644` (matching normal shared-repo file permissions), and renames it onto `path` via `os.Rename`, removing the temp file on any error. On both Linux and macOS, renaming a file onto an existing directory fails cleanly (`EISDIR`), satisfying `R1.AC8` and `R5.AC2`.

### CLI integration (`internal/cli`)

- `internal/cli/close.go`: defines `closeCommand`:
  - `Path: []string{"close"}`
  - `Usage: "close [--product <product-dir>] [--remove-merged] [--factory <folder>]"`
  - `Help: "Close a round: keep RETRO.md, PLAN.md, and numbers.txt, inspect wt/, and remove confirmed worktrees."`
  - Flags:
    - `--product`: `"product folder to receive kept round files (default: state/origin)"`
    - `--remove-merged`: `"remove unneeded worktrees listed by the previous run (while telemetry is enabled, open Claude Code sessions are named on stderr so their cost reaches the export of the second run after stopping the agents)"` (`R7.AC1` — keeps `factory --help` single-line while including the open-session note in `factory close --help` / `-h`).
  - `Args: [2]int{0, 0}` (`R7.AC2` rejects unknown flags, `--product` without a value, and extra positional arguments with exit 2 and usage on stderr).
  - `Run: runClose` directly (NOT wrapped in `command(...)` and NEVER calling `c.resolveActor()` or `c.caller("close")`, so any caller outside Herdr, in an agent pane, or in a foreign pane succeeds without pane rejection or spurious Herdr calls, `R7.AC4`).
  - Wires `closing.Options` solely from existing `c.Env` fields (`Now`, `After`, `Zone`, `Herdr`, `Stdout`, `Stderr`), `HerdrEnv: os.Getenv("HERDR_ENV") == "1"`, and `Metrics: runMetricsInProcess(c.Env)` which calls `Main(subEnv)` with `Args: []string{"metrics", "--factory", dir}` capturing `Stdout` and `Stderr` in-process (inheriting `c.Env.Zone`, `c.Env.Now`, `c.Env.Herdr`, `c.Env.Exe`).
  - Wraps errors returned by `closing.Run` in `Refuse("close: %v", err)` (exit 1, empty stdout, stderr message).
- `internal/cli/commands.go`: append `closeCommand` in `init()`.
- `internal/cli/perm.go`: add `"close": {assistant}` in `permissions` so `factory help assistant` lists `close` and the other five roles omit it (`R7.AC4`).
- `internal/cli/help.go`: add `{"close", "factory close"}` to `examples` (`TestCommands_R11_AC4_HelpWithExamples` verifies `factory close --help` exits 0).
- `internal/cli/help_test.go`: add `"close"` to `assistant` in `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` (note: updating `help_test.go` makes `factory-commands` evidence stale so it is re-verified at final verify, alongside A, B, C, and M).

### Shared files and merge order

| File | Also touched by | Merge order |
| --- | --- | --- |
| `internal/round/*` (from A) | Imported read-only by B, C, D | **A merges first** (D merges A before implementing) |
| `factory metrics` (`internal/cli/metrics.go`, from B) | Called in-process via `cli.Main` by `internal/cli/close.go` for `R2.AC6` | **B merges before D implements `R2.AC6` / before D is ready** (Queue order: A, B, C, D) |
| `internal/cli/commands.go`, `perm.go`, `help.go`, `help_test.go` | A, B, C, D (each adds its own command and `help_test.go` list entry) | **A merges first**, then B, C, D |
| `internal/git/close.go`, `close_test.go` | Shares `package git` namespace with A (`HeadCommit` in `git.go`) and C (`StatusPorcelain` and 5 other helpers in `git.go`) | **A merges first, then B, C, D**; D adds only new files with disjoint exported symbol names (`StatusWithUntracked`, etc.) and does not edit `git.go` or `git_test.go` |
| `internal/cli/cli.go`, `internal/herdr/herdr.go`, `internal/herdr/herdr_test.go` | A and C | **Not modified by D** (D uses existing `cli.Env` fields and existing `herdr.Client.Agents`) |
| `internal/board`, `internal/eventlog`, `internal/view` | Stage 1 (including `board-views` C4/C1 guard) | **Not modified by D** |
| Stage 1 `*_test.go` timing guards | M (`one-marker`, `// clock-bound`) | **Independent:** `internal/cli/help_test.go` has zero `time.(Second|Minute|Hour)` lines; all new D test files mark any fail-safe deadline with `// clock-bound` |
| `internal/closing/telemetry.go`, `internal/closing/{r1_r2,r6}_test.go`, `internal/cli/close_test.go` | Item H (`script-event-hooks`, merged first, migrated `round.closed` to `spool.EmitLog`), then stage-4 revision `telemetry-out` (item E) switches `--stop`/`--final` to `bin/factory telemetry stop` and `bin/factory telemetry export --final` | **X, L, H merge first, then E** |

## Options Considered

1. **Generating `numbers.txt` via in-process `cli.Main` (`factory metrics --factory <dir>`) vs importing `internal/metrics` directly vs spawning a `factory` subprocess.**
   - Chosen: `Options.Metrics` function seam in `internal/closing`, wired in `internal/cli/close.go` to in-process `Main(subEnv)` invoking `factory metrics --factory <dir>`.
   - Alternatives rejected:
     - Importing `internal/metrics` directly from `internal/closing` or `internal/cli/close.go` would couple D at compile time to B's internal Go types and force merging B before compiling even unit tests of `internal/closing`.
     - Spawning `exec.Command(os.Args[0], "metrics", ...)` fails under `go test` (where `os.Args[0]` is the test binary, not `factory`), loses injected `c.Env.Zone`, and adds needless process startup overhead.
2. **Putting D's git helpers in a new file `internal/git/close.go` vs appending to `internal/git/git.go`.**
   - Chosen: new files `internal/git/close.go` and `internal/git/close_test.go` in `package git`.
   - Alternative rejected: appending 8 functions to `internal/git/git.go`, which is also edited by A (`HeadCommit`) and C (6 `--no-optional-locks` helpers), causing avoidable 3-way merge conflicts at integration.
3. **Permission pre-check (`stuck(path)`) via stdlib `syscall.Access` vs checking `os.Stat().Mode()` permission bits.**
   - Chosen: `syscall.Access(folder, mode)` with POSIX `R_OK=4`, `W_OK=2`, `X_OK=1` (available in Go stdlib on both `linux` and `darwin/amd64` + `darwin/arm64`), matching Python's `os.access` semantics including effective/real UID, supplementary groups, and ACLs.
   - Alternative rejected: inspecting raw `info.Mode().Perm()` bits manually, which misclassifies group/other/ACL permissions and read-only mounts.
4. **Reading Claude Code session `.jsonl` files with `bufio.Reader.ReadString('\n')` vs `bufio.Scanner`.**
   - Chosen: `bufio.Reader.ReadString('\n')` with a fast substring pre-filter (`"agentName"` / `"cost-state"`).
   - Alternative rejected: `bufio.Scanner` (64 KB default token limit), which would abort with `bufio.ErrTooLong` on real Claude Code session lines carrying large tool outputs and miss later `cost-state` lines.

## Simplicity And Elegance Review

- **Zero changes to stage-1 internals and `cli.Env`.** `internal/closing` reuses `internal/round` (from A) for log folding, settings, `team.tsv` (including `Kind`), `panes.tsv`, telemetry flags, and `ReadLockHead`/`ProcessAlive`, reuses `view.MachineZone`, and needs zero new fields on `cli.Env`.
- **Single Herdr call and single log read.** `f.ReadLog()` runs once (no lock) and feeds round-name fallback, log readability (`R4.AC3`), and item ownership (`R3.AC6`, `R3.AC7`). `checkAgents` runs once and feeds both `--remove-merged` (`R4.AC4`–`R4.AC6`) and open-session reporting (`R6.AC6`, `R6.AC7`).
- **One race-free subprocess pattern.** Both `git.Fetch` and `<factory>/bin/factory telemetry stop`/`export --final` share the `Setpgid: true` + explicit pipes + `opts.After` timeout + `SIGKILL(-pid)` -> `Close()` -> `wg.Wait()` -> reap pattern proven under `go test -race` in `factory-status`, so tests exercise real OS process-group kills in milliseconds via `clocktest.Clock`.
- **No legacy stage-2 script strings.** User-facing messages and tests name `factory close` and `factory metrics` instead of legacy scripts removed in item E, keeping delivery preflight clean permanently (`C4`).

## Failure Modes And Tradeoffs

- **Corrupt or missing `board/events.jsonl` (`R4.AC3`, `R2.AC7`).** Closing still succeeds (exit 0) and keeps `RETRO.md`/`PLAN.md` and writes `state/closed`, while refusing to remove any worktree under `--remove-merged` and reporting why `numbers.txt` was not kept. Tradeoff: an operator closing a damaged round still closes it cleanly without risking accidental worktree deletion.
- **Unreachable or slow git remote (`R3.AC2`, `R3.AC3`).** `git fetch -q <remote>` is capped at 60 seconds per `<repo>` and runs at most once per `<repo>`, killing its process group on timeout and continuing with local refs after one warning line. Tradeoff: if the remote moved since the last fetch, local refs may be slightly stale; this is explicitly reported to the operator.
- **Worktree removal error halfway through git (`R4.AC7`, `R4.AC9`).** `stuck(path)` prevents the common unreadable/unwritable-directory failure before calling `git worktree remove`. If git still fails (for example due to a race or external lock), checking `git worktree list --porcelain` ensures `factory close` never falsely claims nothing was removed when git already unregistered the worktree.
- **POSIX DAC tests when run as `root` (`R4.AC7`).** On Linux/macOS, `root` (`euid == 0`) bypasses `chmod 000`/`555` restrictions (same caveat as `tests/close.test.sh`). Standard developer machines and GitHub Actions Ubuntu/macOS runners run non-root, so `R4.AC7` runs in full there.
- **Telemetry failures (`R6.AC4`, `R6.AC8`, `R6.AC9`).** Every telemetry step runs after close state and stdout are complete, writes only to `stderr`, and never alters exit status `0` or stdout. Process-group `SIGKILL` on timeout guarantees no hanging `bin/factory telemetry` child outlives `factory close`.
- **Implementation dependency on A and B (`C1`).** `internal/closing` imports `internal/round` (from A), and full `factory close` `numbers.txt` generation (`R2.AC6`) relies on `factory metrics` (from B) being registered in `internal/cli/commands.go`. Before implementing D, the implementer merges A and B's branches into `wt/walden-factory/factory-close` (both precede D in the Queue).

## Verification Plan

Verification runs at three levels, with zero whole-suite (`tests/run.sh`) runs inside individual task proofs:

1. **Package unit and contract tests (inner loop, `go test -count=1 -v -run ...`):**
   - `internal/git` (`internal/git/close_test.go`): `Fetch` (local bare remote, failing remote, fake `git` verifying `GIT_TERMINAL_PROMPT=0`, closed stdin, `-q -- <remote>`, and process-group kill on context cancel), `WorktreeList`, `SymbolicRefShort`, `StatusWithUntracked` (with `status.showUntrackedFiles=no` and `--ignored`), `AheadCount`, `OverlookedCount` (`skip-worktree` and `assume-unchanged`), `WorktreeRemove` (`-- <path>`, no `--force`, locked worktree refusal), and `DeleteBranch`.
   - `internal/closing`:
     - `R1`: missing/dir `team.tsv` and missing/file `board/` (zero files written, zero telemetry calls), `--product` vs `state/origin`, missing product, missing `<product>/factory`, invalid slugs (`"—"`, `"."`), `state/id` creation/reuse and `.round`, foreign round collision, unwritable `state/` and dir at `state/close.checkouts`.
     - `R2`: checkout discovery (git worktrees, prior `state/close.checkouts`, `PLAN.md` tables with backticks/trailing slash/empty repo `|| \`/path\` |`/non-path/other tables), scrubber (factory path, real path, `Factory folder:` line, checkouts + real paths, `$HOME` with trailing `/`, longest-first, no `/` corruption), keeping & overwriting `RETRO.md`/`PLAN.md`, deleting prior copies when missing, `HasAction`, `numbers.txt` kept and deleted on metrics failure, product uncommitted reminder.
     - `R3`: symlinked worktree, symlinked repo dir, plain dir, standalone `git clone`, single fetch per repo + 60 s timeout via `clocktest.Clock` + fetch failure warning, missing `origin/HEAD`, uncommitted/untracked (`showUntrackedFiles=no`)/`skip-worktree`/`assume-unchanged`/ahead/squash-merged/modify-delete conflict checks (verifying a modify/delete conflict where `mergedTree == baseTree` and `len(conflicts) > 0` stays needed), log-only item ownership ignoring `board/STATUS.md` (all open phases vs `delivered`/`dropped`, `_main`/`_integration`, plus synthetic-state helper check for `"" -> "without a phase"`), unowned worktree with missing not-over item vs over-item ownership, live vs dead lock holder via `ReadLockHead` (without `root`/`commit`), ignored file truncation (`> 6` -> `, and K more`), summary counts and `--remove-merged` guidance.
     - `R4`: two-run `state/close.list` match, absent/changed-tip/changed-ignored refusal + relisting, unreadable/missing/empty/corrupt log vs trailing cut line, Herdr outside-env / error / 20 s timeout via `clocktest.Clock`, running vs foreign-pane vs unrecorded agents, empty `panes.tsv` zero Herdr calls, `stuck(path)` (`000` subdir, `555` root, empty `555` subdir allowed, symlink to external read-only dir untouched; failed removal retained in `state/close.list`), real `git worktree remove` + locked worktree refusal (with `evalOrClean`) + simulated halfway removal via `Options.WorktreeRemove`, branch deletion rules (matching prefix/name, custom branch, `_main`/`_integration`, squashed, moved ref, checkout stays on operator branch).
     - `R5`: atomic `state/close.list` and `state/closed` with injected `Now` + `Zone`, write failure leaving `.open-rounds` intact, `.open-rounds` removal matching direct and symlink path while preserving other rounds, unwritable `.open-rounds` exit 1, zero `state/events.lock` contention and unchanged `board/` files + re-closing.
     - `R6`: in-process `round.closed` spool emission via `internal/spool.EmitLog` verified with `internal/telemetry.ParseLine` and `ExportPass` (`Options.Sources: []telemetry.Source{}`) against `telemetrytest.NewCollector(t)` for exact `needed`/`unneeded-removed`/`removed` counts (both when `removed == 0` and under `--remove-merged` when `removed > 0`), plus unwritable `state/telemetry` regular-file stderr warning keeping exit 0 and unchanged stdout; stand-in `<factory>/bin/factory` verifying zero calls on exit 1/2 (`R6.AC2`), read-only `daemon.lock` probe + `"telemetry stop"` (enabled and disabled, `R6.AC3`) + failure/timeout/missing warning (`clocktest.Clock` advancing `otlpTimeout+15s`, `R6.AC4`), zero calls and untouched `state/telemetry/` when disabled and unlocked (`R6.AC5`), open Claude Code sessions (running vs stopped vs `pi` vs `cost-state` newest incl. EOF-terminated without trailing `\n`, older open, >64 KB JSONL line, `CLAUDE_CONFIG_DIR` with leading `~`, single Herdr call, zero prompts, telemetry-disabled suppression, `R6.AC6`), Herdr-unreachable warning only when a `claude` agent is in `panes.tsv` (and still invoking `"telemetry export --final"`, `R6.AC7`), `"telemetry export --final"` bounded at `otlpTimeout+5s` with real process-group termination verified under `-race` via `clocktest.Clock` (`R6.AC8`), failure/timeout/missing stderr warning naming `not all exported` and `bin/factory telemetry export` with byte-identical stdout and exit 0 (`R6.AC9`).
   - `internal/cli` (`internal/cli/close_test.go` + updated `internal/cli/help_test.go`): `--help`/`-h` (with open-session note and missing `--factory`), wrong flags/args exit 2, `--factory` override, `factory --help`, `factory help assistant` vs other 5 roles (`TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` + `TestCommands_R11_AC4_HelpWithExamples`), agent/foreign/no-pane caller access, and in-process `factory metrics` wiring for `R2.AC6` and `R2.AC7` (corrupt log).
2. **Built-binary end-to-end test (`internal/cli/close_test.go`, checkpoint):**
   - `TestClose_EndToEnd_Binary`: builds `./cmd/factory` into `t.TempDir()`, runs real `factory close` and `factory close --remove-merged` on a round with local bare remotes, worktrees, `board/events.jsonl` (with conflicting `board/STATUS.md`), `PLAN.md`, `RETRO.md`, and `state/origin`, verifying scrubbed `RETRO.md`/`PLAN.md`/`numbers.txt` (generated via real `factory metrics`), two-run worktree and branch removal, `state/closed`, `.open-rounds` update, unchanged `board/`, and clean telemetry hook execution.
3. **Static and hygiene guards:**
   - `gofmt -l .`, `go vet ./...`, stdlib-only check (`go.mod` has no `require` and `go list -deps ./cmd/factory` is stdlib-only), `// clock-bound` guard across all new/modified `*_test.go` files (aligned with M), hygiene guard forbidding legacy stage-2 `bin/(close|metrics|status|view|approve|preflight|validate-ci).*` literals in all new `.go` files (including tests) and bare `close.py`/`metrics.py` in non-test `.go` files, and `bash tests/lint.sh`.

### Testability Matrix

**Mode:** review of the drafted design (updated for revision `agents-up-serve`). **Language and tooling:** Go 1.22 (stdlib only; `testing`, `t.TempDir()`, `t.Setenv()`, `internal/clocktest`, `internal/herdr/herdrtest`, local bare git repositories). **Footprint:** `internal/cli/commands.go`, `internal/cli/perm.go`, `internal/cli/help.go`, `internal/cli/help_test.go`, `internal/git/close.go`, `internal/git/close_test.go`, `internal/closing/*`, `internal/serve/{lock,lifecycle}.go`, `internal/cli/close.go`, `internal/cli/close_test.go`.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | `factory close --factory <dir> --product <p>` with missing `team.tsv`, dir `team.tsv`, missing `board/` | Exit code, stdout, stderr, FS snapshot, telemetry call log | Exit 1, empty stdout, stderr names `<dir>`, 0 files written, 0 telemetry calls | example | inner loop | none |
| `R1.AC2` | `closing.Run` with `state/origin` and empty `Product`, then explicit `--product <other>` | Written `<product>/rounds/<slug>/` | Files kept in `origin` product, then in `<other>` | example | inner loop | none |
| `R1.AC3` | `closing.Run` without `state/origin` and empty `Product`, then with `Product` | Exit code, stderr, `state/closed` absence | Exit 1 naming `--product`, no `state/closed`; exit 0 with `--product` | example | inner loop | none |
| `R1.AC4` | `closing.Run` with missing `--product` path and empty dir without `factory/` | Exit code, stderr, FS snapshot | Exit 1 naming path, no files created or modified | example | inner loop | none |
| `R1.AC5` | `closing.Run` with `ROUND="—"` and `ROUND="."` | Exit code, stderr, FS snapshot | Exit 1 naming round name and `ROUND` in `factory.env`, no `rounds/` or `state/closed` | example | inner loop | none |
| `R1.AC6` | `closing.Run` twice on round without initial `state/id` | `state/id` and `<kept>/.round` | 16 lowercase hex chars, identical in `.round` and reused on run 2 | example | inner loop | none |
| `R1.AC7` | Second factory folder with same round name closing into same product | Exit code, stderr, first round's kept files, second `state/closed` | Exit 1 naming `<kept>` and `ROUND`, first round untouched, no `state/closed` | example | inner loop | none |
| `R1.AC8` | Unwritable `state/` (`chmod 555`) and directory at `state/close.checkouts` | Exit code, stderr, `<kept>`, `state/closed`, `.open-rounds` | Exit 1 naming path, nothing kept, no `state/closed`, `.open-rounds` intact | example | inner loop | none |
| `R2.AC1` | `closing.Run` with git worktree, prior `state/close.checkouts`, and `PLAN.md` tables (backticks, trailing `/`, empty repo, non-path, other table) | `state/close.checkouts` contents and scrubbed kept files | Exact deduplicated `repo\tpath` lines written before kept files | example | inner loop | none |
| `R2.AC2` | `closing.Run` with factory path, symlink real path, `Factory folder:` line, checkout paths, and `$HOME` in `RETRO.md`, `PLAN.md`, `numbers.txt` | Kept file contents | `<the folder of the round>`, `<the checkout of <repo>>`, `~`; 0 raw paths | example | inner loop | none |
| `R2.AC3` | `closing.Run` twice after editing `RETRO.md` | `<kept>/RETRO.md`, `<kept>/PLAN.md`, stdout | Updated scrubbed copy, stdout `kept in <kept>:` lists both | example | inner loop | none |
| `R2.AC4` | Delete `RETRO.md` after run 1 and run `closing.Run` again | `<kept>/RETRO.md` absence, stdout, exit code | Exit 0, prior kept file deleted, notice printed | example | inner loop | none |
| `R2.AC5` | `closing.Run` with empty `## Actions` table, then with a filled action row | Stdout lines | `RETRO.md has no action` present when empty, absent when filled | example | inner loop | none |
| `R2.AC6` | `closing.Run` / `factory close` on valid log with `Metrics` wired to `factory metrics` | `<kept>/numbers.txt` and stdout | Scrubbed `factory metrics` output written atomically and listed under `kept in` | example | inner loop | `Options.Metrics` seam (accepted) |
| `R2.AC7` | Metrics fails after run 1 kept `numbers.txt` (failing seam in unit test; corrupt log in CLI test) | Exit code, `<kept>/numbers.txt` absence, stdout | Exit 0, old `numbers.txt` deleted, `numbers.txt was not kept:` with reason | example | inner loop | `Options.Metrics` seam (accepted) |
| `R2.AC8` | `closing.Run` against git-backed `<product>` | `<product>` git `HEAD` and stdout | `HEAD` unchanged, final stdout line names `<product>` and uncommitted changes | example | inner loop | none |
| `R3.AC1` | `wt/app/` with symlinked worktree, symlinked repo dir, plain dir, and `git clone` | Stdout lines and `Result.Unneeded` | All 4 marked `stays` with exact reasons, `Unneeded == 0` | example | inner loop | none |
| `R3.AC2` | Two valid worktrees under `wt/app/` with injected `Fetch` + `clocktest.Clock`; contract test on `git.Fetch` with fake `git` | Fetch call count, env/stdin/args, timeout at 60 s | Called once for `app`, `GIT_TERMINAL_PROMPT=0`, closed stdin, cancels at 60 s | contract | inner loop | `Options.Fetch` + `After` seam (accepted) |
| `R3.AC3` | Unreachable local remote and timed-out `Fetch` via `clocktest.Clock` | Stdout warning count and continued inspection | One warning naming `app` and `origin`, inspection completes on local refs | example | inner loop | `Options.Fetch` + `After` seam (accepted) |
| `R3.AC4` | Valid git worktree with `refs/remotes/origin/HEAD` deleted | Stdout line | Marked `stays` stating default branch of `origin` is not known | example | inner loop | none |
| `R3.AC5` | Worktrees with ahead commit, untracked file under `status.showUntrackedFiles=no`, `skip-worktree`, `assume-unchanged`, squash-merged commits, and a modify/delete conflict (`base` modifies `f.txt`, `HEAD` deletes `f.txt`) | Stdout lines and `Result` counts | First 4 and the modify/delete conflict (`len(conflicts) > 0`) stay with counts; clean squash-merged worktree is unneeded | example | inner loop | none |
| `R3.AC6` | Conflicting `board/STATUS.md` vs `board/events.jsonl` with items across all open phases, `delivered`, and `dropped`, plus `_main`/`_integration`; direct helper/synthetic-state check for empty phase `"" -> "without a phase"` | Stdout lines and helper output | Only not-over items and `_` worktrees stay (naming item ID and phase, or `without a phase` when empty); `STATUS.md` ignored | example | inner loop | none |
| `R3.AC7` | `board/events.jsonl` with open `Z9` (absent worktree) and `wt/api/feat-b` on disk, first undeclared, then declared by delivered `B1` | Stdout lines | Stays naming `Z9` when undeclared; unneeded when declared by `B1` | example | inner loop | none |
| `R3.AC8` | `<res>.lock` with `head` line 1 = worktree (no `root`/`commit`) and `owner` = live PID (`os.Getpid()`), then dead PID | Stdout lines | Stays naming `<res>` when live; does not stay when dead | example | inner loop | none (platform control: own PID & reaped child) |
| `R3.AC9` | Unneeded worktree with 8 ignored files and squash-merged unneeded worktree with 2 ahead commits | Stdout lines | First 6 ignored files + `, and 2 more`; ahead count + merging changes nothing | example | inner loop | none |
| `R3.AC10` | `closing.Run` without `--remove-merged` on mixed needed/unneeded worktrees | Stdout summary, guidance line, FS state | Exact `worktrees of wt/: N still needed, U not needed and still there, 0 removed`, guidance printed, 0 removed | example | inner loop | none |
| `R4.AC1` | Run 1 lists `wt/api/feat-b`; Run 2 passes `--remove-merged` unchanged | FS absence and stdout | Worktree removed, `removed == 1` | example | inner loop | none |
| `R4.AC2` | `--remove-merged` with newly unneeded worktree, changed `HEAD`, and newly added ignored file, then second `--remove-merged` | FS state, stdout, `state/close.list` | Stays on run 1 with relisting notice; removed on run 2 when unchanged | example | inner loop | none |
| `R4.AC3` | `--remove-merged` with listed unneeded worktree and missing, empty, corrupt, and trailing-cut `board/events.jsonl` | FS state, stdout, `state/closed`, exit code | First 3 remove 0 (naming `factory log verify` on corrupt), still keep & close; trailing cut allows removal | example | inner loop | none |
| `R4.AC4` | `--remove-merged` with `panes.tsv` (`t-impl`, `t-rev`) outside Herdr, failing fake Herdr, and hanging fake Herdr + `clocktest.Clock` advancing 20 s | FS state and stdout | 0 removed, stdout names `t-impl` and `t-rev` and Herdr unreachable | example | inner loop | `Herdr` + `After` seams (accepted) |
| `R4.AC5` | `--remove-merged` with fake Herdr listing `t-impl` in recorded pane, `t-rev` in foreign pane, and unrecorded agent | FS state and stdout | 0 removed, stdout names only `t-impl` and `bin/factory agents remove` | example | inner loop | `Herdr` seam (accepted) |
| `R4.AC6` | `--remove-merged` with fake Herdr listing no matching recorded pane, and with empty `panes.tsv` outside Herdr | FS state and fake Herdr call count | Listed worktree removed; 0 Herdr calls when `panes.tsv` empty | example | inner loop | `Herdr` seam (accepted) |
| `R4.AC7` | Unneeded worktree with `000` subdir, then `555` root, then writable with empty `555` subdir + symlink to external `555` dir | `git worktree list`, FS state, external target, stdout | First 2 stay registered naming relpath; third removed, external target untouched | example | inner loop | none (platform control: `os.Chmod` + `t.Cleanup`) |
| `R4.AC8` | `--remove-merged` on normal unneeded worktree and on `git worktree lock` worktree | FS state, `git worktree list`, stdout | Normal removed; locked refused without `--force` | example | inner loop | none |
| `R4.AC9` | Locked worktree refusal and simulated halfway removal via `Options.WorktreeRemove` (deletes git worktree admin dir, leaves files, returns err) | Stdout text and `git worktree list` | Locked says `nothing of it was removed`; halfway says git unregistered it and files remain to remove by hand | example | inner loop | `Options.WorktreeRemove` seam (accepted) |
| `R4.AC10` | Remove `feat-a` (matching), `feat-g` (branch `special-g`), `_main` (`main`), `_integration`, `feat-e` (squashed), while checkout is on `operator-work` | `git branch` and current checkout branch | Only `feat-a` branch deleted; others kept with reasons; checkout stays on `operator-work` | example | inner loop | none |
| `R5.AC1` | `closing.Run` with injected `Now` and fixed `Zone` under differing `TZ` | `state/close.list` and `state/closed` contents | Exact `closed: YYYY-MM-DD HH:MM` in `Zone`, `product:`, `kept:`, and remaining list entries | example | inner loop | `Now` + `Zone` seams (accepted) |
| `R5.AC2` | Place directory at `state/close.list`, then at `state/closed` | Exit code, stderr, `<product>/.open-rounds` | Exit 1 naming failing file, `.open-rounds` unchanged | example | inner loop | none |
| `R5.AC3` | `<product>/.open-rounds` containing round 1 (direct and symlink spelling) and round 2 | `<product>/.open-rounds` contents | Round 1 line(s) removed, round 2 line preserved verbatim | example | inner loop | none |
| `R5.AC4` | Make `<product>` dir or `<product>/.open-rounds` unwritable (`chmod 555`) | Exit code and stderr | Exit 1 naming `.open-rounds` | example | inner loop | none |
| `R5.AC5` | Hold `flock` on `state/events.lock`, run `closing.Run` twice | `board/` file bytes + mtimes, non-blocking completion | Identical `board/` files before and after, both runs exit 0 | example | inner loop | none (platform control: `syscall.Flock`) |
| `R6.AC1` | Telemetry enabled with stand-in `<factory>/bin/factory` and 1 needed, 2 unneeded, 0 removed (and unwritable `state/telemetry` regular file) | Spool `state/telemetry/events.jsonl` parsed via `internal/telemetry.ParseLine` & `ExportPass` (`Sources: []`), stand-in call log, stderr/stdout/exit on unwritable `state/telemetry` | 1 valid `round.closed` log (`needed=1`, `unneeded=2`, `removed=0`, `body="round closed"`, `severity="INFO"`, no `item`), 0 emission subprocesses; unwritable warns `state/telemetry` with exit 0 and unchanged stdout | contract | inner loop | none (platform control: temp stand-in script + regular file) |
| `R6.AC2` | `factory close` exiting 1 (no product) and exiting 2 (`--everything`) with running `factory serve` and stand-in `<factory>/bin/factory` | Recorded calls of stand-in, `state/telemetry/` absence, and `factory serve` liveness | 0 invocations, 0 spool lines, running `factory serve` undisturbed | example | inner loop | none |
| `R6.AC3` | Process holding `flock` on `state/telemetry/daemon.lock`, run with telemetry enabled and disabled | Recorded `telemetry stop` calls and `After` timeout duration | `<factory>/bin/factory telemetry stop` invoked in both cases with `otlpTimeout + 15s` | example | inner loop | `After` seam (accepted) |
| `R6.AC4` | Daemon lock held with failing, hanging (`clocktest.Clock` advancing `otlpTimeout+15s`), and missing `<factory>/bin/factory` | Exit code and stderr | Exit 0, one warning line on stderr in all 3 cases | example | inner loop | `After` seam (accepted) |
| `R6.AC5` | Telemetry disabled (`OTEL_EXPORTER_OTLP_ENDPOINT=""`, then `OTEL_SDK_DISABLED=true`) and no daemon lock | Stand-in `<factory>/bin/factory` call log and `state/telemetry/` absence | 0 invocations, missing `state/telemetry/` stays absent | example | inner loop | none |
| `R6.AC6` | Telemetry enabled with `t-impl`/`t-spec` (`claude`, open, incl. >64 KB line), `t-rev` (`claude`, newest has `cost-state`, older open), `t-pi` (`pi`), plus telemetry-disabled control | Stderr lines, fake Herdr `Agents` call count, `Sent` prompt count | Lines only for `t-impl` and `t-spec` naming `bin/factory agents remove` and `factory close --remove-merged`; `<= 1` Herdr list call, 0 prompts; 0 lines when disabled | example | inner loop | `Herdr` seam (accepted) |
| `R6.AC7` | Telemetry enabled outside Herdr and with failing fake Herdr: first with `claude` agent in `panes.tsv`, then with only `pi` agent | Stderr lines and `telemetry export --final` call | One Herdr-unreachable cost warning when `claude` recorded; 0 lines when only `pi` recorded; `telemetry export --final` still runs | example | inner loop | `Herdr` seam (accepted) |
| `R6.AC8` | Telemetry enabled, `OTEL_EXPORTER_OTLP_TIMEOUT=500`, stand-in `<factory>/bin/factory` sleeping on `telemetry export --final` with child process + `clocktest.Clock` advancing `5500ms` | Observed `After` duration (`5500ms`), `syscall.Kill(childPID, 0)` after return (`-race`) | Stand-in and child terminated (`ESRCH`) when `closing.Run` returns | contract | inner loop | `After` seam (accepted) |
| `R6.AC9` | Stand-in `<factory>/bin/factory` (`telemetry export --final`) exiting 1, timing out, and missing vs telemetry-disabled close | Exit code, stderr, stdout diff | Exit 0, one stderr line naming `not all exported` and `bin/factory telemetry export` (no traceback), stdout byte-identical to disabled run | example | inner loop | `After` seam (accepted) |
| `R6.AC10` | Real compiled `factory serve --detach` running with scrubbed `HERDR_ENV`/`HERDR_PANE_ID`, isolated `HOME`/`XDG_STATE_HOME`/`LOCK_DIR`/`NO_PROXY=127.0.0.1`, and `FACTORY_NOTIFY_SILENT=1` (run 1: telemetry disabled; run 2: telemetry enabled against `telemetrytest.Collector`); run `factory close` | Exit code; `kill(servePID, 0)`; `state/serve.pid` & `state/serve.lock`; `state/telemetry/` & `daemon.lock`; collector final export | Exit 0; `serve` dead (`ESRCH`), `serve.pid` absent, `serve.lock` unlocked; disabled leaves `state/telemetry/` absent; enabled unlocks `daemon.lock` cleanly before `telemetry export --final` | end-to-end (real detached `factory serve`, `SIGTERM`, and lock release) | inner loop | `Now` + `After` seams (accepted) |
| `R6.AC11` | `state/serve.lock` held with (a) missing `state/serve.pid`, (b) reaped dead child PID while test holds `flock` past `otlpTimeout + 5s + 5s` on `clocktest.Clock` | Exit code, stderr, stdout diff vs clean run | Exit 0, one stderr warning naming `factory serve`, stdout byte-identical | example | inner loop | `Now` + `After` seams (accepted) |
| `R7.AC1` | `factory close --help` and `factory close -h` (with missing `--factory`) | Exit code, stdout, stderr | Exit 0, stdout starts with `usage: factory close` and contains open-session note, empty stderr, 0 side effects | example | inner loop | none |
| `R7.AC2` | `factory close --everything`, `--product`, and `extra` | Exit code, stdout, stderr, FS/telemetry log | Exit 2, empty stdout, stderr has error and `usage: factory close`, 0 side effects | example | inner loop | none |
| `R7.AC3` | `factory close --factory <other> --product <p>` from another cwd | Closed target vs default folder | `<other>` closed, default folder untouched | example | inner loop | none |
| `R7.AC4` | `factory --help`, `factory help <role>` for all 6 roles, and `factory close` from agent pane, foreign pane, and unset `HERDR_PANE_ID` | Help outputs and exit codes | Listed in `--help` and `help assistant` (example passes `--help`), omitted from other 5 roles, all 3 callers exit 0 | example | inner loop | none |

**Gaps and design changes:**

- `R2.AC6`, `R2.AC7`: controllability gap (`internal/closing` must generate and simulate failure of `factory metrics` without importing `internal/cli` or `internal/metrics`). Proposed change: `Options.Metrics func(ctx context.Context, dir string) (string, error)` in `internal/closing` (`Architecture` -> "Close engine (`internal/closing`)"), wired in `internal/cli/close.go` to in-process `cli.Main(subEnv)`. **State: accepted** (delegated acceptance).
- `R3.AC2`, `R3.AC3`: controllability gap (60-second `git fetch` timeout without real 60 s sleeps). Proposed change: `Options.Fetch` + `Options.After` in `internal/closing` (`Architecture` -> "Close engine (`internal/closing`)"), wired to `git.Fetch` and `cli.Env.After`. **State: accepted** (delegated acceptance).
- `R4.AC4`, `R4.AC5`, `R4.AC6`, `R6.AC6`, `R6.AC7`: controllability gap (Herdr live agent list, failure, and 20-second timeout). Proposed change: `Options.Herdr` + `Options.HerdrEnv` + `Options.After` in `internal/closing`, wired from existing `cli.Env.Herdr`, `os.Getenv("HERDR_ENV") == "1"`, and `cli.Env.After`. **State: accepted** (delegated acceptance).
- `R4.AC9`: controllability gap (simulating git unregistering a worktree before failing to delete its files). Proposed change: `Options.WorktreeRemove func(checkout, path string) error` in `internal/closing` (nil defaults to `git.WorktreeRemove`). **State: accepted** (delegated acceptance).
- `R5.AC1`: controllability gap (clock and local machine time zone for `state/closed`). Proposed change: `Options.Now` + `Options.Zone` in `internal/closing`, wired from existing `cli.Env.Now` and `cli.Env.Zone`. **State: accepted** (delegated acceptance).
- `R6.AC3`, `R6.AC4`, `R6.AC8`, `R6.AC9`, `R6.AC10`, `R6.AC11`: controllability gap (`otlpTimeout + 15s` and `otlpTimeout + 5s` telemetry subprocess and `serve.Stop` timeouts without multi-second wall-clock waits). Proposed change: drive `telemetry stop`, `telemetry export --final`, and `internal/serve.Stop` timeouts via `Options.Now` and `Options.After` with real `Setpgid`/`SIGKILL` termination. **State: accepted** (delegated acceptance).

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `internal/closing` validation pipeline (steps 1–4: `team.tsv` regular file + `board/` dir, `--product` / `state/origin`, `<product>/factory/`, `SlugOf`, `state/id` + `.round` conflict check, atomic `state/close.checkouts`); verified by `R1.AC1`–`R1.AC8` tests in `internal/closing`. |
| `R2` | `internal/closing` checkout collector, longest-first path scrubber, `RETRO.md`/`PLAN.md` copier (`HasAction`), `Options.Metrics` wired to in-process `factory metrics`, and uncommitted-product notice (steps 5–6, 9); verified by `R2.AC1`–`R2.AC8` tests in `internal/closing` and `internal/cli`. |
| `R3` | `internal/git/close.go` + `internal/closing` worktree scanner, single per-repo 60 s `Fetch`, git state/squash checks, log-only item ownership via `internal/round` (`ReadLog`, `IsOver`), live lock holders (`ReadLockHead`, `ProcessAlive`), ignored-file listing, and summary counts (steps 7–8); verified by `R3.AC1`–`R3.AC10` tests. |
| `R4` | `internal/closing` two-run `state/close.list` verification, readable-log gate, single Herdr check (`checkAgents`), `syscall.Access` `stuck(path)` pre-check, non-force `git.WorktreeRemove`, halfway-removal detection, and guarded `git.DeleteBranch` (steps 7–8); verified by `R4.AC1`–`R4.AC10` tests. |
| `R5` | `internal/closing` `atomicWrite` of `state/close.list`, `state/closed` (injected `Now` + `Zone`), and `<product>/.open-rounds`, with zero `state/events.lock` acquisition and read-only `board/` access (steps 2, 9); verified by `R5.AC1`–`R5.AC5` tests. |
| `R6` | `internal/closing/telemetry.go` post-close hooks (in-process `spool.EmitLog` for `round.closed`, read-only `serve.ProbeServe` + `internal/serve.Stop` whether telemetry is enabled or disabled, read-only `daemon.lock` probe + `<factory>/bin/factory telemetry stop`, single-Herdr read-only Claude Code open-session scanner with `bufio.Reader`, bounded `<factory>/bin/factory telemetry export --final` with `Setpgid`/`SIGKILL(-pid)`, stderr-only warnings) (step 10); verified by `R6.AC1`–`R6.AC11` tests. |
| `R7` | `internal/cli/close.go`, `commands.go`, `perm.go`, `help.go`, `help_test.go` (`--help`/`-h` with open-session note, exit-2 wrong-call handling, `--factory`, `assistant` help listing, open caller pane access); verified by `R7.AC1`–`R7.AC4` tests and `TestClose_EndToEnd_Binary`. |
| `NFR1` | Standard library only (`go.mod` zero `require`, POSIX `syscall.Access` + `syscall.Flock` on Linux/macOS); verified by `gofmt`, `go vet`, `go list -deps`, and `go.mod` guard. |
| `NFR2` | Deterministic injected `Now`, `After`, `Zone`, `Herdr`, `Metrics`, `Fetch`, `WorktreeRemove` seams + `clocktest.Clock` + local bare git repos; verified by `// clock-bound` guard across all new/modified `*_test.go` files. |
| `NFR3` | `atomicWrite` (`os.CreateTemp` in target dir + `0o644` + `os.Rename`), non-following `os.Lstat` / `EvalSymlinks` and `stuck(path)` walk, non-force `git.WorktreeRemove`, direct `exec.Command` without shell; verified by `R1.AC6`–`R5.AC3` tests. |
| `NFR4` | Post-close `serve.Stop` and telemetry hooks execute only after exit-0 close state and stdout finish, write only to stderr, ignore failures/timeouts, and perform zero calls/writes under `state/telemetry/` when disabled and no daemon holds `daemon.lock`; verified by `R6.AC2`–`R6.AC11`. |
| `NFR5` | `f.ReadLog()` acquires no `state/events.lock`, `board/` is never written, and session `.jsonl` files are opened `O_RDONLY` without locking; verified by `R5.AC5` and `R6.AC6`. |
| `C1` | Imports `internal/round` (from A) read-only and invokes `factory metrics` (from B) in-process via `cli.Main`; A's approved design merged at `fa348ad`, implementation merges A and B first. |
| `C2` | Updates `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` in `internal/cli/help_test.go` for `assistant` (`close`); documented in Shared files table. |
| `C3` | Leaves `scripts/close.py`, `tests/close.test.sh`, templates, roles, docs, and stage-0 specs untouched; `tests/lint.sh` stays green. |
| `C4` | Uses `internal/herdr` exclusively; static hygiene guard forbids legacy stage-2 `bin/` script literals across all new Go code and tests and private paths via delivery preflight. |
| `C5` | Zero `require` in `go.mod` and no committed binary; verified by static guards. |
