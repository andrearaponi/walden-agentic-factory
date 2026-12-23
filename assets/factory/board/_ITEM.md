# <item> — <feature>

This is what the board of an item holds. Do not copy or edit it: `bin/factory item add` makes the board as `board/<item>-<feature>.md`, and every command writes it again from `board/events.jsonl`. Read it there, or with `bin/factory show <item>`.

- Source: <issue or document>
- Kind: feature | revision | reproduce-first | maintenance
- Repositories and worktrees: <repo> → `wt/<repo>/<feature>`, branch `<branch>`
- Holds the worktrees: <agent>
- Phase: preparation | reproduction | spec | round 0 | implementation | review | ready

## Reproduction

Cause, evidence, confidence, and what could not be reproduced: the text with which the step `reproduction` closes. For reproduce-first items, and for the diagnosis of a defect that comes back.

## Spec

The texts with which the steps of the specification close, and its approvals.

- Requirements: <state; decisions taken by delegation>
- Design and testability matrix: <state; gaps, changes accepted or rejected>
- Shared files: <the files that another item of the Queue also changes, with that item and which of the two is merged first; or none>
- Tasks: <state; what each proof costs; the end-to-end proof>
- Premises not confirmed: <…>

## Implementation

The texts of `bin/factory done` for `implementation` and `fixes`, and the notes of `bin/factory note <item> --section implementation`.

- Commits: <hash per repository>
- `walden verify <feature>`: <result>
- End-to-end: <command and result>

## Review

The rounds of `bin/factory review submit`.

- Round 0 (specification): <findings: severity, where, for a blocker or a major the sentence and what contradicts it, why it matters, smallest fix, who acts>
- Reach: <the one fact the change is safe because of> — <how far it was proven: said, pointed at the line, shown unreachable, ran it, reproduced it; the command and what it printed>
- Round 1 (code): <findings: severity, file and line, for a blocker or a major the command and what it printed, why it matters, smallest fix, who acts>

### Findings

One row per finding, nits included. A review round adds it, with its owner; a later round closes it, or `bin/factory finding leave` leaves it. The detail stays in the round.

| Finding | Severity | What | Owner | State |
| --- | --- | --- | --- | --- |
| <round>.<number> | <blocker, major, minor or nit> | <one line> | <the agent that acts> | <open, closed @ sha, or left: why> |

## Questions for the operator

The questions of this item that `bin/factory ask` raised.

- <question, options, recommendation> — <the answer, when it arrives>

## Handover

The text of `bin/factory paused`, or of `bin/factory note <item> --section handover`: what was in hand, what is finished and verified, the next step, the traps.

## Log

One line per event: `- YYYY-MM-DD HH:MM <agent>: <event>`, with the time and the author that the command records. The closing line of a step stands alone, below the line of its event.
