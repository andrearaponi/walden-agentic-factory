---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-12T10:50:48Z
last_modified: 2026-12-12T10:50:48Z
approved_fingerprint: sha256:322eca65a31edf9c4f064a3d6c5208f460a0d96716bb8aadda8ba349b509ecab
---

# Requirements Document

<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-10, for revision delivery-merged -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-10, for revision done-integration -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-12, for revision final-verify-step -->
<!-- assumed (revision done-integration, 2026-12-10): any holder of the round step `integration` (implementer, spec, tester, orchestrator or reviewer) may close it with `factory done --step integration`, because `integration` carries non-review work (such as final verifies and integration checks) in addition to integration reviews; a reviewer holding `integration` still closes an integration review with `factory review submit --file <round.json>`, which appends `review.round` with no item. -->

## Introduction

Today an agent of the factory changes the state of a round by typing Markdown: a row of the Items table, a log line with a time it typed, a closing line such as `DONE A round 0 @ walden-factory=66fed9d: 0 blocker, 0 major, 4 minor`, a question with a number it chose. Seven programs read those lines with three different rules, and nothing checks a line when it is written: a time without a date, a reviewer that signs with another's name, counts that disagree with the findings, a commit that does not exist. A handover of one step takes the orchestrator about fourteen edits and prompts.

The feature `event-log` gives the round a log of typed events, `board/events.jsonl`, and one function from the events to the state. This feature gives the agents the commands that write that log. Each command resolves who calls it, checks that the caller may write the event, checks the event against git and the disk, appends it through `event-log`, and prompts through Herdr the agent that the event is addressed to. A refusal appends nothing and names the command to run instead.

**Revision `delivery-merged` (2026-12-10).** Adds `factory delivery merged` (`R2.AC11`, `R14`) so the assistant can record the operator's merge of the delivery as a `delivery.merged` event, moving every item in phase `integrated` to `delivered` (`event-log` R8.AC2) so `factory close` sees delivered worktrees as no longer needed.

**Revision `done-integration` (2026-12-10).** Aligns with `event-log` revision `done-integration`: *a review step* is `round0`, `review` or `delta` (no longer `integration`), so the holder of the round step `integration` can close it with `factory done --step integration` (`R2.AC2`, `R2.AC7`, `R3.AC1`, `R4.AC15`) while a reviewer holding `integration` can still close an integration review with `factory review submit` (no item).

**Revision `final-verify-step` (2026-12-12).** Aligns with `event-log` revision `final-verify-step`: adds `verify` as the third round step (`integration`, `test`, `verify`) for `factory assign`, `factory done`, `factory blocked`, `factory paused`, and `factory show --step` (`R2.AC2`, `R2.AC7`, `R4.AC15`, `R4.AC16`, `R10.AC1`, `R11.AC7`, `R11.AC8`), updates `*a commit of the scope*` (`R3.AC1`) so `verify` accepts commits at or descending from the integration head of each repository (covering release branches created from `_integration` while still refusing unmerged item commits and commits strictly before `_integration`), and lists `verify` alongside `integration` and `test` in `assets/factory/roles/orchestrator.md`.

| Command | Who may run it | Event |
| --- | --- | --- |
| `factory item add` | the orchestrator | `item.added` |
| `factory assign` | the orchestrator | `item.assigned`, and a prompt to the agent it names |
| `factory done`, `factory blocked`, `factory paused` | the holder of the item, or of a round step | `step.done`, `step.blocked`, `step.paused` |
| `factory note`, `factory signal` | anyone | `note`, `signal` |
| `factory review submit` | a reviewer | `review.round` |
| `factory finding leave` | a reviewer or the orchestrator | `finding.left` |
| `factory ask` | the orchestrator | `question.asked`, and a notification when it blocks the operator |
| `factory answer` | the assistant | `question.answered`, and a prompt to the agent that asked |
| `factory decide` | the assistant | `decision` |
| `factory drop` | the orchestrator | `item.dropped` |
| `factory hold`, `factory resume` | the assistant or the orchestrator | `round.hold`, `round.resume` |
| `factory approve` | the assistant | `approval`, and a prompt to the orchestrator |
| `factory merge request`, `factory merge done` | the orchestrator; the assistant | `merge.requested`, `merge.done` |
| `factory delivery merged` | the assistant | `delivery.merged` |
| `factory show`, `factory help` | anyone | none: they read; `show` prints the text of a board that `board-views` gives |

In this document:

- *the factory folder*, *the log*, *an event* and its fields (`seq`, `at`, `actor`, `type`, `item`, `ref`, `data`, `text`), *an append*, *the state*, *an open step*, *a commit map*, the types of event with their fields, the steps and *the checks of an event* have the meanings that the requirements of `event-log` give them. In short: the state is what the one function of `event-log` returns for the events of the log, and the checks of an event are those of its type (`event-log` R4) and those against the state (`event-log` R5), which `event-log` runs at the append;
- *a round step* is `integration`, `test` or `verify`, work on the integration (reviews or checks), the manual test, and the final verify of the round, which belong to no item, as `event-log` says;
- *the scope* of a call is the item it names, or, when it names none, the round step that its `--step` names; for `factory review submit` and `factory finding leave` without an item it is `integration`;
- *the holder* of a scope and *the step it holds* are the holder and the step of the open step of that scope in the state;
- *a refusal* is an exit with status 1 that appends nothing to the log; *a wrong call* is an exit with status 2 that appends nothing to the log, as `event-log` R10 says;
- *the caller* is the process that runs a command; *the pane of the caller* is the value of `HERDR_PANE_ID` in its environment;
- *an agent of the factory* is a name in the first column of a row of `team.tsv` of the factory folder, where a line that starts with `#` is not a row; *its role* is the second column of that row;
- *a foreign pane* is a pane that no row of `state/panes.tsv` names in its second column and in which Herdr reports a named agent;
- *the actor* of a call is the agent whose row of `state/panes.tsv` names the pane of the caller in its second column, or `assistant` when the caller has no pane, or a pane that is neither named by a row nor a foreign pane;
- *the role of the actor* is the role of that agent in `team.tsv`, `assistant` for the actor `assistant`, and none for an agent that has no row in `team.tsv`;
- *a worktree of the item* is an entry of `worktrees` of the `item.added` event of the item, with its repository, its path in the factory folder, its branch and its base; *the worktrees of a scope* are those of its item, or, for a round step, the folders `wt/<repo>/_integration` of the factory folder;
- *a commit given* to a command is a value of the option `--commit`, written `<sha>` or `<repo>=<sha>`; the option may be repeated, once per repository; `<sha>` alone names the repository of the scope's only worktree; *a commit of the scope* in a repository is, for an item, a commit that the git repository of the item's worktree in that repository has; for the round steps `integration` and `test`, a commit in the history of the integration head of that repository (the head itself or one of its ancestors); and for the round step `verify`, a commit at or descending from the integration head of that repository (the integration head is that commit or an ancestor of it), so that commits on a release branch made from the integration branch are accepted while commits on unmerged item branches and ancestors strictly before the integration head are refused;
- *a review step* is one of the steps `round0`, `review` and `delta`, as `event-log` names them;
- *a prompt to an agent* is a call of `herdr agent prompt <agent> <text>`, made through the one package of the binary that calls Herdr;
- *the specification documents of a phase* are, under `.walden/specs/<feature>/` of a worktree, `requirements.md` for the requirements, `requirements.md` and `design.md` for a design, and those two with `tasks.md` for a task plan; *the body* of a document is its text below its front matter;
- *the round 0 of a phase* of an item is the last `review.round` event of that item whose `round` is 0 and whose `on` is that phase;
- *the integration head* of a repository is the `HEAD` of `wt/<repo>/_integration` of the factory folder;
- *the merge of a request* is the oldest commit of the first-parent chain of the integration head that comes after the `against` of a `merge.requested`, whose parents other than the first include the `commit` of that request; a request whose commit went in by a fast-forward has none;
- *the board path* of an item is `board/<id>-<name>.md`, where `<name>` is its feature or, when it has none, the last folder of the path of its first worktree, as `board-views` writes the board of an item (its R1.AC5); for the item of a call of `factory item add` it is made from the id, the `--feature` and the first `--worktree` of the call;
- *the text of a board* is the text that the feature `board-views` gives for the board of an item or of a round step, computed from the log (its R9);
- *a view error* is the error that the views of `board-views` return when they cannot write a file after the event is in the log (its R1.AC6): it names the file and the `seq` of the event.

## Requirements

### R1 The actor of a call

**User Story:** As the operator, I want every event to carry who wrote it, taken from the machine and not typed, so that no line of a board is signed with a name that did not write it by mistake.

#### Acceptance Criteria

1. `R1.AC1` WHEN a command appends an event and the pane of the caller is named by a row of `state/panes.tsv`, the system SHALL write as the `actor` of the event the agent of that row.
   - Acceptance check: a call with `HERDR_PANE_ID` set to the pane of `wf-spec` in `state/panes.tsv` appends an event whose `actor` is `wf-spec`, whatever name the call's arguments contain.
2. `R1.AC2` WHEN a command appends an event and the caller has no pane, or a pane that no row of `state/panes.tsv` names and that is not a foreign pane, the system SHALL write `assistant` as the `actor` of the event.
   - Acceptance check: a call without `HERDR_PANE_ID`, a call whose pane the fake Herdr reports with no agent name, and a call whose `state/panes.tsv` does not exist, each append an event whose `actor` is `assistant`; so does a call whose fake Herdr fails.
3. `R1.AC3` WHEN the assistant runs `factory answer`, `factory decide` or `factory approve` with `--by operator`, the system SHALL append an event whose `actor` is `assistant` and whose `data` names `operator` as the one who decided.
   - Acceptance check: the appended event has `actor` `assistant` and `by` `operator` (for `approval`, the `by` of the `question.answered` it writes); the same call without `--by` has `by` `assistant`.
4. `R1.AC4` IF a caller whose actor is not `assistant` passes `--by`, THEN the system SHALL refuse the call.
   - Acceptance check: `factory answer 3 --text "yes" --by operator` from the pane of an agent exits 1 and the log does not grow.
5. `R1.AC5` IF `--by` is given another value than `operator`, THEN the system SHALL treat the call as a wrong call.
   - Acceptance check: `factory answer 3 --text "yes" --by orchestrator` from the assistant exits 2 and the log does not grow.
6. `R1.AC6` IF the pane of the caller of a command that appends is a foreign pane, THEN the system SHALL refuse the call with a message that names the agent that Herdr reports and `state/panes.tsv`.
   - Acceptance check: with the fake Herdr reporting `wf4-reviewer` in a pane that `state/panes.tsv` does not name, `factory note --text "x"` from that pane exits 1, the log does not grow, and the output names `wf4-reviewer` and `state/panes.tsv`.
7. `R1.AC7` IF Herdr does not answer within 10 seconds when a command asks it which agent runs in the pane of the caller, THEN the system SHALL stop waiting and take the actor that `R1.AC2` gives when Herdr cannot be asked.
   - Acceptance check: with a fake Herdr that never answers `agent list`, a note from a pane without a row returns once 10 seconds pass on the test's clock and appends a `note` whose `actor` is `assistant`.

### R2 Who may write which event

**User Story:** As the orchestrator, I want a command to refuse an event that the caller's role does not write, so that a step is closed, a review is given and an approval is recorded only by the one whose act it is.

#### Acceptance Criteria

1. `R2.AC1` IF the actor of a call of `factory item add`, `factory assign`, `factory ask`, `factory drop` or `factory merge request` is not an agent whose role is `orchestrator`, THEN the system SHALL refuse the call.
   - Acceptance check: each of the five commands, run from the pane of a reviewer and by the assistant, exits 1 and the log does not grow; run from the pane of the orchestrator with the same arguments, it appends its event.
2. `R2.AC2` IF the actor of a call of `factory done`, `factory blocked` or `factory paused` is not the holder of its scope, THEN the system SHALL refuse the call.
   - Acceptance check: with item A held by `wf-spec`, `factory done A …` from the pane of `wf-implementer` exits 1 and the log does not grow; from the pane of `wf-spec` it appends `step.done`; with the round step `test` held by `wf-tester`, `factory done --step test` from the pane of `wf-spec` exits 1 and from the pane of `wf-tester` appends `step.done` with no item; with the round step `integration` held by `wf-implementer`, `factory done --step integration` from the pane of `wf-spec` exits 1 with `next: factory show --step integration` and from the pane of `wf-implementer` appends `step.done` with no item; with the round step `verify` held by `wf-implementer`, `factory done --step verify` from the pane of `wf-spec` exits 1 with `next: factory show --step verify` and from the pane of `wf-implementer` appends `step.done` with no item.
3. `R2.AC3` IF the role of the actor of a call of `factory review submit` is not `reviewer`, THEN the system SHALL refuse the call.
   - Acceptance check: a valid round file submitted from the pane of the orchestrator exits 1 and the log does not grow; from the pane of `wf-reviewer`, which holds round 0 of A, it appends `review.round`.
4. `R2.AC4` IF the actor of a call of `factory answer`, `factory decide`, `factory approve` or `factory merge done` is not `assistant`, THEN the system SHALL refuse the call.
   - Acceptance check: each of the four commands run from the pane of the orchestrator and from the pane of a spec agent exits 1 and the log does not grow; run without a pane, with the other conditions met, it appends its event.
5. `R2.AC5` IF the actor of a call of `factory hold` or `factory resume` is neither `assistant` nor an agent whose role is `orchestrator`, THEN the system SHALL refuse the call.
   - Acceptance check: `factory hold --text "limit"` from the pane of a reviewer exits 1 and the log does not grow; from the pane of the orchestrator and without a pane it appends `round.hold`.
6. `R2.AC6` The system SHALL accept `factory note`, `factory signal`, `factory show` and `factory help` from any actor, an actor without a role included.
   - Acceptance check: a note and a signal appended from the pane of each role, from a pane whose agent has no row in `team.tsv`, and without a pane, are each in the log with that actor; `factory show` and `factory help` from the same callers exit 0.
7. `R2.AC7` IF the holder of a scope whose held step is a review step runs `factory done` for that scope, THEN the system SHALL refuse the call with a message that names `factory review submit`.
   - Acceptance check: a reviewer that holds `round0`, `review` or `delta` of A and runs `factory done A --step <step>` exits 1, the log does not grow, and the output contains `factory review submit`; an agent holding the round step `integration` or `verify` (implementer or reviewer) is not refused by this check and appends `step.done` with no item.
8. `R2.AC8` IF the step that a call of `factory done`, `factory blocked` or `factory paused` names is not the step that the caller holds, THEN the system SHALL refuse the call with a message that names the step it holds.
   - Acceptance check: with `wf-spec` holding the step `design` of A, `factory done A --step tasks` exits 1, the log does not grow, and the output names the step `design`.
9. `R2.AC9` IF the actor of a call of `factory finding leave` is neither an agent whose role is `reviewer` nor one whose role is `orchestrator`, THEN the system SHALL refuse the call.
   - Acceptance check: `factory finding leave A 0.2 --reason "…"` from the pane of a spec agent and by the assistant exits 1 and the log does not grow; from the pane of a reviewer and of the orchestrator it appends `finding.left`.
10. `R2.AC10` IF the actor of a call of `factory review submit` is an agent whose role is `reviewer` and its scope has an open step whose holder is not the actor, THEN the system SHALL refuse the call with a message that names that holder; a scope without an open step is left to the check of `event-log` (its R5.AC14).
    - Acceptance check: with round 0 of A held by `wf-reviewer`, a valid round file submitted from the pane of a second reviewer, `wf-reviewer2`, exits 1, the log does not grow, and the output names `wf-reviewer`; with nothing assigned on A, a submit from the pane of `wf-reviewer` exits 1 with the refusal of `event-log` that A has no open review step, and the log does not grow. An actor of another role gets the refusal of `R2.AC3`, which names no holder.
11. `R2.AC11` IF the actor of a call of `factory delivery merged` is not `assistant`, THEN the system SHALL refuse the call.
    - Acceptance check: `factory delivery merged <head>` run from the pane of the orchestrator, a spec agent, an implementer, a reviewer, or a tester exits 1, the log does not grow, and the output ends with `next: factory help <role>`; run from a foreign pane it gets the refusal of `R1.AC6` with `next: factory --help`; run without a pane, with the other conditions met, it appends `delivery.merged`.

### R3 Checks against git and the disk

**User Story:** As the orchestrator, I want a command to refuse an event that names a commit or a worktree that is not there, so that I never route work on a reference that a reader would find wrong later.

#### Acceptance Criteria

1. `R3.AC1` IF a commit given to `factory assign`, `factory done` or `factory paused` is not a commit of the scope in the repository it names, THEN the system SHALL refuse the call.
   - Acceptance check: `factory done A --step design --commit 0123abc` with `0123abc` absent from the repository of A's worktree exits 1 and the log does not grow; with the `HEAD` of A's worktree it appends `step.done`; for the round step `integration` (in `factory assign`, `factory done` and `factory paused`), a commit of an item branch that is not merged into `_integration` is refused, although the repository of `_integration` has it as an object, and the `HEAD` of `_integration` and an earlier commit of its history are accepted; for the round step `verify` (in `factory assign`, `factory done` and `factory paused`), the `HEAD` of `_integration` and a commit on a release branch descending from `_integration` are accepted, while an unmerged item commit and an ancestor strictly before `_integration` are refused.
2. `R3.AC2` IF a commit that a round file names for a repository is not a commit of the scope in that repository, THEN the system SHALL refuse `factory review submit` with a message that names that commit.
   - Acceptance check: a round file whose `commits` name a sha that the worktree's repository does not have exits 1, the log does not grow, and the output names that sha; a round with no item whose `commits` name a commit of an item branch that is not merged into `_integration` exits 1 the same way, and one that names the `HEAD` of `_integration` is appended.
3. `R3.AC3` IF the path of a worktree given to `factory item add` exists and is not the top folder of a git worktree, THEN the system SHALL refuse the call.
   - Acceptance check: `factory item add` naming an existing plain folder `wt/walden-factory/plain` exits 1 and the log does not grow; naming a path that does not exist yet, or a worktree made with `git worktree add`, it appends `item.added`.
4. `R3.AC4` IF a value given as a commit is not 7 to 40 hexadecimal digits, optionally preceded by a repository name and `=`, THEN the system SHALL treat the call as a wrong call and run no git command with that value.
   - Acceptance check: `--commit --output=<test folder>/x` and `--commit HEAD` exit 2, the log does not grow, and no file `<test folder>/x` is created.
5. `R3.AC5` WHEN a command appends an event that names a commit, the system SHALL write the full 40-digit name of that commit in the event.
   - Acceptance check: `factory done A --step design --commit <7-digit sha>` appends an event whose commit is the 40-digit name that `git rev-parse` gives for it.
6. `R3.AC6` IF the last folder of the path of a worktree given to `factory item add` has a name that starts with `_`, THEN the system SHALL refuse the call.
   - Acceptance check: `factory item add` naming `wt/walden-factory/_integration` exits 1 and the log does not grow.
7. `R3.AC7` IF `factory assign` names a step other than `preparation` and the path of a worktree of the scope is not the top folder of a git worktree, or the scope is a round step and the factory folder has no `wt/<repo>/_integration`, THEN the system SHALL refuse the call with a message that names the missing path.
   - Acceptance check: for an item added before its worktree exists, `factory assign C --to wf-spec --step requirements` exits 1 and names the path, and `factory assign C --to wf-orchestrator --step preparation` appends `item.assigned`; once the worktree is made, the first call appends; `factory assign --to wf-reviewer --step integration` without any `_integration` worktree exits 1 and names `wt/<repo>/_integration`.
8. `R3.AC8` IF a commit is given as `<sha>` alone and the scope has more than one worktree, or as `<repo>=<sha>` with a repository that no worktree of the scope has, THEN the system SHALL refuse the call with a message that names the repositories of the scope.
   - Acceptance check: for an item with worktrees in `walden-factory` and `walden`, `--commit 66fed9d` and `--commit other=66fed9d` each exit 1, the log does not grow, and the output names `walden-factory` and `walden`.
9. `R3.AC9` IF the path of a worktree given to `factory item add` as `<repo>=<path>` is not `wt/<repo>/<name>` of the factory folder, with one folder `<name>` below `wt/<repo>`, THEN the system SHALL refuse the call with a message that names `wt/<repo>/<name>`.
   - Acceptance check: `--worktree walden-factory=../walden-factory`, `--worktree walden-factory=/tmp/x`, `--worktree walden-factory=wt/walden/x` and `--worktree walden-factory=wt/walden-factory/a/b` each exit 1, the log does not grow, and the output names `wt/walden-factory/<name>`; `--worktree walden-factory=wt/walden-factory/x` appends `item.added`.
10. `R3.AC10` IF the board path of the item of a call of `factory item add` is, ignoring case, the board path of an item of the log with another id, dropped or not, THEN the system SHALL refuse the call with a message that names that item and its board path.
    - Acceptance check: with item `A` of feature `event-log` in the log, `factory item add A-event --feature log …`, `factory item add a --feature event-log …` and `factory item add a-event --worktree walden-factory=wt/walden-factory/log …` without `--feature` each exit 1, the log does not grow, and the output names `A` and `board/A-event-log.md`; the second call is refused the same way after an `item.dropped` of `A`; `factory item add A-event --feature other …` appends `item.added`; `factory item add A --feature event-log …`, the same id, gets the refusal of `R4.AC1`, from the check of `event-log`.

### R4 The events of the items

**User Story:** As the orchestrator, I want one command per change of an item, so that a handover is one command instead of edits of a table, a log line and a typed prompt.

#### Acceptance Criteria

1. `R4.AC1` WHEN the orchestrator runs `factory item add` with an id that no item has and the fields of an item, the system SHALL append one `item.added` event with those fields.
   - Acceptance check: after the call the last event of the log has type `item.added`, the given id, and each given field; a second call with the same id is refused and the log does not grow.
2. `R4.AC2` WHEN the orchestrator runs `factory assign <item> --to <agent> --step <step>`, the system SHALL append one `item.assigned` event with that agent as `to`, that step, the subject given as `on`, the commits given as `commits`, and the instructions given as `text`.
   - Acceptance check: `factory assign A --to wf-reviewer --step round0 --on design --commit 66fed9d --text "read §3"` appends `item.assigned` with those values in `to`, `step`, `on`, `commits` and `text`, and the state names `wf-reviewer` as the holder of A.
3. `R4.AC3` WHEN `--to` of `factory assign` names a role that exactly one agent of the factory has, the system SHALL assign the item to that agent.
   - Acceptance check: with one agent of role `reviewer` in `team.tsv`, `--to reviewer` appends `item.assigned` with `to` equal to that agent's name.
4. `R4.AC4` IF `--to` of `factory assign` names neither an agent of the factory nor a role that exactly one agent has, THEN the system SHALL refuse the call with a message that lists the agents of the factory with their roles.
   - Acceptance check: with two reviewers, `--to reviewer` exits 1, the log does not grow, and the output names both reviewers; `--to nobody` exits 1 the same way.
5. `R4.AC5` WHEN the holder runs `factory done <item> --step <step>`, the system SHALL append one `step.done` event with that step, the commits given and the summary given as `text`.
   - Acceptance check: the last event has type `step.done`, the item, the step, the 40-digit commits and the summary as `text`.
6. `R4.AC6` WHEN the holder runs `factory blocked <item> --reason <reason>`, the system SHALL append one `step.blocked` event with the step it holds and the reason in `data.reason`.
   - Acceptance check: the last event has type `step.blocked`, the held step and `reason` equal to the given reason, and a longer text given with `--file` as `text`; the same call without `--reason` is a wrong call.
7. `R4.AC7` WHEN the holder runs `factory paused` with a handover, the system SHALL append one `step.paused` event with the step it holds, the commits given or, without `--commit`, the `HEAD` of each worktree of the scope, and the handover as `text`.
   - Acceptance check: with `--commit <wip sha>` the event's `commits` hold that commit; without `--commit` they hold the 40-digit `HEAD` of each worktree, read by the test with `git rev-parse`, for an item and for the round step `test`; the same call without a handover is a wrong call.
8. `R4.AC8` WHEN any actor runs `factory note` with a text, the system SHALL append one `note` event with the item, the section and the text given.
   - Acceptance check: `factory note A --section spec --file note.md` appends `note` with item `A`, section `spec` and the file's content as `text`; without an item the event has no item.
9. `R4.AC9` IF the section of `factory note` is not one of `reproduction`, `spec`, `implementation`, `review`, `handover` and `log`, THEN the system SHALL treat the call as a wrong call and list the sections.
   - Acceptance check: `--section results` exits 2, the log does not grow, and the output names the six sections; a note without `--section` is in the section `log`.
10. `R4.AC10` WHEN any actor runs `factory signal <fact> --source <source>`, the system SHALL append one `signal` event with that fact and that source.
    - Acceptance check: the last event has type `signal`, the fact and the source; the same call without `--source` is a wrong call.
11. `R4.AC11` WHEN the orchestrator runs `factory drop <item>` with `--decision <seq>`, the system SHALL append one `item.dropped` event of that item whose `ref` is that `seq`.
    - Acceptance check: after a `decision` at `seq` 12, `factory drop C --decision 12` appends `item.dropped` of `C` with `ref` 12, and the state gives `C` the phase `dropped`.
12. `R4.AC12` WHEN the orchestrator runs `factory drop <item>` with `--question <n>`, the system SHALL append one `item.dropped` event of that item whose `ref` is the `seq` of the `question.answered` of question `n`.
    - Acceptance check: after question 7 is answered at `seq` 30, `factory drop C --question 7` appends `item.dropped` with `ref` 30.
13. `R4.AC13` IF `factory drop` is given both `--decision` and `--question`, or neither, THEN the system SHALL treat the call as a wrong call.
    - Acceptance check: `factory drop C` and `factory drop C --decision 12 --question 7` exit 2 and the log does not grow.
14. `R4.AC14` IF the `--question` of `factory drop` names a question that has no answer, THEN the system SHALL refuse the call.
    - Acceptance check: `factory drop C --question 8` with question 8 open exits 1 and the log does not grow.
15. `R4.AC15` WHEN `factory assign`, `factory done`, `factory blocked` or `factory paused` is called with no item and a `--step` that names a round step, the system SHALL append its event with no item and that step.
    - Acceptance check: `factory assign --to wf-tester --step test` from the orchestrator appends `item.assigned` with no item and step `test`; then `factory done --step test --text "…"` from `wf-tester` appends `step.done` with no item; `factory assign --to wf-implementer --step integration` from the orchestrator appends `item.assigned` with no item and step `integration`, and `factory done --step integration --commit <head> --text "…"` from `wf-implementer` appends `step.done` with no item, step `integration` and the 40-digit commit; a subsequent `factory assign --to wf-reviewer --step integration` closed with `factory review submit` still appends `review.round` with no item; `factory assign --to wf-implementer --step verify` appends `item.assigned` with no item and step `verify` (including while `integration` is open), `factory blocked --step verify --reason "…"`, `factory paused --step verify --text "…"`, and `factory done --step verify --commit <release head> --text "…"` from `wf-implementer` append `step.blocked`, `step.paused`, and `step.done` with no item and step `verify`; `factory assign A --to wf-tester --step test`, `factory assign A --to wf-implementer --step integration`, and `factory assign A --to wf-implementer --step verify` are refused by the check of `event-log`.
16. `R4.AC16` IF `factory assign`, `factory done`, `factory blocked` or `factory paused` is called with no item and without a `--step` that names a round step, THEN the system SHALL treat the call as a wrong call and name the round steps.
    - Acceptance check: `factory done --step design` and `factory blocked --reason "x"` each exit 2, name `integration`, `test` and `verify`, and the log does not grow.

### R5 Long text

**User Story:** As an agent, I want to pass a review, a handover or a question as a file or on standard input, so that its text reaches the log whole, without shell quoting.

#### Acceptance Criteria

1. `R5.AC1` WHEN a command that takes a text is given `--file <path>`, the system SHALL store in the event the content of that file, byte for byte.
   - Acceptance check: a file with backquotes, `$VAR`, `|`, quotes, Unicode and several paragraphs gives an event whose `text` equals the file's content.
2. `R5.AC2` WHEN a command that takes a text is given `--file -`, the system SHALL store in the event the content of its standard input.
   - Acceptance check: the same content piped to `--file -` gives the same `text` as with the file.
3. `R5.AC3` WHEN an event was appended from a file, the system SHALL keep the event's text unchanged after the file is changed or removed.
   - Acceptance check: after the append the file is removed; the event read from the log still has the full text, and `factory show` prints it.
4. `R5.AC4` IF a command is given both `--text` and `--file`, or `--file` names a path that cannot be read, THEN the system SHALL treat the call as a wrong call.
   - Acceptance check: both cases exit 2, the log does not grow, and the second names the path.
5. `R5.AC5` IF a JSON file given to `factory review submit` or `factory ask` is not valid JSON, has a field that its type does not have, lacks a field that its type requires, or has a field of the wrong kind, THEN the system SHALL refuse the call with a message that names the field, or the line and column where the JSON breaks.
   - Acceptance check: four files, one per case, each exit 1, the log does not grow, and the output names `findings[1].severity`, the unknown field, the missing field, or the line and column; the missing field is checked with a question file without `blocking` and with a round file without `round`, the two fields whose zero value (`false`, `0`) the types accept.

### R6 Review rounds

**User Story:** As a reviewer, I want to submit a round as one file and get its finding ids, its counts and its closing line from the binary, so that the counts of a round never disagree with its findings.

The ids of the findings and the counts of a round are given by `event-log` (R6.AC1, R6.AC2 there); this feature prints them.

#### Acceptance Criteria

1. `R6.AC1` WHEN a reviewer submits a round, the system SHALL print the id that each finding of the round got, with its severity and its title.
   - Acceptance check: a round 0 of A with three findings, submitted after a round 0 of A that had two, prints `0.3`, `0.4` and `0.5` with their severities and titles.
2. `R6.AC2` IF a round file gives a finding an `id`, or gives `counts`, THEN the system SHALL refuse the round with a message that names that field.
   - Acceptance check: a round file whose first finding has `"id": "0.1"` exits 1, names `findings[0].id`, and the log does not grow; one with `counts` exits 1 and names `counts`.
3. `R6.AC3` IF a finding of a submitted round has no owner, or an owner that is neither an agent of the factory, `assistant` nor `operator`, THEN the system SHALL refuse the round with a message that names the finding.
   - Acceptance check: a round whose second finding has an empty owner exits 1, the log does not grow, and the output names `findings[1].owner`.
4. `R6.AC4` IF a submitted round closes a finding that its scope does not have, or one that is already closed, THEN the system SHALL refuse the round with a message that names that finding.
   - Acceptance check: `"closes": ["0.9"]` on an item without `0.9` exits 1 and names `0.9`; closing `0.1` twice in two rounds refuses the second; a round with no item whose `closes` names `1.9`, with the integration review having only `1.1`, exits 1 and names `1.9`.
5. `R6.AC5` WHEN a reviewer submits a round, the system SHALL print its closing line: `DONE <scope> <label> @ <commits>: <n> blocker, <n> major, <n> minor`, where `<scope>` is the item, or `integration` for a round with no item; `<label>` is `round 0` whenever `round` is 0, `delta` when `delta` is true, `round` is not 0 and the round has no finding, and `review` otherwise, a delta with findings included; `<commits>` is one `<repo>=<7-digit sha>` for each repository of the round's `commits`, in the order of the repository names, separated by a space; and the `delta` line ends with `: clean` in place of the counts. This is the closing line that `board-views` writes for the round (its R5.AC4).
   - Acceptance check: a round 0 of A at `walden-factory` commit `66fed9d…` with one major prints `DONE A round 0 @ walden-factory=66fed9d: 0 blocker, 1 major, 0 minor`, and so does the same round with `delta` true; a round 1 over `walden` and `walden-factory` prints `DONE A review @ walden=<sha> walden-factory=<sha>: …`; a round 1 with `delta` true and no finding prints `DONE A delta @ walden-factory=<sha>: clean`; a round 1 with `delta` true and one minor prints `DONE A review @ walden-factory=<sha>: 0 blocker, 0 major, 1 minor`; a round 1 with no item prints `DONE integration review @ …: …`.
6. `R6.AC6` WHEN a reviewer or the orchestrator runs `factory finding leave [<item>] <finding> --reason <reason>`, the system SHALL append one `finding.left` event with that item, or none, that finding, that reason, and the question number given with `--question`.
   - Acceptance check: `factory finding leave A 0.2 --reason "accepted risk" --question 6` appends `finding.left` of item `A` with `finding` `0.2`, the reason and `question` 6, and the state shows `0.2` as left; `factory finding leave 1.1 --reason "…"` appends `finding.left` with no item, for a finding of the review of the integration.

### R7 Questions, answers and decisions

**User Story:** As the orchestrator, I want to ask a question with one command that numbers it and, for an approval, writes the command to run, so that no question number is chosen by hand and no approval command is typed by hand.

The number of a question is given by `event-log` (R6.AC3 there); this feature prints it.

#### Acceptance Criteria

1. `R7.AC1` WHEN the orchestrator asks a question, the system SHALL print the number that the question got.
   - Acceptance check: a question asked after questions 1 to 4 prints `question 5`.
2. `R7.AC2` WHEN the orchestrator runs `factory ask --approval <item> <phase>`, the system SHALL append a `question.asked` for the assistant whose text contains the command `factory approve <item> <phase>`.
   - Acceptance check: `factory ask --approval A design` appends a question for the assistant whose text contains `factory approve A design`.
3. `R7.AC3` IF `factory ask --approval` names an item that has no Walden feature, THEN the system SHALL refuse the call.
   - Acceptance check: `factory ask --approval E design` for a maintenance item exits 1 and the log does not grow.
4. `R7.AC4` WHEN the assistant runs `factory answer <n>` with an answer, the system SHALL append one `question.answered` event with the number `n` and the answer.
   - Acceptance check: the last event has type `question.answered`, `number` `n` and the answer, and the state shows question `n` as answered.
5. `R7.AC5` IF `factory answer <n>` names a question that the log does not have, or one that is already answered, THEN the system SHALL refuse the call.
   - Acceptance check: `factory answer 99` with no question 99, and a second answer to the same question, each exit 1 and the log does not grow.
6. `R7.AC6` WHEN the assistant runs `factory decide` with a text, the system SHALL append one `decision` event whose `decision` is that text, with the item when one is given.
   - Acceptance check: `factory decide --item C --text "C waits for 0.5.0"` appends `decision` with item `C`, that text and `by` `assistant`; without `--item` the event has no item.
7. `R7.AC7` IF a question file given to `factory ask` gives `number`, THEN the system SHALL refuse the call with a message that names `number`.
   - Acceptance check: a file with `"number": 3` exits 1, names `number`, and the log does not grow.

### R8 Approval of a phase

**User Story:** As the operator, I want `factory approve` to keep every check of `bin/approve.sh` and read the reviewer's round 0 from the log, so that a phase is approved only after a clean critical reading of the very text that is approved.

#### Acceptance Criteria

1. `R8.AC1` IF a worktree of the item that `factory approve <item> <phase>` would approve in has a name that starts with `_`, THEN the system SHALL refuse the call.
   - Acceptance check: a log whose `item.added` names `wt/walden-factory/_integration` (written by the test through `event-log`) is refused for each of the three phases, Walden is not called, and the log does not grow.
2. `R8.AC2` WHEN `factory approve <item> requirements` is called and the item has no round 0 of the requirements, the system SHALL approve the requirements without asking for one.
   - Acceptance check: on an item whose log has no `review.round`, `factory approve A requirements` calls Walden's approval of the requirements and appends `approval` with no `ref`.
3. `R8.AC3` IF the item has no round 0 of the phase when `factory approve` is called for a design or a task plan, THEN the system SHALL refuse the call with a message that says that the reviewer has not read that phase.
   - Acceptance check: `factory approve A design` with no round 0 of the design exits 1, Walden is not called, the log does not grow, and the output says that A has no round 0 of the design.
4. `R8.AC4` IF the round 0 of the phase found a blocker or a major, THEN the system SHALL refuse `factory approve` for that phase.
   - Acceptance check: after a round 0 of the design with one major, `factory approve A design` exits 1 and Walden is not called; after a later round 0 of the design with none, the same call approves; the same two cases hold for a round 0 of the requirements and `factory approve A requirements`.
5. `R8.AC5` IF the phase has a round 0 and a specification document of the phase is not committed in a worktree of the item, or its body differs from its body at the `HEAD` of that worktree, THEN the system SHALL refuse `factory approve`.
   - Acceptance check: after a clean round 0 of the design, with a sentence of `design.md` changed and not committed, the call exits 1, names `design.md`, and Walden is not called; with only the front matter of `design.md` changed and not committed, as Walden's approval leaves it, the call is not refused.
6. `R8.AC6` IF the body of a specification document of the phase differs from its body at the commit that the round 0 of the phase names for that repository, THEN the system SHALL refuse `factory approve` with a message that names the document.
   - Acceptance check: a sentence of `requirements.md` changed and committed after the round 0 of the design makes `factory approve A design` exit 1 and name `requirements.md`; a change of the front matter alone does not.
7. `R8.AC7` WHEN every check of `factory approve` passes in every worktree of the item, the system SHALL run Walden's approval of the phase of the item's feature in each of those worktrees where Walden's status does not already report the document of the phase as approved and fresh.
   - Acceptance check: the fake Walden records one approval of `<feature>`, `<phase>` per worktree of the item, run in that worktree; a worktree whose `walden status` reports `design.md` with `status` `approved` and `fresh` true gets no approval call, counts as approved, and is given in the `walden` field of the `approval` with the `approved_at` and `approved_fingerprint` that the status reported and the words `walden status`.
8. `R8.AC8` WHEN Walden approves the phase in every worktree of the item, the system SHALL append one `approval` event with the feature, the phase, the commit of each worktree as `commits`, as `walden` a text that gives for each worktree either the summary that Walden printed for its approval or, for a worktree that `R8.AC7` counted as approved, the `approved_at` and `approved_fingerprint` that `walden status` reported with the words `walden status`, and as `ref` the `seq` of the round 0 it rests on, when there is one.
   - Acceptance check: the last event has type `approval` with those fields and `ref` equal to the `seq` of the round 0 of the design; for requirements approved without a round 0 it has no `ref`.
9. `R8.AC9` IF Walden refuses the approval in a worktree of the item, THEN the system SHALL refuse the call, append no `approval`, name each worktree in which Walden did approve, and say to run the same command again once the refusal is fixed.
   - Acceptance check: with a fake Walden that refuses a second approval of the same phase, a first run that fails in the second of two worktrees gives exit 1, no `approval` event, and output that names the first worktree and `factory approve A design`; a second run, once the second worktree is fixed, calls Walden only in the second worktree and appends one `approval`.
10. `R8.AC10` WHEN `factory approve <item> <phase>` appends `approval` and an open question asks for that approval, the system SHALL answer that question in the same call.
    - Acceptance check: after `factory ask --approval A design` and `factory approve A design`, the state shows the question as answered and the log has its `question.answered`.
11. `R8.AC11` WHEN the system approves a phase, the system SHALL leave the `HEAD` of every worktree of the item where it was.
    - Acceptance check: the `HEAD` of each worktree is the same before and after a successful `factory approve`.
12. `R8.AC12` IF the round 0 of the phase names no commit for the repository of a worktree of the item, or names one that this repository does not have, THEN the system SHALL refuse `factory approve` with a message that names the repository.
    - Acceptance check: for an item with worktrees in `walden-factory` and `walden`, a round 0 whose `commits` name only `walden-factory` makes the call exit 1 and name `walden`; Walden is not called.
13. `R8.AC13` WHEN `factory approve <item> <phase>` is called and the log already has an `approval` of that item and phase whose `commits` are the `HEAD` of each worktree of the item, the system SHALL append no new `approval`, call no Walden, and answer the open question that asks for that approval.
    - Acceptance check: with an `approval` of A's design in the log and the question of `factory ask --approval A design` still open, `factory approve A design` appends only `question.answered`, and the fake Walden records no call.
14. `R8.AC14` IF `walden status <feature> --json` is missing, exits with a status other than 0, does not answer within 30 seconds, or lists no document of the phase, in a worktree of the item, THEN the system SHALL exit with status 2, say that it could not check, name that worktree, call no Walden approval, and append nothing.
    - Acceptance check: with a fake Walden whose status fails in the second of two worktrees, one whose status never answers (the limit measured on the test's clock), and one whose status lists no `design.md`, `factory approve A design` exits 2 in each case, names the worktree, the fake records no approval, and the log does not grow.
15. `R8.AC15` IF the real path of a worktree of the item is not `wt/<repo>/<name>` of the real path of the factory folder, with `<repo>` the repository of that worktree, THEN the system SHALL refuse `factory approve` with a message that names the worktree and `wt/<repo>/<name>`.
    - Acceptance check: a log whose `item.added` names `../outside/repo` (written by the test through `event-log`), a git repository there, and a clean round 0 of the design: `factory approve A design` exits 1, names the path, Walden is not called, and the log does not grow; a factory folder reached through a symbolic link, with the worktree under its `wt/walden-factory/`, is not refused.

### R9 Merges

**User Story:** As the assistant, I want the merge request of an item to carry the result of `git merge-tree` that the binary ran itself, so that I merge against the head the request was checked on, and the merge says whether it gave the predicted tree.

#### Acceptance Criteria

1. `R9.AC1` WHEN the orchestrator runs `factory merge request <item>` and `git merge-tree --write-tree` of the integration head and the `HEAD` of each worktree of the item finds no conflict, the system SHALL append one `merge.requested` event for each worktree, with its repository, its branch, its commit, the integration head of its repository as `against`, and the predicted tree.
   - Acceptance check: in a fixture with an `_integration` worktree and an item branch that merges cleanly, the call appends one `merge.requested` whose `tree` equals the tree that `git merge-tree --write-tree` prints for the same two commits, run by the test; for an item with two worktrees it appends two, one per repository.
2. `R9.AC2` IF `git merge-tree --write-tree` finds a conflict for a worktree of the item, THEN the system SHALL refuse `factory merge request` with a message that names the conflicting files and says to merge the integration head into the item's branch.
   - Acceptance check: a fixture where both branches change the same line of `CHANGELOG.md` exits 1, the log does not grow, also for the worktree without a conflict, and the output names `CHANGELOG.md`.
3. `R9.AC3` IF the factory folder has no integration worktree for a repository of the item, THEN the system SHALL refuse `factory merge request` with a message that names the missing `wt/<repo>/_integration`.
   - Acceptance check: without `wt/<repo>/_integration`, the call exits 1, the log does not grow, and the output names that path.
4. `R9.AC4` WHEN the assistant runs `factory merge done <item>` for a repository of the item, the system SHALL append one `merge.done` event with that repository, the merge of the item's last `merge.requested` of that repository as the merge commit, its tree, and whether that tree equals the tree that the request predicted.
   - Acceptance check: merging the requested commit into an `_integration` that has not moved since the request records `as_predicted` `true`; merging it after another branch was merged into `_integration` following the request records `false`; merging it, then merging another branch, then running `factory merge done` records the merge of the item, not the integration head, with `as_predicted` `true`.
5. `R9.AC5` IF the item has no `merge.requested` for the repository, or its last `merge.requested` of the repository has no merge, or a `merge.done` of that repository already follows that request, THEN the system SHALL refuse `factory merge done`.
   - Acceptance check: `factory merge done B` with no request, with only a plain commit added to `_integration` after the request, and a second time after a first `factory merge done B` appended its `merge.done`, each exit 1 and the log does not grow.
6. `R9.AC6` IF the item has worktrees in more than one repository and `factory merge done` is not given `--repo`, THEN the system SHALL treat the call as a wrong call and name the repositories of the item.
   - Acceptance check: for an item with worktrees in `walden-factory` and `walden`, `factory merge done A` exits 2 and names both; with `--repo walden` it appends `merge.done` of `walden`.
7. `R9.AC7` WHEN `factory merge request <item>` is run and the last `merge.requested` of that item for a repository has the same commit and the same integration head, and no `item.assigned` of that item follows it, or that request is followed by a `merge.done` of that repository and by no `item.assigned` of that item, the system SHALL append no new `merge.requested` for that repository.
   - Acceptance check: for an item with two worktrees whose log has the request of `walden` only, the call appends one `merge.requested`, for `walden-factory`; run again, it appends none and exits 0; after an `item.assigned` of a delta to the item and its `review.round`, with no new commit, the call appends one `merge.requested` per repository again, and `factory merge done` is then accepted by the checks of `event-log`; after a request at commit X and then one at commit Y against the same integration head, with the item's branch moved back to X, the call appends a `merge.requested` at X; for an item B with one worktree, after `factory merge done B` has recorded the merge, `factory merge request B` appends nothing, exits 0, and B keeps the phase `integrated`.

### R10 Prompts and notifications through Herdr

**User Story:** As an agent, I want to be prompted when an event hands me work or answers me, so that nobody types a prompt by hand after writing the event.

#### Acceptance Criteria

1. `R10.AC1` WHEN `factory assign` appends `item.assigned` to an agent other than its actor, the system SHALL prompt the agent that the event names, with a text that names the scope, the step, and the command `factory show <item>`, or `factory show --step <round step>` for a round step.
   - Acceptance check: the fake Herdr records one `agent prompt` to that agent whose text contains the item, the step and `factory show <item>`; for the round step `test`, a text that contains `test` and `factory show --step test`; for the round step `verify`, a text that contains `verify` and `factory show --step verify`.
2. `R10.AC2` WHEN `factory answer` appends `question.answered`, the system SHALL prompt the agent that asked the question, with a text that names the question's number.
   - Acceptance check: the fake Herdr records one prompt to the actor of the `question.asked`, whose text contains the number.
3. `R10.AC3` WHEN `factory approve` appends `approval`, the system SHALL prompt the orchestrator of the factory, with a text that names the item and the phase.
   - Acceptance check: the fake Herdr records one prompt to the agent of role `orchestrator`, whose text contains the item and the phase.
4. `R10.AC4` WHEN `factory ask` appends a question for the operator that blocks, the system SHALL show a Herdr notification whose title names the question's number.
   - Acceptance check: the fake Herdr records one `notification show` whose title contains the number; a question that does not block, or one for the assistant, gives none.
5. `R10.AC5` WHEN a command prompts or notifies through Herdr, the system SHALL do it after the lock of the log is released.
   - Acceptance check: the fake Herdr, when it is called, takes a non-blocking `flock` on `state/events.lock` and gets it, and finds the event of the call in the log.
6. `R10.AC6` The system SHALL send no prompt and no notification for an event other than those of `R10.AC1` to `R10.AC4`.
   - Acceptance check: after one call of each other command that appends, the fake Herdr has recorded no prompt and no notification.
7. `R10.AC7` IF Herdr is not installed, fails, or does not answer within 10 seconds, THEN the system SHALL keep the event, print a warning that names the agent and the text it could not send, and exit 0.
   - Acceptance check: with a fake Herdr that fails, and with one that never answers, `factory assign` exits 0, the event is in the log, and the output names the agent; the call returns once the limit passes, measured on the test's clock.
8. `R10.AC8` IF the agent that an `item.assigned` names is the actor of the call, THEN the system SHALL send no prompt for it.
   - Acceptance check: `factory assign C --to wf-orchestrator --step preparation` from the pane of `wf-orchestrator` appends `item.assigned`, and the fake Herdr records no prompt.

### R11 Reading and help

**User Story:** As an agent, I want to read an item and the commands of my role from the binary, so that I know what to run without reading the whole board or the role file again.

#### Acceptance Criteria

1. `R11.AC1` WHEN any actor runs `factory show <item>`, the system SHALL print the text of the board of that item.
   - Acceptance check: on a fixture log with four events of A that carry a text and one of B, appended through the commands with the views of `board-views`, the output equals the lines of `board/A-<feature>.md` after its first line, contains each of A's four texts, and does not contain B's text; with `board/A-<feature>.md` then removed, the output is the same.
2. `R11.AC2` WHEN any actor runs `factory show` or `factory help`, the system SHALL leave the log and the cursors as they were.
   - Acceptance check: the bytes of `board/events.jsonl` and of `state/cursors/` are the same before and after each call.
3. `R11.AC3` IF `factory show` names an item that the log does not have, THEN the system SHALL refuse the call with a message that lists the items of the log.
   - Acceptance check: `factory show Z` exits 1 and the output names each item id of the fixture.
4. `R11.AC4` WHEN any actor runs `factory help <role>` for one of `orchestrator`, `spec`, `implementer`, `reviewer`, `tester` and `assistant`, the system SHALL print each command that this role may run, with one example of a call.
   - Acceptance check: `factory help reviewer` lists `factory review submit` and `factory paused <item>` without `--commit`, each with an example, and does not list `factory assign`; `factory help tester` lists `factory done`, `factory blocked` and `factory paused` with `--step test` and no item.
5. `R11.AC5` The system SHALL list under `factory help <role>` no command that `R2` refuses to every actor of that role.
   - Acceptance check: for every role and every command it lists, some actor of that role, in some state of the log, is not refused by `R2`: `factory help assistant` lists neither `factory done` nor `factory assign`, and `factory help spec` does not list `factory approve`.
6. `R11.AC6` IF `factory help` is given a role that is not one of the six, THEN the system SHALL treat the call as a wrong call and list the six roles.
   - Acceptance check: `factory help operator` exits 2 and the output names the six roles.
7. `R11.AC7` WHEN any actor runs `factory show --step <round step>`, the system SHALL print the text of the board of that round step.
   - Acceptance check: on a fixture log with `item.assigned` of `test` to `wf-tester` with instructions as `text`, a note on A, and a `step.paused` of `test`, appended through the commands with the views of `board-views`, the output of `factory show --step test` equals the lines of `board/step@test.md`, the board of the round step `test` that `board-views` writes (its R4.AC3), after its first line, contains `wf-tester`, the instructions and the handover, and does not contain the note on A; the same holds for `factory show --step verify` against `board/step@verify.md`.
8. `R11.AC8` IF `factory show` is given both an item and `--step`, or a `--step` that is not a round step, THEN the system SHALL treat the call as a wrong call and name the round steps.
   - Acceptance check: `factory show A --step test` and `factory show --step design` each exit 2 and name `integration`, `test` and `verify`; `factory show --help` names `integration`, `test` and `verify` in its usage.

### R12 Refusals and wrong calls

**User Story:** As an agent, I want every refusal to say what to run instead, so that a refused write costs one more command and not a search of the role file.

#### Acceptance Criteria

1. `R12.AC1` IF an event built by a command fails a check of `event-log`, THEN the system SHALL refuse the call and print the reason that the check gives.
   - Acceptance check: `factory note Z --text "x"` for an item Z that the log does not have exits 1, the log does not grow, and the output names `Z`.
2. `R12.AC2` WHEN the system refuses a call, the system SHALL print a line that names the `factory` command that the test table gives for that refusal.
   - Acceptance check: the test table holds, for each refusal case of `R1` to `R14`, the command expected (for example `factory review submit` for `R2.AC7`, `factory show A` for `R2.AC8`, `factory help reviewer` for `R2.AC1` from a reviewer), each one that `R2` admits for the caller's role; the output of each case contains its command.
3. `R12.AC3` WHEN a command of this feature is given `--help`, the system SHALL print its usage and exit 0 without appending.
   - Acceptance check: each of the twenty-one commands of the table of the Introduction with `--help` exits 0, prints a line that starts with `usage: factory`, and the log does not grow.
4. `R12.AC4` IF a command of this feature is given an option it does not know, lacks a required argument, or gets an extra one, THEN the system SHALL treat the call as a wrong call and print its usage.
   - Acceptance check: `factory done A --stepp design`, `factory done` and `factory signal a b --source c` each exit 2, print the usage, and the log does not grow.
5. `R12.AC5` IF an append of a call fails after an earlier append of the same call succeeded, THEN the system SHALL exit 1 with a message that names the events already written and says to run the same command again.
   - Acceptance check: with an append that the test makes fail at the second event, `factory merge request` for an item with two worktrees exits 1, the log ends with one `merge.requested`, and the output names its `seq` and the command; the command run again appends the second one (`R9.AC7`).
6. `R12.AC6` IF an append of a call returns a view error, THEN the system SHALL go on with the call as if the append had succeeded, print a warning that gives the `seq` of the event and the view error, which says that the event is in the log and must not be written again, and exit 0 when nothing else fails.
   - Acceptance check: with views that the test makes fail and name `board/A-event-log.md`, `factory note A --text "x"` exits 0, the log ends with the note, and standard error names its `seq`, `board/A-event-log.md` and "not be written again"; `factory assign A --to wf-reviewer --step round0 --on design` in the same case exits 0 and the fake Herdr records its prompt; `factory approve A design` in the same case appends both the `approval` and the `question.answered`.

### R13 Holding the round

**User Story:** As the assistant, I want to record a hold of the round and its resumption with one command each, so that a pause at a usage limit is in the log with its time and its reason.

#### Acceptance Criteria

1. `R13.AC1` WHEN the assistant or the orchestrator runs `factory hold` with a reason, the system SHALL append one `round.hold` event whose `text` is the reason.
   - Acceptance check: `factory hold --text "weekly limit"` appends `round.hold` with that text, and the state shows the round as held; `factory hold` without a text is a wrong call and the log does not grow.
2. `R13.AC2` WHEN the assistant or the orchestrator runs `factory resume`, the system SHALL append one `round.resume` event with the text given, if any.
   - Acceptance check: after a hold, `factory resume` appends `round.resume`, and the state shows the round as open; a second `factory resume` is refused by the check of `event-log` and the log does not grow.

### R14 Recording the delivery

**User Story:** As the assistant, I want a command that records the operator's merge of the delivery in the event log, so that integrated items become delivered and `factory close` can clean up the worktrees of the round.

#### Acceptance Criteria

1. `R14.AC1` WHEN the assistant runs `factory delivery merged <head>` with at least one item in phase `integrated` and a commit that resolves in an existing git worktree of those integrated items' repositories, the system SHALL append one `delivery.merged` event with no item, the full 40-digit lowercase commit hash as `head`, any non-empty `--outcome` as `outcome`, any non-empty `--link` as `link`, and any text from `--text` or `--file` as `text`.
   - Acceptance check: with item `A` in `integrated` and item `B` in `review`, `factory delivery merged <7-digit sha> --outcome "merged" --link "https://example.test/pr/7" --text "PR #7"` without a pane appends one `delivery.merged` event whose `item` is `null`, `data.head` equals the 40-digit hash from `git rev-parse`, `data.outcome` is `"merged"`, `data.link` is `"https://example.test/pr/7"`, and `text` is `"PR #7"`; without `--outcome`, `--link`, or `--text`/`--file`, `outcome` and `link` are absent from `data` and `text` is `""`; in the folded state `A` has phase `delivered` and `B` keeps phase `review`; `--file <path>` and `--file -` store the file or standard input bytes verbatim (`R5.AC1` to `R5.AC3`).
2. `R14.AC2` WHEN `factory delivery merged` appends a `delivery.merged` event, the system SHALL print on standard output the ids of the items whose phase moved from `integrated` to `delivered`, in item order.
   - Acceptance check: with items `A` and `C` in `integrated` and `B` in `review`, `factory delivery merged <head>` prints `delivered: A, C` on standard output and does not name `B`.
3. `R14.AC3` IF the `<head>` given to `factory delivery merged` is not 7 to 40 hexadecimal digits, THEN the system SHALL treat the call as a wrong call and run no git command with that value.
   - Acceptance check: `factory delivery merged HEAD`, `factory delivery merged 012345`, `factory delivery merged -- --output=<test folder>/x`, `factory delivery merged` with no argument, and `factory delivery merged <sha> extra` each exit 2 with `usage: factory delivery merged` on standard error, the log does not grow, and no file `<test folder>/x` is created.
4. `R14.AC4` IF no item in the log has phase `integrated` when `factory delivery merged` is called, THEN the system SHALL refuse the call and leave the log unchanged.
   - Acceptance check: in a log with no items, with items only in `review` or `ready`, and a second time after a first `factory delivery merged` has moved every `integrated` item to `delivered`, `factory delivery merged <head>` exits 1 with standard error naming `integrated` and `next: factory help assistant`, and the log does not grow.
5. `R14.AC5` IF `<head>` does not resolve to a commit in any existing git worktree of the integrated items' repositories, THEN the system SHALL refuse `factory delivery merged` with a message that names `<head>` and the repositories checked.
   - Acceptance check: with item `A` in `integrated`, `factory delivery merged 0123abc` (absent from `A`'s repository) exits 1, names `0123abc` and the repository, ends with `next: factory help assistant`, and the log does not grow; with `A` integrated in `walden` and `B` integrated in `walden-factory`, a commit present only in `walden-factory` is accepted and resolved to its 40-digit hash, while an absent hash is refused naming `walden` and `walden-factory`; when no git worktree exists on disk for any integrated item's repository, the call exits 1 naming the repositories and the log does not grow.
6. `R14.AC6` WHEN `factory delivery --help` or `factory delivery merged --help` is called, the system SHALL print its usage on standard output and exit 0 without modifying the log.
   - Acceptance check: `factory delivery --help` prints `usage: factory delivery <command> [options]` and lists `delivery merged`; `factory delivery merged --help` prints `usage: factory delivery merged`; both exit 0 with empty standard error and the log unchanged.
7. `R14.AC7` The system SHALL list `factory delivery merged` with a working example under `factory help assistant` and omit it from `factory help` for the other five roles.
   - Acceptance check: `factory help assistant` lists `factory delivery merged` with an example whose `--help` exits 0; `factory help` for `orchestrator`, `spec`, `implementer`, `reviewer`, and `tester` omits `delivery merged`.

## Non-Functional Requirements

- `NFR1` **No external dependency.** The commands use the Go standard library only, and reach Herdr, Walden and git through their command lines. Bridges: `R8.AC7`, `R9.AC1`, `R10.AC1`.
- `NFR2` **Tests that control time and the outside.** Every criterion is proven by tests that call the commands in the test's process, with a fake Herdr and a fake Walden, git repositories made by the test, and a clock that the test passes in: no test sleeps for whole seconds. The fake Walden behaves as Walden v0.16.1 does: its approval rewrites the front matter of the document (`status`, `approved_at`, `last_modified`, `approved_fingerprint`) and commits nothing, its status reports what the front matter says, and it refuses a second approval of an approved phase. Bridges: `R10.AC7`, `R8.AC5`, `R8.AC7`, `R8.AC9`, `R8.AC14`, `R1.AC6`, `R1.AC7`.
- `NFR3` **Text is carried, never run.** No text, file content, fact or argument given to a command is run by a shell, or passed to git, Herdr or Walden where it could be read as an option. Bridges: `R3.AC4`, `R5.AC1`, `R14.AC3`.
- `NFR4` **A write is whole, or can be finished.** A refused call or a wrong call appends no event, and a successful call appends the events that its criterion names and no other, apart from the events that `event-log` adds by itself. `event-log` appends one event at a time, so a call that writes two or more appends them in a fixed order: `factory approve` the `approval`, then the `question.answered`; `factory merge request` one `merge.requested` per repository, in the order of the repository names. When an append fails after another, or Walden approves in some worktrees of an item and not in others, the call says so, and the same call run again does only what is missing. A view error is not a failed append: the event is written, and the call says so and exits 0, so that nobody writes it twice. Bridges: every criterion whose check says "the log does not grow", `R8.AC7`, `R8.AC9`, `R8.AC10`, `R8.AC13`, `R9.AC1`, `R9.AC2`, `R9.AC7`, `R12.AC5`, `R12.AC6`.
- `NFR5` **The guard is against mistakes, not against forgery.** An agent that sets `HERDR_PANE_ID` to another pane writes in that pane's name, as with `bin/approve.sh` today. The assistant runs in a Herdr pane that has no name and no row of `state/panes.tsv` (seen on 2026-12-07), so a pane without a row is the assistant's unless Herdr names an agent in it; when Herdr cannot be asked, such a pane is the assistant's. Bridges: `R1.AC1`, `R1.AC2`, `R1.AC6`.

## Constraints And Dependencies

- `C1` **On `event-log`.** The log file, the append and its lock, the event types and their fields, the steps, the round steps and the review steps, the scopes, the phases the steps give, the ids of findings, the counts of a round, the numbers of questions, the state function, the checks of an event, the factory folder, and the rule for `--help`, usage and exit codes come from `event-log`. This feature does not define them again; its design follows the design of `event-log` as approved.
- `C2` **One package per outside program.** Herdr is reached through the binary's one Herdr package, and Walden through one Walden package, each with a fake for the tests.
- `C3` **Contracts that stay.** `state/panes.tsv` (name, pane, tab, separated by TABs), `team.tsv` (name, role, kind, skills, arguments; `#off ` and `#` lines are not rows), the Herdr commands `herdr agent list`, `herdr agent prompt <target> <text>` and `herdr notification show <title> --body <text>`, `walden review approve <feature> --phase <phase>`, and `walden status <feature> --json` with its `status` and `fresh` per document are read and called as they are. Walden refuses a second approval of a phase that is approved (checked with v0.16.1 on 2026-12-07).
- `C4` **`bin/approve.sh` stays** in this release, unchanged. `factory approve` keeps its checks: the worktree is `wt/<repo>/<name>` of the factory, compared on real paths (`R8.AC15`), the `_` worktree, the round 0 without a blocker or a major, the round 0 that names a commit of each repository, the committed text, the same body as round 0 read, and nothing committed. It adds one: the requirements, when they have a round 0, are held to it as a design is.
- `C5` **Go rules of the repository.** `gofmt -l` prints nothing, and `go vet ./...` and `go test ./...` pass; the binary is never committed.
- `C6` **On `board-views`.** The views that every append writes, the board path of an item and the rule that two board paths equal ignoring case are one path, for which its views write neither board (its R1.AC5), the text of a board (its R9), the closing line of a round (its R5.AC4) and the view error (its R1.AC6) come from `board-views`. The commands pass its views to each append, print its text in `factory show`, and report its view error as `R12.AC6` says. The closing line that `factory review submit` prints (`R6.AC5`) equals the one of its R5.AC4.

## Out Of Scope

- The log itself: its file, its lock, its types and fields, the ids, counts and numbers it sets, `factory log verify` and the state function (`event-log`).
- The views: `board/STATUS.md`, the item boards and the Signals of `RETRO.md`, what they write and the text of a board that `factory show` prints (`board-views`).
- `factory wait`, `factory inbox`, the cursors, and not prompting an agent whose `factory wait` runs (`factory-wait`).
- Commands for the events `round.closed`, the other delivery events (`delivery.preflight`, `delivery.pushed`, `delivery.opened`, `delivery.ci`), `agent.started`, `agent.stopped`, `lock.run`, `lock.incident` and `finding.closed` alone (a round closes findings with `closes`).
- Routing the next step by the binary, typed tools through MCP, and `status`, `metrics`, `preflight` and `close` in Go.
- Building and installing the binary, and the text of the plan and of the roles other than listing `verify` alongside `integration` and `test` in `assets/factory/roles/orchestrator.md`.
- Guarding against an agent that forges its pane (`NFR5`).
