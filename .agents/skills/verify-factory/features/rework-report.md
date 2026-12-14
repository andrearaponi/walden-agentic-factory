# Rework report

Rework report prints a read-only Markdown summary of first-pass work, review, and review fixes across categories and items from synthetic or local pi and Claude Code sessions, reconciling every item total with `costs --by item` and explaining horizontal and vertical display rounding differences outside the tables.

## Sub-features

- `rework-offline` computes category and item tables with live telemetry disabled and zero network calls.
- `rework-tables` prints `## By category` (4 fixed categories plus up to 3 optional categories when present) and `## By item` (10 columns), followed by `Coverage:`, conditional context notes, and the token-unit footer.
- `rework-reconcile-costs` matches every item total and unknown-session count with `bin/factory costs --by item`, treating review fixes as a subset rather than an addition to total spend.
- `rework-rounding-notes` prints outside-the-table signed rounding notes for `## By category` (columns) and `## By item` (rows horizontally across the seven categories, and columns vertically across items), omitting zero or unknown-only (`?`) differences.
- `rework-since-read-only` supports `--since "YYYY-MM-DD HH:MM"` and leaves `state/telemetry` and session fixtures untouched.

## How to get to it (user POV)

- Run `bin/factory rework` inside a round folder.
- Run `bin/factory rework [--since "YYYY-MM-DD HH:MM"] --pi-sessions <dir> --claude-projects <dir> --cwd <round-dir>` against isolated synthetic fixtures.
- Compare item totals against `bin/factory costs --by item [--since "YYYY-MM-DD HH:MM"] --pi-sessions <dir> --claude-projects <dir> --cwd <round-dir>`.

## Driving it with verify-factory.sh

Preconditions:

- Scratch round is launched with `verify-factory.sh launch --worktree <worktree> --scratch <scratch>`.
- `verify-factory.sh doctor --scratch <scratch>` exits `0` with `doctor=OK`.
- Synthetic `board/events.jsonl` (starting with `seq: 1` `log.opened`, verified with `bin/factory log verify`, and containing assignment, review, and fix events), `team.tsv`, and synthetic pi and Claude Code session fixtures live under `<scratch>/fixtures/{pi-sessions,claude-projects}` using each CLI's encoded `<scratch>/round` path.
- Telemetry is disabled (do not pass `--allow-loopback-otel`).

- **Run rework report and check two-way rounding notes.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory rework --cwd <scratch>/round --pi-sessions <scratch>/fixtures/pi-sessions --claude-projects <scratch>/fixtures/claude-projects`. Exit code is `0`, stdout prints `## By category` and `## By item`, and any visible known-value rounding discrepancy prints `Rounding difference in ## By category (displayed total minus sum of displayed known values): ...` and `Rounding difference in ## By item (displayed total minus sum of displayed known values): ...` outside the tables (omitted when zero).
- **Reconcile against `costs --by item` and a Decimal oracle.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory costs --by item --cwd <scratch>/round --pi-sessions <scratch>/fixtures/pi-sessions --claude-projects <scratch>/fixtures/claude-projects`. Confirm every item total and unknown-session marker (`?` or `+`) in `rework` equals `costs --by item`, and verify every rendered row, column, and rounding note with an independent Python `Decimal` check.
- **Verify `--since` and read-only behavior.** Run `bin/factory rework --since "2026-12-13 10:00" ...` and compare `state/telemetry` and `<scratch>/fixtures` checksums and mtimes before and after. `state/telemetry` stays absent and no fixture file changes.
- **Proof.** Run the checks via `verify-factory.sh session --worktree <worktree> --evidence <evidence> --drive <script>`, saving `rework.txt`, `costs-by-item.txt`, Python `Decimal` reconciliation output, and read-only checks to `<evidence>`.

## Gotchas

- Never point `--pi-sessions` or `--claude-projects` at `~/.pi/agent/sessions` or `~/.claude/projects`; always use synthetic fixtures inside `<scratch>`.
- `--since` parses local timestamps in the host timezone (`/etc/localtime`) and ignores `TZ`.
- Synthetic `board/events.jsonl` must begin with `seq: 1` `log.opened` and use consistent item assignment, review, and fixes step boundaries so `rework` classifies first-pass, review, and review-fix spend accurately.
- Encode `<scratch>/round` using the real resolved path (`pwd -P`): pi uses `--<trimmed-path-with-/-as->--`, and Claude Code replaces non-`[A-Za-z0-9-]` characters with `-` (matching the first 200 characters for longer paths).
- Do not pass `--allow-loopback-otel` when proving offline `rework` behavior; keep telemetry scrubbed and off.
