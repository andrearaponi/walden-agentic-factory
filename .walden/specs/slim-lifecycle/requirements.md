---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-20T17:54:29Z
last_modified: 2026-12-20T17:54:29Z
approved_fingerprint: sha256:a1b0368973b7007799983604575b13bd0d07d478ccfb43e5b4b0cdacecd485f1
---

# Requirements Document

## Introduction

<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-20 -->

`agents up` hands the team over to a watcher. `close` stops the watcher and, when needed, calls the telemetry CLI. `osStartServe` in `internal/agents/telemetry.go` and `runBoundedCommand` in `internal/closing/telemetry.go` each manage a child process group, output pipes, a deadline, cancellation and reaping. A fix to one copy can miss the other. Give that work one owner without changing what either caller runs or reports.

Here **helper** means the short-lived round executable running `serve --detach`, `telemetry stop` or `telemetry export --final`. The detached watcher starts a separate session. Its lifetime is not the lifetime of the helper. The limits below are existing command deadlines on the injected clock, not performance targets.

### Impact On Existing Contracts

| Operation | Existing contract | Proposed effect |
| --- | --- | --- |
| Preserve | `factory-agents#R6.AC7`, `factory-agents#R6.AC8`, `factory-agents#R6.AC9`, `factory-herdr-core#R2.AC9` | Keep the subprocess hand-off after the list, including the Core qualification: no TUI prerequisite, same Core, no worker identity on the watcher. No changes to lifecycle records or partial-start recovery. |
| Preserve | `factory-serve#R1.AC4`, `factory-serve#R1.AC8`, `factory-serve#R1.AC9`, `factory-serve#R1.AC10`, `factory-serve#R1.AC11`, `factory-serve#R1.AC12`, `factory-serve#R1.AC13` | Keep readiness by PID and held locks, reuse, unready-child cleanup, signal handling and graceful shutdown with bounded escalation. Killing a helper group is not a substitute for stopping the service. |
| Preserve | `factory-close#R6`, `factory-herdr-core#R6.AC5`, `factory-herdr-core#R6.AC6` | Keep the successful-close gate, in-process watcher stop before the daemon probe, session notices, final export and warning-only failures. No change to worktree protection or terminal ownership. |
| Preserve | `factory-metrics-and-lifecycle#R20.AC6`, `factory-metrics-and-lifecycle#R20.AC7` | The outer stop command deadline does not replace the daemon's own unlock, export grace or stale-PID rules. |

## Requirements

### R1 Bound the lifetime of each helper

**User Story:** As an operator, I want startup and close to finish even when a helper hangs or leaves a pipe open, without interrupting unrelated processes.

#### Acceptance Criteria

1. `R1.AC1` WHEN the caller observes helper exit before cancellation or timeout, the system SHALL return its exit outcome without waiting indefinitely for descendants to close inherited output streams.
   - Acceptance check: the caller finishes while a descendant still holds a pipe open. Success and nonzero exit retain their respective results, not a timeout.
2. `R1.AC2` IF a running helper reaches its deadline, THEN the system SHALL terminate the helper's process group.
   - Acceptance check: arm the specific deadline with the helper and a same-group child running. Neither runs after timeout; a separate group survives. Use 30 seconds for detach, the configured OTLP timeout plus 15 seconds for stop and plus 5 seconds for final export.
3. `R1.AC3` IF the caller cancels while a helper is running, THEN the system SHALL terminate the helper's process group without waiting for the deadline.
   - Acceptance check: with the deadline withheld, cancellation ends both helper and same-group child. An independent process survives and the caller sees cancellation rather than a timeout.
4. `R1.AC4` WHEN a started helper finishes by exit, timeout or cancellation, the system SHALL reap the direct child before returning its result.
   - Acceptance check: after each outcome the recorded child is no longer waitable by its parent, including when output was still being written.

### R2 Preserve the hand-off and shutdown sequence

**User Story:** As an operator, I want to see which watcher took over and which cleanup step failed, without losing a started team or a successful close.

#### Acceptance Criteria

1. `R2.AC1` WHEN live `agents up` finishes starting the team and prints the list, the system SHALL invoke the round's `bin/factory serve --detach --factory <absolute round folder>` once with null stdin and the inherited environment.
   - Acceptance check: in both telemetry modes the helper observes EOF, the selected Core and the exact arguments after the list. Dry runs, refusals, incomplete starts and other agent commands make no such call.
2. `R2.AC2` WHEN the hand-off succeeds, the system SHALL relay the helper's stdout lines after the team list.
   - Acceptance check: the `started` or `already running` line matches the helper's output. The watcher still holds `serve.lock` with the reported PID (`unknown` remains valid on reuse with an unreadable PID). Disabled telemetry creates no telemetry state.
3. `R2.AC3` IF the hand-off cannot start, exits unsuccessfully, times out or is cancelled, THEN `agents up` SHALL report the failure as a single warning under `factory-agents` R6.AC9.
   - Acceptance check: stderr gives the collapsed last nonempty error line or the appropriate fallback (`exit N`, `no bin/factory`, OS reason, `no answer in 30 s` or cancellation), with the retry advice. The list, registrations and exit 0 survive; failed helper stdout is absent.
4. `R2.AC4` WHEN a successful close finds the daemon lock held after handling the watcher, the system SHALL invoke the round's `bin/factory telemetry stop` once regardless of telemetry mode.
   - Acceptance check: an independent lock holder triggers stop even with telemetry off. Clean watcher shutdown releasing both locks causes no redundant stop. No failed close runs the helper.
5. `R2.AC5` WHEN a successful close with telemetry enabled finishes its stop attempts and session notices, the system SHALL invoke the round's `bin/factory telemetry export --final` once.
   - Acceptance check: the final call follows any stop, even a failed stop. No disabled or unsuccessful close invokes final export. No helper stdout appears in the close summary.
6. `R2.AC6` IF a close helper cannot start, exits unsuccessfully, times out or is cancelled, THEN `close` SHALL report one warning for that failed call without changing the close result.
   - Acceptance check: stderr distinguishes stop from incomplete export, retaining the export retry advice and last nonempty diagnostic or fallback (including `status N` for empty stderr on nonzero exit). The same close without helpers has identical stdout and exit 0.

## Non-Functional Requirements

- `NFR1` Maintainability: all three calls use one implementation of process-group creation, bounded output capture, waiting and cleanup (`R1.AC1` through `R1.AC4`). Inspect the production paths: neither caller retains a parallel wait or kill loop. Command selection and diagnostics stay with the callers (`R2`).
- `NFR2` Resource safety: preserve the existing 65,536-byte capture bound per captured stream and bounded drain after exit. No reader or waiter outlives the call, including under the race detector (`R1.AC1` through `R1.AC4`).

## Constraints And Dependencies

- `C1` Go standard library only, on Linux and macOS. Preserve the injected timers, existing proof commands, tests and caller-specific command and diagnostic literals checked by those proofs.
- `C2` Use isolated local processes and a fake Core. Drive exit first and interruption first with explicit barriers, including registration of the relevant deadline. A child PID alone does not show that the deadline is armed.

## Out Of Scope

- Replacing the CLI hand-off with an in-process start, changing authorization, Core startup or registration, or changing watcher or daemon internals, locks, PID files, telemetry settings or delivery.
- A general process supervisor, changes to unrelated subprocesses, new output or overflow policies, or a new precedence rule for simultaneous exit and interruption.
