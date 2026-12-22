---
walden_schema_version: v1alpha1
status: in-review
approved_at: 
last_modified: 2026-12-22T10:23:21Z
approved_fingerprint: 
---

# Requirements Document

## Introduction

<!-- assumed: phase approvals are given by the operator's assistant after an independent round 0 of each phase, requirements included (decision of the operator, 2026-12-22) -->

The setup interview decides which skills each agent of a round gets. It starts from the frameworks in the manifests of the repositories. A technology that somebody only proposed is in no manifest, so the interview can miss it. In a pilot, a proposal to use an SDK was lost before the plan was written, and a permission came back as a ban. This feature makes the interview find what the work uses, what it may use and what it demands, match skills to the CLI of each agent, and carry what the operator confirmed to the agent that does the work.

What the base has today:

- `references/interview.md` reads the manifests, looks for a skill in the repository, then among the installed ones, then on skills.sh, and asks which extra skills each role gets. It does not ask for technologies that an issue proposes, nor for needs that are no framework, such as accessibility or a data migration.
- The plan template has one line for each repository with the skills added for its frameworks. Its part for Claude Code tells an agent to load the skill that its role or the plan names, and has no such line for pi. Nothing tells the orchestrator to name these skills in an assignment, and the roles of the spec writer, the implementer and the reviewer do not mention them.
- `bin/factory agents` checks the skills column of each row and refuses a name that it does not find (`factory-agents#R2`).

What an offline preview showed on the base, with synthetic skills, a scratch home and the stand-ins of the verify skill:

| Entry in the skills column | Row on pi | Row on Claude Code |
| --- | --- | --- |
| a skill that is only in `~/.agents/skills` | accepted | refused |
| the folder name of a skill whose front matter has another name | accepted | refused |
| the front matter name of that skill | refused | accepted |
| the path of a skill inside a repository | accepted | refused |
| the path of an empty folder | accepted | refused |
| a skill that the row's own settings turn off | does not apply | accepted, with no warning |

For an accepted row, the preview on pi shows the path of each skill. On Claude Code it shows only the path of a settings file, so the operator cannot see which skill was found, or where.

These are the checks of `bin/factory`. No real CLI was started, so what pi and Claude Code load by themselves was not observed.

No approved specification owns the discovery of technologies and skills. `factory-agents#R2` owns what a row accepts and refuses, and that stays as it is. This is a new feature and not a revision.

In this document:

- a *current* technology is one that the repository already uses;
- a *candidate* technology is one that a source of the round proposes, and that the repository does not use yet;
- a *need* is a quality or a kind of work that an item demands and that is no technology, such as accessibility, a data migration or concurrency;
- a *choice* is the use of a technology, or of a skill for a technology or a need. The two are separate choices;
- the *state* of a choice is *confirmed*, *declined* or *open*. Only the operator confirms or declines.

<!-- assumed: where the plan keeps the choices, and in which existing text an assignment names them, is left to the design. The criteria say what must be readable. -->
<!-- assumed: the preview reports a doubtful skill and refuses nothing new, so that a row that starts today still starts (source: factory-agents#R2.AC2 and factory-agents#R2.AC4) -->

### Impact On Existing Contracts

| Operation | Existing contract | Proposed effect |
| --- | --- | --- |
| Qualify | `factory-herdr-core#R1.AC4` | `R3` adds the skills found for each row to the preview. It still starts nothing and changes nothing. |
| Preserve | `factory-agents#R2` | The search folders, the refusals, the settings file and the precedence of the row's own settings stay. |
| Preserve | `factory-commands#R3`, `factory-commands#R4` | A choice travels in the texts that an assignment and a hand-off already carry. |
| Preserve | `factory-setup#R2`, `factory-setup#R3`, `factory-setup#R6` | New rounds get the changed templates. A product takes them through its usual merge. |
| Preserve | `slim-review#C2` | The length limits of the roles stay. |

## Requirements

### R1 Find what the work uses, may use and demands

**User Story:** As the operator, I want the interview to show every technology and need behind the queue with its source, so that a proposal is not lost and is not mistaken for a decision.

#### Acceptance Criteria

1. `R1.AC1` WHEN the assistant prepares the interview, the system SHALL direct it to list the current technologies that each item touches, each with the file that shows it.
   - Acceptance check: for a synthetic repository with two manifests and an item that touches one of them, the list has the technologies of that item with their manifest, and not every dependency of the repository.
2. `R1.AC2` WHEN a source of an item proposes a technology that the repository does not use, the system SHALL direct the assistant to list it as a candidate, with the words of the source.
   - Acceptance check: a synthetic issue says "we could use the Acme SDK for this", and no manifest names it. The list has the Acme SDK as a candidate, with that sentence and where it is. Issues, linked documents and what the operator says all count as sources.
3. `R1.AC3` WHEN an item shows an engineering need, the system SHALL direct the assistant to list the need with the evidence in the item.
   - Acceptance check: an item that changes a form lists accessibility and points at the form. An item that only renames an internal function lists no need. A need with no evidence in the item is not listed.
4. `R1.AC4` IF a source or a manifest cannot be read, THEN the system SHALL direct the assistant to list what it would have shown as unknown.
   - Acceptance check: an issue that names a document nobody can open gives an "unknown" line that names the document, and the operator is asked about it. It does not give "no candidates".

### R2 Look for a skill in the right places

**User Story:** As the operator, I want each technology and need matched with the skill that serves it best, so that agents get useful guidance without private names leaving the machine.

#### Acceptance Criteria

1. `R2.AC1` WHEN the list of technologies and needs is ready, the system SHALL direct the assistant to look for a skill for each entry, candidates and needs included, and to stop at the first place that serves it.
   - Acceptance check: the places are, in order, the procedures and principles that come with the round, the repository, the skills installed for the CLIs of the team, and skills.sh. A need that a shipped procedure already serves leads to no search outside the machine.
2. `R2.AC2` IF the name of an entry is not public, THEN the system SHALL direct the assistant to keep it out of every search outside the machine.
   - Acceptance check: for a candidate that is an internal SDK of the operator, the assistant searches only on the machine and asks the operator whether they have a skill for it. The same holds when the assistant cannot tell whether the name is public.
3. `R2.AC3` WHEN the search ends, the system SHALL direct the assistant to show for each entry the skill found, that none was found, or that a place was not searched and why.
   - Acceptance check: "none found" and "not searched, no network" read differently in the block that opens the team round of the interview.
4. `R2.AC4` The system SHALL tell the assistant that finding a skill is no reason to adopt its technology.
   - Acceptance check: with a good skill for a candidate SDK, the interview still asks about the SDK and about the skill separately. A yes to the skill does not confirm the SDK.

### R3 Match each skill to the CLI of its agent

**User Story:** As the assistant, I want to see how each agent gets each skill on its own CLI before the start, so that a confirmed skill is really there when the work begins.

#### Acceptance Criteria

1. `R3.AC1` WHEN the assistant proposes a skill for a role, the system SHALL direct it to state how the CLI of that role gets the skill: by a name in the row, by the path of its file, or only after an installation.
   - Acceptance check: for one skill that lives in a repository, the guide leads to a path in the row or in the plan on pi, and to a path in the plan on Claude Code. For a skill that is only in `~/.agents/skills`, it leads to a name on pi and to an installation on Claude Code. An installation is a command that the operator is asked to run or approve.
2. `R3.AC2` WHEN a preview shows a row whose skills column names skills, the system SHALL show for each one the file that the row's CLI would be given or would find.
   - Acceptance check: with the same skill name in the folders of both CLIs, the preview of a pi row and that of a Claude Code row each show their own file. A name that Claude Code finds as a command shows the file of the command. This holds for `agents up --dry-run` and `agents add --dry-run`, which still write nothing.
3. `R3.AC3` IF an entry of a pi row is a path that leads to no skill text, THEN the preview SHALL say so with the entry and the agent.
   - Acceptance check: the path of an empty folder is reported. The path of a folder with a `SKILL.md` is not. The exit status is the one of today in both cases.
4. `R3.AC4` IF the row's own settings turn off a skill that its skills column names, THEN the preview SHALL say so with the skill and the agent.
   - Acceptance check: a Claude Code row that names a skill and whose settings have it as `off` is reported. The same row without that setting is not. The precedence of the row's own settings does not change.
5. `R3.AC5` WHILE the caller sets no `CLAUDE_CONFIG_DIR`, the preview of a Claude Code row with named skills SHALL say which folder was searched and that the worker reads another one if the Core server sets its own.
   - Acceptance check: without the variable the preview names the default folder and the condition. With the variable it names that folder and gives no condition, because the start passes it to the worker.
6. `R3.AC6` WHEN a role moves to the other CLI, the system SHALL direct the assistant to match its skills again before the agent starts.
   - Acceptance check: the instructions for the move say so, and say that a name can differ between the two CLIs. Following them on a skill whose folder and front matter have different names gives a row that the preview accepts on each CLI, with the name that this CLI uses.

### R4 Carry the confirmed choices to the agent that does the work

**User Story:** As an agent with a fresh context, I want the hand-off to tell me which choices the operator confirmed for this work, so that I follow them and do not turn a proposal or a refusal into a rule.

#### Acceptance Criteria

1. `R4.AC1` WHEN the interview reaches the team, the system SHALL direct the assistant to ask the operator to confirm or decline each choice.
   - Acceptance check: a choice that the operator did not answer is open. The assistant does not infer an answer from silence or from a yes to another choice.
2. `R4.AC2` WHEN the plan is written, the system SHALL direct the assistant to record each choice with its state, its source, the items it is for and, for a confirmed skill, the agents that get it and how.
   - Acceptance check: a reader who sees only the plan can tell for the Acme SDK who proposed it, whether it was confirmed, for which items, and which file holds its skill for each agent. No choice of the interview is missing from the plan.
3. `R4.AC3` IF a choice is open, THEN the system SHALL direct the agents to treat it as a question, neither required nor forbidden.
   - Acceptance check: an open candidate that needs a new dependency goes to the operator as a reserved decision when the work reaches it. The agent does not add it, and does not write that it is excluded.
4. `R4.AC4` IF the operator declined a choice, THEN the system SHALL keep the refusal to the items and the reason that the operator gave.
   - Acceptance check: "not for this item, the release is near" is recorded with that item and that reason. An agent on another item does not read it as a ban on the technology.
5. `R4.AC5` WHEN the orchestrator assigns a step that a recorded choice concerns, the system SHALL direct it to name the choice and its state in the assignment.
   - Acceptance check: a synthetic assignment is readable on the board of the item and names the technology or need, the state and, for a confirmed skill, its name or path. An assignment that no choice concerns says nothing about choices.
6. `R4.AC6` WHEN an assignment names a confirmed skill, the system SHALL direct the agent to read it before the work it is for.
   - Acceptance check: the spec writer, the implementer, the reviewer and the tester each reach this instruction from their role. It works by name and by path, on pi and on Claude Code. No agent is told to read every skill of the plan when it starts.
7. `R4.AC7` IF the agent cannot find or load the named skill, THEN the system SHALL direct it to say so on the board and not to install one.
   - Acceptance check: a note names the skill and where it was looked for. The work goes on when the plan and the specification are enough without it. Otherwise the step ends as blocked.

## Non-Functional Requirements

- `NFR1` **Small context.** An agent gets the skills confirmed for its work, not all that were found. Bridges: `R4.AC5`, `R4.AC6`.
- `NFR2` **Privacy.** No private name leaves the machine through a search. Bridges: `R2.AC2`.
- `NFR3` **Offline evidence.** Every criterion can be checked with synthetic sources, scratch homes and the fake Core, with no model call, network request or personal skill folder. For an instruction, what is checked is that the text is there, reachable and consistent, not that a live model follows it. Bridges: `R1.AC2`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R4.AC5`.

## Constraints And Dependencies

- `C1` No new runtime dependency. Go standard library, Bash 3.2, Python 3.9 for the checks.
- `C2` pi and Claude Code stay supported. A difference between them is stated, not hidden.
- `C3` The roles keep the length limits of `tests/lint.sh`.
- `C4` The feature `engineering-principles` comes first. `R2.AC1` uses the principles that it ships, and the roles are shared with it.
- `C5` The feature `launch-safety` adds the telemetry choice to the same preview and changes the same package. The design names which of the two is merged first.
- `C6` The feature `intent-and-reuse` builds on this one. It compares decisions with their sources and weighs alternatives. This feature only records the choices and carries them.
- `C7` Installing a skill and adding a dependency stay decisions of the operator.

## Open Questions

- What pi and Claude Code do by themselves with a skill whose folder and front matter have different names was not observed. The table above shows only what `bin/factory` accepts. If a CLI differs from it, the fix is a revision of `factory-agents#R2`.
- When the caller sets no `CLAUDE_CONFIG_DIR` and the Core server has one, the worker can read another folder than the one checked. This follows from the code and was not reproduced. `R3.AC5` states the limit. Whether the start can also pass the default folder without side effects on Claude Code needs a check on the real CLI. Default: state the limit only.

## Out Of Scope

- A command that detects technologies, or that searches or installs skills. For this iteration the assistant does it from the guide.
- New refusals of `agents up` and `agents add`, and changes to the folders they search.
- Deciding whether a technology is the right one.
- Skills of a Claude Code plugin, which the skills column does not reach.
- Changes to rounds that already exist, live model trials, and claims about quality, time or cost.
