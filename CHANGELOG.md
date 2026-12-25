# Changelog

The versions of the skill, newest first. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the numbers follow [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

Before 1.0.0 a minor version can change the templates and the scripts of a factory. A factory keeps the scripts it was created with: `scripts/factory init <factory-dir> --update-scripts` gives it the ones of the installed skill.

## [Unreleased]

## [0.11.0-rc.1] - 2026-12-25

A release candidate for 0.11.0. The stable version is still 0.10.0. `main` does not have the candidate: install it from the tag `v0.11.0-rc.1`. Before you do, read "Install the skill" in [README.md](README.md), which says what going back to 0.10.0 does not undo, and "Not yet checked" below.

### Added

- The page of `bin/factory view` begins each factory with Progress. It gives how many items are integrated, delivered and left. An item is left until it is integrated, delivered, reported or dropped. Progress also shows the round steps, the open blocking questions and who answers them, who works, which background commands hold a resource, and what is known to hold up the end. The rows of Items add the tasks that are checked off. None of this needs telemetry.
- Progress shows how long each open step has taken, and keeps recorded waits apart. When a step is not held up and at least three comparable earlier steps lasted longer, it also gives the middle and the whole range of their remaining time, with their number. The range says what the earlier steps took. It is not a promise.
- The page computes no estimate for the whole project and never adds up the step ranges. A project estimate comes only from a dated note of the assistant, in one of the forms of the running guide, "Progress". Without one the page says that the total cannot be estimated.
- `factory status` and the page of `factory view` have a section Health, read from the event log: who has the next move and for how long, what each item last produced, its fixes after round 0 and after a code review, its open findings, the integration and the round step closed last. `status --json` does not have Health.
- `factory pending` prints what is still open for its caller: the open moves, what was settled before the caller saw it, the hand-offs with no confirmed arrival, and whether a wait runs. It changes nothing. The running guide, the skill, the plan template and the orchestrator role say how to come back to a round after a lost session, and how to find out whether a CLI wakes its chat.
- `factory agents commands <name> [--old <address>]` writes the full command for a person (watch, release, or look and end) into a private file for the Core of the round, and prints only its path.
- Instructions for workers in the Herdr window: the arrangement, what changes the terminal of a worker and how to undo it, both releases, and the way back to work.
- `factory agents up --dry-run` and `factory agents add <name> --dry-run` show each skill file that a row of the team gives, and mark with `!` what needs a look. `factory agents skill <path>...` says for a skill file whether its author or your settings hide it.
- Ten engineering principles, adapted from pstack, one short text each. A role reads the one that fits the decision in front of it, and records what it changed.

### Changed

- **Only the assistant starts workers, and only in an open round.** A registered worker can no longer start a team or add a worker. A closed round refuses `agents up`, `agents add` and a start of the service.
- The setup interview lists the technologies in use, the ones that the items propose, and the engineering needs. You say whether each proposed technology and skill is required, allowed or declined, and the assignments carry your choice.
- Agents compare each specification and maintenance result with what was asked and list the differences, look for an existing solution before they build a new part, and have requirements or maintenance proposals with a listed risk or a doubt read by the reviewer before approval or before building.
- The spec agent plans thin results that somebody can observe, uses standard clients and existing tools to observe them, and weighs each new test harness and what the proofs of an item cost together.
- A review finding that goes back to an earlier one says so, and `status` names the open ones. Before the next correction, an agent that corrected nothing says why the defect came back. A repeated blocker or major is left only on an answer of the operator. The rule that counted review rounds is gone.
- Refusals, `agents list`, `status`, the page, `wait` and `serve` say why a worker is refused (kept, lost, replaced or unverified) and what a person does next. `wait` reports a kept worker once and measures it again after its release. `serve` warns once and raises no stall alert for it. A prompt that was not sent says so, with the command that sends it after the release.
- A lock folder that cannot be listed, and a worktree whose `HEAD` cannot be read, are reported as unknown in the status and the page instead of looking like nothing to report.
- A version can end in `-rc.N`. The `factory` command and the checks of the repository keep the whole version.
- **Telemetry sends nothing without the operator's yes.** A yes is the line `- **Telemetry:** on, <collector>, <capture mode>` under `## Goal` of `PLAN.md`, in that form, and the lines of `factory.env` for the collector and for `full` capture. This holds on this machine too: an endpoint alone, in `factory.env` or in a shell, no longer makes a team, a service, a worker's command, `telemetry export`, `telemetry daemon` or `close` send anything. In a round in progress, record the answer before the next start. `init` writes no yes in a new round, whatever template or product it comes from.
- **A start stores the choice it runs with** in `state/telemetry-choice/`, and nothing later sends more than it. `agents up`, `agents add` and `serve` refuse a choice that the records do not allow, a start with another choice while a worker or the service runs, and a start in a closed round. `agents up --dry-run` prints the choice, the plan's answer and the stored choice.
- **`close` sends only what the export command would send.** When it skips the final export, it says why in one line and, where writing a yes is enough, how to send. To send more than the round ran with, the operator asks to open the round again: the running guide, section 11, has the steps.

### Not yet checked

These checks remain before a stable version:

- The first screen of Progress, the responsive layout of Progress and Health, the keyboard and the automatic refresh of the page have not been verified in an isolated browser.
- On macOS, the run with the Go race detector and the run with a restricted `PATH` have not been made.

An offline comparison with 0.10.0 measured what the command line does, not how well a model follows the new guidance.

## [0.10.0] - 2026-12-21

### Added

- An [offline comparison protocol](.agents/skills/verify-factory/benchmark.md), a fixed 48-command scratch CLI workload, and synthetic pi and Claude Code session fixtures. The driver records command outcomes, output bytes, Core calls, build identity, and cleanup. The protocol requires interleaved runs and wrapper controls for timing comparisons. It does not measure live model usage or replace application acceptance checks.
- Startup regression tests cover the retained per-launch subscriptions. An offline comparison rejected a round-wide startup stream. The comparison covers early events, readiness rechecks, foreign launch collisions, and partial recovery after disconnection. No startup stream replacement is enabled.
- A [Core 0.1.23 feasibility note](tests/core-native.md) and disposable tests explain why child waits do not replace the board cursor, and template messages do not replace system role arguments. The factory keeps its current parent policy, board wait, and CLI role options.

### Changed

- `wait` and `serve` share free-spell, working-step, resume, and deadline rules. They retain separate membership, thresholds, reports, alerts, and persisted state. Both reuse unchanged board observations instead of repeating derived scans. The 200 ms board check and fresh actor-locked delivery remain in place.
- Prompt-sending commands and validated team batches reuse a checked Core control connection within one command. Origin checks, capability checks, per-action worker verification, cancellation bounds, and separate event streams remain required. Offline reports still make no Core calls.
- Generated rounds keep full independent first review and exact-head readiness checks, but shorten review reports. Reviewer context is reused only for consecutive known same-item work. A switch, a return after another item, or unknown history requires fresh context. A delta with missing or ambiguous history falls back to full review in the same step.
- Recovery guidance distinguishes product reproduction from authorized standalone read-only diagnostics. Diagnostics require a separate worktree, diagnostic-only scope, and a checked revision. A free reviewer handles reproduction first, otherwise a free eligible implementer. No tester substitutes for either role. Recovery preserves active workers and accounts for existing results once, without treating diagnostic reports as product readiness or delivery.
- Round instructions use one assignment per hand-off and one read of the current board, without duplicate context or name lookups. Role, ownership, and pre-hand-off status checks remain required. The plan includes a private, canonical per-agent temporary directory recipe for tool shells. It does not change the running agent CLI's environment.
- New rounds use Herdr Core through `hc connect`. Each worker has a persistent local terminal. The factory checks the launch before it sends work, reads a screen, or stops a worker. Use `bin/factory agents send` and `bin/factory agents read`. No graphical session is required.
- `wait` and `serve` follow Core events. A failed watch leaves the board available. Operator alerts use local desktop tools or the bell. A blocking operator question triggers one immediate alert, separate from the later age alert.
- Finish TUI rounds with their original binary. A round with legacy registrations refuses a binary refresh and keeps its worktrees. Historical reports still work offline. Review product template changes before the next round.

### Fixed

- A worker no longer gets a second prompt when `wait` or `inbox` reads an event before its sender checks delivery. A partial read of an approval and its answers still leaves the unread events eligible for a prompt.
- Closed-round status now prefixes retained unfinished-work, blocking-question, and pause diagnostics with `round closed:` instead of advising an orchestrator prompt or a resume. Pause timestamps remain visible, including when a held round closes. Pending assistant output uses the same closure observation.
- `close` no longer waits for inherited stdout EOF when a descendant of a telemetry stop or export helper keeps stdout open. Startup and close helpers use one bounded process runner. Helper timeout, cancellation, process-group cleanup, shutdown order, and caller diagnostics remain intact.

## [0.9.0] - 2026-12-14

### Added

- `bin/factory costs --by <item|phase|role|model|all>` for read-only, offline cost breakdowns with independent reconciliation per dimension, separate `(mixed)` and unattributed groups, session coverage counts, and factual notes when `board/events.jsonl` or `team.tsv` is absent, empty, or unreadable, while keeping default `bin/factory costs` output unchanged.
- `bin/factory tools` for a read-only, offline Markdown report of pi and Claude Code tool calls, consecutive same-kind repeats, failures, timeouts, and summed versus interval-merged durations from `agent.tool_call` metadata (`factory.cmd.kind` and `error.type`), with no per-tool cost estimates and no raw tool content.
- `bin/factory rework` for a read-only, offline Markdown report that separates first-pass work, round 0 fixes, code-review fixes, follow-up review, round work, unclassified item work, and mixed sessions from ordered `board/events.jsonl` step intervals, with two-way reconciliation against `bin/factory costs`.
- Project-local `.agents/skills/verify-factory/` verification skill and `verify-factory.sh` helper to build, identify, isolate, drive, and clean up the worktree `factory` CLI in a throwaway scratch round with a fake Herdr and a throwaway product.

### Changed

- Telemetry cost attribution for `factory.cost.usd` now exports mixed Claude Code sessions that span more than one item, or both item work and round work, on a separate `factory.cost.attribution=mixed` series without `factory.item.id` instead of charging the session total to the last response's item. Unambiguous single-item and pure-round sessions keep their existing series. When a session reopens and stays on the same item, its new positive increase stays on that item. When a reopened session becomes mixed across items or with round work, earlier exported points stay unchanged and only the new positive increase goes to the `factory.cost.attribution=mixed` series. `sessions.ReadAttributed` provides cursor-free offline attribution.
- `bin/factory status --for assistant` now prints a read-only `== Pending for assistant` plain-text section listing open local merge requests and unanswered blocking assistant questions with waiting ages. Each merge keeps the first request sequence and time across refreshes while showing the latest head and base commits to recheck, and entries distinguish original age from time since resume while suppressing action lines when the round is held or closed. Default `bin/factory status`, `--for operator`, `status --json` format 1, and `bin/factory view` remain unchanged.
- `bin/factory costs --by <dimensions>` now prints an outside-the-table signed rounding-difference line (`displayed total minus sum of displayed known values`) whenever a breakdown table's displayed known token or cost values do not add to its displayed `Total`. It omits zero differences, keeps `?` excluded rather than converting it to `0.00`, and leaves default `bin/factory costs` without `--by` unchanged. `internal/costs` exports shared exact-decimal rounding helpers for reuse.
- `bin/factory rework` now prints an outside-the-table signed rounding-difference line whenever displayed known values differ from their displayed total. It checks tokens and known cost vertically in `## By category`, checks the seven category columns horizontally against `Known cost (est.)` on each row of `## By item` (including `Total`), and checks all eight cost columns vertically against the `Total` row. The formatter reuses the `internal/costs` exact-decimal helpers, omits zero differences, keeps `?` excluded, and preserves reconciliation with `bin/factory costs --by item`.
- Updated `.agents/skills/verify-factory/` and `verify-factory.sh` to cover pending hand-offs, `serve` watches (including delayed agent startup and `EmptyResponse` isolation), cost breakdowns, rework and tool reports, and loopback OTLP telemetry export when `OTEL_SDK_DISABLED=true` is set in the caller shell.

### Fixed

- Fixed a startup monitoring race in `bin/factory serve` where agents started by `bin/factory agents up` or `bin/factory agents add` while `serve` was already running could be skipped for stall alerts if the first `herdr agent get` ran before `herdr agent start` finished. `bin/factory serve` now retries initial `agent not found` answers with bounded exponential backoff over a 3-minute startup window and clears stale free spells when a row is removed from `state/panes.tsv` or changes pane, while keeping existing Herdr failure isolation without automatic reconnection.

## [0.8.0] - 2026-12-12

### Added

- A round step `verify` for the final verify, alongside `integration` and `test`. It renders `board/step@verify.md` for `bin/factory show --step verify`, accepts release-branch commits descending from `_integration` `HEAD`, and wakes the assistant's `bin/factory wait` when `verify` closes. Updated `assets/factory/roles/orchestrator.md` for `--step verify`.

### Changed

- `bin/factory serve` now supports `--detach` and `--stop`. `bin/factory agents up` starts `bin/factory serve --detach` instead of `bin/factory telemetry daemon`, whether telemetry is enabled or disabled. `bin/factory close` stops `serve` in both modes, and `bin/factory status` reports whether `serve` is running in plain text output while keeping `--json` format 1 unchanged. Updated `SKILL.md`, `references/running.md`, `README.md`, and `assets/factory/PLAN.md` to document the `serve` lifecycle.
- Removed the retired `scripts/telemetry_*.py` exemption from `tests/lint.sh` and `tests/lint.test.sh`, and aligned the `script-event-hooks` and `otel-docs-and-integration-tests` specifications with the 0.7.0 Go runtime.
- Documented three operational lessons in `references/integration-and-delivery.md`, `assets/factory/PLAN.md`, `references/running.md`, and `references/lessons.md`: run a dry verify of every feature on a full-history clone before the release branch, measure the final verify duration from that run instead of copying older estimates, and ask the operator for overnight defaults on foreseeable reserved decisions before leaving. Logged the repository-wide guard lesson for `event-log` in `.walden/lessons.md`.

### Fixed

- `bin/factory wait` now synchronizes agent status-change handling with a per-answer handshake and arms stall deadlines before the next tick (`internal/wait/run.go`). The synchronization prevents a spurious extra `herdr agent wait` call after terminal status changes (`blocked` or moved-pane `gone`) and fixes the cold-process race in the wait tests.

## [0.7.0] - 2026-12-12

### Added

- Go OpenTelemetry core and exporter (`internal/telemetry`) with `bin/factory telemetry export` (and `--final`) and `bin/factory telemetry status`, using only the Go standard library. When `OTEL_EXPORTER_OTLP_ENDPOINT` is set, it exports OTLP/HTTP JSON with secret redaction, attribute caps, derived lock and code metrics, trace roots, and `telemetry.sdk.language` set to `go`.
- Agent session reader for pi and Claude Code, shell command analyzer, failure diagnostics, and session span exporter in `bin/factory` (`internal/telemetry/sessions`), reading item attribution from `board/events.jsonl` and sharing session discovery and usage reading with `bin/factory costs`.
- Go telemetry lifecycle exporter and daemon commands (`bin/factory telemetry daemon`, `bin/factory telemetry stop`, and `bin/factory telemetry sample`) in `internal/telemetry/lifecycle`. Event-derived gauges, `item.phase` spans, and board logs read `board/events.jsonl` directly with exact event timestamps instead of 1-minute Markdown sampling. Live machine gauges and `factory.attention` logs read `internal/status` in-process.
- Go worktree commit discovery (`factory.git.commit` logs and `factory.code.*` counters) in `internal/telemetry/commits`, and in-process `round.closed` log emission from `bin/factory close`.
- `bin/factory costs`, with `--since`, to report per-agent pi and Claude Code session usage, token totals, compactions, and estimated cost as Markdown without Python.
- Foreground `bin/factory serve`, combining the OpenTelemetry export loop with operator watches for stalled agents, blocking questions, and open merge requests.
- Go template-contract and end-to-end telemetry round proofs (`internal/cli/telemetry_formats_test.go`, `internal/cli/telemetry_round_test.go`) and an offline OTLP parity proof comparing the 0.6.0 Python exporter and the Go exporter (`internal/cli/telemetry_parity_test.go` with committed baseline fixtures).

### Changed

- Telemetry sent to an OpenTelemetry collector keeps the 0.6.0 catalog and contract with three decided changes. First, `telemetry.sdk.language` is now `go` instead of `python`. Second, event-derived gauges (`factory.items`, `factory.questions.blocking`, `factory.questions.non_blocking`), `item.phase` spans, and board logs take the exact timestamps of `board/events.jsonl` instead of 1-minute sampling. Third, in `full` capture, `operator.question.text` carries the question alone and `operator.decision.text` on answered questions carries the answer alone from `board/events.jsonl`, instead of the rendered Markdown lines of `board/STATUS.md` (bare decisions remain unchanged).
- Switched `bin/factory agents up`, `bin/factory close`, `SKILL.md`, `README.md`, `references/`, and `assets/factory/` to `bin/factory telemetry` and `bin/factory costs`. The runtime no longer requires Python.
- `install.sh` now supports commits with no tracked files under `scripts/`, creating `scripts/` when building `cmd/factory` and refusing only when both `scripts` and `cmd/factory` are absent.
- `bin/factory` reads its telemetry and CLI version directly from embedded `SKILL.md` via `skill.go`. `CONTRIBUTING.md` drops Python 3.9 from runtime portability and documents that embedded `SKILL.md` and `internal/telemetry` hold the release version.
- `tests/lint.sh` reads the eight telemetry settings from `internal/telemetry/config.go`, checks `bin/factory telemetry` subcommands and options against `--help`, and handles trees with no tracked files under `scripts/`. `tests/lint.test.sh` exercises those checks, `tests/formats.test.sh` drops the superseded Python telemetry checks and validates `bin/factory telemetry` commands, and `tests/servers.test.sh` drops `tests/mock-collector.py`.
- Expanded the retired-script catalog of `factory init` to all 32 stage-2, stage-3, and stage-4 removed scripts so product folders referencing any of them are refused.
- Documented three operational rules in `references/running.md`, `references/integration-and-delivery.md`, `assets/factory/PLAN.md`, and `references/lessons.md`: keep assistant questions in messages instead of blocking dialogs while items are in flight, run cross-platform CI on a draft pull request before the final verify, and restrict `CHANGELOG.md` edits to the release item in rounds that release. Logged the concurrency-order lesson for `factory-lock` in `.walden/lessons.md`.
- Pinned `actions/checkout` (`v7.0.1`) and `actions/setup-go` (`v7.1.0`) by commit SHA in `.github/workflows/validate-walden.yml` to match `.github/workflows/tests.yml`.

### Removed

- All 17 Python telemetry and session-cost scripts: `scripts/telemetry.py`, the 15 `scripts/telemetry_*.py` modules, and `scripts/session-costs.py`.
- Their 7 legacy test files: `tests/telemetry.test.sh`, `tests/sessions.test.sh`, `tests/lifecycle.test.sh`, `tests/hooks.test.sh`, `tests/session-costs.test.sh`, `tests/telemetry-round.test.sh`, and `tests/mock-collector.py`.

## [0.6.0] - 2026-12-11

### Added

- `bin/factory lock`, with `--timeout`, `--run-timeout`, `--poll`, `--recover`, and `--clear`. It watches the lock folder with `inotify` on Linux and `kqueue` on macOS for prompt hand-overs, with `--poll` as the fallback. It shares the on-disk lock protocol with 0.5.0 `scripts/with-lock.sh` and runs pre and post hooks in one Bash shell. When telemetry is enabled, it writes `lock.run` and `lock.incident` records to the telemetry spool.
- `bin/factory worktree`, with `main`, `add`, `integration`, and `list`, and `bin/factory notify`. `bin/factory notify` delivers notifications through Herdr, the desktop, or the terminal bell and supports `FACTORY_NOTIFY_SILENT=1` for tests. When telemetry is enabled, it writes `operator.notify` records to the telemetry spool. `bin/factory lock` uses the same notifier when a lock turns dirty.
- `bin/factory agents`, with `up`, `add`, `remove`, `list`, and `kinds`. It manages mixed teams of pi and Claude Code agents in Herdr, filters skills per row of `team.tsv`, and writes `state/panes.tsv` atomically. When telemetry is enabled, it writes `agent.lifecycle` records to the telemetry spool and starts `bin/telemetry.py --daemon` on `up`.
- `factory init`, which creates round folders and manages product folders with `--new-product`, `--product`, `--update-product`, `--as-it-is`, `--with-open-rounds`, and `--update-scripts`. It adopts rounds and individual files with `--from`, `--take`, and `--update`. It refuses product files that name removed skill scripts, and copies its own executable into `bin/factory` without Go.
- `bin/factory delivery merged`, an assistant command that records `delivery.merged` in `board/events.jsonl` with `<head>` and optional `--outcome`, `--link`, `--text`, or `--file`. It moves every `integrated` item to `delivered` so `bin/factory close` marks those worktrees as no longer needed. It refuses when no item has phase `integrated`.

### Changed

- `.github/workflows/tests.yml` installs pinned `shellcheck` v0.12.0 from the release archives and verifies its SHA-256 checksum on both Linux and macOS runners. It no longer depends on Homebrew on macOS or the preinstalled Linux package.
- `install.sh` now includes `skill.go` in its post-install notice of uncommitted changes that were not installed from `HEAD`.
- The roles, templates, `SKILL.md`, `README.md`, and `references/` now use `bin/factory` and `scripts/factory init` instead of the removed scripts. `tests/lint.sh` and the surviving test suites check and run those commands. `bin/factory status`, `bin/factory close`, and `scripts/telemetry.py` name `bin/factory` and `factory init` in their messages.
- `bin/factory preflight` recognizes the skill repository when a worktree tracks `SKILL.md` and files under `cmd/factory/`. It keeps recognition of `scripts/factory-init.sh` for older trees.
- `scripts/telemetry_commands.py` classifies `bin/factory wait` as `wait` and `bin/factory lock` as `lock` under `factory.cmd.kind`. It keeps the same kinds for `wait.py` and `with-lock.sh`.

### Removed

- The eight replaced scripts: `scripts/with-lock.sh`, `scripts/worktree.sh`, `scripts/agents.py`, `scripts/factory-init.sh`, `scripts/factory-adopt.py`, `scripts/notify.sh`, `scripts/wait.py`, and `scripts/telemetry-hook.sh`.
- Their six Bash test files: `tests/with-lock.test.sh`, `tests/agents.test.sh`, `tests/init.test.sh`, `tests/adopt.test.sh`, `tests/product.test.sh`, and `tests/wait.test.sh`.

### Fixed

- `bin/factory done --step integration` now closes an open `integration` round step. Previously, the command refused it as a review step. `bin/factory review submit` still closes an open `integration` review, and `bin/factory done` still refuses `round0`, `review`, and `delta`.

## [0.5.0] - 2026-12-10

### Added

- `bin/factory status` and `bin/factory view`, which read `board/events.jsonl` directly without parsing Markdown. `bin/factory status` prints the plain text status and format 1 `--json`, supports `--for operator` and `--for assistant`, and runs bounded `checks/*.status.sh` checks. When telemetry is enabled, its plain text output shows the `telemetry:` lag line. `bin/factory view` serves the read-only local browser page and `/status.json`.
- `bin/factory metrics`, which computes the round's Markdown numbers report from `board/events.jsonl`. It calculates elapsed hours from UTC event timestamps and prints displayed timestamps in the local machine time zone.
- `bin/factory preflight` and `bin/factory validate-ci`. `bin/factory preflight` verifies that the worktree is clean, rejects forbidden local paths, checks Walden evidence for named features or `--all`, and runs `checks/*.delivery.sh`. When telemetry is enabled, it writes `delivery.preflight` spans to the telemetry spool. `bin/factory validate-ci` validates `.walden/specs` with the Walden version pinned in `.github/workflows/` or an explicit `<version>` override. When no pinned version or Go install is available, it falls back to `walden` on `PATH`.
- `bin/factory close`, with `--product` and `--remove-merged`, closes a round from `board/events.jsonl`. It keeps `RETRO.md`, `PLAN.md`, and `numbers.txt` from `bin/factory metrics` in the product folder without local machine paths. Each run checks worktrees against the event log, git state including squash merges, and live locks. With `--remove-merged` on a later run while no agent of the factory is running, the command removes previously listed worktrees. It deletes only merged item branches and keeps squash-merged and non-item branches. Closing updates `state/closed` and `.open-rounds`, and stops any running telemetry daemon. When telemetry is enabled, `bin/factory close` runs the OpenTelemetry close hooks and names running Claude Code agents with open sessions on standard error.

### Changed

- `bin/factory approve` now accepts delegated approvals from the spec agent that holds the item and takes `--feature` to pick a Walden feature. When telemetry is enabled, it writes `walden.approve` spans to the telemetry spool.
- The telemetry sampler now invokes `bin/factory status --json`. `scripts/telemetry.py`, `scripts/telemetry_daemon.py`, `scripts/factory-init.sh`, and `scripts/factory-adopt.py` now name `bin/factory` in their messages.
- The roles, templates, `SKILL.md`, `README.md`, `CONTRIBUTING.md`, `SECURITY.md`, and `references/` now use `bin/factory` for `status`, `view`, `metrics`, `approve`, `preflight`, `validate-ci`, and `close`. `tests/lint.sh` and the test suites now check and run those `bin/factory` commands instead of the removed scripts.
- Go test guards for whole-second deadlines across the specifications and test files now use one marker, `// clock-bound`.

### Removed

- The seven replaced scripts: `scripts/status.py`, `scripts/view.py`, `scripts/metrics.py`, `scripts/approve.sh`, `scripts/preflight-delivery.sh`, `scripts/validate-ci-walden.sh`, and `scripts/close.py`.
- Their six Bash test files: `tests/status.test.sh`, `tests/view.test.sh`, `tests/metrics.test.sh`, `tests/approve.test.sh`, `tests/preflight.test.sh`, and `tests/close.test.sh`.

## [0.4.0] - 2026-12-08

### Added

- A `factory` command, written in Go with the standard library only. It keeps the state of a round in a log of typed events, `board/events.jsonl`. `bin/factory log verify` checks every line of the log and says how to repair a bad one.
- Commands that write to the log: `item add`, `assign`, `done`, `blocked`, `paused`, `note`, `signal`, `review submit`, `finding leave`, `ask`, `answer`, `decide`, `drop`, `hold`, `resume`, `approve`, `merge request` and `merge done`. `bin/factory show` prints a board, and `bin/factory help <role>` lists the commands of a role. The command knows who calls it from the Herdr pane, and sends a Herdr prompt to the agent that an event is for. A refused call writes nothing and names a command to run instead.
- `bin/factory inbox` prints what is new for the caller, once. `bin/factory wait` ends when something concerns the caller, or at its time limit, which is 3600 seconds unless `--limit` says otherwise. A wait of the orchestrator also ends for an agent that is blocked or gone, or that has been free for 20 minutes with its step open. A wait of the assistant also ends for an agent that has been free for 45 minutes with its step open, for an orchestrator that has been free that long with no wait running, and for a blocking question that has been open for 30 minutes. The 20, 45 and 30 minutes are defaults: `--stall` changes the 20 and the 45, and `--question-age` the 30. An agent that is waiting gets no prompt.
- Generated boards. Each write to the log also writes `board/STATUS.md`, the board of each item and round step, and the Signals block of `RETRO.md`, in the shapes that `bin/status.py`, `bin/metrics.py` and `bin/approve.sh` read. The boards are read-only, and their first line says that they are generated. A board with text written by hand is kept as `<file>.orig-<seq>` before the generated one takes its place.

### Changed

- The skill needs Go, in the version that `go.mod` names or later, to install it, to create a factory from a clone or from an `npx skills add` copy, and to run the tests. `install.sh` builds `factory` from the commit it installs. `scripts/factory-init.sh` puts it in the `bin/` of a factory, and builds it where the skill has only the source.
- The roles, the templates of the plan and of the boards, and the references run a round through `bin/factory`. No agent edits `board/STATUS.md` or an item board. The orchestrator waits with `bin/factory wait`, and `bin/wait.py` stays as the fallback. The assistant records its answers, approvals and merges with commands. An approval that a spec agent gives by delegation still goes through `bin/approve.sh` and is not in the log. The tester closes its step like every other agent, with the counts in its text.
- `scripts/factory-init.sh <factory-dir> --update-scripts` gives an earlier factory `bin/factory`, but not the new roles and templates: its agents still write the boards by hand. It now replaces each file of `bin/` by rename, so you can run it while a script or `bin/factory wait` is running. For the factory of a product, `--update-product` merges the template changes into the files of the product.

## [0.3.1] - 2026-12-07

### Changed

- `bin/with-lock.sh` gives a busy lock to the call that has waited longest. A call that releases a lock and asks for it again waits behind the calls already waiting, and a waiting call that has ended loses its turn. When other calls wait before a call, its waiting line says how many. A factory gets the queue with `scripts/factory-init.sh <factory-dir> --update-scripts`. A factory on the same machine that is still at 0.3.0 or earlier does not join the queue and can take a lock before the calls that wait, so update every factory that shares a lock.
- The delivery has one order: the documentation, the reviewer's reading of it and its fixes, the final verify, then `bin/preflight-delivery.sh`.
- The setup interview asks whether the round releases and which files carry the version. A release is an item of the Queue from the start, and the plan template has a `Release` line.
- The integration worktree only receives merges. A specification or a fix that has to change after integration starts goes to an item, an existing one or a new one branched from the integration head. A fix for two items that do not build together is no longer committed in the integration worktree. The release branch has a worktree of its own.
- The plan template says the order of the delivery, the rule of the integration worktree, the worktree of the release branch, and the order in which waiting calls get a lock. `scripts/factory-init.sh --update-product <product-dir>` merges these changes into the plan of a product. Where the product had filled in a line that changed, it leaves conflict markers for you to resolve.

### Fixed

- The 0.3.0 entry on `bin/with-lock.sh` now says that the next call marks the resource dirty when a dead holder owed a post hook. It said only that the call removes the lock.

## [0.3.0] - 2026-12-06

### Added

- OpenTelemetry for a round, off until `OTEL_EXPORTER_OTLP_ENDPOINT` is set. `bin/telemetry.py` exports traces, logs and metrics over OTLP/HTTP with JSON, with no package and no vendor: `--once` sends the spool, `--daemon` keeps sending, `--stop`, `--status` and `--sample`. It reads the settings from the environment or from `factory.env`, redacts secrets, caps the size of every text, and moves its cursors only after a 2xx answer. `FACTORY_OTEL_CAPTURE` is `metadata` by default and `full` adds the content.
- The scripts that run a round write records for it: `bin/with-lock.sh`, `bin/approve.sh`, `bin/preflight-delivery.sh`, `bin/notify.sh`, `bin/agents.py` and `bin/close.py`, through `bin/telemetry-hook.sh`, which `bin/with-lock.sh`, `bin/approve.sh`, `bin/preflight-delivery.sh` and `bin/notify.sh` source. A record is one append to the spool, and a script never fails because of it.
- The sessions of pi and of Claude Code become one tree of spans in each trace, with `gen_ai.*` attributes: `factory.item` or `factory.round` at the root, an `agent.session` for each session file, an `agent.turn` for each response, with the `gen_ai.chat` of the model and its `agent.tool_call` spans, and `agent.compaction`. A span is in the trace of the item that the prompt, a path or the holder names, else in that of the round. `factory.scope` tells the work of an item, of the round and of the integration apart, a session links to the `herdr agent prompt` call that sent it a prompt, and `bin/telemetry.py --final`, which `bin/close.py` runs, sends the roots.
- Samples of the boards and of `bin/status.py --json`: gauges of the factory, `item.phase` spans, and logs for questions, decisions, findings, signals and what needs attention. `bin/agents.py up` starts the daemon when telemetry is enabled, `bin/close.py` stops it, and `bin/status.py` shows a `telemetry:` line with the lag of the export.
- Each item keeps the history of its phases. Samples append each change of phase to `state/telemetry/phases.jsonl`, and `factory.item.phase` on the spans of sessions and on the board logs is the phase at the time of the record, not the one the board shows at the export. A board log of an item carries the `spanId` of the `item.phase` span it happened in, when the history has a phase for that time. A finding of a review has a `review.finding.opened` and a `review.finding.closed` log, and the second has the time the finding stayed open when an earlier sample saw it open. A question answered before a sample saw it still has its `operator.question` log.
- Exports carry less about the machine and its user, and smaller texts. The folder of any user under `/home/` or `/Users/`, also in the names of session folders, and the user name as a whole word of 3 characters or more become `<user>`. The arguments and the result of a tool call are cut at 4 KB, the thinking at 2 KB and every other text at 64 KB, and a record says which attributes were cut and how long they were. Every request names the version of the skill, the SDK, the environment, the operating system and the architecture, and the base commit of the product when the factory recorded it.
- The spans of sessions say what failed and what ran. A failed tool call has `error.type`, a status message, and its exit code when it reports one. A failed or empty call of the model is an error. `agent.compaction` has its duration, the model, the conversation and the size of the context in tokens, when the session records them. A shell command has its kind in `factory.cmd.kind`, `factory.skills.loaded` names the skills an agent loaded, and a prompt that Claude Code takes while the agent works is read too.
- Telemetry covers the locks and git. A `lock.run` span names the agent, says whether the lock was contended, who held it and how the call ended, and two histograms give the time spent waiting for and holding each lock. Each new commit of a worktree that no remote has gives a `factory.git.commit` log, and three `factory.code.*` counters add up the lines and files changed. While telemetry is enabled, a `SIGINT` sent to a waiting `bin/with-lock.sh` alone ends the call.
- Metrics follow the agents while the round runs. `factory.agents` has one point per agent, with its name, role and status, `factory.disk.min_free_gb` stands next to the free disk space, and the responses of the models give `gen_ai.client.token.usage`, `gen_ai.client.operation.duration` and `factory.cost.usd`. The cost of a Claude Code session is added when the session has ended and recorded it: a session still running when `bin/close.py` first runs adds none to the export of that run. The cost is written when its agent stops, and the export of the second run carries it. `bin/close.py` names such a session (see Changed).
- Every record of an item carries `factory.item.id`: the `lock.run`, `walden.approve`, and `delivery.preflight` spans of the scripts, the `lock.incident` logs, the `item.phase` spans, and the `factory.git.commit` logs, as the spans of sessions and the logs from the boards already did. A script's `--emit` refuses a field of that name, so no field can contradict the item that the worktree gives.
- The documents and the checks: a telemetry section in `references/running.md` with the settings and the catalog of what is exported, the settings in the `factory.env` template, a line and a reserved decision in the plan template, a question in the setup interview, and lint checks that hold the documents to the code. `tests/telemetry-round.test.sh` runs one round with every source against one mock collector.

### Changed

- Questions on the board say who they are for. The template of `board/STATUS.md` and the orchestrator's role put `for operator:` or `for assistant:` after the bracket of each question line. `bin/status.py --json` gives each question an `audience` key (`null` when the line has no field), and `text` stays whole, and `bin/status.py --for operator|assistant` shows only the questions for that audience. The `--json` format stays 1.
- The code of `bin/telemetry.py` is split into modules, `bin/telemetry_*.py`, next to it. The command, its options and what it does are the same. A factory made earlier needs `scripts/factory-init.sh <factory-dir> --update-scripts` to get them. `bin/telemetry.py` alone no longer runs. It ends with one line that names the missing module, and the scripts that write records print that line on each call, without failing.
- `bin/close.py` names each Claude Code agent whose session is still open, on standard error, while telemetry is enabled. The cost of an open session is written when its agent stops, so it reaches the export of the second run, after `bin/agents.py remove` (step 6 of `SKILL.md` says so). `bin/close.py` sends nothing to the agents.
- The reviewer gets a fresh context per item. The orchestrator's role and the plan template say to reset it before a step of another item than its last one.
- A pull request merges only when every CI job has finished, as step 6 of `SKILL.md` and `references/integration-and-delivery.md` now say.
- When features ship together, the whole suite runs at integration and not in the tasks of each feature. The spec writer's role and `references/integration-and-delivery.md` say so.
- Restructured `references/interview.md` (with matching updates in `SKILL.md` and `README.md`) into four focused rounds, giving **team, harness (CLI), models, reasoning effort, and per-role skills** its own dedicated grilling round instead of burying it inside the rules-of-engagement bundle, and requiring an explicit `Agent | Role | Harness (CLI) | Model | Effort / Thinking | Skills` table before the operator's OK.

### Fixed

- `bin/with-lock.sh` keeps its limits. A `--timeout` shorter than `--poll` now ends the wait at the limit: each sleep is at most the time left, where it used to last a whole poll. At `--run-timeout` the wrapper ends the whole process group of the command, `SIGTERM` and then `SIGKILL` after 5 seconds, so a child such as `walden verify` can no longer outlive the limit and the lock. Under `--run-timeout`, a `SIGTERM`, `SIGINT`, or `SIGHUP` sent to the wrapper ends the group the same way. The limits take whole seconds. Anything else exits 2 before the lock is taken. Under `--run-timeout`, if the wrapper is killed with `SIGKILL` while processes of its command run, the lock stays held, and the next call says which process group holds it (`references/running.md` has the row). Without `--run-timeout` the wrapper keeps no record of the group, and the next call removes the lock of a dead holder, or marks the resource dirty when a post hook was owed.
- `bin/metrics.py` takes the first time an item was logged ready, not the last: an item that went back to review and was logged ready again no longer adds the rework to its hours to ready (issue #17). A ready line is the one that the template asks for, `<item> ready`: a line such as `A10 starts once A1 is ready` or `A1 not ready` is not one. `tests/metrics.test.sh` logs an item ready twice, and logs both of those lines before the real one.
- `bin/agents.py up` prints no raw `[Errno 2] ...` line when telemetry is on and `bin/telemetry.py` is missing: it prints the one line that says the daemon did not start, and the team starts. `agents.py add` and `remove` print `agents: telemetry: no bin/telemetry.py` once, not the raw error.
- `bin/view.py` serves as soon as it listens: it no longer asks a resolver for the name of `127.0.0.1`, which took 35 seconds on the macOS runners of CI. The mock collector of the tests does the same, so its checks no longer give up on macOS.
- `bin/preflight-delivery.sh` passes on the repository of the skill: where a repository tracks `scripts/factory-init.sh`, `bin/<name>` is its own name for `scripts/<name>`. Home folders and the path of the factory are refused as before.
- The `tests` workflow gives a job 60 minutes instead of 30: the suite takes about 10 on Ubuntu, and more on macOS.
- `install.sh` writes `git archive` to a temporary tar file inside its work directory instead of piping directly to `tar -x`, preventing intermittent `SIGPIPE` (`141`) failures under `set -o pipefail` with BSD `tar` on macOS.
- `bin/with-lock.sh` ignores `HUP`, `INT`, and `TERM` inside `release()`, preventing Bash 3.2 from aborting cleanup mid-`EXIT` when a second signal arrives during the post hook (which left the lock behind or left shared state un-restored).
- `tests/with-lock.test.sh` matches the running `bash`'s own localized readonly-variable error message instead of hardcoding English `"LOCK: readonly variable"`, so `tests/run.sh` passes under non-English locales (such as Italian `it_IT.UTF-8`), and uses `exec sleep 10` in the `--run-timeout` test so no orphan `sleep` process is left behind.

## [0.2.1] - 2026-12-03

### Changed

- Updated repository URLs, clone commands, CI badge, and the coding-agent install prompt in `README.md` and `SKILL.md` to `andrearaponi/walden-agentic-factory`.

## [0.2.0] - 2026-12-03

First public release. Adds persistent product factories, round closing, per-product status and delivery checks, the local browser status view, pull request comment triage, and script and role improvements from a full 7-item trial round.

### Added

- Checks of a factory's own, for what only one product needs. `bin/status.py` runs every `checks/<name>.status.sh` and puts its lines under Attention. `bin/preflight-delivery.sh` runs every `checks/<name>.delivery.sh`, which can refuse a head. A status check has 10 seconds and 64 KB of output, and a check that is not a file is said, not skipped. `checks/README.md` of a factory has the rules and two examples.
- The factory of a product: a folder that lasts from round to round. `factory-init.sh --new-product` makes one. `--product` starts a round from it: a file of its `factory/` takes the place of the template of the same path, and its hooks, checks, scripts and documents are added. `--update-product` brings in what the skill changed in a template since the product took it, with a three-way merge, in a git repository and on committed files. A skill that is older than the product merges nothing, and a round from it is refused.
- `bin/close.py` closes a round. It keeps the round's `RETRO.md`, its plan and its numbers in the factory of its product, without the paths of the machine, also when it is run again after the worktrees are gone. It lists the worktrees that are not needed any more, also after a squash, each with what git ignores in it. `--remove-merged` removes those that the run before listed, and no other. It removes none while an agent of the factory runs, none whose item the board does not have as over, none in which the holder of a lock runs, none with a folder that it could not empty, and it follows no link. A new round of a product is refused while one is open on the machine, unless it is started `--with-open-rounds`. A round takes a folder of its own, and a name that no round kept in the product has.
- `factory-init.sh --new-product <dir> --from <factory-dir>` makes the factory of a product out of the factory folder of a round: its plan, its team, and what it has of its own, with the placeholders back where the round had filled them. `--take <path>` brings one file of a round into a product, and `--take <path> --update` updates a file that the product factory already has, with atomic replacement and rollback on failure. `scripts/factory-adopt.py` does both, and only reads the folder.
- `bin/view.py` shows a factory in a page of the browser: the questions that wait on the operator and for how long, what needs attention, the items with who holds each and what it waits for, the agents, the locks and the last events. The page reads the factory again every twenty seconds and has the number of waiting questions in its title. It shows the other factories that are named too, each read with `bin/status.py --json --factory <folder>`, so one page holds every factory of a machine. It changes nothing, answers GET alone, listens on 127.0.0.1 alone, and shows what comes from a board as text.
- `bin/status.py --json` prints what the status view knows as one JSON object, for a page or another program: the agents, the items with their step, their holder and what they wait for, the questions with the time they were asked, the locks, the last events, and what needs attention. The board is read once for both, and the text view is as it was.
- A triage rubric for pull request review and bot comments in `references/integration-and-delivery.md` (`fix`, `dismiss`, `ask`), verifying every claim against the code and passing reply bodies through a file instead of interpolating comment text in a shell command.
- `bin/with-lock.sh --run-timeout <seconds>` bounds a wrapped command that can hang, sending `SIGTERM` (then `SIGKILL` after 5 s), recording a `timed-out` incident, running the post hook so the lock releases cleanly instead of turning dirty, and exiting `124`.
- `bin/status.py` warns under Attention (and in `--json`) when an exclusive lock has been held for `LOCK_STALE_MINUTES` or more (default 15 minutes, overridable via `FACTORY_LOCK_STALE_MIN`).
- Role, plan and reference updates from a full 7-item trial round (issue #5): promoted the dirty-lock rule out of `references/lessons.md` §12 after live verification; recorded confirmation of the PR description standard and reviewer fact-check; forbade unguarded `cmd | grep` pipelines without `set -o pipefail`; added a `/new` + `/name` session reset threshold for `pi` implementers; added T=0 host prerequisite checks and forbade treating skipped/incomplete live GUI runs as passing.

### Fixed

- `scripts/factory-init.sh` no longer stops halfway when the `scripts/` of the skill has a folder in it, such as the `__pycache__` that Python leaves when a script is imported. The factory was left without its scripts.
- `bin/status.py` reads `factory.env` as the shell does: when a name is set twice, the last line counts. The first one did, so `bin/status.py` and `bin/with-lock.sh` could look for the locks in two folders.

## [0.1.0] - 2026-11-30

The initial version. The skill was developed in private, over rounds on real repositories. [The lessons](references/lessons.md) keep what those rounds taught, with the evidence.

### Added

- `SKILL.md`, which the assistant reads, and the references it loads when a step needs them: the interview, the round, the agent CLIs, integration and delivery, and the lessons.
- The templates of a factory folder: the plan, the roles, the board, the retrospective, the team, and the hooks of an exclusive resource.
- The scripts that `scripts/factory-init.sh` copies into a factory: `agents.py`, `worktree.sh`, `status.py`, `approve.sh`, `wait.py`, `notify.sh`, `with-lock.sh`, `validate-ci-walden.sh`, `preflight-delivery.sh`, `metrics.py` and `session-costs.py`.
- Seven procedures taken from pstack and adapted, under their MIT licence.
- `install.sh`, which installs the committed skill for pi and for Claude Code, and replaces a copy that is already there.
- The checks of the repository, `tests/run.sh`. They run on Ubuntu and on macOS at every push.
- A prompt in [README.md](README.md), "For your coding agent", that a coding agent follows to install the skill and what it needs.

### Known limits

- The assistant has no turn of its own: what the orchestrator asks of it in the board waits for the operator's next message.
- Rounds have run with one operator, on macOS, with pi and Claude Code.
- [README.md](README.md), "What no round has tried yet", has the rest.
