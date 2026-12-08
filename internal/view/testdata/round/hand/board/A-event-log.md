# A — event-log

- Source: design §7
- Kind: feature
- Repositories and worktrees: walden-factory → `wt/walden-factory/event-log`, branch `event-log`; walden → `wt/walden/event-log`, branch `event-log`
- Holds the worktrees: —
- Phase: ready

## Reproduction

Cause, evidence, confidence, and what could not be reproduced. Only for reproduce-first items.

## Spec

- Requirements: approved
- Design and testability matrix: the lock was missing, now written; approved by the assistant
- Note: plain text

## Implementation

- Commits: walden-factory=1a2b3c4
- `walden verify event-log`: passed
- End-to-end: passed

## Review

- Round 0 (specification): 0.1 major, design.md:10, "two writers can meet": add the lock; wf-spec. plain text
- Round 0 again: clean
- Round 1 (code): 1.1 minor, log.go:3, a name
- Delta: 2.1 minor, log.go:9, a comment
- Delta: clean

### Findings

One row per finding, nits included. The reviewer writes it with the round, and sets its state at the next round or delta pass. The detail stays in the round. `bin/status.py` reads this table: a finding without an owner is listed under Attention until it has one or is closed.

| Finding | Severity | What | Owner | State |
| --- | --- | --- | --- | --- |
| 0.1 | major | No lock | wf-spec | closed @ 8e20abf |
| 1.1 | minor | A name | wf-implementer | closed @ 8e20abf |
| 2.1 | minor | A comment | wf-implementer | closed @ 1a2b3c4 |

## Questions for the operator

- 1: may the log be rotated? yes or no; recommended no
- 3: merge A now? — yes

## Handover

Filled when the item is put on hold or changes hands: what was in hand, what is finished and verified, the next step, the traps.

## Log

One line per event: `- YYYY-MM-DD HH:MM <agent>: <event>`. Each agent closes its turn with its closing line, alone on a line, below its last log line.

- 2026-12-07 10:00 wf-orchestrator: prepared
- 2026-12-07 10:05 wf-orchestrator: design to wf-spec
- 2026-12-07 10:06 wf-spec: design written
DONE A design @ walden-factory=66fed9d
- 2026-12-07 10:09 wf-reviewer: waiting
BLOCKED A plain text
- 2026-12-07 10:10 wf-reviewer: read the design
DONE A round 0 @ walden-factory=66fed9d: 0 blocker, 1 major, 0 minor
- 2026-12-07 10:12 wf-spec: the lock is in the design
DONE A fixes @ walden-factory=8e20abf
- 2026-12-07 10:14 wf-reviewer: read the correction
DONE A round 0 @ walden-factory=8e20abf: 0 blocker, 0 major, 0 minor
- 2026-12-07 10:17 wf-implementer: implemented
DONE A implementation @ walden-factory=66fed9d
- 2026-12-07 10:20 wf-reviewer: reviewed the code
DONE A review @ walden-factory=66fed9d: 0 blocker, 0 major, 1 minor
- 2026-12-07 10:22 wf-implementer: renamed
DONE A fixes @ walden-factory=8e20abf
- 2026-12-07 10:24 wf-reviewer: one more thing in the delta
DONE A review @ walden-factory=8e20abf: 0 blocker, 0 major, 1 minor
- 2026-12-07 10:26 wf-implementer: comment fixed
DONE A fixes @ walden-factory=1a2b3c4
- 2026-12-07 10:28 wf-reviewer: the delta is clean
DONE A delta @ walden-factory=1a2b3c4: clean
- 2026-12-07 10:47 wf-orchestrator: A ready, merge asked
- 2026-12-07 10:48 assistant: merged
