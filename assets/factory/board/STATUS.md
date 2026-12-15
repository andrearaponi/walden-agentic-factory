# Status — {{NAME}}

`bin/factory` writes this file from `board/events.jsonl`, from the first command of the round on, and nobody edits it. `bin/factory status`, `bin/factory metrics` and `bin/factory approve` read `board/events.jsonl`; below is the view shape kept for people and for the remaining scripts.

## Items

| # | Item | Feature | Phase | Holder | Waiting for |
| --- | --- | --- | --- | --- | --- |

Phases: queued, preparation, reproduction, spec, round 0, implementation, review, ready, integrated, delivered.
The Phase cell follows from the last step that was assigned or closed. It starts with one of these words, or with `dropped`; details can follow it.
The Feature cell starts with the name of the item's worktrees, without their path: `<name>` for the worktrees `wt/<repo>/<name>`. A note can follow it: `<name> (Walden: <feature>, revision)`.

## Decisions

The operator's answers, newest first, as `bin/factory answer` records them: `- YYYY-MM-DD HH:MM — question <n> (asked YYYY-MM-DD HH:MM): <the decision> (as recommended)`. It ends with `(changed)` when the answer was given with `--changed`.

## Waiting on the operator

One line per open question of `bin/factory ask`: `- **<n>** (YYYY-MM-DD HH:MM, <item>) — for <operator|assistant>: <the question>. Options: A …; B …. Recommended: A, because … Risk: … Waiting behind it: …`

`for operator:` or `for assistant:` is the question's `audience` and names who must act: the operator for a decision that PLAN.md reserves to them, the assistant for what only it does (merging, approving, adding an agent). `bin/factory status --for assistant` filters the questions in `== Waiting on the operator` and the `waiting` lists of `--json` to the assistant. In plain text, it also adds `== Pending for assistant` with open local merge requests and unanswered blocking assistant questions, while `--json` stays format 1. `--json` also carries the audience of each question, so nobody has to match the wording of a line.

A choice taken by default is a non-blocking line: `- **<n>** (YYYY-MM-DD HH:MM, <item>) — for <operator|assistant>: <the question>. Decided by default: A, because … Risk: …`

### Blocking

### Non-blocking

## Log

One line per event, the newest at the end: `- YYYY-MM-DD HH:MM — <event>`. `bin/factory merge request` writes the line that says `<item> ready`.
