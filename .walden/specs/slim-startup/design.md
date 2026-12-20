---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-20T19:03:07Z
last_modified: 2026-12-20T19:03:07Z
approved_fingerprint: sha256:41547fceb6f19bca389f60dfdcd5bbded808e5cf7a48edb850edddbf67b0b267
source_requirements_approved_at: 2026-12-20T17:50:55Z
source_requirements_fingerprint: sha256:af8d78bb926fce706c3b55b56b3c4e1475a51ebfeea40ee0fe0b100e53af04db
---

# Feature Design

## Architecture

Keep one short-lived stream per launch. Add two Go 1.22 test files only. The first exercises the command with an in-memory Core and prints a reproducible comparison. The second exercises the built CLI through the scratch connector. Neither installs a second launcher. There is no production switch, new dependency, or change to an approved proof.

### Startup trace

In a new `internal/agents/slim_startup_test.go` (`agents_test`), use the `cli.Main` entry and scratch layout of `core_readiness_test.go`. Supply `herdrtest.NewCore`, private role files, inert executables and a local watcher stub that records invocation. Keep the package's isolation guard. Give A its role argument and omit B's. Include an enabled C after B in failure cases. Use different names and roles. Use the selected fake Core for all calls; never resolve a host worker.

Read `Core.Calls()` in order. It includes rejected attempts. Also mark each successful `events.subscribe` in `Core.After` and require its matching mark in `Core.Before` for `terminal.run`. Protect hook observations with a mutex. Return errors to the test rather than failing from a worker goroutine. For a successful two-row `agents up`, print the startup subsequence: subscribe A, run A, subscribe B, run B. Require two event opens pinned to the selected Core, two completed launch-only subscriptions before their respective runs, distinct nonempty launch IDs and one common round. Check the name order against the literal team, the IDs against the reservations on disk at run time, and the eventual addresses against the fake's records. Count neither control hellos nor the watcher as startup subscriptions. `internal/agents/core_plan.go` reuses a checked control session; `core_start.go` opens the streams separately.

### Filter comparison

Replay those two captured run requests against a fresh `internal/herdr/herdrtest/core.go` store with automatic status disabled. Use one control session and three observation sessions: one round subscription installed before A and one new launch subscription immediately before each run. Read `Session.Subscribe` snapshots and `Next` events, not the fake's backing store. Close A's launch session after A is ready. The round session spans both starts. Exercise only public `herdr.Session` operations.

All three initial match sets are empty. Both active observers get A created, A idle. After B is created, report A done, B blocked, B idle. The round observer gets B created, A done, B blocked, B idle. B's observer gets B created, B blocked, B idle. Compare exact address, kind and root status through the final B idle, in order. Use the last common event as a barrier, not a timeout to infer that A was filtered out. In a separate store seed a foreign round with B's launch label before subscribing. The round snapshot is empty and the launch snapshot contains just the foreign address. Do not run B in this case. This is an artificial collision, not a probability estimate.

For a round-only trace, replay the same two run requests once more on a fresh store with just the control session and the round observer. Capture `Core.Calls()` from this replay. Require the startup subsequence to be one round subscription, run A, run B. Do not construct the trace from expected calls or remove launch subscriptions from the three-observer replay.

### Decision record

The verbose comparison test prints both observed traces, snapshots and two event lists, followed by the decision only after all comparisons pass. The report is the evaluation artifact. No generated file is checked in. Require the verdict **NO-GO** for this observation. Apply the historical condition to the captured filters: immediately before each run the latest subscription must select that launch ID. Use the same predicate on both call histories. Require a match for A and B in the command trace and a mismatch for each in the round-only replay. Check the emitted report against the required verdict, named sources, observed differences, hypothetical saving, extra handling and approval boundary below. A constant verdict without the two traces is not evidence. Cite `factory-herdr-core` design, Preflight and startup, task 8 and `TestCoreOrderedLaunchAndBinding`. Core 0.1.23 `schema/README.md`, Events, says a plain connection carries only notifications after subscription. It cannot install the next launch filter.

Report two observed launch subscriptions versus one round observer for the two starts. Avoiding one startup connection here is hypothetical. Sharing would require separating prior members' events, preserving early event order until binding, restoring the foreign collision check and deciding which starts to abandon on a shared disconnect. It fails the existing filter check even if all expected readiness events arrive. Reconsider only with explicit operator approval to revise the previous design and proof plan and evidence for equivalent isolation and recovery. Do not claim timing or cost savings.

## Options Considered

A round stream already suits a watcher, but it has no fresh per-launch snapshot. Adding a list call per launch still does not satisfy the subscription check. Retaining both streams in production adds connections instead of removing them. A paper decision alone would miss the different event populations and leave the partial-start behavior untested.

## Simplicity And Elegance Review

The comparison reads events without implementing a dispatcher or predicting readiness. Use existing hooks and files instead of adding a clock, an ID generator or instrumentation to the runtime. Only the process and recovery check needs a build. No shared files change: use the control reuse from slim-connections first, leave its `herdrtest` implementation untouched and keep these new tests independent of subsequent lifecycle work.

## Failure Modes And Tradeoffs

A final idle record can hide a preceding block. Order the reports at the source and distinguish an attempted send from a confirmed submission. A name conflict on A could mask a duplicate B: retry B alone. Treat missing events, an early process exit, malformed evidence, a timeout or failed cleanup as a failed test. Bound blocking reads, release barriers and join workers on all paths. The fake models the published protocol, not a live Core, and the comparison establishes no throughput result.

## Verification Plan

Use focused, uncached, verbose Go tests with the race detector. Each top-level test must run its cases without skips. Use `t.TempDir`, explicit synchronization and bounded failure guards, with `// clock-bound` on duration literals. No sleep determines order. Re-verification writes only to disposable locations.

`TestCoreOrderedLaunchAndBinding` already checks per-run filters and binding. `TestCoreUncertainLaunchRecovery` covers partial starts with uncertain outcomes. Reuse the two-worker comparison for the ordered trace. In the new tests, go beyond `TestCoreReadinessAndFallback` only where a batch changes what can go wrong: a foreign match, A's reports while B starts, stopping before C, closing the right session and refusing a live B retry. Do not copy its single-worker table.

### Command cases

Set `Core.InitialStatus = ""` in every case below, including Collision and Early failure. In `Core.After` for A's run, report A idle. Publish no status for B except those specified by the case. This keeps an automatic idle from preceding the injected block or disconnect.

- Collision: in `Core.Before` for B's subscription, insert a differently named live terminal in another round using the requested launch ID. Require `launch label already in use`, exit 1, A alone started, no B run, and no input, kill or removal of the foreign terminal.
- Readiness: during B's start report A done, then B idle either in `Core.After` before the run reply or only after reading B bound on disk. Check every send attempt at `Core.Before` against the persisted bound identity and the target's actual status. Require a fresh B get returning idle before submission. Also run a negative case: A done during B's start, B never idle, then B blocked. Require zero send attempts through failure. This checks isolation without relying on an instantaneous empty capture. Require one accepted role prompt for B's role path and address, ready and exit 0 only on `started: true`. Repeat with false: one acceptance, exit 1, bound, no resend. No input for A.
- Early failure: in the second run's `After` hook publish B blocked then idle before returning. Confirm the last fake status is idle. Require exit 1 naming B, its address and the block, no fallback, C run or watcher. Compare `agents list` and `state/terminals.json` with A ready and B bound at the original addresses. Retry `agents add B` while B is live: require `<B> is already running in <address>` with the actual name and address, no extra run and no change of identity.
- Disconnect: run `agents up` with A, B and C enabled. In `Core.After` return `herdr.ErrDisconnected` on the first `event` for B's address (`t2` in this empty store). Require the injection to fire. Record completed closes as described below. Require exit 1 for B, exactly A and B subscribed and run in order, no send attempt, no reconnect, no C run and no watcher invocation.

For Disconnect, supply a test-only `herdr.Client` wrapper through `cli.Env.Herdr`. Wrap each successful `Open` in a distinct struct embedding `herdr.Session`. Record each successful `Subscribe` filter on its session and mark `Close` complete only after delegating it. Protect the records with a mutex. In the goroutine calling `cli.Main`, snapshot the records immediately on return, before notifying the test or running cleanup. Require a completed close on the session subscribed to B's reserved launch ID after the injected error. A control or A session close does not count. The hook returns an error without closing the session. Omitting `session.Close()` in `internal/herdr/stream.go`'s `follow` must fail this check even if the command returns the expected error.

### Compiled disconnect

Add `internal/cli/slim_startup_test.go`. Follow verify-factory's round lifecycle recipe and `internal/cli/core_fixture_test.go`: canonical private scratch root, unique prefix, separate evidence, `verify-factory.sh launch`, `doctor` and `exec -- bin/factory` for every user command. Use the guarded `fake-hc.py`, default telemetry off, no ambient identity. Require empty initial state. Give the second row no role argument and retain later enabled rows.

Start `agents up` with `pause-name` set to the second full name and `hold.before-run` present. At `waiting.before-run`, A is ready and B reserved. Set `initial-status` to working before releasing the hold. Wait for B bound. Identify B's subscription PID in `fake-core/calls.jsonl` and require its `client.<pid>` marker present. Then create `fail-stream`. Require exit 1 and `could not start <B> in <address>: hc: connection closed` on stderr with the actual name and address. Reject `180` in the failure cause (after the address). Check the fake call log for exactly two non-team subscriptions interleaved with two runs and no send, reconnect, later run or watcher. Check for no surviving connector before cleanup as fixture hygiene only. `fail-stream` makes the fake exit and unlink its marker even with stdin open. Neither process exit nor marker removal proves that the command closed the session. Require no service PID and the same inspection and B-only retry as for the block. Compare names, labels and addresses with `fake-core/state.json`. Capture build identity, doctor result, outputs, exits, register and call log outside scratch. Always run `cleanup`, verify scratch and child removal and evidence survival. Keep the source tree stable from launch through doctor.

### Testability Matrix

Review of the drafted design. Go 1.22. The anchors below refer to the command, Core sessions, files and scripts named above. The in-memory cases need only private test fixtures. The in-process disconnect proves session closure. The compiled checkpoint separately checks the CLI diagnostic on real pipe EOF, lack of a detached service and recovery from another process.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | Startup trace: up A, B | Completed subscriptions, calls, reservations | Invariant: own filter before each ordered run | contract | inner loop | Completion |
| `R1.AC2` | Filter comparison: replay A, B and seed foreign B separately | Snapshots and ordered Next results | Worked timelines above, including A done and foreign address | contract | inner loop | None |
| `R1.AC3` | Decision record: command and round-only replay | Both call histories and report | Task 8 invariant and specified no-go reasons | example | inner loop | Trace source |
| `R2.AC1` | Command cases: inject foreign match at subscribe | CLI failure and Core calls | Label conflict, only A runs, foreign terminal untouched | contract | inner loop | None |
| `R2.AC2` | Command cases: vary B idle order and confirmation, A alone ready | Register at send, calls, accepted text and exit | Bound B, one prompt only after B ready, success only if confirmed | contract | inner loop | Isolation |
| `R2.AC3` | Command cases: block then idle before reply | Exit, diagnostic, sends, register | Exit 1 for B blocked at its address, still bound, no input | contract | inner loop | Initial status |
| `R2.AC4` | Command cases: fail B's event read with C enabled | Session closes at command return, exit, calls, watcher stub | B closed, exit 1, no retry, input, C or watch | contract | inner loop | Lifetime |
| `R2.AC5` | Command cases and Compiled disconnect: list then retry B after block and EOF | Roster, register and run count | Same two identities, A ready, B bound, zero new runs | end-to-end | checkpoint | None |

- `R1.AC1` — Observability: attempted subscriptions do not show completion. Startup trace: pair the existing After and Before hooks. Accepted.
- `R1.AC3` — Oracle: a hand-written round trace could confirm itself. Filter comparison: capture a separate round-only replay and check both traces against the same rule. Accepted.
- `R2.AC2` — Controllability: a quick B idle could mask input triggered by A. Command cases: keep B non-ready through a terminal block in the negative case. Accepted.
- `R2.AC3` — Controllability: the default idle can make B ready before the block. Command cases: disable automatic status and report A idle explicitly. Accepted.
- `R2.AC4` — Observability: the fake exits on its own. Command cases: record completion of B's `Session.Close` in process before test cleanup. Accepted.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | Startup trace, Filter comparison and Decision record: command order, side-by-side observations and the contract decision. |
| `R2` | Command cases and Compiled disconnect: initial conflict, both readiness orders, confirmation, early block, lost stream and live retry. |
| `NFR1` | Verification Plan: private fixtures, ordered hooks, file barriers and bounded cleanup. |
| `C1` | Architecture: public plain-mode semantics and test-only additions. |
