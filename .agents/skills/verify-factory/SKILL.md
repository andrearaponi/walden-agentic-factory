---
name: verify-factory
description: "Build, identify, isolate, drive, and clean up the walden-agentic-factory CLI (cmd/factory) in a throwaway scratch round with a fake Herdr and throwaway product. Use when verifying CLI behavior, round lifecycle, board commands, cost reports, or loopback OTLP telemetry export from a repository worktree without touching any real Herdr session, live agent, global lock, or remote collector."
---

# Verify walden-agentic-factory CLI

Use this skill to prove user-facing behavior of the `factory` CLI built directly from a repository worktree. The primary interface in scope is the `factory` command line (`cmd/factory`). The read-only browser page served by `factory view` is a secondary interface and is outside the default CLI checks.

Never run verification against an installed `bin/factory`, a live round folder, the real Herdr session, live agents, `~/.local/state/agentic-factory/locks`, or a remote OTLP collector.

## Isolation and per-instance footprint

Two verification instances can run side by side when each instance uses its own `--scratch` directory, its own `--evidence` directory, and its own `--prefix`.

One instance takes:

- One scratch directory (`<scratch>`) holding the built binary (`<scratch>/bin/factory`), a fake `herdr` executable and JSON state (`<scratch>/fake-bin/herdr`, `<scratch>/fake-herdr/`), a throwaway product (`<scratch>/product`), a throwaway round (`<scratch>/round`), an isolated lock folder (`<scratch>/locks`), and an optional throwaway git repository (`<scratch>/origin-demo.git`, `<scratch>/checkout-demo`).
- One unique agent prefix (`vf<digits>`, at most 12 lowercase letters, digits, or hyphens) recorded only inside `<scratch>/fake-herdr/state.json`.
- One detached `<scratch>/round/bin/factory serve` process started by `agents up` or `serve --detach`, tracked by `<scratch>/round/state/serve.pid` and `<scratch>/round/state/serve.lock`.
- Zero fixed TCP ports by default. When driving a loopback mock OTLP collector or `factory view`, bind `127.0.0.1:0` so parallel runs never collide on a port.
- Zero shared machine state. It does not run `./install.sh`, does not write to `~/.agents/skills`, does not touch `~/.local/state/agentic-factory/locks`, does not send desktop notifications (`FACTORY_NOTIFY_SILENT=1`), and scrubs ambient `OTEL_*` and `FACTORY_OTEL_CAPTURE` variables.

## Launch

Build the binary from the target worktree with `go build -o <scratch>/bin/factory ./cmd/factory` and initialize a throwaway product and round with a unique prefix and fake `herdr`:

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
3. Installs a stateful fake `herdr` at `<scratch>/fake-bin/herdr` that handles `agent list`, `agent get`, `agent wait`, `agent start`, `agent prompt`, `tab create`, `pane layout`, `pane split`, `pane close`, and `notification show` with full prefixed agent names, logging calls to `<scratch>/fake-herdr/`.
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

`doctor` is read-only. It verifies the actual build rather than trusting the `factory 0.8.0` version string alone:

- `<scratch>/bin/factory` exists, is executable, and its SHA-256 matches `BINARY_SHA256` in `<scratch>/build.meta`.
- `<scratch>/round/bin/factory` is byte-for-byte identical (`cmp -s`) to `<scratch>/bin/factory`.
- `go version -m <scratch>/round/bin/factory` reports module `github.com/andrearaponi/walden-agentic-factory/cmd/factory`.
- `<scratch>/round/bin/factory version` matches `metadata.version` in `<worktree>/SKILL.md`.
- Current worktree `HEAD`, dirty count, and freshly computed `SOURCE_SHA256` match `<scratch>/build.meta`. Any commit or uncommitted edit in the worktree after `launch` fails `doctor` until you rebuild.
- `PATH="<scratch>/fake-bin:$PATH" command -v herdr` resolves to `<scratch>/fake-bin/herdr`.
- `<scratch>/round/factory.env` has an effective last `LOCK_DIR` equal to `<scratch>/locks`, and any configured `OTEL_EXPORTER_OTLP_ENDPOINT` in `factory.env` or the environment uses a loopback host (`127.0.0.1`, `localhost`, or `::1`).
- If `<scratch>/round/state/serve.pid` exists and is alive, `ps -ww -p <pid> -o args=` shows `<scratch>/round/bin/factory`.

## Drive

Run individual CLI commands inside the isolated scratch round with `exec`:

```bash
.agents/skills/verify-factory/scripts/verify-factory.sh exec \
	--scratch /tmp/vf-scratch -- bin/factory status
```

For role-gated board commands (`item add`, `assign`, `done`, `review submit`), pass `--as <role-or-agent>` after `agents up` has populated `state/panes.tsv`. `exec` unsets any ambient `HERDR_PANE_ID` for assistant commands and sets `HERDR_PANE_ID` to the recorded scratch pane when `--as` is given.

For tests that drive a loopback mock OTLP collector, pass `--allow-loopback-otel` and set `OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:<port>`. Any non-loopback endpoint in either the environment or `factory.env` is refused. Without `--allow-loopback-otel`, `exec` sets `OTEL_EXPORTER_OTLP_ENDPOINT=""` and `OTEL_SDK_DISABLED=true` so `factory.env` cannot enable export.

For a full single-command session that launches, runs `doctor`, drives a mapped scenario or custom script, saves evidence, cleans up on exit, and verifies post-cleanup state, use `session`:

```bash
.agents/skills/verify-factory/scripts/verify-factory.sh session \
	--worktree . \
	--evidence /tmp/vf-evidence \
	--feature round-lifecycle
```

Pass `--drive <script>` instead of `--feature` to run custom CLI assertions inside the managed session. Read [features/README.md](features/README.md) before driving a feature.

## Evidence

Always pass an `--evidence <dir>` location outside `--scratch`. Do not commit verification evidence into the repository.

Proof standards for every run:

- Exercise the real `bin/factory` CLI path in the scratch round, not internal Go functions or test-only shortcuts.
- Capture both the command output with its exit code and the resulting on-disk state (`build.meta`, `doctor.txt`, `status.txt`, `status.json`, archived product files, `state/closed`, `fake-herdr/calls.log`).
- When verifying a dry-run mode such as `agents up --dry-run`, confirm from `fake-herdr/calls.log` and `state/panes.tsv` that no tab or agent was started.
- Mock only the external boundaries that production code already isolates (`herdr` via `PATH`, local bare git remotes, synthetic session JSONL files, and loopback mock OTLP HTTP servers).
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
3. Stops PIDs recorded in `<scratch>/round/state/serve.pid` and `<scratch>/round/state/telemetry/daemon.pid` only after verifying `ps -ww -p <pid> -o args=` matches `<scratch>/round/bin/factory`, and stops any orphaned fake `herdr` wait children whose command line matches `<scratch>/fake-herdr`. It never kills processes by name or signals unverified PIDs.
4. Verifies via `ps` that no process running `<scratch>/round/bin/factory` or `<scratch>/fake-herdr` survives.
5. Removes `<scratch>` and verifies that `--evidence` still exists.

Run `cleanup` after failed iterations too so no detached `serve` process or scratch folder is stranded.

## Helpers

The skill ships one executable Bash 3.2 script: [scripts/verify-factory.sh](scripts/verify-factory.sh).

| Subcommand | Purpose | Key flags |
| --- | --- | --- |
| `launch` | Build `./cmd/factory`, create fake `herdr`, throwaway product, and scratch round | `--worktree <dir>`, `--scratch <dir>`, `[--prefix <prefix>]`, `[--round <name>]`, `[--with-repo]` |
| `doctor` | Read-only check of binary SHA-256, worktree source match, isolation, and running `serve` process | `--scratch <dir>`, `[--allow-loopback-otel]` |
| `exec` | Run a command inside the isolated scratch round with fake `herdr` first on `PATH` | `--scratch <dir>`, `[--as <agent-or-role>]`, `[--allow-loopback-otel]`, `-- <command...>` |
| `cleanup` | Stop recorded scratch processes, assert none survive, remove scratch, keep evidence | `--scratch <dir>`, `[--evidence <dir>]` |
| `session` | Run `launch`, `doctor`, drive (`--feature` or `--drive`), evidence capture, and guaranteed `cleanup` as one command | `--worktree <dir>`, `--evidence <dir>`, `[--scratch <dir>]`, `[--prefix <prefix>]`, `[--round <name>]`, `[--feature <name>]`, `[--drive <script>]`, `[--with-repo]`, `[--allow-loopback-otel]` |

## Feature map

Read [features/README.md](features/README.md) for the full verification index and per-feature recipes:

- [features/round-lifecycle.md](features/round-lifecycle.md): product and round init, `agents up`, `agents list`, `status`, `agents remove`, `serve`, and `close`.
- [features/item-workflow.md](features/item-workflow.md): `worktree`, `item add`, `assign`, `done`, `review submit`, `show`, `metrics`, and `log verify`.
- [features/costs-report.md](features/costs-report.md): offline local `costs` report on synthetic pi and Claude Code sessions.
- [features/telemetry-export.md](features/telemetry-export.md): default-off telemetry check and loopback mock OTLP export.
