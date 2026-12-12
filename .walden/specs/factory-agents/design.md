---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-12T11:39:30Z
last_modified: 2026-12-12T11:39:30Z
approved_fingerprint: sha256:0cd766d71de3d585ad8ef189fda1419fccba3d41908cd4cf05bcbc565d831f2e
source_requirements_approved_at: 2026-12-12T10:43:49Z
source_requirements_fingerprint: sha256:caf288ff2a89ff6ab80f720746e077aedf5d5ffb5eafb2702c2cb1aadbf15487
---

# Feature Design

<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-04 -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-11, for the stage-4 revision telemetry-out -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-12, for the revision agents-up-serve -->

## Architecture

This feature adds one focused internal package (`internal/agents`), extends `internal/herdr` and `internal/herdr/herdrtest` with the five pane and agent lifecycle operations (in new files `panes.go` alongside minimal interface and error updates in `herdr.go` and `fake.go`), and registers `factory agents up|add|remove|list|kinds` in `internal/cli`. It reuses `internal/spool.EmitLog` and `internal/spool.TelemetryEnabled` from `factory-lock` (item F) and `internal/round.Folder.Setting` for `factory.env`. No new fields are added to `internal/cli.Env`, and `go.mod` stays at Go 1.22 with zero `require` directives (`NFR1`, `C5`).

**Revision `telemetry-out` (stage 4, 2026-12-11).** Stage 4 removed the Python telemetry scripts and moved the telemetry exporter and daemon into `bin/factory` (`otel-core-and-exporter`, `factory-metrics-and-lifecycle`), switching `internal/agents/telemetry.go` to `<absFactory>/bin/factory telemetry daemon` and `internal/agents/telemetry_test.go` to `internal/telemetry.ParseLine` and `ExportPass`.

**Revision `agents-up-serve` (2026-12-12).** Switches live `factory agents up` from starting `bin/factory telemetry daemon` (telemetry-enabled only) to starting `bin/factory serve --detach --factory <absFactory>` unconditionally (whether telemetry is enabled or disabled):
- Files changed by item S:
  - `internal/agents/agents.go`: rename optional seam `Options.StartDaemon` to `Options.StartServe` (internal package-only seam, zero external callers) and call `launchServe(ctx, absFactory, opts)` after `List(ctx, opts)` in live `Up`.
  - `internal/agents/telemetry.go`: replace `launchTelemetryDaemon` / `osStartDaemon` with `launchServe` / `osStartServe`: remove the `if !spool.TelemetryEnabled(absFactory)` early return so live `Up` always runs `<absFactory>/bin/factory serve --detach --factory <absFactory>` (bounded by `opts.After(DaemonTimeout)` = 30 s with `Setpgid: true` and `SIGKILL` of `-pid` on timeout, preserving `HERDR_ENV=1`, printing stdout verbatim), and format startup failures as `agents: factory serve did not start (%s): bin/factory serve --detach starts it\n` while returning `nil` (exit 0).
  - `internal/agents/telemetry_test.go`: update `TestAgents_R6_AC1_DisabledTelemetryIsNoOp` (verifying `state/telemetry/` stays absent and zero `telemetry daemon` calls run while live `up` invokes `serve --detach`, including a real compiled `<factory>/bin/factory` with fake `herdr` on `PATH` and isolated `LOCK_DIR`/`XDG_STATE_HOME`/`HERDR_PANE_ID`, stopped via `serve --stop` in `t.Cleanup`), `TestAgents_R6_AC2_` (injecting `StartServe`), `TestAgents_R6_AC7_` (stub `<factory>/bin/factory` verifying `serve --detach --factory <absFactory>` + `HERDR_ENV=1` + verbatim stdout in both telemetry-enabled and telemetry-disabled modes, plus real compiled `<factory>/bin/factory` with fake `herdr` on `PATH` and isolated `HOME`/`CLAUDE_CONFIG_DIR`/`XDG_STATE_HOME`/`LOCK_DIR`/`HERDR_PANE_ID`/`NO_PROXY=127.0.0.1` proving detached `serve` holds `state/serve.lock` in both modes, exports `agent.lifecycle` to `telemetrytest.Collector` when enabled, and leaves `state/telemetry/` absent when disabled, stopped via `serve --stop` in `t.Cleanup`), `TestAgents_R6_AC8_` (zero `<factory>/bin/factory` calls across non-live-`up` commands in both telemetry modes), and `TestAgents_R6_AC9_` (missing `<factory>/bin/factory`, stderr/empty-stderr failure, and 30 s hang kill in both telemetry modes with `agents: factory serve did not start (...): bin/factory serve --detach starts it`).
  - `internal/cli/agents_test.go`: in `TestAgents_R7_AC3_FactoryFlagOverridesExeParent`, plant a stub `<other>/bin/factory` asserting `serve --detach --factory <other>` (and never touching `<default>/bin/factory`); in `TestAgents_EndToEndBinary`, place the compiled binary at `<dir>/bin/factory`, scrub `HERDR_PANE_ID`, isolate `XDG_STATE_HOME`/`LOCK_DIR` (in addition to fake `herdr` on `PATH`), assert `serve: started (pid ` on `agents up` stdout and `serve: running (pid ` on `factory status`, and stop `serve` via `bin/factory serve --stop --factory <dir>` in `t.Cleanup`.
- **No shared modified files with other Queue items:** no other item in round `wf-r9` edits `internal/agents/*` or `internal/cli/agents_test.go`. (Item S also revises `factory-serve`, `factory-close`, and `factory-status` in the same branch; shared files with F, T, O, and R are listed in `factory-serve/design.md`.)

### Package layout and reuse from `factory-lock` and `factory-worktree`

| Package | Responsibility | Consumed by |
| --- | --- | --- |
| `internal/agents` (new) | `team.tsv` parsing/rewriting (`team.go`), POSIX shell-word splitting/quoting, known CLIs (`pi`, `claude`) and skill resolution/Claude settings merging (`kinds.go`), 3-column atomic `state/panes.tsv` and pane-splitting geometry (`panes.go`), and `Up`, `Add`, `Remove`, `List`, `Kinds` plus bounded `bin/factory serve --detach` launch and `agent.lifecycle` spool emission (`agents.go`, `telemetry.go`). | `internal/cli/agents.go`. |
| `internal/herdr` (extended) | Adds `CommandError` (preserving wrapped OS/exit errors and falling back to stdout when stderr is empty) in `herdr.go`, adds `Tab`, `Rect`, `LayoutPane` and `TabCreate`, `PaneLayout`, `PaneSplit`, `AgentStart`, `PaneClose` to `Client` (`herdr.go`) and `CLI` (`panes.go`), and adds matching stateful fake methods in `internal/herdr/herdrtest/panes.go` (minimal fields in `fake.go`). Preserves G's `NotifySound` and all existing methods untouched (`C2`). | `internal/agents`. |
| `internal/spool` (reused from F) | `TelemetryEnabled` and `EmitLog` append `agent.lifecycle` spool record version 1 lines in-process with zero telemetry subprocesses (`C1`, `R6`). | `internal/agents`. |
| `internal/round` (reused) | `Folder.Setting` reads `TAB_LABEL`, `ROUND`, and `AGENT_PREFIX` from `factory.env` using the `event-log` unquoting rule with no duplicate parser. | `internal/agents`. |
| `internal/cli` (extended) | Updates `mainGroup` in `cli.go` for `--factory` before group `--help`/`-h` (identical to item G), adds `agents.go` (five subcommands, `agents: ` refusal formatting, zero `c.caller` checks), and registers them in `commands.go`, `perm.go`, `help.go`, and `help_test.go` (`R7`, `C2`). Reuses existing `Env.Herdr`, `Env.Now`, `Env.After`, `Env.Stdout`, and `Env.Stderr` with no new fields on `Env`. | `cmd/factory`. |

### Herdr lifecycle extension (`internal/herdr` and `internal/herdr/herdrtest`)

G (`factory-worktree`) merges first and adds `NotifySound` after `Notify` in `Client`. H appends its five methods at the end of `Client` (after `AgentWait`) and places the new types and `CLI` methods in a separate file `internal/herdr/panes.go` (and tests in `internal/herdr/panes_test.go`) so both branches merge cleanly (`C2`):

```go
// In internal/herdr/herdr.go (appended to Client after AgentWait):
type Client interface {
	Agents(ctx context.Context) ([]Agent, error)
	Prompt(ctx context.Context, target, text string) error
	Notify(ctx context.Context, title, body string) error
	// NotifySound added by item G (merged first).
	AgentGet(ctx context.Context, name string) (Agent, error)
	AgentWait(ctx context.Context, name string, until []string, timeout time.Duration) (Agent, error)
	TabCreate(ctx context.Context, workspace, cwd, label string, noFocus bool) (Tab, error)
	PaneLayout(ctx context.Context, paneID string) ([]LayoutPane, error)
	PaneSplit(ctx context.Context, paneID, direction, cwd string, noFocus bool) (string, error)
	AgentStart(ctx context.Context, name, kind, paneID string, timeout time.Duration, extraArgs []string) error
	PaneClose(ctx context.Context, paneID string) error
}

// CommandError carries the trimmed stderr of a failed herdr call, falling back
// to trimmed stdout when stderr is empty, while unwrapping the underlying error.
type CommandError struct {
	Subcmd string
	Output string
	Err    error
}
```

In `internal/herdr/herdr.go#CLI.run`, after checking `errorCode(stderr.Bytes())` for `ErrNotFound` and `ErrTimeout`, non-zero or launch errors return `&CommandError{Subcmd: args[0] + " " + args[1], Output: message, Err: err}` where `message` is `strings.TrimSpace(stderr.String())`, falling back to `strings.TrimSpace(stdout.String())`. `CommandError.Error()` keeps the exact `"herdr <subcmd>: <err>: <output>"` (or `"herdr <subcmd>: <err>"`) format so every existing `internal/herdr` test remains unchanged, `Unwrap()` preserves `errors.Is(err, exec.ErrNotFound)` (`R5.AC2`), and `internal/agents` extracts error detail from `ce.Output` when `errors.As(err, &ce)` with non-empty `ce.Output`, falling back to `err.Error()` otherwise (such as `ErrTimeout` or a plain error from `herdrtest.Fake`), with rune-safe 400-character truncation (`R3.AC7`, `R5.AC4`).

In `internal/herdr/panes.go`:

```go
type Tab struct {
	TabID      string
	RootPaneID string
}

type Rect struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

type LayoutPane struct {
	PaneID string `json:"pane_id"`
	Rect   Rect   `json:"rect"`
}
```

Exact CLI argv emitted by `CLI` methods:

1. `TabCreate(ctx, workspace, cwd, label, noFocus)`: `herdr tab create --workspace <workspace> --cwd <cwd> --label <label>` plus `--no-focus` when `noFocus`. Unmarshals `{"result":{"tab":{"tab_id"},"root_pane":{"pane_id"}}}`; refuses empty `tab_id` or `pane_id`.
2. `PaneLayout(ctx, paneID)`: `herdr pane layout --pane <paneID>`. Unmarshals `{"result":{"layout":{"panes":[{"pane_id","rect":{"width","height"}}]}}}`.
3. `PaneSplit(ctx, paneID, direction, cwd, noFocus)`: `herdr pane split --pane <paneID> --direction <direction> --cwd <cwd>` plus `--no-focus` when `noFocus`. Unmarshals `{"result":{"pane":{"pane_id"}}}`; refuses empty `pane_id`.
4. `AgentStart(ctx, name, kind, paneID, timeout, extraArgs)`: `herdr agent start <name> --kind <kind> --pane <paneID> --timeout <ms>` followed by `--` and `extraArgs...` when `len(extraArgs) > 0`.
5. `PaneClose(ctx, paneID)`: `herdr pane close <paneID>`.

In `internal/herdr/herdrtest`:

- `fake.go` adds optional fields to `Fake` (`DefaultRect herdr.Rect`, `AgentsErr error`, `TabCreateErr error`, `PaneSplitErr error`, `StartFunc func(name, kind, paneID string, timeout time.Duration, extraArgs []string) error`, plus internal `nextID int` and `panes map[string]*fakePane`), and copies `f.List` under `f.mu` in `Agents` (checking `f.AgentsErr` after `f.receive`).
- `panes.go` implements `TabCreate`, `PaneLayout`, `PaneSplit`, `AgentStart`, `PaneClose`, plus test helpers `Restart()`, `Lose(name)`, and `AddStranger(name, status)`:
  - Every method records a `Call` via `f.receive(ctx, Call{Method: ..., Args: ...})` so `Calls()`, `OnCall`, `Silent`, and `Err` govern all calls uniformly.
  - Default tab root pane size is `240x60` when `DefaultRect` is zero; `PaneSplit` halves `Width` on `"right"` or `Height` on `"down"` and creates a new pane in the same tab.
  - Default `AgentStart` (when `StartFunc == nil`) rejects duplicate live names or unknown panes, otherwise appends `herdr.Agent{Name: name, PaneID: paneID, Status: "idle"}` to `f.List`.
  - `PaneClose` deletes the pane and removes any live agent in `f.List` running in that pane.

### `team.tsv`, known CLIs, skills, and command builder (`internal/agents/team.go`, `kinds.go`)

```go
package agents

type Row struct {
	Name   string
	Role   string
	Kind   string
	Skills *string // nil = legacy 4-column row (behaves as "all", omitted on write)
	Args   string
	Off    bool
	Line   int // 0-based index in Team.Lines
}

type Team struct {
	Lines []string // raw file lines split on '\n' to preserve comments and blank lines
	Rows  []Row
}

type KindInfo struct {
	Label       string   `json:"label"`
	RoleOption  string   `json:"role_option"`
	FileOptions []string `json:"file_options"`
}

func ValidName(name string) bool
func KnownKinds() map[string]KindInfo
func LoadTeam(factoryDir string) (*Team, error)
func WriteTeam(factoryDir string, lines []string) error
func RowText(row Row) string
func ParseShellWords(s string) ([]string, error)
func ShellQuote(s string) string
```

Key behaviors:

1. **Factory folder and `team.tsv` (`R1.AC1`–`R1.AC3`):**
   - `validateFactory(dir)` checks `os.Stat(dir)` is an existing directory and `<absDir>/team.tsv` is an existing regular file; any failure refuses immediately naming the missing path with zero Herdr calls or disk writes.
   - `LoadTeam` splits on `\n`, trims trailing `\r` when parsing each line, strips `#off ` (5 bytes) as `Off = true`, skips other `#` lines and blank lines, ignores `#off ` lines with `< 3` TAB-separated columns, and refuses active rows with `< 3` columns naming the 1-based line number.
   - Legacy 4-column rule: if `rest := parts[3:]` is non-empty and `!strings.HasPrefix(strings.TrimLeft(rest[0], " \t"), "-")`, `skills` is `strings.TrimSpace(rest[0])` (defaulting to `"all"` when empty) and `args = strings.TrimSpace(strings.Join(rest[1:], "\t"))`; otherwise `Skills = nil` and `args = strings.TrimSpace(strings.Join(rest, "\t"))`.
   - Every parsed row (enabled and `#off `) is validated against `^[a-z][a-z0-9_-]{0,31}$` and uniqueness across all rows.
   - `RowText` emits 4 TAB-separated columns when `Skills == nil` and 5 when `Skills != nil`. `WriteTeam` writes `strings.Join(lines, "\n")` atomically via a temp file and `os.Rename` in `<factory>`.
2. **Placeholders, quoting, and known-CLI validation (`R1.AC4`–`R1.AC7`):**
   - Verifies `<factory>/roles/<role>.md` exists (`os.Stat`, non-directory).
   - Rejects raw `row.Args` matching `<[^<>\s][^<>]*>`.
   - Parses `rawTokens, err := ParseShellWords(row.Args)` using POSIX shell-word rules (single quotes, double quotes with `\"`/`\\`/`\$`/`` \` ``/`\<newline>`, backslash escaping outside quotes; unclosed quote or trailing backslash returns an error naming the agent and quoting defect, `R1.AC4`). `ShellQuote(s)` follows POSIX `shlex.quote`: returns `''` for `""`, leaves strings matching `^[A-Za-z0-9_@%+=:,./-]+$` unquoted (keeping dry-run paths such as `--skill /path` and `--settings <factory>/state/settings/<name>.json` unquoted while quoting `<pane>`), and single-quotes all other strings replacing each `'` with `'\''` (`R1.AC5`, `R2.AC5`, `R3.AC2`).
   - `fill(text)` replaces `{role_file}` -> `<absFactory>/roles/<role>.md`, `{name}` -> `row.Name`, `{factory}` -> `<absFactory>`.
   - `checkKind(row, rawTokens, fill)` runs for `pi` and `claude` only (`R1.AC6`, `R1.AC7`):
     - Walks both `--opt=value` and `--opt value` pairs.
     - For any `--opt` in `known.FileOptions`, consumes the immediately following token unconditionally (whether or not it starts with `-`) as its value (or uses the substring after `=` for `--opt=value`), refusing when no following token exists (at end of `rawTokens`) or when the substituted value does not start with `{` (after trimming leading whitespace) and is not an existing regular file (`os.Stat` + `Mode().IsRegular()`) — so `--settings --append-system-prompt-file {role_file}` is also refused as a missing settings file (`R1.AC6`).
     - Refuses any value containing `{role_file}` whose option is not `known.RoleOption` (including bare `{role_file}`).
   - Substitutes `fill(tok)` on each parsed token (preserving paths containing spaces in `--factory` as single argv elements) before skill filtering.
3. **Skill filtering (`R2.AC1`–`R2.AC7`):**
   - `wantedSkills(row)`: returns `(nil, false)` when `Skills == nil`, empty, or `"all"` (case-insensitive); returns `([]string{}, true)` for `"none"` (case-insensitive); else trims comma-separated entries dropping empty strings.
   - **`pi` (`R2.AC2`, `R2.AC3`):** starts `out` as a copy of `tokens` and appends `--no-skills` unless `--no-skills` or `-ns` is already in `out`. For each wanted skill:
     - If starting with `/` or `~`: expands `~` with `$HOME` and requires `os.Stat(path)` to succeed.
     - Else searches `$HOME/.agents/skills`, `$HOME/.pi/agent/skills`, and `<expandHome(CLAUDE_CONFIG_DIR) or $HOME/.claude>/skills` in order for `<dir>/<skill>/SKILL.md` as a regular file (`Mode().IsRegular()`), returning `<dir>/<skill>` on first match.
     - Refuses if not found, naming the skill and agent. Appends `--skill <path>` unless `<path>` is already present in the accumulated output slice `out` (preventing duplicates both when `<path>` already appears in `row.Args` and when two entries in `skills` resolve to the same path, e.g. `walden, walden` or `walden, ~/.agents/skills/walden`).
   - **`claude` (`R2.AC4`, `R2.AC5`, `R2.AC6`):**
     - Discovers installed skills under `base = expandHome(CLAUDE_CONFIG_DIR)` (or `$HOME/.claude`) in sorted order:
       1. `<base>/skills/*/SKILL.md`
       2. `<base>/skills/synced/*/*/SKILL.md`
       For each file: defaults name to parent directory basename; reads up to 2000 bytes; if leading YAML front matter `^---\r?\n([\s\S]*?)\r?\n---` contains `(?m)^name:[ \t]*["']?([^"'\r\n]+)`, uses its trimmed value (using `[ \t]*` so an empty `name:` line never crosses a newline into the next field and falls back to the parent directory basename); inserts first-wins so `skills/*` wins over `skills/synced/*/*`.
       3. `<base>/commands/*.md` (stem without `.md`, inserted first-wins so skills win over commands).
     - Refuses if any wanted skill is absent from `installed`, naming all missing skills and the agent.
     - Strips all `--settings <val>` and `--settings=<val>` from `tokens`; parses each value (inline JSON if trimmed value starts with `{`, else `os.ReadFile`) into `map[string]any` (refusing I/O error, JSON syntax error, or non-object JSON including `null`; last `--settings` wins).
     - Sets `hidden[skill] = "off"` for every installed skill not in the wanted set, overlays any map entries from `settings["skillOverrides"]` (refusing non-null non-object `skillOverrides` as invalid settings JSON) so operator overrides win, sets `settings["skillOverrides"] = hidden`.
     - Output path: `<absFactory>/state/settings/<name>.json`. When `write == true` (live `up`/`add`, never `--dry-run`), creates `state/settings/` and atomically writes `json.MarshalIndent(settings, "", "  ")` + `"\n"` (keys sorted by `encoding/json`). Appends `--settings <outPath>`.
   - **Unknown CLI (`R2.AC7`):** refuses any filtered `skills` column naming the agent and kind.
4. **Known CLIs (`R5.AC5`):**
   - `KnownKinds()` returns:
     - `"claude"`: `{Label: "Claude Code", RoleOption: "--append-system-prompt-file", FileOptions: []string{"--settings"}}`
     - `"pi"`: `{Label: "pi", RoleOption: "--append-system-prompt", FileOptions: []string{}}` (non-nil empty slice so JSON marshals `[]`).

### Panes and layout geometry (`internal/agents/panes.go`)

```go
type PaneRecord struct {
	Pane string
	Tab  string
}

func LoadPanes(factoryDir string) (map[string]PaneRecord, error)
func SavePanes(factoryDir string, panes map[string]PaneRecord) error
func SplitDirection(width, height int) string
```

1. `LoadPanes`: missing `<factory>/state/panes.tsv` returns empty map and `nil` error; lines with fewer than 3 TAB-separated columns are ignored (`C3`).
2. `SavePanes`: creates `<factory>/state/` if needed, sorts agent names for deterministic output, writes `<name>\t<pane>\t<tab>\n` (all 3 columns, `C3`) to a temp file in `state/`, and atomically renames it to `state/panes.tsv` (`NFR3`).
3. `SplitDirection(width, height)`: returns `"right"` if `float64(width) >= 2.2*float64(height) && width >= 80`, else `"down"` if `height >= 30`, else `"right"` if `width >= 80`, else `""` (`R3.AC5`).
4. `allocatePane`: groups `panes` by sorted tab ID (with sorted pane IDs inside each tab for deterministic tie-breaking). For each tab, queries `client.PaneLayout` on its panes until one succeeds (propagating binary-not-found errors immediately; ignoring layout failures for stale panes). Picks the splittable `LayoutPane` with strictly largest `Width * Height` and calls `client.PaneSplit(ctx, best.PaneID, best.Direction, absFactory, true)`. When no pane can split, calls `client.TabCreate(ctx, workspace, absFactory, label+" +", true)` (`R3.AC5`).

### Subcommand engine and `factory serve` startup (`internal/agents/agents.go`)

```go
package agents

const (
	StartAttempts = 4
	RetryDelay    = 3 * time.Second
	StartTimeout  = 180 * time.Second
	DaemonTimeout = 30 * time.Second
)

type Options struct {
	Factory string
	Stdout  io.Writer
	Stderr  io.Writer

	// Optional seams (nil defaults to production implementations).
	Now        func() time.Time
	After      func(time.Duration) <-chan time.Time
	Herdr      herdr.Client
	StartServe func(ctx context.Context, factoryDir string) (stdout, why string)
}

func Up(ctx context.Context, opts Options, dryRun bool) error
func Add(ctx context.Context, opts Options, name, like string, dryRun bool) error
func Remove(ctx context.Context, opts Options, name string, force bool) error
func List(ctx context.Context, opts Options) error
func Kinds(stdout io.Writer, asJSON bool) error
```

Execution flow:

1. **Herdr live lookup (`R5.AC2`, `R5.AC3`):**
   - `liveAgents(ctx, client)` calls `client.Agents(ctx)`. If `errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist)`, returns `herdr is not installed or not in PATH`. Any other error returns an empty map and `nil` error.
   - `ours(name, alive, panes)` matches `alive[name].PaneID == panes[name].Pane` (with `name` in `panes`). `foreign(name, alive, panes)` is `alive[name]` when present and not `ours`.
2. **`Up` (`R3.AC1`–`R3.AC8`, `R6.AC1`–`R6.AC9`):**
   - Validates factory folder and `LoadTeam`; filters enabled rows (`!row.Off`); refuses if empty.
   - Pre-validates every enabled row via `buildCommand(row, "<pane>", write=false)` before touching Herdr or disk.
   - When `HERDR_ENV == "1"`: calls `liveAgents` and `LoadPanes`; refuses if any enabled row is `foreign` (listing each `<name> in pane <pane_id>`, `AGENT_PREFIX`, and `team.tsv`).
   - If `dryRun`: prints `would create a Herdr tab '<label>' with cwd <absFactory>, then:`, each enabled row's shell-quoted `herdr agent start` command (with `  (split the largest pane)` before index > 0), and the `names:` line; writes nothing, starts no `factory serve`, returns `nil`.
   - Live `Up`: requires `HERDR_ENV == "1"`; refuses if any enabled row is `ours` (listing running names and advising `factory agents add NAME`).
   - Prunes dead stale entries from `panes` (keeping only any entry that is still `ours`), creates the initial tab via `TabCreate(ctx, os.Getenv("HERDR_WORKSPACE_ID"), absFactory, tabLabel, true)`, and for each enabled row: uses `tab.RootPaneID` for index 0 or `allocatePane` thereafter, records `panes[row.Name] = PaneRecord{Pane: pane, Tab: tabID}` and calls `SavePanes` BEFORE calling `startAgent`.
   - `startAgent`: runs `buildCommand(row, pane, write=true)` (atomically writing `state/settings/<name>.json` if needed), runs up to 4 attempts of `AgentStart` separated by `3 * time.Second` on `opts.After` (stopping early on `nil` or when `liveAgents` shows `row.Name`, failing immediately if `herdr` is missing).
     - On all 4 failures: emits `agent.lifecycle` (`action="start-failed"`, `severity="ERROR"`, `agent.name`, `agent.role`, `agent.kind`, `agent.pane`, empty `Item`) via `spool.EmitLog`, and returns `could not start <name> in <pane>: <detail[:400]>`.
     - If `startErr != nil` while live: writes `agents: <name> started but is not ready yet: read its pane (<pane>)\n` to `opts.Stderr`.
     - If `{role_file}` was absent from raw `row.Args`: calls `client.Prompt(ctx, row.Name, "Read <role_file> now: it is your role in this factory. Then wait for work.")` ignoring errors.
     - Writes `started  %-26s %-13s %s\n` to `opts.Stdout`.
     - Emits `agent.lifecycle` (`action="start"`, `severity="INFO"`, `agent.name`, `agent.role`, `agent.kind`, `agent.pane`, empty `Item`) via `spool.EmitLog`.
   - Calls `List(ctx, opts)` to print the team table on `opts.Stdout`.
   - Unconditionally (whether telemetry is enabled or disabled), runs `launchServe` (using `opts.StartServe` or default `osStartServe`):
     - `osStartServe` checks `os.Stat(program)` first (returning `why = "no bin/factory"` if absent), then executes `<absFactory>/bin/factory serve --detach --factory <absFactory>` with `Stdin = nil`, inherited process env (`HERDR_ENV=1` preserved), `SysProcAttr{Setpgid: true}`, and separate `os.Pipe()` pairs for stdout and stderr, bounded by `opts.After(30 * time.Second)` (matching `internal/closing/telemetry.go#runBoundedCommand` with stdout capture):
       - Launch error -> `errno.Error()` when `errors.As(err, &errno)`, else `err.Error()`.
       - Timeout -> `syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)`, close pipes, wait, `why = "no answer in 30 s"`.
       - Exit 0 -> returns captured stdout, `why = ""`.
       - Non-zero exit -> `why` is last non-empty stderr line, else `exit <code>`.
     - On `why == ""`: prints every line of stdout verbatim to `opts.Stdout`.
     - On `why != ""`: collapses whitespace in `why` and prints `agents: factory serve did not start (<why>): bin/factory serve --detach starts it\n` to `opts.Stderr`; `Up` still returns `nil` (exit 0).
3. **`Add` (`R4.AC1`–`R4.AC5`, `R6.AC2`, `R6.AC3`, `R6.AC5`, `R6.AC8`):**
   - Validates factory folder and `LoadTeam`; resolves `name` (and `like` when needed) via `fullName` using `AGENT_PREFIX` from `factory.env`.
   - If `name` exists in `team`: uses that row (ignoring `like`), preparing `lines[row.Line] = RowText(row)` when `row.Off`.
   - Else: requires non-empty `like`, requires resolved `like` in `team`, validates `ValidName(name)`, clones `role`, `kind`, `skills` (pointer presence and value), and `args` under `name`, trims trailing blank lines from `lines` and appends `RowText(row)` + `""`.
   - Validates `buildCommand(row, "<pane>", write=false)`. If `HERDR_ENV == "1"`: loads `liveAgents` and `LoadPanes`; refuses if `foreign` or `ours`.
   - If `dryRun`: prints `would split the largest pane of the factory and run:` and shell-quoted command; writes nothing, returns `nil`.
   - Live `Add`: requires `HERDR_ENV == "1"`, calls `allocatePane`, saves `state/panes.tsv` (3 columns), calls `startAgent`, and writes `team.tsv` via `WriteTeam` ONLY after `startAgent` succeeds. Does not call `List` or `launchServe`.
4. **`Remove` (`R4.AC1`, `R4.AC6`–`R4.AC8`, `R6.AC4`, `R6.AC8`):**
   - Validates factory folder and `LoadTeam` FIRST (so missing/malformed `team.tsv` refuses before touching Herdr, `R4.AC6`).
   - Requires `HERDR_ENV == "1"`; loads `state/panes.tsv`; resolves `name = fullName(name, panes, prefix)`.
   - Refuses if `name` not in `panes`. Calls `liveAgents`; refuses if `ours(name, alive, panes)` has `Status == "working"` and `!force`.
   - If `agent == nil && alive[name]` exists (foreign took the name): prints `agents: the name <name> now belongs to another agent (pane <other>): nothing is closed\n` to `opts.Stderr` and makes zero `PaneClose` calls (`R4.AC8`). Else calls `client.PaneClose(ctx, recorded.Pane)` ignoring errors (`R4.AC7`).
   - Captures `pane := recorded.Pane`, deletes `name` from `panes`, saves `state/panes.tsv`.
   - Prefixes any enabled row matching `name` in `team.Lines` with `"#off " + RowText(row)` and calls `WriteTeam`.
   - Prints `removed  <name> (its row in team.tsv is off; \`factory agents add <name>\` brings it back)\n` to `opts.Stdout`.
   - Emits `agent.lifecycle` (`action="remove"`, `severity="INFO"`, `agent.name`, `agent.pane` only — omitting `agent.role`, `agent.kind`, and `Item`) via `spool.EmitLog`.
5. **`List` (`R5.AC1`–`R5.AC3`, `R6.AC5`, `R6.AC8`):**
   - Validates factory folder and `LoadTeam`; loads `state/panes.tsv`; calls `liveAgents` only when `HERDR_ENV == "1"`.
   - Prints `%-26s %-13s %-9s %-8s %s\n` header and one line per `team.Rows` entry in file order (defaulting empty `agent_status` to `unknown` and empty foreign `pane_id` to `?`), plus `(not inside Herdr: states and name clashes are not checked)\n` when `HERDR_ENV != "1"`. Read-only; emits no telemetry.
6. **`Kinds` (`R5.AC5`, `R6.AC5`, `R6.AC8`):**
   - Reads `KnownKinds()` in memory (no factory folder, no `team.tsv`, no Herdr, no telemetry). Prints indented sorted-key JSON when `asJSON` is true, else a plain table in sorted key order (`claude`, `pi`).

### CLI wiring (`internal/cli`)

1. **`internal/cli/cli.go`:**
   - In `mainGroup(env, group, rest)`, when `parse(newFlagSet(), rest)` returns a non-`flag.ErrHelp` error, re-parses `rest` with a `FlagSet` defining only `--factory`; if that second parse returns `flag.ErrHelp`, treats the call as group help (prints the group usage and command list on stdout, exits 0, zero side effects, without checking whether `--factory` exists); otherwise returns the original exit-2 `wrong(...)` error. Thus `factory agents --factory /no/such/dir --help` and `-h` exit 0 (`R7.AC1`), while `factory agents --factory /no/such/dir up` and `factory agents --bogus --help` keep exiting 2 with the exact original message (`R7.AC2`). (Identical to item G's `mainGroup` update so both branches merge cleanly.)
2. **`internal/cli/agents.go`:**
   - Five `Command` definitions (`agents up`, `agents add`, `agents remove`, `agents list`, `agents kinds`), each passing `c.Factory`, `c.Env.Stdout`, `c.Env.Stderr`, `c.Env.Now`, `c.Env.After`, and `c.Env.Herdr` to `internal/agents`, and wrapping returned errors as `Refuse("agents: %v", err)` (exit 1, `agents: ` prefix, empty stdout).
   - `agents add` checks if `--like` was explicitly set to empty string via `c.Flags.Visit` and returns `Wrong("--like needs the name of an agent of team.tsv")` (exit 2).
   - None of the five commands calls `c.caller(...)`, `c.resolveActor()`, or `eventlog` (`R7.AC4`, `NFR5`).
3. **`internal/cli/commands.go`, `perm.go`, `help.go`, `help_test.go`:**
   - `commands.go`: append `agentsUpCommand, agentsAddCommand, agentsRemoveCommand, agentsListCommand, agentsKindsCommand`.
   - `perm.go`: add `"agents up": {assistant}`, `"agents add": {assistant}`, `"agents remove": {assistant}`, `"agents list": {anyone}`, `"agents kinds": {assistant}`.
   - `help.go`: add examples in `examples`:
     - `{"agents up", "factory agents up --dry-run"}`
     - `{"agents add", "factory agents add implementer3 --like implementer"}`
     - `{"agents remove", "factory agents remove implementer3"}`
     - `{"agents list", "factory agents list"}`
     - `{"agents kinds", "factory agents kinds --json"}`
   - `help_test.go`: update `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun` to expect `agents list` for all six roles and `agents up`, `agents add`, `agents remove`, `agents kinds` for `assistant` only.

### Shared files and merge order

| Shared file | Other items touching it | Merge order |
| --- | --- | --- |
| `internal/cli/cli.go` | F (`SplitDash`, `Env.Notify`), G (`Env.Desktop`, default `Env.Notify`, identical `mainGroup` `--factory` help) | F first, then G, then H (H's `mainGroup` hunk is identical to G's so both merge cleanly) |
| `internal/cli/commands.go` | K1 (`delivery merged`), F (`lock`), G (`worktree`, `notify`), I (`init`) | K1 first, then F, then G, then H, then I |
| `internal/cli/perm.go` | K1, F, G, I | K1 first, then F, then G, then H, then I |
| `internal/cli/help.go` | K1, F, G, I | K1 first, then F, then G, then H, then I |
| `internal/cli/help_test.go` | K1, F, G, I | K1 first, then F, then G, then H, then I |
| `internal/herdr/herdr.go` | G (`NotifySound` after `Notify`) | G first, then H (H appends its 5 methods after `AgentWait` and wraps failure output in `CommandError` inside `CLI.run`) |
| `internal/herdr/herdrtest/fake.go` | G (`NotifySound`) | G first, then H (H adds optional fields to `Fake` and keeps its 5 lifecycle methods in new file `herdrtest/panes.go`) |

(`internal/herdr/herdr_test.go` is **not** modified by H: H puts its new Herdr CLI tests in `internal/herdr/panes_test.go`, and H adds no new fields to `internal/cli.Env`.)

## Options Considered

1. **Dedicated `internal/agents` package (chosen) vs placing agents code inside a monolithic `internal/setup` package.**
   - *Chosen (`internal/agents`):* Matches G's separation (`internal/worktree` + `internal/notify`), keeps `herdr` and skill-discovery code isolated from `init`/product adoption (item I), and eliminates file collisions across parallel stage-3 branches.
   - *Alternative (`internal/setup`):* Mixes unrelated dependencies (`herdr`, `spool`, git templates, three-way merge) under one package and increases merge friction between G, H, and I.
2. **Splitting raw `row.Args` before substituting `{role_file}`, `{name}`, `{factory}` (chosen) vs substituting first and splitting after.**
   - *Chosen (split first, substitute per token):* Matches `shlex.split` for all normal paths, validates malformed quoting once for every CLI kind (including unknown kinds, `R1.AC4`), and keeps `--factory` paths containing spaces intact as single argv tokens instead of splitting them into broken arguments.
   - *Alternative (substitute then split):* Breaks when `--factory` contains spaces unless `{role_file}` is manually quoted in `team.tsv`.
3. **Extending `herdr.Client` directly with the 5 lifecycle methods and keeping their implementations in `panes.go` (chosen) vs introducing a separate `herdr.PaneClient` interface.**
   - *Chosen (extend `herdr.Client` + new `panes.go` files):* Only `herdr.CLI` and `*herdrtest.Fake` implement `herdr.Client` anywhere in the repository; keeping one `Client` interface avoids type-assertion plumbing through `internal/cli.Env.Herdr`, while placing implementations and tests in `panes.go`/`panes_test.go` keeps the diff on `herdr.go` and `fake.go` minimal for clean merging after G.
   - *Alternative (sub-interface with type assertion):* Adds runtime casts in `internal/agents` and risks silent panics or fallback bugs if a test passes a partial client.
4. **Testing `bin/factory serve --detach` through `Options.After` + `osStartServe` (with an optional `Options.StartServe` hook) (chosen) vs making a runner interface on `internal/cli.Env`.**
   - *Chosen (optional `Options.StartServe`, nil -> `osStartServe` using `Env.After`):* Adds no new fields to `internal/cli.Env`, lets unit tests exercise the real `Setpgid`/pipe/timeout logic against 2-line shell scripts driven by `clocktest.Clock` in milliseconds, and still permits pure in-process spy overrides in `internal/agents` tests.
   - *Alternative (new field on `cli.Env`):* Adds a new field to `cli.Env` (already modified by F and G) for no additional coverage.

## Simplicity And Elegance Review

- **Zero new fields on `internal/cli.Env`:** Reuses `Env.Herdr`, `Env.Now`, `Env.After`, `Env.Stdout`, and `Env.Stderr` directly; the only edit to `internal/cli/cli.go` is the 5-line `mainGroup` group-help fix shared identically with G.
- **Deterministic layout and file writes:** Sorting tabs and panes in `allocatePane` and agent names in `SavePanes` eliminates Go map-iteration randomness, making layout selection and `state/panes.tsv` output reproducible across runs.
- **Clean merge footprint with G:** Putting new Herdr types/methods/tests in `internal/herdr/panes.go`, `panes_test.go`, and `herdrtest/panes.go` leaves `herdr_test.go` untouched and keeps `herdr.go`/`fake.go` edits strictly disjoint from G's `NotifySound`.

## Failure Modes And Tradeoffs

- **Start failure mid-team during `up` (`R3.AC5`, `R3.AC7`, `R6.AC8`):** If agent 3 of 5 fails all 4 `herdr agent start` attempts, agents 1 and 2 are already running and recorded in `state/panes.tsv` (saved before each start, matching `scripts/agents.py` so `factory agents list` and `remove` still know their panes), `up` emits `start-failed` for agent 3, skips `list` and `launchServe`, and exits 1. The operator can fix the cause and start the remaining agents with `factory agents add`.
- **Stale entries in `state/panes.tsv` on `up` (`R3.AC4`):** Pruning dead (`!ours`) entries from `panes` at the start of live `up` prevents wasted `PaneLayout` calls on dead panes after a Herdr restart while preserving any still-live `#off ` agent (such as a running `usage` monitor).
- **Atomic writes vs concurrent editors (`NFR3`):** `SavePanes`, `WriteTeam`, and Claude settings file writes use same-directory temp file + `os.Rename` so an interrupted process never leaves a truncated file; `factory agents` acquires no `state/events.lock` (`NFR5`) because team startup/scaling is an assistant operation serialized by the operator.
- **Spool write error message prefix (`R6.AC6`):** `internal/spool.EmitLog` prints `factory telemetry: cannot write state/telemetry: <err>\n` (matching F, G, and `internal/checks`), which satisfies `R6.AC6` (one single-line warning naming `state/telemetry` with no stack trace while preserving stdout and exit code).
- **Group-level `--help` with `--factory`:** `internal/cli.mainGroup` re-parses `rest` with a `--factory`-only `FlagSet` when initial parsing fails, accepting group help only if that re-parse returns `flag.ErrHelp`. This satisfies `R7.AC1` across all six help forms (`agents --help/-h` and `agents <subcommand> --help/-h` for `up`, `add`, `remove`, `list`, `kinds`, each with `--factory <missing>` and zero side effects) while preserving exit-2 errors for non-help group calls with `--factory` (e.g. `agents --factory <missing> up`) and unknown flags before `--help` (e.g. `agents --bogus --help`).
- **Real-process `serve --detach` timeout bound (`R6.AC7`, `R6.AC9`):** `osStartServe` kills `-cmd.Process.Pid` with `SIGKILL` when `opts.After(30 * time.Second)` fires, then sets a short `50ms` read deadline on stdout/stderr pipes after `cmd.Wait()` so an unrelated process holding a pipe fd cannot hang `up`.

## Verification Plan

All Go proofs live under `internal/herdr`, `internal/agents`, and `internal/cli`, run with `go test -v -count=1`, make zero network requests, and contain zero `time.Sleep` calls (`NFR2`). To satisfy the repository-wide clock-bound check in `event-log` and `factory-commands`, every `time.Second`, `time.Minute`, or `time.Hour` literal in new or modified `*_test.go` files (including injected-clock advances such as `clk.Advance(3 * time.Second)`, `clk.Advance(30 * time.Second)`, `clk.Asked()` assertions, and `180 * time.Second` in `internal/herdr/panes_test.go`) carries a `// clock-bound` comment.

- **Herdr CLI and Fake tests (`go test ./internal/herdr/...`):**
  - `internal/herdr/panes_test.go`: fake `herdr` script on `PATH` verifies exact argv and JSON decoding for `TabCreate`, `PaneLayout`, `PaneSplit`, `AgentStart` (with and without `extraArgs`), and `PaneClose`; verifies `CommandError` captures stderr and falls back to stdout when stderr is empty; verifies missing `herdr` wraps `exec.ErrNotFound` (`R3.AC5`, `R3.AC7`, `R5.AC2`, `R5.AC4`). Existing `TestCommands_C3_HerdrCLI` and `TestStatus_R2_HerdrCLIStatus` stay green unchanged (`C2`).
  - `internal/herdr/herdrtest/panes_test.go`: verifies stateful tab/pane creation, layout rects, `right`/`down` dimension halving, `AgentStart` (`StartFunc` and default), `PaneClose`, `Restart`, `Lose`, and `AddStranger`.
- **`team.tsv`, known CLIs, skills, and pane geometry tests (`go test ./internal/agents`):**
  - `R1.AC1`–`R1.AC7`: missing/file factory dir and missing `team.tsv` (zero Herdr calls/writes); 5-column, legacy 4-column, `#off ` disabled rows, `#off ` short comments, `#` comments, blank lines preserved on rewrite; `< 3`-column active row, invalid names (uppercase, >32 chars), duplicate names across enabled and `#off `; missing `roles/<role>.md`, unfilled `<placeholder>`, malformed shell quotes; `{role_file}`/`{name}`/`{factory}` substitution (including spaces in `--factory`), empty args omitting `--`; `pi`/`claude` wrong role option and bare `{role_file}`, Claude missing `--settings` value (both trailing `--settings` and `--settings --append-system-prompt-file {role_file}`) or missing file vs inline JSON vs existing file; unknown kind (`codex`) passthrough.
  - `R2.AC1`–`R2.AC7`: `all`/empty/legacy omitted unchanged; `pi` with `none`, `herdr` (from Claude skills dir, including `~`-prefixed `CLAUDE_CONFIG_DIR`), `walden, walden-testability` (from `.agents/skills`), `.pi/agent/skills`, literal `/abs` and `~/rel`, dedup of `--no-skills`/`-ns`, pre-existing `--skill <path>` in `row.Args`, and repeated entries in `skills` (`walden, walden` and `walden, ~/.agents/skills/walden`); missing `pi` skill refused; `claude` discovery across `skills/*`, `skills/synced/*/*` with YAML front matter `name:` override (and empty `name:` falling back to directory basename), `commands/*.md` precedence, `--settings` stripping/merging (preserving `env` and operator `skillOverrides`), atomic `state/settings/<name>.json` write on live run and no write on `--dry-run`; missing Claude skill and invalid/non-object `--settings` JSON refused; unknown kind with non-`all` skills refused.
  - `R3.AC1`–`R3.AC8`: zero enabled rows, bad second row after valid first row, foreign name clash (zero tabs/panes/files); `up --dry-run` inside and outside Herdr; live `up` outside Herdr and already-running refusal advising `factory agents add NAME`; stale `state/panes.tsv` after `Restart()`; multi-agent layout choosing `right` vs `down` and overflow `<tab_label> +` tab (`TAB_LABEL` > `ROUND` > folder basename), 3-column `state/panes.tsv` written before each `AgentStart`, `team.tsv` byte-identical; `clocktest.Clock` 4-attempt retry (succeeding on attempt 3 with two 3s ticks and zero wall sleep), non-zero start while live printing readiness warning; 4-attempt failure truncating 500-char stdout-only error (and non-`CommandError` such as `ErrTimeout`) to 400 chars; fallback `Prompt` sent iff `{role_file}` omitted; `started` lines followed by `list` table.
  - `R4.AC1`–`R4.AC8`: `AGENT_PREFIX` resolution in `add` and `remove` (and unset prefix); `add` reviving enabled row, `#off ` row (ignoring `--like`), and `--like` cloning with `skills` column; all `add` refusals leaving `team.tsv` and `state/` byte-identical; `add --dry-run` inside/outside Herdr; live `add` saving `panes.tsv` before start and leaving `team.tsv` byte-identical on 4-attempt failure; `remove` pre-checks (`HERDR_ENV`, unrecorded pane, missing/malformed `team.tsv`, `working` without `--force`) sending zero `PaneClose` calls; `remove` idle and `--force` working closing pane, updating `panes.tsv` and `#off ` in `team.tsv`; foreign-taken name printing warning and sending zero `PaneClose` calls while cleaning `panes.tsv` and `team.tsv`.
  - `R5.AC1`–`R5.AC5`: `list` exact table formatting across `idle`/`working`/`not running`/`off`/`NAME TAKEN`, outside-Herdr notice, read-only; missing `herdr` binary (`exec.ErrNotFound`) refusing `list`/`up`/`add`/`remove`; non-zero `herdr agent list` treated as empty; `tab create`/`pane split` failure with stdout-only message truncated to 400 chars; `kinds` and `kinds --json` (valid JSON, sorted keys, `pi` `"file_options": []`, works with nonexistent `--factory`, zero Herdr/fs/telemetry calls).
  - `R6.AC1`–`R6.AC9`: telemetry disabled (unset, empty env override, `OTEL_SDK_DISABLED=TRUE`) touching nothing under `state/telemetry/` and running zero `telemetry daemon` calls (with live `up` starting `serve --detach`, leaving `state/telemetry/` absent); `start`, `start-failed` (`ERROR`), and `remove` (no role/kind) spool records with injected `Now`, no `item`/`factory.item.id`, zero HTTP to `telemetrytest.NewCollector(t)`, zero telemetry subprocesses (guarded by sentinel `<factory>/bin/factory` + empty `PATH` when `StartServe` is injected), validated by `internal/telemetry.ParseLine` and `internal/telemetry.ExportPass` (`Options.Sources: []telemetry.Source{}`) against `telemetrytest.NewCollector(t)`; `list`/`kinds`/`--dry-run`/refusals writing zero spool records; `state/telemetry` as regular file preserving exit status and stdout with 1 stderr line naming `state/telemetry`; `osStartServe` against shell scripts (`HERDR_ENV=1` check + `args=serve --detach --factory <absFactory>` + stdout forwarding, missing `<factory>/bin/factory`, failing with stderr and empty stderr, hanging child group killed at 30s on `clocktest.Clock`) in both telemetry-enabled and telemetry-disabled modes; no `serve` or daemon launch on `up --dry-run`/refused/failed/`add`/`remove`/`list`/`kinds` in both telemetry modes; plus contract tests running a real compiled `./cmd/factory` at `<factory>/bin/factory` (`serve --detach`) with a fake `herdr` on `PATH` and isolated `HOME`/`CLAUDE_CONFIG_DIR`/`XDG_STATE_HOME`/`LOCK_DIR`/`HERDR_PANE_ID`/`NO_PROXY=127.0.0.1` (never touching a real Herdr session or shared lock dir, per `factory-serve` C5) both with telemetry enabled (against `telemetrytest.NewCollector(t)`, stopped via `<factory>/bin/factory serve --stop` in `t.Cleanup`) and with telemetry disabled (holding `state/serve.lock` while leaving `state/telemetry/` absent, stopped via `<factory>/bin/factory serve --stop` in `t.Cleanup`).
- **CLI integration and repo gates (`go test ./internal/cli`, `tests/lint.sh`):**
  - `R7.AC1`–`R7.AC4`: all six `--help`/`-h` forms (`agents --help/-h` and `agents <subcommand> --help/-h` for `up`, `add`, `remove`, `list`, `kinds`), each also with `--factory <missing>`, plus negative checks that `agents --factory <missing> up` and `agents --bogus --help` still exit 2; all exit-2 invalid invocations (`factory agents`, unknown subcommand, unknown flags, missing `--like` value, empty `--like ""`, wrong arg counts); `--factory <other>` from another cwd; `factory --help`, `factory help <role>` for all 6 roles (`TestCommands_R11_AC4_HelpWithExamples`, `TestCommands_R11_AC5_OnlyWhatTheRoleMayRun`); running from implementer pane, foreign pane, unset `HERDR_PANE_ID`, and with `flock` held on `state/events.lock`, leaving `board/` unchanged.
  - Compiled `cmd/factory` end-to-end test in `internal/cli` exercising `agents kinds --json`, `agents up --dry-run`, `agents up`, `agents list`, `agents add`, and `agents remove` with a fake `herdr` on `PATH`.
  - `gofmt -l .`, `go vet ./...`, `go test ./...`, `tests/lint.sh`, and the `// clock-bound` / zero `time.Sleep` grep check (`NFR1`, `NFR2`, `C4`, `C5`).

### Testability Matrix

*Mode: review of the drafted design (updated for revision `agents-up-serve`). Language: Go (`go.mod` 1.22, stdlib only; no `testing/synctest`). Footprint: `internal/herdr/{herdr,panes,panes_test}.go`, `internal/herdr/herdrtest/{fake,panes,panes_test}.go`, `internal/agents/{team,kinds,panes,agents,telemetry,telemetry_test}.go`, `internal/cli/{cli,agents,agents_test,commands,perm,help,help_test,serve}.go`, `internal/round/round.go`, `internal/spool/*`, `internal/serve/{lock,lifecycle,run}.go`, `internal/telemetry/{record,export}.go`, `internal/telemetry/telemetrytest/collector.go`.*

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | Call `cli.Main` for `agents up/add/remove/list` with `--factory` missing, regular file, or dir without `team.tsv` | Exit 1, empty stdout, `agents: ` stderr naming path, 0 Herdr calls, 0 writes | Value stated by criterion | example | inner loop | none |
| `R1.AC2` | Load and rewrite `team.tsv` with 5-col rows, legacy 4-col row, `#off ` rows, `#off ` <3-col comment, `#` comments, blank lines | Parsed row fields and preserved unrelated lines in rewritten `team.tsv` | Worked example | example | inner loop | none |
| `R1.AC3` | Load `team.tsv` with 2-col active row, uppercase name, 33-char name, and duplicate name across active + `#off ` | Exit 1, `agents: ` stderr naming line number or bad/duplicate name, 0 Herdr calls | Value stated by criterion | example | inner loop | none |
| `R1.AC4` | Run `up --dry-run` with missing `roles/<role>.md`, `<provider/model>` placeholder, and unclosed double quote in `args` | Exit 1, stderr naming agent and cause, 0 Herdr calls, 0 writes | Value stated by criterion | example | inner loop | none |
| `R1.AC5` | Run `up --dry-run` on rows using `{role_file}`, `{name}`, `{factory}` (incl. spaces), quoted tokens, and empty `args` | Quoted `herdr agent start ... --timeout 180000 -- ...` (and `--` omitted when empty) | Value stated by criterion | example | inner loop | none |
| `R1.AC6` | Run `up --dry-run` for `claude` with `--append-system-prompt {role_file}`, `pi` with `--append-system-prompt-file {role_file}`, bare `{role_file}`, trailing `--settings`, `--settings --append-system-prompt-file {role_file}`, missing `--settings` file, inline JSON, and existing file | Refusals exit 1 naming agent + required option/path; inline JSON and existing file exit 0 | Value stated by criterion | example | inner loop | none |
| `R1.AC7` | Run `up --dry-run` on `codex` row with `--some-option {role_file}` | Exit 0, stdout expands `{role_file}` to `<factory>/roles/<role>.md` | Value stated by criterion | example | inner loop | none |
| `R2.AC1` | Run `up --dry-run` on `pi` and `claude` rows with omitted, empty, or `ALL` skills column | No `--no-skills`/`--skill` added for `pi`; no `state/settings/` rewrite for `claude` | Value stated by criterion | example | inner loop | none |
| `R2.AC2` | Set `HOME` and `CLAUDE_CONFIG_DIR` (incl. `~`-prefixed) in `t.TempDir()`; run `pi` rows with `none`, `herdr`, `walden, walden-testability`, `.pi/agent/skills`, `/abs`, `~/rel`, duplicate `walden, walden` and `walden, ~/.agents/skills/walden`, and pre-existing `--no-skills`/`-ns`/`--skill <path>` | Exact `--no-skills` and `--skill <resolved>` args without duplication | Worked example | example | inner loop | none |
| `R2.AC3` | Run `pi` row naming `nowhere` and missing `~/no-such` | Exit 1, stderr naming skill and agent, 0 Herdr calls, 0 files written | Value stated by criterion | example | inner loop | none |
| `R2.AC4` | Populate temp `CLAUDE_CONFIG_DIR` with `skills/*`, `skills/synced/*/*` (front matter `name:`), `commands/*.md`; run live `up` on `claude` row with own `--settings` (`env` + `skillOverrides`) | Single `--settings <factory>/state/settings/<name>.json` passed; JSON preserves `env`, operator overrides win, other installed skills `"off"` | Worked example | example | inner loop | Gap 2 (accepted) |
| `R2.AC5` | Run `up --dry-run` on filtered `claude` row | Stdout prints `--settings <factory>/state/settings/<name>.json`; `state/settings/` absent | Value stated by criterion | example | inner loop | none |
| `R2.AC6` | Run `claude` row with missing skill `nowhere`, unreadable settings file, malformed JSON, and non-object JSON (`[]`, `null`) | Exit 1 naming agent and missing skill or JSON error, 0 panes/files created | Value stated by criterion | example | inner loop | none |
| `R2.AC7` | Run `codex` row with `skills=walden`, then `skills=all` | Exit 1 naming agent and `codex`; `all` exits 0 | Value stated by criterion | example | inner loop | none |
| `R3.AC1` | Run `up` (live and `--dry-run`) with all `#off ` rows, bad row after valid row, and `AddStranger("t-spec", "working")` | Exit 1 naming cause (and `<name> in pane <id>`, `AGENT_PREFIX`, `team.tsv`), 0 tabs/panes/files | Value stated by criterion | example | inner loop | Gap 2 (accepted) |
| `R3.AC2` | Run `up --dry-run` with `HERDR_ENV=1` and without `HERDR_ENV` | Exact tab header, `(split the largest pane)`, quoted commands, `names:` line, 0 writes, exit 0 | Value stated by criterion | example | inner loop | Gap 2 (accepted) |
| `R3.AC3` | Run live `up` without `HERDR_ENV=1`, and second live `up` while team runs | Exit 1 naming `HERDR_ENV` or running agents + `factory agents add NAME`, 0 new tabs/panes | Value stated by criterion | example | inner loop | Gap 2 (accepted) |
| `R3.AC4` | Call `fake.Restart()` leaving stale `state/panes.tsv`, then run live `up` | Exit 0, all enabled agents running in new panes, `state/panes.tsv` updated | Worked example | example | inner loop | Gap 2 (accepted) |
| `R3.AC5` | Run live `up` with multi-agent team and small `DefaultRect` forcing `right`, `down`, and overflow `<label> +` tab; spy `OnCall` on `AgentStart` to read `state/panes.tsv` | Exact `TabCreate`/`PaneSplit` calls, 3-col `state/panes.tsv` present before each `AgentStart`, `team.tsv` byte-identical | Worked example | contract | inner loop | Gap 2 (accepted) |
| `R3.AC6` | Use `StartFunc` failing attempts 1–2 then succeeding on 3 with `clocktest.Clock`; test non-zero exit while live | 2 ticks of 3s (`clk.Asked()`), 0 wall sleep, pretty JSON `state/settings/`, readiness warning on stderr | Value stated by criterion | example | inner loop | Gap 1, Gap 2 (accepted) |
| `R3.AC7` | Use `StartFunc` failing all 4 attempts with 500-char error (and `CLI.AgentStart` fake script printing 500-char stdout with empty stderr) | Exit 1, stderr names agent, pane, and 400-char truncated output | Value stated by criterion | contract | inner loop | Gap 1, Gap 2 (accepted) |
| `R3.AC8` | Run live `up` with one row containing `{role_file}` and one omitting `{role_file}` | `started` lines + `list` table on stdout; `fake.Sent()` has fallback prompt only for row omitting `{role_file}` | Value stated by criterion | example | inner loop | Gap 2 (accepted) |
| `R4.AC1` | Set `AGENT_PREFIX="t-"` (and unset) in `factory.env`; run `add` and `remove` with unprefixed, prefixed, and already-known names | Exact resolved names in `team.tsv`, `state/panes.tsv`, and Herdr calls | Value stated by criterion | example | inner loop | Gap 2 (accepted) |
| `R4.AC2` | Run `add` on existing enabled row (with ignored `--like`), `#off ` row, and new name with `--like` | Existing row reused; cloned row copies `role`, `kind`, `skills` presence/value, and `args` | Value stated by criterion | example | inner loop | Gap 2 (accepted) |
| `R4.AC3` | Run `add` with missing row (no `--like`), unknown `--like`, bad name, missing cloned `--settings` file, foreign clash, and already-running agent | Exit 1 naming cause, `team.tsv` and `state/` byte-identical, 0 panes created | Value stated by criterion | example | inner loop | Gap 2 (accepted) |
| `R4.AC4` | Run `add usage --dry-run` and `add implementer3 --like implementer --dry-run` inside/outside Herdr | Exact stdout plan, `team.tsv` and `state/` untouched, exit 0 | Value stated by criterion | example | inner loop | Gap 2 (accepted) |
| `R4.AC5` | Run live `add` (outside Herdr refused; revive enabled; revive `#off `; clone `--like`; failing `StartFunc` all 4 attempts) | `panes.tsv` saved before start, no `list` table, `team.tsv` updated only on success and byte-identical on start failure | Value stated by criterion | example | inner loop | Gap 1, Gap 2 (accepted) |
| `R4.AC6` | Run `remove` outside Herdr, on unrecorded name, with missing/malformed `team.tsv`, and on `working` agent without `--force` | Exit 1 naming cause, 0 `pane close` calls, `panes.tsv` and `team.tsv` untouched | Value stated by criterion | example | inner loop | Gap 2 (accepted) |
| `R4.AC7` | Run `remove` on idle agent and `remove --force` on working agent | `pane close` called, removed from `panes.tsv`, `#off ` added in `team.tsv`, `removed  ...` stdout, exit 0 | Value stated by criterion | example | inner loop | Gap 2 (accepted) |
| `R4.AC8` | Place `t-spec` in foreign pane `p99` while `panes.tsv` records `p2`; run `remove t-spec` | Stderr warns naming `p99`, 0 `pane close` calls, removed from `panes.tsv`, `#off ` in `team.tsv`, exit 0 | Value stated by criterion | example | inner loop | Gap 2 (accepted) |
| `R5.AC1` | Run `list` inside Herdr (mix of `idle`, `working`, lost pane, foreign taken, `#off `) and outside Herdr | Exact formatted columns/states, outside-Herdr notice, 0 files written, exit 0 | Value stated by criterion | example | inner loop | Gap 2 (accepted) |
| `R5.AC2` | Set `HERDR_ENV=1` and empty `PATH` (or `AgentsErr = exec.ErrNotFound`); run `list`, `up`, `add`, `remove` | Each exits 1 with stderr naming `herdr` | Value stated by criterion | example | inner loop | Gap 2 (accepted) |
| `R5.AC3` | Set `HERDR_ENV=1` with `AgentsErr = errors.New("exit 1")` (and fake `herdr` exiting 1); run `list` | Exits 0 showing `not running` and `off` | Value stated by criterion | contract | inner loop | Gap 2 (accepted) |
| `R5.AC4` | Fail `TabCreate` and `PaneSplit` with 500-char stdout-only error via fake `herdr` script | Exit 1 naming subcommand and 400-char truncated output | Value stated by criterion | contract | inner loop | Gap 2 (accepted) |
| `R5.AC5` | Run `agents kinds` and `agents kinds --json` with `--factory /nonexistent` and `herdrtest.Fake` | Exit 0, sorted `claude` and `pi`, valid JSON with `"file_options": []` for `pi`, 0 fs/Herdr/telemetry calls | Value stated by criterion | example | inner loop | none |
| `R6.AC1` | Disable telemetry (unset, empty env override, `OTEL_SDK_DISABLED=TRUE`); plant stub `<factory>/bin/factory` logging argv (and run compiled binary on `up`); run `up`, `add`, `remove`, `list`, `kinds` | `state/telemetry/` absent/untouched; 0 `telemetry daemon` calls (`up` invokes only `serve --detach`, leaving `state/telemetry/` absent; `add`/`remove`/`list`/`kinds` invoke nothing) | Value stated by criterion | example | inner loop | Gap 3 (accepted) |
| `R6.AC2` | Enable telemetry (point at `telemetrytest.Collector`); plant failing sentinel `<factory>/bin/factory` with empty `PATH` and injected `StartServe`; run `up` (2 agents) + `add` (1 agent) with injected `Now` | 3 spool v1 `start`/`INFO` records with exact attrs, no `item`/`factory.item.id`, 0 HTTP, sentinel untouched; parsed by `internal/telemetry.ParseLine` + `ExportPass` (`Sources: []`) | Contract (`internal/telemetry`) | contract | inner loop | Gap 1, Gap 2, Gap 4 (accepted) |
| `R6.AC3` | Enable telemetry; fail `StartFunc` all 4 attempts on `add` and `up` with `clocktest.Clock` | 1 `start-failed`/`ERROR` spool record with exact attrs, no `item`/`factory.item.id`, parsed by `internal/telemetry.ParseLine`, exit 1 | Contract (`internal/telemetry`) | contract | inner loop | Gap 1, Gap 2, Gap 4 (accepted) |
| `R6.AC4` | Enable telemetry; run `remove` on recorded agent with injected `Now` | 1 `remove`/`INFO` spool record with `agent.name` and `agent.pane` only (no role/kind/item), parsed by `internal/telemetry.ParseLine` | Contract (`internal/telemetry`) | contract | inner loop | Gap 1, Gap 2, Gap 4 (accepted) |
| `R6.AC5` | Enable telemetry; run `list`, `kinds`, `up --dry-run`, `add --dry-run`, and refused `up`/`add`/`remove` | `state/telemetry/` stays absent / existing spool unchanged | Value stated by criterion | example | inner loop | Gap 2 (accepted) |
| `R6.AC6` | Enable telemetry; replace `state/telemetry` with regular file; run `add` and `remove` | Exit 0, stdout byte-identical to disabled run, 1 stderr line naming `state/telemetry` with no `Traceback`/`goroutine` | Value stated by criterion | example | inner loop | Gap 2 (accepted) |
| `R6.AC7` | Both telemetry enabled and disabled: run live `up` with stub `<factory>/bin/factory` verifying `args=serve --detach --factory <absFactory>` and `HERDR_ENV=1` and printing stdout line, plus real compiled `<factory>/bin/factory` (`serve --detach`) in both modes | Invoked with `serve --detach --factory <absFactory>` and `HERDR_ENV=1`, stdout printed verbatim after `list`, real detached `serve` holds `state/serve.lock` (exporting spool when enabled, leaving `state/telemetry/` absent when disabled; stopped via `serve --stop` in `t.Cleanup`) | Contract (`factory-serve`) | contract | inner loop | Gap 1, Gap 2, Gap 3 (accepted) |
| `R6.AC8` | Both telemetry enabled and disabled with sentinel `<factory>/bin/factory`; run `up --dry-run`, refused `up`, failed `up`, `add`, `remove`, `list`, `kinds` | Sentinel marker absent (0 `serve` or `telemetry daemon` calls) | Value stated by criterion | example | inner loop | Gap 2, Gap 3 (accepted) |
| `R6.AC9` | Both telemetry enabled and disabled: run live `up` with missing `<factory>/bin/factory`, failing script (stderr and empty stderr), and hanging child-spawning script advanced 30s on `clocktest.Clock` | Exit 0, team started, exact single-line warning (`no bin/factory`, stderr line, `exit <code>`, `no answer in 30 s`, ending `bin/factory serve --detach starts it`), child group dead | Value stated by criterion | example | inner loop | Gap 1, Gap 2, Gap 3 (accepted) |
| `R7.AC1` | Call `cli.Main` for `agents --help/-h` and `agents <subcmd> --help/-h` (for all five subcommands) — each also with `--factory <missing>` — plus negative checks on `agents --factory <missing> up` and `agents --bogus --help` | All six help forms (with and without `--factory <missing>`) exit 0 with `usage: factory agents ...` on stdout, empty stderr, 0 side effects; negative calls exit 2 | Value stated by criterion | example | inner loop | none |
| `R7.AC2` | Call `cli.Main` for `agents`, `agents bogus`, `up --dryrun`, `list --dry-run`, `remove --dry-run`, `add a --like`, `add a --like ""`, wrong arg counts | Exit 2, empty stdout, error+usage on stderr, 0 side effects | Value stated by criterion | example | inner loop | none |
| `R7.AC3` | Run `up`, `add`, `remove`, `list` with `--factory <other>` from another cwd | Reads `<other>/team.tsv`, `factory.env`, `roles/`; writes only under `<other>/state/` and `<other>/team.tsv` | Value stated by criterion | example | inner loop | Gap 2 (accepted) |
| `R7.AC4` | Check `factory --help`, `factory help <role>` for all 6 roles (`TestCommands_R11_AC4`/`AC5`); run from implementer pane, foreign pane, unset `HERDR_PANE_ID`, and while `flock` holds `state/events.lock` | Exact role listings with passing `--help` examples; all succeed with `board/` untouched | Value stated by criterion | example | inner loop | Gap 2 (accepted) |

**Gaps and smallest changes:**

- **Gap 1** (`R3.AC6`, `R3.AC7`, `R4.AC5`, `R6.AC2`, `R6.AC3`, `R6.AC4`, `R6.AC7`, `R6.AC9`): controllability gap on wall clock, 3-second start retries, and 30-second `factory serve --detach` timeout. Proposed change: inject `Now func() time.Time` and `After func(time.Duration) <-chan time.Time` in `internal/agents#Options` (wired from existing `internal/cli#Env.Now` and `Env.After`) and drive with `internal/clocktest.Clock`. State: **accepted**.
- **Gap 2** (`R2.AC4`, `R3.AC1`–`R3.AC8`, `R4.AC1`–`R4.AC8`, `R5.AC1`–`R5.AC4`, `R6.AC2`–`R6.AC9`, `R7.AC3`, `R7.AC4`): controllability and observability gap on Herdr pane and agent lifecycle operations (`tab create`, `pane layout`, `pane split`, `agent start`, `pane close`) and stdout fallback on Herdr errors. Proposed change: extend `internal/herdr#Client`/`CLI` (`herdr.go` `CommandError` + new `panes.go`) and `internal/herdr/herdrtest#Fake` (`fake.go` + new `panes.go` with stateful tabs/panes/agents, `DefaultRect`, `StartFunc`, `AgentsErr`, `TabCreateErr`, `PaneSplitErr`, `Restart`, `Lose`, `AddStranger`), inject `Herdr herdr.Client` in `internal/agents#Options` (wired from `internal/cli#Env.Herdr`), and verify exact `CLI` argv and stdout fallback against fake `herdr` scripts in `internal/herdr/panes_test.go`. State: **accepted**.
- **Gap 3** (`R6.AC1`, `R6.AC7`, `R6.AC8`, `R6.AC9`): controllability gap on `<factory>/bin/factory serve --detach --factory <absFactory>` invocation and 30-second hang cleanup. Proposed change: provide optional `StartServe func(ctx context.Context, factoryDir string) (stdout, why string)` on `internal/agents#Options` defaulting to `osStartServe` (which uses `Setpgid: true`, `os.Pipe`, and `opts.After(30*time.Second)` process-group kill, exercised directly against shell scripts, `clocktest.Clock`, and a compiled `./cmd/factory` binary in `internal/agents/telemetry_test.go`). State: **accepted**.
- **Gap 4** (`R6.AC2`, `R6.AC3`, `R6.AC4`): oracle gap for telemetry exporter compatibility on `agent.lifecycle` spool records. Proposed change: validate Go-emitted `start`, `start-failed`, and `remove` spool records with `internal/telemetry.ParseLine` and `internal/telemetry.ExportPass` (`Options.Sources: []telemetry.Source{}`) against `internal/telemetry/telemetrytest.NewCollector(t)` in `internal/agents/telemetry_test.go`. State: **accepted**.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `internal/agents/team.go` (`LoadTeam`, `WriteTeam`, `RowText`, `ValidName`, `ParseShellWords`, `ShellQuote`) and `internal/agents/kinds.go` (`checkKind`, placeholder substitution); verified by `R1.AC1`–`R1.AC7` tests. |
| `R2` | `internal/agents/kinds.go` (`wantedSkills`, `resolvePiSkill`, `discoverClaudeSkills`, `applySkills`, atomic `state/settings/<name>.json`); verified by `R2.AC1`–`R2.AC7` tests. |
| `R3` | `internal/agents/agents.go` (`Up`, `startAgent`), `internal/agents/panes.go` (`LoadPanes`, `SavePanes`, `SplitDirection`, `allocatePane`), `internal/herdr/panes.go`; verified by `R3.AC1`–`R3.AC8` tests. |
| `R4` | `internal/agents/agents.go` (`Add`, `Remove`, `fullName`), `internal/agents/team.go`, `internal/agents/panes.go`, `internal/round.Folder.Setting`; verified by `R4.AC1`–`R4.AC8` tests. |
| `R5` | `internal/agents/agents.go` (`List`, `Kinds`, `liveAgents`), `internal/agents/kinds.go` (`KnownKinds`), `internal/herdr/herdr.go` (`CommandError` stdout fallback); verified by `R5.AC1`–`R5.AC5` tests. |
| `R6` | `internal/agents/telemetry.go` (`emitLifecycle` via `internal/spool.EmitLog`, `launchServe` / `osStartServe` launching `<absFactory>/bin/factory serve --detach --factory <absFactory>` unconditionally bounded by `opts.After(30s)` with `Setpgid`), `internal/spool.TelemetryEnabled`; verified by `R6.AC1`–`R6.AC9` and `internal/telemetry` / compiled-binary contract tests. |
| `R7` | `internal/cli/{cli,agents,commands,perm,help,help_test}.go` (uniform `--help` including `--factory` before group `--help`/`-h`, exit 2 wrong calls, `--factory`, role help visibility without `HERDR_PANE_ID` rejection); verified by `R7.AC1`–`R7.AC4` tests. |
| `NFR1` | Stdlib-only Go 1.22 (`go.mod` zero `require`), no GNU-only CLI flags; verified by `gofmt -l .`, `go vet ./...`, and `go test ./...`. |
| `NFR2` | Injected `Now`, `After` (`clocktest.Clock`), `herdrtest.Fake`, optional `StartServe`, `telemetrytest.NewCollector(t)`, zero `time.Sleep` calls, and `// clock-bound` on every `time.Second`/`time.Minute`/`time.Hour` literal in new or modified `*_test.go` files. |
| `NFR3` | All `team.tsv`, role-file, placeholder, CLI-option, skill, and foreign-name checks run before creating tabs, panes, or files; atomic temp-file + rename for `state/panes.tsv`, `state/settings/<name>.json`, and `team.tsv`; `add` writes `team.tsv` only after start succeeds. |
| `NFR4` | `spool.TelemetryEnabled` short-circuits spool writes when disabled; `spool.EmitLog` writes in-process with zero network calls and isolates write errors; `osStartServe` isolates missing/failing/hanging `<factory>/bin/factory serve --detach` without altering `up` exit 0 or stdout. |
| `NFR5` | `internal/agents` and `internal/cli/agents.go` never open `state/events.lock`, `internal/eventlog`, or `board/`. |
