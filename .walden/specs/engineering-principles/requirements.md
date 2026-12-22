---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-22T10:25:12Z
last_modified: 2026-12-22T10:25:12Z
approved_fingerprint: sha256:bd571ffefacabf236d0305159101ab727db3ad303d849602a5a57fbd748b853f
---

# Requirements Document

## Introduction

<!-- assumed: phase approvals are given by the operator's assistant after an independent round 0 of each phase, requirements included (decision of the operator, 2026-12-22) -->

An agent of the factory takes many small decisions that no command checks: whether to reuse something, which design to compare, whether a fix treats the cause, what a test proves. pstack has short texts about decisions of this kind, one principle in each. This feature brings a selection of them to the roles, so that an agent reads the one that fits the decision in front of it and the next reader can see what it did to that decision.

What the base has today:

- `assets/factory/skills/` holds seven procedures adapted from pstack, with their licence and a table of what was changed in each. `factory init` copies them into every new round, and an agent reads one by its path, on either CLI. This feature extends that practice and builds no second one.
- The roles name four of the seven: `blast-radius`, `benchmark-checklist`, `create-verification-skill` and `maintain-verification-skill`. No role names a principle, and no document asks an agent to record what a borrowed text changed.
- Some role rules already say what a principle says. The orchestrator's "Third round" asks for the sentence that two failed fixes assumed, as `attack-the-premise` does.
- Some of the upstream texts do not fit the factory as they are. `architect` sends a contested design to a skill that is not here, and `guard-the-context-window` sends bulk work to subagents.

No approved specification owns the borrowed procedures or the guidance of the roles on such decisions, so this is a new feature and not a revision.

*A principle* is a short text that helps with one kind of decision. *Its trigger* is the situation in which a role should read it. *The working roles* are orchestrator, spec, implementer, reviewer and tester.

<!-- assumed: Architect counts as one of the candidate principles, although upstream it is a skill (source: the queue row and the reference material of the round) -->
<!-- assumed: the record uses the existing hand-off and note texts, with no new command, event field or board section (source: the reference material of the round, which asks for the existing hand-off and not a new report). This is a choice for this iteration, not a rule against adding one later. -->
<!-- assumed: which principles are selected, and for which role, is a choice of the design. The criteria below say what a selection must satisfy. -->

### Impact On Existing Contracts

| Operation | Existing contract | Proposed effect |
| --- | --- | --- |
| Preserve | `factory-setup#R2`, `factory-setup#R3`, `factory-setup#R6` | New rounds get the texts with the other templates. An existing round keeps its files, and a product takes the change through its usual merge. |
| Preserve | `factory-commands#R4`, `factory-commands#R6`, `board-views#R3` | A record of a decision travels in the texts that closing a step, submitting a review and writing a note already carry. |
| Preserve | `factory-agents#R2` | The skills column of the team stays as it is. A principle is not a skill that a CLI has to find. |
| Preserve | `slim-review#R1`, `slim-review#C1`, `slim-review#C2` | Review depth, evidence rules and the length limits of the roles stay. |

## Requirements

### R1 Offer a principle at the decision it is for

**User Story:** As an agent with one role, I want to know which principle fits the decision I am taking, so that I read one short text when it helps and nothing when it does not.

#### Acceptance Criteria

1. `R1.AC1` The system SHALL give each working role the principles selected for it, each with its trigger.
   - Acceptance check: starting from the instructions of each of the five roles in a newly made round, a reader reaches the entries of that role. Each trigger describes a decision that this role takes. "Always" or "at the start of every item" is not a trigger. The monitor, which takes no work, has no entry.
2. `R1.AC2` WHEN a decision matches a trigger of its role, the system SHALL direct the agent to read that principle before it settles the decision.
   - Acceptance check: the instruction leads to one readable file inside the round folder, by a path that works on pi and on Claude Code with no skill installed. It does not send the agent to the texts of the other entries.
3. `R1.AC3` WHILE no trigger matches, the system SHALL leave the reading of principles optional.
   - Acceptance check: no role, plan or template tells an agent to read a principle, or the whole set, when it starts or when it takes an item. None forbids an agent to read one that it finds useful.
4. `R1.AC4` IF an entry of a role names a principle that is not shipped, or has no trigger, THEN the repository's document check SHALL fail with a line that names the role and the entry.
   - Acceptance check: a copy of the tree with an unknown principle fails, and so does a copy with an entry whose trigger was removed. Each failure names its role and its entry. The unbroken tree passes.

### R2 Show what a principle did to a decision

**User Story:** As the next reader of an item, I want to see which decision a principle changed and on what evidence, so that I can judge the decision and not the name of the principle.

#### Acceptance Criteria

1. `R2.AC1` WHEN the holder of a step applies a principle to a decision, the system SHALL direct the holder to record its effect in the hand-off that ends the step.
   - Acceptance check: the record names the principle, the decision, the option taken, whether the principle changed it or left it as it was and why, and the smallest observation that supports it. Spec, implementer, reviewer and tester each close a step of their own with a synthetic record, and it is readable on the board of the item, or of the round step for the tester. No separate report is asked for.
2. `R2.AC2` WHILE no principle was applied, the system SHALL ask for no record about principles.
   - Acceptance check: the instructions say that nothing is owed in that case. A step closed without any mention of a principle is accepted as it is today.
3. `R2.AC3` IF a hand-off or a note names a principle without the decision and the observation, THEN the system SHALL direct the reviewer to give that mention no weight as evidence.
   - Acceptance check: of two synthetic hand-offs for the same decision, the one that says only "applied subtract-before-you-add" supports nothing, and the one with the option and the observation can be checked. The missing record is not by itself a blocker or a major: the reviewer judges the decision by the usual rules.
4. `R2.AC4` WHEN the orchestrator applies a principle to a decision, the system SHALL direct it to record the effect in a note on the board that the decision concerns.
   - Acceptance check: the orchestrator assigns steps and normally holds none, so it has no closing hand-off. While another agent holds the step of the item, a synthetic record that the orchestrator writes as a note is accepted and readable on the board of the item, with the same content as in `R2.AC1`. A record about no single item, such as the order of the queue, is readable on the status board of the round. The orchestrator does not assign itself a step to write it.

### R3 Keep the principles below the rules of the factory

**User Story:** As the operator, I want borrowed advice to inform decisions without changing who may take them, so that a principle never removes a check, a permission or a question of mine.

#### Acceptance Criteria

1. `R3.AC1` IF a principle disagrees with the plan, the role, the approved specification or the rules of the repository, THEN the system SHALL direct the agent to follow those instead of the principle.
   - Acceptance check: two examples hold when read against the instructions. Advice to make the smallest change does not drop an approved test or criterion. Advice to add nothing does not turn a dependency that needs the operator's consent into a forbidden one: the question still goes to the operator.
2. `R3.AC2` The system SHALL ship principle texts that ask the agent for nothing beyond its own session and role.
   - Acceptance check: no shipped principle tells its reader to start or instruct another agent, to run several models, or to install something. Where the upstream text did, as `architect`, `guard-the-context-window` and `build-the-lever` do, the shipped text gives a step that the agent does alone, or leaves the step out. A spec writer or a reviewer is not told to write product code.
3. `R3.AC3` IF a shipped principle sends its reader to a file or a skill that is not shipped, THEN the repository's document check SHALL fail with a line that names the principle and the missing target.
   - Acceptance check: the check recognises a relative link, a path `skills/<name>/SKILL.md`, and a name in bold or in code followed by the word "skill". One broken copy for each of these forms, each with a different missing name, fails and names the principle and the target. The unbroken tree passes, with a reference to a skill that is shipped.

### R4 Keep the attribution

**User Story:** As the author of a borrowed text, I want every copy to say where it comes from and what was changed, so that my work stays credited and my licence is respected.

#### Acceptance Criteria

1. `R4.AC1` The system SHALL state for each shipped principle its upstream path, the upstream commit, the copyright holder, the licence and what was changed.
   - Acceptance check: a reader who compares a shipped text with the upstream text at that commit finds every difference covered by the statement. "Nothing" is stated for an unchanged text.
2. `R4.AC2` WHEN `factory init` creates a round, the system SHALL place the licence text and those statements in the round folder with the principles.
   - Acceptance check: a round made from the candidate, with no access to the repository, holds the principles, their statements and the full MIT text with its copyright line.
3. `R4.AC3` IF a shipped principle has no such statement, THEN the repository's document check SHALL fail with a line that names the principle.
   - Acceptance check: a copy of the tree with one statement removed fails and names that principle. The unbroken tree passes.

### R5 Say what is adopted and what is not yet known

**User Story:** As a maintainer, I want the adoption written down as a trial with its measure, so that a later round can keep, change or drop each part on evidence.

#### Acceptance Criteria

1. `R5.AC1` The system SHALL list the adoption among the practices that no round has judged yet, with the observation that will judge it.
   - Acceptance check: the entry names what a retrospective counts, such as the recorded decisions that a principle changed and those it left as they were. It claims no gain in quality, time or cost.
2. `R5.AC2` The system SHALL show the operator's assistant which principles each role has.
   - Acceptance check: the assistant's guide leads to one list by role, which holds every entry of every working role.
3. `R5.AC3` IF that list and the entries of a role differ, THEN the repository's document check SHALL fail with a line that names the role and the entry.
   - Acceptance check: a copy of the tree with an entry added only to a role fails, and so does a copy with an entry added only to the list. The unbroken tree passes.

## Non-Functional Requirements

- `NFR1` **Small context.** What a role holds from its start grows by its entries, never by the text of a principle, and the roles keep their present limits of lines. Bridges: `R1.AC2`, `R1.AC3`.
- `NFR2` **Offline evidence.** Every criterion can be checked without a model call, a network request or a personal session, with one exception. Whether a statement of `R4.AC1` covers every difference is a comparison with the upstream texts at the commit of `C4`, which the repository does not hold: whoever makes it needs a copy of them. Bridges: `R1.AC4`, `R2.AC1`, `R2.AC4`, `R3.AC3`, `R4.AC2`, `R4.AC3`, `R5.AC3`.
- `NFR3` **Readable text.** What is added follows the repository's own writing rules and uses synthetic examples only. Bridges: `R2.AC1`, `R5.AC1`.

## Constraints And Dependencies

- `C1` No new runtime dependency. Bash 3.2 and Python 3.9 for the checks, the Go standard library for anything in Go.
- `C2` pi and Claude Code stay supported in the same way.
- `C3` The limits of `tests/lint.sh` hold unchanged, as `slim-review#C2` asks: 80 lines for orchestrator, 53 for spec, 53 for implementer, 68 for reviewer, 61 for tester. The reviewer has 3 lines left and the implementer 7.
- `C4` The upstream source is `cursor/plugins` at commit `41e4009`, the commit that the borrowed procedures are already pinned to. Taking a newer one is a separate decision.
- `C5` The features `skill-discovery`, `intent-and-reuse`, `verification-design` and `review-convergence` build on this one, and may change some of the same roles. This feature gives them principles to cite. It does not define their rules.

## Open Questions

- Whether a principle improves the decisions of a live model is not known. The offline checks show that the right text is offered, that its effect can be recorded and that its limits are stated. Only a later round can judge the effect, as `R5.AC1` asks.

## Out Of Scope

- Installing pstack or any other plugin, and following its upstream.
- Shipping every principle. One without a decision of a role to serve stays out, and can be added later.
- Principles for the operator's assistant and for the monitor.
- For this iteration, a command, a gate or a status line that counts or enforces the records.
- Changes to the orchestrator's "Third round" rule, to when a review stops, to when requirements need an independent reading, and to how skills are discovered.
- Changes to rounds that already exist.
- Live model trials, and claims about quality, time, tokens or cost.
