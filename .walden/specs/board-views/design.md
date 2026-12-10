---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-10T02:20:39Z
last_modified: 2026-12-10T02:20:39Z
approved_fingerprint: sha256:6bf8c158b051aa4a25727175a918b5bc23875e8564e11285b1a774ad92a8ef0e
source_requirements_approved_at: 2026-12-10T01:18:03Z
source_requirements_fingerprint: sha256:5095da5c7d458131ffc945892a8a44dd493440b9cd2577c94478afdc40dc889d
---

# Feature Design

<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-09, for the stage-2 revision readers-out -->

## Architecture

One new package, `internal/view`, in the module of `event-log` (`C3`). It imports `internal/board` and `internal/eventlog` of `event-log` and the standard library only. It changes no file of `internal/board`, `internal/eventlog`, `internal/cli`, `scripts/`, `assets/` or `references/` (`C1`, `C4`).

**Revision `readers-out` (stage 2, 2026-12-09).** Stage 2 removes `scripts/status.py`, `scripts/metrics.py`, `scripts/approve.sh` (and `scripts/view.py`, `scripts/preflight-delivery.sh`, `scripts/validate-ci-walden.sh`, `scripts/close.py`), replacing them with commands of `bin/factory` (`factory-status`, `factory-metrics`, `factory-checks`, `factory-close`) that read `board/events.jsonl` directly:
- No production code in `internal/view` changes; all rendered views and carried-text marks keep their exact stage-1 bytes (`R11.AC1`).
- `R11.AC2` (`status.py`, replaced by `internal/status` tests `TestStatus_R1_AC1_FoldFromLog`–`TestStatus_R3_AC8_PausedSinceNull` in `factory-status`), `R11.AC3` (`metrics.py`, replaced by `internal/metrics` tests `TestMetrics_R1_AC1_`–`TestMetrics_R4_AC2_` and `internal/cli` tests `TestMetrics_R1_AC7_`, `TestMetrics_R4_AC3_`–`TestMetrics_R4_AC7_`, `TestMetrics_EndToEnd_Binary` in `factory-metrics`), and `R11.AC4` (`approve.sh`, replaced by `internal/checks` / `internal/cli` `factory-checks` `R1`–`R2`) are retired.
- `internal/view/scripts_test.go` drops the `R11.AC2`, `R11.AC3`, and `R11.AC4` tests and updates `TestBoardViews_R10_AC3_` to check the remaining 0.3.1 Markdown readers (`scripts/wait.py`, `scripts/telemetry_board.py`, `scripts/telemetry_emit.py`, `scripts/telemetry_session.py`, i.e., `R11.AC5`–`R11.AC7`).
- `internal/view/text_test.go` (`TestBoardViews_R10_AC4_`) drops its `status.py --json` check and verifies the five-cell row directly on the generated Markdown table and through `read_findings` of `scripts/telemetry_board.py`.
- **Commit-history guard (`board-views` C4/C1):** edits to `internal/view/scripts_test.go` and `internal/view/text_test.go` must be committed in their own commit touching only `internal/view/` (and `.walden/`), separate from other files changed by item E.

| File | What it holds |
| --- | --- |
| `walk.go` | `walk(events []board.Event) (*journal, error)`: the events, each with the facts of the state at that event, and the final state |
| `text.go` | the carried text of R10: `quote`, `inline`, `cell` and the marks |
| `status.go` | `board/STATUS.md` (R2) |
| `boards.go` | the board of an item (R3) and the board of a round step (R4), which share their sections |
| `closing.go` | `ClosingLine(e board.Event) string` (R5) and the log summaries of R2's table and R3.AC7 |
| `signals.go` | the Signals block of `RETRO.md` (R7) |
| `render.go` | `Render(events []board.Event, zone *time.Location) (*Set, error)`: every view and the Signals lines, as bytes, from the log alone |
| `write.go` | `Views`, its follow-up, the files of R1 and R8, and `Text` (R9) |
| `zone.go` | `MachineZone() *time.Location` |

### What other packages call

```go
type Views struct {
	Dir    string         // the factory folder
	Zone   *time.Location // the zone of the machine; a test sets another
	Stderr io.Writer      // where R8.AC3 says which file was kept
}
func New(dir string, stderr io.Writer) *Views                    // Zone: MachineZone()
func (v *Views) FollowUp(e board.Event, s *board.State) error   // the follow-up of eventlog.Log.Append
func (v *Views) Text(item, roundStep string) (string, error)    // R9: one of the two is empty
func ClosingLine(e board.Event) string                           // R5; "" for an event that is not a closing event
func Render(events []board.Event, zone *time.Location) (*Set, error)
type Set struct {
	Files   []File   // STATUS.md, the item boards in the order of item.added, the round-step boards
	Signals []string // the lines of the Signals block, markers excluded
}
type File struct { Path string; Bytes []byte } // Path relative to the factory folder
// Set also holds the path errors of "Writing the files", step 0
type Error struct { Seq int64; Files []FileError } // R1.AC6
type NoBoardError struct { Item, RoundStep string } // Text: a round step with no event, or a scope the log does not have
type FileError struct { Path string; Err error }
```

These are the three things that the approved design of `factory-commands` takes from this feature (its Architecture, "What this feature needs from `board-views`"): `New(dir, env.Stderr).FollowUp` is the follow-up that its `append.go` passes to every append; `Text` is what `factory show` prints; `ClosingLine` of the `review.round` as written is what `factory review submit` prints, so the terminal and the board give one line by construction (`C2`).

### One walk of the log

A view needs two kinds of fact. The lines that list events (log lines, closing lines, carried texts, review rounds, decisions, signals) come from the events, one per event. The facts that follow from several events (phase, holder, open step, the state of a finding, open questions) come from the state of `event-log` (`NFR1`). One of them must be taken at the time of an event, not at the end: the section of a `fixes` text is the phase that `event-log` R8 gave the item for that event (R3's table), so that a text never moves.

`walk` starts from `board.Fold(nil)`, the empty state of `event-log`, and calls `board.Apply` for each event in turn. After each event it keeps, in a `journal` entry, the event, its `data` decoded with `json.Decoder.UseNumber` into a `map[string]any`, its scope (the item, or the round step that `event-log` gives it; for a `question.answered`, which has no item in `event-log`, the item of its question in `State.Questions`, or none for a question without an item), and the phase of its item after it. At the end it keeps the final state. `walk` computes no state of its own: every fact it keeps is a field of `board.State` read after `Apply`. A refusal of `Apply` is returned as it is, with the `seq` that `event-log` names (R9.AC4).

### Render

`Render` is a function of the events and the zone (`NFR2`, `R1.AC7`). It calls `walk`, then writes each view whole into a `bytes.Buffer`:

- `board/STATUS.md` (R2): the generated line, the heading with `State.Round`, then the sections of `R2.AC1`. The Items rows come from `State.Items`; the Phase cell is the item's phase and, when `Step` is not nil, its step, `on` and status (`R2.AC4`); Holder and Waiting for come from `Step` and the open questions of the item (`R2.AC5`, `R2.AC6`). Decisions come from the journal entries of `question.answered` and `decision`, newest first, with the time asked of the question from `State.Questions` (`R2.AC7`). The two lists of Waiting on the operator come from the open questions of `State.Questions`, highest number first (`R2.AC8`). The Log has one line per journal entry of a type of R2's table, with its carried text quoted below it (`R2.AC9`, `R2.AC10`). Below the line of a `question.asked` come first one quoted line with the question and its fields, built by the same function as the tail of the question line of `R2.AC8` (from `<question>` on, through `inline`) but given the place of a quote under STATUS `## Log`, so that `factory paused` and `factory resumed` in it get their marks as on any line under `## Log` (R10's table; reading 0.53: kept for stage-1 view shape), then the event's `text`; the line is written with the event and never changes, so the fields of a question stay in the view once it is answered and leaves Waiting on the operator (code review round 1, finding 1.1).
- The board of an item, `board/<item>-<name>.md` (R3): the generated line, the heading, the head of `R3.AC2` from `Item` and its `Step`, the sections in the order of `R3.AC1`. Each journal entry of the item is placed by one function, `sectionOf(entry)`, which implements R3's table: for a `fixes` step it reads the phase kept in the entry, never the final phase. `## Review` lists `Track.Rounds` with the findings of each round from the `review.round` entry (place, detail), `### Findings` lists `Track.Findings` with their final state (`R3.AC3`, `R3.AC4`). `## Log` has, per entry in `seq` order, its log line (`R3.AC7`), then its closing line when it is a closing event (`R5.AC1`), then its carried text when R3's table sends the text to `## Log`.
- The board of a round step, `board/step@<step>.md` (R4): the same functions on `State.RoundSteps[step]`, with the heading `# <step> — <round>`, the line `- Holds:` and the sections `## Review` with `### Findings`, `## Handover` and `## Log` (`R4.AC1`). A round step has a board from the first event of that step (`R1.AC5`). Its entries go to no item board (`R4.AC2`). The path has `@`, which no item id holds (`event-log`: letters, digits, `.`, `_`, `-`), and every item board has a `-` after its id, so no item board can have this path (`R4.AC3`).

A time is the `at` of an event parsed as `2006-01-02T15:04:05.000Z`, put in the zone, and written `2006-01-02 15:04`. A short commit list sorts the repository names and keeps 7 characters of each commit. Neither reads the clock.

### Closing lines

`ClosingLine` is the line of R5 for a `step.done`, `step.blocked`, `step.paused` or `review.round`, and `""` for any other type. It reads only the event: scope, step, reason, commits, `round`, `delta`, `counts` and the findings of the round. A `review.round` gives `DONE <scope> delta @ …: clean` when `delta` is true, `round` is not 0 and the round has no finding, and otherwise the label `round 0` or `review` with the counts (`R5.AC4`). The round step `test` gets no special case: its lines are `DONE test test` and `PAUSED test test`, and its text is quoted below them (the requirements' `assumed:` of STATUS q.29). R5.AC5 holds in the boards of items and of round steps, the place where the readers of 0.3.1 match these words (R10's table): every carried string written there gets the marks of `DONE`, `BLOCKED` and `PAUSED`, and the generated lines name a scope after other words (`<scope> <step> done`). `board/STATUS.md` may hold such a word in a carried text, unmarked, since `wait.py` skips it (round 0 of the tasks, finding 0.44).

A second pause or block of a step leaves that step open (`event-log`: a `step.paused` or `step.blocked` does not end the open step), so a round step can write `PAUSED test test` twice with no `item.assigned` between them; a second `DONE test test` needs a new `item.assigned`. The `assumed:` of the requirements on the tester's lines names only the second case (review finding 0.25 of the requirements): the views write a closing line for every closing event either way (`R5.AC1`), and the proof of `R11.AC5` covers both.

### Carried text

`text.go` writes every carried string through one of three functions, each given the place where the string is written, so a string cannot reach a view unmarked:

- `quote(text, place) []string`: each line of the text, marked, preceded by `> `; an empty line is `>` (`R10.AC1`).
- `inline(s, place) string`: the line breaks written as one space, then marked (`R10.AC4`). A line break is any boundary of Python's `str.splitlines`: `\r\n`, `\n`, `\r`, `\v`, `\f`, U+001C, U+001D, U+001E, U+0085, U+2028 and U+2029, since `telemetry_board.read_lines` splits a file with `splitlines` and would cut a generated line at any of them (finding 0.37). `quote` splits a text into its lines at the same boundaries. It writes a carried string inside a generated line: a log line, a closing line, a head line, a question or decision line, a signal line.
- `cell(s, place) string`: `inline`, then each `|` written `&#124;` (`R10.AC4`).

Marking, on the text as it will be written (`R10.AC2`): first each `&#` becomes `&#38;#`, wherever the string is written, so that every reference in the view is one that R10 wrote; then each reader phrase gets its mark, its first character written `&#<code point>;`, with the code point of the character as it stands (`D` is `&#68;`, `f` is `&#102;`, `F` is `&#70;`), only in the places where a reader of 0.3.1 matches it, the column "Where it is matched" of R10's table. A mark anywhere else would break the readers that parse a cell as a name: a worktree `release-ready` in the Feature cell is read as `release-ready` by `item_of` and `read_items`, and `release-&#114;eady` is not (design round 0, finding 0.27).

| Place | Phrases marked there | Matched |
| --- | --- | --- |
| any line of the board of an item or of a round step | `DONE`, `BLOCKED`, `PAUSED` | in upper case, when the rune before it is not a letter, a digit or `_` by `unicode.IsLetter` and `unicode.IsDigit`, as Python's `\b` decides on a `str`; Go's `\b` is ASCII only, so it is not used |
| a line under `## Log` of `STATUS.md`: a log line and the text quoted below it | `factory paused`, `factory resumed` | anywhere, case folded with `(?i)` |
| a log line of `STATUS.md` itself | `ready` | as a word, case folded |
| a line under `## Decisions` | `(as recommended)`, `(changed)`, `(asked ` | anywhere, case folded |
| the text of a `decision` without an item, under `## Decisions` | `question` | as the first word, when no letter or digit comes before it in the text, case folded: `read_decisions` skips Python's white space after `—`, which takes more characters than `unicode.IsSpace`, so the views mark a superset that `R10.AC5` reads back (findings 0.28, 0.37) |
| a question line under `### Non-blocking` | `decided by default` | anywhere, case folded |
| a line of the Signals block | `·` | between two spaces: its mark is `&#183;` |
| any other place of `STATUS.md`: the cells of the Items table, a question line under `### Blocking` | none | |

*Case folded* means as Python's `re.IGNORECASE` on a `str`, which the readers use: Go's simple folding (`(?i)`), which also takes `ſ` for `s` and `K` (U+212A) for `k`, and in addition `ı` (U+0131) and `İ` (U+0130) taken as `i`, which Go does not fold. The match runs on a copy of the string's runes in which those two runes are mapped to `i`, rune for rune, so a match gives the index of the rune that gets the mark, and the mark is the code point of the rune as written (`questıon` gives `&#113;uestıon`) (finding 0.40). A phrase marked in excess changes no reader, and `R10.AC5` reads it back; it is accepted.

The `detail` of a finding goes through `quote`, its `title`, `place`, `owner` and a blocked reason through `cell` or `inline` by where they stand; the same string gets the marks of each place it is written in, so a blocked reason `factory paused` is marked in the STATUS log line and not in the closing line of the item's board. A short commit list and a time are written by the binary; the repository names of a commit map are carried strings and go through `inline`.

### Writing the files

`FollowUp(e, s)` runs under the lock of the log (`event-log` R2.AC5). It reads the log again with `(&eventlog.Log{Dir: v.Dir}).Read()`, because the texts of notes and steps are in the events and not in the state; under the lock the last event read is `e`, and a different last `seq` is an error. It calls `Render`, then for each file of the `Set`, in order:

0. The paths are checked before any file is touched. `Render` builds a board's path from caller strings: the item id, which `event-log` checks, and the name of the item, the Walden feature or the last folder of a worktree path, which `event-log` does not. A name that is not one path element (empty, `.`, `..`, or holding `/` or NUL) gives no `File` but a path error in the `Set`; two views whose paths are equal once case-folded with `strings.ToLower` (item `A` with feature `b-c` and item `A-b` with feature `c`; items `A` and `a` with feature `x`, one file on the default file system of macOS) give no `File` for either, and a path error for that path, on every system (finding 0.38). `FollowUp` reports each as the error of R1.AC6 and writes the other files (design round 0, finding 0.30). A path is joined with `filepath.Join` only after this check, so no view can name a file outside `board/` (`R8.AC6`).
1. `os.Lstat` of the path. Missing: write it. A regular file: read it. Anything else, a folder or a symbolic link included: leave it, and record the error of R1.AC6 for that path (`R8.AC5`).
2. A file that starts with the generated line: when its bytes and its mode `0444` equal the new ones, leave it, with its inode and its time (`R1.AC2`); otherwise write it (`R8.AC1`).
3. A file that does not start with the generated line: `board/STATUS.md` with no row in Items and no line that starts with `- ` under Decisions, Waiting on the operator and Log is written over (`R8.AC4`); any other file is renamed to `<path>.orig-<seq>` with `seq` the last of the log, and a line on `v.Stderr` names both paths (`R8.AC2`, `R8.AC3`). When `<path>.orig-<seq>` exists, nothing is renamed and the path gets the error of R1.AC6.
4. Write: create `board/.<name>.new` with `O_EXCL` and mode `0444`, write the bytes, `Chmod` `0444` against the umask, close, and `os.Rename` it over the path (`R1.AC3`, `R1.AC4`). The temporary name does not end in `.md`, so no reader of 0.3.1 reads it; a temporary file left by a crash is removed before the next one is created, under the same lock.

The Signals block (R7): read `RETRO.md`; find the two markers; one of them missing or twice is the error of `R7.AC5`, with the file unchanged; no block: add it at the end of `## Signals`, or a heading and a block at the end of the file (`R7.AC3`); no file: create it with the heading and the block (`R7.AC4`). The bytes outside the block are kept (`R7.AC2`). When the result differs, it is written through the same temporary file and rename, with the mode the file had. `RETRO.md` has no generated line and is not a view.

Every file is attempted; the errors are collected. One or more give a `*view.Error` (`R1.AC6`), whose text names each path and cause, gives the `seq`, and says that the event is in the log and must not be written again. Its type tells it apart from the refusals of `event-log` (`*board.Error`) and its other errors, which append nothing; `factory-commands` reports it as a warning with exit 0 (its requirement 12, criterion 6). The views write no other file of `board/`: they never open a path that is not in the `Set`, `RETRO.md` or a temporary file (`R8.AC6`).

### The text of a board

`Text(item, roundStep)` reads the log with `eventlog.Log.Read`, without the lock, calls `Render`, and returns the bytes of that board after its first line (`R9.AC1`, `R9.AC2`). It writes no file and reads no file of `board/` but the log (`R9.AC3`). An error of `Read` or of `walk` is returned as it is, with the line or `seq` that `event-log` names, and no text (`R9.AC4`). An item whose path step 0 refused gives that path error, which names the path and why (finding 0.39). A round step with no event yet, or a scope that the log does not have, gives a `*view.NoBoardError` that names it, a type of its own, so that `factory show` tells it apart from a log that does not read: it refuses with "the round step has no event yet", not with the advice to run `factory log verify` (design round 0, finding 0.32; `factory-commands`' `show.go` handles that type, and checks before that the item exists).

### The zone

`MachineZone` reads `/etc/localtime` and returns `time.LoadLocationFromTZData("Local", bytes)`, or `time.UTC` when the file is missing or does not parse, as Go itself does when `TZ` is unset. It never reads `TZ`, so two callers with different `TZ` write the same views (`R1.AC7`, `R6.AC1`, the requirements' `assumed:` on the zone). On macOS `/etc/localtime` is a link into the zone database, and reading it follows the link.

## Options Considered

- **Every view written whole from the log at every append (chosen), or the lines of the new event patched into the files (rejected).** Patching reads the boards back, so a hand edit or a crash between two files would stay in the views for the rest of the round, and the bytes of a view would depend on its history. Whole views are a function of the log: `R1.AC7`, `R6.AC1` and `R11.AC1` become comparisons of outputs. The cost is a read of the log and a walk of every event at each append, about 0.5 MB and some thousand events at the end of a round (design §5 of the round), in milliseconds.
- **The facts of the time of an event from a walk with `board.Apply` (chosen), or from the final state only (rejected).** The final state gives the wrong section to a `fixes` text written before a later round, and the text would move (R3's table, `R6.AC2`). A walk with `Apply` takes the fact from the state function of `event-log` and computes none.
- **The zone from `/etc/localtime` (chosen), or `time.Local` (rejected).** Go sets `time.Local` from `TZ` when it is set, which `R1.AC7` forbids.
- **The proof of shape as files kept in the repository (chosen), or as assertions on lines in the tests (rejected).** The kept views state every byte, so a line that a reader does not read but an agent does is checked too; the assertions of the other criteria name what each one is about.
- **The readers of 0.3.1 run by the Go tests with `python3 -B` and `bash` (chosen), or by a test file of `tests/` (rejected).** One `go test` command runs a criterion; a shell test would need the fixture round written by a Go program first. The Go tests run the scripts of `scripts/` of the tree under test, copied into the `bin/` of a temporary factory folder, as `factory-init.sh` does.

## Simplicity And Elegance Review

- One function from events to bytes, `Render`. The follow-up, `Text` and the tests all call it, so the file and the terminal cannot disagree.
- One walk, through `board.Apply`. The views keep no state between appends and compute none.
- Three functions write carried text, and every carried string goes through one of them, so the marks are one rule in one file.
- The round-step boards are the item boards' sections on another `Track`: one set of section writers.
- The seams are two, both named by the requirements: the zone (`Views.Zone`, the `zone` argument of `Render`) and the stream of `R8.AC3` (`Views.Stderr`). No clock: a view has no time of its own.

## Failure Modes And Tradeoffs

- **A view cannot be written** (a folder at its path, a full disk, a read-only file system): the event stays, the other files are written, and the error names the file and the `seq` (`R1.AC6`). The next append writes every view again, so the views catch up by themselves once the cause is gone (`NFR3`).
- **A crash between two files of one follow-up** leaves some views one event behind. The next append writes them all. A crash inside one file's write leaves a temporary file, never a part of a view (`R1.AC3`); the next follow-up removes it.
- **A hand edit of a view** is replaced at the next append (`R8.AC1`); a file that somebody wrote at a view's path is kept under `.orig-<seq>` (`R8.AC2`).
- **The cost grows with the log.** Each append reads and walks the whole log. A round of `wf-r3`'s size, some thousand events, stays in milliseconds; stage 2 may keep a state on disk if a round outgrows it.
- **`wait.py` does not list a closing line that its board already holds** (the requirements' `assumed:` on the tester's lines, `R11.AC5`): a second `PAUSED test test` wakes the orchestrator through the change of the tester's state in Herdr only. Accepted by STATUS q.29 and q.31.
- **What `R10.AC5` keeps, and what it does not** (`NFR4`): it lists the free text of the events, the prose that agents and the operator write. The other strings that a caller gives are written in the shape of their line or not at all: a commit as its first 7 characters (the short commit list), a worktree path between backticks in the head of the item, a step, phase or agent name as itself; and `walden` and `feature` of an `approval`, `branch` and `conflicts` of a `merge.requested`, `pane` of an `agent.started`, `unblocker` of a `step.blocked`, `by` of a `question.answered` or a `decision`, and `resource` of a `lock.run` are in no line of R2 to R7 (reading 0.52). The `text` of a `lock.run` or a `signal` without an item has no board to go in: a `lock.run` is the telemetry of the lock, one per proof run, and stays out of the boards (`R2.AC9`); a `signal`'s content is its fact and source, in the Signals block, and no command of `factory-commands` writes a text for it. With an item, that text is under the item's `## Log` (R3's table). Every free text of the list is in a view: an answered question's fields are kept below its log line (`R2.AC10`) rather than dropped as 0.3.1 dropped them when a person moved the line to Decisions, since the record of what was asked and recommended is what the retrospective reads against the answer (finding 1.1).
- **A reader run with another `TZ`** compares the times of the views with a clock of its zone. Accepted in the requirements.
- **Summer time** gives one hour twice a year (requirements' `assumed:`); accepted.
- **Case folding** marks a few phrases that no reader matches. They read back whole (`R10.AC5`).
- **An item whose id is `step`** has its board at `board/step-<name>.md` and is never confused with a round step (`R4.AC3`).

## Verification Plan

Every criterion is proven by a Go test of `internal/view`, run with `go test -count=1 -v -run '^TestBoardViews_R<n>_AC<m>_' ./internal/view`. Each test is named after its criterion (`TestBoardViews_R1_AC3_RenameWhole`), so the line `--- PASS: TestBoardViews_R<n>_AC<m>_` is the proof's marker. The expected values are written by hand, in the tests or in files of `internal/view/testdata/`. No test takes an expected value from `Render`: where a test compares two outputs of the views (`R1.AC7`, `R6.AC1`, `R9.AC1`, `R10.AC3`), the criterion is that comparison.

The test data, in `internal/view/testdata/`:

- `fixture_test.go` writes *the fixture round* through `eventlog.Append` in a temporary factory folder, with a clock that moves one minute per event from `2026-12-07 09:00` UTC and a `factory.env` with `ROUND=wf-fixture`. A flag gives *the plain fixture round*, which replaces the carried texts of `R10.AC3` by `plain text` and keeps every worktree path, `wt/walden-factory/release-ready` included (finding 0.35). The tests that need only some events write their own small logs the same way.
- `round/kept/`: *the kept views* of the fixture round in the zone `Europe/Rome`, written by hand.
- `round/hand/`: *the hand-written boards* of the plain fixture round, typed from the templates of 0.3.1 with their explanations; no round-step board (the requirements' definition).
- `templates/`: a copy of `assets/factory/board/STATUS.md` and `assets/factory/RETRO.md` of 0.3.1. The tests of `R7.AC3` and `R8.AC4` run on this copy and also on `assets/factory/board/STATUS.md` and `assets/factory/RETRO.md` of the tree under test, with each `{{…}}` filled with a word: the copy keeps the criterion of 0.3.1, and the tree's files show on the integrated tree whether item F's templates still give a `STATUS.md` that is replaced without a copy and a `RETRO.md` whose block lands under its `## Signals` (design round 0, finding 0.33).
- `probe.py`: run as `python3 -B testdata/probe.py <factory>/bin <function> <file>…`, it puts `<factory>/bin` first on `sys.path`, calls one of `read_item_rows`, `read_questions`, `read_decisions`, `read_findings`, `read_signals`, `read_items`, `item_of` or `board_files`, and prints its result as JSON (`R11.AC6`, `R11.AC7`, `R4.AC3`).

The readers run in a temporary factory folder whose `bin/` holds a copy of `scripts/` of the tree, with a `PATH` that the test builds: `python3`, `bash`, `git` and the coreutils, and no `herdr` (`NFR5`). The tests import `time/tzdata`, so the zones `Europe/Rome`, `UTC` and `Asia/Tokyo` load on every machine. No test sleeps; the concurrent tests wait on child processes and channels.

- **Files and the lock (R1, R8):** child processes of the test binary (`os.Args[0] -test.run=^TestHelperAppend$`) append with the follow-up; the test takes `flock` on `state/events.lock` itself, as a second writer would. A folder or a link at a view's path is made in the temporary folder.
- **Shapes (R2 to R5, R7):** small logs with their lines stated by hand, and the kept views.
- **Carried text (R10):** stated lines for each mark; the fixture against the plain fixture through every reader.
- **Readers (R11):** the remaining 0.3.1 Markdown readers (`scripts/wait.py`, `scripts/telemetry_board.py`, `scripts/telemetry_emit.py`, `scripts/telemetry_session.py`) on the views and on the hand-written boards (`R11.AC5`–`R11.AC7`), plus byte-for-byte comparison with the kept views (`R11.AC1`). `R11.AC2`–`R11.AC4` are retired in stage 2.
- **End to end:** the proofs of R11 run the views that real appends wrote, read by the remaining scripts of 0.3.1: they are the end-to-end proof of this feature. The commands that pass the follow-up are `factory-commands`', and its own end-to-end proof runs them with these views.

### Testability Matrix

Review of the drafted design (updated for stage-2 revision `readers-out`: `R11.AC2`, `R11.AC3`, and `R11.AC4` retired). Go 1.22 (the `go` line of `event-log`), standard `testing` only; Python 3.9 and Bash 3.2 for the remaining readers. Footprint: the files of Architecture, `internal/view/scripts_test.go`, `internal/view/text_test.go`, `board.Fold`, `board.Apply`, `board.State`, `eventlog.Log.Read` and `eventlog.Log.Append` of `event-log`, and the remaining 0.3.1 readers (`scripts/wait.py`, `scripts/telemetry_board.py`, `scripts/telemetry_emit.py`, `scripts/telemetry_session.py`).

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | 4 child processes × 25 appends with `FollowUp` | the test under `flock`: last `seq` and `board/STATUS.md`; the files after | invariant: the last event's log line present; then equal to `Render` of the log read back | example | inner loop | none |
| `R1.AC2` | a `note` on A after other events | inode and mtime of B's board and `RETRO.md` | invariant: unchanged | example | inner loop | none |
| `R1.AC3` | 200 appends in one goroutine; a reader goroutine reads `STATUS.md` in a loop | each read; each `STATUS.md` read after an append returned | invariant: every read is one of the files read between appends | property | inner loop | none |
| `R1.AC4` | appends of an item, a round step, a signal | `Lstat` mode, first line | stated: `-r--r--r--`, the generated line; `RETRO.md` mode kept | example | inner loop | none |
| `R1.AC5` | `item.added` of A, of E; `item.assigned` of `test`; a feature `walden/cli`, a feature `..`, items `A` (feature `b-c`) and `A-b` (feature `c`), items `A` and `a` (feature `x`) | files of `board/`; the error | stated paths; for the bad names and the shared path, no file and a `*view.Error` naming the path, nothing outside `board/` | example | inner loop | none |
| `R1.AC6` | a folder at `board/A-event-log.md`, then `item.assigned` of A; folder removed; one more append | `Append`'s error (`errors.As *view.Error`); the log; `STATUS.md`; A's board | stated: path, `seq`, "must not be written again", not a `*board.Error`; the line present; A's board with the assignment | example | inner loop | none |
| `R1.AC7` | the fixture written in two folders; zone `UTC`; child processes with `TZ=UTC` and `TZ=Asia/Tokyo` and no zone set; a child with no `TZ` in its environment | the bytes of every view and the block; `MachineZone()` | differential: equal; equal with times masked; reference: `time.Local` of the child at 2026-01-15 and 2026-07-15 12:00 UTC | example | inner loop | zone: closed by `Views.Zone` and `Render`'s argument; oracle of `MachineZone`: `time.Local` without `TZ` |
| `R2.AC1` | the fixture | headings of `STATUS.md` | stated: seven lines, `wf-fixture` | example | inner loop | none |
| `R2.AC2` | `item.added` of B then A | rows | stated | example | inner loop | none |
| `R2.AC3` | three items of the check | Feature cells | stated | example | inner loop | none |
| `R2.AC4` | `round0` on `design`; blocked `design`; `merge.done`; `item.dropped` | Phase cells | stated | example | inner loop | none |
| `R2.AC5` | assign to `wf-spec`, then `step.done` | Holder cell | stated | example | inner loop | none |
| `R2.AC6` | blocked with a reason and question 4 open; an item with neither | Waiting for cell | stated | example | inner loop | none |
| `R2.AC7` | question 3 asked and answered, then a decision on C | lines of `## Decisions` | stated: two lines in order | example | inner loop | none |
| `R2.AC8` | blocking question 5 with options, recommendation, reason; then its answer | lines of `### Blocking` | stated | example | inner loop | none |
| `R2.AC9` | the fixture | `## Log` of `STATUS.md` | stated: count per type, none of the excluded types; time and actor | example | inner loop | none |
| `R2.AC10` | `round.hold` with text `weekly limit`; a `question.asked` without an item with options, recommendation, reason and text, then its answer | `## Log` | stated: the lines of the check, before and after the answer | example | inner loop | none |
| `R3.AC1` | the fixture | headings of each item board | stated | example | inner loop | none |
| `R3.AC2` | a fixture item with two worktrees | head lines; `- Phase:` against the Phase cell | stated; equal to the cell | example | inner loop | none |
| `R3.AC3` | round 0 with `0.1`, `0.2`; round 0 closing `0.1`; `finding.left` | Findings rows | stated | example | inner loop | none |
| `R3.AC4` | the fixture | `## Review` of A | the kept view | example | inner loop | none |
| `R3.AC5` | the fixture, with an answer with a text to a question of A | sections of A's texts | stated: each text under its section, the note after the design's text, the answer under `## Questions for the operator` | example | inner loop | none |
| `R3.AC6` | question 5 of A asked, answered `yes` | `## Questions for the operator` | stated | example | inner loop | none |
| `R3.AC7` | the fixture | `## Log` of A | stated: one line per event of A, the answer to A's question included, time and actor | example | inner loop | none |
| `R4.AC1` | integration review with one finding; `test` paused then done | `board/step@integration.md`, `board/step@test.md` | stated sections and lines | example | inner loop | none |
| `R4.AC2` | the fixture | `step@test.md`, `STATUS.md`, item boards | stated: present, present, absent | example | inner loop | none |
| `R4.AC3` | item `step` of feature `integration`, its design done; an integration review | both files; `board_files("step")` through `probe.py` | stated: two boards, the item's only | example | inner loop | none |
| `R5.AC1` | the fixture, with a `step.blocked` of `round0` with a text | lines of A's `## Log` | stated: closing line after each log line, then the text; no other line starts with a closing word | example | inner loop | none |
| `R5.AC2` | `step.done` of A's `design` with a commit; of `test` with text `3/1/0` | `ClosingLine`; `step@test.md` | stated | example | inner loop | none |
| `R5.AC3` | `step.blocked` of A; `step.paused` of A and of `test` | `ClosingLine`; `step@test.md` | stated | example | inner loop | none |
| `R5.AC4` | the five rounds of the check | `ClosingLine` | stated | example | inner loop | none |
| `R5.AC5` | the fixture | every line of the boards of items and of round steps | stated: the matching lines are the closing lines, one per closing event | example | inner loop | none |
| `R6.AC1` | every prefix of the fixture; appends alternating between children with `TZ=UTC` and `TZ=Asia/Tokyo` | the four kinds of line in each prefix's views | invariant: each is a line of the whole round's views | property over prefixes | inner loop | none |
| `R6.AC2` | each event of the fixture | the line diff of the views before and after | invariant: removed or changed lines are state lines | property over events | inner loop | none |
| `R7.AC1` | two signals | block lines; `read_signals` through `probe.py` | stated | example | inner loop | none |
| `R7.AC2` | `RETRO.md` with text around the block and hand signals above; 10 appends | bytes outside the block | stated: equal | example | inner loop | none |
| `R7.AC3` | the 0.3.1 template copy and the tree's `assets/factory/RETRO.md`; a file without `## Signals`; one signal | the file | stated: block after the section's last line, one `## Signals`; heading and block at the end | example | inner loop | none |
| `R7.AC4` | a signal with no `RETRO.md` | file; `read_signals` | stated | example | inner loop | none |
| `R7.AC5` | end marker deleted; a signal | bytes, log, error | stated: unchanged; event present; error names the file and the marker | example | inner loop | none |
| `R8.AC1` | a view chmodded `0644` and edited | bytes, mode after an append | `Render` of the log read back; `0444` | example | inner loop | none |
| `R8.AC2` | hand-written `board/A-event-log.md`; append of seq 7 | `.orig-7` bytes; the view | stated: the hand bytes; generated line | example | inner loop | none |
| `R8.AC3` | the same | `Views.Stderr` | stated: both paths named | example | inner loop | stream: closed by `Views.Stderr` |
| `R8.AC4` | the 0.3.1 template copy and the tree's `assets/factory/board/STATUS.md`, placeholders filled; one with an Items row | files | stated: replaced and no `.orig-*`; kept as R8.AC2 | example | inner loop | none |
| `R8.AC5` | a folder holding `x`; a link to a file outside `board/` | the folder, `x`, the link and its target; `board/`; the error | stated: unchanged; no `.orig-*`; `*view.Error` naming the path | example | inner loop | none |
| `R8.AC6` | `integration.md` 0644 with a merge table, `checklist.md`, `outcome.md` with `DONE test (3/0/0)`; the fixture | bytes and modes; `board/*.orig-*`; round-step paths | stated | example | inner loop | none |
| `R9.AC1` | the fixture | `Text` of each item | differential: the file after its first line | example | inner loop | none |
| `R9.AC2` | the fixture | `Text("", "test")` | differential: `step@test.md` after its first line | example | inner loop | none |
| `R9.AC3` | A's board removed | `Text` of A; `board/` and `RETRO.md` | stated: same text; unchanged listing and bytes | example | inner loop | none |
| `R9.AC4` | line 2 replaced by `{"seq": 2}`; `Text("", "integration")` before any event of the integration | `Text`'s result | stated: empty, error naming line 2; a `*view.NoBoardError`, not a read error | example | inner loop | none |
| `R10.AC1` | note `first\n\nsecond` | lines | stated | example | inner loop | none |
| `R10.AC2` | the strings of the check, in an item board and in `STATUS.md`; a worktree `release-ready` held by `wf-ready`; a decision `\nquestion 4 is moot` | the lines written | stated: marks only where matched; cells unmarked | example | inner loop | none |
| `R10.AC3` | the fixture and the plain fixture | the R11.AC6–R11.AC7 values and `wait.py 0` twice | differential: equal values; lists line for line | differential | inner loop | none |
| `R10.AC4` | finding title `a \| b\nc` | What cell; five-cell row in generated table and through `read_findings` | stated: `a &#124; b c`; five cells | example | inner loop | none |
| `R10.AC5` | the fixture | each free text of `R10.AC5`'s list, taken from the log's JSON by type and key, searched in the views and the Signals block with `> ` removed, `&#n;` decoded by the test's own regexp, white space runs as one space | reference: `strings.Fields` of the log's string, joined by one space | example | inner loop | none |
| `R11.AC1` | the fixture in `Europe/Rome` | every view and `RETRO.md` | the kept views | example | inner loop | none |
| `R11.AC5` | `wait.py 0`; `step.done` of A; runs; a note; `step.done` of `test`; two pauses of `test`, with and without an assignment between | `new in the boards`; `step@test.md` | stated lines; `PAUSED test test` twice in the board, each under its log line | example | inner loop | oracle: closed by reading `step@test.md` (finding 0.24) |
| `R11.AC6` | `probe.py` with the five functions on both folders and on `step@integration.md` | JSON | stated by hand on both, signals by number, time and actor; the fact and source of each signal stated on the views only (`board &#183; log` one field); hand files differ from kept views | differential | inner loop | none |
| `R11.AC7` | `probe.py` with `read_items` and `item_of` on both folders with worktree folders | JSON | stated by hand | differential | inner loop | none |

- `R1.AC7`, `R6.AC1`: the zone of the machine is a source the proof cannot drive, and a test that changed `/etc/localtime` would touch the machine. Change: `Views.Zone` and the `zone` argument of `Render` (Architecture, "What other packages call", "The zone"); the third part of `R1.AC7` and of `R6.AC1` uses the default, `MachineZone`, in child processes with different `TZ`, which passes on any machine zone because `UTC` and `Asia/Tokyo` differ by nine hours. Accepted.
- `R1.AC7` (finding 0.29): every default-zone proof compares two outputs of `MachineZone`, so one that always returns `time.UTC` passes them. Change: none in the product; `TestBoardViews_R1_AC7_MachineZone` starts a child process whose environment has no `TZ`, where Go loads `time.Local` from the machine through the runtime's own path, and requires `MachineZone()` and `time.Local` to give the same offset at 2026-01-15 12:00 and 2026-07-15 12:00 UTC. Accepted.
- `R11.AC7` (findings 0.27, 0.35, 0.42): both rounds have the item whose worktree is `wt/walden-factory/release-ready`, and the plain round keeps it, so the hand-written boards name `release-ready` and a view that wrote `release-&#114;eady` fails this proof. `R10.AC3` compares two generated sets, which would carry the same mark. No design change.
- `R11.AC6`, `R10.AC3` (finding 0.36): the plain round replaces the fact and the source of a signal, so they are no oracle between the two sets. The proofs compare the number of signals and the time and actor of each, and state the fact and the source on the views by hand. No design change.
- `R8.AC3`: the notice goes to a stream. Change: `Views.Stderr`, which `factory-commands` sets to `Env.Stderr`. Accepted.
- `R11.AC5` (review finding 0.24 of the requirements): `wait.py` prints the same whether the view writes a repeated `PAUSED test test` or drops it, so its output alone is not an oracle for `R5.AC1`. Change: none in the product; the proof also reads `board/step@test.md` and requires `PAUSED test test` twice, each the line after the log line of its pause, for two pauses with no assignment between them (finding 0.25) and for two with an assignment. Accepted.
- `R11.AC6`, `R11.AC7`, `R4.AC3`, `R7.AC1`: the telemetry readers are Python functions, not programs. Change: none in the product; `testdata/probe.py` calls them and prints JSON. Accepted.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `write.go` (`FollowUp`, the rename, `0444`, `*view.Error`), `render.go`, `zone.go`; tests with child processes, the lock taken by the test, a folder at a view's path |
| `R2` | `status.go` on the journal and `board.State`; small logs and the kept `STATUS.md` |
| `R3` | `boards.go`, `sectionOf` with the phase kept by `walk`; the kept item boards |
| `R4` | `boards.go` on `State.RoundSteps`, the path `board/step@<step>.md`; the kept round-step boards and `board_files` |
| `R5` | `closing.go` (`ClosingLine`), placed by `boards.go`; stated lines and the scan of every view |
| `R6` | whole views from `Render`, event-only lines; the tests over prefixes and over events |
| `R7` | `signals.go` and the Signals splice of `write.go`; template copy, `read_signals` |
| `R8` | `write.go` steps 1 to 3 and the fixed set of paths; tests on hand-written files, folders and links |
| `R9` | `Views.Text` on `eventlog.Log.Read` and `Render`; compared with the files |
| `R10` | `text.go` (`quote`, `inline`, `cell`, the marks); stated lines and the plain-fixture differential against the remaining readers |
| `R11` | the kept views (`R11.AC1`), the hand-written boards, and the remaining readers of `scripts/` (`wait.py`, `telemetry_board.py`, `telemetry_emit.py`, `telemetry_session.py`) via `probe.py` (`R11.AC5`–`R11.AC7`); `R11.AC2`–`R11.AC4` retired in stage 2 |
| `NFR1` | `walk` takes every fact of several events from `board.Apply` and `board.State`; no state of its own |
| `NFR2` | `Render(events, zone)`: no clock, git, Herdr, `TZ` or file; `R1.AC7`, `R6.AC1`, `R11.AC1` |
| `NFR3` | rename of complete files under the lock; `*view.Error` and the catch-up at the next append; `R1.AC1`, `R1.AC3`, `R1.AC6`, `R8.AC5` |
| `NFR4` | every carried string through `quote`, `inline` or `cell`; the fields of a question below its log line; `R2.AC10`, `R10.AC2` to `R10.AC5`, `R5.AC5` |
| `NFR5` | no sleep; remaining readers with `python3 -B` and `bash`; `R11.AC5` to `R11.AC7` |
| `C1` | `internal/view` imports `board` and `eventlog` and defines no event, step or state |
| `C2` | `New(...).FollowUp`, `Views.Text` and `ClosingLine`, called by `factory-commands`' `append.go`, `show.go` and `review submit` |
| `C3` | `internal/view`, standard library only; `gofmt -l .`, `go vet ./...`, `go test ./...` before each commit |
| `C4` | remaining 0.3.1 readers (`wait.py`, `telemetry_*.py`) stay unchanged; edits to `internal/view/{scripts_test.go,text_test.go}` are committed in an `internal/view/`-only commit |
| `C5` | the texts follow the two writing skills; the fixture names no real agent, path or product |

### Shared files

- `internal/board`, `internal/eventlog`: read, not changed.
- `internal/view` is imported by `internal/cli`, `internal/wait`, `internal/status` (A), `internal/web` (A), `internal/metrics` (B), and `internal/closing` (D) (`MachineZone`, `ClosingLine`, `New`, `FollowUp`, `Text`). None of A–D modifies `internal/view/`.
- **Stage-2 revision `readers-out` (item E) merge order:** E depends on M (`one-marker`, merged at `7886754`) and merges **after A (`factory-status`), B (`factory-metrics`), C (`factory-checks`), and D (`factory-close`) are integrated**. E edits `internal/view/scripts_test.go` and `internal/view/text_test.go` in a dedicated `internal/view/`-only commit so `board-views` task 7's C4/C1 history guard stays green, while keeping `internal/view/testdata/` intact for `R11.AC1` and `R11.AC5`–`R11.AC7` (preserving its 19 historical `bin/` fixture lines; under stage-2 preflight, `factory preflight --factory <0.5.0 factory folder>` reports 0 findings on them, while a 0.4.0 preflight flags them as part of the known 43-line bootstrap set).
