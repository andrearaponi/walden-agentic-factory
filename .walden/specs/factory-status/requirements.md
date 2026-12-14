---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-14T17:24:39Z
last_modified: 2026-12-14T17:24:39Z
approved_fingerprint: sha256:c2df25d4934813ee9cef52b2c8c04170d91984da69bd56aa77a9832077ccfd48
---

# Requirements Document

<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-04 -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-11, for the stage-4 revision telemetry-out -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-12, for the revision agents-up-serve -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-14, for the revision pending-handoffs -->

## Introduction

Stage 1 (`event-log`, `factory-commands`, `board-views`, and `factory-wait`) moved the state of a factory round into `board/events.jsonl` and generated Markdown views so the 0.3.1 Python and Bash readers could keep running. Stage 2 replaces those Markdown readers with Go commands of `bin/factory` that read `board/events.jsonl` directly through the state function of `event-log`.

This feature implements `factory status` (plain text and `--json`) and `factory view` (the local read-only browser page and `/status.json`), replacing the behavior of `scripts/status.py` and `scripts/view.py` while keeping `status --json` format 1 as a public contract. It also establishes the shared read-only factory reader that later stage 2 features (`factory-metrics`, `factory-checks`, and `factory-close`) use to read the folded log and factory folder.

**Revision `telemetry-out` (stage 4, 2026-12-11).** Stage 4 removes the Python telemetry scripts and moves the OpenTelemetry exporter and daemon into `bin/factory` (`otel-core-and-exporter`, `factory-metrics-and-lifecycle`), keeping the `state/telemetry/` file formats read by `R4.AC4` to `R4.AC6` unchanged. The out-of-scope note drops the removed Python telemetry script filename.

**Revision `agents-up-serve` (2026-12-12).** Trial of 0.7.0 showed that with telemetry disabled `factory status` said nothing about whether `factory serve` was running. Now that `factory agents up` starts `factory serve` detached whether telemetry is enabled or disabled (`factory-agents`, `factory-serve`), `factory status` text output reports whether `factory serve` is running via a strictly read-only `serve:` line in both cases (`R4.AC8`), while keeping `factory status --json` format 1 unchanged at its exact 13 top-level keys (`R4.AC7`, `C2`). All other requirements of `factory-status` stay unchanged.

**Revision `pending-handoffs` (2026-12-14).** In round `wf-r10`, refreshed merge requests waited 67 and 98 minutes after successful waits because consuming `factory wait` moved the assistant's cursor while `factory status --for assistant` showed no pending hand-off view. This revision adds an immediate read-only `== Pending for assistant` section to the plain-text output of `factory status --for assistant` (`R4.AC9` to `R4.AC17`). It lists open local merge requests using the same open-request semantics as factory-serve R4 and unanswered blocking assistant questions with their numbers and ages, suppresses action suggestions while a round is held or closed, distinguishes original age from the fresh grace period after resume, and fits an 80-column terminal with long names. Default `factory status`, `factory status --for operator`, `factory status --json` format 1 (`R3`, `R4.AC7`, `C2`), `factory view` (`R8` to `R10`), `R6` Attention checks, `R7` product checks, factory-wait R5, and factory-serve R4 alert policy remain unchanged.

In this document:

- *the factory folder*, *the log* (`board/events.jsonl`), *an event*, *a cut line*, *the state*, *the state function*, *an open step*, *a review step*, and *the phase* of an item have the meanings that the requirements of `event-log` give them;
- *the local machine time zone* is the machine's local time zone, independent of a caller's `TZ`, as defined in `board-views`; tests inject a fixed zone;
- *a local timestamp* is an event time or clock time formatted in the local machine time zone as `YYYY-MM-DD HH:MM`;
- *the worktree name* of an item is the last path component of the first entry in `worktrees` of its `item.added` event;
- *a closed phase* is `ready`, `integrated`, `delivered`, `merged`, `done`, or `dropped`; *an open item* is an item whose phase is not closed; *an over phase* is `delivered`, `merged`, `done`, or `dropped`;
- *a code-review verdict* of an item is a `review.round` event of that item whose `round` is not `0`;
- *a status-log event* is an event of the types that `board-views` R2 lists in the round log (every event type except `signal`, `finding.closed`, `finding.left`, `lock.run`, and `note` with an item);
- *a team agent* is an entry from a non-comment, non-empty line of `team.tsv` with at least two TAB-separated columns (name and role);
- *a recorded pane* is the pane ID in the second TAB-separated column of `state/panes.tsv` for an agent name;
- *the lock folder* is the directory resolved from `LOCK_DIR` in `factory.env` (expanding a leading `~` to `$HOME`), or else `$XDG_STATE_HOME/agentic-factory/locks`, or else `$HOME/.local/state/agentic-factory/locks`;
- *telemetry is enabled* when `OTEL_EXPORTER_OTLP_ENDPOINT` is non-empty after trimming whitespace and `OTEL_SDK_DISABLED` is not `true` (case-insensitive), reading each setting from the process environment first (even when empty) and falling back to `factory.env`, as defined in `otel-core-and-exporter`;
- *a status check* is a file in `checks/` of the factory folder whose name ends with `.status.sh` and does not start with `.`;
- *an open merge request* of an item and repository is a sequence of one or more `merge.requested` events for that item and repository whose `seq` is greater than the item's last `item.assigned` event and greater than the last `merge.done` event for that repository, while the item is not dropped and no `merge.done` for that repository, `item.assigned` for that item, or `item.dropped` for that item follows it; its identity is `(item, repo, firstRequestSeq)`, its *first request time* is the `at` timestamp of that earliest `merge.requested`, and its *latest head commit* and *latest integration base commit* are the `commit` and `against` values of the most recent `merge.requested` in that open occurrence;
- *a closed round* is a round whose folded `state.Status` is `"closed"` (after `round.closed`) or whose factory folder contains a regular file `state/closed`;
- *the last resume time* is the `at` timestamp of the last `round.resume` event in `board/events.jsonl` while `state.Status` is `"open"`, or absent when no `round.resume` event exists;
- *waiting age* from a timestamp `since` to the current clock `now` is the non-negative whole minute count `max(0, floor((now - since) / 1 minute))`;
- *a refusal* is an exit with status `1` and an error message on standard error; *a wrong call* is an exit with status `2` and usage on standard error, matching `event-log` R10.

<!-- assumed: three Attention checks from 0.3.1 (a finding without an owner, a log time going backward or into the future, and a Feature cell naming a missing worktree) are not ported because stage 1 prevents them at write time (design-go-runtime.md §7). The remaining twelve checks stay, and log verification under Attention is added (design-go-runtime.md §5). -->
<!-- assumed: a factory folder with team.tsv and no board/events.jsonl yet is a valid round with zero events, not an error, so freshly initialized factories can be inspected with factory status and factory view. Markdown boards (board/STATUS.md and item boards) are never read as a fallback. -->
<!-- assumed: when board/events.jsonl contains corrupt lines or a trailing cut line, factory status still exits 0, folds all valid lines so agents, locks, disk, checks, and readable items remain visible, and reports the log problem under Attention naming factory log verify (design-go-runtime.md §5). An OS-level read error on an existing board/events.jsonl is a refusal (exit 1). -->
<!-- assumed: the quiet-commit Attention check applies to open items that have left phase queued (once work has started on the item) when the round is not held, comparing the worktree HEAD commit time against the latest event timestamp of that item (any event with item equal to the item's id, or a question.answered for a question of that item). -->
<!-- assumed: in status --json format 1, item holder and waiting_for are empty strings "" when there is no open step or nothing waited on, matching status.py on empty cells and view.py's table rendering. -->
<!-- assumed: factory view reads each factory folder in-process using the Go status reader rather than spawning a Python status.py subprocess. A folder without team.tsv or whose read fails or times out renders as a broken ("not read") panel and an {"folder", "error"} entry in /status.json. -->

## Requirements

### R1 Reading the round from the event log

**User Story:** As an operator or tool reading a round, I want `factory status` to compute the round state from `board/events.jsonl` without touching the factory folder, so that status never depends on parsed Markdown.

#### Acceptance Criteria

1. `R1.AC1` WHEN `factory status` runs on a factory folder, the system SHALL compute items, phases, open steps, review rounds, questions, paused state, and last events solely from `board/events.jsonl` through the state function of `event-log`.
   - Acceptance check: with `board/STATUS.md` missing or holding conflicting items and questions, `factory status --json` matches the events in `board/events.jsonl` and ignores `board/STATUS.md` and item board files.
2. `R1.AC2` WHEN `board/events.jsonl` does not exist or is empty in a factory folder, `factory status` SHALL exit 0 and report zero items, zero open questions, zero events, `paused_since` as `null`, and no log error under Attention.
   - Acceptance check: in a factory folder with `team.tsv` and `board/` but no `board/events.jsonl`, `factory status --json` exits 0 with empty `items`, `waiting.blocking`, `waiting.non_blocking`, and `events` arrays, `paused_since` equal to `null`, and no log error in `attention`.
3. `R1.AC3` WHEN `factory status` runs, the system SHALL determine `round` from the last `ROUND=` line of `factory.env` using the unquoting rule of `event-log`, falling back to the `round` of `log.opened` and then to the base name of the factory folder.
   - Acceptance check: a second `ROUND="second"` line in `factory.env` overrides an earlier `ROUND="first"` line; without `ROUND=` in `factory.env`, a log with `log.opened` uses its round; with neither, `round` is the folder's base name.
4. `R1.AC4` IF the target folder has no `team.tsv`, THEN `factory status` SHALL refuse the call (exit 1), print an error on standard error naming the folder and `team.tsv`, and print nothing on standard output.
   - Acceptance check: running `factory status --factory <dir>` and `factory status --json --factory <dir>` on a folder without `team.tsv` each exit 1 with empty stdout and stderr naming `<dir>` and `team.tsv`.
5. `R1.AC5` IF `board/events.jsonl` contains one or more invalid event lines or ends with a cut line, THEN `factory status` SHALL exit 0, fold the valid lines, and add an Attention line reporting the problem and naming `factory log verify`.
   - Acceptance check: a log with a corrupted JSON line between two valid events exits 0 from `factory status --json`, includes the valid items, and contains an `attention` line naming the bad line and `factory log verify`; a log ending with trailing bytes without a newline also exits 0 and reports the cut bytes in `attention`.
6. `R1.AC6` IF `board/events.jsonl` exists and cannot be read because of a filesystem error, THEN `factory status` SHALL refuse the call (exit 1) with an error naming `board/events.jsonl`.
   - Acceptance check: when `board/events.jsonl` is replaced by a directory, `factory status` exits 1 with stderr naming `board/events.jsonl` and empty stdout.
7. `R1.AC7` WHEN `factory status` runs with `--factory <folder>`, the system SHALL read that folder instead of the default factory folder and record its absolute path in `factory`.
   - Acceptance check: running `factory status --json --factory relative/other` from a parent directory returns the absolute path of `other`, its round, its team, its log items, and runs checks inside `other`.
8. `R1.AC8` WHEN `factory status` runs, the system SHALL take no log lock and create, modify, and remove no file in the factory folder.
   - Acceptance check: file paths, sizes, and modification times across the factory folder (including `board/`, `state/`, and `state/telemetry/`) are identical before and after `factory status` and `factory status --json`, even while another process holds `state/events.lock`.

### R2 Agents and Herdr state

**User Story:** As an operator, I want `factory status` to show each team agent's live state from Herdr without confusing agents from other factories in the same session.

#### Acceptance Criteria

1. `R2.AC1` WHEN `HERDR_ENV` is `1` and `herdr agent list` succeeds within 10 seconds, `factory status` SHALL set `herdr` to `true` and give each team agent the `agent_status` reported by Herdr when Herdr reports that agent in its recorded pane from `state/panes.tsv`, or `"unknown"` when `agent_status` is empty.
   - Acceptance check: with `HERDR_ENV=1`, `state/panes.tsv` mapping `t-orch` to `w1:p1` and `t-impl` to `w1:p3`, and fake Herdr reporting `t-orch` `working` in `w1:p1` and `t-impl` `idle` in `w1:p3`, `herdr` is `true` and those agents have statuses `"working"` and `"idle"`.
2. `R2.AC2` WHEN `herdr` is `true` and Herdr reports a team agent's name in a pane that does not match its recorded pane in `state/panes.tsv` (or the agent is absent from `state/panes.tsv`), `factory status` SHALL set its status to `"not running"`, set `taken_by_pane` to the reported pane ID, and add an Attention line naming the agent.
   - Acceptance check: with `t-rev` recorded in `w1:p4` and fake Herdr reporting `t-rev` in `w9:p9`, `t-rev` has status `"not running"`, `taken_by_pane` equal to `"w9:p9"`, text note naming `w9:p9`, and an Attention line stating another agent of the session has that name.
3. `R2.AC3` WHEN `herdr` is `true` and Herdr does not list a team agent, `factory status` SHALL set its status to `"not running"` and omit `taken_by_pane`.
   - Acceptance check: an agent present in `team.tsv` and absent from fake Herdr's list has status `"not running"` and no `taken_by_pane` key in JSON.
4. `R2.AC4` IF `HERDR_ENV` is not `1`, or `herdr agent list` fails, returns invalid JSON, or does not answer within 10 seconds, THEN `factory status` SHALL set `herdr` to `false`, set every team agent's status to `"?"`, and in text output print that Herdr is not reachable.
   - Acceptance check: with `HERDR_ENV` unset, with a failing fake Herdr, and with a hanging fake Herdr after 10 seconds on the injected clock, `herdr` is `false`, all agent statuses are `"?"`, and text output notes Herdr is not reachable; when `HERDR_ENV` is unset, fake Herdr receives zero calls.
5. `R2.AC5` WHEN a team agent running in its recorded pane has status `"blocked"`, `factory status` SHALL add an Attention line naming that agent and stating that it is blocked on a question in its pane.
   - Acceptance check: with `t-spec` reported `blocked` in its recorded pane, `attention` contains `"t-spec is blocked on a question in its pane: read it and bring it to the operator"` and text output marks `t-spec` as waiting on a question or approval in its pane.

### R3 JSON output (`factory status --json`, format 1)

**User Story:** As a downstream program (telemetry, `factory view`, or a watcher), I want `factory status --json` to preserve format 1 exactly, so that existing consumers keep working without changes.

#### Acceptance Criteria

1. `R3.AC1` WHEN `factory status --json` runs on a valid factory folder, the system SHALL print on standard output one valid JSON object with `format` equal to `1` and the exact 13 top-level keys `format`, `factory`, `round`, `at`, `herdr`, `paused_since`, `agents`, `items`, `waiting`, `resources`, `disk_free_gb`, `events`, and `attention`, and print nothing on standard error.
   - Acceptance check: parsing stdout yields a JSON object whose sorted keys equal those 13 names, `format` is `1`, and stderr is empty.
2. `R3.AC2` The system SHALL populate each element of `items` in `item.added` order with `item`, `feature`, `worktree`, `phase`, `step`, `open`, `over`, `holder`, and `waiting_for` from the folded state, setting `feature` to `<worktree>` (or `<worktree> (Walden: <feature>)` for a Walden feature distinct from `<worktree>`), `step` to the item's phase word, `phase` to the phase with open-step detail for any open step, `open` to `false` for closed phases and `true` otherwise, `over` to `true` for over phases and `false` otherwise, `holder` to the open step's holder or `""`, and `waiting_for` to the blocked reason and open question numbers joined by `"; "` or `""`.
   - Acceptance check: a log containing a feature item in `round 0` (`round0` on `design` held by `wf-reviewer` with open question 1), a revision item whose Walden feature differs from its worktree name in `integrated`, and a `dropped` item produces exact matching values for all nine fields of each item.
3. `R3.AC3` The system SHALL populate `waiting.blocking` and `waiting.non_blocking` with the open questions of the folded state ordered highest number first, each having `number` as a decimal string, `asked` as a local timestamp, `item` as a string or `null`, `audience` as `"operator"` or `"assistant"`, and `text` starting with `"for <audience>: "` followed by the question and its optional fields without HTML entity escaping.
   - Acceptance check: open blocking question 2 (with item `A`, options, recommended, reason, risk, waiting) and open non-blocking question 1 (without item, with default) appear in `waiting.blocking` and `waiting.non_blocking` with string numbers `"2"` and `"1"`, local timestamps, `item` `"A"` and `null`, matching audiences, and complete unescaped `text` starting with `"for operator: "` or `"for assistant: "`; an answered question does not appear.
4. `R3.AC4` WHILE the round is held (`state.Status` is `"held"`), `factory status` SHALL set `paused_since` to the local timestamp of the last `round.hold` event.
   - Acceptance check: after `round.hold`, `paused_since` equals the hold event's local `YYYY-MM-DD HH:MM`.
5. `R3.AC5` The system SHALL populate `events` with up to the last 5 status-log events of the round in log order, each having `at` as a local timestamp and `text` as `"<actor>: <summary>"` without HTML entity escaping.
   - Acceptance check: a log with 7 status-log events plus a `signal` and an item `note` produces 5 entries in `events` corresponding to the last 5 status-log events, excluding the `signal` and item `note`, with local `at` and unescaped `<actor>: <summary>`.
6. `R3.AC6` The system SHALL serialize empty lists for `agents`, `items`, `waiting.blocking`, `waiting.non_blocking`, `resources`, `events`, and `attention` as `[]`, never `null`.
   - Acceptance check: in an empty factory with no agents, no events, no locks, and no attention lines, every one of those seven fields decodes as a JSON array of length 0.
7. `R3.AC7` The system SHALL set `at` to the current clock time as a local timestamp and `disk_free_gb` to the factory filesystem's free bytes divided by `1e9` rounded to one decimal place.
   - Acceptance check: with an injected clock and zone, `at` matches the formatted clock time and `disk_free_gb` is a positive number rounded to at most one decimal place.
8. `R3.AC8` WHILE the round is not held (`state.Status` is not `"held"`), `factory status` SHALL set `paused_since` to `null`.
   - Acceptance check: before any `round.hold`, after `round.resume`, and after `round.closed`, `paused_since` is `null`.

### R4 Text output, audience filtering, pending assistant hand-offs, `serve:` line, and telemetry lag line

**User Story:** As an operator or assistant inspecting the factory in a terminal, I want readable status text, audience filtering with `--for`, an immediate read-only view of pending assistant hand-offs when returning after a wait, a `serve:` line saying whether `factory serve` runs (with or without telemetry), and the telemetry lag line when telemetry is enabled.

#### Acceptance Criteria

1. `R4.AC1` WHEN `factory status` runs without `--json`, the system SHALL print the sections `== Agents (<at>)`, `== Items (<total>, <open> open)`, `== Waiting on the operator: <blocking> blocking, <non-blocking> non-blocking`, `== Exclusive resources (shared by every factory on this machine)`, `== Last events`, and, when Attention is non-empty, `== Attention` with each line prefixed by `  ! ` in the exact same order as `--json`'s `attention`.
   - Acceptance check: running `factory status` and `factory status --json` on the same factory produces matching agent lines with status notes (`(free)`, blocked, taken pane), matching item counts and lines, matching blocking question list, matching resource lines (or `none in use`), matching last events, and identical Attention messages in the same order.
2. `R4.AC2` WHEN `--for operator` or `--for assistant` is given, `factory status` SHALL restrict `waiting.blocking`, `waiting.non_blocking`, and the Waiting on the operator heading counts and list to open questions whose `audience` equals the given value, while Attention still evaluates all open blocking questions.
   - Acceptance check: with one open blocking question for `operator`, one open blocking question for `assistant`, and one open non-blocking question for `operator`, `--for assistant` (both text and `--json`) shows 1 blocking and 0 non-blocking, `--for operator` shows 1 blocking and 1 non-blocking, and when zero agents work with `--for assistant` while only an operator question blocks, Attention still reports the blocking question.
3. `R4.AC3` IF `--for` is given a value other than `operator` or `assistant`, or given without a value, THEN `factory status` SHALL treat the call as a wrong call (exit 2) and print usage on standard error.
   - Acceptance check: `factory status --for nobody` and `factory status --for` each exit 2 with usage on stderr and empty stdout.
4. `R4.AC4` WHILE telemetry is enabled, WHEN `factory status` runs without `--json`, the system SHALL print one line starting with `telemetry:` giving the unexported bytes of `state/telemetry/events.jsonl` past the offset in `cursors.json`, whether the daemon holds `state/telemetry/daemon.lock` (with `daemon.pid` when running), and the time and outcome from `state/telemetry/last.json` (or that no export has run yet).
   - Acceptance check: with `OTEL_EXPORTER_OTLP_ENDPOINT` set, a 300-byte spool with cursor offset 100 and a failed `last.json` prints `telemetry: 200 bytes not exported, daemon not running, last export <time> failed (<detail>)`; with an active lock on `daemon.lock`, valid `daemon.pid`, offset 300, and `ok: true` in `last.json`, it prints `0 bytes not exported`, `daemon running (pid <pid>)`, and `last export <time> ok`; with no `last.json`, it prints `no export has run yet`.
5. `R4.AC5` WHILE telemetry is disabled, WHEN `factory status` runs without `--json`, the system SHALL print no line starting with `telemetry:`.
   - Acceptance check: with `OTEL_EXPORTER_OTLP_ENDPOINT` unset and with `OTEL_SDK_DISABLED=true`, text output contains no `telemetry:` line.
6. `R4.AC6` IF files under `state/telemetry/` are missing or contain malformed data while telemetry is enabled, THEN `factory status` SHALL exit 0, print the `telemetry:` line with what it could read, and leave `state/telemetry/` untouched.
   - Acceptance check: with `state/telemetry/` missing and with invalid JSON in `cursors.json` and `last.json`, `factory status` exits 0, prints a `telemetry:` line (with `0 bytes not exported` or `last export cannot be read`), and creates or alters no file under `state/telemetry/`.
7. `R4.AC7` WHEN `factory status --json` runs, the system SHALL print the exact 13 format 1 keys with no telemetry, serve, or pending-assistant key added, whether telemetry is enabled or disabled, whether `factory serve` is running or not, and whether `--for` is omitted, `operator`, or `assistant`.
   - Acceptance check: with `OTEL_EXPORTER_OTLP_ENDPOINT` set and with it unset, with `state/serve.lock` held and unlocked, and with `--for` omitted, `operator`, and `assistant` (including open merge requests and blocking assistant questions), `factory status --json` outputs the exact same 13 keys and `format` 1.
8. `R4.AC8` WHEN `factory status` runs without `--json` (whether telemetry is enabled or disabled), the system SHALL probe `state/serve.lock` strictly read-only without creating `state/` or `state/serve.lock` and print one line starting with `serve:` reporting `serve: running (pid <pid>)` when a process holds `state/serve.lock` (using the positive decimal PID from `state/serve.pid`, or `unknown` if missing, unreadable, or malformed), `serve: not running` when `state/serve.lock` does not exist or is not locked, or `serve: state cannot be read` when `state/serve.lock` exists and cannot be opened or probed.
   - Acceptance check: with telemetry disabled and again with telemetry enabled, `factory status` text output prints `serve: not running` when no process holds `state/serve.lock` (leaving `state/` untouched), prints `serve: running (pid <pid>)` when `state/serve.lock` is held with valid `state/serve.pid`, prints `serve: running (pid unknown)` when `state/serve.lock` is held with missing or malformed `state/serve.pid`, and prints `serve: state cannot be read` when `state/serve.lock` is unreadable, while creating, modifying, and removing no file in the factory folder.
9. `R4.AC9` WHILE the round is open and not closed, WHEN `factory status --for assistant` runs without `--json`, the system SHALL print an immediate `== Pending for assistant` section after `== Waiting on the operator` containing one entry per open merge request `(item, repo)` (ordered by item order, then first request sequence ascending, then repository name ascending) showing the item, repository, first open request sequence and local timestamp, waiting age in whole minutes from that first request, and the latest requested 7-character head commit and 7-character integration base commit to recheck, keeping the first open request sequence and timestamp across subsequent `merge.requested` refreshes for that `(item, repo)`.
   - Acceptance check: with a non-dropped item (in phase `ready`) having two repositories (`app` requested earlier and refreshed with both a newer `commit` and a newer `against` commit, and `api` requested at the current clock time), `factory status --for assistant` prints two merge entries under `== Pending for assistant`, where `app` keeps its first `#seq`, first local timestamp, and waiting age from that first request while showing both latest 7-character head and integration base commits, and `api` appears immediately with waiting age `0 min`.
10. `R4.AC10` WHILE the round is open and not closed, WHEN `merge.done` for `(item, repo)`, `item.assigned` for `item`, or `item.dropped` for `item` is recorded in `board/events.jsonl` and `factory status --for assistant` runs without `--json`, the system SHALL omit the ended or cancelled merge request occurrence from `== Pending for assistant`, keeping any other repository of the same item whose merge request remains open and treating a later `merge.requested` after reassignment as a new occurrence with its own first sequence and timestamp.
    - Acceptance check: appending `merge.done` for `app` removes `app` while keeping `api` visible; appending `item.assigned` removes the old occurrence and a subsequent `merge.requested` displays the new `#seq` and local timestamp; appending `item.dropped` removes all open merge requests for that item.
11. `R4.AC11` WHILE the round is open and not closed, WHEN `factory status --for assistant` runs without `--json`, the system SHALL print in `== Pending for assistant` one concise entry per unanswered blocking question whose `audience` is `assistant` (excluding answered questions, non-blocking questions, and operator-audience questions), ordered by question number ascending, showing the question number, item when present, asked local timestamp, and waiting age in whole minutes without repeating the full question body or duplicating the question under `== Waiting on the operator`.
    - Acceptance check: with one item-scoped open blocking assistant question asked earlier, one round-level (`item: null`) open blocking assistant question asked at the current clock time, one answered blocking assistant question, one open non-blocking assistant question, and one open blocking operator question, `== Pending for assistant` shows only the two open blocking assistant questions in ascending number order (including the item-scoped question with its item and elapsed age and the round-level question with no item and `0 min` immediately, without repeating their full bodies), `== Waiting on the operator` still lists each once, and appending `question.answered` removes the answered question from both sections.
12. `R4.AC12` WHILE the round is open and not closed, WHEN a `note` is appended to `board/events.jsonl` or the assistant consumes events with `factory wait` or `factory inbox`, repeated runs of `factory status --for assistant` without `--json` (including in a new process, with or without `checks/*.status.sh` product checks) SHALL continue to display every open merge request and unanswered blocking assistant question without creating, modifying, or removing any file in the factory folder (including `board/events.jsonl`, `state/cursors/`, `state/notifications.log`, and `state/serve-watch.json`) and without sending any notification or Herdr prompt.
    - Acceptance check: after consuming `factory wait` and appending a `note`, running `factory status --for assistant` twice and in a fresh subprocess produces the same `== Pending for assistant` entries both without `checks/` scripts and with a `checks/*.status.sh` product check (whose output still appears under `== Attention`), while file bytes and modification times across `board/events.jsonl` and `state/cursors/` stay identical and zero notifications or Herdr prompts occur.
13. `R4.AC13` WHILE the round is held (`state.Status` is `"held"`) or closed (`state.Status` is `"closed"` or `state/closed` exists as a regular file), WHEN `factory status --for assistant` runs without `--json`, the system SHALL print `== Pending for assistant` with a non-actionable closed line when the round is closed (taking precedence when both `state.Status` is `"held"` and regular file `state/closed` exist) or a non-actionable paused line when the round is held and not closed, with zero open merge request or blocking question action entries and without printing `  none`.
    - Acceptance check: with an open merge request and an unanswered blocking assistant question in the log, `factory status --for assistant` prints the paused line (and never `  none` or action lines) after `round.hold`, and prints the closed line (and never `  none`, the paused line, or action lines) after `round.closed`, when regular file `state/closed` exists on an open log, and when both `round.hold` and regular file `state/closed` exist.
14. `R4.AC14` WHILE the round is open and not closed after a `round.resume` event, WHEN `factory status --for assistant` runs without `--json`, the system SHALL print both the original waiting age and the fresh post-resume waiting age from the last `round.resume` timestamp for each pending entry whose first request or asked timestamp is strictly earlier than that `round.resume`, and only the single waiting age for each pending entry opened at or after that `round.resume`.
    - Acceptance check: for a merge request and blocking assistant question opened before a 90-minute `round.hold` and `round.resume`, `factory status --for assistant` 4 minutes after resume prints both the original age (at least 94 min) and `4 min since resume`, whereas a merge request opened 1 minute after resume prints only `3 min` with no post-resume age.
15. `R4.AC15` WHEN `factory status` runs without `--json` and either omits `--for` or passes `--for operator`, the system SHALL omit `== Pending for assistant` from standard output.
    - Acceptance check: on a factory with an open merge request and an unanswered blocking assistant question, `factory status` and `factory status --for operator` produce no `== Pending for assistant` heading or entries.
16. `R4.AC16` WHEN `factory status --for assistant` prints `== Pending for assistant` with long item identifiers or repository names, the system SHALL keep every line of `== Pending for assistant` within 80 display columns (placing item and repository on separate lines before cutting an overlong single name with `…`) while keeping the first request sequence, local timestamp, waiting age, post-resume age, latest 7-character head commit, latest 7-character integration base commit, and question number untruncated.
    - Acceptance check: with a long item ID and a long repository name (including a 90-character repository name), every line in `== Pending for assistant` has at most 80 characters while `#seq`, local timestamp, waiting age, post-resume age, both 7-character commits, and question number all appear in full.
17. `R4.AC17` WHILE the round is open and not closed with zero open merge requests and zero unanswered blocking assistant questions, WHEN `factory status --for assistant` runs without `--json`, the system SHALL print `== Pending for assistant` followed by `  none`.
    - Acceptance check: on an open round with no events or where all merge requests are done and all blocking assistant questions are answered (even when non-blocking or operator questions remain open), `factory status --for assistant` prints `== Pending for assistant` followed by `  none`.

### R5 Exclusive resources and disk checks

**User Story:** As an operator, I want `factory status` to report held locks, dirty resources, worktrees moving under locks, hung locks, and low disk space.

#### Acceptance Criteria

1. `R5.AC1` The system SHALL locate the lock folder from `LOCK_DIR` in `factory.env` (expanding a leading `~` to `$HOME`), or else `$XDG_STATE_HOME/agentic-factory/locks`, or else `$HOME/.local/state/agentic-factory/locks`.
   - Acceptance check: a lock placed in the folder named by `LOCK_DIR` (including one using `~/...`) is reported; without `LOCK_DIR`, a lock in `$XDG_STATE_HOME/agentic-factory/locks` is reported; without either, `$HOME/.local/state/agentic-factory/locks` is read.
2. `R5.AC2` WHEN `<name>.lock` exists in the lock folder without a matching `<name>.dirty`, `factory status` SHALL report it in `resources` as `{"name": <name>, "state": "held", "by": <"this factory"|"another factory">, "owner": <owner>}` sorted by name before dirty resources, using `"(unsigned)"` if `owner` cannot be read and `"this factory"` if `owner` contains the factory path (absolute or symlink-resolved).
   - Acceptance check: held locks `e2e` (owner containing the factory path), `db` (owner containing another path), and `unsigned` (missing `owner` file) appear in sorted order `db`, `e2e`, `unsigned` with `"another factory"`, `"this factory"`, and `"(unsigned)"`.
3. `R5.AC3` WHEN `<name>.dirty` exists in the lock folder, `factory status` SHALL report `<name>` in `resources` as `{"name": <name>, "state": "dirty", "mark": <first line>}` (and not as `"held"` even if `<name>.lock` also exists) and add an Attention line naming `<name>`, `--recover`, and `--clear`.
   - Acceptance check: with both `stack.lock` and `stack.dirty`, `resources` contains one `dirty` entry for `stack` with its mark and no `held` entry, and `attention` reports `stack was left dirty`.
4. `R5.AC4` WHEN a held lock has a `root` resolving to this factory, its holder PID is alive, and the worktree in `<name>.lock/head` has a git `HEAD` different from the recorded commit, `factory status` SHALL add an Attention line naming the relative worktree path (or full path if outside the factory), both 7-character commits, and `<name>`.
   - Acceptance check: with a live PID, `root` pointing to the factory, and `head` recording `HEAD~1` of a worktree, `attention` names the worktree, both 7-character hashes, and the resource; with `root` pointing to another factory, with a dead PID, or when `HEAD` matches, no such Attention line is added.
5. `R5.AC5` WHEN a held lock's `owner` line carries a UTC timestamp (`YYYY-MM-DDTHH:MM:SSZ` or `YYYY-MM-DDTHH:MM:SS`) that is at least `FACTORY_LOCK_STALE_MIN` minutes before the current clock (default 15, disabled when `0`), `factory status` SHALL add an Attention line naming the resource, the elapsed whole minutes, and the PID.
   - Acceptance check: with `FACTORY_LOCK_STALE_MIN=15`, a lock held for 20 minutes raises `"<name> has been held for 20 minutes (pid <pid>): check whether the command is hung"`, a lock held for 5 minutes and an unsigned lock raise nothing, and `FACTORY_LOCK_STALE_MIN=0` disables the warning.
6. `R5.AC6` WHEN the filesystem free space of the factory folder is strictly less than `FACTORY_LOW_DISK_GB` gigabytes (default 20, disabled when `0`), `factory status` SHALL add an Attention line reporting the free gigabytes.
   - Acceptance check: with `FACTORY_LOW_DISK_GB=1000000000`, `attention` contains `"only <N> GB free on disk: builds fail when it fills up"`; with `FACTORY_LOW_DISK_GB=0`, no low-disk line appears.
7. `R5.AC7` IF `FACTORY_LOW_DISK_GB` or `FACTORY_LOCK_STALE_MIN` is set to a non-empty value that is not a non-negative integer, or `FACTORY_CHECK_SECONDS` is set to a non-empty value that is not a positive integer, THEN `factory status` SHALL refuse the call (exit 1) with an error naming the variable and print nothing on standard output.
   - Acceptance check: setting `FACTORY_LOW_DISK_GB=abc`, `FACTORY_LOCK_STALE_MIN=-1`, or `FACTORY_CHECK_SECONDS=0` each exit 1 with empty stdout and stderr naming the offending variable.

### R6 Item and round Attention checks

**User Story:** As an operator, I want `factory status` to flag commits after a review verdict, repeated failing review rounds, quiet commits, paused rounds, and stalled teams.

#### Acceptance Criteria

1. `R6.AC1` WHEN an item is in phase `ready` or `integrated` and has a code-review verdict, `factory status` SHALL check every existing worktree of the item against the last code-review verdict's `commits`, adding an Attention line if the worktree's repository is absent from the verdict or if its git `HEAD` does not match the verdict's commit.
   - Acceptance check: for a `ready` item with two worktrees `app` and `api`, a verdict matching both raises nothing; committing in `app` raises an Attention line naming the item, `app`, and both 7-character hashes; a delta verdict at the new commit clears it; a verdict omitting `api` raises `"<item>: the last review names no commit of api"`; a verdict naming an additional repository whose worktree does not exist raises nothing; the same check runs in phase `integrated`.
2. `R6.AC2` WHEN an item is in phase `ready` or `integrated` with only `round 0` rounds (or no review rounds), or is in any phase other than `ready` or `integrated`, `factory status` SHALL add no post-review commit-mismatch Attention line for that item.
   - Acceptance check: a `ready` item whose code review matches HEAD followed by a `round 0` on another hash raises no mismatch; an item in phase `review` with a new commit after its last review raises no mismatch.
3. `R6.AC3` WHEN an open item's last 3 or more consecutive `review.round` events (including `round 0` and later rounds) each have `blocker + major > 0`, `factory status` SHALL add an Attention line naming the item and the streak count; a round with zero blockers and zero majors resets the streak.
   - Acceptance check: two consecutive rounds with a blocker or major raise nothing; a third (mixing `round 0` and `review`) raises `"<item>: the last 3 rounds each found a blocker or a major: check what the fixes assume before another fix"`; a subsequent clean round clears it.
4. `R6.AC4` WHILE the round is not held, WHEN an open item whose phase is not `queued` has an existing worktree whose git `HEAD` commit time is strictly after the timestamp of the last event of that item and at least 15 minutes before the current clock, `factory status` SHALL add an Attention line naming the item, repository, short hash, local commit `HH:MM`, and elapsed minutes.
   - Acceptance check: for an item in `implementation` whose last event was 40 minutes ago, a commit 20 minutes ago raises the quiet-commit Attention line; a commit 5 minutes ago raises nothing; an item still in `queued` raises nothing; a `ready` item raises nothing; appending an event for the item after the commit clears it.
5. `R6.AC5` WHILE the round is held (`paused_since` is not `null`), `factory status` SHALL add an Attention line stating that the factory is paused since `paused_since`, without adding quiet-commit (`R6.AC4`) or stalled-factory (`R6.AC6`) lines.
   - Acceptance check: after `round.hold`, `attention` contains `"the factory is paused since <paused_since>"` and neither quiet-commit nor stalled-factory lines; after `round.resume`, the paused line disappears and both checks apply again.
6. `R6.AC6` WHILE the round is not held, `herdr` is `true`, zero agents of this factory have status `"working"`, and at least one item is open, `factory status` SHALL add an Attention line stating either how many blocking questions wait on the operator (when at least one blocking question is open) or that nobody is working with open items and nothing waiting on the operator (when zero blocking questions are open).
   - Acceptance check: with `herdr` true, all agents `idle` or `not running`, and one open item, `attention` reports the stalled orchestrator when zero blocking questions exist, and reports the blocking question count when one blocking question exists; with one agent `working` or zero open items, neither line appears.

### R7 Factory status checks (`checks/*.status.sh`)

**User Story:** As a product maintainer, I want `factory status` to run product-specific `checks/*.status.sh` scripts safely with strict time, output, and signal bounds.

#### Acceptance Criteria

1. `R7.AC1` WHEN `checks/` exists in the factory folder, `factory status` SHALL execute each non-hidden regular file matching `*.status.sh` in lexical order using `bash`, with working directory equal to the factory folder, `ROOT` set to the absolute factory path, inherited caller environment, and empty stdin, appending each non-empty cleaned output line to Attention as `<name>: <line>`.
   - Acceptance check: checks `alpha.status.sh` and `beta.status.sh` run in that order, observe `ROOT` and `pwd` equal to the factory path and a custom caller env variable, skip empty lines, and a silent check adds no Attention line.
2. `R7.AC2` WHEN a status check outputs control characters, tabs, non-UTF-8 bytes, lines over 300 characters, or more than 20 non-empty lines, `factory status` SHALL strip control characters, convert tabs to spaces, replace invalid UTF-8 with the replacement character, cut lines at 299 characters plus `…`, keep the first 20 non-empty lines, and append a line stating how many more lines were omitted.
   - Acceptance check: ANSI escape sequences and BEL are stripped, invalid bytes become replacement characters without error, a 400-character line becomes 299 characters plus `…`, and 25 lines produce 20 lines plus `"<name>: and 5 more line(s), which are not shown..."`.
3. `R7.AC3` IF a status check exceeds `FACTORY_CHECK_SECONDS` seconds (default 10) or writes more than 65,536 bytes across stdout and stderr, THEN `factory status` SHALL kill the check's process group, append an Attention line stating why it was stopped, continue running later checks, and exit 0.
   - Acceptance check: a check sleeping past `FACTORY_CHECK_SECONDS=1` has its child process killed and is reported under Attention while a subsequent check still runs; an infinite-output check is stopped at 64 KB long before its timeout and reported under Attention.
4. `R7.AC4` IF a status check exits with a non-zero status without hitting a limit, THEN `factory status` SHALL keep what it printed on stdout, append an Attention line naming its exit code and the first non-empty cleaned stderr line (cut at 120 characters), and exit 0.
   - Acceptance check: a check that prints one stdout line, writes `"no such tool"` to stderr, and exits 3 produces both the stdout Attention line and `"<name>: this check of the factory ended with status 3 (no such tool)..."`.
5. `R7.AC5` IF a status check leaves a background process holding stdout or stderr open after the check exits, THEN `factory status` SHALL finish reading once the check exits without waiting for that child and show what the check printed before exiting.
   - Acceptance check: a check that backgrounds a long sleep, prints one line, and exits returns well before `FACTORY_CHECK_SECONDS`, shows the printed line, and does not report the check as timed out.
6. `R7.AC6` IF `checks/<name>.status.sh` is a directory or a broken symlink, THEN `factory status` SHALL append an Attention line stating it is not a file and did not run.
   - Acceptance check: a directory `folder.status.sh` and broken symlink `link.status.sh` each produce a `"not a file"` Attention line.
7. `R7.AC7` IF `factory status` receives `SIGTERM`, `SIGHUP`, or `SIGINT` while a status check is running, THEN `factory status` SHALL kill the running check's process group before exiting.
   - Acceptance check: sending `SIGTERM` to `factory status` while a slow check and its child process run terminates both `factory status` and the check's child process.
8. `R7.AC8` WHEN a status check exits with status 0, `factory status` SHALL ignore everything the check wrote to standard error.
   - Acceptance check: a check that writes `"a warning"` to stderr and exits 0 produces no Attention line.
9. `R7.AC9` WHEN `checks/` contains hidden files starting with `.` or delivery checks ending with `.delivery.sh`, `factory status` SHALL skip them without executing them.
   - Acceptance check: `.hidden.status.sh` and `gate.delivery.sh` are never executed and produce no Attention lines.

### R8 Browser view server (`factory view`) lifecycle, arguments, and caching

**User Story:** As an operator watching one or more factories, I want `factory view` to serve a local auto-refreshing browser page that caches readings briefly and shuts down cleanly on signals.

#### Acceptance Criteria

1. `R8.AC1` WHEN `factory view` starts with one or more resolved factory folders, the system SHALL deduplicate folders by canonical path keeping first-seen order (with `--factory <dir>` first if given, else the binary's parent factory folder if the binary sits in `<dir>/bin/` with `<dir>/team.tsv`, followed by positional `<factory-dir>` arguments), listen on `127.0.0.1:<port>` (default `4780`, `0` for any free port), and print on standard output `view: http://127.0.0.1:<actual-port>/  (<N> factory folder(s), read again every <every> s; Ctrl-C stops it)`.
   - Acceptance check: starting `factory view --port 0` from a factory's `bin/` with an extra folder and a symlink to the first folder prints `(2 factory folder(s), read again every 20 s; Ctrl-C stops it)` and listens on `127.0.0.1` at the printed port.
2. `R8.AC2` IF no factory folder is resolved, or `--port` is not an integer in `0..65535`, or `--every` is not a positive integer, or an unknown option is passed, THEN `factory view` SHALL exit 2 with usage on standard error and bind no socket.
   - Acceptance check: running `factory view --port 0` from outside a factory folder with no arguments, `--port eighty`, `--port 70000`, `--every 0`, and `--listen 0.0.0.0` each exit 2 with stderr naming the error.
3. `R8.AC3` WHEN `--every` is given as `1`, `factory view` SHALL clamp the refresh interval to `2` seconds (default `20`).
   - Acceptance check: `factory view --port 0 --every 1` prints `read again every 2 s` and renders `data-every="2"`; `--every 7` prints `read again every 7 s` and renders `data-every="7"`.
4. `R8.AC4` IF `127.0.0.1:<port>` is already in use or cannot be bound, THEN `factory view` SHALL refuse the call (exit 1) with an error naming the port, `127.0.0.1`, and `--port`.
   - Acceptance check: starting a second `factory view` on an occupied port exits 1 with stderr naming the port, `127.0.0.1`, and suggesting `--port` or `0`.
5. `R8.AC5` WHEN `factory view` receives `SIGINT`, `SIGTERM`, or `SIGHUP`, the system SHALL close its listener and exit 0.
   - Acceptance check: sending `SIGTERM` to a running `factory view` exits 0 and frees the port so a new `factory view` can bind the same port immediately.
6. `R8.AC6` WHERE `--open` is given, `factory view` SHALL invoke the system browser opener with the bound URL once listening starts.
   - Acceptance check: with an injected opener in tests, `--open` calls it once with `http://127.0.0.1:<port>/`.
7. `R8.AC7` WHILE the cached reading is not older than `FACTORY_VIEW_KEEP` seconds (default `5`; `0` disables caching), WHEN an HTTP request arrives at `factory view`, the system SHALL reuse the cached reading without re-reading any factory folder.
   - Acceptance check: with an injected clock and counting folder reader, two requests 2 seconds apart invoke the reader once.
8. `R8.AC8` IF reading one factory folder fails (missing `team.tsv`, read error, or timeout after `FACTORY_VIEW_SECONDS` seconds, default `120`), THEN `factory view` SHALL still return HTTP 200 for `/` and `/status.json`, recording `{"folder": <path>, "error": <reason>}` for that folder and showing all other folders normally.
   - Acceptance check: with one valid factory, one plain directory without `team.tsv`, and one folder whose injected reader fails or times out, `/status.json` returns 200 with `data` for the valid factory and `error` for the other two, and `/` renders the valid factory plus `not read` panels for the failed ones.
9. `R8.AC9` WHEN `factory view` starts without `--open`, the system SHALL invoke no browser opener.
   - Acceptance check: with an injected opener in tests, omitting `--open` results in zero opener calls.
10. `R8.AC10` WHEN an HTTP request arrives at `factory view` after more than `FACTORY_VIEW_KEEP` seconds have elapsed since the last reading (or when `FACTORY_VIEW_KEEP` is `0`), the system SHALL read all factory folders again.
   - Acceptance check: advancing the injected clock by 6 seconds causes the next request to invoke the reader a second time, and with `FACTORY_VIEW_KEEP=0` every request invokes the reader.

### R9 Browser view HTTP security and read-only guarantees

**User Story:** As an operator running `factory view` on my workstation, I want the page to answer only local requests, never execute board content as HTML or script, and never modify any file.

#### Acceptance Criteria

1. `R9.AC1` WHEN an HTTP request carries a `Host` header other than `127.0.0.1:<port>` or `localhost:<port>`, `factory view` SHALL reply `403 Forbidden` with `Content-Type: text/plain; charset=utf-8` and disclose no factory content.
   - Acceptance check: requests to `/` and `/status.json` with `Host: factory.example:<port>` or `Host: 127.0.0.1:1` return 403 and their bodies contain no round name or factory data; `Host: localhost:<port>` returns 200.
2. `R9.AC2` WHEN an HTTP request uses a method other than `GET` or `HEAD`, `factory view` SHALL reply `405 Method Not Allowed`.
   - Acceptance check: `POST`, `PUT`, `PATCH`, `DELETE`, and `OPTIONS` requests to `/` and `/status.json` return 405.
3. `R9.AC3` WHEN a `HEAD` request arrives for `/` or `/status.json` with an allowed `Host`, `factory view` SHALL reply `200 OK` with the same headers (including `Content-Length`) as `GET` and zero body bytes.
   - Acceptance check: reading raw bytes after `\r\n\r\n` from a `HEAD /` response yields 0 bytes while `Content-Length` matches the `GET /` body length.
4. `R9.AC4` WHEN a request targets any path other than `/` or `/status.json` (ignoring query parameters), `factory view` SHALL reply `404 Not Found` and serve no file from disk.
   - Acceptance check: `/board/STATUS.md` and `/../factory.env` return 404; `/?anything=1` returns 200.
5. `R9.AC5` The system SHALL include on every HTTP response `Cache-Control: no-store`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, and `Content-Security-Policy` with `default-src 'none'`, `connect-src 'self'`, `img-src data:`, `base-uri 'none'`, `form-action 'none'`, `frame-ancestors 'none'`, and `sha256-...` digests matching the exact inline `<style>` and `<script>` bytes of the page, without exposing Go or Python runtime identifiers in `Server`.
   - Acceptance check: parsing headers and body of `GET /` verifies every security header and confirms the SHA-256 digests of the page's `<style>` and `<script>` content match the CSP header byte for byte.
6. `R9.AC6` The system SHALL HTML-escape every value derived from factory data or errors so that no markup or script from a log, round name, folder path, or check output can execute or alter the DOM.
   - Acceptance check: with `<script>alert(1)</script>`, `<b>bold</b>`, `<i>italic</i>`, `"quotes"`, and `&` embedded in a round name, question, item phase, and event, the page contains their escaped forms, contains no `<script>alert(1)`, and contains exactly one `<script` element (its own refresh script).
7. `R9.AC7` WHEN `factory view` serves requests to `/` and `/status.json`, the system SHALL create, modify, and remove no file in any factory folder.
   - Acceptance check: checksums of all files in the factory folder are identical before and after serving `/`, `/status.json`, `HEAD`, `POST`, `403`, and `404` requests.

### R10 Browser view content (`/` and `/status.json`)

**User Story:** As an operator, I want the browser page to highlight blocking questions, attention alerts, item progress, agent states, locks, and recent events across all my factories at a glance.

#### Acceptance Criteria

1. `R10.AC1` WHEN `GET /status.json` succeeds, `factory view` SHALL return `200 OK`, `Content-Type: application/json`, and a JSON array with one entry per folder in order, each containing `folder` and either `data` (format 1) or `error`.
   - Acceptance check: `/status.json` for two valid factories and one non-factory returns a 3-element JSON array whose entries have keys `["data", "folder"]`, `["data", "folder"]`, and `["error", "folder"]` with matching `data.format == 1`.
2. `R10.AC2` WHEN `GET /` succeeds, `factory view` SHALL return `200 OK`, `Content-Type: text/html; charset=utf-8`, `<html lang="en" data-every="<every>">`, a `<noscript><meta http-equiv="refresh" content="<every>"></noscript>`, a hidden `#stale` alert, and a `<title>` prefixed with `(<N>) ` when total blocking questions > 0, `(!) ` when blocking is 0 and total attention plus broken folders > 0, or no prefix otherwise, listing all factory names joined by ` · `.
   - Acceptance check: pages with 2 blocking questions, with 0 blocking questions and 1 attention/error, and with 0 blocking and 0 attention/errors render titles starting with `(2) `, `(!) `, and no prefix respectively, joining multi-factory names with ` · `.
3. `R10.AC3` The system SHALL render each factory panel with its state class and lampword by priority (`is-broken`/`not read`, `is-waiting`/`waiting on you`, `is-attention`/`attention`, `is-paused`/`paused`, `is-working`/`working`, `is-quiet`/`quiet`), counts bar (blocking, attention, open/total items, working or `?`/total agents), `~`-shortened folder path for paths inside `$HOME`, paused and Herdr-unreachable notes for paused or Herdr-unreachable factories, and sections for Waiting on you, Attention, Items, Agents (with `working`/`blocked`/`free`/`off` classes and `taken_by_pane` note), Exclusive resources (held and dirty), Last events (time shown without year `MM-DD HH:MM`), and collapsible `<details>` for any non-blocking questions.
   - Acceptance check: rendering panels covering all six states produces the expected CSS classes, lampwords, counts, `~` path shortening, agent state labels, resource badges, event `<time>` without year, and `<details>` section for non-blocking questions.
4. `R10.AC4` The system SHALL format each question's waiting age between `asked` and `at` as `<m> min` for 0 to 59 minutes, `<h> h <m> min` for 1 to 23 hours, `<d> d <h> h` for 24 hours or more, omitting the age for missing, invalid, or post-reading `asked` values.
   - Acceptance check: pairs at 0 min, 59 min, 60 min, 23 h 59 min, 24 h, 2 d 4 h (across a month boundary), future `asked`, empty `asked`, and non-time `asked` produce `0 min`, `59 min`, `1 h 0 min`, `23 h 59 min`, `1 d 0 h`, `2 d 4 h`, and omitted ages respectively.
5. `R10.AC5` The system SHALL sort items in each panel with non-over items first ordered nearest to delivery (`integrated`, `ready`, `review`, `implementation`, `round 0`, `spec`, `reproduction`, `preparation`, `queued`, unknown) and over items second (`dropped`, `done`, `merged`, `delivered`), preserving board order within the same step, rendering `?` for an unknown step and stripping the step prefix and leading separators from `phase` for the Detail column.
   - Acceptance check: items spanning all phases plus an unknown phase render in delivery-proximity order with `open`/`held`/`over` row classes, `?` for the unknown step, and stripped detail text.

### R11 Command-line consistency and help

**User Story:** As an agent or operator, I want `factory status` and `factory view` to follow the binary's command-line conventions and appear in its help.

#### Acceptance Criteria

1. `R11.AC1` WHEN `factory status --help`, `factory status -h`, `factory view --help`, or `factory view -h` runs, the system SHALL print its usage and options on standard output and exit 0 without reading or changing the factory folder.
   - Acceptance check: all four invocations exit 0, print `usage: factory ...` on stdout, print nothing on stderr, and leave the factory folder unchanged.
2. `R11.AC2` The system SHALL list `status` and `view` in `factory --help` and in `factory help <role>` for every role (`orchestrator`, `spec`, `implementer`, `reviewer`, `tester`, `assistant`), each with a valid example, and allow any caller (with or without a pane or role) to run both commands.
   - Acceptance check: `factory --help` and `factory help <role>` for all six roles list `status` and `view` with valid examples, and running `factory status` from an agent pane, a foreign pane, or without a pane succeeds without requiring a specific role.

## Non-Functional Requirements

- `NFR1` Standard library only and portability: the Go implementation uses only the Go standard library (`go.mod` has no `require`), passes `gofmt -l .`, `go vet ./...`, and `go test ./...` on both Linux and macOS. Bridged by all criteria and CI checks.
- `NFR2` Fast, deterministic tests: tests control time, Herdr responses, browser opening, and view folder readers via dependency injection and never sleep for whole seconds. Bridged by `R2.AC4`, `R5.AC5`, `R6.AC4`, `R8.AC6`, `R8.AC7`, and `R8.AC8`.
- `NFR3` Strictly read-only: neither `factory status` nor `factory view` acquires `state/events.lock` or creates, edits, or removes any file in any factory folder, including `state/serve.lock`, `state/telemetry/`, `state/cursors/`, `state/notifications.log`, and `state/serve-watch.json`. Bridged by `R1.AC8`, `R4.AC6`, `R4.AC8`, `R4.AC12`, and `R9.AC7`.
- `NFR4` Bounded execution: Herdr calls time out at 10 seconds, each status check is bounded by `FACTORY_CHECK_SECONDS` (default 10s) and 65,536 bytes with full process-group termination on timeout, byte limit, or signal, and each factory read in `factory view` is bounded by `FACTORY_VIEW_SECONDS` (default 120s). Bridged by `R2.AC4`, `R7.AC3`, `R7.AC5`, `R7.AC7`, and `R8.AC8`.
- `NFR5` Local-only browser security: `factory view` binds only to `127.0.0.1`, enforces `Host` matching, answers only `GET`/`HEAD` on `/` and `/status.json`, emits strict CSP and no-sniff/no-store/no-referrer headers, and HTML-escapes all dynamic content. Bridged by `R8.AC1`, `R9.AC1` through `R9.AC6`.

## Constraints And Dependencies

- `C1` Depends on `event-log`, `factory-commands`, and `board-views` already on the base branch: `factory status` uses `event-log`'s log reader, verifier, and state fold, integrates into `factory`'s command table and exit-code rules (`0` OK, `1` refusal, `2` wrong call), and uses `internal/herdr` for Herdr calls.
- `C2` `factory status --json` format 1 (its 13 keys, their names, and their types) is a public contract reserved to the operator and must not be broken (`R3.AC1` through `R3.AC8`, `R4.AC7`).
- `C3` The read-only round-state and factory-folder reader built for `factory status` is exposed as a reusable internal Go package so sibling stage 2 features (`factory-metrics`, `factory-checks`, and `factory-close`) read the folded log, `factory.env`, `team.tsv`, `state/panes.tsv`, and locks through one package.
- `C4` Existing scripts (`scripts/status.py`, `scripts/view.py`), their Bash tests (`tests/status.test.sh`, `tests/view.test.sh`), templates, roles, and docs are not removed or repointed in this feature (that work belongs to item E); `tests/lint.sh` and all existing Go tests continue to pass.
- `C5` No private paths, host names, LAN addresses, vendor names, or local factory script references appear in any tracked file.
- `C6` Open merge request semantics (`R4.AC9`, `R4.AC10`) are shared with `internal/serve/watch.go` through a pure projection below both `internal/status` and `internal/serve` (avoiding any reverse import from `status` to `serve`), while preserving `factory-serve` R4 deduplication and alert policy unchanged.

## Out Of Scope

- Removing `scripts/status.py`, `scripts/view.py`, `tests/status.test.sh`, and `tests/view.test.sh`, and updating `scripts/factory-init.sh`, `tests/lint.sh`, roles, `SKILL.md`, `README.md`, and `references/` to point at `bin/factory` (item E).
- `factory metrics` (item B), `factory approve`/`preflight`/`validate-ci` (item C), and `factory close` (item D).
- Implementing stage-3 and stage-4 runtime commands (`factory-lock`, `factory-worktree`, `factory-agents`, `factory-setup`, `otel-core-and-exporter`, `factory-metrics-and-lifecycle`, `factory-costs`).
- Parsing `board/STATUS.md` or item Markdown boards as a fallback for 0.3.1 factory folders that have no `board/events.jsonl`.
- Changing the 13 keys, names, or types of `status --json` format 1, or adding telemetry, serve, or pending-assistant fields to `--json`.
- Listening on any address other than `127.0.0.1` in `factory view`, or adding interactive controls/mutations or pending-assistant panels to the browser page.
- Turning `factory status --for assistant` into a notification or prompting mechanism, moving any cursor in `state/cursors/`, or automatically routing, assigning, approving, or merging items.
- Changing `factory-serve` alert thresholds or deduplication, or changing `factory-wait` cursor or watch behavior.
- Porting the three 0.3.1 Attention checks already prevented at write time by stage 1 (finding without owner, clock drift in typed Markdown logs, Feature cell naming a missing worktree).
