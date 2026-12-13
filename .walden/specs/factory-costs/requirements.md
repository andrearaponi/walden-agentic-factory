---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-13T14:50:19Z
last_modified: 2026-12-13T14:50:19Z
approved_fingerprint: sha256:5bc7615cda0349ff72bf6f5fd7846081b9723a5278c02550a7da07fa8f709e36
---

# Requirements Document

<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-11 -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-13, for the revision cost-breakdown -->

## Introduction

Each agent CLI records one JSONL file per session in a folder named after the working directory where the session started. Today `scripts/session-costs.py` (with no Walden specification) reads those session files for pi and Claude Code and prints a Markdown summary of what each agent used and cost during a round. Stage 4 of the Go runtime moves this reporting into `bin/factory` so the runtime needs no Python.

This feature adds `bin/factory costs`, a read-only command of `bin/factory` that reports each agent's session count, models, active window, responses, tool calls, token totals, compactions, and CLI-estimated cost in one Markdown table. It reuses the shared session-folder discovery and read-only session reader of `agent-session-tracing` (`internal/telemetry/sessions`) and registers itself through the per-file command registration of `command-registration`.

**Revision `cost-breakdown` (2026-12-13).** Operators need to explain the round total locally by item, phase, role, and model while seeing what cannot be attributed and keeping mixed Claude Code sessions separate from single-item and pure-round work. This revision removes the earlier exclusion on reading `board/events.jsonl` and `team.tsv` for attribution and adds opt-in `--by <dimensions>` breakdowns (`R6`) backed by the shared read-only session attribution API of `factory-metrics-and-lifecycle` R21 (`internal/telemetry/sessions`) and phase timeline R13 (`internal/telemetry/lifecycle`), strictly offline without reading or advancing `state/telemetry/cursors.json`. The default `factory costs` report (without `--by`), `--since` semantics, strictly read-only behavior, pi's native per-response costs, `agent-session-tracing` R2 AC6 (no fabricated Claude Code per-response costs), and missing-cost markers (`+`, `?`) remain unchanged. `internal/costs` also exposes its read-only attributed-session loader so `review-rework` can build directly on it.

Removing `scripts/session-costs.py` and `tests/session-costs.test.sh` and pointing templates and guides at `bin/factory costs` belong to the telemetry-removal maintenance work. Updating the telemetry command documentation belongs to `otel-docs-and-integration-tests`. Updating `CHANGELOG.md` belongs to the release step.

In this document:

- *the factory folder* is the folder given to `--factory`, or the parent of the directory that holds the `factory` binary when `--factory` is omitted;
- *the target folder* is the folder given to `--cwd`, or the factory folder when `--cwd` is omitted;
- *the searched session folders* are the pi session folders and Claude Code session folders derived for the absolute path of the target folder and, when different, its resolved real path, deduplicated in order:
  - for pi: `<pi-base>/--<folder with leading and trailing "/" removed and each "/" replaced by "-">--`, where `<pi-base>` is `--pi-sessions` when given (expanding a leading `~` or `~/` with `HOME`) and `<HOME>/.pi/agent/sessions` otherwise;
  - for Claude Code: `<claude-base>/<encoded>` when `len(encoded) <= 200`, where `<encoded>` replaces every character of the folder path outside ASCII letters, digits, and `-` with `-`, and `<claude-base>` is `--claude-projects` when given (expanding a leading `~` or `~/` with `HOME`) and `<config>/projects` otherwise (`<config>` is `CLAUDE_CONFIG_DIR` with leading `~` or `~/` expanded when set and non-empty, or `<HOME>/.claude` otherwise); when `len(encoded) > 200`, every entry in `<claude-base>` whose name starts with the first 200 characters of `<encoded>` sorted by name, or `<claude-base>/<first 200 characters of encoded>` when no entry matches;
- *a session file* is a `*.jsonl` file directly inside one of the searched session folders;
- *the local machine time zone* is the machine's local time zone, independent of a caller's `TZ` environment variable, as defined in `board-views` and `factory-metrics`; tests inject a fixed zone;
- *a pi response* is a `message` line in a pi session file whose `message.role` is `assistant`; *a Claude Code response* is one or more `assistant` lines in a Claude Code file (main file or a sub-agent file) whose `message.model` does not start with `<`, grouped within each file by non-null `message.id` so multi-block responses count once for responses and tokens while every `tool_use` block counts;
- *a counted response* is a response whose timestamp is at or after the `--since` instant when `--since` is given (a response with no valid timestamp is excluded when `--since` is given), or any response when `--since` is omitted;
- *an included session* is a session file with at least one counted response;
- *a breakdown dimension* is one of `item`, `phase`, `role`, or `model` (with `all` expanding to `item,phase,role,model`);
- *a known shared (mixed) share* is the known `totalCostUSD` of a Claude Code session whose responses span two or more distinct attribution targets on a breakdown dimension, shown under `(mixed)`, distinct from pure round or unassigned work (`(round)`, `(none)`, `(unassigned)`, `(unknown)`) and from an unknown cost;
- *an unknown-cost session* is an included Claude Code session with no numeric `cost-state` line (open without `cost-state`) or whose earliest non-synthetic assistant response timestamp precedes `--since` or is missing under `--since` (started before `--since`), treated as unknown (`?` / `+`) rather than zero;
- *coverage* is the count of costed versus total included sessions, splitting unknown-cost sessions into open without `cost-state` and started before `--since`;
- *a refusal* exits with status `1`, an error message on standard error, and empty standard output; *a wrong call* exits with status `2`, an error and usage on standard error, and empty standard output.

<!-- assumed: the command name is `factory costs`, matching the references already approved in `agent-session-tracing` (`bin/factory costs`). -->
<!-- assumed: `factory costs` is admitted for `anyone` (listed in `factory --help` and `factory help <role>` for all six roles) and checks no actor or Herdr pane, matching the other read-only reporting commands (`factory metrics`, `factory status`, `factory view`, `factory show`). -->
<!-- assumed: `From`, `To`, and `--since` use the local machine time zone (via `Env.Zone` defaulting to `view.MachineZone()`), matching `board-views`, `factory-wait`, `factory-metrics`, `factory-status`, and `factory-close` so timestamps copied from generated boards or `factory metrics` match `--since` regardless of caller `TZ`. -->
<!-- assumed: `factory costs` does not require `team.tsv` or `board/events.jsonl` in the target folder, matching `scripts/session-costs.py`, so `--cwd` or `--factory` can inspect sessions of any directory, including a round whose folder was moved or removed while its sessions remain on disk. -->
<!-- assumed: when two models in one agent row have the same response count, the `Models` cell orders them alphabetically by model name so output is deterministic across runs. -->
<!-- assumed: pi `usage.cost` may be either an object with numeric `total` or a plain number, and a pi session always has a known cost starting at 0.00 even when `usage.cost` is omitted on a response, matching `scripts/session-costs.py`. -->
<!-- assumed (revision cost-breakdown): opt-in breakdowns are requested via `--by <dimensions>` accepting a comma-separated list of `item`, `phase`, `role`, `model`, or `all` (expanding to `item,phase,role,model` and deduplicating repeated names in first-seen order). -->
<!-- assumed (revision cost-breakdown): when `--by` is given, stdout prints the requested `## By <dimension>` table(s), a `Coverage:` line, any absent-context note, the existing missing-cost paragraph when unknown sessions exist, and the existing token-unit footer without repeating the default 14-column agent table; omitting `--by` preserves the exact default 14-column report. -->
<!-- assumed (revision cost-breakdown): special breakdown buckets use parenthesized labels `(mixed)` for known shared Claude Code shares and `(round)` (item), `(none)` (phase), `(unassigned)` (role), `(unknown)` (model) for non-mixed unattributed or pure-round work so they cannot be confused with real item IDs, phases, roles, or models. -->
<!-- assumed (revision cost-breakdown): on each breakdown dimension, pi attributes responses, tool calls, tokens, and native costs per response, while Claude Code attributes the session's responses, tool calls, tokens, and session cost (known or unknown) together to the session's dimension bucket so every row's volume and cost describe the same work. -->

## Requirements

### R1 Session discovery and read-only access

**User Story:** As an operator or assistant, I want `factory costs` to find all pi and Claude Code sessions for a factory folder without changing anything on disk, so that usage reports are safe to run during and after a round.

#### Acceptance Criteria

1. `R1.AC1` WHEN `factory costs` runs without `--cwd`, `--pi-sessions`, or `--claude-projects`, the system SHALL discover `*.jsonl` session files in the pi session folder under `~/.pi/agent/sessions/` and the Claude Code session folder under `$CLAUDE_CONFIG_DIR/projects/` (or `~/.claude/projects/` when `CLAUDE_CONFIG_DIR` is unset or empty) encoded for the factory folder, and ignore session files of other paths.
   - Acceptance check: with pi and Claude Code session files placed under the folders encoded for a scratch factory path containing a dot, plus session files for another path beside them, `factory costs` reports only the factory's sessions, and in a second run with `CLAUDE_CONFIG_DIR` set reads Claude Code sessions from `$CLAUDE_CONFIG_DIR/projects/`.
2. `R1.AC2` WHEN the target folder is reached through a symbolic link, `factory costs` SHALL search the session folders encoded for both the given path and its resolved real path, and count each underlying session file once.
   - Acceptance check: with one session file under the link-path folder and a second under the real-path folder, both are included; when two searched paths resolve to the same session file, its responses and session count appear once.
3. `R1.AC3` WHEN the encoded Claude Code folder name of the target folder is longer than 200 characters, `factory costs` SHALL match every entry in the Claude Code projects folder whose name starts with the first 200 characters of the encoded name without treating characters such as `[` or `]` as glob patterns.
   - Acceptance check: for a target path whose encoded name exceeds 200 characters and contains `[` and `]`, a session file inside a subfolder starting with the first 200 encoded characters plus a hash suffix is found and reported.
4. `R1.AC4` WHEN `--cwd <dir>`, `--pi-sessions <dir>`, or `--claude-projects <dir>` is given, `factory costs` SHALL replace the default target folder, pi sessions base folder, or Claude Code projects base folder with `<dir>`, expanding a leading `~` or `~/` with `HOME`.
   - Acceptance check: passing `--cwd` overrides `--factory` and the binary's parent directory (even for a directory without `team.tsv`), and passing `--pi-sessions` and `--claude-projects` (including `~/...` paths) reads only from those directories.
5. `R1.AC5` IF no included session exists in the searched session folders, THEN `factory costs` SHALL refuse the call with exit status 1, empty standard output, and standard error stating that no session with a response was found (adding `since then` when `--since` is given) and listing each searched session folder.
   - Acceptance check: with empty session folders, with session files holding zero assistant responses, and with `--since` after every response, `factory costs` exits 1 with empty stdout and stderr naming the pi and Claude Code searched folders (and `since then` when `--since` is active).
6. `R1.AC6` IF a session folder or session file cannot be read, or a session file contains invalid JSON or non-object JSON lines, THEN `factory costs` SHALL skip the unreadable entry or malformed lines and report the remaining readable sessions.
   - Acceptance check: with a directory named `bad.jsonl` (and, when not running as root, an unreadable `000` file) beside a valid session file containing a corrupt JSON line and a JSON array line, `factory costs` exits 0 and reports the valid session's responses.
7. `R1.AC7` WHEN `factory costs` runs, the system SHALL create, modify, lock, and remove no file in the factory folder, in `state/telemetry/`, or in any session folder, make no network request, and invoke no external process.
   - Acceptance check: bytes and modification times across the factory folder and all session files are identical before and after `factory costs`, `state/telemetry/` is not created even when `OTEL_EXPORTER_OTLP_ENDPOINT` is set, and an injected fake Herdr receives zero calls.

### R2 Reading pi and Claude Code sessions

**User Story:** As an operator, I want `factory costs` to read pi sessions, Claude Code sessions, and Claude Code sub-agents accurately, so that token totals, tool call counts, compactions, and estimated costs match what the CLIs recorded.

#### Acceptance Criteria

1. `R2.AC1` WHEN `factory costs` reads a pi session file, the system SHALL count each counted assistant `message` line as one response with its `output`, `cacheWrite`, `cacheRead`, and `input` tokens, its `toolCall` content parts, its `usage.cost` (using `cost.total` when an object or the number directly when numeric), its model (`message.model`, else the latest `model_change.modelId`, else `-`), its timestamp (line `timestamp` else `message.timestamp`, ISO-8601 or epoch milliseconds), and each `compaction` line in the active window as one compaction.
   - Acceptance check: a pi session with `model_change`, user messages, two assistant responses (one with `cost.total` object and `toolCall` parts, one with numeric `cost` and per-message `model` override), and a `compaction` produces exact sums for responses, tool calls, all four token columns, compactions, models, `From`, `To`, and cost.
2. `R2.AC2` WHEN `factory costs` reads a Claude Code session file, the system SHALL count each counted `assistant` response once per distinct non-null `message.id` within each file (counting lines without `message.id` individually) for responses, models, timestamps, and tokens (`output_tokens`, `cache_creation_input_tokens`, `cache_read_input_tokens`, `input_tokens`), count every `tool_use` content part across all lines of that response, count each `system` line with `subtype` `compact_boundary` in the active window as one compaction, and skip every `assistant` line whose `message.model` starts with `<`.
   - Acceptance check: a Claude Code session with a two-line response sharing `message.id` `m1` (text on line 1, `tool_use` on line 2), a second response `m2` with two `tool_use` blocks, a `<synthetic>` assistant line, and a `compact_boundary` counts 2 responses, 3 tool calls, `m1`'s tokens once, and 1 compaction while excluding `<synthetic>`.
3. `R2.AC3` WHEN a Claude Code session has sub-agent files under `<stem>/subagents/*.jsonl`, `factory costs` SHALL fold all responses, tool calls, tokens, models, timestamps, and compactions of those sorted sub-agent files into the parent session as one session, deduplicating `message.id` independently per file and reading `agentName` and `cost-state` only from the main file.
   - Acceptance check: a Claude Code session `s1.jsonl` with `<stem>/subagents/agent-a1.jsonl` containing a response of model `claude-small` (plus a different `agentName` and `cost-state` inside the sub-agent file) counts as `1` session under the parent's agent name, adds the sub-agent's response, tokens, and model to the parent row, and ignores the sub-agent's `agentName` and `cost-state`.
4. `R2.AC4` WHEN a session records an agent name (`session_info.name` in pi, or `agentName` in the main file of Claude Code), `factory costs` SHALL attribute the session to the latest non-empty recorded name.
   - Acceptance check: a pi session renamed by a second `session_info` line uses the second name, and a Claude Code session with `agentName` `t-reviewer` attributes its usage to `t-reviewer`.
5. `R2.AC5` WHEN a session records no agent name, `factory costs` SHALL label it with up to the first 19 characters of its file basename for pi or up to the first 8 characters for Claude Code.
   - Acceptance check: an unnamed pi session `2026-11-20T10-00-00_abc.jsonl` is labeled `2026-11-20T10-00-00`, and an unnamed Claude Code session `feedc0de-1111-2222-3333-444455556666.jsonl` is labeled `feedc0de`.
6. `R2.AC6` WHEN a session file has zero counted responses, `factory costs` SHALL exclude it from all agent rows, session counts, compaction counts, cost counts, and totals.
   - Acceptance check: a session file containing only user messages, a compaction, and a `cost-state` line (or only responses earlier than `--since`) produces no row and does not increment `Sessions`, `Compactions`, or the uncosted session count.
7. `R2.AC7` WHEN a Claude Code main session file contains a `cost-state` line with a numeric `totalCostUSD` and the session is eligible for the active time window, `factory costs` SHALL record the last such `totalCostUSD` as the session's cost.
   - Acceptance check: a closed Claude Code session with two `cost-state` lines contributes the later `totalCostUSD` to its agent's cost sum.
8. `R2.AC8` IF a Claude Code session has no numeric `cost-state` line, THEN `factory costs` SHALL treat its cost as unknown rather than zero.
   - Acceptance check: an open Claude Code session with no `cost-state` line causes its agent row to show `+` (when paired with a closed session) or `?` (when alone), whereas a pi session with zero-cost responses still counts as costed (`0.00`).

### R3 Filtering by time with `--since`

**User Story:** As an operator or assistant checking usage mid-round, I want `--since` to limit the report to activity from a given local time onward, so that I can see what agents spent since the last integration or checkpoint.

#### Acceptance Criteria

1. `R3.AC1` WHEN `--since "YYYY-MM-DD HH:MM"` is given, `factory costs` SHALL interpret that time in the local machine time zone and include only responses and compactions whose timestamps are valid and greater than or equal to that instant.
   - Acceptance check: responses and compactions at or after the exact `--since` minute are included; responses and compactions earlier than `--since` and responses with no valid timestamp are excluded; a session with no response at or after `--since` has no row.
2. `R3.AC2` WHEN `--since` is given, `factory costs` SHALL sum the per-response cost of each included pi response as the pi session's cost.
   - Acceptance check: with `--since` midway through a pi session, the agent's cost equals only the sum of `usage.cost` on responses at or after `--since`.
3. `R3.AC3` WHEN `--since` is given and the earliest non-synthetic assistant response timestamp across a closed Claude Code session (main file and sub-agents, before `--since` filtering) is valid and greater than or equal to the `--since` instant, `factory costs` SHALL include that session's recorded `totalCostUSD`.
   - Acceptance check: a closed Claude Code session whose earliest response is at or after `--since` includes its `totalCostUSD` in its agent's cost sum.
4. `R3.AC4` IF `--since` is given and a Claude Code session has an earliest non-synthetic assistant response timestamp earlier than the `--since` instant (or no valid timestamp), THEN `factory costs` SHALL treat that session's cost as unknown.
   - Acceptance check: a closed Claude Code session that started before `--since` and had responses after `--since` appears with its post-`--since` responses and tokens while its cost is marked unknown (`?` or `+`).
5. `R3.AC5` IF `--since` is given a value that does not match `YYYY-MM-DD HH:MM` or is not a valid calendar date and time, THEN `factory costs` SHALL exit 2 with an error naming `--since` and `YYYY-MM-DD HH:MM` and `usage: factory costs` on standard error and empty standard output.
   - Acceptance check: `--since yesterday`, `--since 2026-11-20`, `--since "2026-02-30 10:00"`, and `--since ""` each exit 2 with empty stdout and stderr naming `--since`, `YYYY-MM-DD HH:MM`, and `usage: factory costs`.

### R4 Grouping, table formatting, units, and footer notes

**User Story:** As an operator reading a retrospective, I want `factory costs` to print the same Markdown table, units, sorting, and cost notes as `scripts/session-costs.py`, so that teams on pi, Claude Code, or both get one clear summary.

#### Acceptance Criteria

1. `R4.AC1` WHEN `factory costs` runs without `--by`, the system SHALL group included sessions by `(agent, cli)` and print on standard output a Markdown table with header `| Agent | CLI | Models | Sessions | From | To | Responses | Tool calls | Output | Cache written | Cache read | Input | Compactions | Cost (est.) |`, separator `| --- |` repeated for all 14 columns, one row per `(agent, cli)` sorted by descending output tokens with ties broken ascending by agent name then CLI, and a final `Total` row with empty `CLI` and `Models` cells, collapsing consecutive spaces in each row to a single space, with empty standard error on success.
   - Acceptance check: on a mixed pi and Claude Code fixture (including two sessions for one pi agent, two sessions plus a sub-agent for one Claude Code agent, and an unnamed Claude Code session), every row, column, `Models` list (ordered by descending response count, then ascending model name on ties), sort order, and `| Total | | | ... |` spacing matches `scripts/session-costs.py` verbatim, with empty stderr.
2. `R4.AC2` The system SHALL format all four token columns as `%.2fM` in millions for total output tokens of at least 1,000,000 and as `%.1fK` in thousands for total output tokens below 1,000,000.
   - Acceptance check: a fixture with total output tokens equal to 1,000,000 formats token cells as `%.2fM`; a fixture with total output tokens equal to 999,999 (and one with 500,000) formats token cells as `%.1fK`.
3. `R4.AC3` The system SHALL end standard output with a blank line followed by `Tokens in <millions|thousands>. The cost is what each CLI estimated at list prices: with a subscription it is an equivalent, not a bill.` matching the unit chosen by `R4.AC2`.
   - Acceptance check: a run in millions ends with `Tokens in millions. The cost is what each CLI estimated at list prices: with a subscription it is an equivalent, not a bill.`; a run in thousands ends with `Tokens in thousands. ...`.
4. `R4.AC4` The system SHALL format each row's `Cost (est.)` cell as `%.2f` for a row with every session costed, as `%.2f +` for a row with both costed and uncosted sessions, and as `?` for a row with no costed session.
   - Acceptance check: a row with two costed pi sessions prints `4.25`; a row with one closed and one open Claude Code session prints `4.00 +`; a row with only uncosted Claude Code sessions prints `?`; `Total` follows the same rule across all included sessions.
5. `R4.AC5` WHEN at least one included session has an unknown cost, `factory costs` SHALL print between the table and the token-unit line a blank line followed by `+ <missing> session(s) are not in the cost: Claude Code writes the cost of a session when the session ends, and for the whole session. A session still open, or one that started before --since, has none here. ? means that none of the agent's sessions has one.`.
   - Acceptance check: a run with 1 uncosted Claude Code session prints `+ 1 session(s) are not in the cost: ...` before `Tokens in ...`.
6. `R4.AC6` WHEN every included session has a known cost, `factory costs` SHALL omit the missing-cost explanation paragraph.
   - Acceptance check: a run where all included sessions are costed contains no line starting with `+ `.
7. `R4.AC7` The system SHALL format `From` and `To` as `YYYY-MM-DD HH:MM` in the local machine time zone independent of the caller's `TZ` environment variable, leaving both cells empty for a row with no valid response timestamp.
   - Acceptance check: running `factory costs` in child processes with `TZ=UTC` and `TZ=Asia/Tokyo` produces byte-identical output; injecting `Europe/Rome` versus `UTC` shifts `From`, `To`, and `--since` matching without changing token or cost sums.

### R5 Command-line interface, registration, and permissions

**User Story:** As a user or agent running `bin/factory`, I want `factory costs` to follow the binary's option, help, exit-code, and role conventions, so that it works predictably alongside every other `bin/factory` command.

#### Acceptance Criteria

1. `R5.AC1` WHEN `factory costs --factory <folder>` runs without `--cwd`, the system SHALL use `<folder>` as the target folder instead of the parent of the binary's directory.
   - Acceptance check: running `factory costs --factory <other>` from another working directory and binary path looks up sessions encoded for `<other>`.
2. `R5.AC2` WHEN `factory costs --help` or `factory costs -h` runs, the system SHALL print its usage and options starting with `usage: factory costs` (including `--by`, `--since`, `--cwd`, `--pi-sessions`, `--claude-projects`, and `--factory`) on standard output, write nothing to standard error, and exit 0 without reading any session folder.
   - Acceptance check: both `--help` and `-h` exit 0 with empty stderr, stdout starting with `usage: factory costs` and listing all six options, and succeed when no session folders exist.
3. `R5.AC3` IF `factory costs` is called with an unknown option, an option missing its value, or any positional argument, THEN `factory costs` SHALL exit 2 with the error and `usage: factory costs` on standard error and empty standard output.
   - Acceptance check: `factory costs --json`, `factory costs --since`, and `factory costs extra` each exit 2 with empty stdout and stderr naming the problem and `usage: factory costs`.
4. `R5.AC4` The system SHALL register `costs` in its own file without changing other commands' registration files, list `costs` in `factory --help` and in `factory help <role>` for every role (`orchestrator`, `spec`, `implementer`, `reviewer`, `tester`, `assistant`) with a valid example, and keep all 0.6.0 command help outputs unchanged.
   - Acceptance check: `factory --help` and `factory help <role>` for all six roles list `costs` with an example accepted by `--help`, and every 0.6.0 help contract test passes.
5. `R5.AC5` The system SHALL allow any caller to run `factory costs` regardless of pane or role, including callers in an agent pane, in a foreign pane, or with `HERDR_PANE_ID` unset.
   - Acceptance check: calling `factory costs` from a registered agent pane, from an unknown pane, and with `HERDR_PANE_ID` unset each exit 0 and print the identical report with zero calls to Herdr.

### R6 Opt-in local breakdowns by item, phase, role, and model

**User Story:** As an operator reviewing a round offline, I want opt-in `--by` breakdowns of `factory costs` by item, phase, role, and model that reconcile independently and keep mixed and unknown costs distinct, so that I can explain where the round's total spend went without touching telemetry cursors.

#### Acceptance Criteria

1. `R6.AC1` WHEN `factory costs --by <dimensions>` runs with one or more comma-separated values from `item`, `phase`, `role`, `model`, or `all`, the system SHALL print one `## By <dimension>` Markdown table per requested dimension (expanding `all` to `item`, `phase`, `role`, `model` and deduplicating repeated names in first-seen order) using the token unit rule of `R4.AC2` and the footer of `R4.AC3`, leaving `state/telemetry/` (including `cursors.json`) and session files untouched.
   - Acceptance check: `--by item`, `--by item,phase`, `--by item,item`, and `--by all` print the expected section headings in order with exit 0, empty stderr, and byte- and mtime-identical `state/telemetry/cursors.json` (and absent `state/telemetry/` stays absent), while omitting `--by` still produces the exact default 14-column table of `R4.AC1`.
2. `R6.AC2` IF `--by` is given an empty value or any value outside `item`, `phase`, `role`, `model`, and `all`, THEN `factory costs` SHALL exit with status 2, empty standard output, and standard error naming `--by`, the allowed dimensions, and `usage: factory costs`.
   - Acceptance check: `--by ""`, `--by agent`, `--by item,unknown`, and `--by ,` each exit 2 with empty stdout and stderr naming `--by`, `item`, `phase`, `role`, `model`, `all`, and `usage: factory costs`.
3. `R6.AC3` WHEN `factory costs --by item` attributes a closed set of pi and Claude Code sessions, the system SHALL keep pi's native per-response costs on each response's item, place each unambiguous single-item Claude Code session on its item, place pure-round sessions under `(round)`, and place any mixed Claude Code session (spanning two or more items, or an item and the round) under `(mixed)` rather than charging it to its last item, reconciling identically with `factory-metrics-and-lifecycle` R17.
   - Acceptance check: on the closed fixture where pi spends USD 0.25 on `X` implementation, 0.05 on `X` fixes, and 0.20 on `Y`, and Claude Code spends 1.25 across `X` and `Y` (plus a second run with a pure-round Claude Code session spending 0.40), `## By item` reports `X` = `0.30`, `Y` = `0.20`, `(mixed)` = `1.25`, and `Total` = `1.75` (and keeps `(round)` = `0.40` separate from `(mixed)` = `1.25`); reopening the mixed session at `2.00` updates `(mixed)` to `2.00` and `Total` to `2.50`.
4. `R6.AC4` WHEN `factory costs --by phase`, `--by role`, or `--by model` runs, the system SHALL reconcile each breakdown independently against the same round totals, attributing a Claude Code session spanning two or more phases of one item to that single item in `## By item` and to `(mixed)` in `## By phase` (never solely to its final phase), attributing roles from `team.tsv` (or `(unassigned)`), and placing multi-model Claude Code sessions under `(mixed)` in `## By model`.
   - Acceptance check: a closed Claude Code session spending USD 1.00 across `spec` and `implementation` of item `X` with two models (main file and sub-agent) reports `X` = `1.00` in `## By item`, `(mixed)` = `1.00` in `## By phase`, its `team.tsv` role = `1.00` in `## By role`, and `(mixed)` = `1.00` in `## By model`, with every table's `Total` equal to `1.00` and zero fabricated per-response Claude Code costs.
5. `R6.AC5` WHEN `factory costs --by <dimensions>` prints any breakdown table, the system SHALL format each row's `Known cost (est.)` cell with the missing-cost markers of `R4.AC4` (`%.2f`, `%.2f +`, or `?`, never `0.00` for an unknown price), include each row's `Unknown sessions` count, and print a `Coverage:` line reporting costed versus total included sessions with unknown sessions split into open without `cost-state` and started before `--since`.
   - Acceptance check: with one costed pi session (`0.30` on `X`), one open Claude Code session without `cost-state` on `X`, one closed mixed Claude Code session (`1.25` across `X` and `Y`), and (in a `--since` run) one closed Claude Code session starting before `--since` on `Z`, `X` shows `0.30 +` with `1` unknown, `(mixed)` shows `1.25` with `0` unknown, `Z` shows `?` with `1` unknown, and the `Coverage:` line reports exact costed/total, open-without-cost-state, and started-before-`--since` counts alongside the missing-cost explanation of `R4.AC5`.
6. `R6.AC6` IF `board/events.jsonl` or `team.tsv` is absent, empty, or cannot be read when `--by` is given, THEN `factory costs` SHALL exit 0 without guessing an item, phase, or role, placing uncontextualized work under `(round)` for `item`, `(none)` for `phase`, or `(unassigned)` for `role` and printing a factual context note.
   - Acceptance check: running `factory costs --by all` in a target folder with no `board/events.jsonl` and no `team.tsv` (and in a second run with unreadable files) on sessions containing `Item X:` prompts and `wt/repo/core/a.go` paths exits 0, places all work under `(round)`, `(none)`, and `(unassigned)` (never `X`), preserves exact totals, and prints a factual context note.
7. `R6.AC7` The system SHALL sort each breakdown table's named rows by descending known cost (unknown-only rows after `0.00`), then descending output tokens, then ascending label, followed by any non-empty special bucket (`(round)`, `(none)`, `(unassigned)`, or `(unknown)`, then `(mixed)`) and a final `Total` row whose responses, tool calls, tokens, known cost, and unknown session count equal the sums across all rows of that table.
   - Acceptance check: on a fixture with tied costs, zero-cost pi sessions, unknown-only Claude Code sessions, round work, and mixed work, every table orders rows deterministically and reconciles every column with its `Total` row.

## Non-Functional Requirements

- `NFR1` Standard library only and portability: the Go implementation uses only the Go standard library (`go.mod` stays without `require` directives), uses no GNU-only CLI flags, and passes `gofmt -l .`, `go vet ./...`, and `go test ./...` on Linux and macOS. Tests control time zones directly and never sleep for whole seconds. Bridged by all criteria and `R4.AC7`.
- `NFR2` Strictly read-only and offline: `factory costs` never writes, locks, creates, or removes files in the factory folder, in `state/telemetry/`, or in any session folder, never reads or advances `state/telemetry/cursors.json`, makes no network requests, and invokes no external process. Bridged by `R1.AC7`, `R5.AC2`, `R5.AC5`, and `R6.AC1`.
- `NFR3` Resilient parsing: missing or unreadable session folders, session files, `board/events.jsonl`, or `team.tsv`, and corrupt or non-object JSONL lines, never panic or block reporting of readable sessions. Bridged by `R1.AC5`, `R1.AC6`, and `R6.AC6`.
- `NFR4` Output parity and determinism: without `--by`, `factory costs` preserves the default 14-column table structure, units, rounding, sorting, and footers verbatim; with `--by`, every table sorts and reconciles deterministically. Bridged by `R2.AC1` through `R2.AC8`, `R3.AC1` through `R3.AC4`, `R4.AC1` through `R4.AC7`, and `R6.AC7`.
- `NFR5` Offline breakdown reconciliation and no fabricated prices: every breakdown reconciles independently to the round total, distinguishes known mixed shares from pure round work and from unknown costs, never fabricates per-response Claude Code prices (`agent-session-tracing` R2 AC6), and works offline with telemetry disabled. Bridged by `R6.AC1` through `R6.AC7`.

## Constraints And Dependencies

- `C1` Depends on `command-registration`, `agent-session-tracing`, `factory-metrics-and-lifecycle` (R13 phase timeline and R21 shared read-only `ReadAttributed` API in `internal/telemetry/sessions`), and the repository verify skill (`.agents/skills/verify-factory/SKILL.md`). This revision's design, proofs, and code wait until both A (`cost-attribution`) and V (`verify-factory`) are merged into this worktree.
- `C2` Go standard library only (`go.mod` stays without `require` directives). No compiled binary is committed.
- `C3` No environment variable is added. Session folders are resolved from `HOME` and `CLAUDE_CONFIG_DIR`, shared with `agent-session-tracing`.
- `C4` Test session files are synthetic fixtures written by the Go tests under scratch directories. No real agent session, private path, secret, host name, LAN address, or observability vendor name appears in any tracked file.
- `C5` `gofmt -l .` prints nothing, `go vet ./...`, the Go tests of this feature, and `tests/lint.sh` pass; the full `tests/run.sh` suite runs at integration on the merged tree, not in a task of this feature.
- `C6` `factory-costs` leaves `internal/telemetry/*`, `internal/tools/*`, `SKILL.md`, `README.md`, `references/`, templates, roles, and `CHANGELOG.md` untouched, and exposes its read-only attributed-session loader and breakdown helpers in `internal/costs` so `review-rework` (item R) can build directly on them without duplicating attribution logic.

## Out Of Scope

- Agent CLIs other than pi and Claude Code.
- Estimating costs from a built-in model price table, fabricating per-response Claude Code costs (`agent-session-tracing` R2 AC6), or splitting a mixed Claude Code session's cost across items, phases, or models.
- Output formats other than the Markdown tables and footer notes (such as `--json` or CSV).
- Exporting spans, metrics, or logs to an OpenTelemetry collector, or reading or advancing `state/telemetry/cursors.json` (`otel-core-and-exporter`, `agent-session-tracing`, `factory-metrics-and-lifecycle`).
- Reading `state/panes.tsv`, or filtering or renaming agent labels via `team.tsv` (when `--by` is given, `board/events.jsonl` and `team.tsv` are read strictly read-only for item, phase, and role attribution only).
- Review rework classification of `fixes` after round 0 and code review (`review-rework`, which builds on `factory-costs`) and tool efficiency reporting (`tool-efficiency`).
- Updating `SKILL.md`, `README.md`, `references/`, roles, templates, or `CHANGELOG.md` (the delivery step).
