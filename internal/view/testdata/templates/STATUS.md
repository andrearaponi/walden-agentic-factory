# Status — {{NAME}}

The orchestrator keeps this file. The headings below are read by `bin/status.py` and `bin/metrics.py`: keep them as they are.

## Items

| # | Item | Feature | Phase | Holder | Waiting for |
| --- | --- | --- | --- | --- | --- |

Phases: queued, preparation, reproduction, spec, round 0, implementation, review, ready, integrated, delivered.
Start the Phase cell with one of these words; details can follow it.
Start the Feature cell with the name of the item's worktrees, without their path: `<name>` for the worktrees `wt/<repo>/<name>`. `bin/status.py` and `bin/approve.sh` find the item by that name. A note can follow it: `<name> (Walden: <feature>, revision)`.

## Decisions

The operator's answers, newest first: `- YYYY-MM-DD HH:MM — question <n> (asked YYYY-MM-DD HH:MM): <the decision> (as recommended)`. End with `(changed)` when the operator chose another option. The two times and the mark are what `bin/metrics.py` reads.

## Waiting on the operator

One line per question: `- **<n>** (YYYY-MM-DD HH:MM, <item>) — for <operator|assistant>: <the question>. Options: A …; B …. Recommended: A, because … Risk: … Waiting behind it: …`

`for operator:` or `for assistant:` comes right after the bracket and names who must act: the operator for a decision that PLAN.md reserves to them, the assistant for what only it does (merging, approving, adding an agent). `bin/status.py --for assistant` lists the questions of the assistant and `--json` has the audience of each, so nobody has to match the wording of a line. A line without the field is for nobody.

A choice taken by default is a non-blocking line: `- **<n>** (YYYY-MM-DD HH:MM, <item>) — for <operator|assistant>: <the question>. Decided by default: A, because … Risk: …`

### Blocking

### Non-blocking

## Log

One line per event, appended at the end: `- YYYY-MM-DD HH:MM — <event>`. When an item becomes ready, say `<item> ready`.
