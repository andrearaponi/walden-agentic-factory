# Tools report

Tools report prints a read-only Markdown summary of agent tool calls, command kinds, failures, summed versus merged wall-clock durations, and unresolved calls from synthetic or local pi and Claude Code session files with telemetry disabled.

## Sub-features

- `tools-offline` analyzes tool calls offline with live telemetry disabled and zero network calls.
- `tools-tables` prints `## By agent`, `## By command kind` (including repeated calls, failures, timeouts, summed duration, and merged interval-union wall-clock duration for overlapping calls), and `## By tool`.
- `tools-failures-unresolved` prints `## Failures` when at least one tool call failed (omitted when zero failures occurred) and appends `+ <N> tool call(s) without a result yet are not included in the counts or durations.` when unresolved calls exist.
- `tools-since-read-only` supports `--since "YYYY-MM-DD HH:MM"` and leaves `state/telemetry` and session fixtures unchanged.

## How to get to it (user POV)

- Run `bin/factory tools` inside a round folder.
- Run `bin/factory tools [--since "YYYY-MM-DD HH:MM"] --pi-sessions <dir> --claude-projects <dir> --cwd <round-dir>` against isolated synthetic fixtures.

## Driving it with verify-factory.sh

Preconditions:

- Scratch round is launched with `verify-factory.sh launch --worktree <worktree> --scratch <scratch>`.
- `verify-factory.sh doctor --scratch <scratch>` exits `0` with `doctor=OK`.
- Synthetic pi and Claude Code session fixtures live under `<scratch>/fixtures/{pi-sessions,claude-projects}` using each CLI's encoded `<scratch>/round` path, including repeated overlapping shell commands (for example `git` calls whose summed duration exceeds their merged wall-clock union duration), at least one failed or timed-out command (for example `command_timeout`), and one tool call without a matching result entry.
- Telemetry is disabled (do not pass `--allow-loopback-otel`).

- **Run tools report on synthetic fixtures.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory tools --cwd <scratch>/round --pi-sessions <scratch>/fixtures/pi-sessions --claude-projects <scratch>/fixtures/claude-projects`. Exit code is `0`, stdout prints `## By agent`, `## By command kind` (showing repeated count and summed duration larger than merged duration for overlapping calls), `## By tool`, `## Failures` (naming the failure kind such as `command_timeout`), and `+ <N> tool call(s) without a result yet are not included in the counts or durations.`.
- **Apply a time cutoff.** Run `verify-factory.sh exec --scratch <scratch> -- bin/factory tools --since "2026-12-13 10:00" --cwd <scratch>/round --pi-sessions <scratch>/fixtures/pi-sessions --claude-projects <scratch>/fixtures/claude-projects`. Exit code is `0` and earlier calls are excluded (if all remaining calls succeeded, `## Failures` is omitted).
- **Confirm read-only behavior.** Compare directory state, checksums, and mtimes of `<scratch>/round/state/telemetry` and `<scratch>/fixtures` before and after running `tools`. `state/telemetry` stays absent and no fixture file changes.
- **Proof.** Run the assertions inside a custom drive script via `verify-factory.sh session --worktree <worktree> --evidence <evidence> --drive <script>`, saving stdout, stderr, exit codes, and read-only checks to `<evidence>`.

## Gotchas

- Never point `--pi-sessions` or `--claude-projects` at `~/.pi/agent/sessions` or `~/.claude/projects`; always use synthetic fixtures inside `<scratch>`.
- Encode `<scratch>/round` using the real resolved path (`pwd -P`): pi uses `--<trimmed-path-with-/-as->--`, and Claude Code replaces non-`[A-Za-z0-9-]` characters with `-` (matching the first 200 characters for longer paths).
- `--since` parses local timestamps in the host timezone (`/etc/localtime`) and ignores `TZ`.
- `## Failures` is omitted when every matched tool call succeeded; seed an explicit error or timeout result when verifying the failure breakdown.
- Do not pass `--allow-loopback-otel` when proving offline `tools` behavior; keep telemetry scrubbed and off.
