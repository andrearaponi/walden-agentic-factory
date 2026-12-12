---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-11T23:10:57Z
last_modified: 2026-12-11T23:10:57Z
approved_fingerprint: sha256:320d26df154525dbb6216df20f27202d4fa1c397f339441e6d9643ccc98e0dd4
source_requirements_approved_at: 2026-12-11T21:29:14Z
source_requirements_fingerprint: sha256:914b562e67ca234f2145692d80b568e717adc699862ef7a48d0362bd85767943
---

# Feature Design

<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-04 -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-11, for the stage-4 revision telemetry-out -->

## Architecture

This feature adds two focused internal packages (`internal/worktree` and `internal/notify`), extends `internal/git` with worktree and branch-ref helpers in a new file `internal/git/worktree.go`, extends `internal/herdr` with `NotifySound`, and registers `factory worktree main|add|integration|list` and `factory notify` in `internal/cli`. It reuses `internal/spool.EmitLog` and `internal/cli.Env.Notify` introduced by `factory-lock` (item F), `internal/round.Folder` (`Setting`, `TelemetryEnabled`), `internal/git` (`Fetch`, `SymbolicRefShort`, `Resolve`, `ShortHead`), and `internal/view.MachineZone()`. Everything uses only the Go standard library (`go.mod` stays at Go 1.22 with zero `require` directives, `NFR1`, `C5`).

**Revision `telemetry-out` (stage 4, 2026-12-11).** Stage 4 removes the 17 Python telemetry and session-cost scripts and replaces them with `internal/telemetry` (`bin/factory telemetry export`, `otel-core-and-exporter`):
- No production code in `internal/worktree`, `internal/notify`, `internal/git`, `internal/herdr`, or `internal/cli` changes.
- Files changed by item E:
  - `internal/notify/telemetry_test.go`: replace `python3 -B` calls to the removed Python spool parser and exporter with `internal/telemetry.ParseLine` and `internal/telemetry.ExportPass` against `internal/telemetry/telemetrytest.NewCollector(t)` (both `metadata` and `full` capture modes, passing `Options.Sources: []telemetry.Source{}`), and replace the removed Python sentinel file in `R6.AC1` and `R6.AC4` with a failing executable sentinel at `<factory>/bin/factory` plus `t.Setenv("PATH", "")` (since `Herdr` and `Desktop` are injected fakes) so zero-subprocess verification remains enforced.
  - `internal/cli/worktree_notify_test.go` (`TestWorktreeNotify_EndToEnd_Binary`): replace the `python3 -B` spool check with `internal/telemetry.ParseLine`.

### Package layout and reuse from `factory-lock`

| Package | Responsibility | Consumed by |
| --- | --- | --- |
| `internal/worktree` (new) | Validation (`ValidPathSegment`, `Slug`), `Main`, `Add`, `Integration`, and `List` implementing `factory worktree` without touching `board/`, `state/events.lock`, or telemetry (`R1`–`R3`, `NFR5`). | `internal/cli/worktree.go`. |
| `internal/notify` (new) | Displayed title formatting, `state/notifications.log` append, `FACTORY_NOTIFY_SILENT=1` check, `Herdr` -> `osascript` -> `notify-send` -> `\a` cascade with 10-second timeout per notifier, stdout summary, and `operator.notify` emission via `internal/spool.EmitLog` (`R4`–`R6`, `NFR4`). | `internal/cli/notify.go` and default `internal/cli.Env.Notify` (used by `factory lock` dirty marks). |
| `internal/git` (extended in `worktree.go`) | Non-interactive helpers (`IsGitDir`, `TopLevelNoLocks`, `RefExists`, `RemoteBranchExists`, `WorktreeAddDetached`, `CheckoutDetached`, `WorktreeAddBranch`, `CurrentBranch`, `DirtyTrackedCount`), reusing existing `Fetch`, `SymbolicRefShort`, `Resolve`, `ShortHead`, `nonInteractiveEnv`, and `runCloseGit`. | `internal/worktree`. |
| `internal/herdr` (extended) | Adds `NotifySound(ctx, title, body, sound string) error` to `Client`, `CLI`, and `herdrtest.Fake`, preserving existing `Notify(ctx, title, body)` unchanged for `factory ask` (`C2`, `C4`). | `internal/notify`. |
| `internal/spool` (reused from F) | `EmitLog` appends `operator.notify` spool version 1 log lines in-process with zero subprocesses (`C1`, `R6`). | `internal/notify`. |
| `internal/cli` (extended) | Adds `worktree.go`, `notify.go`, `Env.Desktop`, wires default `Env.Notify` to `internal/notify.Send`, and registers the five commands in `commands.go`, `perm.go`, `help.go`, and `help_test.go` (`R7`, `C2`). | `cmd/factory`, `internal/lock` via `Env.Notify`. |

### Git helpers (`internal/git/worktree.go`)

All new helpers live in `internal/git/worktree.go` (existing `git.go` and `close.go` remain unmodified). Every mutating or remote-querying command sets `cmd.Stdin = nil` and `cmd.Env = nonInteractiveEnv()` (`GIT_TERMINAL_PROMPT=0`, `R1.AC3`). Every read-only command used by `worktree list` adds `--no-optional-locks` (`R3.AC3`, `NFR5`):

```go
package git

func IsGitDir(dir string) bool
func TopLevelNoLocks(dir string) (string, error)
func RefExists(dir, fullRef string) (bool, error)
func RemoteBranchExists(ctx context.Context, dir, remote, branch string) (bool, error)
func WorktreeAddDetached(dir, dst, base string) error
func CheckoutDetached(dir, base string) error
func WorktreeAddBranch(dir, branch, dst, base string) error
func CurrentBranch(dir string) (string, error)
func DirtyTrackedCount(dir string) (int, error)
```

Key behaviors of `internal/git/worktree.go`:

1. `IsGitDir(dir)` verifies `os.Stat(dir)` is a directory and runs `git --no-optional-locks -C <dir> rev-parse --git-dir`.
2. `TopLevelNoLocks(dir)` runs `git --no-optional-locks -C <dir> rev-parse --show-toplevel` with `Stdin = nil` and `nonInteractiveEnv()`.
3. `RefExists(dir, fullRef)` runs `git -C <dir> show-ref --verify --quiet -- <fullRef>`; exit 0 returns `(true, nil)`, exit 1 returns `(false, nil)`, any other error returns `(false, err)`.
4. `RemoteBranchExists(ctx, dir, remote, branch)` runs `git -C <dir> ls-remote --exit-code -- <remote> refs/heads/<branch>` via `exec.CommandContext` with `Stdin = nil` and `nonInteractiveEnv()`; exit 0 returns `(true, nil)`, exit 2 returns `(false, nil)`, and any other exit status (such as `128`) returns `(false, err)` (`R2.AC3`, `R2.AC4`).
5. `WorktreeAddDetached(dir, dst, base)` runs `git -C <dir> worktree add -q --detach -- <dst> <base>`.
6. `CheckoutDetached(dir, base)` runs `git -C <dir> checkout -q --detach <base>`.
7. `WorktreeAddBranch(dir, branch, dst, base)` runs `git -C <dir> worktree add -q --no-track -b <branch> -- <dst> <base>`.
8. `CurrentBranch(dir)` runs `git --no-optional-locks -C <dir> branch --show-current` (returning `""` when detached).
9. `DirtyTrackedCount(dir)` runs `git --no-optional-locks -C <dir> status --porcelain --untracked-files=no` and counts non-empty lines.

### Worktree engine (`internal/worktree`)

```go
package worktree

type MainOptions struct {
	Factory  string
	Repo     string
	Checkout string
	Base     string // empty: remote HEAD, else <remote>/main
	Stdout   io.Writer
}

type AddOptions struct {
	Factory  string
	Repo     string
	Checkout string
	Feature  string
	Base     string
	Branch   string // empty: [<BRANCH_PREFIX>/]<feature>
	Stdout   io.Writer
}

type IntegrationOptions struct {
	Factory  string
	Repo     string
	Checkout string
	Base     string
	Branch   string // empty: [<BRANCH_PREFIX>/]integration-<slug(ROUND)>
	Stdout   io.Writer
}

type ListOptions struct {
	Factory string
	Stdout  io.Writer
}

func ValidPathSegment(s string) bool
func ValidOptionValue(s string) bool
func Slug(s string) string
func Main(ctx context.Context, opts MainOptions) error
func Add(ctx context.Context, opts AddOptions) error
func Integration(ctx context.Context, opts IntegrationOptions) error
func List(opts ListOptions) error
```

Validation and execution steps:

1. **Path and option safety (`R2.AC5`, `NFR3`):**
   - `ValidPathSegment(s)` rejects `""`, `"."`, `".."`, leading `"-"`, `"/"`, `"\\"`, and NUL (`\x00`).
   - `ValidOptionValue(s)` rejects `""`, leading `"-"`, and NUL (`\x00`).
   - `Slug(s)` converts ASCII `'A'..'Z'` to lowercase, collapses each maximal run of bytes outside `[a-z0-9._-]` into one `'-'`, and trims leading and trailing `'-'`, matching `scripts/worktree.sh` (`R1.AC10`).
2. **Factory folder and settings (`R1.AC1`, `R1.AC2`):**
   - Every operation (`Main`, `Add`, `Integration`, `List`) first checks `os.Stat(opts.Factory)` is an existing directory; if not, it refuses immediately naming `opts.Factory` without calling `git` or creating directories (`R1.AC1`).
   - Settings are read from `(&round.Folder{Dir: absFactory}).Setting(...)` without calling `round.Open` (so `team.tsv` and `board/events.jsonl` are not required):
     - `REMOTE`: defaults to `"origin"`; refused (exit 1, naming `REMOTE`) if it starts with `"-"` or contains NUL (`R1.AC2`).
     - `BRANCH_PREFIX`: defaults to `""`; refused (exit 1, naming `BRANCH_PREFIX`) if non-empty and starts with `"-"` or contains NUL (`NFR3`).
     - `ROUND`: defaults to `"round"` when unset or empty (`R1.AC10`).
   - In `Integration` without `--branch`: computes `Slug(roundName)`; if empty, refuses (exit 1) naming `ROUND` in `factory.env` and `--branch` before touching git or `wt/` (`R1.AC11`).
3. **Checkout verification, fetch, and base resolution (`R1.AC2`–`R1.AC5`):**
   - Verifies `git.IsGitDir(checkout)`; if false, refuses naming `checkout` (`R1.AC2`).
   - Calls `git.Fetch(ctx, checkout, remote)`; if it fails, refuses naming `remote` and `checkout` (`R1.AC3`, `R1.AC4`).
   - Resolves `base`: uses explicit `--base`, else `git.SymbolicRefShort(checkout, "refs/remotes/"+remote+"/HEAD")`, falling back to `remote + "/main"` on `git.ErrNotFound` (`R1.AC5`).
   - Verifies `base` resolves to a commit via `git.Resolve(checkout, base)` before creating `wt/<repo>` or any branch, refusing with exit 1 if unresolvable (`R1.AC5`).
4. **`Main` (`R1.AC6`–`R1.AC8`):**
   - `dst = filepath.Join(absFactory, "wt", opts.Repo, "_main")`.
   - `info, err := os.Lstat(dst)`:
     - When `errors.Is(err, os.ErrNotExist)`: `os.MkdirAll(filepath.Dir(dst), 0o755)`, then `git.WorktreeAddDetached(checkout, dst, base)` (`R1.AC6`).
     - When `err == nil`: rejects symlinks (`info.Mode()&os.ModeSymlink != 0`), non-directories (`!info.IsDir()`), and non-worktree directories (`!isWorktreeTop(dst)` comparing `EvalSymlinks(dst)` with `EvalSymlinks(git.TopLevelNoLocks(dst))`) without modifying `dst` (`R1.AC8`); otherwise runs `git.CheckoutDetached(dst, base)` (`R1.AC7`, `R1.AC8`).
   - Reads `short, err := git.ShortHead(dst)` and prints `worktree: <dst> at <short> (<base>, detached; nobody works here)\n`.
5. **`Add` and `Integration` (`R1.AC9`, `R1.AC10`, `R2.AC1`–`R2.AC4`):**
   - `dst` is `wt/<repo>/<feature>` (`Add`) or `wt/<repo>/_integration` (`Integration`).
   - Checks `os.Lstat(dst)`: if `err == nil` (file, directory, or valid/dangling symlink) or `!errors.Is(err, os.ErrNotExist)`, refuses naming `dst` without creating a branch (`R2.AC1`).
   - Checks local branch: `git.RefExists(checkout, "refs/heads/"+branch)`; if true, refuses naming `branch`, `checkout`, and `--branch` (`R2.AC2`).
   - Checks remote branch: `git.RemoteBranchExists(ctx, checkout, remote, branch)`; if true, refuses naming `branch`, `remote`, and `--branch` (`R2.AC3`); if error, refuses naming `remote` (`R2.AC4`).
   - Creates `wt/<repo>` and calls `git.WorktreeAddBranch(checkout, branch, dst, base)`.
   - Reads `short, err := git.ShortHead(dst)` and prints:
     - `Add`: `worktree: <dst> on <branch> from <base> (<short>)\n`
     - `Integration`: `worktree: <dst> on <branch> from <base> (<short>); local only, never push it\n`
6. **`List` (`R3.AC1`–`R3.AC3`):**
   - Reads `<factory>/wt` with `os.ReadDir` (missing directory -> exit 0 with empty stdout, `R3.AC2`).
   - Iterates sorted repo directories and sorted entry directories under each repo (`entry.IsDir()`, skipping regular files and symlinks).
   - For each directory `d`, checks `isWorktreeTop(d)` (using `git.TopLevelNoLocks` + `EvalSymlinks` so plain directories even inside a parent git repo are skipped, `R3.AC1`).
   - Reads `branch` via `git.CurrentBranch(d)` (displaying `"(detached)"` when empty), `dirty` via `git.DirtyTrackedCount(d)`, and `short` via `git.ShortHead(d)` — all four git calls using `--no-optional-locks` (`R3.AC3`).
   - Prints `fmt.Fprintf(stdout, "%-44s %-44s %s  %d uncommitted\n", "wt/"+repo+"/"+name, branch, short, dirty)`.

### Herdr extension (`internal/herdr`)

Extend `herdr.Client` with one method so `factory notify` passes `--sound request` and omits `--body` when empty while `factory ask` (`Client.Notify`) and `TestCommands_C3_HerdrCLI` stay untouched (`R5.AC1`, `C2`, `C4`):

```go
// In internal/herdr/herdr.go:
type Client interface {
	Agents(ctx context.Context) ([]Agent, error)
	Prompt(ctx context.Context, target, text string) error
	Notify(ctx context.Context, title, body string) error
	NotifySound(ctx context.Context, title, body, sound string) error
	AgentGet(ctx context.Context, name string) (Agent, error)
	AgentWait(ctx context.Context, name string, until []string, timeout time.Duration) (Agent, error)
}

func (c CLI) NotifySound(ctx context.Context, title, body, sound string) error {
	args := []string{"notification", "show", title}
	if body != "" {
		args = append(args, "--body", body)
	}
	if sound != "" {
		args = append(args, "--sound", sound)
	}
	_, err := c.run(ctx, args...)
	return err
}
```

In `internal/herdr/herdrtest/fake.go`:

```go
func (f *Fake) NotifySound(ctx context.Context, title, body, sound string) error {
	args := []string{title}
	if body != "" {
		args = append(args, "--body", body)
	}
	if sound != "" {
		args = append(args, "--sound", sound)
	}
	return f.receive(ctx, Call{Method: "notification show", Args: args})
}
```

`Fake.Calls()` and `Fake.Sent()` both record `Call{Method: "notification show", Args: ...}`, and `Fake.Silent` / `Fake.Err` / `Fake.OnCall` govern it uniformly.

### Notification engine (`internal/notify`)

```go
package notify

const NotifierLimit = 10 * time.Second

// DesktopNotifier delivers a desktop notification via macOS osascript or Linux notify-send.
type DesktopNotifier interface {
	OSAScript(ctx context.Context, title, body string) error
	NotifySend(ctx context.Context, title, body string) error
}

// OSDesktop invokes osascript and notify-send directly with no shell.
type OSDesktop struct{}

type Options struct {
	Factory string
	Title   string
	Body    string
	Stdout  io.Writer
	Stderr  io.Writer

	// Optional seams (nil defaults to OS/production implementations).
	Now     func() time.Time
	Zone    *time.Location
	After   func(time.Duration) <-chan time.Time
	Herdr   herdr.Client
	Desktop DesktopNotifier
}

func Send(opts Options) error
```

Execution flow of `notify.Send(opts)`:

1. **Factory check (`R4.AC1`, `R6.AC6`):**
   - Verifies `info, err := os.Stat(opts.Factory)` exists and `info.IsDir()`. If not, returns an error naming `opts.Factory` immediately (zero files created, zero notifiers called, zero telemetry writes).
   - Resolves `absFactory` via `filepath.Abs` and `realFactory` via `filepath.EvalSymlinks` (fallback `absFactory`).
2. **Displayed title and timestamp (`R4.AC2`, `R4.AC3`):**
   - Captures `now := nowFn()` once (default `time.Now`) and `zone := opts.Zone` (default `view.MachineZone()`).
   - Reads `ROUND` solely from `(&round.Folder{Dir: absFactory, RealDir: realFactory}).Setting("ROUND")`.
   - Forms `displayed = opts.Title`, or `"[" + roundName + "] " + opts.Title` when `roundName != ""`.
3. **Log file (`R4.AC3`, `R4.AC5`):**
   - Calls `os.MkdirAll(filepath.Join(absFactory, "state"), 0o755)` and appends `fmt.Sprintf("%s\t%s\t%s\n", now.In(zone).Format("2006-01-02 15:04"), displayed, opts.Body)` to `<factory>/state/notifications.log` with `os.O_WRONLY|os.O_APPEND|os.O_CREATE` (`0o644`).
   - On any filesystem error, writes one warning line `factory notify: cannot write state/notifications.log: <err>\n` to `stderr` and continues (`R4.AC5`).
4. **Channel cascade and silent mode (`R5.AC1`–`R5.AC4`, `NFR3`):**
   - Checks `silent := os.Getenv("FACTORY_NOTIFY_SILENT") == "1"` (process environment only, never `factory.env`, `R5.AC4`).
   - Starts with `sent := false` and `channel := "bell"`.
   - When `!silent`:
     1. If `os.Getenv("HERDR_ENV") == "1"`: calls `herdrClient.NotifySound(ctx, displayed, opts.Body, "request")` bounded by `NotifierLimit` on `after`. On `nil` error: `sent = true; channel = "herdr"` (`R5.AC1`).
     2. If `!sent`: calls `desktop.OSAScript(ctx, displayed, opts.Body)` bounded by `NotifierLimit` on `after`. `OSDesktop.OSAScript` executes `osascript -e 'on run argv' -e 'display notification (item 2 of argv) with title (item 1 of argv)' -e 'end run' -- <displayed> <body>` (passing `--` before `<displayed>` so BSD `getopt(3)` never parses leading-`-` titles as `osascript` flags) with `Stdin = nil`, `Stdout = io.Discard`, `Stderr = io.Discard`, `WaitDelay = time.Second`. On `nil` error: `sent = true; channel = "desktop"` (`R5.AC2`).
     3. If `!sent`: calls `desktop.NotifySend(ctx, displayed, opts.Body)` bounded by `NotifierLimit` on `after`. `OSDesktop.NotifySend` executes `notify-send -- <displayed> <body>` with `Stdin = nil`, `Stdout = io.Discard`, `Stderr = io.Discard`, `WaitDelay = time.Second`. On `nil` error: `sent = true; channel = "desktop"` (`R5.AC2`).
   - Timeout helper `runWithTimeout(after, limit, fn)` cancels `ctx` when `<-after(limit)` fires and waits for `fn(ctx)` to return so goroutines never leak and `clocktest.Clock.Advance(10 * time.Second)` drives timeouts deterministically in-process (`NFR2`).
5. **Standard output (`R4.AC4`, `R5.AC3`, `R5.AC4`):**
   - If `!silent && !sent`: writes `"\a"` to `stdout`.
   - If `opts.Body != ""`: writes `fmt.Fprintf(stdout, "notify: %s — %s\n", displayed, opts.Body)`.
   - Else: writes `fmt.Fprintf(stdout, "notify: %s\n", displayed)`.
6. **Telemetry spool emission (`R6.AC1`–`R6.AC5`, `C1`):**
   - Builds `content := map[string]string{"notify.body": opts.Body}` when `opts.Body != ""` (else `nil`, so `"content"` is omitted from JSON, `R6.AC2`, `R6.AC3`).
   - Calls F's `spool.EmitLog(absFactory, spool.Log{EventName: "operator.notify", Time: now, Body: displayed, Severity: "INFO", Attrs: map[string]any{"notify.channel": channel}, Content: content}, stderr)`.
   - `Item` and `SpanID` are left empty, so `item` and `factory.item.id` are always omitted even when run inside an item worktree (`R6.AC1`).
   - When telemetry is disabled, `spool.EmitLog` returns immediately without touching `state/telemetry/` or starting subprocesses (`R6.AC4`). When writing `state/telemetry/events.jsonl` fails, `spool.EmitLog` prints one warning line naming `state/telemetry` on `stderr` without changing `stdout` or exit code `0` (`R6.AC5`).
   - `Send` returns `nil` (exit `0`).

### CLI wiring (`internal/cli`)

1. **`internal/cli/cli.go`:**
   - Adds `Desktop notify.DesktopNotifier` to `Env` (nil defaults to `notify.OSDesktop{}` inside `notify.Send`).
   - In `Main(env)`, **after** `*factory`, `env.Herdr`, `env.Walden`, and `env.After` are defaulted (`internal/cli/cli.go:147-163`), initializes default `env.Notify` when `env.Notify == nil` (field introduced by F):
     ```go
     if env.Notify == nil {
     	factoryDir := *factory
     	env.Notify = func(title, body string) {
     		_ = notify.Send(notify.Options{
     			Factory: factoryDir,
     			Title:   title,
     			Body:    body,
     			Stdout:  io.Discard,
     			Stderr:  io.Discard,
     			Now:     env.Now,
     			Zone:    env.Zone,
     			After:   env.After,
     			Herdr:   env.Herdr,
     			Desktop: env.Desktop,
     		})
     	}
     }
     ```
     This gives `factory lock` (item F) in-process dirty-mark notification through `Env.Notify` with zero `bin/notify.sh` subprocesses while preserving test-injected `Env.Notify` overrides.
   - In `mainGroup(env, group, rest)`, when `parse(newFlagSet(), rest)` returns a non-`flag.ErrHelp` error, re-parses `rest` with a `FlagSet` defining only `--factory`; if that second parse returns `flag.ErrHelp`, treats the call as group help (prints the group usage and command list on stdout, exits 0, zero side effects, without checking whether `--factory` exists); otherwise returns the original exit-2 `wrong(...)` error. Thus `factory worktree --factory /no/such/dir --help` and `-h` exit 0 (`R7.AC1`), while `factory worktree --factory /no/such/dir add` and `factory worktree --bogus --help` keep exiting 2 with the exact original message (`R7.AC2`).
2. **`internal/cli/worktree.go`:**
   - Defines four commands in group `worktree`:
     - `worktreeMainCommand`: `Path: []string{"worktree", "main"}`, `Usage: "worktree main <repo> <checkout> [--base <ref>] [--factory <folder>]"`, `Args: [2]int{2, 2}`, flag `--base`.
     - `worktreeAddCommand`: `Path: []string{"worktree", "add"}`, `Usage: "worktree add <repo> <checkout> <feature> [--base <ref>] [--branch <name>] [--factory <folder>]"`, `Args: [2]int{3, 3}`, flags `--base`, `--branch`.
     - `worktreeIntegrationCommand`: `Path: []string{"worktree", "integration"}`, `Usage: "worktree integration <repo> <checkout> [--base <ref>] [--branch <name>] [--factory <folder>]"`, `Args: [2]int{2, 2}`, flags `--base`, `--branch`.
     - `worktreeListCommand`: `Path: []string{"worktree", "list"}`, `Usage: "worktree list [--factory <folder>]"`, `Args: [2]int{0, 0}`, no extra flags.
   - Each handler validates positional safe segments (`<repo>`, `<feature>`) and any given `--base`/`--branch` values first, returning `Wrong(...)` (exit 2) before calling `internal/worktree` (`R2.AC5`, `R7.AC2`).
   - Operational errors from `internal/worktree` return `Refuse(...)` (exit 1).
   - None of the handlers calls `c.caller(...)` or `c.Env.Herdr` (`R7.AC4`).
3. **`internal/cli/notify.go`:**
   - Defines `notifyCommand`: `Path: []string{"notify"}`, `Usage: "notify <title> [<body>] [--factory <folder>]"`, `Args: [2]int{1, 2}`, no extra flags.
   - Rejects empty title `""` with `Wrong("title must not be empty")` (exit 2, `R7.AC2`, `R6.AC6`).
   - Does not call `c.caller(...)` or `c.resolveActor()` (`R7.AC4`).
   - Calls `notify.Send(...)` forwarding `c.Factory`, `c.Env.Stdout`, `c.Env.Stderr`, `c.Env.Now`, `c.Env.Zone`, `c.Env.After`, `c.Env.Herdr`, and `c.Env.Desktop`; maps missing-factory error to `Refuse(...)` (exit 1).
4. **`internal/cli/commands.go`, `perm.go`, `help.go`, `help_test.go`:**
   - `commands.go`: append `worktreeMainCommand`, `worktreeAddCommand`, `worktreeIntegrationCommand`, `worktreeListCommand`, `notifyCommand`.
   - `perm.go`: add `"worktree main": {orchestrator, assistant}`, `"worktree add": {orchestrator, assistant}`, `"worktree integration": {orchestrator, assistant}`, `"worktree list": {orchestrator, assistant}`, `"notify": {orchestrator, assistant}` (controlling `factory help <role>` visibility while commands execute without pane rejection per `R7.AC4`).
   - `help.go`: add examples in `examples`:
     - `{"worktree main", "factory worktree main app /path/to/app"}`
     - `{"worktree add", "factory worktree add app /path/to/app feat-a"}`
     - `{"worktree integration", "factory worktree integration app /path/to/app"}`
     - `{"worktree list", "factory worktree list"}`
     - `{"notify", "factory notify \"A: decision needed\" \"Choose option A or B\""}`
   - `help_test.go`: update `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` expected lists for `orchestrator` and `assistant` only.
5. **Updates to F's tests after wiring default `Env.Notify`:**
   - `internal/lock/interop_test.go`: when implementing G on top of merged F, set `FACTORY_NOTIFY_SILENT=1` in the subprocess environment of `TestLock_R4_AC10_Interop050` so compiled-binary dirty marks never emit live Herdr or desktop notifications on hosts with `HERDR_ENV=1`, `osascript`, or `notify-send`.
   - `internal/cli/cli_split_test.go`: update `TestCLI_SplitDashAndNotifySeam` if it asserts default `c.Env.Notify == nil` (asserting instead that default `c.Env.Notify` is non-nil and routes to in-process `notify.Send`, while explicit `Env.Notify` overrides remain preserved).

### Shared files and merge order

| Shared file | Other items touching it | Merge order |
| --- | --- | --- |
| `internal/cli/commands.go` | K1 (`delivery merged`), F (`lock`), H (`agents`), I (`init`) | K1 first, then F, then G, then H, I |
| `internal/cli/perm.go` | K1, F, H, I | K1 first, then F, then G, then H, I |
| `internal/cli/help.go` | K1, F, H, I | K1 first, then F, then G, then H, I |
| `internal/cli/help_test.go` | K1, F, H, I | K1 first, then F, then G, then H, I |
| `internal/cli/cli.go` | F (adds `SplitDash`, `HasDash`, `DashArgs`, `Env.Notify`) | F first, then G |
| `internal/cli/cli_split_test.go` | F (adds `TestCLI_SplitDashAndNotifySeam`) | F first, then G |
| `internal/lock/interop_test.go` | F (adds `TestLock_R4_AC10_Interop050`) | F first, then G |
| `internal/herdr/herdr.go` | H (`factory-agents` adds pane/agent lifecycle methods) | G first, then H |
| `internal/herdr/herdrtest/fake.go` | H (`factory-agents` adds matching fake methods) | G first, then H |
| `internal/herdr/herdr_test.go` | H (`factory-agents` adds CLI argv tests) | G first, then H |

## Options Considered

1. **Two focused packages (`internal/worktree` + `internal/notify`) (chosen) vs one combined `internal/setup` package.**
   - *Chosen (`internal/worktree` + `internal/notify`):* Keeps `worktree` free of `herdr`, `spool`, and `view` dependencies, lets `internal/cli` wire `Env.Notify` to `internal/notify` without pulling git worktree creation into lock paths, and avoids file collisions with parallel items H (`factory-agents`) and I (`factory-setup`).
   - *Alternative (single `internal/setup` package):* Groups stage-3 setup code under one directory, but mixes unrelated dependencies (`herdr` + `spool` + `git`) and increases merge friction across G, H, and I.
2. **Adding `Client.NotifySound(ctx, title, body, sound)` to `internal/herdr` (chosen) vs changing `Client.Notify(ctx, title, body)` in place.**
   - *Chosen (`NotifySound`):* Preserves `factory ask`'s existing `herdr notification show <title> --body <body>` contract and `TestCommands_C3_HerdrCLI` untouched (`C2`, Out of Scope), while giving `factory notify` exact `--sound request` and optional `--body` semantics (`R5.AC1`).
   - *Alternative (changing `Notify`):* Would either alter `factory ask`'s behavior or force a sound parameter change across `internal/cli/questions.go` and existing tests.
3. **Dedicated `DesktopNotifier` interface on `notify.Options` / `cli.Env` (chosen) vs invoking `osascript`/`notify-send` directly and testing only via `PATH` shims.**
   - *Chosen (`DesktopNotifier` + `OSDesktop` `PATH` contract test):* In-process tests of `notify` and `cli` never trigger host OS notifications, run in parallel safely where `t.Setenv` is not needed, and drive 10-second hangs with `clocktest.Clock` in milliseconds, while one `OSDesktop` contract test still proves the exact argv passed to `osascript` and `notify-send`.
   - *Alternative (`PATH` shims only):* Cannot drive the 10-second `After` timeout cleanly with a fake clock without leaving hung shell subprocesses or risking host notification leakage in `internal/cli` tests.
4. **Validating `git ls-remote` exit-128 errors via a fake `git` shim on `PATH` (chosen) vs adding a `Git` interface seam to `internal/worktree`.**
   - *Chosen (real local git repos + fake `git` `PATH` shim for `R2.AC4` and `R3.AC3`):* Exercises the real `internal/git/worktree.go` implementation (including actual exit-status classification `0` vs `2` vs `128`) without introducing a mock interface that hides git flag mistakes.
   - *Alternative (`worktree.Git` interface):* Adds boilerplate and can pass tests even when real `git` flags are wrong.

## Simplicity And Elegance Review

- **Zero duplication with F or stage 2:** Reuses `internal/spool.EmitLog` (from F), `internal/cli.Env.Notify` (from F), `internal/git.Fetch` / `SymbolicRefShort` / `Resolve` / `ShortHead`, `internal/round.Folder.Setting`, and `internal/view.MachineZone()`.
- **Minimal new seams:** `internal/worktree` needs zero mock interfaces; `internal/notify` adds only one 2-method interface (`DesktopNotifier`) alongside the existing `Now`/`Zone`/`After`/`Herdr` seams already present on `internal/cli.Env`.
- **Single-purpose subcommands:** Defining `worktree main`, `worktree add`, `worktree integration`, and `worktree list` as four `cli.Command` entries gives group help (`factory worktree --help`), unknown-subcommand exit 2 (`factory worktree bogus`), per-subcommand flag rejection (`--branch` on `main`/`list`), and per-command `factory help <role>` examples through existing `internal/cli` dispatch with zero custom parser code.

## Failure Modes And Tradeoffs

- **Pre-`MkdirAll` validation on unresolvable `--base` (`R1.AC5`):** Checking `git.Resolve(checkout, base)` before creating `wt/<repo>` prevents leaving behind an empty `wt/<repo>` directory when `--base` is wrong, at the cost of one fast local `rev-parse` call.
- **Symlinked or nested-git directories at `wt/<repo>/_main` and in `worktree list`:** Checking `os.Lstat` plus `EvalSymlinks(dir) == EvalSymlinks(TopLevelNoLocks(dir))` prevents modifying a symlink target or mistaking a plain directory inside a parent git checkout for a worktree, matching `internal/cli/scope.go` and `internal/closing/worktrees.go`.
- **Group-level `--help` with `--factory`:** `internal/cli.mainGroup` re-parses `rest` with a `--factory`-only `FlagSet` when initial parsing fails, accepting group help only if that re-parse returns `flag.ErrHelp`. This satisfies `R7.AC1` across all six help forms (`worktree --help/-h`, `worktree <subcommand> --help/-h`, `notify --help/-h`, each with `--factory <missing>` and zero side effects) while preserving exit-2 errors for non-help group calls with `--factory` (e.g. `worktree --factory <missing> add`) and unknown flags before `--help` (e.g. `worktree --bogus --help`).
- **Default `Env.Notify` in subprocess tests of `factory lock`:** Once G wires default `Env.Notify` in `internal/cli/cli.go`, a compiled `factory lock` binary marking a resource dirty runs `internal/notify.Send` in-process instead of looking for `bin/notify.sh`. On hosts where `HERDR_ENV=1`, `osascript`, or `notify-send` is available, that would emit live notifications unless silenced. G therefore sets `FACTORY_NOTIFY_SILENT=1` in the subprocess environment of `TestLock_R4_AC10_Interop050` (`internal/lock/interop_test.go`) and updates `TestCLI_SplitDashAndNotifySeam` (`internal/cli/cli_split_test.go`) when implementing on top of merged F; downstream subprocess harnesses (such as `tests/lib.sh` in item E) likewise set `FACTORY_NOTIFY_SILENT=1`.
- **Unresponsive external notifiers:** Bounding each of Herdr, `osascript`, and `notify-send` independently to 10 seconds (`NotifierLimit`) ensures one hung notifier falls through cleanly to the next channel rather than hanging the orchestrator or `factory lock`, while worst-case wall time when all three hang in production is 30 seconds.

## Verification Plan

All Go proofs live under `internal/herdr`, `internal/git`, `internal/worktree`, `internal/notify`, `internal/cli`, and `internal/lock`, run with `go test -v -count=1`, make zero network requests, and contain zero `time.Sleep` calls (`NFR2`). To satisfy the repository-wide clock-bound check in `event-log` and `factory-commands`, every `time.Second`, `time.Minute`, or `time.Hour` literal in new or modified `*_test.go` files (including injected-clock advances such as `clocktest.Clock.Advance(10 * time.Second)` and duration assertions) carries a `// clock-bound` comment.

- **Herdr CLI and Fake unit tests (`go test ./internal/herdr/...`):**
  - Fake `herdr` script on `PATH` verifies `CLI.NotifySound` emits exact argv `[notification][show][<title>][--body][<body>][--sound][request]` with non-empty body and `[notification][show][<title>][--sound][request]` (omitting `--body`) with empty body, while existing `TestCommands_C3_HerdrCLI` stays green unchanged (`R5.AC1`, `C2`).
  - `herdrtest.Fake.NotifySound` records exact `Call` entries and honors `Silent` cancellation and `Err`.
- **Git worktree helper tests (`go test ./internal/git`):**
  - Local bare remote + clone tests for `IsGitDir`, `TopLevelNoLocks`, `RefExists`, `RemoteBranchExists` (0 found, 2 missing, 128 error via fake `git` shim), `WorktreeAddDetached`, `CheckoutDetached`, `WorktreeAddBranch` (`--no-track`), `CurrentBranch` (branch vs detached), and `DirtyTrackedCount` (ignoring untracked files), plus fake `git` verification of `GIT_TERMINAL_PROMPT=0`, closed stdin, and `--no-optional-locks` (`R1.AC3`, `R2.AC3`, `R2.AC4`, `R3.AC3`).
- **Worktree engine and CLI tests (`go test ./internal/worktree ./internal/cli`):**
  - `R1.AC1`–`R1.AC11`: missing/file factory dir (zero git calls), non-git checkout and `REMOTE=-bad`, fetch with default `origin` and `REMOTE=upstream` keeping `<checkout>` unchanged, failing fetch, base resolution (`origin/HEAD`, fallback `origin/main`, `--base`, unresolvable `--base`), `main` create and in-place update, `main` refusals on file/symlink/non-git dir/dirty `_main`, `add` with `--branch`/`BRANCH_PREFIX`/default and no upstream, `integration` with `ROUND` slugging/`BRANCH_PREFIX`/`--branch`/default, and empty-slug `ROUND="---"` refusal.
  - `R2.AC1`–`R2.AC5`: existing destination (file, dir, symlink, dangling symlink), existing local branch, existing remote-only branch, non-2 `ls-remote` error (exit 128 via fake `git` shim), and exit-2 rejection of unsafe `<repo>`/`<feature>` and empty/dash `--base`/`--branch` with zero git calls.
  - `R3.AC1`–`R3.AC3`: sorted `list` output with branch, `(detached)`, modified tracked + untracked files, skipped plain dirs/files; missing/empty `wt/`; held `flock` on `state/events.lock`, enabled telemetry untouched, `board/` untouched, linked-worktree index resolved via `git --no-optional-locks -C <wt> rev-parse --git-path index` with backdated mtime and a touched clean tracked file whose index mtime stays unchanged across `worktree list`, and fake `git` confirming `--no-optional-locks`.
- **Notify engine, desktop contract, Go telemetry spool contract, and CLI tests (`go test ./internal/notify ./internal/cli`):**
  - `R4.AC1`–`R4.AC5`: missing/file factory dir (zero side effects/calls), `ROUND` prefixing vs absent `ROUND`, `state/notifications.log` formatting with injected `Now` and synthetic non-host `Zone` (+05:45) plus subprocess `TZ` check for `nil` `Zone` -> `view.MachineZone()`, stdout em-dash vs no-dash formatting, and unwritable `state/notifications.log` warning with exit 0.
  - `R5.AC1`–`R5.AC4`: `HERDR_ENV=1` Herdr call with `--sound request` and optional `--body`, `clocktest.Clock` 10-second timeout fallback across Herdr -> `osascript` -> `notify-send` -> `\a` (`bell`), `OSDesktop` fake-script argv contract (asserting `--` before `<displayed> <body>` in both `osascript -e ... --` and `notify-send --` so quotes and leading `-` titles pass as literal data), and `FACTORY_NOTIFY_SILENT=1` in process env vs `factory.env`.
  - `R6.AC1`–`R6.AC6`: in-process `operator.notify` spool record via `internal/spool.EmitLog` (including `factory.env` with inline `#` comment and no trailing newline, invoked inside an item worktree), zero telemetry subprocesses (guarded by a failing executable sentinel at `<factory>/bin/factory` and empty `PATH` in `R6.AC1` and `R6.AC4` while `Herdr` and `Desktop` are injected fakes), zero HTTP requests to a local `telemetrytest.NewCollector(t)`, `content["notify.body"]` present vs omitted `content`, disabled telemetry no-op (unset, empty env override, `OTEL_SDK_DISABLED=TRUE # off`), unwritable `state/telemetry` byte-identical stdout and stderr warning, no spool on exit 2 / exit 1 / `--help`, and Go telemetry contract test validating spool records with `internal/telemetry.ParseLine` and `internal/telemetry.ExportPass` (`Options.Sources: []telemetry.Source{}`) against `telemetrytest.NewCollector(t)` (both `metadata` and `full` capture).
  - `R7.AC1`–`R7.AC4` and `Env.Notify` wiring: all six `--help`/`-h` forms including `--factory <missing>` (and negative checks that `worktree --factory <missing> add` and `worktree --bogus --help` exit 2), all exit-2 invalid forms, `--factory <other>` from another cwd, `factory --help` and `factory help <role>` for all 6 roles (including `TestCommands_R11_AC4_HelpWithExamples` and `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun`), execution from implementer pane / foreign pane / unset `HERDR_PANE_ID` with zero `agent list` calls, and `cli.Main` wiring default `Env.Notify` to in-process `notify.Send` (plus `TestCLI_SplitDashAndNotifySeam`).
- **Lock interop regression (`go test -count=1 ./internal/lock`):**
  - Verifies `TestLock_R4_AC10_Interop050` and the full `internal/lock` suite pass after default `Env.Notify` is wired in `internal/cli/cli.go`, with `FACTORY_NOTIFY_SILENT=1` preventing live Herdr/desktop notifications during dirty-mark interop runs.
- **End-to-end binary test and repo gates:**
  - Compiled `cmd/factory` binary test in `internal/cli` exercising `worktree main`, `worktree add`, `worktree integration`, `worktree list`, and `notify` (with `FACTORY_NOTIFY_SILENT=1` and enabled telemetry verified through `internal/telemetry.ParseLine`).
  - `gofmt -l .`, `go vet ./...`, `go test ./...`, `tests/lint.sh`, and the `// clock-bound` / zero `time.Sleep` grep check (`NFR1`, `NFR2`, `C3`).

### Testability Matrix

*Mode: review of the drafted design. Language: Go (`go.mod` 1.22, stdlib only; no `testing/synctest`). Footprint: `internal/herdr/{herdr,herdr_test}.go`, `internal/herdr/herdrtest/fake.go`, `internal/git/{git,close,worktree}.go`, `internal/worktree/*`, `internal/notify/*`, `internal/cli/{cli,cli_split_test,commands,perm,help,help_test,worktree,notify}.go`, `internal/lock/interop_test.go`, `internal/round/round.go`, `internal/spool/*`, `internal/view/zone.go`.*

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | Call `cli.Main` for `worktree main/add/integration/list` with `--factory` missing or regular file and fake `git` sentinel on `PATH` | Exit 1, empty stdout, stderr naming path, no dir created, 0 git calls | Value stated by criterion | example | inner loop | none |
| `R1.AC2` | Call `worktree main/add/integration` with non-git/missing `<checkout>` or `REMOTE=-bad` in `factory.env` | Exit 1, empty stdout, stderr naming checkout or `REMOTE`, nothing under `wt/` | Value stated by criterion | example | inner loop | none |
| `R1.AC3` | Push new commit to bare remote (`origin` and `REMOTE=upstream`) and run `main/add/integration`; also run `git.Fetch` with fake `git` recording env/stdin | Worktree sees new commit, `<checkout>` branch/HEAD/tree unchanged, `GIT_TERMINAL_PROMPT=0` and closed stdin | Worked example (local bare remote) | example | inner loop | none |
| `R1.AC4` | Point remote at nonexistent path and run `main/add/integration` | Exit 1, empty stdout, stderr naming remote and checkout, `wt/` unchanged | Value stated by criterion | example | inner loop | none |
| `R1.AC5` | Run with `origin/HEAD -> origin/trunk`, without `origin/HEAD`, with `--base <ref>`, and with unresolvable `--base` | Resolved worktree HEAD commit, or exit 1 with nothing created under `wt/` and no branch | Worked example (local bare remote) | example | inner loop | none |
| `R1.AC6` | Run `worktree main` when `wt/<repo>/_main` does not exist | Detached `_main` at `<base>`, no new branch in `<checkout>`, exact stdout line | Value stated by criterion | example | inner loop | none |
| `R1.AC7` | Advance bare remote and rerun `worktree main` on existing `_main` | Detached `_main` HEAD at new commit, stdout prints new short hash | Worked example (local bare remote) | example | inner loop | none |
| `R1.AC8` | Place file, symlink, plain non-git dir (inside parent git repo), or conflicting tracked edit at `_main` and run `worktree main` | Exit 1, empty stdout, stderr naming failure, existing content preserved | Value stated by criterion | example | inner loop | none |
| `R1.AC9` | Run `worktree add` with `--branch`, `BRANCH_PREFIX`, and default | Branch checked out, `@{upstream}` lookup fails, `<checkout>` unchanged, exact stdout | Value stated by criterion | example | inner loop | none |
| `R1.AC10` | Run `worktree integration` with `ROUND="Test Round 1"`+`BRANCH_PREFIX="wf"`, unset `ROUND`, and `--branch custom` | Exact branch name (`wf/integration-test-round-1`, `integration-round`, `custom`), no upstream, stdout with `local only, never push it` | Worked example | example | inner loop | none |
| `R1.AC11` | Run `worktree integration` with `ROUND="---"` without `--branch`, then with `--branch custom` | Exit 1 naming `ROUND` and `--branch` with nothing created; succeeds with `--branch custom` | Value stated by criterion | example | inner loop | none |
| `R2.AC1` | Pre-create dir, file, symlink, and dangling symlink at destination and run `add` and `integration` | Exit 1 naming path, entry intact, no new branch in `<checkout>` | Value stated by criterion | example | inner loop | none |
| `R2.AC2` | Create local branch in `<checkout>` and run `add` and `integration` with that branch name | Exit 1, empty stdout, stderr naming branch, `<checkout>`, and `--branch`, no destination created | Value stated by criterion | example | inner loop | none |
| `R2.AC3` | Push branch to bare remote (absent from `<checkout>` `refs/heads/`) and run `add` and `integration` | Exit 1 naming branch, `<remote>`, and `--branch`, `wt/` unchanged, no local branch | Value stated by criterion | example | inner loop | none |
| `R2.AC4` | Place fake `git` shim on `PATH` delegating all subcommands except `ls-remote` (exits 128) and run `add` and `integration` | Exit 1 naming `<remote>`, `wt/` unchanged, no local branch created | Value stated by criterion | example | inner loop | none |
| `R2.AC5` | Pass `../escape`, `a/b`, `.`, `..`, `-bad` for `<repo>`/`<feature>`, or `--base ""`/`-x`, `--branch ""`/`-x` with fake `git` sentinel | Exit 2, empty stdout, usage on stderr, 0 git calls, 0 fs changes | Value stated by criterion | example | inner loop | none |
| `R3.AC1` | Create clean branch wt, detached `_main`, dirty branch wt (1 modified tracked + 1 untracked), plain dir, and file under `wt/`; run `worktree list` | Sorted stdout lines matching `%-44s %-44s %s  %d uncommitted`, `(detached)`, `1 uncommitted`, plain dir/file skipped | Worked example | example | inner loop | none |
| `R3.AC2` | Run `worktree list` with missing `wt/` and with only empty non-git folders under `wt/` | Empty stdout, exit 0 | Value stated by criterion | example | inner loop | none |
| `R3.AC3` | Hold `flock` on `state/events.lock`, enable telemetry, run `main/add/integration/list`; resolve linked worktree index via `git --no-optional-locks -C <wt> rev-parse --git-path index`, backdate its mtime, touch a clean tracked file, run `worktree list`, and check fake `git` `--no-optional-locks` | All succeed, `board/` and `state/telemetry/` untouched, resolved index mtime unchanged despite touched tracked file, `--no-optional-locks` passed | Invariant (lock-free, read-only) | example | inner loop | none |
| `R4.AC1` | Call `cli.Main` with `notify --factory <missing-or-file> "t" "b"`, fake Herdr, fake Desktop, telemetry enabled | Exit 1, empty stdout, stderr naming folder, no dir created, 0 notifier calls, 0 spool writes | Value stated by criterion | example | inner loop | Gap 2, Gap 3 (accepted) |
| `R4.AC2` | Run `notify` with `ROUND="r1"` in `factory.env` and without `ROUND` (and missing `factory.env`) | Displayed title `[r1] title` vs `title` in `notifications.log`, notifier input, stdout, and spool `body` | Value stated by criterion | example | inner loop | Gap 2, Gap 3 (accepted) |
| `R4.AC3` | Run `notify "Alert" "Need OK"` and `notify "Ping"` with injected `Now` and fixed `Zone` (+05:45), plus subprocess `TZ` check for nil `Zone` | Two TAB lines in `state/notifications.log` with exact local `YYYY-MM-DD HH:MM` timestamps and trailing `\tNeed OK\n` / `\t\n` | Value stated by criterion | example | inner loop | Gap 1 (accepted) |
| `R4.AC4` | Run `notify` with non-empty body, omitted body, and empty `""` body | Stdout ends with `notify: <displayed> — <body>\n` vs `notify: <displayed>\n` | Value stated by criterion | example | inner loop | Gap 2, Gap 3 (accepted) |
| `R4.AC5` | Place directory at `state/notifications.log` and run `notify "Alert" "body"` | Exit 0, stderr warns naming `state/notifications.log`, notifier still invoked, stdout summary intact | Value stated by criterion | example | inner loop | Gap 2, Gap 3 (accepted) |
| `R5.AC1` | Run `notify "t" "b"` and `notify "t"` with `HERDR_ENV=1`, fake Herdr, fake Desktop; run `herdr.CLI.NotifySound` against fake `herdr` script | Exact Herdr argv (`--sound request`, `--body` only when non-empty), 0 desktop calls, no `\a`, channel `herdr` | Value stated by criterion | contract | inner loop | Gap 1, Gap 2, Gap 3 (accepted) |
| `R5.AC2` | Run with `HERDR_ENV` unset or Herdr failing/hanging (`clocktest.Clock.Advance(10s)`), testing `osascript` success then `osascript` fail/hang -> `notify-send`; run `OSDesktop` fake scripts with quotes and leading `-` | First succeeding desktop notifier called with safe argv (`osascript -e ... -- <displayed> <body>` / `notify-send -- <displayed> <body>`), channel `desktop`, output suppressed | Value stated by criterion | contract | inner loop | Gap 1, Gap 2, Gap 3 (accepted) |
| `R5.AC3` | Make Herdr, `osascript`, and `notify-send` fail or hang past 10s on `clocktest.Clock` | Stdout starts with `\a` followed by `notify: ...`, channel `bell`, exit 0 | Value stated by criterion | example | inner loop | Gap 1, Gap 2, Gap 3 (accepted) |
| `R5.AC4` | Run with `FACTORY_NOTIFY_SILENT=1` in process env + `HERDR_ENV=1`, and contrast with `FACTORY_NOTIFY_SILENT=1` only in `factory.env` | Process env: 0 notifier calls, no `\a`, log written, spool `notify.channel="bell"`, exit 0; `factory.env` alone still calls Herdr | Value stated by criterion | example | inner loop | Gap 2, Gap 3 (accepted) |
| `R6.AC1` | Enable telemetry (incl. `factory.env` with `#` comment and no trailing newline), plant failing sentinel `<factory>/bin/factory` with empty `PATH`, run `notify` inside item worktree with `telemetrytest.Collector` and injected `Now` | 1 spool v1 JSON line in `state/telemetry/events.jsonl`, sentinel untouched (0 subprocesses), 0 HTTP, exact fields, no `item`/`factory.item.id`, accepted by `internal/telemetry.ParseLine` and `ExportPass` (`Sources: []`) | Contract (`internal/telemetry`) | contract | inner loop | Gap 1, Gap 4 (accepted) |
| `R6.AC2` | Run enabled `notify "title" "marker-123"` and export with `internal/telemetry.ExportPass` (`Sources: []`) in `metadata` and `full` modes | Spool JSON holds `"content":{"notify.body":"marker-123"}` only; absent from `body`/`attrs` and `metadata` export, present in `full` export | Contract (`internal/telemetry`) | contract | inner loop | Gap 4 (accepted) |
| `R6.AC3` | Run enabled `notify "title"` and `notify "title" ""` | Spool JSON objects contain no `"content"` key and parse via `internal/telemetry.ParseLine` | Value stated by criterion | contract | inner loop | Gap 4 (accepted) |
| `R6.AC4` | Plant failing sentinel `<factory>/bin/factory` with empty `PATH`; run `notify` with endpoint unset, env `OTEL_EXPORTER_OTLP_ENDPOINT=""` overriding `factory.env`, and `OTEL_SDK_DISABLED=TRUE # off` in `factory.env` | Sentinel untouched (zero subprocesses), `state/telemetry/` stays absent or unchanged | Value stated by criterion | example | inner loop | none |
| `R6.AC5` | Place regular file at `state/telemetry` and run enabled `notify "t" "b"` | Exit 0, stdout byte-identical to disabled run, 1 stderr line naming `state/telemetry` with no `Traceback` or `goroutine` | Value stated by criterion | example | inner loop | none |
| `R6.AC6` | With telemetry enabled, run `notify` with no args, `""`, unknown flag, missing `--factory`, and `--help` | `state/notifications.log` and `state/telemetry/` remain absent | Value stated by criterion | example | inner loop | none |
| `R7.AC1` | Call `cli.Main` with `worktree --help/-h`, `worktree <subcmd> --help/-h`, and `notify --help/-h` — each also with `--factory <missing>` — plus negative check on `worktree --factory <missing> add` and `worktree --bogus --help` | All six help forms (with and without `--factory <missing>`) exit 0 with matching `usage:` on stdout, empty stderr, 0 side effects; negative calls still exit 2 | Value stated by criterion | example | inner loop | none |
| `R7.AC2` | Call `cli.Main` with missing/unknown subcommand, wrong flags (`--branch` on `main`/`list`, `--base` on `list`), wrong arg counts, empty notify title, extra notify args | Exit 2, empty stdout, error+usage on stderr, 0 side effects | Value stated by criterion | example | inner loop | none |
| `R7.AC3` | Run all 5 commands from another cwd with `--factory <other>` | Reads `<other>/factory.env`, writes only under `<other>/wt/` or `<other>/state/` | Value stated by criterion | example | inner loop | none |
| `R7.AC4` | Check `factory --help`, `factory help` for all 6 roles (`TestCommands_R11_AC4`/`AC5`), and run `worktree list` and `notify` from implementer pane, foreign pane, and unset `HERDR_PANE_ID` | Listed only in `--help`, `orchestrator`, and `assistant` with passing `--help` examples; runs for all callers with 0 `agent list` calls on `herdrtest.Fake` | Value stated by criterion | example | inner loop | Gap 2, Gap 3 (accepted) |

**Gaps and smallest changes:**

- **Gap 1** (`R4.AC3`, `R5.AC1`, `R5.AC2`, `R5.AC3`, `R6.AC1`): controllability gap on wall clock, notifier timeouts, and machine time zone. Proposed change: inject `Now func() time.Time`, `Zone *time.Location`, and `After func(time.Duration) <-chan time.Time` in `internal/notify#Options` (wired from `internal/cli#Env.Now`, `Env.Zone`, `Env.After`) and drive with `internal/clocktest.Clock` and a fixed `*time.Location`, plus one subprocess `TZ` check verifying `nil` `Zone` defaults to `view.MachineZone()`. State: **accepted**.
- **Gap 2** (`R4.AC1`, `R4.AC2`, `R4.AC5`, `R5.AC1`, `R5.AC2`, `R5.AC3`, `R5.AC4`, `R7.AC4`): controllability and observability gap on Herdr notification with `--sound request` and optional `--body`. Proposed change: add `NotifySound(ctx context.Context, title, body, sound string) error` to `internal/herdr#Client`, `internal/herdr#CLI`, and `internal/herdr/herdrtest#Fake`, inject `Herdr herdr.Client` in `internal/notify#Options` (wired from `internal/cli#Env.Herdr`), and verify exact `CLI.NotifySound` argv via a fake `herdr` script in `internal/herdr/herdr_test.go`. State: **accepted**.
- **Gap 3** (`R4.AC1`, `R4.AC2`, `R4.AC4`, `R4.AC5`, `R5.AC1`, `R5.AC2`, `R5.AC3`, `R5.AC4`, `R7.AC4`): controllability and observability gap on host desktop notifiers (`osascript`, `notify-send`). Proposed change: introduce `DesktopNotifier` (`OSAScript`, `NotifySend`) with production `OSDesktop{}` in `internal/notify`, inject `Desktop DesktopNotifier` in `internal/notify#Options` and `internal/cli#Env` (forwarded to default `Env.Notify`), and verify exact `OSDesktop` argv (`osascript -e ... --` and `notify-send --`) with fake `osascript`/`notify-send` scripts on `PATH`. State: **accepted**.
- **Gap 4** (`R6.AC1`, `R6.AC2`, `R6.AC3`): oracle gap for telemetry exporter compatibility. Proposed change: validate Go-emitted `operator.notify` spool records with `internal/telemetry.ParseLine` and `internal/telemetry.ExportPass` against `internal/telemetry/telemetrytest.NewCollector(t)` in `internal/notify/telemetry_test.go` and `internal/cli/worktree_notify_test.go`. State: **accepted**.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `internal/worktree` (`Main`, `Add`, `Integration`, `Slug`), `internal/git/worktree.go` (`IsGitDir`, `TopLevelNoLocks`, `WorktreeAddDetached`, `CheckoutDetached`, `WorktreeAddBranch`) + `git.Fetch`/`SymbolicRefShort`/`Resolve`/`ShortHead`, `internal/round.Folder.Setting`; verified by `R1.AC1`–`R1.AC11` tests. |
| `R2` | `internal/worktree` (`ValidPathSegment`, `ValidOptionValue`, `os.Lstat`, local/remote branch checks), `internal/git/worktree.go` (`RefExists`, `RemoteBranchExists`), `internal/cli/worktree.go`; verified by `R2.AC1`–`R2.AC5` tests. |
| `R3` | `internal/worktree.List`, `internal/git/worktree.go` (`TopLevelNoLocks`, `CurrentBranch`, `DirtyTrackedCount`, `ShortHead` all with `--no-optional-locks`); verified by `R3.AC1`–`R3.AC3` tests. |
| `R4` | `internal/notify.Send` (factory validation, `ROUND` prefix from `round.Folder.Setting`, `state/notifications.log` append in `Zone`, stdout summary, write-failure isolation); verified by `R4.AC1`–`R4.AC5` tests. |
| `R5` | `internal/notify.Send`, `DesktopNotifier`/`OSDesktop`, `runWithTimeout` (`NotifierLimit = 10s`), `internal/herdr.Client.NotifySound`, process-env `FACTORY_NOTIFY_SILENT=1`; verified by `R5.AC1`–`R5.AC4` tests. |
| `R6` | `internal/notify.Send` calling `internal/spool.EmitLog` (reused from F) for `operator.notify` with `content["notify.body"]` when non-empty and omitted `content` when empty; verified by `R6.AC1`–`R6.AC6` and `internal/telemetry` contract tests. |
| `R7` | `internal/cli/{worktree,notify,cli,commands,perm,help,help_test}.go` (uniform `--help`, exit 2 wrong calls, `--factory`, role help visibility without pane rejection, default `Env.Notify` wiring); verified by `R7.AC1`–`R7.AC4` tests. |
| `NFR1` | Stdlib-only Go 1.22 (`go.mod` zero `require`), no GNU-only CLI flags; verified by `gofmt -l .`, `go vet ./...`, and `go test ./...`. |
| `NFR2` | Local temporary git repos, `internal/clocktest.Clock`, fixed `*time.Location`, `herdrtest.Fake`, `DesktopNotifier` fake, offline `httptest.NewServer`, zero `time.Sleep` calls, and `// clock-bound` on every `time.Second`/`time.Minute`/`time.Hour` literal in new or modified `*_test.go` files. |
| `NFR3` | Direct `exec.Command`/`exec.CommandContext` with no shell, `ValidPathSegment`/`ValidOptionValue` and `REMOTE`/`BRANCH_PREFIX` leading-`-` checks, `osascript` `on run argv` with `--` before `<displayed> <body>`, `notify-send --`. |
| `NFR4` | `notify.Send` catches `notifications.log`, Herdr, desktop, and `spool.EmitLog` errors without altering stdout or exit 0; disabled telemetry returns early in `spool.EmitLog`. |
| `NFR5` | Neither `internal/worktree` nor `internal/notify` touches `state/events.lock` or `board/`; `internal/worktree.List` uses `--no-optional-locks` on every git call. |
