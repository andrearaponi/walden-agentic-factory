# Borrowed skills

Procedures and principles that someone else wrote and used, adapted to the factory. A procedure holds the detail that a role would otherwise carry in its own text. A principle is a short text that helps with one kind of decision.

One procedure, `verification-design`, was written here and is no copy: its row says so.

A role names a skill by its path: `{{FACTORY}}/skills/<name>/SKILL.md`. When your role or `PLAN.md` sends you to one, read that file and follow it. Where a skill and your role disagree, your role and `PLAN.md` win: the skill was written for another way of working.

A role names its principles on one line, `**Principles.**`. Each entry is a name and its trigger, the decision that the text is for. When a decision of yours matches a trigger, read that one text, `{{FACTORY}}/skills/<name>/SKILL.md`, before you settle it. You need not read the others.

Nothing loads these skills by itself. This folder is not one of the places where an agent CLI looks for skills, so none of them is in an agent's list. An agent reads one because its role says so.

## Where they come from

pstack, in the repository `cursor/plugins` at commit `41e4009` (2026-11-24). MIT licence, © 2026 Lauren Tan: the text is in `LICENSE-pstack`. The copies are pinned to that commit, and upstream is not followed: taking a newer version is a decision, not a sync.

Each copy lost `disable-model-invocation` from its front matter. Upstream, these skills start only when a person types their command.

| Skill | From | What was changed |
| --- | --- | --- |
| `blast-radius` | `pstack/skills/blast-radius/SKILL.md` | The step that put the question to several models is gone: a worker of the factory starts no sub-agents. "Pull the PR and its commits" became the item's board, its specification and the diff of each worktree. The script that proves the fact is written outside the worktrees. The hand-back says where it goes in the item's board. The pointers to pstack's `how`, `why` and `unslop` are gone. |
| `create-verification-skill` | `pstack/skills/create-verification-skill/`, with its example map unchanged | A section "In the factory": the skill goes to `.agents/skills/verify-<app>/` in the item's worktree and is committed locally; it names no path of the factory; an instance that takes something that exists once on the machine lives inside the lock, so the skill ships a helper that runs a whole session as one command; the evidence of a run stays in the factory; the doctor tells which build is running; a checkout that does not build is reported, not repaired. Cursor's folder and slash commands are gone. The last step hands over through the item's board. A reviewer reads the proposal before the skill is generated. |
| `maintain-verification-skill` | `pstack/skills/maintain-verification-skill/SKILL.md` | A section "In the factory": the holder of the worktree edits, and a reviewer writes findings instead. The features are read one after the other, without sub-agents. `changed` ends with local commits, not with a pull request. The target is the path that PLAN.md gives. The run notes go in the item's board. A harness gap that needs a new harness stops the step first. |
| `correct` | `pstack/skills/correct/SKILL.md` | A section "In the factory": two targets, the factory of the product and a repository of the round. The factory has a ladder of its own: a script, a line under Attention, a field in a template, a sentence in a role last. The retrospective proposes: a fix of the factory is a row of the Actions table of `RETRO.md`, at the level that the factory of that product holds, and what only the skill can hold is a proposal to the skill, which a retrospective never edits. The rule table of the factory is in `references/lessons.md` of the skill. |
| `benchmark-checklist` | `pstack/skills/benchmark-checklist/SKILL.md` | A section "In the factory": it is for a criterion that states a measured number, the measurement runs through a lock, the numbers go in the item's board, and a proof names its threshold and its runs. The pointers to pstack's playbooks are gone. |
| `technical-writing` | `pstack/skills/technical-writing/SKILL.md` | Its text is unchanged, but for the slash command in its description and the path of `unslop`. The repository's template wins over its shape of a pull request. |
| `unslop` | `pstack/skills/unslop/SKILL.md` | Nothing. |
| `architect` | `pstack/skills/architect/SKILL.md` | The slash command in its description is gone. The sentence that sent a large or contested design to `arena` now says to write both shapes down with what each costs, and to name the observation that would decide. A section "In the factory" at the end: the spec agent writes the two shapes in the design and no product code, one of them extends the part that exists, a reviewer compares and writes a finding, and neither edits the product. |
| `principle-attack-the-premise` | `pstack/skills/principle-attack-the-premise/SKILL.md` | A section "In the factory" at the end: one failed correction is enough here, each defect that comes back needs the sentence and the check, or the search when a place was just missed, the one who is asked writes them, and the fix stays with its owner. The body is unchanged. |
| `principle-sequence-verifiable-units` | `pstack/skills/principle-sequence-verifiable-units/SKILL.md` | A section "In the factory" at the end: the orchestrator orders what it hands out, the spec agent orders tasks, and the dependencies in the plan stay. The body is unchanged. |
| `principle-separate-before-serializing-shared-state` | `pstack/skills/principle-separate-before-serializing-shared-state/SKILL.md` | A section "In the factory" at the end: the orchestrator gives each agent its own worktree, file or folder, the board is written through the factory command, and the lock of an exclusive resource stays. The body is unchanged. |
| `principle-subtract-before-you-add` | `pstack/skills/principle-subtract-before-you-add/SKILL.md` | A section "In the factory" at the end: the spec agent names what is removed, a reviewer writes a finding, no approved criterion or test goes, and a dependency that needs consent is still asked for. The body is unchanged. |
| `principle-make-operations-idempotent` | `pstack/skills/principle-make-operations-idempotent/SKILL.md` | A section "In the factory" at the end: the spec agent writes the answers as failure modes, each with its proof, and no product code. The body is unchanged. |
| `principle-laziness-protocol` | `pstack/skills/principle-laziness-protocol/SKILL.md` | A section "In the factory" at the end: the smallest change still meets every criterion and carries its tests. The body is unchanged. |
| `principle-fix-root-causes` | `pstack/skills/principle-fix-root-causes/SKILL.md` | A section "In the factory" at the end: the implementer fixes inside the item and notes the same fault outside it on the board, and a reviewer writes findings and changes no product code. The body is unchanged. |
| `principle-test-behavior-not-implementation` | `pstack/skills/principle-test-behavior-not-implementation/SKILL.md` | A section "In the factory" at the end: an approved proof is not rewritten on this advice, and a reviewer makes the two edits in a clone, writes a finding, and rewrites or deletes no test. The body is unchanged. |
| `principle-prove-it-works` | `pstack/skills/principle-prove-it-works/SKILL.md` | The sentence on keeping and committing the output of a check is gone. A section "In the factory" at the end: the tester writes what it saw and the command that repeats the check, writes no script, repairs nothing and commits nothing, and reports a check it cannot run as not run. |
| `principle-explain-the-number` | `pstack/skills/principle-explain-the-number/SKILL.md` | A section "In the factory" at the end: a measurement runs through the lock of its resource, the tester measures what the checklist asks and says when a number has no explanation, and an eval result is answered from the runs that exist, with no new trial or model. The body is unchanged. |
| `verification-design` | written for this factory on 2026-12-22, not from pstack | Nothing: it is no copy. |

## Principles by role

The role is the source: its line says when to read each text. This table repeats the names, for the operator's assistant, and the document check of the repository holds the two equal.

| Role | Principles |
| --- | --- |
| orchestrator | `principle-sequence-verifiable-units`, `principle-separate-before-serializing-shared-state` |
| spec | `architect`, `principle-subtract-before-you-add`, `principle-make-operations-idempotent`, `principle-sequence-verifiable-units`, `principle-attack-the-premise` |
| implementer | `principle-laziness-protocol`, `principle-fix-root-causes`, `principle-test-behavior-not-implementation`, `principle-attack-the-premise` |
| reviewer | `architect`, `principle-subtract-before-you-add`, `principle-attack-the-premise`, `principle-fix-root-causes`, `principle-test-behavior-not-implementation` |
| tester | `principle-prove-it-works`, `principle-explain-the-number` |
