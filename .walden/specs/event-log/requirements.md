---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-12T10:50:48Z
last_modified: 2026-12-12T10:50:48Z
approved_fingerprint: sha256:102c00c553deef77003a0368885445c9481ade1ea98ea0b162529e87181eb94d
---

# Requirements Document

<!-- assumed: the phases of this specification are approved by the operator's assistant, after the reviewer's reading (decision of the round, 2026-12-07). A first approval of these requirements, given by the spec agent before it knew that decision, is replaced by the approval of this revision. -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-09, for the stage-2 revision readers-out -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-10, for revision delivery-merged -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-10, for revision done-integration -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-12, for revision final-verify-step -->

## Introduction

Today the state of a round lives in Markdown that agents type: the Items table of `board/STATUS.md`, the closing lines, the questions, the decisions and the Findings tables of the item boards. Seven programs read the Items table with three rules, four lists of phase words disagree, and the times are typed by hand. The design that the operator accepted on 2026-12-07 (`board/design-go-runtime.md` of the round) moves that state into a log of typed events, written by one Go binary, `factory`.

This feature is the first piece of stage 1. It adds the Go module of the repository, the log file and the way to append to it, the types of event and their checks, the one function that turns the log into the state of the round, the command `factory log verify`, and the rule that every command of the binary follows for its help, its usage and its exit status. The commands with which agents write events (`board` commands), the Markdown views and `factory wait` are three other features of the round, and they build on this one.

**Revision `readers-out` (stage 2, 2026-12-09).** Stage 2 replaces the legacy Python and Bash readers (`status.py`, `view.py`, `metrics.py`, `approve.sh`, `preflight-delivery.sh`, `validate-ci-walden.sh`, `close.py`) with commands of `bin/factory` (`factory-status`, `factory-metrics`, `factory-checks`, `factory-close`) that read `board/events.jsonl` directly through this feature's state function. `R8.AC3` keeps its exact eleven phase words, and its acceptance check no longer reads `PHASES` from the removed `scripts/status.py`.

**Revision `delivery-merged` (2026-12-10).** `R5.AC18` refuses a `delivery.merged` event when no item in the state has phase `integrated`, so that an accidental or duplicate delivery record cannot append a no-op event while items stay before `integrated` or already `delivered`. The fields of `delivery.merged` (`R4`), format 1 (`C6`), and the phase transition (`R8.AC2`) stay unchanged.

**Revision `done-integration` (2026-12-10).** The round step `integration` is no longer a review-only step: any holder assigned `integration` (for example an implementer running the final verify or integration checks) can close it with `step.done`, while a reviewer holding `integration` can still close it with `review.round` (no item, `round` other than 0). Only the item review steps (`round0`, `review`, `delta`) remain review-only steps that refuse `step.done` (`R5.AC13`). Format 1 (`C6`), the event types (`R4`), and the item phases (`R8`) stay unchanged.

**Revision `final-verify-step` (2026-12-12).** Adds a third round step, `verify`, for the final verify of a round, alongside `integration` and `test`. In round `wf-r8` the integration review held `integration` while the final verify ran, so the final verify had no step of its own and closed with a note. With `verify` as its own round step (`R4`, `R4.AC10`, `R5.AC13`, `R5.AC14`, `R7.AC11`), the final verify is assigned, blocked, paused, and closed with `step.done` independently of `integration` and `test`, while `review.round` without an item stays bound to `integration` only. Format 1 (`C6`), the event types (`R4`), and the item phases (`R8`) stay unchanged.

In this document:

- *the factory folder* is the folder of a round: it holds `board/`, `state/`, `bin/` and `factory.env`;
- *the log* is the file `board/events.jsonl` of the factory folder;
- *a line* of the log is a sequence of bytes that ends with a newline; *a cut line* is the bytes after the last newline of the log, when there are any;
- *an event* is one JSON object on one line, with the fields of R1;
- *a caller* is the Go code that asks for an append: a command of the binary, or a test;
- *an append* is one request of a caller to add one event to the log; it is *refused* when it adds nothing, and the caller gets the reason;
- *the state* is the value that the state function of R7 returns for the events of the log;
- *a round step* is `integration`, `test` or `verify` (R4): work on the integration (reviews or checks), the manual test, and the final verify of the round, which belong to no item;
- *a review step* is `round0`, `review` or `delta`: a step of an item that a reviewer closes with a `review.round`, never with a `step.done`;
- *the scope* of an `item.assigned`, `step.done`, `step.blocked` or `step.paused` is its item, or, when it has no item, the round step that its `step` names; the scope of a `review.round`, `finding.closed` or `finding.left` is its item, or `integration` when it has none;
- *the open step* of a scope is the step of its last `item.assigned`, from that event until a `step.done` of that step, a `review.round` of the scope when the step is a review step or `integration`, a new `item.assigned` of the scope, or the end of the item (`item.dropped`);
- *the checks of R4 and R5* apply to each append and to each event read from the log, except `R4.AC8` and `R4.AC9`, which apply to the event that a caller gives to an append: a `log.opened` or `log.repaired` read from the log, with the fields that the binary set, passes them;
- *a new factory folder*, in the acceptance checks, is a folder that holds empty `board/` and `state/` folders and no `factory.env`;
- *a commit map* is a JSON object whose keys are the short names of repositories and whose values are commit hashes: 7 to 40 lowercase hexadecimal characters;
- *an agent name* and *an item id* are strings of 1 to 64 characters, made of letters, digits, `.`, `_` and `-`, that start with a letter or a digit;
- *the design* is `board/design-go-runtime.md` of round `wf-r5`; the sections it names are its own.

<!-- assumed: the actor of an event is given by the caller; how the binary knows it (HERDR_PANE_ID, state/panes.tsv) and which actor may write which type are the feature factory-commands (design §9; PLAN.md, Queue row B). This feature checks only that the actor is a well-formed name. -->
<!-- assumed: the checks of this feature depend only on the event and on the state that the log gives. A check that asks git, the disk or Herdr (a commit that exists, a worktree that is there, an agent that runs) is a check of the commands, in factory-commands, because it is not a property of the log and verify could not repeat it later. -->
<!-- assumed: the log has no lock for readers. A reader reads the file whole and skips a cut line: a writer that is appending leaves, at worst, a cut line, so a reader never needs the writers' lock (design §5, "Rules"). -->
<!-- assumed: the clock of the machine can go back (a correction of the time); the binary then stamps the time of the previous event, so that `at` never goes back in the log and no write is refused for a clock the caller does not control. -->
<!-- assumed: the step words are a closed list, and each gives one phase word of today's template of STATUS.md, so that the views of item C write today's Phase cell. A new step is a change of this specification. -->
<!-- assumed: `fixes` is the step of whoever corrects what a review found. After a round 0, the reading of a specification, the fixes are the spec writer's and the item is in phase spec; after a code review they are the implementer's. -->
<!-- assumed: the version of the binary is the `metadata.version` of the SKILL.md of the tree it is built from, embedded by a package at the root of the module, since `go:embed` cannot reach a parent folder. A release then changes no Go file, and CONTRIBUTING.md keeps one list of places that hold the version. -->
<!-- assumed (decision 6 of the round, 2026-12-07): the review of the integration and the manual test are round steps, written with the same step events as an item's steps and no item, so that their closing lines become events too. The review of the integration closes with a `review.round` with no item; its findings belong to the scope `integration`. -->
<!-- assumed (revision done-integration, 2026-12-10): the round step `integration` carries both integration reviews (closed with `review.round`, no item) and non-review integration work such as final verifies or integration checks (closed with `step.done`, no item). Because `event-log` checks events without knowing agent roles, `step.done` of `integration` is accepted for any well-formed actor while `integration` is open; `review.round` without an item remains accepted while `integration` is open (with `round` other than 0) and refused otherwise. -->
<!-- assumed (revision final-verify-step, 2026-12-12): the final verify gets its own round step `verify` (a single lowercase word matching `integration` and `test`), closed with `step.done` and never with `review.round` (which remains bound to `integration` only). -->
<!-- assumed: a review step closes with its `review.round` (review finding 0.1 of round 0), so the reviewer runs one command per round and the item's open step never outlives the round. A `review.round` of a scope whose open step is not a review step is refused: a round always answers an assignment. -->
<!-- assumed: `ROUND` is read as the template `assets/factory/factory.env` writes it, `KEY="value"`, with no expansion, and, for the forms the template writes, as `factory status` and the shell read it: spaces or tabs before the key and a `# …` after the value are ignored (review finding 0.15); a missing or empty value gives the name of the factory folder, as `factory status` does, so the binary's own first event always has a round. -->
<!-- assumed: a line that no check accepts is repaired by a person: the assistant corrects each named line, or replaces it with a `note` by `assistant` that keeps its `seq`, takes the `at` of the line before it and says in its text what the line held, and never removes a line; line 1 is always corrected into a `log.opened` with format 1, the round and the version, never replaced by a note, since removing one would shift the `seq` of every later line and break every `ref` that names them (review finding 0.12). It is the one edit of the log by hand. Which event a broken line meant is a judgment that no program can make, so the binary names the remedy and does not apply one. -->
<!-- assumed: after `round.closed`, only `note`, `signal`, `agent.stopped`, `lock.run`, `lock.incident` and `log.repaired` are accepted: the retrospective writes signals after the close, `factory close` stops the agents after a first close, and a lock can still run; `log.repaired` records a repair of the file that an accepted append makes (`R3.AC3`), and refusing it would refuse every later append of the closed round (the implementer's finding of 2026-12-07); nothing else changes the state of a closed round. -->
<!-- assumed: the minimum Go version of go.mod is 1.22 (PLAN.md lets item A choose it, at most the one CI installs; Go 1.26 is on the machine of the round). It is a constraint, C2. -->

## Requirements

### R1 The log and its lines

**User Story:** As an agent of a round, I want the state of the round in one file of typed lines, so that every program reads the same facts and no line depends on how somebody typed it.

#### Acceptance Criteria

1. `R1.AC1` The system SHALL keep the events of a round in the file `board/events.jsonl` of the factory folder, one event per line, each line ending with a newline.
   - Acceptance check: after three appends to a new factory folder, the file has exactly four newline-terminated lines, `log.opened` (`R1.AC7`) and the three events, and each parses as one JSON object.
2. `R1.AC2` The system SHALL write every event as one JSON object with exactly the fields `seq`, `at`, `actor`, `type`, `item`, `ref`, `data` and `text`, in that order.
   - Acceptance check: the keys of every line of a log written by the binary, read in order, are those eight names; a log line with a ninth key or a missing key fails `factory log verify`.
3. `R1.AC3` The system SHALL give the first event of a log `seq` 1 and every later event the `seq` of the event before it plus 1.
   - Acceptance check: after 50 appends to a new factory folder, the `seq` values of the log are 1 (`log.opened`) to 51 in file order.
4. `R1.AC4` The system SHALL set `at` to the time of the clock it is given, in UTC, as `YYYY-MM-DDTHH:MM:SS.mmmZ`.
   - Acceptance check: an append with a clock fixed at 2026-12-07 09:03:41.207 in the zone UTC+01:00 writes `"at": "2026-12-07T08:03:41.207Z"`.
5. `R1.AC5` IF the clock reads a time earlier than the `at` of the last event of the log, THEN the system SHALL write the `at` of that last event.
   - Acceptance check: with a clock that goes back one minute between two appends, the second event's `at` equals the first's.
6. `R1.AC6` The system SHALL write `item` as an item id or `null`, `ref` as a `seq` or `null`, `data` as a JSON object, and `text` as a string, possibly empty.
   - Acceptance check: an event appended without item, ref, data or text is written as `"item": null, "ref": null, "data": {}, "text": ""`.
7. `R1.AC7` WHEN an append reaches a log that has no line, because it does not exist, is empty or holds only a cut line, the system SHALL write first an event of type `log.opened`, actor `factory`, whose data has `format` 1, the round named by the `ROUND` line of `factory.env`, and the version of the binary.
   - Acceptance check: the first append to a factory folder whose `factory.env` has `ROUND="wf-test"` produces two lines: `seq` 1 is `log.opened` with `{"format": 1, "round": "wf-test", "version": <the version of SKILL.md>}`, and `seq` 2 is the appended event. A log of 30 cut bytes and no newline gets, after one append, `log.opened` at `seq` 1, `log.repaired` with `{"removed_bytes": 30}` at `seq` 2, and the event at `seq` 3.
8. `R1.AC8` The system SHALL never change or remove a line of the log that ends with a newline.
   - Acceptance check: the bytes of the log up to its last newline before any append are a prefix of the log after it, for every append, refused or not.
9. `R1.AC9` The system SHALL take the round of `log.opened` from the last line of `factory.env` that starts with `ROUND=` after any spaces or tabs, as the text between the pair of double or single quotes that follows `=`, or, without quotes, the text up to the first space or `#`, with no expansion; and, when there is no such file, no such line or an empty value, from the name of the factory folder.
   - Acceptance check: in a factory folder named `r7`, the round is `wf-x` for `ROUND='wf-x'`, `wf-x` for `  ROUND="wf-x"  # the round`, `wf-y` for `ROUND=wf-y # c`, `$HOME` for `ROUND="$HOME"`, `r7` for `ROUND=""`, and `r7` without `factory.env`.

### R2 Appending

**User Story:** As a command of the binary, I want to append one checked event at a time, so that two agents writing at once cannot corrupt the log or give two events one number.

#### Acceptance Criteria

1. `R2.AC1` WHEN a caller appends an event, the system SHALL hold an exclusive `flock` on `state/events.lock` of the factory folder from before it reads the last `seq` until after the new line is synced.
   - Acceptance check: while a second process holds that `flock`, an append does not return and the log does not grow; it completes once the lock is released.
2. `R2.AC2` WHEN a caller appends an event that passes the checks of R4 and R5, the system SHALL write the event as one line with a single write and sync the file before the append returns.
   - Acceptance check: the append returns the written event, the log's last line is that event, and the file was synced (observed through the file the append uses) before the return.
3. `R2.AC3` WHEN appends are made by several processes at the same time, the system SHALL give each accepted event its own `seq`, with no hole and no repeat.
   - Acceptance check: 8 processes that append 25 events each, all at once, leave a log of 201 events (with `log.opened`) whose `seq` values are 1 to 201 and that `factory log verify` accepts.
4. `R2.AC4` IF an append is refused, THEN the system SHALL leave the log unchanged and return the reason, naming the field that is wrong.
   - Acceptance check: an append of `step.done` without `step` returns an error that names `data.step`, and the log's bytes are the same as before it.
5. `R2.AC5` WHEN a caller gives an append a follow-up, the system SHALL run it with the new event and the new state while it still holds the lock.
   - Acceptance check: a follow-up that tries a non-blocking `flock` on `state/events.lock` finds it held, and receives the event just written and a state that includes it.
6. `R2.AC6` IF the follow-up of an append fails, THEN the system SHALL keep the appended event and return the failure to the caller.
   - Acceptance check: a follow-up that returns an error makes the append return that error, and the log still ends with the event.
7. `R2.AC7` IF the folder `board/` or `state/` of the factory folder does not exist, THEN the system SHALL refuse the append and say which folder is missing.
   - Acceptance check: an append in a folder without `state/` returns an error that names `state/`, and creates no file.
8. `R2.AC8` IF the log has a line that is not a valid event, THEN the system SHALL refuse every append with a message that names the first such line, the command `factory log verify`, and the remedy: the assistant corrects each named line, or replaces it with a `note` by `assistant` that keeps its `seq`, takes the `at` of the line before it and says in its text what the line held, and never removes a line; line 1 is always corrected into a `log.opened` with format 1, the round and the version, never replaced by a note.
   - Acceptance check: after a line of the log is replaced by hand with `{"seq": 2}` followed by a newline, an append returns an error naming line 2, `factory log verify`, the assistant and the `note` that keeps the `seq`, and the log is unchanged; after line 2 is replaced as the remedy says, `factory log verify` exits 0 and the append is accepted.

### R3 A line cut by a crash

**User Story:** As an agent, I want a writer that died in the middle of a line to cost nothing, so that the log stays readable after a crash.

#### Acceptance Criteria

1. `R3.AC1` WHEN the log ends with a cut line, the system SHALL read the log as if the cut line were not there.
   - Acceptance check: the state of a log of 4 events followed by the first 30 bytes of a fifth equals the state of the 4 events.
2. `R3.AC2` WHEN an append finds a cut line at the end of the log, the system SHALL remove the cut line before it writes.
   - Acceptance check: after the append, the log is the 4 earlier lines followed by new lines only, and no line holds the 30 cut bytes.
3. `R3.AC3` WHEN an append removes a cut line, the system SHALL write an event of type `log.repaired`, actor `factory`, whose data gives the number of bytes removed, before the appended event.
   - Acceptance check: the events after the 4 earlier ones are `log.repaired` with `{"removed_bytes": 30}` and then the appended event, with consecutive `seq` values.

### R4 The types of event and their fields

**User Story:** As a reader of the log, I want every event to have the fields of its type and nothing else, so that no program has to guess what a line means.

The types and the fields of their `data`. A name followed by `?` may be left out; every other field is required. The types of the values are those of the column "Value". Strings that are required are not empty.

| Type | `item` | `data` fields |
| --- | --- | --- |
| `log.opened` | none | `format` (1), `round`, `version` |
| `log.repaired` | none | `removed_bytes` |
| `item.added` | required, new | `title`, `kind`, `feature?`, `worktrees`, `source`, `scope?` |
| `item.assigned` | required, or none with a round step | `to`, `step`, `on?`, `commits?` |
| `item.dropped` | required | none: `ref` names the `decision` or `question.answered` it follows |
| `step.done` | required, or none with a round step | `step`, `commits?` |
| `step.blocked` | required, or none with a round step | `step`, `reason`, `unblocker?` |
| `step.paused` | required, or none with a round step | `step`, `commits?` |
| `note` | optional | `section?` |
| `review.round` | required, or none for the review of the integration | `round`, `delta?`, `on`, `commits`, `findings`, `closes?`; set by the binary: each finding's `id`, `counts` |
| `finding.closed` | required, or none for a finding of the review of the integration | `finding`, `commits?` |
| `finding.left` | required, or none for a finding of the review of the integration | `finding`, `reason`, `question?` |
| `question.asked` | optional | `audience`, `blocking`, `question`, `options?`, `recommended?`, `reason?`, `risk?`, `waiting?`, `default?`; set by the binary: `number` |
| `question.answered` | none | `number`, `answer`, `by`, `changed?` |
| `decision` | optional | `decision`, `by` |
| `approval` | required | `feature`, `phase`, `commits`, `walden`; `ref` names the `review.round` it rests on, when there is one |
| `merge.requested` | required | `repo`, `branch`, `commit`, `against`, `tree?`, `conflicts?` |
| `merge.done` | required | `repo`, `commit`, `tree`, `as_predicted` |
| `lock.run` | optional | `resource`, `waited_ms`, `held_ms`, `exit` |
| `lock.incident` | optional | `resource`, `incident` |
| `delivery.preflight`, `delivery.pushed`, `delivery.opened`, `delivery.ci`, `delivery.merged` | none | `head`, `outcome?`, `link?` |
| `agent.started` | none | `name`, `role`, `cli`, `model`, `pane` |
| `agent.stopped` | none | `name` |
| `round.hold`, `round.resume`, `round.closed` | none | none |
| `signal` | optional | `fact`, `source` |

| Field | Value |
| --- | --- |
| `format`, `removed_bytes`, `round` (of `review.round`), `waited_ms`, `held_ms`, `exit`, `number`, `question` (of `finding.left`) | integer, 0 or more (`exit` any integer) |
| `delta`, `blocking`, `changed`, `as_predicted` | boolean |
| `commits` | a commit map with at least one key |
| `commit`, `against`, `head` | a commit hash |
| `tree` | a hash of 40 lowercase hexadecimal characters |
| `kind` | `feature`, `revision`, `reproduce-first` or `maintenance` |
| `step` | `preparation`, `reproduction`, `requirements`, `design`, `tasks`, `spec`, `round0`, `fixes`, `implementation`, `review`, `delta`, `integration`, `test` or `verify` |
| `on` | `requirements`, `design`, `tasks` or `code` |
| `phase` | `requirements`, `design` or `tasks` |
| `audience` | `operator` or `assistant` |
| `by` | `operator` or `assistant` |
| `section` | `reproduction`, `spec`, `implementation`, `review`, `handover` or `log` |
| `to`, `name` | an agent name |
| `worktrees` | a list of at least one object with the strings `repo`, `path`, `branch` and `base` |
| `findings` | a list, possibly empty, of objects with `severity` (`blocker`, `major`, `minor` or `nit`), `owner` (an agent name), `place`, `title` and `detail?`, all strings |
| `closes`, `conflicts`, `options` | a list of strings |
| `counts` | an object with the integers `blocker`, `major`, `minor` and `nit` |
| any other field | a string |

#### Acceptance Criteria

1. `R4.AC1` IF an append names a type that is not in the table of R4, THEN the system SHALL refuse it.
   - Acceptance check: an append of type `item.renamed` is refused with an error that names the type.
2. `R4.AC2` IF the data of an append lacks a required field of its type, THEN the system SHALL refuse it and name the field.
   - Acceptance check: an `item.assigned` without `to` is refused with an error naming `data.to`.
3. `R4.AC3` IF the data of an append has a field that its type does not list, THEN the system SHALL refuse it and name the field.
   - Acceptance check: a `step.done` with `data.summary` is refused with an error naming `data.summary`.
4. `R4.AC4` IF a field of an append has a value outside what the table of R4 allows for it, THEN the system SHALL refuse it and name the field.
   - Acceptance check: an `item.assigned` with `step` `"coding"`, a `review.round` whose finding has severity `"critical"`, and a `step.paused` whose `commits` value is `"xyz"` are each refused with the name of the wrong field.
5. `R4.AC5` IF an append gives an `item` to a type whose `item` is "none", or none to a type whose `item` is "required", THEN the system SHALL refuse it.
   - Acceptance check: a `decision` with item `A` is accepted; a `question.answered` with item `A` and a `step.done` of `design` without an item are refused.
6. `R4.AC6` IF the `text` of an append is longer than 65,536 bytes, or its `data` takes more than 65,536 bytes as written in the line, THEN the system SHALL refuse it.
   - Acceptance check: a note with a text of 65,536 bytes is accepted and one of 65,537 bytes is refused, with an error that gives the limit.
7. `R4.AC7` IF the `text` or a string of the data of an append is not valid UTF-8, or the actor is not an agent name, `assistant`, `operator` or `factory`, THEN the system SHALL refuse it.
   - Acceptance check: a note whose text holds the byte 0xFF is refused; a note whose actor is `"wf5 spec"` is refused.
8. `R4.AC8` IF a caller gives a value for a field that the binary sets (`seq`, `at`, a finding's `id`, `counts`, `number` of `question.asked`), THEN the system SHALL refuse the append and name the field.
   - Acceptance check: a `question.asked` with `data.number` 3 is refused with an error naming `data.number`.
9. `R4.AC9` IF a caller appends an event of type `log.opened` or `log.repaired`, THEN the system SHALL refuse it.
   - Acceptance check: an append of `log.repaired` or of `log.opened` by a caller is refused, and the log is unchanged.
10. `R4.AC10` IF an `item.assigned`, `step.done`, `step.blocked` or `step.paused` names a round step together with an item, or names no item and a step that is not a round step, THEN the system SHALL refuse it.
    - Acceptance check: an `item.assigned` of step `test` or `verify` with item `A` is refused, one of step `design` with no item is refused, and one of step `test` or `verify` with no item is accepted.

### R5 Checks against the state

**User Story:** As the orchestrator, I want an event that contradicts the log to be refused when it is written, so that nobody finds the contradiction hours later in a board.

#### Acceptance Criteria

1. `R5.AC1` IF an append names an item that no earlier `item.added` added, THEN the system SHALL refuse it, except for `item.added` itself.
   - Acceptance check: a `step.done` for item `Z` in a log without `Z` is refused with an error naming `Z`.
2. `R5.AC2` IF an `item.added` names an item that an earlier `item.added` added, THEN the system SHALL refuse it.
   - Acceptance check: a second `item.added` of item `A` is refused.
3. `R5.AC3` IF the `ref` of an append is not the `seq` of an earlier event, THEN the system SHALL refuse it.
   - Acceptance check: in a log of 5 events, an append with `ref` 9 is refused, and one with `ref` 5 is accepted.
4. `R5.AC4` IF the `ref` of an `item.dropped` is missing or names an event that is not a `decision` or a `question.answered`, THEN the system SHALL refuse it.
   - Acceptance check: an `item.dropped` whose `ref` names a `note` is refused; one whose `ref` names a `decision` is accepted.
5. `R5.AC5` IF a `step.done`, `step.blocked` or `step.paused` names a step that is not the open step of its scope, THEN the system SHALL refuse it.
   - Acceptance check: after `item.assigned` of step `design` to item `A`, a `step.done` of step `tasks` is refused; one of step `design` is accepted, and a second `step.done` of `design` is refused.
6. `R5.AC6` IF an event other than `note` or `signal` names an item that was dropped, THEN the system SHALL refuse it.
   - Acceptance check: after `item.dropped` of `A`, an `item.assigned` of `A` is refused and a `note` on `A` is accepted.
7. `R5.AC7` IF a `finding.closed`, a `finding.left` or the `closes` of a `review.round` names a finding that is not an open finding of its scope, THEN the system SHALL refuse it.
   - Acceptance check: closing finding `0.9` of an item that has findings `0.1` and `0.2` is refused; closing `0.1` twice is refused the second time.
8. `R5.AC8` IF a `question.answered` names a question number that was not asked or was already answered, THEN the system SHALL refuse it.
   - Acceptance check: answering question 4 when 3 questions were asked is refused; answering question 2 twice is refused the second time.
9. `R5.AC9` IF the `ref` of an `approval` names an event that is not a `review.round` of the same item with `round` 0 and with `on` equal to the approval's `phase`, THEN the system SHALL refuse it.
   - Acceptance check: an `approval` of phase `design` of item `A` whose `ref` names a `review.round` of item `B`, a round 1 of `A`, or a round 0 of `A` on `tasks`, is refused; one whose `ref` names a round 0 of `A` on `design` is accepted.
10. `R5.AC10` IF a `merge.done` names an item that has no `merge.requested` after its last `item.assigned`, THEN the system SHALL refuse it.
    - Acceptance check: `merge.done` of an item in phase `review` is refused; after its `merge.requested` it is accepted.
11. `R5.AC11` IF a `round.hold` comes while the round is held, or a `round.resume` while it is not, THEN the system SHALL refuse it.
    - Acceptance check: two `round.hold` in a row: the second is refused; a `round.resume` with no `round.hold` before it is refused.
12. `R5.AC12` IF an `approval` of phase `design` or `tasks` has no `ref`, THEN the system SHALL refuse it.
    - Acceptance check: an `approval` of `design` without `ref` is refused; an `approval` of `requirements` without `ref` is accepted.
13. `R5.AC13` IF a `step.done` names a review step, THEN the system SHALL refuse it and name `review.round`.
    - Acceptance check: after `item.assigned` of `round0`, `review` or `delta` to item `A`, a `step.done` of that step is refused with an error that names `review.round`; after `item.assigned` of `integration`, `test` or `verify` with no item, a `step.done` of that round step is accepted and closes it, and a second `step.done` of the same round step is refused.
14. `R5.AC14` IF a `review.round` comes for a scope that has no open step, or whose open step is neither a review step nor `integration`, THEN the system SHALL refuse it.
    - Acceptance check: a `review.round` of item `A` while `A` holds `implementation` is refused, and accepted after `item.assigned` of `review` or `delta`; a `review.round` with no item and no open `integration` step (including when `test` or `verify` is open, or after `integration` was closed by `step.done`) is refused, and accepted while `integration` is open.
15. `R5.AC15` IF a `review.round` has `round` 0 while the open step of its scope is not `round0`, or a `round` other than 0 while it is `round0`, THEN the system SHALL refuse it.
    - Acceptance check: with `round0` open, a round 1 is refused and a round 0 accepted; with `review` open, a round 0 is refused; with `integration` open, a round 0 is refused and a round 1 accepted.
16. `R5.AC16` IF an event other than `note`, `signal`, `agent.stopped`, `lock.run`, `lock.incident` or `log.repaired` comes after a `round.closed`, THEN the system SHALL refuse it.
    - Acceptance check: after `round.closed`, an `item.assigned` and a `question.asked` are refused, and a `signal`, an `agent.stopped` and a `log.repaired` by `factory` are accepted; a log whose last event is `round.closed`, followed by 30 cut bytes, gets after an append of a `note` the lines `log.repaired` with `{"removed_bytes": 30}` and then the note, and `factory log verify` on it exits 0.
17. `R5.AC17` IF the first event of the log is not a `log.opened`, or a `log.opened` stands anywhere else, THEN the system SHALL refuse that event.
    - Acceptance check: the state function of a log whose first event is a `note` returns an error naming `seq` 1; of a log with a second `log.opened` at `seq` 4, an error naming `seq` 4; `factory log verify` reports the same lines.
18. `R5.AC18` IF a `delivery.merged` comes when no item has phase `integrated`, THEN the system SHALL refuse it.
    - Acceptance check: in a log with no items, with items only in `review` or `ready`, and after a first `delivery.merged` has moved every `integrated` item to `delivered`, `delivery.merged` is refused; with at least one item in `integrated`, `delivery.merged` is accepted, including a second `delivery.merged` after another item reaches `integrated`.

### R6 Values that the binary sets

**User Story:** As the reviewer, I want the binary to number findings and questions and to count a round, so that the counts of a round can never disagree with its findings.

#### Acceptance Criteria

1. `R6.AC1` WHEN a `review.round` is appended, the system SHALL give each of its findings the id `<round>.<n>`, where `n` continues after the findings of the same scope and the same round number already in the log.
   - Acceptance check: a first round 0 of item `A` with 5 findings gives ids `0.1` to `0.5`; a second round 0 of `A` with 2 findings gives `0.6` and `0.7`; a round 0 of item `B` starts again at `0.1`.
2. `R6.AC2` WHEN a `review.round` is appended, the system SHALL write in its data `counts`, the number of its findings of each severity.
   - Acceptance check: a round with findings of severities major, minor, minor and nit is written with `"counts": {"blocker": 0, "major": 1, "minor": 2, "nit": 1}`.
3. `R6.AC3` WHEN a `question.asked` is appended, the system SHALL give it in `data.number` the highest question number of the log plus 1, starting at 1.
   - Acceptance check: the first three questions of a log get the numbers 1, 2 and 3, whatever their items.

### R7 The state of the round

**User Story:** As a program of the binary (views, wait, commands), I want one function that turns the log into the state, so that every program reads the same state.

#### Acceptance Criteria

1. `R7.AC1` The system SHALL compute the state that the checks of R5 and R6 and a follow-up receive with the same function that turns the events read from the log into the state.
   - Acceptance check: the state given to a follow-up after each append equals the state that the function returns for the log read from disk after that append.
2. `R7.AC2` The system SHALL give in the state, for each item, in the order of their `item.added`: its id, title, kind, feature, worktrees, source, scope, and its phase as R8 defines it.
   - Acceptance check: a log that adds items `B` then `A` gives a state whose items are `B` and `A` in that order, each with the fields of its `item.added`.
3. `R7.AC3` The system SHALL give in the state, for each item, its open step, if any: the step, what it is on, its holder (the `to` of the assignment), the `seq` and time of the assignment, and whether it is working, blocked or paused.
   - Acceptance check: after `item.assigned` of `design` to `wf5-spec` and `step.blocked`, the item's step is `design` held by `wf5-spec`, blocked; after `step.done` of `design`, the item has no open step.
4. `R7.AC4` The system SHALL give in the state, for each item, the last step that was closed, by a `step.done` or, for a review step, by a `review.round`: its step, actor, commits and time.
   - Acceptance check: after `step.done` of `design` with commits `{"walden-factory": "66fed9d"}`, the item's last closed step is `design` with that commit map; after `item.assigned` of `round0` to `wf5-reviewer` and a `review.round` by `wf5-reviewer`, the item has no open step and its last closed step is `round0` by `wf5-reviewer` with the round's commits.
5. `R7.AC5` The system SHALL give in the state, for each item, its review rounds in log order, each with its `seq`, round, delta, on, commits, counts and time, and its findings, each with its id, round, severity, owner, place, title and its state: open, closed (with the `seq` that closed it), or left (with the reason).
   - Acceptance check: after a round 0 with two findings, a `finding.closed` of `0.1` and a round 0 whose `closes` is `["0.2"]`, both findings are closed, `0.1` by the `seq` of the `finding.closed` and `0.2` by the `seq` of the second round.
6. `R7.AC6` The system SHALL give in the state every question with its number, item, audience, blocking, the fields of its `question.asked`, the time it was asked, and, once answered, the answer, who decided, who carried it and when.
   - Acceptance check: after `question.asked` and `question.answered` by actor `assistant` with `by` `operator`, the question is answered, decided by `operator`, carried by `assistant`.
7. `R7.AC7` The system SHALL give in the state the decisions in log order: every `decision` and every `question.answered`, with its time, who decided, the question number when there is one, and the text of the decision.
   - Acceptance check: a log with a `decision` then an answered question gives two decisions in that order, the second with its question number.
8. `R7.AC8` The system SHALL give in the state, for each item, its approvals and its merge requests and merges, in log order, with the fields of their events and their `seq`.
   - Acceptance check: after `approval` of `design` and `merge.requested`, the item lists one approval for phase `design` and one merge request.
9. `R7.AC9` The system SHALL give in the state whether the round is open, held or closed, the round's name, the format, and the `seq` of the last event.
   - Acceptance check: after `round.hold`, the round is held; after `round.resume`, open; after `round.closed`, closed; the last `seq` is that of the last event.
10. `R7.AC10` IF the events given to the function hold an event that the checks of R4 or R5 refuse against the state of the events before it, THEN the function SHALL return an error that names its `seq` and the check, and no state.
    - Acceptance check: a log whose third event is a `step.done` for an item that does not exist gives an error naming `seq` 3.
11. `R7.AC11` The system SHALL give in the state, for each round step, its open step, its last closed step, its review rounds and its findings, with the fields that `R7.AC3` to `R7.AC5` give for an item.
    - Acceptance check: after `item.assigned` of `integration` with no item, a `review.round` with no item, `round` 1 and one finding, and `item.assigned` of `test` with no item, the scope `integration` has no open step, one round and the finding `1.1` open, and the scope `test` has an open step held by its `to`; after a subsequent `item.assigned` of `integration` to an implementer and a `step.done` of `integration` with commits, `integration` has no open step, its last closed step records `integration`, that actor and those commits, and its earlier round and finding `1.1` stay intact; after `item.assigned` of `integration` to a reviewer and concurrent `item.assigned` of `verify` to an implementer followed by `step.done` of `verify` with commits, `verify` has no open step, its last closed step records `verify`, that actor and those commits, and `integration` keeps its open step intact.

### R8 The phase of an item

**User Story:** As the orchestrator, I want the phase of an item to follow from its events, so that nobody types a phase and the four lists of phase words become one.

The phase is given by the last event of the item that is in this table:

| Event | Phase |
| --- | --- |
| `item.added` | `queued` |
| `item.assigned`, `step.done`, `step.blocked`, `step.paused` with step `preparation` | `preparation` |
| the same with step `reproduction` | `reproduction` |
| the same with step `requirements`, `design`, `tasks` or `spec` | `spec` |
| the same with step `round0` | `round 0` |
| the same with step `fixes`, when the last `review.round` of the item before it has round 0 | `spec` |
| the same with step `fixes`, otherwise | `implementation` |
| the same with step `implementation` | `implementation` |
| the same with step `review` or `delta` | `review` |
| `merge.requested` | `ready` |
| `merge.done` | `integrated` |
| `delivery.merged`, for every item whose phase is `integrated` | `delivered` |
| `item.dropped` | `dropped` |

The events of a round step have no item, and give no phase.

#### Acceptance Criteria

1. `R8.AC1` The system SHALL give each item the phase that the table of R8 gives for the last of its events that the table names.
   - Acceptance check: for a log that walks an item through every row of the table, the phase after each event equals the phase that the table gives, written into the test by hand.
2. `R8.AC2` WHEN a `delivery.merged` is appended, the system SHALL set to `delivered` the phase of every item whose phase is `integrated`, and of no other.
   - Acceptance check: with item `A` integrated and item `B` in review, after `delivery.merged` `A` is delivered and `B` is still in review.
3. `R8.AC3` The system SHALL give as phase only the words `queued`, `preparation`, `reproduction`, `spec`, `round 0`, `implementation`, `review`, `ready`, `integrated`, `delivered` and `dropped`.
   - Acceptance check: the phases that the test of R8.AC1 meets are exactly those eleven words, and the state function produces no other phase word.

### R9 `factory log verify`

**User Story:** As the assistant, I want one command that says whether the log is sound, so that a log edited by hand or broken by a crash is found before a program trusts it.

#### Acceptance Criteria

1. `R9.AC1` WHEN `factory log verify` reads a log in which every line is an event that passes the checks of R1, R4 and R5 against the events before it, the system SHALL print the number of events and the last `seq`, and exit 0.
   - Acceptance check: on a log of 12 valid events the command prints `log: 12 events, last seq 12` and exits 0.
2. `R9.AC2` IF a line of the log is not one JSON object in valid UTF-8 whose keys are the eight names of R1, each once, in the order and the case of R1, or has a `seq` that is not its line number, or an `at` earlier than that of the last line that passed, or fails a check of R4 or R5 against the lines before it that passed, THEN `factory log verify` SHALL print one line for each such line, with its line number and what is wrong, and exit 1.
   - Acceptance check: a log of `log.opened` and valid notes in which line 3 has `seq` 5 and line 7 is a `step.done` of `test` with no item and no open `test` step prints exactly two problem lines, one naming line 3 and `seq`, one naming line 7 and the step; a log whose lines 2 to 5 hold, one each, the key `"SEQ"` for `seq`, the key `text` twice, the keys `seq` and `at` swapped, and a raw byte 0xFF in `text`, prints exactly four problem lines, naming lines 2 to 5; each exits 1.
3. `R9.AC3` IF the log ends with a cut line, THEN `factory log verify` SHALL print the number of its bytes and that the next append removes it, and exit 1.
   - Acceptance check: on a valid log followed by 30 cut bytes, the command names the 30 bytes and exits 1, and the log is unchanged.
4. `R9.AC4` WHEN the log does not exist or is empty, `factory log verify` SHALL print that the log has no events and exit 0.
   - Acceptance check: in a factory folder without `board/events.jsonl`, the command prints `log: no events` and exits 0.
5. `R9.AC5` The system SHALL leave the log, its lock and every other file unchanged when it runs `factory log verify`.
   - Acceptance check: the bytes and modification times of the files of the factory folder are the same before and after the command, on a valid, an invalid and a cut log.
6. `R9.AC6` WHEN `factory log verify` reports a line that is not a valid event, the system SHALL end its output with the remedy: the assistant corrects each named line, or replaces it with a `note` by `assistant` that keeps its `seq`, takes the `at` of the line before it and says in its text what the line held, and never removes a line; line 1 is always corrected into a `log.opened` with format 1, the round and the version, never replaced by a note, then runs `factory log verify` again.
   - Acceptance check: the last line of the output on a log with one invalid line names the assistant, the `note` that keeps the `seq`, and `factory log verify`; on a log that is only cut, there is no such line.

### R10 The command line

**User Story:** As an agent or a script, I want every command of the binary to answer `--help`, a wrong call and a refusal in the same way, so that I can act on its exit status without reading its code.

#### Acceptance Criteria

1. `R10.AC1` WHEN a command of the binary is called with `--help` or `-h`, the system SHALL print its usage on standard output and exit 0, without doing anything else.
   - Acceptance check: `factory --help`, `factory log --help`, `factory log verify --help` and `factory version --help` each print a text starting with `usage: factory` and exit 0; the factory folder is unchanged.
2. `R10.AC2` IF a command is called with an unknown command, an unknown option, a missing argument or an extra argument, THEN the system SHALL print on standard error what is wrong and the line of its usage, and exit 2.
   - Acceptance check: `factory nope`, `factory log verify --dryrun`, `factory log verify extra` and `factory` alone each print on standard error a line naming the problem and a line starting with `usage: factory`, and exit 2.
3. `R10.AC3` IF a command refuses what it was asked, THEN the system SHALL print the reason on standard error, and exit 1.
   - Acceptance check: `factory log verify` on an invalid log exits 1 and writes its lines on standard error, and nothing on standard output.
4. `R10.AC4` WHEN `factory version` is called, the system SHALL print `factory <version>`, where `<version>` is the `metadata.version` of the front matter of the `SKILL.md` of the tree it was built from, and exit 0.
   - Acceptance check: the output of `factory version` equals `factory ` followed by the `metadata.version` read from `SKILL.md` by the test itself.
5. `R10.AC5` The system SHALL use as the factory folder the value of the option `--factory <folder>` when it is given, and otherwise the parent of the folder that holds the executable.
   - Acceptance check: a binary copied to `<tmp>/bin/factory` and run from another folder verifies `<tmp>/board/events.jsonl`; with `--factory <other>`, it verifies `<other>/board/events.jsonl`.

## Non-Functional Requirements

- `NFR1` **One reader.** The state comes from one function, of the events alone: it reads no clock, no file and no environment, and the same events always give the same state (bridged by `R7.AC1`, `R7.AC10`).
- `NFR2` **Durability.** An append that returns success has written its line and synced the file: a crash after the return loses nothing; a crash before it leaves at most a cut line (bridged by `R2.AC2`, `R3`).
- `NFR3` **Safe under concurrent writers.** Any number of processes on one machine can append at once; the log keeps its order and its numbering (bridged by `R2.AC1`, `R2.AC3`).
- `NFR4` **Tests that do not wait.** No test sleeps for a whole second: the clock is passed to the code under test, and the tests of the lock wait on events, not on time (bridged by `R1.AC4`, `R1.AC5`, `R2.AC1`).
- `NFR5` **Plain errors.** Every refusal names the field, line or `seq` that is wrong, and, where another command fixes it, that command (bridged by `R2.AC4`, `R2.AC8`, `R4`, `R9.AC2`).

## Constraints And Dependencies

- `C1` The Go module is at the root of the repository: `go.mod` with no `require`, the command in `cmd/factory`, the code in `internal/`, as design §11 lays out: this feature adds `internal/eventlog` (the file, the append, the reading, the repair), `internal/board` (the types, their checks, the state function) and `internal/cli` (the rule of R10). One package of one file sits at the root, next to `SKILL.md`, to embed it for the version (`R10.AC4`): `go:embed` cannot reach a parent folder.
- `C2` The `go` line of `go.mod` is `go 1.22`. Only the standard library is used.
- `C3` The binary runs on Linux and macOS. `flock(2)` is the lock; Windows is not supported.
- `C4` Before a commit, `gofmt -l .` prints nothing, and `go vet ./...` and `go test ./...` pass. The binary is never committed.
- `C5` A factory that runs on 0.3.1 scripts is not changed: this feature writes no Markdown and changes no script of `scripts/`.
- `C6` The format of the log is 1. A change of the fields of R1 or of the meaning of a field of R4 is a new format.
- `C7` The texts of the repository follow `assets/factory/skills/technical-writing/SKILL.md` and `assets/factory/skills/unslop/SKILL.md`, and name no machine, host or private product.

## Out Of Scope

- The commands with which agents write events (`item add`, `assign`, `done`, `review submit`, `ask`, `approve` and the rest), how the binary knows its caller, which actor may write which type, the checks that ask git, the disk or Herdr, and prompts through Herdr: feature `factory-commands` (item B).
- The Markdown views, `board/STATUS.md` and the item boards written from the state, and the Signals section of `RETRO.md`: feature `board-views` (item C).
- `factory wait`, `factory inbox` and the cursors of `state/cursors/`: feature `factory-wait` (item D).
- Building and installing the binary, and CI: item E.
- `status`, `metrics`, `approve`, the lock of resources, the setup and the telemetry in Go: stages 2 to 4 of the design.
- Turning the Markdown boards of a running round into a log.
- Routing of the next step by the binary, and typed tools through MCP.
- A measured time for an append or a read. The design expects milliseconds; the round measures it, and no criterion states a number.
