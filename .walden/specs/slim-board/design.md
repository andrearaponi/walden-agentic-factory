---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-20T18:51:09Z
last_modified: 2026-12-20T18:51:09Z
approved_fingerprint: sha256:6eda63d2167b61778cdc20c88c0e93fb48e871277654af5b6d087e941e215222
source_requirements_approved_at: 2026-12-20T18:36:41Z
source_requirements_fingerprint: sha256:5bbe448f2a3146b97b0dc83c8cf39c20561ec9a734a27a9bdff2b2d7f5316184
---

# Feature Design

## Architecture

### One revision per running command

Replace `waiter.look` and the local `serve.Run` poller with one small reader in `internal/eventlog` (new `poll.go`, beside `log.go`). Each loop owns its own reader. A poll returns a read-only snapshot (events and folded state), a changed flag and an error. Never share it between commands or goroutines. Do not add an index to the log, change its format or take the writers' lock.

- Keep the successfully read file open, read-only, while its snapshot is reusable. An unlinked file then still owns its inode. On an ordinary check, stat the path. Reuse only if `os.SameFile` matches the pinned file and size and modification time match the saved pre-read values, or for continued absence. Distinguish uninitialized from successfully empty. Only not-exist means absent. A directory or other read failure is a fault.
- On first read, change, forced read or retry after fault, read the whole file. Associate the stamp with the file actually opened, using its `Stat` **before** reading, not a later path lookup. If it vanished before open, return empty. A concurrent append or rename that misses this read must invalidate the next poll. Use the existing `parse` in `internal/eventlog/log.go`: it already validates and folds complete lines and ignores a cut tail. Keep the state it returns rather than folding twice. Parse empty input for absent files too. Leave `Log.Read` and the append path compatible.
- Once a reload is required, discard the old snapshot and close its file before opening the path again. Do not rewind a pinned file for a forced read: the path may point elsewhere. Close a failed candidate immediately. Absence and faults retain no file. Give the reader an idempotent `Close` that also invalidates the snapshot. Defer it in `wait.Run` **before** `begin` (which can fail after reading) and in `serve.Run` before polling. Never defer per-iteration cleanup to the end of a loop.
- Publish only a successful pair. Report changed on every successful reload, including a forced read. On error invalidate the stamp and return no snapshot. The next check must read again regardless of metadata. No comparison of sequence numbers alone: different valid histories can end at the same sequence.

### Wait selection

In `internal/wait/run.go` keep the actor and role fixed for the run. On reload invalidate the selection hint and, for a watching role, derive the last resume once. Move the existing maximum-sequence rule from `internal/serve/watch.go` to `internal/watch/rules.go` as `watch.LastResumeSeq` and delegate the existing `serve.LastResumeSeq` entry point to it. Zero is a result, not a cache miss. Pass that number to `Watch.Log` in `waiter.due` instead of walking the events there.

Keep `begin` under the actor lock. Keep `PeekCursor` on each pass. With a valid hint and the same cursor, reuse whether there is anything to print. Otherwise evaluate `Fresh(For(events, actor, role), cursor, prompted)` once and remember the answer and cursor. Keep the full prefix for routing: an answer can concern the author of a question before the cursor. A cursor error, elapsed limit or due report still goes straight to `print`. The hint is not permission to print. As today, prompts recorded by a sender that could not take the lock can only remove candidates. Pruning accompanies cursor advancement. Never infer delivery from the hint.

`waiter.print` takes the actor lock and forces a new log read even on a stamp hit. Check the locked cursor against this history, reload `Prompted`, recompute `For`, `Fresh` and the reports with the new snapshot and clock. If another reader or prompt won and nothing remains due before the limit, seed the empty hint for **these** inputs and continue. Otherwise keep the lock through stdout and `SetCursor` with the last sequence. Preserve `Made`, watch persistence, signal handling and refusal paths. Neither inbox path uses the hint. In particular, `--since` still replays prompted events without writing.

### Service and live decisions

In `internal/serve/run.go` refresh the last resume and `serve.OpenMerges` only on successful reload, including the empty case. Keep `internal/serve/watch.go`'s conversion from `round.OpenMerges` in the round package's `merges.go`: a recheck retains the first sequence and time. Use that same list for both `Due` calls around notification. A fault skips all board alerts, not the rest of the loop. Warn once per continuous fault, reset the warning on success and keep prior notification records.

Leave the 200 ms board timers, earlier deadlines, limit, bounded update processing, cancellation and telemetry paths in place. A heartbeat still triggers a check. Never cache `Due` or skip the assistant's running-wait probe, `Feed` failure checks, service reconciliation or `teamWatch.stillDue` in `internal/serve/team.go`. Evaluate the current time, applied launch observations, working steps and open questions on each valid pass. The existing `internal/watch/rules.go` handles the observed resume floor, free spells and deadlines. `wait` watches its entry set and `serve` follows current registrations. Keep their different hold gates, thresholds, persistence files and deduplication.

### Closed-round advice

In `internal/status/status.go` take one `isRoundClosed` observation for `Read`. Pass it to `buildPendingAssistant` in `internal/status/pending.go` instead of statting again. Keep Pending's closed-before-held precedence and its text. Closure determines advice, not which facts exist. Both renderers consume the same Attention list.

- With `PausedSince` set, a regular marker takes precedence over resume advice. Emit exactly `round closed: the factory is paused since <time>` using the existing local timestamp, regardless of Core state or item count. Without closure keep the full pause line and resume pointer. Either way keep the held suppression of quiet commits and stalls. Never clear `paused_since` because of a marker. A folded `round.closed` is not held and still gives a null timestamp.
- Otherwise keep the known-idle and open-item gate. If closed, prefix `round closed: ` to the existing facts, omitting the colon and advice after `nothing waits on the operator`. For blockers keep the count across audiences. If open preserve both existing strings verbatim. Do not change question filtering, item state, other diagnostics, JSON keys or the close command.

In `references/running.md` section 5, restrict the orchestrator check and prompt to an open round. Add a separate `round closed:` row for unfinished work, blockers or a recorded hold. No prompt or resume is needed for this summary.

### Merge order

`slim-watch` (FS-02) merges first. Both changes touch `internal/serve/watch.go` and `internal/watch/rules.go`. Move the resume helper after the shared rules land, without changing watch policy. Keep new scenario tests in separate files. No edits to shared Core fixtures, verify scripts, role templates or lifecycle code. `slim-instructions` (FS-07) merges before this change to `references/running.md`: keep its hand-off edits and change only the stalls table here. `slim-lifecycle` (FS-06) follows this change if it needs the same runtime files.

## Options Considered

Keep the existing poll cadence and reuse only facts derived from the file. Slower polling misses the wake bound. Waiting for Core alone misses file-only appends. An incremental tail reader must handle partial lines, replacement, repair and routing that depends on earlier questions. A full parse on a miss keeps one validation rule. A saved device and inode alone can match a replacement after unlink. Adding change time would depend on platform-specific fields and timestamp resolution. A live file handle prevents reuse on both supported systems without either assumption. Dropping the closed Attention line entirely would lose facts required by `factory-status`.

## Simplicity And Elegance Review

Deleting the second fold alone would save work only when the file changes. The shared reader replaces two stamp checks, not two watch loops. It knows nothing about actors, merges or alerts. A wait needs one hint, not another copy of the routed history. Service keeps only its current derived list and resume number alongside the snapshot. No new option, package dependency outside the standard library, persistent file or background worker.

## Failure Modes And Tradeoffs

- `wait` propagates a bad complete line as `LogError` through `internal/cli/wait.go` without stdout or cursor advancement, including after a successful hint. Preserve the line number and `factory log verify` remedy. A read or cursor error cannot justify printing old events.
- `serve` must not reuse a last good board during a fault. An empty or missing file is a valid empty board. Repair can restore the previous size and time, so invalidation is unconditional on fault. Live stream failure is different: suspend stale observations, not the independent board checks.
- Each reader retains at most one descriptor. An unlinked log can occupy disk space until the next check or reader shutdown, including time spent inside a blocked notification. The file stays unlocked. Only the reader owns and closes it.
- A stamp is a change detector for the append protocol, truncation and file replacement, not a content hash. An arbitrary in-place rewrite of a healthy file that restores both length and modification time without an observed fault is outside this protocol. Do not pay for a full content comparison on every tick. A forced delivery read does not rely on metadata.
- This is not a transaction across the filesystem, Core and the notifier. A change after a poll is considered on the next check. Preserve the existing last live check before stall delivery. A closed marker affects status advice only; it does not fold a close event or end work.

## Verification Plan

Use Go 1.22, `clocktest`, `herdrtest`, temporary logs and the real cursor store. Exercise `wait.Run`, `serve.Run`, `cli.Main`, `status.Read` and the text and JSON formatters. Reuse the fixtures in `internal/wait/run_test.go`, `internal/serve/run_test.go`, `internal/serve/core_test.go`, `internal/cli/wait_test.go`, `internal/status/attention_test.go` and `internal/status/pending_test.go`. Bound every barrier and cancellation. Use `// clock-bound` on every test duration. Never infer that a timer is armed from a published snapshot.

**Work counts.** Plain output cannot distinguish reuse from recomputation. Use Go's atomic count coverage in isolated, named idle tests of each real loop, with `-count=1`, an explicit `-coverpkg` including the actual scan packages and a temporary `-coverprofile`. A small test-only reader under `tests/` checks the instrumented blocks by function and source position, not fixed line numbers. Fail on missing or ambiguous blocks, an absent named PASS, zero initial work or any extra pass. Measure `For` (`internal/wait/events.go`), `Fresh` (`internal/wait/print.go`), `watch.LastResumeSeq` and `round.OpenMerges` at their real traversals. Check entry and loop-body counts against known nonempty input sizes: one invocation and one visit per input event per stable scenario, using routed length for `Fresh`. This also catches direct calls outside the reload path. Keep fixtures independent of those helpers. Use separate runs with and without a resume, with empty and populated request sets, and a long consumed routed prefix. Confirm multiple completed board checks from both ticks and injected heartbeats before signalling stop, with no timeout print or final locked read. Do not profile a whole suite or add a runtime counter. Check refresh and delivery separately with ordinary behavioral tests.

**Replacement and cleanup.** Use two valid histories with distinct recipients, equal byte lengths and the same last sequence. Set a fixed mtime with `os.Chtimes` and confirm equality on disk. Test rename-over and unlink followed by recreation without an intervening poll. Require the new events and folded state on the first ordinary poll, then a hit. Check delivery in the running loops too. Do not depend on an allocator reusing an inode by chance.

In `internal/eventlog/poll.go` let the private poll implementation take `open func(string) (*os.File, error)`; the public method passes `os.Open`. Tests wrap that call to retain the real handles for observation, not extra descriptors. Use `File.Stat` on the recorded handle after a hit and after unlink, before recreation. It must still identify the original file. Check no reopen on a hit, closure before the next open, and `errors.Is(err, os.ErrClosed)` on old handles after reload, forced read, removal, failed parse and explicit shutdown. Check repeated `Close`. Do not replace the filesystem or inspect private reader fields.

**Ordering controls.** In `internal/cli/wait_test.go` use the existing `hold` and `LockHooks.BeforeLock` barrier of `TestWait_R1_AC5_TakenAtThePrint` (busy actor lock in `internal/cursors/cursors.go`). During contention change the prompt record, cursor or log, release and check stdout and persisted bytes. Also drive a real inbox before the tick and after wait wins. For a locked-only fault overwrite a valid candidate with a malformed complete line of equal size and restore its mtime before release. For timers, wait for the relevant `After` registration following the observation, or `OnLoop` with the expected launch and state followed by `waitWatchParked`. Advance to just before and then to the deadline. Test both event orders and bound all waits. Exercise the service with telemetry disabled and with the existing isolated sample loop, no external collector.

**Status precedence.** Use the held quiet-commit fixture from `TestStatus_R6_AC5_PausedSuppressesQuietAndStall` with the idle team and open item. Compare the same log before and after writing the regular marker. Require the literal local hold time `2026-12-09 11:30` in both renderers, unchanged JSON `paused_since`, and the closed assistant Pending line in text. Check the complete Attention list for stray advice, quiet and stall lines. Repeat with no items and unavailable Core. Contrast a directory marker and a folded close after hold. Check the open and closed guidance separately in the section 5 table, not just a mention of closure elsewhere.

At the CLI checkpoint use `verify-factory.sh session` with a fresh prefix, fake Core, private local repository, disabled telemetry, and a dedicated drive script. Follow the pending-hand-offs and serve-watches recipes. Use a queued item and idle team. Observe an assistant question via wait, empty inbox and read-only replay, then answer it. Check open advice, stop the service, close, and check both status formats again with the item still open. Compare board and cursor bytes and mtimes around read-only calls, check `state/closed` and absence of a close append. Capture command outputs and exits, `log verify`, doctor, build identity and fake calls outside the worktree. Require cleanup. This checks the actual binary and marker path; controlled-clock tests decide deadlines, not wall time.

### Testability Matrix

Review of the drafted design, Go 1.22. Anchors below refer to Architecture and Verification Plan. The count checks are checkpoints because they build instrumented binaries. The separate scratch checkpoint verifies command wiring and cleanup.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | Wait selection: consumed routed history, ticks and heartbeats | Go profile for `For` and `Fresh` | Invariant: initial traversals only | example | checkpoint | G1 |
| `R1.AC2` | Work counts: run each loop with and without resume | Profile of shared resume traversal | Invariant: one pass per stable run, including zero result | example | checkpoint | G2 |
| `R1.AC3` | Service: no request, open request, then separate recheck case | Merge traversal profile and notification time | Invariant: one pass on stable history, original deadline after refresh | example | checkpoint | G3 |
| `R1.AC4` | Replacement and cleanup: cut tail, resume, cancel, truncate, remove, equal-size/mtime rename and unlink-recreate between polls | Events, folded state, handle `Stat`, wait lines and alerts | Worked histories: new recipient even at same sequence, new age floor, cancelled merge silent, old file pinned only until reload | example | inner loop | G4 |
| `R1.AC5` | Wait selection: silent Core, idle ticks, unrelated append, then finish eligible line | CLI exit and stdout by next clock advance | Criterion: no early output, exact event once and exit 0 within 200 ms | example | inner loop | — |
| `R1.AC6` | Ordering controls: inbox and prompt win or lose, append another event under contention, replay | Wait and inbox stdout, cursor and watch files | Invariant: only undelivered event prints normally, monotone cursor, full read-only replay | example | inner loop | — |
| `R2.AC1` | Live decisions: fixed board, free holder, no orchestrator wait, question, merge, limit and restart | Wait output and exit, notifier messages and both watch files | Worked deadlines per role: none early, one each, no repeat, quiet limit exits | example | inner loop | — |
| `R2.AC2` | Live decisions: work before expiry, swap launch, lose stream | Wait lines, service notifications and warning | Worked example: no old stall, full new interval, independent question still due | example | inner loop | — |
| `R2.AC3` | Ordering controls: malformed line at tick or only at locked read | CLI exit, stdout, stderr and cursor bytes | Criterion: 1, no output, right line and remedy, identical cursor | example | inner loop | — |
| `R2.AC4` | Service: replace valid file by directory or malformed log across deadline, also remove and empty it | Warning count, notification sink and later loop completion | Invariant: one warning per fault, none on absence, no stale alert | example | inner loop | — |
| `R2.AC5` | Service: repair in place with previous size and time after observed fault | Notifications at first completed good check and subsequent checks | Worked example: only unseen due question, no cancelled merge or duplicate | example | inner loop | — |
| `R3.AC1` | Closed-round advice: marker and folded close separately, zero and mixed blockers | Formatted Attention in text and JSON, assistant Pending, file snapshots | Criterion: closed facts and total count as applicable, no advice or writes, unchanged schema | example | inner loop | — |
| `R3.AC2` | Closed-round advice: absent marker or directory, idle with and without blockers, held, working, Core unavailable | Both rendered Attention lists | Recorded open strings from `TestStatus_R6_AC6_StalledFactory`, resume pointer on hold, no stall in controls | example | inner loop | — |
| `R3.AC3` | Status precedence: hold then regular marker, with and without open work, contrast folded close | Text and JSON Attention, assistant Pending, `paused_since` | Criterion: closed pause summary at 11:30, no resume, quiet or stall line, closed Pending, null timestamp only on folded close | example | inner loop | — |

- G1 `R1.AC1` — Observability: identical output hides repeated routing and filtering. **Accepted:** Verification Plan, Work counts, measure both Go traversals rather than a hit flag.
- G2 `R1.AC2` — Observability: the same resume floor hides repeated searches. **Accepted:** Verification Plan, Work counts, include `watch.LastResumeSeq` in both consumers' profiles.
- G3 `R1.AC3` — Observability: notifier deduplication hides repeated list builds. **Accepted:** Verification Plan, Work counts, include `round.OpenMerges` even when no request is open.
- G4 `R1.AC4` — Controllability: a temporary directory cannot force immediate inode reuse. **Accepted:** Verification Plan, Replacement and cleanup, pass the opener to the private poll method. Observe the lifetime of the actual file across unlink and verify the replacement result independently on disk.

The existing clock, Core and lock controls need no changes. No public test options, unresolved oracle or manual criterion.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | Revision reader, selection hint and service facts. Count scans, change files and race delivery at the cursor lock. |
| `R2` | Live loops, invalidation and retry. Observe timed output, notifications, warnings and persisted deduplication. |
| `R3` | Single closure observation for Pending and both Attention branches. Check both renderers, hold plus marker, folded close and the section 5 guidance. |
| `NFR1` | Count actual history work across idle passes, not elapsed time or cache flags. |
| `NFR2` | Controlled 200 ms wake and single delivery with silent or failed Core, independent timers and telemetry on and off. |
