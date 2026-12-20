# Round lifecycle

Round lifecycle lets the operator's assistant create a throwaway product and round, preview and start the agent team with detached `serve`, inspect supported CLI kinds, add and remove agents, inspect live status, and close the round while archiving scrubbed round files to the product and stopping `serve`.

## Sub-features

- `lifecycle-init` creates a product folder and a linked round folder carrying the built worktree binary.
- `lifecycle-agents-dry-run` prints names, folder and arguments without contacting Core, registering a terminal or starting `serve`.
- `lifecycle-agents-up` starts enabled agents with full prefixed names in fake Core and starts detached `bin/factory serve` (or reuses an already-running `serve` with `serve: already running (pid <pid>)`).
- `lifecycle-agents-scale` lists supported agent CLI kinds (`agents kinds [--json]`), enables an `#off` team row (`agents add tester`), and clones an existing row (`agents add <name> --like <other>`).
- `lifecycle-status` reports live agent states, `serve: running (pid <pid>)` (or `serve: not running`), and a `telemetry:` line only when telemetry is enabled in text output; `status --json` prints valid format `1` JSON with the fixed 13 top-level keys (`format`, `factory`, `round`, `at`, `herdr`, `paused_since`, `agents`, `items`, `waiting`, `resources`, `disk_free_gb`, `events`, `attention`) and omits `serve` and `telemetry`.
- `lifecycle-agents-remove` stops only a verified worker, retires its launch, and disables its row in `team.tsv`.
- `lifecycle-close` archives scrubbed `PLAN.md`, `RETRO.md`, `numbers.txt`, and `.round` into `<product>/rounds/<slug>/`, clears `.open-rounds`, writes `state/closed`, and stops `serve`.

## How to get to it (user POV)

- Run `factory init --new-product <product-dir>` and `factory init <round-dir> --product <product-dir> --name <round> --prefix <prefix>`.
- Run `bin/factory agents up --dry-run` and `bin/factory agents up`.
- Run `bin/factory agents kinds`, `bin/factory agents kinds --json`, `bin/factory agents add <name> [--like <other>] [--dry-run]`, and `bin/factory agents list`.
- Run `bin/factory status` and `bin/factory status --json` (see [pending-handoffs.md](./pending-handoffs.md) for `status --for assistant` and [serve-watches.md](./serve-watches.md) for direct `serve` lifecycle and alert watches).
- Run `bin/factory agents remove <name>`.
- Run `bin/factory close` (and a second `bin/factory close --remove-merged` after stopping all agents).

## Driving it with verify-factory.sh

Preconditions:

- Scratch round is launched with `verify-factory.sh launch --worktree <worktree> --scratch <scratch> --prefix <prefix>`.
- `verify-factory.sh doctor --scratch <scratch>` exits `0` with `doctor=OK`.
- `<evidence>` is a directory outside `<scratch>`.

- **Preview agent launch.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory agents up --dry-run`. Expect exit `0`, a `would start` line per enabled worker and `names: not checked (offline preview)`. No `state/terminals.json` or Core call should exist yet.
- **Start team and serve.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory agents up`. Exit code is `0`, stdout prints the agent list with full prefixed names and `serve: started (pid <pid>)` (or `serve: already running (pid <pid>)` if `serve` was started earlier), and `<scratch>/round/state/serve.pid` exists.
- **Verify running build.** Run `verify-factory.sh doctor --scratch <scratch>`. Exit code is `0`, stdout prints `serve_state=running` with the recorded `serve_pid`, confirming the running process executes `<scratch>/round/bin/factory`.
- **Inspect CLI kinds and scale the team.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory agents kinds --json`, `verify-factory.sh exec --scratch <scratch> -- bin/factory agents add tester`, and `verify-factory.sh exec --scratch <scratch> -- bin/factory agents add impl2 --like implementer`. Exit code is `0` for all three, `agents kinds --json` returns a JSON object keyed by the supported CLI kinds (`claude` and `pi`), `<prefix>-tester` becomes enabled in `team.tsv` and live in `state/terminals.json`, and `<prefix>-impl2` is appended as a live `implementer` row.
- **Inspect agents and status.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory agents list`, `verify-factory.sh exec --scratch <scratch> -- bin/factory status`, and `verify-factory.sh exec --scratch <scratch> -- bin/factory status --json`. Exit code is `0` for all three, full prefixed agent names appear as `idle`, text status shows `serve: running (pid <pid>)` and omits `telemetry:` while telemetry is disabled, and JSON output is valid format `1` with the exact 13 top-level keys and no `serve` or `telemetry` key.
- **Send and inspect.** Through `exec`, run `bin/factory agents send orchestrator --text "Read PLAN.md and start."`, `bin/factory agents send spec --control "/new"` and `bin/factory agents read spec`. Check the two send addresses against the register, the literal control digest in `fake-core/calls.jsonl`, `fixture screen` on stdout and an unchanged `board/events.jsonl`.
- **Remove one agent.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory agents remove <prefix>-reviewer` followed by `verify-factory.sh exec --scratch <scratch> -- bin/factory agents list`. Exit code is `0`, stdout prints `removed`, and `<prefix>-reviewer` now appears as `off` with address `-`.
- **Close the round.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory close` followed by `verify-factory.sh exec --scratch <scratch> -- bin/factory status`. Exit code is `0`, `<scratch>/product/rounds/<slug>/` contains `PLAN.md`, `RETRO.md`, `numbers.txt`, and `.round`, `<scratch>/round/state/closed` exists, `<scratch>/product/.open-rounds` drops the closed round, the recorded `serve` PID is dead, and `status` shows `serve: not running`.
- **Single-command proof.** Run `verify-factory.sh session --worktree <worktree> --evidence <evidence> --feature round-lifecycle`. Exit code is `0`, `<scratch>` is removed, no scratch `serve` process survives, and `<evidence>/post-cleanup-check.txt` records `evidence_preserved=yes`.

## Gotchas

- `team.tsv` copied from `assets/factory/team.tsv` contains `<provider/model>` placeholders and host-skill names; `agents up` refuses placeholders and missing skills. `verify-factory.sh launch` writes `stub/model` and `skills=none` to keep verification independent of host skills.
- `factory version` prints the version from `SKILL.md` (`metadata.version`) even when worktree Go code changed. Always confirm `doctor=OK` with matching `source_sha256` and `binary_sha256`.
- `factory close` requires a product folder recorded in `state/origin` or passed with `--product`. A round created without `--product` fails `close` unless `--product` is provided.
- `factory close --remove-merged` uses a two-run confirmation via `state/close.list`: the first `close` pass writes `state/close.list`, and `close --remove-merged` removes listed worktrees only when `state/close.list` exists, `board/events.jsonl` is clean and readable, and the factory can confirm that no registered launch remains live. Keep the worktrees if any launch is uncertain.
