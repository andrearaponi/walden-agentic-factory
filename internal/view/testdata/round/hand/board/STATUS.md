# Status — wf-fixture

The orchestrator keeps this file. The headings below are read by `bin/status.py` and `bin/metrics.py`: keep them as they are.

## Items

| # | Item | Feature | Phase | Holder | Waiting for |
| --- | --- | --- | --- | --- | --- |
| 1 | A | `event-log` | integrated | — | question 1 |
| 2 | B | `factory-commands` | spec: fixes of round 0, paused | wf-spec | question 2 |
| 3 | C | `board-page` | dropped | — | — |
| 4 | R | `release-ready` | implementation | wf-implementer2 | — |
| 5 | E | `go-build` | implementation, done | — | — |

Phases: queued, preparation, reproduction, spec, round 0, implementation, review, ready, integrated, delivered.
Start the Phase cell with one of these words; details can follow it.
Start the Feature cell with the name of the item's worktrees, without their path: `<name>` for the worktrees `wt/<repo>/<name>`. `bin/status.py` and `bin/approve.sh` find the item by that name. A note can follow it: `<name> (Walden: <feature>, revision)`.

## Decisions

The operator's answers, newest first: `- YYYY-MM-DD HH:MM — question <n> (asked YYYY-MM-DD HH:MM): <the decision> (as recommended)`. End with `(changed)` when the operator chose another option. The two times and the mark are what `bin/metrics.py` reads.

- 2026-12-07 10:45 — plain text
- 2026-12-07 10:44 — plain text
- 2026-12-07 10:42 — C waits for stage 2.
- 2026-12-07 10:41 — question 4 (asked 2026-12-07 10:40): no second reviewer (changed)
- 2026-12-07 10:39 — question 3 (asked 2026-12-07 10:38): merge A now (as recommended)

## Waiting on the operator

One line per question: `- **<n>** (YYYY-MM-DD HH:MM, <item>) — for <operator|assistant>: <the question>. Options: A …; B …. Recommended: A, because … Risk: … Waiting behind it: …`

`for operator:` or `for assistant:` comes right after the bracket and names who must act: the operator for a decision that PLAN.md reserves to them, the assistant for what only it does (merging, approving, adding an agent). `bin/status.py --for assistant` lists the questions of the assistant and `--json` has the audience of each, so nobody has to match the wording of a line. A line without the field is for nobody.

A choice taken by default is a non-blocking line: `- **<n>** (YYYY-MM-DD HH:MM, <item>) — for <operator|assistant>: <the question>. Decided by default: A, because … Risk: …`

### Blocking

- **1** (2026-12-07 10:36, A) — for operator: may the log be rotated? Options: yes; no. Recommended: no, because one file is enough.

### Non-blocking

- **2** (2026-12-07 10:37, B) — for assistant: plain text. Decided by default: keep it. Risk: low. Waiting behind it: the design of B.

## Log

One line per event, appended at the end: `- YYYY-MM-DD HH:MM — <event>`. When an item becomes ready, say `<item> ready`.

- 2026-12-07 10:00 — round opened; A queued
- 2026-12-07 10:01 — B queued
- 2026-12-07 10:02 — C queued
- 2026-12-07 10:03 — R queued
- 2026-12-07 10:04 — E queued
- 2026-12-07 10:05 — design of A to wf-spec
- 2026-12-07 10:08 — round 0 of A to wf-reviewer
- 2026-12-07 10:11 — A: one major, back to wf-spec
- 2026-12-07 10:13 — round 0 of A again
- 2026-12-07 10:15 — A: design approved
- 2026-12-07 10:16 — implementation of A to wf-implementer
- 2026-12-07 10:19 — review of A to wf-reviewer
- 2026-12-07 10:21 — fixes of A to wf-implementer
- 2026-12-07 10:23 — delta of A to wf-reviewer
- 2026-12-07 10:25 — fixes of A to wf-implementer
- 2026-12-07 10:27 — delta of A to wf-reviewer
- 2026-12-07 10:29 — round 0 of B to wf-reviewer
- 2026-12-07 10:31 — fixes of B to wf-spec
- 2026-12-07 10:35 — B paused by wf-spec
- 2026-12-07 10:36 — question 1 asked
- 2026-12-07 10:41 — questions 3 and 4 answered
- 2026-12-07 10:43 — C dropped
- 2026-12-07 10:47 — A ready: merge asked to the assistant
- 2026-12-07 10:48 — A merged
- 2026-12-07 10:49 — factory paused, for the weekly limit
- 2026-12-07 10:50 — factory resumed
- 2026-12-07 10:53 — implementation of E to wf-implementer
- 2026-12-07 10:55 — implementation of R to wf-implementer2
- 2026-12-07 10:56 — integration to wf-reviewer
- 2026-12-07 10:57 — integration reviewed: one minor
- 2026-12-07 10:58 — manual test to wf-tester
- 2026-12-07 10:59 — manual test paused
- 2026-12-07 11:00 — manual test to wf-tester again
- 2026-12-07 11:01 — manual test done: 3/1/0
