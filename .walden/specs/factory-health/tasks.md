---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-23T09:35:39Z
last_modified: 2026-12-23T11:39:43Z
approved_fingerprint: sha256:c4a6203d96c43d4fdb997cb1af462f1242ed5e75b375e6ef51c04f2e766c40ab
source_design_approved_at: 2026-12-23T09:17:51Z
source_design_fingerprint: sha256:de07d3016d6bab51c6f82d7aca48334f9aff066f27bbfbac9eef76c061d03d58
---

# Implementation Plan

The approved design holds the words of every line, the rules for the moves and the texts of `C4`. Copy them from there, word for word, with the points below. No command, option, event, field, stored file, JSON key or dependency is added, no role text changes, and `CHANGELOG.md` is not edited here.

**Settled after the design.** These change no criterion.

1. *The merge that comes first.* Before task 1 the branch of `herdr-observers` is merged into this one, with a merge commit. It changes `internal/status/status.go`, `internal/status/format.go`, `internal/web/page.go`, `references/running.md` and `README.md`, and its version of them is the base of this work. After the merge, read again the three things that the design takes from it: the agent states behind `R4.AC3`, the fields that it adds to `Agent`, and what stands at the end of `Read`. If its states changed, only the number of `R4.AC3` changes. If something else moved, stop, because the design is then the document to correct. When that branch gets a new commit later, it is merged again.
2. *The twelfth proposal of `references/lessons.md`.* After its first sentence it reads: "`bin/factory status` sees a commit that no line follows, and its section Health now shows a step that was closed and has no next one, with its age. Before that, in one round five steps waited 27 to 42 minutes that way, and nothing showed them. A line for each hand-off is still a proposal."
3. *What `R5.AC2` has as evidence.* No proof below names it in `covers`, so `walden trace` lists it as a criterion without a proof. That is the decision of the design: layout exists only in a browser. Its evidence is the two measurements under "The layout", which are records and not Walden evidence.

**Tests.**

- They go in `internal/round/progress_test.go`, and in `health_test.go` of `internal/status`, `internal/web`, `internal/cli` and `internal/setup`, with the helpers that their packages have. No new harness is built.
- Expected lines, numbers and ages are literals of the test, written from the acceptance checks and from the examples of the design. No test takes one from the code under test, and none adds up a width or an age with the function that it checks.
- Logs are written by hand with a fixed clock, or by the real commands in `internal/cli`. No test uses a real Core, a network outside loopback, or a browser.
- Counts that no log of a test can reach are given directly to the function that makes the lines. There is no log with thousands of findings.
- A case that cannot run where the test runs, such as a folder without permission for root, is named in the test log and never skips the test: the proofs count the tests that passed.
- A duration written in a test has the mark `// clock-bound` on its line.

**The order.** Task 1 goes all the way once, from the log to the text and to the page, with the facts of the items and of the round. Task 2 adds who has the next move. Task 3 corrects the readings of the other sections. Task 4 compares text and page on the whole feature, and changes the other texts. Until task 2 the section has no line on waits.

**Before the item is ready,** run once `go test ./internal/round ./internal/status ./internal/web ./internal/view ./internal/serve ./internal/telemetry/... ./internal/cli ./internal/setup ./internal/board`, `gofmt -l .`, `go vet ./...`, `tests/lint.sh`, `tests/lint.test.sh` and the guard of the clock marks, which is the last proof of `event-log`. No existing test, assertion, expected result or proof command changes (`C5`). The end-to-end command is `go test -v -count=1 -run '^TestHealthWalk$' ./internal/cli`. The whole suite runs at integration and is the proof of no task here.

**The layout (`R5.AC2`).** The implementer measures it after task 4, and the tester again on the integrated tree. Each uses a real browser, offline, on the page that `factory view` serves for synthetic rounds. A log written by hand is enough, because the page only reads.

- Widths: 375, 704, 705, 1024, 1025, 1120, 1121 and 1440 CSS pixels.
- Rounds: one item, two rounds on one page, and no item. Item ids and agent names have 32 and 64 characters, and a merge request names an unbroken repository of 200 characters outside ASCII. There are waits of each kind that can stand together, a review with more than 100 findings of each severity, a question and a note of nearly 65,536 bytes, and a second log with the wait of `R3.AC8`.
- For each element of the section, at each width: its left and right edge against those of the panel, its scroll width against its own width, and whether its text overlaps another. The scroll width of the page alone proves nothing, because `body` hides it.
- As a control, the same measure on a copy of the page whose section does not let long names break: it has to report them.
- The record has the browser and its version, the commit, the numbers for each width, and what was not measured.

**For the code review.** No proof reads whether the words are clear to a person. The review reads the section once in a terminal and once on the page, and tries the mutations that each task names.

- [x] 1. Show what each item and the round last produced, in the text and on the page
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R1.AC4`, `R1.AC5`, `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `R2.AC5`, `R4.AC1`, `NFR1`, `NFR3`, `C2`, `C5`
  - Design: Facts from the log, The section, Lines and names, The page
  - Add the facts to `internal/round/progress.go`: the last result of an item, its corrections, the time of a block or a pause, and the round step closed last. Add `internal/status/health.go`, `Data.Health` with `json:"-"`, the section after Items in `internal/status/format.go`, and the same lines in a `block wide` after Items in `internal/web/page.go`. The function behind `web.Age` moves to `internal/status`, and `Age` keeps its results.
  - `TestHealthR2AC1Count`, in `internal/round`: a round 0 with a major, `fixes`, a code review with a blocker, `fixes`, a review, `fixes` give 1 and 2. A second holder of an open `fixes` adds none. An assignment of another step and a drop each end the open one, so that the next `fixes` counts again. `fixes` before any review is in neither number. After every event of each log: while the item has no round other than round 0, the number after a code review is 0. The second row of an item rests on that.
  - `TestHealthR1AC1`: an item in each phase and one `ready`; the numbers add up to the items. After a delivery one more item is merged, and it is counted as `integrated since`. An empty log says `items: none in the log`.
  - `TestHealthR1AC2`: a closed design, then an assignment, a note, a question, a block and a commit, each read ten minutes after the one before: the result stays and its age grows. A review with a major, an approval and a merge each replace it. An item with no result says so, with no age.
  - `TestHealthR1AC3`: an item in `design` and `verify` blocked later than it was assigned: `open` and `blocked`, with the time from the assignment. The same lines with the holder working and free, and never the word `working`. Once `verify` is closed it has no line as an open step. `test` and `verify` open together, assigned in both orders and read 50 times each: `test` stands first every time.
  - `TestHealthR1AC4`: one log read with all agents working, all free, one unknown, and Core not reachable. All lines of Health are equal, and the Agents section differs each time.
  - `TestHealthR1AC5`: `integration` closed at 10:00 and read at 15:04 gives `5 h 4 min`. Five notes, a merge and an open `test` leave it, and closing `test` replaces it. A round with no closed step has no such line.
  - `TestHealthR2AC1`, `TestHealthR2AC2`, `TestHealthR2AC3`, `TestHealthR2AC4`: the lines for the stimuli of their rows in the matrix. For `R2.AC3` three different texts: never reviewed, a clean round 0, a clean code review.
  - `TestHealthR2AC5`: the two logs of the check, which differ only in the review of `integration`, give different lines. The three states of the integration, and the last two again after its holder closed it: the third keeps `1 blocker open` after `reclosed`. The blocker stays after five notes, a merge, an open and a closed `test`, and a second review that does not close it. A review that closes it, a `finding.closed` and a finding left each end it. An item with a major of its own next to it: neither is in the number of the other.
  - `TestHealthR4AC1`: a damaged question in the log. The two lines of the design stand in place of all others, with no digit in them, and the other sections are as they were. With only a cut last line, Health is that of the complete ones.
  - `TestHealthNFR1Rows`: the example of the design with the two keys, the integration and `payments`, line by line. `45678` and `456789` nits, on both sides of 100 characters. 10,001 and 10,999 blockers, with 10,000 of each other severity, give `10001/10000/10000/10000` and `10999/10000/10000/10000`. Two neighbours exchanged give the exchanged row, for the fixes and for the findings. A zero in each place. Each key stands only with a row that uses it. An item without a review, one with nothing open, one with `merged in` a repository, and the integration closed last by its holder. The items of the round in one line and in two.
  - `TestHealthNFR1Widths`: the values of the Verification Plan, alike and mixed, for each line of this task. No line over 100 characters, at most three for an item, at least 8 characters of a cut name in a row, and each count, severity and age found in its place. The two lines with 120, 118, 131 and 104 findings come from review events in a log. A question and a note of nearly 65,536 bytes change no line.
  - `TestHealthPage`, in `internal/web`: the section after Items has the lines of the text, in order, and a `Data` without Health has no section.
  - Mutations for the review: write a count of a row in thousands; exchange two severities in the row; take the time of the block for that of the assignment; walk the round steps in the order of the map; count a finding that was left. Each fails a test above.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestHealth(R1AC[1-5]|R2AC[1-5]|R2AC1Count|R4AC1|NFR1Rows|NFR1Widths|Page)$' ./internal/round ./internal/status ./internal/web | awk '{print} /^--- PASS: TestHealth(R1AC[1-5]|R2AC[1-5]|R2AC1Count|R4AC1|NFR1Rows|NFR1Widths|Page) /{if(!seen[$3]++)n++} END{exit n!=15}'"]
      expect_output: "--- PASS: TestHealthNFR1Rows ("
      covers: ["R1.AC1", "R1.AC2", "R1.AC3", "R1.AC4", "R1.AC5", "R2.AC1", "R2.AC2", "R2.AC3", "R2.AC4", "R2.AC5", "R4.AC1", "NFR1"]

- [x] 2. Show who has the next move and for how long
  - Requirements: `R3.AC1`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R3.AC6`, `R3.AC7`, `R3.AC8`, `NFR1`, `NFR3`, `C2`, `C3`, `C5`
  - Design: The moves, The section, Options Considered (replay, moves in one list)
  - Add `Moves` to `internal/round/progress.go`, with the condition of `R3.AC8` as a function of the events so far and of their state, and the replay that finds its age. Add the lines on waits to `internal/status/health.go`, and the words for a held and a closed round.
  - `TestHealthR3AC8Moves`, in `internal/round`: the two logs with equal states. The test first compares the states, which must be equal as JSON, and then finds a wait due from the closing of `verify` in the first and none in the second. A merged item that is dropped later does not start the age again. For each log of `TestHealthR3AC8`, after every event from the first closed round step on, the move and its due event are those that the test has written out. A merge request made again after a new assignment counts from that second request, and not from the one before the assignment.
  - `TestHealthR3AC1`: the first case of the table in the requirements, with another agent at work. An approval and the answer to a blocking question of the item start the age again, and the answer to one that did not block does not. With a hold and a resume both ages are there. A `queued` item with an approval has none.
  - `TestHealthR3AC2`: a blocked `design`, a paused `implementation` and a blocked `verify` wait on the orchestrator, a blocked `test` on the assistant. A `design` blocked at 15:32 and answered at 16:16 gives `1 min` at 16:17. With a question about another item, and with one about none, all of them stay.
  - `TestHealthR3AC3`: a question to each audience, read without `--for` and with each value of it: number, audience and age, and not its text. One that does not block has no line. That of a dropped item stays until it is answered.
  - `TestHealthR3AC4`: requests in two repositories, one repeated: two lines, the first with its first age. The merge in one leaves the other.
  - `TestHealthR3AC5`, in `internal/cli`, with the real commands and a clock that the test moves: an assignment, an answer, a merge and a drop each end the wait that they settle, and every other line on a wait is the same but for its age. A note and an inbox that was read end none.
  - `TestHealthR3AC6`: the two logs of the check, each with `hold`, `round.closed`, a regular file `state/closed`, and hold and close together. No wait, the words for paused or closed, and the lines on items and on the round as before. After `resume` the waits are back.
  - `TestHealthR3AC7`: the same events with and without the scope `diagnostic-only`, and a diagnostic whose step is blocked.
  - `TestHealthR3AC8`: `integration` closed at 10:00, by a review and by its holder. The last item merged before it, and after it at 15:10: at 15:11 the second gives `1 min` and not `5 h 11 min`. The same with a drop in place of the merge. No wait while an item is `queued` or in `implementation`, while a merged one is back for a correction, and while a second repository has an open request. Handing out `test` ends it, and closing `test` starts one that names it. `delivery.merged` after `verify` ends it, and an item merged after that has none. A question of a dropped item, or without an item, answered and not, stands next to it.
  - `TestHealthNFR1Waits`: every line on a wait, with and without a resume, with the names and ages of the Verification Plan and question numbers of 2 and 19 digits. No line over 100 characters, and the number and both ages whole.
  - `TestHealthSection`: the whole section that the design shows, from one log, line by line and in that order.
  - Mutations for the review: ask the condition on the final state only; count the age of `R3.AC8` from the closing of the step; take a dropped item with a question for one that is not settled; let the question of another item hide a block; name the orchestrator for a blocked `test`. Each fails a test above.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestHealth(R3AC[1-8]|R3AC8Moves|NFR1Waits|Section)$' ./internal/round ./internal/status ./internal/cli | awk '{print} /^--- PASS: TestHealth(R3AC[1-8]|R3AC8Moves|NFR1Waits|Section) /{if(!seen[$3]++)n++} END{exit n!=11}'"]
      expect_output: "--- PASS: TestHealthR3AC8Moves ("
      covers: ["R3.AC1", "R3.AC2", "R3.AC3", "R3.AC4", "R3.AC5", "R3.AC6", "R3.AC7", "R3.AC8", "NFR1"]

- [x] 3. Say unknown in the sections that showed nothing
  - Requirements: `R4.AC2`, `R4.AC3`, `R4.AC4`, `C1`, `C3`, `C5`
  - Design: Unknown in the other sections
  - Change `Read` and `movedAfterReview` in `internal/status/status.go`, the resources in `internal/status/format.go`, and the count of agents and the resources in `internal/web/page.go`.
  - `TestHealthR4AC2`, in `internal/status`: a file in place of the lock folder, which always runs, and a folder without read permission. The text does not say `none in use`, the attention line has the path and the reason in the text and in the JSON, and `resources` in the JSON is an empty list. A folder that does not exist still gives `none in use` and no line.
  - `TestHealthR4AC2Page`, in `internal/web`: the same for the page.
  - `TestHealthR4AC3`, in `internal/web`: one agent working, one `unknown`, one `?` and one free give 1 working and 2 unknown of 4. With none unknown, and with Core not reachable, the count reads as before this feature.
  - `TestHealthR4AC4`: a local repository, with the round's folder inside **another** repository. A worktree without its link, with an empty `.git` folder and with a link to a missing place, for a `ready` and for an `integrated` item: the line names the item and the repository. The test first shows that `git` gives the outer commit for the first two, so that the fixture is the case of the design. With the link put back the line goes. A worktree that does not exist has none, nor does an item without a code review. A worktree that is read through a symbolic link is not unreadable.
  - Mutations for the review: drop the comparison of the top folder, and only the first two worktrees of `TestHealthR4AC4` fail; drop the error of `ReadLocks`.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestHealth(R4AC[234]|R4AC2Page)$' ./internal/status ./internal/web | awk '{print} /^--- PASS: TestHealth(R4AC[234]|R4AC2Page) /{if(!seen[$3]++)n++} END{exit n!=4}'"]
      expect_output: "--- PASS: TestHealthR4AC4 ("
      covers: ["R4.AC2", "R4.AC3", "R4.AC4"]

- [x] 4. Hold text and page together, and change the texts
  - Requirements: `R5.AC1`, `R5.AC2`, `NFR2`, `NFR3`, `C1`, `C3`, `C4`, `C5`
  - Design: The page, The other texts, Verification Plan, Failure Modes And Tradeoffs
  - Finish the style of the section, and change `references/running.md`, `README.md` and `references/lessons.md`.
  - `TestHealthR5AC1`, in `internal/web`: the six logs of the check, with the page that the handler gives and the text of the same folder and clock. The section without its tags has the lines of the text, in order and not empty. Two folders on one page keep their own. A repository name with markup is on the page as text, and no element comes from it. The rows of `TestHealthNFR1Rows`, given directly, are on the page digit for digit.
  - `TestHealthR5AC2Style`, in `internal/web`: names of 64 characters and a repository of 200 are whole in the HTML. The rules of the section let long words break, and none hides, cuts or keeps text on one line. The markup of a blocked, a paused and an open step differs only in the words, so no colour marks a state. This is no proof of the layout.
  - `TestHealthNFR2`, in `internal/status`: names, sizes, times and bytes of every file of the folder are the same after a reading, while the test holds the log lock. The reading ends.
  - `TestHealthC1`, in `internal/cli`: on a round with waits, findings and an unreadable lock folder, `status --json` and `/status.json` have `format` 1 and the 13 keys, written out in the test, and no word of Health.
  - `TestHealthC4`, in `internal/setup`: the paragraph of `running.md`, whole, and the sentence that replaces "stay unchanged"; the two places of `README.md`; the twelfth proposal, as point 2 has it. "stay unchanged" for the default output and "prints the same facts as data" are gone.
  - `TestHealthWalk`, in `internal/cli`, the end-to-end case. The real commands on a round, with a clock that the test moves: `item add`, `assign`, `done`, `blocked`, `ask`, `answer`, `approve`, `review submit`, `merge`, `hold` and `resume`, up to a reviewed `integration` with a blocker, its correction and a delivery. After each command the test reads `factory status` and the page that `factory view` serves on loopback. It compares the section of the text with lines written by hand, and that of the page with the text. An implementation that is closed with no next step, while another agent works, is one of the steps.
  - Mutations for the review: leave the last line of an item out on the page; print the repository without escaping it; add a key to the JSON.
  - Then measure the layout, as above.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -v -count=1 -run '^TestHealth(R5AC1|R5AC2Style|NFR2|C1|C4)$' ./internal/status ./internal/web ./internal/cli ./internal/setup | awk '{print} /^--- PASS: TestHealth(R5AC1|R5AC2Style|NFR2|C1|C4) /{if(!seen[$3]++)n++} END{exit n!=5}'"]
      expect_output: "--- PASS: TestHealthR5AC1 ("
      covers: ["R5.AC1", "NFR2", "NFR3", "C1", "C4"]
    - command: ["go", "test", "-v", "-count=1", "-run", "^TestHealthWalk$", "./internal/cli"]
      expect_output: "--- PASS: TestHealthWalk ("
      covers: ["R1.AC2", "R3.AC1", "R3.AC5", "R3.AC8", "R5.AC1"]
