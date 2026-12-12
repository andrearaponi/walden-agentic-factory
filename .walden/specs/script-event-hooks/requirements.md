---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-12T10:38:06Z
last_modified: 2026-12-12T10:38:06Z
approved_fingerprint: sha256:bb24ce710cef905c924176afa478a06d978d92cda4de865d3341a3764b3a026c
---

# Requirements Document

<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-04 -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-05, for the revision lock-and-git-telemetry -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-07, for the revision lock-queue -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-09, for the stage-2 revision readers-out -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-10, for the stage-3 revision setup-out -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-11, for the stage-4 revision go-script-event-hooks -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-12, for the revision stale-telemetry-text -->

## Introduction

The feature `otel-core-and-exporter` provides the Go telemetry core (`internal/telemetry` and `bin/factory telemetry export`), which exports factory telemetry records to an OpenTelemetry collector. This feature governs the records emitted by six commands of the factory and the git commit records scanned from factory worktrees (`R11`), together with the derived lock histograms (`R10`) and code counters (`R12`).

| Command | What it records | Record |
| --- | --- | --- |
| `bin/factory lock` | one run under an exclusive resource: waiting, holding, outcome | span `lock.run` |
| `bin/factory lock` | each line it writes to `incidents.log` | log |
| `bin/factory approve` | one approval of a Walden phase, given or refused | span `walden.approve` |
| `bin/factory preflight` | one check of a head before delivery | span `delivery.preflight` |
| `bin/factory notify` | one notification to the operator | log `operator.notify` |
| `bin/factory agents` | an agent started, failed to start, or removed | log `agent.lifecycle` |
| `bin/factory close` | the round closed; then the last export and the end of the exporter | log `round.closed` |

**Revision `lock-and-git-telemetry` (2026-12-05).** The audit of round `wf-otel-r1` (TEL-06, TEL-09) asks for two things that a backend cannot answer today. The first is who blocked a run under a lock, and whether a run waited at all. The `lock.run` span already splits the wait from the hold (`wait_ms`, `hold_ms`), but it does not name the agent that made the call, the holder it waited behind, or how the run ended. It also gives no distribution of the waits. The second is how much code each item and each agent produced, whether an agent writes files with an editor tool or with a shell command. This revision adds to `lock.run` the agent of the call, whether the lock was contended, the holder found and the outcome (`R3.AC15` to `R3.AC21`). It adds two histograms of the waits and holds of a lock (`R10`), a log `factory.git.commit` for each new commit of a worktree of the factory (`R11`), and three counters of the code those commits changed (`R12`).

**Revision `lock-timeouts` (2026-12-06).** Two limits of `with-lock.sh` did not hold, and a third option could break the lock itself. A call checked `--timeout` only after each sleep of `--poll` seconds, 30 by default: with `--timeout 1` it waited 30 seconds, and when the holder had gone by then, it took the lock and ran its command (round `wf-otel-r2`, manual test E.2). `--run-timeout` sent its signals to the command's own process only: a child of that process kept running after the call had run its post hook and released the lock (round `wf-otel-r1`: a `walden verify` ran for 24 minutes outside the lock, its parent being 1). And a `--poll` or `--timeout` that is not a whole number was not refused: `--poll 0.5` made the arithmetic of the wait fail, the call left its wait loop, ran its command while the holder still ran, and removed the holder's lock when it ended (checked on `origin/main` 383afed); `--timeout 1.5` and `--timeout nope` waited without limit. This revision adds `R13`: a call gives up after `--timeout` seconds of waiting whatever `--poll` is, `--run-timeout` and a signal end every process of the command's process group before the post hook runs, and `--poll` and `--timeout` take whole seconds only. The records of the earlier versions do not change.

The code review of the revision found one more path to the same defect (round `wf-r3`, finding 1.1). With `--run-timeout`, the command has a process group of its own, so a `SIGKILL` to the group of the call (`kill -KILL -- -<group>`, GNU `timeout -s KILL`) ends the call and its timer, and the command keeps running. The next call then finds the holder's pid gone, removes the lock as stale, and runs its command beside it. A resource with a post hook is refused as dirty, but a resource without hooks, such as the factory's `wf-suite`, is not. Before the revision the same kill ended the command, which was in the group of the call. `R13.AC12` to `R13.AC15` keep the lock while a process of that group runs.

**Revision `item-id-records` (2026-12-06).** A record of this feature that names an item goes into the trace of that item, but it does not carry the attribute `factory.item.id`, which the spans of sessions, the board logs and the points of the metrics carry. A backend that filters on that attribute finds the sessions of an item and not its runs under a lock, its approvals, its preflights, the incidents of its locks or its commits (round `wf-otel-r2`, manual test, "observations that no step asked for"). This revision adds `R14`: each of those records carries `factory.item.id` with its item, and a record of no item carries none.

**Revision `lock-queue` (2026-12-07).** `with-lock.sh` gave a busy lock to the call that tried first after the holder released it. A waiting call tried once after each sleep of `--poll` seconds, 30 by default, so a call that released the lock and asked for it again at once took it back before any call that waited. In round `wf-r3` two verifies waited 51 and 41 minutes for `wf-suite` behind a chain of five verifies run one after the other. Checked on `origin/main` 4eaf1d5: the wait loop of `scripts/with-lock.sh` tried `mkdir` of the lock after each sleep, and nothing recorded which calls waited. This revision adds `R15`: the calls that wait for a resource form one queue, shared by every factory that shares the lock folder. A released lock goes to the live call that began to wait first, a call that is gone loses its turn, and a call that asks while others wait goes behind them, also when the lock is free at that moment. `R13.AC3` now says that a call takes a free lock only at its turn. `--timeout`, `--poll`, `--run-timeout`, the guard of a holder's process group, the exit statuses and the `lock.run` records keep their meaning.

**Revision `readers-out` (stage 2, 2026-12-09).** Stage 2 removes `scripts/approve.sh`, `scripts/preflight-delivery.sh`, `scripts/close.py`, `scripts/status.py`, `scripts/metrics.py`, `scripts/view.py` and `scripts/validate-ci-walden.sh` and replaces them with commands of `bin/factory`. `bin/factory approve` and `bin/factory preflight` (`factory-checks`) keep writing the `walden.approve` (`R5`) and `delivery.preflight` (`R6`) spool spans, resolving item ownership from `board/events.jsonl`, and `bin/factory close` (`factory-close`) keeps emitting `round.closed`, stopping the daemon and running the bounded final export (`R9`).

**Revision `setup-out` (stage 3, 2026-12-10).** Stage 3 removes `scripts/with-lock.sh`, `scripts/notify.sh`, `scripts/agents.py`, `scripts/telemetry-hook.sh` (alongside `worktree.sh`, `factory-init.sh`, `factory-adopt.py`, `wait.py`, and their Bash tests `tests/with-lock.test.sh` and `tests/agents.test.sh`) and replaces them with commands of `bin/factory`. `bin/factory lock` (`factory-lock`), `bin/factory notify` (`factory-worktree`), and `bin/factory agents` (`factory-agents`) now write the `lock.run` (`R3`), `lock.incident` (`R4`), `operator.notify` (`R7`), and `agent.lifecycle` (`R8`) spool records directly in-process (without spawning `bin/telemetry.py`), resolving item ownership of `bin/factory lock` from `board/events.jsonl`, and `bin/factory lock` carries the limits (`R13`) and FIFO wait queue (`R15`). `scripts/telemetry.py` (and its modules) stays Python for metric derivation (`R10`, `R12`) and commit sampling (`R11`) until stage 4.

**Revision `go-script-event-hooks` (stage 4, 2026-12-11).** Stage 4 moves all remaining Python telemetry into Go inside `bin/factory` (`internal/telemetry`, owned by `otel-core-and-exporter`). What `script-event-hooks` owns in stage 4:
1. Eliminating the last runtime dependency on `scripts/telemetry_emit.py` (`bin/telemetry.py --emit` and `--now`): all six hooked commands (`bin/factory lock`, `bin/factory approve`, `bin/factory preflight`, `bin/factory notify`, `bin/factory agents`, and `bin/factory close`'s `round.closed` log) record their spans and logs in-process in Go without spawning `bin/telemetry.py --emit` or `--now`.
2. Porting git commit discovery (`R11`, `R14.AC2`, `state/telemetry/commits.txt`) from `scripts/telemetry_sampler.py` into Go inside `bin/factory`'s export pass, resolving worktree item ownership and single-holder attribution solely from `board/events.jsonl` (never `board/STATUS.md`), and exporting `factory.git.commit` logs alongside `otel-core-and-exporter`'s derived lock histograms (`R10`) and code counters (`R12`).
3. Deciding in this feature's design (together with `otel-core-and-exporter`'s approved design) whether hooked command records stay in `state/telemetry/events.jsonl` via `internal/spool` (Option H1) or move to `board/events.jsonl` via a registered telemetry `Source` (Option H2). That choice is left open in these requirements; what an OTLP collector receives does not change under either option.
4. Proving `R1` to `R15` in Go tests against `internal/telemetry` (`bin/factory telemetry export`) while keeping existing test suites passing.

What `script-event-hooks` leaves to `telemetry-out` (item E): switching `internal/agents/telemetry.go` from `bin/telemetry.py --daemon` to `bin/factory telemetry daemon`, switching `internal/closing/telemetry.go` from `bin/telemetry.py --stop` and `--final` to `bin/factory telemetry stop` and `bin/factory telemetry export --final`, removing `scripts/telemetry_emit.py` and the other 16 Python telemetry files and `tests/hooks.test.sh`, and revising `factory-close` and `factory-agents`.

**Revision `stale-telemetry-text` (2026-12-12).** Release 0.7.0 (`telemetry-out`) removed all 17 Python telemetry files (`scripts/telemetry*.py` and `scripts/session-costs.py`) and `tests/hooks.test.sh`, and switched `internal/agents/telemetry.go` and `internal/closing/telemetry.go` to invoke `bin/factory telemetry` directly. This revision updates the stale `bin/telemetry.py` stand-in wording and pre-removal transitional notes in `R1.AC2`, `R2.AC1`, `R9.AC1`, `R9.AC4`, `R9.AC5`, the glossary, `NFR1`, `C1`, `C2`, `C5`, `C7`, and Out Of Scope so the specification states what the 0.7.0 Go runtime does today. No runtime behaviour or OTLP payload changes.

A command that writes a record records it locally without opening a network connection and never changes its own exit status or standard output for telemetry. `bin/factory close` is the one command that runs the exporter: it exports pending records when the round closes, and stops any running exporter daemon.

In this document:

- *telemetry is enabled* and *telemetry is disabled*, *a setting*, *the spool*, *a record*, *the content* of a record, *the mock collector* and *spool record version 1* have the meanings that the requirements and the design of `otel-core-and-exporter` give them. In short: telemetry is enabled when `OTEL_EXPORTER_OTLP_ENDPOINT` is set and not empty and `OTEL_SDK_DISABLED` is not `true`; a setting is read from the environment, or else from `factory.env`, and the environment wins; the content is exported only when `FACTORY_OTEL_CAPTURE` is `full`;
- *a hooked script* (or *hooked command*) is one of `bin/factory lock`, `bin/factory notify`, `bin/factory agents`, `bin/factory approve`, `bin/factory preflight` and `bin/factory close` of a factory folder;
- *the exported span* or *the exported log* of a record is what the mock collector receives for it after `bin/factory telemetry export` (`otel-core-and-exporter`);
- *the worktree of a call* is the top folder of the git worktree that a call of `bin/factory lock` was started in, that a call of `bin/factory approve` acts on, or that `bin/factory preflight` was given;
- *the item of a worktree* `wt/<repo>/<name>` of the factory folder is the item that owns that worktree in `board/events.jsonl` (for every hooked command and for git commit discovery `R11`, never read from `board/STATUS.md`);
- *the agent of a call* is the agent whose row of `state/panes.tsv` names, as its pane, the value of `HERDR_PANE_ID` in the environment of the call; a call whose environment has no `HERDR_PANE_ID`, or whose pane no row names, has no agent;
- *the holder found by a call* of `bin/factory lock` is the call that held the lock of the resource the first time the call found the lock held by a holder that runs or has not signed its journal yet; before the revision `lock-queue` that was always the first try that failed;
- *a commit scan* is the worktree git scan run during an export cycle (`bin/factory telemetry export`) to emit `factory.git.commit` logs for new commits not yet in `state/telemetry/commits.txt`;
- *a worktree of the factory* is a folder `wt/<repo>/<name>` of the factory folder that is the top folder of a git worktree, other than `wt/<repo>/_main` and names starting with `.`;
- *a new commit* of a worktree of the factory is a commit that its `HEAD` reaches, that no remote-tracking branch of its repository reaches, and that no earlier export cycle recorded in `state/telemetry/commits.txt`, from that worktree or from another;
- *a merge commit* is a commit with more than one parent;
- *the worktree of a new commit* is the worktree of the factory whose `HEAD` reaches the commit by first parents only, or, when no worktree does, the first worktree in the order of their paths whose `HEAD` reaches it; when several reach it by first parents, the first of those in the order of their paths;
- *an export cycle* and *the cursor* have the meanings that `otel-core-and-exporter` gives them;
- *the wait* of a call of `bin/factory lock` is the time from its first try to take the lock that fails to the moment it takes the lock or gives up; *the limit of the wait* is the value of `--timeout`, in seconds, when it is greater than 0;
- *a try fails* when the lock is held, or when a live waiting call has a turn before the call's (revision `lock-queue`);
- *a waiting call* of a resource is a call of `bin/factory lock` in run mode whose wait has begun and that has not taken the lock; it is *gone* when its process no longer runs, because it gave up, was interrupted or was killed, and *live* otherwise;
- *the turn* of a waiting call is its place among the waiting calls of the resource, in the order in which their waits began; the lock *becomes the turn* of a waiting call when the lock is free and every call whose wait began before its own has taken the lock or is gone;
- *the process group of the command* is the process group in which `bin/factory lock`, given `--run-timeout`, starts its command: the command and the processes it starts, unless one of them moves to a process group of its own.

<!-- assumed: the "<1 ms" of PLAN.md, Queue row B, is the cost of the append itself: one write of one line to a local file, with no network, no lock and no fsync. Bash 3.2 has no clock finer than a second without starting a process, so building a record with times finer than a second can start one process while telemetry is enabled. While it is disabled a hook adds no process. The requirements state these properties (NFR2, NFR4) and prove that a hook sends nothing to a collector that does not answer (R2.AC6); they state no measured time for the append. -->
<!-- assumed: the attribute names `wait_ms`, `hold_ms`, `exit_code`, `timed_out`, `dirty`, `worktree`, `commit_sha` and `command` are those of PLAN.md, Queue row B; `exit_code`, `worktree` and `commit_sha` mean the same on every span of this feature. Names this feature adds take a prefix of their own area: `lock.`, `walden.`, `approve.`, `delivery.`, `notify.`, `agent.`, `close.`. -->
<!-- assumed: the text of an incident and the body of a notification can hold a command line or a message written by an agent, so they are content, exported only in `full` capture. -->
<!-- assumed (revision lock-and-git-telemetry): the audit's names `factory.lock.name`, `factory.lock.wait_ms` and `factory.lock.held_ms` already exist as `lock.resource`, `wait_ms` and `hold_ms` (R3.AC2, R3.AC5, R3.AC6), and `exit_code` as the exit status. Their names stay, so the records that a running factory already writes keep their meaning; the new names take the prefix `lock.`, as the first version decided. The audit read "no distinction between wait and hold" from round wf-otel-r1, whose hooks were not installed while it ran: its data holds no `lock.run` span at all (source: audit, section 1, "3.237 spans": agent spans only; `scripts/with-lock.sh`, `with_lock_span`). -->
<!-- assumed: Herdr gives every pane the variable `HERDR_PANE_ID`, and `bin/factory agents` records the pane of each agent in `state/panes.tsv` (checked in a pane of this factory on 2026-12-05); reading that variable adds no environment variable to the factory (C3). -->
<!-- assumed (round 0 of the design): a call that did not take the lock waited until its end, so every `lock.run` span counts in the wait histogram (R10.AC1); a lock left by a dead holder is removed without a wait, so it does not make a call contended; `wait_timeout` and `dirty` name the two ways a call ends without the lock, and a command's own 75 or 76 is a failure of the command; a signal ends a call as `interrupted` whether it came during the wait or the hold. A commit merged elsewhere belongs to the worktree whose own line of work holds it (its first parents), so an item's commits stay in its trace after they are merged into `_integration` or into another item's branch. -->
<!-- assumed (revision lock-timeouts): `--poll` and `--timeout` take whole seconds, as `--run-timeout` does: bash 3.2 has no arithmetic on fractions without a process, and no test or document of the repository passes a fraction (source: `tests/with-lock.test.sh`, `--poll 1`; `SKILL.md`, `references/`). A `--poll` of 0 is refused too: a wait that sleeps 0 seconds counts no time, and never reaches its limit. A refused value is an argument that the call refuses, so it writes no `lock.run` span (`R3.AC14`). -->
<!-- assumed (revision lock-timeouts): the wait is counted in the seconds the call slept, as today, and each sleep is the smaller of `--poll` and the time left: a call never gives up before its limit, and gives up at most the time of one try after it. `SECONDS` of bash counts whole seconds and could end a wait of 1 second at once. -->
<!-- assumed (revision lock-timeouts, finding 1.1): the guard is the lock itself (decision 26 of round `wf-r3`, option (c)): the lock records the process group of the command, and a holder counts as gone only when its pid and every process of that group are gone. A watcher process inside the group, which would end it when the call is gone (option (b)), was weighed and not taken: it costs one process per call, and it would still need this rule for the seconds it takes to end the group. Checked on a prototype, under bash 3.2.57 too. -->
<!-- assumed (revision lock-timeouts, finding 1.1): a group whose processes are left by a holder that is gone keeps the lock until they end, with no time limit: its timer died with the call. The waiting call names the group, so that the person who runs it can end it. A group number that the system gives again to an unrelated group, after the first has ended, makes the lock look held: the cost is a wait, never two holders. -->
<!-- assumed (revision lock-timeouts): the command gets a process group only with `--run-timeout`, the one mode in which the call stops it. Without `--run-timeout` the command runs in the foreground, in the process group of the call, as today: a Ctrl-C in a terminal reaches it, and nothing changes for the calls that do not ask for a limit. -->
<!-- assumed (revision item-id-records): `factory.item.id` holds the same item that gives the record its trace (`R2.AC9`, `R11.AC9`), so the attribute and the trace never disagree; the PLAN of the round names `lock.run` and `factory.git.commit`, and the other records of this feature that name an item (`walden.approve`, `delivery.preflight`, the logs of incidents) get it too, because the goal of the round is the attribute on every record of an item (source: `scripts/telemetry.py`, `emit_record`, which sets the item of every hooked record from `item-of` and adds no attribute). -->
<!-- assumed: the holder that counts is the first one found, the call that held the resource when the call arrived; a call that waits behind several holders in turn names that first one. -->
<!-- assumed (revision lock-queue): the order is the order in which waits began, as PLAN.md of round wf-r4 asks ("the live caller that has waited longest"). A call's wait begins at its first try that fails, so a call that finds the resource free and nobody waiting takes the lock at once, as today (`R15.AC5`). Two calls whose waits begin at the same moment get one order between them, and each its own turn. A call has its turn once the queue records it, the time of one try after its first try that fails; a call that arrives within that time, and finds the lock free, can take it before that call. The order of `R15.AC2` and `NFR10` holds from the moment a call has its turn (round 0 of the design, finding 0.2). -->
<!-- assumed (revision lock-queue): a waiting call is gone when its process no longer runs, the rule the script already applies to a holder. A waiting call that is stopped (`SIGSTOP`) runs, and keeps its turn. How a call that is gone is told from a live one when its pid is given to another process is a question for the design. -->
<!-- assumed (revision lock-queue): the queue belongs to the lock, so it is shared by every factory that names the resource and shares the lock folder (usage comment of `scripts/with-lock.sh`: "the same name means the same resource to every factory"). -->
<!-- assumed (revision lock-queue): a dirty resource ends every waiting call with 76 at its next try, as today, so a dirty mark empties the queue; `--clear` and `--recover` do not touch the queue. `--timeout` counts the wait as today, behind a queue as behind a holder. -->
<!-- assumed (revision lock-queue): the records do not change (PLAN.md of round wf-r4, Queue row 1). `lock.contended` and the holder found keep their meaning: a holder that the call found running. A call that waited only behind waiting calls while the lock was free found no holder, so it is not contended; its `wait_ms` still gives its wait (`R3.AC5`). -->
<!-- assumed (revision lock-queue): the waiting line names how many calls wait before the call (`R15.AC7`). -->
<!-- assumed: the histograms and the counters are made by `bin/telemetry.py` from the `lock.run` spans and the `factory.git.commit` logs that an export cycle sends, so a hook still appends one line and the spool keeps its record version 1 with gauges only (NFR4, NFR5). The temporality is delta: each export cycle sends what it read, once. -->
<!-- assumed: commits are found by the sampler, which reads each worktree of the factory with `git`, not by a git hook: the worktrees share the hooks and the configuration of the operator's checkout, which the factory never changes (PLAN.md, "Worktrees"). The agent of a commit is the one holder of its item at the sample that finds it, because a commit carries the operator's identity and no agent name; the time of its log is the time of the commit, not of the sample. -->
<!-- assumed: the names of the commit log follow the OpenTelemetry semantic conventions for VCS, `vcs.ref.head.name` and `vcs.ref.head.revision`, rather than the audit's `git.branch` and `git.commit.sha`; the counts take the prefix `factory.git.` and the counters `factory.code.`, as the audit names them. -->

## Requirements

### R1 Nothing changes while telemetry is disabled

**User Story:** As an operator who does not use telemetry, I want the scripts of the factory to behave as they do today, so that this feature costs me nothing.

#### Acceptance Criteria

1. `R1.AC1` WHILE telemetry is disabled, WHEN a hooked script runs, the system SHALL leave `state/telemetry/` of the factory folder as it was, creating, changing and removing no file there.
   - Acceptance check: for each hooked script, run with the endpoint unset, with it set in `factory.env` and empty in the environment, and with `OTEL_SDK_DISABLED=true`, a listing of `state/telemetry/` with sizes is the same before and after the run; in a factory with no `state/telemetry/`, the folder still does not exist after it.
2. `R1.AC2` WHILE telemetry is disabled, WHEN a hooked command runs in a factory folder that has no `state/telemetry/`, the system SHALL run no telemetry subprocess.
   - Acceptance check: with `bin/factory` of the scratch factory replaced by a stand-in that records each call, runs of all six hooked commands leave its record empty while disabled; while enabled, all six write their spool records in-process, none invokes `--emit` or `--now`, and only `bin/factory close` invokes `bin/factory telemetry export --final`.
3. `R1.AC3` WHILE telemetry is disabled, each hooked script SHALL give the exit status and the output that it gives without telemetry.
   - Acceptance check: the Go tests of all six hooked commands (`factory lock`, `factory notify`, `factory agents`, `factory approve`, `factory preflight` and `factory close`) pass with every `OTEL_*` variable unset.

### R2 One whole record per event, and nothing else

**User Story:** As an operator, I want each command to record its events locally where the exporter finds them, without ever slowing it down or changing what it does, so that I can trust both the factory and its telemetry.

#### Acceptance Criteria

1. `R2.AC1` WHILE telemetry is enabled, WHEN a hooked command writes a record, the system SHALL record it locally in-process without spawning an emit subprocess so that `bin/factory telemetry export` exports it to the collector.
   - Acceptance check: after running all six hooked commands with telemetry enabled and `bin/factory` replaced by a stand-in that records calls, `bin/factory telemetry export` exports every span and log record with zero `--emit` or `--now` subprocess calls.
2. `R2.AC2` WHILE telemetry is enabled, IF `state/telemetry/` does not exist when appending a spool record, THEN the system SHALL create it before appending the record.
   - Acceptance check: in a factory with no `state/telemetry/`, one call of `bin/factory lock` creates `state/telemetry/` as needed and produces one `lock.run` span on export.
3. `R2.AC3` WHEN several hooked scripts append records at the same time, the system SHALL keep each record on a line of its own, whole.
   - Acceptance check: 8 calls of `bin/factory lock` started together, on 8 resources, 25 times each, with a command line of 3000 bytes in `full` capture, leave 200 whole records, and 200 `lock.run` spans are exported by `bin/factory telemetry export`.
4. `R2.AC4` WHILE telemetry is enabled, WHEN a hooked script other than `bin/factory close` runs, the system SHALL send no request to the endpoint.
   - Acceptance check: with the endpoint at a listening mock collector, runs of the five other hooked commands each record their events, and the mock collector has received no request.
5. `R2.AC5` IF a hooked script cannot record its telemetry, THEN the system SHALL exit with the status that it gives with telemetry disabled.
   - Acceptance check: with `state/telemetry` made a regular file, `bin/factory lock` with a command that exits 7 exits 7, and the other hooked commands exit as in the same run with telemetry disabled.
6. `R2.AC6` IF a hooked script cannot record its telemetry, THEN the system SHALL give on standard output what it gives with telemetry disabled.
   - Acceptance check: in the run of `R2.AC5`, the standard output of `bin/factory lock` is the command's alone, and that of each other hooked command is the same as with telemetry disabled.
7. `R2.AC7` IF a hooked script cannot record its telemetry, THEN the system SHALL print on standard error a line that names `state/telemetry`, with no stack trace.
   - Acceptance check: in the run of `R2.AC5`, the error output of each hooked command has a line naming `state/telemetry`, and no stack trace (no `Traceback` or `goroutine`).
8. `R2.AC8` WHEN `OTEL_EXPORTER_OTLP_ENDPOINT` is absent from the environment and set in `factory.env`, the system SHALL write records.
   - Acceptance check: with the endpoint only in `factory.env`, a call of `bin/factory lock` and one of `bin/factory notify` each record an event exported by `bin/factory telemetry export`.
9. `R2.AC9` WHEN a hooked script writes a record about a worktree of the factory folder that has an item, the system SHALL name that item in the record.
   - Acceptance check: in a scratch factory whose `board/events.jsonl` gives `wt/repo/feat` to item `B`, a call of `bin/factory lock` started in `wt/repo/feat`, a call of `bin/factory approve` for item `B`, and a call of `bin/factory preflight` given that worktree are each exported with the `traceId` of item `B` that `otel-core-and-exporter` defines.
10. `R2.AC10` WHEN a hooked script writes a record about no worktree, or about a worktree that has no item, the system SHALL name no item in the record.
    - Acceptance check: a call of `bin/factory lock` started outside any git worktree, and one started in a worktree that no item in `board/events.jsonl` owns, are exported with the `traceId` of the round.
11. `R2.AC11` WHEN a hooked script writes a span, the system SHALL give it the time at which the call began as its start and the time at which it ended as its end, to the millisecond.
    - Acceptance check: for a call of each command that writes a span, the test reads the clock to the microsecond just before and just after the call; the exported start is not before the first reading and the end not after the second, with 10 ms allowed for rounding, and the start is not after the end.

### R3 A span for each run under a lock

**User Story:** As an operator, I want to see every run of a command under an exclusive resource, how long it waited and held the resource, and how it ended, so that I can tell where the round spends its time and why a resource was left dirty.

#### Acceptance Criteria

1. `R3.AC1` WHEN a call of `bin/factory lock` that took the lock of its resource ends, the system SHALL write one span named `lock.run`.
   - Acceptance check: one call of `bin/factory lock plain -- true` is exported as exactly one span named `lock.run`.
2. `R3.AC2` The system SHALL give each `lock.run` span the attribute `lock.resource`, whose value is the name of the resource.
   - Acceptance check: the span of a call on the resource `plain` has `lock.resource` = `plain`.
3. `R3.AC3` The system SHALL give each `lock.run` span the integer attribute `exit_code`, whose value is the exit status of that call of `bin/factory lock`.
   - Acceptance check: calls whose command exits 0 and 7, and one stopped by `--run-timeout`, are exported with `exit_code` 0, 7 and 124.
4. `R3.AC4` The system SHALL give a `lock.run` span the status `error` when its `exit_code` is not 0, and the status `ok` when it is 0.
   - Acceptance check: the spans of the calls of `R3.AC3` have `status.code` 1, 2 and 2.
5. `R3.AC5` The system SHALL give each `lock.run` span the integer attribute `wait_ms`, the milliseconds from the start of the call to the moment it took the lock, or, for a call that did not take the lock, to the end of the call.
   - Acceptance check: a call that waits behind a holder that keeps the resource for 2 seconds after the call started has `wait_ms` of at least 1500 and at most the call's own duration measured by the test; a call on a free resource has `wait_ms` lower than its duration; a call that gives up after `--timeout 1` behind a holder has `wait_ms` of at least 1000 and at most its duration.
6. `R3.AC6` The system SHALL give each `lock.run` span the integer attribute `hold_ms`, the milliseconds from the moment the call took the lock to the moment it released it.
   - Acceptance check: a call whose command sleeps 0.5 seconds has `hold_ms` of at least 500 and at most the call's own duration measured by the test.
7. `R3.AC7` The system SHALL give each `lock.run` span the boolean attribute `timed_out`, true when `--run-timeout` stopped the command and false otherwise.
   - Acceptance check: the call stopped by `--run-timeout` has `timed_out` = `true`; the others of `R3.AC3` have `false`.
8. `R3.AC8` The system SHALL give each `lock.run` span the boolean attribute `dirty`, true when the resource is marked dirty at the end of the call and false otherwise.
   - Acceptance check: a call on a resource whose post hook fails has `dirty` = `true`, and the resource's `.dirty` file exists; a call whose post hook succeeds has `dirty` = `false`.
9. `R3.AC9` WHEN a call of `bin/factory lock` is started in a git worktree, the system SHALL give its `lock.run` span the attribute `worktree`, whose value is the top folder of that worktree.
   - Acceptance check: a call started in a subfolder of `wt/repo/feat` of the scratch factory is exported with `worktree` = `<factory>/wt/repo/feat`; a call started outside any git worktree has no `worktree` attribute.
10. `R3.AC10` WHEN a call of `bin/factory lock` is started in a git worktree, the system SHALL give its `lock.run` span the attribute `commit_sha`, the full identifier of the commit that the worktree's `HEAD` named when the call took the lock.
    - Acceptance check: the exported `commit_sha` equals `git rev-parse HEAD` of that worktree, read by the test before the call.
11. `R3.AC11` The system SHALL put the command line of a call of `bin/factory lock` in the content of its `lock.run` span, under the name `command`.
    - Acceptance check: a call whose command holds a marker text is exported in `full` capture with an attribute `command` that holds the marker; in `metadata` capture no received body holds the marker.
12. `R3.AC12` WHEN a call of `bin/factory lock` in run mode ends without taking the lock, the system SHALL write one `lock.run` span with its `exit_code` and without `hold_ms`.
    - Acceptance check: a call that gives up after `--timeout` behind a holder, a call on a dirty resource, and a call sent `SIGTERM` while it waits behind a holder, are exported as `lock.run` spans with `exit_code` 75, 76 and 143 and no `hold_ms` attribute.
13. `R3.AC13` WHEN a call of `bin/factory lock` that holds the lock is ended by `SIGTERM`, `SIGINT` or `SIGHUP`, the system SHALL write its `lock.run` span with the exit status the call ends with.
    - Acceptance check: a call whose wrapper and command are both sent `SIGTERM` while the command sleeps is exported as a `lock.run` span with `exit_code` 143.
14. `R3.AC14` WHEN `bin/factory lock` runs with `--recover`, with `--clear`, or with arguments it refuses, the system SHALL write no `lock.run` span.
    - Acceptance check: after one call of each, the spool has no `lock.run` record.
15. `R3.AC15` The system SHALL give each `lock.run` span the boolean attribute `lock.contended`, true when the call found the lock held by a holder that is running or has not signed its journal yet, and false otherwise; a lock that the call removes as left by a dead holder does not count.
    - Acceptance check: a call that waits behind a holder and a call that gives up after `--timeout` behind a holder have `lock.contended` = `true`; a call on a free resource, a call on a dirty resource, and a call that finds the lock of a dead process and removes it, have `false`.
16. `R3.AC16` The system SHALL give each `lock.run` span the attribute `lock.outcome`: `run_timeout` when `--run-timeout` stopped the command; `interrupted` when a signal ended the call, in its wait or in its hold; `wait_timeout` when the call gave up waiting without taking the lock (exit status 75); `dirty` when the call was refused at a dirty resource without taking the lock (exit status 76); `completed` when the command ran and the call exits 0; and `failed` for any other end, a command that itself exits 75 or 76 under the lock included.
    - Acceptance check: calls that exit 0, 7, 75, 76 and 124 (by `--run-timeout`), a call whose pre hook fails, a call sent `SIGTERM` while it holds the lock, a call sent `SIGTERM` while it waits, and a call whose command is `sh -c 'exit 75'` under the lock carry `completed`, `failed`, `wait_timeout`, `dirty`, `run_timeout`, `failed`, `interrupted`, `interrupted` and `failed`.
17. `R3.AC17` WHEN a call of `bin/factory lock` has an agent, the system SHALL give its `lock.run` span the attribute `agent.name` with that agent.
    - Acceptance check: with `state/panes.tsv` giving `wf-impl` the pane `p-7`, a call with `HERDR_PANE_ID=p-7` carries `agent.name` = `wf-impl`; a call with `HERDR_PANE_ID=p-9`, and a call without `HERDR_PANE_ID`, carry no `agent.name`.
18. `R3.AC18` WHEN the holder found by a call is a call of the same factory folder that has an agent, the system SHALL give the `lock.run` span the attribute `lock.holder.agent` with the agent of the holder.
    - Acceptance check: a call of `wf-impl` that holds the resource for 2 seconds and a call of `wf-rev` that starts during that hold: the span of `wf-rev` carries `lock.holder.agent` = `wf-impl`; the span of `wf-impl`, which found the resource free, carries no `lock.holder.agent`.
19. `R3.AC19` WHEN the holder found by a call is a call of the same factory folder started in a worktree that has an item, the system SHALL give the `lock.run` span the attribute `lock.holder.item` with that item.
    - Acceptance check: in the check of `R3.AC18`, with the holder started in `wt/repo/feat` of item `B`, the span of `wf-rev` carries `lock.holder.item` = `B`; with the holder started outside any worktree, it carries no `lock.holder.item`.
20. `R3.AC20` WHEN the holder found by a call belongs to another factory folder, the system SHALL give the `lock.run` span the boolean attribute `lock.holder.other_factory` = `true`, and neither `lock.holder.agent` nor `lock.holder.item`.
    - Acceptance check: a holder started from a second scratch factory that shares the lock folder, with an agent and an item there, gives the waiting call of the first factory `lock.holder.other_factory` = `true` and no holder agent or item; the span of `R3.AC18` has no `lock.holder.other_factory`.
21. `R3.AC21` WHEN a call of `bin/factory lock` took the lock, the system SHALL give its `lock.run` span a `wait_ms` and a `hold_ms` whose sum equals the duration of the span, within 2 milliseconds.
    - Acceptance check: for a call that waited behind a holder and a call on a free resource, `wait_ms` + `hold_ms` differs from (`endTimeUnixNano` − `startTimeUnixNano`) / 10⁶ by at most 2.

### R4 A log for each incident of a lock

**User Story:** As an operator, I want each incident of a resource (dirty, timed out, recovered, cleared) in the same backend as the runs, so that I can see it next to the run that caused it.

#### Acceptance Criteria

1. `R4.AC1` WHEN `bin/factory lock` appends a line to `incidents.log`, the system SHALL write one log record for that line.
   - Acceptance check: after a run stopped by `--run-timeout`, a run whose post hook fails, a `--recover` that fails, a `--recover` that succeeds and a `--clear`, the number of exported incident logs equals the number of lines those calls added to `incidents.log`.
2. `R4.AC2` The system SHALL give each incident log the attributes `lock.resource`, the name of the resource, and `lock.incident`, the kind of the incident as `incidents.log` names it.
   - Acceptance check: the logs of `R4.AC1` carry `lock.incident` = `timed-out`, `dirty`, `recover-failed`, `recovered` and `cleared`, each with its resource.
3. `R4.AC3` The system SHALL give an incident log the severity `WARN` when its kind is `dirty`, `timed-out` or `recover-failed`, and `INFO` otherwise.
   - Acceptance check: the logs of `R4.AC1` arrive with `severityText` `WARN` for the first three kinds and `INFO` for `recovered` and `cleared`.
4. `R4.AC4` The system SHALL put the text of the incident line in the content of its log, under the name `lock.incident.detail`.
   - Acceptance check: the log of a run stopped by `--run-timeout`, whose command holds a marker text, has `lock.incident.detail` with the marker in `full` capture; in `metadata` capture no received body holds the marker.
5. `R4.AC5` WHEN a call of `bin/factory lock` in run mode writes an incident, the system SHALL give its log the span identifier of that call's `lock.run` span.
   - Acceptance check: the log of the run stopped by `--run-timeout` has the `spanId` and `traceId` of that run's `lock.run` span.

### R5 A span for each approval

**User Story:** As an operator, I want to see each approval of a Walden phase that was given or refused, and why it was refused, so that I can follow how a specification moved.

#### Acceptance Criteria

1. `R5.AC1` WHEN a call of `bin/factory approve` that accepted its arguments ends, the system SHALL write one span named `walden.approve`.
   - Acceptance check: an approved call, a refused call, and a call that could not check are each exported as one span named `walden.approve`.
2. `R5.AC2` The system SHALL give each `walden.approve` span the attribute `walden.phase`, and `walden.feature` for every resolved feature.
   - Acceptance check: a call for an item of feature `feat` and phase `design` (or with `--feature feat`) is exported with `walden.feature` = `feat` and `walden.phase` = `design`.
3. `R5.AC3` The system SHALL give each `walden.approve` span the integer attribute `exit_code`, the exit status of the call, and the status `ok` when it is 0 and `error` otherwise.
   - Acceptance check: the three calls of `R5.AC1` are exported with `exit_code` 0, 1 and 2, and `status.code` 1, 2 and 2.
4. `R5.AC4` The system SHALL give each `walden.approve` span the attribute `approve.outcome`: `approved` for exit status 0, `refused` for 1, and `unchecked` for 2.
   - Acceptance check: the three calls of `R5.AC1` carry those three values.
5. `R5.AC5` WHEN `bin/factory approve` refuses an approval, the system SHALL give its span the attribute `approve.reason`, the first line of its refusal message without its leading prefix.
   - Acceptance check: a call refused because the last round 0 found a major has `approve.reason` equal to the first line of its refusal message without its leading prefix.
6. `R5.AC6` The system SHALL give each `walden.approve` span the attributes `worktree` and `commit_sha` of the worktree it acts on, when resolved to a git worktree with a commit.
   - Acceptance check: the approved call is exported with `worktree` = `<factory>/wt/repo/feat` and `commit_sha` equal to that worktree's `git rev-parse HEAD`.
7. `R5.AC7` WHEN `bin/factory approve` refuses its arguments, the system SHALL write no `walden.approve` span.
   - Acceptance check: calls with no argument, with the phase `bogus`, and with an unknown option leave the spool with no `walden.approve` record.

### R6 A span for each preflight of a delivery

**User Story:** As an operator, I want to see each check of a head before delivery and how many findings it had, so that I can tell how often a head was refused before it was ready.

#### Acceptance Criteria

1. `R6.AC1` WHEN a call of `bin/factory preflight` that accepted its arguments ends, the system SHALL write one span named `delivery.preflight`.
   - Acceptance check: a clean call and a refused call are each exported as one span named `delivery.preflight`.
2. `R6.AC2` The system SHALL give each `delivery.preflight` span the integer attribute `exit_code`, the exit status of the call, and the status `ok` when it is 0 and `error` otherwise.
   - Acceptance check: the clean call is exported with `exit_code` 0 and `status.code` 1; the refused call with `exit_code` 1 and `status.code` 2.
3. `R6.AC3` The system SHALL give each `delivery.preflight` span the attribute `delivery.outcome`: `passed` for exit status 0, `refused` for 1, and `unchecked` for 2.
   - Acceptance check: the clean call carries `passed`, the refused call `refused`, and a call whose factory check exits 3 `unchecked`.
4. `R6.AC4` The system SHALL give each `delivery.preflight` span the integer attribute `delivery.findings`, the number of lines of its output that start with `REFUSED`.
   - Acceptance check: a call refused for an uncommitted file and a local path in a tracked file has `delivery.findings` = 2; the clean call has 0.
5. `R6.AC5` The system SHALL give each `delivery.preflight` span the attribute `delivery.features`: the features it was given, separated by a space, or `--all`.
   - Acceptance check: calls with `feat-a feat-b` and with `--all` carry `feat-a feat-b` and `--all`; a call with no feature has no `delivery.features` attribute.
6. `R6.AC6` The system SHALL give each `delivery.preflight` span the attributes `worktree` and `commit_sha` of the worktree it was given.
   - Acceptance check: the clean call is exported with `worktree` = `<factory>/wt/repo/feat` and `commit_sha` equal to that worktree's `git rev-parse HEAD`.
7. `R6.AC7` WHEN `bin/factory preflight` refuses its arguments, the system SHALL write no `delivery.preflight` span.
   - Acceptance check: calls with no argument and with an unknown option leave the spool with no `delivery.preflight` record.

### R7 A log for each notification

**User Story:** As an operator, I want each notification the factory sent me in the backend, so that I can see when and how often the factory waited on me.

#### Acceptance Criteria

1. `R7.AC1` WHEN `bin/factory notify` notifies the operator, the system SHALL write one log record with the attribute `event.name` = `operator.notify`.
   - Acceptance check: one call of `bin/factory notify "title" "body"` is exported as exactly one log with `event.name` = `operator.notify`.
2. `R7.AC2` The system SHALL give each `operator.notify` log the body of the title that the notification showed, with the name of the round in front of it as `bin/factory notify` writes it.
   - Acceptance check: with `ROUND=r1` in `factory.env`, the call of `R7.AC1` is exported with the body `[r1] title`.
3. `R7.AC3` The system SHALL put the body of a notification in the content of its log, under the name `notify.body`.
   - Acceptance check: a call whose body is a marker text is exported in `full` capture with `notify.body` holding the marker; in `metadata` capture no received body holds the marker.
4. `R7.AC4` The system SHALL give each `operator.notify` log the attribute `notify.channel`: `herdr`, `desktop` or `bell`, the way the notification was shown.
   - Acceptance check: inside a stand-in Herdr the log carries `herdr`; with stand-ins for `herdr`, `osascript` and `notify-send` that all fail first on the path, it carries `bell`.
5. `R7.AC5` WHEN `bin/factory notify` runs without a title, the system SHALL write no `operator.notify` record.
   - Acceptance check: a call with no argument and one with `--help` leave the spool with no record.

### R8 A log for each change of the team

**User Story:** As an operator, I want to see when each agent was started and removed, so that I can read the backend against the team that was working.

#### Acceptance Criteria

1. `R8.AC1` WHEN `bin/factory agents up` or `bin/factory agents add` starts an agent, the system SHALL write one log record with `event.name` = `agent.lifecycle` and `agent.action` = `start` for that agent.
   - Acceptance check: with a stand-in Herdr, `up` with a team of two agents and then `add` of a third are exported as three such logs.
2. `R8.AC2` The system SHALL give each `agent.lifecycle` log of a started agent the attributes `agent.name`, `agent.role`, `agent.kind` and `agent.pane`, from its row of `team.tsv` and the pane it was started in.
   - Acceptance check: the log of each agent of `R8.AC1` carries its name, role and kind as `team.tsv` gives them, and the pane that `state/panes.tsv` records for it.
3. `R8.AC3` WHEN `bin/factory agents remove` removes an agent, the system SHALL write one log record with `event.name` = `agent.lifecycle`, `agent.action` = `remove` and `agent.name` of that agent.
   - Acceptance check: `remove` of one agent is exported as one such log with its name.
4. `R8.AC4` IF `bin/factory agents` fails to start an agent, THEN the system SHALL write one log record with `event.name` = `agent.lifecycle`, `agent.action` = `start-failed`, severity `ERROR` and `agent.name` of that agent.
   - Acceptance check: with a stand-in Herdr whose `agent start` always fails, `add` exits 1 and is exported as one such log.
5. `R8.AC5` WHEN `bin/factory agents` runs `list` or `kinds`, or runs with `--dry-run`, the system SHALL write no record.
   - Acceptance check: after `list`, `kinds`, `up --dry-run` and `add <name> --dry-run`, the spool has no record.

### R9 Closing the round closes its telemetry

**User Story:** As an operator, I want the end of the round in the backend, with nothing left unsent and no exporter left running, so that a closed round leaves a complete trace and no process behind.

#### Acceptance Criteria

1. `R9.AC1` WHEN `bin/factory close` closes the round, the system SHALL write one log record in-process without spawning an emit subprocess, with `event.name` = `round.closed`, body `round closed`, and naming no item.
   - Acceptance check: with `bin/factory` replaced by a stand-in that records calls, a run of `bin/factory close` that exits 0 produces zero `--emit` or `--now` calls (invoking only `telemetry export --final`) and exports one log with `event.name` = `round.closed`, body `round closed`, and the `traceId` of the round.
2. `R9.AC2` The system SHALL give the `round.closed` log the integer attributes `close.worktrees.needed`, `close.worktrees.unneeded` and `close.worktrees.removed`, the three numbers of the line "worktrees of wt/" that `bin/factory close` prints.
   - Acceptance check: a run that prints `worktrees of wt/: 1 still needed, 2 not needed and still there, 0 removed` is exported with the values 1, 2 and 0.
3. `R9.AC3` IF `bin/factory close` does not close the round, THEN the system SHALL write no `round.closed` record.
   - Acceptance check: a run that exits 1 because the folder has no product, and one that exits 2 for an unknown argument, leave no `round.closed` record.
4. `R9.AC4` WHEN `bin/factory close` closes the round while a telemetry daemon of the factory runs, the system SHALL stop that daemon before it returns, whether telemetry is enabled or disabled.
   - Acceptance check: with a daemon lock held on `state/telemetry/daemon.lock`, `bin/factory close` invokes `bin/factory telemetry stop` before returning whether telemetry is enabled or disabled.
5. `R9.AC5` WHILE telemetry is enabled, WHEN `bin/factory close` closes the round, the system SHALL export the pending records of the round, `round.closed` included, before it returns.
   - Acceptance check: with records of other commands pending, no daemon and a mock collector that answers 200, `bin/factory close` invokes `bin/factory telemetry export --final` and the mock collector has received those records and the `round.closed` log before `bin/factory close` returns.
6. `R9.AC6` IF the export of `R9.AC5` fails or cannot run, THEN `bin/factory close` SHALL exit with the status it gives with telemetry disabled.
   - Acceptance check: with the endpoint at a port where nothing listens, with a collector that answers 503, and with the exporter unavailable, `bin/factory close` exits 0.
7. `R9.AC7` IF the export of `R9.AC5` fails or cannot run, THEN `bin/factory close` SHALL print on standard error one line that says the telemetry of the round was not all exported.
   - Acceptance check: in the three runs of `R9.AC6`, the error output of `bin/factory close` has one such line, and no stack trace; its standard output is the same as with telemetry disabled.
8. `R9.AC8` IF the collector does not answer the export of `R9.AC5`, THEN `bin/factory close` SHALL end that export within the time of `OTEL_EXPORTER_OTLP_TIMEOUT` and 5 seconds more.
   - Acceptance check: with `OTEL_EXPORTER_OTLP_TIMEOUT=500` and a blocked export, `bin/factory close` ends the export within the `otlpTimeout + 5s` bound.

### R10 Histograms of the waits and holds of a lock

**User Story:** As an operator, I want the distribution of how long runs waited for and held each resource, so that I can see how bad the contention is without reading every span.

#### Acceptance Criteria

1. `R10.AC1` WHEN an export cycle exports `lock.run` spans, the system SHALL export, in the same cycle, the histogram `factory.lock.wait.duration` in seconds, with one observation per span equal to its `wait_ms` divided by 1000.
   - Acceptance check: after three calls whose `wait_ms` are read from their spans, the points of `factory.lock.wait.duration` received in that cycle have counts that add up to 3 and sums that add up to the three `wait_ms` divided by 1000, within 0.003.
2. `R10.AC2` WHEN an export cycle exports `lock.run` spans that have `hold_ms`, the system SHALL export, in the same cycle, the histogram `factory.lock.held.duration` in seconds, with one observation per such span equal to its `hold_ms` divided by 1000.
   - Acceptance check: after two calls that took the lock and one that gave up after `--timeout`, the points of `factory.lock.held.duration` have counts that add up to 2 and sums that add up to the two `hold_ms` divided by 1000, within 0.002.
3. `R10.AC3` The system SHALL give each point of the histograms of `R10` the attributes `lock.resource` and `lock.outcome` of its spans, `factory.item.id` when its spans name an item, and `agent.name` when its spans carry one.
   - Acceptance check: calls on `res-a` by `wf-impl` in the worktree of item `B` and on `res-b` with no agent outside any worktree give points whose attributes are, respectively, `res-a`, `completed`, `B`, `wf-impl`, and `res-b`, `completed` alone.
4. `R10.AC4` The system SHALL export the histograms of `R10` with delta temporality and the explicit bucket bounds 0.1, 1, 5, 15, 30, 60, 120, 300, 600, 900, 1800 and 3600 seconds.
   - Acceptance check: each received point of both histograms has `aggregationTemporality` 1 and `explicitBounds` equal to that list, and a wait of 2 seconds falls in the bucket between 1 and 5.
5. `R10.AC5` The system SHALL count each `lock.run` span in the histograms of `R10` in one export cycle only, except when that cycle failed and its spans are sent again.
   - Acceptance check: after an export of two calls, one more call and a second `bin/factory telemetry export`: over both cycles, the counts of `factory.lock.wait.duration` add up to 3; after a cycle answered 503 and one answered 200, the counts received with 200 add up to the calls of that run.
6. `R10.AC6` WHEN an export cycle exports no `lock.run` span, the system SHALL export no point of the histograms of `R10`.
   - Acceptance check: a `bin/factory telemetry export` with only a `walden.approve` record sends no `factory.lock.wait.duration` and no `factory.lock.held.duration` metric.

### R11 A log for each new commit

**User Story:** As an operator, I want each commit that the agents made in the worktrees of the factory in the backend, with its size, item and agent, so that I can see what each item and each agent produced whatever tool wrote the files.

#### Acceptance Criteria

1. `R11.AC1` WHILE telemetry is enabled, WHEN an export cycle scans the worktrees of the factory and finds a new commit, the system SHALL export one log record with `event.name` = `factory.git.commit` for that commit.
   - Acceptance check: in a scratch factory whose worktree `wt/repo/feat` has two commits that its remote-tracking branch does not have, `bin/factory telemetry export` exports two logs with `event.name` = `factory.git.commit`.
2. `R11.AC2` The system SHALL give each `factory.git.commit` log the time of the commit as its committer recorded it.
   - Acceptance check: a commit made with `GIT_COMMITTER_DATE` one hour before the export is exported with that time, to the second.
3. `R11.AC3` The system SHALL give each `factory.git.commit` log the attribute `vcs.ref.head.revision`, the full identifier of the commit.
   - Acceptance check: the log of a commit carries the value that `git rev-parse` gives for it in the test.
4. `R11.AC4` WHEN the worktree of a new commit has a branch checked out, the system SHALL give its log the attribute `vcs.ref.head.name` with the name of that branch.
   - Acceptance check: a commit found in a worktree on the branch `feat` carries `vcs.ref.head.name` = `feat`; a commit found in a worktree whose `HEAD` is detached carries no such attribute.
5. `R11.AC5` The system SHALL give each `factory.git.commit` log the attribute `worktree`, the top folder of the worktree of the commit.
   - Acceptance check: the log of a commit of `wt/repo/feat` carries `worktree` = `<factory>/wt/repo/feat`.
6. `R11.AC6` The system SHALL give each `factory.git.commit` log the boolean attribute `factory.git.merge`, true for a merge commit and false otherwise.
   - Acceptance check: a commit made by `git merge --no-ff` carries `true`, and an ordinary commit carries `false`.
7. `R11.AC7` WHEN a new commit is not a merge commit, the system SHALL give its log the integer attributes `factory.git.files_changed`, `factory.git.lines_added` and `factory.git.lines_deleted`, the files, added lines and deleted lines of its difference with its parent, counting a binary file as a file with no lines.
   - Acceptance check: a commit that adds a file of 3 lines, removes 2 lines of another file and adds a binary file carries 3, 3 and 2.
8. `R11.AC8` WHEN a new commit is a merge commit, the system SHALL give its log none of the attributes of `R11.AC7`.
   - Acceptance check: the log of the merge commit of `R11.AC6` carries no `factory.git.files_changed`, `factory.git.lines_added` or `factory.git.lines_deleted`.
9. `R11.AC9` The system SHALL name in each `factory.git.commit` log the item of the worktree of the commit (from `board/events.jsonl`), and no item for a worktree that has none.
   - Acceptance check: a commit of `wt/repo/feat`, which `board/events.jsonl` gives to item `B`, is exported with the `traceId` of item `B`; a commit of `wt/repo/_integration` is exported with the `traceId` of the round; a commit of `wt/repo/feat` that is merged into `wt/repo/_integration` before any export is exported with the `traceId` of item `B`.
10. `R11.AC10` WHEN the item of a new commit has exactly one holder in `board/events.jsonl` at the export cycle that finds it, the system SHALL give its log the attribute `agent.name` with that holder.
    - Acceptance check: with `wf-impl` the only holder of item `B`, the log of `R11.AC9` carries `agent.name` = `wf-impl`; with no holder, or for the commit of `_integration`, it carries no `agent.name`.
11. `R11.AC11` The system SHALL put the first line of the message of a commit in the content of its log, under the name `factory.git.subject`.
    - Acceptance check: a commit whose subject is a marker text is exported in `full` capture with `factory.git.subject` holding the marker; in `metadata` capture no received body holds the marker.
12. `R11.AC12` The system SHALL record each commit in `state/telemetry/commits.txt` only after the collector accepts it (HTTP 2xx), and export one `factory.git.commit` log per commit across export cycles, worktrees and cursor resets.
    - Acceptance check: a second `bin/factory telemetry export` with no new commit sends no `factory.git.commit` log; after `feat` is merged into `wt/repo/other`, the next export sends only the merge commit; after a 503 failure, `commits.txt` is unchanged and a retry on 200 delivers the commits; after `cursors.json` is damaged and reset, already-recorded commits are not exported again.
13. `R11.AC13` IF `git` fails on a worktree of the factory, THEN the system SHALL still export the commits of the other worktrees and the other records of the export cycle without failing the cycle.
    - Acceptance check: with one worktree whose `.git` file names a folder that does not exist, beside a worktree with one new commit, `bin/factory telemetry export` exits 0, exports the commit of the healthy worktree, and prints no stack trace.

### R12 Counters of the code produced

**User Story:** As an operator, I want running totals of the lines and files that each item and each agent changed, so that a dashboard can sum the code of a round in one query.

#### Acceptance Criteria

1. `R12.AC1` WHEN an export cycle exports `factory.git.commit` logs that carry the attributes of `R11.AC7`, the system SHALL export, in the same cycle, the counters `factory.code.lines_added`, `factory.code.lines_deleted` and `factory.code.files_changed`, increased by those attributes.
   - Acceptance check: after two commits with 3 and 5 added lines, 2 and 0 deleted lines, and 1 and 2 files, the points of the three counters received in that cycle add up to 8, 2 and 3.
2. `R12.AC2` The system SHALL give each point of the counters of `R12` the attribute `factory.item.id` when its commits name an item, and `agent.name` when their logs carry one.
   - Acceptance check: the commits of item `B` by `wf-impl` and a commit of `_integration` give points whose attributes are `B` with `wf-impl`, and none.
3. `R12.AC3` The system SHALL export the counters of `R12` as monotonic sums with delta temporality.
   - Acceptance check: each received point of the three counters is in a `sum` with `isMonotonic` true and `aggregationTemporality` 1.
4. `R12.AC4` The system SHALL count each commit in the counters of `R12` in one export cycle only, except when that cycle failed and its records are sent again.
   - Acceptance check: after an export of one commit, a second commit and a second `bin/factory telemetry export`: over both cycles, the points of `factory.code.lines_added` add up to the lines added by the two commits.

### R13 The limits of a call hold

**User Story:** As an agent that runs a command under an exclusive resource, I want `--timeout` and `--run-timeout` to mean what they say, so that a call gives up in the time I gave it, and a stopped command leaves nothing running once the lock is free.

#### Acceptance Criteria

1. `R13.AC1` WHEN the lock of a resource is still held when a call has waited the limit of its wait, the system SHALL end the call with exit status 75 before one second more has passed, whatever the value of `--poll`.
   - Acceptance check: behind a holder that keeps the resource for 10 seconds, a call with `--timeout 1` and the default `--poll` exits 75, and its duration, measured by the test, is at least 1 second and under 2 seconds.
2. `R13.AC2` IF a call gives up after the limit of its wait, THEN the system SHALL not run its command, also when the holder releases the lock before the sleep of `--poll` would have ended.
   - Acceptance check: behind a holder that releases the resource 3 seconds after the call starts, a call with `--timeout 1 --poll 30` whose command creates a file exits 75, and the file does not exist 5 seconds after the call started.
3. `R13.AC3` WHEN the lock becomes the turn of a call before the call has waited the limit of its wait, the system SHALL take the lock and run the command.
   - Acceptance check: a call with `--timeout 3 --poll 1`, the only call that waits, behind a holder that ends once the call says it waits, exits 0 and its command has run.
   - Acceptance check: behind a holder that releases the resource about 1 second after the call starts, a call with `--timeout 3 --poll 1` whose command creates a file exits 0 and the file exists.
4. `R13.AC4` IF `--timeout` or `--poll` is not a whole number of seconds, or `--poll` is 0, THEN the system SHALL exit with status 2 without running the command.
   - Acceptance check: with the resource held, calls with `--timeout nope`, `--timeout 1.5`, `--timeout ""`, `--poll 0.5`, `--poll 0` and `--poll -1`, each with a command that creates a file, exit 2 within 1 second, the file does not exist, and the holder's lock is still there with its owner.
5. `R13.AC5` IF `--timeout` or `--poll` is refused as in `R13.AC4`, THEN the system SHALL print on standard error one line that names the option.
   - Acceptance check: the error output of each call of `R13.AC4` has one line that starts with `with-lock:` and holds `--timeout` or `--poll`, the option it was given.
6. `R13.AC6` WHEN `--run-timeout` stops the command, the system SHALL end every process of the process group of the command.
   - Acceptance check: a command that starts a child process which writes its pid to a file and sleeps 30 seconds, run with `--run-timeout 1`: the call exits 124, and no process with that pid is running when the call returns.
7. `R13.AC7` WHEN `--run-timeout` stops the command, the system SHALL run the post hook only after no process of the process group of the command is running.
   - Acceptance check: in the run of `R13.AC6`, with a post hook that writes whether the pid of the child is running, the post hook wrote that it is not.
8. `R13.AC8` IF a process of the process group of the command is still running 5 seconds after `--run-timeout` stopped the command, THEN the system SHALL kill every process of that group with `SIGKILL`.
   - Acceptance check: a command whose child ignores `SIGTERM`, writes its pid and sleeps 30 seconds, run with `--run-timeout 1`: the call exits 124 in less than 10 seconds, measured by the test, and no process with that pid is running when it returns.
9. `R13.AC9` WHEN a call that runs its command with `--run-timeout` is ended by `SIGTERM`, `SIGINT` or `SIGHUP`, the system SHALL end every process of the process group of the command before it runs the post hook.
   - Acceptance check: a call with `--run-timeout 60` whose command starts a child that writes its pid and sleeps 30 seconds is sent `SIGTERM` once the pid file exists, then, in a second run, `SIGHUP`: the calls exit 143 and 129, and the post hook wrote that the child is not running.
10. `R13.AC10` WHEN a command run with `--run-timeout` ends before the limit, the system SHALL exit with the exit status of the command.
    - Acceptance check: commands `sh -c 'exit 7'` and `true`, run with `--run-timeout 10`, give the exit statuses 7 and 0.
11. `R13.AC11` The system SHALL give a command run with `--run-timeout` an empty standard input.
    - Acceptance check: with a line piped into the call, `--run-timeout 10 -- sh -c 'read -r x; echo "[$x]"'` prints `[]` and exits, as it does on `origin/main`.
12. `R13.AC12` IF a call that holds a resource ends without releasing it while its `--run-timeout` command is still running, THEN the system SHALL not run the command of a later call for that resource while a process of that command's process group runs.
    - Acceptance check: a call with `--run-timeout 60`, for a resource without hooks, whose command starts a child that writes its pid and sleeps 300 seconds, then itself ends 2 seconds later, is ended by `SIGKILL` to the process group of the call once the pid file exists. A later call with `--timeout 4 --poll 1`, whose command creates a file, exits 75 after the command's first process has ended; the file does not exist, and the child is still running.
13. `R13.AC13` WHEN no process of that group runs any more, the system SHALL handle the lock of that call as the lock of a holder that is gone.
    - Acceptance check: after the child of `R13.AC12` has ended, a later call whose command creates a file exits 0 and the file exists. For a resource with a post hook, killed in the same way, a later call exits 75 and the resource is not marked dirty while the child runs; once the child has ended, a later call exits 76 and the resource is marked dirty, as for any holder that stopped before its post hook.
14. `R13.AC14` WHILE a call waits behind a lock whose holder is gone and whose command's process group still runs, the system SHALL print on standard error a line that names that process group.
    - Acceptance check: the error output of the later call of `R13.AC12` has a line that starts with `with-lock:`, holds the words `process group`, and holds the process group of the child, read by the test with `ps -o pgid= -p <pid>`.
15. `R13.AC15` IF `--clear` is asked for a resource whose holder ended while its `--run-timeout` command was running, and a process of that command's process group still runs, THEN the system SHALL exit with status 1 and leave the lock in place.
    - Acceptance check: in the setting of `R13.AC12`, while the child runs, `bin/factory lock <resource> --clear` exits 1, and the lock folder is still there with its owner.
16. `R13.AC16` IF the post hook of a call fails after its `--run-timeout` command ended before the limit, THEN the system SHALL let `--recover` run the post hook again while processes that the command left still run.
    - Acceptance check: a resource with a pre hook that saves a file in `LOCK_STATE`, and a post hook that fails until the test allows it; a call with `--run-timeout 60` whose command starts a child that writes its pid and sleeps 300 seconds, and ends at once. The resource is marked dirty. The test then allows the post hook, and `bin/factory lock <resource> --recover`, run while the child runs, exits 0, and the resource is no longer dirty.

<!-- assumed (revision lock-timeouts): `SIGINT` shares the trap of `SIGTERM` in the hold, so the checks of `R13.AC9` send `SIGTERM` and `SIGHUP`; a test script cannot send `SIGINT` to a call that it started in the background, because bash starts such a call with `SIGINT` ignored, and a trap cannot catch a signal ignored at entry. -->

### R14 The item of a record as an attribute

**User Story:** As an operator who filters a backend by item, I want each record of an item to carry the attribute `factory.item.id`, so that a filter on that attribute finds every record that the trace of the item holds.

#### Acceptance Criteria

1. `R14.AC1` WHEN a hooked script writes a record that names an item, the system SHALL give its exported span or log the attribute `factory.item.id` with that item.
   - Acceptance check: in a scratch factory whose `board/events.jsonl` gives `wt/repo/feat` to item `B`, a call of `bin/factory lock` started in `wt/repo/feat`, a call there stopped by `--run-timeout`, a call of `bin/factory approve` for item `B`, and a call of `bin/factory preflight` given that worktree are exported as `lock.run`, incident log, `walden.approve` and `delivery.preflight` records that each carry `factory.item.id` = `B` and the `traceId` of item `B`.
2. `R14.AC2` WHEN an export cycle writes a `factory.git.commit` log for a commit whose worktree has an item in `board/events.jsonl`, the system SHALL give the log the attribute `factory.item.id` with that item.
   - Acceptance check: the log of a commit of `wt/repo/feat`, which `board/events.jsonl` gives to item `B`, carries `factory.item.id` = `B`; so does the log of a commit of `feat` merged into `wt/repo/_integration` before any export.
3. `R14.AC3` WHEN the system writes a record of this feature that names no item, the system SHALL export the record without the attribute `factory.item.id`.
   - Acceptance check: a call of `bin/factory lock` started outside any git worktree, one started in a worktree that no item in `board/events.jsonl` owns, a call of `bin/factory notify`, the `agent.lifecycle` log of `bin/factory agents add`, the `round.closed` log, and the log of a commit of `wt/repo/_integration` carry no `factory.item.id`.

### R15 A busy lock goes to the call that has waited longest

**User Story:** As an agent that waits for a resource behind other agents, I want the lock to go to the waiting calls in the order in which they began to wait, so that a chain of calls by one agent cannot keep the resource from me.

#### Acceptance Criteria

1. `R15.AC1` WHEN the lock of a resource is released while live calls wait for it, the system SHALL give the lock to the live waiting call whose wait began first.
   - Acceptance check: a holder keeps a resource while three calls, started one second apart with `--poll` 5, 2 and 1, wait for it; each command appends the name of its call to one file and sleeps 1 second. Once the three calls have exited 0, the file holds their names in the order in which they were started.
2. `R15.AC2` WHILE live calls wait for a resource, WHEN another call asks for the resource, the system SHALL give that call a turn after theirs, also when the lock is free at that moment.
   - Acceptance check: a script runs two calls with `--poll 1` for one resource, one after the other, each of whose commands appends `chain` to a file, the first sleeping 3 seconds before it does; a call with `--poll 2`, started one second after the script, appends `waiter`. Once all have exited 0, the file holds `chain`, `waiter`, `chain`, in this order.
3. `R15.AC3` IF a waiting call is gone before it takes the lock, THEN the system SHALL give its turn to the next live waiting call.
   - Acceptance check: behind a holder, a first waiting call is killed with `SIGKILL` and a second gives up with `--timeout 2` and exits 75; a third call with `--poll 1`, started after both, exits 0 once the holder has ended, and its command has run.
4. `R15.AC4` WHEN the lock of a resource becomes the turn of a waiting call, the system SHALL take the lock for that call before `--poll` seconds and one more have passed.
   - Acceptance check: with `--poll 1`, the command of a call that waits alone behind a holder, and the command of the third call of `R15.AC3`, each start less than 2 seconds after the holder ended, by the test's clock.
5. `R15.AC5` WHEN a call asks for a free resource for which no live call waits, the system SHALL take the lock without waiting.
   - Acceptance check: after two calls that waited for a resource were killed with `SIGKILL` and its holder has ended, a call with `--poll 30` exits 0 in less than 2 seconds, and its command has run.
6. `R15.AC6` The system SHALL keep one queue of the waiting calls of a resource for all the factory folders that share its lock folder.
   - Acceptance check: two scratch factories share one `LOCK_DIR`; behind a holder of the first, a call of the second with `--poll 3` and then, one second later, a call of the first with `--poll 1` wait for the same resource. The file their commands append to holds the call of the second factory first.
7. `R15.AC7` WHILE a call waits behind live waiting calls, the system SHALL print on standard error a line that gives the number of live calls that wait before it.
   - Acceptance check: the error output of the third call of `R15.AC1` has a line that starts with `with-lock:` and gives 2 as the number of calls that wait before it.

## Non-Functional Requirements

- `NFR1` Zero dependencies and portability: all hooked commands, git commit discovery, and metric derivation live in Go using only the Go standard library (`go.mod` has no `require`; Bash 3.2 is used only for product hooks sourced by `factory lock`), passing `gofmt -l .`, `go vet ./...`, `go test ./...`, and `tests/lint.sh` on Linux and macOS. Bridged by every criterion.
- `NFR2` No cost when off: while telemetry is disabled a hook writes no file, starts no process for telemetry and sends nothing. Bridged by `R1.AC1`, `R1.AC2` and `R1.AC3`.
- `NFR3` Never break a factory command: telemetry never changes the exit status of a hooked command or its standard output, also when the spool cannot be written or the collector is down (in stage 3 `factory lock` also handles `SIGINT` while waiting uniformly whether telemetry is enabled or disabled, removing the stage-0 Bash exception). Bridged by `R1.AC3`, `R2.AC5`, `R2.AC6`, `R2.AC7`, `R9.AC6` and `R9.AC7`.
- `NFR4` Non-blocking: a hook records locally in-process. It opens no network connection and does not wait for the exporter; only `bin/factory close` runs the exporter, and waits at most the bound of `R9.AC8`. Bridged by `R2.AC3`, `R2.AC4` and `R9.AC8`.
- `NFR5` One contract with the exporter: every record that a hooked command or commit scan produces is exported by `bin/factory telemetry export` (`internal/telemetry`) with identical OTLP payloads to 0.6.0 (except `telemetry.sdk.language = go`). Bridged by `R2.AC1`, `R10`, `R11` and `R12`.
- `NFR6` Privacy: a command line, the text of an incident, the body of a notification and the subject of a commit are content, exported only in `full` capture; everything else is cleaned by the exporter of `otel-core-and-exporter`. Bridged by `R3.AC11`, `R4.AC4`, `R7.AC3` and `R11.AC11`.
- `NFR7` History over current state: a commit is logged at its own committer time, and the holder of a lock is the one the call found, not the one that holds the lock when the record is exported. Bridged by `R3.AC18`, `R3.AC19` and `R11.AC2`.
- `NFR8` Low cardinality: the attributes of the points of the histograms and counters are names of resources, outcomes, items and agents, never a path, a commit or a command. Bridged by `R10.AC3` and `R12.AC2`.
- `NFR9` Limits that hold: a call of `bin/factory lock` never runs its command after it has given up, never waits more than one second past its limit, never leaves a process of its command's group running once it has released a lock that `--run-timeout` or a signal made it give up, and never runs its command beside a process of the group of a holder that is gone. Bridged by `R13.AC1`, `R13.AC2`, `R13.AC6`, `R13.AC7`, `R13.AC8`, `R13.AC9`, `R13.AC12`, `R13.AC13` and `R13.AC15`.
- `NFR10` A fair lock: no call that asks for a resource after a live waiting call has its turn passes that call, from any factory that shares the lock folder, and a call that is gone delays the calls behind it by at most one poll of theirs. Bridged by `R15.AC1`, `R15.AC2`, `R15.AC3`, `R15.AC4`, `R15.AC5` and `R15.AC6`.

## Constraints And Dependencies

- `C1` This feature depends on `otel-core-and-exporter`: on `internal/telemetry` (its settings, identifiers, `DerivedMetrics`, `Source` registry, `bin/factory telemetry export` and `status`, and `internal/telemetry/telemetrytest.Collector`).
- `C2` All six hooked commands (`factory lock`, `factory notify`, `factory agents`, `factory approve`, `factory preflight`, `factory close`) emit their spool version 1 records in-process in Go to `state/telemetry/events.jsonl` via `internal/spool` with zero emit subprocesses, and git commit discovery (`R11`, `commits.txt`) runs in Go inside `internal/telemetry`'s export pass.
- `C3` No environment variable is added. The hooks read the settings of `otel-core-and-exporter`, and only to know whether telemetry is enabled.
- `C4` Go tests run offline against scratch factories in `t.TempDir()`, with fakes for Herdr and Walden, and `telemetrytest.Collector` on `127.0.0.1`. No test touches the machine lock folder, a real Herdr, or any address outside `127.0.0.1`, and no test sends real notifications (`FACTORY_NOTIFY_SILENT=1` or fake notifier).
- `C5` `gofmt -l .`, `go vet ./...`, the Go tests of this feature (all six hooked commands and `internal/telemetry/commits`), and `tests/lint.sh` pass; `tests/run.sh` runs once at integration.
- `C6` No observability vendor, host name, LAN address, user path, private name, or local factory script path appears in any tracked file.
- `C7` All Python telemetry scripts (`scripts/telemetry*.py`) and `tests/hooks.test.sh` were removed in 0.7.0; `internal/agents/telemetry.go` and `internal/closing/telemetry.go` invoke `bin/factory telemetry` directly, and no requirement or proof of this feature depends on `scripts/` or `tests/hooks.test.sh`.
- `C8` The checks of commits make their repositories in `t.TempDir()`, with a bare repository as `origin`; no check reads or changes a repository outside the scratch folder.
- `C9` The table "What is exported" of `references/running.md`, section 11, keeps `factory.git.commit`, `factory.lock.wait.duration`, `factory.lock.held.duration` and the three `factory.code.*` counters (`otel-docs-and-integration-tests` updates command names there without removing them).
- `C10` The limits of revision `lock-timeouts` (`R13`) remain in `bin/factory lock` (`internal/lock`), with their Go proofs intact.
- `C11` `factory.item.id` (`R14`) is carried on every item-scoped record (`lock.run`, `lock.incident`, `walden.approve`, `delivery.preflight`, `factory.git.commit`) resolved from `board/events.jsonl`, and omitted on round-scoped records.
- `C12` The FIFO queue of revision `lock-queue` (`R15`) remains in `bin/factory lock` (`internal/lock`), interoperable with 0.5.0 `with-lock.sh`.

## Out Of Scope

- Runtime Go code changes, product hook changes, or collector-visible OTLP payload changes in revision `stale-telemetry-text`; daemon launch in `bin/factory agents` and daemon stop/export orchestration in `bin/factory close` are governed by `factory-agents` and `factory-close`.
- Event-log-driven factory gauges, `item.phase` spans, board logs, and the telemetry daemon (`factory telemetry daemon` and `stop`): `factory-metrics-and-lifecycle` (item L).
- Spans of agent turns and tool calls, and linking a `lock.run` span to the tool call that started it: `agent-session-tracing` (item S).
- Documentation in `SKILL.md`, `README.md`, `references/`, templates, and the Python-vs-Go parity proof: `otel-docs-and-integration-tests` (item D); `CHANGELOG.md` belongs to item R.
- Passing trace context to the command that `bin/factory lock` runs, such as a `TRACEPARENT` variable.
- Records from the other commands of the factory (`bin/factory status`, `bin/factory worktree`, `bin/factory wait`, `bin/factory metrics`, `bin/factory view`, `bin/factory costs`, `bin/factory init`).
- A span for a call of `bin/factory lock` that is killed with `SIGKILL`, or for `--recover` and `--clear`: their incidents are logged (`R4`), not timed.
- A measured time for the append of a record; see the note on "<1 ms" in the Introduction.
- Renaming `lock.resource`, `wait_ms`, `hold_ms` or `exit_code` to the audit's `factory.lock.*` or to `process.exit_code`.
- Every holder that a call waited behind after the first one.
- Revision `lock-queue`: calls of a `with-lock.sh` older than the revision, from a factory of the machine that shares the lock folder. They do not join the queue, and can take a free lock before the calls that wait in it.
- Revision `lock-queue`: priorities between calls, and a turn kept by a call after it gave up or ended.
- Revision `lock-queue`: the queue in `bin/factory status`, in `bin/factory close` and in the records: no record or attribute gives a turn or the length of a queue.
- Commits outside the worktrees of the factory, such as those of the operator's checkout, and commits made after the last sample of the round.
- The author or committer identity of a commit, and any change to how agents commit.
- The skills that a session loaded (`factory.skills.loaded`): the revision `tool-call-diagnostics` of `agent-session-tracing`.
- Linking a `factory.git.commit` log to the tool call that made the commit.
- A process that a command of `bin/factory lock` moves to a process group or a session of its own, such as a daemon: `R13` ends the process group of the command, and that process is no longer in it.
- The processes that a command run with `--run-timeout` leaves running when it ends before the limit: the call returns its status, as today, and does not look for them.
- A process group for a command run without `--run-timeout`, and fractions of a second for `--poll`, `--timeout` and `--run-timeout`.
- A limit of time for the processes of a holder that is gone (finding 1.1): they keep the lock until they end, and the waiting call names their group (`R13.AC14`).
- `bin/factory status` and `bin/factory close`, which judge the holder of a lock by its pid: while the group of a holder that is gone runs, `bin/factory status` does not show that lock as held, and `bin/factory close` does not count its worktree as in use.
