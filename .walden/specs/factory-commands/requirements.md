---
walden_schema_version: v1alpha1
status: in-review
approved_at: 
last_modified: 2026-12-07T19:12:05Z
approved_fingerprint: 
---

# Requirements Document

<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-07 -->

## Introduction

Today an agent of the factory changes the state of a round by typing Markdown: a row of the Items table, a log line with a time it typed, a closing line such as `DONE A round 0 @ walden-factory=66fed9d: 0 blocker, 0 major, 4 minor`, a question with a number it chose. Seven programs read those lines with three different rules, and nothing checks a line when it is written: a time without a date, a reviewer that signs with another's name, counts that disagree with the findings, a commit that does not exist. A handover of one step takes the orchestrator about fourteen edits and prompts.

The feature `event-log` gives the round a log of typed events, `board/events.jsonl`, and one function from the events to the state. This feature gives the agents the commands that write that log. Each command resolves who calls it, checks that the caller may write the event, checks the event against git and the disk, appends it through `event-log`, and prompts through Herdr the agent that the event is addressed to. A refusal appends nothing and names the command to run instead.

| Command | Who may run it | Event |
| --- | --- | --- |
| `factory item add` | the orchestrator | `item.added` |
| `factory assign` | the orchestrator | `item.assigned`, and a prompt to the agent it names |
| `factory done`, `factory blocked`, `factory paused` | the holder of the item | `step.done`, `step.blocked`, `step.paused` |
| `factory note`, `factory signal` | anyone | `note`, `signal` |
| `factory review submit` | a reviewer | `review.round` |
| `factory ask` | the orchestrator | `question.asked`, and a notification when it blocks the operator |
| `factory answer` | the assistant | `question.answered`, and a prompt to the agent that asked |
| `factory approve` | the assistant or a spec agent | `approval`, and a prompt to the orchestrator |
| `factory merge request`, `factory merge done` | the orchestrator; the assistant | `merge.requested`, `merge.done` |
| `factory show`, `factory help` | anyone | none: they read |

In this document:

- *the factory folder*, *the log*, *an event* and its fields (`seq`, `at`, `actor`, `type`, `item`, `ref`, `data`, `text`), *an append*, *the state* and *the checks of an event* have the meanings that the requirements of `event-log` give them. In short: the state is what the one function of `event-log` returns for the events of the log, and the checks of an event are those of its type and those against the state, which `event-log` runs at the append;
- *the holder* of an item and *the step it holds* are those that the state gives for the item;
- *a refusal* is an exit with status 1 that appends nothing to the log; *a wrong call* is an exit with status 2 that appends nothing to the log, as the rule of `event-log` for usage and exit codes says;
- *the caller* is the process that runs a command; *the pane of the caller* is the value of `HERDR_PANE_ID` in its environment;
- *an agent of the factory* is a name in the first column of a row of `team.tsv` of the factory folder, where a line that starts with `#` is not a row; *its role* is the second column of that row;
- *the actor* of a call is the agent whose row of `state/panes.tsv` names the pane of the caller in its second column, or `assistant` when the caller has no pane or no row names it;
- *the role of the actor* is the role of that agent in `team.tsv`, `assistant` for the actor `assistant`, and none for an agent that has no row in `team.tsv`;
- *a worktree of the item* is a worktree that the `item.added` event of the item names; *a commit of the item* is a commit that the git repository of one of the worktrees of the item has;
- *a review step* is a step that the types of `event-log` mark as one that a reviewer closes with a round (today round 0, a review and a delta);
- *a prompt to an agent* is a call of `herdr agent prompt <agent> <text>`, made through the one package of the binary that calls Herdr;
- *the specification documents of a phase* are, under `.walden/specs/<feature>/` of a worktree, `requirements.md` for the requirements, `requirements.md` and `design.md` for a design, and those two with `tasks.md` for a task plan; *the body* of a document is its text below its front matter;
- *the round 0 of a phase* of an item is the last `review.round` event of that item whose round is 0 and whose `data` says that it read that phase;
- *the integration head* of a repository is the `HEAD` of `wt/<repo>/_integration` of the factory folder.

## Requirements

### R1 The actor of a call

**User Story:** As the operator, I want every event to carry who wrote it, taken from the machine and not typed, so that no line of a board is signed with a name that did not write it by mistake.

#### Acceptance Criteria

1. `R1.AC1` WHEN a command appends an event and the pane of the caller is named by a row of `state/panes.tsv`, the system SHALL write as the `actor` of the event the agent of that row.
   - Acceptance check: a call with `HERDR_PANE_ID` set to the pane of `wf-spec` in `state/panes.tsv` appends an event whose `actor` is `wf-spec`, whatever name the call's arguments contain.
2. `R1.AC2` WHEN a command appends an event and the caller has no pane, or no row of `state/panes.tsv` names its pane, the system SHALL write `assistant` as the `actor` of the event.
   - Acceptance check: a call without `HERDR_PANE_ID`, and a call whose pane is absent from `state/panes.tsv` or whose `state/panes.tsv` does not exist, each append an event whose `actor` is `assistant`.
3. `R1.AC3` WHEN the assistant runs `factory answer` or `factory approve` with `--by operator`, the system SHALL append an event whose `actor` is `assistant` and whose `data` names `operator` as the one who decided.
   - Acceptance check: the appended event has `actor` `assistant` and the decider `operator`; the same call without `--by` has no decider other than `assistant`.
4. `R1.AC4` IF a caller whose actor is not `assistant` passes `--by`, THEN the system SHALL refuse the call.
   - Acceptance check: `factory answer 3 --text "yes" --by operator` from the pane of an agent exits 1 and the log does not grow.
5. `R1.AC5` IF `--by` is given another value than `operator`, THEN the system SHALL treat the call as a wrong call.
   - Acceptance check: `factory answer 3 --text "yes" --by orchestrator` from the assistant exits 2 and the log does not grow.

### R2 Who may write which event

<!-- assumed: a spec agent may approve as well as the assistant, because PLAN.md's "Delegated approval" can name the spec agent (rounds wf-otel-r1 to wf-r5); design §9 names only the assistant -->

**User Story:** As the orchestrator, I want a command to refuse an event that the caller's role does not write, so that a step is closed, a review is given and an approval is recorded only by the one whose act it is.

#### Acceptance Criteria

1. `R2.AC1` IF the actor of a call of `factory item add`, `factory assign`, `factory ask` or `factory merge request` is not an agent whose role is `orchestrator`, THEN the system SHALL refuse the call.
   - Acceptance check: each of the four commands, run from the pane of a reviewer and by the assistant, exits 1 and the log does not grow; run from the pane of the orchestrator with the same arguments, it appends its event.
2. `R2.AC2` IF the actor of a call of `factory done`, `factory blocked` or `factory paused` is not the holder of the item, THEN the system SHALL refuse the call.
   - Acceptance check: with item A held by `wf-spec`, `factory done A …` from the pane of `wf-implementer` exits 1 and the log does not grow; from the pane of `wf-spec` it appends `step.done`.
3. `R2.AC3` IF the role of the actor of a call of `factory review submit` is not `reviewer`, THEN the system SHALL refuse the call.
   - Acceptance check: a valid round file submitted from the pane of the orchestrator exits 1 and the log does not grow; from the pane of a reviewer it appends `review.round`.
4. `R2.AC4` IF the actor of a call of `factory answer` or `factory merge done` is not `assistant`, THEN the system SHALL refuse the call.
   - Acceptance check: each command run from the pane of the orchestrator exits 1 and the log does not grow; run without a pane it appends its event.
5. `R2.AC5` IF the role of the actor of a call of `factory approve` is neither `assistant` nor `spec`, THEN the system SHALL refuse the call.
   - Acceptance check: `factory approve A requirements` from the pane of a reviewer, of an implementer and of the orchestrator exits 1 and the log does not grow; from the pane of a spec agent and without a pane, with the other conditions met, it appends `approval`.
6. `R2.AC6` The system SHALL accept `factory note`, `factory signal`, `factory show` and `factory help` from any actor, an actor without a role included.
   - Acceptance check: a note and a signal appended from the pane of each role, from a pane whose agent has no row in `team.tsv`, and without a pane, are each in the log with that actor; `factory show` and `factory help` from the same callers exit 0.
7. `R2.AC7` IF the holder of an item whose held step is a review step runs `factory done` for that item, THEN the system SHALL refuse the call with a message that names `factory review submit`.
   - Acceptance check: a reviewer that holds round 0 of A and runs `factory done A --step round0` exits 1, the log does not grow, and the output contains `factory review submit`.
8. `R2.AC8` IF the step that a call of `factory done`, `factory blocked` or `factory paused` names is not the step that the caller holds, THEN the system SHALL refuse the call.
   - Acceptance check: with `wf-spec` holding the step `design` of A, `factory done A --step tasks` exits 1, the log does not grow, and the output names the step `design`.

### R3 Checks against git and the disk

**User Story:** As the orchestrator, I want a command to refuse an event that names a commit or a worktree that is not there, so that I never route work on a reference that a reader would find wrong later.

#### Acceptance Criteria

1. `R3.AC1` IF a commit given to `factory assign`, `factory done` or `factory paused` is not a commit of the item, THEN the system SHALL refuse the call.
   - Acceptance check: `factory done A --step design --commit 0123abc` with `0123abc` absent from the repositories of A's worktrees exits 1 and the log does not grow; with the `HEAD` of A's worktree it appends `step.done`.
2. `R3.AC2` IF a commit given to `factory review submit` is not a commit of the repository that the round names for it, in a worktree of the item, THEN the system SHALL refuse the call.
   - Acceptance check: a round file whose commits name a sha that the worktree's repository does not have exits 1, the log does not grow, and the output names that sha.
3. `R3.AC3` IF a worktree that `factory item add` is given is not the top folder of a git worktree, THEN the system SHALL refuse the call.
   - Acceptance check: `factory item add` naming `wt/walden-factory/missing` exits 1 and the log does not grow; naming a worktree made with `git worktree add` it appends `item.added`.
4. `R3.AC4` IF a value given as a commit is not 7 to 40 hexadecimal digits, THEN the system SHALL treat the call as a wrong call and run no git command with that value.
   - Acceptance check: `--commit --output=/tmp/x` and `--commit HEAD` exit 2, the log does not grow, and no file `/tmp/x` is created.
5. `R3.AC5` WHEN a command appends an event that names a commit, the system SHALL write the full 40-digit name of that commit in the event.
   - Acceptance check: `factory done A --step design --commit <7-digit sha>` appends an event whose commit is the 40-digit name that `git rev-parse` gives for it.

### R4 The events of the items

**User Story:** As the orchestrator, I want one command per change of an item, so that a handover is one command instead of edits of a table, a log line and a typed prompt.

#### Acceptance Criteria

1. `R4.AC1` WHEN the orchestrator runs `factory item add` with an id that no item has and the fields of an item, the system SHALL append one `item.added` event with those fields.
   - Acceptance check: after the call the last event of the log has type `item.added`, the given id, and each given field; a second call with the same id is refused and the log does not grow.
2. `R4.AC2` WHEN the orchestrator runs `factory assign <item> --to <agent> --step <step>`, the system SHALL append one `item.assigned` event with that agent, that step, and the commits, the subject and the instructions given.
   - Acceptance check: after the call the last event has type `item.assigned` with the item, `to`, the step and each given field, and the state names that agent as the holder of the item.
3. `R4.AC3` WHEN `--to` of `factory assign` names a role that exactly one agent of the factory has, the system SHALL assign the item to that agent.
   - Acceptance check: with one agent of role `reviewer` in `team.tsv`, `--to reviewer` appends `item.assigned` with `to` equal to that agent's name.
4. `R4.AC4` IF `--to` of `factory assign` names neither an agent of the factory nor a role that exactly one agent has, THEN the system SHALL refuse the call with a message that lists the agents of the factory with their roles.
   - Acceptance check: with two reviewers, `--to reviewer` exits 1, the log does not grow, and the output names both reviewers; `--to nobody` exits 1 the same way.
5. `R4.AC5` WHEN the holder runs `factory done <item> --step <step>`, the system SHALL append one `step.done` event with that step, the commits given and the summary given.
   - Acceptance check: the last event has type `step.done`, the item, the step, the 40-digit commits and the summary as `text`.
6. `R4.AC6` WHEN the holder runs `factory blocked <item>` with a reason, the system SHALL append one `step.blocked` event whose `text` is the reason.
   - Acceptance check: the last event has type `step.blocked`, the item and the reason as `text`; the same call without a reason is a wrong call.
7. `R4.AC7` WHEN the holder runs `factory paused <item> --commit <sha>` with a handover, the system SHALL append one `step.paused` event with that commit and whose `text` is the handover.
   - Acceptance check: the last event has type `step.paused`, the 40-digit commit and the handover as `text`; the same call without `--commit` or without a handover is a wrong call.
8. `R4.AC8` WHEN any actor runs `factory note` with a text, the system SHALL append one `note` event with the item, the section and the text given.
   - Acceptance check: `factory note A --section spec --file note.md` appends `note` with item `A`, section `spec` and the file's content as `text`; without an item the event has no item.
9. `R4.AC9` IF the section of `factory note` is not one of `reproduction`, `spec`, `implementation`, `review`, `handover` and `log`, THEN the system SHALL treat the call as a wrong call and list the sections.
   - Acceptance check: `--section results` exits 2, the log does not grow, and the output names the six sections; a note without `--section` is in the section `log`.
10. `R4.AC10` WHEN any actor runs `factory signal <fact> --source <source>`, the system SHALL append one `signal` event with that fact and that source.
    - Acceptance check: the last event has type `signal`, the fact and the source; the same call without `--source` is a wrong call.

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
   - Acceptance check: four files, one per case, each exit 1, the log does not grow, and the output names `findings[1].severity`, the unknown field, the missing field, or the line and column.

### R6 Review rounds

**User Story:** As a reviewer, I want to submit a round as one file and get its finding ids, its counts and its closing line from the binary, so that the counts of a round never disagree with its findings.

#### Acceptance Criteria

1. `R6.AC1` WHEN a reviewer submits a round, the system SHALL give each new finding of the round the id `<round>.<n>`, where `n` counts on from the highest `n` that the item already has in that round.
   - Acceptance check: a first round 0 of A with three findings gives `0.1`, `0.2`, `0.3`; a second round 0 of A with two findings gives `0.4`, `0.5`; a round 1 of A with one finding gives `1.1`.
2. `R6.AC2` WHEN a reviewer submits a round, the system SHALL write in the event the count of its findings by severity, as blocker, major, minor and nit.
   - Acceptance check: a round with one major, two minor and one nit gives counts `0`, `1`, `2`, `1`, whatever counts the file states.
3. `R6.AC3` IF a finding of a submitted round has no owner, or an owner that is neither an agent of the factory, `assistant` nor `operator`, THEN the system SHALL refuse the round with a message that names the finding.
   - Acceptance check: a round whose second finding has an empty owner exits 1, the log does not grow, and the output names `findings[1].owner`.
4. `R6.AC4` IF a submitted round closes a finding that the item does not have, or one that is already closed, THEN the system SHALL refuse the round with a message that names that finding.
   - Acceptance check: `"closes": ["0.9"]` on an item without `0.9` exits 1 and names `0.9`; closing `0.1` twice in two rounds refuses the second.
5. `R6.AC5` WHEN a reviewer submits a round, the system SHALL print the closing line of the round in the shape `DONE <item> <round label> @ <repo>=<sha>: <n> blocker, <n> major, <n> minor`.
   - Acceptance check: a round 0 of A at `walden-factory` commit `66fed9d…` with one major prints `DONE A round 0 @ walden-factory=66fed9d: 0 blocker, 1 major, 0 minor`.

### R7 Questions and answers

**User Story:** As the orchestrator, I want to ask a question with one command that numbers it and, for an approval, writes the command to run, so that no question number is chosen by hand and no approval command is typed by hand.

#### Acceptance Criteria

1. `R7.AC1` WHEN the orchestrator runs `factory ask --file <question.json>`, the system SHALL append one `question.asked` event whose number is one more than the highest number of a question of the log, or 1 for the first.
   - Acceptance check: two questions asked one after the other get the numbers `n` and `n+1`, whatever number the files state.
2. `R7.AC2` WHEN the orchestrator runs `factory ask --approval <item> <phase>`, the system SHALL append a `question.asked` for the assistant whose text contains the command `factory approve <item> <phase>`.
   - Acceptance check: `factory ask --approval A design` appends a question for the assistant whose text contains `factory approve A design`.
3. `R7.AC3` IF `factory ask --approval` names an item that has no Walden feature, THEN the system SHALL refuse the call.
   - Acceptance check: `factory ask --approval E design` for a maintenance item exits 1 and the log does not grow.
4. `R7.AC4` WHEN the assistant runs `factory answer <n>` with an answer, the system SHALL append one `question.answered` event that refers to question `n` and carries the answer.
   - Acceptance check: the last event has type `question.answered`, its `ref` is the `seq` of question `n`, and the state shows question `n` as answered.
5. `R7.AC5` IF `factory answer <n>` names a question that the log does not have, or one that is already answered, THEN the system SHALL refuse the call.
   - Acceptance check: `factory answer 99` with no question 99, and a second answer to the same question, each exit 1 and the log does not grow.

### R8 Approval of a phase

**User Story:** As the operator, I want `factory approve` to keep every check of `bin/approve.sh` and read the reviewer's round 0 from the log, so that a design or a task plan is approved only after a clean critical reading of the very text that is approved.

#### Acceptance Criteria

1. `R8.AC1` IF a worktree of the item that `factory approve <item> <phase>` would approve in has a name that starts with `_`, THEN the system SHALL refuse the call.
   - Acceptance check: an item whose worktree is `wt/walden-factory/_integration` is refused for each of the three phases, Walden is not called, and the log does not grow.
2. `R8.AC2` WHEN `factory approve <item> requirements` passes the checks of the caller and of the worktrees, the system SHALL approve the requirements without asking for a round 0.
   - Acceptance check: on an item whose log has no `review.round`, `factory approve A requirements` calls Walden's approval of the requirements and appends `approval`.
3. `R8.AC3` IF the item has no round 0 of the phase when `factory approve` is called for a design or a task plan, THEN the system SHALL refuse the call with a message that says that the reviewer has not read that phase.
   - Acceptance check: `factory approve A design` with no round 0 of the design exits 1, Walden is not called, the log does not grow, and the output says that A has no round 0 of the design.
4. `R8.AC4` IF the round 0 of the phase found a blocker or a major, THEN the system SHALL refuse `factory approve` for that phase.
   - Acceptance check: after a round 0 of the design with one major, `factory approve A design` exits 1 and Walden is not called; after a later round 0 of the design with none, the same call approves.
5. `R8.AC5` IF a specification document of the phase is not committed in a worktree of the item, or its body differs from the body at the `HEAD` of that worktree, THEN the system SHALL refuse `factory approve` for a design or a task plan.
   - Acceptance check: with `design.md` changed and not committed, the call exits 1, names `design.md`, and Walden is not called.
6. `R8.AC6` IF the body of a specification document of the phase differs from its body at the commit that the round 0 of the phase read in that repository, THEN the system SHALL refuse `factory approve` with a message that names the document.
   - Acceptance check: a sentence of `requirements.md` changed and committed after the round 0 of the design makes `factory approve A design` exit 1 and name `requirements.md`; a change of the front matter alone does not.
7. `R8.AC7` WHEN every check of `factory approve` passes in every worktree of the item, the system SHALL run Walden's approval of the phase of the item's feature in each of those worktrees.
   - Acceptance check: the fake Walden records one approval of `<feature>`, `<phase>` per worktree of the item, run in that worktree.
8. `R8.AC8` WHEN Walden approves the phase in every worktree of the item, the system SHALL append one `approval` event with the feature, the phase, the commit of each worktree, the `seq` of the round 0 it rests on, and Walden's result.
   - Acceptance check: the last event has type `approval` with those fields; for the requirements it names no round 0.
9. `R8.AC9` IF Walden refuses the approval in a worktree of the item, THEN the system SHALL refuse the call, append no `approval`, and name each worktree in which Walden did approve.
   - Acceptance check: a fake Walden that fails in the second of two worktrees gives exit 1, no `approval` event, and output that names the first worktree as approved by Walden.
10. `R8.AC10` WHEN `factory approve <item> <phase>` appends `approval` and an open question asks for that approval, the system SHALL answer that question in the same call.
    - Acceptance check: after `factory ask --approval A design` and `factory approve A design`, the state shows the question as answered and the log has its `question.answered`.
11. `R8.AC11` WHEN the system approves a phase, the system SHALL leave the `HEAD` of every worktree of the item where it was.
    - Acceptance check: the `HEAD` of each worktree is the same before and after a successful `factory approve`.

### R9 Merges

**User Story:** As the assistant, I want the merge request of an item to carry the result of `git merge-tree` that the binary ran itself, so that I merge against the head the request was checked on, and the merge says whether it gave the predicted tree.

#### Acceptance Criteria

1. `R9.AC1` WHEN the orchestrator runs `factory merge request <item>` and `git merge-tree --write-tree` of the integration head and the `HEAD` of each worktree of the item finds no conflict, the system SHALL append one `merge.requested` event with, for each worktree, its branch, its commit, the integration head it was tried against and the predicted tree.
   - Acceptance check: in a fixture with an `_integration` worktree and an item branch that merges cleanly, the event's tree equals the tree that `git merge-tree --write-tree` prints for the same two commits, run by the test.
2. `R9.AC2` IF `git merge-tree --write-tree` finds a conflict for a worktree of the item, THEN the system SHALL refuse `factory merge request` with a message that names the conflicting files and says to merge the integration head into the item's branch.
   - Acceptance check: a fixture where both branches change the same line of `CHANGELOG.md` exits 1, the log does not grow, and the output names `CHANGELOG.md`.
3. `R9.AC3` IF the factory folder has no integration worktree for a repository of the item, THEN the system SHALL refuse `factory merge request` with a message that names the missing `wt/<repo>/_integration`.
   - Acceptance check: without `wt/<repo>/_integration`, the call exits 1, the log does not grow, and the output names that path.
4. `R9.AC4` WHEN the assistant runs `factory merge done <item>`, the system SHALL append one `merge.done` event with the merge commit, its tree, and whether that tree equals the tree predicted by the item's last `merge.requested`.
   - Acceptance check: a merge whose tree equals the prediction records `true`; a merge of a branch that moved after the request records `false`.
5. `R9.AC5` IF the item has no `merge.requested`, or the merge commit is not a merge whose parents include the commit that the request named, THEN the system SHALL refuse `factory merge done`.
   - Acceptance check: `factory merge done B` with no request, and with the integration head a plain commit, each exit 1 and the log does not grow.

### R10 Prompts and notifications through Herdr

**User Story:** As an agent, I want to be prompted when an event hands me work or answers me, so that nobody types a prompt by hand after writing the event.

#### Acceptance Criteria

1. `R10.AC1` WHEN `factory assign` appends `item.assigned`, the system SHALL prompt the agent that the event names, with a text that names the item, the step and the command `factory show <item>`.
   - Acceptance check: the fake Herdr records one `agent prompt` to that agent whose text contains the item, the step and `factory show <item>`.
2. `R10.AC2` WHEN `factory answer` appends `question.answered`, the system SHALL prompt the agent that asked the question, with a text that names the question's number.
   - Acceptance check: the fake Herdr records one prompt to the actor of the `question.asked`, whose text contains the number.
3. `R10.AC3` WHEN `factory approve` appends `approval`, the system SHALL prompt the orchestrator of the factory, with a text that names the item and the phase.
   - Acceptance check: the fake Herdr records one prompt to the agent of role `orchestrator`, whose text contains the item and the phase.
4. `R10.AC4` WHEN `factory ask` appends a question for the operator that blocks, the system SHALL show a Herdr notification whose title names the question's number.
   - Acceptance check: the fake Herdr records one `notification show` whose title contains the number; a question that does not block, or one for the assistant, gives none.
5. `R10.AC5` WHEN a command prompts or notifies through Herdr, the system SHALL do it after its event is in the log.
   - Acceptance check: the fake Herdr reads the log when it is called, and finds the event of the call in it.
6. `R10.AC6` The system SHALL send no prompt and no notification for an event other than those of `R10.AC1` to `R10.AC4`.
   - Acceptance check: after one call of each other command that appends, the fake Herdr has recorded no call.
7. `R10.AC7` IF Herdr is not installed, fails, or does not answer within 10 seconds, THEN the system SHALL keep the event, print a warning that names the agent and the text it could not send, and exit 0.
   - Acceptance check: with a fake Herdr that fails, and with one that never answers, `factory assign` exits 0, the event is in the log, and the output names the agent; the call returns once the limit passes, measured on the test's clock.

### R11 Reading and help

**User Story:** As an agent, I want to read an item and the commands of my role from the binary, so that I know what to run without reading the whole board or the role file again.

#### Acceptance Criteria

1. `R11.AC1` WHEN any actor runs `factory show <item>`, the system SHALL print the item's id, its phase, its holder and the step it holds, and the `text` of every event of the item in the order of `seq`.
   - Acceptance check: on a fixture log with four events of A, one of B, the output contains A's head and A's four texts in order, and not B's text.
2. `R11.AC2` WHEN any actor runs `factory show` or `factory help`, the system SHALL leave the log and the cursors as they were.
   - Acceptance check: the bytes of `board/events.jsonl` and of `state/cursors/` are the same before and after each call.
3. `R11.AC3` IF `factory show` names an item that the log does not have, THEN the system SHALL refuse the call with a message that lists the items of the log.
   - Acceptance check: `factory show Z` exits 1 and the output names each item id of the fixture.
4. `R11.AC4` WHEN any actor runs `factory help <role>` for one of `orchestrator`, `spec`, `implementer`, `reviewer`, `tester` and `assistant`, the system SHALL print each command that this role may run, with one example of a call.
   - Acceptance check: `factory help reviewer` lists `factory review submit` with an example and does not list `factory assign`.
5. `R11.AC5` The system SHALL list under `factory help <role>` no command that `R2` refuses to every actor of that role.
   - Acceptance check: for every role and every command it lists, some actor of that role, in some state of the log, is not refused by `R2`: `factory help assistant` lists neither `factory done` nor `factory assign`.
6. `R11.AC6` IF `factory help` is given a role that is not one of the six, THEN the system SHALL treat the call as a wrong call and list the six roles.
   - Acceptance check: `factory help operator` exits 2 and the output names the six roles.

### R12 Refusals and wrong calls

**User Story:** As an agent, I want every refusal to say what to run instead, so that a refused write costs one more command and not a search of the role file.

#### Acceptance Criteria

1. `R12.AC1` IF an event built by a command fails a check of `event-log`, THEN the system SHALL refuse the call and print the reason that the check gives.
   - Acceptance check: `factory note Z --text "x"` for an item Z that the log does not have exits 1, the log does not grow, and the output names `Z`.
2. `R12.AC2` WHEN the system refuses a call, the system SHALL print at least one line that names a `factory` command that the caller may run.
   - Acceptance check: for each refusal case of `R1` to `R11` in the test table, the output contains a line that starts with `factory ` followed by a command of this feature that `R2` admits for the caller's role.
3. `R12.AC3` WHEN a command of this feature is given `--help`, the system SHALL print its usage and exit 0 without appending.
   - Acceptance check: each of the fifteen commands with `--help` exits 0, prints a line that starts with `usage: factory`, and the log does not grow.
4. `R12.AC4` IF a command of this feature is given an option it does not know, lacks a required argument, or gets an extra one, THEN the system SHALL treat the call as a wrong call and print its usage.
   - Acceptance check: `factory done A --stepp design`, `factory done` and `factory signal a b --source c` each exit 2, print the usage, and the log does not grow.

## Non-Functional Requirements

- `NFR1` **No external dependency.** The commands use the Go standard library only, and reach Herdr, Walden and git through their command lines. Bridges: `R8.AC7`, `R9.AC1`, `R10.AC1`.
- `NFR2` **Tests that control time and the outside.** Every criterion is proven by tests that call the commands in the test's process, with a fake Herdr and a fake Walden, git repositories made by the test, and a clock that the test passes in: no test sleeps for whole seconds. Bridges: `R10.AC7`, `R8.AC7`, `R8.AC9`.
- `NFR3` **Text is carried, never run.** No text, file content, fact or argument given to a command is run by a shell, or passed to git, Herdr or Walden where it could be read as an option. Bridges: `R3.AC4`, `R5.AC1`.
- `NFR4` **A write is whole or absent.** A refused call or a wrong call appends no event, and a successful call appends exactly one event of its type, plus the `question.answered` of `R8.AC10` and the events that `event-log` adds by itself. Bridges: every criterion whose check says "the log does not grow".
- `NFR5` **The guard is against mistakes, not against forgery.** An agent that sets `HERDR_PANE_ID` to another pane writes in that pane's name, as with `bin/approve.sh` today. Bridges: `R1.AC1`, `R1.AC2`.

## Constraints And Dependencies

- `C1` **On `event-log`.** The log file, the append and its lock, the event types and their fields, the steps and the phases they give, the state function, the checks of an event, the factory folder, and the rule for `--help`, usage and exit codes come from `event-log`. This feature does not define them again; when its design is written, it follows the design of `event-log` as approved.
- `C2` **One package per outside program.** Herdr is reached through the binary's one Herdr package, and Walden through one Walden package, each with a fake for the tests.
- `C3` **Contracts that stay.** `state/panes.tsv` (name, pane, tab, separated by TABs), `team.tsv` (name, role, kind, skills, arguments; `#off ` and `#` lines are not rows), the Herdr commands `herdr agent prompt <target> <text>` and `herdr notification show <title> --body <text>`, and `walden review approve <feature> --phase <phase>` are read and called as they are.
- `C4` **`bin/approve.sh` stays** in this release, unchanged. `factory approve` keeps its checks: the `_` worktree, the round 0 without a blocker or a major, the committed text, the same body as round 0 read, requirements approved without a round 0, and nothing committed.
- `C5` **Go rules of the repository.** `gofmt -l` prints nothing, and `go vet ./...` and `go test ./...` pass; the binary is never committed.

## Out Of Scope

- The log itself: its file, its lock, its types and fields, `factory log verify` and the state function (`event-log`).
- The views: `board/STATUS.md`, the item boards and the Signals of `RETRO.md`, and making `factory show` print the same text as the item's board (`board-views`).
- `factory wait`, `factory inbox`, the cursors, and not prompting an agent whose `factory wait` runs (`factory-wait`).
- Commands for the events `item.dropped`, `finding.left`, `decision`, `round.hold`, `round.resume`, `round.closed`, the delivery events, `agent.started`, `agent.stopped`, `lock.run` and `lock.incident`.
- Routing the next step by the binary, typed tools through MCP, and `status`, `metrics`, `preflight` and `close` in Go.
- Building and installing the binary, and the text of the roles and of the plan on the commands.
- Guarding against an agent that forges its pane (`NFR5`).
