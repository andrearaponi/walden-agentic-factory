---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-20T20:05:32Z
last_modified: 2026-12-20T20:13:18Z
approved_fingerprint: sha256:c4c19b6a5986c1b009e2749b9de69c6accc611dd42c8ffebfbec053f7ba53c2e
source_design_approved_at: 2026-12-20T19:50:34Z
source_design_fingerprint: sha256:15f2106c3cfdb67667ce345790f21a531d236d19421d0600afdfbb0332120aa4
---

# Implementation Plan

Keep the existing tests and proof plans intact. Put new checks in `slim_lifecycle_test.go` in the packages below. Share test fixture support where it avoids duplicating process controls. No production test hooks. Require every case, the named top-level passes and no skips. The race detector covers the Go tests, not a separately built CLI.

Use the existing isolated test environment, private temporary folders, fake Core, synthetic sessions and silent notifiers. Set the endpoint, SDK switch, timeout and metadata capture explicitly with `t.Setenv`. Never rely on ambient stdin, an installed command or a prebuilt executable. Bound setup, observations and teardown separately in each case. Register cleanup before releasing gates. On failure release blocked writers, stop only identified fixtures, wait for test-owned children and check for survivors. Use wall time only as a fail-safe, not a pass threshold. Give the controlled writers a longer fail-safe than the return check. A writer that exits on its own does not count as a release. Mark test duration literals with `// clock-bound`.

- [x] 1. Replace both process loops and test each adapter against real process groups
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `R1.AC4`, `NFR1`, `NFR2`, `C1`, `C2`
  - Design: Architecture (One owner for a short-lived process, Caller policy), Verification Plan (Process controls, G1–G4), Simplicity And Elegance Review
  - Implement `internal/boundedexec/run.go` and use it from `internal/agents/telemetry.go` and `internal/closing/telemetry.go`. Keep argument construction, diagnostic literals and policy at the call sites. No change to watcher or daemon control. Inspect the production diff as well as the import check: both adapters must call the same runner, neither may retain a second wait, pipe or kill loop. Check partial setup and start cleanup, one direct wait, the common 50 ms read deadline and fallback close, reader joins, and nil discarded stdout without a hidden copy.
  - In `internal/agents` and `internal/closing` drive `osStartServe` and `runBoundedCommand` directly with disposable stand-ins. Cover detach, stop and final export. On **every** started path, as the first check on return in the calling goroutine, use `Wait4` with `WNOHANG` on the published direct PID. Require `ECHILD`, never a zero result or collection by the test. No polling for this assertion.
  - Exit first: withhold both interrupts. Gate exit 0 and 7 on a same-group descendant inheriting just stdout or just stderr, separately, including discarded stdout. Verify the intended descriptor is open. Require the original success or `exit 7` / `status 7` with empty stderr before releasing the live writer. Check its lifetime lock and a fresh response after return. A timeout or cleanup-induced EOF fails.
  - Interruption first: for each command, drive both timeout and cancellation during output. Verify the direct leader, a distinct same-group child, an independent control group and their lifetime locks. Also include a descendant in a new session holding stdout and stderr open in **both** orders for both capture and discard. Verify its separate group and inherited descriptors before interruption. Require return before releasing it. Both the escaped writer and the control must still hold their locks and answer fresh requests after return. Require the helper and same-group child to stop (locks released and absent or zombie), not orphan reaping by init.
  - Pair fixture readiness with a signal sent after `clocktest.Clock.After` registers the exact timer. Use 30,000, 15,500 and 5,500 ms respectively. Advance to one tick short, check the group still running and the call pending, then to the limit. Separately cancel with the clock held. Require the corresponding `no answer in 30 s`, `no answer in 15.5 s`, `no answer in 5.5 s` or `context canceled`, not partial diagnostics. Tasks 2 and 3 check the timers supplied by actual callers.
  - Compare successful captured stdout and failing stderr against independently constructed 65,536 and 65,537 byte inputs. Put a last diagnostic at the prefix boundary and a distinguishing byte beyond it. Require exactly the first 65,536 bytes of stdout and the retained diagnostic for each adapter's stderr. Include simultaneous writes and successful close helpers that write well over the cap to discarded stdout. Both race runs must pass all cases.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "rc=0; go test -race -p 1 -v -count=2 -run '^TestSlimLifecycle(DetachProcess|CloseProcess)$' ./internal/agents ./internal/closing | awk '{print} /^--- PASS: TestSlimLifecycleDetachProcess / {a++} /^--- PASS: TestSlimLifecycleCloseProcess / {b++} /--- SKIP:/ {s++} END {exit (a != 2 || b != 2 || s != 0)}' || rc=1; go list -f '{{range .Imports}}{{println .}}{{end}}' ./internal/agents ./internal/closing | awk '$0 == \"github.com/andrearaponi/walden-agentic-factory/internal/boundedexec\" {n++} END {print \"runner imports:\", n+0; exit (n != 2)}' || rc=1; exit $rc"]
      expect_output: "--- PASS: TestSlimLifecycleCloseProcess ("
      covers: ["R1.AC1", "R1.AC2", "R1.AC3", "R1.AC4", "NFR1", "NFR2", "C1", "C2"]
      timeout: 10m

- [x] 2. Check the default hand-off from a live team start
  - Requirements: `R2.AC1`, `R2.AC2`, `R2.AC3`, `R1.AC2`, `R1.AC3`
  - Design: Architecture (Contract review and boundaries, Caller policy), Verification Plan (Caller checks, G5)
  - In `internal/agents` use `Up` with the fake Core, no `StartServe` override and a round path with spaces. Run the parent in an isolated subprocess with readable sentinel stdin. In both telemetry modes check a single receipt from the actual stand-in after the last roster line in one append-only transcript. Check EOF rather than a read error or the sentinel, selected Core, inherited test value and the four separate arguments `serve`, `--detach`, `--factory`, absolute round path. Check the original output separately, including multiline relay with CRLF and a stand-in returning `serve: already running (pid unknown)`. Do not change a real watcher's PID file. Require no receipt on dry run, refusal, partial batch, add, list or remove. Retain the existing override, launch-lock, authorization and watcher-identity check.
  - Exercise missing and non-executable files, nonzero exit with blank or spaced multiline stderr and partial stdout, timeout and cancellation. Use task 1's group and timer controls on the default path, including the actual 30,000 ms registration. Require success, an intact roster and ready registrations, no failed helper output and exactly `agents: factory serve did not start (<reason>): bin/factory serve --detach starts it` plus newline. Check `no bin/factory`, the OS permission reason, collapsed last nonempty line, `exit 7`, timeout and cancellation separately.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -race -v -count=1 -run '^(TestSlimLifecycleHandoff|TestCoreUpServeHandoff)$' ./internal/agents | awk '{print} /^--- PASS: TestSlimLifecycleHandoff / {a++} /^--- PASS: TestCoreUpServeHandoff / {b++} /--- SKIP:/ {s++} END {exit (a != 1 || b != 1 || s != 0)}'"]
      expect_output: "--- PASS: TestSlimLifecycleHandoff ("
      covers: ["R2.AC1", "R2.AC2", "R2.AC3", "R1.AC2", "R1.AC3"]
      timeout: 5m

- [x] 3. Check shutdown order and warning isolation at close
  - Requirements: `R2.AC4`, `R2.AC5`, `R2.AC6`, `R1.AC2`, `R1.AC3`
  - Design: Architecture (Contract review and boundaries, Caller policy), Verification Plan (Caller checks, G6)
  - In `internal/closing` drive `Run` using the R6 fixtures. Cross enabled and disabled with an independently held or absent daemon lock. Require exactly one `telemetry stop` only with the lock and one `telemetry export --final` only when enabled. Keep the real watcher test: both locks released before the daemon decision, no redundant stop, final export and collector receipt when enabled.
  - Record caller stderr and exact stand-in arguments in one append-only file. Include a registered live fake Claude worker with a synthetic open session. Require stop, its warning, the actual named session notice, one final call and its warning in that order when both fail. Also fail each alone. Check missing and non-executable programs (`no bin/factory`), last trimmed nonempty stderr line with internal spaces preserved, blank stderr (`status 7`), timeout and cancellation for each command. Isolate stop interruption with telemetry disabled and export interruption with no daemon. Use task 1's controls and require actual timer registration at 15,500 and 5,500 ms with `OTEL_EXPORTER_OTLP_TIMEOUT=500`.
  - Separate invocation records from diagnostics. Require one `close: the telemetry daemon did not stop (<reason>)` or `close: the telemetry of the round was not all exported (<reason>); bin/factory telemetry export sends the rest` line per failed call, none for successes. Require a successful result, closed marker and byte-identical nonempty stdout against a clean no-helper close with the same paths and inputs, despite noisy helper stdout. In `internal/cli` drive exit 1 (missing product) and 2 (invalid flag) with enabled telemetry, a held daemon lock and recording stand-in. Require neither helper, no closed marker and no successful summary. Include a successful control proving both receipts work.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -race -v -count=1 -run '^(TestSlimLifecycleShutdown|TestClose_R6_AC10_StopsServeBothTelemetryModes)$' ./internal/closing | awk '{print} /^--- PASS: TestSlimLifecycleShutdown / {a++} /^--- PASS: TestClose_R6_AC10_StopsServeBothTelemetryModes / {b++} /--- SKIP:/ {s++} END {exit (a != 1 || b != 1 || s != 0)}'"]
      expect_output: "--- PASS: TestSlimLifecycleShutdown ("
      covers: ["R2.AC4", "R2.AC5", "R2.AC6", "R1.AC2", "R1.AC3"]
      timeout: 5m
    - command: ["bash", "-o", "pipefail", "-c", "go test -race -v -count=1 -run '^TestSlimLifecycleCloseGate$' ./internal/cli | awk '{print} /^--- PASS: TestSlimLifecycleCloseGate / {n++} /--- SKIP:/ {s++} END {exit (n != 1 || s != 0)}'"]
      expect_output: "--- PASS: TestSlimLifecycleCloseGate ("
      covers: ["R2.AC4", "R2.AC5"]
      timeout: 5m

- [x] 4. Follow the watcher from the compiled hand-off to final export
  - Requirements: `R2.AC2`, `R2.AC5`, `C1`
  - Design: Verification Plan (Compiled round), Architecture (Contract review and boundaries)
  - In `internal/cli` follow verify-factory's round-lifecycle and telemetry-export recipes. Use fresh physical paths with spaces, unique prefixes and private homes, locks, sessions and fake tools. Use launch, doctor, exec and cleanup as in `slim_startup_test.go`. Verify build identity and `doctor=OK` before driving. Check empty registration and no service initially. Do not edit the tree or replace the built binary. Use default-off and separately a synthetic loopback collector with `--allow-loopback-otel`. Cover fresh start and reuse via prior `serve --detach` in a fresh round.
  - Require exit 0 for `agents up`, the complete roster then one matching `serve: started (pid <pid>)` or `serve: already running (pid <pid>)`. Compare with the live PID file, held service lock and doctor, including unchanged PID on reuse. Check the daemon lock only held when enabled. Require exit 0 for `close`, closed marker, service gone, locks free and all worker registrations and fake terminals intact before cleanup. Disabled leaves no telemetry state. Enabled: no final root before close, then `round.closed` log and final `factory.round` span received by the collector by close return. Do not run a separate export.
  - Save build identity, doctor, commands, exits and streams, state, registrations, fake calls and receiver summaries outside scratch. Log the identity and key observations. Stop the collector and clean up even on failure. Verify evidence survives cleanup and no scratch service, connector or directory remains.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -race -v -count=1 -run '^TestSlimLifecycleRound$' ./internal/cli | awk '{print} /^--- PASS: TestSlimLifecycleRound / {n++} /--- SKIP:/ {s++} END {exit (n != 1 || s != 0)}'"]
      expect_output: "--- PASS: TestSlimLifecycleRound ("
      covers: ["R2.AC2", "R2.AC5", "C1"]
      timeout: 10m

## Compatibility and hand-off

The new agent and closing tests also run inside the existing whole-package proofs. Before hand-off, replay the unchanged command at `factory-serve/tasks.md:371` (race, without its own telemetry scrub) and `script-event-hooks/tasks.md:139` (scrubbed), checking their original expectations. Report failures and elapsed time. Do not infer a performance change from a single run. Do not amend those plans or evidence. New adapter tests must work without a separate CLI build.

Send the following change to the owner of the Unreleased entry: close no longer reports a false `no answer in N s` or waits past the limit when a descendant of telemetry stop or final export keeps stdout open. No other user-visible change is intended.
