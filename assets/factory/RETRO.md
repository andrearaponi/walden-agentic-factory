# Retrospective — {{NAME}}

This file fills up while the round runs, and is analysed when the round is over. Until then the process does not change, unless the operator decides so: a process that changes while it is measured says nothing.

Every signal is a fact with a time and a source: `board/STATUS.md`, an item's board, a commit. Judgments come at the end, with the operator.

## Goal and cost

Copy the goal from `PLAN.md` at the start. Fill the result at the end, from `bin/metrics.py` and from the agents' usage.

| Measure | Goal | Result |
| --- | --- | --- |
| Items ready | <n> | |
| Defects found after the merge (issues, reverts, fixes) | 0 | |
| Duration of the round | <time box> | |
| Cost, per agent | <budget> | |
| Operator's time: decisions, approvals, unblocking | as little as possible | |

## To judge in this round

Copy here, at the start, what this round has to judge: the actions of the last retrospective, the rules that the skill adopted and that no round has judged yet (`references/lessons.md` of the skill, section 12), and each skill that the operator added for a framework. Each has the number that judges it. For an added skill, that number is how many times its agents loaded it. At the end, fill the result, and say whether it is kept, changed or dropped.

| Rule, action or skill | Judged by | Result | Kept, changed or dropped |
| --- | --- | --- | --- |
| | | | |

## What went wrong

Facts, ordered by what they cost: hours of agents waiting, work thrown away, defects that got through.

## Why it happened

One problem can have several causes, and each cause asks for a different remedy. Keep the causes provisional until the end.

## What almost went wrong

The near misses, and the control that caught each one. A control that caught something is a control to keep.

## What works

What to keep as it is, with the evidence.

## What is not worth it

What costs more than it gives: reviews that change nothing, questions nobody needed, checks repeated without reason. Measure before cutting.

## Where the operator was needed

- Decisions with real content: scope, contracts, cost, risk.
- Mechanical interventions that carried no decision.
- Answers that arrived late, and what waited for them.

## Actions

Three to five, no more. Each one has an owner, and a way to check it in the next round.

Take each action at the highest level that holds, as `skills/correct/SKILL.md` says. For the factory: a script that does it or refuses it, then a line under Attention in `bin/status.py`, then a field in a template, and a sentence in a role last. For a repository: a maintenance item proposed for the next round. An action that stays at the level of text says why nothing higher holds.

| Action | Level | Owner | How we check it in the next round | State |
| --- | --- | --- | --- | --- |
| | | | | |

## For the skill

What this round teaches the skill that the factory was made from. Keep a lesson only when it will still hold in six months, and would change what an agent does. Show the three lists to the operator before the skill is edited.

- **Accepted:** <the lesson, the edit and its file>
- **Rejected:** <the lesson, and the reason>
- **Backlog:** <what a script or a check could hold, and does not yet>

## Numbers

The output of `bin/metrics.py`, and what each agent cost.

## Signals

One line per signal, appended as it happens: `- YYYY-MM-DD HH:MM · who · fact · source`.
