# Costs report

Costs report prints a read-only Markdown summary of token usage and USD spend for the round by reading synthetic or local pi and Claude Code session files without modifying cursors or requiring telemetry export.

## Sub-features

- `costs-offline` computes totals with live telemetry disabled and without network access.
- `costs-pi-claude` reads both pi session JSONL files (`--pi-sessions`) and Claude Code project JSONL files (`--claude-projects`) for a target folder (`--cwd`).
- `costs-since` filters responses from a local `YYYY-MM-DD HH:MM` cutoff forward (`--since`).
- `costs-read-only` leaves telemetry cursors and session files unchanged.

## How to get to it (user POV)

- Run `bin/factory costs` inside a round folder.
- Run `bin/factory costs --pi-sessions <dir> --claude-projects <dir> --cwd <round-dir>` against isolated synthetic fixtures.
- Run `bin/factory costs --since "YYYY-MM-DD HH:MM" --pi-sessions <dir> --claude-projects <dir> --cwd <round-dir>`.

## Driving it with verify-factory.sh

Preconditions:

- Scratch round is launched with `verify-factory.sh launch --worktree <worktree> --scratch <scratch>`.
- `verify-factory.sh doctor --scratch <scratch>` exits `0` with `doctor=OK`.
- Synthetic pi sessions live under `<scratch>/fixtures/pi-sessions/<pi-encoded-round-path>/`, where `<pi-encoded-round-path>` trims leading and trailing `/` from the resolved `<scratch>/round` path, replaces `/` with `-`, and wraps the result in `--` (for example, `/tmp/vf-scratch/round` becomes `--tmp-vf-scratch-round--`).
- Synthetic Claude Code sessions live under `<scratch>/fixtures/claude-projects/<claude-encoded-round-path>/`, where `<claude-encoded-round-path>` replaces every character outside `[A-Za-z0-9-]` with `-` (for example, `/tmp/vf-scratch/round` becomes `-tmp-vf-scratch-round`).
- Telemetry is disabled (`OTEL_EXPORTER_OTLP_ENDPOINT` unset).

- **Run default report on synthetic fixtures.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory costs --cwd <scratch>/round --pi-sessions <scratch>/fixtures/pi-sessions --claude-projects <scratch>/fixtures/claude-projects`. Exit code is `0` and stdout prints the Markdown table with expected agent rows and total USD matching the synthetic fixtures.
- **Apply a time cutoff.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory costs --since "2026-12-13 10:00" --cwd <scratch>/round --pi-sessions <scratch>/fixtures/pi-sessions --claude-projects <scratch>/fixtures/claude-projects`. Exit code is `0` and responses before the cutoff are excluded from the totals.
- **Confirm read-only behavior.** Compare checksums or directory listings of `<scratch>/round/state/telemetry` and `<scratch>/fixtures` before and after running `costs`. No telemetry cursor file is created or updated, and no fixture file changes.
- **Proof.** Run the assertions inside a custom drive script via `verify-factory.sh session --worktree <worktree> --evidence <evidence> --drive <script>`, saving stdout, stderr, exit codes, and cursor checks to `<evidence>`.

## Gotchas

- Never point `--pi-sessions` or `--claude-projects` at `~/.pi/agent/sessions` or `~/.claude/projects` during verification; personal session history belongs to the operator and makes proofs non-reproducible.
- Encode `<scratch>/round` using the real resolved path (`pwd -P`) with the right rule for each CLI: pi uses `--<trimmed-path-with-/-as->--` (`--tmp-vf-scratch-round--`), and Claude Code replaces every non-`[A-Za-z0-9-]` character with `-` (`-tmp-vf-scratch-round`). This matters especially on macOS where `/var` links to `/private/var`.
- Do not pass `--allow-loopback-otel` when proving offline `costs` behavior; keep telemetry scrubbed and off.
