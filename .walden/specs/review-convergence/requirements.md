---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-23T00:20:03Z
last_modified: 2026-12-23T00:20:03Z
approved_fingerprint: sha256:318fb0c89ad876fd12056da358828442bac223eebc5dae9198a08406cf871f01
---

# Requirements Document

## Introduction

<!-- assumed: phase approvals are given by the operator's assistant after an independent round 0 of each phase, requirements included (decision of the operator, 2026-12-22) -->

A review loop is useful while each round finds something new. It is not when the same defect comes back, when each round finds one more case of the same gap, or when a correction brings in the next defect. The corrections then often share an assumption that nobody has tested. This feature makes such a finding visible at once, asks somebody other than the author of the corrections why it is there, and keeps a loop from ending because people are tired of it.

What the base has today:

- The orchestrator role has a rule, "Third round". After two rounds in a row on the same proof or behaviour it asks for the sentence that the fixes assumed, and for a check that tells whether it is false. The rule speaks of "a third fix", although its condition is already met before the second one. It lets the spec agent answer, who may be the author of the fixes.
- `factory status` counts. After three failing rounds in a row it adds a line for the item (`factory-status#R6.AC3`). It does not look at what the rounds found.
- The reviewer role has one form for a blocker or major that is still open: a title that starts with `still open: 1.1`. It is the same for a correction that failed and for a finding that nobody has corrected yet. There is no form for a defect that comes back later, or for one that a correction made. No program reads the form.

What was run on the base, in a scratch round with the fake Core:

| Case | What the base does |
| --- | --- |
| Two rounds in a row with the same major, the second as `still open: 1.1` | no line about the item |
| A major that comes back after a round with no finding | no line |
| Three rounds in a row with a minor on the same table, each time for another missing row | no line |
| `factory merge request` for an item with three failing rounds and the major still open | accepted, and the line about the three rounds disappears, because the item is now `ready` |
| A finding titled `still open: 9.9`, for an item with no such finding | accepted |

What the log of one real round showed. The relations are a reading of what the reviewers wrote, and not of the titles alone:

- In all seven reviewed items the reviewers related findings to earlier ones: 42 findings, more than half of them minors or nits. Ten say so in their title, in several wordings.
- In three readings in a row of one specification, each found another contract missing from the same table. Each correction added the row that was named. The assumption behind them was named after the second, by the assistant and not in a review.
- Ten of the 42 were the first defect that a correction had brought in, and seven of these were majors. After two of the seven, the next round had another major in the same chain.
- In five items the author of the corrections was asked for the assumption behind them. In two of these the next round had no major on the same behaviour. In others the behaviour came back.
- With 16 of the 42 the reviewer gave the assumption. After five of them a blocker or a major followed in the same chain. Eight of the 16 came from a reviewer that had proposed an earlier fix of the chain or given an earlier assumption for it, and only one of the five followed these.

These are a few cases of one round, and no rate.

In this document:

- a *repeat* is a finding that stands in one of three relations to an earlier finding of the same item, of any phase, severity or state. *Still open*: the correction left the defect, a part of it, or another case of the same gap that was already there, also when nobody had seen that case before. *Returned*: the defect was corrected and is there again. *Made by its correction*: correcting the earlier finding put the new defect in;
- a finding is *not corrected yet* when a later round carries on an earlier one that nobody has tried to correct since. This is not a fourth relation: the finding stays what it was. A first finding that is carried on is no repeat, and a repeat that is carried on is still one, with the diagnosis that it has or lacks;
- the *chain* of a repeat is that finding, the one it names, the one which that names, and so on, findings that were carried on included;
- a *diagnosis* says which assumption the failed correction rests on, or all of them when several failed in the chain. It gives a check that would come out differently if the assumption were false, and the result of that check. When there is no such assumption, because a place was just missed, it says so and gives the search, list or table that shows every such place, and what it shows now. An explanation that already failed in the chain is no diagnosis. One that has not failed can be given again, but then with the search, list or table that shows every place where its assumption still stands, and what it shows now;
- a diagnosis has *failed* when the same defect is still open or has returned, and nothing that the diagnosis named is left to explain it. When it gave a search, the search decides: it has failed once that shows no place any more in the work as it is now. When it gave a check of one case, a pass says only that this case is corrected. The assumption can still stand where the check did not look: the round then shows such a place, or else the diagnosis has failed. It has also failed when the owner of the correction objects to it and the observation holds, as in `R3.AC5`. It has not failed when its check or its search still shows the defect, or when the correction brought another defect in;
- an agent *may diagnose* a chain when it corrected nothing in it, and when the latest diagnosis of the chain is not a failed one of its own.

Every repeat needs a diagnosis, whatever its relation and its severity. The first defect that a correction brings in needs one too.

Whether two findings are about the same behaviour, sentence, proof or gap is the judgment of the reviewer. The same file is not enough. The same kind of mistake in another place counts when one search, list or table would have shown both.

<!-- assumed: the relation is written at the start of the title of the finding, as `still open: 1.1` is today, with a fixed form for each of the other two relations and one for a finding that is not corrected yet. No new event field, step or board section for this iteration (source: the form exists and is in use, `slim-review#C2`). This is a choice and not a rule against a field later. -->
<!-- assumed: this feature adds no count of rounds. The three failing rounds in the check of `R1.AC2` are the count of the approved line, `factory-status#R6.AC3`, and ask only for a reason. What decides is a repeat, a failed diagnosis, or nobody left to give one. For the same reason the first defect that a correction brings in is not let through as ordinary work (source: Queue of the round, "failed premises, churn and regressions"; assignment of the item, "no arbitrary threshold") -->
<!-- assumed: severity does not matter for a diagnosis, because the present rule says so and a minor hid a proof that passed by chance (source: orchestrator role; references/lessons.md, section 3) -->
<!-- assumed: the reviewer who finds a repeat may diagnose it, also when the correction that failed was its own proposal. This reviewer corrected nothing, it is the only reviewer of the team that ships, and in the log above such diagnoses did no worse than the others. The writer's own choice: a stricter rule would cost an additional step in most loops -->
<!-- assumed: R1.AC3, R2.AC3 and R4.AC2 are the writer's own additions, made after the runs in the table above -->

### Impact On Existing Contracts

The contracts were looked up by what changes: the lines of `status`, the refusals of `review submit`, who takes a diagnostic, and the way an item ends.

| Operation | Existing contract | Proposed effect |
| --- | --- | --- |
| Qualify | `slim-review#R3.AC1` | A diagnostic is still for a free reviewer, or else a free implementer. For a repeat, `R3.AC3` leaves out an agent that corrected something in the chain, and the one whose diagnosis has just failed. |
| Preserve | `slim-review#R1.AC3`, `slim-review#R1.AC5`, `slim-review#R3.AC2`, `slim-review#R3.AC3`, `slim-review#C1` | An open major is counted again and rules out readiness. A diagnostic waits for an eligible agent, is recorded at its revision and closes only its own step. |
| Preserve | `slim-review#C2` | Both CLIs, the length limits of the roles, and the formats of the board and the commands stay. |
| Preserve | `factory-status#R6.AC3` | The line after three failing rounds stays, with its words and its count. The new line stands next to it. |
| Preserve | `factory-status#R3.AC1`, `slim-board#C3` | Format 1 and its keys stay, and so do the other attention lines. |
| Preserve | `factory-metrics-and-lifecycle#R8.AC1`, `factory-metrics-and-lifecycle#R8.AC3` | A new attention line is exported like any other, only when telemetry is on, and its text only in full capture. |
| Add | `factory-commands#R6` | One more refusal of `review submit`, in `R1.AC3`. |
| Preserve | `factory-commands#R12.AC2`, `factory-commands#R6.AC4`, `event-log#R4`, `event-log#R5.AC7`, `event-log#R6.AC1` | A refusal names the command to run next. Fields, ids and the checks of `closes` stay. A log that exists reads as before. |
| Preserve | `factory-commands#R2.AC9`, `factory-commands#R6.AC6`, `factory-commands#R9` | `finding leave` and `merge request` accept what they accept today. `R4` is a rule for the roles. |
| Preserve | `review-rework#R2.AC3`, `review-rework#R2.AC5` | A diagnosis by another agent is a `reproduction` step, so `factory rework` counts it as first pass and not as rework. That stays. `R5.AC3` says so where the cost of this rule is judged. |
| Preserve | `engineering-principles#R1.AC1`, `engineering-principles#R4.AC1`, `engineering-principles#R5.AC2`, `engineering-principles#R5.AC3` | The entry on attacking the premise gets the situation of this rule as its trigger. The implementer, who can be asked for a diagnosis, gets the entry too, and the list of principles by role follows. So does the statement of what was changed in the text, because its section "In the factory" changes (`R5.AC1`). |
| Preserve | `factory-setup#R2`, `factory-setup#R3`, `factory-setup#R6` | New rounds get the changed templates. An existing round keeps its files. |

## Requirements

### R1 Say when a defect comes back

**User Story:** As the orchestrator, I want each finding to say whether it is new, so that I can tell a loop from progress without reading every round again.

#### Acceptance Criteria

1. `R1.AC1` WHEN a finding is a repeat, the system SHALL direct the reviewer to name in it the earlier finding and which of the three relations holds.
   - Acceptance check: the role shows one fixed form for each relation, and a different one for a finding that is not corrected yet. With them a reader of the board sorts five synthetic findings: a total that is still wrong after its fix; a table that lacked one row and, once that is added, lacks another that was missing all along; a wrong date that was closed two rounds ago in another phase; a crash that the fix of the total brought in; and a major that waits for an answer while other findings are corrected. The first two are still open, and the last is no repeat. A minor is named in the same way as a major. A new defect in the same file names nothing. A finding with several earlier ones names the latest in its form, and the others in its text.
2. `R1.AC2` WHEN a reviewer submits a round that follows a correction, the system SHALL direct the reviewer to say in its text which findings are repeats, or that none is.
   - Acceptance check: with one unrelated defect after a correction, the words "no repeat" are enough. After three failing rounds in a row they are not: the text also says why the findings have nothing in common, or what the corrections assumed. Only that answers the line of `factory-status#R6.AC3`, and the orchestrator asks the reviewer for it when it is missing, before the next correction.
3. `R1.AC3` IF a finding in one of the forms of `R1.AC1` does not name an earlier finding of the same item by its id, THEN `factory review submit` SHALL refuse the round with a message that names what stands in the place of the id.
   - Acceptance check: `still open: 9.9` is refused, and so are the id of a finding of the same round and `still open: the total`, which has no id. The log does not change, the message also names the command that shows the item, and the round is accepted once the id is right. A finding that is closed or left can be named. A title that only mentions `9.9` further on is accepted, as today, and so is any title in a round of the integration.

### R2 Show the loop

**User Story:** As the assistant or the operator, I want `factory status` to name an item whose defect came back, so that nobody has to notice it by memory.

#### Acceptance Criteria

1. `R2.AC1` WHILE an item that is neither delivered nor dropped has an open repeat, `factory status` SHALL show one attention line that names the item, each open repeat, its relation and the finding it names.
   - Acceptance check: the line is there at the second round for a defect that is still open, for another case of the same gap, for one that returns after a clean round, for the first defect that a correction brought in, and for a minor. It stays when a later round closes a repeat and carries it on as not corrected yet: it then names the open finding, with the relation and the finding of the repeat that this one carries on. It is in the text and in the `attention` list of the JSON. It goes when the repeat is closed and not carried on, or left, and not when a fix or a diagnosis is handed out. It holds ids and no title, so a title of 60,000 bytes does not make it longer.
2. `R2.AC2` WHILE an item has no open repeat, `factory status` SHALL show no line of this kind for it.
   - Acceptance check: no line for a first failing round, for two failing rounds with different defects, for a first finding that is carried on as not corrected yet, and for an item whose repeats are all closed.
3. `R2.AC3` WHILE an item with an open repeat is `ready` or `integrated`, `factory status` SHALL keep the line.
   - Acceptance check: `factory merge request` for the item of the fourth case above is accepted as today, and the line is still there afterwards. The line of `factory-status#R6.AC3` goes, as today.
4. `R2.AC4` WHEN `factory status` reads a log written before this feature, the system SHALL read the form `still open: <id>` in it as a repeat.
   - Acceptance check: titles that go on after the id with a space or with a colon both count. One that names an unknown id gives no line and no error. The log is not rewritten. In such a log the form can also stand for a finding that nobody had corrected yet. The line therefore says that the finding is still open, which is true of both, and not that a correction failed.

### R3 Diagnose before correcting again

**User Story:** As the operator, I want somebody with no stake in the failed corrections to say why a defect comes back, so that the next correction does not repeat their assumption.

#### Acceptance Criteria

1. `R3.AC1` WHEN a reviewer reports a repeat, the system SHALL direct the reviewer to give the diagnosis in the same round, or to say why it cannot.
   - Acceptance check: for the wrong total the round says "the fix assumed that every amount is in the same currency; with one amount in another currency the result differs from the expected one; it does". For the table, "a row was missed" passes only with the search that shows every missing row, and with what it shows now. A reviewer whose own proposal failed says so. When the chain already has a diagnosis, the round also says whether it failed, with the result of its check on the corrected work and, when that passes and the assumption still stands, the place where it does. "The fix did not work" does not pass.
2. `R3.AC2` WHILE the diagnosis of a repeat is missing, the system SHALL direct the orchestrator to hand out no correction for that chain.
   - Acceptance check: this holds from the first repeat, also after a clean round and also for a minor. When the orchestrator sees that a finding is a repeat and the round does not say so, it asks for the diagnosis too. It never cancels a repeat that the round names. The other findings of a round with a repeated blocker or major wait for the same step, because an item has one open step. A repeated minor or nit holds back only its own correction: not the other findings, an approval, the next step or readiness. It gets its diagnosis before it is corrected, or it is left as today.
3. `R3.AC3` IF the reviewer of the round cannot give the diagnosis or may not diagnose the chain, THEN the system SHALL direct the orchestrator to get it from another reviewer, or else from an implementer, that may diagnose it.
   - Acceptance check: a reviewer that raised the earlier findings and proposed their fixes may diagnose. One whose diagnosis failed may not give the next one. One whose diagnosis did not fail may: it said that a limit of one case was written as a rule for all, and its check tried one plan. The correction took the rule out, so the check passes, and left the same limit in an example, where the check had not looked. Another reviewer may then give that explanation too. Whoever gives it again adds the search for such limits, which shows the example and any other place. If the limit comes back once that search shows nothing, the explanation has failed. The author of the corrections can be asked for facts, and its explanation is no diagnosis. In a scratch round `bin/factory` accepts the assignment that the role gives, to a second reviewer and to an implementer of another item, and then the correction. The one who diagnoses changes no file of the item.
4. `R3.AC4` IF the team has no such agent, THEN the system SHALL direct the orchestrator to ask the assistant how the item goes on.
   - Acceptance check: the question names the chain, the diagnoses that failed and the options: another approach within the approved text and the plan, or a question to the operator. To move the disputed part to an item of its own changes the plan of the round, so it stands only among the options of the question to the operator. An agent that may diagnose and is only busy is waited for. An agent that has nothing to say but an explanation that already failed cannot give the diagnosis. In a team with one reviewer and one implementer, a loop on code comes here when a diagnosis of the reviewer fails, because the implementer wrote the corrections. In a loop on a specification the implementer is asked first. No other correction is handed out on the way. The answer says how the item goes on, and takes the place of the missing diagnosis.
5. `R3.AC5` WHEN a correction follows a diagnosis, the system SHALL direct its owner to run the check of the diagnosis on the corrected work and to record the result in the hand-off.
   - Acceptance check: the hand-off for the total gives the result with two currencies, not only that the tests pass. An owner that finds the diagnosis wrong says so with the observation and corrects nothing on that chain. Another agent that may diagnose then says whether the observation holds, or the one that gave the diagnosis when there is no other. If it holds, the diagnosis has failed and a new one is needed. If it does not, the diagnosis stands and the correction follows it: the word of the owner alone does not remove an explanation. For the table, the hand-off gives the result of the search after the correction. A correction with which the check or the search still shows the defect is not finished and is not handed in.
6. `R3.AC6` IF the diagnosis shows that an approved text or the premise of the item is wrong, THEN the system SHALL direct the orchestrator to send the item back to the earliest phase that holds the wrong sentence.
   - Acceptance check: a defect of the design whose sentence stands in the approved requirements goes back to the requirements, with a new reading and a new approval. A premise that is a decision of the operator becomes a question to the operator.

### R4 End a loop on evidence

**User Story:** As the operator, I want a loop to end because the defect is gone or because I decided to live with it, so that a tired loop is never taken for a finished one.

#### Acceptance Criteria

1. `R4.AC1` The system SHALL direct every role to treat a repeat as over only when a later round of a reviewer closes it and does not carry it on, or when it is left as `R4.AC2` says.
   - Acceptance check: these do not end it: the number of rounds, the time spent, a diagnosis, the word of the author, and an answer that does not come. A reviewer that gives a repeat a lower severity than the finding it names says what was observed to change.
2. `R4.AC2` IF a blocker or a major that is a repeat is to be left uncorrected, THEN the system SHALL direct the orchestrator to get an answer of the operator that names what stays broken.
   - Acceptance check: `finding leave` is run with the number of that question. A default that nobody answered is no answer. A minor is left as today, when its owner and the reviewer agree.
3. `R4.AC3` WHILE an item waits for a diagnosis or for an answer about it, the system SHALL direct the orchestrator to go on with the work that does not depend on it.
   - Acceptance check: with one item waiting, a second one with no dependency on it gets its next step, and one that depends on it gets only what the plan allows before the merge. No round-wide hold follows from a loop.

### R5 Tell one story in every text

**User Story:** As a maintainer, I want the roles, the plan and `status` to agree on this rule, so that a change of one does not switch it off.

#### Acceptance Criteria

1. `R5.AC1` The system SHALL give this rule in every shipped text that speaks of repeated findings or of repeated fixes.
   - Acceptance check: the "Third round" rule of the orchestrator role is replaced, with its "third fix" and its offer to ask the spec agent that wrote the fixes. It still asks for one signal for each loop. The reviewer role keeps its rule to run many times a proof that was fixed twice, and no longer uses `still open` for a finding that is not corrected yet. The passages on `reproduction`, in the orchestrator role and in the template of the plan, allow a diagnosis on a product item and say that the item then goes back to the owner of the correction, code included. The entry on attacking the premise is read when a diagnosis is asked for, by each role that can be asked. The text that it opens starts at two failed fixes: its upstream part stays, and its section "In the factory" says that here one failed correction is enough. The lessons keep their history, and the sentence there that says what the rule counts "now" no longer gives the old rule as the present one. A search of the tree finds no other text that does.
2. `R5.AC2` IF a form that the reviewer role shows is not one that `factory status` reads, or a role loses its part of the rule, THEN the repository's checks SHALL fail and name the file.
   - Acceptance check: a copy of the tree with one form changed in the role fails, once for each form. So does a copy without its part of the rule in the orchestrator, the reviewer, the spec or the implementer role, once for each role. The unbroken tree passes.
3. `R5.AC3` The system SHALL list the rule among the practices that no round has judged yet, with the observation that will judge it.
   - Acceptance check: the entry names what a retrospective counts: the repeats by relation, who diagnosed each, whether that agent had proposed the failed correction, whether the next round closed it, and, when it did not, whether the diagnosis had failed or the correction had left a part. It also says that `factory rework` shows the diagnosis of another agent as first pass, so that these steps are counted apart. It claims no gain in quality, time or cost.

## Non-Functional Requirements

- `NFR1` **Proportion.** An item with no repeat gets no additional step and no additional line, only the words "no repeat" in a text that is due anyway, and after three failing rounds the reason that the present line already asks for. Bridges: `R1.AC2`, `R2.AC2`.
- `NFR2` **Offline evidence.** Every criterion can be checked with synthetic items, a scratch round and the fake Core, with no model call and no network. For an instruction, what is checked is that the text is there, consistent and accepted by the commands, not that a live model follows it. Bridges: `R2.AC1`, `R3.AC3`, `R5.AC2`.
- `NFR3` **Read-only status.** Showing a loop writes nothing. The line states facts and gives no order, so it reads the same in an open, a held and a closed round. Bridges: `R2.AC1`, `R2.AC4`.

## Constraints And Dependencies

- `C1` No new runtime dependency: the Go standard library, Bash 3.2 and Python 3.9 (source: constitution, invariant 1; plan of the round).
- `C2` pi and Claude Code stay supported in the same way, and the roles keep their limits of lines (source: plan of the round; `slim-review#C2`). The reviewer role has almost no line left, so its part replaces text or joins an existing line.
- `C3` Approved proofs keep their commands, assertions and expected results (source: plan of the round).
- `C4` The feature `engineering-principles` ships the text on attacking the premise, which this rule can point to. `intent-and-reuse` and `verification-design` change the same roles. The design starts after their merge, and this text uses no term that `verification-design` defines (source: plan of the round, "Dependent items").
- `C5` `factory-health` shows rework on the dashboard and can use the same relation. What it shows is defined there.

## Open Questions

- Whether a diagnosis ends loops sooner, and whether it matters who gives it, is not known. The cases above are few and mixed. `R5.AC3` names what a later round has to count.
- A repeat that no reviewer recognises stays invisible. The line after three failing rounds remains as a net for blockers and majors, with the answer that `R1.AC2` asks for. For minors there is no net, and nothing here proves that reviewers will name every repeat.

## Out Of Scope

- A command that refuses a correction, a merge request or an approval because of a loop. `merge request` accepts an item with an open major today, loop or not. That gap is wider than this feature, and closing it would change `factory-commands#R9`. This is the writer's own limit for this iteration and not a decision of the operator.
- Finding repeats by comparing texts, places or files, and any score of convergence.
- A limit on the number of rounds, and any end of a review by itself.
- The repeats of an integration review, which belongs to no item.
- The dashboard, and waking an agent because of a loop.
- Changes to rounds that already exist, live model trials, and claims about quality, time or cost.
