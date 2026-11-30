# Borrowed skills

Procedures that someone else wrote and used, adapted to the factory. Each one holds the detail that a role would otherwise carry in its own text.

A role names a skill by its path: `{{FACTORY}}/skills/<name>/SKILL.md`. When your role or `PLAN.md` sends you to one, read that file and follow it. Where a skill and your role disagree, your role and `PLAN.md` win: the skill was written for another way of working.

Nothing loads these skills by itself. This folder is not one of the places where an agent CLI looks for skills, so none of them is in an agent's list. An agent reads one because its role says so.

## Where they come from

pstack, in the repository `cursor/plugins` at commit `41e4009` (2026-11-24). MIT licence, © 2026 Lauren Tan: the text is in `LICENSE-pstack`. The copies are pinned to that commit, and upstream is not followed: taking a newer version is a decision, not a sync.

Each copy lost `disable-model-invocation` from its front matter. Upstream, these skills start only when a person types their command.

| Skill | From | What was changed |
| --- | --- | --- |
| `blast-radius` | `pstack/skills/blast-radius/SKILL.md` | The step that put the question to several models is gone: a worker of the factory starts no sub-agents. "Pull the PR and its commits" became the item's board, its specification and the diff of each worktree. The script that proves the fact is written outside the worktrees. The hand-back says where it goes in the item's board. The pointers to pstack's `how`, `why` and `unslop` are gone. |
| `create-verification-skill` | `pstack/skills/create-verification-skill/`, with its example map unchanged | A section "In the factory": the skill goes to `.agents/skills/verify-<app>/` in the item's worktree and is committed locally; it names no path of the factory; an instance that takes something that exists once on the machine lives inside the lock, so the skill ships a helper that runs a whole session as one command; the evidence of a run stays in the factory; the doctor tells which build is running; a checkout that does not build is reported, not repaired. Cursor's folder and slash commands are gone. The last step hands over through the item's board. |
| `maintain-verification-skill` | `pstack/skills/maintain-verification-skill/SKILL.md` | A section "In the factory": the holder of the worktree edits, and a reviewer writes findings instead. The features are read one after the other, without sub-agents. `changed` ends with local commits, not with a pull request. The target is the path that PLAN.md gives. The run notes go in the item's board. |
| `correct` | `pstack/skills/correct/SKILL.md` | A section "In the factory": two targets, the factory of the product and a repository of the round. The factory has a ladder of its own: a script, a line under Attention, a field in a template, a sentence in a role last. The retrospective proposes: a fix of the factory is a row of the Actions table of `RETRO.md`, at the level that the factory of that product holds, and what only the skill can hold is a proposal to the skill, which a retrospective never edits. The rule table of the factory is in `references/lessons.md` of the skill. |
| `benchmark-checklist` | `pstack/skills/benchmark-checklist/SKILL.md` | A section "In the factory": it is for a criterion that states a measured number, the measurement runs through a lock, the numbers go in the item's board, and a proof names its threshold and its runs. The pointers to pstack's playbooks are gone. |
| `technical-writing` | `pstack/skills/technical-writing/SKILL.md` | Its text is unchanged, but for the slash command in its description and the path of `unslop`. The repository's template wins over its shape of a pull request. |
| `unslop` | `pstack/skills/unslop/SKILL.md` | Nothing. |
