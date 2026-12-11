---
name: correct
description: "Find the mistakes agents keep repeating in this repo and make each one impossible. Try architecture first, then types, then a lint whose error names the fix, then a test, and write docs last. Prove each check fails on a real past mistake. Repeat this each time the operator corrects you."
---

# Correct

The operator keeps correcting agents in this repo for the same mistakes. Change the repo so the next agent can't make them.

Assume every contributor is an agent that sees only the files it opened, copies the nearest example, and takes the shortest path that compiles. Design the repo so a change that looks right from one file is right for the whole repo.

## In the factory

The retrospective uses this skill, and it has two targets. Say for each mistake class which one it belongs to.

- **The factory of this product:** how the round was run. Its mistakes are in the signals of `RETRO.md`, in the log and the decisions of `board/STATUS.md`, and in the boards. Its levels are those of "The factory's ladder" below. A fix is a change to this factory: its plan, its hooks, a script of its own.
- **A repository of the round.** Its mistakes are in its commits, its reverts and its review rounds. Its levels are those of "Fix each class at the highest level that works". A fix is a maintenance item proposed for the next round, and a `walden lesson log` in that repository.

The retrospective proposes, and the operator decides. It changes no repository, and it never edits the skill that the factory was made from: not its repository, and not the installed copy.

### The factory's ladder

1. **A command that does it, or refuses it.** `bin/factory worktree` refuses a branch name that is in use. `bin/factory lock` exits 76 on a resource that was left dirty.
2. **A line under Attention in `bin/factory status`,** for what a command can see and cannot prevent: a worktree that moved after its review, a factory where nobody works.
3. **A field in a template:** of the board, of `PLAN.md`, of `RETRO.md`. An empty field is seen. A missing sentence is not.
4. **A sentence in a role, last.** Nothing fails when an agent skips it, and a role has a limit of lines: a sentence that goes in pushes another one out.

The scripts of `bin/` come from the skill: a change to one of them is a change to the skill, and the next update of the scripts takes it away. The templates and the roles of this folder are copies, and a change to one holds for this factory alone. So a fix has two parts:

- **In this factory,** the highest level that it holds by itself: a hook of an exclusive resource, a check in `checks/` that `bin/factory status` or `bin/factory preflight` runs, or a script of its own in `bin/` under a name that the skill does not use; then a field or a line of its `PLAN.md`; a sentence in a role last.
- **For the skill,** a proposal: the level above, when only a script of the skill, a line under Attention or one of its templates can hold the rule. It goes in "To propose to the skill" of `RETRO.md`, with its evidence.

## Find the mistake classes

First, read recent commits, reverts, review comments, agent instruction files, and comments that explain workarounds. Group the mistakes into classes. A class counts once it has happened twice.

## Fix each class at the highest level that works

1. **Eliminate it with architecture.** Give each piece of state one owner and each task one supported way. Hide internals so the wrong import fails. Replace hand-synced lists with one source of truth. Delete old ways and dead code an agent would copy.
2. **Enforce it with types so the bad state can't be written.** If bad code still compiles, add a lint or CI check whose error names the file, type, or function to use instead. If the pattern is already common, fail only when a change adds more.
3. **Test the behavior.** Fix or delete any test that still passes when the behavior it checks breaks, or that fails when only the internals change.
4. **Write docs or agent rules last, only for judgment calls.** Nothing fails when an agent skips them.

## Fix and prove

Each fix is a row of the Actions table of `RETRO.md`, with its level. Whoever then makes the fixes takes the most frequent classes first, one commit each. Prove each new check fails on a real past mistake. Run the same command locally and in CI. Exceptions go on the offending line with a reason, an expiry date, and a human's approval.

## Keep the rule table

Last, keep a table in the agent instruction file that pairs each rule with what enforces it. For the factory that table is "The rules and what holds them", in `references/lessons.md` of the skill: the retrospective reads it and does not edit it, and a rule of this product is a line of its plan. When the operator corrects you, fix the mistake and add the rule. If the rule was already there and nothing enforces it, that's a repeat, so fix it at the highest level in the same change. Drop a rule once its mistake can't happen.

**Reply:** each class with its evidence, the level you picked, and why a higher level didn't work.
