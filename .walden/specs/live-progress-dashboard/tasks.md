---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-24T15:09:50Z
last_modified: 2026-12-24T15:33:28Z
approved_fingerprint: sha256:98d7c0d80d384fc902fdb80d3e32c52a1a51ce33ea4de59a54bcb75043fc9e08
source_design_approved_at: 2026-12-24T14:39:24Z
source_design_fingerprint: sha256:2238a1af2d7e3a61783516af9b0d5905f5d6933bb464ce05639121a8f083bb14
---

# Implementation Plan

The approved requirements hold the words and the numbers of every check, and the approved design holds the parts, the sources of each fact and the order on the page. Take them from there. No command, option of a command, setting, event, field of an event, stored file, JSON key, route, script or dependency is added. `CHANGELOG.md` is not edited here.

**Settled after the design.** These change no criterion.

1. *The merge that comes first.* Before task 1 the reviewed branch of `launch-safety`, at `93df46fbbd64e071ee2ea8db1769c220d492cdfa`, is merged into this one with a merge commit. It already has `active-supervision` and `factory-health`. After it, look at three things: `Read` in `internal/status/status.go` asks `round.Closed` in the line that sets `closed`; in `references/running.md` the paragraph on `bin/factory pending` stands after Health; `Moves`, `OpenMerges`, `Agent` and the end of `Read` are as the design describes them. On a conflict, or when one of these is otherwise, stop: the design is then the document to correct.
2. *The condition of an activity's estimate.* The head of that column reads `Time left, if it goes on like the earlier ones`. Below 1025 px the head is hidden, so the label of the cell has the same words. The cell keeps the short text of the design. It is the same for a free, a lost and an unknown holder.
3. *Words as well as numbers.* The tests of `R3.AC1`, `R3.AC2` and `R3.AC4` compare the words too: elapsed, and never work, active or CPU in the time cells; the condition of point 2; that the assistant gave the estimate of the project, when, until when it is valid, that it is an estimate and no measure, what its end is, and that the delivery comes after it.
4. *What a new file may import.* A list for each new file, as in `internal/board/board_imports_test.go`, and not a list of what is forbidden:

   | File | May import, besides the standard packages for text, numbers, sorting and time |
   | --- | --- |
   | `internal/round/activity.go`, `internal/round/project_estimate.go` | `encoding/json`, `internal/board` |
   | `internal/status/progress.go` | `internal/board`, `internal/round` |
   | `internal/status/progress_files.go` | `errors`, `io`, `io/fs`, `os`, `path/filepath`, `syscall`, `internal/board`, `internal/round` |
   | `internal/web/progress.go` | `internal/status` |

   The packages for text, numbers, sorting and time are `bufio`, `bytes`, `cmp`, `fmt`, `maps`, `math`, `regexp`, `slices`, `sort`, `strconv`, `strings`, `time`, `unicode` and `unicode/utf8`.
5. *Reading a task document.* Opening and checking are two functions of `progress_files.go`. `openTasks` resolves the path, compares it with the resolved worktree plus the four names, and opens it with `O_NOFOLLOW` and `O_NONBLOCK`. `sameTasks` then asks, before the first byte is read, that the open file is regular, that the path still resolves to the same place, and that the file there is the open one. A parent folder that became a link between the two gives unknown. It also takes the size from the open file and refuses more than 1 MiB. At most 1 MiB is read, and no byte beyond it.
6. *The numbers of a lock.* `ReadHold` takes a PID from 1 and a process group from 2, both up to 2147483647, written in decimal digits. Any other value is unknown and is never asked about: a group of 1 or less would ask about every process. `ReadHold` only reads the lock and asks nothing. The two questions send signal 0 to that one number, which has no effect. No processes are listed. No page of a test has a lock with a number outside these limits, and no mutation makes one be asked about.
7. *What has no Walden proof.* `R4.AC4` and `R4.AC5` are in no `covers`, so `walden trace` lists them as criteria without a proof. Layout exists only in a browser. The tests of task 6 prove the facts and the rules of the style, and "The layout" below says how the rest is measured. `C2` and `C4` are in no `covers` either, and the code review checks them by reading. For `C2`: the next move, the last result, the open findings and the closed round come from the functions that Health uses, and no rule of theirs is written again. For `C4`: the diff changes no line of an existing test, expected result, proof command or earlier specification.

**Tests.**

- They go in new files: `activity_test.go`, `project_estimate_test.go` and `hold_test.go` in `internal/round`, `short_cause_test.go` in `internal/herdr`, and `progress_test.go` in `internal/status`, `internal/web`, `internal/cli` and `internal/setup`. They use the helpers that their packages have. No harness is built.
- The tests that carry the name of a criterion read the page: a log written by hand, the fake Core, a fixed clock, `status.Read` with the option, the handler of the page and a recorder. A small helper in `internal/web` writes an event with its time, writer and text, and folds the log first, so that a log that the board refuses fails the test.
- Expected words, numbers and times are literals, taken from the acceptance checks. None comes from the code under test.
- A reading starts `git` as it does today, and waits for it. The commands of `TestProgressWalk` run inside the test and do the same. Nothing else is started, no process gets a signal that has an effect, and no test uses a real Core, a browser or a session archive. The only port is that of one loopback collector in task 6, which has to stay without a request and ends with the test.
- `TestProgressR2AC4` needs a test process in a process group of its own, with a number above 1. In a container where the test is in group 1 it fails and says so. It does not skip.
- A case that cannot run where the test runs, such as a file without read permission for root, is named in the test log and never skips the test. The proofs count the tests that passed.
- A duration written in a test has the mark `// clock-bound` on its line.

**Where things run.**

- *In a separate Linux place*, which has a process space of its own, and never on the machine itself: every whole package, every test that was there before, every script in `tests/`, lint included, and every mutation. The assistant runs them.
- *A browser, and a `factory view` that is started for it*, run in an isolated place, as the design has it. That is a browser which is already installed, with a home, a profile and a working directory of its own that are thrown away, and with no network but the private loopback. No real profile and no real worker is used. Before any use the assistant checks how each of the two is started, whose processes they are, their time limits, how they end and what is cleaned up. No signal goes to a process group whose leader has been reaped.
- *The proofs of the tasks* run only the new tests that they name, anchored. They run where the assistant has cleared them, one at a time.

**The order.** Task 1 goes all the way once, from the log through the reader of `factory view` to the page. Each later task adds rows to what is there. A row that a later task brings is absent until then, and is never shown empty.

**Before the item is ready,** the assistant runs once, in the separate Linux place and never on the machine itself, `go test` on `./internal/board`, `./internal/herdr/...`, `./internal/round`, `./internal/status`, `./internal/web`, `./internal/view`, `./internal/serve`, `./internal/telemetry/...`, `./internal/cli` and `./internal/setup`, and `gofmt -l .`, `go vet ./...`, `tests/lint.sh`, `tests/lint.test.sh` and the guard of the clock marks, which is the third proof of task 7 of `event-log`. The approved tests that read the page of the command are in `core_status_test.go`, `status_test.go`, `health_test.go`, `observers_window_test.go` and `observers_privacy_test.go` of `internal/cli`. No existing test, assertion, expected result or proof command changes (`C4`). The end-to-end command is `go test -v -count=1 -run '^TestProgressWalk$' ./internal/cli`. The whole suite runs at integration and is the proof of no task here.

**The layout (`R4.AC4`, `R4.AC5`, and the keyboard and the refresh of `R3.AC6`).** It is measured after task 6, and again on the integrated tree, in a real browser, in the isolated place that "Where things run" describes and after the check that it asks for.

- The pages are those that the tests of `internal/web` write when `PROGRESS_PAGES` names an existing folder. Nothing is written without it.
- At 1440 by 900, the scene with a current estimate and with one that is no longer valid: the lower edge of each fact that `R4.AC4` names, against 900. The fuller round: each fact is there, and none is covered or cut.
- At 375, 704, 705, 1024, 1025, 1120, 1121 and 1440 pixels, with the content of `R4.AC5`: for each element of Progress and of the added rows, its left and right edge against those of the panel, its scroll width against its own width, and whether its text overlaps another. The scroll width of the page alone proves nothing, because `body` hides it.
- As a control, the same measure on a copy whose Progress does not let long names break: it has to report them.
- With `factory view` on two synthetic rounds: each kind of detail opens and closes with the keyboard, and one that is open is open again after a refresh.
- The record has the browser and its version, the commit, the numbers, and what was not measured. If the scene does not fit, spacing changes, and no fact goes.

**For the code review.** The review reads the page once as the operator would, in the scene, and judges the mutations that each task names. They are tried only in the separate Linux place.

- [x] 1. Show in `factory view` what is done and what is left
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R1.AC4`, `R1.AC7`, `NFR1`, `NFR4`, `C2`, `C4`
  - Design: Parts, States, owners and obstacles, The page
  - Add `Options.Progress`, `Data.Progress` and `Item.Progress` to `internal/status/status.go`, and `internal/status/progress.go` with the states, the counts, the round steps and the last code review. Turn the reader in `internal/cli/view.go` into `viewReader`, which sets the option. Add `internal/web/progress.go`, and in `internal/web/page.go` the block before the sections, the state under the chip, the second row and the style.
  - `TestProgressView`, in `internal/cli`: the reader that the command builds, given to `web.New`, with a recorder and no port. `/` has Progress and `/status.json` has the 13 keys of format 1 and no word of it.
  - `TestProgressR1AC1`: the counts of the check, a diagnostic that has reported, a merge requested, every item integrated and nothing delivered, no item, and the item with two repositories, where the number of open merges stands next to the integrated ones.
  - `TestProgressR1AC2`: one item for each word of the table of states, `delivered` and `integrated`, and `open`, `blocked` and `paused` among them, in one log, then the three that change: merged, given back and corrected; requested again; a new assignment that voids a request. For each of them the present cells of the row are those of the page without the option. The last result of an item whose next step is not given: tasks approved, `design` closed, `implementation` closed.
  - `TestProgressR1AC3`: no review, a major, the correction after it, two minors, a clean one, and then a `design` and `fixes` closed later, both named, before a merge and after it. A clean round 0 is no code review. A round 0 with a blocker that follows a clean code review leaves what is said of the code review as it was.
  - `TestProgressR1AC4`: closed, closed by a review, blocked, paused, never given, and given again. The word passed is not in the row.
  - `TestProgressR1AC7`: the marks are where the criterion has them and nowhere else, each hidden from a screen reader. Without the marks and the classes, the text of the page is the same and names every state.
  - Mutations for the review: leave the option out of `viewReader`; put the phase before the open merge request; count a dropped item; take the findings of a later round 0 for those of the code review; give a closed round step a mark. Each fails a test above.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestProgress(View|R1AC1|R1AC2|R1AC3|R1AC4|R1AC7)$' ./internal/web ./internal/cli | awk '{print} /^--- PASS: TestProgress(View|R1AC1|R1AC2|R1AC3|R1AC4|R1AC7) /{if(!seen[$3]++)n++} END{exit n!=6}'"]
      expect_output: "--- PASS: TestProgressView ("
      covers: ["R1.AC1", "R1.AC2", "R1.AC3", "R1.AC4", "R1.AC7", "NFR4"]

- [x] 2. Show the tasks that are checked off
  - Requirements: `R1.AC5`, `R1.AC6`, `NFR2`
  - Design: Task documents
  - Add `internal/status/progress_files.go` with the reading of the task documents, as point 5 has it, and the numbers in the second row of an item.
  - `TestProgressR1AC5`: nine tasks with four checked give 4 of 9 with the words checked off and not verified, then 5 of 9 at the next reading. Subtasks count in place of their task. A box in a fenced block, one in the text of a task and one without a number do not count. Two repositories have a number each. An item in `implementation`, one in `review` and one in `ready` have theirs. An item in `design` and one without a feature have none.
  - `TestProgressR1AC6`: each failure of the check, a feature name with a slash and one of two dots give unknown and no 0, and the rest of the panel is that of the same round with a good document. A link in place of the document, and one in place of each folder above it, point at a document outside with a marker in its title: the marker is not on the page. A pipe in place of the document, which the test holds open for reading and writing and which has a document with 4 of 9 in it: unknown, and no 4 of 9 on the page. This goes through the whole reader and has a time limit. When it ends, or at the limit, the test closes its end, so that no reader and no writer goes on waiting.
  - `TestProgressTaskFile`, in `internal/status`: between `openTasks` and `sameTasks` the document is replaced, and in another case a parent folder becomes a link to one outside: both are refused before a byte is read. A pipe without a writer ends as unknown, inside a time limit, at which the test opens and closes the other end, so that no reader goes on waiting. A document of exactly 1 MiB is read. One that is a byte larger is refused by its size, with the position in the open file still 0. The part that reads the text, given a source that goes on after 1 MiB, takes 1 MiB and no byte more.
  - Mutations for the review: resolve only the last name; leave out `O_NONBLOCK`; let the reader leave out `sameTasks`; read one byte beyond 1 MiB; look at `implementation` alone; count a task that has subtasks; give 0 of 0. Each fails a test above.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestProgress(R1AC5|R1AC6|TaskFile)$' ./internal/status ./internal/web | awk '{print} /^--- PASS: TestProgress(R1AC5|R1AC6|TaskFile) /{if(!seen[$3]++)n++} END{exit n!=3}'"]
      expect_output: "--- PASS: TestProgressTaskFile ("
      covers: ["R1.AC5", "R1.AC6", "NFR2"]

- [x] 3. Show who acts now and what is in the way
  - Requirements: `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `R2.AC5`, `R2.AC6`, `R3.AC7`, `NFR4`, `C2`
  - Design: Agents and background commands, States, owners and obstacles, The page
  - Add `ShortCause` to `internal/herdr/explain.go` and copy it into `Agent` in `internal/status/core.go`. Add `ReadHold` to `internal/round/locks.go`, as point 6 has it. Add the rows To answer, Working now, Background and In the way, the table Open steps with its first two columns, and the name of who can move an item on.
  - `TestProgressShortCause`, in `internal/herdr`: the five short forms, word for word. For every condition the long and the short form are both empty or both not. No short form has the name or the address that the long one was given.
  - `TestProgressHold`, in `internal/round`: a whole lock; `root`, `head`, `group` or the time missing or not readable, each alone; a PID of 0, -1, 2147483648 and one of 30 digits; a group of 0, 1, -1 and 2147483648. Each of these numbers is unknown.
  - `TestProgressR2AC1`: the questions of the check, each alone, both and none. The title, the lamp, the counts and the section of the questions are the same text as on the page without the option, with one round and with two.
  - `TestProgressR2AC2`: a holder with each status of Core, in each of the five conditions, with a taken name, and with Core not reachable. The word is that of the Agents section of the same page, with the short cause. The step stays `open`, and `working` stands next to no refused holder. No address is in Progress.
  - `TestProgressR2AC3`: an agent that works without a step, one with a blocked step of `A` and an open one of `B`, one with `verify`, a free holder, nobody at work, nobody and one unknown, a kept worker that Core reports as working, and Core not reachable.
  - `TestProgressR2AC4`: a lock of 44 minutes with every agent free, inside the worktree of an item and outside of any. The PID of the test; 2147483647 with the group of the test; 2147483647 for both; 2147483647 without a recorded group, which has the words of the one before. The words for the three cases differ, and none says that the command ended or advances. A lock whose folder name only begins like this one, a dirty one, one without `root` and one without a time.
  - `TestProgressR2AC5`: each case of the check, with a blocked step whose holder works on another item, and a held and a closed round, where nobody is named. The reason of the block and the text of the question are not in the added row.
  - `TestProgressR2AC6`: a file in place of the lock folder, a folder without read permission, and no folder.
  - `TestProgressR3AC7`: each obstacle alone; several, with a step that stopped before the question was asked; `A` blocked with question 40, and a `queued` item with it, each counted once; a round question; a blocked `test` and a blocked `verify` after the last merge; the three round steps closed, one of them with failures; only a merge requested; a held round, which names nobody. The three words for nothing known, for closed steps and for the delivery still to come.
  - Mutations for the review: take the obstacles in the order of `Moves`; use the words `this factory` for a lock; let `ReadHold` accept a group of 1, which `TestProgressHold` alone shows and which asks nothing; count a kept worker as working; name the orchestrator for a blocked `test`. Each fails a test above.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestProgress(ShortCause|Hold|R2AC[1-6]|R3AC7)$' ./internal/herdr ./internal/round ./internal/web | awk '{print} /^--- PASS: TestProgress(ShortCause|Hold|R2AC[1-6]|R3AC7) /{if(!seen[$3]++)n++} END{exit n!=9}'"]
      expect_output: "--- PASS: TestProgressR2AC4 ("
      covers: ["R2.AC1", "R2.AC2", "R2.AC3", "R2.AC4", "R2.AC5", "R2.AC6", "R3.AC7"]

- [x] 4. Show how long each activity takes, and an honest range for the rest
  - Requirements: `R3.AC1`, `R3.AC2`, `R3.AC3`, `R3.AC6`, `NFR2`, `NFR3`, `C2`, `C3`
  - Design: Activities and their time, The page
  - Add `internal/round/activity.go` with `Activities` and `Remaining`. Add the two time columns of the table Open steps, with the head of point 2, and the two kinds of `details`.
  - `TestProgressActivities`, in `internal/round`: every line of the table of events in the design, among them the same step given to another holder, another `on` for `round0` and for `design`, a stop inside a hold, a hold inside a stop, a stop that a closing ends, a drop, a review of an item and one without an item, which ends `integration`, and a `round.closed` in a hold. An event at a month 13 makes the times that need it unknown, and no others.
  - `TestProgressRemaining`, in `internal/round`: the two worked examples of `R3.AC2`, an equal net time that does not count as longer, 50 seconds more that do not either, three and two longer ones, and none closed.
  - `TestProgressR3AC1`: the two logs of the check with their numbers and the word elapsed, an open `verify` with its holder and state, and a step without a wait. In the time cells there is no `work`, `active` or `CPU`.
  - `TestProgressR3AC2`: the log of the check at both readings, with and without the hold of an hour, with a `round0` on `design` and one on `requirements`, an open question, and a holder that is free, lost and unknown. A middle that is not whole: net times of 8, 12, 21, 30 and 50 min and 10 min so far give 15 min left, from 2 to 40, from 4. The numbers, the word estimate, the head of the column and the label of the cell. An open `integration` with three earlier ones.
  - `TestProgressR3AC3`: closed twice, longer than all of 12, two of 12 longer, a blocked and a paused step, a held and a closed round. Each has its words, and the cell has no number of minutes left.
  - `TestProgressR3AC6`: the sums of the check for an item and for the round steps, with one `integration` closed by its holder and one by a review. A round step never given has no line, and a round without any has no detail. The last result and the task titles with the word for their box. Every detail is closed in the page as it is sent. In the second of two readings there is one more item, and another item has changed its step, so that the rows stand in another order. In both, and with two rounds on the page, every `id` is there once and stays with its item. `Script` is the text of today, by its hash written in the test.
  - Mutations for the review: add the stop and the hold without merging them; compare exact times in place of minutes; round the middle up; leave `integration` open after a review; take a replaced activity as closed; give the details an id by their place in the sorted table. Each fails a test above.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestProgress(Activities|Remaining|R3AC[1236])$' ./internal/round ./internal/web | awk '{print} /^--- PASS: TestProgress(Activities|Remaining|R3AC[1236]) /{if(!seen[$3]++)n++} END{exit n!=6}'"]
      expect_output: "--- PASS: TestProgressR3AC2 ("
      covers: ["R3.AC1", "R3.AC2", "R3.AC3", "R3.AC6", "NFR2", "C3"]

- [x] 5. Show the estimate that the supervisor gives for the project
  - Requirements: `R3.AC4`, `R3.AC5`, `R3.AC7`, `NFR3`, `C1`, `C5`
  - Design: The project estimate, The page, Files shared with other items
  - Add `internal/round/project_estimate.go` and the row Project. Write the texts of `C5`: a paragraph on Progress in `references/running.md` after the one on `bin/factory pending`, with the three commands on lines of their own; a sentence in `README.md` where the page is described; one clause in the paragraph of `SKILL.md` on the status, with a link to `references/running.md`. The approved clauses around them stay word for word.
  - `TestProgressEstimateNote`, in `internal/round`: the three forms, in capitals and with spaces at the end, with `Z` and with an offset, and with free text on the next lines. Not readable: each case of the check, a time equal to that of the note, text after the validity, and a note whose own time is a month 13. Not a note of this kind: another writer, a note on an item, a `signal`, the line as the second one, and a space before it. The last note counts, also when it is not readable. The result holds no text of the note.
  - `TestProgressR3AC4`: the note of the check, with a range and with one time, in a page zone that is not the one of the note. Two readings an hour apart have the same words. A closed step, a new item, a new question and a hold in between change nothing. The estimates of the activities are the same without the note. All steps closed, an item given back and merged again, then a new note. Question 40 next to a current estimate, with the words that it may depend on it, and a held round, where the pause stands next to it.
  - `TestProgressR3AC5`: one log for each reason, both reasons at once, 12:00 and 12:01, a validity that passes during a hold and the reading after the resume, a note written during a hold, and a closed and a delivered round with and without a note.
  - `TestProgressC5`, in `internal/setup`: the three commands are taken out of `references/running.md`, and the text of each is given to `LastProjectEstimate` with an earlier time: it reads a time, a range and none. The sentences of `C5` are in their documents, whole.
  - Mutations for the review: fall back to the note before one that is not readable; accept a time without an offset; let a hold end the estimate; show the words of the note; change a command in the guide. Each fails a test above.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestProgress(EstimateNote|R3AC4|R3AC5|C5)$' ./internal/round ./internal/web ./internal/setup | awk '{print} /^--- PASS: TestProgress(EstimateNote|R3AC4|R3AC5|C5) /{if(!seen[$3]++)n++} END{exit n!=4}'"]
      expect_output: "--- PASS: TestProgressEstimateNote ("
      covers: ["R3.AC4", "R3.AC5", "R3.AC7", "NFR3", "C5"]

- [ ] 6. Hold Progress to what is small, private and honest
  - Requirements: `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC4`, `R4.AC5`, `NFR1`, `NFR2`, `C1`, `C3`, `C4`
  - Design: Failure Modes And Tradeoffs, Verification Plan, Testability Matrix
  - Finish the words for a damaged log and the style, and add the pages of the scenes to the tests.
  - `TestProgressR4AC1`: a damaged question in a round with items, steps, a held lock and a working agent. Progress names `factory log verify`, has the agents and the command, and no count, time, estimate, step, item or question. The rows of Items are those of the page without the option. A cut last line changes nothing. An assignment at a month 13 gives unknown for its times.
  - `TestProgressR4AC2`: one round with items in every phase, task documents and a held lock, read with the options of `viewReader`, and again with `Options.Progress` off. `git`, `walden`, `hc`, `ps` and `sh` stand first in `PATH` as small programs that write their name and arguments down, and `git` then runs the real one. The two lists are equal, and so are the calls to the fake Core. With telemetry off, on to a loopback collector, and on to an address where nobody answers, the page is the same and the collector has no request. The names, sizes, times and bytes of every file in the round and in the worktrees stay.
  - `TestProgressImports`, in `internal/status`: the list of point 4 for each new file, and no new file without a list. The same check, given a source that imports `internal/walden`, `internal/boundedexec`, `net/http` or `os/exec`, refuses each: that is how a `walden status` at every refresh would be caught. It also reads the sources of the module without the tests: `internal/cli/view.go` is the only one that sets `Options.Progress`.
  - `TestProgressR4AC3`: a marker in each private place of the criterion, among them the address of a kept, a lost and a taken worker, the owner line of a lock and the rest of an estimate note. None is in Progress or in the added rows. A marker with markup in each shown name is there as text.
  - `TestProgressR4AC4Facts`: the scene, and the fuller round with 30 questions, 20 open activities and 20 working agents. Every fact that the criterion names is on the page, each question number, activity and agent among them, and Progress stands before the first section.
  - `TestProgressR4AC5Style`: the long names of the check are whole in the HTML. In the rules for Progress and for the added rows none hides, cuts, limits a height or keeps text on one line, and long words break. This is no proof of the layout.
  - `TestProgressOff`, in `internal/status`: for that round, the text of `status`, for each audience, and its JSON are the same bytes with the option on and off.
  - `TestProgressWalk`, in `internal/cli`, the end-to-end case. The real commands on a round with a clock that the test moves: `item add`, `assign`, `blocked`, `ask`, `answer`, `done`, `review submit`, `merge`, `hold`, `resume`, and `note` with an estimate. After each, the page of `viewReader` through a recorder has the rows of Progress, and the state and the next name of the item, that the test writes out by hand.
  - Mutations for the review: ask `walden status` for the tasks; print the cause with its address; compute the counts from the readable lines of a damaged log; set the option for `status` too; limit the number of questions that Progress lists. Each fails a test above.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestProgress(R4AC1|R4AC2|R4AC3|R4AC4Facts|R4AC5Style|Imports|Off)$' ./internal/status ./internal/web | awk '{print} /^--- PASS: TestProgress(R4AC1|R4AC2|R4AC3|R4AC4Facts|R4AC5Style|Imports|Off) /{if(!seen[$3]++)n++} END{exit n!=7}'"]
      expect_output: "--- PASS: TestProgressR4AC2 ("
      covers: ["R4.AC1", "R4.AC2", "R4.AC3", "NFR1", "C1"]
    - command: ["go", "test", "-v", "-count=1", "-run", "^TestProgressWalk$", "./internal/cli"]
      expect_output: "--- PASS: TestProgressWalk ("
      covers: ["R1.AC1", "R2.AC5", "R3.AC1", "R3.AC4", "R3.AC7", "NFR1"]
