---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-12T11:39:31Z
last_modified: 2026-12-12T11:39:31Z
approved_fingerprint: sha256:f44a8ad16dc5a9f087e2b17ecda7404b269e0908f8d777bf37687f54b73baf18
source_requirements_approved_at: 2026-12-12T10:43:49Z
source_requirements_fingerprint: sha256:397064e3b821e6a1b227682234eb80242f5d7362bdab9242ba88c531ba7241e7
---

# Feature Design

<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-04 -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-11, for the stage-4 revision telemetry-out -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-12, for the revision agents-up-serve -->

## Architecture

This feature adds three internal Go packages (`internal/round`, `internal/status`, and `internal/web`), wires `factory status` and `factory view` into `internal/cli`, fixes `internal/herdr.CLI.Agents` to preserve `Agent.Status`, and adds `git.HeadCommit` in `internal/git`. It uses only the Go standard library (`go.mod` stays at Go 1.22 with zero `require` directives).

**Revision `telemetry-out` (stage 4, 2026-12-11).** Stage 4 removed the Python telemetry scripts and moved the exporter and daemon into `bin/factory`, keeping the `state/telemetry/` file formats read by `internal/status/telemetry.go` (`R4.AC4`–`R4.AC6`) unchanged.

**Revision `agents-up-serve` (2026-12-12).** Adds a strictly read-only `serve:` status line to `factory status` plain-text output whether telemetry is enabled or disabled (`R4.AC8`), while keeping `factory status --json` format 1 unchanged at its exact 13 top-level keys (`R4.AC7`, `C2`):
- Files changed by item S:
  - `internal/status/serve.go` (new): defines `readServeLine(factoryDir string) string`, opening `filepath.Join(factoryDir, "state", "serve.lock")` with `syscall.Open(..., syscall.O_RDONLY, 0)` (never `O_CREATE`, never creating `state/` or `state/serve.lock`). Returns `"serve: not running"` on `ENOENT`/`ENOTDIR`; otherwise loops `syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)` retrying `syscall.EINTR`: returns `"serve: not running"` after unlocking on `nil`, returns `"serve: running (pid <pid|unknown>)"` on `EWOULDBLOCK`/`EAGAIN` (parsing `state/serve.pid` as a strictly positive decimal integer, `> 0`, falling back to `"unknown"`), and returns `"serve: state cannot be read"` on any other open or flock error (`R4.AC8`). Probing directly mirrors `internal/status/telemetry.go#probeTelemetryDaemon` and avoids a Go import cycle because `internal/serve/run.go` already imports `internal/status`.
  - `internal/status/status.go`: adds `Serve string` field to `Result` (leaving format 1 `Data` byte-identical with its 13 JSON keys); in `Read`, when `opts.WithTelemetry` (text mode) is true, populates `res.Serve = readServeLine(f.Dir)` unconditionally (both when telemetry is enabled and when disabled), while keeping `res.Telemetry` populated only when `f.TelemetryEnabled()` is true (`R4.AC4`, `R4.AC5`, `R4.AC8`).
  - `internal/status/format.go`: in `FormatText`, prints `res.Serve` only when `res.Serve != ""` (matching `if res.Telemetry != ""` so direct callers with `WithTelemetry: false`, such as `TestStatus_R4_AC1_TextParityWithJSON`, emit no blank line), right after `== Last events` and before `res.Telemetry` / `== Attention`.
  - `internal/status/attention_test.go` and `internal/cli/status_test.go`: add tests for `R4.AC8` (telemetry disabled & enabled; missing `state/`, unlocked `serve.lock`, held `serve.lock` with valid/missing/malformed `serve.pid`, unreadable `serve.lock`; strictly read-only folder snapshot) and extend `R4.AC7` to assert `--json` still emits the exact 13 keys with `serve.lock` held and unlocked.
- **No shared modified files with other Queue items:** no other item in round `wf-r9` edits `internal/status/*` or `internal/cli/status_test.go`. (Shared files of item S with F, T, O, and R are listed in `factory-serve/design.md`.)

### Package layout and boundaries

| Package | Responsibility | Consumed by |
| --- | --- | --- |
| `internal/round` | Read-only factory folder loader: validates `team.tsv`, reads and folds `board/events.jsonl` in one pass via `board.DecodeLine` and `board.Apply`, parses `factory.env`, `team.tsv`, `state/panes.tsv`, and lock directories, and exposes phase/item/question/event helpers. | `internal/status`, and sibling stage 2 features `factory-metrics` (B), `factory-checks` (C), and `factory-close` (D). |
| `internal/status` | Computes a status reading (`Data` in format 1 plus optional telemetry lag line), runs `checks/*.status.sh` with time, byte, line, and signal bounds, and formats plain text and JSON. | `internal/cli` (`factory status`), `internal/web` (`factory view`). |
| `internal/web` | Local-only HTTP server (`127.0.0.1`), reading cache, security headers and SHA-256 CSP, Walden HTML page renderer, `Age` formatter, and `/status.json`. | `internal/cli` (`factory view`). |
| `internal/herdr` | Preserves `Status` and `Change` returned by `herdr agent list` in `CLI.Agents`. | `internal/status`, `internal/cli`, and future `factory-close` (D). |
| `internal/git` | Adds `HeadCommit(dir)` returning `(shortHash string, commitTime time.Time, err error)` via `git -C <dir> log -1 --format=%h %ct`. | `internal/status`. |
| `internal/cli` | Registers `factory status` and `factory view` in `commands.go`, `perm.go`, and `help.go`, updates `help_test.go` (`TestCommands_R11_AC5_OnlyWhatTheRoleMayRun`), and adds `OpenURL` and `ViewReader` test seams to `Env`. | `cmd/factory`. |

Existing packages `internal/board`, `internal/eventlog`, and `internal/view` are not modified. `internal/web` is kept separate from `internal/view` so `board-views` and its commit history guard on `internal/view` stay completely untouched.

### Shared reader API (`internal/round`)

`internal/round` is the single read-only entry point for A, B, C, and D:

```go
package round

type Folder struct {
	Dir     string // filepath.Abs of target folder
	RealDir string // filepath.EvalSymlinks(Dir), or Dir on fallback
}

type Snapshot struct {
	Events []board.Event
	State  *board.State
	Report eventlog.Report
}

type TeamMember struct {
	Name    string
	Role    string
	Kind    string   // third column when present (used by factory-close)
	Columns []string // all trimmed TAB-separated columns
}

type Lock struct {
	Name  string
	State string // "held" or "dirty"
	By    string // "this factory" or "another factory" (held only)
	Owner string // owner line or "(unsigned)" (held only)
	Mark  string // first line of <name>.dirty (dirty only)
}

func Open(dir string) (*Folder, error)
func (f *Folder) ReadLog() (*Snapshot, error)
func (s *Snapshot) RequireClean() error
func (f *Folder) Setting(key string) string
func (f *Folder) TelemetrySetting(key string) string
func (f *Folder) TelemetryEnabled() bool
func (f *Folder) Round(state *board.State) string
func (f *Folder) LockDir() string
func (f *Folder) Team() ([]TeamMember, error)
func (f *Folder) Panes() (map[string]string, error)
```

Pure helper functions exported by `internal/round` for A, B, C, and D:

- Phase predicates: `IsClosed(phase string) bool`, `IsOpen(phase string) bool`, `IsOver(phase string) bool`, `IsReviewed(phase string) bool`.
- Item helpers: `WorktreeName(it *board.Item) string`, `FeatureLabel(it *board.Item) string`, `PhaseLabel(it *board.Item) string`, `WaitingFor(events []board.Event, state *board.State, it *board.Item) string`, `LastVerdict(it *board.Item) *board.Round`, `FailingStreak(it *board.Item) int`, `LastItemEventTime(events []board.Event, state *board.State, itemID string) (time.Time, bool)`.
- Round and event helpers: `PausedSince(events []board.Event, state *board.State) (time.Time, bool)`, `QuestionText(q *board.Question) string`, `StatusEvents(events []board.Event) []board.Event`, `EventSummary(e board.Event) string`, `ParseTime(at string) (time.Time, bool)`.
- Lock helpers: `ReadLocks(lockDir, absDir, realDir string) ([]Lock, error)`, `ReadLockHead(lockDir, name string) (root, worktree, commit string, pid int, ok bool)`, `ProcessAlive(pid int) bool`.

Key behaviors of `internal/round`:

1. `Open(dir)` resolves `absDir` and checks that `<absDir>/team.tsv` exists as a regular file (`os.Stat` succeeds and `!info.IsDir()`). Otherwise it returns an error naming `absDir` and `team.tsv`.
2. `ReadLog()` reads `board/events.jsonl` directly without acquiring `state/events.lock`. If the file does not exist (`fs.ErrNotExist`) or is 0 bytes, it returns an empty `Snapshot` with an initialized `&board.State{Status: "open"}` and zero `Report`. Any other OS error (such as `board/events.jsonl` being a directory or unreadable) returns an error naming `board/events.jsonl`. When the file is non-empty, `ReadLog()` splits complete lines and trailing cut bytes, decodes each complete line with `board.DecodeLine`, and applies it with `board.Apply` (setting `state.LastSeq = int64(i)` before `Apply` just like `eventlog.Verify`, so one invalid line is recorded in `Report.Problems` without cascading sequence failures to later valid lines). After the loop (including when the final line fails decode or apply), `ReadLog()` sets `state.LastSeq = report.LastSeq` so `State.LastSeq` matches `Report.LastSeq`. All valid events are collected in `Snapshot.Events`. `Snapshot.RequireClean()` returns `nil` whenever `len(s.Report.Problems) == 0` (skipping any trailing cut line `s.Report.Cut > 0`, matching `design-go-runtime.md §5` and `eventlog.Log.Read()`), and returns an error naming the first invalid line and `factory log verify` when `len(s.Report.Problems) > 0`.
3. `Setting(key)` parses `factory.env` line by line; the last line matching optional leading spaces/tabs followed by `KEY=` wins. Double-quoted and single-quoted values take the content up to the closing quote with no `$VAR` expansion; unquoted values stop at the first space, tab, `\r`, or `#`.
4. `LockDir()` returns `Setting("LOCK_DIR")` (expanding a leading `~` or `~/` using `os.Getenv("HOME")`), or else `$XDG_STATE_HOME/agentic-factory/locks` when `XDG_STATE_HOME` is non-empty, or else `$HOME/.local/state/agentic-factory/locks`.
5. `ReadLockHead(lockDir, name)` reads `root`, `head` (line 1 `worktree`, line 2 `commit`), and `owner` (`pid`) from `<lockDir>/<name>.lock` and returns `ok = true` whenever `worktree != ""` and `pid > 0` (leaving `root` and `commit` empty when absent), so `factory-close` (D) can list lock holders without requiring `root` or `commit`, while `internal/status` (`moved_under_lock`, `R5.AC4`) additionally checks `root != "" && commit != ""`.
6. `EventSummary(e)` and `QuestionText(q)` produce plain, unescaped text directly from event data (no HTML character entities such as `&#100;`), keeping `R3.AC3` and `R3.AC5` faithful to the event log without Markdown escaping artifacts.

### Status computation, checks, and formatting (`internal/status`)

#### Format 1 JSON data model

```go
package status

type Data struct {
	Format      int        `json:"format"`
	Factory     string     `json:"factory"`
	Round       string     `json:"round"`
	At          string     `json:"at"`
	Herdr       bool       `json:"herdr"`
	PausedSince *string    `json:"paused_since"`
	Agents      []Agent    `json:"agents"`
	Items       []Item     `json:"items"`
	Waiting     Waiting    `json:"waiting"`
	Resources   []Resource `json:"resources"`
	DiskFreeGB  float64    `json:"disk_free_gb"`
	Events      []Event    `json:"events"`
	Attention   []string   `json:"attention"`
}

type Agent struct {
	Name        string `json:"name"`
	Role        string `json:"role"`
	Status      string `json:"status"`
	TakenByPane string `json:"taken_by_pane,omitempty"`
}

type Item struct {
	Item       string `json:"item"`
	Feature    string `json:"feature"`
	Worktree   string `json:"worktree"`
	Phase      string `json:"phase"`
	Step       string `json:"step"`
	Open       bool   `json:"open"`
	Over       bool   `json:"over"`
	Holder     string `json:"holder"`
	WaitingFor string `json:"waiting_for"`
}

type Waiting struct {
	Blocking    []Question `json:"blocking"`
	NonBlocking []Question `json:"non_blocking"`
}

type Question struct {
	Number   *string `json:"number"`
	Asked    *string `json:"asked"`
	Item     *string `json:"item"`
	Audience *string `json:"audience"`
	Text     string  `json:"text"`
}

type Resource struct {
	Name  string  `json:"name"`
	State string  `json:"state"`
	By    string  `json:"by,omitempty"`
	Owner string  `json:"owner,omitempty"`
	Mark  *string `json:"mark,omitempty"`
}

type Event struct {
	At   *string `json:"at"`
	Text string  `json:"text"`
}
```

All slice fields (`Agents`, `Items`, `Waiting.Blocking`, `Waiting.NonBlocking`, `Resources`, `Events`, `Attention`) are initialized to empty non-nil slices (`make(..., 0)`) so JSON serialization always emits `[]` (`R3.AC6`). `Resource.Mark` uses `*string` with `omitempty` so a dirty resource with an empty mark file emits `"mark": ""` while a held resource omits `"mark"`. `FormatJSON` uses `json.NewEncoder` with `SetEscapeHTML(false)` and two-space indentation so `<`, `>`, and `&` stay literal.

#### Seams and options

```go
type Options struct {
	Audience      string                               // "", "operator", or "assistant"
	Now           func() time.Time                     // nil: time.Now
	After         func(time.Duration) <-chan time.Time // nil: time.After
	Zone          *time.Location                       // nil: view.MachineZone()
	Herdr         herdr.Client                         // nil: herdr.CLI{}
	HerdrEnv      bool                                 // true only when HERDR_ENV == "1"
	DiskFree      func(dir string) (float64, error)    // nil: statfs bytes/1e9
	CheckSeconds  int                                  // <= 0: default 10 (from FACTORY_CHECK_SECONDS)
	LowDiskGB     int                                  // < 0: default 20; 0: disabled; > 0: threshold (FACTORY_LOW_DISK_GB)
	LockStaleMin  int                                  // < 0: default 15; 0: disabled; > 0: threshold (FACTORY_LOCK_STALE_MIN)
	WithTelemetry bool                                 // true for text mode, false for --json
}

func DefaultOptions() Options // returns Options{CheckSeconds: 10, LowDiskGB: 20, LockStaleMin: 15}

type Result struct {
	Data      *Data
	Telemetry string // empty when disabled or WithTelemetry is false
}

func ParseEnvLimits(getenv func(string) string) (checkSec, lowDiskGB, lockStaleMin int, err error)
func Read(ctx context.Context, dir string, opts Options) (*Result, error)
func FormatText(w io.Writer, res *Result) error
func FormatJSON(w io.Writer, data *Data) error
```

#### Reading pipeline inside `status.Read`

1. Open folder via `round.Open(dir)` (`R1.AC4`), read and fold log via `f.ReadLog()` (`R1.AC1`, `R1.AC2`, `R1.AC6`).
2. Compute `now := opts.Now()`, `zone := opts.Zone`, `at := now.In(zone).Format("2006-01-02 15:04")`.
3. If `snap.Report` has invalid lines or cut bytes (`R1.AC5`), append Attention lines naming the first broken line(s) or cut byte count and `factory log verify`.
4. Query Herdr if `opts.HerdrEnv` is true using a 10-second timeout driven by `opts.After(10 * time.Second)` (`R2.AC1`–`R2.AC5`). Map each `team.tsv` agent against `state/panes.tsv` and Herdr's list; count `working` agents and append Attention lines for `blocked` agents and `taken_by_pane` collisions.
5. Build `Data.Items` in `item.added` order (`R3.AC2`), checking each item for:
   - `moved_after_review` when `IsReviewed(it.Phase)` and `LastVerdict(it) != nil` (`R6.AC1`, `R6.AC2`): iterate `it.Worktrees` sorted by `Repo` (skipping worktrees absent on disk), compare `HEAD` against `LastVerdict(it).Commits[repo]`, and shorten both commit hashes to 7 characters (`board/events.jsonl` stores 40-char hashes per `factory-commands` R3.AC5);
   - `FailingStreak(it) >= 3` when `IsOpen(it.Phase)` (`R6.AC3`);
   - quiet commit (`git.HeadCommit` timestamp strictly after `LastItemEventTime` and `now.Sub(commitAt) >= 15*time.Minute`) when `IsOpen(it.Phase)`, `it.Phase != "queued"`, and round is not held (`R6.AC4`).
6. Build open questions highest number first (`R3.AC3`). Count total blocking questions (`allBlocking`) before applying `opts.Audience` filter (`R4.AC2`).
7. Read locks via `round.ReadLocks` (`R5.AC1`–`R5.AC3`). For each held lock, check `moved_under_lock` (`R5.AC4`) and `held_too_long` against `opts.LockStaleMin` (`R5.AC5`). For each dirty lock, add the recovery Attention line.
8. Read disk free space via `opts.DiskFree` (default `syscall.Statfs`: `float64(st.Bavail) * float64(st.Bsize) / 1e9`). Round to 1 decimal place for `Data.DiskFreeGB` (`R3.AC7`); if `opts.LowDiskGB > 0 && freeGB < float64(opts.LowDiskGB)`, add the low-disk Attention line (`R5.AC6`).
9. Build `Data.Events` from up to the last 5 `round.StatusEvents(snap.Events)` (`R3.AC5`).
10. When `opts.WithTelemetry && f.TelemetryEnabled()`, build the read-only `telemetry:` line (`R4.AC4`–`R4.AC6`) by stat-ing `state/telemetry/events.jsonl`, reading `cursors.json`, probing `daemon.lock` with `O_RDONLY` and non-blocking `flock(LOCK_EX|LOCK_NB)` (immediately unlocking if acquired), reading `daemon.pid`, and reading `last.json`.
11. If paused (`R6.AC5`), append the paused Attention line. Else if `herdr && working == 0 && openItems > 0` (`R6.AC6`), append the blocking-questions or stalled-orchestrator Attention line using `allBlocking`.
12. Run `checks/*.status.sh` in lexical order (`R7.AC1`–`R7.AC9`) with `ctx` tied to OS signals.

#### Safe execution of `checks/*.status.sh`

For each non-hidden `*.status.sh` entry in `checks/`:

1. Check `os.Stat` (follows symlinks): if it errors or `!info.Mode().IsRegular()`, emit the `"not a file"` Attention line (`R7.AC6`) and continue.
2. Start `exec.Command("bash", scriptPath)` with `Dir: f.Dir`, `Stdin: nil`, `Env: append(os.Environ(), "ROOT="+f.Dir)`, and `SysProcAttr: &syscall.SysProcAttr{Setpgid: true}` (`R7.AC1`).
3. Attach explicit `os.Pipe()` pairs for stdout and stderr (closing write ends in the parent right after `Start()`). Two reader goroutines drain stdout and stderr in chunks, atomically accumulating `totalBytes`, buffering at most `65536` combined bytes (discarding excess bytes once the cap is reached), and signaling `byteLimitCh` once `totalBytes > 65536` (`R7.AC3`).
4. A waiter goroutine calls `cmd.Wait()` and closes `waitDone`.
5. `select` waits on `ctx.Done()` (OS signal `SIGTERM`/`SIGHUP`/`SIGINT`), the timeout timer (`CheckSeconds`), `byteLimitCh`, or `waitDone`:
   - On `ctx.Done()`: `syscall.Kill(-pid, syscall.SIGKILL)`, close both pipe read ends, join both reader goroutines (`wg.Wait()`), reap `<-waitDone`, and return `ctx.Err()` immediately from `status.Read` without running further checks; `internal/cli/status.go` maps signal cancellation to `exitStatus(128 + int(sig))` with no partial stdout (`R7.AC7`).
   - On timeout or byte limit: record `stopped` reason, `syscall.Kill(-pid, syscall.SIGKILL)`, close both pipe read ends, join both reader goroutines (`wg.Wait()`), and reap `<-waitDone` (`R7.AC3`), ensuring no goroutine touches buffers after step 5 returns.
   - On normal `waitDone`: `bash` has exited. Set a short read deadline (`time.Now().Add(50 * time.Millisecond)`) on both pipe read ends, **first join both reader goroutines (`wg.Wait()`)** so already-buffered bytes drain cleanly while any leaked background child holding the pipe open exits with `i/o timeout` after 50 ms (`R7.AC5`), and **then close both pipe read ends**. After `wg.Wait()`, if `totalBytes > 65536`, record the byte-limit `stopped` reason (handling the race where `waitDone` and `byteLimitCh` fire together).
6. Clean stdout lines: replace invalid UTF-8 with `\uFFFD` (`strings.ToValidUTF8`), replace `\t` with space, strip control characters (`0x00..0x08`, `0x0B..0x1F`, `0x7F..0x9F`), trim whitespace, drop empty lines, keep at most 20 lines (each cut at 299 runes + `…`), and append the omitted-count line when more than 20 lines were printed (`R7.AC2`).
7. If `stopped != ""`, append the stopped Attention line (`R7.AC3`). Else if exit code is non-zero, append the non-zero status Attention line with the first non-empty cleaned stderr line cut at 120 runes (`R7.AC4`). Ignore stderr on exit 0 (`R7.AC8`).

### Browser view server (`internal/web`)

```go
package web

type Entry struct {
	Folder string       `json:"folder"`
	Data   *status.Data `json:"data,omitempty"`
	Error  string       `json:"error,omitempty"`
}

type Reader func(ctx context.Context, folder string) (*status.Data, error)

type Config struct {
	Folders     []string
	Every       int                                  // <= 0: default 20; clamped >= 2
	Keep        time.Duration                        // < 0: default 5s; 0: disables cache; > 0: cache TTL
	ReadTimeout time.Duration                        // <= 0: default 120s
	Now         func() time.Time                     // nil: time.Now
	After       func(time.Duration) <-chan time.Time // nil: time.After
	Zone        *time.Location                       // nil: view.MachineZone()
	Home        string                               // for ~ shortening
	Read        Reader                               // nil: status.Read in-process with DefaultOptions()
}

func DefaultConfig() Config // returns Config{Every: 20, Keep: 5 * time.Second, ReadTimeout: 120 * time.Second}

type Server struct { ... }

func New(cfg Config) *Server
func (s *Server) Handler(allowedHosts []string) http.Handler
func (s *Server) ListenAndServe(ctx context.Context, port int, onListen func(url string)) error
func Page(entries []Entry, clock string, every int, home string) string
func Age(asked, at string) string
func CSP() string
```

Key behaviors of `internal/web`:

1. **Loopback bind only (`R8.AC1`, `R8.AC4`):** `net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))`. Derives `allowedHosts := []string{fmt.Sprintf("127.0.0.1:%d", actualPort), fmt.Sprintf("localhost:%d", actualPort)}`. Calls `onListen(url)` once bound (before blocking in `Serve`), so stdout prints `view: http://127.0.0.1:<port>/ ...` and `--open` runs only after listening succeeds (`R8.AC6`).
2. **Shutdown (`R8.AC5`):** cancels on `ctx.Done()` (triggered by `SIGINT`, `SIGTERM`, `SIGHUP`), calling `httpServer.Close()` so the port is freed immediately and `factory view` exits 0.
3. **Caching (`R8.AC7`, `R8.AC10`):** `Server.reading()` guards cached `(entries, clock, readAt)` with a `sync.Mutex`. On a cache miss (first call, `Keep == 0`, or `now.Sub(readAt) > Keep`), it reads each folder sequentially with a per-folder timeout context (`ReadTimeout`, driven by `After` so tests can simulate timeouts deterministically without sleeping). A missing `team.tsv`, reader error, or timeout produces `Entry{Folder: folder, Error: ...}` (naming `factory status`, never the legacy Python `status.py` or `view.py` script names) and never aborts the other folders (`R8.AC8`).
4. **HTTP security (`R9.AC1`–`R9.AC7`):**
   - `ListenAndServe` assigns `s.Handler(allowedHosts)` directly to `http.Server.Handler` (never wrapped in `http.ServeMux`, which redirects `GET /../factory.env` with `301 Moved Permanently` instead of `404 Not Found` required by `R9.AC4`).
   - Every response sets `Server: factory-view`, `Cache-Control: no-store`, `Content-Security-Policy: <CSP()>`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, `Content-Type`, and `Content-Length`.
   - `Host` check runs first: if `r.Host` is not in `allowedHosts`, return `403 Forbidden` with `This view answers at 127.0.0.1:<port> alone.\n`.
   - Method check runs second: only `GET` and `HEAD` are allowed; all others return `405 Method Not Allowed`.
   - Route check runs third: only `r.URL.Path == "/"` and `r.URL.Path == "/status.json"` are served; all others return `404 Not Found` (no `http.FileServer`, no filesystem lookup by URL path).
   - For `HEAD`, write headers (including exact `Content-Length`) and zero body bytes (`R9.AC3`).
   - `CSP()` computes SHA-256 base64 digests of the exact `Style` and `Script` constants at init time (`R9.AC5`).
5. **HTML rendering (`R10.AC2`–`R10.AC5`):** ports the Walden paper/ink/pine CSS, inline refresh script, SVG data-URI favicon, `<noscript>` meta refresh, `#stale` alert, `<title>` prefix rules, 6-state panel priority (`is-broken`, `is-waiting`, `is-attention`, `is-paused`, `is-working`, `is-quiet`), `Age(asked, at)` formatter, `STEPS` item sorting, and `html.EscapeString` on every dynamic field. All user-facing HTML strings (Herdr-unreachable note, `#stale` alert, and footer) name `factory view` and `factory status` instead of the legacy Python `view.py` and `status.py` scripts (`C5`, so delivery preflight passes after item E deletes `scripts/view.py` and `scripts/status.py`).

### CLI integration (`internal/cli`)

- `internal/cli/status.go`: defines `statusCommand`:
  - `Usage: "status [--json] [--for operator|assistant] [--factory <folder>]"`
  - `Args: [2]int{0, 0}`
  - Validates `--for` (if given, must be `"operator"` or `"assistant"`, else `Wrong(...)` -> exit 2).
  - Starts from `status.DefaultOptions()` and applies `status.ParseEnvLimits(os.Getenv)` for `FACTORY_CHECK_SECONDS`, `FACTORY_LOW_DISK_GB`, `FACTORY_LOCK_STALE_MIN` (`R5.AC7` -> `Refuse(...)` exit 1).
  - Wires `Env.Signals` (or `signal.Notify` for `SIGTERM`, `SIGHUP`, `SIGINT`) to a cancellable context passed to `status.Read`; on signal cancellation, returns `exitStatus(128 + int(sig))` without writing partial stdout (`R7.AC7`).
  - Does not call `c.resolveActor()` so any caller (any pane, foreign pane, or no pane) can run `factory status` (`R11.AC2`).
- `internal/cli/view.go`: defines `viewCommand`:
  - `Usage: "view [--port <n>] [--every <seconds>] [--open] [--factory <folder>] [<factory-dir> ...]"`
  - `Args: [2]int{0, math.MaxInt}`
  - Validates `--port` (`0..65535`, default `4780`) and `--every` (positive integer, default `20`, clamped `>= 2`), returning `Wrong(...)` (exit 2) on invalid values (`R8.AC2`, `R8.AC3`).
  - Resolves folder list: if `c.given("factory")`, prepend `c.Factory`; else if `filepath.Base(filepath.Dir(c.Env.Exe)) == "bin"` and `<parent>/team.tsv` is a regular file, prepend `<parent>`; append positional `c.Args`. Normalize every entry with `filepath.Abs` before storing in `web.Config.Folders` and deduplicate by canonical path (`filepath.EvalSymlinks` with fallback `filepath.Abs`), keeping first-seen order (`R8.AC1`). If empty, return `Wrong(...)` (exit 2) (`R8.AC2`).
  - Starts from `web.DefaultConfig()` and validates `FACTORY_VIEW_KEEP` (non-negative finite float seconds, default `5`, `0` disables caching) and `FACTORY_VIEW_SECONDS` (positive integer seconds, default `120`), refusing invalid non-empty values with exit 1 (`Refuse(...)`, naming the variable).
  - When `c.Env.ViewReader == nil`, builds the default `web.Config.Read` around `status.Read` using `status.DefaultOptions()` overridden by `status.ParseEnvLimits(os.Getenv)` (refusing invalid `FACTORY_LOW_DISK_GB`, `FACTORY_LOCK_STALE_MIN`, or `FACTORY_CHECK_SECONDS` with exit 1), `Herdr: c.Env.Herdr`, `HerdrEnv: os.Getenv("HERDR_ENV") == "1"`, `Now: c.Env.Now`, `After: c.Env.After`, `Zone: c.Env.Zone`, and `WithTelemetry: false`, so `factory view` inside Herdr and with env limits matches `factory status --json`.
  - Uses `c.Env.OpenURL` when `--open` is given (defaulting to `open` on macOS / `xdg-open` on Linux) (`R8.AC6`, `R8.AC9`), and `c.Env.ViewReader` when non-nil (`R8.AC7`, `R8.AC8`).
- `internal/cli/commands.go`, `internal/cli/perm.go`, `internal/cli/help.go`, `internal/cli/help_test.go`: register `status` and `view` for `anyone`, with examples `factory status` and `factory view` (`R11.AC1`, `R11.AC2`), and update `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` in `internal/cli/help_test.go` to include `status` and `view` for all six roles (as stage 1 did for `inbox` and `wait`, keeping `C4` green; editing `help_test.go` alongside `herdr_test.go` makes `factory-commands` evidence stale so it is re-verified at final verify).
- `internal/herdr/herdr.go` and `internal/herdr/herdr_test.go`: remove the 3-line loop in `CLI.Agents` that stripped `Status` and `Change`, and update `want` in `TestCommands_C3_HerdrCLI` to include `Status: "done"` and `Status: "idle"` (matching the recorded Herdr 0.9.3 `agentList` fixture already in `herdr_test.go`).

### Shared files and merge order

| File | Also touched by | Merge order |
| --- | --- | --- |
| `internal/round/*` (new) | Imported by B (`factory-metrics`), C (`factory-checks`), D (`factory-close`) | **A merges first** (B, C, D merge A's branch before implementing) |
| `internal/cli/cli.go`, `commands.go`, `perm.go`, `help.go`, `help_test.go` | B, C, D (registering new commands, flags, and `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` lists) | **A merges first** |
| `internal/git/git.go`, `internal/git/git_test.go` | C and D (adding git helpers for preflight/close) | **A merges first** |
| `internal/herdr/herdr.go`, `internal/herdr/herdr_test.go` | D (reads live agents via `Herdr.Agents`) | **A merges first** |
| Existing `*_test.go` files of stage 1 | M (`one-marker`, unifying `// clock-bound`) | **Independent:** A edits none of M's files (`herdr_test.go` and `help_test.go` contain zero `time.Second`/`Minute`/`Hour` references). A's new test files use `time.Date` and milliseconds where possible, and `// clock-bound` for any fail-safe test deadline. |

## Options Considered

1. **Preserving `Agent.Status` in `herdr.CLI.Agents` vs adding a second `AgentStatuses` method on `herdr.Client`.**
   - Chosen: keep one `Agents(ctx)` method, remove the 3-line stripping loop in `internal/herdr/herdr.go`, and update `want` in `TestCommands_C3_HerdrCLI` to include the `agent_status` values already present in its recorded JSON fixture.
   - Alternative rejected: adding a second `herdr.Client` method (`AgentStatuses`) that runs the exact same `herdr agent list` command. That would duplicate a method on the interface and fake solely to keep a stripping quirk from stage 1. `actor.go` (the only existing caller) ignores `Status`, and `herdrtest.Fake.Agents` already returns `Status`.
2. **Putting the shared reader in a dedicated `internal/round` package vs putting it in `internal/status` or `internal/eventlog`.**
   - Chosen: dedicated `internal/round` package for folder validation, `factory.env`, `team.tsv`, `state/panes.tsv`, lock reading, folded log snapshot, and phase/item helpers, with `internal/status` focusing on status formatting, Attention checks, telemetry lag, and `checks/*.status.sh`.
   - Alternatives rejected: putting shared helpers in `internal/status` would force `factory metrics` (B), `factory approve`/`preflight` (C), and `factory close` (D) to depend on status checks and HTML/JSON formatters; putting them in `internal/eventlog` would mix lock directories, `team.tsv`, and item phase helpers into the append-only log package.
3. **Running `factory view`'s folder reads in-process via `status.Read` vs spawning `factory status --json` subprocesses.**
   - Chosen: in-process `status.Read` behind the `web.Reader` function type.
   - Alternative rejected: spawning `os.Args[0] status --json --factory <dir>` per folder per refresh. In-process reading avoids process overhead, shares the exact Go `status.Data` struct with no double JSON encode/decode, and lets tests inject a fake `web.Reader` cleanly.
4. **Putting `factory view` in `internal/web` vs `internal/view`.**
   - Chosen: `internal/web`.
   - Alternative rejected: `internal/view`, which already belongs to `board-views` (Markdown board generation) and has a commit-history guard in `board-views` task 7.

## Simplicity And Elegance Review

- **One reader, zero Markdown parsing.** `internal/round.Folder.ReadLog()` reads `board/events.jsonl` once, folding valid events with `board.Apply` while collecting `eventlog.Problem` and cut bytes in the same pass. No file is read twice, and no Markdown parser exists anywhere in stage 2.
- **No changes to `internal/board`, `internal/eventlog`, or `internal/view`.** Reusing exported `board.DecodeLine`, `board.Apply`, `board.Fold`, and `view.MachineZone` keeps blast radius minimal and avoids touching `board-views`'s guarded package.
- **Zero external dependencies and minimal seams.** Only `status.Options` (clock, zone, Herdr, disk free) and `web.Config` / `cli.Env` (`OpenURL`, `ViewReader`) carry seams; all other tests use `t.TempDir()`, `t.Setenv()`, `httptest`, and `127.0.0.1:0`.
- **Single-pass check runner.** Explicitly closing pipe write ends after `cmd.Start()`, setting a 50 ms read deadline after `cmd.Wait()` exits, joining reader goroutines before closing read ends (and on timeout/limit/signal killing `-pid`, closing read ends, and joining reader goroutines before reading buffers) solves leaked background children (`R7.AC5`) cleanly without polling loops, dropped burst output, or data races under `-race`.

## Failure Modes And Tradeoffs

- **Corrupt `board/events.jsonl` during `factory status` (`R1.AC5`).** Valid lines before and after a corrupted line still fold and display, while every problem and any cut line is reported under Attention naming `factory log verify`. Tradeoff: if an `item.added` line itself is corrupted, later events referencing that item will also report problems under Attention until the log is repaired with `factory log verify`.
- **Leaked background child in `checks/*.status.sh` (`R7.AC5`).** When a check spawns a background process that inherits stdout/stderr and exits normally, `factory status` drains pipes for up to 50 ms after `cmd.Wait()` returns and then closes its read ends without killing the check's process group (matching `scripts/status.py`, which leaves background children alone on normal exit). If a check hits its timeout or 64 KB cap or `factory status` receives a termination signal, the entire process group is killed with `SIGKILL`.
- **Wall-clock duration of `R7.AC3` / `R7.AC7` subprocess tests.** Testing real OS process-group termination on timeout (`FACTORY_CHECK_SECONDS=1`) and on `SIGTERM` requires spawning a real `bash` child; the timeout test takes ~1 second wall time (bounded by `FACTORY_CHECK_SECONDS=1`). All clock-based checks (`R2.AC4`, `R5.AC5`, `R6.AC4`, `R8.AC7`, `R8.AC10`) run in milliseconds via `clocktest.Clock`.
- **Visual CSS and live browser refresh (`R10.AC2`, `R10.AC3`, `R10.AC5`).** Automated Go tests prove HTML structure, CSS classes, lampwords, title prefixes, counts, escaping, SHA-256 CSP digests, and presence of the inline `<script>` and `<noscript>` refresh tags; rendered visual appearance, responsive CSS breakpoints, and live browser `fetch("/")` DOM replacement are left to manual verification at integration (the manual checklist).
- **Platform `statfs` and `flock` portability.** Both `syscall.Statfs` and `syscall.Flock` exist in the Go standard library on Linux and macOS (the two CI platforms in `.github/workflows/tests.yml`). `statfs` field widths differ between Linux (`uint64`/`int64`) and macOS (`uint64`/`int32`), so `diskFree` casts `uint64(st.Bavail) * uint64(st.Bsize)` for clean compilation on both OSes.
- **No Markdown fallback for 0.3.1 factories.** As accepted in requirements, a factory folder with `team.tsv` and no `board/events.jsonl` renders as an empty round (0 items, 0 questions, 0 events) with live agents, locks, disk, and checks; `board/STATUS.md` is never parsed.

## Verification Plan

Verification runs at three levels, with zero whole-suite runs inside individual task proofs (the full suite runs once at integration):

1. **Unit and package tests (inner loop, `go test -count=1 -v -run ...`):**
   - `internal/herdr`: `TestCommands_C3_HerdrCLI` updated to assert `Status` from `herdr agent list`.
   - `internal/git`: `HeadCommit` test returning short hash and UTC commit timestamp.
   - `internal/round`: log reading/folding (missing, empty, valid, corrupt line, cut line, OS read error), `factory.env` last-line & quoting rules, `ROUND` fallback chain, `LOCK_DIR` expansion/fallbacks, `team.tsv`/`panes.tsv`, phase/item/question/event helpers, lock listing and head/PID reading.
   - `internal/status`: format 1 JSON contract (all 13 keys, types, empty arrays `[]`, unescaped strings), Herdr states and timeouts (`clocktest.Clock` + `herdrtest.Fake`), `--for` filtering, telemetry lag line (enabled, disabled, corrupt/missing files, read-only), locks (held, dirty, moved under lock, stale lock), disk free space (injected `DiskFree` + real `statfs`), all item/round Attention checks, `checks/*.status.sh` (order, env, cleaning, truncation, 20-line cap, non-zero exit, exit-0 stderr ignored, non-file/hidden/delivery skipped, byte limit, leaked child, timeout + process-group kill, signal kill), and plain-text output parity with `--json`.
   - `internal/web`: `Age` edge cases, `Page` HTML rendering across all 6 panel states, item sorting, `~` shortening, HTML escaping (single `<script>` tag), CSP SHA-256 verification, `Handler` (`Host` 403, methods 405, routes 404, `HEAD` 0 bytes via raw TCP, security headers, caching via `clocktest.Clock`, broken/timeout folder isolation, `/status.json`).
   - `internal/cli`: `factory status` and `factory view` CLI tests (`--help`, `-h`, wrong calls exit 2, refusals exit 1, `--factory` relative path resolution, `factory help <role>`, `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` updated for `status` and `view`, folder deduplication and `filepath.Abs`, `--every` clamping, `--open` seam, invalid `FACTORY_VIEW_*` refusals, default `Read` Herdr/env forwarding, occupied port refusal, signal shutdown).
2. **Built-binary end-to-end tests (`internal/cli`, checkpoint):**
   - `TestStatus_EndToEnd_Binary`: builds `./cmd/factory` into `t.TempDir()`, runs `factory status` and `factory status --json` on a populated factory (verifying `board/STATUS.md` is ignored, `SIGTERM` kills a slow check's child process, and zero files in the factory folder change), and runs `factory view --port 0` verifying loopback HTTP `/` and `/status.json`, raw `HEAD /` returning 0 body bytes, read-only checksums, and clean `SIGTERM` exit 0 freeing the port.
3. **Static hygiene guards:**
   - `gofmt -l .` clean, `go vet ./...` passes, stdlib-only check via `go list -deps`, no tracked binary, no private paths, and timing guard accepting `// clock-bound`.

### Testability Matrix

**Mode:** review of the drafted design (updated for revision `agents-up-serve`). **Language and tooling:** Go 1.22 (stdlib only; `testing`, `net/http/httptest`, `net.Listen`, `t.TempDir()`, `t.Setenv()`, `internal/clocktest`, `internal/herdr/herdrtest`). **Footprint:** `internal/herdr/herdr.go`, `internal/herdr/herdr_test.go`, `internal/git/git.go`, `internal/git/git_test.go`, `internal/cli/cli.go`, `internal/cli/commands.go`, `internal/cli/perm.go`, `internal/cli/help.go`, `internal/cli/help_test.go`, `internal/cli/harness_test.go`, `internal/cli/status_test.go`, `internal/round`, `internal/status/{status,format,serve,telemetry,checks,attention_test}.go`, `internal/web`.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | `factory status --json` with events in `board/events.jsonl` and conflicting/absent `board/STATUS.md` | JSON stdout | Literal item/question/event values from events | example | inner loop | none |
| `R1.AC2` | `factory status --json` on folder with `team.tsv` and missing or empty `board/events.jsonl` | Exit code and JSON stdout | Exit 0, empty arrays, `paused_since: null`, no log error | example | inner loop | none |
| `R1.AC3` | `factory status --json` with duplicate `ROUND=` lines, then without `ROUND=`, then without log | JSON `round` field | Last `ROUND=`, then `log.opened` round, then folder basename | example | inner loop | none |
| `R1.AC4` | `factory status` and `--json` with `--factory` on folder missing `team.tsv` | Exit code, stdout, stderr | Exit 1, empty stdout, stderr names folder and `team.tsv` | example | inner loop | none |
| `R1.AC5` | `factory status --json` on log with corrupt line between valid events, and log with cut bytes | Exit code, JSON `items` and `attention` | Exit 0, valid items present, `attention` names bad line / cut bytes and `factory log verify` | example | inner loop | none |
| `R1.AC6` | `factory status` when `board/events.jsonl` is a directory | Exit code, stdout, stderr | Exit 1, empty stdout, stderr names `board/events.jsonl` | example | inner loop | none |
| `R1.AC7` | `factory status --json --factory relative/other` from parent directory | JSON `factory`, `round`, `agents`, `items`, `attention` | Absolute path of `other` and its own state/checks | example | inner loop | none |
| `R1.AC8` | `factory status` and `--json` while test holds `flock` on `state/events.lock` | File paths, sizes, mtimes across folder; non-blocking return | Identical tree snapshot before and after | example | inner loop | none |
| `R2.AC1` | `status.Read` with `HerdrEnv: true`, `panes.tsv`, `herdrtest.Fake` (`working`, `idle`, empty status) | Returned `Data.Herdr` and `Data.Agents` | `herdr: true`; `"working"`, `"idle"`, `"unknown"` | contract | inner loop | `herdr.Client` seam (accepted) |
| `R2.AC2` | `status.Read` with `herdrtest.Fake` reporting agent in mismatched or unrecorded pane | `Data.Agents` and `Data.Attention` | `status: "not running"`, `taken_by_pane`, Attention line | example | inner loop | `herdr.Client` seam (accepted) |
| `R2.AC3` | `status.Read` with team agent absent from `herdrtest.Fake` list | JSON output of `Data.Agents` | `status: "not running"`, `taken_by_pane` key absent | example | inner loop | `herdr.Client` seam (accepted) |
| `R2.AC4` | `status.Read` with `HerdrEnv: false`, failing fake, invalid CLI JSON, and hanging fake + `clocktest.Clock` advancing 10 s | `Data.Herdr`, `Data.Agents`, text stdout, fake call count | `herdr: false`, `"?"`, unreachable note; 0 calls when `HerdrEnv: false` | example | inner loop | `herdr.Client` + `After` clock seam (accepted) |
| `R2.AC5` | `status.Read` with `herdrtest.Fake` reporting agent `blocked` in recorded pane | `Data.Attention` and text stdout | Literal Attention line and blocked note | example | inner loop | `herdr.Client` seam (accepted) |
| `R3.AC1` | `factory status --json` on valid factory | Parsed JSON top-level keys, `format`, stderr | Exact 13 sorted keys, `format == 1`, empty stderr | contract | inner loop | none |
| `R3.AC2` | `status.Read` on log with feature item (`round 0`, open question), revision item (`integrated`), dropped item | JSON `items` array | Literal values for all 9 fields of each item in order | example | inner loop | none |
| `R3.AC3` | `status.Read` on log with blocking, non-blocking, answered, item-less, and full-field questions | JSON `waiting.blocking` and `waiting.non_blocking` | Highest number first, string `number`, local `asked`, `item`/null, `audience`, unescaped `for <aud>: ...` | example | inner loop | `Zone` seam (accepted) |
| `R3.AC4` | `status.Read` on log after `round.hold` with fixed `Zone` | JSON `paused_since` | Local `YYYY-MM-DD HH:MM` of `round.hold` | example | inner loop | `Zone` seam (accepted) |
| `R3.AC5` | `status.Read` on log with 7 status events plus `signal` and item `note` | JSON `events` | Last 5 status events only, local `at`, unescaped `<actor>: <summary>` | example | inner loop | `Zone` seam (accepted) |
| `R3.AC6` | `factory status --json` on empty factory (no team rows, no log, no locks) | Raw JSON decoded arrays | All 7 list fields equal `[]`, never `null` | example | inner loop | none |
| `R3.AC7` | `status.Read` with fixed `clocktest.Clock`, fixed `Zone`, and injected `DiskFree` | JSON `at` and `disk_free_gb` | Formatted clock time and value rounded to 1 decimal place | example | inner loop | `Now`, `Zone`, `DiskFree` seams (accepted) |
| `R3.AC8` | `status.Read` before `round.hold`, after `round.resume`, and after `round.closed` | JSON `paused_since` | `null` in all three states | example | inner loop | none |
| `R4.AC1` | `factory status` text vs `--json` on same populated factory | Text stdout vs parsed JSON | All section headings, notes, counts, and identical `  ! ` Attention lines in exact order | differential | inner loop | none |
| `R4.AC2` | `factory status --for assistant` and `--for operator` (text and `--json`) with mixed audiences and stalled team | Filtered `waiting`, heading counts, and `attention` | Filtered lists/counts match audience; `attention` still sees all blocking questions | example | inner loop | none |
| `R4.AC3` | `factory status --for nobody` and `factory status --for` | Exit code, stdout, stderr | Exit 2, empty stdout, usage on stderr | example | inner loop | none |
| `R4.AC4` | `factory status` with `OTEL_EXPORTER_OTLP_ENDPOINT` set and spool, `cursors.json`, locked `daemon.lock` + `daemon.pid`, `last.json` (ok, fail, missing) | `telemetry:` line in stdout | Literal unexported byte count, daemon status/PID, export timestamp and outcome | example | inner loop | none |
| `R4.AC5` | `factory status` with endpoint unset and `OTEL_SDK_DISABLED=true` | Stdout text | No line starting with `telemetry:` | example | inner loop | none |
| `R4.AC6` | `factory status` with telemetry enabled and missing `state/telemetry/` or malformed `cursors.json`/`last.json` | Exit code, `telemetry:` line, folder snapshot | Exit 0, fallback `telemetry:` line, `state/telemetry/` unchanged | example | inner loop | none |
| `R4.AC7` | `factory status --json` with telemetry enabled vs disabled and with `state/serve.lock` held vs unlocked | Parsed JSON keys and `format` | Exact same 13 keys and `format == 1` (no `telemetry` or `serve` key) | contract | inner loop | none |
| `R4.AC8` | `factory status` text mode (telemetry disabled and enabled): missing `state/`, unlocked `serve.lock`, held `serve.lock` + valid `serve.pid`, held `serve.lock` + missing/malformed (`""`, `"0"`, `"abc"`) `serve.pid`, unreadable `serve.lock` (`chmod 000`) | `serve:` line in stdout and recursive folder snapshot | Exact `serve: not running`, `serve: running (pid <pid>)`, `serve: running (pid unknown)`, `serve: state cannot be read`; zero files created, modified, or removed | example | inner loop | none |
| `R5.AC1` | `round.Folder.LockDir` and `status.Read` with `LOCK_DIR` (plain and `~/...`), `XDG_STATE_HOME`, and `HOME` fallback | Resolved path and reported lock | Lock found from each precedence level | example | inner loop | none |
| `R5.AC2` | `status.Read` with held locks `e2e` (this factory), `db` (other factory), `unsigned` (no `owner` file) | JSON `resources` | Sorted order `db`, `e2e`, `unsigned` with exact `by` and `owner` | example | inner loop | none |
| `R5.AC3` | `status.Read` with both `stack.lock` and `stack.dirty` | JSON `resources` and `attention` | Single `dirty` entry with `mark`, Attention names `stack`, `--recover`, `--clear` | example | inner loop | none |
| `R5.AC4` | `status.Read` with held lock `head` at `HEAD~1`: live PID + this factory, other factory, dead PID, matching `HEAD` | JSON `attention` | Attention line with relpath and 7-char commits only in live+this-factory mismatch case | example | inner loop | none (platform control: `os.Getpid()` and reaped child) |
| `R5.AC5` | `status.Read` with `DefaultOptions()`, `clocktest.Clock`, and held locks aged 20 m (`Z` and non-`Z` UTC), 5 m, unsigned; `LockStaleMin` 15 vs 0 (disabled) | JSON `attention` | Stale warning only for 20 m lock when `LockStaleMin == 15`; disabled at `0` | example | inner loop | `Now` clock seam (accepted) |
| `R5.AC6` | `status.Read` with `DefaultOptions()`, `DiskFree` returning 12.4 GB at `LowDiskGB=20` vs `0` (disabled), and CLI with `FACTORY_LOW_DISK_GB=1000000000` | JSON `attention` | Low-disk line when `free < limit`; absent at `0` | example | inner loop | `DiskFree` seam (accepted) |
| `R5.AC7` | `factory status` with `FACTORY_LOW_DISK_GB=abc`, `FACTORY_LOCK_STALE_MIN=-1`, `FACTORY_CHECK_SECONDS=0` | Exit code, stdout, stderr | Exit 1, empty stdout, stderr names variable | example | inner loop | none |
| `R6.AC1` | `status.Read` on `ready` and `integrated` items with 2 git worktrees (`app`, `api`): matching verdict, new commit, delta verdict, missing repo, removed extra repo | JSON `attention` | Exact mismatch/missing-repo lines; cleared by delta verdict | example | inner loop | none |
| `R6.AC2` | `status.Read` on `ready` item with `round 0` after code review, `ready` item with only `round 0`, and `review` item with post-review commit | JSON `attention` | Zero commit-mismatch lines | example | inner loop | none |
| `R6.AC3` | `status.Read` on open item with 2 failing rounds, 3 failing rounds (mixed `round 0` + `review`), then clean round | JSON `attention` | Streak line only at >= 3; cleared by clean round | example | inner loop | none |
| `R6.AC4` | `status.Read` with `clocktest.Clock` on `implementation` item (commit 20 m ago vs 5 m ago, then new event), `queued` item, and `ready` item | JSON `attention` | Quiet-commit line only for started open item with commit > last event and age >= 15 m | example | inner loop | `Now` + `Zone` seams (accepted) |
| `R6.AC5` | `status.Read` on held round with quiet commit and zero working agents, then after `round.resume` | JSON `attention` | Paused line present and quiet-commit/stall suppressed while held; reversed after resume | example | inner loop | `Now` + `Herdr` seams (accepted) |
| `R6.AC6` | `status.Read` with `HerdrEnv: true`, 0 working vs 1 working, open items vs none, blocking question vs none | JSON `attention` | Blocking-question count or stalled-orchestrator line only when not held, `herdr`, 0 working, open > 0 | example | inner loop | `Herdr` seam (accepted) |
| `R7.AC1` | `status.Read` with `alpha.status.sh`, `beta.status.sh`, `quiet.status.sh` printing `ROOT`, `pwd`, custom env var, and blank lines | JSON `attention` | Lexical order, `ROOT == pwd == absDir`, env inherited, empty lines skipped | example | inner loop | none |
| `R7.AC2` | `status.Read` with checks printing invalid UTF-8 bytes, ANSI/BEL control chars, tabs, 400-char line, 25 lines | JSON `attention` | Replacement char, stripped controls, 299 chars + `…`, 20 lines + `"and 5 more line(s)"` | example | inner loop | none |
| `R7.AC3` | `status.Read` with `CheckSeconds=1` on slow check (spawning `sleep 120` recording PID) + subsequent check; flood check printing > 64 KB | Exit 0, `attention`, child PID `kill(pid,0)` | Stopped lines reported, subsequent check ran, slow child `ESRCH` | example | checkpoint | real bash subprocess + 1 s bound (accepted tradeoff) |
| `R7.AC4` | `status.Read` with check printing 1 stdout line, stderr `"no such tool"`, exit 3 | Exit 0 and `attention` | Both stdout line and exit-3 stderr summary line present | example | inner loop | none |
| `R7.AC5` | `status.Read` with check spawning `sleep 60 &`, printing 1 line, and exiting 0 | Elapsed time and `attention` | Returns promptly (< 2 s), shows stdout line, no timeout line | example | inner loop | none |
| `R7.AC6` | `status.Read` with directory `folder.status.sh` and broken symlink `link.status.sh` | JSON `attention` | Both produce `"not a file"` Attention lines | example | inner loop | none |
| `R7.AC7` | Built binary `factory status` running slow check recording child PID, sent `SIGTERM` after child PID appears | Process exit and child PID `kill(pid,0)` | Both `factory status` and child process terminate (`ESRCH`) | end-to-end | checkpoint | real OS signal + process group (accepted) |
| `R7.AC8` | `status.Read` with check writing to stderr and exiting 0 | JSON `attention` | Zero Attention lines from that check | example | inner loop | none |
| `R7.AC9` | `status.Read` with `.hidden.status.sh` and `gate.delivery.sh` in `checks/` | JSON `attention` and side-effect marker file | Neither executes; zero Attention lines | example | inner loop | none |
| `R8.AC1` | `factory view --port 0` from `<F>/bin/factory` with extra folder and symlink to `<F>` | Stdout first line and loopback TCP connect | Printed URL on `127.0.0.1:<port>`, deduplicated count `(2 factory folder(s), read again every 20 s; Ctrl-C stops it)` | example | inner loop | none |
| `R8.AC2` | `factory view` outside factory with no args, `--port eighty`, `--port 70000`, `--every 0`, `--listen 0.0.0.0` | Exit code, stderr | Exit 2 with error and usage on stderr | example | inner loop | none |
| `R8.AC3` | `factory view --port 0 --every 1` and `--every 7` | Stdout line and `GET /` HTML `data-every` | Clamped to `2` for `1`; `7` for `7` | example | inner loop | none |
| `R8.AC4` | Second `factory view --port <occupied>` while first listener holds port | Exit code and stderr | Exit 1, stderr names port, `127.0.0.1`, and `--port` | example | inner loop | none |
| `R8.AC5` | Built binary `factory view --port 0` sent `SIGTERM`, then re-binding same port | Exit code and immediate re-bind | Exit 0 and port immediately free | end-to-end | checkpoint | real OS signal + socket close (accepted) |
| `R8.AC6` | `factory view --port 0 --open` with injected `Env.OpenURL` | Recorded URL in `OpenURL` | Called once with `http://127.0.0.1:<port>/` | example | inner loop | `Env.OpenURL` seam (accepted) |
| `R8.AC7` | `web.Server` with `clocktest.Clock`, `Keep=5s`, counting `web.Reader`; 2 requests 2 s apart | Reader call count | Count == 1 | example | inner loop | `Now` + `web.Reader` seams (accepted) |
| `R8.AC8` | `web.Server` with valid factory, non-factory dir, failing `web.Reader`, and timed-out `web.Reader` (via `clocktest.Clock`) | HTTP status, `/status.json`, and `/` HTML | HTTP 200; `data` for valid, `error` + `not read` panel for failed/missing/timed-out | example | inner loop | `web.Reader` + `After` seams (accepted) |
| `R8.AC9` | `factory view --port 0` without `--open` and injected `Env.OpenURL` | Recorded call count | Zero calls to `OpenURL` | example | inner loop | `Env.OpenURL` seam (accepted) |
| `R8.AC10` | `web.Server` with `DefaultConfig()`, `clocktest.Clock`, advancing 6 s past `Keep=5s`; and with `Keep=0` (disabled) | Reader call count | Count increments on expiry and on every request when `Keep == 0` | example | inner loop | `Now` + `web.Reader` seams (accepted) |
| `R9.AC1` | Requests to `/` and `/status.json` with `Host: factory.example:<p>`, `127.0.0.1:1`, and `localhost:<p>` | HTTP status and response body | `403` with no factory data for bad hosts; `200` for `localhost:<p>` | example | inner loop | none |
| `R9.AC2` | `POST`, `PUT`, `PATCH`, `DELETE`, `OPTIONS` to `/` and `/status.json` | HTTP status | `405` on all five methods | example | inner loop | none |
| `R9.AC3` | Raw TCP `HEAD /` and `HEAD /status.json` on loopback listener | Status line, `Content-Length`, raw bytes after `\r\n\r\n` | `200`, matching `Content-Length`, exactly 0 body bytes | example | inner loop | none (platform control: raw `net.Dial`) |
| `R9.AC4` | `GET /board/STATUS.md`, `GET /../factory.env`, `GET /?anything=1` | HTTP status | `404` for first two; `200` for `/?anything=1` | example | inner loop | none |
| `R9.AC5` | `GET /` response headers and body | Headers (`Cache-Control`, `X-Content-Type-Options`, `Referrer-Policy`, `CSP`, `Server`) + SHA-256 of `<style>`/`<script>` | Exact required header values; SHA-256 digests match extracted `<style>` and `<script>` byte for byte; no Go/Python in `Server` | contract | inner loop | none |
| `R9.AC6` | `web.Page` with `<script>alert(1)</script>`, `<b>`, `<i>`, `"`, `&` in round name, question, item phase, event, attention, error | Rendered HTML | All escaped; zero `<script>alert(1)`; exactly 1 `<script` tag | property | inner loop | none |
| `R9.AC7` | Serve `/`, `/status.json`, `HEAD`, `POST`, `403`, `404` against scratch factory | File checksums across factory before vs after | Identical checksums | example | inner loop | none |
| `R10.AC1` | `GET /status.json` for 2 valid factories and 1 plain directory | Status, `Content-Type`, parsed JSON array | `200`, `application/json`, 3 entries with `["data","folder"]`, `["data","folder"]`, `["error","folder"]`, `format == 1` | example | inner loop | none |
| `R10.AC2` | `web.Page` with 2 blocking, then 0 blocking + 1 attention/error, then 0 blocking + 0 attention/error across multiple factories | `<title>`, `data-every`, `<noscript>`, `#stale` | Prefixes `(2) `, `(!) `, `""`; names joined with ` · `; refresh and `#stale` elements present | example | inner loop | none (visual layout manual) |
| `R10.AC3` | `web.Page` covering all 6 panel states, `$HOME` path, paused + `!herdr` notes, agent states, held/dirty locks, events, non-blocking `<details>` | Rendered HTML | Exact classes, lampwords, counts, `~` path, agent labels, `MM-DD HH:MM` `<time>`, `<details>` | example | inner loop | none (visual layout manual) |
| `R10.AC4` | `web.Age(asked, at)` on 10 boundary pairs (0m, 59m, 60m, 23h59m, 24h, month boundary 2d4h, future, empty, invalid) | Returned strings | Exact literals `0 min`, `59 min`, `1 h 0 min`, `23 h 59 min`, `1 d 0 h`, `2 d 4 h`, `""` | example | inner loop | none |
| `R10.AC5` | `web.Page` with items in all phases plus unknown phase and tie within same step | Rendered `<tr>` order, row classes, `<span class="step">`, Detail cell | Exact delivery-proximity order, board order preserved on ties, `?` for unknown, stripped detail | example | inner loop | none |
| `R11.AC1` | `factory status --help`, `-h`, `factory view --help`, `-h` | Exit code, stdout, stderr, folder snapshot | Exit 0, `usage: factory ...`, empty stderr, folder untouched | example | inner loop | none |
| `R11.AC2` | `factory --help`, `factory help <role>` for all 6 roles, and `factory status` from agent pane, foreign pane, and no pane | Stdout and exit codes | All 6 roles list `status` and `view` with valid examples; all 3 callers exit 0 | example | inner loop | none |

#### Gap lines

- `R2.AC1`–`R2.AC5`, `R6.AC5`, `R6.AC6`: controllability gap on Herdr daemon and `HERDR_ENV`. Proposed change: inject `herdr.Client` and `HerdrEnv` in `internal/status` `Options` (using `herdrtest.Fake` and `cli.Env.Herdr`), and preserve `Status` in `internal/herdr/herdr.go#CLI.Agents` (updating `internal/herdr/herdr_test.go#TestCommands_C3_HerdrCLI`). **Accepted.**
- `R2.AC4`, `R3.AC7`, `R5.AC5`, `R6.AC4`, `R8.AC7`, `R8.AC8`, `R8.AC10`: controllability gap on wall clock and timers. Proposed change: inject `Now func() time.Time` and `After func(time.Duration) <-chan time.Time` in `internal/status` `Options` and `internal/web` `Config`, wired from `cli.Env.Now` and `cli.Env.After` using `internal/clocktest.Clock`. **Accepted.**
- `R3.AC3`, `R3.AC4`, `R3.AC5`, `R3.AC7`, `R6.AC4`: controllability gap on machine local time zone. Proposed change: inject `Zone *time.Location` in `internal/status` `Options` and `internal/web` `Config` (defaulting to `view.MachineZone()`), wired from `cli.Env.Zone`. **Accepted.**
- `R3.AC7`, `R5.AC6`: controllability gap on host filesystem free space. Proposed change: inject `DiskFree func(dir string) (float64, error)` in `internal/status` `Options` (defaulting to `syscall.Statfs`), alongside real `statfs` testing with `FACTORY_LOW_DISK_GB`. **Accepted.**
- `R7.AC3`, `R7.AC7`, `R8.AC5`: OS process-group termination and signal handling cannot be fully observed without real subprocesses/signals. Proposed change: run `R7.AC3` with `FACTORY_CHECK_SECONDS=1` (~1 s bound) and test `R7.AC7` and `R8.AC5` against the built binary with real `SIGTERM` and positive liveness controls (checkpoint loop). **Accepted.**
- `R8.AC6`, `R8.AC9`: controllability/observability gap on launching the OS browser. Proposed change: add `OpenURL func(string) error` to `internal/cli/cli.go#Env`. **Accepted.**
- `R8.AC7`, `R8.AC8`, `R8.AC10`: controllability gap on inducing folder read errors/timeouts and counting reads across cache windows. Proposed change: accept `Read web.Reader` in `internal/web` `Config` and `ViewReader web.Reader` in `internal/cli/cli.go#Env`. **Accepted.**
- `R10.AC2`, `R10.AC3`, `R10.AC5`: visual CSS layout, responsive media queries, and live browser `fetch("/")` DOM refresh are not observed by Go HTML unit tests; left to the integration manual checklist (recorded in Failure Modes And Tradeoffs). **Accepted.**

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `internal/round` (`Open`, `ReadLog`, `Round`, `Setting`), `internal/status` (`Read`), `internal/cli/status.go`; unit and end-to-end proofs (`R1.AC1`–`R1.AC8`) |
| `R2` | `internal/herdr/herdr.go#CLI.Agents` (preserving `Status`), `internal/status` Herdr query with 10 s `After` timeout and `panes.tsv` matching (`R2.AC1`–`R2.AC5`) |
| `R3` | `internal/status` format 1 `Data` structs, `FormatJSON` (`SetEscapeHTML(false)`), `internal/round` unescaped helpers (`R3.AC1`–`R3.AC8`) |
| `R4` | `internal/status` `FormatText`, `--for` audience filter, read-only `serve.go` (`serve:` line) and `telemetry.go` lag reader, `internal/cli/status.go` (`R4.AC1`–`R4.AC8`) |
| `R5` | `internal/round` (`LockDir`, `ReadLocks`, `ReadLockHead`, `ProcessAlive`), `internal/status` (`ParseEnvLimits`, stale lock, moved-under-lock, `DiskFree`/`statfs`) (`R5.AC1`–`R5.AC7`) |
| `R6` | `internal/round` (`LastVerdict`, `FailingStreak`, `LastItemEventTime`, `PausedSince`), `internal/git/git.go#HeadCommit`, `internal/status` Attention checks (`R6.AC1`–`R6.AC6`) |
| `R7` | `internal/status` `checks.go` (`Setpgid`, byte-capped pipes, 50 ms post-exit drain, sanitizer, signal cancellation) (`R7.AC1`–`R7.AC9`) |
| `R8` | `internal/web` (`Server`, `ListenAndServe`, caching, per-folder timeout), `internal/cli/view.go` (`--port`, `--every`, `--open`, folder deduplication, signal shutdown) (`R8.AC1`–`R8.AC10`) |
| `R9` | `internal/web` (`Handler` Host/method/route checks, `HEAD` 0-body, `CSP` SHA-256, `html.EscapeString`, read-only serving) (`R9.AC1`–`R9.AC7`) |
| `R10` | `internal/web` (`Page`, `Age`, `/status.json`, 6-state panel priority, `STEPS` item sorting) (`R10.AC1`–`R10.AC5`) |
| `R11` | `internal/cli/commands.go`, `perm.go`, `help.go`, `help_test.go`, `status.go`, `view.go` (`R11.AC1`, `R11.AC2`) |
| `NFR1` | Go 1.22 stdlib only (`go.mod` no `require`), `gofmt`, `go vet`, `go list -deps`, Linux/macOS `statfs`/`flock` compatibility |
| `NFR2` | Injected `clocktest.Clock`, `herdrtest.Fake`, `DiskFree`, `OpenURL`, `web.Reader`; timing guard with `// clock-bound` |
| `NFR3` | Lock-free `round.ReadLog()`, read-only `serve.go` and `telemetry.go`, read-only `web.Server`; tree snapshot and checksum checks (`R1.AC8`, `R4.AC6`, `R4.AC8`, `R9.AC7`) |
| `NFR4` | 10 s Herdr timeout, `FACTORY_CHECK_SECONDS` + 65,536-byte cap + `SIGKILL` process group, `FACTORY_VIEW_SECONDS` per-folder timeout (`R2.AC4`, `R7.AC3`, `R7.AC5`, `R7.AC7`, `R8.AC8`) |
| `NFR5` | `127.0.0.1` bind only, strict `Host`, `GET`/`HEAD` only, closed routes, SHA-256 CSP, `html.EscapeString` (`R8.AC1`, `R9.AC1`–`R9.AC6`) |
| `C1` | Reuses `internal/board`, `internal/eventlog`, `internal/view.MachineZone`, `internal/herdr`, `internal/cli` command table and exit codes |
| `C2` | Format 1 13-key JSON contract pinned by `R3.AC1`–`R3.AC8` and `R4.AC7` |
| `C3` | Shared `internal/round` package designed for A, B, C, and D |
| `C4` | Existing `scripts/status.py`, `scripts/view.py`, `tests/status.test.sh`, `tests/view.test.sh`, templates, roles, and docs left untouched |
| `C5` | Hygiene guard and delivery preflight verify zero private paths, host names, LAN IPs, vendor names, or local factory scripts |
