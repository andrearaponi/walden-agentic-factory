# Round lifecycle

Round lifecycle lets the operator's assistant create a throwaway product and round, preview and start the agent team with detached `serve`, inspect live status, remove an agent, and close the round while archiving scrubbed round files to the product and stopping `serve`.

## Sub-features

- `lifecycle-init` creates a product folder and a linked round folder carrying the built worktree binary.
- `lifecycle-agents-dry-run` prints planned `herdr agent start` commands without creating panes or starting `serve`.
- `lifecycle-agents-up` starts enabled agents with full prefixed names in fake Herdr and launches detached `bin/factory serve`.
- `lifecycle-status` reports live agent states, `serve: running`, and telemetry state in both text and JSON format 1.
- `lifecycle-agents-remove` closes one agent pane, removes its row from `state/panes.tsv`, and disables its row in `team.tsv`.
- `lifecycle-close` archives scrubbed `PLAN.md`, `RETRO.md`, and `numbers.txt` into `<product>/rounds/<slug>/`, clears `.open-rounds`, writes `state/closed`, and stops `serve`.

## How to get to it (user POV)

- Run `factory init --new-product <product-dir>` and `factory init <round-dir> --product <product-dir> --name <round> --prefix <prefix>`.
- Run `bin/factory agents up --dry-run` and `bin/factory agents up`.
- Run `bin/factory agents list` and `bin/factory status` (or `bin/factory status --json`).
- Run `bin/factory agents remove <name>`.
- Run `bin/factory close` (and `bin/factory close --remove-merged` after stopping all agents).

## Driving it with verify-factory.sh

Preconditions:

- Scratch round is launched with `verify-factory.sh launch --worktree <worktree> --scratch <scratch> --prefix <prefix>`.
- `verify-factory.sh doctor --scratch <scratch>` exits `0` with `doctor=OK`.
- `<evidence>` is a directory outside `<scratch>`.

- **Preview agent launch.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory agents up --dry-run`. Exit code is `0`, stdout prints planned `herdr agent start` commands with full prefixed names and `names: free in this Herdr session`, and `state/panes.tsv` does not exist yet.
- **Start team and serve.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory agents up`. Exit code is `0`, stdout prints `started` for each enabled prefixed agent and `serve: started (pid <pid>)`, and `<scratch>/round/state/serve.pid` exists.
- **Verify running build.** Run `verify-factory.sh doctor --scratch <scratch>`. Exit code is `0`, stdout prints `serve_state=running` with the recorded `serve_pid`, confirming the running process executes `<scratch>/round/bin/factory`.
- **Inspect agents and status.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory agents list`, `verify-factory.sh exec --scratch <scratch> -- bin/factory status`, and `verify-factory.sh exec --scratch <scratch> -- bin/factory status --json`. Exit code is `0` for all three, full prefixed agent names appear as `idle`, text status shows `serve: running (pid <pid>)`, and JSON output is valid format `1`.
- **Remove one agent.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory agents remove <prefix>-reviewer` followed by `verify-factory.sh exec --scratch <scratch> -- bin/factory agents list`. Exit code is `0`, stdout prints `removed`, and `<prefix>-reviewer` now appears as `off` with pane `-`.
- **Close the round.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory close` followed by `verify-factory.sh exec --scratch <scratch> -- bin/factory status`. Exit code is `0`, `<scratch>/product/rounds/<slug>/` contains `PLAN.md`, `RETRO.md`, `numbers.txt`, and `.round`, `<scratch>/round/state/closed` exists, `<scratch>/product/.open-rounds` drops the closed round, the recorded `serve` PID is dead, and `status` shows `serve: not running`.
- **Single-command proof.** Run `verify-factory.sh session --worktree <worktree> --evidence <evidence> --feature round-lifecycle`. Exit code is `0`, `<scratch>` is removed, no scratch `serve` process survives, and `<evidence>/post-cleanup-check.txt` records `evidence_preserved=yes`.

## Gotchas

- `team.tsv` copied from `assets/factory/team.tsv` contains `<provider/model>` placeholders and host-skill names; `agents up` refuses placeholders and missing skills. `verify-factory.sh launch` writes `stub/model` and `skills=none` to keep verification independent of host skills.
- `factory version` alone prints `factory 0.8.0` even when worktree Go code changed. Always confirm `doctor=OK` with matching `source_sha256` and `binary_sha256`.
- `factory close` requires a product folder recorded in `state/origin` or passed with `--product`. A round created without `--product` fails `close` unless `--product` is provided.
- `factory close --remove-merged` removes nothing while any agent recorded in `state/panes.tsv` is still running in Herdr; remove agents first when proving worktree removal.
