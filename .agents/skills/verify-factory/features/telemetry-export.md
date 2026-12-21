# Telemetry export

Telemetry export confirms that OpenTelemetry export is disabled by default and, when pointed at a local loopback mock OTLP/HTTP collector, exports spooled round records, board lifecycle events, synthetic session telemetry, and final trace spans (and runs or stops the standalone telemetry daemon) without contacting any remote host.

## Sub-features

- `telemetry-default-off` confirms `verify-factory.sh exec -- bin/factory telemetry status` prints `telemetry: disabled (OTEL_SDK_DISABLED is true)` even if `factory.env` has an endpoint line, and makes zero network calls.
- `telemetry-loopback-export` clears ambient `OTEL_SDK_DISABLED` under `--allow-loopback-otel` (while honoring `factory.env` or explicit `-- env OTEL_SDK_DISABLED=true ...`), generates spooled sample records (`telemetry sample`) plus optional synthetic sessions under isolated `HOME` and `CLAUDE_CONFIG_DIR`, and exports OTLP/HTTP JSON payloads (gzip-compressed by default, or plain JSON with `OTEL_EXPORTER_OTLP_COMPRESSION=none`) to a loopback collector on `127.0.0.1`.
- `telemetry-final` emits finalization spans (`factory.round` with `service.version` matching `telemetry.sdk.version` and `telemetry.sdk.language=go`) on `telemetry export --final` and updates `state/telemetry/last.json`.
- `telemetry-daemon` starts the standalone background exporter with `telemetry daemon` (`daemon: running (pid <pid>)` in `telemetry status`) and stops it cleanly with `telemetry stop`.
- `telemetry-guard` makes `doctor` refuse non-loopback endpoints from `factory.env`; `exec --allow-loopback-otel` refuses a non-loopback effective endpoint (the environment when set, even empty; otherwise `factory.env`). Default `exec` scrubs and disables export instead.

## How to get to it (user POV)

- Run `bin/factory telemetry status`.
- Run `bin/factory telemetry sample` to record live status gauges and attention logs in `state/telemetry/events.jsonl`.
- Run `bin/factory telemetry export` and `bin/factory telemetry export --final` with `OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:<port>` (and optional `OTEL_EXPORTER_OTLP_COMPRESSION=none`).
- Run `bin/factory telemetry daemon` and `bin/factory telemetry stop`.

## Driving it with verify-factory.sh

Preconditions:

- Scratch round is launched with `verify-factory.sh launch --worktree <worktree> --scratch <scratch>`.
- `verify-factory.sh doctor --scratch <scratch>` exits `0` with `doctor=OK`.
- For active export checks, a disposable loopback mock OTLP/HTTP server listens on `127.0.0.1:<ephemeral-port>`, decompresses `Content-Encoding: gzip` when present (or tests pass `OTEL_EXPORTER_OTLP_COMPRESSION=none`), and records incoming `/v1/traces`, `/v1/logs`, and `/v1/metrics` requests inside `<scratch>/mock-otlp/`.
- For synthetic session export checks, create an isolated `<scratch>/fake-home` with pi sessions under `<scratch>/fake-home/.pi/agent/sessions/<pi-encoded-round-path>/` (for example, `--tmp-vf-scratch-round--`) and Claude Code sessions under `<scratch>/fake-home/.claude/projects/<claude-encoded-round-path>/` (for example, `-tmp-vf-scratch-round`).

- **Confirm disabled default and loopback guard.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory telemetry status`. Exit code is `0`, stdout prints `telemetry: disabled (OTEL_SDK_DISABLED is true)`, and no network call is made. Run `OTEL_EXPORTER_OTLP_ENDPOINT="https://collector.example.invalid:4318" verify-factory.sh exec --scratch <scratch> --allow-loopback-otel -- bin/factory telemetry status` and confirm it exits non-zero refusing the non-loopback host. Also confirm `--allow-loopback-otel -- env OTEL_SDK_DISABLED=true bin/factory telemetry status` prints `telemetry: disabled (OTEL_SDK_DISABLED is true)`.
- **Generate exportable spool records.** With the mock collector running on `http://127.0.0.1:<port>`, run `HOME="<scratch>/fake-home" CLAUDE_CONFIG_DIR="<scratch>/fake-home/.claude" OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:<port>" FACTORY_OTEL_CAPTURE=metadata verify-factory.sh exec --scratch <scratch> --allow-loopback-otel -- bin/factory telemetry sample`. Exit code is `0`, stdout prints `telemetry: sample taken (<N> records)`, and `<scratch>/round/state/telemetry/events.jsonl` holds the sampled records (even when the caller shell exports `OTEL_SDK_DISABLED=true`).
- **Export to loopback mock collector (default gzip and uncompressed).** Run `HOME="<scratch>/fake-home" CLAUDE_CONFIG_DIR="<scratch>/fake-home/.claude" OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:<port>" FACTORY_OTEL_CAPTURE=metadata verify-factory.sh exec --scratch <scratch> --allow-loopback-otel -- bin/factory telemetry export`. Exit code is `0` and the mock collector records gzip-encoded OTLP HTTP requests (for example `/v1/metrics` and `/v1/traces`). Repeat a sample and export with `OTEL_EXPORTER_OTLP_COMPRESSION=none` to verify uncompressed plain JSON payloads.
- **Run final export and check status.** Run `HOME="<scratch>/fake-home" CLAUDE_CONFIG_DIR="<scratch>/fake-home/.claude" OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:<port>" FACTORY_OTEL_CAPTURE=metadata verify-factory.sh exec --scratch <scratch> --allow-loopback-otel -- bin/factory telemetry export --final` followed by `OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:<port>" verify-factory.sh exec --scratch <scratch> --allow-loopback-otel -- bin/factory telemetry status`. Exit code is `0`, `state/telemetry/last.json` records `ok: true`, `telemetry status` prints `telemetry: enabled` and `last export: ... ok`, and the mock collector receives the `factory.round` root span with `service.version` equal to `telemetry.sdk.version` and `telemetry.sdk.language=go`.
- **Verify standalone telemetry daemon.** While `serve` is not running, run `OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:<port>" verify-factory.sh exec --scratch <scratch> --allow-loopback-otel -- bin/factory telemetry daemon`, then `telemetry status` (`daemon: running (pid <pid>)`), then `bin/factory telemetry stop` and `telemetry status` (`daemon: not running`).
- **Stop mock collector and verify cleanup.** Stop the mock OTLP server process before calling `verify-factory.sh cleanup --scratch <scratch> --evidence <evidence>`. Save recorded mock OTLP summaries and `telemetry status` outputs into `<evidence>`.

## Gotchas

- OTLP/HTTP requests use `Content-Encoding: gzip` by default. Either decompress gzip inside your loopback mock collector or set `OTEL_EXPORTER_OTLP_COMPRESSION=none` for plain JSON.
- Running `bin/factory telemetry export` on a fresh round with no spooled records, no board events, and no synthetic sessions sends zero HTTP requests. Generate spool records with `bin/factory telemetry sample`, append board lifecycle events (for example `bin/factory signal`, which writes to `board/events.jsonl` and is exported by the lifecycle source), or seed synthetic sessions under an isolated `HOME` and `CLAUDE_CONFIG_DIR` first.
- `verify-factory.sh exec --allow-loopback-otel` unsets ambient `OTEL_SDK_DISABLED` from the caller shell so loopback proofs work even inside a live factory where `OTEL_SDK_DISABLED=true` is exported. To test explicit SDK disablement under `--allow-loopback-otel`, pass `-- env OTEL_SDK_DISABLED=true bin/factory ...` or set `OTEL_SDK_DISABLED=true` in `factory.env`.
- `bin/factory telemetry export` discovers sessions from `$HOME/.pi/agent/sessions/<pi-encoded-round-path>/` and `$CLAUDE_CONFIG_DIR/projects/<claude-encoded-round-path>/` rather than CLI flags. Always point `HOME` and `CLAUDE_CONFIG_DIR` inside `<scratch>` so real user sessions are never read.
- Never point `OTEL_EXPORTER_OTLP_ENDPOINT` at a real collector or non-loopback host in either the environment or `factory.env`. `doctor` rejects non-loopback `factory.env` endpoints. `exec --allow-loopback-otel` checks only the effective endpoint: a set environment value, including an empty one, masks `factory.env`. This does not bypass doctor's independent file check. Default `exec` forces `OTEL_EXPORTER_OTLP_ENDPOINT=""` with `OTEL_SDK_DISABLED=true` instead.
- Bind the mock OTLP collector to `127.0.0.1` port `0` (ephemeral) and stop it in a `trap` inside the drive script so no listening socket survives cleanup.
- Keep `FACTORY_OTEL_CAPTURE=metadata` unless a specific criterion explicitly tests `full` capture with synthetic data.
