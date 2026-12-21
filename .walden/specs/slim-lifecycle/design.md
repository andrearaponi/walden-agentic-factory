---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-20T19:50:34Z
last_modified: 2026-12-20T19:50:34Z
approved_fingerprint: sha256:15f2106c3cfdb67667ce345790f21a531d236d19421d0600afdfbb0332120aa4
source_requirements_approved_at: 2026-12-20T17:54:29Z
source_requirements_fingerprint: sha256:a1b0368973b7007799983604575b13bd0d07d478ccfb43e5b4b0cdacecd485f1
---

# Feature Design

## Architecture

### Contract review and boundaries

Share only the lifetime of the **foreground helper**. The command that detaches a watcher, the watcher itself and a standalone telemetry daemon have three different owners.

- `factory-agents` R6.AC7–9 and `factory-herdr-core` R2.AC9: keep `internal/agents/core_start.go#startCore` unchanged. Only a successful live up prints the roster, closes the batch (including its launch lock), then calls `launchServe`, even with telemetry off. Do not move this call into the per-launch stream or change the injected `Options.StartServe` override. The default still runs the round executable with the caller's environment and null stdin, not an in-process detach. Keep all spool operations separate.
- `factory-serve` R1.AC4 and R1.AC8–13: the CLI checks authority **before** `internal/serve/lifecycle.go` strips worker identity from the watcher while preserving Core selection. That code owns `Setsid`, the service log, PID plus lock readiness (including the daemon when enabled), reuse, conflict and unready-child cleanup. Do not wait on or kill the watcher as a helper descendant. A timeout of the foreground command is not a claim that an independent service stopped.
- `factory-close` R6, `factory-herdr-core` R6.AC5–6 and `factory-metrics-and-lifecycle` R20.AC6–7: leave `internal/closing/close.go#Run` and the sequence in `closeTelemetry` intact. Only successful close reaches it. Emit `round.closed` if enabled. Probe and stop the watcher in process in either mode, preserving graceful signal, export grace, bounded escalation, PID and lock handling. **Then** probe the daemon lock read-only, even after a watcher warning. Only a held lock calls stop; its CLI retains its own graceful shutdown and stale-PID rules. Only if enabled, name open sessions using the existing agent check and attempt final export even after a failed stop. No change to Core, worktree protection, board polling or the closed marker.

### One owner for a short-lived process

Add `internal/boundedexec/run.go`, a Go 1.22 standard-library leaf. Both adapters supply an unstarted `exec.Command` with the existing absolute program and literal arguments. `boundedexec.Run(ctx, cmd, after, limit, stdoutMode)` takes exclusive ownership. `after` has type `func(time.Duration) <-chan time.Time`; the two stdout modes are capture and discard. Return a small result with stdout, stderr, the outcome (pipe setup, start failure, completed wait, timeout or cancellation) and the original error where applicable. A completed wait may carry an `*exec.ExitError`. Do not infer timeout from an error string, or cancellation from `ctx.Err()` after success.

1. Use nil stdin and the inherited environment, `Setpgid: true`, an explicit `os.Pipe` for stderr and another only for captured stdout. For discard, leave stdout nil (`os/exec` connects it to the null device). Close every acquired end on setup or start failure. After `Start`, close the parent's write ends immediately.
2. Run one reader per captured stream with its own buffer and the current `io.LimitReader` prefix of 65,536 bytes. Do not introduce tail capture, unlimited draining or earlier closure on reaching the cap. Wait for the direct child once, via `cmd.Wait` in a goroutine reporting to a buffered channel. Select its result, `after(limit)` or `ctx.Done()` once. The timeout starts after start as today.
3. If wait wins, apply a common real-time read deadline of 50 ms from observation to the captured pipes, join readers, close read ends and return the original wait result and bytes. If setting a deadline fails, close that read end rather than wait indefinitely. No group signal on normal or nonzero exit. The read deadline is a pipe safeguard, not an injected command timeout.
4. If interrupted, preserve which arm won, send `SIGKILL` to the started helper's group (`-pid`), close the read ends to unblock readers even if a writer escaped the group, join readers and receive the one wait result before returning. Ignore partial output for diagnostics here. Never signal an unstarted command, derive a group from a PID file or start a second waiter. Neither path reads buffers before joining readers.

### Caller policy

- `internal/agents/telemetry.go#osStartServe`: keep the stat check and `"serve", "--detach", "--factory", absFactory`, capture stdout, `DaemonTimeout` (30 s). Keep missing executable distinct from other OS errors (`osErrReason`), `no answer in 30 s` distinct from cancellation. On failed wait prefer the last nonempty stderr line, then `exit N` or the OS reason. Only success returns stdout for the existing line relay. `launchServe` still collapses failure whitespace and emits one warning with retry advice, never turning a started team into a failed up.
- `internal/closing/telemetry.go#runBoundedCommand`: discard stdout for `"telemetry", "stop"` and `"telemetry", "export", "--final"`. Keep the configured OTLP timeout plus 15 s and plus 5 s respectively. Preserve pipe setup error text, `no bin/factory` for **any** start error, `no answer in %g s` for timeout and the context error for cancellation. On failed wait use the last nonempty stderr line, then `status N` or the wait error. `closeTelemetry` retains distinct warnings, export retry advice and the original summary and result.

Keep command, `"no bin/factory"` and advice literals in their current files: `factory-agents` tasks 7–8 and `factory-close` tasks 9–10 include source checks. Do not move or rewrite existing proofs. New checks live in separate `slim_lifecycle_test.go` files in `internal/agents`, `internal/closing` and `internal/cli`. `slim-board` (FS-03) and `slim-startup` (FS-05) merge first; neither edits these files. Reuse their surrounding runtime and fixtures without changing the watch loop, Core control, launch filters, verify scripts or shared test harness. No other queued file overlap identified.

## Options Considered

- **Extract the existing explicit-pipe pattern.** This preserves independent timing of exit and drain. The old close path sets `cmd.Stdout = io.Discard`, a non-file writer: Go starts a copy goroutine and `Wait` can still be waiting for EOF after the child exits. Nil stdout discards the same output without a hidden pipe or waiter. This matters when a descendant inherits only stdout.
- **Use `CommandContext` and `WaitDelay` instead.** Default cancellation kills only the direct process. Automatic copies and a wait delay can change a successful exit into a pipe error. Restoring the injected timer, group kill, separate bounded captures and caller-specific outcomes would still need custom coordination.
- **Delete the CLI calls.** This would bypass the approved hand-off, permission and telemetry command boundaries. Sharing the entire service lifecycle would also confuse immediate group termination with graceful service shutdown.

## Simplicity And Elegance Review

Extract below command construction and above OS primitives. One common wait, one interruption path, one per-stream capture routine. No runner interface, new clock, command registry or test switch. Sharing only the kill call leaves two wait and drain policies; sharing the warning text loses `exit` versus `status` and the different start errors. Inspect the final production diff for removal of both old loops and for a single call path from all three commands. Leave unrelated Git and notifier subprocesses alone.

## Failure Modes And Tradeoffs

- An inherited writer must not delay a completed helper until its command timeout. A read deadline can truncate late output; preserve the current short drain and prefix limit, not a promise to collect descendants' later writes. A helper writing far beyond the limit may block until interrupted, as before.
- A timer and wait can become ready together. Preserve the selected outcome; do not assert a winner for a tie. Test each strict order. A group kill can race process exit; use only the private group established at start and still join the waiter. No retries against a possibly reused PID.
- Readers and the waiter must finish on every started path. A successful exit alone does not prove that, and an unresponsive child cannot be declared reaped merely because a signal was sent. Keep the joins even on error. A start failure has no child to reap.

## Verification Plan

### Process controls

Exercise the real default adapters with disposable executables, not a mocked runner. Drive exit first for success and nonzero status, and interruption first for both clock and cancellation. Use the existing `Options.After` in both packages and record the specific requested duration. For `OTEL_EXPORTER_OTLP_TIMEOUT=500` expect 15,500 ms for stop and 5,500 ms for export; expect 30,000 ms for detach. Use independent wall-clock fail-safes, not elapsed-time assertions. Mark test duration literals with `// clock-bound`.

Use `t.TempDir()` and a gated fixture that publishes the direct PID, same-group child's PID and readiness only after acquiring private lifetime locks. Check PGIDs before triggering anything. Start a separate control process in another group. Signal timer readiness through a channel **after** registering that exact duration with `clocktest.Clock`; wait for both barriers. Advance just short of the deadline while the helper is blocked, then to it. In cancellation cases use `context.WithCancel` without advancing. Check the group members are no longer running (released lifetime locks and disappearance or zombie state), while the control still holds its lock and responds. Check the recorded direct PID with `syscall.Wait4(pid, &status, syscall.WNOHANG, nil)` immediately on return: only `ECHILD` passes, not zero or a newly collected child. Include interruption during output. Do not require orphan reaping by a particular init system.

For exit first, withhold deadline and cancellation; let the direct child exit only once a descendant has inherited the chosen stream and signalled readiness. Test stdout alone and stderr alone, including discarded stdout on close. Require return with the programmed outcome while the descendant still holds its lock and can acknowledge a release request. In all cases bound setup, observation and teardown separately; `t.Cleanup` releases gates, stops only verified fixture processes and waits for test-owned children even on failure.

Check bounded capture with known byte patterns at and just past the boundary, including a diagnostic at the end of the retained prefix and a differing suffix. Check both streams and noisy discarded stdout. Repeat focused cases under `-race`. Inspect the common code for all setup cleanups, closed descriptors and joins; the race detector alone does not prove resource ownership.

### Caller checks

Use the existing fake Core and round fixtures. Exercise both telemetry modes, start refusals, partial batch, dry run and non-up actions. Include successful multi-line relay and errors with partial stdout, blanks, spaced diagnostics, empty stderr, missing and non-executable programs, timeout and cancellation. Compare exact warning count, reason, advice, caller result, stdout and persisted launches. Use the real default path for subprocess observations; `TestCoreUpServeHandoff` also checks the override, launch lock and watcher identity.

Give the test parent readable sentinel stdin in an isolated subprocess, not global stdin in a parallel test. Have the actual stand-in distinguish EOF from the sentinel or a read error and record argv boundaries, selected Core and inherited environment set by `t.Setenv`. Send the roster writer and the executable's invocation record to a common append-only fixture file; assert the final roster row precedes the one invocation. Retain a separate check of the unmodified output.

Use `internal/closing/r6_test.go` fixtures for an independent held daemon lock and a control with no lock. Compare with a clean close on equivalent input. Record helper arguments and attempts, including both failures in one close. Check caller-specific fallbacks and unchanged summary. Exercise unsuccessful close (1 and 2), enabled and disabled close, a real watcher releasing both locks without redundant stop and the independent daemon case. Keep the existing focused `TestClose_R6_AC10_StopsServeBothTelemetryModes` collector and call-log check, not just a mocked stop. For order, route caller stderr and the stand-ins' argument records into one file opened with `os.O_APPEND` (not via buffered shell capture). Use a synthetic open Claude session and fake live record as in `TestClose_R6_AC6_OpenClaudeSessionsSingleHerdrReadOnly`. Require stop, its failure warning, the actual session notice and one final invocation in that order. Compare warnings separately from the fixture records.

### Compiled round

Follow `verify-factory` **Drive** and **Evidence**, `round-lifecycle` and `telemetry-export` from a new targeted Go scenario in `internal/cli`, using the helper's launch, doctor, exec and cleanup as in `internal/cli/slim_startup_test.go`. No suite rerun. Use fresh physical scratch paths with spaces, unique prefixes, isolated homes and locks, fake Core and no ambient export. Keep the tree stable. Record build identity, doctor, command exits and streams, registrations, fake calls and state outside scratch. Check cleanup on failure too, no surviving service or connector, and evidence present after cleanup.

Run with telemetry disabled and with a disposable loopback collector (`--allow-loopback-otel`, synthetic metadata only). Compare the printed PID after the roster with the PID file, held lock and doctor before close. Include reuse by starting serve before up in a fresh round. After successful close require the closed marker, stopped PID, released locks and intact workers before cleanup. Disabled mode leaves telemetry absent. In enabled mode observe `round.closed` and a final `factory.round` span at the receiver, not merely a flag or spool entry. Check absence of a final root before close. Keep interruption and inherited-pipe faults in process tests, never by changing the verified binary.

### Testability Matrix

Review of the drafted design, Go 1.22. Anchors refer to the verification sections above. These are automated checkpoints because the observations require real child processes, service locks or a loopback receiver. No live third party is needed.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | Process controls: gated writer, exit 0 or 7 | Result before writer release | Worked example: success or exit 7, writer still responsive | contract | checkpoint | G1 |
| `R1.AC2` | Process controls: arm and advance each deadline | PIDs, locks, control reply and timeout | Invariant: only helper group stops at the stated limit | contract | checkpoint | G2 |
| `R1.AC3` | Process controls: cancel with timer held | Group liveness and result | Invariant: same isolation, cancellation not timeout | contract | checkpoint | G3 |
| `R1.AC4` | Process controls: each termination with active output | Parent wait on recorded PID at return | Invariant: `ECHILD` in all cases | contract | checkpoint | G4 |
| `R2.AC1` | Caller checks: live up in both modes and excluded paths | Roster and helper receipt, stdin, argv and environment | Stated value: one exact post-list call with EOF, otherwise none | contract | checkpoint | G5 |
| `R2.AC2` | Compiled round: fresh and prestarted service | CLI lines, doctor, PID and held locks | Invariant: one live watcher matching output, no disabled telemetry state | end-to-end | checkpoint | None |
| `R2.AC3` | Caller checks: startup failures and interruption | Streams, return and register | Worked examples: one exact warning, no failed output, team intact | contract | checkpoint | None |
| `R2.AC4` | Caller checks: independent lock, released locks or failed close | Stand-in call file and live locks | Stated value: one stop only on success with residual lock | contract | checkpoint | None |
| `R2.AC5` | Caller checks: failed stop, open session, disabled and refused controls | Ordered notice and invocation file, summary | Invariant: one final after notices only for enabled success | contract | checkpoint | G6 |
| `R2.AC6` | Caller checks: fail stop and export separately and together | Exact stderr, stdout and result | Worked examples: one warning per failure, clean summary and success | contract | checkpoint | None |

- G1 `R1.AC1` — Controllability: neither `internal/agents/telemetry.go#osStartServe` nor `internal/closing/telemetry.go#runBoundedCommand` controls descendant EOF. **Accepted**, Process controls: gate an inherited writer separately from direct exit, including close stdout.
- G2 `R1.AC2` — Controllability: child readiness can precede registration in either adapter. **Accepted**, Process controls: pair the duration-specific `After` signal with group readiness; use a separate live control.
- G3 `R1.AC3` — Observability: cancellation text alone cannot show group termination. **Accepted**, Process controls: check independent lifetime locks and control response with the timer withheld.
- G4 `R1.AC4` — Observability: a dead PID need not be reaped. **Accepted**, Process controls: immediate parent `Wait4` check on the published direct PID, never a later poll for eventual reaping.
- G5 `R2.AC1` — Observability: a returned line cannot prove when the real invocation started; ambient stdin may already be empty. **Accepted**, Caller checks: shared ordered receipt and a known nonempty parent input.
- G6 `R2.AC5` — Observability: separate files lose the order across `internal/closing/telemetry.go#closeTelemetry` and the export child. **Accepted**, Caller checks: one append-only transcript including an actual session notice.

The end-to-end row needs the verified binary: a stub cannot show that the reported PID still owns the service after the CLI returns. The collector is an additional check on the effect of final export, not the oracle for invocation order. All six changes use test fixtures only. No rejected changes, oracle gaps or unverifiable criteria remain.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | One owner for a short-lived process; process controls for exit, group termination, cancellation and reaping. |
| `R2` | Contract review and caller policy; caller checks plus compiled round for hand-off, graceful shutdown, export and diagnostics. |
| `NFR1` | Simplicity review and production diff: three calls, one process implementation, no parallel wait loop in either adapter. |
| `NFR2` | Per-stream prefix and bounded drain; inherited-writer and interruption probes, reader and waiter joins, focused race runs. |
