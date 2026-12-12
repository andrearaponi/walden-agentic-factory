---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-12T10:50:48Z
last_modified: 2026-12-12T10:50:48Z
approved_fingerprint: sha256:f2619582454222ae44f5140854c94530ce97907d9eac22640a425afb60e17e37
---

# Requirements Document

<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-09, for the stage-2 revision readers-out -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-10, for the stage-3 revision setup-out -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-11, for the stage-4 revision telemetry-out -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-12, for revision final-verify-step -->

## Introduction

In round `wf-r5` the state of a round moves into a log of typed events, `board/events.jsonl`, written by one Go binary, `factory` (feature `event-log`), through the commands of feature `factory-commands`. In release 0.4.0, the scripts of release 0.3.1 still read Markdown: `status.py` and `metrics.py` read `board/STATUS.md` and the item boards, `approve.sh` found an item in the Items table and its round 0 in its board, `wait.py` woke the orchestrator on a new closing line, and the telemetry reads the Items table, the questions, the decisions, the Findings tables and the Signals of `RETRO.md`.

**Revision `readers-out` (stage 2, 2026-12-09).** Stage 2 removes `scripts/status.py`, `scripts/metrics.py`, `scripts/approve.sh`, `scripts/view.py`, `scripts/preflight-delivery.sh`, `scripts/validate-ci-walden.sh` and `scripts/close.py`, replacing them with commands of `bin/factory` (`factory-status`, `factory-metrics`, `factory-checks`, `factory-close`) that read `board/events.jsonl` directly. `scripts/wait.py` and the 0.3.1 Python telemetry readers stay until stages 3 and 4. `R11.AC2`, `R11.AC3` and `R11.AC4` are retired (their IDs remain reserved); `R11.AC1` (kept views byte-for-byte) and all view-format and carried-text marks in `R1`–`R10` remain unchanged.

**Revision `setup-out` (stage 3, 2026-12-10).** Stage 3 removes `scripts/wait.py` (alongside the other stage-3 scripts), leaving `bin/factory wait` (`factory-wait`) as the only wait command. The 0.3.1 Python telemetry readers stay until stage 4. `R11.AC5` (`wait.py`) is retired (its ID remains reserved alongside `R11.AC2`–`R11.AC4`), and `R10.AC3` drops `scripts/wait.py 0`.

**Revision `telemetry-out` (stage 4, 2026-12-11).** Stage 4 removes all 0.3.1 Python telemetry scripts and replaces them with Go commands of `bin/factory` (`otel-core-and-exporter`, `agent-session-tracing`, `factory-metrics-and-lifecycle`, `script-event-hooks`, `factory-costs`) that read `board/events.jsonl` directly. No 0.3.1 Markdown reader remains in the repository: `R11.AC6` and `R11.AC7` are retired (their IDs remain reserved alongside `R11.AC2`–`R11.AC5`). `R11.AC1` (kept views byte-for-byte) and all view-format and carried-text marks in `R1`–`R10` stay active and are verified directly in Go against the generated views and kept views without Python readers.

**Revision `final-verify-step` (2026-12-12).** Aligns with `event-log` revision `final-verify-step`: adds `board/step@verify.md` as the third round-step board alongside `board/step@integration.md` and `board/step@test.md` (`R1.AC5`, `R4.AC1` to `R4.AC3`, `R5.AC2`, `R9.AC2`). Existing fixture views without `verify` events (`R11.AC1`) stay byte-identical.

This feature writes that Markdown from the log. After every append, under the lock of the log, the binary writes `board/STATUS.md`, one board per item, one board per round step and the Signals section of `RETRO.md` again, in the shapes that the templates of 0.3.1 give. The boards become read-only views: nobody edits them, and their first line says so.

In this document:

- *the factory folder*, *the log*, *an event* and its fields (`seq`, `at`, `actor`, `type`, `item`, `ref`, `data`, `text`), *an append*, *a follow-up*, *the state*, *the state function*, *a round step*, *a review step*, *the scope*, *the open step*, *a commit map*, the types of event and their fields, and *the phase* of an item have the meanings that the requirements of `event-log` give them;
- *a view* is one of the files that this feature writes whole: `board/STATUS.md`, *the board of an item* `board/<item>-<name>.md`, and *the board of a round step* `board/step@<step>.md`, that is `board/step@integration.md`, `board/step@test.md` or `board/step@verify.md`;
- *the documents of `board/`* are the files of `board/` that 0.3.1 asks people to write and that are no view: the integration notes `board/integration.md`, the manual checklist `board/checklist.md`, the tester's outcome `board/outcome.md` with its folder `board/outcome/`, and the pull request texts;
- *the name of an item* is the Walden feature of its `item.added` when it has one, and otherwise the last folder of the `path` of its first worktree; *the worktree name of an item* is the last folder of the `path` of its first worktree;
- *the Signals block* is the part of `RETRO.md` between the line `<!-- factory: signals, generated from board/events.jsonl; add one with factory signal -->` and the line `<!-- factory: end of signals -->`;
- *the generated line* is the first line of every view: `<!-- Generated by factory from board/events.jsonl. Do not edit: run factory help <role> for the command that changes it. -->`;
- *the zone of the machine* is the local time zone that the machine is set to, which the `TZ` of the calling process does not change; a test passes the zone in;
- *a time* of a view is the `at` of an event in the zone of the machine, written `YYYY-MM-DD HH:MM`;
- *a short commit list* of a commit map is `<repo>=<sha>` for each of its repositories, in the order of the repository names, separated by one space, where `<sha>` is the first 7 characters of the commit;
- *carried text* is text that a caller gave: the `text` of an event and every string of its `data` that the binary did not set; *a carried string* is one of them;
- *a reader phrase* is a phrase of the table of `R10` that a reader of 0.3.1 matches wherever it stands in a line; *its mark* is its first character written as an HTML numeric character reference, `&#<decimal code point>;`, so that `DONE` is written `&#68;ONE`, except for ` · `, whose first character is a space: its mark is its `·`, written `&#183;`;
- *a closing event* is a `step.done`, a `step.blocked`, a `step.paused` or a `review.round`; *its closing line* is the line of R5;
- *the readers of 0.3.1* were the Markdown readers replaced across stages 2 to 4 by Go commands of `bin/factory` reading `board/events.jsonl` directly (`factory status`, `factory metrics`, `factory approve`, `factory wait`, and `factory telemetry`); the generated views keep their exact 0.3.1 shape (`R11.AC1`) and carried-text marks (`R10`);
- *the fixture round* is a log that the tests write through `event-log`, with at least: a feature item that goes from `item.added` through a round 0 that finds a major, its fixes, a clean round 0, an approval, its implementation, a code review with a minor, a delta that finds a minor, a clean delta, `merge.requested` and `merge.done`; an item whose round 0 finds a major and that is then blocked in its fixes and paused; an item that is dropped after a decision; a maintenance item without a Walden feature; a blocking question for the operator, a non-blocking question decided by default, a question answered as recommended and one answered with another option; a question without an item, with every optional field of `question.asked`, that is answered; a decision without a question; a hold and a resume of the round; two signals; a review of the integration with one finding; a manual test that is paused with a handover and then done with the text `3/1/0`; an item whose worktree is `wt/walden-factory/release-ready`, a name that holds the reader phrase `ready`; and carried texts (notes, the text of an assignment, the text of a review round, a blocked reason, the title of an item, a question, an answer, the text of a decision without an item, and the fact and the source of a signal) that hold the lines and phrases of `R10.AC3`;
- *the plain fixture round* is the fixture round with each carried text that holds a line or a phrase of `R10.AC3` replaced by `plain text`; it keeps the path of every worktree, so the hand-written boards name `release-ready` as the views must;
- *the kept views* are the views and the `RETRO.md` that this feature must write for the fixture round, written by hand and kept in the repository with the tests;
- *the hand-written boards* are the `board/STATUS.md`, the item boards and the `RETRO.md` that the templates and roles of 0.3.1 ask agents to write for the plain fixture round, typed by hand from the templates of 0.3.1 as an agent would type them, with the same times, keeping the explanations of the templates that the views leave out, not copied from the kept views, and kept in the repository with the tests; 0.3.1 has no board of a round step, so the hand-written boards hold none;
- *the design* is `board/design-go-runtime.md` of round `wf-r5`; the sections it names are its own.

<!-- assumed: the views are written by the follow-up of each append that `event-log` R2.AC5 offers, so they are written under the lock of the log and see the event just written (design §7). The commands of factory-commands pass that follow-up; this feature gives it. -->
<!-- assumed: a view is a function of the events of the log, the state that the state function of event-log gives for them, and the zone of the machine. It reads no clock, no git, no Herdr, no `TZ` of the caller and no other file, so the same log gives the same bytes, and the tests compare views with files kept in the repository (design §11). -->
<!-- assumed: the views take the phase, the holder, the open and closed findings, the open and answered questions and the decisions from the state of event-log, and the events only for the lines that list them, one per event. They compute no state of their own (design §4, "One reader"). -->
<!-- assumed: the round steps get a board each, board/step@integration.md, board/step@test.md and board/step@verify.md. They take paths that no text of 0.3.1 uses: board/integration.md is the integration notes that references/integration-and-delivery.md asks the integrator to write, and the tester writes board/outcome.md; these stay documents (design §7), and the views never write them (R8.AC6). The `@` is not a character of an item id (event-log), and the board of an item has a `-` after its id: so no item board can have the path of a round step's board, and any path prefix match for `<item>-` or `<item>.` never matches `board/step@<step>.md` (R4.AC3). -->
<!-- assumed: the explanations that the templates of STATUS.md and of an item board give to the agent who types them ("Phases: …", "One line per question: …", the placeholder rows) are left out of the views: no reader of 0.3.1 reads them, and they tell a reader to edit a file that it may not edit. The headings, their order and the lines that the readers read keep the shapes of the templates. -->
<!-- assumed: a STATUS.md that factory init (earlier factory-init.sh) made from the template has no item row and no line that starts with "- " under Decisions, Waiting on the operator and Log; it is replaced without a copy (R8.AC4), so a round does not start with a copy of its template. -->
<!-- assumed: the closing line of a review round follows the 0.3.1 reviewer role: a delta that finds something ends as a review round (`DONE <item> review @ …` with the counts), and only a clean delta is `DONE <item> delta @ …: clean`; stage 2 `bin/factory metrics` keeps the same rule on `board/events.jsonl`. factory-commands R6.AC5 prints the same closing line as R5.AC4: its first approved text labelled a delta with findings `delta`, and its revision of 2026-12-07 takes the rule of R5.AC4 (C2). -->
<!-- assumed: the views take the zone of the machine and not the TZ of each caller, so that two callers with different TZ write the same lines (R6.AC1). The readers of 0.3.1 run on the same machine with its zone, as the agents of a factory do; a reader run with another TZ compares the times of the views with a clock of another zone, and that is accepted. -->
<!-- assumed: in a zone with summer time, the hour after the clocks go back is written twice in local time; the events keep their `at` in UTC, and stage 2 commands read UTC directly. -->
<!-- assumed: the marks of R10 are HTML numeric character references, which a Markdown renderer shows as the character they stand for, so a rendered board reads as the text was written; a reader of the raw file sees `&#68;ONE` where the text said `DONE`. A phrase is marked only where a reader of 0.3.1 matches it (the column "Where it is matched" of R10's table): a mark elsewhere breaks the readers that parse a cell as a name, such as a worktree `release-ready` in the Feature cell that the telemetry reads (design round 0, finding 0.27). An `&` followed by `#` in carried text is written `&#38;`, so that every mark can be read back to the text without doubt (R10.AC4). -->
<!-- assumed: a mention of an item's id in carried text is not marked: marking every id would change the text of every board. -->
<!-- assumed: the tester's closing and pause lines take the shape of every other step, `DONE test test` and `PAUSED test test`, with the text of the event quoted below them (STATUS q.29 of round wf-r5). In 0.3.1 the tester typed `DONE test (<passed>/<failed>/<not tested>)` and `PAUSED test <the next step>` (roles/tester.md); no reader of 0.3.1 reads what follows `DONE test` or `PAUSED test` as a value, so the readers give the same on both shapes (in 0.3.1, wait.py knew a line by the hash of its file name and whole text, whereas factory wait reads events, not lines). Accepted (STATUS q.29, finding 0.23). The counts stay in the text of the `step.done` and in `board/outcome.md`, and the next step in the handover. -->
<!-- assumed: `factory show` prints the text of a board that R9 gives, as design §7 says: factory-commands R11.AC1 and R11.AC7, in their revision of 2026-12-07 (their first approved text printed the texts of an item in the order of `seq`). The command, its options and its errors are factory-commands'; this feature gives the text. -->

## Requirements

### R1 When and how the views are written

**User Story:** As an agent of a round on 0.4.0, I want the boards to follow the log after every command, so that a board never says something that the log does not.

#### Acceptance Criteria

1. `R1.AC1` WHEN an append writes an event, the system SHALL write again, before the lock of the log is released, every view and the Signals block whose bytes differ from what the log now gives.
   - Acceptance check: while 4 processes append 25 events each, a process of the test that takes the lock of the log, reads the last `seq` of the log and reads `board/STATUS.md` before it releases the lock, finds each time in `## Log` the line of the last event that has one; after the last append returns, the views equal those that the log gives.
2. `R1.AC2` WHEN an append changes nothing that a view shows, the system SHALL leave that view's file as it was.
   - Acceptance check: after a `note` on item A, the inode and the modification time of the board of item B and of `RETRO.md` are the same as before the append.
3. `R1.AC3` The system SHALL replace a view by renaming a complete new file over the old one, so that a reader that opens the view reads either the old bytes or the new bytes.
   - Acceptance check: a reader that reads `board/STATUS.md` in a loop, without the lock, while 200 appends run, reads each time bytes equal to the `board/STATUS.md` that the log gives after one of those appends, and never a part of one.
4. `R1.AC4` The system SHALL write every view with the permissions `0444`, and with the generated line as its first line.
   - Acceptance check: after an append, `board/STATUS.md`, the board of each item and the board of each round step that has events have the mode `-r--r--r--` and start with the generated line; `RETRO.md` keeps the mode it had.
5. `R1.AC5` WHEN an append writes an event that names an item or a round step for the first time, the system SHALL create the board of that item or that round step.
   - Acceptance check: after `item.added` of item `A` with feature `event-log`, `board/A-event-log.md` exists; after `item.added` of item `E` without a feature and with the worktree `wt/walden-factory/go-build`, `board/E-go-build.md` exists; after the first `item.assigned` of the round step `test`, `board/step@test.md` exists, and `board/step@integration.md` and `board/step@verify.md` do not; after the first `item.assigned` of the round step `verify`, `board/step@verify.md` exists.
6. `R1.AC6` IF the system cannot write a view or `RETRO.md`, THEN it SHALL keep the event in the log, write the other files, and return an error that names the file and the cause, gives the `seq` of the event, says that the event is in the log and must not be written again, and is told apart from an error that appended nothing.
   - Acceptance check: with `board/A-event-log.md` replaced by a folder of the same name, an append of an `item.assigned` of A keeps the event in the log, returns an error that names `board/A-event-log.md`, the `seq` of the event and that the event was written, and that the test tells apart from a refusal of `event-log`; `board/STATUS.md` has the log line of the assignment; once the folder is removed, the next append writes the board of A, with the assignment.
7. `R1.AC7` The system SHALL give, for the same events and the same zone of the machine, the same bytes in every view and in the Signals block, whatever the `TZ` of the caller.
   - Acceptance check: the views of the fixture round written twice, in two new factory folders, with the zone `Europe/Rome`, are equal byte for byte; with the zone `UTC`, only the times differ; and, with no zone passed in, the views written by a child process of the test whose `TZ` is `UTC` and by one whose `TZ` is `Asia/Tokyo`, for the same log, are equal byte for byte.

### R2 `board/STATUS.md`

**User Story:** As the orchestrator and the remaining readers of 0.3.1, I want `board/STATUS.md` in the shape of its template, so that the telemetry and people read it as they do today.

#### Acceptance Criteria

1. `R2.AC1` The system SHALL write `board/STATUS.md` as the generated line, the heading `# Status — <round>` with the round of `log.opened`, and then the sections `## Items`, `## Decisions`, `## Waiting on the operator` with its subsections `### Blocking` and `### Non-blocking`, and `## Log`, in that order.
   - Acceptance check: the headings of the generated `board/STATUS.md` of the fixture round, read in order, are exactly those seven lines, and the round is the one of the fixture's `factory.env`.
2. `R2.AC2` The system SHALL write under `## Items` the table `| # | Item | Feature | Phase | Holder | Waiting for |` with one row per item, in the order of their `item.added`, numbered from 1.
   - Acceptance check: a log that adds items `B`, then `A`, gives the rows `| 1 | B | …` and `| 2 | A | …` in that order, below the header row and the row `| --- | --- | --- | --- | --- | --- |`.
3. `R2.AC3` The system SHALL write in the Feature cell of an item the worktree name of the item, followed by ` (Walden: <feature>)` when the item has a Walden feature that is not its worktree name.
   - Acceptance check: an item with feature `event-log` and worktree `wt/walden-factory/event-log` has the cell `event-log`; one with feature `walden-cli` and worktree `wt/walden/cli-revision` has `cli-revision (Walden: walden-cli)`; a maintenance item with worktree `wt/walden-factory/go-build` has `go-build`.
4. `R2.AC4` The system SHALL start the Phase cell of an item with its phase, followed, when the item has an open step, by ` (<step>`, then ` on <on>` when the step has one, then `, blocked` or `, paused` when it is, then `)`.
   - Acceptance check: an item assigned `round0` on `design` has the cell `round 0 (round0 on design)`; an item whose step `design` is blocked has `spec (design, blocked)`; an item after `merge.done` has `integrated`; a dropped item has `dropped`.
5. `R2.AC5` The system SHALL write in the Holder cell the holder of the item's open step, and `—` when it has none.
   - Acceptance check: an item assigned to `wf-spec` has the Holder cell `wf-spec`; after its `step.done`, the cell is `—`.
6. `R2.AC6` The system SHALL write in the Waiting for cell the reason of the item's step when it is blocked, then `question <n>` for each open question of the item, separated by `; `, and `—` when there is none of these.
   - Acceptance check: an item blocked with the reason `needs the design of A` and with open question 4 has the cell `needs the design of A; question 4`; an item with neither has `—`.
7. `R2.AC7` The system SHALL write under `## Decisions`, newest first, one line per answered question, `- <time of the answer> — question <n> (asked <time of the question>): <answer> (as recommended)`, ending with `(changed)` in place of `(as recommended)` when the answer has `changed` true, and one line per `decision` event, `- <time> — <decision>`, with `<item>: ` before the decision when it has an item.
   - Acceptance check: question 3 asked at 10:02 and answered at 10:15 with `changed` false, then a decision on item C at 10:20, give the two lines `- 2026-12-07 10:20 — C: <decision>` and `- 2026-12-07 10:15 — question 3 (asked 2026-12-07 10:02): <answer> (as recommended)`, in that order.
8. `R2.AC8` The system SHALL write each open question under `### Blocking` when it blocks and under `### Non-blocking` otherwise, highest number first, as `- **<n>** (<time asked>[, <item>]) — for <audience>: <question>`, followed, each when the question has the field and each ending with `.`, by ` Options: <options separated by "; ">`, ` Recommended: <recommended>` with `, because <reason>` when it has a reason, ` Decided by default: <default>`, ` Risk: <risk>` and ` Waiting behind it: <waiting>`.
   - Acceptance check: a blocking question 5 of item A for the operator with two options, a recommendation and a reason gives under `### Blocking` the line `- **5** (2026-12-07 10:02, A) — for operator: <question> Options: <o1>; <o2>. Recommended: <r>, because <reason>.`; once it is answered, no line of `### Blocking` names `**5**`.
9. `R2.AC9` The system SHALL write under `## Log` one line per event of the types that the table of R2 names, in the order of `seq`, as `- <time> — <actor>: <summary>`, with the summary of that table.
   - Acceptance check: the `## Log` of the fixture round has one line per event of those types and none for a `signal`, a `note` with an item, a `finding.closed`, a `finding.left` or a `lock.run`, and each line starts with the time of its event and its actor.

The summaries of the log of `board/STATUS.md`. A part in brackets is written only when the event has the field; *commits* is the short commit list of the event's commits.

| Event | Summary |
| --- | --- |
| `log.opened` | `log opened: round <round>, factory <version>` |
| `log.repaired` | `log repaired: <removed_bytes> cut bytes removed` |
| `item.added` | `<item> added: <title>` |
| `item.assigned` | `<scope> <step>[ on <on>] to <to>[ @ commits]` |
| `item.dropped` | `<item> dropped` |
| `step.done` | `<scope> <step> done[ @ commits]` |
| `step.blocked` | `<scope> <step> blocked: <reason>` |
| `step.paused` | `<scope> <step> paused[ @ commits]` |
| `review.round` | `<scope> round <round>[ delta] on <on> @ commits: <blocker> blocker, <major> major, <minor> minor, <nit> nit` |
| `question.asked` | `question <n>[ (<item>)] for <audience>` |
| `question.answered` | `question <n> answered[, decided by operator]` |
| `decision` | `decision[ on <item>][, by operator]` |
| `approval` | `<item> <phase> approved @ commits` |
| `merge.requested` | `<item> ready: merge request of <repo> @ <sha7> against <against sha7>` |
| `merge.done` | `<item> merged in <repo> as <sha7>, tree <tree sha7>, as predicted` or `…, not as predicted` |
| `round.hold` | `factory paused` |
| `round.resume` | `factory resumed` |
| `round.closed` | `round closed` |
| `delivery.preflight`, `delivery.pushed`, `delivery.opened`, `delivery.ci`, `delivery.merged` | `<type without "delivery."> @ <head sha7>[: <outcome>][ <link>]` |
| `agent.started` | `agent <name> started: <role>, <cli>, <model>` |
| `agent.stopped` | `agent <name> stopped` |
| `lock.incident` | `lock <resource>: <incident>` |
| `note` without an item | `note` |

10. `R2.AC10` WHEN an event of a log line of `board/STATUS.md` has a carried text, the system SHALL write below its log line, as R10 says, its `text`, preceded for a `question.asked` by one quoted line that holds the question and its fields in the form of `R2.AC8`, from `<question>` on.
    - Acceptance check: a `round.hold` with the text `weekly limit` gives the line `- <time> — assistant: factory paused` followed by the quoted text `weekly limit`; a `question.asked` by `wf-orchestrator` without an item, for the operator, with the question `Was the factory paused overnight?`, the options `yes` and `later`, the recommendation `yes`, the reason `two readings` and the text `see the review`, gives below its log line `- <time> — wf-orchestrator: question <n> for operator` the two lines `> Was the &#102;actory paused overnight? Options: yes; later. Recommended: yes, because two readings.` and `> see the review`, and the same two lines once the question is answered `later`.

### R3 The board of an item

**User Story:** As an agent, I want the board of an item in the shape of the template of 0.3.1, so that I read it as today and the scripts find in it the lines they read.

The section of the carried text of an event in the board of its item:

| Event | Section |
| --- | --- |
| `step.done`, `step.blocked` of step `reproduction` | `## Reproduction` |
| `step.done`, `step.blocked` of step `requirements`, `design`, `tasks` or `spec`, or of step `fixes` when `event-log` R8 gives the item the phase `spec` for that event; `approval` | `## Spec` |
| `step.done`, `step.blocked` of step `implementation`, or of step `fixes` when `event-log` R8 gives the item the phase `implementation` for that event | `## Implementation` |
| `review.round`, `finding.closed`, `finding.left` | `## Review` |
| `question.asked`, `question.answered` | `## Questions for the operator` |
| `step.paused` | `## Handover` |
| `note` | the section of its `section` field; `## Log` when it has none |
| every other event of the item | `## Log`, below its log line, and below its closing line when it is a closing event |

The section of an event is fixed by the event itself and the events before it, so a text never moves when a later event changes the phase of the item.

#### Acceptance Criteria

1. `R3.AC1` The system SHALL write the board of an item as the generated line, the heading `# <item> — <name of the item>`, the head of `R3.AC2`, and the sections `## Reproduction`, `## Spec`, `## Implementation`, `## Review` with the subsection `### Findings`, `## Questions for the operator`, `## Handover` and `## Log`, in that order.
   - Acceptance check: the headings of the generated board of every item of the fixture round, read in order, are exactly those lines, and `# A — event-log` heads the board of the item A of feature `event-log`.
2. `R3.AC2` The system SHALL write below the heading of an item's board the lines `- Title: <title>`, `- Source: <source>`, `- Kind: <kind>`, `- Scope: <scope>` when the item has one, one line `- Repositories and worktrees:` that gives for each worktree `<repo> → \`<path>\`, branch \`<branch>\` (from <base>)` separated by `; `, `- Holds the worktrees: <holder of the open step, or —>`, and `- Phase: <the Phase cell of R2.AC4>`.
   - Acceptance check: the head of the board of a fixture item with two worktrees names both, in the order of `item.added`, and its `- Phase:` line equals the item's Phase cell in `board/STATUS.md`.
3. `R3.AC3` The system SHALL write under `### Findings` the table `| Finding | Severity | What | Owner | State |` with one row per finding of the item, in the order in which its rounds gave them, whose cells are the id, the severity, the title, the owner, and the state: `open`, `closed @ <sha7>` when the event that closed it has commits of one repository, `closed @ <short commit list>` when it has commits of several, `closed` when it has none, or `left: <reason>`.
   - Acceptance check: after a round 0 of A with findings `0.1` (major) and `0.2` (minor) at `walden-factory=66fed9d…`, and a round 0 at `walden-factory=8e20abf…` whose `closes` is `["0.1"]`, the table has the rows `| 0.1 | major | <title> | <owner> | closed @ 8e20abf |` and `| 0.2 | minor | <title> | <owner> | open |`; after `finding.left` of `0.2` with the reason `accepted`, the second row ends with `left: accepted |`.
4. `R3.AC4` The system SHALL write under `## Review`, for each review round of the item in the order of `seq`, a line that names the round, whether it is a delta, what it read, its short commit list, its reviewer, its time and its counts, then each of its findings with its id, severity, place, owner, title and detail, then the round's carried text.
   - Acceptance check: the `## Review` of item A of the fixture round names each round with its commits and counts in the order of the log, and holds each finding's place and detail, and the round's text.
5. `R3.AC5` The system SHALL write the carried text of every event of the item in the section that the table of R3 gives, in the order of `seq`, each preceded by one line that gives its time, its actor and its type.
   - Acceptance check: in the board of item A of the fixture round, the text of the `step.done` of `design` is under `## Spec`, that of the `step.done` of `implementation` under `## Implementation`, that of the `step.paused` under `## Handover`, and a note with section `spec` under `## Spec` after the design's text.
6. `R3.AC6` The system SHALL write under `## Questions for the operator` one line per question of the item, `- **<n>** (<time asked>) — <question>`, followed by ` — <answer>` once it is answered.
   - Acceptance check: question 5 of item A, asked and then answered `yes`, gives under `## Questions for the operator` of A's board the line `- **5** (2026-12-07 10:02) — <question> — yes`.
7. `R3.AC7` The system SHALL write under `## Log` of the board of an item one line per event of the item, in the order of `seq`, as `- <time> <actor>: <summary>`, with the summary of the table of R2 for the types it names, `note` for a note, `<finding> closed[ @ commits]` for a `finding.closed` and `<finding> left: <reason>` for a `finding.left`.
   - Acceptance check: the `## Log` of the board of item A of the fixture round has one line for each event of A in the log, and each starts with the time and the actor of its event.

### R4 The board of a round step

**User Story:** As the tester and the reviewer of the integration, I want my step to have a board, so that my closing line wakes the orchestrator and my handover is read as an item's.

#### Acceptance Criteria

1. `R4.AC1` The system SHALL write the board of a round step as the generated line, the heading `# <step> — <round>`, a line `- Holds: <holder of the open step, or —>`, and the sections `## Review` with the subsection `### Findings`, `## Handover` and `## Log`, with the content that R3 gives to these sections for an item.
   - Acceptance check: after a review of the integration with one finding, a manual test that is paused and then done, and a final verify that is assigned and closed with a commit and text, `board/step@integration.md` has the finding `1.1` in its Findings table and the round under `## Review`, `board/step@test.md` has the handover under `## Handover` and the closing lines of `test` under `## Log`, and `board/step@verify.md` has `# verify — <round>`, `- Holds: —`, and the closing line and quoted text of `verify` under `## Log`.
2. `R4.AC2` The system SHALL write the events of a round step in the board of that round step and in the log of `board/STATUS.md`, and in the board of no item.
   - Acceptance check: the `step.done` of `test` in the fixture round has its log line in `board/step@test.md` and in `board/STATUS.md`, and no item board of the fixture names it; the same holds for a `step.done` of `verify` in `board/step@verify.md` and `board/STATUS.md`.
3. `R4.AC3` The system SHALL write the board of a round step at the path `board/step@<step>.md`, which no board of an item can have and which never matches an item-board prefix `<item>-` or `<item>.`.
   - Acceptance check: in a log with an item `step` of feature `integration`, after the `step.done` of its `design` and a review of the integration with one finding, `board/step-integration.md` is the board of the item as R3 gives it, `board/step@integration.md` is the board of the round step as R4 gives it, and listing `board/` files starting with `step-` or `step.` returns `board/step-integration.md` only.

### R5 Closing lines

**User Story:** As the orchestrator and readers of the board, I want each closing event to give its closing line in the board, so that people and the remaining Markdown readers see it as the line an agent typed.

#### Acceptance Criteria

1. `R5.AC1` WHEN the log has a closing event, the system SHALL write its closing line, alone on a line, directly below the log line of that event in the `## Log` of the board of its scope, and before any carried text that the table of R3 puts below that log line.
   - Acceptance check: in the board of item A of the fixture round, the line after the log line of each closing event is its closing line; for a `step.blocked` of `round0` with a text, the quoted text follows the closing line; and no other line of the board starts with `DONE`, `BLOCKED` or `PAUSED`.
2. `R5.AC2` The system SHALL write the closing line of a `step.done` as `DONE <scope> <step>`, followed by ` @ <short commit list>` when it has commits.
   - Acceptance check: a `step.done` of `design` of item A with commits `{"walden-factory": "66fed9d…"}` gives `DONE A design @ walden-factory=66fed9d`; a `step.done` of `test` without commits and with the text `3/1/0` gives `DONE test test`, followed by the quoted text `3/1/0`; a `step.done` of `verify` with commits `{"walden-factory": "66fed9d…"}` gives `DONE verify verify @ walden-factory=66fed9d`.
3. `R5.AC3` The system SHALL write the closing line of a `step.blocked` as `BLOCKED <scope> <reason>`, and of a `step.paused` as `PAUSED <scope> <step>`, followed by ` @ <short commit list>` when it has commits.
   - Acceptance check: a `step.blocked` of A with the reason `needs the design of B` gives `BLOCKED A needs the design of B`; a `step.paused` of `implementation` at `walden-factory=1a2b3c4…` gives `PAUSED A implementation @ walden-factory=1a2b3c4`; a `step.paused` of `test` without commits gives `PAUSED test test`, and its handover is quoted under `## Handover` of `board/step@test.md`.
4. `R5.AC4` The system SHALL write the closing line of a `review.round` as `DONE <scope> delta @ <short commit list>: clean` when `delta` is true, `round` is not 0 and the round has no finding, and otherwise as `DONE <scope> <label> @ <short commit list>: <n> blocker, <n> major, <n> minor` with the counts of the round, where `<scope>` is the item or `integration`, and `<label>` is `round 0` when `round` is 0 and `review` otherwise, a delta with findings included.
   - Acceptance check: a round 0 of A at `walden-factory=66fed9d…` with one major gives `DONE A round 0 @ walden-factory=66fed9d: 0 blocker, 1 major, 0 minor`; a round 1 with `delta` true and no finding gives `DONE A delta @ walden-factory=66fed9d: clean`; a round 1 with `delta` true and one minor gives `DONE A review @ walden-factory=66fed9d: 0 blocker, 0 major, 1 minor`; a round 1 over `walden` and `walden-factory` gives `DONE A review @ walden=<sha7> walden-factory=<sha7>: …`; a round of the integration gives `DONE integration review @ …`.
5. `R5.AC5` The system SHALL write in the boards of items and of round steps no line that holds the word `DONE`, `BLOCKED` or `PAUSED` followed by a space and the scope of an event, other than the closing lines of closing events.
   - Acceptance check: in the boards of items and of round steps of the fixture round, the lines that match `\b(DONE|BLOCKED|PAUSED)\s+<scope>(?![\w.-])` for any item or round step are exactly the closing lines of its closing events, one per event.

### R6 Lines that stay as they were written

**User Story:** As the telemetry, which knows a line by the hash of its text, I want the line of an event to stay the same once a view has it, so that a decision or signal is exported once.

#### Acceptance Criteria

1. `R6.AC1` The system SHALL write the log line, the closing line, the decision line and the signal line of an event with the same bytes in every later version of the view that has them, whoever makes the later append.
   - Acceptance check: for every prefix of the fixture round, every log line, closing line, line of `## Decisions` and line of the Signals block of the view of that prefix is a line of the view of the whole round; and when the appends of the fixture round alternate between a child process of the test whose `TZ` is `UTC` and one whose `TZ` is `Asia/Tokyo`, the same holds.
2. `R6.AC2` WHEN an append writes an event, the system SHALL add to the views only the lines of that event and change only the lines that show a state: the rows of the Items table, the `- Holds…` and `- Phase:` lines of a head, the rows of a Findings table, and the lines of `## Waiting on the operator` and of `## Questions for the operator`.
   - Acceptance check: between the views before and after each event of the fixture round, every line that is removed or changed is one of those lines.

### R7 The Signals of `RETRO.md`

**User Story:** As the assistant who runs the retrospective, I want the signals of the round in `RETRO.md` as today, so that the analysis stays a document that people write and the telemetry reads the signals as before.

#### Acceptance Criteria

1. `R7.AC1` The system SHALL write in the Signals block one line per `signal` event, in the order of `seq`, as `- <time> · <actor> · <fact> · <source>`.
   - Acceptance check: two signals of the fixture round give two lines in the Signals block, in log order, each formatted as `- <time> · <actor> · <fact> · <source>` with exactly three ` · ` separators and any ` · ` inside carried text marked as `&#183;`.
2. `R7.AC2` The system SHALL keep every byte of `RETRO.md` outside the Signals block.
   - Acceptance check: a `RETRO.md` with text before and after its Signals block, and hand-written signal lines above the block, keeps that text and those lines byte for byte after 10 appends, 2 of them signals.
3. `R7.AC3` IF `RETRO.md` has no Signals block, THEN the system SHALL add one at the end of its `## Signals` section, or, when it has no such section, a `## Signals` heading and a block at the end of the file.
   - Acceptance check: the `RETRO.md` of the template of 0.3.1 gets its block after the last line of its `## Signals` section, and every byte before it is kept; a `RETRO.md` without `## Signals` gets the heading and the block after its last line.
4. `R7.AC4` IF `RETRO.md` does not exist, THEN the system SHALL create it with the heading `## Signals` and the Signals block.
   - Acceptance check: after a signal in a factory folder without `RETRO.md`, the file exists with `## Signals`, both markers of the Signals block, and the formatted `- <time> · <actor> · <fact> · <source>` line between them.
5. `R7.AC5` IF `RETRO.md` has the first marker of the Signals block without the second after it, the second without the first before it, or either marker twice, THEN the system SHALL leave `RETRO.md` unchanged and return an error that names `RETRO.md` and the marker.
   - Acceptance check: a `RETRO.md` whose end marker was deleted by hand keeps its bytes after a signal is appended, the signal is in the log, and the error names `RETRO.md` and `<!-- factory: end of signals -->`.

### R8 Files that the system did not write

**User Story:** As the operator, I want a board that somebody typed never to be lost when the binary writes its view, so that a mistake of setup costs a file name, not a round's notes.

#### Acceptance Criteria

1. `R8.AC1` WHEN a view would be written over a file whose first line is the generated line, the system SHALL replace that file.
   - Acceptance check: a view whose mode was changed to `0644` and whose text was edited by hand gets, at the next append, the bytes that the log gives, and the mode `0444`.
2. `R8.AC2` IF a regular file at the path of a view does not start with the generated line, THEN the system SHALL rename it to `<path>.orig-<seq>`, where `<seq>` is the `seq` of the last event of the log, before it writes the view.
   - Acceptance check: a hand-written `board/A-event-log.md` with a line `- 2026-12-07 09:00 wf-spec: design` is, after the append of seq 7, in `board/A-event-log.md.orig-7` with the same bytes, and `board/A-event-log.md` is the generated board.
3. `R8.AC3` WHEN the system renames a file as `R8.AC2` says, it SHALL say on the standard error of the command which file was kept and under which name.
   - Acceptance check: the command of `R8.AC2` writes a line naming `board/A-event-log.md` and `board/A-event-log.md.orig-7`.
4. `R8.AC4` WHEN `board/STATUS.md` does not start with the generated line and has no row in its Items table and no line that starts with `- ` under `## Decisions`, `## Waiting on the operator` and `## Log`, the system SHALL replace it without keeping a copy.
   - Acceptance check: a `board/STATUS.md` made from the template of 0.3.1 with its `{{NAME}}` filled is replaced at the first append, and no `board/STATUS.md.orig-*` exists; a `board/STATUS.md` with one row in Items is kept as `R8.AC2` says.
5. `R8.AC5` IF the path of a view holds anything that is not a regular file, a folder or a symbolic link included, THEN the system SHALL leave it as it is, rename nothing, and return for that view the error of `R1.AC6`.
   - Acceptance check: with a folder `board/A-event-log.md` that holds a file `x`, an append of an `item.assigned` of A leaves the folder and `x` as they were, makes no `board/A-event-log.md.orig-*`, and returns the error of `R1.AC6` naming `board/A-event-log.md`; with a symbolic link `board/A-event-log.md` to a file outside `board/`, the link and that file keep their bytes, and the append returns the same error.
6. `R8.AC6` The system SHALL leave every file of `board/` whose path is not the path of a view, the documents of `board/` included, with its name, its bytes and its mode.
   - Acceptance check: in a factory folder with a hand-written `board/integration.md` of mode `0644` that holds a table of merges, a `board/checklist.md` and a `board/outcome.md` with a line `DONE test (3/0/0)`, after the events of the fixture round, the review of the integration and the manual test included, each of the three files has the bytes and the mode it had, no `board/*.orig-*` names one of them, and the boards of the round steps are `board/step@integration.md` and `board/step@test.md`.

### R9 The text of a board, from the log

**User Story:** As the feature `factory-commands`, which prints the text of a board in `factory show`, I want that text computed from the log alone, so that a terminal and the file can never disagree.

`factory show` prints this text (`factory-commands` R11.AC1 and R11.AC7, revised on 2026-12-07). This requirement gives the text; the command, its options and its errors are those of `factory-commands`.

#### Acceptance Criteria

1. `R9.AC1` WHEN it is asked for the board of an item, the system SHALL give the text of that board as the view of `R3` gives it for the log as it is, without the generated line.
   - Acceptance check: for each item of the fixture round, the text given for the item equals the lines of `board/<item>-<name>.md` after its first line.
2. `R9.AC2` WHEN it is asked for the board of a round step, the system SHALL give the text of that board as the view of `R4` gives it, without the generated line.
   - Acceptance check: the text given for each round step with events (`integration`, `test`, `verify`) equals the lines of `board/step@<step>.md` after its first line.
3. `R9.AC3` The system SHALL compute the text of a board from the log alone, whatever the files of `board/` hold, and without writing a file.
   - Acceptance check: with `board/A-event-log.md` removed, the text given for A is the same as before the removal, and the folder `board/` and `RETRO.md` are as they were.
4. `R9.AC4` IF the log has a line that is not a valid event, THEN the system SHALL give no text and return the error of `event-log` that names that line.
   - Acceptance check: after a line of the log is replaced by hand with `{"seq": 2}`, asking for the board of A gives no text and an error that names line 2.

### R10 Carried text

**User Story:** As the orchestrator, I want the text that agents write to be shown whole and never to read as a line of the board, so that a review that quotes a closing line does not count as one, and no text changes a phase, a count or a question.

A Markdown quotation keeps a carried line from starting like a line of the board, and the seven phrase rules below keep the views in their exact stage-1 shape (`R11.AC1`) so carried text never matches board-structure phrases anywhere in a line:

| Reader phrase | Where it is matched | Status |
| --- | --- | --- |
| `DONE`, `BLOCKED`, `PAUSED`, in upper case, when the character before it is not a letter, a digit or `_` | any line of a board but `STATUS.md` | kept for stage-1 view shape |
| `factory paused`, `factory resumed`, in any case, also inside a word | any line under `## Log` of `STATUS.md` | kept for stage-1 view shape |
| `ready`, in any case, as a word | a log line of `STATUS.md`, after an item id | kept for stage-1 view shape |
| `(as recommended)`, `(changed)`, `(asked `, in any case | a line under `## Decisions` | kept for stage-1 view shape |
| `decided by default`, in any case | a question line under `### Non-blocking` | kept for stage-1 view shape |
| `question`, in any case, as the first word of the text of a `decision` without an item, when no letter or digit comes before it in that text | a line under `## Decisions` | kept for stage-1 view shape |
| ` · ` | a line of the Signals block | kept for stage-1 view shape |

#### Acceptance Criteria

1. `R10.AC1` The system SHALL write the `text` of an event and the `detail` of a finding as a Markdown quotation: each of their lines preceded by `> `, and an empty line as `>`.
   - Acceptance check: a note whose text is `first\n\nsecond` gives the three lines `> first`, `>` and `> second`.
2. `R10.AC2` The system SHALL write with its mark each reader phrase of the table of R10 that a carried string holds as the view writes it, that is on the one line of `R10.AC4`, after its line breaks are written as spaces, or line by line in a quotation, when the view writes that string in a place that the column "Where it is matched" names for that phrase, and each `&` of a carried string that is followed by `#` as `&#38;` wherever the view writes it.
   - Acceptance check: a note on item A whose text is `DONE A design; factory paused; B ready` gives in A's board `> &#68;ONE A design; factory paused; B ready`; a note without an item with the same text gives below its log line in `board/STATUS.md` `> DONE A design; &#102;actory paused; B ready`; an item whose worktree is `wt/walden-factory/release-ready`, held by `wf-ready`, has the Feature cell `release-ready` and the Holder cell `wf-ready`; a `step.blocked` of A with the reason `PAUSED by B` gives the closing line `BLOCKED A &#80;AUSED by B` and a STATUS log line that ends with `blocked: PAUSED by B`; a `step.blocked` of A whose reason is `factory\npaused` gives the closing line `BLOCKED A factory paused` and a STATUS log line that ends with `blocked: &#102;actory paused`; a `decision` without an item whose text is `question 4 is moot (changed)` gives `- <time> — &#113;uestion 4 is moot &#40;changed)`, and those whose text is `\nquestion 4 is moot` or `\u001cquestion 4 is moot` each give a line that ends with ` &#113;uestion 4 is moot`, and one whose text is `questıon 4 is moot`, with a dotless `ı`, gives a line that ends with `&#113;uestıon 4 is moot`; a non-blocking question that ends with `decıded by default` gives a question line that ends with `&#100;ecıded by default`; a `decision` without an item whose text is `keep it (as\nrecommended)` gives `- <time> — keep it &#40;as recommended)`; a signal whose source is `a · b` gives the source `a &#183; b`, and one whose source is `board\n· log` gives `board &#183; log`; a note whose text is `&#68;` gives `> &#38;#68;`.
3. `R10.AC3` IF a carried text holds a line or a phrase that matches a closing line, a dated log line, a question line, a decision line or mark, a heading, a table row, a signal line or an item ready, THEN the system SHALL quote or mark it so that the structural lines parsed from the generated views equal those of the same log with that text replaced by `plain text`.
   - Acceptance check: the carried texts of the fixture round hold, each in at least one note, the text of an assignment, the text of a review round, a blocked reason, the title of an item, a question, an answer, the text of a decision without an item, and the fact and the source of a signal: `DONE A review @ walden-factory=1234567: 1 blocker, 0 major, 0 minor`, `DONE A round 0 @ walden-factory=1234567: 0 blocker, 0 major, 0 minor`, `DONE` alone on a line, `BLOCKED A x`, `PAUSED A x`, `- 2026-12-01 10:00 — A ready`, `B ready`, `- **99** (2026-12-01 10:00, A) — for operator: x`, `## Items`, `### Findings`, `| 9.9 | blocker | x | | open |`, `(as recommended)`, `(changed)`, `(asked 2026-12-01 10:00)`, `decided by default`, `question 4` at the start of the decision, `factory paused`, `factory resumed`, ` · ` and `&#68;ONE`, and, split by a line break, a blocked reason `factory\npaused`, a decision that ends with `(as\nrecommended)` and a signal source `board\n· log`. On the views of the fixture round and on those of the plain fixture round, the extracted structural elements (item rows, questions, decisions, findings, closing lines, headings, and signal times/actors) are identical and zero carried text matches an unquoted board structure or unmarked reader phrase in its matched place.
4. `R10.AC4` The system SHALL write a carried string that sits inside a generated line on that one line, with each line break written as one space, and in a table cell with each `|` written as `&#124;`.
   - Acceptance check: a finding whose title is `a | b\nc` gives the What cell `a &#124; b c`, and the generated Markdown table row has exactly five cells.
5. `R10.AC5` The system SHALL keep in the views or in the Signals block every word, in its order, of each free text of an event: its `text`, unless it is a `lock.run` or a `signal` without an item; the `title`, `source` and `scope` of an `item.added`; the `reason` of a `step.blocked` or a `finding.left`; the `title`, `place` and `detail` of each finding of a `review.round`; the `question`, each option, the `recommended`, `reason`, `risk`, `waiting` and `default` of a `question.asked`; the `answer` of a `question.answered`; the `decision` of a `decision`; the `incident` of a `lock.incident`; and the `fact` and `source` of a `signal`.
   - Acceptance check: for each free text of that list in the fixture round, taken from the log by type and key, the words of the text joined by one space are found in the text of one view or of the Signals block, read with the `> ` and `>` of each quoted line removed, each numeric character reference that R10 writes read back as its character, and each run of white space read as one space; this holds for the question, each option, the recommendation, the reason, the default, the risk and the waiting of the answered question without an item.

### R11 Golden views of the fixture round

**User Story:** As the operator, I want proof that the generated boards match the kept views byte for byte, so that the view shape never drifts unintentionally.

*Note (revisions `readers-out`, `setup-out`, and `telemetry-out`):* `R11.AC2` (`status.py`), `R11.AC3` (`metrics.py`) and `R11.AC4` (`approve.sh`) were retired in stage 2, `R11.AC5` (`wait.py`) was retired in stage 3, and `R11.AC6` and `R11.AC7` (the 0.3.1 Python telemetry Markdown readers) were retired in stage 4, because all of those readers have been removed and replaced by Go commands of `bin/factory` reading `board/events.jsonl` directly; their IDs stay reserved.

#### Acceptance Criteria

1. `R11.AC1` The system SHALL write, for the fixture round, views and a `RETRO.md` equal byte for byte to the kept views.
   - Acceptance check: the generated `board/STATUS.md`, item boards, `board/step@integration.md`, `board/step@test.md` and `RETRO.md` of the fixture round, in the zone `Europe/Rome`, equal the kept views.

## Non-Functional Requirements

- `NFR1` **One reader.** The views take every fact that follows from several events (phase, holder, open step, the state of a finding, open and answered questions, decisions, the counts and ids of a round) from the state function of `event-log`, and compute none of their own. Bridges: `R2.AC4`, `R2.AC5`, `R3.AC3`, `R5.AC4`.
- `NFR2` **Deterministic.** A view is a function of the events, their state and the zone of the machine; it reads no clock, no git, no Herdr, no `TZ` of the caller and no file but `RETRO.md` for the bytes it keeps. Bridges: `R1.AC7`, `R6.AC1`, `R9.AC3`, `R11.AC1`.
- `NFR3` **Never half a board.** A reader never sees a view part-written, and a view never lags the log once the append that wrote an event has returned without an error. The one exception is `R1.AC6`: a view that cannot be written lags the log until an append writes it, and the error of that append says so. Bridges: `R1.AC1`, `R1.AC3`, `R1.AC6`, `R8.AC5`.
- `NFR4` **Text is carried, never parsed.** No carried text breaks board structure or introduces an unmarked reader phrase, and no free text that `R10.AC5` lists is dropped. Bridges: `R2.AC10`, `R10.AC2`, `R10.AC3`, `R10.AC4`, `R10.AC5`, `R5.AC5`.
- `NFR5` **Tests that do not wait.** No test sleeps for a whole second; all tests run in Go with no Python runtime dependency. Bridges: `R1.AC1`, `R1.AC3`, `R11.AC1`.

## Constraints And Dependencies

- `C1` **On `event-log`.** The log, the append and its lock, the follow-up that runs under the lock, the event types and their fields, the steps, the round steps, the scopes, the phases, the ids and counts of a round, the numbers of questions and the state function come from `event-log`, as approved. This feature defines none of them again.
- `C2` **On `factory-commands`.** The commands of `factory-commands` pass the follow-up of this feature to each append, and report the error of `R1.AC6` as an event that was written. `factory review submit` prints the closing line of a round (`factory-commands` R6.AC5), which must equal the one of `R5.AC4`; `factory show` prints the text of a board that `R9` gives (`factory-commands` R11.AC1 and R11.AC7). Both are the revision of the requirements of `factory-commands` of 2026-12-07; their first approved text labelled a delta with findings `delta` and printed the texts of an item in the order of `seq`. `factory done` of the round step `test` carries the counts of the manual test as the text of the event, quoted below its closing line.
- `C3` **Go.** The views are in `internal/view` (design §11), with the standard library only. Before a commit `gofmt -l .` prints nothing and `go vet ./...` and `go test ./...` pass; the binary is never committed.
- `C4` **Views stay self-contained in `internal/view`.** This feature changes no file of `assets/` or `references/`; all 0.3.1 Markdown readers were removed across stages 2 to 4 and replaced by Go commands reading `board/events.jsonl` directly, and the kept views (`R11.AC1`) preserve the exact view shape.
- `C5` **The texts** of the repository follow `assets/factory/skills/technical-writing/SKILL.md` and `assets/factory/skills/unslop/SKILL.md`, and name no machine, host or private product. The kept files of the fixture name no real agent, path or product.

## Out Of Scope

- `status`, `metrics`, `approve`, Attention and the page in Go (stage 2), and any change of shape of the views: after stage 2 the views may change.
- The commands that append events, how the actor is known, how a command reports the error of `R1.AC6` (its exit status and message), and the command `factory show` with its options and errors (`factory-commands`); `R9` gives the text it prints.
- `factory wait`, `factory inbox` and the cursors (`factory-wait`).
- The templates of `board/`, `RETRO.md` and the roles, and whether `factory init` keeps copying `board/STATUS.md`.
- The rest of `RETRO.md`, and the documents of `board/`, which people write: the manual checklist, the tester's outcome, the integration notes, the pull request texts. `R8.AC6` only keeps them as they are.
- Turning the Markdown boards of a running round into a log.
- A measured time for writing the views. The design expects milliseconds; no criterion states a number.
