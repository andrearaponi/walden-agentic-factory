---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-11T23:10:57Z
last_modified: 2026-12-11T23:10:57Z
approved_fingerprint: sha256:9a13468e8c69bbd8a3662e73466b61119b2c5647469b5dddab29bc902ee3de01
source_requirements_approved_at: 2026-12-11T21:29:12Z
source_requirements_fingerprint: sha256:37a2c9963f6b5d25621fbc5516b594ab0f0ec70b1412a74ea2af298925ca79ad
---

# Feature Design

<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-04 -->
<!-- assumed: question 3 default A (frozen 0.5.0 fixture at internal/lock/testdata/with-lock-0.5.0.sh) is used for R4.AC10; a different operator decision changes only that fixture source in the R4.AC10 test -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-11, for the stage-4 revision telemetry-out -->

## Architecture

This feature adds two new internal packages (`internal/spool` and `internal/lock`), adds two shared helpers to `internal/round`, delegates `internal/checks/telemetry.go` to `internal/spool`, and extends `internal/cli` with `factory lock`, `Env.Notify`, and pre-`--` option splitting. Everything uses only the Go standard library (`go.mod` stays at Go 1.22 with zero `require` directives).

**Revision `telemetry-out` (stage 4, 2026-12-11).** Stage 4 removes the 17 Python telemetry and session-cost scripts and replaces them with `internal/telemetry` (`bin/factory telemetry export`, `otel-core-and-exporter`):
- No production code in `internal/spool`, `internal/lock`, `internal/round`, or `internal/cli` changes.
- Files changed by item E:
  - `internal/spool/spool_test.go`: replace the `python3 -B` spool parser invocation with `internal/telemetry.ParseLine`.
  - `internal/lock/telemetry_test.go`: replace the `python3 -B` spool parser and Python exporter subprocess helper with `internal/telemetry.ParseLine` and `internal/telemetry.ExportPass` against `internal/telemetry/telemetrytest.NewCollector(t)` (verifying `lock.run` traces, `lock.incident` logs, and derived `factory.lock.wait.duration` / `factory.lock.held.duration` histograms purely in Go with zero Python dependency).
- Note on `internal/lock/testdata/with-lock-0.5.0.sh`: this frozen 0.5.0 interoperability fixture (`R4.AC10`) is kept verbatim; its two historical comment lines naming the removed Python script are listed on item E's board as intentional fixture refusals under the 0.6.0 preflight gate.

### Package layout and reusable APIs for G, H, and I

| Package | Responsibility | Consumed by |
| --- | --- | --- |
| `internal/spool` (new) | Shared spool record version 1 writer for `span` and `log` records (with `attrs` and `content`), `NewSpanID`, `TelemetryEnabled`, `ItemOfWorktree` (from `board/events.jsonl`), and `PaneAgent` (from `state/panes.tsv`). | `internal/lock` (`lock.run`, `lock.incident`), `internal/checks` (`walden.approve`, `delivery.preflight`), item G (`operator.notify`), item H (`agent.lifecycle`). |
| `internal/lock` (new) | Exclusive-resource lock acquisition, FIFO queue, OS-native directory watcher (`inotify` on Linux, `kqueue` on macOS, `--poll` fallback), bash hook runner, `--run-timeout` process-group management, dirty mark and `incidents.log`, `--recover`, `--clear`, and spool telemetry. | `internal/cli` (`factory lock`). |
| `internal/round` (extended) | Existing `Folder` (`Setting`, `TelemetrySetting`, `TelemetryEnabled`, `LockDir`, `Panes`, `Team`, `ReadLog`) and `ProcessAlive`, plus new `OTelSettingNames()` and `ProcessGroupAlive(pgid int) bool`. | `internal/lock`, `internal/spool`, `internal/status`, `internal/closing`, items G, H, I. |
| `internal/checks` (delegated) | `telemetry.go` keeps its existing exported symbols as thin wrappers delegating to `internal/spool` so stage-2 callers and tests keep working unchanged. | `internal/cli` (`approve`, `preflight`). |
| `internal/cli` (extended) | Adds `Command.SplitDash`, `Context.HasDash`, `Context.DashArgs`, `Env.Notify`, `lockCommand` (`lock.go`), and registers `lock` in `commands.go`, `perm.go`, `help.go`, and `help_test.go`. | `cmd/factory`, items G, H, I. |

### Shared spool package (`internal/spool`)

`internal/spool` unifies spool record version 1 emission so F, G, H, and stage-2 checks share one implementation with zero subprocesses (`NFR5`, `C4`):

```go
package spool

type Span struct {
	Name    string
	Start   time.Time
	End     time.Time
	SpanID  string            // empty: generated via NewSpanID()
	Status  string            // "ok" or "error" (defaults to "error")
	Item    string            // empty: omits item and factory.item.id
	Attrs   map[string]any    // empty string values omitted
	Content map[string]string // empty string values omitted; omitted from JSON if empty
}

type Log struct {
	EventName string            // written to attrs["event.name"]
	Time      time.Time         // epoch seconds, 6 decimals
	Body      string            // always serialized (may be "")
	Severity  string            // "INFO", "WARN", "ERROR" (defaults to "INFO")
	SpanID    string            // empty: omitted
	Item      string            // empty: omits item and factory.item.id
	Attrs     map[string]any    // empty string values omitted
	Content   map[string]string // empty string values omitted; omitted from JSON if empty
}

func TelemetryEnabled(factoryDir string) bool
func NewSpanID() string
func ItemOfWorktree(absFactory, realFactory, worktreeTop string) string
func PaneAgent(factoryDir, paneID string) string
func EmitSpan(factoryDir string, span Span, stderr io.Writer)
func EmitLog(factoryDir string, log Log, stderr io.Writer)
```

Key behaviors of `internal/spool`:

1. `TelemetryEnabled` constructs `&round.Folder{Dir: abs, RealDir: real}` without calling `round.Open` (so `team.tsv` is not required) and delegates to `Folder.TelemetryEnabled()`.
2. `ItemOfWorktree` resolves `wt/<repo>/<name>` (excluding `_`-prefixed names) exclusively from `<factory>/board/events.jsonl` after checking `os.Stat` and `info.Mode().IsRegular()` on `<factory>/board/events.jsonl` (matching `internal/checks/telemetry.go`) before calling `Folder.ReadLog()`.
3. `PaneAgent` reads `<factory>/state/panes.tsv` via `Folder.Panes()` and returns the sorted-first agent name whose recorded pane equals `paneID` (empty when `paneID == ""`, file missing, or unmatched).
4. `EmitSpan` and `EmitLog` return immediately when `!TelemetryEnabled(factoryDir)` without creating `state/telemetry/`. When enabled, both marshal one compact JSON object ending with `\n` and call one shared `appendLine` helper: first verify `info, err := os.Stat(absFactory)` and `info.IsDir()` (warning and returning without creating `absFactory` if missing or not a directory, preserving `internal/checks` `TestChecks_Telemetry_EmitAndSpoolContract`), then `os.MkdirAll(filepath.Join(absFactory, "state", "telemetry"), 0o755)`, `os.OpenFile(spoolPath, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)`, one `f.Write(line)` call (atomic on POSIX `O_APPEND` for concurrent writers, `R7.AC7`), and `f.Close()`. Any error writes one line `"factory telemetry: cannot write state/telemetry: %s\n"` to `stderr` and never returns an error (`R7.AC8`).
5. `Span` clamps `endUs >= startUs` and formats `start` and `end` (and `Log.Time`) as `json.Number` with 6 decimal digits (`%d.%06d`). `Log` always emits `"body"` as a JSON string (`""` if empty) and omits `"content"` when empty, matching `internal/telemetry.ParseLine`.

### Shared helpers in `internal/round`

1. `internal/round/round.go`:
   ```go
   // OTelSettingNames returns a fresh slice of the 8 OpenTelemetry setting names
   // whose process-environment values take precedence over factory.env.
   func OTelSettingNames() []string
   ```
   Returns `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_EXPORTER_OTLP_HEADERS`, `OTEL_EXPORTER_OTLP_COMPRESSION`, `OTEL_EXPORTER_OTLP_TIMEOUT`, `OTEL_SERVICE_NAME`, `OTEL_RESOURCE_ATTRIBUTES`, `OTEL_SDK_DISABLED`, `FACTORY_OTEL_CAPTURE`. Reusable by F (hook shell), G (`factory notify`), H (`factory agents`), and I (`factory init`).
2. `internal/round/locks.go`:
   ```go
   // ProcessGroupAlive reports whether at least one process in positive process
   // group pgid exists.
   func ProcessGroupAlive(pgid int) bool
   ```
   Calls `syscall.Kill(-pgid, 0)` and returns `err == nil || errors.Is(err, syscall.EPERM)`.

### CLI parsing before `--` and `Env.Notify` (`internal/cli`)

1. `internal/cli/cli.go`:
   - Add `SplitDash bool` to `Command`.
   - Add `HasDash bool` and `DashArgs []string` to `Context`.
   - Add `Notify func(title, body string)` to `Env` (optional dirty-notifier seam; `nil` uses `lock`'s default notifier, reusable by item G for `factory notify`).
   - In `Main(env)`: when `command.SplitDash` is true, scan `rest` left-to-right before calling `parse(fs, before)`:
     - Skip the next token whenever `takesValue(fs, arg)` is true (so `--factory --` passes `--` as the value of `--factory`, not as the separator).
     - At the first bare `"--"`, split `before = rest[:i]`, `dashArgs = rest[i+1:]`, `hasDash = true`.
     - Run `parse(fs, before)` on `before` only. Thus `--help` or `-h` before `--` prints usage on stdout and exits 0 (`R1.AC5`), while `--help`, `--factory`, or any flag after `--` stays verbatim in `c.DashArgs` (`R1.AC1`).
     - Attach `c.HasDash` and `c.DashArgs` on `Context`.
2. `internal/cli/lock.go`:
   - `lockCommand`:
     - `Path: []string{"lock"}`
     - `Usage: "lock <resource> [--timeout <sec>] [--run-timeout <sec>] [--poll <sec>] -- <command...> | lock <resource> (--recover | --clear) [--factory <folder>]"`
     - `Help: "Run a command while holding an exclusive resource lock, or recover or clear a dirty lock."`
     - `SplitDash: true`
     - `Args: [2]int{1, 1}` (before `--`, the single positional argument is strictly `<resource>`, so extra tokens before `--` such as `factory lock plain extra -- true` or `factory lock plain --recover extra` are refused with exit 2 in all modes)
     - Flags: `--timeout` (string, default `"0"`), `--run-timeout` (string, default `"0"`), `--poll` (string, default `"30"`), `--recover` (bool), `--clear` (bool).
   - `runLock(c *Context) error`:
     - Validates resource name (`R1.AC2`), mode exclusivity (`--recover` vs `--clear` vs run mode; refuses `c.HasDash` with `--recover` or `--clear`, refuses `--timeout`/`--run-timeout`/`--poll` detected via `c.Flags.Visit` with `--recover`/`--clear`, and requires `c.HasDash && len(c.DashArgs) > 0` in run mode, `R1.AC4`), and calls `lock.ParseSeconds` for `--timeout`, `--run-timeout`, and `--poll` (printing one `with-lock: ...` line and returning `exitStatus(2)` on error, `R1.AC3`).
     - Does not call `c.caller(...)` or `c.Env.Herdr` (`R1.AC7`).
     - Calls `lock.Execute(opts)` and returns `exitStatus(code)` when `code != 0`.
3. `internal/cli/commands.go`, `perm.go`, `help.go`, `help_test.go`:
   - Append `lockCommand` in `commands.go`.
   - Add `"lock": {anyone}` in `perm.go`.
   - Add `{"lock", "factory lock wf-suite -- tests/run.sh"}` in `help.go` `examples` (all six roles admit `lock`, `R1.AC6`).
   - Update `internal/cli/help_test.go`:
     - In `TestCommands_R11_AC4_HelpWithExamples`: insert `"--help"` before `"--"` when an example contains `"--"`, otherwise append at the end (so `factory lock wf-suite --help -- tests/run.sh` tests `--help` before `--` instead of executing `tests/run.sh --help`).
     - In `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun`: include `"lock"` in each role's expected list.

### Core lock engine (`internal/lock`)

```go
package lock

type Mode int

const (
	ModeRun Mode = iota
	ModeRecover
	ModeClear
)

// DirWatcher signals when any watched lock or queue directory changes.
type DirWatcher interface {
	Events() <-chan struct{}
	Close() error
}

type Options struct {
	Factory    string
	Resource   string
	Mode       Mode
	Timeout    time.Duration // 0 = unlimited
	RunTimeout time.Duration // 0 = unlimited
	Poll       time.Duration // >= 1s, default 30s
	Command    []string      // verbatim argv for ModeRun

	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer

	// Optional seams (nil defaults to OS/production implementations).
	Now        func() time.Time
	After      func(time.Duration) <-chan time.Time
	Signals    <-chan os.Signal
	Notify     func(title, body string)
	Watch      func(dirs ...string) (DirWatcher, error)
	PID        int
	PIDAlive   func(int) bool
	PGIDAlive  func(int) bool
	Cwd        string
	PaneID     string // empty: read os.Getenv("HERDR_PANE_ID")
	BeforeEmit func() // test seam called after masking signals, before writing lock.run
}

func ValidResource(name string) bool
func ParseSeconds(option, raw string, min int) (int, error)
func Execute(opts Options) int
```

#### Directory layout and exact file formats

Lock directory resolution uses `(&round.Folder{Dir: absFactory, RealDir: realFactory}).LockDir()` (`R2.AC1`). Every path matches `scripts/with-lock.sh` (`C1`):

- `<locks>/<res>.lock/`: atomic mutex via `os.Mkdir(lockPath, 0o755)` (`R2.AC2`).
- `<locks>/<res>.lock/pane`: `<HERDR_PANE_ID>\n`, written **before** `owner` when telemetry is enabled and `HERDR_PANE_ID != ""` (`R2.AC3`).
- `<locks>/<res>.lock/owner`: `<pid> <UTC 2006-01-02T15:04:05Z> <cwd> <strings.Join(cmd, " ")>\n` (`R2.AC3`).
- `<locks>/<res>.lock/root`: `<absFactory>\n` (`R2.AC3`).
- `<locks>/<res>.lock/state/`: directory exported as `LOCK_STATE` (`R2.AC3`, `R3.AC2`).
- `<locks>/<res>.lock/head`: `<toplevel>\n<full-head-sha>\n` when `git.TopLevel(cwd)` and `git.Head(cwd)` both succeed; omitted outside git (`R2.AC3`).
- `<locks>/<res>.lock/post-owed`: empty file created whenever `hooks/<res>.pre.sh` or `hooks/<res>.post.sh` exists, before sourcing the pre hook (`R3.AC1`).
- `<locks>/<res>.lock/group`: `<pgid>\n`, written by the `--run-timeout` command wrapper before `exec`, removed once the command ends before the limit or after `endGroup` completes (`R5.AC1`, `R5.AC2`, `R5.AC4`).
- `<locks>/<res>.lock/timed-out`: `1\n`, written when `--run-timeout` expires before `endGroup` starts (`R5.AC2`).
- `<locks>/<res>.dirty`: 6-line text file created via staging `<locks>/.<res>.dirty.<pid>` + `os.Link` (staging always removed via `defer os.Remove`). Line 1 is `<UTC> <res> was left dirty: <why>` (read by `factory status`); lines 5 and 6 name `<holder-root>/bin/factory lock <res> --recover` and `<holder-root>/bin/factory lock <res> --clear` (`R6.AC1`, `R6.AC2`).
- `<locks>/incidents.log`: append-only `O_WRONLY|O_APPEND|O_CREAT` TSV: `<UTC 2006-01-02T15:04:05Z>\t<res>\t<kind>\t<detail>\n` (`R6.AC3`).
- `<locks>/<res>.queue/<turn>`: positive decimal integer (no leading zeros), hard-linked via `os.Link` from `<locks>/.<res>.queue.<pid>`, both holding `<pid> <absFactory>\n` (`R4.AC1`).

#### FIFO queue and folder watching (`internal/lock/queue.go`, `watcher_*.go`)

1. **Queue operations (`queue.go`):**
   - `queueJoin`: `os.MkdirAll(queueDir, 0o755)`, find `largest` numeric filename in `queueDir`, write `<pid> <absFactory>\n` to `.<res>.queue.<pid>`, loop `n := largest + 1` trying `os.Link(mine, filepath.Join(queueDir, strconv.Itoa(n)))` until success (if `os.Link` fails and target does not exist, warn and wait without a turn, matching `with-lock.sh:278-280`).
   - `queueAhead`:
     - Self-heal (`R4.AC5`): if `turn > 0`, read `queue/<turn>`; if its first token is not `pid`, ensure `mine` exists, try `os.Link(mine, queue/<turn>)`, and if occupied link at `largest + 1` so `turn` updates before counting.
     - Scan all all-digit filenames `n` in `queueDir` with `turn == 0 || n < turn`. Read first token `entryPID`. If `entryPID != pid && pidAlive(entryPID)`, increment `ahead` and track smallest `n` (`firstFile`, `firstLine`). Otherwise re-read `queue/<n>` to guard against a concurrent join reusing the slot (`R4.AC4`); if first token is still `entryPID`, unlink `queue/<n>` (and `.<res>.queue.<entryPID>` when `entryPID != pid`).
   - `queueLeave` (`R4.AC2`): if `turn > 0`, read `queue/<turn>`; if first token equals `pid`, unlink `queue/<turn>`; always unlink `.<res>.queue.<pid>` and reset `turn = 0`.
2. **OS-native directory watcher (`watcher_linux.go`, `watcher_darwin.go`, `watcher_other.go`):**
   - **Linux (`//go:build linux`):** `syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)` wrapped in `os.NewFile` so Go's runtime netpoller handles `Read` and `Close()` unblocks the reader goroutine immediately with no leak. Watches `locksDir` and `queueDir` with `syscall.IN_DELETE | syscall.IN_MOVED_FROM | syscall.IN_CREATE | syscall.IN_MOVED_TO`.
   - **macOS (`//go:build darwin`):** `kq, err := syscall.Kqueue()` followed immediately by `syscall.CloseOnExec(kq)` (so `kq` never leaks across concurrent fork/exec), opens each directory with `syscall.O_EVTONLY | syscall.O_CLOEXEC`, registers `EVFILT_VNODE` (`EV_ADD | EV_CLEAR`, `NOTE_WRITE | NOTE_DELETE | NOTE_RENAME`), plus an `os.Pipe()` read-end with `EVFILT_READ` so `Close()` closes the write-end, wakes `syscall.Kevent` immediately, waits for the goroutine to exit, and closes all fds.
   - **Other OS (`//go:build !linux && !darwin`):** returns a no-op watcher with a `nil` channel (gracefully degrading to `--poll`).
   - Any watcher setup error (such as `EMFILE`/`ENOSPC`) degrades cleanly to the `--poll` timer without failing `factory lock`.
   - Events coalesce into a buffered `chan struct{}` (capacity 1) via non-blocking send.
3. **Wait loop (`acquire.go`):**
   - Never attempts `os.Mkdir(lockPath)` when `ahead > 0` (`R4.AC3`).
   - On first failed try: calls `queueJoin`, starts `watcher(locksDir, queueDir)`, and immediately runs one re-check iteration (checking `.dirty`, `queueAhead`, and `os.Mkdir`) before inspecting `$LOCK` or sleeping, closing the lost-wakeup window between failed `mkdir` and watch registration.
   - Stale dead holder (`pid > 0 && !holderRuns`): if `post-owed` exists, `markDirty` + `queueLeave` + exit 76 (`R6.AC1`); otherwise remove `<res>.lock`, log notice (`older with-lock` when `root` absent), and `continue` without setting `contended` (`R2.AC5`, `R7.AC4`).
   - Unsigned lock (`pid == 0`): if `now().Sub(stat.ModTime()) > 60*time.Second`, remove `<res>.lock`, log notice, and `continue` (`R2.AC6`); otherwise wait (`R2.AC7`).
   - First live or unsigned `<= 60s` holder captured once for telemetry (`contended = true`, read `root`, `head`, `pane`, `R7.AC3`): only when `holderRoot != ""` evaluate holder factory attribution (`realpath(holderRoot) != realFactory` -> `lock.holder.other_factory=true`, else `lock.holder.agent`/`lock.holder.item`); unsigned or pre-journal locks with empty `holderRoot` omit all `lock.holder.*` attributes.
   - Timeout check uses monotonic deadline `waitStart.Add(timeout)` (`R4.AC8`), printing `with-lock: <res> is still held after <waited>s (<freeFor-or-owner>)`, calling `queueLeave`, emitting `lock.run` (`outcome=wait_timeout`), and returning 75.
   - Stderr waiting lines are paced (`R4.AC7`): print on first failed try, on state transition (`stateKey` change across held/free/orphan-group and `ahead` count), or when `now().Sub(lastPrintedAt) >= poll`.
   - `select` waits on `watchCh`, `opts.After(nap)` (`nap = min(poll, deadline - now)`), and `sigCh` (`SIGHUP` -> 129, `SIGINT` -> 130, `SIGTERM` -> 143, leaving queue and emitting one `lock.run` with `outcome=interrupted`, `R5.AC3`, `R7.AC2`).

#### Execution, hooks, `--run-timeout`, and signals (`internal/lock/exec.go`, `hooks.go`, `recover.go`)

1. **Process-group termination (`endGroup(pgid int, after, pgidAlive, stderr)`):**
   - Sends `syscall.Kill(-pgid, syscall.SIGTERM)` and `syscall.Kill(-pgid, syscall.SIGCONT)` (`R5.AC2`).
   - Polls up to 5 iterations of 1 second via `after(time.Second)` while `pgidAlive(pgid)`.
   - If still alive: sends `syscall.Kill(-pgid, syscall.SIGKILL)` and polls up to 5 iterations of 1 second via `after(time.Second)`.
   - If still alive: prints `with-lock: processes of the command still run after SIGKILL (group <pgid>)\n` to `stderr`.
2. **Case A: no hooks (`!exists(pre) && !exists(post)`):**
   - `post-owed` is not created (`R3.AC1`).
   - Both with and without `--run-timeout`, `cmd.Env` starts from `os.Environ()` with `LOCK_STATE=<locks>/<res>.lock/state` set (overriding any inherited `LOCK_STATE`, matching `scripts/with-lock.sh:505` and `R2.AC3`).
   - Case A exit-code helper (`R2.AC4`): on `cmd.Start` failure, prints the error to `stderr` and returns `127` (`errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist)`) or `126` (`errors.Is(err, os.ErrPermission) || errors.Is(err, syscall.EISDIR)` or any other start error); on `cmd.Wait` completion, if `ws, ok := ps.Sys().(syscall.WaitStatus); ok && ws.Signaled()` returns `128 + int(ws.Signal())`, otherwise returns `ps.ExitCode()`.
   - Without `--run-timeout`: executes `cmdArgs[0]` directly with `cmdArgs[1:]`, `Stdin = opts.Stdin`, `Stdout = opts.Stdout`, `Stderr = opts.Stderr` (`R2.AC4`). On signal from `sigCh`, masks further signals via `signal.Ignore(syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM)` directly when `opts.Signals == nil`, forwards the signal to `cmd.Process`, waits for exit, releases lock, returns `129` (`SIGHUP`) or `143` (`SIGINT`/`SIGTERM`) (`R5.AC4`).
   - With `--run-timeout > 0`: runs `sh -c 'echo "$$" > "$1" && shift && exec "$@"' with-lock <lock/group> <cmdArgs...>` with `SysProcAttr{Setpgid: true}` and `Stdin = nil` (`/dev/null`) (`R5.AC1`). Because `sh` is the process group leader (`pgid == cmd.Process.Pid`), `$LOCK/group` is written before `exec` with zero `SIGKILL` race.
     - If command exits before `after(runTimeout)`: remove `$LOCK/group`, preserve exit status via the exit-code helper (`R5.AC1`).
     - If `after(runTimeout)` fires: write `1\n` to `$LOCK/timed-out`, print timeout message, run `endGroup` while still tracking whether a signal arrived on `sigCh` (if a signal arrives during `endGroup`, mask further signals via `signal.Ignore` when `opts.Signals == nil`, finish `endGroup` completely, and exit with signal status `129`/`143`, `R5.AC4`; otherwise log `timed-out` incident and exit `124`, `R5.AC2`), wait for child, remove `$LOCK/group`.
     - If `sigCh` fires while running: mask further signals via `signal.Ignore` directly when `opts.Signals == nil`, run `endGroup`, wait for child, remove `$LOCK/group`, exit `129`/`143` (`R5.AC4`).
3. **Case B: pre hook or post hook exists (`exists(pre) || exists(post)`):**
   - Creates `$LOCK/post-owed` **before** launching `bash` (`R3.AC1`, `NFR4`).
   - Launches one `bash` process (`set -uo pipefail`) with two control pipes via `cmd.ExtraFiles`: fd `3` (bash -> Go status lines) and fd `4` (Go -> bash control lines `"run\n"`, `"skip\n"`, or `"go\n"`).
   - Inside that single `bash` shell (`R3.AC2`, `R3.AC3`, `R3.AC4`, `R5.AC1`, `R5.AC5`):
     1. Saves any present variables from `round.OTelSettingNames()`, sources `"$_WL_ROOT/factory.env"` if present (never referencing `$ROOT` before definition under `set -u`, and preventing `factory.env` from overwriting `ROOT`), restores and exports the saved OTel variables.
     2. Assigns `ROOT`, `LOCKS`, `RES`, `LOCK`, `DIRTY`, `PRE`, `POST`, `LOCK_STATE` from private `_WL_*` env vars, exports `LOCK_STATE`, marks all 8 `readonly`, and `unset`s all private `_WL_*` variables before running hooks or the command.
     3. Installs non-empty traps `trap '_wl_sig=129' HUP; trap '_wl_sig=143' INT TERM` (so child processes reset to `SIG_DFL` on `exec`, never inheriting `SIG_IGN`).
     4. If `$PRE` exists, sources it; on non-zero exit prints `with-lock: the pre hook of $RES failed` on stderr, writes `pre_failed 70\n` on fd `3`, skips step 5, and proceeds to step 6. Otherwise (whether `$PRE` existed and succeeded or did not exist), writes `pre_ok\n` on fd `3` and reads one line from fd `4` (retrying if `read` is interrupted by a trapped signal): on EOF or any value other than `"run"`/`"skip"`, exits immediately without running `"$@"` or `$POST` (so `SIGKILL` to `factory lock` during `$PRE` never starts the command or `$POST`); on `"skip"`, skips step 5 and enters step 6 directly without waiting for a second line on fd `4`; on `"run"`, executes step 5.
     5. Runs the command with `3>&- 4<&-` (so background children never inherit control fds, `R5.AC1`):
        - If `--run-timeout > 0`: under `set -m` / `set +m`, starts `sh -c 'echo "$$" > "$1" && shift && exec "$@"' with-lock "$LOCK/group" "$@" < /dev/null 3>&- 4<&- &`, saves `_wl_cmd_pid=$!`, writes `pgid $_wl_cmd_pid\n` to fd `3`, waits in a signal-safe loop (`while :; do _wl_sig=""; _wl_rc=0; wait "$_wl_cmd_pid" 2>/dev/null || _wl_rc=$?; [ -z "$_wl_sig" ] && break; done`), writes `done $_wl_rc\n` to fd `3`.
        - If `--run-timeout == 0`: duplicates stdin (`exec 5<&0`), starts `"$@" 0<&5 3>&- 4<&- 5<&- &`, saves `_wl_cmd_pid=$!`, immediately closes `exec 5<&-`, writes `cmd_pid $_wl_cmd_pid\n` to fd `3`, waits in the same signal-safe loop (`wait "$_wl_cmd_pid" 2>/dev/null`), writes `done $_wl_rc\n` to fd `3`.
     6. Immediately sets `trap '' HUP INT TERM` (`R5.AC5`). Unless entered via `"skip"`, reads one line from fd `4` (exiting without running `$POST` if EOF instead of `"go"`, so a `SIGKILL`'d `factory lock` never triggers `$POST`). Sources `$POST` if present, writes `post $_wl_post\n` to fd `3`, and exits `0`.
   - Go coordinates via fd `3` and fd `4`:
     - Defaults `exitCode = 70` before receiving `pre_ok` or `pre_failed 70` (so a crashing `$PRE` calling `exit` directly causes EOF on fd `3`, marks dirty, and exits `70` rather than `0`).
     - If `sigCh` fires while waiting for `pre_ok` or `pre_failed`, records `interrupted = true` and `exitCode` (`129` for `SIGHUP`, `143` for `SIGINT`/`SIGTERM`) and continues reading fd `3`.
     - On `pre_ok`: if `interrupted`, masks signals via `signal.Ignore(syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM)` directly (when `opts.Signals == nil`, without calling `signal.Stop` first) and writes `"skip\n"` to fd `4` (skipping the command and running `$POST`); otherwise writes `"run\n"` to fd `4`.
     - On `pre_failed 70`: masks signals via `signal.Ignore` directly (when `opts.Signals == nil`), keeps `exitCode = 70` (or `129`/`143` if interrupted), and writes `"go\n"` to fd `4` so `$POST` still runs (`R3.AC4`).
     - On `pgid <p>`: if already `interrupted`, runs `endGroup(p)` immediately; otherwise arms `opts.After(runTimeout)`.
     - On `cmd_pid <p>` (`--run-timeout == 0`): records `cmdPID = p`; if already `interrupted`, signals `cmdPID` directly (`syscall.SIGHUP` for `SIGHUP`; `syscall.SIGTERM` for `SIGINT`/`SIGTERM`, because non-interactive POSIX background jobs set `SIGINT` to `SIG_IGN`).
     - On `done <rc>` before timeout or signal: sets `exitCode = rc` (unless already `interrupted`), removes `$LOCK/group` (when `--run-timeout > 0`, `R5.AC1`), masks signals via `signal.Ignore` directly (when `opts.Signals == nil`), and writes `"go\n"` to fd `4`.
     - On `after(runTimeout)` (`pgid > 0`): writes `1\n` to `$LOCK/timed-out`, prints timeout message, runs `endGroup(pgid)` completely (monitoring `sigCh` during timeout kill window for `R5.AC4`), waits for `done`, removes `$LOCK/group`, logs `timed-out` incident and sets `exitCode = 124` if not interrupted (else `129`/`143`), masks signals via `signal.Ignore` directly (when `opts.Signals == nil`), and ONLY THEN writes `"go\n"` to fd `4` (`R5.AC2`, `R5.AC4`).
     - On `sigCh` while command runs: records `interrupted = true` and `exitCode` (`129` for `SIGHUP`, `143` for `SIGINT`/`SIGTERM`), masks further signals via `signal.Ignore` directly (when `opts.Signals == nil`), then runs `endGroup(pgid)` if `pgid > 0` or signals `cmdPID` directly (`syscall.SIGHUP` for `SIGHUP`; `syscall.SIGTERM` for `SIGINT`/`SIGTERM`) if `cmdPID > 0`, waits for `done`, removes `$LOCK/group` if any, and ONLY THEN writes `"go\n"` to fd `4` (`R5.AC4`).
     - Reads `post <post_rc>` from fd `3` (signals already ignored while `$POST` runs, `R5.AC5`). If `post_rc != 0` or unexpected EOF: prints `with-lock: the post hook of <res> failed`, calls `markDirty`, cats `.dirty`, leaves `.lock` and `post-owed`, preserves `exitCode` (`R3.AC6`). If `post_rc == 0`: removes `post-owed` BEFORE `os.RemoveAll(lockPath)` (`R3.AC5`), prints `with-lock: <res> released`.
4. **Release telemetry guard (`R7.AC9`):**
   - Before writing the final `lock.run` span (on every run-mode exit path, including wait timeout 75 and dirty 76), when `opts.Signals == nil`, Go calls `signal.Ignore(syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM)` directly (without calling `signal.Stop` first, avoiding any `SIG_DFL` kill window across `$POST` and `lock.run` emission), invokes `if opts.BeforeEmit != nil { opts.BeforeEmit() }`, and emits `lock.run` inside a `sync.Once`. A signal arriving during emission never emits a second span and never alters the exit code.
5. **Dirty notification (`R6.AC2`):**
   - Inside `markDirty`: writes complete 6-line content to `.<res>.dirty.<pid>`, calls `os.Link(tmp, dirtyPath)`, always unlinks `tmp`.
   - Only when `os.Link` returns `nil`: appends `dirty` to `incidents.log` (and emits `lock.incident` if telemetry enabled), then invokes `notify(fmt.Sprintf("%s is dirty", res), fmt.Sprintf("%s. Nobody can use it until it is recovered or cleared.", why))`.
   - Default `notify` (when `opts.Notify == nil`): if `filepath.Join(absFactory, "bin", "notify.sh")` is an executable regular file, runs it with `(title, body)`, discarding stdout/stderr and ignoring errors. Item G and item E later switch this default to shared in-process notification.
6. **`--recover` and `--clear` (`recover.go`):**
   - `--recover` (`R6.AC4`, `R6.AC5`, `R6.AC6`): checks `.dirty` exists, `!holderRuns`, `<lock>/root` exists and `<holder-root>/hooks/<res>.post.sh` exists, and `<lock>/state` has at least one entry. Runs fresh `bash -uo pipefail -c` with `ROOT=<holder-root>`, `RES=<res>`, `LOCK_STATE=<lock>/state` sourcing `<holder-root>/factory.env` (preserving the 8 OTel vars) and `<holder-root>/hooks/<res>.post.sh`. On exit 0: removes `post-owed` and `.dirty` before `os.RemoveAll(lockPath)`, logs `recovered` incident (`INFO`), exits 0. On non-zero: logs `recover-failed` incident (`WARN`), keeps `.dirty` and `.lock`, exits 1.
   - `--clear` (`R6.AC7`, `R6.AC8`): if `lockPath` exists and `holderRuns`, prints owner or process group error and exits 1 with no incident. If neither `.dirty` nor `.lock` exists, prints free message and exits 0 with no incident. Otherwise removes `post-owed` and `.dirty` before `os.RemoveAll(lockPath)`, logs `cleared` incident (`INFO`), exits 0.

### Shared files and merge order

| Shared file | Other items touching it | Merge order |
| --- | --- | --- |
| `internal/cli/commands.go` | K1 (`delivery merged`), G (`worktree`, `notify`), H (`agents`), I (`init`) | K1 first, then F, then G, H, I |
| `internal/cli/perm.go` | K1, G, H, I | K1 first, then F, then G, H, I |
| `internal/cli/help.go` | K1, G, H, I | K1 first, then F, then G, H, I |
| `internal/cli/help_test.go` | K1, G, H, I | K1 first, then F, then G, H, I |
| `internal/cli/cli.go` | G (wires `Env.Notify` to in-process notify) | F first, then G |
| `internal/round/round.go` | G, H, I (reuse `OTelSettingNames` and `Folder`) | F first, then G, H, I |
| `internal/round/locks.go` | Existing `status` and `close` consumers | F adds `ProcessGroupAlive` (additive) |
| `internal/checks/telemetry.go` | Delegates to `internal/spool` (keeps API unchanged) | F only |

## Options Considered

1. **Directory watching: OS-native `inotify`/`kqueue` with `--poll` fallback (chosen) vs fixed 100-200 ms `os.ReadDir` polling.**
   - *Chosen (`inotify` on Linux, `kqueue` on macOS, `--poll` fallback):* Zero idle wakeups while waiting behind long builds, sub-10 ms hand-over and dirty wakeups, uses only Go stdlib `syscall`, degrades gracefully to `--poll` on unsupported OSes or watch-limit errors, and directly fulfills `design-go-runtime.md` section 12.
   - *Alternative (200 ms `os.ReadDir` polling):* Simpler with zero OS-specific files, but burns periodic syscalls throughout long waits and adds up to 200 ms latency per hand-over.
2. **Hook execution: single Go-coordinated `bash` shell with fd 3/4 protocol (chosen) vs two separate `bash` processes for pre+command and post.**
   - *Chosen (single `bash` shell with fd 3/4):* Keeps legacy non-exported shell variables (`SAVED=$(mktemp)`) working between pre and post hooks, guarantees `endGroup` completes before `$POST` runs under `--run-timeout` or signals, keeps all 8 wrapper variables `readonly`, masks signals during `$POST`, and closes fd 3/4 on the user command so background children never hold control pipes open.
   - *Alternative (two separate `bash` shells):* Simpler control flow, but breaks legacy non-`LOCK_STATE` hooks tested in `tests/with-lock.test.sh` (`old` hooks).
3. **Shared spool writer: new `internal/spool` package (chosen) vs duplicating JSON spool writers inside `internal/lock`, `internal/checks`, and later G/H.**
   - *Chosen (`internal/spool`):* One canonical spool v1 writer for spans and logs (with `content`, `ItemOfWorktree`, `PaneAgent`), reused by `internal/checks`, `internal/lock`, item G (`factory notify`), and item H (`factory agents`).
   - *Alternative (extending `internal/checks/telemetry.go` and importing `internal/checks` from `internal/lock` and G/H):* Couples unrelated packages (`lock`, `notify`, `agents`) to delivery preflight and `walden` validation.
4. **0.5.0 interoperability fixture (`R4.AC10`): frozen `internal/lock/testdata/with-lock-0.5.0.sh` (chosen, question 3 default A) vs `git show v0.5.0:scripts/with-lock.sh` at test time.**
   - *Chosen (frozen `testdata/` fixture):* Works offline and on CI shallow clones (`actions/checkout` defaults to `fetch-depth: 1`), stays runnable after stage-3 script removal, and sits outside `scripts/`.
   - *Alternative (`git show v0.5.0:...`):* Leaves zero Bash files in the tree, but fails on CI shallow clones unless `.github/workflows/tests.yml` changes to full fetch.

## Simplicity And Elegance Review

- **Zero external dependencies and minimal seams.** Every seam on `lock.Options` (`Now`, `After`, `Signals`, `Notify`, `Watch`, `PID`, `PIDAlive`, `PGIDAlive`, `BeforeEmit`) closes a specific testability gap identified in the matrix below; `cli.Env` gains only `Notify` because `Now`, `After`, and `Signals` already exist on `cli.Env`.
- **Single source of truth for `factory.env`, locks, and spool.** `factory lock` reuses `round.Folder.LockDir()`, `round.Folder.TelemetryEnabled()`, `round.Folder.Panes()`, `round.ProcessAlive()`, and `git.TopLevel()`/`git.Head()`, eliminating the duplicate parsers listed in `design-go-runtime.md` section 2.
- **No unnecessary Bash when no hooks exist.** Resources without hooks (such as `wf-suite`) run directly from Go without starting a hook `bash` wrapper, while resources with hooks reuse one short, Bash 3.2-compatible runner.

## Failure Modes And Tradeoffs

- **Kernel watch limits or NFS without local notify events:** If `inotify`/`kqueue` initialization fails (`EMFILE`/`ENOSPC`) or the lock directory sits on a remote filesystem that delivers no local events, the wait loop falls back automatically to the `--poll` timer without failing or changing exit codes.
- **Holder or waiter killed with `SIGKILL`:** `SIGKILL` produces no directory unlink event in `$LOCKS` or `$QUEUE`, so detection relies on the `--poll` fallback timer (the same behavior as 0.5.0 `scripts/with-lock.sh`).
- **PID/PGID recycling after crash:** As in `scripts/with-lock.sh`, if the OS reassigns a dead holder's PID or orphaned PGID to an unrelated live process, callers treat the lock as held (conservative wait, never allowing two concurrent holders). Queue self-eviction explicitly handles a stale queue entry carrying the caller's own recycled PID (`R4.AC4`).
- **Hook calling `exit` directly:** If a broken hook calls `exit` inside the bash wrapper before writing `post <rc>` on fd 3, Go observes EOF on fd 3, treats the post hook as failed, and marks the resource dirty (fail-closed, `NFR4`).
- **0.5.0 `with-lock.sh` waiting behind a 0.6.0 `factory lock`:** When 0.6.0 releases the lock, a 0.5.0 waiter still waits up to its own `--poll` before noticing; any 0.6.0 waiter behind that 0.5.0 waiter wakes via watch, sees `ahead > 0`, paces its stderr message, and never steals the 0.5.0 waiter's turn (`R4.AC6`, `R4.AC7`, `R4.AC10`).
- **Non-blocking operator question 3 (0.5.0 fixture location):** Designed with default A (`internal/lock/testdata/with-lock-0.5.0.sh`). If the operator chooses another option, only the fixture-loading helper of `TestLock_R4_AC10_Interop050` changes.

## Verification Plan

All Go proofs live under `internal/spool`, `internal/lock`, `internal/round`, `internal/checks`, and `internal/cli`, run with `go test -v -count=1`, make zero network requests, and tag any real-process deadline constant with `// clock-bound` (`NFR2`).

- **Inner-loop unit and in-process CLI tests (`go test ./internal/spool ./internal/round ./internal/checks ./internal/lock ./internal/cli`):**
  - Argument parsing, `--` verbatim passthrough, invalid resource names, whole-seconds parsing (`08` -> 8, >9-digit clamp, 1-line `with-lock:` errors), mode conflicts, `--help`, `factory help <role>`, and zero Herdr calls (`R1.AC1` to `R1.AC7`).
  - `LOCK_DIR` precedence, journal file order (`pane` before `owner`, `head` in/out of git), stale dead lock takeover (with and without `root`), and fake-clock unsigned lock age boundary at 60s (`R2.AC1` to `R2.AC7`).
  - Pre/post hooks (`LOCK_STATE` hooks, legacy non-exported shell vars, `hooks/README.md` container-tag example, OTel env preservation across `factory.env`, `readonly` guard on `LOCK`, failing pre hook exit 70 with post hook still running, failing post hook dirty mark preserving exit code) (`R3.AC1` to `R3.AC6`).
  - Queue join/leave, FIFO order, no queue jumping, monotonic turns, dead and own-PID eviction, external turn deletion self-heal, fake-watcher and real-watcher prompt hand-over/dirty wake under `--poll 30`, paced stderr lines, fake-clock `--timeout` exactness, and signal-in-wait exit 129/130/143 (`R4.AC1` to `R4.AC9`, `R5.AC3`).
  - Atomic `markDirty` concurrency (one incident, one notification), `incidents.log` TSV format for all 5 kinds, `--recover` happy path and all refusal/failure branches, `--clear` free/dirty/live branches (`R6.AC1` to `R6.AC8`).
  - Telemetry disabled no-op, `lock.run` span fields and all 6 `lock.outcome` values, `wait_ms + hold_ms` within 2 ms, contention and same-factory/other-factory holder attribution, no span on `--recover`/`--clear`/`--help`/exit 2, `lock.incident` log fields and `span_id` link, concurrent 3 KB spool appends, write-error isolation, and mid-emit `SIGTERM` single-span test via `BeforeEmit` (`R7.AC1` to `R7.AC9`), cross-checked with `internal/telemetry.ParseLine` and `internal/telemetry.ExportPass` against `internal/telemetry/telemetrytest.NewCollector(t)`.
  - `--run-timeout` empty stdin, fast exit leaving background child for `--recover`, timeout killing child-spawning command, `SIGSTOP`-stopped command, and `SIGTERM`-ignoring child, and `SIGTERM`/`SIGHUP` during hold (both `--run-timeout == 0` and `> 0`, during `$PRE`, and during the post-timeout kill window) — all tested in-process via `lock.Execute` with `clocktest.Clock` (`Options.After = clk.After`) plus real child processes and real `bash` post hooks, advancing `clk` through timeout and 5x1s grace in milliseconds with zero whole-second wall sleeps (`R5.AC1`, `R5.AC2`, `R5.AC4`).
  - Real-filesystem folder-watch prompt hand-over and dirty wakeup (`R4.AC6`): run in-process via `lock.Execute` with the real OS `Watch` and real `time.After` (`--poll 30`), waiting until `<res>.queue/1` exists and stderr prints `"waiting 30s"` (ensuring the waiter is parked in the watcher) before removing `<res>.lock` or linking `<res>.dirty`, asserting elapsed `< 1s` (`// clock-bound`, free of binary startup jitter), verifying turn-2 does not steal turn 1, and confirming a no-op watcher does not wake early.
- **Subprocess real-OS tests (short, bounded with `// clock-bound`, still inside `go test ./internal/lock`):**
  - Signal masking during a short real post hook (`R5.AC5`) and `SIGKILL` orphaned process group holding lock until its child ends (`R5.AC6`, `R5.AC7`).
  - **0.5.0 interoperability test (`R4.AC10`):** compiles `cmd/factory` into `t.TempDir()` and runs `internal/lock/testdata/with-lock-0.5.0.sh` alongside `factory lock` against one shared `LOCK_DIR` (mutual exclusion, 0.5.0-before-0.6.0 FIFO even with watch wakeup, 0.6.0-before-0.5.0 FIFO, and cross-binary dirty refusal + `--recover` + `--clear`).
- **Cross-compile and repo gates:** `gofmt -l .`, `go vet ./...`, `GOOS=darwin go build ./cmd/factory` (verifying `watcher_darwin.go` compiles on Linux too), `tests/lint.sh`, and existing `tests/with-lock.test.sh` untouched (`C3`, `NFR1`).

### Testability Matrix

*Mode: review of the drafted design. Language: Go (`go.mod` 1.22, stdlib only; no `testing/synctest`). Footprint: `internal/cli/{cli,commands,perm,help,help_test,lock}.go`, `internal/checks/telemetry.go`, `internal/round/{round,locks}.go`, `internal/git/git.go`, `internal/spool/*`, `internal/lock/*`.*

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | Call `cli.Main` with `lock --factory <dir> plain -- sh -c ... --help --factory` | Exit code and command stdout | Value stated by criterion (`--help\|--factory`) | example | inner loop | none |
| `R1.AC2` | Call `cli.Main` with missing, `""`, `-bad`, `a/b` resource | Exit code 2, stderr, lock dir listing | Value stated by criterion | example | inner loop | none |
| `R1.AC3` | Call `cli.Main` with invalid `--timeout`/`--run-timeout`/`--poll`, `08`, and `9223372036854775808` behind holder | Exit code 2, 1-line `with-lock:` stderr, holder lock unchanged; parsed ints | Value stated by criterion | example | inner loop | none |
| `R1.AC4` | Call `cli.Main` with missing `--`, empty command, unknown option, `--recover --clear`, incompatible flags, trailing args | Exit code 2, stderr, lock dir listing | Value stated by criterion | example | inner loop | none |
| `R1.AC5` | Call `cli.Main` with `lock --help`, `lock -h`, `lock plain --help` | Exit code 0, stdout `usage: factory lock`, empty stderr, untouched lock dir | Value stated by criterion | example | inner loop | none |
| `R1.AC6` | Call `cli.Main` with `--help` and `help <role>` for all 6 roles | Stdout command lists and example `--help` pass | Value stated by criterion | example | inner loop | none |
| `R1.AC7` | Call `cli.Main` with `lock plain -- true` from agent pane, foreign pane, and unset pane with fake Herdr | Exit code 0 and `fakeHerdr.Calls()` | Value stated by criterion (0 Herdr calls) | example | inner loop | none |
| `R2.AC1` | Run `lock.Execute` with `factory.env` `LOCK_DIR` (incl. `~/...`) + env `LOCK_DIR`, `XDG_STATE_HOME`, and default `HOME` | Created `<locks>/<res>.lock` path observed by command | Value stated by criterion | example | inner loop | none |
| `R2.AC2` | Launch concurrent `lock.Execute` calls on one resource with distinct `Options.PID` and matching `PIDAlive` touching an overlap marker | Overlap marker absent and all callers exit 0 | Invariant (zero concurrent holders) | property | inner loop | Gap 5 (accepted) |
| `R2.AC3` | Run command inspecting `$LOCK_STATE/..` in git worktree and outside git, with telemetry on + `HERDR_PANE_ID`; run `round.ReadLocks` | Files `pane`, `owner`, `root`, `state/`, `head` (absent outside git) and `status` view | Worked example (`git rev-parse`, `status`) | contract | inner loop | none |
| `R2.AC4` | Run `lock.Execute` on `plain` with `sh -c 'echo out; exit 7'` | Exit code 7, stdout `out\n`, stderr `with-lock: plain released`, `.lock` gone | Value stated by criterion | example | inner loop | none |
| `R2.AC5` | Pre-populate `<res>.lock` with dead PID (with and without `root`, no `post-owed`) and run `lock.Execute` | Exit code 0, stderr notice (`older with-lock` when no `root`), no `.dirty` | Value stated by criterion | example | inner loop | Gap 5 (accepted) |
| `R2.AC6` | Pre-populate empty `<res>.lock` with mtime 61s before injected `Now`; run `lock.Execute` | Exit code 0, stderr `removing an unsigned lock older than a minute` | Value stated by criterion | example | inner loop | Gap 1 (accepted) |
| `R2.AC7` | Pre-populate empty `<res>.lock` with mtime 30s before injected `Now`; run with `--timeout 1` and `clocktest.Clock` | Exit code 75, `<res>.lock` still exists | Value stated by criterion | example | inner loop | Gap 1 (accepted) |
| `R3.AC1` | Run with pre hook checking `-e "$LOCK/post-owed"`, and run without hooks | Pre hook observes `post-owed`; plain resource creates no `post-owed` | Value stated by criterion | example | inner loop | none |
| `R3.AC2` | Run with `LOCK_STATE` hooks, legacy `SAVED=$(mktemp)` hooks, `factory.env` vars, and empty env `OTEL_EXPORTER_OTLP_ENDPOINT=""` | Shared file restored, exported var seen by command, OTel env preserved | Worked example (`hooks/README.md` + `old`) | example | inner loop | none |
| `R3.AC3` | Run with pre hook assigning `LOCK="<precious>"` | Stderr readonly error, `<precious>` intact, `<locks>/<res>.lock` removed | Value stated by criterion | example | inner loop | none |
| `R3.AC4` | Run with failing pre hook + succeeding post hook, and failing pre + failing post | Exit 70, command marker absent, post ran, lock released or marked dirty | Value stated by criterion | example | inner loop | none |
| `R3.AC5` | Run succeeding pre and post hooks | Neither `.lock` nor `.dirty` exists, stderr `with-lock: <res> released` | Value stated by criterion | example | inner loop | none |
| `R3.AC6` | Run command exiting 0 (and 7) with failing post hook | Original exit status preserved, `.dirty` and `post-owed` present, `dirty` incident logged, next call exits 76 | Value stated by criterion | example | inner loop | none |
| `R4.AC1` | Start waiter behind live holder | `<res>.queue/<turn>` and `.<res>.queue.<pid>` exist with `<pid> <factory>\n` | Value stated by criterion | example | inner loop | none |
| `R4.AC2` | Complete wait via acquire, timeout (75), dirty (76), and signal | Queue turn file and `.<res>.queue.<pid>` absent | Invariant (no leaked queue files) | example | inner loop | Gap 1, Gap 2 (accepted) |
| `R4.AC3` | Contend 3 waiters (`--poll 5,2,1`), re-acquire chain, late arrival after W1 leaves, and free resource with dead queue | Command output order file (`W1 W2 W3`, `chain waiter chain`, `W1 W2 W3 W4`) and immediate free acquire | Invariant (FIFO, monotonic turns) | example | inner loop | Gap 4, Gap 5 (accepted) |
| `R4.AC4` | Place dead-PID and own-PID queue entries ahead of caller and run `lock.Execute` | Stale entries removed, caller acquires without waiting | Value stated by criterion | example | inner loop | Gap 5 (accepted) |
| `R4.AC5` | Delete waiter's turn file externally (slot left free, and slot taken by newcomer) | Waiter re-links same slot or takes back slot and prints updated ahead count | Value stated by criterion | example | inner loop | Gap 4 (accepted) |
| `R4.AC6` | Run `lock.Execute` in-process (`--poll 30`, real OS `Watch` + real `time.After`), wait until `<res>.queue/1` exists and stderr prints `waiting 30s`, then remove `<res>.lock` or link `<res>.dirty` (plus no-op watcher control and live turn-1 hold) | Command starts or exits 76 in `< 1s` (`// clock-bound`); no-op watcher does not wake early; turn-2 does not steal turn 1 | Value stated by criterion | contract | inner loop | Gap 4 (accepted) |
| `R4.AC7` | Trigger multiple watch events behind held lock, free lock with live turn 1, and orphan group using injected `Clock` and `Watch` | Stderr lines match exact templates and count stays paced to state changes + `--poll` | Value stated by criterion | example | inner loop | Gap 1, Gap 4, Gap 5 (accepted) |
| `R4.AC8` | Wait behind live holder (and stopped waiter on free lock) with `--timeout 1 --poll 30` on `clocktest.Clock` | Exit 75 at `t = 1s`, stderr matches `^with-lock: <res> is still held after [0-9]+s`, command never ran | Value stated by criterion (`LOCK_BUSY` regex) | example | inner loop | Gap 1 (accepted) |
| `R4.AC9` | Release holder before `--timeout 3` expires via watch or clock advance | Exit 0 and command marker created | Value stated by criterion | example | inner loop | Gap 1, Gap 4 (accepted) |
| `R4.AC10` | Run compiled `factory lock` and frozen `internal/lock/testdata/with-lock-0.5.0.sh` against one shared `LOCK_DIR` | Mutual exclusion, 0.5.0-first and 0.6.0-first FIFO order files, cross-binary exit 76 and `--recover`/`--clear` | Reference implementation (0.5.0 script) | differential | inner loop | Gap 6 (accepted) |
| `R5.AC1` | Run `--run-timeout 10` with piped stdin, `exit 7`, and background child + failing post hook followed by `--recover` | Stdout `[]`, exit 7, `group` absent after fast exit, `--recover` exits 0 while child lives | Value stated by criterion | example | inner loop | none |
| `R5.AC2` | Run `lock.Execute` in-process with `clocktest.Clock` (`Options.After = clk.After`) + real child processes (child-spawning, `SIGSTOP`-stopped, `SIGTERM`-ignoring) and real `bash` post hook checking child liveness | Exit 124, child dead before post hook, `timed-out` in `incidents.log`, `.lock` gone (zero whole-second wall sleeps) | Value stated by criterion | example | inner loop | Gap 1 (accepted) |
| `R5.AC3` | Send `SIGHUP`, `SIGINT`, `SIGTERM` via `Options.Signals` while waiting (telemetry off and on) | Exit 129, 130, 143, queue empty, command never ran | Value stated by criterion | example | inner loop | Gap 2 (accepted) |
| `R5.AC4` | Send `SIGTERM` and `SIGHUP` via `Options.Signals` during `--run-timeout` hold, during post-timeout kill window (with `clocktest.Clock`), during `$PRE`, and during `--run-timeout == 0` hold (with and without hooks) | Exit 143 and 129, child dead before post hook (or command never started if signalled in `$PRE`), `.lock` removed | Value stated by criterion | example | inner loop | Gap 1, Gap 2 (accepted) |
| `R5.AC5` | Send `SIGTERM` and `SIGHUP` to subprocess while slow post hook runs | Shared state restored, `.lock` gone, no `.dirty` | Value stated by criterion | example | inner loop | Gap 2 (accepted) |
| `R5.AC6` | Kill `--run-timeout` holder with `SIGKILL` while command's child runs; run next waiter, `--clear`, `--recover` | Waiter exits 75 naming `process group <pgid>` with no `.dirty`; `--clear` and `--recover` exit 1 keeping `owner` | Value stated by criterion | example | inner loop | Gap 5 (accepted) |
| `R5.AC7` | End orphaned child from `R5.AC6` and run next call (without hooks and with `post-owed`) | Exits 0 and runs without hooks; marks dirty and exits 76 with `post-owed` | Value stated by criterion | example | inner loop | Gap 5 (accepted) |
| `R6.AC1` | Run against pre-existing `.dirty` and against dead `post-owed` lock; run `status.Read` | Exit 76, command not run, stderr prints `.dirty` + refusal, `.lock` kept, `factory status` shows Attention | Value stated by criterion | example | inner loop | none |
| `R6.AC2` | Race concurrent callers with distinct `Options.PID` and matching `PIDAlive` on dead `post-owed` lock (also with failing/noisy `Options.Notify`) | All exit 76, zero `.dirty.<pid>` leftovers, 1 `dirty` line in `incidents.log`, `Notify` called once | Invariant (exactly-once atomic link) | property | inner loop | Gap 3, Gap 5 (accepted) |
| `R6.AC3` | Trigger `timed-out`, `dirty`, `recover-failed`, `recovered`, and `cleared` | `incidents.log` has 5 TAB-separated lines with UTC timestamps and exact kinds | Value stated by criterion | example | inner loop | none |
| `R6.AC4` | Run `--recover` on dirty `LOCK_STATE` lock from holder's factory (including `hooks/README.md` example) | Shared state restored, `.dirty` and `.lock` gone, `recovered` logged, exit 0 | Worked example (`hooks/README.md`) | example | inner loop | none |
| `R6.AC5` | Run `--recover` when clean, holder alive, group alive, `root` missing, post hook missing, or `LOCK_STATE` empty | Exit 1, explanatory stderr (`LOCK_STATE` named when empty), `.dirty`/`.lock` untouched, 0 new incidents | Value stated by criterion | example | inner loop | Gap 5 (accepted) |
| `R6.AC6` | Run `--recover` with failing post hook | Exit 1, `.dirty` and `.lock` intact, `recover-failed` appended to `incidents.log` | Value stated by criterion | example | inner loop | none |
| `R6.AC7` | Run `--clear` on free resource, on dirty resource, and on dead lock | Exit 0; free logs no incident; dirty/dead removes `.dirty`/`.lock` and logs `cleared` | Value stated by criterion | example | inner loop | none |
| `R6.AC8` | Run `--clear` against live holder PID and live orphaned PGID | Exit 1, stderr names owner or process group, `.lock` intact, 0 new incidents | Value stated by criterion | example | inner loop | Gap 5 (accepted) |
| `R7.AC1` | Run all modes with endpoint unset, empty env over `factory.env`, and `OTEL_SDK_DISABLED=true` | `state/telemetry/` untouched or absent, zero subprocesses, zero HTTP | Value stated by criterion | example | inner loop | none |
| `R7.AC2` | Run enabled calls for exits 0, 7, 70, 75 (timeout & cmd), 76 (dirty & cmd), 124, signals (wait & hold), in/out of item worktree with `HERDR_PANE_ID` | Spool JSON lines parsed by Go + `internal/telemetry.ParseLine` + `ExportPass` against `telemetrytest.Collector` | Contract (`internal/telemetry` + `script-event-hooks`) | contract | inner loop | Gap 1, Gap 2, Gap 7 (accepted) |
| `R7.AC3` | Run enabled waiter behind same-factory holder (with pane + item worktree) and behind other-factory holder | `lock.contended=true`, `lock.holder.agent`/`item` vs `lock.holder.other_factory=true` | Value stated by criterion | example | inner loop | Gap 1, Gap 7 (accepted) |
| `R7.AC4` | Run enabled calls on free lock, dirty lock, dead stale lock, and free lock behind queue | `lock.contended=false` and all `lock.holder.*` absent | Value stated by criterion | example | inner loop | Gap 5 (accepted) |
| `R7.AC5` | Run enabled `--recover`, `--clear`, `--help`, `-h`, and invalid-arg calls | Zero `lock.run` lines in `state/telemetry/events.jsonl` | Value stated by criterion | example | inner loop | none |
| `R7.AC6` | Trigger all 5 incident kinds with telemetry enabled (run mode and `--recover`/`--clear`) | `lock.incident` count equals `incidents.log` count, exact severities, `content.lock.incident.detail`, matching `span_id`/`item` in run mode, parsed by `internal/telemetry.ParseLine` and exported via `ExportPass` | Contract (`internal/telemetry`) | contract | inner loop | Gap 7 (accepted) |
| `R7.AC7` | Launch 8 concurrent goroutines (distinct per-worker resources `r0`..`r7`) running 25 calls each with 3 KB command against listening mock collector | 200 whole valid JSON lines, 0 requests to mock collector | Invariant (200 whole lines, 0 HTTP) | property | inner loop | Gap 7 (accepted) |
| `R7.AC8` | Replace `state/telemetry` with a regular file and run `sh -c 'echo cmd-out; exit 7'` enabled | Exit 7, stdout `cmd-out\n`, stderr warns naming `state/telemetry` | Value stated by criterion | example | inner loop | none |
| `R7.AC9` | Run enabled `--timeout 1` with `Options.BeforeEmit` injecting `SIGTERM` into `Options.Signals` | Exit 75 and exactly 1 `lock.run` line with `exit_code=75` | Value stated by criterion | example | inner loop | Gap 2 (accepted) |

**Gaps and smallest changes:**

- **Gap 1** (`R2.AC6`, `R2.AC7`, `R4.AC7`, `R4.AC8`, `R4.AC9`, `R5.AC2`, `R5.AC4`, `R7.AC2`, `R7.AC3`): controllability gap on wall clock and timers. Proposed change: inject `Now func() time.Time` and `After func(time.Duration) <-chan time.Time` in `internal/lock#Options` (wired from `internal/cli#Env.Now` and `Env.After`) and drive with `internal/clocktest.Clock`. State: **accepted**.
- **Gap 2** (`R4.AC2`, `R5.AC3`, `R5.AC4`, `R5.AC5`, `R7.AC2`, `R7.AC9`): controllability gap on OS signals and mid-emit signal timing. Proposed change: inject `Signals <-chan os.Signal` (wired from `internal/cli#Env.Signals`) and `BeforeEmit func()` in `internal/lock#Options`, plus subprocess signal tests for real bash post-hook masking. State: **accepted**.
- **Gap 3** (`R6.AC2`): controllability and observability gap on desktop/Herdr notifications. Proposed change: inject `Notify func(title, body string)` in `internal/cli#Env` and `internal/lock#Options` (defaulting to the factory's `notify.sh` script under `bin/` if executable). State: **accepted**.
- **Gap 4** (`R4.AC3`, `R4.AC5`, `R4.AC6`, `R4.AC7`, `R4.AC9`): controllability gap on directory watch wakeups. Proposed change: inject `Watch func(dirs ...string) (DirWatcher, error)` in `internal/lock#Options`, paired with one real-filesystem watcher test. State: **accepted**.
- **Gap 5** (`R2.AC2`, `R2.AC5`, `R4.AC3`, `R4.AC4`, `R4.AC7`, `R5.AC6`, `R5.AC7`, `R6.AC2`, `R6.AC5`, `R6.AC8`, `R7.AC4`): controllability gap on arbitrary dead/live PIDs, PGIDs, recycled own PID, and distinct concurrent in-process callers. Proposed change: inject `PID int`, `PIDAlive func(int) bool`, and `PGIDAlive func(int) bool` in `internal/lock#Options` (defaulting to `os.Getpid()`, `round.ProcessAlive`, `round.ProcessGroupAlive`), paired with real-process tests for `R5.AC6` and `R5.AC7`. State: **accepted**.
- **Gap 6** (`R4.AC10`): controllability gap after item E deletes `scripts/with-lock.sh` on shallow CI clones. Proposed change: keep a frozen 0.5.0 fixture at `internal/lock/testdata/with-lock-0.5.0.sh` (question 3 default A) executed by `TestLock_R4_AC10_Interop050`. State: **accepted**.
- **Gap 7** (`R7.AC2`, `R7.AC3`, `R7.AC6`, `R7.AC7`): oracle gap for telemetry exporter compatibility. Proposed change: validate Go-emitted spool records against `internal/telemetry.ParseLine` and `internal/telemetry.ExportPass` with `internal/telemetry/telemetrytest.NewCollector(t)` in `internal/spool/spool_test.go` and `internal/lock/telemetry_test.go` (isolating `Options.Sources: []telemetry.Source{}` so spool export checks do not depend on ambient sessions). State: **accepted**.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `internal/cli/cli.go` (`SplitDash`), `internal/cli/lock.go`, `internal/lock` (`ValidResource`, `ParseSeconds`), `internal/cli/{commands,perm,help,help_test}.go`; verified by `R1.AC1` to `R1.AC7` CLI tests. |
| `R2` | `internal/round#Folder.LockDir`, `internal/lock` (`acquire`, journal writer, stale/unsigned lock takeover), `internal/git` (`TopLevel`, `Head`); verified by `R2.AC1` to `R2.AC7` lock and status tests. |
| `R3` | `internal/lock/hooks.go` (single bash runner, `factory.env` with `round.OTelSettingNames`, `readonly` guards, `post-owed` ordering, pre/post failure handling); verified by `R3.AC1` to `R3.AC6` hook tests. |
| `R4` | `internal/lock/queue.go`, `internal/lock/watcher_{linux,darwin,other}.go`, `internal/lock/acquire.go` (FIFO turns, watch + `--poll` fallback, paced stderr, monotonic `--timeout`, 0.5.0 interop); verified by `R4.AC1` to `R4.AC10` queue, watcher, and `testdata/with-lock-0.5.0.sh` differential tests. |
| `R5` | `internal/lock/exec.go` and `hooks.go` (`Setpgid`, `<lock>/group` before `exec`, `endGroup`, signal handling in wait/hold/release, `round.ProcessGroupAlive` for orphaned groups); verified by `R5.AC1` to `R5.AC7` unit and subprocess tests. |
| `R6` | `internal/lock/dirty.go`, `incidents.go`, `recover.go` (atomic `os.Link` dirty mark, `Notify` seam, TSV `incidents.log`, `--recover`, `--clear`); verified by `R6.AC1` to `R6.AC8` recovery and concurrency tests. |
| `R7` | `internal/spool` (`TelemetryEnabled`, `EmitSpan`, `EmitLog`, `ItemOfWorktree`, `PaneAgent`) and `internal/lock` (`lock.run`, `lock.incident`, `BeforeEmit` single-span signal guard); verified by `R7.AC1` to `R7.AC9` spool and `internal/telemetry` exporter contract tests. |
| `NFR1` | Stdlib-only Go 1.22 (`go.mod` zero `require`), POSIX/Bash 3.2 hook runner, `watcher_{linux,darwin,other}.go`; verified by `gofmt`, `go vet ./...`, `go test ./...`, and `GOOS=darwin go build ./cmd/factory`. |
| `NFR2` | Injected seams (`Now`, `After`, `Signals`, `Notify`, `Watch`, `PID`, `PIDAlive`, `PGIDAlive`, `BeforeEmit`), `internal/clocktest`, offline loopback mock collector, `// clock-bound` tags on real-process deadlines. |
| `NFR3` | Direct argv execution (`exec.Command` and bash `"$@"` positional parameters), strict `ValidResource` and `ParseSeconds` validation before any path or shell call. |
| `NFR4` | Explicit risky-step ordering in `lock.Execute`, `acquire`, `hooks`, `exec`, `markDirty`, `free` (validate -> `pane` before `owner` -> `post-owed` before pre -> `group` before `exec` -> `endGroup` before post -> atomic `os.Link` dirty -> unlink `post-owed`/`.dirty` before `rm -rf .lock`). |
| `NFR5` | Early disabled gate in `internal/spool`, single `O_APPEND` write in-process with zero subprocesses and zero network calls, error isolation printing one stderr warning without changing exit status or stdout. |
