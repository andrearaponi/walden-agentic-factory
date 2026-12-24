---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-24T14:39:24Z
last_modified: 2026-12-24T14:39:24Z
approved_fingerprint: sha256:2238a1af2d7e3a61783516af9b0d5905f5d6933bb464ce05639121a8f083bb14
source_requirements_approved_at: 2026-12-24T14:04:02Z
source_requirements_fingerprint: sha256:420da5dc87368a4623f347f3b38a53ff6e334167b10911776699f2e150475869
---

# Feature Design

## Architecture

One reading of the round gives one more value, `Progress`, and the page draws it. Nothing is stored, and nothing runs between two readings.

```text
status.Read (one clock, one reading of the log, of Core and of the locks)
  |-- Data as today: agents, items, questions, resources, Health
  '-- only with Options.Progress, which the page alone sets:
        readProgressFiles   task documents, files of the held locks     (the only new file access)
        progressFacts       log + agents + those files + clock -> *Progress   (pure)
web.Page
  '-- renderProgress        the part before the sections, and a second row for each item
```

### Parts

| Place | What it gets |
| --- | --- |
| `internal/round/activity.go`, new | `Activities(events, state)`: the activities of the items and of the round, with their spans of recorded wait. `Remaining(net, earlier)`: the estimate of one activity |
| `internal/round/project_estimate.go`, new | `LastProjectEstimate(events)`: finds the last estimate note and reads its first line |
| `internal/herdr/explain.go`, `internal/status/core.go` | `ShortCause`, and the line that copies it into `Agent` |
| `internal/round/locks.go` | `ReadHold(lockDir, name)`: root, worktree, PID, process group and start of a held lock. The present functions stay |
| `internal/status/progress.go`, new | the types of `Progress`, and `progressFacts`, which decides every state, count, reason and name |
| `internal/status/progress_files.go`, new | `readProgressFiles`: the task documents and the held locks |
| `internal/status/status.go` | `Options.Progress bool`, `Data.Progress *Progress` and `Item.Progress *ItemProgress`, both `json:"-"`, and one call after the one of Health |
| `internal/web/progress.go`, new | the words and the markup |
| `internal/web/page.go` | two calls, the state under the step chip, the style. The script does not change |
| `internal/cli/view.go` | its reader becomes a function, `viewReader`, and sets `Options.Progress`. This is the reader that `factory view` gives to the page. The default one in `internal/web/server.go` is not used by the program and stays as it is |
| `README.md`, `references/running.md`, `SKILL.md` | the text of `C5` |

`factory status`, its JSON and `factory serve` do not set the option, so they open no new file and print what they print today. With the option off, or with data that has no `Progress`, the page has no such part, so the present tests of `internal/web` see the page that they know. Those of `internal/cli` read the page of the command and will have Progress in it. Nothing that they ask of the page is broken by it, by reading them: one forbids the words `nobody is working` when Core cannot be reached, and so does `R2.AC3`.

### Activities and their time

`Activities` folds the valid events once, in order.

| Event | Effect |
| --- | --- |
| `item.assigned` | starts an activity. With the same kind of step as the open one of that item, or of that round step, it goes on with it and ends its stop. With another one, the open one ends as replaced |
| `step.blocked`, `step.paused` | starts a stop, unless one is open |
| `step.done` | ends the activity of its step as closed |
| `review.round` | ends the open review step of its item as closed. Without an item it ends `integration`: the event names no step |
| `item.dropped` | ends it as dropped |
| `round.hold`; `round.resume`, `round.closed` | starts, and ends, a hold of the round |

The *kind* of a step is its name, and for the review steps `round0`, `review` and `delta` also what it reads, `on`. The log allows `on` elsewhere, and there it makes no difference.

An activity has its first assignment, its end, and its waits: the stops and the holds inside it, merged where they overlap. *Elapsed*, *wait* and *net* come from exact times. Whole minutes, rounded down, are taken only for a comparison or a text. A sum adds exact times first. A time that lies after the reading counts as zero. If a time that an activity needs cannot be read, all its times are unknown and it serves no estimate: the form of the log lets a month 13 through.

`Remaining` takes the net minutes of the open activity and those of the closed ones of the same kind. It keeps the longer ones and subtracts. With three or more it gives the smallest, the largest, the middle and their number. Because the comparison is in whole minutes, the smallest is at least 1 min. Otherwise it gives the reason: how many are closed, and how many of them took longer. A replaced or dropped activity is not closed, so it is no basis, but it is in the sums of the detail.

### States, owners and obstacles

There is no second model of the round. `progressFacts` asks the functions that Health already uses.

| Fact | Source |
| --- | --- |
| state of an item | the table of the requirements, first line that applies, with `round.OpenMerges`, `round.Reported`, the phase, the open step and the unanswered blocking questions |
| who can move an item on (`R2.AC5`) | `round.Moves` for that item, plus the holder of a step that is open and neither blocked nor paused. At rest nobody |
| last result | `healthItem(...).Result`, in the words of `resultParts` |
| what holds the project up (`R3.AC7`) | first the moves of `round.Moves` that are a question, then those that are a stopped step, each kind in the order of `Moves`, then the items whose state is not started. `Moves` already leaves out the stopped step of an item with a question, and an item with a question is not in that last state, so one obstacle counts once |
| what the last code review left (`R1.AC3`) | `round.LastVerdict`, and those of its findings and of the earlier ones that are still open. The findings of a later round 0 are not among them: the counts of the rounds give how many findings the track had at that review. The steps closed after it are named |
| delivered round, counts | the states of the items |

An item is counted as part merged when its phase is `integrated` or `delivered` and a merge request is still open. Progress gives that number next to the integrated ones.

### Agents and background commands

`progressFacts` counts working and unknown agents as the head of the panel does. The holder of an open step has one of these words: `working`, `free`, `blocked`, `error`, `not running`, `unknown`.

The Agents section explains a refused worker with a sentence that contains the address of its terminal, and `R4.AC3` keeps addresses out of Progress. So Progress gives the first word of that section, `?` or `not running`, and the cause in a short form. `herdr.ShortCause(condition)` stands next to `Cause` in `internal/herdr/explain.go`, which stays the only place with these words, and names neither the worker nor its address:

| Condition | Short form |
| --- | --- |
| kept | keep is set on its terminal |
| lost | its program was lost |
| replaced | the program in its terminal is not the one that was registered |
| unverified | its terminal could not be verified |
| ended, with keep set | its program has ended and the record is kept |

It is empty exactly when `Cause` is. `Agent` gets it as a field outside format 1, next to `Cause`. For a name that another terminal has taken it says `not running: another agent has its name`. It never says `working` for any of them.

<!-- assumed: "the words of the Agents section" in R2.AC2 are its status word and the cause, without the address, because R4.AC3 allows no terminal address (source: internal/herdr/explain.go) -->

A held lock is a background command of this round when its `root` file names this folder, compared as whole paths after links are resolved. The present word `this factory` looks for the path inside the owner line and also accepts a longer folder name, so Progress does not use it. That section keeps its words. A lock without a readable `root` is left to the section of the resources. Its item is the first one, not dropped, with the worktree that the file `head` names. Its age comes from the owner line.

`ReadHold` returns the PID and the process group, and `round.ProcessAlive` and `round.ProcessGroupAlive`, which exist, answer for these two numbers. Neither lists processes or sends a signal that has an effect. If the lock is gone between the listing and this reading, the command is left out.

### Task documents

One per repository, only for an item with a feature whose phase is `implementation`, `review` or `ready`: `.walden/specs/<feature>/tasks.md` in its worktree.

1. The feature has to be one plain folder name.
2. The path with all links resolved has to be the resolved worktree plus those four names. So no link inside the worktree is followed, and nothing outside it is read.
3. The file is opened read-only, without following a link and without waiting, which matters for a pipe. It has to be a regular file of at most 1 MiB, and at most that much is read.
4. A task is a line `- [ ] 1. Title` or `- [x] 1.1 Title`, with no indent or one of two spaces, outside a fenced block. A task that has subtasks counts by them.

Any failure, and a document without tasks, gives unknown for that repository.

### The project estimate

`LastProjectEstimate` walks the events from the end to the first note that has no item, is written by `assistant` and whose text begins with `project estimate:`. It reads the first line with one anchored expression. Upper and lower case make no difference in the whole line, `T`, `Z` and `to` included, so the times are put into capitals before `time.Parse`, which refuses 30 February. The result has the time of the note, a kind (`none`, `unreadable` or `given`) and up to three times. A note whose own time cannot be read is `unreadable`, because nothing can be shown to be later than it. The text of the note is not in it, so no later step can print it.

`progressFacts` compares it with the reading, in whole minutes, and gives `current` or the first reason of `R3.AC5`. For a closed or delivered round it gives only that word.

### The page

Progress is the first block of the panel, over its whole width. The order below is the reading order.

| Row | Facts |
| --- | --- |
| Items | integrated of how many, delivered, left, with a merge requested, part merged; dropped and reported apart |
| Round steps | the three words, and a `details` with their sums when at least one was ever given |
| To answer | the numbers for the operator, then for the assistant, with the words about the title and the lamp |
| Working now | each working agent with its open steps, or the words of `R2.AC3` |
| Background | each command, or none, or unknown |
| In the way | the first obstacle and the number of the others |
| Project | the estimate or the reason |
| Open steps | a table: step and item, holder and state, elapsed and wait, time left or why there is none |

The open steps stand in a fixed order: those of the items in the order of the log, then those of the round as `board.RoundStepNames` lists them.

From 1025 px the first seven rows stand in two columns, and the table below them takes the whole width. Below that they stand in one column, and the table uses the present rules for narrow windows.

In Items the present row keeps its cells. The state stands under the chip of the step. The other facts are in a second row of the same item, of one cell: last code review, tasks, last result when the next step is not given, who can move it on, and a `details` with the sums, the last result and the task titles. An approved test holds the exact text of the present Detail cell, so nothing is added there.

- Each `details` has an id from the place of its panel and the place of its item in the log: `f0-steps`, `f0-item-3`. Items are only ever added at the end of the log, so an id stays with its item, and two rounds on one page never share one. The present script opens those again after a refresh. A summary names its item. It is the browser's own element, so it works with the keyboard.
- A check mark is `<span aria-hidden="true">` after the word.
- All text goes through `esc`. No rule of Progress hides, cuts or keeps text on one line, and long names break.

**The first window.** At 1440 by 900 the present page uses about 283 px before the first block, by its style: head 67, margin 32, plate and edge 101, counts 83. That leaves 617. Progress needs about 485 for the scene of `R4.AC4`: heading and padding 84, two columns of at most 12 lines 230, and the table 170.

The table has a padding of its own, .25rem above and below, because the .68rem of the present tables would make it 238. A row of the scene is then one line of 28 px, five of them under a head of 29. One line is enough because the block has 1285 px inside, the columns take 18, 26, 27 and 29%, and the longest texts are short: `about 15 min left, 2 to 40 (estimate from 4)` and `1 h 30 min, of which 44 min recorded wait`. A holder and its state have room for 40 characters. A refused worker takes more lines, and the scene has none. This is arithmetic on the style, not a measurement. If the measurement does not confirm it, spacing gives way, and no fact does.

### Files shared with other items

The integration order is `herdr-observers`, `factory-health`, `active-supervision`, `launch-safety`, then this feature.

| File | Also changed by | What to expect |
| --- | --- | --- |
| `internal/web/page.go`, `internal/status/health.go` | `herdr-observers`, `factory-health` | already in this branch. `health.go` is only read |
| `internal/status/status.go` | `active-supervision`, `launch-safety` | they replace the test for a closed round in one line. This feature uses the variable that line sets, and adds its call further down |
| `references/running.md` | `active-supervision`, `launch-safety` | a paragraph of its own after Health |
| `README.md` | `launch-safety` | a sentence where the page is described |
| `SKILL.md` | `active-supervision`, `launch-safety` | one clause in the paragraph on the status, which neither changes |

The other two are merged first, and this feature takes their text as it is.

## Options Considered

| Option | Verdict |
| --- | --- |
| **A value of the reading, drawn by the page** | chosen. One clock and one reading for every fact, no new contract, and the rules can be tested without a page |
| More lines in Health | rejected. Health is in the text of `status` too, which must not change, and it never uses Core |
| New fields in `status --json`, and a script that draws them | rejected. Format 1 stays, and the page would need more script than the refresh |
| A telemetry backend or a store of its own | rejected by the operator. The log has the times, and the page has to work with telemetry off |
| Always computing Progress | rejected. `factory serve` and `factory status` would open task documents that they never show |
| Adding the facts to the present Detail cell | rejected. An approved test holds its text |
| `walden status` for the tasks | rejected. It is one process for each repository at each refresh |

## Simplicity And Elegance Review

- Two pure functions carry the new rules, `Activities` with `Remaining` and `LastProjectEstimate`. Everything else asks what Health already asks.
- File access is in one place, and the decision is in another. That is also what makes the proofs cheap.
- No new package, command, option, setting, event, route, script or dependency.
- The first draft gave each item row its own elapsed time and estimate. They are only in the table of the open steps now, because Health already has the age of the step and the same number would stand in three places.
- The log is folded once more for the activities, and `Moves` is asked once more. For a log of some thousand events, read every twenty seconds, sharing the results with Health would save little and would tie the two together.

## Failure Modes And Tradeoffs

| Case | What happens |
| --- | --- |
| A damaged line in the log | `Progress` has only the agents and the commands, without steps and item names, and the words with `factory log verify`. `Item.Progress` is nil |
| Core not reachable | who works and the states of the holders are unknown. Times, estimates and commands stay |
| The lock folder cannot be listed | the commands are unknown. The present attention line stays |
| A PID or group number that another program has taken since | the page says that the process is there. It cannot tell. It never says that the command advances |
| A lock without `root`, or in the moment of being written | not a background command in Progress. The section of the resources shows it |
| A task document that changes while it is read | the numbers of that moment, and right at the next reading |
| A box that is checked although its proof no longer holds | the words say checked off, not verified |
| A note with a wrong line | Progress says that it cannot be read. The writer is not told by the command |
| A very full round | the page grows downwards |
| A refresh while the keyboard is on a summary | the detail stays open, and the focus is lost, as today. The script does not change (`C3`) |

**Accepted.** The state of the page is as old as its last reading. The estimate of an activity is wide, and it says from how many cases it comes.

**Open.** Whether the scene of `R4.AC4` fits, and the layout at the eight widths, is not measured. See the plan below.

## Verification Plan

Go 1.22, standard library, tests in the packages that change. Logs are written by hand with a fixed clock, as in the tests of Health. Core is the fake one of the repository. No test listens on a port, except one loopback collector that has to stay without a request.

| Layer | What it proves |
| --- | --- |
| `internal/round` | activities, waits and estimates on the worked examples of the requirements; the estimate note, readable and not |
| `internal/status` | states, owners, counts, reasons and commands for one distinguishing case each; the task documents in a temporary folder; no change of text and JSON |
| `internal/web` | words, order, marks, ids, escaping and private markers on the page made from a real reading |
| Browser, by hand | the first window, the eight widths, the keyboard and the refresh |

**What a proof looks at.** The page that the handler returns for a synthetic round, not the fields of `Progress`, wherever the criterion says what the operator sees. One test in `internal/cli` goes through `viewReader`, the page and a recorder, with no port: `/` has Progress, and `/status.json` has nothing of it. Without it a page that never sets the option would pass every other proof. The tests of the inner functions are for the many cases of one rule.

**The browser part has no Walden proof.** Layout exists only in a browser, and `C1` allows no dependency on one. As for `factory-health#R5.AC2`, it is measured by hand and recorded with the browser and its version, the commit, the numbers and what was not measured. It is measured in an isolated place, with the start and the end of the browser checked before the run, once after the implementation and once on the integrated tree:

- the scene of `R4.AC4` at 1440 by 900, with a current estimate and with one that is no longer valid: the lower edge of each named fact is at most 900;
- the fuller round: every fact is there, none is covered or cut, and the page does not scroll sideways;
- the eight widths of `R4.AC5` with its long names, no item, and two rounds: no overlap and no sideways scroll;
- each kind of `details` opens and closes with the keyboard, and stays open after one refresh, with two rounds on the page.

The pages for it come from the tests of `internal/web`: with `PROGRESS_PAGES` set to a folder, the tests of the scenes also write their page there. Without it they write nothing. The refresh needs `factory view` on a synthetic round.

**Regressions.** The approved tests of `factory-status`, `factory-health` and `herdr-observers` stay as they are and run at integration, together with `tests/lint.sh`. Those that read the page of the command are in `core_status_test.go`, `health_test.go`, `observers_window_test.go` and `observers_privacy_test.go` of `internal/cli`.

### Testability Matrix

Review of the drafted design. Language: Go 1.22, which has no virtual clock in its test library; `Options.Now`, `Options.Zone` and `Options.Herdr` exist. Footprint: the files of the table of parts, `internal/round/progress.go`, `internal/round/merges.go`, `internal/status/health.go`, `internal/status/core.go`, `internal/herdr/explain.go`, `internal/board/apply.go`.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | logs with the items of the check, one in two repositories, none | Items row of the page | numbers of the criterion | example | inner loop | none |
| `R1.AC2` | one item for each line of the table | state under the chip, cell `Waiting for` | words of the table; the cell without the feature | example | inner loop | none |
| `R1.AC3` | reviews with a major, with minors, clean, then later steps, a later round 0 | second row of the item | words of the criterion | example | inner loop | none |
| `R1.AC4` | round steps closed, closed by a review, blocked, never given, given again | row Round steps, and no line in Open steps for a closed one | words of the criterion | example | inner loop | none |
| `R1.AC5` | a document with subtasks, a fenced box, a box in a text; one more checked | second row, two readings | 4 of 9, then 5 of 9 | example | inner loop | none |
| `R1.AC6` | temporary folder: each failure of the check, a pipe, a link in the middle | second row, the rest of the panel | unknown, never 0 | example | inner loop | none |
| `R1.AC7` | every state, clean and unclean reviews | page with the marks taken out | same words; a mark only where the criterion has one | example | inner loop | none |
| `R2.AC1` | questions 40 and 76, one alone, none, two rounds | row To answer; title, lamp, counts, section | the page without the option | differential | inner loop | none |
| `R2.AC2` | fake Core: each status, each of the five conditions, a taken name, unreachable | table Open steps, and the Agents section of the same page | the status word of that section, and the table of short forms | example | inner loop | oracle: the words of `R2.AC2` and `R4.AC3` |
| `R2.AC3` | working with none, two or a round step; nobody; one unknown; no Core | row Working now | words of the criterion | example | inner loop | none |
| `R2.AC4` | lock folders with this root, a longer one, dirty, no time; the PID and the group of the test itself, and 2147483647, which no system gives | row Background | 44 min and the three words | example | inner loop | none |
| `R2.AC5` | one item for each case, held, closed | second row of the item | names of the criterion | example | inner loop | none |
| `R2.AC6` | a file in place of the folder, no read permission, no folder | row Background | unknown, unknown, none | example | inner loop | none |
| `R3.AC1` | the logs of the check, an open `verify` | table Open steps | 1 h 30 min and 44 min, 30 min | example | inner loop | none |
| `R3.AC2` | closed `design` of 8, 12, 20, 30, 50 min; a hold; other steps | table Open steps at two readings | 15, 2 to 40, 4; 18, 8 to 38, 3 | example | inner loop | none |
| `R3.AC3` | too few, longer than all, two of 12, each way of being held up | table Open steps | words and numbers of the criterion | example | inner loop | none |
| `R3.AC4` | notes of the check, two readings an hour apart, another agent, on an item, a signal, second line | row Project | the four times | example | inner loop | none |
| `R3.AC5` | one log for each reason, two at once, 12:00 and 12:01, unreadable lines | row Project | words and order of the criterion | example | inner loop | none |
| `R3.AC6` | the logs of the check for an item and for the round steps, with one `integration` closed by a step and one by a review | `details` of the page, their ids | sums of the criterion | example | inner loop | observability: open again after a refresh |
| `R3.AC7` | each obstacle, several, a step that stopped before a question was asked, one question that stops its step, all merged, all steps closed | row In the way | words, order and count of the criterion | example | inner loop | none |
| `R4.AC1` | a damaged line, a cut one, a month 13 | page and rows of Items | the rows without the feature; `factory log verify` | example | inner loop | none |
| `R4.AC2` | the same round with and without the option, telemetry on, off and unanswered | list of started programs, calls to the fake Core, requests, files of the folder | the reading without the option | differential | inner loop | observability: which files are opened |
| `R4.AC3` | a marker in each private place, one in each shown name | Progress and the added parts | no marker; the names escaped | example | inner loop | none |
| `R4.AC4` | the scene, the fuller round | words on the page; edges in a browser | every fact there; 900 px | manual, because only a browser has edges | manual | observability: layout |
| `R4.AC5` | eight widths, long names, none, two rounds | style and names in full; overlaps in a browser | no rule that cuts; no overlap | manual, because only a browser has layout | manual | observability: layout |

- `R2.AC2`, oracle: the sentences of the Agents section contain the address that `R4.AC3` forbids. Change: `herdr.ShortCause`, in the file that holds the long form. The words come from the approved design of `herdr-observers`. The test also asks that both forms are empty for the same conditions. Accepted.
- `R3.AC6`, observability: whether a detail is open again exists only after the script has run. Change: none in the product. The test checks that ids are present, unique and equal in two readings with one item more, and that `Script` has not changed. The refresh itself is in the browser part. Accepted.
- `R4.AC2`, observability: nothing records which files a reading opens. Change: file access only in `progress_files.go`. A test reads the imports of all new files, as `internal/board/board_imports_test.go` does. It refuses `os/exec` and `net` in every one of them, and `os` and `syscall` in all but `progress_files.go`. A second one puts a `git` that writes down its calls first in `PATH`, and compares the calls of the two readings. Accepted.
- `R4.AC4`, `R4.AC5`, observability: edges and overlaps. Change: the tests write the pages of their scenes when `PROGRESS_PAGES` is set, so that the measured page is the proven one. Accepted. A browser as a test dependency: rejected, because `C1` allows none and a proof that skips without a browser would pass while it checks nothing.

`R4.AC4` and `R4.AC5` have an automatic part, the presence of the facts and the rules of the style, and a part that no Walden proof covers.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | States, owners and obstacles; Task documents; the rows Items and Round steps, the state under the chip, the second row |
| `R2` | Agents and background commands; `round.Moves`; the rows To answer, Working now and Background |
| `R3` | Activities and their time; The project estimate; the table Open steps, the rows In the way and Project, the details |
| `R4` | Failure modes; file access in one place; The page; the browser part of the plan |
| `NFR1` | One call inside `status.Read`, with its clock; the time and the warning of the page do not change |
| `NFR2` | Task documents, point 3; one line for each kind of step in the details |
| `NFR3` | `Remaining` gives its number of cases and its range; the estimate of the project has its writer and its times |
| `NFR4` | Every state is a word, and a mark repeats it. A test takes the marks out and compares |
| `C1` | Parts: no new package, option of a command, event or setting. `Options.Progress` is a field of the program |
| `C2` | States come from the functions of `internal/round` and Health; Files shared with other items |
| `C3` | Handler, headers and script do not change. The hash of the style follows the style, as today |
| `C4` | The present Detail cell and rows stay; Regressions |
| `C5` | The three guides in the table of parts. A test takes the three commands out of `references/running.md` and gives their text to `LastProjectEstimate`, which has to read each as its form |
