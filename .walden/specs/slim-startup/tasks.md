---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-20T19:09:59Z
last_modified: 2026-12-20T19:25:06Z
approved_fingerprint: sha256:beb4440d2341af67c1a401115f406a27da676c14abf2f4414f7b4fd1b0c659b0
source_design_approved_at: 2026-12-20T19:03:07Z
source_design_fingerprint: sha256:41547fceb6f19bca389f60dfdcd5bbded808e5cf7a48edb850edddbf67b0b267
---

# Implementation Plan

Add only the two test files named in the design. Keep all cases mandatory. Use private fixtures, explicit barriers and bounded waits. Mark duration literals with `// clock-bound`. Each proof prints the Go transcript, requires exactly one named top-level pass and rejects skipped cases. The race detector covers the test process, not the separately built CLI.

- [x] 1. Compare the two startup histories and report the decision
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC3`, `NFR1`, `C1`
  - Design: Architecture (Startup trace, Filter comparison, Decision record), Verification Plan
  - In `internal/agents/slim_startup_test.go`, drive a successful A, B batch through `cli.Main`. Match the two ordered runs to distinct on-disk reservations and completed launch-only subscriptions on the selected Core. Check the returned addresses against the fake. Exclude control and watcher traffic.
  - Replay the captured requests with the three observers. Check the empty snapshots and the design's exact event sequences through B idle, including A done only on the round stream during B's start. Separately require the foreign address only in the launch snapshot. Use a fresh round-only replay for the second call history.
  - Apply the same latest-filter check to both captured histories. Require two matches for the command and two mismatches for the round replay. Check and print the observations and the NO-GO report specified in Decision record, including task 8, the named test, the plain protocol rule, the hypothetical connection saving, extra handling and the approval needed to reconsider. Do not implement shared startup.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -race -v -count=1 -run '^TestSlimStartupComparison$' ./internal/agents | awk '{print} /^--- PASS: TestSlimStartupComparison / {n++} /--- SKIP:/ {s++} END {exit (n != 1 || s != 0)}'"]
      expect_output: "--- PASS: TestSlimStartupComparison ("
      covers: ["R1.AC1", "R1.AC2", "R1.AC3", "NFR1", "C1"]
      timeout: 5m

- [x] 2. Exercise the second worker's startup and recovery through the command entry point
  - Requirements: `R2.AC1`, `R2.AC2`, `R2.AC3`, `R2.AC4`, `R2.AC5`, `NFR1`
  - Design: Verification Plan (Command cases), Failure Modes And Tradeoffs
  - Extend the same file. Disable automatic status, report A idle explicitly, omit B's role argument and enable C after B in failure cases. Check attempted operations as well as accepted ones. Never infer ordering from a delay.
  - Collision: seed a live foreign match before B subscribes. Require exit 1 with `launch label already in use`, only A run and no input, kill or removal of the foreign terminal.
  - Readiness: report A done while B starts. Force B idle before the reply and separately after binding. At each send attempt, check B's durable binding, actual idle status and preceding fresh idle inspection. Require one attempt and one accepted prompt for B's role path at B's address, none for A. Cross both orders with confirmed and unconfirmed submission: ready and exit 0 only on confirmation, otherwise bound and exit 1 without resend. With only A ready and B then blocked, require no send attempt through failure.
  - Early block: publish B blocked then idle before the reply. Check final fake idle but exit 1 naming B, address and block, no input, C run or watcher. Check both original names and addresses in `agents list`, and both launch IDs, addresses and phases in the register: A ready, B bound. Retry only B with `agents add` and require exit 1 with `<B> is already running in <address>` using the actual values, unchanged identities and no new run.
  - Disconnect: inject and observe the first B event error. Record completed session closes by subscription as in Command cases. At `cli.Main` return, before cleanup, require B's own close after injection, exit 1 for B, only A and B subscribed and run in order, no send, reconnect, C run or watcher.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -race -v -count=1 -run '^TestSlimStartupCollision$' ./internal/agents | awk '{print} /^--- PASS: TestSlimStartupCollision / {n++} /--- SKIP:/ {s++} END {exit (n != 1 || s != 0)}'"]
      expect_output: "--- PASS: TestSlimStartupCollision ("
      covers: ["R2.AC1", "NFR1"]
      timeout: 5m
    - command: ["bash", "-o", "pipefail", "-c", "go test -race -v -count=1 -run '^TestSlimStartupReadiness$' ./internal/agents | awk '{print} /^--- PASS: TestSlimStartupReadiness / {n++} /--- SKIP:/ {s++} END {exit (n != 1 || s != 0)}'"]
      expect_output: "--- PASS: TestSlimStartupReadiness ("
      covers: ["R2.AC2", "NFR1"]
      timeout: 5m
    - command: ["bash", "-o", "pipefail", "-c", "go test -race -v -count=1 -run '^TestSlimStartupEarlyBlock$' ./internal/agents | awk '{print} /^--- PASS: TestSlimStartupEarlyBlock / {n++} /--- SKIP:/ {s++} END {exit (n != 1 || s != 0)}'"]
      expect_output: "--- PASS: TestSlimStartupEarlyBlock ("
      covers: ["R2.AC3", "R2.AC5", "NFR1"]
      timeout: 5m
    - command: ["bash", "-o", "pipefail", "-c", "go test -race -v -count=1 -run '^TestSlimStartupSessionClose$' ./internal/agents | awk '{print} /^--- PASS: TestSlimStartupSessionClose / {n++} /--- SKIP:/ {s++} END {exit (n != 1 || s != 0)}'"]
      expect_output: "--- PASS: TestSlimStartupSessionClose ("
      covers: ["R2.AC4", "NFR1"]
      timeout: 5m

- [x] 3. Verify recovery after a real pipe disconnect in a scratch round
  - Requirements: `R2.AC4`, `R2.AC5`, `NFR1`, `C1`
  - Design: Verification Plan (Compiled disconnect), Failure Modes And Tradeoffs
  - In `internal/cli/slim_startup_test.go`, follow the verify-factory round lifecycle recipe. Launch a private guarded fixture, require `doctor=OK` and empty state, and use `exec` for each compiled CLI command. Pause `agents up` before B's run with A ready and B reserved. Set working, release, then require B bound and its subscription PID live before dropping the stream.
  - Check exit 1 and `could not start <B> in <address>: hc: connection closed` on stderr with actual values and no `180` in the cause. Require exactly two interleaved non-team subscriptions and runs in the call log, no send, reconnect, later launch, watcher or service PID. Check connector exit before cleanup for hygiene only. Task 2 proves session closure.
  - From fresh processes inspect `agents list` and retry `agents add` for B alone. Check both original names and addresses against fake state, A ready and B bound in the register, unchanged labels and the same exit 1 refusal as in task 2 with no new run. Save build identity, doctor, command outputs and exits, register, fake state and calls outside scratch. Always clean up and check that scratch and children are gone and evidence remains.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -race -v -count=1 -run '^TestSlimStartupDisconnectRecovery$' ./internal/cli | awk '{print} /^--- PASS: TestSlimStartupDisconnectRecovery / {n++} /--- SKIP:/ {s++} END {exit (n != 1 || s != 0)}'"]
      expect_output: "--- PASS: TestSlimStartupDisconnectRecovery ("
      covers: ["R2.AC4", "R2.AC5", "NFR1", "C1"]
      timeout: 10m
