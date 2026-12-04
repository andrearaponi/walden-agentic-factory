# Constitution — walden-agentic-factory

## Hard invariants

1. **Zero external dependencies.** Runtime scripts in `scripts/` and `install.sh` use only POSIX/Bash 3.2+ (`macOS /bin/bash 3.2.57`) and Python 3.9+ standard library. Never add external Python, Node, or system packages, and never use GNU-only CLI flags (`sed -i`, `grep -P`, `readlink -f`, `date -d`, `stat -c`).
2. **100% vendor-neutral OpenTelemetry.** All observability instrumentation uses standard OpenTelemetry signals and environment variables (`OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_EXPORTER_OTLP_HEADERS`, `OTEL_SERVICE_NAME`, `OTEL_RESOURCE_ATTRIBUTES`, plus opt-in `FACTORY_OTEL_CAPTURE=metadata|full`). Never lock the skill to a specific backend vendor.
3. **Zero runtime impact when disabled and never break factory commands.** When `OTEL_EXPORTER_OTLP_ENDPOINT` is unset or empty, telemetry is a complete no-op. When the endpoint is unreachable or slow, factory scripts never block on HTTP and never change their exit status.
4. **Public repository hygiene.** Never commit private product names, LAN IPs, host names, user home paths, secrets, or `__pycache__`/`.pyc` inside `scripts/`.
5. **Safe capture defaults.** `FACTORY_OTEL_CAPTURE` defaults to `metadata`. Even in `full` capture mode, redact obvious secret patterns (`Bearer`, `ghp_`, `github_pat_`, `sk-`, `PRIVATE KEY`, token/password headers) and truncate individual attributes/bodies at 64 KB with `truncated=true`.
6. **Portability and lint gates.** Every change must pass `tests/lint.sh` (including role line limits, SKILL.md rules table, relative links, and shellcheck), `tests/run.sh` under default PATH, and `PATH=/usr/bin:/bin:/usr/sbin:/sbin tests/run.sh` (stock macOS bash 3.2 / Python 3.9).
7. **Readable plain English.** Follow `assets/factory/skills/technical-writing/SKILL.md` and `assets/factory/skills/unslop/SKILL.md` in docs, specs, and PR descriptions.
