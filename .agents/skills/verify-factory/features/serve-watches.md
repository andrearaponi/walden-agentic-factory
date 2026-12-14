# Serve watches

Serve watches run `bin/factory serve` in the foreground or detached in the background to monitor stalled step holders, overdue blocking questions, and waiting merge requests, writing silent notifications to `state/notifications.log` and deduplication state to `state/serve-watch.json`.

## Sub-features

- `serve-lifecycle` starts foreground `serve` or detached `serve --detach`, enforces one instance per round (`serve --detach` returns `serve: already running (pid <pid>)` while a second foreground `serve` refuses), and stops cleanly with `serve --stop`.
- `serve-running-agents` keeps the existing `serve` PID when `agents up` or `agents add tester` runs while `serve` is already running.
- `serve-delayed-start-stall` retries initial `agent_not_found` during a delayed agent start until the agent becomes visible in fake Herdr, enters `agent wait`, and delivers one `Stalled agent:` alert in `state/notifications.log` once the holder exceeds `--stall`.
- `serve-event-alerts` delivers one `Blocking question <n>` alert after `--question-age` and one `Merge request waiting:` alert after `--merge-age` in `state/notifications.log` under `FACTORY_NOTIFY_SILENT=1`, deduplicated in `state/serve-watch.json`.
- `serve-empty-response-isolation` logs a warning in `state/serve.log` and stops polling only the affected agent when fake Herdr returns `EmptyResponse`, keeping `serve` running for unaffected agents and board-event watches.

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
- **Run agents up and delayed agents add while serve runs.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory agents up`. Exit code is `0`, stdout prints `serve: already running (pid <pid>)` with the same PID, and `doctor` confirms `serve_pid` did not change. Then run `VERIFY_FAKE_HERDR_START_DELAY_MS=600 verify-factory.sh exec --scratch <scratch> -- bin/factory agents add tester`. Exit code is `0`; check `<scratch>/fake-herdr/errors.log` shows `herdr agent get <prefix>-tester -> agent_not_found` during the startup window and `<scratch>/fake-herdr/calls.log` shows a later `herdr agent get <prefix>-tester` followed by `herdr agent wait <prefix>-tester`.
- **Trigger stall, question, and merge alerts in one window.** Prepare `wt/demo/_main`, `wt/demo/_integration`, and `wt/demo/feat-b`, assign the round step `test` to `<prefix>-tester` (`bin/factory assign --to <prefix>-tester --step test --text "Run verification"` as `orchestrator`), register item `B` (completing implementation and clean code review, then running `merge request B` as `orchestrator`), and open a blocking question with `ask --item B --file <q1.json>` (`{"audience": "assistant", "blocking": true, "question": "Check stall?"}`) as `orchestrator`. Wait just over one minute (`--stall 1 --question-age 1 --merge-age 1`). Inspect `<scratch>/round/state/notifications.log` and confirm exactly one `Stalled agent: <prefix>-tester`, one `Blocking question 1`, and one `Merge request waiting: B (demo)` entry appear, and `<scratch>/round/state/serve-watch.json` records all three deduplication keys so no duplicate alert is written on subsequent polls.
- **Verify EmptyResponse isolation.** Write `{"<prefix>-spec": "EmptyResponse"}` to `<scratch>/fake-herdr/faults.json`. Wait briefly for the active `agent wait` poll to fail, then inspect `<scratch>/round/state/serve.log` for `factory serve: warning: herdr failed for <prefix>-spec:` containing `EmptyResponse`. Confirm `doctor` still reports `serve_state=running` with the exact same `serve_pid`, no further `herdr agent get <prefix>-spec` calls are appended to `<scratch>/fake-herdr/calls.log`, and opening a new blocking question or checking status continues working normally.
- **Stop serve cleanly.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory serve --stop` followed by `verify-factory.sh doctor --scratch <scratch>`. Exit code is `0`, stdout prints `serve: stopped (pid <pid>)`, `doctor` prints `serve_state=not_running`, and the recorded PID is dead.
- **Proof.** Run the sequence via `verify-factory.sh session --worktree <worktree> --evidence <evidence> --with-repo --drive <script>`, preserving `serve.log`, `notifications.log`, `serve-watch.json`, `fake-herdr/errors.log`, and `fake-herdr/calls.log` in `<evidence>`.

## Gotchas

- `bin/factory serve` enforces a 1-minute minimum on `--stall`, `--question-age`, and `--merge-age` (`1` to `1440`). Set up the delayed-start holder, blocking question, and merge request together so one 65-second wait verifies all three alert types.
- `verify-factory.sh exec` exports `FACTORY_NOTIFY_SILENT=1`, which suppresses desktop and Herdr popups while still appending every delivered alert to `state/notifications.log`.
- `serve` is assistant-only. Never pass `--as` when starting or stopping `serve`.
- `EmptyResponse` isolation is existing contract behavior, not a reconnect feature: `serve` logs the warning, stops watching the affected agent, and keeps running with unaffected agents and board-event watches alive. It does not automatically reconnect after general Herdr failures.
- Remove `<scratch>/fake-herdr/faults.json` or use a fresh scratch round if later steps need fake Herdr to answer for the faulted agent again.
