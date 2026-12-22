---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-22T13:45:09Z
last_modified: 2026-12-22T13:45:09Z
approved_fingerprint: sha256:6b311fce04449d67628715604d227093526a9b0cf0762e75e7561a05edd443b3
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
- pi loads nothing from an empty folder, from a `SKILL.md` that has no description or whose front matter cannot be read, or from a file that is not Markdown. A folder whose own `SKILL.md` has no description hides the good skills below it, and pi does not enter folders whose name starts with a dot. The preview accepts all of these with no warning.
- When two different files declare one name, pi keeps the first and drops the second, also when the second is one of several skills in a folder. The same file reached twice through a link is no such case.
- A skill with `disable-model-invocation: true` is loaded, but the agent does not see it in its list.

For Claude Code, the settings schema in version 2.1.355 says that `off` and `user-invocable-only` both hide a skill from the model, and that `name-only` does not. What a live session shows was not observed.

No approved specification owns the discovery of technologies and skills. `factory-agents#R2` owns what a row accepts and refuses, and that stays as it is. This is a new feature and not a revision.

In this document:

- a *current* technology is one that the repository already uses;
- a *candidate* technology is one that a source of the round proposes and that the repository does not use yet. An upgrade or a replacement of a current technology that a source proposes is a candidate too;
- a *need* is a quality or a kind of work that an item demands and that is no technology, such as accessibility, a data migration or concurrency;
- a *choice* is the use of a candidate technology, or of a skill for a technology or a need. The two are separate choices. A current technology, in the version in use, is a fact and not a choice. So is a procedure or a principle that comes with the round: its role or its trigger says when it is read;
- the *state* of a choice is *required*, *allowed*, *declined* or *open*. Required: the work uses it. Allowed: the work may use it or leave it out. Declined: the operator said no. Open: the operator has not decided. Only an answer of the operator changes a state. What an agent does with a choice never does;
- a *confirmed* choice is one that is required or allowed.

Who may go without a confirmed choice, and for whom that holds:

| Choice | Who may go without it | For whom that holds |
| --- | --- | --- |
| required, technology or skill | only the operator | the items and agents that the answer names |
| allowed technology | the agent that settles the approach of the item: the spec writer in the design, or the implementer when the item has no specification | that item |
| allowed skill | each agent that gets it | its own work |

<!-- assumed: where the plan keeps the choices, and in which existing text an assignment names them, is left to the design. The criteria say what must be readable. -->
<!-- assumed: a permission has a state of its own, because the pilot turned one into a ban, and a single "confirmed" would turn it into an obligation (source: PLAN of the round, "Why now"; round 0, finding 0.1) -->
<!-- assumed: an allowed technology is decided once for an item, because the item has one design, and an allowed skill by each agent, because each reads it for its own work (source: round 0, finding 0.9) -->
<!-- assumed: the preview reports a doubtful skill and refuses nothing new, so that a row that starts today still starts (source: factory-agents#R2.AC2 and factory-agents#R2.AC4) -->

### Impact On Existing Contracts

| Operation | Existing contract | Proposed effect |
| --- | --- | --- |
| Qualify | `factory-herdr-core#R1.AC4` | `R3` adds the skills found for each row to the preview. It still starts nothing and changes nothing. |
| Preserve | `factory-agents#R2` | The search folders, the refusals, the settings file and the precedence of the row's own settings stay. |
| Preserve | `factory-commands#R2` | Only the orchestrator records a question, and only the assistant an answer or a decision. |
| Preserve | `factory-commands#R3`, `factory-commands#R4`, `factory-commands#R7` | A choice travels in the texts that an assignment and a hand-off already carry, and its later states in the questions, answers and decisions that the board already records. |
| Preserve | `factory-setup#R2`, `factory-setup#R3`, `factory-setup#R6` | New rounds get the changed templates. A product takes them through its usual merge. |
| Preserve | `slim-review#C2` | The length limits of the roles stay. |

## Requirements

### R1 Find what the work uses, may use and demands

**User Story:** As the operator, I want the interview to show every technology and need behind the queue with its source, so that a proposal is not lost and is not mistaken for a decision.

#### Acceptance Criteria

1. `R1.AC1` WHEN the assistant prepares the interview, or an item joins during the round, the system SHALL direct it to list the current technologies that each item touches, each with the file that shows it.
   - Acceptance check: for a synthetic repository with two manifests and an item that touches one of them, the list has the technologies of that item with their manifest, and not every dependency of the repository.
2. `R1.AC2` WHEN a source of an item proposes a candidate technology, the system SHALL direct the assistant to list it with the words of the source.
   - Acceptance check: a synthetic issue says "we could use the Acme SDK for this", and no manifest names it. The list has the Acme SDK as a candidate, with that sentence and where it is. An issue that says "we could move to version 6 of this driver" gives the upgrade as a candidate, and the version in use stays a fact. Issues, linked documents and what the operator says all count as sources.
3. `R1.AC3` WHEN an item shows an engineering need, the system SHALL direct the assistant to list the need with the evidence in the item.
   - Acceptance check: an item that changes a form lists accessibility and points at the form. An item that only renames an internal function lists no need. A need with no evidence in the item is not listed.
4. `R1.AC4` IF a source or a manifest cannot be read, THEN the system SHALL direct the assistant to list what it would have shown as unknown.
   - Acceptance check: an issue that names a document nobody can open gives an "unknown" line that names the document, and the operator is asked about it. It does not give "no candidates".

### R2 Look for a skill in the right places

**User Story:** As the operator, I want each technology and need matched with the skill that serves it best, so that agents get useful guidance without private names leaving the machine.

#### Acceptance Criteria

1. `R2.AC1` WHEN the list of technologies and needs is ready, the system SHALL direct the assistant to look for a skill for each entry, candidates and needs included, and to stop at the first place that serves it.
   - Acceptance check: the places are, in order, the repository, the skills installed for the CLIs of the team, and skills.sh. A need that a procedure or a principle of the round already serves is still looked up in the first two places, and leads to no search outside the machine.
2. `R2.AC2` IF the name of an entry is not public, THEN the system SHALL direct the assistant to keep it out of every search outside the machine.
   - Acceptance check: for a candidate that is an internal SDK of the operator, the assistant searches only on the machine and asks the operator whether they have a skill for it. The same holds when the assistant cannot tell whether the name is public.
3. `R2.AC3` WHEN the search ends, the system SHALL direct the assistant to show for each entry the skill found, that none was found, or that a place was not searched and why.
   - Acceptance check: "none found" and "not searched, no network" read differently in what the operator is shown: the block that opens the team round of the interview or, for an item that joins during the round, the message about that item. A procedure or a principle of the round that serves the entry is shown as a fact, and nobody asks the operator whether it is required, allowed or declined.
4. `R2.AC4` The system SHALL tell the assistant that finding a skill is no reason to adopt its technology.
   - Acceptance check: with a good skill for a candidate SDK, the interview still asks about the SDK and about the skill separately. A yes to the skill does not confirm the SDK.

### R3 Match each skill to the CLI of its agent

**User Story:** As the assistant, I want to see how each agent gets each skill on its own CLI before the start, so that a confirmed skill is really there when the work begins.

#### Acceptance Criteria

1. `R3.AC1` WHEN the assistant proposes a skill for a role, the system SHALL direct it to state how the CLI of that role gets the skill: by a name in the row, by the path of its file, or, when neither is enough, after an installation.
   - Acceptance check: for one skill that lives in a repository, the guide leads to a path in the row or in the plan on pi, and to a path in the plan on Claude Code. For a skill that is only in `~/.agents/skills`, it leads to a name on pi and to a path in the plan on Claude Code. It leads to an installation only for a skill that is not on the machine, or that must be in the agent's own list, for example because every step needs it. An installation is a command that the operator is asked to run or approve.
2. `R3.AC2` WHEN a preview shows a row whose skills column names skills, the system SHALL show for each entry every skill file that it gives, with the name that the skill declares.
   - Acceptance check: with the same skill name in the folders of both CLIs, the preview of a pi row and that of a Claude Code row each show their own file. On pi the entry `folder-name` shows its file and `declared-name`, and a folder with two skills below it shows both files. A file that pi would not reach from the entry is not shown. A skill that declares no name shows the name of its folder. A name that Claude Code finds as a command shows the file of the command. This holds for `agents up --dry-run` and `agents add --dry-run`, which still write nothing.
3. `R3.AC3` IF pi would load no skill from an entry of a pi row, name or path, or would drop one for an earlier skill with the same name, THEN the preview SHALL say so with the entry and the agent.
   - Acceptance check: these are reported: an empty folder, a folder whose only Markdown file has no description, a `SKILL.md` with no description given by name and given by path, a `SKILL.md` with no front matter, a `.txt` file, a folder whose own `SKILL.md` has no description and that has a good skill below it, and a repository whose only skills are in `.agents/skills`. With two entries whose skills declare one name, the second is reported with the file that comes first, in both orders. So is a folder with two skills when only one of them has a name already taken, and its other skill is still shown. These are not: a folder with a good `SKILL.md`, one whose description is written on several lines, a folder with two good skills below it, a Markdown file with a description, and two entries that lead to one file through a link. The exit status is the one of today in every case.
4. `R3.AC4` IF a setting or the front matter hides from the agent a skill that its row names, THEN the preview SHALL say so with the skill, the agent and the file that hides it.
   - Acceptance check: on a Claude Code row, `off` and `user-invocable-only` are each reported, in the row's own settings and in the `settings.json` of the searched folder. `name-only` and no setting are not. A setting counts under the name of the folder and under the declared name, and the report gives the name it found: for the entry `declared-name`, `"folder-name": "off"` is reported. When both files have the same name, the row's own settings decide between the two. No setting undoes the mark of the author: `disable-model-invocation: true` in the front matter is reported on both CLIs, also with an `on` in the row's own settings. A searched folder with no `settings.json` has no setting, and nothing is reported. A `settings.json` that is there and cannot be read, or is not valid JSON, is reported as not checked. The exit status and the precedence of today do not change.
5. `R3.AC5` WHILE the caller sets no `CLAUDE_CONFIG_DIR`, the preview of a Claude Code row with named skills SHALL say which folder was searched and that the worker reads another one if the Core server sets its own.
   - Acceptance check: without the variable the preview names the default folder and the condition. With the variable it names that folder and gives no condition, because the start passes it to the worker.
6. `R3.AC6` WHEN a role moves to the other CLI, the system SHALL direct the assistant to match its skills again before the agent starts.
   - Acceptance check: the instructions for the move say so, and say that the entry of a row can differ between the two CLIs and from the name that the agent sees. Following them on a skill whose folder and front matter have different names gives an entry that the preview accepts on each CLI: the name of the folder or a path on pi, the name in the front matter on Claude Code. Both previews show the same declared name.
7. `R3.AC7` WHEN a preview reports an entry, the system SHALL direct the assistant to settle it before the agent starts.
   - Acceptance check: an entry that gives nothing is corrected, or its skill is given by a path in the plan, and the next preview has no report for it. A hidden skill is settled by the answer of `R3.AC8`: a preview that has become silent does not settle it, and one that still reports it after the answer does not open it again. When no way is left to give the agent a confirmed skill, the operator is asked: the assistant does not take the skill out of the row or the plan by itself. While an answer is missing, a required skill that the agent's work needs holds the start of that agent. An allowed one holds no start: it is left out for that agent only, and the choice keeps its state. A settings file reported as not checked is named to the operator.
8. `R3.AC8` IF a setting or the front matter hides a confirmed skill from its agent, THEN the system SHALL direct the assistant to ask the operator before the agent gets that skill in a way that goes around the mark.
   - Acceptance check: for `disable-model-invocation: true`, which the author of the skill wrote, and for an `off` or a `user-invocable-only` in the operator's `settings.json`, the question names the file and the mark, and asks what to do without the skill if the answer is no. For both marks it comes before a path in the plan. For a mark in the settings it also comes before an `on` in the row's own settings: after that `on` the preview has no report, and this is not a yes. For the mark of the author an `on` is no way, because it does not undo that mark (`R3.AC4`), and the question does not offer it. A yes from before the mark was known covers the use of the skill and not a way around the mark. So the choice keeps its state, required or allowed, and only the way to give the skill waits for the answer. Take one hidden skill and no answer yet. Required, and the agent's work needs it: the agent is not started or, when it already runs, ends its step as blocked (`R4.AC10`). Allowed: the agent starts and goes on without it, and nothing changes for an agent whose CLI shows it. The operator can also remove the mark. The same holds for a skill that the plan gives by path and that no row names. The preview does not show it, so the assistant reads its front matter and, for an agent on Claude Code, looks for both its names in the `settings.json` of the searched folder. A mark there leads to the question, also when the row's own settings have an `on` that no answer covers, and a file that cannot be read is named to the operator. The `off` that the start itself writes for each installed skill that a row does not name is no mark, and leads to none.

### R4 Carry the confirmed choices to the agent that does the work

**User Story:** As an agent with a fresh context, I want the hand-off to tell me which choices the operator confirmed for this work, so that I follow them and do not turn a proposal, a permission or a refusal into a rule.

#### Acceptance Criteria

1. `R4.AC1` WHEN the interview or a question of the round presents a choice, the system SHALL direct the assistant to ask the operator whether it is required, allowed or declined.
   - Acceptance check: "you may use the Acme SDK if it fits" gives allowed. A yes that does not say whether the choice is required or allowed is asked again, not interpreted, in the interview and during the round alike: for the state of a choice, the advice of `references/running.md` to say how an ambiguous answer was read is not enough. A choice that the operator did not answer is open: nothing is inferred from silence or from a yes to another choice. The question about a candidate names the dependency that it adds or upgrades. In the interview it comes before the queue is agreed, because the answer can change an item. Nobody asks whether a Go repository may use Go.
2. `R4.AC2` WHEN the plan is written, the system SHALL direct the assistant to record each choice with its state, the operator's words, its source, the items it is for and, for a confirmed skill, the agents that get it and how.
   - Acceptance check: a reader who sees only the plan can tell for the Acme SDK who proposed it, whether it is required, allowed, declined or open, for which items, and which file holds its skill for each agent. For a skill allowed to three agents, the plan names the three. No choice of the interview is missing from the plan.
3. `R4.AC3` IF a choice is open, THEN the system SHALL direct the agents to treat it as a question, neither required nor forbidden.
   - Acceptance check: an open candidate that adds or upgrades a dependency goes to the operator as a reserved decision when the work reaches it. The agent does not add it, and does not write that it is excluded.
4. `R4.AC4` IF the operator declined a choice, THEN the system SHALL keep the refusal to the items and the reason that the operator gave.
   - Acceptance check: "not for this item, the release is near" is recorded with that item and that reason. An agent on another item does not read it as a ban on the technology. A plain no is recorded for the items that the question named, with no reason added.
5. `R4.AC5` WHEN the orchestrator assigns a step that a recorded choice concerns, the system SHALL direct it to name the choice and its latest state in the assignment.
   - Acceptance check: a synthetic assignment is readable on the board of the item and names the technology or need, the state and, for a confirmed skill, the name that the agent sees or the path of its file. For the skill of `folder-name` on pi that name is `declared-name`. A skill whose two names differ on Claude Code is given by its path, and so is a hidden one after a yes to that way (`R3.AC8`). Before the answer, the assignment names the hidden skill with its state and says that the way to get it waits for the operator, with no path. After a no, it names the skill with its state and gives what the operator said to do without it, again with no path: with "no, use the checklist of the repository", an agent that gets the required skill finds that instruction in its assignment and does not end its step as blocked. No assignment gives a path that the operator refused, or one where the skill is not. An answer or a decision of the operator that is later than the plan gives the state. What an agent did with the choice does not: when the spec writer left out a skill that is allowed to three agents, the assignments of the other two still name it as allowed. For an allowed technology that the item has already settled, the assignment also names that decision. An assignment that no choice concerns says nothing about choices.
6. `R4.AC6` WHEN an assignment names a required skill, the system SHALL direct the agent to read it before the work it is for.
   - Acceptance check: a required skill for an allowed technology is read when the work uses that technology. The spec writer, the implementer, the reviewer and the tester each reach this instruction from their role. It works by name and by path, on pi and on Claude Code. No agent is told to read every skill of the plan when it starts.
7. `R4.AC7` IF the agent cannot find or load a skill that its assignment names, THEN the system SHALL direct it to say so on the board and not to install one.
   - Acceptance check: the text names the skill and where it was looked for. For an allowed skill it is a note, and the agent goes on without it, for its own work only. For a required skill it is the reason of `R4.AC10`.
8. `R4.AC8` WHEN an assignment names an allowed choice that is the agent's to decide, the system SHALL direct it to decide whether to use it and to give the reason in its hand-off.
   - Acceptance check: for "you may use the Acme SDK if it fits", a hand-off that uses the SDK and one that leaves it out are both good when they give the reason. The agent does not ask the operator again, and writes the SDK neither as required nor as excluded. The permission covers the dependency that the question named, for the items it named. Any other dependency to add or upgrade stays a decision of the operator. The implementer finds the decision on the SDK in the design and does not take it again. A skill is different: when the spec writer leaves out a skill that is allowed to three agents, the implementer still decides for its own work and can read it, and so can the reviewer.
9. `R4.AC9` WHEN a choice appears or gets an answer during the round, the system SHALL direct its record on the board, with the facts that `R4.AC2` asks for.
   - Acceptance check: an open candidate that the operator then allows is named as allowed in the next assignment, and the question does not come back. The orchestrator records a new candidate as an open question, with its source. The assistant records the operator's answer, with the state and the operator's words. The records are the questions, answers and decisions that the board already has, and no other role is told to write one, because the commands refuse it.
10. `R4.AC10` IF an agent cannot follow a required choice, THEN the system SHALL direct it to end its step as blocked, unless the operator already said what to do without it.
    - Acceptance check: an implementer that cannot load a required skill ends the step as blocked with the skill in the reason, and the orchestrator's next `wait` returns it. A note alone does not pass, because it wakes nobody. The choice stays required in the next assignment until the operator answers. The same holds for a required technology that the design cannot use, and for a required skill that is hidden while the question of `R3.AC8` has no answer. When the operator said "go on if it is missing", the agent writes a note and goes on. A required skill for an allowed technology blocks nothing when the work does not use that technology.
11. `R4.AC11` WHEN an agent finds during its step a candidate that neither the plan nor the board has, the system SHALL direct it to report the candidate with its source in the text that ends the step.
    - Acceptance check: a spec writer that reads "we could use the Acme SDK" in a linked document closes the step with that sentence and where it is, or ends the step as blocked when it cannot go on without an answer. The reviewer writes it in the round that it submits. A note alone does not pass. The agent does not treat the candidate as confirmed or declined.
12. `R4.AC12` WHEN the plan is written, or an item joins during the round, the system SHALL direct the assistant to record in the plan for each item its needs with their evidence, and each source that is still unknown.
    - Acceptance check: a reader who sees only the plan finds accessibility with the form that shows it, also when no skill was found for it, and the document that nobody could open as unknown. The plan does not read as "no candidates" for that item. For an item that joins during the round, the same reader finds the same facts in the plan before the first step of the item is assigned.

## Non-Functional Requirements

- `NFR1` **Small context.** An agent gets the skills confirmed for its work, not all that were found. Bridges: `R4.AC5`, `R4.AC6`.
- `NFR2` **Privacy.** No private name leaves the machine through a search. Bridges: `R2.AC2`.
- `NFR3` **Offline evidence.** Every criterion can be checked with synthetic sources, scratch homes and the fake Core, with no model call, network request or personal skill folder. For an instruction, what is checked is that the text is there, reachable and consistent, not that a live model follows it. Bridges: `R1.AC2`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R4.AC5`, `R4.AC8`, `R4.AC9`, `R4.AC10`.

## Constraints And Dependencies

- `C1` No new runtime dependency. Go standard library, Bash 3.2, Python 3.9 for the checks.
- `C2` pi and Claude Code stay supported. A difference between them is stated, not hidden.
- `C3` The roles keep the length limits of `tests/lint.sh`.
- `C4` The feature `engineering-principles` comes first. `R2.AC1` and `R2.AC3` count the principles that it ships as facts, its triggers still say when an agent reads one, and the roles are shared with it.
- `C5` The feature `launch-safety` adds the telemetry choice to the same preview and changes the same package. The design names which of the two is merged first.
- `C6` The feature `intent-and-reuse` builds on this one. It compares decisions with their sources and weighs alternatives. This feature only records the choices and carries them.
- `C7` Installing a skill and adding or upgrading a dependency stay decisions of the operator. A confirmed candidate is such a decision, for the dependency and the items that the question named.
- `C8` What the preview says about pi follows the loading rules of pi 1.11.0, and a later version can change them. It does not apply the ignore files of a folder, and it does not find every error of YAML syntax that makes pi refuse a file, because that needs a parser that `C1` excludes. It compares the names of the skills column only, and not those of a `--skill` option in the row's own arguments.
- `C9` For Claude Code the preview reads the row's own settings and the `settings.json` of the searched folder. Settings of a project or of an organization can hide a skill too, and the preview does not read them.

## Open Questions

- Which name Claude Code shows to the agent for a skill whose folder and front matter have different names was not observed. `bin/factory` accepts the one in the front matter, and writes `off` under it for a skill that the row does not name. A text inside version 2.1.355 says that its `skills` option takes "the skill's canonical name — the directory name, or 'plugin:skill'", and another that "Display names and aliases do not match". Both are about that option and not about `skillOverrides`, so they make the other name more likely and prove nothing here. If Claude Code uses the name of the folder, the fix is a revision of `factory-agents#R2`. Default: `R4.AC5` gives the path of such a skill, and `R3.AC4` looks for a setting under both names.
- That a setting in the operator's own `settings.json` still holds in a worker follows from the generated file, which has an entry only for the skills that the row does not name. It was not observed in a live session. Default: `R3.AC4` reports it.
- When the caller sets no `CLAUDE_CONFIG_DIR` and the Core server has one, the worker can read another folder than the one checked. This follows from the code and was not reproduced. `R3.AC5` states the limit. Whether the start can also pass the default folder without side effects on Claude Code needs a check on the real CLI. Default: state the limit only.

## Out Of Scope

- A command that detects technologies, or that searches or installs skills. For this iteration the assistant does it from the guide.
- New refusals of `agents up` and `agents add`, and changes to the folders they search.
- Deciding whether a technology is the right one.
- Skills of a Claude Code plugin, which the skills column does not reach.
- Changes to rounds that already exist, live model trials, and claims about quality, time or cost.
