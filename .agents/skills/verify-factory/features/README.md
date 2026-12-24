# Factory CLI verification map

This directory is the maintained source for verifying user-facing CLI behavior of `walden-agentic-factory`. Read this index before driving the CLI, then follow the matching feature file.

## Baseline preconditions

- Build the CLI from the target worktree using `.agents/skills/verify-factory/scripts/verify-factory.sh launch --worktree <worktree> --scratch <scratch>`.
- Use a unique `--scratch` directory and a unique `--prefix` per run so concurrent runs do not share state.
- Choose an `--evidence <dir>` outside `--scratch` so cleanup preserves all captured proof files.
- Run `.agents/skills/verify-factory/scripts/verify-factory.sh doctor --scratch <scratch>` and require `doctor=OK` with matching `source_sha256` and `binary_sha256`.
- Never drive an installed `bin/factory`, a live round folder, the real Core instance, live agents, or a non-loopback OTLP collector.

## Driving conventions

- Start each recipe from a freshly launched scratch round unless the recipe says otherwise.
- Run all CLI commands through `verify-factory.sh exec --scratch <scratch> -- <command...>` so fake `hc` stays first on `PATH`, notifications stay silent, and ambient `OTEL_*` variables stay scrubbed.
- Pass `--as <role-or-agent>` for commands that require a specific registered worker (`item add`, `assign`, `done`, `blocked`, `paused`, `review submit`, `finding leave`, `ask`, `drop`, `merge request`, and `approve` as `spec`).
- Pass `--allow-loopback-otel` only when driving a loopback mock OTLP collector on `127.0.0.1`, `localhost`, or `::1`. `--allow-loopback-otel` clears ambient `OTEL_SDK_DISABLED` while still honoring `factory.env` or an explicit `-- env OTEL_SDK_DISABLED=true ...` command.
- Treat every command as literal and keep flags unchanged.
- Always run `verify-factory.sh cleanup --scratch <scratch> --evidence <evidence>` when finished, even after a failed run.

## Proof and skip reporting

- Capture the command, stdout, stderr, exit code, and resulting files or process state, not only the last command output.
- Verify mutation side effects with a read-only second command (`status`, `agents list`, `show`, `log verify`, or file inspection in `<product>/rounds/<slug>/`).
- Confirm after cleanup that the scratch directory is absent, no scratch `serve` or daemon PID survives, and the evidence directory retains all captured files.
- Record the feature ID and entry point used with every proof run.
- Report an unreachable path with the attempted command and unmet precondition. Do not claim a skipped path passed through a different entry point.

## Feature entry contract

Each feature file starts with an H1 title and one paragraph describing the user-visible behavior. It then uses four H2 sections in this order:

1. `Sub-features` lists short IDs with one line for each behavior.
2. `How to get to it (user POV)` lists every user entry point.
3. `Driving it with verify-factory.sh` starts with `Preconditions:` and uses labeled bullets pairing each user action with an exact command and observable result.
4. `Gotchas` lists traps that can waste or invalidate a verification run.

Keep Go implementation details out of the map. Name only user paths, commands, required state, and observable proof.

## Features

- [Round lifecycle](./round-lifecycle.md) covers product and round init, `agents up`, `agents kinds`, `agents add`, `agents list`, `status`, `agents remove`, and `close`.
- [Item workflow](./item-workflow.md) covers `worktree` (`main`, `integration`, `add`, `list`), `item add`, `assign`, `done`, `blocked`, `paused`, `review submit`, `finding leave`, `delivery merged`, `show`, `metrics`, and `log verify`.
- [Pending hand-offs](./pending-handoffs.md) covers `status --for assistant`, `pending`, `wait`, `inbox`, `merge request`, `merge done`, `ask`, `answer`, `note`, `hold`, and `resume`.
- [Serve watches](./serve-watches.md) covers foreground and detached `serve`, `serve --stop`, `agents up` and `agents add` while `serve` runs, delayed-start stall alerts, question and merge alerts, and stream failure.
- [Costs report](./costs-report.md) covers offline local `costs` and `costs --by` breakdowns with signed rounding notes on synthetic pi and Claude Code sessions, `--since`, and `--cwd`.
- [Rework report](./rework-report.md) covers offline local `rework` category and item tables, two-way signed rounding notes, and reconciliation with `costs --by item`.
- [Tools report](./tools-report.md) covers offline local `tools` reporting across agents, command kinds, tools, failures, and unresolved calls.
- [Telemetry export](./telemetry-export.md) covers default-off telemetry behavior, loopback mock OTLP/HTTP export (default gzip and uncompressed), final trace spans, and standalone daemon commands.
