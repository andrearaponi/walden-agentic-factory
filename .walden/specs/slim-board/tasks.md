---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-20T19:00:32Z
last_modified: 2026-12-20T19:10:26Z
approved_fingerprint: sha256:521fdc1a09a428817906048754a06fda062a8ba5342bac0a242d23f6aa542833
source_design_approved_at: 2026-12-20T18:51:09Z
source_design_fingerprint: sha256:6eda63d2167b61778cdc20c88c0e93fb48e871277654af5b6d087e941e215222
---

# Implementation Plan

Add the named tests with their changes. Never skip a case. Use isolated fixtures, bounded barriers and controlled clocks, not sleeps. Mark test durations with `// clock-bound` on the same line. Check the repository clock guard with each change. Keep generated files in private temporary directories outside the checkout. Preserve existing tests and proof commands. In each pipeline propagate test failures and require the named PASS line, not the runner's overall status.

## Tasks

- [x] 1. Read a revision once and keep its file identity valid until invalidation
  - Requirements: `R1.AC4`, `C1`, `C2`
  - Design: Architecture (One revision per running command), Failure Modes And Tradeoffs, Verification Plan (Replacement and cleanup)
  - Notes: Add the reader in `internal/eventlog/poll.go`. Reuse `parse` and its fold, not a sequence-only key. Keep writes and ordinary `Log.Read` unchanged. In `TestSlimBoardRevision` check the returned events and state against worked histories after an initial absence, creation, repeat hit, cut tail, completion, truncation, removal, return, rename-over and unlink followed by recreation with no intervening poll. For both replacements verify equal length, mtime and last sequence but different recipients before checking the first new result. Change the path between open and read using the opener wrapper: a poll that sees the old file must see the new one on the next check. Observe the actual handles with `Stat` as in Replacement and cleanup, including the live handle after unlink, closure before reopening, fault disposal, forced refresh and repeated shutdown. Require no snapshot on stat/read/parse failure, and a fresh read after repair even at the last good stamp.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -count=1 -v -run '^TestSlimBoardRevision$' ./internal/eventlog | awk '{print} /^--- PASS: TestSlimBoardRevision /{ok=1} END{exit !ok}'"]
      expect_output: "--- PASS: TestSlimBoardRevision ("
      covers: ["R1.AC4"]

- [x] 2. Reuse wait selections and resume facts without authorizing delivery from a hint
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC4`, `R1.AC5`, `R1.AC6`, `R2.AC1`, `R2.AC2`, `R2.AC3`, `NFR1`, `NFR2`, `C1`, `C2`
  - Design: Architecture (Wait selection, Service and live decisions), Verification Plan (Work counts, Ordering controls)
  - Notes: After 1, wire `internal/wait/run.go` and share `watch.LastResumeSeq` via `internal/watch/rules.go` and `internal/serve/watch.go`. Close on every return including failed `begin`. Keep the cursor peek, actor lock and forced path read. In `TestSlimBoardWaitWake` run five fresh CLI waits with a silent Core after initial observation. Establish several completed idle ticks, an unrelated append and a cut eligible line with no delivery. Finish it just after a new tick is armed. Require the exact new event once on stdout, exit 0 and the right cursor by one advance of 200 ms in all five runs, without advancing to another tick. Compare with the literal bound, not `logEvery`. Also replace equal-size/mtime histories between ticks so an ineligible event becomes eligible, and check an answer routed by a question before the cursor.
  - Notes: In `TestSlimBoardLockedDelivery` drive wait before and after real inbox consumption, and both orders of a delivered prompt and wait. Block print using `LockHooks.BeforeLock` with the actor lock busy. Advance the cursor, add a prompt record or append a second candidate during contention. Check exact event numbers on both outputs, no duplicate, continued waiting after losing the only candidate, delivery of the next eligible one and monotone persisted cursor. Require read-only `inbox --since 0` replay including prompted events. In separate runs corrupt a complete line on a tick or only while print waits, the latter by same-length in-place overwrite and mtime restoration. Require exit 1, empty stdout, correct line number and `factory log verify` on stderr, unchanged cursor bytes.
  - Notes: In `TestSlimBoardWaitLive` consume setup events before measuring. On unchanged logs test the orchestrator's 20-minute holder report, assistant's 45-minute holder and no-wait reports, 30-minute blocking question and quiet limit in separate CLI waits. Check just before and at each boundary, exact output and exit, watch records and no repetition in another wait. Keep streams alive with heartbeats. Provoke working before expiry and after delivery, a live orchestrator wait starting or ending without an append, and stream loss before expiry. No stale stall, and an independent question still fires. Observe a new resume floor on a changed history and use the full interval again.
  - Notes: Add `tests/slim-board-counts.test.sh` (Bash 3.2) with a Python 3.9 standard-library reader via `python3 -B` on a here-document. `tests/run.sh slim-board-counts.test.sh` invokes it. For each case run `go test -count=1 -v -covermode=atomic -coverpkg=./internal/wait,./internal/watch -coverprofile="$profile" -run "^${name}$" ./internal/wait` with a fresh profile and check exit and exact top-level PASS for `TestSlimBoardWaitIdle` and `TestSlimBoardWaitIdleResume` separately. The former has no resume. Each runs one real watching wait with at least 128 consumed routed events plus unrelated events, fixed cursor and no reports. Count at least three completed ticks and two separately applied heartbeats via rearming before cancellation, no print. Supply expected total and routed sizes from the input recipe, not the selection helpers.
  - Notes: For each named function find the unique declaration and range over events in its Go source. Match profile path suffix and positions of the block containing the first executable statement and the block entering the range body. Require atomic mode, unique blocks, one entry and exactly the fixture's event count at the body, using routed count for `Fresh`. Check `For`, `Fresh` and shared `LastResumeSeq`. Fail closed on missing data, zero work, unexpected counts, a skip or failed subprocess. Reject profiles with a missing block or an extra pass in reader self-checks. Print the wait PASS below only after both profiles pass. This checks work, not elapsed performance. Review the diff for scans moved outside measured functions.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -count=1 -v -run '^TestSlimBoardWaitWake$' ./internal/cli | awk '{print} /^--- PASS: TestSlimBoardWaitWake /{ok=1} END{exit !ok}'"]
      expect_output: "--- PASS: TestSlimBoardWaitWake ("
      covers: ["R1.AC4", "R1.AC5", "NFR2"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -race -count=1 -v -run '^TestSlimBoardLockedDelivery$' ./internal/cli | awk '{print} /^--- PASS: TestSlimBoardLockedDelivery /{ok=1} END{exit !ok}'"]
      expect_output: "--- PASS: TestSlimBoardLockedDelivery ("
      covers: ["R1.AC6", "R2.AC3", "NFR2"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -race -count=1 -v -run '^TestSlimBoardWaitLive$' ./internal/cli | awk '{print} /^--- PASS: TestSlimBoardWaitLive /{ok=1} END{exit !ok}'"]
      expect_output: "--- PASS: TestSlimBoardWaitLive ("
      covers: ["R1.AC4", "R2.AC1", "R2.AC2"]
    - command: ["bash", "-o", "pipefail", "-c", "SLIM_BOARD_LOOP=wait bash tests/run.sh slim-board-counts.test.sh | awk '{print} /^PASS: slim-board wait scans$/{ok=1} END{exit !ok}'"]
      expect_output: "PASS: slim-board wait scans"
      covers: ["R1.AC1", "R1.AC2", "NFR1"]
      timeout: 15m

- [x] 3. Refresh service facts only on reload and keep live watches running independently
  - Requirements: `R1.AC2`, `R1.AC3`, `R1.AC4`, `R2.AC1`, `R2.AC2`, `R2.AC4`, `R2.AC5`, `NFR1`, `NFR2`, `C1`, `C2`
  - Design: Architecture (Service and live decisions), Failure Modes And Tradeoffs, Verification Plan (Work counts, Ordering controls)
  - Notes: After 2, replace the poller in `internal/serve/run.go`, keeping `Due` and the last live check outside the reuse decision. Extend the same counts script for `SLIM_BOARD_LOOP=serve` (default without a selector: run both groups). Use the command from 2 with `-coverpkg=./internal/serve,./internal/watch,./internal/round` and package `./internal/serve`. Run `TestSlimBoardServeIdle` (no resume, no open request) and `TestSlimBoardServeIdleResume` (resume, open request) separately with nonempty histories. Drive real `serve.Run` through at least three tick checks and two heartbeats separately, using loop completion and timer barriers before stopping. Count shared `LastResumeSeq` and `round.OpenMerges` entries and ranges over the history, not the range over items. Emit the serve PASS only after both profiles pass.
  - Notes: In `TestSlimBoardServeLive` use the real loop, isolated fake Core, captured notifications and persisted watch state. Fix stall, question and merge ages at 2, 3 and 4 minutes from a common origin. With no appends, check silence just before and the exact alert at each deadline, once only through more ticks and restart. Exercise telemetry off and the isolated sample loop on. Test an intervening recheck with the first request's original deadline and key, a cancellation before expiry, and resume rebasing. Drive work resumption and launch replacement before and after the old deadline. Require a full new spell for the replacement. Lose the stream: one warning, no old stall, independent question delivered. Synchronize each observation before advancing, including the final live check before stall notification.
  - Notes: In `TestSlimBoardServeRecovery` replace the file at equal size and mtime without observing absence and check new decisions. Cross a question deadline during repeated failed reads (directory) and separately during repeated malformed complete lines. Require one log warning per continuous failure, completed loops with no stale alerts, and recovery on the first successful pass. Repair in place with restored length and mtime, check only the unseen due question fires, no cancelled merge or repeated notification. Test missing and zero-length logs separately as empty and silent, then recreate. Use `OnLoop` and `waitWatchParked`, not a sleep, to delimit checks.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -race -count=1 -v -run '^TestSlimBoardServeLive$' ./internal/serve | awk '{print} /^--- PASS: TestSlimBoardServeLive /{ok=1} END{exit !ok}'"]
      expect_output: "--- PASS: TestSlimBoardServeLive ("
      covers: ["R1.AC3", "R1.AC4", "R2.AC1", "R2.AC2", "NFR2"]
    - command: ["bash", "-o", "pipefail", "-c", "go test -race -count=1 -v -run '^TestSlimBoardServeRecovery$' ./internal/serve | awk '{print} /^--- PASS: TestSlimBoardServeRecovery /{ok=1} END{exit !ok}'"]
      expect_output: "--- PASS: TestSlimBoardServeRecovery ("
      covers: ["R1.AC4", "R2.AC4", "R2.AC5"]
    - command: ["bash", "-o", "pipefail", "-c", "SLIM_BOARD_LOOP=serve bash tests/run.sh slim-board-counts.test.sh | awk '{print} /^PASS: slim-board serve scans$/{ok=1} END{exit !ok}'"]
      expect_output: "PASS: slim-board serve scans"
      covers: ["R1.AC2", "R1.AC3", "NFR1"]
      timeout: 15m

- [x] 4. Make closed Attention consistent with Pending in both formats and in the stalls table
  - Requirements: `R3.AC1`, `R3.AC2`, `R3.AC3`, `C3`, `C4`
  - Design: Architecture (Closed-round advice, Merge order), Verification Plan (Status precedence)
  - Notes: Share one closure observation in `internal/status/status.go` and `internal/status/pending.go`. In `TestSlimBoardStatus` render text and parse format 1 JSON from actual reads. Compare exact Attention entries with literal expectations, the 13 keys, assistant Pending section, audience filtering and unchanged log and cursor bytes and mtimes. Test both closure sources, idle with one queued item and zero or mixed-audience blockers (total count), absence, directory marker, working agent, no items and unavailable Core. Open controls keep the prompt or blocker count. Check a hold at 11:30 local with a quiet commit and idle team before and after adding a regular marker. Require the resume pointer only before, then exactly `round closed: the factory is paused since 2026-12-09 11:30`, unchanged `paused_since`, closed Pending and neither quiet nor stall lines. Repeat without items and without Core. A folded close after hold clears the timestamp.
  - Notes: Serialize `references/running.md` with `slim-instructions` first. Its earlier hand-off paragraph and this section 5 table are independent hunks; no code or proof depends on that paragraph. Limit this edit to section 5. In the same test check the separate table rows: open-round advice still tells the reader how to check the orchestrator and prompt if needed, the `round closed:` row describes unfinished work or a hold with no action needed, not an instruction to prompt or resume.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "go test -count=1 -v -run '^TestSlimBoardStatus$' ./internal/status | awk '{print} /^--- PASS: TestSlimBoardStatus /{ok=1} END{exit !ok}'"]
      expect_output: "--- PASS: TestSlimBoardStatus ("
      covers: ["R3.AC1", "R3.AC2", "R3.AC3", "C3", "C4"]

- [x] 5. Prove delivery and both closing paths with the built CLI
  - Requirements: `R1.AC6`, `R3.AC1`, `R3.AC2`, `R3.AC3`, `C3`
  - Design: Verification Plan (CLI checkpoint, Status precedence), Architecture (Closed-round advice)
  - Notes: After 2–4 add `tests/slim-board-cli.test.sh` and a dedicated Bash drive script outside the `*.test.sh` glob. Follow the verify-factory round-lifecycle, pending-handoffs and serve-watches recipes. Run `.agents/skills/verify-factory/scripts/verify-factory.sh session --worktree . --scratch "$scratch" --prefix "$prefix" --evidence "$evidence" --with-repo --drive "$drive"` twice with distinct private scratch, prefix and evidence locations. Keep evidence outside scratch and the checkout. Use canonical paths, including one with spaces, private HOME, XDG, session and locks, scrubbed telemetry, inert tools and fake Core only. Do not change Git status during either run. Drive only via the helper's `exec`, using `--as orchestrator` for item and question creation. Save commands, exits, stdout, stderr, build metadata, doctor results, fake calls, serve PID, log, marker and status outputs. Surface failed steps before cleanup.
  - Notes: In each session check doctor, start the idle team and service, verify the running PID, create a local demo worktree and one queued item. Record open prompt advice. In the first session ask a blocking assistant question, check its number and text once in `wait --limit 10`, `nothing new` from inbox, and the same event via `inbox --since 0` with no cursor move. Answer it and require prompt advice again. In the second session instead run `hold --text Pause`, check the paused Pending line, resume advice and non-null JSON timestamp against the recorded hold time. Stop the service and confirm stopped state. In both sessions snapshot the log immediately before real `close`. Require a regular close marker, unchanged log, item still queued and `round closed: no action needed` in assistant Pending.
  - Notes: Before and after close run `status --for assistant` and its `--json` form. Check exact Attention lines, not Last events. Unheld: require closed facts for one open item and no blockers, null pause time, no stall diagnosis or prompt. Held: require the closed pause summary with the same timestamp and no resume pointer or stall. Check the 13 format 1 keys, stable bytes and mtimes for log and cursors across read-only status and replay, and successful `log verify`. Require both sessions to exit 0 with their distinct assertions and retained evidence, `scratch_removed=yes`, `serve_survived=no` and `evidence_preserved=yes` after cleanup. Only then print the aggregate PASS line. Preserve the helper's cleanup on all failures.
  - Verification:
    - command: ["bash", "-o", "pipefail", "-c", "bash tests/run.sh slim-board-cli.test.sh | awk '{print} /^PASS: slim-board CLI unheld and held close$/{ok=1} END{exit !ok}'"]
      expect_output: "PASS: slim-board CLI unheld and held close"
      covers: ["R1.AC6", "R3.AC1", "R3.AC2", "R3.AC3", "C3"]
      timeout: 15m
