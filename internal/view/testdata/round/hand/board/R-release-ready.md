# R — release-ready

- Source: design §7
- Kind: maintenance
- Repositories and worktrees: walden-factory → `wt/walden-factory/release-ready`, branch `release-ready`
- Holds the worktrees: wf-implementer2
- Phase: implementation

## Reproduction

Cause, evidence, confidence, and what could not be reproduced. Only for reproduce-first items.

## Spec

- Requirements: <state; decisions taken by delegation>
- Design and testability matrix: <state; gaps, changes accepted or rejected>
- Shared files: <the files that another item of the Queue also changes, with that item and which of the two is merged first; or none>
- Tasks: <state; what each proof costs; the end-to-end proof>
- Premises not confirmed: <…>

## Implementation

- Commits: <hash per repository>
- `walden verify <feature>`: <result>
- End-to-end: <command and result>

## Review

- Round 0 (specification): <findings: severity, where, for a blocker or a major the sentence and what contradicts it, why it matters, smallest fix, who acts>
- Reach: <the one fact the change is safe because of> — <how far it was proven: said, pointed at the line, shown unreachable, ran it, reproduced it; the command and what it printed>
- Round 1 (code): <findings: severity, file and line, for a blocker or a major the command and what it printed, why it matters, smallest fix, who acts>

### Findings

One row per finding, nits included. The reviewer writes it with the round, and sets its state at the next round or delta pass. The detail stays in the round. `bin/status.py` reads this table: a finding without an owner is listed under Attention until it has one or is closed.

| Finding | Severity | What | Owner | State |
| --- | --- | --- | --- | --- |
| <round>.<number> | <blocker, major, minor or nit> | <one line> | <the agent that acts> | <open, closed @ sha, or left: why> |

## Questions for the operator

- <question, options, recommendation> — <the answer, when it arrives>

## Handover

Filled when the item is put on hold or changes hands: what was in hand, what is finished and verified, the next step, the traps.

## Log

One line per event: `- YYYY-MM-DD HH:MM <agent>: <event>`. Each agent closes its turn with its closing line, alone on a line, below its last log line.

- 2026-12-07 10:03 wf-orchestrator: prepared
- 2026-12-07 10:55 wf-orchestrator: to wf-implementer2
