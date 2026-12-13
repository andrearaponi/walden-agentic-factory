# Telemetry export

Telemetry export confirms that OpenTelemetry export is disabled by default and, when pointed at a local loopback mock OTLP/HTTP collector, exports spooled round records, synthetic session telemetry, and final trace spans without contacting any remote host.

## Sub-features

- `telemetry-default-off` confirms `telemetry status` reports telemetry disabled when `OTEL_EXPORTER_OTLP_ENDPOINT` is unset, even if `factory.env` has an endpoint line and `--allow-loopback-otel` is not passed.
- `telemetry-loopback-export` generates exportable telemetry data (a live sample and optional synthetic sessions under an isolated `HOME` and `CLAUDE_CONFIG_DIR`) and exports OTLP payloads to a loopback collector on `127.0.0.1`.
- `telemetry-final` emits finalization records on `telemetry export --final` and updates `state/telemetry/last.json`.
- `telemetry-guard` refuses non-loopback endpoints from either the environment or `factory.env` under `verify-factory.sh`.

## How to get to it (user POV)

- Run `bin/factory telemetry status`.
- Run `bin/factory telemetry sample` to record a live status sample in the telemetry spool.
- Run `bin/factory telemetry export` with `OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:<port>`.
- Run `bin/factory telemetry export --final` with `OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:<port>`.

## Driving it with verify-factory.sh

Preconditions:

- Scratch round is launched with `verify-factory.sh launch --worktree <worktree> --scratch <scratch>`.
- `verify-factory.sh doctor --scratch <scratch>` exits `0` with `doctor=OK`.
- For active export checks, a disposable loopback mock OTLP/HTTP server listens on `127.0.0.1:<ephemeral-port>` and records incoming `/v1/traces`, `/v1/logs`, and `/v1/metrics` requests inside `<scratch>/mock-otlp/`.
- For synthetic session export checks, create an isolated `<scratch>/fake-home` with pi sessions under `<scratch>/fake-home/.pi/agent/sessions/<pi-encoded-round-path>/` (for example, `--tmp-vf-scratch-round--`) and Claude Code sessions under `<scratch>/fake-home/.claude/projects/<claude-encoded-round-path>/` (for example, `-tmp-vf-scratch-round`).

- **Confirm disabled default.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory telemetry status`. Exit code is `0`, stdout reports telemetry disabled, and no network call is made.
- **Generate exportable spool data.** With the mock collector running on `http://127.0.0.1:<port>` and `FACTORY_OTEL_CAPTURE=metadata`, run `HOME="<scratch>/fake-home" CLAUDE_CONFIG_DIR="<scratch>/fake-home/.claude" OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:<port>" FACTORY_OTEL_CAPTURE=metadata verify-factory.sh exec --scratch <scratch> --allow-loopback-otel -- bin/factory telemetry sample`. Exit code is `0` and `<scratch>/round/state/telemetry/events.jsonl` contains the sampled record.
- **Export to loopback mock collector.** Run `HOME="<scratch>/fake-home" CLAUDE_CONFIG_DIR="<scratch>/fake-home/.claude" OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:<port>" FACTORY_OTEL_CAPTURE=metadata verify-factory.sh exec --scratch <scratch> --allow-loopback-otel -- bin/factory telemetry export`. Exit code is `0` and the mock collector records at least one OTLP HTTP request (for example `/v1/metrics` for the sampled status and any synthetic session metrics or spans).
- **Run final export and check status.** Run `HOME="<scratch>/fake-home" CLAUDE_CONFIG_DIR="<scratch>/fake-home/.claude" OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:<port>" FACTORY_OTEL_CAPTURE=metadata verify-factory.sh exec --scratch <scratch> --allow-loopback-otel -- bin/factory telemetry export --final` followed by `OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:<port>" verify-factory.sh exec --scratch <scratch> --allow-loopback-otel -- bin/factory telemetry status`. Exit code is `0`, `state/telemetry/last.json` records the export, and the mock collector receives the final trace batch.
- **Stop mock collector and verify cleanup.** Stop the mock OTLP server process before calling `verify-factory.sh cleanup --scratch <scratch> --evidence <evidence>`. Save recorded mock OTLP summaries and `telemetry status` output into `<evidence>`.

## Gotchas

- Running `bin/factory telemetry export` on a fresh round with no spooled events and no synthetic sessions sends zero HTTP requests. Always generate spool data (such as `bin/factory telemetry sample` or `bin/factory signal`) or seed synthetic sessions under an isolated `HOME` and `CLAUDE_CONFIG_DIR` first.
- `bin/factory telemetry export` discovers sessions from `$HOME/.pi/agent/sessions/<pi-encoded-round-path>/` and `$CLAUDE_CONFIG_DIR/projects/<claude-encoded-round-path>/` rather than CLI flags. Always point `HOME` and `CLAUDE_CONFIG_DIR` inside `<scratch>` so real user sessions are never read.
- Never point `OTEL_EXPORTER_OTLP_ENDPOINT` at a real collector or non-loopback host in either the environment or `factory.env`. `verify-factory.sh` rejects non-loopback hosts under `--allow-loopback-otel` and forces `OTEL_EXPORTER_OTLP_ENDPOINT=""` with `OTEL_SDK_DISABLED=true` otherwise.
- Bind the mock OTLP collector to `127.0.0.1` port `0` (ephemeral) and stop it in a `trap` inside the drive script so no listening socket survives cleanup.
- Keep `FACTORY_OTEL_CAPTURE=metadata` unless a specific criterion explicitly tests `full` capture with synthetic data.
