---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-11T01:00:12Z
last_modified: 2026-12-11T01:00:12Z
approved_fingerprint: sha256:27aa7bdad0e3949ff4db390594226eb241af862c7bf47c71a7d782a2b8d0e557
source_requirements_approved_at: 2026-12-10T20:17:54Z
source_requirements_fingerprint: sha256:e53e267b7c3274a8d06539eddc11e4d5af0ae8bcc76717e78784535a0b66ee69
---

# Feature Design

<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-09, for the stage-2 revision readers-out -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-10, for the stage-3 revision setup-out -->

## Architecture

**Revision `readers-out` (stage 2, 2026-12-09).** Stage 2 removes `scripts/approve.sh`, `scripts/preflight-delivery.sh`, `scripts/close.py` (and `scripts/status.py`, `scripts/metrics.py`, `scripts/view.py`, `scripts/validate-ci-walden.sh`) and their Bash tests, replacing them with `bin/factory approve` and `bin/factory preflight` (`factory-checks#R8`) and `bin/factory close` (`factory-close#R6`).

**Revision `setup-out` (stage 3, 2026-12-10).** Stage 3 removes `scripts/with-lock.sh`, `scripts/notify.sh`, `scripts/agents.py`, `scripts/telemetry-hook.sh` (plus `worktree.sh`, `factory-init.sh`, `factory-adopt.py`, `wait.py`) and their Bash tests (`tests/with-lock.test.sh`, `tests/agents.test.sh`, etc.), replacing them with commands of `bin/factory`:
- **Shared spool writer (`internal/spool`, introduced by `factory-lock` item F):** `TelemetryEnabled`, `NewSpanID`, `ItemOfWorktree` (reading `board/events.jsonl`), `PaneAgent` (reading `state/panes.tsv`), `EmitSpan`, and `EmitLog` write spool record v1 JSON lines directly in-process via one `O_APPEND` `Write` (`internal/checks/telemetry.go` delegates to `internal/spool`).
- **`bin/factory lock` (`factory-lock`, item F — `internal/lock` and `internal/cli`, verified at `bbcaedf`):**
  - Telemetry (`R1`–`R4`, `R14`): `TestLock_R7_AC1_` (disabled no-op), `TestLock_R7_AC2_` (`lock.run` span & attributes/outcomes), `TestLock_R7_AC3_` (contended & holder agent/item/other_factory), `TestLock_R7_AC4_` (uncontended cases), `TestLock_R7_AC5_` & `TestLock_R7_AC5_CLINoSpan` (`--recover`/`--clear`/`--help`/exit 2 no span), `TestLock_R7_AC6_` (`lock.incident`), `TestLock_R7_AC7_` (8x25 concurrent 3 KB command appends under `-race`, 0 HTTP), `TestLock_R7_AC8_` (unwritable `state/telemetry` exit/stdout preservation), `TestLock_R7_AC9_` (in-process mid-emit `SIGTERM` guard via `Options.BeforeEmit`, replacing the removed `tests/hooks.test.sh` stand-in `bin/telemetry.py` trap sleep).
  - Limits & orphan process groups (`R13`): `TestLock_R4_AC8_`, `TestLock_R4_AC9_` (`R13.AC1`–`R13.AC3`, with `TestLock_R7_AC2_` for telemetry-enabled wait-timeout 75), `TestLock_R1_AC2_`, `TestLock_R1_AC3_` (`R13.AC4`–`R13.AC5`), `TestLock_R5_AC1_`–`TestLock_R5_AC7_` (`R13.AC6`–`R13.AC15`, with `TestLock_R6_AC8_` for `--clear` refusal on live group), and `TestLock_R6_AC4_` (`R13.AC16` `--recover`).
  - FIFO queue & 0.5.0 interoperability (`R15`): `TestLock_R4_AC1_`–`TestLock_R4_AC7_` and `TestLock_R4_AC10_` (`TestLock_R4_AC10_Interop050` against frozen `internal/lock/testdata/with-lock-0.5.0.sh`).
- **`bin/factory notify` (`factory-worktree`, item G — `internal/notify` and `internal/cli`, verified at `f548e4c`):** `TestNotify_R4_AC1_`–`TestNotify_R5_AC4_` (formatting, channel cascade, `FACTORY_NOTIFY_SILENT=1`), `TestNotify_R6_AC1_`–`TestNotify_R6_AC5_` (`R6_AC1_` in-process spool + ROUND + channel + 0-subprocess enabled write, `R6_AC2_` `notify.body` full vs metadata, `R6_AC3_` empty body omits `content`, `R6_AC4_` disabled no-op, `R6_AC5_` write-error isolation) and `TestWorktreeNotify_R6_AC6_` (rejected-arg/`--help` no-op).
- **`bin/factory agents` (`factory-agents`, item H — `internal/agents` and `internal/cli`, verified at `0cea6f2`):** `TestAgents_R1_AC1_`–`TestAgents_R5_AC5_`, `TestAgents_R6_AC1_`–`TestAgents_R6_AC6_` (`agent.lifecycle` `start`, `start-failed`, `remove`, disabled no-op, non-emitting subcommands including `kinds`, error isolation), `TestAgents_R7_AC1_`–`TestAgents_R7_AC4_`.
- **`bin/factory approve` / `preflight` (`factory-checks#R8`) and `bin/factory close` (`factory-close#R6`):** unchanged from stage 2 (`TestChecks_Telemetry_*`, `TestChecks_R8_AC1_`–`TestChecks_R8_AC7_`, `TestApprove_R8_*`, `TestClose_R6_AC1_`–`TestClose_R6_AC9_`).
- **`scripts/telemetry.py` (and its modules):** stays Python until stage 4 for `--emit` (still used by `bin/factory close` `R9.AC1` and direct spool tests), commit sampling (`R11`), and derived histograms/sums (`R10`, `R12`).
- **`tests/hooks.test.sh` and `tests/lib.sh` adaptations:**
  - `tests/lib.sh` exports `FACTORY_NOTIFY_SILENT=1`, caches `FACTORY_BIN` once in its own temp dir outside `$SCRATCH` (`FACTORY_BIN_DIR`, cleaned in `cleanup()` on `EXIT`, building from `$SKILL/cmd/factory` whenever `[ -d "$SKILL/cmd/factory" ]` with `GOFLAGS=-mod=readonly GOWORK=off CGO_ENABLED=0` and `-trimpath -buildvcs=false`, falling back to `$SKILL/scripts/factory` only when `cmd/factory` is absent), calls `"$FACTORY_BIN" init "$F" --skill "$SKILL" --name "test round" --prefix t` in `new_factory`, and calls `"$F/bin/factory" worktree add` in `new_repo`.
  - `tests/hooks.test.sh` repoints all wrappers (`lock`, `hold`, `waiter`, `notify`, `agents`, `post_fails_run`, `worktree_setup`, `integration_setup`, second factory in `R3.AC20`) to `bin/factory lock`, `env -u FACTORY_NOTIFY_SILENT bin/factory notify`, `bin/factory agents`, `bin/factory worktree`, and `"$FACTORY_BIN" init --skill "$SKILL"`, and adapts three concrete Go behaviors:
    1. `wait_waiting` replaces `pgrep -P "$1" sleep` (Go `factory lock` never spawns a `sleep` child) with waiting for `waiting ` in the waiter's captured stderr file or a turn entry in `$LOCKS/<res>.queue/`;
    2. `item_row` populates `board/events.jsonl` alongside `board/STATUS.md` (covering `c_R3_AC19`, `c_R3_AC20`'s second factory, `c_R4_AC5`, `c_R10_AC3`, and `integration_setup`) so `internal/spool.ItemOfWorktree` resolves item ownership from `board/events.jsonl`, while `c_R14_AC3` clears `board/events.jsonl` ownership (or runs in an unowned worktree) instead of only overwriting `board/STATUS.md`;
    3. `c_R7_AC5` expects exit `0` from `bin/factory notify --help` (per `design-go-runtime.md` §6 and `factory-worktree#R7.AC1`, still asserting zero spool lines), and `c_R8_AC5` also runs `bin/factory agents kinds` (per revised `R8.AC5`).
  - In `c_R1_AC2`, all six hooked commands invoke `bin/telemetry.py` zero times while disabled; the enabled contrast runs `bin/factory close` (which invokes `bin/telemetry.py --emit` and `--final`) to confirm the stand-in `bin/telemetry.py` is called when enabled, while `bin/factory lock` appends directly in Go with zero `bin/telemetry.py` calls (`TestLock_R7_AC1_`, `TestNotify_R6_AC4_` + `TestNotify_R6_AC1_`, `TestAgents_R6_AC1_`).
  - In `c_R3_AC12`, the Bash check verifies `--timeout` 75, dirty 76, and waiter-`SIGTERM` 143 spans via `bin/factory lock`, while `internal/lock#TestLock_R7_AC9_` proves the in-process mid-emit `SIGTERM` guard via `Options.BeforeEmit` (replacing the removed Bash stand-in `bin/telemetry.py` trap sleep).
  - `R1.AC3` runs the Go test suites of all six hooked commands (`./internal/spool`, `./internal/lock`, `./internal/notify`, `./internal/agents`, `./internal/checks`, `./internal/closing`, `./internal/cli`) with `OTEL_*` unset, replacing the removed `tests/with-lock.test.sh` and `tests/agents.test.sh`.
  - `R13` and `R15` are proven by `internal/lock` and `internal/cli` Go tests of `factory-lock` (preserving the `references/running.md` section 5 check for `of a holder that is gone`, `pgrep -l -g`, `kill -- -` and the historical `CHANGELOG.md` check).

All five non-close hooked commands (`factory lock`, `factory notify`, `factory agents`, `factory approve`, `factory preflight`) write spool record version 1 lines directly in Go via `internal/spool` (`O_APPEND` single write), while `factory close` invokes `bin/telemetry.py --emit`, `--stop`, and bounded `--final`. While telemetry is disabled no hook starts a process for it.

```
factory lock / notify / agents ──(internal/spool)──► direct spool v1 O_APPEND write
factory approve / preflight ─────(internal/checks ─► internal/spool)──► direct spool v1 O_APPEND write
factory close (internal/closing) ──────────────────► --emit round.closed; --stop; --final (bounded)
                                                                              ▼
                                                          state/telemetry/events.jsonl
```

**Revision `lock-and-git-telemetry`.** Three additions, each in the place that already holds the facts it needs:

```
factory lock ── reads HERDR_PANE_ID; writes "pane" in the journal of its lock (enabled only)
             ── at its first wait behind a live holder: reads the holder's root, head, pane
             ── internal/spool.EmitSpan lock.run (resolves agent.name from state/panes.tsv,
                item from board/events.jsonl, lock.holder.* from holder root/head/pane)
sample ── for each wt/<repo>/<name> but _main: git rev-parse; git log HEAD --not --remotes
       ── factory.git.commit logs, one per commit never recorded (state/telemetry/commits.txt)
export cycle ── for each batch of the spool: lock.run spans ─► histograms factory.lock.*.duration
                                             factory.git.commit logs ─► sums factory.code.*
                                             posted with the batch, delta temporality
```

- `bin/factory lock` (`internal/lock`) knows whether its first try found the lock held, how the call ended, and the journal of the holder it waited behind, and resolves `agent.name`, `item`, and `lock.holder.*` in-process via `internal/spool`.
- The sampler of `factory-metrics-and-lifecycle` already reads the factory at each sample interval and keeps a state between samples; it reads the worktrees with `git` ("Commits in the sampler").
- The export cycle of `otel-core-and-exporter` reads every record of a batch before it posts the batch; it adds, to the metrics of that batch, the histograms and sums of its `lock.run` spans and `factory.git.commit` logs ("Histograms and counters in the export"). The spool keeps spool record version 1, with gauges only (`NFR5`).

Files (stage 3):

| File | Change |
| --- | --- |
| `scripts/telemetry.py` and `scripts/telemetry_*.py` | `--now` and `--emit` (kept for `bin/factory close` and direct spool tests), commit sampling (`R11`, `R14.AC2`), and derived histograms/sums (`R10`, `R12`) |
| `internal/spool` (`factory-lock`, item F) | Shared pure-Go spool v1 writer (`TelemetryEnabled`, `NewSpanID`, `ItemOfWorktree`, `PaneAgent`, `EmitSpan`, `EmitLog`), imported by `internal/lock`, `internal/notify`, `internal/agents`, and delegated to by `internal/checks/telemetry.go` |
| `internal/lock`, `internal/cli/lock.go` (`factory-lock`, item F) | `bin/factory lock`: `lock.run` (`R3`), `lock.incident` (`R4`), limits & orphan process groups (`R13`), FIFO wait queue (`R15`), and `factory.item.id` (`R14.AC1`) |
| `internal/notify`, `internal/cli/notify.go` (`factory-worktree`, item G) | `bin/factory notify`: `operator.notify` (`R7`) and `FACTORY_NOTIFY_SILENT=1` isolation seam |
| `internal/agents`, `internal/cli/agents.go` (`factory-agents`, item H) | `bin/factory agents`: `agent.lifecycle` (`R8`) |
| `internal/checks`, `internal/cli` (`factory-checks`) | `bin/factory approve` (`walden.approve`, `R5`) and `bin/factory preflight` (`delivery.preflight`, `R6`) spool v1 spans (`factory-checks#R8.AC1`–`factory-checks#R8.AC7`) |
| `internal/closing`, `internal/cli` (`factory-close`) | `bin/factory close` (`round.closed`, `--stop`, bounded `--final`, `R9`; `factory-close#R6.AC1`–`factory-close#R6.AC5`, `factory-close#R6.AC8`–`factory-close#R6.AC9`) |
| `tests/lib.sh` | unsets every `OTEL_*` variable and `FACTORY_OTEL_CAPTURE`, exports `FACTORY_NOTIFY_SILENT=1`, builds/caches `FACTORY_BIN` for `factory init` and `factory worktree` |
| `tests/hooks.test.sh` | checks of this feature (`R1`–`R12`, `R14`) running `bin/factory lock`, `notify`, `agents`, `approve`, `preflight`, `close` |
| `references/running.md` | section 5 runbook row for `of a holder that is gone` (preserving `pgrep -l -g` and `kill -- -`); section 11 catalog table rows for `factory.git.commit`, the two histograms, the three counters, and `commits.txt` (`C9`, `C10`) |

### Enabled or not, without a process (`R1`, `NFR2`)

In stage 3, `scripts/telemetry-hook.sh` is removed because no Bash runtime script remains. Every Go hooked command checks `internal/spool.TelemetryEnabled(factoryDir)` (delegating to `(&round.Folder{...}).TelemetryEnabled()`, which reads process environment variables before `factory.env`, lets an explicitly empty environment variable override `factory.env`, checks `OTEL_SDK_DISABLED` case-insensitively, and requires non-empty `OTEL_EXPORTER_OTLP_ENDPOINT`) in-process without starting any subprocess (`R1.AC1`, `R1.AC2`, `NFR2`). When `bin/factory lock` sources `<factory>/factory.env` inside its Bash hook shell (for `hooks/<res>.pre.sh` / `.post.sh` and `--recover`), it saves present variables from `internal/round.OTelSettingNames()` before sourcing and restores and exports them afterward so an empty environment variable overrides `factory.env` for child commands and hooks (`factory-lock#R3.AC3`).

### The writer: `bin/telemetry.py --now` and `--emit` (`R2`)

Both are internal modes, as `--daemon-loop` is: they are not in the usage. They do not read the settings: the hook that calls them has decided that telemetry is enabled.

```
bin/telemetry.py --now
    prints "<seconds since the epoch, 6 decimals> <span id>" and exits 0.
    The span id is 16 lowercase hex from os.urandom(8), with its last character set to 1 when all are 0.

bin/telemetry.py --emit span <name> start=<t> [field ...]
bin/telemetry.py --emit log  <event name> [field ...]
```

| Field | Kinds | Record of spool record version 1 |
| --- | --- | --- |
| `start=<t>` | span, required | `start` |
| `end=<t>` | span | `end`; default: the time of this run; when it is before `start` (the wall clock stepped back), `start` |
| `id=<hex16>` | span, log | `span_id`: the span's own, or the span a log belongs to |
| `status=ok` or `status=error` | span | `status` |
| `severity=<word>` | log | `severity`; default `INFO` |
| `body=<text>` | log | `body`; default `""` |
| `item-of=<path>` | span, log | `item`: the item of that worktree, when it has one ("The item of a worktree" below) |
| `s:<attr>=<text>` | span, log | `attrs[attr]` as text |
| `i:<attr>=<integer>` | span, log | `attrs[attr]` as integer |
| `b:<attr>=true` or `false` | span, log | `attrs[attr]` as boolean |
| `ms:<attr>=<t1>,<t2>` | span, log | `attrs[attr]` = round((t2 − t1) × 1000) as integer; `t2` may be `end`, the record's end after the clamp of `end=` |
| `c:<attr>=<text>` | span, log | `content[attr]` as text |
| `pane=<pane>` | span | `attrs["agent.name"]`: the agent of that pane in `state/panes.tsv`, when a row names it |
| `holder-root=<path>` | span | the factory folder of the holder found; with it, `holder-pane=` and `holder-worktree=` count ("The agent, the holder and the outcome of a lock call") |
| `holder-pane=<pane>` | span | `attrs["lock.holder.agent"]`, when the holder is of this factory and a row names the pane |
| `holder-worktree=<path>` | span | `attrs["lock.holder.item"]`, when the holder is of this factory and the path is a worktree with an item |

A log's time is the time of the run, and its second word is its attribute `event.name`. A time `<t>` is what `--now` printed. A span's `end` is never before its `start`: spool record version 1 makes such a line invalid, and the exporter would drop it (`NFR5`). Each field is one argument, split at its first `=`; an empty value of `s:` or `c:` drops the attribute. Arguments are decoded from the bytes of the command line as UTF-8, with a byte that is not UTF-8 replaced by U+FFFD.

The record is one JSON object, `json.dumps(record, ensure_ascii=False, separators=(",", ":"))` and `\n`, with `"v": 1` and the times as JSON numbers with 6 decimals. It is written by one `os.write` on a descriptor opened with `O_WRONLY | O_APPEND | O_CREAT` and mode `0o644`, after `os.makedirs(STATE, exist_ok=True)` (`R2.AC1`, `R2.AC2`). One write of one line, with no lock and no `fsync`: the kernel places each `O_APPEND` write at the end of the file whole, so lines of several writers do not mix (`R2.AC3`). A short write, or any `OSError` on `STATE`, prints `telemetry: cannot write state/telemetry: <strerror>`, the line of `otel-core-and-exporter`, and exits 1; nothing else is printed and no traceback (`R2.AC7`). A field it does not know, a missing `start=`, or a value that is not of its type prints `telemetry: --emit: <the field>` and exits 2, with nothing written: the hooks are its only callers, so this is a defect of a hook, shown on its standard error.

### The item of a worktree (`R2.AC9`, `R2.AC10`)

In stage 3, `bin/factory lock`, `bin/factory approve`, and `bin/factory preflight` resolve `item` and `factory.item.id` directly from `board/events.jsonl` via `internal/spool.ItemOfWorktree` (`factory-lock#R7.AC2`, `factory-checks#R8.AC2`, `factory-checks#R8.AC4`). `scripts/telemetry_emit.py#item_of` continues to resolve `item` from `board/STATUS.md` `## Items` for Python sampler commit records (`R11`, `R14.AC2`) and direct `--emit` calls until stage 4. Any other path, a missing board/log, or no match gives no `item`, so the record belongs to the trace of the round.

**Revision `item-id-records` (round `wf-r3`, `R14`, `C11`).** The item that gives a record its trace becomes an attribute of the same record:

- `internal/spool.EmitSpan` / `EmitLog` (for `bin/factory lock`, `bin/factory approve`, `bin/factory preflight`) sets `record["item"]` and `attrs["factory.item.id"] = item` whenever `Item != ""` (`R14.AC1`); `bin/factory notify`, `bin/factory agents`, and `bin/factory close` pass empty `Item`, so their records omit `factory.item.id` (`R14.AC3`).
- `scripts/telemetry_emit.py#build_record` (`--emit`) keeps setting `record["item"]` and `attrs["factory.item.id"] = item` from `item-of=` and refusing any explicit `factory.item.id` field with exit 2 (`R14.AC3`).
- `_commit_record` (the sampler, `R11`) sets `attrs["factory.item.id"] = item` whenever `item` is resolved from `item_of` of the commit's worktree (`R14.AC2`), omitting it for `_integration` or unowned worktrees (`R14.AC3`).

### `bin/factory lock` (`R3`, `R4`, `R13`, `R15`)

In stage 3, `bin/factory lock` (`factory-lock`, item F — packages `internal/lock`, `internal/spool`, and `internal/cli/lock.go`, verified at `bbcaedf`) replaces `scripts/with-lock.sh`:

- **Spool telemetry (`R3`, `R4`, `R14`, `factory-lock#R7.AC1`–`factory-lock#R7.AC9`):** `internal/lock/telemetry.go` writes `lock.run` spans via `internal/spool.EmitSpan` and `lock.incident` logs via `internal/spool.EmitLog` directly in-process (zero `bin/telemetry.py` calls, zero HTTP requests). It enforces the disabled gate (`factory-lock#R7.AC1`), populates `wait_ms`, `hold_ms` (omitted when the lock was not taken, `wait_ms + hold_ms` within 2 ms of span duration), `lock.contended`, `lock.outcome` priority order (`run_timeout`, `interrupted`, `wait_timeout`, `dirty`, `completed`, `failed`), `timed_out`, `dirty`, `worktree`, `commit_sha`, `item`/`factory.item.id` from `board/events.jsonl`, `agent.name` from `state/panes.tsv`, `lock.holder.agent`/`lock.holder.item`/`lock.holder.other_factory` from the first live or unsigned `<= 60s` holder's journal (`pane`, `root`, `head`), and `content.command` (`factory-lock#R7.AC2`–`factory-lock#R7.AC4`). `--recover`, `--clear`, `--help`, and exit-2 argument refusals emit zero `lock.run` spans (`factory-lock#R7.AC5`). Every `incidents.log` append emits one `lock.incident` log (`WARN` for `dirty`/`timed-out`/`recover-failed`, `INFO` for `recovered`/`cleared`, carrying `span_id` and `item`/`factory.item.id` in run mode, omitted in `--recover`/`--clear`, `factory-lock#R7.AC6`). Concurrent appends (`factory-lock#R7.AC7`), unwritable `state/telemetry` isolation (`factory-lock#R7.AC8`), and mid-emit `SIGTERM` protection via atomic `signal.Ignore` + `Options.BeforeEmit` (`factory-lock#R7.AC9`) are proven directly in `internal/lock/telemetry_test.go`.
- **Limits, process groups, and orphan guards (`R13`, `factory-lock#R1.AC2`–`factory-lock#R1.AC3`, `factory-lock#R4.AC8`–`factory-lock#R4.AC9`, `factory-lock#R5`, `factory-lock#R6`):** `internal/lock/validate.go` enforces whole-second parsing for `--timeout`, `--run-timeout`, and `--poll` (`>= 1`), exiting 2 with a `with-lock:` error naming the option (`R13.AC4`, `R13.AC5`). `internal/lock/acquire.go` caps wait sleeps to remaining `--timeout` so exit 75 happens on the deadline (`R13.AC1`–`R13.AC3`). `internal/lock/exec.go` and `hooks.go` run `--run-timeout` commands in their own process group (`SysProcAttr{Setpgid: true}` in Case A; `set -m` + `sh -c 'echo "$$" > "$1" && shift && exec "$@"'` in Case B) with `/dev/null` stdin, write `<lock>/group`, remove `<lock>/group` on fast exit before limit (so `--recover` succeeds while leftover children run, `R13.AC16`), end the whole group via `endGroup` (`SIGTERM`+`SIGCONT`, 5 s grace, `SIGKILL`) before `$POST` on timeout or signal (`R13.AC6`–`R13.AC11`), and treat `<lock>/group` as live via `round.ProcessGroupAlive` after holder `SIGKILL` (refusing `--clear` and printing `with-lock: <res> is held by process group <g> of a holder that is gone`, `R13.AC12`–`R13.AC15`). `references/running.md` section 5 keeps its runbook row with `of a holder that is gone`, `pgrep -l -g`, and `kill -- -` updated to `bin/factory lock` (`C10`).
- **FIFO queue and OS-native watch (`R15`, `factory-lock#R4.AC1`–`factory-lock#R4.AC7`, `factory-lock#R4.AC10`):** `internal/lock/queue.go` and `watcher_{linux,darwin,other}.go` implement the exact `<res>.queue/` turn-file protocol (`os.Link` from `.<res>.queue.<pid>`, dead/own-PID eviction, external deletion self-heal, `queueLeave` on every exit path, `AHEAD` waiting lines, and `inotify`/`kqueue` immediate hand-over with `--poll` fallback), interoperable with 0.5.0 `with-lock.sh` (`TestLock_R4_AC10_Interop050` against frozen `internal/lock/testdata/with-lock-0.5.0.sh`).

### The agent, the holder, the limits, and the queue (`R3.AC15`–`R3.AC21`, `R13`, `R15`)

In stage 3, `internal/lock` (`factory-lock`, item F) carries the full lock engine, signal handling, limits, orphan process-group guard, FIFO queue, and in-process telemetry emission (replacing the stage-0 Bash implementation in `scripts/with-lock.sh`):

- **`lock.outcome` priority (`R3.AC16`):** `run_timeout` (`--run-timeout` stopped the command) -> `interrupted` (signal in wait or hold) -> `wait_timeout` (not acquired, exit 75) -> `dirty` (not acquired, exit 76) -> `completed` (exit 0) -> `failed` (any other exit, including a command that itself exits 75 or 76 under the lock).
- **Agent and holder attribution (`R3.AC15`, `R3.AC17`–`R3.AC21`):** `internal/lock` writes `<lock>/pane` when telemetry is enabled and `HERDR_PANE_ID != ""`, captures the first live or unsigned `<= 60s` holder's `root`, `head`, and `pane` once, and resolves `agent.name` (`spool.PaneAgent`), `lock.holder.other_factory` (when `realpath(holderRoot) != realFactory`), `lock.holder.agent`, and `lock.holder.item` (`spool.ItemOfWorktree` reading `board/events.jsonl`) in-process; `wait_ms` runs to acquisition (or to end when not acquired) and `wait_ms + hold_ms` equals span duration within 2 ms.
- **Signals (`R3.AC12`, `R3.AC13`, `NFR3`):** `internal/lock` handles `SIGHUP` (129), `SIGINT` (130 in wait, 143 in hold), and `SIGTERM` (143) uniformly whether telemetry is enabled or disabled (removing the stage-0 Bash `SIGINT` exception), masks signals atomically with `signal.Ignore` before `$POST` and before emitting the release span (`Options.BeforeEmit` seam in `TestLock_R7_AC9_`), and calls `queueLeave` on every exit path.
- **Waiting and timeout lines (`R13.AC14`, `R15.AC7`):**
  ```
  with-lock: q1 is held (<owner>); 2 calls wait before this one; waiting 1s
  with-lock: q1 is held by process group <g> of a holder that is gone (<owner>); 1 call waits before this one; waiting 1s
  with-lock: q1 is free; 2 calls wait before this one; the first is 4242 /path/of/factory (/path/of/locks/q1.queue/3); waiting 1s
  with-lock: <resource> is still held after <s>s (<…>)
  ```
  Preserving the `with-lock: <resource> is still held after <s>s` stderr line keeps `scripts/telemetry_commands.py#LOCK_BUSY` (`agent-session-tracing#R14.AC1`) working unchanged.
- **Runbook (`C10`):** `references/running.md` section 5 keeps its row for `bin/factory lock` waiting/exiting 75 with `of a holder that is gone`, naming `pgrep -l -g <g>` and `kill -- -<g>`.

### `bin/factory approve` (`R5`)

In stage 2, `bin/factory approve` (`factory-checks`, item C — `internal/cli` and `internal/checks`, `factory-checks#R8.AC1`–`factory-checks#R8.AC3`, `factory-checks#R8.AC6`–`factory-checks#R8.AC7`) replaces `scripts/approve.sh`. After CLI argument checks pass (`R5.AC7` — bad arguments emit nothing), `approve` captures `start` and registers a `defer` writing one spool v1 span named `walden.approve` to `state/telemetry/events.jsonl` while telemetry is enabled, carrying `start`, `end`, non-zero 16-hex `span_id`, `status` (`ok`/`error`), `walden.phase`, `walden.feature` (when resolved), `exit_code`, `approve.outcome` (`approved`/`refused`/`unchecked`), `approve.reason` (first refusal line without leading prefix on exit 1, `R5.AC5`), `worktree` and full `commit_sha` (when resolved), and `item` plus `factory.item.id` resolved from `board/events.jsonl`. On spool write failure it prints one warning naming `state/telemetry` on stderr without changing exit status or stdout.

### `bin/factory preflight` (`R6`)

In stage 2, `bin/factory preflight` (`factory-checks`, item C — `internal/checks` and `internal/cli`, `factory-checks#R8.AC1`, `factory-checks#R8.AC4`–`factory-checks#R8.AC7`) replaces `scripts/preflight-delivery.sh`. After CLI argument checks pass (`R6.AC7` — bad arguments emit nothing), `Preflight` captures `start` and registers a `defer` writing one spool v1 span named `delivery.preflight` to `state/telemetry/events.jsonl` while telemetry is enabled, carrying `start`, `end`, non-zero 16-hex `span_id`, `status` (`ok`/`error`), `exit_code`, `delivery.outcome` (`passed`/`refused`/`unchecked`), `delivery.findings` (count of `REFUSED` lines), `delivery.features` (`--all` or space-joined features, omitted when none), `worktree` and full `commit_sha` (when resolved), and `item` plus `factory.item.id` resolved from `board/events.jsonl` when the worktree belongs to an item. On spool write failure it prints one warning naming `state/telemetry` on stderr without changing exit status or stdout.

### `bin/factory notify` (`R7`)

In stage 3, `bin/factory notify` (`factory-worktree`, item G — `internal/notify` and `internal/cli/notify.go`, `factory-worktree#R4`–`factory-worktree#R6`, verified at `f548e4c`) replaces `scripts/notify.sh`:
- Validates title and factory directory first so `--help`, `-h`, missing title, and missing factory emit zero spool lines (`R7.AC5`, `TestWorktreeNotify_R6_AC6_`).
- Formats the displayed title with `[ROUND] ` when `ROUND` is set in `factory.env` (`R7.AC2`), runs the channel cascade (`herdr`, `desktop` via `osascript`/`notify-send`, `bell`; or `bell` silently when `FACTORY_NOTIFY_SILENT=1` in process env, `R7.AC4`), and calls `internal/spool.EmitLog` directly in-process (zero `bin/telemetry.py` calls) with `EventName: "operator.notify"`, `Body: displayedTitle`, `Severity: "INFO"`, `Attrs: {"notify.channel": channel}`, `Content: {"notify.body": body}` (omitted when empty, `R7.AC1`–`R7.AC4`), and empty `Item`/`SpanID` (`R14.AC3`).

### `bin/factory agents` (`R8`)

In stage 3, `bin/factory agents` (`factory-agents`, item H — `internal/agents/telemetry.go` and `internal/cli/agents.go`, `factory-agents#R6`, verified at `0cea6f2`) replaces `scripts/agents.py`:
- Calls `internal/spool.EmitLog` directly in-process (zero `bin/telemetry.py --emit` calls, empty `Item` so neither `item` nor `factory.item.id` is emitted) on:
  - `Up` / `Add` start success: `event.name` = `agent.lifecycle`, `agent.action` = `start`, `Severity: "INFO"`, `agent.name`, `agent.role`, `agent.kind`, `agent.pane` (`R8.AC1`, `R8.AC2`, `TestAgents_R6_AC2_`);
  - `Up` / `Add` 4-attempt start failure: `agent.action` = `start-failed`, `Severity: "ERROR"`, with the same attributes (`R8.AC4`, `TestAgents_R6_AC3_`);
  - `Remove` success: `agent.action` = `remove`, `Severity: "INFO"`, `agent.name`, `agent.pane` captured before deleting from `panes` (`R8.AC3`, `TestAgents_R6_AC4_`).
- `list`, `kinds`, `--dry-run`, and pre-start refusals emit zero spool records (`R8.AC5`, `TestAgents_R6_AC5_`). Spool write failures warn once on stderr naming `state/telemetry` without changing exit status or stdout (`R2.AC5`–`R2.AC7`, `TestAgents_R6_AC6_`).

### `bin/factory close` (`R9`)

In stage 2, `bin/factory close` (`factory-close`, item D — `internal/closing` and `internal/cli`, `factory-close#R6.AC1`–`factory-close#R6.AC5`, `factory-close#R6.AC8`–`factory-close#R6.AC9`) replaces `scripts/close.py`. After close state and standard output finish (never on exit 1 or 2, `R9.AC3`):

1. When enabled: invokes `bin/telemetry.py --emit log round.closed "body=round closed"` with `i:close.worktrees.needed`, `i:close.worktrees.unneeded` (`unneeded - removed`, matching the summary line) and `i:close.worktrees.removed` (`R9.AC1`, `R9.AC2`), no `item-of`, stdin/stdout to `/dev/null`, stderr inherited.
2. Enabled or not: probes `state/telemetry/daemon.lock` read-only without creating anything; when held, invokes `bin/telemetry.py --stop` with timeout `otlpTimeout + 15s` and process-group kill on timeout (`R9.AC4`).
3. When enabled: after open Claude Code session reporting (`factory-metrics-and-lifecycle#R19`), invokes `bin/telemetry.py --final` with timeout `otlpTimeout + 5s` (`R9.AC5`, `R9.AC8`) using `Setpgid: true` and `SIGKILL(-pid)` on timeout.
4. On failure, timeout, or missing `bin/telemetry.py`, prints one line on stderr naming `not all exported` and `bin/telemetry.py --once` with no stack trace, keeps stdout identical to a disabled run, and exits 0 (`R9.AC6`, `R9.AC7`).

### Histograms and counters in the export (`R10`, `R12`)

`_export_spool` of `otel-core-and-exporter` keeps the records it parses for a batch, and after the loop that maps them appends to the batch's metrics the points that `derived_metrics(records, cfg)` builds from them. The batch is posted as today, traces, logs, then metrics, and its cursor saved after every request got a 2xx. So the points of a batch are sent in the cycle that sends its records (`R10.AC1`, `R12.AC1`), once, and again only with the batch when the cycle failed (`R10.AC5`, `R12.AC4`): the same lines give the same points. A batch with no `lock.run` span and no `factory.git.commit` log adds no point (`R10.AC6`).

The observations:

| Metric | From | Observation | Unit |
| --- | --- | --- | --- |
| `factory.lock.wait.duration` | each span record named `lock.run` with an integer `wait_ms` | `max(wait_ms, 0) / 1000` | `s` |
| `factory.lock.held.duration` | each span record named `lock.run` with an integer `hold_ms` | `max(hold_ms, 0) / 1000` | `s` |
| `factory.code.lines_added` | each log record whose `event.name` is `factory.git.commit`, with integer `factory.git.lines_added` | that integer | `{line}` |
| `factory.code.lines_deleted` | the same, `factory.git.lines_deleted` | that integer | `{line}` |
| `factory.code.files_changed` | the same, `factory.git.files_changed` | that integer | `{file}` |

A `lock.run` record written by a hook older than this revision has a `wait_ms` only when it took the lock; it counts as it is. A merge commit's log has no count, so it adds nothing (`R11.AC8`).

The attributes of an observation (`R10.AC3`, `R12.AC2`, `NFR8`): for the histograms, `lock.resource` and `lock.outcome` of the span when present, `factory.item.id` = the record's `item` when it has one, `agent.name` of the span when present; for the sums, `factory.item.id` and `agent.name` of the log in the same way. Observations with the same attributes, in one batch, make one point. Values pass through `attribute_list` and the cleaner of `otel-core-and-exporter`, as every attribute does.

Two functions build the OTLP JSON, so that a later feature can reuse them (`continuous-agent-metrics` exports histograms and sums of its own):

- `histogram_metric(name, unit, bounds, observations)`: `{"name", "unit", "histogram": {"aggregationTemporality": 1, "dataPoints": [...]}}`; a point has the times of "Times of a point" below, `count` and `bucketCounts` as decimal strings, `sum`, `min` and `max` as numbers, `explicitBounds` the bounds, and its attributes. A value `v` falls in the first bucket `i` with `v <= bounds[i]`, and in the last bucket when it is above every bound, as OTLP defines the buckets (`R10.AC4`). The bounds of both histograms: `[0.1, 1, 5, 15, 30, 60, 120, 300, 600, 900, 1800, 3600]`.
- `sum_metric(name, unit, observations)`: `{"name", "unit", "sum": {"aggregationTemporality": 1, "isMonotonic": true, "dataPoints": [...]}}`, each point with `asInt` as a decimal string and the same times rule (`R12.AC3`).

**Times of a point.** An observation has a start and an end: the start and the end of its span, or the time of its log (the commit's time) as both. The points of one series (one metric and one set of attributes) follow each other without overlap: `cursors.json` of `otel-core-and-exporter` gets a top-level key `series`, `{"<metric> <attributes as sorted JSON>": <time of its last point in nanoseconds>}`, written in the same `write_whole` as the cursor of the batch, after every request of the batch got a 2xx. A point starts at the time of the last point of its series, or, for the first point of a series, at the earliest start of its observations; its `timeUnixNano` is the latest end of its observations, or one millisecond after its start when that is later. So a point never has its start equal to its time, and two points of a series never overlap. The times come from the records and from the saved `series`, not from the clock of the cycle, so a batch sent again after a failure carries the same points. A `series` that is not an object of non-negative integers is replaced by an empty one; the cursors of the sources are kept.

<!-- assumed: delta points of one series are made contiguous by keeping, per series, the time of its last point, so a collector that turns deltas into cumulative sums receives them in order (round 0, finding 0.5). The series are few (NFR8): resources, outcomes, items and agents. -->

### Commits in the sampler (`R11`)

`sample()` of `factory-metrics-and-lifecycle` appends, after the records of the board, the records of `_commit_records()`, before it writes the spool. The sampler runs only while telemetry is enabled (`run` returns before `--sample` and `--daemon` while it is disabled), so the scan does too (`R11.AC1`).

**The worktrees.** `os.listdir(ROOT/wt)` gives the repositories, and `os.listdir` of each the names, both sorted; `_main` and every name that starts with `.` are skipped, and an entry that is not a folder is skipped. A missing `wt/` gives none.

**For each worktree,** three runs of `git`, each with `stdin` and `stderr` to `/dev/null`, a timeout of 30 seconds, and an environment without `GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`, `GIT_COMMON_DIR` and `GIT_OBJECT_DIRECTORY`, with `GIT_OPTIONAL_LOCKS=0` so that no run takes the index lock:

1. `git -C <folder> rev-parse --show-toplevel --symbolic-full-name HEAD`: the top folder and the ref of `HEAD`. The folder is a worktree of the factory only when `os.path.realpath(top)` equals `os.path.realpath(<folder>)`; the branch is the ref without `refs/heads/` when it starts with it, and none when `HEAD` is detached (git prints `HEAD`) (`R11.AC4`).
2. `git -C <folder> rev-list --first-parent --max-count=1000 HEAD --not --remotes`: the new commits that `HEAD` reaches by first parents only, the worktree's own line of work.
3. `git -c log.showSignature=false -C <folder> log --no-color --no-renames --max-count=1000 --format=%x1e%H%x1f%P%x1f%ct%x1f%s --numstat HEAD --not --remotes`: the commits that `HEAD` reaches and no remote-tracking branch reaches, newest first, each a header line after the byte 0x1e, then its numstat lines. `git log` shows no difference for a merge commit unless asked, so a merge has no numstat line.

A run that exits other than 0, raises `OSError` (no `git`) or `subprocess.TimeoutExpired`, or prints a header that does not parse, skips that worktree for this sample; the others and the other records of the sample are written, and the sample's exit status is the one it gives without the worktree (`R11.AC13`). Nothing is printed for it.

**The worktree of a commit** (`R11.AC4`, `R11.AC5`, `R11.AC9`), once every worktree is read: the first worktree, in the order above, whose run 2 lists the commit; when none does, the first whose run 3 lists it. So the commits of an item merged into `_integration`, or into the branch of another item, before any sample stay with the item's worktree. The branch, the top folder, the item and the agent of the record are those of that worktree.

**A record per commit** not in `commits.txt`, oldest first within each worktree, through `_log` of the sampler:

| Field | Value |
| --- | --- |
| `time` | `%ct`, the committer's time in seconds (`R11.AC2`) |
| `body` | `commit <the first 12 characters of the identifier>` |
| `event.name` | `factory.git.commit` |
| `vcs.ref.head.revision` | `%H` (`R11.AC3`) |
| `vcs.ref.head.name` | the branch, when `HEAD` is on one (`R11.AC4`) |
| `worktree` | the top folder that `git` printed, as `lock.run` writes it (`R11.AC5`) |
| `factory.git.merge` | `true` when `%P` names more than one parent (`R11.AC6`) |
| `factory.git.files_changed`, `factory.git.lines_added`, `factory.git.lines_deleted` | for a commit that is not a merge: the number of numstat lines, and the sums of their first and second columns, where `-` (a binary file) counts 0 (`R11.AC7`, `R11.AC8`) |
| `item` | `item_of(<folder>)`, when it has one (`R11.AC9`) |
| `agent.name` | the one holder of that item in `read_items()`, when it has exactly one (`R11.AC10`) |
| content `factory.git.subject` | `%s`, decoded as UTF-8 with `errors="replace"` (`R11.AC11`) |

`--no-renames` makes the counts independent of the `diff.renames` setting of the person's git: a renamed file counts as one removed and one added. **The commits recorded** live in a file of their own, `state/telemetry/commits.txt`: one identifier and `\n` per recorded commit, appended with one `os.write` on a descriptor opened with `O_APPEND`, under the `sample.lock` the sampler already holds. A sample reads it whole into a set, keeping the lines of 40 or 64 lowercase hex characters and ignoring any other line, and a missing file is an empty set. A commit in it is never recorded again, from this worktree or another, after a merge (`R11.AC12`). It is not `lifecycle.json`: the sampler renames a damaged `lifecycle.json` to `lifecycle.json.bad` and starts again, and the commits recorded must survive that, or `factory.code.*` would count them twice (`R12.AC4`). `lifecycle.json` is unchanged by this revision.

`commits.txt` is appended after the spool is written: a sample that cannot write the spool does not record its commits, and the next sample finds them again. The file grows by some 41 bytes per commit for the life of the factory, as the spool does.

<!-- assumed: `--max-count=1000` bounds one worktree's scan; a worktree of a repository with no remote-tracking branch would otherwise list its whole history at the first sample. The newest 1000 are taken, and the older ones are never recorded. -->

### Tests

- `tests/lib.sh` unsets `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_EXPORTER_OTLP_HEADERS`, `OTEL_EXPORTER_OTLP_COMPRESSION`, `OTEL_EXPORTER_OTLP_TIMEOUT`, `OTEL_SERVICE_NAME`, `OTEL_RESOURCE_ATTRIBUTES`, `OTEL_SDK_DISABLED`, and `FACTORY_OTEL_CAPTURE`, exports `FACTORY_NOTIFY_SILENT=1` (so tests never notify the person running them after `scripts/notify.sh` is removed), caches `FACTORY_BIN` once in its own temp dir outside `$SCRATCH` (`FACTORY_BIN_DIR`, cleaned in `cleanup()`, building from `$SKILL/cmd/factory` when present and falling back to `$SKILL/scripts/factory` only when `cmd/factory` is absent) for `new_factory` (`"$FACTORY_BIN" init "$F" --skill "$SKILL" --name "test round" --prefix t`), and invokes `"$F/bin/factory" worktree add` in `new_repo`.
- `tests/hooks.test.sh` follows the frame of `tests/telemetry.test.sh`: `bash tests/hooks.test.sh <criterion> …` runs only the named criteria and fails on an unknown name; each criterion is one function with its own scratch factory; each check ends its name with `(script-event-hooks <criterion>)`; the function ends with `ok    criterion holds (script-event-hooks <criterion>)` only when at least one check ran and none failed; run whole, the file ends with `every criterion of script-event-hooks holds (97)` (the 97 criteria of `R1`–`R12` and `R14` other than `R1.AC3`). `wait_waiting` watches the waiter's stderr file for `waiting ` (or `$LOCKS/<res>.queue/`) instead of `pgrep -P "$1" sleep`; `item_row` populates `board/events.jsonl` alongside `board/STATUS.md` (and `c_R14_AC3` clears `board/events.jsonl` ownership or runs in an unowned worktree); `c_R7_AC5` asserts exit `0` for `bin/factory notify --help`; and `c_R8_AC5` includes `bin/factory agents kinds`.
- A check enables telemetry by a line in the scratch `factory.env` or a variable on the command line, with the endpoint of a mock collector of `tests/mock-collector.py`. It reads the spool as JSON lines, and what a backend receives by running `$F/bin/telemetry.py --once` and reading the mock's `requests.jsonl`.
- Stand-ins, first in `PATH`: a subcommand-aware JSON stand-in `walden`, a stand-in `herdr` that keeps tabs, panes and agents in a file (with a switch that makes `agent start` fail), and stand-in `herdr`, `osascript`, and `notify-send` for `bin/factory notify` (running `env -u FACTORY_NOTIFY_SILENT "$F/bin/factory" notify ...` inside `R7` channel checks). In `worktree_setup` and `three_approvals`, `team.tsv` and `state/panes.tsv` define an orchestrator and a reviewer so `bin/factory item add`, `bin/factory assign`, and `bin/factory review submit` populate `board/events.jsonl` (using `HERDR_PANE_ID` for those panes, and `HERDR_PANE_ID` unset as assistant for `bin/factory approve B ...`). No check reaches a real Herdr, notifies the person who runs it, or leaves `127.0.0.1`.
- The checks of `R11` and `R12` make their repositories with `tests/lib.sh#new_repo` (using `bin/factory worktree add`), commit in the worktree with `tgit`, and run `$F/bin/telemetry.py --sample` with `tests/lib.sh#fake_herdr` (`C8`). A second factory for `R3.AC20` is made with `"$FACTORY_BIN" init ... --skill "$SKILL"` sharing `LOCK_DIR`.
- `R1.AC3`, `R13`, and `R15` (plus the in-process mid-emit `SIGTERM` check of `R3.AC12`) are proven directly by Go tests in `./internal/spool`, `./internal/lock`, `./internal/notify`, `./internal/agents`, `./internal/checks`, `./internal/closing`, and `./internal/cli` (replacing the removed `tests/with-lock.test.sh` and `tests/agents.test.sh`).
- The checks of `R10` and `R12` read the `histogram` and `sum` points in the metrics requests of the mock, and decide them from values the test reads elsewhere: the `wait_ms` and `hold_ms` of the received spans, the counts of the commits it made, and the bucket bounds of the requirements.
- Expected values: literals of the requirements and of the test (markers, exit statuses, names), the test's own clock readings, `git rev-parse HEAD` read by the test before a call, and the round and item trace identifiers computed by the test with `hashlib` from the formulas of `otel-core-and-exporter` ("Identifiers").

## Options Considered

1. **Chosen: one writer in `bin/telemetry.py`, called only when enabled.** One place builds a record of spool record version 1 and appends it, and `bin/telemetry.py` already owns that format. Every process a hook starts for telemetry is a run of that file, so one stand-in sees them all (`R1.AC2`).
2. **Bash writes the line itself with `printf >>`.** It saves the process of the write, but bash 3.2 still needs a process for any time finer than a second, a command line with control characters needs JSON escaping that bash 3.2 does badly, and the item lookup would be written again in each script. Rejected.
3. **A separate writer script, such as `bin/telemetry-emit.py`.** It keeps `scripts/telemetry.py` as `otel-core-and-exporter` leaves it, and avoids the merge with the features that also extend it. It either copies the format code or imports the internals of `bin/telemetry.py`, and a second file runs for telemetry. Rejected: the merge is one dispatch line and two functions.
4. **The Python hooks append the line in-process.** No process, but a second writer of the format. Rejected: an agent start or a close already costs seconds.
5. **Times from the mtimes of the lock's journal files**, written by builtins, to save the two `--now` runs of stage-0 `with-lock.sh`. Rejected: the result depends on the timestamp resolution of the file system of the lock folder.
6. **Revision: commits from a git hook** (`post-commit`) that appends a record. Rejected: the worktrees share the hooks and the configuration of the operator's checkout, which the factory never changes; a hook would also miss commits made with `--no-verify` or by a merge.
7. **Revision: histograms written to the spool by the hooks.** Rejected: spool record version 1 has gauges only (`C7`, `NFR5`), and a histogram point per call is a histogram of one; the export cycle already reads every record of a batch.
8. **Revision: the holder found read by the waiting call from `bin/factory status --json`.** Rejected: a process per try, and status reads the lock of the factory, not the journal of a holder of another factory; the journal is already read by the wait loop.
9. **Revision: the agent of a call resolved in bash.** Rejected: `bin/telemetry.py` already reads `state/panes.tsv` for the sessions; bash would carry a second reader of the table. The journal keeps the pane, which needs no lookup at the time the lock is taken.
10. **Revision `lock-timeouts`, chosen: the process group of the command by `set -m`.** Bash builtins only, no process more, and one `kill` reaches every process that has not left the group.
11. **`setsid` for the command.** Rejected: macOS does not ship it (`C10`).
13. **Revision `lock-timeouts`, code review 1.1: the lock keeps the group (chosen, option (c) of decision 26), against a watcher in the group that ends it when the call is gone (option (b)).** The lock already decides who holds a resource; one more file and one more `kill -0` make it see the group. A watcher would cost one process per call and a poll of the call's pid, and a call that comes in the seconds it takes to end the group would still find the pid gone and take the lock, so it would need this rule anyway. The watcher would bound the orphan; this rule leaves that to the person who runs the call (Failure Modes).
12. **A Python wrapper that calls `os.setpgid(0, 0)` and execs the command.** It works on every platform the repository supports. Rejected for now: one more Python start for every run under a limit, where a builtin does the same. It is the fallback if the macOS job of CI shows that bash 3.2 does not give the job a group of its own.
13. **Ending the tree of descendants with `pgrep -P`, from the command down.** Rejected: a child that forks while the tree is read is missed, and an orphan, the very case of `R13.AC6`, has already left the tree for pid 1.
14. **The wait counted with the `SECONDS` variable of bash.** Rejected: it counts whole seconds since the shell started, so a wait of 1 second could end at once.
15. **Revision `item-id-records`, chosen: the attribute written by the builders of the records, against added by the exporter to every record that has an `item`.** The exporter would cover every writer in one place, but it would change what `otel-core-and-exporter` `R5.AC2` states, a requirement outside this revision, and it would give `factory.item.id` to records of other features that do not ask for it. Two builders and one line each are enough for the records of this feature.
16. **Revision `lock-queue`, chosen: one file per waiting call in `<resource>.queue`, named by its turn, taken with `ln`, and a call that is gone told by `kill -0`.** The lock stays what it is; the queue only decides which call may try it. `ln` gives an atomic, complete file with builtins and one process per join, and `kill -0` is the rule the script already applies to a holder.
17. **The holder hands the lock to the next call when it releases it**, writing that call in the journal. The lock would never be free between two holders, so not even a call of an older `with-lock.sh` could pass the queue. Rejected: the journal's `owner`, which `bin/factory status` and `bin/factory close` read, would be written by another process than its owner (`C12`); a call chosen that dies before it notices leaves a lock that the stale path removes, or marks dirty when a post hook was owed, a false mark; and `release` would do more work while it ignores signals.
18. **A counter of tickets and a number "now served"** (the bakery). Rejected: the counter needs its own lock around each increment, which a `SIGKILL` can leave behind, and the number of a call that is gone must still be skipped by the same `kill -0`.
19. **Turns from the clock** (`<seconds>.<pid>`). Rejected: bash 3.2 has whole seconds without a process, so two calls in one second would be ordered by pid.
20. **A heartbeat**: each waiting call refreshes its file at each try, and a file not refreshed for some minutes counts as gone, which would also close the case of a pid used again. Rejected: the age of a file needs `find -mmin`, a process with steps of a minute, and it would take the turn of a call that is stopped, which keeps its turn (requirements note).
21. **The first call tries each second, whatever its `--poll`**, to shorten the hand-off. Rejected: `--poll` keeps its meaning, and the hand-off stays within `--poll` of the release, as it is today for a single waiting call (`R15.AC4`).
22. **`flock(1)`**, or a Python helper that holds an `fcntl` lock with a fair order. Rejected: macOS ships no `flock`, `fcntl` locks are not fair either, and a helper would be one Python start for every call.

## Simplicity And Elegance Review

- One format writer, one sourced file of five functions, and in each hook one call where its event ends. The hooks pass facts they already have (exit status, worktree, findings, reason); `bin/telemetry.py` turns them into a record.
- No new environment variable, no new option of any hooked script, no change to what any of them prints or returns.
- No randomness or clock in bash: `--now` gives both, so the bash hooks stay builtins plus one call per time they read.
- Not added: a span for `--recover` and `--clear`, a time per hook step, a retry of a failed append, a link from `lock.run` to the agent's tool call (`agent-session-tracing`).

- Revision `item-id-records`: one line in `build_record` and one in `_commit_record`; no new field of `--emit`, no change to a hook, to the spool or to the export.
- Revision `lock-timeouts`: one helper that reads seconds, one cap on a sleep, two lines of job control and one function that ends a group. No new option, record or exit status. Code review 1.1 adds one file of the journal, written by the job itself, and one function, `group_runs`, that `holder_runs` asks: no process more.
- Revision `lock-queue`: three functions and one condition on the `mkdir` of the wait loop. No new option, exit status, record or file of the journal; a call on a free resource with nobody waiting starts no process more than today. The queue is files beside the lock, so it needs nothing that the lock does not already need.
- Revision: one file more in the journal of a lock (`pane`), four fields more in `--emit`, one scan in the sampler and two builders in the export. The spool, its format and the hooks' one line per event do not change.

## Failure Modes And Tradeoffs

- **Cost while enabled.** All five non-close hooked commands (`bin/factory lock`, `bin/factory notify`, `bin/factory agents`, `bin/factory approve`, `bin/factory preflight`) write directly to `state/telemetry/events.jsonl` in-process via `internal/spool` (zero telemetry subprocesses); `bin/factory close` runs up to three `bin/telemetry.py` calls (`--emit`, `--stop`, `--final`). While disabled the cost is zero subprocesses.
- **The spool cannot be written** (a full disk, `state/telemetry` not a folder): the record is lost, one line on standard error says so, the hook goes on with its status and output.
- **A hook killed with `SIGKILL`**: no span. `bin/factory lock` masks `SIGHUP`, `SIGINT`, and `SIGTERM` atomically with `signal.Ignore` before emitting its release span (`factory-lock#R7.AC9`), so only a `SIGKILL` can cut a span short. Out of scope.
- **Clock steps.** A wall-clock step between `T0` and `T1` gives a wrong `wait_ms` or `hold_ms`. `internal/spool.EmitSpan` clamps `end >= start` so the span stays valid spool record v1.
- **The final export of `bin/factory close`** sends what is in the spool at that moment. A hook of another factory command running at the same time appends after it; the next `--once` or daemon sends it.
- **`bin/factory close` waits** for `--stop` up to the timeout plus 15 seconds when a daemon does not stop, and for `--final` up to the timeout plus 5 seconds. A collector that never answers costs a closing round that long.
- **The same span sent twice.** A daemon cycle cut short by `--stop` and the final export can send the same records twice, with the same span ids: the at-least-once of `otel-core-and-exporter`.
- **`R8.AC4` costs 12 seconds in Bash (`tests/hooks.test.sh`)**: `bin/factory agents` tries four times with 3 seconds between tries (deterministic 0-sleep in Go via `clocktest.Clock` in `internal/agents#TestAgents_R6_AC3_`).
- **A holder not yet signed** (between its `mkdir` and its journal) gives a contended call with no holder attributes, or with a root and no worktree or pane: the journal is read once, at the first wait.
- **A holder whose telemetry is disabled** writes no `pane`: the waiting call names no `lock.holder.agent`.
- **A factory reached through two paths** (a link): `holderRoot` is compared after `EvalSymlinks`, so it is the same factory.
- **A signal while a call waits** for the lock: `bin/factory lock` handles `SIGHUP` (129), `SIGINT` (130), and `SIGTERM` (143) uniformly whether telemetry is enabled or disabled (`NFR3`, removing the stage-0 Bash `SIGINT` exception), leaves the queue immediately, and writes its `interrupted` span when telemetry is enabled. A `SIGKILL` writes nothing.
- **The cost of the sample** grows by three runs of `git` per worktree of `wt/`, every sample interval (60 seconds by default): `git log --numstat` over the 152 commits of this repository took 0.04 s in round 0.
- **Revision `item-id-records`: records written before the revision.** A record appended to the spool before the change and exported after it has its trace and no `factory.item.id`; a filter on the attribute misses it, as it misses every record of earlier rounds.
- **Revision `lock-timeouts` and `lock-queue` (carried by `internal/lock`, `factory-lock`):**
  - Under `--run-timeout`, the command runs in its own process group (ending its whole group on timeout or signal via `endGroup`, while processes left by a fast-exiting command are not killed and `<lock>/group` is removed before `$POST` so `--recover` succeeds). A `SIGKILL` to `factory lock` leaves `<lock>/group` protecting the lock until every process in that group ends (named in the waiting line; runbook row in `references/running.md` section 5).
  - `bin/factory lock` watches `<locks>` via `inotify`/`kqueue` for immediate hand-over while keeping `--poll` as fallback and maintaining full on-disk interoperability with 0.5.0 `with-lock.sh` (`TestLock_R4_AC10_Interop050`); an older pre-0.3.1 script without a queue does not see `<res>.queue`.
  - A dirty resource ends every waiting call with exit 76 at its next wakeup/try, removing its turn file; `--clear` and `--recover` do not touch the queue.
- **Commits made after the last sample** of the round are not recorded (requirements, Out Of Scope). `bin/factory close` runs no sample.
- **`commits.txt` removed** by hand: the next sample records again every commit that no remote-tracking branch has, and `factory.code.*` counts them again. A `lifecycle.json` set aside does not touch it.
- **A commit pushed before any sample** is never recorded: a remote-tracking branch reaches it.
- **More than 1000 new commits in one worktree**: only the newest 1000 are recorded.
- **`cursors.json` lost or set aside**: the `series` start again, so the next point of a series starts at its own observations; a collector sees a new start of the series, which delta temporality allows.

## Verification Plan

In stage 3, every criterion of `R1`–`R12` and `R14` (other than `R1.AC3`) is proven by `tests/hooks.test.sh` running `bin/factory lock`, `bin/factory notify`, `bin/factory agents`, `bin/factory approve`, `bin/factory preflight`, `bin/factory close`, and `bin/telemetry.py` in scratch factories made by `tests/lib.sh#new_factory`, alongside direct Go package proofs:
- `R1.AC3` (disabled telemetry regression): `go test -count=1 ./internal/spool ./internal/lock ./internal/notify ./internal/agents ./internal/checks ./internal/closing ./internal/cli` with every `OTEL_*` variable unset (replacing the removed `tests/with-lock.test.sh` and `tests/agents.test.sh`).
- `R3.AC12` mid-emit `SIGTERM` guard: `internal/lock#TestLock_R7_AC9_` (injecting `SIGTERM` via `Options.BeforeEmit` after atomic `signal.Ignore`, replacing the removed Bash stand-in `bin/telemetry.py` trap sleep in `tests/hooks.test.sh#c_R3_AC12`).
- `R13` (limits, process groups, orphan guard) and `R15` (FIFO queue, 0.5.0 interop): proven directly in Go by `factory-lock` (`./internal/cli`: `TestLock_R1_AC2_`, `TestLock_R1_AC3_`; `./internal/lock`: `TestLock_R4_AC1_`–`TestLock_R4_AC10_`, `TestLock_R5_AC1_`–`TestLock_R5_AC7_`, `TestLock_R6_AC4_`, `TestLock_R6_AC8_`), plus the `references/running.md` section 5 check (`of a holder that is gone`, `pgrep -l -g`, `kill -- -`) and the historical `CHANGELOG.md` check (replacing the 28 removed `tests/with-lock.test.sh` steps and 3 `open('scripts/with-lock.sh')` checks).
- `R3`–`R9` and `R14` are additionally covered directly at the Go package level by `factory-lock` (`TestLock_R7_AC1_`–`R7_AC9_`), `factory-worktree` (`TestNotify_R6_AC1_`–`R6_AC5_`, `TestWorktreeNotify_R6_AC6_`), `factory-agents` (`TestAgents_R6_AC1_`–`R6_AC6_`), `factory-checks` (`TestChecks_Telemetry_*`, `TestChecks_R8_AC1_`–`R8_AC7_`, `TestApprove_R8_*`), and `factory-close` (`TestClose_R6_AC1_`–`R6_AC5_`, `TestClose_R6_AC8_`–`R6_AC9_`).

`tests/hooks.test.sh` runs under the default `PATH` and under `PATH=/usr/bin:/bin:/usr/sbin:/sbin` (`NFR1`), and `tests/lint.sh` runs `bash -n` and `shellcheck` on it. No proof imports a script, and every Python run of the tests uses `-B`.

Times. `R2.AC11`, `R3.AC5`, `R3.AC6` and `R9.AC8` state bounds, and each is decided by one run. The first three compare a span with readings of the test's own clock taken around the call, so a loaded machine makes both sides longer and cannot make a correct run fail. `R9.AC8` has a margin of ten: a 500 ms export timeout, so a 5.5-second bound, against a collector that holds its answer 20 seconds; the run must end in under 6 seconds where the same run disabled takes under 1. `R13` and `R15` run deterministically in milliseconds in `./internal/lock` via `clocktest.Clock` (except `TestLock_R4_AC6_` OS-watcher hand-over `< 1s` and `TestLock_R4_AC10_Interop050`).

Revision `item-id-records` (`R14.AC1`–`R14.AC3`) runs in `tests/hooks.test.sh` (`c_R14_AC1`–`c_R14_AC3`):
- `c_R14_AC1`: `worktree_setup` (item `B` for `feat` in `board/events.jsonl`); in `$WT`, `bin/factory lock` (plain and `--run-timeout 1`), `bin/factory approve B requirements`, `bin/factory preflight "$WT"`, `--once`. Expected: two `lock.run` spans, incident log, `walden.approve`, and `delivery.preflight` carrying `factory.item.id` = `B` and `item_trace B`.
- `c_R14_AC2`: `integration_setup` and the commits of `c_R11_AC9` (one of `feat`, one of `feat` merged into `_integration` before any sample); samples; `--once`. Expected: both logs carry `factory.item.id` = `B`.
- `c_R14_AC3`: `bin/factory lock` outside any worktree and in an unowned worktree, `env -u FACTORY_NOTIFY_SILENT bin/factory notify`, `bin/factory agents add` (with `agents_setup` stand-in Herdr), `bin/factory close`, a commit of `_integration`, `--once`; plus `bin/telemetry.py --emit span probe start=1 s:factory.item.id=Y` and `c:factory.item.id=Y` exiting 2 with no spool line.

### Testability Matrix

Mode: review of the drafted design (updated for stage-3 revision `setup-out`: `bin/factory lock` in `internal/lock` (`factory-lock`), `bin/factory notify` in `internal/notify` (`factory-worktree`), and `bin/factory agents` in `internal/agents` (`factory-agents`) replace `with-lock.sh`, `notify.sh`, `agents.py`, and `telemetry-hook.sh`, sharing `internal/spool` with `factory-checks`). Language: Go 1.22 (`internal/spool`, `internal/lock`, `internal/notify`, `internal/agents`, `internal/checks`, `internal/closing`, `internal/cli`), Python 3.9 standard library, and Bash 3.2 (test harness & product hooks). Footprint: `internal/spool`, `internal/lock`, `internal/notify`, `internal/agents`, `internal/checks`, `internal/closing`, `internal/cli`, `scripts/telemetry.py` (and `scripts/telemetry_*.py`), `tests/lib.sh`, `tests/mock-collector.py`, `tests/hooks.test.sh`, `references/running.md` sections 5 and 11.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | each of the six hooked commands (`factory lock`, `factory notify`, `factory agents`, `factory approve`, `factory preflight`, `factory close`), in three disabled settings: endpoint unset; set in `factory.env` and empty in the environment; `OTEL_SDK_DISABLED=TRUE  # off` in `factory.env` with the endpoint set; and in a factory without `state/telemetry/`. Also `factory lock plain -- bin/factory notify t` whose post hook fails | listing of `state/telemetry/` with sizes before and after | identical; absent stays absent | example | inner loop | none: `spool.TelemetryEnabled` and hook-shell OTel preservation (`factory-lock#R3.AC3`) |
| `R1.AC2` | the six hooked commands disabled, `bin/telemetry.py` replaced by a stand-in that records its calls, no `state/telemetry/`; and the `factory lock` call of `R1.AC1` with a failing post hook; enabled contrast via `factory close` (calls `--emit`/`--final`) and `factory lock` (writes spool directly in Go with 0 `bin/telemetry.py` calls) | the stand-in's record; spool file | empty while disabled; `--emit`/`--final` on enabled `factory close` and 1 spool line on enabled `factory lock` | example | inner loop | none |
| `R1.AC3` | Go tests of all six hooked commands (`./internal/spool`, `./internal/lock`, `./internal/notify`, `./internal/agents`, `./internal/checks`, `./internal/closing`, `./internal/cli`) with every `OTEL_*` unset | `go test` outputs | all packages PASS | example | checkpoint | none: `tests/lib.sh` and Go test helpers clear `OTEL_*` |
| `R2.AC1` | each hooked command enabled once | spool lines; spans and logs received after `--once` | every line a JSON object; received count = line count | example | inner loop | none |
| `R2.AC2` | no `state/telemetry/`; one `bin/factory lock plain -- true` | spool | one `lock.run` line | example | inner loop | none |
| `R2.AC3` | 8 loops of 25 `bin/factory lock` calls on 8 resources, 3000-byte command line, `full`; plus `TestLock_R7_AC7_` under `-race` | spool; received spans | 200 lines that parse; 200 `lock.run` spans | property | inner loop | none: platform control (the kernel's `O_APPEND`) |
| `R2.AC4` | mock listening; five non-close commands enabled | `requests.jsonl` before any `--once` | absent or empty; spool has their lines | example | inner loop | none |
| `R2.AC5` | `state/telemetry` a regular file; each command enabled, `factory lock` command exits 7 | exit statuses | 7; each other the same as the same run disabled | example | inner loop | none |
| `R2.AC6` | as `R2.AC5` | standard output | the command's alone; each other the same as disabled | example | inner loop | none |
| `R2.AC7` | as `R2.AC5` | standard error | a line with `state/telemetry`; no stack trace | example | inner loop | none |
| `R2.AC8` | endpoint only in `factory.env`, written as its last line with `  # mock` after the value and no newline at the end; `factory lock`, `factory notify` | spool | one record each | example | inner loop | none |
| `R2.AC9` | `factory lock` in `wt/repo/feat` with `board/events.jsonl` giving `feat` item `B`; `factory approve` for item `B`, `factory preflight` given `wt/repo/feat` | received `traceId` | the test's own hash of the trace of item `B` | example | inner loop | none |
| `R2.AC10` | `factory lock` outside git; in a worktree no item in `board/events.jsonl` owns | received `traceId` | the test's own hash of the round's trace | example | inner loop | none |
| `R2.AC11` | a call of each span-writing command, the test's clock read before and after | received start and end | start ≥ before − 10 ms; end ≤ after + 10 ms; start ≤ end | example | inner loop | none: Go `Now` clock (`internal/spool`) |
| `R3.AC1` | `bin/factory lock plain -- true` | received spans | exactly one, `lock.run` | example | inner loop | none |
| `R3.AC2` | same | `lock.resource` | `plain` | example | inner loop | none |
| `R3.AC3` | commands exiting 0 and 7; one stopped by `--run-timeout 1` | `exit_code` | 0, 7, 124 | example | inner loop | none |
| `R3.AC4` | same | `status.code` | 1, 2, 2 | example | inner loop | none |
| `R3.AC5` | a holder keeps `plain` 2 s after the call starts (`--poll 1`); a call on a free resource; a call that gives up after `--timeout 1` | `wait_ms`; duration by the test's clock | ≥ 1500 and ≤ duration; lower than duration; ≥ 1000 and ≤ duration | example | inner loop | none |
| `R3.AC6` | command `sleep 0.5` | `hold_ms`; duration | ≥ 500 and ≤ duration | example | inner loop | none |
| `R3.AC7` | the calls of `R3.AC3` | `timed_out` | `true` for the stopped one, `false` for the others | example | inner loop | none |
| `R3.AC8` | a post hook that fails; one that succeeds | `dirty`; `.dirty` file | `true` and present; `false` | example | inner loop | none |
| `R3.AC9` | call in a subfolder of `wt/repo/feat`; call outside git | `worktree` | `<factory>/wt/repo/feat`; absent | example | inner loop | none |
| `R3.AC10` | call in that worktree | `commit_sha` | `git rev-parse HEAD` read by the test before | example | inner loop | none |
| `R3.AC11` | command holding a marker; `full`, then `metadata` | `command`; every received body | holds the marker; no body holds it | example | inner loop | none |
| `R3.AC12` | `bin/factory lock --timeout 1 --poll 1` behind a holder; a call on a dirty resource; a waiter sent `SIGTERM`; plus `internal/lock#TestLock_R7_AC9_` injecting `SIGTERM` mid-emit via `Options.BeforeEmit` | `exit_code`; `hold_ms`; the `lock.run` lines of the spool and the call's status | 75, 76 and 143; absent; one line, exit 75 (`TestLock_R7_AC9_` PASS) | example | inner loop | `Options.BeforeEmit` seam in `internal/lock` (`factory-lock#R7.AC9`, accepted) |
| `R3.AC13` | wrapper and command sent `SIGTERM` while the command sleeps | `exit_code` | 143 | example | inner loop | none |
| `R3.AC14` | `--recover`, `--clear`, a refused argument | spool | no `lock.run` line | example | inner loop | none |
| `R3.AC15` | a call behind a holder; one that gives up after `--timeout 1`; one on a free resource; one on a dirty resource; one that finds a lock whose `owner` names a dead process | `lock.contended` | `true`, `true`, `false`, `false`, `false` | example | inner loop | none |
| `R3.AC16` | calls exiting 0, 7, 75, 76, 124 by `--run-timeout`; a failing pre hook; `SIGTERM` while holding; `SIGTERM` while waiting; `sh -c 'exit 75'` under the lock | `lock.outcome` | `completed`, `failed`, `wait_timeout`, `dirty`, `run_timeout`, `failed`, `interrupted`, `interrupted`, `failed` | example | inner loop | none: the traps before the lock ("The agent, the holder and the outcome", item 2) |
| `R3.AC17` | `state/panes.tsv` row `wf-impl`/`p-7`; calls with `HERDR_PANE_ID=p-7`, `p-9`, unset | `agent.name` | `wf-impl`; absent; absent | example | inner loop | none |
| `R3.AC18` | holder with `p-7` keeps the resource 2 s; waiter with `p-8` (`wf-rev`) starts during it | `lock.holder.agent` on each span | `wf-impl` on the waiter's; absent on the holder's | example | inner loop | none: the `pane` file of the journal |
| `R3.AC19` | the same, holder started in `wt/repo/feat` of item `B`; again with the holder outside git | `lock.holder.item` | `B`; absent | example | inner loop | none |
| `R3.AC20` | holder from a second scratch factory with the same `LOCK_DIR`, with an agent and an item there | holder attributes of the waiter; of `R3.AC18`'s waiter | `other_factory` `true`, no agent or item; no `other_factory` | example | inner loop | none |
| `R3.AC21` | a call behind a holder; a call on a free resource | `wait_ms` + `hold_ms` against (end − start) / 10⁶ | difference ≤ 2, computed by the test | example | inner loop | none |
| `R4.AC1` | run stopped by `--run-timeout`, post hook that fails, `--recover` that fails, one that succeeds, `--clear` | lines added to `incidents.log`; incident logs received | equal counts | example | inner loop | none |
| `R4.AC2` | same | `lock.incident`, `lock.resource` | `timed-out`, `dirty`, `recover-failed`, `recovered`, `cleared`, each with its resource | example | inner loop | none |
| `R4.AC3` | same | `severityText` | `WARN` ×3, `INFO` ×2 | example | inner loop | none |
| `R4.AC4` | run stopped by `--run-timeout`, command with a marker; `full`, then `metadata` | `lock.incident.detail`; every body | holds the marker; no body holds it | example | inner loop | none |
| `R4.AC5` | same run | log `spanId`, `traceId`; its span's | equal | example | inner loop | none |
| `R5.AC1` | `bin/factory approve` (`factory-checks#R8.AC2`): Call 1 approved (`B requirements`, subcommand-aware JSON stand-in `walden`), Call 2 refused (`B design`, last round 0 recorded via `bin/factory review submit` found a major), Call 3 unchecked (after one new commit in `$WT` to bypass `a.done()` idempotency at `internal/cli/approve.go`, `B requirements` with stand-in `walden status` toggled to fail) | received spans | one `walden.approve` each | example | inner loop | none |
| `R5.AC2` | `bin/factory approve B design` (item of feature `feat`) | `walden.feature`, `walden.phase` | `feat`, `design` | example | inner loop | none |
| `R5.AC3` | the three calls | `exit_code`; `status.code` | 0, 1, 2; 1, 2, 2 | example | inner loop | none |
| `R5.AC4` | the three calls | `approve.outcome` | `approved`, `refused`, `unchecked` | example | inner loop | none |
| `R5.AC5` | refused call | `approve.reason`; stderr | first refusal line without leading prefix | example | inner loop | none |
| `R5.AC6` | Call 1 approved (`HEAD_BEFORE`); Call 3 unchecked failing `walden status` at step 14 after one new commit (`HEAD_AFTER`, `factory-checks/design.md:113`); contrast call failing before step 10 (e.g., unknown item `NOPE`) | `worktree`, `commit_sha` | `<factory>/wt/repo/feat` with `HEAD_BEFORE` on Call 1 and `HEAD_AFTER` on Call 3; neither on the unresolved contrast call | example | inner loop | none |
| `R5.AC7` | no argument; phase `bogus`; unknown option (`factory-checks#R8.AC3`) | spool | no `walden.approve` line | example | inner loop | none |
| `R6.AC1` | `bin/factory preflight` (`factory-checks#R8.AC4`): clean call; refused call | received spans | one `delivery.preflight` each | example | inner loop | none |
| `R6.AC2` | same | `exit_code`; `status.code` | 0, 1; 1, 2 | example | inner loop | none |
| `R6.AC3` | same; a factory check that exits 3; a folder outside git, which exits 2 before `TOP` is set | `delivery.outcome` | `passed`, `refused`, `unchecked`, `unchecked` | example | inner loop | none |
| `R6.AC4` | uncommitted file and `$HOME` in a tracked file; clean call | `delivery.findings` | 2; 0 | example | inner loop | none |
| `R6.AC5` | `feat-a feat-b`, `--all` (stand-in `walden`), no feature | `delivery.features` | `feat-a feat-b`, `--all`, absent | example | inner loop | none |
| `R6.AC6` | clean call | `worktree`, `commit_sha` | `<factory>/wt/repo/feat`; the test's `git rev-parse HEAD` | example | inner loop | none |
| `R6.AC7` | no argument; unknown option (`factory-checks#R8.AC5`) | spool | no `delivery.preflight` line | example | inner loop | none |
| `R7.AC1` | `env -u FACTORY_NOTIFY_SILENT bin/factory notify "title" "body"`, stand-in Herdr (`TestNotify_R6_AC1_`) | received logs | exactly one, `event.name` `operator.notify` | example | inner loop | none |
| `R7.AC2` | `ROUND=r1` in `factory.env` (`TestNotify_R6_AC1_`) | log body | `[r1] title` | example | inner loop | none |
| `R7.AC3` | body a marker; `full`, then `metadata` (`TestNotify_R6_AC2_`) | `notify.body`; every body | holds the marker; no body holds it | example | inner loop | none |
| `R7.AC4` | `env -u FACTORY_NOTIFY_SILENT` inside a stand-in Herdr; a stand-in `osascript` that succeeds; `herdr`, `osascript`, `notify-send` that all fail (`TestNotify_R5_AC1_`–`TestNotify_R5_AC3_` + `TestNotify_R6_AC1_`) | `notify.channel` | `herdr`; `desktop`; `bell` | example | inner loop | none: stand-ins first in `PATH` |
| `R7.AC5` | no argument (exit 2); `--help` (exit 0) (`TestWorktreeNotify_R6_AC6_`) | exit status; spool | exit 2 / exit 0; no line | example | inner loop | none |
| `R8.AC1` | stand-in Herdr; `bin/factory agents up` with two agents, `add` a third (`TestAgents_R6_AC2_`) | received logs | three `agent.lifecycle`, `agent.action` `start` | example | inner loop | none |
| `R8.AC2` | same (`TestAgents_R6_AC2_`) | `agent.name`, `agent.role`, `agent.kind`, `agent.pane` | `team.tsv`'s values; panes of `state/panes.tsv` | example | inner loop | none |
| `R8.AC3` | `bin/factory agents remove` one (`TestAgents_R6_AC4_`) | received logs | one `remove` with its name | example | inner loop | none |
| `R8.AC4` | stand-in whose `agent start` always fails; `bin/factory agents add` (`TestAgents_R6_AC3_`) | exit; received logs | 1; one `start-failed`, `ERROR`, its name | example | inner loop | none (`clocktest.Clock` in Go; 12 s in Bash) |
| `R8.AC5` | `list`, `kinds`, `up --dry-run`, `add <name> --dry-run` (`TestAgents_R6_AC5_`) | spool | no line | example | inner loop | none |
| `R9.AC1` | a run of `bin/factory close` (`factory-close#R6.AC1`) that exits 0 | received logs | one `round.closed`, `traceId` of the round | example | inner loop | none |
| `R9.AC2` | worktrees made so the run prints `1 still needed, 2 not needed and still there, 0 removed` | that line; the three attributes | the line; 1, 2, 0 | example | inner loop | none |
| `R9.AC3` | a run without product (exit 1); an unknown argument (exit 2) (`factory-close#R6.AC2`) | spool | no `round.closed` line | example | inner loop | none |
| `R9.AC4` | a daemon of `--daemon --interval 0.2`; `bin/factory close` enabled; again with the endpoint unset (`factory-close#R6.AC3`) | `kill -0` of `daemon.pid`'s pid | not running, both times | example | checkpoint | none |
| `R9.AC5` | spool lines of other scripts; no daemon; mock 200 | received records; `--status` | those records and `round.closed`; `0 bytes` pending | example | inner loop | none |
| `R9.AC6` | endpoint at a closed port; mock answering 503; no `bin/telemetry.py` (`factory-close#R6.AC9`) | exit status | 0 each | example | inner loop | none |
| `R9.AC7` | same | standard error; standard output | one `not all exported` line, no stack trace; output as disabled | example | inner loop | none |
| `R9.AC8` | `OTEL_EXPORTER_OTLP_TIMEOUT=500`, mock holding answers 20 s; and a stand-in `bin/telemetry.py` that exits 0 at once for `--emit` and `--stop` and runs `exec sleep 30` for `--final` (`factory-close#R6.AC8`) | elapsed time by the test; the stand-in's pid | under 6 s; under 10 s and the stand-in no longer runs | example | checkpoint | oracle: see the gap line |
| `R10.AC1` | a call behind a holder, a free call, a call that gives up after `--timeout 1`; `--once` | `factory.lock.wait.duration` points | counts add to 3; sums equal the three received `wait_ms` / 1000 ± 0.003 | example | inner loop | none |
| `R10.AC2` | two calls that take the lock, one that gives up; `--once` | `factory.lock.held.duration` points | counts add to 2; sums equal the two `hold_ms` / 1000 ± 0.002 | example | inner loop | none |
| `R10.AC3` | `res-a` by `p-7` (`wf-impl`) in `wt/repo/feat` of `B`; `res-b` with no pane outside git | point attributes | `res-a`, `completed`, `B`, `wf-impl`; `res-b`, `completed` alone | example | inner loop | none |
| `R10.AC4` | a call that waits about 2 s behind a holder; `--once`; a second call, `--once` | `aggregationTemporality`, `explicitBounds`, `bucketCounts`; point times | 1; the list of the requirements; the bucket the test computes from the received `wait_ms` and that list; start < time, and the second point of the series starts at the first one's time | example | inner loop | none |
| `R10.AC5` | two calls, `--once`, one call, `--once`; then a call with the mock at 503, `--once`, mock at 200, `--once` | wait counts per cycle | 3 over the first two; with 200, the calls of that run | example | inner loop | none |
| `R10.AC6` | only a `walden.approve` record in the spool; `--once` | metric names received | neither histogram | example | inner loop | none |
| `R11.AC1` | worktree `wt/repo/feat` with two commits not on `origin`; `--sample`; `--once` | spool; received logs | 2 `factory.git.commit` records; 2 logs | example | inner loop | none |
| `R11.AC2` | a commit with `GIT_COMMITTER_DATE` one hour back | log `timeUnixNano` | that epoch second, a literal of the test | example | inner loop | none |
| `R11.AC3` | a commit | `vcs.ref.head.revision` | the test's `git rev-parse HEAD` | example | inner loop | none |
| `R11.AC4` | a commit on branch `feat`; a commit in a worktree with `HEAD` detached | `vcs.ref.head.name` | `feat`; absent | example | inner loop | none |
| `R11.AC5` | a commit of `wt/repo/feat` | `worktree` | `pwd -P` of that folder, read by the test | example | inner loop | none |
| `R11.AC6` | a `git merge --no-ff` commit; an ordinary one | `factory.git.merge` | `true`; `false` | example | inner loop | none |
| `R11.AC7` | a commit adding a 3-line file and a binary file, removing 2 lines of another | the three counts | 3, 3, 2 | example | inner loop | none |
| `R11.AC8` | the merge commit of `R11.AC6` | the three counts | absent | example | inner loop | none |
| `R11.AC9` | a commit of `wt/repo/feat` (item `B`); a commit of `wt/repo/_integration`; a commit of `feat` merged with `--no-ff` into `_integration` before any sample | `traceId` | the test's hashes of item `B`, of the round, and of item `B` | example | inner loop | none |
| `R11.AC10` | `wf-impl` the only holder of `B`; Holder cell `wf-impl, wf-spec`; the `_integration` commit | `agent.name` | `wf-impl`; absent; absent | example | inner loop | none |
| `R11.AC11` | a commit whose subject is a marker; `full`, then `metadata` | `factory.git.subject`; every body | holds the marker; no body holds it | example | inner loop | none |
| `R11.AC12` | a second `--sample`; then `feat` merged into `wt/repo/other`, `--sample` | records appended | none; one, the merge commit | example | inner loop | none |
| `R11.AC13` | a worktree whose `.git` names a missing folder beside one with a new commit; again with the broken one removed | exit statuses; records; stderr | equal; the commit's record; no `Traceback` | example | inner loop | none |
| `R12.AC1` | two commits with 3 and 5 added, 2 and 0 deleted, 1 and 2 files; `--sample`, `--once` | sums of the three counters | 8, 2, 3 | example | inner loop | none |
| `R12.AC2` | commits of item `B` by `wf-impl`; a commit of `_integration` | point attributes | `B` with `wf-impl`; none | example | inner loop | none |
| `R12.AC3` | the commits of `R12.AC1` | `isMonotonic`, `aggregationTemporality`; point times | `true`, 1; start < time | example | inner loop | none |
| `R12.AC4` | one commit, `--sample`, `--once`; a second commit, `--sample`, `--once` | `factory.code.lines_added` over both cycles | the lines the test added in both commits | example | inner loop | none |
| `R13.AC1` | `./internal/lock` `TestLock_R4_AC8_` (`clocktest.Clock` advancing to `--timeout` with `--poll 30`, telemetry disabled) + `TestLock_R7_AC2_` and `tests/hooks.test.sh#c_R3_AC12` (telemetry enabled wait-timeout 75) | exit status; elapsed on injected clock | 75; stops at `--timeout` | example | inner loop | `clocktest.Clock` (`factory-lock`) |
| `R13.AC2` | `./internal/lock` `TestLock_R4_AC8_` (`--timeout 1 --poll 30` where holder releases after timeout) | exit status; marker file | 75; absent | example | inner loop | none |
| `R13.AC3` | `./internal/lock` `TestLock_R4_AC9_` (holder releases before `--timeout` when waiter is at head of queue) | exit status; marker file | 0; present | example | inner loop | none |
| `R13.AC4` | `./internal/cli` `TestLock_R1_AC2_`, `TestLock_R1_AC3_` and `./internal/lock` `TestLock_ValidateResourceAndSeconds` (`--timeout nope`/`1.5`/`""`, `--poll 0.5`/`0`/`-1`) | exit status; command not run; holder lock untouched | 2 each; command absent; `owner` unchanged | example | inner loop | none |
| `R13.AC5` | `./internal/cli` `TestLock_R1_AC3_` | standard error | one `with-lock:` line naming `--timeout` or `--poll` | example | inner loop | none |
| `R13.AC6` | `./internal/lock` `TestLock_R5_AC2_` (`--run-timeout` with child process) | exit status; `kill -0 <child>` after return | 124; child dead | example | inner loop | `clocktest.Clock` (`factory-lock`) |
| `R13.AC7` | `./internal/lock` `TestLock_R5_AC2_` (post hook records child liveness) | post hook file | `gone` | example | inner loop | none |
| `R13.AC8` | `./internal/lock` `TestLock_R5_AC2_` (`SIGTERM`-ignoring child, `clocktest.Clock` advancing 5x1s grace to `SIGKILL`) | exit status; child liveness | 124; child dead | example | inner loop | `clocktest.Clock` (`factory-lock`) |
| `R13.AC9` | `./internal/lock` `TestLock_R5_AC4_` (`SIGTERM`/`SIGHUP` in hold and during post-timeout kill window) | exit status; post hook file; child liveness | 143/129/143; `gone`; child dead | example | inner loop | none |
| `R13.AC10` | `./internal/lock` `TestLock_R5_AC1_` (`--run-timeout` fast exit 7 and 0) | exit status | 7; 0 | example | inner loop | none |
| `R13.AC11` | `./internal/lock` `TestLock_R5_AC1_` (`--run-timeout` empty stdin) | standard output | `[]` | example | inner loop | none |
| `R13.AC12` | `./internal/lock` `TestLock_R5_AC6_` (orphan `<lock>/group` with dead holder PID) | exit status; marker; child alive | 75; absent; child alive | example | inner loop | none |
| `R13.AC13` | `./internal/lock` `TestLock_R5_AC6_` (75 and no `.dirty` while orphan group runs) + `TestLock_R5_AC7_` (takeover 0 and `.dirty` 76 once orphan group ends) | exit status; marker; `.dirty` | 75 while alive, then 0/marker and 76/`.dirty` once dead | example | inner loop | none |
| `R13.AC14` | `./internal/lock` `TestLock_R5_AC6_` and `TestLock_R4_AC7_` | standard error | `with-lock:` line naming `process group` and PGID | example | inner loop | none |
| `R13.AC15` | `./internal/lock` `TestLock_R6_AC8_` (`--clear` while orphan group runs) | exit status; lock folder | 1; `owner` unchanged | example | inner loop | none |
| `R13.AC16` | `./internal/lock` `TestLock_R5_AC1_` and `TestLock_R6_AC4_` (`--recover` after fast exit with leftover child) | exit status; `.dirty` | 0; gone | example | inner loop | none |
| `R14.AC1` | `worktree_setup` (item `B`); `bin/factory lock` in `$WT` (plain and `--run-timeout 1`), `bin/factory approve`, `bin/factory preflight`; `--once` | `lock.run`, incident log, `walden.approve`, `delivery.preflight`: `factory.item.id`, `traceId` | `B`; `item_trace B`, computed by the test | example | inner loop | none |
| `R14.AC2` | `integration_setup`; a commit of `feat`, one of `feat` merged into `_integration` before any sample; samples; `--once` | `factory.git.commit` logs: `factory.item.id` | `B` | example | inner loop | none |
| `R14.AC3` | `bin/factory lock` outside any worktree and in an unowned worktree; `bin/factory notify`; `bin/factory agents add`; `bin/factory close`; commit of `_integration`; `--once`; `--emit` with `factory.item.id` | each record received; attributes; `--emit` exit & spool | present; no `factory.item.id`; 2 and no new line | example | inner loop | none |
| `R15.AC1` | `./internal/lock` `TestLock_R4_AC3_` (multiple queued waiters acquire strictly in turn order) | acquisition order | `W1`, `W2`, `W3` | example | inner loop | none |
| `R15.AC2` | `./internal/lock` `TestLock_R4_AC1_`, `TestLock_R4_AC3_` (new caller joins behind waiting callers even on free lock) | acquisition order | `chain`, `waiter`, `chain` | example | inner loop | none |
| `R15.AC3` | `./internal/lock` `TestLock_R4_AC2_`, `TestLock_R4_AC4_` (dead/timed-out/signaled waiter evicted, queue files cleaned) | exit statuses; queue dir empty | 75/143 cleaned; next live waiter runs | example | inner loop | none |
| `R15.AC4` | `./internal/lock` `TestLock_R4_AC6_` (OS watcher hand-over `< 1s` across 5 runs) and `TestLock_R4_AC4_` | hand-over latency | `< 1s` (`// clock-bound`) | example | inner loop | none |
| `R15.AC5` | `./internal/lock` `TestLock_R4_AC4_` (dead and own-PID stale queue entries evicted; immediate lock acquisition) | exit status; queue dir empty | 0 immediately; queue empty | example | inner loop | none |
| `R15.AC6` | `./internal/lock` `TestLock_R4_AC10_Interop050` (two factories and 0.5.0 `with-lock.sh` sharing `LOCK_DIR`) | acquisition order & cross-binary dirty/recover/clear | FIFO across factories and versions | contract | checkpoint | none |
| `R15.AC7` | `./internal/lock` `TestLock_R4_AC7_` (paced stderr waiting lines behind queued callers and on free lock) | standard error | `; 2 calls wait before this one;`; `; 1 call waits before this one;`; `is free; ...; the first is <line> (<file>)` | example | inner loop | none |

Gap lines:

- `R1.AC1`, `R1.AC2`, `NFR2`: every Go hooked command checks `internal/spool.TelemetryEnabled` in-process before touching `state/telemetry/` or starting any process, and `bin/factory lock`'s hook shell saves and restores present `round.OTelSettingNames()` across sourcing `factory.env` (`factory-lock#R3.AC3`); `tests/hooks.test.sh#c_R1_AC2` verifies zero `bin/telemetry.py` calls when disabled and uses `bin/factory close` as the enabled `bin/telemetry.py` contrast while `bin/factory lock` writes directly to the spool. Accepted.
- `R3.AC12`: injecting `SIGTERM` mid-emission can no longer be done via a sleeping stand-in `bin/telemetry.py` once `bin/factory lock` writes the spool in-process. Accepted change: `internal/lock#Options.BeforeEmit` seam (`factory-lock#R7.AC9`, `TestLock_R7_AC9_`), injecting `SIGTERM` after atomic `signal.Ignore` and asserting exactly 1 `lock.run` line with `exit_code=75`.
- `R9.AC8`: with the mock collector alone, `bin/telemetry.py --final` ends after its own 500 ms socket timeout. Accepted change: second case with a stand-in `bin/telemetry.py` running `exec sleep 30` for `--final`, plus Go `clocktest.Clock` proof in `internal/closing` (`TestClose_R6_AC8_`).
- `R1.AC3`, every criterion: `tests/lib.sh` unsets every `OTEL_*` variable and exports `FACTORY_NOTIFY_SILENT=1` so ambient settings never leak into tests and tests never notify the person running them (`R7` channel subchecks explicitly run `env -u FACTORY_NOTIFY_SILENT`). Accepted.
- `R2.AC3`: stress check (`8 x 25` concurrent 3 KB commands in Bash + `TestLock_R7_AC7_` under `-race` in Go) over atomic single-`Write` `O_APPEND`. Accepted.
- `R10.AC4`, `R10.AC5`, `R11.AC9`, `R11.AC12`, `R12.AC3`, `R12.AC4`: `commits.txt` persists recorded commits across `lifecycle.json` resets; first-parent worktree ownership keeps merged commits on their item; `cursors.json#series` keeps delta histogram/counter timestamps contiguous and deterministic across retries. Accepted.
- `R13`, `R15` (stage 3): controllability gaps on wall-clock timeouts (`--timeout`, `--poll`, `--run-timeout`, 5 s grace) and OS folder-watch hand-overs are closed by `internal/lock` seams (`Now`, `After` with `clocktest.Clock`, `Signals`, `Watch`, `PID`/`PIDAlive`/`PGIDAlive`, `factory-lock` design) and `TestLock_R4_AC10_Interop050` against the frozen 0.5.0 `internal/lock/testdata/with-lock-0.5.0.sh` fixture. Accepted.
No criterion is unverifiable.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `internal/spool.TelemetryEnabled` across `factory lock`/`notify`/`agents`/`approve`/`preflight` and `round.Folder.TelemetryEnabled` in `factory close`; hook-shell OTel preservation (`factory-lock#R3.AC3`); `tests/lib.sh` unsets `OTEL_*` and sets `FACTORY_NOTIFY_SILENT=1`; checks R1.AC1–AC2 in `tests/hooks.test.sh` and R1.AC3 across `./internal/{spool,lock,notify,agents,checks,closing,cli}` |
| `R2` | `internal/spool` (`EmitSpan`, `EmitLog`, `ItemOfWorktree`, `NewSpanID`) and `scripts/telemetry.py --emit` (for `factory close` and direct spool tests); checks R2.AC1–AC11 |
| `R3` | `internal/lock` (`lock.go`, `acquire.go`, `telemetry.go`, `factory-lock#R7`); checks R3.AC1–AC21 in `tests/hooks.test.sh` + `internal/lock` (`TestLock_R7_AC1_`–`R7_AC9_`) |
| `R4` | `internal/lock/incidents.go` and `telemetry.go` (`EmitLog` `lock.incident`, `TestLock_R7_AC6_`); checks R4.AC1–AC5 |
| `R5` | `bin/factory approve` (`internal/checks`, `internal/cli`, `factory-checks#R8.AC1`–`factory-checks#R8.AC3`, `factory-checks#R8.AC6`–`factory-checks#R8.AC7`); checks R5.AC1–AC7 |
| `R6` | `bin/factory preflight` (`internal/checks`, `internal/cli`, `factory-checks#R8.AC1`, `factory-checks#R8.AC4`–`factory-checks#R8.AC7`); checks R6.AC1–AC7 |
| `R7` | `bin/factory notify` (`internal/notify`, `internal/cli`, `factory-worktree#R4`–`factory-worktree#R6`, `TestNotify_R6_AC1_`–`TestNotify_R6_AC5_`, `TestWorktreeNotify_R6_AC6_`); checks R7.AC1–AC5 |
| `R8` | `bin/factory agents` (`internal/agents/telemetry.go`, `factory-agents#R6`, `TestAgents_R6_AC1_`–`TestAgents_R6_AC6_`); checks R8.AC1–AC5 |
| `R9` | `bin/factory close` (`internal/closing`, `internal/cli`, `factory-close#R6.AC1`–`factory-close#R6.AC5`, `factory-close#R6.AC8`–`factory-close#R6.AC9`); checks R9.AC1–AC8 |
| `R10` | `derived_metrics` and `histogram_metric` in `_export_spool`, per batch; checks R10.AC1–AC6 |
| `R11` | `_commit_records` in `sample()`, the worktree of a commit by first parents, `commits.txt`; checks R11.AC1–AC13 |
| `R12` | `derived_metrics` and `sum_metric` in `_export_spool`, per batch; checks R12.AC1–AC4 |
| `R13` | `internal/lock` (`validate.go`, `acquire.go`, `exec.go`, `hooks.go`, `recover.go`, `factory-lock#R1`, `R4`, `R5`, `R6`): `TestLock_R1_AC2_`–`R1_AC3_`, `TestLock_R4_AC7_`–`R4_AC9_`, `TestLock_R5_AC1_`–`R5_AC7_`, `TestLock_R6_AC4_`, `TestLock_R6_AC8_`; plus `references/running.md` section 5 |
| `R14` | `internal/spool` (`ItemOfWorktree` + `factory.item.id`), `scripts/telemetry_emit.py#build_record`, and `_commit_record`; checks R14.AC1–AC3 in `tests/hooks.test.sh` + Go package tests |
| `R15` | `internal/lock` (`queue.go`, `watcher_{linux,darwin,other}.go`, `acquire.go`, `factory-lock#R4`): `TestLock_R4_AC1_`–`R4_AC7_` and `TestLock_R4_AC10_Interop050` |
| `NFR1` | Go 1.22 standard library for all hooked commands (Bash 3.2 only for product hooks sourced by `factory lock`), Python 3.9 stdlib for `scripts/telemetry.py`; `tests/lint.sh` |
| `NFR2` | `spool.TelemetryEnabled` short-circuits in-process with zero subprocesses when disabled; R1 checks |
| `NFR3` | `internal/spool` isolates write errors to stderr; `bin/factory lock` handles wait `SIGINT` uniformly regardless of telemetry; R1.AC3, R2.AC5–AC7, R9.AC6–AC7 checks |
| `NFR4` | single-`Write` `O_APPEND`, no lock, no network in hooks; only `bin/factory close` runs bounded `--final`; R2.AC3, R2.AC4, R9.AC8 checks |
| `NFR5` | `internal/spool` and `--emit` write valid spool record version 1 (`end >= start`); R2.AC1 check exports every line |
| `NFR6` | command line, incident detail, notification body, and commit subject as `content`; R3.AC11, R4.AC4, R7.AC3, R11.AC11 checks |
| `NFR7` | first holder read at first wait (`pane`/`root`/`head`), commit logged at committer time; R3.AC18, R3.AC19, R11.AC2 checks |
| `NFR8` | point attributes limited to resource, outcome, item, and agent; R10.AC3, R12.AC2 checks |
| `NFR9` | capped wait, process-group `endGroup`, `<lock>/group` orphan guard in `internal/lock`; R13.AC1–AC2, R13.AC6–AC9, R13.AC12–AC15 checks |
| `NFR10` | `<resource>.queue` turns shared across factories and 0.5.0 `with-lock.sh`; R15.AC1–AC6 checks |
| `C1` | `otel-core-and-exporter` spool v1, settings rule, identifiers, `--once`, `--stop`, `--status`, and `tests/mock-collector.py` reused |
| `C2` | Stage 3: all six hooked commands in `bin/factory` (`internal/{spool,lock,notify,agents,checks,closing,cli}`), `scripts/telemetry.py` (and modules) for sampler & derived metrics; `scripts/telemetry-hook.sh` removed |
| `C3` | no new OTel environment variable; hooks read `otel-core-and-exporter` settings only |
| `C4` | `tests/hooks.test.sh` on `new_factory` + Go tests with fakes/stand-ins and `FACTORY_NOTIFY_SILENT=1`; `tests/mock-collector.py` on `127.0.0.1` |
| `C5` | `tests/lint.sh`, Go tests of all six hooked commands, and `tests/hooks.test.sh` pass; `tests/run.sh` runs at integration |
| `C6` | no vendor, host, path, or private name in tracked files |
| `C7` | sampler, export cycle, `lifecycle.json`, spool v1, and `bin/factory status` format 1 unchanged; `cursors.json` holds `series` |
| `C8` | scratch repositories with bare `origin` made by `tests/lib.sh#new_repo` (`bin/factory worktree add`) |
| `C9` | `references/running.md` section 11 catalog table rows |
| `C10` | `internal/lock` (`factory-lock`) + `references/running.md` section 5 runbook row; journal adds `group`, exit statuses/records unchanged |
| `C11` | `factory.item.id` set in `internal/spool`, `scripts/telemetry_emit.py#build_record`, and `_commit_record`; verified in `tests/hooks.test.sh` and Go tests |
| `C12` | `internal/lock` (`factory-lock`) `<resource>.queue` interoperable with 0.5.0 `with-lock.sh` (`TestLock_R4_AC10_Interop050`); invisible to `bin/factory status` and `bin/factory close` |

### Shared files

- **Stage-3 revision `setup-out` (item E) merge order:** E merges **after F (`factory-lock`), G (`factory-worktree`), H (`factory-agents`), and I (`factory-setup`) are integrated** (and after K1/K2). F provides `internal/spool` and `internal/lock` (`R3`, `R4`, `R13`, `R15`), G provides `internal/notify` (`R7`) and `FACTORY_NOTIFY_SILENT=1`, H provides `internal/agents` (`R8`), and I provides `internal/setup` (`factory init`); E updates `tests/lib.sh`, `tests/hooks.test.sh`, and `references/running.md` section 5 & 11, and removes `scripts/with-lock.sh`, `scripts/notify.sh`, `scripts/agents.py`, `scripts/telemetry-hook.sh`, `tests/with-lock.test.sh`, and `tests/agents.test.sh` (none of which F–I edit).
