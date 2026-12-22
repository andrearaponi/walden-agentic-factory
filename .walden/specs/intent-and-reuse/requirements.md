---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-22T15:34:24Z
last_modified: 2026-12-22T15:34:24Z
approved_fingerprint: sha256:a347109ea3a1297998381937096642df9ac41c65a46d12932cbb6ffa8d52ece2
---

# Requirements Document

## Introduction

<!-- assumed: phase approvals are given by the operator's assistant after an independent round 0 of each phase, requirements included (decision of the operator, 2026-12-22) -->

A specification can pass all of its proofs and still not be what the operator asked for. In a pilot a proposal to use an SDK was lost on the way, and a permission came back as a ban. Where and why that happened is not recorded. What can be checked is that the base allows it: no role asks for a comparison of the text with its source, and requirements can be approved before anybody else has read them. This feature makes the agents compare what was asked with what was written, in both directions, weigh what exists before they build, and have risky requirements read by an independent reviewer.

What the base has today:

- The spec role asks for requirements with one response per criterion, failure behaviour and exclusions. It does not ask to compare them with the source of the item, or to say which constraints the writer added.
- The requirements are approved "as soon as they are in review", and the approval can be delegated to the agent that wrote them. The orchestrator role says that "the requirements need no reading".
- The command already supports such a reading. A round 0 can be on `requirements`, and `factory approve` refuses requirements whose round 0 found a blocker or a major, or whose text changed after it (`factory-checks#R2.AC4`). At the commit of an approval already given it answers "approved" again, appends no approval and closes the open question that asked for one, whatever a later round 0 found (`factory-commands#R8.AC13`). Without a round 0 it approves them (`factory-commands#R8.AC2`, `factory-checks#R2.AC3`). What is missing is a rule that says when to ask for one.
- The reviewer checks the premise, the criteria, the proofs and the reach of a specification. It is not told to look for what the source had and the text lost.
- A Walden design has a section for the options considered. No role says that reuse must be one of them, or that an option which needs the operator's consent stays an option.
- An approved specification that proves wrong or incomplete is stopped by the implementer or by a code review, revised by the spec agent and read again before its approval. No source has to ask for that correction.
- A maintenance item has no specification, so nobody reads anything before it is built, also when it brings a new system of verification. The command accepts a round 0 on `requirements` for such an item, but no text asks for one.

The pilot itself is not in this repository. Its two failures are taken from the plan of the round and are reproduced below with synthetic names only.

No approved specification owns the comparison of a specification with its source, the choice between reuse and building, or the moment at which requirements are read. This is a new feature and not a revision. The two criteria that let requirements pass without a round 0 stay as they are.

In this document:

- a *source* of an item is its issue or document, what these link to, the row of the item in the plan, and the operator's answers and decisions about it. For a revision, the approved text that it changes is a source too. A later answer or decision of the operator prevails over an earlier source;
- a *standing rule* is a source as well: the rules files of the repositories of the item, the rules and boundaries of the plan, and the approved specifications that the item touches. It holds without being repeated. A text that is silent about a standing rule has lost nothing, and a text that goes against one has changed it. There is one exception: when a source of the item asks for a change of an approved specification, that change is the item itself. It is no difference and no disagreement, unless the specification records the old text as a decision of the operator;
- the *state* of a statement of a source is *required*, *allowed*, *declined* or *open*, with the meaning that `skill-discovery` gives to these words for a technology or a skill. What the source asks the product to do is required. What it permits is allowed. What the operator refused is declined, for the items and the reason given. What somebody proposes and the operator has not decided is open. For a technology or a skill, the state is the one that the plan or the board records. There only an answer of the operator makes a choice required, allowed or declined, so an issue that permits an SDK leaves it open;
- a *difference* is a statement that the specification *lost*, one whose state or scope it *changed*, or one that it *added* with no source. New words for the same statement are no difference. Neither is a statement that an earlier phase of the specification holds and that a later one has no reason to repeat, such as an exclusion in the task plan;
- a *new part* is something that the product or its checks do not have yet and that an existing solution could stand in for, such as a protocol, a format, a client, a parser, a tool or a harness. A new module, command or test file that holds only the product's own behaviour is no new part;
- *the writer* is the spec writer. In `R3` it is also the implementer of an item that has no specification, and the *design* of such an item is what the implementer writes on the board before it builds;
- a *risk* is one of the conditions of `R4.AC1`.

Who may change a statement or leave it out. The criteria below follow this table:

| Statement | Who may change it or leave it out |
| --- | --- |
| what the issue of the item, a document linked to it or the row of the plan requires, what the operator declined, and every other decision of the operator, also when an approved specification records it | only the operator |
| a proposal that is still open | only the operator: until the answer it is a question |
| what is allowed | the agent that settles the approach of the item uses it or leaves it out, with its reason. For a skill, each agent that gets it does so, as `skill-discovery` says. Only the operator turns it into an obligation or a ban, or changes its scope |
| a rules file of a repository, a rule or a boundary of the plan | only the operator |
| the rest of an approved specification, the one of the item included | an agent, through the usual revision or a declared impact on that specification, in one of three cases: a source of the item asks for the change or cannot be met without it; the work shows that the text is wrong or incomplete, such as a proof that cannot run, a gap, or a criterion that the design cannot meet; the operator answers. A change that no source asks for is a difference: the hand-off lists it with what was observed, and a reviewer reads it |
| a choice that an approved specification marks as its writer's own | an agent, through the usual revision, with its reason. A mark whose choice comes from a source or from the operator is no such choice: the row of that source holds |

<!-- assumed: one vocabulary for the states, taken from skill-discovery, so that a choice does not change its meaning between the plan and the specification (source: skill-discovery, approved requirements) -->
<!-- assumed: the comparison and the stated risks travel in the texts that end a step or submit a review. No new command, event field, gate or board section for this iteration. This is a choice and not a rule against adding one later. -->
<!-- assumed: the orchestrator confirms that no risk applies, because it is the first agent other than the writer that handles the text, and the step costs no reading by a reviewer (source: plan of the round, "The writer cannot unilaterally clear risk") -->
<!-- assumed: R4.AC1 adds to the list of the plan a new major version of a dependency in use, and a format or a client built by hand, because each carries the risk of the entry it stands next to (source for the rest of the list: plan of the round, "Policy B") -->
<!-- assumed: a maintenance item with a risk keeps its kind and gets one reading before it is built, because the plan asks for a reading of new verification systems, and these are normally maintenance items (source: plan of the round, "Policy B"; round 0, finding 0.5) -->
<!-- assumed: where the rules are written, and whether the comparison is a procedure of its own, is left to the design -->

### Impact On Existing Contracts

| Operation | Existing contract | Proposed effect |
| --- | --- | --- |
| Preserve | `factory-commands#R8.AC2`, `factory-checks#R2.AC3` | The command still approves requirements that have no round 0. The roles say when to ask for one. |
| Preserve | `factory-commands#R8.AC4`, `factory-commands#R8.AC6`, `factory-checks#R2.AC4` | They already hold an approval back after a round 0 of the requirements with a blocker or a major, or after a change of the text. |
| Preserve | `factory-commands#R8.AC13` | At the commit of an earlier approval the command still answers "approved", appends no approval and answers the open question, also after a late round 0 with a major. `R4.AC9` tells the orchestrator to follow the last round and not that answer. |
| Qualify | `slim-review#C1` | The approval sequence changes for the requirements only: risky ones are read before their approval, and an approval delegated to the spec agent moves from the step `requirements` to the start of `design`. A maintenance item with a risk is read before it is built. The round 0 of the design and of the tasks, the verdicts, the severities and the other rules of `C1` stay. |
| Preserve | `slim-review#C2` | Both CLIs, the length limits of the roles, and the formats of the board and the commands stay. |
| Preserve | `factory-commands#R4`, `factory-commands#R6`, `board-views#R3` | The comparison is written in texts that these commands already carry to the board. |
| Preserve | `factory-setup#R2`, `factory-setup#R3`, `factory-setup#R6` | New rounds get the changed templates. An existing round keeps its files, and a product takes the change through its usual merge. |

## Requirements

### R1 Compare the specification with its source, in both directions

**User Story:** As the operator, I want every difference between what I asked and what was written to be visible, so that nothing is lost, hardened or invented without my knowledge.

The synthetic source of the checks below says: "Export the report as CSV. We could use the Acme SDK for this. You may drop the old text format. Do not change the import for this release."

#### Acceptance Criteria

1. `R1.AC1` WHEN the spec writer ends a phase of a specification, the system SHALL direct the writer to compare the phase with the sources of the item in both directions.
   - Acceptance check: from source to text, each of the four sentences has its place. The place is a criterion, a constraint, an exclusion, an open question or, for a permission, a line that keeps the words of the source for whoever settles the approach. From text to source, each criterion, constraint and exclusion has a sentence behind it or is marked as the writer's own. The approved requirements are not the only source for the design and the tasks: an Acme SDK that the requirements already lost is still found at the design. A revision compares what it adds, changes and removes: a criterion that it keeps is no addition, and an approved criterion that it drops with no source for that is a loss.
2. `R1.AC2` WHEN a statement of a source enters a specification, the system SHALL direct the writer to keep its state and its scope.
   - Acceptance check: the CSV export is required. The Acme SDK is open: "shall use the Acme SDK" and "no external SDK" both fail. Dropping the text format is allowed: neither "shall remove" nor "shall keep" passes as the operator's word. The import is out of scope for this release, not for good. After the operator answers "the work must use the SDK", it is required, whatever the issue said.
3. `R1.AC3` WHEN the comparison ends, the system SHALL direct the writer to list in the hand-off each difference with the sentence of the source, the place in the text and the reason.
   - Acceptance check: a reader of the board of the item sees what was lost, changed and added, without opening the source. When there is no difference, one line says so and names the sources that were compared. No separate report is asked for, and the statements that match are not listed.
4. `R1.AC4` IF a phase loses a statement of a source, or changes its state or its scope, and neither a later answer of the operator nor the table above allows it, THEN the system SHALL direct the writer to correct the text, or to ask the operator, before the phase goes to approval.
   - Acceptance check: "Acme SDK: lost, to keep the item small" and "Acme SDK excluded, to keep the change small" are both not enough in a hand-off: the reason of the writer does not decide for the operator. The same exclusion with an answer of the operator behind it passes. A text that uses a technology that the operator declined fails, and so does one that makes "do not change the import for this release" permanent. Once the operator has allowed the Acme SDK, a design that leaves it out with its reason passes, because leaving it out is no ban. The constraint "no external SDK" with the same reason fails. An approved text can also prove wrong during the work: a proof of the approved tasks cannot run, and no source speaks of it. The spec writer corrects it and lists the change with what was observed, a reviewer reads it, and no question goes to the operator. The approval of the new text is given as usual. The operator is asked when what cannot be met is the CSV export of the issue, or when the gap is a product choice that no source settles. "It is less work" shows no error in the text.
5. `R1.AC5` IF a source cannot be read, or two sources disagree and no later answer of the operator settles it, THEN the system SHALL direct the writer to record an open question.
   - Acceptance check: a linked document that nobody can open is named as not compared, and the hand-off does not say "no difference" for it. For an issue that asks for CSV and a linked document that asks for JSON, the text does not choose one in silence. The same holds for an issue that proposes the Acme SDK and a rules file that allows no new dependency: the rule holds until the operator answers, and the proposal becomes a question and is not dropped. A revision whose issue asks for 100 MB, against an approved text that says 10 MB because an earlier issue asked for it, is no disagreement: it goes on with the reading of `R4.AC5` and no question. When the 100 MB cannot be met without a change of another approved criterion, that change goes into the hand-off and is read, with no question either. When the same revision also drops a criterion that the issue does not name and that the 100 MB do not touch, that is a loss: the criterion is put back, or the operator is asked. When the 10 MB are a recorded decision of the operator, the operator is asked.
6. `R1.AC6` WHEN the reviewer makes a round 0, the system SHALL direct the reviewer to make its own comparison from the sources, and not from the writer's list.
   - Acceptance check: the writer's hand-off says "no difference" and the specification has lost the Acme SDK. Following its role, the reviewer reaches the sentence of the source and reports a finding that quotes it. The board shows the writer's list next to the operator's answers, so no order of reading is asked for. This holds for a round 0 on the requirements, on the design and on the tasks, so an item whose requirements had no reading is compared by a second agent at its design.
7. `R1.AC7` WHEN the plan of a round is written, an item joins it during the round, or a row of its queue changes, the system SHALL direct the assistant to show the operator what the plan leaves out or changes of the statements that only the interview holds, and of the proposals, permissions, refusals and exclusions of the sources.
   - Acceptance check: with the synthetic source, a plan whose row says only "CSV export" gives three lines before the operator's OK: the SDK, the text format and the import. A plan that carries them gives none. An item that joins during the round gives the same three lines before its first step is assigned. What an issue asks the product to do is not listed when the row names that issue: thirty such sentences give no line. It is listed when the row says something else. The choices about technologies and skills are recorded as `skill-discovery` says, and are not asked twice.
8. `R1.AC8` WHEN the holder of a maintenance item ends its work, the system SHALL direct the holder to compare the result with the source of the item in the same way.
   - Acceptance check: the hand-off of an item that has no specification names what was asked and not done, and what was done and not asked, or says that there is no difference. The reviewer's first pass on the item checks this against the source. A result that changes a promised behaviour goes back as a feature or a revision.

### R2 Tell constraints from technical choices

**User Story:** As the reader of a specification, I want to know which limits come from the operator and which from the writer, so that a preference does not close a better design.

#### Acceptance Criteria

1. `R2.AC1` WHEN the requirements hold a constraint or an exclusion, the system SHALL direct the writer to name its source or to mark it as the writer's own choice.
   - Acceptance check: "no new runtime dependency" names the rules file of the repository that says so. "Files up to 10 MB", which nobody asked for, is marked as assumed. After the approval both are part of the contract, and the table above says who may change each. An agent can propose another file size with its reason and no question. It cannot do so for a mark that says "decision of the operator".
2. `R2.AC2` IF a criterion or a constraint fixes a technology, a structure or a tool that no source requires, THEN the system SHALL direct the writer to state the result that is needed and to leave the means to the design.
   - Acceptance check: "SHALL write the CSV with a streaming parser of our own" becomes a criterion on the file that a user gets, and the parser is one option of the design. A means that the operator required stays in the requirements, with the operator's words.

### R3 Weigh what exists before building

**User Story:** As the operator, I want a design to look at what exists and compare it fairly, so that the factory does not build and maintain what it could reuse.

#### Acceptance Criteria

1. `R3.AC1` WHEN an item needs a new part, the system SHALL direct the writer to look for an existing solution and to record what it found in each place.
   - Acceptance check: the places are the repositories of the item, the standard library and the platform, the dependencies in use, the technologies that a source proposes, and what is publicly available. For each the record says found, not found, or not checked and why. "Not checked, no network" does not read as "nothing exists". A name that is not public stays out of any search outside the machine.
2. `R3.AC2` WHEN a design introduces a new part, the system SHALL direct the writer to compare at least one way to reuse with the smallest own solution, against the criteria of the item.
   - Acceptance check: the options of the design name for each what it covers, what it leaves to build, what it costs to keep, and the observation behind it. Every open or allowed technology of the item is one of the options. When nothing reusable was found, one line that points to the record of `R3.AC1` is enough.
3. `R3.AC3` IF a design builds by hand what an existing solution already does, THEN the system SHALL direct the writer to give the reason that the comparison of `R3.AC2` found, with the observation behind it.
   - Acceptance check: the reason is a criterion or a sourced constraint that the existing solution fails, or a cost that is larger than what it saves. "The repository allows only the standard library", with the rules file that says so, passes for a library that no source proposes. For a proposed one it is the question of `R1.AC5`. For an SDK that is allowed, a reason that also passes is "it meets every criterion, but brings 40 packages to keep up to date for one function of 30 lines", with the list of the packages. "It is simple enough to write" with nothing behind it does not pass, and neither does "it would need the operator's consent". Reuse is preferred and is no obligation. The state of the technology, and not the quality of the reason, says who may leave it out. Take one design and that one cost reason: with the SDK allowed the design passes, with the SDK open the reason goes into the question of `R3.AC4`, and with the SDK required the design fails. A failure that was not observed or read in its documentation is stated as not confirmed.
4. `R3.AC4` IF the option that the writer recommends needs a decision reserved to the operator, or leaves out a technology that is still open, THEN the system SHALL direct the writer to ask with the options, their costs and the recommendation.
   - Acceptance check: for a dependency that is not in the repository, the question gives the reuse and the own solution side by side. An own solution that would replace the open Acme SDK leads to the same question, although it adds no dependency. Until the answer, the text neither adopts the dependency nor excludes it, and the own solution is not chosen only because it needs no answer. An answer that the operator already gave for that dependency and that item is not asked again.
5. `R3.AC5` WHILE an item introduces no new part, the system SHALL ask for no search and no comparison of solutions.
   - Acceptance check: a change of a message or of one condition in existing code goes through its phases with nothing written about reuse, and the reviewer does not report that as a finding.

### R4 Have risky requirements read by an independent reviewer

**User Story:** As the operator, I want risky or doubtful requirements read by somebody who did not write them, so that a wrong premise is found before a design rests on it, and ordinary items do not wait.

#### Acceptance Criteria

1. `R4.AC1` The system SHALL give the spec writer, the orchestrator, the reviewer and the implementer one and the same list of the risks that require an independent reading of the requirements.
   - Acceptance check: the list has: a new dependency or framework, or a new major version of one in use; a protocol, format or client built by hand; a choice between architectures that would change most of the design; a change of an approved specification or of an interface that others use; authentication or sensitive data; a new system of verification; a scope that differs from the source; a constraint with no source; and any uncertainty, such as an unconfirmed cause, an unread source or an open choice on which the text rests. A dependency counts from the moment a source proposes it: while it is open, and after it is allowed or required. The list is written in one place, which the four roles reach. The implementer needs it for `R4.AC10` and `R4.AC11`.
2. `R4.AC2` WHEN the spec writer ends the requirements, the system SHALL direct the writer to state in the hand-off which risks apply, or that none does and why.
   - Acceptance check: for an item that changes the words of one message, "none; no new part, no proposed dependency, no approved specification changed, all sources read" passes, and "low risk" does not. For the CSV export of `R1`, "none" fails: its source proposes the Acme SDK, and the format is new to the product. A dependency that the operator already allowed is still a risk: the consent is not a reading.
3. `R4.AC3` WHILE no other agent has confirmed how the requirements go on, the system SHALL direct the spec writer to leave them unapproved.
   - Acceptance check: with the approvals delegated to the spec agent, following its role ends the step `requirements` with the document in review and no approval in the log. This holds when the writer found no risk too.
4. `R4.AC4` WHEN the spec writer hands over the requirements, the system SHALL direct the orchestrator to check the stated risks and differences against the sources and the list.
   - Acceptance check: the hand-off says "none", and the text names a dependency that the manifest does not have. Following its role, the orchestrator finds the risk. The check adds risks and never removes one that the writer stated, and the orchestrator does not judge whether the text is good.
5. `R4.AC5` IF the writer or the orchestrator finds a risk or is in doubt, THEN the system SHALL direct the orchestrator to assign a round 0 on the requirements to a reviewer before their approval.
   - Acceptance check: with a scratch round, the assignment that the role gives is accepted by `bin/factory`, a round 0 with one major makes `factory approve <item> requirements` refuse, and a clean one on the corrected text lets it pass. The agent that wrote the requirements never makes this reading.
6. `R4.AC6` WHEN neither of them finds a risk or has a doubt, the system SHALL direct the orchestrator to go on to the approval without a reading of the requirements.
   - Acceptance check: with a scratch round, the requirements are approved with no round 0 and the approval names none, as today. When the approval is the spec agent's, it gives it at the start of its step `design`, as it does for a design at the start of `tasks`: the ordinary item gets no additional step.
7. `R4.AC7` WHILE a reading of the requirements is due, the system SHALL accept only a round 0 of the reviewer with no blocker and no major as its end.
   - Acceptance check: a writer that takes the risky sentence out after it was found, or that explains why the risk is small, still gets the reading, on the new text. An answer of the operator to the open question does not replace it either.
8. `R4.AC8` IF the reading is due and no reviewer can take it, THEN the system SHALL direct the orchestrator to leave the requirements in review.
   - Acceptance check: with the only reviewer busy or gone, the item waits, no approval is asked for, no other role reads in its place, and the other items go on. A lasting absence goes to the assistant as a question.
9. `R4.AC9` IF requirements were approved without a reading that was due, THEN the system SHALL direct the orchestrator to get that reading before it assigns the next phase.
   - Acceptance check: the command does not refuse such an approval, because `factory-commands#R8.AC2` stays. With a scratch round, a round 0 on the requirements is accepted after the approval, and a major in it sends the item to `fixes` and not to `design`. The corrected text goes through Walden's review again before it is approved again. Until then `factory approve` can still answer "approved" at the commit of the earlier approval (`factory-commands#R8.AC13`): the last round decides, not that answer. A clean reading leaves the approval as it is.
10. `R4.AC10` IF a risk appears after the approval of requirements that had no round 0, THEN the system SHALL direct the agent that finds it to state it in the text that ends its step.
    - Acceptance check: a design that turns out to need a new protocol says so in its hand-off, and the reviewer of the design reads the requirements for that risk in the same round 0. A finding on the requirements sends the item back to them. A risk that is found during the implementation takes the path that sends an approved specification back.
11. `R4.AC11` IF a risk of the list applies to an item that has no specification, THEN the system SHALL direct the orchestrator to have a reviewer read the statement of the item and its comparison of solutions before anyone builds it.
    - Acceptance check: a maintenance item brings a new test harness. The implementer first writes on the board what is asked, the risk and the comparison of `R3.AC2`, and builds nothing. With a scratch round, `bin/factory` accepts the steps that the role gives for this. A major of the reviewer goes back to the implementer, and a clean reading opens the implementation. There is no phase to approve. The orchestrator looks for a risk before it assigns the item, and the implementer that finds one later says so before it builds that part. `R4.AC7` and `R4.AC8` hold for this reading too. A maintenance item with no risk, such as a corrected test, goes straight to its implementation as today.

### R5 Tell one story in every text

**User Story:** As a maintainer, I want the roles, the plan and the guides to give one rule for the reading of requirements, so that an agent does not follow the old one.

#### Acceptance Criteria

1. `R5.AC1` The system SHALL say in every text about the approval of requirements or the start of a maintenance item that risky or doubtful ones are read first and the others are not.
   - Acceptance check: this holds in the roles of the spec writer, the orchestrator, the reviewer and the implementer, in the plan template, in the interview, in the guide for a running round, in `SKILL.md` and in `README.md`, wherever they speak of it today. These old sentences are gone, or say the new rule. The list is what a search of the tree found, and the design repeats the search, because other wordings of the old rule must go too:
     - spec role: "approved as soon as they are in review", and "Open the review, and approve when the approval is yours" in the step for the requirements;
     - orchestrator role: "The requirements need no reading", and "straight to an implementer, then to the reviewer" for maintenance items;
     - implementer role: "Implement and test directly, with no specification and no Walden step";
     - plan template: "The requirements are approved when they are in review", and "No specification: an implementer, then the reviewer";
     - `README.md`: "It goes to an implementer, and then to the reviewer".
2. `R5.AC2` IF a role or the plan of a new round loses the way to the list of risks, or gets one of the old sentences back, THEN the repository's checks SHALL fail and name the file.
   - Acceptance check: a copy of the tree with the pointer removed from any one of the four roles or from the plan template fails. So does a copy with one of the old sentences of `R5.AC1` put back in a role or in the plan template, each tried on its own. The unbroken tree passes.
3. `R5.AC3` The system SHALL list these rules among the practices that no round has judged yet, with the observation that will judge them.
   - Acceptance check: the entry names what a retrospective counts, such as the readings of requirements, the blockers and majors they found, and the differences found after an ordinary approval. It claims no gain in quality, time or cost.

## Non-Functional Requirements

- `NFR1` **Proportion.** An item with no risk and no new part gets no additional step, only the comparison in a text that its hand-off already has. This holds for maintenance items too. Bridges: `R1.AC3`, `R3.AC5`, `R4.AC6`, `R4.AC11`.
- `NFR2` **Offline evidence.** Every criterion can be checked with synthetic items, a scratch round and the fake Core, with no model call and no network request. For an instruction, what is checked is that the text is there, reachable and consistent, not that a live model follows it. Bridges: `R4.AC5`, `R4.AC6`, `R4.AC9`, `R4.AC11`, `R5.AC2`.
- `NFR3` **Small context.** What a role holds from its start grows by pointers and short rules, within its present limit of lines. Bridges: `R4.AC1`.

## Constraints And Dependencies

- `C1` No new runtime dependency: Go standard library, Bash 3.2, Python 3.9 for the checks (constitution, invariant 1).
- `C2` pi and Claude Code stay supported in the same way (plan of the round, "Boundaries").
- `C3` The limits of `tests/lint.sh` hold unchanged, as `slim-review#C2` asks. With `engineering-principles` the reviewer role has 67 of its 68 lines, the orchestrator 72 of 80 and the implementer 48 of 53, so the text of the reviewer replaces or joins lines and does not add several.
- `C4` The feature `engineering-principles` comes first. It gives the principles that help with these decisions. Here a principle never replaces the comparison or the reading.
- `C5` The feature `skill-discovery` comes first. It owns the states of a choice, the record of the choices about technologies and skills, and who may decide them. This feature reads those records and does not write a second one. Its requirements are approved: a revision that changes the meaning of the states changes `R1.AC2`.
- `C6` The features `verification-design` and `review-convergence` build on this one. The first decides how to weigh a harness, and the second when a review stops. Here a new system of verification is only a risk that needs a reading.
- `C7` A decision that the plan reserves to the operator stays reserved. The comparison and the reading show a difference; they do not decide it.
- `C8` Examples use synthetic names only (constitution, invariant 4).

## Open Questions

- `factory approve` cannot tell that a reading was due, so `R4.AC3` and `R4.AC5` rest on the text of the roles and on two agents. A refusal by the command would need a record of the risk in the log and a revision of `factory-commands#R8.AC2` and `factory-checks#R2.AC3`. Default: no revision now, and `R4.AC9` repairs what slipped through. The retrospective of `R5.AC3` says whether the text was enough.
- Whether an orchestrator on a mid-tier model notices a risk that the writer missed is not known. No offline check can show it. The round 0 of the design is the second net (`R1.AC6`).

## Out Of Scope

- A command, a gate, a score or a status line for the comparison or for the risks.
- A change of `factory approve`, and of when a design or a task plan is read.
- The choice of the team, of the number of reviewers and of who approves.
- Deciding which technology is right. The feature asks for a fair comparison and leaves the choice to whoever owns it.
- Changes to rounds that already exist, live model trials, and claims about quality, time or cost.
