---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-20T17:50:55Z
last_modified: 2026-12-20T17:50:55Z
approved_fingerprint: sha256:af8d78bb926fce706c3b55b56b3c4e1475a51ebfeea40ee0fe0b100e53af04db
---

# Requirements Document

## Introduction

<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-20 -->

Can one Core event subscription cover an entire `agents up` batch? Today each launch opens its own stream. The control connection already spans the batch. Compare the current startup path with a single subscription filtered by `factory.round`. Use a scratch Core fixture. The deliverable is a reproducible decision and regression coverage, not a second startup path.

The approved `factory-herdr-core` design, "Preflight and startup", and task 8 require a subscription by fresh launch ID before each run. `TestCoreOrderedLaunchAndBinding` checks that filter at each run. In Core 0.1.23 plain mode, a subscribed connection carries only notifications. It cannot accept a second filter. Even if a round stream sees every expected status, it cannot satisfy the approved sequence for distinct launches.

### Impact On Existing Contracts

| Operation | Existing contract | Proposed effect |
| --- | --- | --- |
| Preserve | `factory-herdr-core#R2.AC2`, `factory-herdr-core#R2.AC4`, `factory-herdr-core#R2.AC5`, `factory-herdr-core#R2.AC6`, `factory-herdr-core#R2.AC7`, `factory-herdr-core#R2.AC8`, `factory-herdr-core#R2.AC9` | Keep ordered launches, durable identity, readiness, recovery, team publication, and watcher startup. |
| Preserve | `factory-herdr-core#R7.AC5`, `factory-herdr-core#C1`, `factory-herdr-core#C2` | Exercise only the public Core protocol with isolated fakes. |

## Requirements

### R1 Compare startup subscriptions

**User Story:** As a maintainer, I want to see what a shared stream would save and which guarantees it would lose before I change startup.

#### Acceptance Criteria

1. `R1.AC1` WHEN a batch starts distinct workers, the system SHALL expose the startup subscription sequence in the offline comparison.
   - Acceptance check: the trace pairs each run in team order with its own earlier subscription on the selected Core by fresh launch ID. Control calls and the detached watcher do not count as startup streams.
2. `R1.AC2` WHEN the fixture presents the same launches to a single round subscription, the system SHALL show which observations that filter delivers.
   - Acceptance check: compare the initial matches and ordered events with those of a fresh launch subscription. Only the round stream receives the earlier member's activity during the next start. In a separate collision case, a pre-existing record outside the round with the next launch ID appears only in the launch snapshot.
3. `R1.AC3` IF sharing violates an approved startup check, weakens isolation, or requires more complex startup handling, THEN the system SHALL record a no-go decision in the evaluation.
   - Acceptance check: the decision cites the conflicting filter check and plain protocol rule. It weighs the avoided connections against the extra work to separate identities, order early reports, and handle stream failure. It distinguishes observed results from predicted savings and names the approval needed to reconsider.

### R2 Protect a partial start

**User Story:** As an operator, I want a failed worker to remain inspectable without losing the workers that already started.

#### Acceptance Criteria

1. `R2.AC1` IF the initial launch snapshot already contains a match, THEN the system SHALL refuse that launch before creation.
   - Acceptance check: even a match outside the current round prevents the corresponding `terminal.run`. The conflicting terminal receives no input or stop request.
2. `R2.AC2` WHEN a durably bound worker without a role argument first passes its readiness check, the system SHALL submit its fallback role once.
   - Acceptance check: another member's ready report triggers no input. With the target's first root `idle` before or after the run reply, the sole accepted prompt targets the address already visible in the register. Success requires confirmation.
3. `R2.AC3` IF a later worker reports root `blocked` then `idle` before its run reply, THEN the system SHALL fail that start on the block.
   - Acceptance check: the command reports the blocked worker and its assigned address with failure status. The later `idle` produces no fallback or ready registration.
4. `R2.AC4` IF the active startup stream disconnects before readiness, THEN the system SHALL stop the batch at that worker.
   - Acceptance check: the command fails without another subscription, fallback, later launch, or new `serve`. The startup connector closes.
5. `R2.AC5` WHEN a batch fails after binding a later worker but before readiness, the system SHALL preserve the partial registrations for recovery.
   - Acceptance check: after a block or disconnect, inspection still shows the earlier ready member and the failed bound launch at their original addresses. A retry while that launch is live creates no duplicate.

## Non-Functional Requirements

- `NFR1` The comparison must be repeatable offline. Drive competing event orders explicitly, without sleep-based ordering or real agent calls. Bridges: `R1.AC1`, `R1.AC2`, `R2.AC2`, `R2.AC3`, `R2.AC4`.

## Constraints And Dependencies

- `C1` Use the existing Core 0.1.23 plain protocol and standard library fixtures. Keep the candidate observation separate from live startup. Do not change earlier specifications, proofs, or evidence.

## Out Of Scope

- Shipping a shared stream, adding a runtime option, switching to framed transport, or changing control connection reuse.
- Changes to `agents add`, launch deadlines, caller checks, board authority, `wait`, `serve`, telemetry, or recovery policy.
- Live trials and claims about latency, model cost, or token savings.
