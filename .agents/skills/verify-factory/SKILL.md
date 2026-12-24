---
name: verify-factory
description: "Build, identify, isolate, drive, and clean up the walden-agentic-factory CLI (cmd/factory) in a throwaway scratch round with a fake Core and throwaway product. Use when verifying CLI behavior, round lifecycle, board commands, pending hand-offs, serve watches, cost breakdowns, rework reports, tool reports, or loopback OTLP telemetry export from a repository worktree without touching any real Core instance, live agent, global lock, or remote collector."
---

# Verify walden-agentic-factory CLI

Use this skill to prove user-facing behavior of the `factory` CLI built directly from a repository worktree. The primary interface in scope is the `factory` command line (`cmd/factory`). The read-only browser page served by `factory view` is a secondary interface and is outside the default CLI checks.

Never run verification against an installed `bin/factory`, a live round folder, the real Core instance, live agents, `~/.local/state/agentic-factory/locks`, or a remote OTLP collector.

## Isolation and per-instance footprint

Two verification instances can run side by side when each instance uses its own `--scratch` directory, its own `--evidence` directory, and its own `--prefix`.

One instance takes:

- One scratch directory (`<scratch>`) holds the binary (`bin/factory`), a fake `hc connect` (`fake-bin/hc`, `fake-core/`), a throwaway product and round (`product/`, `round/`), private locks (`locks/`), isolated home and XDG folders, and optional Git fixtures (`origin-demo.git`, `checkout-demo/`).
- One unique agent prefix in `round/team.tsv`. Registered launches in `round/state/terminals.json` point only to the scratch Core.
- One detached `<scratch>/round/bin/factory serve` process started by `agents up` or `serve --detach`, tracked by `<scratch>/round/state/serve.pid` and `<scratch>/round/state/serve.lock`.
- Zero fixed TCP ports by default. When driving a loopback mock OTLP collector or `factory view`, bind `127.0.0.1:0` so parallel runs never collide on a port.
- Zero shared machine state. It does not run `./install.sh`, does not write to `~/.agents/skills`, does not touch `~/.local/state/agentic-factory/locks`, does not send desktop notifications (`FACTORY_NOTIFY_SILENT=1`), and scrubs ambient `OTEL_*` and `FACTORY_OTEL_CAPTURE` variables.

## Launch

Build the binary from the target worktree with `go build -o <scratch>/bin/factory ./cmd/factory` and initialize a throwaway product and round with a unique prefix and fake `hc`:

```bash
.agents/skills/verify-factory/scripts/verify-factory.sh launch \
	--worktree . \
	--scratch /tmp/vf-scratch \
	--prefix vf101
```

Pass `--with-repo` when the test needs a throwaway local git origin and checkout for `worktree main` and `worktree add`.

What `launch` creates from an empty scratch directory:

1. Validates that `--scratch` does not resolve to `/`, `$HOME`, or equal, contain, or lie inside `--worktree`, refuses an existing non-empty directory that lacks `.verify-factory-scratch`, and writes `.verify-factory-scratch` before building.
2. Compiles `./cmd/factory` inside `--worktree` into `<scratch>/bin/factory`.
3. Installs a stateful fake `hc connect` and non-executing CLI and notification stand-ins. The fake handles JSON-RPC hello, terminal lifecycle, input, screen reads and event subscriptions. It never runs a model or opens a socket. An absent or changed stand-in invalidates the environment.
4. Runs `<scratch>/bin/factory init --new-product <scratch>/product --skill <worktree>`.
5. Runs `<scratch>/bin/factory init <scratch>/round --product <scratch>/product --name <round> --prefix <prefix> --skill <worktree>`, which copies `<scratch>/bin/factory` into `<scratch>/round/bin/factory`.
6. Sets `LOCK_DIR="<scratch>/locks"` in `<scratch>/round/factory.env` and writes deterministic `team.tsv` rows with full prefixed names (`<prefix>-orchestrator`, `<prefix>-spec`, `<prefix>-implementer`, `<prefix>-reviewer`, and `#off <prefix>-tester`), stub model `stub/model`, and `skills` set to `none` so no host-installed skills are required.
7. Writes `<scratch>/build.meta` recording the worktree path, Git `HEAD`, dirty count, SHA-256 of build-affecting worktree files (`go.mod`, `go.sum`, `skill.go`, `SKILL.md`, `cmd/`, `internal/`, `assets/`), SHA-256 of `<scratch>/bin/factory`, UTC build time, Go version, and `factory version`.

Ready means `launch` exits `0` and `doctor` exits `0` with `doctor=OK`.

## Doctor

Run `doctor` before driving any scenario and again whenever a binary, process, or worktree edit might have drifted:

```bash
.agents/skills/verify-factory/scripts/verify-factory.sh doctor \
	--scratch /tmp/vf-scratch
```

`doctor` is read-only. It verifies the actual build rather than trusting `factory version` alone:

- `<scratch>/bin/factory` exists, is executable, and its SHA-256 matches `BINARY_SHA256` in `<scratch>/build.meta`.
- `<scratch>/round/bin/factory` is byte-for-byte identical (`cmp -s`) to `<scratch>/bin/factory`.
- `go version -m <scratch>/round/bin/factory` reports module `github.com/andrearaponi/walden-agentic-factory/cmd/factory`.
- `<scratch>/round/bin/factory version` matches `metadata.version` in `<worktree>/SKILL.md`.
- Current worktree `HEAD`, dirty count, and freshly computed `SOURCE_SHA256` match `<scratch>/build.meta`. Any commit or uncommitted edit in the worktree after `launch` fails `doctor` until you rebuild.
- `hc` resolves to `<scratch>/fake-bin/hc`. The scratch executables match their recorded digest, and registered terminals match scratch state.
- `<scratch>/round/factory.env` has an effective last `LOCK_DIR` equal to `<scratch>/locks`, and any configured `OTEL_EXPORTER_OTLP_ENDPOINT` in `factory.env` uses a loopback host (`127.0.0.1`, `localhost`, or `::1`). When `--allow-loopback-otel` is passed, `doctor` also requires any ambient `OTEL_EXPORTER_OTLP_ENDPOINT` in the environment to use a loopback host; without `--allow-loopback-otel`, an ambient environment endpoint prints `telemetry=scrubbed-on-exec` because default `exec` clears it.
- If `<scratch>/round/state/serve.pid` exists and is alive, `ps -ww -p <pid> -o args=` shows `<scratch>/round/bin/factory`.

## Drive

Run individual CLI commands inside the isolated scratch round with `exec`:

```bash
.agents/skills/verify-factory/scripts/verify-factory.sh exec \
	--scratch /tmp/vf-scratch -- bin/factory status
```

For worker commands (`item add`, `assign`, `done`, `review submit`, `ask`, `merge request`), pass `--as <role-or-agent>` after `agents up`. `exec` clears ambient Core and TUI selection and worker identity. It sets a private `HC_SESSION` and `HC_SOCKET`. With `--as` it supplies `HC_TERMINAL_ID`, `HC_TERMINAL_SOCKET` and `FACTORY_LAUNCH_ID` from the scratch registration in `state/terminals.json`. Without `--as` it runs as the assistant.

For tests that drive a loopback mock OTLP collector, first write the synthetic yes in the scratch round's `PLAN.md` and its line in `factory.env`, as [features/telemetry-export.md](features/telemetry-export.md) shows: without them no team, service or send command sends. Then pass `--allow-loopback-otel` and set `OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:<port>`. `--allow-loopback-otel` clears any ambient `OTEL_SDK_DISABLED` from the caller shell so loopback export runs in environments that export `OTEL_SDK_DISABLED=true`, while still honoring `OTEL_SDK_DISABLED` in `factory.env` or an explicit `-- env OTEL_SDK_DISABLED=true ...` command. With `--allow-loopback-otel`, `exec` refuses a non-loopback effective endpoint: the environment wins when set (even when empty), otherwise `factory.env` supplies the value. `doctor` checks `factory.env` independently, even when the environment masks it. Without `--allow-loopback-otel`, `exec` sets `OTEL_EXPORTER_OTLP_ENDPOINT=""` and `OTEL_SDK_DISABLED=true` so `factory.env` cannot enable export.

For a full single-command session that launches, runs `doctor`, drives a built-in scenario or custom script, saves evidence, cleans up on exit, and verifies post-cleanup state, use `session`:

```bash
.agents/skills/verify-factory/scripts/verify-factory.sh session \
	--worktree . \
	--evidence /tmp/vf-evidence \
	--feature round-lifecycle
```

`session --feature <name>` includes two built-in drivers: `round-lifecycle` and `item-workflow`. Pass `--drive <script>` instead of `--feature` to drive any other mapped feature or custom CLI assertions inside the managed session. Read [features/README.md](features/README.md) before driving a feature.

## Evidence

Always pass a fresh `--evidence <dir>` location outside `--scratch`. Never reuse a previous evidence directory: captured board files can be read-only, and a copy failure during evidence capture does not necessarily fail the session. Preserve failed attempts and choose a new directory for the retry. Do not commit verification evidence into the repository.

Proof standards for every run:

- Exercise the real `bin/factory` CLI path in the scratch round, not internal Go functions or test-only shortcuts.
- Capture both the command output with its exit code and the resulting on-disk state (`build.meta`, `doctor.txt`, `status.txt`, `status.json`, archived product files, `state/closed`, `fake-core/calls.jsonl`).
- In a new scratch round, `agents up --dry-run` must leave no calls in `fake-core/calls.jsonl`, no `round/state/terminals.json` and no `round/state/serve.pid`.
- Mock only the external boundaries that production code already isolates (`hc` via `PATH`, local bare git remotes, synthetic session JSONL files, and loopback mock OTLP HTTP servers).
- Confirm after cleanup that the evidence directory still exists and holds the captured proof artifacts.

## Cleanup

Tear down the scratch round and remove the scratch directory with `cleanup`:

```bash
.agents/skills/verify-factory/scripts/verify-factory.sh cleanup \
	--scratch /tmp/vf-scratch \
	--evidence /tmp/vf-evidence
```

What `cleanup` does:

1. Refuses if `--scratch` resolves to `/` or `$HOME`, if `--evidence` resolves to `--scratch` or inside `--scratch`, or if `<scratch>/.verify-factory-scratch` is missing.
2. Runs `<scratch>/round/bin/factory serve --stop` and `<scratch>/round/bin/factory telemetry stop` inside the isolated environment.
3. Stops PIDs recorded in `<scratch>/round/state/serve.pid` and `<scratch>/round/state/telemetry/daemon.pid` only after verifying `ps -ww -p <pid> -o args=` matches `<scratch>/round/bin/factory`, and stops any recorded connectors whose command line matches `<scratch>/fake-bin/hc connect`. It never kills processes by name or signals unverified PIDs.
4. Verifies via `ps` that no process running `<scratch>/round/bin/factory` or `<scratch>/fake-bin/hc connect` survives.
5. Removes `<scratch>` and verifies that `--evidence` still exists.

Run `cleanup` after failed iterations too so no detached `serve` process or scratch folder is stranded.

## Helpers

The session harness is [scripts/verify-factory.sh](scripts/verify-factory.sh) (Bash 3.2). For a frozen synthetic workload and repeated baseline/candidate measurements, use [the offline benchmark protocol](benchmark.md) and its executable Python 3.9+ driver [scripts/benchmark.py](scripts/benchmark.py). The benchmark adds no product behavior and makes no live-token or cost claim. To compare the behavior of a change with a fixed base, use [the frozen synthetic evaluation](evaluation/README.md) and its driver [scripts/evaluate.py](scripts/evaluate.py).

| Subcommand | Purpose | Key flags |
| --- | --- | --- |
| `launch` | Build `./cmd/factory`, create fake `hc`, throwaway product, and scratch round | `--worktree <dir>`, `--scratch <dir>`, `[--prefix <prefix>]`, `[--round <name>]`, `[--with-repo]` |
| `doctor` | Read-only check of binary SHA-256, worktree source match, isolation, and running `serve` process | `--scratch <dir>`, `[--allow-loopback-otel]` |
| `exec` | Run a command inside the isolated scratch round with fake `hc` first on `PATH` | `--scratch <dir>`, `[--as <agent-or-role>]`, `[--allow-loopback-otel]`, `-- <command...>` |
| `cleanup` | Stop recorded scratch processes, assert none survive, remove scratch, keep evidence | `--scratch <dir>`, `[--evidence <dir>]` |
| `session` | Run `launch`, `doctor`, drive (`--feature` for built-in `round-lifecycle` or `item-workflow`, or `--drive` for custom scripts), evidence capture, and guaranteed `cleanup` as one command | `--worktree <dir>`, `--evidence <dir>`, `[--scratch <dir>]`, `[--prefix <prefix>]`, `[--round <name>]`, `[--feature <round-lifecycle\|item-workflow>]`, `[--drive <script>]`, `[--with-repo]`, `[--allow-loopback-otel]` |

The fake logs method, PID, address and send digest (not prompt text) in `<scratch>/fake-core/calls.jsonl`. It saves terminal records in `state.json` and changes in `events.jsonl` under the same directory. To control a test:

- Create `fake-core/hold.terminal.run` before an `agents add`. Wait for `fake-core/waiting.terminal.run` to prove creation before binding. Remove the hold file to release the reply. For readiness before the team's delayed notification, use `hold.team-events` and wait for `waiting.team-events`; the per-launch readiness stream remains unblocked. `hold.events` delays every subscription and cannot prove that order.
- Create `fake-core/fail-stream` to end the event connection. Check the warning and the independent board watches, then remove the file before restarting the service.

## Feature map

Read [features/README.md](features/README.md) for the full verification index and per-feature recipes:

- [features/round-lifecycle.md](features/round-lifecycle.md): product and round init, `agents up`, `agents kinds`, `agents add`, `agents list`, `status`, `agents remove`, and `close`.
- [features/item-workflow.md](features/item-workflow.md): `worktree` (`main`, `integration`, `add`, `list`), `item add`, `assign`, `done`, `blocked`, `paused`, `review submit`, `finding leave`, `delivery merged`, `show`, `metrics`, and `log verify`.
- [features/pending-handoffs.md](features/pending-handoffs.md): `status --for assistant`, `pending`, `wait`, `inbox`, `merge request`, `merge done`, `ask`, `answer`, `note`, `hold`, and `resume`.
- [features/serve-watches.md](features/serve-watches.md): foreground and detached `serve`, `serve --stop`, `agents up` and `agents add` while `serve` runs, delayed-start stall alerts, question and merge alerts, and stream failure.
- [features/costs-report.md](features/costs-report.md): offline local `costs` and `costs --by` breakdowns with signed rounding notes on synthetic pi and Claude Code sessions.
- [features/rework-report.md](features/rework-report.md): offline local `rework` report with category and item tables, two-way signed rounding notes, and `costs --by item` reconciliation.
- [features/tools-report.md](features/tools-report.md): offline local `tools` efficiency report across agents, command kinds, tools, failures, and unresolved calls.
- [features/telemetry-export.md](features/telemetry-export.md): default-off telemetry check, loopback mock OTLP export (default gzip and uncompressed), final spans, and standalone daemon lifecycle.
