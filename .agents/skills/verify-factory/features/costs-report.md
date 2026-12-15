# Costs report

Costs report prints a read-only Markdown summary of token usage and USD spend for the round by reading synthetic or local pi and Claude Code session files without modifying cursors or requiring telemetry export. With `--by`, it adds per-dimension breakdown tables, attribution coverage, and outside-the-table signed rounding notes.

## Sub-features

- `costs-offline` computes totals with live telemetry disabled and without network access.
- `costs-pi-claude` reads both pi session JSONL files (`--pi-sessions`) and Claude Code project JSONL files (`--claude-projects`) for a target folder (`--cwd`).
- `costs-since` filters responses from a local `YYYY-MM-DD HH:MM` cutoff forward (`--since`) and excludes whole-session Claude Code USD for sessions whose earliest response predates `--since`.
- `costs-breakdowns` prints 9-column `## By <dimension>` tables for `--by <item|phase|role|model|all[,...]>` (preserving first-seen deduplicated order and exiting `2` on invalid names), including unattributed buckets (`(round)`, `(none)`, `(unassigned)`, `(unknown)`), `(mixed)` Claude Code sessions, `Coverage:`, and conditional context `Note:` lines, while keeping `costs` without `--by` unchanged.
- `costs-rounding-notes` prints an outside-the-table signed rounding-difference line (`Rounding difference in ## By <dim> (displayed total minus sum of displayed known values): ...`) whenever visible known values in `Output`, `Cache written`, `Cache read`, `Input`, or `Known cost (est.)` do not sum to the displayed `Total` cell, and omits zero or unknown-only (`?`) differences.
- `costs-read-only` leaves telemetry cursors and session files unchanged.

## How to get to it (user POV)

- Run `bin/factory costs` inside a round folder.
- Run `bin/factory costs --by <item|phase|role|model|all[,...]>` inside a round folder.
- Run `bin/factory costs [--by <dimensions>] [--since "YYYY-MM-DD HH:MM"] --pi-sessions <dir> --claude-projects <dir> --cwd <round-dir>` against isolated synthetic fixtures.

## Driving it with verify-factory.sh

Preconditions:

- Scratch round is launched with `verify-factory.sh launch --worktree <worktree> --scratch <scratch>`.
- `verify-factory.sh doctor --scratch <scratch>` exits `0` with `doctor=OK`.
- Synthetic `board/events.jsonl` (starting with `seq: 1` `log.opened`, verified with `bin/factory log verify`) and `team.tsv` match the synthetic session fixtures.
- Synthetic pi sessions live under `<scratch>/fixtures/pi-sessions/<pi-encoded-round-path>/`, where `<pi-encoded-round-path>` trims leading and trailing `/` from the resolved `<scratch>/round` path, replaces `/` with `-`, and wraps the result in `--` (for example, `/tmp/vf-scratch/round` becomes `--tmp-vf-scratch-round--`). Include user turn prompts such as `Item X: ...` (or matching worktree paths) for item attribution. Place each rounding case (`0.014 + 0.014` for `+0.01`, `0.016 + 0.016` for `-0.01`, and `0.25 + 0.05` for an omitted zero difference) in its own `--pi-sessions` fixture directory so `+0.01` and `-0.01` do not cancel in one `Total`, and assign the two responses two distinct model names so `## By model` renders separate rows.
- Synthetic Claude Code sessions live under `<scratch>/fixtures/claude-projects/<claude-encoded-round-path>/`, where `<claude-encoded-round-path>` replaces every character outside `[A-Za-z0-9-]` with `-` (for example, `/tmp/vf-scratch/round` becomes `-tmp-vf-scratch-round`).
- Telemetry is disabled (do not pass `--allow-loopback-otel`).

- **Run default report on synthetic fixtures.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory costs --cwd <scratch>/round --pi-sessions <scratch>/fixtures/pi-sessions --claude-projects <scratch>/fixtures/claude-projects`. Exit code is `0`, stdout prints the 14-column per-`(agent, cli)` Markdown table with expected agent rows and total USD, and no `Coverage:` or `Rounding difference` line appears.
- **Verify `--by` breakdowns and signed rounding notes.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory costs --by model ...` on each separate rounding-case `--pi-sessions` directory (with two distinct model names per case) and `bin/factory costs --by all ...` against the full synthetic fixtures, plus `bin/factory costs --by bogus ...`. Valid calls exit `0`, invalid `--by bogus` exits `2`, two `0.014` responses on distinct models print `Rounding difference in ## By model (displayed total minus sum of displayed known values): column Known cost (est.) +0.01.`, two `0.016` responses on distinct models print `... column Known cost (est.) -0.01.`, `0.25 + 0.05` omits the rounding note, `?` and `+` unknown markers stay preserved, and an independent Python `Decimal` check reconciles every rendered table cell and rounding note.
- **Apply a time cutoff.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory costs --by all --since "2026-12-13 10:00" --cwd <scratch>/round --pi-sessions <scratch>/fixtures/pi-sessions --claude-projects <scratch>/fixtures/claude-projects`. Exit code is `0`, responses before the cutoff are excluded, and Claude Code sessions whose earliest response predates `--since` have their whole-session USD marked unknown (`?` or `+`) and counted under `started before --since` in `Coverage:`.
- **Confirm read-only behavior.** Compare directory state, checksums, and mtimes of `<scratch>/round/state/telemetry` and `<scratch>/fixtures` before and after running `costs`. `state/telemetry` stays absent (no cursor file is created or updated) and no fixture file changes.
- **Proof.** Run the assertions inside a custom drive script via `verify-factory.sh session --worktree <worktree> --evidence <evidence> --drive <script>`, saving stdout, stderr, exit codes, Python `Decimal` reconciliation output, and read-only checks to `<evidence>`.

## Gotchas

- Never point `--pi-sessions` or `--claude-projects` at `~/.pi/agent/sessions` or `~/.claude/projects` during verification; personal session history belongs to the operator and makes proofs non-reproducible.
- Encode `<scratch>/round` using the real resolved path (`pwd -P`) with the right rule for each CLI: pi uses `--<trimmed-path-with-/-as->--` (`--tmp-vf-scratch-round--`), and Claude Code replaces every non-`[A-Za-z0-9-]` character with `-` (`-tmp-vf-scratch-round`). For Claude Code paths whose encoded name exceeds 200 characters, discovery matches the first 200 characters. This matters especially on macOS where `/var` links to `/private/var`.
- `--since` parses local timestamps in the host timezone (`/etc/localtime`) and ignores `TZ`. Compute `--since` values in the machine timezone when building synthetic fixtures.
- Synthetic `board/events.jsonl` must start with `seq: 1` `log.opened` (verify with `bin/factory log verify`), and synthetic session files need user turn prompts such as `Item X: ...` or worktree paths for `--by item` attribution.
- For Claude Code sessions that started before `--since`, whole-session USD is intentionally reported as unknown (`?` or `+`, counted under `started before --since` in `Coverage:`) rather than approximated or converted to zero.
- Do not pass `--allow-loopback-otel` when proving offline `costs` behavior; keep telemetry scrubbed and off.
