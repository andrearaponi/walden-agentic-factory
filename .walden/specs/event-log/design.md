---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-12T11:37:52Z
last_modified: 2026-12-12T11:37:52Z
approved_fingerprint: sha256:9f339c64b0bf845bafca5597fb8a8720587a373b4d6ee2a5cc3871cbe9001062
source_requirements_approved_at: 2026-12-12T10:50:48Z
source_requirements_fingerprint: sha256:102c00c553deef77003a0368885445c9481ade1ea98ea0b162529e87181eb94d
---

# Feature Design

<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-09, for the stage-2 revision readers-out -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-10, for revision delivery-merged -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-10, for revision done-integration -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-12, for revision final-verify-step -->

## Architecture

One Go module at the root of the repository, `github.com/andrearaponi/walden-agentic-factory`, with `go 1.22` and no `require` (`C1`, `C2`). Four packages and one command:

| Path | What it holds | Imports |
| --- | --- | --- |
| `skill.go` (package `skill`, at the root, as `C1` allows) | `//go:embed SKILL.md` and `Version() string`, the `metadata.version` of its front matter | standard library |
| `internal/board` | `Event`, the table of types, `Prepare`, `Check`, `Apply`, `Fold`, `State` and the phase rule. Pure: no file, no clock, no environment | `encoding/json`, `errors`, `fmt`, `regexp`, `sort`, `strconv`, `strings`, `unicode/utf8` |
| `internal/eventlog` | the files: `Read`, `Verify`, `Append`, the lock, the repair of a cut line, the `ROUND` of `factory.env` | `internal/board`, `os`, `syscall`, `time`, ... |
| `internal/cli` | the rule of every command (R10), the table of commands, `log verify` and `version` | `internal/eventlog`, `skill`, `flag`, ... |
| `cmd/factory` | `main`: calls `cli.Main` with the real arguments, streams, executable path and clock, and exits with what it returns | `internal/cli` |

The version is embedded from `SKILL.md`, so it is the version of the tree the binary is built from, also with `go build -buildvcs=false`, which `install.sh` uses (item E). A release changes `SKILL.md` and no Go file. `go:embed` cannot reach a parent folder, so the file that embeds it is at the root: a package `skill` of one file.

### The event in Go

```go
// internal/board
type Event struct {
	Seq   int64           `json:"seq"`
	At    string          `json:"at"`
	Actor string          `json:"actor"`
	Type  string          `json:"type"`
	Item  *string         `json:"item"`
	Ref   *int64          `json:"ref"`
	Data  json.RawMessage `json:"data"`
	Text  string          `json:"text"`
}
```

`encoding/json` writes the fields of a struct in their order, so every line has the eight keys of `R1.AC2` in order, with `null` for a missing item or ref. `Data` is written as `json.Marshal` of a `map[string]any` decoded with `UseNumber`: its keys are sorted, so a line is a function of its values.

A line is decoded strictly, because `encoding/json` alone is lax: it matches keys without regard to case, keeps the last of two equal keys, and turns an invalid byte into U+FFFD. So `board.DecodeLine` first requires `utf8.Valid` on the raw bytes, then reads the top-level object with `json.Decoder.Token` and requires the eight keys of R1 exactly, in their case, each once and in their order (`R1.AC2`, `R9.AC2`). Only then does it decode each value into its field, and it checks the JSON kind of each value first, since `encoding/json` decodes `null` into a string or a map with no error: `actor`, `type`, `at` and `text` must be strings, `item` a string or `null`, `ref` an integer or `null`, and `data` must open with `{` (`R1.AC6`). `seq` and `ref` are integers of at least 1, and `at` matches `^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}Z$`. Inside `data`, the same token walk refuses a key that appears twice.

### The table of types

`internal/board/types.go` holds one entry per type of R4, and it is the only place that lists them:

```go
type itemRule int // itemNone, itemOptional, itemRequired, itemNew
type field struct {
	name     string
	kind     kind // str, uint, int, boolean, commitMap, hash, tree, enum, agent, worktrees, findings, strings, counts
	values   []string // for enum
	optional bool
	bySystem bool // set by Prepare: finding ids, counts, question number
}
type typeRule struct {
	item   itemRule
	fields []field
	caller bool // false for log.opened and log.repaired
}
var types = map[string]typeRule{ ... }
```

The step words are one more table in the same file, `steps`: for each step, the phase it gives (R8), whether it is a review step (`round0`, `review`, `delta`) and whether it is a round step (`integration`, `test`, `verify`). The 11 phase words are constants. `item.added` takes `itemNew`: the item must not exist yet. The item rule of the step events, `review.round` and the `finding.*` types is `itemRequiredOrRound`: an item, or no item when the event belongs to a round step (`R4.AC10`).

### Prepare, Check, Apply, Fold

Four functions of `internal/board`, and no other path changes a `State`:

- `Prepare(s *State, in Event) (Event, error)` turns what a caller asks for into the event that will be written. It refuses a caller type that is not in the table or whose `caller` is false (`R4.AC1`, `R4.AC9`), a `Seq` other than 0 or an `At` other than `""`, and any field marked `bySystem` (`R4.AC8`). It then sets those fields from the state: each finding's `id`, `<round>.<n>` with `n` after the findings of the same scope and round (`R6.AC1`); `counts` (`R6.AC2`); the question `number` (`R6.AC3`). `seq` and `at` are set by `eventlog`, which owns the clock.
- `Check(s *State, e Event) error` decides whether a complete event can follow the state: the actor (`R4.AC7`), the item rule (`R4.AC5`, `R5.AC1`, `R5.AC2`), the fields and their values (`R4.AC2` to `R4.AC4`), the sizes and UTF-8 (`R4.AC6`, `R4.AC7`), the `bySystem` values equal to what `Prepare` would give, then the rules of R5 against the state, among them the rules of review steps and `integration`: `step.done` of a review step (`round0`, `review`, `delta`) is refused and names `review.round`, while `step.done` of `integration`, `test` or `verify` is accepted when open (`R5.AC13`), a `review.round` needs an open review step or `integration` in its scope (`R5.AC14`, checked via `acceptsReviewRound`) and a round 0 exactly when that step is `round0` (`R5.AC15`), after `round.closed` only `note`, `signal`, `agent.stopped`, `lock.run`, `lock.incident` and `log.repaired` pass (`R5.AC16`), so that an append to a closed round can still remove a cut line (`R3.AC3`), a `log.opened` stands at `seq` 1 and nowhere else (`R5.AC17`), and a `delivery.merged` requires at least one item in `s.Items` whose phase is `integrated` (`R5.AC18`). `Prepare` refuses the types and fields that only the binary writes (`R4.AC8`, `R4.AC9`); `Check` accepts them, so the events that the binary wrote pass when the log is read again. An `approval` of `design` or `tasks` needs a `ref` to a round 0 of its item whose `on` is its phase (`R5.AC9`, `R5.AC12`). `seq` must be `s.LastSeq + 1` and `at` not earlier than `s.LastAt` (`R9.AC2`).
- `Apply(s *State, e Event) error` calls `Check`, and changes the state only when it passes, so a refused event leaves the state as it was.
- `Fold(events []Event) (*State, error)` starts from an empty state and calls `Apply` for each event in turn. The first refusal ends it, with an error that names the `seq` and the check (`R7.AC10`).

Every error is a `*board.Error{Seq int64; Field string; Msg string}`, whose text names the field (`data.step`, `data.findings[2].severity`) or the `seq`. `eventlog` adds the line number.

### The state

```go
type State struct {
	Format    int
	Round     string // from log.opened
	Version   string
	LastSeq   int64
	LastAt    string
	Status    string // open, held, closed
	Items     []*Item // in the order of item.added
	RoundSteps map[string]*Track // "integration", "test" and "verify": the scopes with no item
	Questions []*Question
	Decisions []Decision
	items     map[string]*Item
}
type Track struct { // what a scope has: an item, or a round step
	Step      *Step     // the open step, or nil
	LastDone  *Done     // closed by step.done, or by review.round for a review step or integration
	Rounds    []Round
	Findings  []*Finding
	lastRound int       // round of the last review.round, -1 before any: decides the phase of fixes
}
type Item struct {
	ID, Title, Kind, Feature, Source, Scope string
	Worktrees []Worktree
	Phase     string
	Track
	Approvals []Approval
	Merges    []Merge   // requested and done, in log order
	Dropped   bool
}
```

`Step` has `Step`, `On`, `Holder`, `Seq`, `At` and `Status` (`working`, `blocked`, `paused`). `Finding` has `ID`, `Round`, `Severity`, `Owner`, `Place`, `Title`, `Detail`, `State` (`open`, `closed`, `left`), `ClosedBy` (a `seq`) and `Reason`. A `Question` has its number, item, audience, blocking, the other fields of `question.asked`, `Asked`, and once answered `Answer`, `By`, `Carrier`, `Answered`, `Changed`. A `Decision` has `At`, `By`, `Question` (0 for a `decision`) and `Text`. The exported fields have JSON tags: items C and D read the state through these types.

`Apply` finds the `Track` of an event's scope: the item's, or `RoundSteps[step]` (`integration` for a `review.round` or a `finding.*` with no item). A `review.round` closes the open review step or `integration` step of its scope and records it as `LastDone`, with the reviewer as actor and the round's commits, while a `step.done` of `integration` updates `LastDone` and clears `Step` while keeping earlier `Rounds` and `Findings` intact (`R7.AC4`, `R7.AC11`). The phase is set in `Apply` from the tables, for items only: `item.assigned` and `step.*` take the phase of their step, with `fixes` giving `spec` when `lastRound` is 0 and `implementation` otherwise; `merge.requested` gives `ready`, `merge.done` `integrated`, `item.dropped` `dropped`; `delivery.merged` sets `delivered` on every item whose phase is `integrated` (R8).

### The files and the append

`eventlog.Log` is a value with the factory folder and its seams:

```go
type Log struct {
	Dir     string
	Round   string           // ROUND of factory.env; read by Open
	Version string           // skill.Version()
	Now     func() time.Time // the clock (NFR4)
	fs      fileSystem       // os by default; a test wraps it to record writes and syncs
	hooks   hooks            // test seam: beforeLock, afterLock; nil in production
}
func Open(dir string, now func() time.Time, version string) (*Log, error)
func (l *Log) Read() (events []board.Event, cut int, err error)
func (l *Log) Append(in board.Event, followUp func(board.Event, *board.State) error) (board.Event, error)
func Verify(dir string) Report
```

`Read` reads the whole file without a lock. The bytes after the last newline are the cut line: `Read` returns their count and decodes only the lines before them (`R3.AC1`). A line that does not decode, or a `Fold` that fails, is an error that names the line, says to run `factory log verify`, and gives the remedy: the assistant corrects each named line, or replaces it with a `note` by `assistant` that keeps its `seq` and takes the `at` of the line before it, and never removes a line; line 1 is corrected into a `log.opened`, never replaced (`R2.AC8`).

`Append`, in this order:

1. Check that `board/` and `state/` exist, or refuse and name the missing one (`R2.AC7`).
2. Open `state/events.lock` through the file-system seam (created 0644 when absent) and take `flock(LOCK_EX)` on it, retried on `EINTR` as Go's own `cmd/go/internal/lockedfile` does (`R2.AC1`).
3. Read the log as `Read` does and `Fold` it. A failure refuses the append; nothing was written.
4. Make the events to write, all with `at` from one reading of the clock, in UTC with milliseconds, raised to `LastAt` when the clock is earlier (`R1.AC4`, `R1.AC5`): `log.opened` when the log has no line, also when it holds only a cut line (`R1.AC7`); `log.repaired` with `removed_bytes` when there is a cut line (`R3.AC3`); then `Prepare` of the caller's event. Each gets `LastSeq + 1` and goes through `Apply`. A refusal of the caller's event returns here: the file is untouched, the cut line included (`R2.AC4`, `R1.AC8`).
5. Open the log with `O_WRONLY|O_APPEND|O_CREATE` (0644). When there is a cut line, truncate the file to the length of its complete lines and sync (`R3.AC2`). Write the new lines in one `Write`, then `Sync` (`R2.AC2`, `NFR2`). When the file was created, sync the folder `board/` too.
6. Call the follow-up, when given, with the caller's event as written and the state after it, while the lock is held (`R2.AC5`). Its error is returned, and the event stays (`R2.AC6`).
7. Close the lock file through the file-system seam, which releases the lock. Nothing closes it earlier: the lock is held from step 3 to after the `Sync` of step 5 and the follow-up of step 6 (`R2.AC1`).

The lock file and the log are two files: a reader opens the log without the lock, and a writer never replaces the log, so the inode a reader holds is the one writers append to.

`ROUND` of `factory.env`: `Open` reads the file and takes the last line that starts with `ROUND=` after any spaces or tabs. The value is the text between the pair of double or single quotes that follows `=`, or, without quotes, the text up to the first space or `#`; a comment after the closing quote is ignored. It does not expand variables. No file, no line or an empty value gives the name of the factory folder, matching `factory status` (`R1.AC9`).

**Revision `readers-out` (stage 2, 2026-12-09).** Stage 2 removes `scripts/status.py` and replaces it with `bin/factory status` (`factory-status`, item A), which reads phases directly from `board.State` via `internal/round`. `internal/board/phase_test.go` (`TestEventLog_R8_AC3_`) no longer opens `../../scripts/status.py` to compare against `PHASES`; it asserts directly that the set of phases produced by `board.Apply` across the full walk of `R8.AC1` is exactly the eleven words named by `R8.AC3`. No runtime code in `internal/board`, `internal/eventlog`, or `internal/cli` changes for this revision.

**Revision `delivery-merged` (2026-12-10).** Adds `case "delivery.merged":` to `internal/board/check.go#checkType`, checking a pure helper `hasIntegrated(s)` over `s.Items`: when no item has `Phase == phaseIntegrated`, `checkType` returns `refuse("type", "no item has phase %s", phaseIntegrated)` (`R5.AC18`). No fields of `delivery.merged` (`R4`), no `State` fields (`R7`), and no phase transition rules (`R8.AC2`) change, and log format 1 (`C6`) holds unchanged. Because `eventlog.Append` and `eventlog.Verify` both call `board.Apply`, the check runs under `state/events.lock` at append time and during `factory log verify`.

**Revision `done-integration` (2026-12-10).** Separates the two rules previously overloaded on `stepRule.review` for `integration`:

- `internal/board/types.go#steps`: remove `review: true` from `{name: "integration", round: true}`, so `stepRule.review` marks exclusively the three item review steps (`round0`, `review`, `delta`) that close only with `review.round`. `board.ReviewStep` (`internal/board/lists.go`) continues to return `stepNamed(name).review`, so `internal/board/check.go#checkType` `case "step.done", "step.blocked", "step.paused":` now skips the review-step refusal for `integration` and checks only that `integration` is the open step (`R5.AC13`), while `round0`, `review` and `delta` stay refused naming `review.round`.
- `internal/board/check.go#checkType`: in `case "review.round":`, replace `!stepNamed(t.Step.Step).review` with `!acceptsReviewRound(t.Step.Step)`, where pure helper `acceptsReviewRound(step string) bool` returns `stepNamed(step).review || step == reviewScope` (`reviewScope = "integration"` in `internal/board/values.go`). A `review.round` with no item stays accepted while `integration` is open and refused otherwise (including when `test` is open or after `integration` was closed by `step.done`, `R5.AC14`), keeping the existing refusal field `"item"` and message `"%s has no open review step"`. The round-0 guard `(number(data, "round") == 0) != (t.Step.Step == "round0")` stays unchanged and continues to refuse round 0 on `integration` (`R5.AC15`).
- `internal/board/apply.go`: unchanged. `step.done` on `integration` already calls `t.close(e, data)`, updating `RoundSteps["integration"].LastDone` and clearing `Step` while keeping `Rounds` and `Findings` intact (`R7.AC11`). Format 1 (`C6`), event types (`R4`), and item phases (`R8`) stay unchanged.

**Revision `final-verify-step` (2026-12-12).** Adds `verify` as the third round step alongside `integration` and `test`:

- `internal/board/types.go#steps`: append `{name: "verify", round: true}` (with `review: false`, empty `phase`) after `{name: "test", round: true}` and update the `itemRequiredOrRound` comment. Because `stepNames()`, `stepNamed()`, `board.RoundStep()`, `board.ReviewStep()`, and `board.RoundStepNames()` all read `steps`, adding this single entry automatically admits `"verify"` in the `step` enum of `item.assigned`, `step.done`, `step.blocked`, and `step.paused`, enforces no-item scope via `checkScope`/`checkShape` (`R4.AC10`), and exposes `"verify"` to `internal/cli` and `internal/view` with `board.RoundStep("verify") == true` and `board.ReviewStep("verify") == false`.
- `internal/board/state.go`: comment-only update on `State.RoundSteps` to name `integration`, `test` and `verify`.
- `internal/board/check.go`: unchanged. `checkType` already accepts `step.done` for any open step where `stepNamed(step).review == false` (`R5.AC13`), and `acceptsReviewRound(step)` already checks `stepNamed(step).review || step == reviewScope` (`reviewScope = "integration"`), so `review.round` with no item stays bound strictly to `integration` and is refused while only `verify` is open (`R5.AC14`).
- `internal/board/apply.go`: unchanged. `apply` allocates `s.RoundSteps[step] = &Track{}` dynamically on `item.assigned` with no item and updates only `s.track(e.Item, step)`, so `RoundSteps["verify"]` tracks its open step and `LastDone` completely independently of `RoundSteps["integration"]` and `RoundSteps["test"]` (`R7.AC11`). Format 1 (`C6`), event types (`R4`), and item phases (`R8`) stay unchanged.

### Verify

`Verify(dir)` reads the log once, with no lock and no write (`R9.AC5`). It decodes every line and checks it against the state of the valid lines before it: before line `n` it sets `LastSeq` of that state to `n - 1`, so the rule of `Check` on `seq` becomes "`seq` equals the line number", and one wrong `seq` is reported once instead of shifting every line after it. `at` must not go back, and `Check` must pass. A line that fails is reported with its number and the error, and left out of the state, so later lines are checked against the rest (`R9.AC2`). A factory folder without `board/` is a refusal, not an empty log. A cut line is reported with its bytes (`R9.AC3`). When a line was reported, the output ends with the remedy line (`R9.AC6`). `Report{Events int; LastSeq int64; Problems []Problem; Cut int}`.

### The command line

`internal/cli` holds the rule of R10 once, for every command of the binary:

```go
type Env struct {
	Args           []string
	Stdout, Stderr io.Writer
	Stdin          io.Reader
	Exe            string           // the path of the executable, for the default factory folder
	Now            func() time.Time
}
func Main(env Env) int

type Command struct {
	Path  []string                     // {"log", "verify"}
	Usage string                       // the line after "usage: factory "
	Help  string
	Flags func(*flag.FlagSet)
	Args  [2]int                       // the least and the most positional arguments
	Run   func(c *Context) error
}
var commands []Command                 // commands.go: B and D add their rows here
func Refuse(format string, a ...any) error // exit 1
```

`Main` finds the longest path of words in `commands`; a word that names no command is a wrong call. It parses the rest with a `flag.FlagSet` in `ContinueOnError` mode with its output discarded. Go's `flag` stops at the first argument that is not a flag, and the commands of `factory-commands` put the item first and the flags after it (`factory done A --step design --commit 66fed9d`). So `Main` parses in a loop: `Parse`, then, while arguments are left, takes the first one as a positional argument and parses the rest again, until the arguments end or one is `--`, after which every argument is positional. Flags stand before, between and after positional arguments, and `factory done A --help` is a call for help. Every command gets `--factory`. `flag.ErrHelp`, for `-h`, `-help` and `--help`, prints the usage on standard output and returns 0 (`R10.AC1`). Any other parse error, an unknown word, or a number of arguments outside `Args` prints the problem and the usage line on standard error and returns 2 (`R10.AC2`). An error made by `Refuse`, or any error of `Run`, prints on standard error and returns 1 (`R10.AC3`). `factory` alone and `factory log` alone are wrong calls. A group such as `log` answers `--help` with the list of its commands.

The factory folder is `--factory` when given. Otherwise it is the parent of the folder of `Env.Exe`. `main` sets `Exe` to the absolute form of `os.Args[0]` when that holds a `/`, and to `os.Executable()` otherwise. This way a `bin/factory` that is a symbolic link still names the round it was called from (`R10.AC5`).

`factory version` prints `factory <skill.Version()>` (`R10.AC4`). `factory log verify` prints `log: <n> events, last seq <seq>` or `log: no events` on standard output and returns 0, or prints its problems on standard error and returns 1 (R9).

## Options Considered

- **The state as a fold of the whole log at every append (chosen) or a snapshot of the state on disk.** A snapshot saves reading the log, which the design of the round puts at about 0.5 MB per round, read in milliseconds. A snapshot is a second copy that can disagree with the log, and it breaks `NFR1`: the state would come from a file and not from the events. Rejected.
- **A data struct per type with `DisallowUnknownFields` (rejected) or one table of rules over `map[string]any` (chosen).** Thirty Go structs would give typed access to B, C and D, but each check would be written twice, once as a struct and once as a rule for what `encoding/json` lets through: a missing field decodes as a zero value, and an integer field accepts `1.0`. The table is one place that R4 maps to line by line, and `verify` uses it too. The state, not the event, gives B, C and D typed fields.
- **`seq` from the line count (chosen) or a counter file.** A counter file is one more write that can disagree with the log after a crash. The last `seq` comes from reading the log, which the append does anyway.
- **The lock on the log itself (rejected) or on `state/events.lock` (chosen).** The design of the round names `state/events.lock`. A separate file also lets a later stage truncate the log in a repair without moving the lock, and it lets readers open the log without meeting the lock.
- **The version from `-ldflags -X` at build time (rejected) or embedded from `SKILL.md` (chosen).** `-ldflags` needs every build to pass it, `go test` included, and adds the version to `install.sh`. Embedding needs one Go file at the root of the repository.
- **Checking for an `integrated` item on `delivery.merged` inside `internal/board/check.go#checkType` (chosen) or only in `internal/cli` (rejected).** The rule depends solely on the event and `State.Items`, so placing it in `board.Check` enforces it atomically under `state/events.lock` and lets `factory log verify` catch invalid `delivery.merged` lines too. Keeping `delivery.merged` without a `repo` field preserves format 1 (`C6`) and existing views (`board-views`).
- **Setting `review: false` on `integration` in `internal/board/types.go#steps` with `acceptsReviewRound` (`stepNamed(step).review || step == reviewScope`) in `internal/board/check.go#checkType` (chosen) or adding a third boolean field (`acceptsReview`) to `stepRule` (rejected).** Only `integration` accepts both `step.done` and `review.round`, and `checkType` already uses `reviewScope` (`"integration"`) three times in `case "review.round":`. Keeping `stepRule` at two booleans (`review`, `round`) keeps `board.ReviewStep` aligned with the single definition of *a review step* (`round0`, `review`, `delta`), adds no new exported helper, and needs no runtime code edit in `internal/cli`.
- **Adding `{name: "verify", round: true}` as a third entry in `internal/board/types.go#steps` (chosen) vs reusing `integration` with a sub-field or a `data.on` discriminator (rejected).** In round `wf-r8`, the integration review held `integration` while the final verify ran, so reusing `integration` cannot represent both concurrently in `State.RoundSteps`. A single lowercase round-step entry `verify` gives the final verify an independent `Track`, matches `integration` and `test` cleanly, and requires zero schema or `check.go`/`apply.go` changes.

## Simplicity And Elegance Review

- One path changes the state, `Apply`. The append, the fold and `verify` all go through it, so a check cannot hold at the write and not at the read.
- `board` reads no file, no clock and no environment. A test of the state needs only a list of events.
- The seams are four: the clock and the factory folder, which the requirements name, and in `eventlog` a file system and two hooks around the lock. The file system and the hooks are unexported, for the tests of the package only.
- No goroutine, no channel, no background process: an append is one call that ends.
- The table of types and the table of steps are data. Adding a type in a later stage adds a row and its check in R5.

## Failure Modes And Tradeoffs

- **A crash in the middle of the write** leaves a cut line. Readers skip it, the next append removes it and says so (R3). A crash after the write and before the sync can lose the line, and the caller got no success, so it can append again.
- **A crash after the sync and before the follow-up ends** leaves the event without its views: item C writes the views again at the next append. The caller sees the error of the follow-up, not a success.
- **A full disk** fails the `Write`, or leaves a part of a line. The append returns the error; the part is a cut line.
- **A log edited by hand** makes every append refuse, and names the line, `factory log verify` and the remedy (`R2.AC8`). The binary repairs only a cut line, never a line in the middle: what to do with a bad line is a decision for a person. The remedy keeps every `seq`: a line replaced by a `note` loses its event, and the lines after it that depended on it are named by the next verify in turn.
- **`fsync` on macOS** syncs to the drive's cache, not through it (`F_FULLFSYNC` would). A power cut can lose the last events on macOS. Accepted: the factory runs on the operator's machine, and a lost event can be appended again.
- **The clock going back** stamps the previous `at` (`R1.AC5`), so for a while several events have the same time. Accepted, so that no write is refused for a clock the caller does not control.
- **A reader during a repair** can read the log while it is being truncated, and see the cut line one more time. It skips it either way.
- **`flock` over NFS** is not reliable. The factory folder is local, as the lock folder of the resources is today.
- **A reviewer that never submits its round** keeps its review step open: there is no `step.done` for it (`R5.AC13`). The orchestrator assigns the step again or to another agent, which replaces the open step.
- **The phase of `fixes`** depends on the last review round. A `fixes` of the spec after a code review would show `implementation`. No such step exists in the process of the round: a specification sent back after code review goes through a revision, with steps `requirements`, `design` or `tasks`.
- **`os.Executable` on Linux** resolves symbolic links. That is why `main` prefers `os.Args[0]` when it holds a path.
- **A multi-repository delivery recorded twice in a row.** Because `delivery.merged` moves every `integrated` item to `delivered` (`R8.AC2`), an immediate second `delivery.merged` finds zero `integrated` items and is refused (`R5.AC18`). In a multi-repository round where all items integrate together, the assistant records `delivery.merged` once the delivery merges (carrying extra pull-request links in `text`); staged deliveries where later items reach `integrated` still pass `R5.AC18`.
- **Closing an `integration` assignment with `step.done` instead of `review.round`.** Because `internal/board` checks events without knowing agent roles, `step.done` of `integration` is accepted for any actor while `integration` is open (`R5.AC13`). If a reviewer assigned an integration review closes it with `step.done` by mistake, `integration` closes with no `review.round` and a later `review.round` is refused (`R5.AC14`) until `integration` is assigned again. Accepted: `integration` carries both reviews and non-review work (integration checks), and the orchestrator re-assigns `integration` if a review round is still needed.
- **No `review.round` on `verify`.** `verify` is closed only with `step.done` (`R5.AC13`, `R5.AC14`): a `review.round` with no item always targets `integration`. Accepted: the final verify runs proofs and checks rather than producing review findings; findings on the release tree belong to `integration`.

## Verification Plan

Every criterion is proven by a Go test in the package that holds the behaviour, run with `go test -count=1 -v -run '^TestEventLog_R<n>_AC<m>_' ./<package>`. Each test is named after its criterion (`TestEventLog_R2_AC3_ConcurrentProcesses`), so the line `--- PASS: TestEventLog_R<n>_AC<m>_` is the proof's marker and cannot come from another test. The expected values are written into the tests by hand: event lines, phase words, ids, counts and messages. No test computes an expected value with `board` or `eventlog`.

- `internal/board`: one test file per requirement R4 to R8, built on small event lists written in the test. `board_imports_test.go` parses the package's files with `go/parser` and fails on an import outside the list of Architecture (`NFR1`).
- `internal/eventlog`: the file tests run in `t.TempDir()` with a fixed clock. The test of `R2.AC3` starts its own test binary 8 times as child processes (`os.Args[0] -test.run=^TestHelperAppend$` with an environment variable naming the folder), each appending 25 events, then reads the log. The test of `R2.AC1` holds the `flock` on its own file descriptor, starts the append in a goroutine, waits for the `beforeLock` hook, and checks that `afterLock` has not run and the log has not grown, waiting a bounded 200 ms; it then releases the lock and waits for the append to end. The test of `R2.AC2` wraps the file system and checks the order of the calls before `Append` returned: the one `Write` of the log, its `Sync`, then the close of `state/events.lock`, so a lock released before the sync fails it (review finding 0.26).
- `internal/cli`: in-process tests of `Main` with buffers for the streams. The tests of `R10.AC1` and `R10.AC2` add to `commands`, for the test only, a command `probe` with one positional argument and one flag `--f`: `probe A --f v` runs with `f=v` and the argument `A`, `probe A --help` prints the usage and returns 0, `probe A B` returns 2. A's own commands take no positional argument, and that is how the rule that B and D extend is proven here (review finding 0.24). One more test builds the binary with `go build -o <tmp>/bin/factory ./cmd/factory` and runs it from another folder (`R10.AC5`, `R10.AC4`). The version test reads `SKILL.md` with its own small parser in the test, not `skill.Version()`. A second test of `R5.AC16` appends with `eventlog.Append` to a log that ends with `round.closed` and 30 cut bytes, and runs `log verify` on it: the repair of a closed round's log is seen where `board` cannot see it.
- The end-to-end proof of the feature is that built binary: a log written by `Append` in a temporary factory folder, then `factory log verify` on it, valid, edited and cut.

### Testability Matrix

Review of the drafted design. Go 1.22 (the `go` line of `C2`; the machine has 1.26), standard `testing` only: no `testing/synctest` before 1.25, so the clock is a function passed in. Footprint for revision `final-verify-step`: `internal/board/types.go` (`steps`, `stepNames`, `stepNamed`), `internal/board/lists.go` (`ReviewStep`, `RoundStep`, `RoundStepNames`), `internal/board/state.go` (`State.RoundSteps` comment), `internal/board/check.go` (`checkType`, `acceptsReviewRound`, read-only), `internal/board/apply.go` (`apply`, `Track.close`, read-only), `internal/board/types_test.go`, `internal/board/check_test.go`, and `internal/board/state_test.go`; every modified symbol is already exercised by existing `internal/board` tests, so no separate characterization proof is needed.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | 3 `Append` calls in a temp folder | the log file read back | worked example: 3+1 lines, each a JSON object | example | inner loop | none |
| `R1.AC2` | appends; a line edited with 9 or 7 keys | keys of each line in order; `Verify` report | stated value: the 8 names | example | inner loop | none |
| `R1.AC3` | 50 appends | `seq` of the lines | stated: 1..51 with `log.opened` | example | inner loop | none |
| `R1.AC4` | `Append` with `Log.Now` fixed in UTC+01:00 | `at` of the returned event and the line | worked example written by hand | example | inner loop | clock: closed by `Log.Now` |
| `R1.AC5` | `Log.Now` that goes back 1 min | `at` of the two lines | invariant: equal | example | inner loop | clock: closed by `Log.Now` |
| `R1.AC6` | append with no item, ref, data, text | the line | stated value | example | inner loop | none |
| `R1.AC7` | first append, `factory.env` with `ROUND="wf-test"` | lines 1 and 2 | stated; version from the test's own read of `SKILL.md` | example | inner loop | none |
| `R1.AC8` | appends accepted and refused | bytes before and after | invariant: prefix | property over a list of mixed appends | inner loop | none |
| `R1.AC9` | `Open` in a folder `r7` with six `factory.env` variants | `Log.Round`; `log.opened` of a first append | stated: `wf-x`, `wf-x`, `wf-y`, `$HOME`, `r7`, `r7` | example | inner loop | none |
| `R2.AC1` | test holds `flock`, append in a goroutine | `beforeLock`/`afterLock` hooks; log size | invariant: no write while held | example | inner loop | blocking inside `flock` is invisible: closed by the two hooks |
| `R2.AC2` | one append | wrapped file system: one `Write` of the log, its `Sync`, then the close of the lock file, before return | stated order | example | inner loop | sync invisible: closed by the file-system seam |
| `R2.AC3` | 8 child processes × 25 appends | the log; `Verify` | stated: seq 1..201, 0 problems | example | inner loop | concurrency: child processes of the test binary |
| `R2.AC4` | `step.done` without `step` | error text; bytes of the log | stated: names `data.step`; equal bytes | example | inner loop | none |
| `R2.AC5` | follow-up that tries `flock(LOCK_NB)` | the follow-up's result and arguments | stated: `EWOULDBLOCK`; event and state include it | example | inner loop | none |
| `R2.AC6` | follow-up returns an error | `Append` error; last line | stated | example | inner loop | none |
| `R2.AC7` | folder without `state/` | error; files of the folder | stated: names `state/`; no file | example | inner loop | none |
| `R2.AC8` | line 2 replaced by `{"seq": 2}`; then replaced by the remedy's `note` | error; bytes; then verify and append | stated: line 2, verify, the assistant, the `note`, line 1 becomes a `log.opened`; then exit 0 and accepted | example | inner loop | none |
| `R3.AC1` | 4 lines + 30 bytes | `Read` then `Fold`, compared with the 4 lines alone | differential: the same log without the cut | example | inner loop | none |
| `R3.AC2` | append on that log | the file | stated: no line holds the cut bytes | example | inner loop | none |
| `R3.AC3` | the same append | lines 5 and 6 | stated: `log.repaired` 30, then the event | example | inner loop | none |
| `R4.AC1` | `Prepare` with type `item.renamed` | returned `*board.Error`; log bytes for AC9 | stated: the field named | example | inner loop | none |
| `R4.AC2` | `Prepare` with `item.assigned` without `to` | returned `*board.Error`; log bytes for AC9 | stated: the field named | example | inner loop | none |
| `R4.AC3` | `Prepare` with `step.done` with `data.summary` | returned `*board.Error`; log bytes for AC9 | stated: the field named | example | inner loop | none |
| `R4.AC4` | `Prepare` with bad `step`, severity, `commits` | returned `*board.Error`; log bytes for AC9 | stated: the field named | example | inner loop | none |
| `R4.AC5` | `Prepare` with `decision` with item; `question.answered` with item; `step.done` without | returned `*board.Error`; log bytes for AC9 | stated: the field named | example | inner loop | none |
| `R4.AC6` | `Prepare` with note text of 65,536 and 65,537 bytes | returned `*board.Error`; log bytes for AC9 | stated: the field named | example | inner loop | none |
| `R4.AC7` | `Prepare` with text with 0xFF; actor `wf5 spec` | returned `*board.Error`; log bytes for AC9 | stated: the field named | example | inner loop | none |
| `R4.AC8` | `Prepare` with `question.asked` with `data.number` | returned `*board.Error`; log bytes for AC9 | stated: the field named | example | inner loop | none |
| `R4.AC9` | `Prepare` with caller `log.repaired`, `log.opened` | returned `*board.Error`; log bytes for AC9 | stated: the field named | example | inner loop | none |
| `R4.AC10` | `item.assigned`, `step.done`, `step.blocked`, `step.paused` of `test` and `verify` with item `A`, of `design`/`implementation` without item, and of `test` and `verify` without item (`internal/board/types.go#steps`, `internal/board/lists.go#RoundStepNames`) | returned `*board.Error` or `nil`; `RoundStep`/`RoundStepNames` | stated: item+round-step and no-item+item-step refused on `item`; no-item+`test`/`verify` accepted; `RoundStepNames()` = `["integration", "test", "verify"]` | example | inner loop | none |
| `R5.AC1` | `Fold` of hand-written events, then `Apply` of `step.done` of unknown item `Z` | error or nil | stated | example | inner loop | none |
| `R5.AC2` | `Fold` of hand-written events, then `Apply` of second `item.added` of `A` | error or nil | stated | example | inner loop | none |
| `R5.AC3` | `Fold` of hand-written events, then `Apply` of `ref` 9 and 5 in a log of 5 | error or nil | stated | example | inner loop | none |
| `R5.AC4` | `Fold` of hand-written events, then `Apply` of `item.dropped` with `ref` to a note, to a decision | error or nil | stated | example | inner loop | none |
| `R5.AC5` | `Fold` of hand-written events, then `Apply` of `step.done` of `tasks`, of `design`, twice | error or nil | stated | example | inner loop | none |
| `R5.AC6` | `Fold` of hand-written events, then `Apply` of `item.assigned` and `note` after `item.dropped` | error or nil | stated | example | inner loop | none |
| `R5.AC7` | `Fold` of hand-written events, then `Apply` of close `0.9`; close `0.1` twice | error or nil | stated | example | inner loop | none |
| `R5.AC8` | `Fold` of hand-written events, then `Apply` of answer 4 of 3; answer 2 twice | error or nil | stated | example | inner loop | none |
| `R5.AC9` | `Fold` of hand-written events, then `Apply` of `approval` with `ref` to B's round, to A's round 1 | error or nil | stated | example | inner loop | none |
| `R5.AC10` | `Fold` of hand-written events, then `Apply` of `merge.done` before and after `merge.requested` | error or nil | stated | example | inner loop | none |
| `R5.AC11` | `Fold` of hand-written events, then `Apply` of two `round.hold`; a lone `round.resume` | error or nil | stated | example | inner loop | none |
| `R5.AC12` | `approval` of `design` without `ref`; of `requirements` without | error or nil | stated | example | inner loop | none |
| `R5.AC13` | `step.done` of `round0`, `review` and `delta` after assignment on `A`; `step.done` of `integration`, `test` and `verify` with no item after assignment, then a second `step.done` of each (`internal/board/types.go#steps`, `internal/board/check.go#checkType`) | returned `*board.Error` or `nil`; `State.RoundSteps[<step>].Step` | stated: `round0`/`review`/`delta` refused on `data.step` naming `review.round`; first `integration`/`test`/`verify` accepted (`Step == nil`); second refused on `data.step` | example | inner loop | none |
| `R5.AC14` | `review.round` on `A` with no open step, `implementation`, `review`, `delta`; with no item and no open `integration`, `test`, `verify`, `integration` closed by `step.done`, and open `integration` (`internal/board/check.go#checkType`, `acceptsReviewRound`) | returned `*board.Error` or `nil` | stated: refused on `item` unless open step is `round0`/`review`/`delta` or `integration` (including when `verify` is open or after `step.done` of `integration`); accepted on `review`, `delta` and open `integration` | example | inner loop | none |
| `R5.AC15` | round 1 and 0 with `round0` open; round 0 with `review` open; round 0 and 1 with `integration` open (`internal/board/check.go#checkType`) | returned `*board.Error` or `nil` | stated: round 0 refused on `data.round` for `review` and `integration`; round 1 accepted for `integration` | example | inner loop | none |
| `R5.AC16` | `item.assigned`, `question.asked`, `signal`, `agent.stopped`, `log.repaired` by `factory` after `round.closed`; and, in `internal/cli`, `eventlog.Append` of a `note` to a log that ends with `round.closed` and 30 cut bytes, then `Main` with `log verify` | error or nil; the last two lines of the log; exit code of `log verify` | stated: `log.repaired` 30, then the note; exit 0 | example | inner loop | none |
| `R5.AC17` | `Fold` of a log starting with a `note`; with a second `log.opened` at `seq` 4 | error | stated: `seq` 1; `seq` 4 | example | inner loop | none |
| `R5.AC18` | `Apply` of `delivery.merged` on an empty log, with items in `review`/`ready` only, with an `integrated` item, immediately again after `delivered`, and again after a second item reaches `integrated` (`internal/board/check.go#checkType`) | returned `*board.Error` or `nil` | stated: refused on field `type` naming `integrated` when 0 items are `integrated`; accepted whenever at least 1 item is `integrated` | example | inner loop | none |
| `R6.AC1` | `Prepare` after rounds 0 of A (5, then 2 findings) and of B | the prepared event | stated: written by hand | example | inner loop | none |
| `R6.AC2` | `Prepare` after a round with major, minor, minor, nit | the prepared event | stated: written by hand | example | inner loop | none |
| `R6.AC3` | `Prepare` after three `question.asked` | the prepared event | stated: written by hand | example | inner loop | none |
| `R7.AC1` | 20 appends with a follow-up | follow-up state vs `Fold` of the log read back | differential: two paths, one function | example | inner loop | none |
| `R7.AC2` | `Fold` of items added `B` then `A` | fields of `State` | stated values | example | inner loop | none |
| `R7.AC3` | `Fold` of assign `design`, `step.blocked`, `step.done` | fields of `State` | stated values | example | inner loop | none |
| `R7.AC4` | `Fold` of `step.done` with a commit map | fields of `State` | stated values | example | inner loop | none |
| `R7.AC5` | `Fold` of round 0, `finding.closed`, round 0 with `closes` | fields of `State` | stated values | example | inner loop | none |
| `R7.AC6` | `Fold` of `question.asked`, `question.answered` by operator | fields of `State` | stated values | example | inner loop | none |
| `R7.AC7` | `Fold` of a `decision`, an answered question | fields of `State` | stated values | example | inner loop | none |
| `R7.AC8` | `Fold` of `approval`, `merge.requested` | fields of `State` | stated values | example | inner loop | none |
| `R7.AC9` | `Fold` of `round.hold`, `round.resume`, `round.closed` | fields of `State` | stated values | example | inner loop | none |
| `R7.AC10` | `Fold` with a bad third event | error | stated: `seq` 3 | example | inner loop | none |
| `R7.AC11` | `Fold` of item-less `integration` (round 1 + finding `1.1`, then `step.done` with commits), `test`, and concurrent `item.assigned` of `integration` (to `wf-reviewer`) and `verify` (to `wf-implementer`) followed by `step.done` of `verify` with commits (`internal/board/apply.go#apply`, `Track.close`) | `State.RoundSteps` | stated: `verify.Step == nil`, `verify.LastDone` records `verify`, `wf-implementer` and commits; `integration.Step` stays open and intact; `integration` earlier rounds/findings and `test` stay intact | example | inner loop | none |
| `R8.AC1` | one item walked through every row | `Phase` after each event | the table of R8, copied into the test | example | inner loop | none |
| `R8.AC2` | `delivery.merged` with A integrated, B in review | phases | stated | example | inner loop | none |
| `R8.AC3` | the phases met by the R8.AC1 walk test | the sorted set of phases produced by `board.Apply` | stated: exact 11 words of `R8.AC3` | example | inner loop | none |
| `R9.AC1` | `Main` with `log verify` on a log of 12 valid events | stdout, stderr, exit code | stated lines and codes | example | inner loop | none |
| `R9.AC2` | `Main` with `log verify` on line 3 `seq` 5 + line 7 bad step; on lines with `"SEQ"`, a duplicate key, swapped keys, raw 0xFF, `"data": null`, `"text": null` | stderr lines, exit code | stated: exactly 2, then exactly 6 problem lines | example | inner loop | none |
| `R9.AC3` | `Main` with `log verify` on a valid log + 30 cut bytes | stdout, stderr, exit code | stated lines and codes | example | inner loop | none |
| `R9.AC4` | `Main` with `log verify` on no `board/events.jsonl` | stdout, stderr, exit code | stated lines and codes | example | inner loop | none |
| `R9.AC5` | `log verify` on valid, invalid, cut logs | bytes and mtimes of every file | invariant: unchanged | example | inner loop | none |
| `R9.AC6` | `Main` with `log verify` on a log with one bad line, and on a cut log | last line of stderr | stated: names the assistant, the `note` that keeps the `seq`, that line 1 becomes a `log.opened`, and `factory log verify`; absent when only cut | example | inner loop | none |
| `R10.AC1` | `Main` with `--help`, `-h` on four commands, and `probe A --help` | stdout, stderr, exit code; folder unchanged | stated | example | inner loop | none |
| `R10.AC2` | `Main` with `nope`, `--dryrun`, `extra`, no argument, and `probe A B`; `probe A --f v` runs | stdout, stderr, exit code; the values `probe` received; folder unchanged | stated | example | inner loop | none |
| `R10.AC3` | `Main` with `log verify` on an invalid log | stdout, stderr, exit code; folder unchanged | stated | example | inner loop | none |
| `R10.AC4` | `factory version`, built binary | stdout | reference: `metadata.version` read by the test | example | inner loop | none |
| `R10.AC5` | binary built into `<tmp>/bin`, run from another folder, with and without `--factory` | stdout of `log verify` | stated counts of two different logs | end-to-end: only a built executable has a real path | inner loop (a `go build` of a few seconds) | none |

- `R1.AC4`, `R1.AC5`: the clock is a source the proof cannot drive. Change: `Log.Now func() time.Time`, set by `Open` and by `cli.Env.Now` (Architecture, "The files and the append"). Accepted.
- `R2.AC1`: that an append waits inside `flock` cannot be seen from outside without timing. Change: unexported `hooks{beforeLock, afterLock func()}` in `eventlog.Log`, nil in production; the proof waits for `beforeLock`, checks that `afterLock` has not run within a bounded 200 ms, then releases. Accepted. The bounded wait is the only timing in the tests, and it can only make a broken lock pass by chance if the append is slower than 200 ms, never fail a correct one.
- `R2.AC2`: a sync leaves no trace in the file, and neither does the moment the lock is released. Change: an unexported `fileSystem` interface in `eventlog` (open, stat, truncate, write, sync, close), the `os` one by default, through which both the log and `state/events.lock` are opened and closed; the proof wraps it and records the calls. Accepted.
- `R2.AC3`: concurrency between processes needs processes. Platform control: the test binary starts itself as a child process. No design change.
- `R9.AC6` (review finding 0.22 of the requirements): the check of the requirement does not look for the clause on line 1 of the remedy, so a message without it would pass. The proof also asserts that the last line says that line 1 becomes a `log.opened`; `R2.AC8` shares the message, so its proof asserts the same words. No design change.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `board.Event` and its encoding; `eventlog.Append` steps 4 and 5; tests of `internal/eventlog` |
| `R2` | `eventlog.Append`, the lock on `state/events.lock`, the file-system seam, the follow-up; tests with hooks and child processes |
| `R3` | `eventlog.Read` skips the cut line; `Append` step 5 truncates it and writes `log.repaired`; tests on a log with 30 cut bytes |
| `R4` | the table of types and steps in `internal/board/types.go` (including round step `verify`), `Prepare` and `Check`; one test per criterion |
| `R5` | `Check` against the `State` (`internal/board/check.go#checkType`, including `acceptsReviewRound` for `R5.AC13`–`R5.AC15` with `internal/board/types.go#steps` covering `verify`, and `hasIntegrated` for `R5.AC18`); tests that fold hand-written events |
| `R6` | `Prepare`; tests with hand-written ids, counts and numbers |
| `R7` | `State`, `Apply`, `Fold` (including `R7.AC11` round-step `verify` independent of `integration` and `test`); the differential test of `R7.AC1` |
| `R8` | the table `steps` and `Apply`; the walk test (`internal/board/phase_test.go`) verifying the exact 11 phase words without reading removed `scripts/status.py` |
| `R9` | `eventlog.Verify` and the command `log verify` |
| `R10` | `internal/cli.Main`, the table of commands, `skill.Version`, the built binary |
| `NFR1` | `board` imports no file, clock or environment package: the import test; `Fold` is the only path to a `State` |
| `NFR2` | one `Write` and a `Sync` before the return: the file-system seam test (`R2.AC2`) and the repair tests (R3) |
| `NFR3` | `flock` on `state/events.lock`: the child-process test (`R2.AC3`) and the hook test (`R2.AC1`) |
| `NFR4` | `Log.Now` and `cli.Env.Now`; the only bounded wait is 200 ms in `R2.AC1` |
| `NFR5` | `board.Error` names the field or the `seq`; `eventlog` adds the line and `factory log verify` |
| `C1` | the layout of Architecture |
| `C2` | `go.mod`: `go 1.22`, no `require` |
| `C3` | `syscall.Flock`, built on Linux and macOS (the CI jobs of item E) |
| `C4` | `gofmt -l .`, `go vet ./...`, `go test ./...` before each commit; no binary in the tree |
| `C5` | no file of `scripts/` or of the Markdown templates changes |
| `C6` | `log.opened` carries `format` 1 |
| `C7` | the texts of the change follow the two writing skills |

### Shared files

- `go.mod`, `cmd/factory/`, `internal/`: item E (`go-build` in stage 1) builds `./cmd/factory` in `install.sh` and runs `go vet ./...` and `go test ./...` in `.github/workflows/tests.yml`; it does not create these files.
- `internal/cli/commands.go`, the table of commands: stage-1 items B and D and stage-2 items A (`factory-status`), B (`factory-metrics`), C (`factory-checks`), and D (`factory-close`) add their rows.
- `SKILL.md` is read by `skill.go` and changed by item E (`readers-out`, updating docs) and item R (`release-0-5-0`, bumping version). No conflict: `event-log` changes no line of it, and the test of `R10.AC4` reads the version from the file.
- **Stage-2 revision `readers-out` (item E) merge order:** E depends on M (`one-marker`, merged at `7886754`) and merges **after A (`factory-status`), B (`factory-metrics`), C (`factory-checks`), and D (`factory-close`) are integrated**. In this revision E edits `internal/board/phase_test.go` (not touched by A–D or M) and `tests/init.test.sh` (used by task 6, repointed from removed scripts to `bin/factory status`/`metrics`/`preflight`, not touched by A–D).
- **Revision `delivery-merged` (K1) merge order:** `.walden/specs/event-log/{requirements,design,tasks}.md`, `internal/board/check.go`, and `internal/board/check_test.go` are shared with K2 (`done-integration`, which revises `event-log` next). **K1 merges first** (Queue order); K2 merges `delivery-merged` into its own worktree before revising `event-log`. `internal/cli/commands.go` is also shared with K1's `factory-commands` revision and stage-3 items F (`factory-lock`), G (`factory-worktree`), H (`factory-agents`), and I (`factory-setup`); **K1 merges first**.
- **Revision `done-integration` (K2) merge order:** `.walden/specs/event-log/{requirements,design,tasks}.md`, `internal/board/check.go`, and `internal/board/check_test.go` are shared with K1 (`delivery-merged`), and K2 also edits `internal/board/types.go`, `internal/board/state_test.go`, and (comment only) `internal/board/lists.go`. **K1 merges first** (Queue order); K2 merged `delivery-merged` @ `b832a4f` into its `done-integration` branch at `2469cc9`. No other Queue item (`K3`, `F`, `G`, `H`, `I`, `E`, `R`) edits `internal/board/{types,lists,check,check_test,state_test}.go`.
- **Revision `final-verify-step` (round `wf-r9`, item F) shared files and merge order:** edits `.walden/specs/event-log/{requirements,design,tasks}.md`, `internal/board/types.go`, `internal/board/state.go` (comment only), and `internal/board/{types,check,state}_test.go`. No other Queue item (`W`, `O`, `S`, `T`, `R`) touches `internal/board/` or `event-log`. Across the whole item F, `internal/cli/wait_test.go` is shared with **W** (`factory-wait`): **W merges first**, and F's implementation starts after W is integrated (`PLAN.md`, Queue row 3).
