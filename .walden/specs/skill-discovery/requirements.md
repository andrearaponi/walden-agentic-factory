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

These are the checks of `bin/factory`. No CLI was started. What pi does with an accepted entry was read in the skill loader of pi 1.11.0, and run on synthetic skills:

- The name that the agent sees is the one in the front matter, and the name of the folder only when the front matter has none. So a row can need `folder-name` for a skill that its agent sees as `declared-name`.
- A folder without a `SKILL.md` of its own gives every skill below it, and each Markdown file at its top that has a description.
- pi loads nothing from an empty folder, from a `SKILL.md` that has no description or whose front matter cannot be read, or from a file that is not Markdown. The preview accepts all of these with no warning.
- A skill with `disable-model-invocation: true` is loaded, but the agent does not see it in its list.

For Claude Code, the settings schema in version 2.1.355 says that `off` and `user-invocable-only` both hide a skill from the model, and that `name-only` does not. What a live session shows was not observed.

No approved specification owns the discovery of technologies and skills. `factory-agents#R2` owns what a row accepts and refuses, and that stays as it is. This is a new feature and not a revision.

In this document:

- a *current* technology is one that the repository already uses;
- a *candidate* technology is one that a source of the round proposes, and that the repository does not use yet;
- a *need* is a quality or a kind of work that an item demands and that is no technology, such as accessibility, a data migration or concurrency;
- a *choice* is the use of a candidate technology, or of a skill for a technology or a need. The two are separate choices. A current technology is a fact and not a choice. When a source proposes to replace it, the replacement is a candidate;
- the *state* of a choice is *required*, *allowed*, *declined* or *open*. Required: the work uses it. Allowed: the work may use it or leave it out. Declined: the operator said no. Open: the operator has not decided. Only the operator takes a choice out of open;
- a *confirmed* choice is one that is required or allowed.

<!-- assumed: where the plan keeps the choices, and in which existing text an assignment names them, is left to the design. The criteria say what must be readable. -->
<!-- assumed: a permission has a state of its own, because the pilot turned one into a ban, and a single "confirmed" would turn it into an obligation (source: PLAN of the round, "Why now"; round 0, finding 0.1) -->
<!-- assumed: the preview reports a doubtful skill and refuses nothing new, so that a row that starts today still starts (source: factory-agents#R2.AC2 and factory-agents#R2.AC4) -->

### Impact On Existing Contracts

| Operation | Existing contract | Proposed effect |
| --- | --- | --- |
| Qualify | `factory-herdr-core#R1.AC4` | `R3` adds the skills found for each row to the preview. It still starts nothing and changes nothing. |
| Preserve | `factory-agents#R2` | The search folders, the refusals, the settings file and the precedence of the row's own settings stay. |
| Preserve | `factory-commands#R3`, `factory-commands#R4`, `factory-commands#R7` | A choice travels in the texts that an assignment and a hand-off already carry, and its later states in the questions, answers and decisions that the board already records. |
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

1. `R3.AC1` WHEN the assistant proposes a skill for a role, the system SHALL direct it to state how the CLI of that role gets the skill: by a name in the row, by the path of its file, or, when neither is enough, after an installation.
   - Acceptance check: for one skill that lives in a repository, the guide leads to a path in the row or in the plan on pi, and to a path in the plan on Claude Code. For a skill that is only in `~/.agents/skills`, it leads to a name on pi and to a path in the plan on Claude Code. It leads to an installation only for a skill that is not on the machine, or that must be in the agent's own list, for example because every step needs it. An installation is a command that the operator is asked to run or approve.
2. `R3.AC2` WHEN a preview shows a row whose skills column names skills, the system SHALL show for each entry every skill file that it leads to, with the name that the skill declares.
   - Acceptance check: with the same skill name in the folders of both CLIs, the preview of a pi row and that of a Claude Code row each show their own file. On pi the entry `folder-name` shows its file and `declared-name`, and a folder with two skills below it shows both files. A skill that declares no name shows the name of its folder. A name that Claude Code finds as a command shows the file of the command. This holds for `agents up --dry-run` and `agents add --dry-run`, which still write nothing.
3. `R3.AC3` IF pi would load no skill from an entry of a pi row, name or path, THEN the preview SHALL say so with the entry and the agent.
   - Acceptance check: these are reported: an empty folder, a folder whose only Markdown file has no description, a `SKILL.md` with no description given by name and given by path, a `SKILL.md` with no front matter, and a `.txt` file. These are not: a folder with a good `SKILL.md`, one whose description is written on several lines, a folder with two good skills below it, and a Markdown file with a description. The exit status is the one of today in every case.
4. `R3.AC4` IF a setting or the front matter hides from the agent a skill that its row names, THEN the preview SHALL say so with the skill, the agent and the file that hides it.
   - Acceptance check: on a Claude Code row, `off` and `user-invocable-only` are each reported, in the row's own settings and in the `settings.json` of the searched folder. `name-only` and no setting are not. When both files name the skill, the row's own settings decide. `disable-model-invocation: true` in the front matter is reported on both CLIs. A `settings.json` of the searched folder that cannot be read is reported as not checked. The exit status and the precedence of today do not change.
5. `R3.AC5` WHILE the caller sets no `CLAUDE_CONFIG_DIR`, the preview of a Claude Code row with named skills SHALL say which folder was searched and that the worker reads another one if the Core server sets its own.
   - Acceptance check: without the variable the preview names the default folder and the condition. With the variable it names that folder and gives no condition, because the start passes it to the worker.
6. `R3.AC6` WHEN a role moves to the other CLI, the system SHALL direct the assistant to match its skills again before the agent starts.
   - Acceptance check: the instructions for the move say so, and say that the entry of a row can differ between the two CLIs and from the name that the agent sees. Following them on a skill whose folder and front matter have different names gives an entry that the preview accepts on each CLI: the name of the folder or a path on pi, the name in the front matter on Claude Code. Both previews show the same declared name.

### R4 Carry the confirmed choices to the agent that does the work

**User Story:** As an agent with a fresh context, I want the hand-off to tell me which choices the operator confirmed for this work, so that I follow them and do not turn a proposal, a permission or a refusal into a rule.

#### Acceptance Criteria

1. `R4.AC1` WHEN the interview presents a choice, the system SHALL direct the assistant to ask the operator whether it is required, allowed or declined.
   - Acceptance check: "you may use the Acme SDK if it fits" gives allowed. A yes that does not say whether the choice is required or allowed is asked again, not interpreted. A choice that the operator did not answer is open: nothing is inferred from silence or from a yes to another choice. The question about a candidate names the new dependency that it brings, and comes before the queue is agreed, because the answer can change an item. Nobody asks whether a Go repository may use Go.
2. `R4.AC2` WHEN the plan is written, the system SHALL direct the assistant to record each choice with its state, the operator's words, its source, the items it is for and, for a confirmed skill, the agents that get it and how.
   - Acceptance check: a reader who sees only the plan can tell for the Acme SDK who proposed it, whether it is required, allowed, declined or open, for which items, and which file holds its skill for each agent. No choice of the interview is missing from the plan.
3. `R4.AC3` IF a choice is open, THEN the system SHALL direct the agents to treat it as a question, neither required nor forbidden.
   - Acceptance check: an open candidate that needs a new dependency goes to the operator as a reserved decision when the work reaches it. The agent does not add it, and does not write that it is excluded.
4. `R4.AC4` IF the operator declined a choice, THEN the system SHALL keep the refusal to the items and the reason that the operator gave.
   - Acceptance check: "not for this item, the release is near" is recorded with that item and that reason. An agent on another item does not read it as a ban on the technology.
5. `R4.AC5` WHEN the orchestrator assigns a step that a recorded choice concerns, the system SHALL direct it to name the choice and its latest state in the assignment.
   - Acceptance check: a synthetic assignment is readable on the board of the item and names the technology or need, the state and, for a confirmed skill, the name that the agent sees or the path of its file. For the skill of `folder-name` on pi that name is `declared-name`. A skill that is hidden from the agent, or whose two names differ on Claude Code, is given by its path. A decision on the board that is later than the plan gives the state. An assignment that no choice concerns says nothing about choices.
6. `R4.AC6` WHEN an assignment names a required skill, the system SHALL direct the agent to read it before the work it is for.
   - Acceptance check: a required skill for an allowed technology is read when the work uses that technology. The spec writer, the implementer, the reviewer and the tester each reach this instruction from their role. It works by name and by path, on pi and on Claude Code. No agent is told to read every skill of the plan when it starts.
7. `R4.AC7` IF the agent cannot find or load the named skill, THEN the system SHALL direct it to say so on the board and not to install one.
   - Acceptance check: a note names the skill and where it was looked for. The work goes on when the plan and the specification are enough without it. Otherwise the step ends as blocked.
8. `R4.AC8` WHEN an assignment names a choice as allowed, the system SHALL direct the agent to decide whether to use it and to give the reason in its hand-off.
   - Acceptance check: for "you may use the Acme SDK if it fits", a hand-off that uses the SDK and one that leaves it out are both good when they give the reason. The agent does not ask the operator again, and writes the SDK neither as required nor as excluded. The permission covers the dependency that the question named, for the items it named. Any other new dependency stays a decision of the operator. The next agent finds the decision in the hand-off and does not take it again.
9. `R4.AC9` WHEN a choice appears or gets an answer during the round, the system SHALL direct its record on the board, with the facts that `R4.AC2` asks for.
   - Acceptance check: an open candidate that the operator then allows is named as allowed in the next assignment, and the question does not come back. A candidate that an agent first finds in a document during the round is recorded as open, with its source. The records are the questions, answers and decisions that the board already has.

## Non-Functional Requirements

- `NFR1` **Small context.** An agent gets the skills confirmed for its work, not all that were found. Bridges: `R4.AC5`, `R4.AC6`.
- `NFR2` **Privacy.** No private name leaves the machine through a search. Bridges: `R2.AC2`.
- `NFR3` **Offline evidence.** Every criterion can be checked with synthetic sources, scratch homes and the fake Core, with no model call, network request or personal skill folder. For an instruction, what is checked is that the text is there, reachable and consistent, not that a live model follows it. Bridges: `R1.AC2`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R4.AC5`, `R4.AC9`.

## Constraints And Dependencies

- `C1` No new runtime dependency. Go standard library, Bash 3.2, Python 3.9 for the checks.
- `C2` pi and Claude Code stay supported. A difference between them is stated, not hidden.
- `C3` The roles keep the length limits of `tests/lint.sh`.
- `C4` The feature `engineering-principles` comes first. `R2.AC1` uses the principles that it ships, and the roles are shared with it.
- `C5` The feature `launch-safety` adds the telemetry choice to the same preview and changes the same package. The design names which of the two is merged first.
- `C6` The feature `intent-and-reuse` builds on this one. It compares decisions with their sources and weighs alternatives. This feature only records the choices and carries them.
- `C7` Installing a skill and adding a dependency stay decisions of the operator. A confirmed candidate is such a decision, for the dependency and the items that the question named.
- `C8` What the preview says about pi follows the loading rules of pi 1.11.0, and a later version can change them. It does not apply the ignore files of a folder, and it does not find every error of YAML syntax that makes pi refuse a file, because that needs a parser that `C1` excludes. When two skills declare one name, pi keeps the first, and the preview shows the same name twice.
- `C9` For Claude Code the preview reads the row's own settings and the `settings.json` of the searched folder. Settings of a project or of an organization can hide a skill too, and the preview does not read them.

## Open Questions

- Which name Claude Code shows to the agent for a skill whose folder and front matter have different names was not observed. `bin/factory` accepts the one in the front matter. If Claude Code uses the other, the fix is a revision of `factory-agents#R2`. Default: `R4.AC5` gives the path of such a skill.
- That a setting in the operator's own `settings.json` still holds in a worker follows from the generated file, which has an entry only for the skills that the row does not name. It was not observed in a live session. Default: `R3.AC4` reports it.
- When the caller sets no `CLAUDE_CONFIG_DIR` and the Core server has one, the worker can read another folder than the one checked. This follows from the code and was not reproduced. `R3.AC5` states the limit. Whether the start can also pass the default folder without side effects on Claude Code needs a check on the real CLI. Default: state the limit only.

## Out Of Scope

- A command that detects technologies, or that searches or installs skills. For this iteration the assistant does it from the guide.
- New refusals of `agents up` and `agents add`, and changes to the folders they search.
- Deciding whether a technology is the right one.
- Skills of a Claude Code plugin, which the skills column does not reach.
- Changes to rounds that already exist, live model trials, and claims about quality, time or cost.
