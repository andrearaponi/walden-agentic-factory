---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-13T14:36:00Z
last_modified: 2026-12-13T14:36:00Z
approved_fingerprint: sha256:bcd76f0fdd7beb162832cc0b462f91d55c8622d8acc3597d77d4a1be70ce8f9d
---

# Requirements Document

<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-13 -->

## Introduction

In round `wf-r9`, a manual line count over session logs reported 111 Bash calls for the tester when the tester actually made 68 Bash tool calls: Claude Code splits one assistant response across multiple JSONL lines and pairs each `tool_use` with a `tool_result` line. Operators also need to see how many tool calls succeeded, failed, or timed out, how often calls of the same command kind repeated, and how much time went to `wait`, `lock`, `test`, and other commands, without mistaking concurrent summed call durations for elapsed round time and without inventing a price per tool.

This feature adds `bin/factory tools`, a strictly read-only, offline CLI command of `bin/factory` that reads pi and Claude Code session files using the same session discovery (`DiscoverFolders`, `DiscoverFiles`), command classification (`factory.cmd.kind`, `agent-session-tracing` R17), and failure classification (`error.type`, `agent-session-tracing` R14) metadata as `agent.tool_call`, and prints a factual Markdown report. It registers itself in its own command file through `command-registration` and keeps its implementation files disjoint from `factory-metrics-and-lifecycle` and `factory-costs`.

In this document:

- *the factory folder* is the folder given to `--factory`, or the parent of the directory that holds the `factory` binary when `--factory` is omitted;
- *the target folder* is the folder given to `--cwd`, or the factory folder when `--cwd` is omitted;
- *the searched session folders* are the pi session folders (`--pi-sessions` else `<HOME>/.pi/agent/sessions`) and Claude Code session folders (`--claude-projects` else `<CLAUDE_CONFIG_DIR>/projects` or `<HOME>/.claude/projects`) derived for the absolute path of the target folder and, when different, its resolved real path, deduplicated in order, with Claude Code names longer than 200 characters matched by their first 200 characters without glob interpretation;
- *a session file* is a top-level `*.jsonl` file directly inside one of the searched session folders (excluding Claude Code `subagents/` folders and `isSidechain: true` lines, matching `agent.tool_call` in `agent-session-tracing`);
- *the local machine time zone* is the machine's local time zone, independent of a caller's `TZ` environment variable, as defined in `board-views`, `factory-metrics`, and `factory-costs`; tests inject a fixed zone;
- *a response* is an assistant `message` line in a pi session file, or one or more non-sidechain `assistant` lines in a Claude Code session file whose `message.model` does not start with `<`, grouped within each file by non-null `message.id` (lines without `message.id` count individually);
- *a counted response* is a response whose timestamp is valid and at or after the `--since` instant when `--since` is given, or any response when `--since` is omitted;
- *a tool call* is a `toolCall` content part with a non-empty `id` in a pi counted response, or a distinct `tool_use` content part with a non-empty `id` (deduplicated by `id` within the session) across all lines of a Claude Code counted response; *its result* is the pi `toolResult` message matching `toolCallId` or the Claude Code `tool_result` part matching `tool_use_id`;
- *a completed tool call* is a tool call whose matching result appears in the same session file; *an unresolved tool call* is a tool call with no matching result in its session file;
- *a shell tool call* is a completed tool call whose tool name is `bash` in pi or `Bash` in Claude Code; *its command kind* is the `factory.cmd.kind` value assigned by `agent-session-tracing` R17 (`wait`, `lock`, `poll`, `proofs`, `test`, `walden`, `herdr`, `git`, or `other`);
- *the classification key* of a completed tool call is its command kind for a shell tool call, and its tool name (`gen_ai.tool.name`) for a non-shell tool call;
- *a repeated call* is a completed tool call whose classification key equals that of the immediately preceding completed tool call in the same session file (in result completion order);
- *a failed tool call* is a completed tool call whose result marks an error (`isError` in pi, `is_error` in Claude Code); *its error type* is the metadata-only `error.type` assigned by `agent-session-tracing` R14 (`command_timeout`, `lock_busy`, `command_exit_nonzero`, `edit_mismatch`, `permission_denied`, `aborted`, `invalid_input`, or `unknown`); *a timed-out tool call* is a failed tool call whose error type is `command_timeout`;
- *summed duration* is the sum of individual call durations (each clamped to at least 0) across a group of completed tool calls; *merged duration* is the total length of the union of their `[start, end]` intervals, never exceeding summed duration;
- *a refusal* exits with status `1`, an error message on standard error, and empty standard output; *a wrong call* exits with status `2`, an error and usage on standard error, and empty standard output.

<!-- assumed: the CLI command name is `factory tools`, matching sibling read-only reporting commands (`factory costs`, `factory metrics`, `factory status`) and taking the same discovery and time-window flags (`--since`, `--cwd`, `--pi-sessions`, `--claude-projects`, `--factory`). -->
<!-- assumed: `factory tools` is admitted for `anyone` (listed in `factory --help` and `factory help <role>` for all six roles) and checks no actor or Herdr pane, matching `factory costs` and `factory metrics`. -->
<!-- assumed: repeated calls by kind are defined as consecutive completed tool calls sharing the same classification key within one session file (ordered by result completion), providing a neutral factual count without inferring waste or reading raw tool arguments. -->
<!-- assumed: only completed tool calls (those with a matching result, matching `agent.tool_call` spans in `agent-session-tracing` R3 AC7) enter counts, failures, and durations, while any unresolved tool calls are reported in a footer note so pending work stays visible without distorting success/failure totals. -->
<!-- assumed: durations are formatted in seconds to one decimal place (`%.1fs`) across all tables so values are concise, deterministic, and easy to compare across rows. -->

## Requirements

### R1 Session discovery, offline operation, and read-only access

**User Story:** As an operator or assistant, I want `factory tools` to discover all pi and Claude Code sessions for a factory folder offline without changing anything on disk, so that tool reports are safe to run during and after a round.

#### Acceptance Criteria

1. `R1.AC1` WHEN `factory tools` runs without `--cwd`, `--pi-sessions`, or `--claude-projects`, the system SHALL discover top-level `*.jsonl` session files in the pi session folder under `~/.pi/agent/sessions/` and the Claude Code session folder under `$CLAUDE_CONFIG_DIR/projects/` (or `~/.claude/projects/` when `CLAUDE_CONFIG_DIR` is unset or empty) encoded for the factory folder, ignoring other paths, Claude Code `subagents/` folders, and `isSidechain: true` lines.
   - Acceptance check: with pi and Claude Code session files in the factory's encoded folders alongside a session for another path, a `subagents/` file, and an `isSidechain: true` line, `factory tools` counts only the factory's main session calls, and in a second run with `CLAUDE_CONFIG_DIR` set reads Claude Code sessions from `$CLAUDE_CONFIG_DIR/projects/`.
2. `R1.AC2` WHEN the target folder is reached through a symbolic link, `factory tools` SHALL search the session folders encoded for both the given path and its resolved real path, and count each underlying session file once.
   - Acceptance check: with one session file under the link-path folder and another under the real-path folder, both are included; when two searched paths resolve to the same session file, its responses and tool calls appear once.
3. `R1.AC3` WHEN the encoded Claude Code folder name of the target folder is longer than 200 characters, `factory tools` SHALL match every entry in the Claude Code projects folder whose name starts with the first 200 characters of the encoded name without treating characters such as `[` or `]` as glob patterns.
   - Acceptance check: for a target path whose encoded name exceeds 200 characters and contains `[` and `]`, a session file inside a subfolder starting with the first 200 encoded characters plus a suffix is found and reported.
4. `R1.AC4` WHEN `--cwd <dir>`, `--pi-sessions <dir>`, or `--claude-projects <dir>` is given, `factory tools` SHALL replace the default target folder, pi sessions base folder, or Claude Code projects base folder with `<dir>`, expanding a leading `~` or `~/` with `HOME`.
   - Acceptance check: passing `--cwd` overrides `--factory` and the binary's parent directory (even for a folder without `team.tsv` or `board/events.jsonl`), and passing `--pi-sessions` and `--claude-projects` (including `~/...` paths) reads only from those directories.
5. `R1.AC5` IF no session with a counted response exists in the searched session folders, THEN `factory tools` SHALL refuse the call with exit status 1, empty standard output, and standard error stating that no session with a response was found (adding `since then` when `--since` is given) and listing each searched session folder.
   - Acceptance check: with empty session folders, with session files holding zero assistant responses, and with `--since` after every response, `factory tools` exits 1 with empty stdout and stderr listing the searched pi and Claude Code folders (and `since then` when `--since` is active).
6. `R1.AC6` IF a session folder or session file cannot be read, or a session file contains corrupt or non-object JSONL lines, THEN `factory tools` SHALL skip the unreadable entry or malformed lines and report the remaining readable sessions.
   - Acceptance check: with a directory named `bad.jsonl` (and, when not running as root, an unreadable `000` file) beside a valid session file containing a corrupt JSON line and a JSON array line, `factory tools` exits 0 and reports the valid session's responses and tool calls.
7. `R1.AC7` WHEN `factory tools` runs (whether telemetry is disabled or `OTEL_EXPORTER_OTLP_ENDPOINT` is set), the system SHALL leave the factory folder, `state/telemetry/` (including `cursors.json`), and every session folder untouched, making no network request and zero Herdr calls.
   - Acceptance check: bytes and modification times across the factory folder, a pre-existing `state/telemetry/cursors.json`, and all session files are identical before and after `factory tools`; when `state/telemetry/` is absent it stays absent; a listening mock collector receives zero requests and an injected fake Herdr receives zero calls.

### R2 Reading tool call metadata from pi and Claude Code sessions

**User Story:** As an operator, I want `factory tools` to count responses, tool calls, command kinds, failures, timeouts, and durations using the exact metadata rules of `agent.tool_call`, so that multiline Claude responses and tool results are never miscounted.

#### Acceptance Criteria

1. `R2.AC1` WHEN `factory tools` reads a pi session file, the system SHALL count each counted assistant `message` line as one response and each completed `toolCall` (with non-empty `id` matched to its `toolResult` by `toolCallId`) as one tool call, deriving its duration from `toolResult` `durationMs` (or non-negative `end - start` fallback) and its interval as `[end - duration, end]`.
   - Acceptance check: a pi session with two assistant responses, three completed `toolCall` parts (each with `toolResult` `timestamp` and `durationMs`), and one `toolCall` with empty `id` reports 2 responses, 3 completed calls, and exact summed and merged durations.
2. `R2.AC2` WHEN `factory tools` reads a Claude Code session file, the system SHALL count each counted `assistant` response once per distinct non-null `message.id` (skipping `<synthetic>` models and `isSidechain: true` lines) and each distinct `tool_use` `id` matched to its `tool_result` by `tool_use_id` as one tool call, deriving its interval from the `tool_use` line timestamp to the `tool_result` line timestamp clamped to at least 0.
   - Acceptance check: a single multiline Claude Code response sharing one `message.id` across three lines with three distinct `tool_use` parts (plus a duplicate `tool_use` with an already-seen `id` and three `tool_result` parts) reports 1 response and 3 calls, not 4 or 6.
3. `R2.AC3` WHEN a completed tool call's result marks an error (`isError` in pi, `is_error` in Claude Code), `factory tools` SHALL count it as failed, classify its `error.type` by the `agent-session-tracing` R14 rules without keeping raw result text, and count it as a timeout when its `error.type` is `command_timeout`.
   - Acceptance check: a fixture exercising a successful call, a non-zero exit (`command_exit_nonzero`), a held lock exit 75 (`lock_busy`), an edit mismatch (`edit_mismatch`), and a command timeout (`command_timeout`) reports 5 calls, 1 succeeded, 4 failed, 1 timeout, and exact failure counts per `error.type`.
4. `R2.AC4` WHEN a completed tool call is a shell tool call (`bash` in pi, `Bash` in Claude Code), `factory tools` SHALL classify its command using the `factory.cmd.kind` rules of `agent-session-tracing` R17 (`wait`, `lock`, `poll`, `proofs`, `test`, `walden`, `herdr`, `git`, `other`, with precedence and `other` for unparseable or non-string commands), assigning no command kind to non-shell tools.
   - Acceptance check: shell calls running `bin/factory wait`, `bin/factory lock suite -- tests/run.sh`, `sleep 5`, `go test ./...`, `walden status`, `herdr agent list`, `git status`, `ls -la`, and an unclosed quote `echo "x` classify into `wait`, `lock`, `poll`, `test`, `walden`, `herdr`, `git`, `other`, and `other`, while `read` and `Edit` calls appear under `## By tool` and not under `## By command kind`.
5. `R2.AC5` WHEN a tool call in a counted response has no matching result in its session file, `factory tools` SHALL exclude it from completed call counts, failure counts, and durations and increment the unresolved tool-call count.
   - Acceptance check: a session with one completed `bash` call and one `bash` call whose result is absent reports 1 completed call and 1 unresolved call in the footer note.
6. `R2.AC6` The system SHALL attribute each included session to its latest non-empty recorded agent name (`session_info.name` in pi, `agentName` in Claude Code), or else to up to the first 19 characters of its file basename for pi or up to 8 characters for Claude Code.
   - Acceptance check: a pi session renamed by a second `session_info` line uses the second name; unnamed pi and Claude Code sessions are labeled with their 19-character and 8-character basename prefixes.
7. `R2.AC7` WHEN `--since "YYYY-MM-DD HH:MM"` is given, `factory tools` SHALL interpret that time in the local machine time zone independent of caller `TZ` and include only responses (and their tool calls) whose valid timestamps are at or after that instant.
   - Acceptance check: responses and their tool calls at or after `--since` are included while earlier responses and responses without valid timestamps are excluded; running in child processes with `TZ=UTC` and `TZ=Asia/Tokyo` produces byte-identical output, while injecting `Europe/Rome` versus `UTC` shifts the cutoff accordingly.
8. `R2.AC8` IF `--since` is given a value that does not match `YYYY-MM-DD HH:MM` or is not a valid calendar date and time, THEN `factory tools` SHALL exit with status 2, empty standard output, and standard error naming `--since`, `YYYY-MM-DD HH:MM`, and `usage: factory tools`.
   - Acceptance check: `--since yesterday`, `--since 2026-12-13`, `--since "2026-02-30 10:00"`, and `--since ""` each exit 2 with empty stdout and stderr naming `--since`, `YYYY-MM-DD HH:MM`, and `usage: factory tools`.

### R3 Repetition counting, overlapping durations, and factual neutrality

**User Story:** As an operator reviewing tool activity, I want consecutive repeats, overlapping durations, and factual neutrality reported cleanly without raw tool content or invented prices, so that I never mistake simultaneous waits for elapsed round time or repetition for waste.

#### Acceptance Criteria

1. `R3.AC1` WHEN two or more consecutive completed tool calls within the same session share the same classification key (command kind for shell calls, tool name for non-shell calls), `factory tools` SHALL count each consecutive call after the first as a repeated call, resetting whenever the classification key changes or a new session starts.
   - Acceptance check: in session 1 with completed call sequence `test`, `test`, `test`, `read`, `test`, `wait`, `wait` and session 2 starting with `wait`, `test` reports 4 calls and 2 repeated, `read` reports 1 call and 0 repeated, and `wait` reports 3 calls and 1 repeated.
2. `R3.AC2` WHEN computing durations for any row or total, `factory tools` SHALL compute `Summed duration` as the sum of individual call durations and `Merged duration` as the total length of the union of their `[start, end]` intervals.
   - Acceptance check: two overlapping calls at `[10:00:00, 10:00:10]` (10.0s) and `[10:00:05, 10:00:15]` (10.0s) report `Summed duration` = `20.0s` and `Merged duration` = `15.0s`; two concurrent agents each running `wait` on `[10:00:00, 10:05:00]` report Total `Summed duration` = `600.0s` and Total `Merged duration` = `300.0s`; two sequential non-overlapping calls of 10.0s and 5.0s report both equal to `15.0s`.
3. `R3.AC3` The system SHALL never label or describe `Summed duration` as elapsed round time, stating in the report footer that summed duration adds individual call durations across concurrent calls and agents rather than measuring elapsed round time.
   - Acceptance check: the report output contains no header or label describing summed duration as elapsed round time, and its footer explicitly states that summed duration adds individual call durations across concurrent calls and agents and is not elapsed round time.
4. `R3.AC4` The system SHALL include no estimated cost, currency amount, or price per tool, and no waste or inefficiency judgment on repeated calls, anywhere in the output.
   - Acceptance check: even when pi session files carry `usage.cost.total` and Claude Code session files carry `cost-state`, the output of `factory tools` contains no `$`, `USD`, or per-tool cost column, and describes repeated counts neutrally without labeling them waste or redundant.
5. `R3.AC5` The system SHALL include no raw tool content (no command text, file path, tool arguments, tool result output, prompt text, or error detail text) anywhere in the output.
   - Acceptance check: with distinct unique marker strings embedded in prompt text, shell commands, tool arguments, file paths, and failed/succeeded tool results (including secrets like `Bearer` or `ghp_`), none of the marker strings appears anywhere in stdout or stderr of `factory tools`.

### R4 Markdown report layout and reconciliation

**User Story:** As an operator reading a retrospective, I want `factory tools` to print consistent, self-reconciling Markdown tables by agent, by command kind, by tool, and by failure type, so that every number can be checked at a glance.

#### Acceptance Criteria

1. `R4.AC1` The system SHALL print a `## By agent` Markdown table with header `| Agent | CLI | Sessions | Responses | Calls | Succeeded | Failed | Timeouts | Repeated | Summed duration | Merged duration |`, one row per `(agent, cli)` sorted by descending `Calls` then ascending `Agent` then ascending `CLI`, and a `Total` row with empty `CLI`, such that `Calls` equals `Succeeded + Failed`, `Timeouts` is at most `Failed`, and standard error is empty on success.
   - Acceptance check: on a mixed pi and Claude Code fixture (including a session with responses and zero tool calls), rows follow the exact sort order, every row satisfies `Calls == Succeeded + Failed` and `Timeouts <= Failed`, and stderr is empty.
2. `R4.AC2` The system SHALL print a `## By command kind` Markdown table with header `| Kind | Calls | Succeeded | Failed | Timeouts | Repeated | Summed duration | Merged duration |`, one row per observed `factory.cmd.kind` value (`wait`, `lock`, `poll`, `proofs`, `test`, `walden`, `herdr`, `git`, `other`) sorted by descending `Calls` then ascending `Kind`, and a `Total` row reconciling all shell tool calls.
   - Acceptance check: on a fixture with `wait`, `lock`, `test`, and `other` shell calls plus non-shell `read` calls, `## By command kind` lists only the observed command kinds in sort order, omits non-shell tools, and its `Total` row equals the sum of all shell tool calls; when zero shell tool calls exist, `## By command kind` prints its header and a zero `Total` row.
3. `R4.AC3` The system SHALL print a `## By tool` Markdown table with header `| Tool | Calls | Succeeded | Failed | Timeouts | Repeated | Summed duration | Merged duration |`, one row per observed tool name sorted by descending `Calls` then ascending `Tool`, and a `Total` row whose `Calls`, `Succeeded`, `Failed`, `Timeouts`, `Repeated`, `Summed duration`, and `Merged duration` equal the `Total` row of `## By agent`.
   - Acceptance check: across shell and non-shell tools, `## By tool`'s `Total` row reconciles identically with `## By agent`'s `Total` row for every count and duration column.
4. `R4.AC4` WHEN at least one completed tool call failed, `factory tools` SHALL print a `## Failures` Markdown table with header `| Error type | Calls |`, one row per observed `error.type` sorted by descending `Calls` then ascending `Error type`, and a `Total` row equal to total `Failed`, omitting `## Failures` when zero calls failed.
   - Acceptance check: on a fixture with 2 `command_exit_nonzero`, 1 `command_timeout`, and 1 `lock_busy`, `## Failures` lists those three rows in sort order with `Total` = 4; on an all-success fixture, `## Failures` does not appear.
5. `R4.AC5` WHEN at least one tool call in counted responses has no matching result, `factory tools` SHALL print a footer note naming the count of unresolved tool calls excluded from counts and durations, omitting that note when zero unresolved calls exist.
   - Acceptance check: a fixture with 2 unresolved tool calls prints `+ 2 tool call(s) without a result yet are not included in the counts or durations.` before the duration note; a fixture with zero unresolved calls prints no line starting with `+ `.
6. `R4.AC6` The system SHALL format every duration cell in seconds to one decimal place (`%.1fs`).
   - Acceptance check: durations of 0 ms, 650 ms, 12500 ms, and 300000 ms format as `0.0s`, `0.7s`, `12.5s`, and `300.0s`.

### R5 Command-line interface, registration, and permissions

**User Story:** As a user or agent running `bin/factory`, I want `factory tools` to follow the binary's option, help, exit-code, and role conventions, so that it works predictably alongside `factory costs` and `factory metrics`.

#### Acceptance Criteria

1. `R5.AC1` WHEN `factory tools --factory <folder>` runs without `--cwd`, the system SHALL use `<folder>` as the target folder instead of the parent of the binary's directory.
   - Acceptance check: running `factory tools --factory <other>` from another working directory and binary path looks up sessions encoded for `<other>`.
2. `R5.AC2` WHEN `factory tools --help` or `factory tools -h` runs, the system SHALL print its usage and options starting with `usage: factory tools` (including `--since`, `--cwd`, `--pi-sessions`, `--claude-projects`, and `--factory`) on standard output, write nothing to standard error, and exit 0 without reading any session folder.
   - Acceptance check: both `--help` and `-h` exit 0 with empty stderr, stdout starting with `usage: factory tools` and listing all five options, and succeed when no session folders exist.
3. `R5.AC3` IF `factory tools` is called with an unknown option, an option missing its value, an empty value for `--cwd`, `--pi-sessions`, or `--claude-projects`, or any positional argument, THEN `factory tools` SHALL exit with status 2, empty standard output, and standard error naming the problem and `usage: factory tools`.
   - Acceptance check: `factory tools --json`, `factory tools --since`, `factory tools --cwd ""`, and `factory tools extra` each exit 2 with empty stdout and stderr naming the problem and `usage: factory tools`.
4. `R5.AC4` The system SHALL register `tools` in its own file without editing other commands' registration files, list `tools` in `factory --help` and in `factory help <role>` for every role (`orchestrator`, `spec`, `implementer`, `reviewer`, `tester`, `assistant`) with a valid example, and keep all 0.6.0 command help outputs unchanged.
   - Acceptance check: `factory --help` and `factory help <role>` for all six roles list `tools` with an example accepted by `--help`, and every 0.6.0 help contract test passes.
5. `R5.AC5` The system SHALL allow any caller to run `factory tools` regardless of pane or role, including callers in an agent pane, in a foreign pane, or with `HERDR_PANE_ID` unset.
   - Acceptance check: calling `factory tools` from a registered agent pane, from an unknown pane, and with `HERDR_PANE_ID` unset each exit 0 and print the identical report with zero calls to Herdr.

## Non-Functional Requirements

- `NFR1` Standard library only and portability: the Go implementation uses only the Go standard library (`go.mod` stays without `require` directives), uses no GNU-only CLI flags, and passes `gofmt -l .`, `go vet ./...`, and `go test ./...` on Linux and macOS. Tests control time zones directly and never sleep for whole seconds; any deadline constant in `*_test.go` carries the `// clock-bound` marker. Bridged by every criterion and `R2.AC7`.
- `NFR2` Strictly read-only and offline: `factory tools` works offline with live telemetry disabled, never writes, locks, creates, or removes files in the factory folder, `state/telemetry/`, or any session folder, never reads or advances `state/telemetry/cursors.json`, makes no network requests, and invokes no external process. Bridged by `R1.AC7`, `R5.AC2`, and `R5.AC5`.
- `NFR3` Privacy and factual neutrality: no raw tool content (commands, paths, arguments, outputs, prompts, or error details), no per-tool cost estimate, and no waste inference appears in the output. Bridged by `R3.AC3`, `R3.AC4`, and `R3.AC5`.
- `NFR4` Resilient and deterministic reporting: unreadable session folders or files and malformed JSONL lines never panic or block reporting of readable sessions, and all tables and totals sort and reconcile deterministically. Bridged by `R1.AC5`, `R1.AC6`, `R4.AC1` to `R4.AC6`.

## Constraints And Dependencies

- `C1` Reuses already-exported functions of `internal/telemetry/sessions` (`DiscoverFolders`, `DiscoverFiles`, `CommandTokens`, `CommandKind`, `ToolFailure`, `ParseISOSeconds`, `ParseMSSeconds`, `RatToNanos`) and per-file command registration (`command-registration`), keeping all new files (`internal/tools/*` and `internal/cli/tools*.go`) completely disjoint from `factory-metrics-and-lifecycle` (item A) and `factory-costs` (item C).
- `C2` Go standard library only (`go.mod` stays without `require` directives). No compiled binary is committed.
- `C3` No environment variable is added. Session folders are resolved from `HOME` and `CLAUDE_CONFIG_DIR`, shared with `agent-session-tracing` and `factory-costs`.
- `C4` Test session files are synthetic fixtures written by the Go tests under scratch directories. No real agent session, private path, secret, host name, LAN address, or observability vendor name appears in any tracked file.
- `C5` `gofmt -l .` prints nothing, `go vet ./...`, the Go tests of this feature, and `tests/lint.sh` pass; the full `tests/run.sh` suite runs at integration on the merged tree, not in a task of this feature.
- `C6` CLI end-to-end proofs depend on the repository verify skill (`.agents/skills/verify-factory/SKILL.md`), so design verification details and proofs wait until that branch is merged into this worktree.
- `C7` Does not modify `CHANGELOG.md` (gathered at delivery) or weaken any existing parity or help contract test.

## Out Of Scope

- Agent CLIs other than pi and Claude Code.
- Claude Code sub-agent files (`subagents/` folders) and `isSidechain: true` lines (`agent.tool_call` in `agent-session-tracing` covers main session files only).
- Cost per tool, token-to-dollar allocation per tool, or pricing tables.
- Scoring, judging, or labeling repeated tool calls as waste, redundant, or inefficient.
- Raw tool content in output (command strings, file paths, arguments, stdout/stderr, prompts, or full error lines), even when `FACTORY_OTEL_CAPTURE=full` is set.
- Breakdowns by item, phase, role, or model (`factory-costs`) or review rework analysis (`review-rework`).
- Output formats other than the Markdown tables and footer notes (such as `--json` or CSV).
- Exporting spans, metrics, or logs to an OpenTelemetry collector, or reading or advancing `state/telemetry/cursors.json`.
- Modifying `SKILL.md`, `README.md`, `references/`, templates, roles, or `CHANGELOG.md` (delivery step).
