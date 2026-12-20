---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-20T17:52:50Z
last_modified: 2026-12-20T17:52:50Z
approved_fingerprint: sha256:eb70b59fbd8c02c1299571c647b129465e275841e8bcca35928758527222ce28
---

# Requirements Document

## Introduction

<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-20 -->

In a task-list pilot, the reviewer tried mutations, found an unreachable error message, and checked a fix. The other run did not cover the same work. Neither run established the cost of a context reset in isolation. During a separate recovery exercise, the orchestrator refused an assignment that needed an absent tester. A replacement orchestrator recovered both results from the board.

The plan and role instructions for new rounds should remove repeated explanations and unnecessary resets without dropping a check. These are instructions for agents, not new command permissions. A *diagnostic* is a read-only investigation of an item at a named revision. It is neither a review nor the independent test of an integrated build.

<!-- assumed: keep one item per reviewer conversation as documented in references/lessons.md section 9. Reuse only within that boundary. -->

### Impact On Existing Contracts

| Operation | Existing contract | Proposed effect |
| --- | --- | --- |
| Preserve | `factory-commands#R2`, `factory-commands#R3`, `factory-commands#R4`, `factory-commands#R6`, `factory-commands#R8` | Keep caller, holder, commit, assignment, review, and approval checks. Readiness remains a separate decision. |
| Preserve | `event-log#R5`, `event-log#R7`, `event-log#R8`, `board-views#R3` | Keep the existing steps, findings, closing lines, and item phases. |
| Preserve | `factory-status#R6`, `factory-herdr-core#R4` | Keep verdict mismatch reporting and control delivery to ready agents. |

## Requirements

### R1 Review the change and report the evidence

**User Story:** As an orchestrator, I want a short verdict that tells me what the reviewer checked and what still needs work.

#### Acceptance Criteria

1. `R1.AC1` WHEN an item first reaches code review, the system SHALL direct an independent reviewer to check the entire change against its contract.
   - Acceptance check: Even a small maintenance change requires the diff in every repository, applicable rules, failure paths, test sensitivity, and end-to-end evidence. A feature also requires every criterion and its Walden checks.
2. `R1.AC2` WHEN a reviewer reports a verdict, the system SHALL direct the reviewer to give the evidence for the verdict without retelling the diff.
   - Acceptance check: A clean report identifies scope, checks, results, and limits. A finding adds the specific discrepancy, evidence, owner, severity, location, and smallest fix. A follow-up cites unchanged evidence by reference, never instead of a required check. Neither needs a commit narrative, repeated logs, or invented findings.
3. `R1.AC3` WHEN a reviewer checks a fix, the system SHALL direct the reviewer to account for each previous finding against the new evidence.
   - Acceptance check: The reviewer checks the fix and its affected paths. A still-open major appears again in the new counts. A corrected design or task plan receives another round 0, never a delta.
4. `R1.AC4` WHEN a reviewer receives a delta, the system SHALL direct the reviewer to check all changes since the last code verdict in each repository.
   - Acceptance check: A fix alone can earn a clean delta. An unrelated change or a regression in the same diff produces a finding. A missing or untrustworthy comparison requires a full review instead.
5. `R1.AC5` IF the last independent code verdict without blockers or majors is missing, stale, or superseded by a failing review, THEN the system SHALL instruct the orchestrator to withhold readiness.
   - Acceptance check: A missing repository, a newer commit in just one repository, a round 0 alone, or a remaining blocker or major rules out readiness. A review or delta names the exact commits read, not later heads.

### R2 Keep review context within the item

**User Story:** As a reviewer, I want to retain useful context for a follow-up without relying on memory for the current assignment.

#### Acceptance Criteria

1. `R2.AC1` WHEN a free reviewer continues the same item in a known current conversation, the system SHALL instruct the orchestrator to omit the routine reset.
   - Acceptance check: Consecutive steps on A use one conversation even across a fix by its owner. The new assignment still comes through the board once.
2. `R2.AC2` WHEN the reviewer changes items or the prior item cannot be established, the system SHALL require fresh context before the next review assignment.
   - Acceptance check: Both changes in A, B, A require fresh context. On pi the orchestrator restores the registered session name with `/name` after `/new`. Claude Code uses `/clear`. Neither path interrupts a step or sends a control to an unready worker.
3. `R2.AC3` WHEN a reviewer starts a follow-up, the system SHALL direct the reviewer to establish scope from the current board and worktrees.
   - Acceptance check: If memory disagrees with the board, the holder, assignment, prior verdict, findings, and commit comparison come from current records. An unresolved mismatch stops the review rather than producing a clean verdict.

### R3 Recover diagnostics without a tester

**User Story:** As a replacement orchestrator, I want the results of investigations already in progress without dispatching them again.

#### Acceptance Criteria

1. `R3.AC1` WHEN an eligible worker is free for an authorized item diagnostic, the system SHALL direct the orchestrator to assign `reproduction` to a free reviewer or otherwise a free implementer.
   - Acceptance check: With no tester and two independent checks, one reviewer and one implementer can take one each. Neither edits the product. Neither assignment substitutes for `test` or authorizes self-review.
2. `R3.AC2` IF no eligible worker is available, THEN the system SHALL direct the orchestrator to leave the diagnostic pending.
   - Acceptance check: A busy reviewer and no free implementer do not justify replacing an active assignment, inventing a worker, or reclassifying a required tester check.
3. `R3.AC3` WHEN a diagnostic ends, the system SHALL direct its holder to record the observed result against the checked revision on the item board.
   - Acceptance check: The record identifies the check, evidence, conclusion, confidence, and limits. A failed launch is not a successful check. Completion closes only `reproduction`, not the item.
4. `R3.AC4` WHEN an orchestrator takes over while diagnostic workers remain active, the system SHALL direct it to recover the outcomes from the existing assignments without repeating the work.
   - Acceptance check: In either completion order, the successor can report both distinct outcomes and hashes once, including a result recorded before takeover. A missing result stays outstanding. A formal hold follows the existing resume procedure.

### R4 Demonstrate defect detection offline

**User Story:** As a maintainer, I want evidence that a shorter review can still expose the failure behind a plausible success message.

#### Acceptance Criteria

1. `R4.AC1` WHEN the offline review exercise runs against seeded changes, the system SHALL expose each defect through an observed discrepancy with the expected behavior.
   - Acceptance check: A rejected write exposes a false claim of durable state after reload. A separate error-path check exposes an unreachable warning. The checks distinguish each broken case from a corrected control without relying on supplied finding labels.
2. `R4.AC2` WHEN the offline exercise checks a follow-up, the system SHALL distinguish a partial fix from a clean correction at the reviewed commits.
   - Acceptance check: Removing the unreachable message alone does not prove persistence. The remaining discrepancy is visible in the next verdict. A corrected control clears it only after a fresh check at its own head.

## Non-Functional Requirements

- `NFR1` Review evidence remains auditable across context loss and replacement. See `R1.AC3`, `R1.AC5`, `R2.AC3`, and `R3.AC4`.
- `NFR2` The exercise is repeatable offline without paid agents, external services, or access to personal sessions. See `R4.AC1` and `R4.AC2`.

## Constraints And Dependencies

- `C1` Preserve independent round 0, the existing approval sequence, reviewer-only verdicts, severity and evidence rules, mutation checks in disposable copies, resource locks, and independent integration testing.
- `C2` Keep both supported agent CLIs, role length limits, and current board and command formats. Add no dependencies.
- `C3` Keep the same defects and review depth across comparisons. The offline exercise checks observable failure paths and the board record. It cannot establish live model performance.

## Out Of Scope

- Cross-item reviewer conversations, automatic resets, new roles or steps, and changes to active rounds.
- Changes to command authorization, delivery, telemetry, the benchmark workload, or the browser acceptance cases.
- A new persistence guarantee for an application, live model trials, or claims of time, token, or cost savings.
