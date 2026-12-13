# Telemetry export

Telemetry export confirms that OpenTelemetry export is disabled by default and, when pointed at a local loopback mock OTLP/HTTP collector, exports round events, metrics, and final trace spans without contacting any remote host.

## Sub-features

- `telemetry-default-off` confirms `telemetry status` reports telemetry disabled when `OTEL_EXPORTER_OTLP_ENDPOINT` is unset.
- `telemetry-loopback-export` exports spooled records and synthetic session metrics to a loopback OTLP/HTTP collector on `127.0.0.1`.
- `telemetry-final` emits finalization records on `telemetry export --final` and updates `state/telemetry/last.json`.
- `telemetry-guard` refuses non-loopback endpoints under `verify-factory.sh`.

## How to get to it (user POV)

- Run `bin/factory telemetry status`.
- Run `bin/factory telemetry export` with `OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:<port>`.
- Run `bin/factory telemetry export --final` with `OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:<port>`.

## Driving it with verify-factory.sh

Preconditions:

- Scratch round is launched with `verify-factory.sh launch --worktree <worktree> --scratch <scratch>`.
- `verify-factory.sh doctor --scratch <scratch>` exits `0` with `doctor=OK`.
- For active export checks, a disposable loopback mock OTLP/HTTP server listens on `127.0.0.1:<ephemeral-port>` and records incoming `/v1/traces`, `/v1/logs`, and `/v1/metrics` requests inside `<scratch>/mock-otlp/`.

- **Confirm disabled default.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory telemetry status`. Exit code is `0`, stdout reports telemetry disabled, and no network call is made.
- **Export to loopback mock collector.** With the mock collector running on `http://127.0.0.1:<port>` and `FACTORY_OTEL_CAPTURE=metadata`, run `OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:<port>" FACTORY_OTEL_CAPTURE=metadata verify-factory.sh exec --scratch <scratch> --allow-loopback-otel -- bin/factory telemetry export`. Exit code is `0` and the mock collector records OTLP payloads.
- **Run final export and check status.** Run `OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:<port>" FACTORY_OTEL_CAPTURE=metadata verify-factory.sh exec --scratch <scratch> --allow-loopback-otel -- bin/factory telemetry export --final` followed by `OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:<port>" verify-factory.sh exec --scratch <scratch> --allow-loopback-otel -- bin/factory telemetry status`. Exit code is `0`, `state/telemetry/last.json` records the export, and the mock collector receives the final batch.
- **Stop mock collector and verify cleanup.** Stop the mock OTLP server process before calling `verify-factory.sh cleanup --scratch <scratch> --evidence <evidence>`. Save recorded mock OTLP summaries and `telemetry status` output into `<evidence>`.

## Gotchas

- Never point `OTEL_EXPORTER_OTLP_ENDPOINT` at a real collector or non-loopback host. `verify-factory.sh` rejects non-loopback hosts when `--allow-loopback-otel` is set and scrubs `OTEL_*` variables otherwise.
- Bind the mock OTLP collector to `127.0.0.1` port `0` (ephemeral) so parallel runs do not clash on a fixed port.
- Always stop the mock OTLP server process in a `trap` inside the drive script so no listening socket survives cleanup.
- Keep `FACTORY_OTEL_CAPTURE=metadata` unless a specific criterion explicitly tests `full` capture with synthetic data.
