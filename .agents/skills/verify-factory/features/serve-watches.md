# Serve watches

Serve watches run `bin/factory serve` in the foreground or detached in the background to monitor stalled step holders, overdue blocking questions, and waiting merge requests, writing silent notifications to `state/notifications.log` and deduplication state to `state/serve-watch.json`.

## Sub-features

- `serve-lifecycle` starts foreground `serve` or detached `serve --detach`, enforces one instance per round (`serve --detach` returns `serve: already running (pid <pid>)` while a second foreground `serve` refuses), and stops cleanly with `serve --stop`.
- `serve-running-agents` keeps the existing `serve` PID when `agents up` or `agents add tester` runs while `serve` is already running.
- `serve-delayed-start-stall` observes terminals created before registration and events delivered after registration. An idle holder past `--stall` produces one `Stalled agent:` alert.
- `serve-event-alerts` delivers one `Blocking question <n>` alert after `--question-age` and one `Merge request waiting:` alert after `--merge-age` in `state/notifications.log` under `FACTORY_NOTIFY_SILENT=1`, deduplicated in `state/serve-watch.json`. A blocking question for the operator also gets one immediate, separately numbered local alert.
- `serve-stream-failure` warns once and suspends the affected launches. The board, age alerts and export loop continue.

## How to get to it (user POV)

- Run `bin/factory serve [--interval <seconds>] [--sample-interval <seconds>] [--stall <minutes>] [--question-age <minutes>] [--merge-age <minutes>]` in the foreground, or add `--detach` for background mode.
- Run `bin/factory serve --stop` to stop the detached process.
- Run `bin/factory agents up` and `bin/factory agents add tester` while `serve` is already running.
- Inspect `state/serve.pid`, `state/serve.log`, `state/serve-watch.json`, and `state/notifications.log`.

## Driving it with verify-factory.sh

Preconditions:

- Scratch round is launched with `verify-factory.sh launch --worktree <worktree> --scratch <scratch> --with-repo`.
- `verify-factory.sh doctor --scratch <scratch>` exits `0` with `doctor=OK`.
- Telemetry remains disabled (do not pass `--allow-loopback-otel`).

- **Verify foreground start and clean signal shutdown.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory serve --stall 1 --question-age 1 --merge-age 1` in a subshell redirecting stdout to `<evidence>/serve-fg.txt`, wait until stdout prints `serve: running (pid <pid>)`, send `SIGTERM` to that PID, and wait for exit `0`. Confirm `state/serve.pid` is removed and `state/serve-watch.json` is written.
- **Start detached serve and verify single-instance lock.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory serve --detach --stall 1 --question-age 1 --merge-age 1`. Exit code is `0`, stdout prints `serve: started (pid <pid>)`, and `verify-factory.sh doctor --scratch <scratch>` prints `serve_state=running` with the same `serve_pid`. Run `serve --detach` a second time (exit `0`, prints `serve: already running (pid <pid>)`) and run foreground `serve` while detached `serve` is live (exits non-zero refusing to start a second instance).
- **Start the team while serve runs.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory agents up`. Expect `serve: already running (pid <pid>)` with the same PID. Check `fake-core/calls.jsonl` for one team subscription (`events.subscribe` with `team: true`). Create `<scratch>/fake-core/hold.terminal.run` and start `verify-factory.sh exec --scratch <scratch> -- bin/factory agents add tester` in the background. Wait for `fake-core/waiting.terminal.run`. Check the new record in `fake-core/state.json` while the launch is reserved. Remove the hold, wait for success and check the ready registration. For the other order, create `hold.team-events` instead, wait for `waiting.team-events`, then remove the hold only after `agents add` completes and `state/terminals.json` records the new launch as ready. This delays only the team's watch, not the per-launch readiness stream. Use a fresh round for each order.
- **Trigger stall, question, and merge alerts in one window.** Prepare `wt/demo/_main`, `wt/demo/_integration`, and `wt/demo/feat-b`, assign the round step `test` to `<prefix>-tester` (`bin/factory assign --to <prefix>-tester --step test --text "Run verification"` as `orchestrator`), register item `B` (completing implementation and clean code review, then running `merge request B` as `orchestrator`), and open a blocking question with `ask --item B --file <q1.json>` (`{"audience": "assistant", "blocking": true, "question": "Check stall?"}`) as `orchestrator`. Wait just over one minute (`--stall 1 --question-age 1 --merge-age 1`). Inspect `<scratch>/round/state/notifications.log` and confirm exactly one `Stalled agent: <prefix>-tester`, one `Blocking question 1`, and one `Merge request waiting: B (demo)` entry appear, and `<scratch>/round/state/serve-watch.json` records all three deduplication keys so no duplicate alert is written on subsequent polls.
- **Fail the stream.** Create `<scratch>/fake-core/fail-stream`. Wait for `Herdr Core watch stopped` in `round/state/serve.log`. Check the same `serve_pid`, no second team subscription, and a new blocking question that still produces an age reminder. Standalone `status` can still read a fresh list.
- **Stop serve cleanly.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory serve --stop` followed by `verify-factory.sh doctor --scratch <scratch>`. Exit code is `0`, stdout prints `serve: stopped (pid <pid>)`, `doctor` prints `serve_state=not_running`, and the recorded PID is dead.
- **Proof.** Run the sequence via `verify-factory.sh session --worktree <worktree> --evidence <evidence> --with-repo --drive <script>`, preserving `serve.log`, `notifications.log`, `serve-watch.json`, `fake-core/events.jsonl`, and `fake-core/calls.jsonl` in `<evidence>`.

## Gotchas

- `bin/factory serve` enforces a 1-minute minimum on `--stall`, `--question-age`, and `--merge-age` (`1` to `1440`). Set up the delayed-start holder, blocking question, and merge request together so one 65-second wait verifies all three alert types.
- `verify-factory.sh exec` exports `FACTORY_NOTIFY_SILENT=1`, which suppresses desktop notifications and the bell while still appending every delivered alert to `state/notifications.log`.
- `serve` is assistant-only. Never pass `--as` when starting or stopping `serve`.
- Bound every wait for a barrier or a log entry and always release holds in cleanup. Do not use `hold.events` for the ready-before-team-event order: it blocks every subscription, including the readiness event that `agents add` must receive before it can complete. `serve` does not automatically reconnect the same launch after losing the stream.
- Remove `<scratch>/fake-core/fail-stream` and restart `serve` to watch the same workers again.
