---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-23T09:17:51Z
last_modified: 2026-12-23T09:17:51Z
approved_fingerprint: sha256:de07d3016d6bab51c6f82d7aca48334f9aff066f27bbfbac9eef76c061d03d58
source_requirements_approved_at: 2026-12-23T03:30:52Z
source_requirements_fingerprint: sha256:a03cdde64d9e521c9de5b6ab6594d7f9929cb93ee0dd9837836dee871dd0e562
---

# Feature Design

## Architecture

Health is computed once in each reading of `status`, from the events that the reading already has, the close marker and the clock. The result is a list of finished lines. The text prints them and the page wraps the same ones in markup, so the two cannot say different things.

| Part | What changes |
| --- | --- |
| new `internal/round/progress.go` | pure functions over events and state: the last result of an item, its corrections, the round step closed last, and `Moves`, the moves that the log shows as owed |
| new `internal/status/health.go` | turns those facts, the close marker and the clock into the lines of Health |
| `internal/status/status.go` | `Data` gets `Health` and `ResourcesUnknown`, both `json:"-"`. Two attention lines: an unreadable lock folder, an unreadable `HEAD` |
| `internal/status/format.go` | prints the section after Items, and an unknown state of the resources |
| `internal/web/page.go` | the section after Items, the count of unknown agents, the resources, a few style rules |
| `references/running.md`, `references/lessons.md`, `README.md` | the texts of `C4` |

No command, option, event, event field, stored file, dependency or JSON key is added, and no role text changes. `Read` gives `Health` no agent, no Core projection and no audience, which is how `R1.AC4` and `R3.AC3` hold. The two new fields are tagged like the ones that `herdr-observers` adds to `Agent`, and the readers of `factory view` already pass a `*Data` to the page, so `web.Reader` keeps its form.

### Facts from the log

The state already keeps most of what is needed. What it does not keep is read from the events.

| Fact | Where it comes from |
| --- | --- |
| last result of an item | the highest `Seq` among `LastDone`, the last `Approvals` and the last done entry of `Merges` |
| open step, holder, assignment time | `Step`, of the item and of each entry of `RoundSteps`. `working` is printed as `open` |
| corrections | a walk over the item's events. An assignment of `fixes` counts one when no correction is open, in the group of the last `review.round` before it: round 0, code review (any other number), or none. A `step.done` of `fixes`, an assignment of another step and a drop end the open one. This is the rule of `review-rework#R2.AC2`, on corrections in place of sessions |
| open findings | `Findings` with the state `open`, of the item, or of `RoundSteps["integration"]` for the integration. `left` is not `open` |
| findings from before the last correction | the last `step.done` of `fixes` has a higher `Seq` than the last round, and a finding is open |
| code not reviewed | the item has no round other than round 0 (`round.LastVerdict`) |
| when a step was blocked or paused | the last `step.blocked` or `step.paused` of the open step. The state keeps only the word |
| round step closed last | the highest `LastDone.Seq` of `RoundSteps`. It was a review when a round has the same `Seq` |

### The moves

`Moves(events, state)` returns who owes what and since when. It knows nothing of hold and close: the caller drops the list then.

| Move | Condition | Whose | Due since |
| --- | --- | --- | --- |
| next step (`R3.AC1`) | the phase is open and not `queued`; no open step; no unanswered blocking question of the item; not a reported diagnostic | orchestrator | last result, or a later answer to a blocking question of the item |
| stopped step (`R3.AC2`) | the open step is blocked or paused; for an item, no unanswered blocking question of that item | assistant for `test`, orchestrator otherwise | the block or pause, or, for an item, such a later answer |
| question (`R3.AC3`) | blocking and unanswered, also of a dropped item | its audience | when it was asked |
| merge (`R3.AC4`) | `round.OpenMerges` | assistant | the first request |
| after a round step (`R3.AC8`) | below | assistant | the event after which the condition last became true |

A *reported diagnostic* has the scope `diagnostic-only`, no open step, and `reproduction` as the step closed last.

The condition of `R3.AC8` takes the events up to a point and the state that they give. The state alone is not enough: it does not keep when `delivery.merged` came. The condition holds when some round step was closed, none is open, no `delivery.merged` among those events has a higher `Seq` than the step closed last, and every item is *settled*:

- a dropped item is settled, whatever questions it still has;
- another item is settled when it is `integrated`, `delivered` or a reported diagnostic, it has no open step, and none of the first four rows of the table names it.

`Moves` computes the first four rows first and hands them to the condition. The fifth row is never part of its own input, so the definitions stay one and nothing calls itself. The question of a dropped item, or one without an item, is a wait of its own and stands next to this one.

Two logs show why the events are needed. Both have an integrated item and an open `verify`, and then the same three kinds of event: in the first `delivery.merged`, the closing of `verify`, a note; in the second a note, the closing, `delivery.merged`. The closing has the same `Seq` and time in both, and the two states are equal as JSON. The first round waits on the assistant for what follows `verify`, and the second has no wait.

The age is found by replay. When the condition holds now, the events that the reading already has in memory are folded once more, one after the other into one state, and the condition is asked after each event from the closing of that round step on. Before it the step was open, so the condition was false. The due time is that of the event which ended the last stretch where it was false. On the way the replay keeps the highest `Seq` of `delivery.merged` and, for each item, only its last assignment: a new one takes the place of the one before. `OpenMerges` gets those assignments as its events. It takes nothing else from the events, and of the assignments only the last of each item, so its answer is the one it gives for all of them: a request from before that assignment does not count, and one that comes after it opens a new occurrence with its own first request. The items and the history of their merges come from the state of that point. The replay reads no file, and there is none while the condition is false, which is most of a round.

A move takes the clock only in `status`. Its age is the whole minutes since it was due, never below zero. When the due time is earlier than `round.LastResumeTime`, the time since the resume stands beside it.

### The section

The order is the same in the text and on the page: how many items, who has the next move, the round, then one block for each item that is active or has an open step, in the order of the log. The moves are ordered by due time, the oldest first, then by the place in the log of the event that made them due. The open round steps are in the order of `board.RoundStepNames()`: the state keeps them in a map, whose order changes from one reading to the next. This is a whole section, on synthetic data:

```text
== Health
  items: 1 queued, 3 active (1 ready), 2 delivered, 1 integrated since, 0 dropped
  waits on assistant: C, merge in app, 2 h 3 min (5 min since resume)
  waits on orchestrator: A, next step, 27 min (5 min since resume)
  waits on operator: question 12 of B, 4 min
  round step test 12 min, demo-tester, open
  round step closed last: integration, 5 h 4 min ago
  integration review 5 h 4 min ago: 1 blocker open
  A: design closed 27 min ago; fixes: 1 after round 0, 0 after code review
    code not reviewed
    round 0 on requirements: 2 minor open, before last fixes
  B: requirements approved 1 h 2 min ago; fixes: 0 after round 0, 0 after code review
    design 58 min, demo-spec, blocked; code not reviewed
    round 0 on requirements: no finding open
  C: review closed 2 h 9 min ago; fixes: 1 after round 0, 2 after code review
    review on code: no finding open
```

The time next to an open step is that since its assignment, also when the step is blocked or paused (`R1.AC3`). It stands before the state, so that it does not read as the age of the block. That age is in the wait of `R3.AC2`, which names the block and its own time.

The second line of an item is left out when it would be empty, and the third when the item had no review. The other words that a line can have:

| Case | Words |
| --- | --- |
| no item | `items: none in the log` |
| no move owed | `waits: none` |
| held, closed (closed wins) | `waits: none shown, the round is paused`, `waits: none shown, the round is closed` |
| a round step that waits | `waits on orchestrator: round step verify blocked, 12 min` |
| after a round step | `waits on assistant: what follows integration, 5 h 4 min` |
| a question without an item | `waits on operator: round question 12, 4 min` |
| last result is a merge; no result | `A: merged in app 3 min ago; …`, `A: no result yet; …` |
| reported diagnostic | second line `diagnostic reported; code not reviewed` |
| corrections without a review | second line `…; fixes before any review: 1` |
| `integration` closed last by its holder | `round step closed last: integration, 5 h 4 min ago, without a review` |
| damaged complete line | in place of every line above: `progress, fixes, reviews and waits are unknown: a line of the event log is not valid` and `run factory log verify. The counts of the other sections cover only the readable lines` |

Severities with no open finding are left out of a list, in the order blocker, major, minor, nit. A time that cannot be parsed, which the form of the log allows and no command writes, gives `time unknown` in place of the age and never `0 min`: `A: design closed, time unknown`, `design time unknown, demo-spec, open`. With only a cut last line, Health is computed from the complete ones.

**The integration has three states and three texts.** They depend on whether it ever had a review, and not on how it was closed last (`R2.AC5`, finding 0.22 of the round 0):

| Log | Line |
| --- | --- |
| closed, and never reviewed | `integration closed and never reviewed`, with no number |
| reviewed, nothing open | `integration review 2 h 0 min ago: no finding open` |
| reviewed, a finding open | `integration review 2 h 0 min ago: 1 blocker open` |

When its holder closed `integration` again after that review, without a new one, the second and the third begin with `integration reclosed, review`: `integration reclosed, review 2 h 0 min ago: 1 blocker open`. The word stands with the step and not after the findings, where it would read as a finding closed again. So a later closing neither clears a finding nor passes for a clean review. An integration that was never closed and never reviewed has no line.

**Names nobody** (finding 0.23). A finding has an owner in the log: who had it at the review. An assignment names no finding, so that owner is no proof of who owes the correction now. Health prints no owner, for the findings of an item as for those of the integration.

**After a delivery** (finding 0.24). `delivery.merged` turns every `integrated` item into `delivered`, so once the log has that event, an `integrated` item was merged after it. The first line then says `1 integrated since`, right after the number of the delivered ones. Before any delivery it says `0 delivered, 1 integrated`. Such an item has no wait of `R3.AC8` until a round step is closed again: the log does not say that a second delivery is due, and Health does not infer it.

**A closed step is a result and not a success.** The words are `closed`, `approved` and `merged`, never `done` or `passed`.

### Lines and names

A line is a list of parts. A part is fixed text, a count, or a name: an item id, a holder, a repository. The text cuts only names, with `…`, to what the 100 characters leave after the fixed parts; the names of a line share it, and one that needs less leaves the rest to the others. The page has the same lines with the names in full, and lets them wrap. A count has all its digits in both. In a name, line breaks and control characters become spaces. The page escapes every part.

`NFR1` holds for every count and every age, so the budget does not rest on a largest expected number, and no count is rounded. The lines of The section are the ordinary form. A line has room when its fixed parts, with its counts, leave at least 8 characters for each name (or the name itself, when it is shorter) and do not pass 100 characters. When a count leaves no room, the words that say what the counts are stand once, in a key, and the counts stand in rows:

- **An item** takes rows when one of its ordinary lines has no room. All its lines change together, and they are still three at most:
  1. the id, the last result, and the open step with its age, holder and state, or `diagnostic reported`;
  2. `fixes` with its three counts, `code not reviewed` when it applies, and the subject of the last review;
  3. the four counts of open findings, and `before last fixes` when it applies. With nothing open it is `no finding open`, and without a review there is no third row.
- **The integration** takes a row when its ordinary line has no room: `integration: ` and the four counts. The age of its review, and `reclosed`, go to the end of the line of the round step closed last, which stands right above it. When that step is the integration itself, closed by its holder, `without a review; review <age> ago` says both. When it was closed by that review, the age is already there.
- **The items of the round** break after the active ones, and the words stay. `NFR1` sets no number of lines for them.

In a row the counts have all their digits, stand in the fixed order of the key with `/` between them, and a zero is written. The two keys come right after the items of the round, each only when a row below uses it. The choice is made once, before the text and the page are written, so both have the same rows. These are the keys and the lines of a round where the integration and an item take rows. The waits, between the keys and the round step, are left out here:

```text
  key of fixes: after round 0/after code review/before any review
  key of open findings: blocker/major/minor/nit
  round step closed last: test, 5 h 4 min ago; integration reclosed, review 23 h 59 min ago
  integration: 10001/10002/10999/12000
  payments: design closed 27 min ago; fixes 4 min, demo-spec, open
   fixes 3/0/12; code not reviewed; round 0 on requirements
   1234567890/0/9876543210/456789 before last fixes
```

The ordinary line with those findings of `payments` would have 101 characters. With `45678` nits it has 100, and the item keeps its ordinary lines. Counts of more than a hundred for each severity keep them too, at 95 characters a line:

```text
  integration reclosed, review 23 h 59 min ago: 120 blocker, 118 major, 131 minor, 104 nit open
    round 0 on requirements: 120 blocker, 118 major, 131 minor, 104 nit open, before last fixes
```

These are the widest lines, measured with a script that renders the words of this design. The largest count of Go has 19 digits. The oldest age that its clock can give is `106751 d 23 h`, 13 characters where `23 h 59 min` has 11, and `time unknown` is shorter than it.

| Ordinary line | Fixed characters, counts of 2 digits, `23 h 59 min` | counts of 4 digits, `23 h 59 min` |
| --- | --- | --- |
| items of the round | 87 | 99 |
| item, last result | 88 | 92 |
| item, merged in a repository | 77 | 81 |
| item, step, not reviewed, corrections without a review | 89 | 91 |
| item, findings of all severities, `before last fixes` | 91 | 99 |
| integration reclosed, findings of all severities | 91 | 99 |

| Row, or line without a count | Fixed characters, counts of 19 digits, oldest age | Then left for each name, at least |
| --- | --- | --- |
| items of the round, first and second line | 92, 100 | no name |
| item, last result and open step | 84 | 8 |
| item, merged in a repository, and open step | 73 | 9 |
| item, fixes, not reviewed, subject | 94 | no name |
| item, findings, `before last fixes` | 100 | no name |
| round step closed last, with the review of the integration | 100 | no name |
| integration, findings | 94 | no name |
| wait of a stopped step, with the time since resume | 93 | 7 |
| wait of a stopped round step, with the time since resume | 99 | no name |
| wait of a merge, with the time since resume | 77 | 11 |
| wait of a question, with the time since resume | 98, with a number of 19 digits | 2 |
| wait of a round question, with the time since resume | 100, with a number of 19 digits | no name |

So no line passes 100 characters, with every count, severity and age in full. The second row of an item rests on one fact of the log: an item whose code is not reviewed has no fixes after a code review, so that count is `0` whenever `code not reviewed` is there.

`web.Age` formats minutes in the form of `factory-status#R10.AC4`. That part moves to a function in `internal/status` that both use, and `Age` keeps its results.

### Unknown in the other sections

- **Resources.** `round.ReadLocks` already tells a missing folder from one that cannot be listed, and `Read` drops the error. It now sets `ResourcesUnknown` and adds `the lock folder <path> cannot be listed (<reason>): the state of the exclusive resources is unknown`. The text prints `unknown: the lock folder cannot be listed` in place of `none in use`, and the page `Unknown: the lock folder cannot be listed.` `resources` in the JSON stays an empty list, and the attention line is what a program sees.
- **Agents.** While Core answers and some agents are `unknown` or `?`, the label of the page's count reads `agents working, 2 unknown`. Otherwise it is as today.
- **`HEAD`.** `movedAfterReview` skips a repository when `git` fails. It now adds `A: the HEAD of app cannot be read: its last review cannot be compared with that repository`. An error from `git` is not enough to see this: in a folder without its `.git` link, `git` goes up to a repository that contains the folder and gives **that** `HEAD`. Tried with git in a scratch repository: a folder without a link and one with an empty `.git` folder both give the outer commit, and only a link to a missing place fails. So the top folder that `git` names has to be the worktree itself, compared with `os.SameFile`, or the `HEAD` counts as unreadable. A worktree that does not exist gives no line, as today.

### The page

The section is a `block wide` after Items, so the grid and its three breakpoints stay. It is a list with the style of the resources: one entry for each line of the round, and one for each item with its lines inside. Names are bold. No colour marks a state, and no line is reachable only through colour, a tooltip or a fold. Long names and rows of counts break anywhere. A row has at most 79 characters without a space, fewer than the repository name of 200 that `R5.AC2` measures. A `Data` without Health, which only a test builds, has no section.

### The other texts

- `references/running.md`, section 1, gets this paragraph after the one on `--for assistant`:

  > **Health.** `bin/factory status` and the page of `bin/factory view` have a section Health, read from the event log alone: who has the next move and for how long, what each item last produced, how many fixes it had after round 0 and after a code review, what its last review and that of the integration left open, and the round step closed last. Whether an agent works changes nothing there. A wait is a fact and not a fault: the orchestrator can hold a step back for an item that depends on another one, and the log does not say why. A closed step is a result and not always a success: its closing line says which. The time next to an open step counts from its assignment, and that of a wait from the event that made it due. `before last fixes` means that no review has followed the last fixes, so the findings can be corrected already. `reclosed` means that the integration was closed again after that review and not reviewed again. When very large counts leave no room for their words, they stand in rows such as `3/0/12`, with all their digits, and a key above says what each place counts. Nobody is named for a finding, because the log does not say who has its correction now. Items merged after a delivery are counted as `integrated since`, and no second delivery is shown as due. When a line of the log is damaged, Health says that it is unknown until the log is repaired.

  Its sentence "Default output, `--for operator`, and `--json` format 1 stay unchanged" becomes "The default output and `--for operator` do not have that section, and `--json` format 1 has neither it nor Health."
- `README.md` names the section in what `status` and the page show, after "the items with who holds each and what it waits for": "Health, which says who has the next move and what each item last produced". "`bin/factory status --json` prints the same facts as data" becomes "prints them as data, without Health".
- `references/lessons.md`: the twelfth proposal says that Health now shows the step that was closed and has no next one, with its age, and that a line for each hand-off is still a proposal.
- `CHANGELOG.md` is not edited. The implementer hands the line over in the Implementation section of the item.

### Shared files and merge order

| File | Other item | Order |
| --- | --- | --- |
| `internal/status/status.go` | `review-convergence` | merged into this branch at `eda275b`. Nothing here uses its attention line |
| `internal/status/status.go`, `format.go`, `internal/web/page.go`, `references/running.md`, `README.md` | `herdr-observers` | that one first. This design was read against its branch at `32412b2` and is not merged with it. In `README.md` that one changes another paragraph |
| `references/running.md`, `README.md`, `internal/status/pending.go` | `launch-safety` | either. Different sections of the two texts. That item moves the test for a closed round, which Health uses, from `pending.go` to `internal/round`, in a commit of its own. The second one merged calls it where it then is |
| `internal/round/progress.go` | `active-supervision` | this one first. That item has its own rule for who has the move after a round step, and compares the two (its `C3`). `Moves` is there if it wants it, and nothing here binds its text |

What depends on `herdr-observers`: only the number of `R4.AC3`. A worker that it refuses because it is kept or unverified has the state `?` and counts as unknown, and a lost or replaced one is `not running` and does not. If it gives those another state, the number changes and this code does not. The rest is neighbouring text: it adds unexported and `json:"-"` fields to `Agent` and lines after `closed :=`, and Health is computed at the end of `Read`, away from them. If its agent states or the signature of `coreAgents` move, nothing of Health does.

`assets/factory/roles/orchestrator.md` has one line left after both items. This one takes none.

## Options Considered

1. **Finished lines shared by the text and the page (chosen),** or typed facts with a renderer on each side. Two renderers would allow a layout of its own on the page, and need two wordings for the same fact, unknown included. `R5.AC1` asks that they agree, and shared lines make that true by construction. The price is that the page looks like a list.
2. **Fields of `Data` with `json:"-"` (chosen),** or a field of `Result` beside `Pending`. The page gets a `*Data` through `web.Reader`, so a field of `Result` would change that type, both of its readers and their tests.
3. **Replay for the age of `R3.AC8` (chosen),** or the latest of the times stored in the state. The state has no time for a drop, and the latest event is the wrong one when an item that was already merged is dropped later: it was settled before. Replay uses the one condition, on the events and the state of each point, and has no such cases.
4. **Reading the time of a block from the events (chosen),** or storing it in `board.Step`. A field there would appear in the state that other commands read, for one reader.
5. **Moves in one list, the oldest first (chosen),** or under each item. Round steps and questions have no item, and whoever comes back asks first who has to move.
6. **A new package for Health.** Not taken: the facts have the same inputs as `internal/round/helpers.go` and `merges.go`, and the words belong to `status`.

## Simplicity And Elegance Review

- The definitions are used once. `Moves` decides who owes what, and its first four rows decide whether an item is settled for the fifth. `OpenMerges`, `LastVerdict`, `LastResumeTime` and the check for a closed round are reused as they are.
- The first draft had a type for each fact, two renderers and a parity test that compared them. With shared lines the parity test only checks that the page leaves nothing out.
- The first draft also folded the log a second time at every reading, for all facts. Only one age needs it, and only when that wait is shown.
- Not built: a threshold, an order, a score, a link to a next command, a JSON form, a fold on the page.

## Failure Modes And Tradeoffs

| Failure or tradeoff | What happens |
| --- | --- |
| One damaged line hides all of Health, also in a log of hundreds of events | accepted, as `factory metrics` does it. Any event can end a wait or close a finding, so no part can be trusted. The other sections and the attention line stay |
| The replay folds the log a second time while `R3.AC8` holds | accepted, in memory and without a file read. The cost depends on what the log holds, and two profiles were measured on a prototype with synthetic logs. `integration` closed at event 53 and then only notes of 1,900 bytes: 9 ms at 3,000 events and 35 ms at 12,000, where one fold takes 3 and 11. With 18% of assignments and `integration` closed half way, keeping the last assignment of each item: 2 ms at 750 events, 7 ms at 3,000 and 25 ms at 12,000. With every assignment kept, the last one took 225 ms. In both, the time grew about as the log did. That is no rule for every log: each question also goes through the items of the state and the history of their merges, so a log in which those grow with the events costs more, and that was not measured. While the wait is not shown it is under 0.1 ms. The page also keeps a reading for five seconds |
| An age in Health and the one on a question's card can differ by a minute | accepted. The card subtracts two times already cut to the minute, and its contract stays. In Health, text and page use one calculation |
| An item kept back on purpose shows a wait | stated in `running.md`. The log has no reason to print |
| An item left in `queued` hides the wait of `R3.AC8` | accepted in the requirements. The number of queued items and the round step closed last stay visible |
| In a row the place of a count is its only label | accepted. It happens only when the words leave no room, the key says the order, and a zero keeps its place. The tests use counts that all differ, so that two swapped ones fail |
| Two ids with the same beginning look the same when a line is cut | only in the widest lines, at 8 characters or more with ages up to `23 h 59 min` and a question number of up to 15 digits. The page has them in full |
| `git` runs once more for each repository of a `ready` or `integrated` item with a code review | accepted: one local process, only for those items |
| `quietCommits` has the same way up to an outer repository | left as it is. The requirements put that check out of scope, with the reason |
| A reader takes a wait for an order | the words are facts, without an imperative. Only the unknown state names a command, as the attention line does |
| What a test of the HTML does not see | `body` has `overflow-x:hidden`, so a page whose text is cut off does not scroll sideways either. The check of `R5.AC2` measures the edges of the elements and not only the scroll width |
| `R5.AC2` has no Walden proof | accepted. Layout exists only in a browser, and a browser in the tests would be a new dependency, which `C2` excludes. Without one installed the proof would have to skip, and it would pass while it checks nothing. So the implementer measures it in a real browser, and the tester measures it again at integration, each on an offline synthetic page and with the numbers recorded |

## Verification Plan

Tests are in Go, with fixed logs, a fixed clock and the stand-in Core of the repository. Expected values are written by hand from the acceptance checks: `15:04` after `10:00` is `5 h 4 min` in the test, and is not computed there. Each new test names its criterion, and fails on the code of today because the section or the line is missing.

| Check | What it observes |
| --- | --- |
| Section of the text | the output of `FormatText` after `Read` on a log, line by line |
| Real events | the commands `item add`, `assign`, `done`, `blocked`, `review submit`, `ask`, `answer`, `approve`, `merge`, `hold` and `resume` run on a fixture with a clock, and `factory status` is read after each. It shows that Health reads what the commands write, and not only what a test writes |
| Page | the HTML that the handler gives for the same folder and clock. The section without its tags has the lines of the text, in order. The logs of this comparison leave every name of the text in full |
| Widths | every line, given its values directly and with no large log: counts of 12, 120, 9,999, 10,000 and the largest integer, alike and mixed; ages of `23 h 59 min`, `106751 d 23 h` and `time unknown`; names of 1 and 64 characters and a repository of 200 outside ASCII. At most 100 characters, at most three lines for an item, and every severity and age. The lines with 9,999 at `23 h 59 min` stay ordinary where the names are short. The findings of more than 100 for each severity come from review events in the log, for an item and for the integration. A question and a note of nearly 65,536 bytes change nothing |
| Rows | the two examples of Lines and names are expected values, written by hand: four different counts for the integration, four with a zero for the item, three with a zero for its fixes. Also 100 and 101 characters, on both sides of the change; 10,001 and 10,999 blockers, which give different rows; two neighbours swapped, which do too; the keys, each present only with a row that uses it; an item without a review, one with nothing open, and the integration closed last by its holder. The page gives the same rows, digit for digit |
| Unknown | a damaged line, a cut line, a file in place of the lock folder, a folder without permission, worktrees without a link and with a broken one, inside another repository |
| Read-only | names, sizes and times of every file of the folder before and after, with the log lock held during the reading |
| Existing contracts | the present tests of `status`, `web`, `serve`, telemetry and the commands, unchanged, and the 13 keys of format 1 with Health present |
| Texts of `C4` | the paragraph in `running.md`, and the absence of the two sentences that are no longer true |
| Layout | `factory view` on a synthetic round, in a real browser, at the eight widths of `R5.AC2` |

**Order of events.** The cases of `R3.AC8` run in both orders: the last item merged before and after `integration` is closed, a drop in place of the merge, a question answered before and after. An item merged and later dropped must not start the age again. The two logs with equal states (The moves) give the wait in the first and none in the second, and the test also checks that the states are equal, so that it cannot pass on two logs that a state tells apart.

**Negative controls.** An agent that works and one that is free give the same Health. Two logs that differ only in the review of the integration give different ones. A tree where every worktree can be read has none of the new lines.

**The layout has no Walden proof.** It needs a browser, and the repository has no dependency on one. A Go test checks that names are in full, that the style lets them break and that no rule of the section forbids it. What only a browser shows is measured by hand in a real browser, offline, on the page of a synthetic round, with one, two and no items, and recorded with the numbers: for each element of the section, its left and right edge against those of the panel, its scroll width against its own width, and whether two texts overlap. The implementer runs it once, and the tester again at integration.

### Testability Matrix

Mode: review of the drafted design. Language: Go 1.22, standard library, tests with the repository's own fixtures. Footprint: `internal/status/status.go`, `format.go`, `pending.go`, `core.go`; `internal/round/helpers.go`, `merges.go`, `locks.go`, `round.go`; `internal/board/apply.go`, `state.go`; `internal/web/page.go`, `server.go`; `internal/git/git.go`.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | log with an item in each phase and one `ready`; empty log | first line of the text (The section) | worked example: the numbers | example | inner loop | none |
| `R1.AC2` | closed design, then assignment, note, question, block, commit; then review, approval, merge | item line after each event | worked example, fixed clock | example | inner loop | none |
| `R1.AC3` | item in `design`, `verify` blocked later than it was assigned, holder working and free; `verify` closed; `test` and `verify` open together, assigned in both orders and read 50 times | step line and round lines | worked example: `open`, `blocked`, time from the assignment and not from the block; no line for `verify` once closed; `test` before `verify` in every reading | example | inner loop | none |
| `R1.AC4` | one log, four states of the stand-in Core | all lines of Health, and the Agents section | invariant: the first are equal, the second are not | example, the four states are the whole domain | inner loop | none |
| `R1.AC5` | `integration` closed at 10:00, read at 15:04; then notes, a merge, `test` open and closed | round line | value of the criterion: `5 h 4 min` | example | inner loop | none |
| `R2.AC1` | sequence of the check, a second holder, a correction without a review; three different counts in a row, one of them zero | item line, and the row with its key | value of the criterion: 1 and 2 | example | inner loop | none |
| `R2.AC2` | two reviews, one closing a major; a finding left; four different counts in a row, one of them zero | findings line, and the row with its key | value of the criterion | example | inner loop | none |
| `R2.AC3` | never reviewed; clean round 0; clean code review | step line and findings line | worked example: three texts | example | inner loop | none |
| `R2.AC4` | review, closed `fixes`, then a review that closes the major and one that does not | mark on the findings line | worked example | example | inner loop | none |
| `R2.AC5` | the two logs of the check. Never reviewed, nothing open, one blocker open. The last two again after a merge and an `integration` closed by its holder. Then a review, `finding.closed` and a finding left. An item with an open major of its own next to the blocker of the integration. Four different counts in a row | integration line and the item's findings line, in the text and on the page | value of the criterion, and three texts that differ; the blocker is not among the item's findings, nor the major in the number of the integration | example | inner loop | none |
| `R3.AC1` | closed step while another agent works; approval, blocking and other answers, hold and resume; `queued` item with an approval | wait line | worked example, fixed clock | example | inner loop | none |
| `R3.AC2` | blocked, paused, `verify`, `test`; answer at 16:16, read at 16:17; question of another item and of none | wait line | value of the criterion: 1 min | example | inner loop | none |
| `R3.AC3` | questions to both audiences, with each `--for`; of a dropped item; not blocking | wait line, and absence of the question's text | worked example | example | inner loop | none |
| `R3.AC4` | requests in two repositories, a repeated one, one merge | wait lines | worked example | example | inner loop | none |
| `R3.AC5` | an assignment, an answer, a merge, a drop, a note and a read inbox, by the real commands | wait lines before and after each | invariant: only the settled wait is gone | example | inner loop | none |
| `R3.AC6` | the two logs of the check, with `hold`, `round.closed`, `state/closed`, both, `resume` | wait lines, and the lines of `R1` and `R2` | worked example | example | inner loop | none |
| `R3.AC7` | the same events with and without the scope; a blocked diagnostic | second line of the item, wait line | worked example | example | inner loop | none |
| `R3.AC8` | the cases of the check in both orders; a merged item dropped later; a dropped item with an unanswered question; an item merged after a delivery, with no new round step; the two logs with equal states, one with the delivery before `verify` was closed and one after | wait line | value of the criterion: 1 min, not 5 h 11 min; for the two logs, a wait and none | example | inner loop | accepted change 1 |
| `R4.AC1` | damaged question; cut last line | all lines of Health, the other sections | worked example | example | inner loop | none |
| `R4.AC2` | a file in place of the folder; no permission; no folder | resources in the text and on the page, attention in the text, on the page and in the JSON | worked example | example | inner loop | accepted change 2 |
| `R4.AC3` | agents `unknown`, `?`, working and free; Core not reachable | count on the page | value of the criterion: 1 and 2 of 4 | example | inner loop | none |
| `R4.AC4` | worktree without a link, with an empty and a broken one, inside another repository; both phases; repaired; missing; an unreadable `HEAD` of an item with no code review | attention line, and none for the last two | worked example | example, with local Git | inner loop | accepted change 3 |
| `R5.AC1` | the six logs of the check, two folders on one page, markup in a repository name | lines of the page without tags, and of the text | reference: the text, whose lines the other rows prove | differential | inner loop | accepted change 4 |
| `R5.AC2` | the eight widths, the longest names | edges and overlaps of the elements in a browser | invariant: inside the panel, none over another | manual, because layout exists only in a browser | manual | accepted change 5 |

- `R3.AC8`, controllability: a proof that writes only logs in which the last event settles the last item would pass with the time of the last event. Change: the design states the condition as a function of the events up to a point and of their state (The moves), and the Verification Plan adds the merged item that is dropped later, both orders, and the two logs with equal states. Accepted.
- `R4.AC2`, controllability: a folder without permission is readable for root. Change: the file in place of the folder is the case that always runs, and the other one says when it did not run (Verification Plan). Accepted.
- `R4.AC4`, controllability: a test folder outside any repository hides that `git` goes up to an outer one. Change: the fixture is inside another repository, and `movedAfterReview` compares the top folder (Unknown in the other sections). Accepted.
- `R5.AC1`, oracle: two renderers would be compared with each other, and a mistake in the shared data would pass. Change: shared lines, with their words proved in the text by hand-written values, and the page compared with the text (Lines and names). Accepted.
- `R5.AC2`, observability: `overflow-x:hidden` hides an overflow from the scroll width of the page. Change: measure the edges of each element (Verification Plan). Accepted. No Walden proof covers this criterion in full. The Go test covers the names in full and the style rules.
- A browser as a test dependency, to give `R5.AC2` a proof: rejected. `C2` allows no new dependency, and a proof that skips without a browser would pass while checking nothing.

Every symbol that changes is exercised today: `movedAfterReview` by the tests of `factory-status` R6, the resources by those of R5, the page and `Age` by those of R10. No characterization proof is needed. The search was for the names of those functions and criteria in the test files of `internal/status`, `internal/web` and `internal/cli`.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | Facts from the log; The section. Tests of the text, and Core in four states |
| `R2` | Facts from the log; The section, with the three texts of the integration. Tests with hand-written numbers |
| `R3` | The moves; the replay for `R3.AC8`. Tests on logs, in both orders, and with the real commands |
| `R4` | Unknown in the other sections; the damaged log in The section. Tests that provoke each failure |
| `R5` | Lines and names; The page. Comparison of page and text; measurement in a browser |
| `NFR1` | Lines and names, with the rows that keep every count exact and every line within 100 characters. Tests of the widest lines and of the rows, and at most three lines for an active item |
| `NFR2` | `Health` gets events, state, close marker and clock, and nothing else. Read-only test with the log lock held |
| `NFR3` | The words of The section, and the page without a colour for a state. Test of the exact lines |
| `C1` | `json:"-"` on the new fields, and the unchanged `web.Reader`. Test of the 13 keys, present header tests |
| `C2` | the Go standard library, no new event, field, file or command |
| `C3` | Shared files and merge order |
| `C4` | The other texts, with their test |
| `C5` | Verification Plan, "Existing contracts" |
