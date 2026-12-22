---
walden_schema_version: v1alpha1
status: in-review
approved_at: 
last_modified: 2026-12-22T20:33:25Z
approved_fingerprint: 
---

# Requirements Document

## Introduction

<!-- assumed: phase approvals are given by the operator's assistant after an independent round 0 of each phase, requirements included (decision of the operator, 2026-12-22) -->

A review loop is useful while each round finds something new. It is not when the same defect comes back, because then the corrections share an assumption that nobody has tested. This feature makes a defect that comes back visible at once, asks somebody other than the author of the corrections why it does, and keeps a loop from ending because people are tired of it.

What the base has today:

- The orchestrator role has a rule, "Third round". After two rounds in a row on the same proof or behaviour it asks for the sentence that the fixes assumed, and for a check that tells whether it is false. The rule speaks of "a third fix", although its condition is already met before the second one. It lets the spec agent answer, who may be the author of the fixes.
- `factory status` counts. After three failing rounds in a row it adds a line for the item (`factory-status#R6.AC3`). It does not look at what the rounds found.
- The reviewer role has one form for a finding that was not corrected: a title that starts with `still open: 1.1`. It has none for a defect that comes back later, or for one that a correction made. No program reads the form.

What was run on the base, in a scratch round with the fake Core:

| Case | What the base does |
| --- | --- |
| Two rounds in a row with the same major, the second as `still open: 1.1` | no line about the item |
| A major that comes back after a round with no finding | no line |
| Three rounds in a row with a minor on the same table | no line |
| `factory merge request` for an item with three failing rounds and the major still open | accepted, and the line about the three rounds disappears, because the item is now `ready` |
| A finding titled `still open: 9.9`, for an item with no such finding | accepted |

What one real round showed, over seven reviewed items:

- Eight finding titles in four items name an earlier finding, in five different wordings. One of the eight is a minor. Two of the defects came back after a round with no blocker and no major, one of them in the next phase, and neither got a line.
- In a fifth item a major was what remained of an earlier one. Only the text of the round says so, and the title of the finding does not.
- In one item the author of the corrections was asked twice for the assumption behind them. The same behaviour came back after each answer.
- Reviewers gave the assumption with the finding in other loops. Some ended at the next round and some did not. In one, two new majors followed from corrections that the reviewer had proposed.

These are a few cases of one round, and no rate.

In this document:

- a *repeat* is a finding that its reviewer relates to an earlier finding of the same item, of any phase, severity or state, in one of three ways. *Still open*: the correction left the defect, or a part of it. *Returned*: the defect was corrected and is there again. *Made by its correction*: correcting the earlier finding put the new defect in;
- the *chain* of a repeat is that finding, the one it names, the one which that names, and so on;
- a *diagnosis* says which assumption the failed correction rests on, or all of them when several failed in the chain. It gives a check that would come out differently if the assumption were false, and the result of that check. When there is no such assumption, because one place was just missed, it says so and names the place;
- a diagnosis is *due* for a repeat that is still open or returned, and for one made by its correction when the finding it names is a repeat too. One correction with a side effect is ordinary work. A second in the same chain is not.

Whether two findings are about the same behaviour, sentence or proof is the judgment of the reviewer. The same file, or the same kind of mistake in two unrelated places, is not enough.

<!-- assumed: the relation is written at the start of the title of the finding, as `still open: 1.1` is today, with a fixed form for each of the other two. No new event field, step or board section for this iteration (source: the form exists and is in use, `slim-review#C2`). This is a choice and not a rule against a field later. -->
<!-- assumed: no count of rounds decides anything here. What decides is a stated repeat, a failed diagnosis, or nobody left to give one (source: assignment of the item, "no arbitrary threshold") -->
<!-- assumed: severity does not matter for a diagnosis, because the present rule says so and a minor hid a proof that passed by chance (source: orchestrator role; references/lessons.md, section 3) -->
<!-- assumed: that the reviewer who finds a repeat may diagnose it, unless its own proposal is what failed, is the writer's own choice: this reviewer wrote no correction, and most loops then need no additional step -->
<!-- assumed: R1.AC3, R2.AC3 and R4.AC2 are the writer's own additions, made after the runs in the table above -->

### Impact On Existing Contracts

The contracts were looked up by what changes: the lines of `status`, the refusals of `review submit`, who takes a diagnostic, and the way an item ends.

| Operation | Existing contract | Proposed effect |
| --- | --- | --- |
| Qualify | `slim-review#R3.AC1` | A diagnostic is still for a free reviewer, or else a free implementer. For a loop, `R3.AC3` leaves out the agents whose own corrections, proposals or diagnoses failed. |
| Preserve | `slim-review#R1.AC3`, `slim-review#R1.AC5`, `slim-review#R3.AC2`, `slim-review#R3.AC3`, `slim-review#C1` | An open major is counted again and rules out readiness. A diagnostic waits for an eligible agent, is recorded at its revision and closes only its own step. |
| Preserve | `slim-review#C2` | Both CLIs, the length limits of the roles, and the formats of the board and the commands stay. |
| Preserve | `factory-status#R6.AC3` | The line after three failing rounds stays, with its words and its count. The new line stands next to it. |
| Preserve | `factory-status#R3.AC1`, `slim-board#C3` | Format 1 and its keys stay, and so do the other attention lines. |
| Preserve | `factory-metrics-and-lifecycle#R8.AC1`, `factory-metrics-and-lifecycle#R8.AC3` | A new attention line is exported like any other, only when telemetry is on, and its text only in full capture. |
| Add | `factory-commands#R6` | One more refusal of `review submit`, in `R1.AC3`. |
| Preserve | `factory-commands#R12.AC2`, `factory-commands#R6.AC4`, `event-log#R4`, `event-log#R5.AC7`, `event-log#R6.AC1` | A refusal names the command to run next. Fields, ids and the checks of `closes` stay. A log that exists reads as before. |
| Preserve | `factory-commands#R2.AC9`, `factory-commands#R6.AC6`, `factory-commands#R9` | `finding leave` and `merge request` accept what they accept today. `R4` is a rule for the roles. |
| Preserve | `factory-setup#R2`, `factory-setup#R3`, `factory-setup#R6` | New rounds get the changed templates. An existing round keeps its files. |

## Requirements

### R1 Say when a defect comes back

**User Story:** As the orchestrator, I want each finding to say whether it is new, so that I can tell a loop from progress without reading every round again.

#### Acceptance Criteria

1. `R1.AC1` WHEN a finding is a repeat, the system SHALL direct the reviewer to name in it the earlier finding and which of the three relations holds.
   - Acceptance check: the role shows one fixed form for each relation. With them a reader of the board sorts three synthetic findings: a total that is still wrong after its fix, a wrong date that was closed two rounds ago in another phase, and a crash that the fix of the total brought in. A minor is named in the same way as a major. A new defect in the same file names nothing.
2. `R1.AC2` WHEN a reviewer submits a round that follows a correction, the system SHALL direct the reviewer to say in its text which findings are repeats, or that none is.
   - Acceptance check: after three failing rounds with unrelated defects the text says "no repeat". It answers the line of `factory-status#R6.AC3`, and the orchestrator hands out an ordinary correction.
3. `R1.AC3` IF a finding in one of the three forms names an id that is not an earlier finding of the same item, THEN `factory review submit` SHALL refuse the round with a message that names that id.
   - Acceptance check: `still open: 9.9` is refused, and so is the id of a finding of the same round. The log does not change, the message also names the command that shows the item, and the round is accepted once the id is right. A finding that is closed or left can be named. A title that only mentions `9.9` further on is accepted, as today, and so is any title in a round of the integration.

### R2 Show the loop

**User Story:** As the assistant or the operator, I want `factory status` to name an item whose defect came back, so that nobody has to notice it by memory.

#### Acceptance Criteria

1. `R2.AC1` WHILE an item that is neither delivered nor dropped has an open repeat for which a diagnosis is due, `factory status` SHALL show one attention line that names the item, each such repeat and the finding it names.
   - Acceptance check: the line is there at the second round for a defect that is still open, for one that returns after a clean round, and for a minor. It is in the text and in the `attention` list of the JSON. It goes when the finding is closed or left, and not when a fix or a diagnosis is handed out. It holds ids and no title, so a title of 60,000 bytes does not make it longer.
2. `R2.AC2` WHILE an item has no such repeat, `factory status` SHALL show no line of this kind for it.
   - Acceptance check: no line for a first failing round, for two failing rounds with different defects, for one defect that a correction brought in, and for an item whose repeats are all closed.
3. `R2.AC3` WHILE an item with such a repeat is `ready` or `integrated`, `factory status` SHALL keep the line.
   - Acceptance check: `factory merge request` for the item of the fourth case above is accepted as today, and the line is still there afterwards. The line of `factory-status#R6.AC3` goes, as today.
4. `R2.AC4` WHEN `factory status` reads a log written before this feature, the system SHALL read the form `still open: <id>` in it with the same meaning.
   - Acceptance check: titles that go on after the id with a space or with a colon both count. One that names an unknown id gives no line and no error. The log is not rewritten.

### R3 Diagnose before correcting again

**User Story:** As the operator, I want somebody with no stake in the failed corrections to say why a defect comes back, so that the next correction does not repeat their assumption.

#### Acceptance Criteria

1. `R3.AC1` WHEN a reviewer reports a repeat for which a diagnosis is due, the system SHALL direct the reviewer to give the diagnosis in the same round, or to say why it cannot.
   - Acceptance check: for the wrong total the round says "the fix assumed that every amount is in the same currency; with one amount in another currency the result differs from the expected one; it does". "The fix was incomplete" passes only with the place that was missed. "The fix did not work" does not pass.
2. `R3.AC2` WHILE a due diagnosis is missing, the system SHALL direct the orchestrator to hand out no correction for that chain.
   - Acceptance check: this holds from the first repeat, also after a clean round and also for a minor. The orchestrator asks for a diagnosis too when it sees a repeat that the round does not name, and never cancels one that the round names. The other findings of the same round wait for the same step, because an item has one open step.
3. `R3.AC3` IF the reviewer cannot give the diagnosis, gave an earlier one for the chain, or proposed the correction that failed, THEN the system SHALL direct the orchestrator to get it from an agent that wrote, proposed and diagnosed nothing in the chain.
   - Acceptance check: a correction counts as proposed when it did what the finding suggested. The author of the corrections can be asked for facts, and its explanation is no diagnosis. In a scratch round `bin/factory` accepts the assignment that the role gives, to a second reviewer and to an implementer of another item, and then the correction. The one who diagnoses changes no file of the item.
4. `R3.AC4` IF the team has no such agent, THEN the system SHALL direct the orchestrator to ask the assistant how the item goes on.
   - Acceptance check: the question names the chain, the diagnoses that failed and the options: another approach, the disputed part in an item of its own, or a question to the operator. An eligible agent that is only busy is waited for. In a team with one reviewer and one implementer, a diagnosis of the reviewer that fails leads here, and no other correction is handed out on the way. The answer says how the item goes on, and takes the place of the missing diagnosis.
5. `R3.AC5` WHEN a correction follows a diagnosis, the system SHALL direct its owner to run the check of the diagnosis on the corrected work and to record the result in the hand-off.
   - Acceptance check: the hand-off for the total gives the result with two currencies, not only that the tests pass. An owner that finds the diagnosis wrong says so with the observation and corrects nothing on that chain: a new diagnosis is due.
6. `R3.AC6` IF the diagnosis shows that an approved text or the premise of the item is wrong, THEN the system SHALL direct the orchestrator to send the item back to the earliest phase that holds the wrong sentence.
   - Acceptance check: a defect of the design whose sentence stands in the approved requirements goes back to the requirements, with a new reading and a new approval. A premise that is a decision of the operator becomes a question to the operator.

### R4 End a loop on evidence

**User Story:** As the operator, I want a loop to end because the defect is gone or because I decided to live with it, so that a tired loop is never taken for a finished one.

#### Acceptance Criteria

1. `R4.AC1` The system SHALL direct every role to treat a repeat as over only when a later round of a reviewer closes it, or when it is left as `R4.AC2` says.
   - Acceptance check: these do not end it: the number of rounds, the time spent, a diagnosis, the word of the author, and an answer that does not come. A reviewer that gives a repeat a lower severity than the finding it names says what was observed to change.
2. `R4.AC2` IF a blocker or a major that is a repeat is to be left uncorrected, THEN the system SHALL direct the orchestrator to get an answer of the operator that names what stays broken.
   - Acceptance check: `finding leave` is run with the number of that question. A default that nobody answered is no answer. A minor is left as today, when its owner and the reviewer agree.
3. `R4.AC3` WHILE an item waits for a diagnosis or for an answer about it, the system SHALL direct the orchestrator to go on with the work that does not depend on it.
   - Acceptance check: with one item waiting, a second one with no dependency on it gets its next step, and one that depends on it gets only what the plan allows before the merge. No round-wide hold follows from a loop.

### R5 Tell one story in every text

**User Story:** As a maintainer, I want the roles, the plan and `status` to agree on this rule, so that a change of one does not switch it off.

#### Acceptance Criteria

1. `R5.AC1` The system SHALL give this rule in every shipped text that speaks of repeated findings or of repeated fixes.
   - Acceptance check: the "Third round" rule of the orchestrator role is replaced, with its "third fix" and its offer to ask the spec agent that wrote the fixes. It still asks for one signal for each loop. The reviewer role keeps its rule to run many times a proof that was fixed twice. A search of the tree finds no text that gives the old rule as the present one. The history in the lessons stays.
2. `R5.AC2` IF a form that the reviewer role shows is not one that `factory status` reads, or a role loses its part of the rule, THEN the repository's checks SHALL fail and name the file.
   - Acceptance check: a copy of the tree with one form changed in the role fails, once for each form. So does a copy without the rule in the orchestrator role, and one without it in the reviewer role. The unbroken tree passes.
3. `R5.AC3` The system SHALL list the rule among the practices that no round has judged yet, with the observation that will judge it.
   - Acceptance check: the entry names what a retrospective counts: the repeats, who diagnosed each, and whether the next round closed it. It claims no gain in quality, time or cost.

## Non-Functional Requirements

- `NFR1` **Proportion.** An item with no repeat gets no additional step, question or line, only the words "no repeat" in a text that is due anyway. Bridges: `R1.AC2`, `R2.AC2`.
- `NFR2` **Offline evidence.** Every criterion can be checked with synthetic items, a scratch round and the fake Core, with no model call and no network. For an instruction, what is checked is that the text is there, consistent and accepted by the commands, not that a live model follows it. Bridges: `R2.AC1`, `R3.AC3`, `R5.AC2`.
- `NFR3` **Read-only status.** Showing a loop writes nothing. The line states facts and gives no order, so it reads the same in an open, a held and a closed round. Bridges: `R2.AC1`, `R2.AC4`.

## Constraints And Dependencies

- `C1` No new runtime dependency: the Go standard library, Bash 3.2 and Python 3.9 (source: constitution, invariant 1; plan of the round).
- `C2` pi and Claude Code stay supported in the same way, and the roles keep their limits of lines (source: plan of the round; `slim-review#C2`). The reviewer role has almost no line left, so its part replaces text or joins an existing line.
- `C3` Approved proofs keep their commands, assertions and expected results (source: plan of the round).
- `C4` The feature `engineering-principles` ships the text on attacking the premise, which this rule can point to. `intent-and-reuse` and `verification-design` change the same roles. The design starts after their merge, and this text uses no term that `verification-design` defines (source: plan of the round, "Dependent items").
- `C5` `factory-health` shows rework on the dashboard and can use the same relation. What it shows is defined there.

## Open Questions

- Whether a diagnosis by another agent ends loops sooner is not known. The cases above are few and mixed. `R5.AC3` names what a later round has to count.
- A repeat that no reviewer recognises stays invisible. The line after three failing rounds remains as a net for that case, and nothing here proves that reviewers will name every repeat.

## Out Of Scope

- A command that refuses a correction, a merge request or an approval because of a loop. `merge request` accepts an item with an open major today, loop or not. That gap is wider than this feature, and closing it would change `factory-commands#R9`. This is the writer's own limit for this iteration and not a decision of the operator.
- Finding repeats by comparing texts, places or files, and any score of convergence.
- A limit on the number of rounds, and any end of a review by itself.
- The repeats of an integration review, which belongs to no item.
- The dashboard, and waking an agent because of a loop.
- Changes to rounds that already exist, live model trials, and claims about quality, time or cost.
