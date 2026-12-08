# B — factory-commands

- Source: design §7
- Kind: feature
- Repositories and worktrees: walden-factory → `wt/walden-factory/factory-commands`, branch `factory-commands`
- Holds the worktrees: wf-spec
- Phase: spec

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

- Round 0 (specification): 0.1 major, no actor; 0.2 minor, a word; 0.3 nit, a comma

### Findings

One row per finding, nits included. The reviewer writes it with the round, and sets its state at the next round or delta pass. The detail stays in the round. `bin/status.py` reads this table: a finding without an owner is listed under Attention until it has one or is closed.

| Finding | Severity | What | Owner | State |
| --- | --- | --- | --- | --- |
| 0.1 | major | No actor | wf-spec | open |
| 0.2 | minor | A word | wf-spec | closed @ 8e20abf |
| 0.3 | nit | A comma | wf-spec | left: accepted |

## Questions for the operator

- 2: plain text — decided by default

## Handover

Next: the actor of B.

## Log

One line per event: `- YYYY-MM-DD HH:MM <agent>: <event>`. Each agent closes its turn with its closing line, alone on a line, below its last log line.

- 2026-12-07 10:01 wf-orchestrator: prepared
- 2026-12-07 10:30 wf-reviewer: read the design
DONE B round 0 @ walden-factory=66fed9d: 0 blocker, 1 major, 1 minor
- 2026-12-07 10:34 wf-spec: cannot go on
BLOCKED B plain text
- 2026-12-07 10:35 wf-spec: held
PAUSED B fixes
