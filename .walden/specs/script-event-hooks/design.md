---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-10T02:20:39Z
last_modified: 2026-12-10T02:20:39Z
approved_fingerprint: sha256:8ee72bab609a1b0f38a92cb43bb29f792bfa2c8002e516d856b8825c30274cc8
source_requirements_approved_at: 2026-12-09T22:50:57Z
source_requirements_fingerprint: sha256:f3951fce45b8d71fa65ae2f9fb554031b16da7d8d916116cb6b3f20335f31bdd
---

# Feature Design

<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-09, for the stage-2 revision readers-out -->

## Architecture

**Revision `readers-out` (stage 2, 2026-12-09).** Stage 2 removes `scripts/approve.sh`, `scripts/preflight-delivery.sh`, `scripts/close.py` (and `scripts/status.py`, `scripts/metrics.py`, `scripts/view.py`, `scripts/validate-ci-walden.sh`) and their Bash tests (`tests/approve.test.sh`, `tests/preflight.test.sh`, `tests/close.test.sh`):
- `bin/factory approve` and `bin/factory preflight` (`factory-checks`, item C — packages `internal/checks` and `internal/cli`, `factory-checks#R8.AC1`–`factory-checks#R8.AC7`; exact Go test names pinned in E's tasks) write the `walden.approve` (`R5`) and `delivery.preflight` (`R6`) spool v1 spans directly to `state/telemetry/events.jsonl` while telemetry is enabled, resolving `item` and `factory.item.id` from `board/events.jsonl` (`R2.AC9`, `R14.AC1`).
- `bin/factory close` (`factory-close`, item D — packages `internal/closing` and `internal/cli`, `factory-close#R6.AC1`–`factory-close#R6.AC5`, `factory-close#R6.AC8`–`factory-close#R6.AC9`; exact Go test names pinned in E's tasks) emits `round.closed` via `bin/telemetry.py --emit`, stops any running daemon via `daemon.lock` + `--stop`, and runs bounded `bin/telemetry.py --final` (`R9`).
- `bin/with-lock.sh`, `bin/notify.sh`, and `bin/agents.py` remain scripts until stage 3 (`scripts/telemetry-hook.sh` stays for `bin/with-lock.sh` and `bin/notify.sh`).
- `tests/hooks.test.sh` updates `R1`, `R2`, `R5`, `R6`, `R9`, and `R14` to invoke `bin/factory approve`, `bin/factory preflight`, and `bin/factory close` (populating `board/events.jsonl` through `bin/factory`), and `R1.AC3` runs `bash tests/run.sh with-lock agents` plus the Go tests of `factory-checks` (`internal/checks`, `internal/cli`) and `factory-close` (`internal/closing`, `internal/cli`) in place of the deleted `approve`, `preflight`, and `close` Bash test files.

The hooked scripts and Go commands write records to the spool of `otel-core-and-exporter`: `bin/with-lock.sh` and `bin/notify.sh` through `bin/telemetry-hook.sh` and `bin/telemetry.py --now` / `--emit`, `bin/agents.py` and `bin/factory close` through `bin/telemetry.py --emit`, and `bin/factory approve` / `bin/factory preflight` directly as spool v1 JSON lines (`internal/checks`). While telemetry is disabled no hook starts a process for it.

```
with-lock.sh ──────────┐  . bin/telemetry-hook.sh    telemetry_on: TM=1|0, no process
notify.sh    ──────────┘  TM=1 only:                 bin/telemetry.py --now / --emit …
agents.py    ── enabled? (own settings()) ─────────► bin/telemetry.py --emit …
factory approve/preflight (internal/checks) ───────► direct spool v1 O_APPEND write
factory close (internal/closing) ──────────────────► --emit round.closed; --stop; --final (bounded)
                                                                              ▼
                                                          state/telemetry/events.jsonl
```

**Revision `lock-and-git-telemetry`.** Three additions, each in the place that already holds the facts it needs:

```
with-lock.sh ── reads HERDR_PANE_ID; writes "pane" in the journal of its lock (enabled only)
             ── at its first wait behind a live holder: reads the holder's root, head, pane
             ── --emit span lock.run … pane= holder-root= holder-pane= holder-worktree=
                         b:lock.contended  s:lock.outcome            ─► telemetry.py resolves
                                                                         agent.name, lock.holder.*
sample ── for each wt/<repo>/<name> but _main: git rev-parse; git log HEAD --not --remotes
       ── factory.git.commit logs, one per commit never recorded (state/telemetry/commits.txt)
export cycle ── for each batch of the spool: lock.run spans ─► histograms factory.lock.*.duration
                                             factory.git.commit logs ─► sums factory.code.*
                                             posted with the batch, delta temporality
```

- `bin/with-lock.sh` knows whether its first try found the lock held, how the call ended, and the journal of the holder it waited behind; it passes them to `--emit`, which turns a pane into an agent and a worktree into an item, as it already turns a worktree into the item of the record ("The agent, the holder and the outcome of a lock call").
- The sampler of `factory-metrics-and-lifecycle` already reads the factory at each sample interval and keeps a state between samples; it reads the worktrees with `git` ("Commits in the sampler").
- The export cycle of `otel-core-and-exporter` reads every record of a batch before it posts the batch; it adds, to the metrics of that batch, the histograms and sums of its `lock.run` spans and `factory.git.commit` logs ("Histograms and counters in the export"). The spool keeps spool record version 1, with gauges only (`NFR5`).

Files:

| File | Change |
| --- | --- |
| `scripts/telemetry.py` | two internal modes, `--now` and `--emit`, kept out of the usage like `--daemon-loop`; for the revision: the fields `pane=`, `holder-root=`, `holder-pane=` and `holder-worktree=` of `--emit`, the commits of the sampler, and the histograms and sums of the export |
| `scripts/telemetry-hook.sh` | functions sourced by the remaining bash hooks (`with-lock.sh`, `notify.sh`); executable, as lint wants every file of `scripts/` |
| `scripts/with-lock.sh`, `scripts/notify.sh` | source `telemetry-hook.sh`, take times, write records |
| `scripts/agents.py` | enabled check and call of `bin/telemetry.py --emit` |
| `internal/checks`, `internal/cli` (`factory-checks`, item C) | `bin/factory approve` (`walden.approve`, `R5`) and `bin/factory preflight` (`delivery.preflight`, `R6`) spool v1 spans (`factory-checks#R8.AC1`–`factory-checks#R8.AC7`) |
| `internal/closing`, `internal/cli` (`factory-close`, item D) | `bin/factory close` (`round.closed`, `--stop`, bounded `--final`, `R9`; `factory-close#R6.AC1`–`factory-close#R6.AC5`, `factory-close#R6.AC8`–`factory-close#R6.AC9`) |
| `tests/lib.sh` | unsets every `OTEL_*` variable and `FACTORY_OTEL_CAPTURE` when it loads |
| `tests/hooks.test.sh` | new: the checks of this feature |
| `scripts/with-lock.sh`, revision `lock-timeouts` | the parse of `--poll`, `--timeout` and `--run-timeout`; the sleep of the wait capped at the time left; the command of `--run-timeout` in a process group of its own, which the limit and the signals end whole; the file `group` of the lock, and a holder that counts as running while its group runs (code review 1.1); the usage comment |
| `tests/with-lock.test.sh`, revision `lock-timeouts` | the checks of `R13`, one function per criterion (`r13_ac1` to `r13_ac15`), which the file runs alone when it is given their names |
| `scripts/telemetry.py`, `tests/hooks.test.sh`, revision `item-id-records` | `build_record` of `--emit` and `_commit_record` of the sampler give a record that has an item the attribute `factory.item.id`; the checks of `R14`, `c_R14_AC1` to `c_R14_AC3` |
| `scripts/with-lock.sh`, `tests/with-lock.test.sh`, `CHANGELOG.md`, revision `lock-queue` | the queue of a resource: `queue_join`, `queue_ahead`, `queue_leave`, the wait loop that tries the lock only at the call's turn, the waiting line, the usage comment; the checks of `R15`, `r15_ac1` to `r15_ac7`; one line under `[Unreleased]` |
| `references/running.md` | section 11, "What is exported": rows for `factory.git.commit`, the two histograms and the three counters (`C9`), and a sentence that their points are deltas, to be summed per series; "Files on the machine": a row for `commits.txt` |

`scripts/factory-init.sh` copies every file of `scripts/` but `factory-*` into `bin/`, so the new file reaches a factory with no change to the installer. `tests/mock-collector.py` of `otel-core-and-exporter` is reused as it is.

### Enabled or not, without a process (`R1`, `NFR2`)

`scripts/telemetry-hook.sh` is sourced by a hook after it has set `ROOT`. Its names start with `telemetry_` or `_telemetry_`, so a pre or post hook of `bin/with-lock.sh`, sourced in the same shell, does not meet them by chance. Run directly, the file prints that it is sourced, not run, and exits 2.

- `telemetry_on` sets `_telemetry_on` to `1` when telemetry is enabled and to `0` otherwise, with the rule of `otel-core-and-exporter`: enabled when `OTEL_EXPORTER_OTLP_ENDPOINT` is not empty and `OTEL_SDK_DISABLED` is not `true`, ignoring case and blanks around it. It uses only builtins and parameter expansion, with no command substitution, so it starts no process and no subshell. Blanks around a value are trimmed with `${v#"${v%%[![:space:]]*}"}` and its mirror, and `true` is matched with `case "$v" in [Tt][Rr][Uu][Ee])`, since bash 3.2 has no `${v,,}`.
- A setting comes from the environment when the name is in it, even empty (`${NAME+set}`). Otherwise from `factory.env`, read with `while IFS= read -r line || [ -n "$line" ]`, so a last line without a newline is read too: the last line that, after leading blanks, starts with `NAME=`. Its value is read as `shlex.split(…, comments=True)[0]` reads it, for the forms a factory uses: a value that starts with `"` or `'` is the text up to the next same quote, and empty when no quote closes it; a value that starts with `#` is empty; any other value runs up to the first blank or the first `#` (`${v%%[[:space:]#]*}`), as shlex ends a word at a comment.
- `telemetry_source_env <file>` replaces the bare `. "$ROOT/factory.env"` of `bin/with-lock.sh` and `bin/notify.sh`. It keeps the value of each of the eight settings of `otel-core-and-exporter` (`OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_EXPORTER_OTLP_HEADERS`, `OTEL_EXPORTER_OTLP_COMPRESSION`, `OTEL_EXPORTER_OTLP_TIMEOUT`, `OTEL_SERVICE_NAME`, `OTEL_RESOURCE_ATTRIBUTES`, `OTEL_SDK_DISABLED`, `FACTORY_OTEL_CAPTURE`) that is in the environment, even empty, in a `_telemetry_kept_<NAME>` variable (`eval` and `${NAME+set}`, builtins only); sources the file in the current shell; then exports each kept name again with its kept value. A line of `factory.env` would otherwise replace, in place, a variable that the environment gave and exported: with the endpoint in `factory.env` and `OTEL_EXPORTER_OTLP_ENDPOINT=` in the environment, the commands that `bin/with-lock.sh` runs, its call of `bin/notify.sh` from `mark_dirty`, and the hooks they start would see the endpoint and write records (`R1.AC1`, `R1.AC2`). The other names of `factory.env` (`LOCK_DIR`, `ROUND`, those of the pre and post hooks) are set as today; a setting that is only in `factory.env` stays a variable of the shell, not exported, as today. Checked on `/bin/bash` 3.2.57: an empty `OTEL_EXPORTER_OTLP_ENDPOINT` of the environment reaches `/usr/bin/env` empty after the file is read, and `LOCK_DIR` of the file is set.
- The shell of `bin/with-lock.sh --recover`, which sources the `factory.env` of the holder's factory before its post hook, uses the same function when that factory has `bin/telemetry-hook.sh`, and the bare `.` otherwise.
- A hook calls `telemetry_on` before it sources `factory.env`: `OTEL_EXPORTER_OTLP_ENDPOINT= bin/with-lock.sh …` turns telemetry off for one call, and for every hooked script that call runs, as it does for `bin/telemetry.py`.
- `telemetry_now <time name> [<id name>]` runs only when `_telemetry_on` is `1`: one command substitution of `"$ROOT/bin/telemetry.py" --now`, whose two words go to the named variables with `printf -v` (bash 3.1 and later). If that run fails, `_telemetry_on` becomes `0` and the hook writes nothing (its error passes to standard error). The caller names the variables, so a second reading of the clock does not replace a span id already drawn.
- `telemetry_emit <arguments>` runs only when `_telemetry_on` is `1`: `"$ROOT/bin/telemetry.py" --emit <arguments> > /dev/null`. Its standard error passes through and its status is ignored (`|| true`), so it changes neither the hook's output nor its exit status (`R2.AC5`, `R2.AC6`, `NFR3`).
- A hook sources the file only when it exists (`[ -f "$ROOT/bin/telemetry-hook.sh" ]`); otherwise `_telemetry_on` is `0` and `factory.env` is sourced as today. A factory whose `bin/` is older than its scripts keeps working.
- The four bash hooks run under `set -uo pipefail`. Each sets, empty, every variable that its `EXIT` trap or its helpers read, before it installs the trap: a check after it that exits 2 (no folder, not a git worktree, no commit) then runs a trap that reads only set variables. The lists are in the sections of the scripts below.

<!-- assumed: the bash reading of factory.env differs from shlex only for backslash escapes and quotes joined to other text (`"a"b`, `a\ b`, `""x`); a factory.env written as the template writes it never has them, and the Python hooks and bin/telemetry.py use shlex itself (source: otel-core-and-exporter design, "Settings"). -->

The two Python hooks check the same rule in-process: `os.environ[name]` when the name is in it, otherwise their own `settings()`, which already reads `factory.env` with `shlex.split(…, comments=True)` and keeps the last line.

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

`item-of=<path>`: when `os.path.realpath(path)` is `<real ROOT>/wt/<repo>/<name>`, exactly two folders under `wt/`, `scripts/telemetry_emit.py#item_of` finds the item in `board/STATUS.md`, section `## Items`, as the first table row whose third cell (without `` ` `` and `*`) starts with a run of `[A-Za-z0-9._-]` equal to `<name>`, taking the second cell when made of `[A-Za-z0-9._-]`. In stage 2, `bin/factory approve` and `bin/factory preflight` (`internal/checks`, `factory-checks#R8.AC2`, `factory-checks#R8.AC4`) resolve `item` and `factory.item.id` directly from `board/events.jsonl`. Any other path, a missing board/log, or no match gives no `item`, so the record belongs to the trace of the round.

**Revision `item-id-records` (round `wf-r3`, `R14`, `C11`).** The item that gives a record its trace becomes an attribute of the same record:

- `build_record` (`--emit`, for `bin/with-lock.sh` `lock.run` and incident logs): when `item_of(plain["item-of"])` gives an item, it sets `record["item"]` and `attrs["factory.item.id"] = item`. A field of the call named `factory.item.id` of any kind is refused with `BadField` (exit 2). `bin/factory approve` and `bin/factory preflight` (`internal/checks`, `factory-checks#R8.AC2`, `factory-checks#R8.AC4`) set `item` and `factory.item.id` from `board/events.jsonl` for `walden.approve` and `delivery.preflight` (`R14.AC1`). `bin/notify.sh`, `bin/agents.py` and `bin/factory close` set no item, so their records get no attribute (`R14.AC3`).
- `_commit_record` (the sampler, `R11`): when `item` is set, `attrs` gets `"factory.item.id": item`, beside `vcs.ref.head.revision`. `item` is `item_of` of the worktree that owns the commit, so a commit of `feat` merged into `_integration` before any sample keeps item `B` (`R14.AC2`). A commit of `_integration` or of a worktree that no row names has `item` `None`, and gets no attribute (`R14.AC3`).

The spool record stays version 1, the bash hooks do not change (`C11`), and neither does the export: `otel-core-and-exporter` `R5.AC2` exports a spool record with its own attributes, so the attribute reaches a backend as the other attributes do. The same rule is followed by `factory-metrics-and-lifecycle` (`item.phase`, its revision `item-id-records`) and was already followed by `_item_log` (the board logs).

### `bin/with-lock.sh` (`R3`, `R4`)

1. After `ROOT` is set and before `factory.env` is sourced: source the hook file, `telemetry_on`, and set empty `_telemetry_id`, `_telemetry_t0`, `_telemetry_t1`, `_telemetry_worktree`, `_telemetry_commit`, `_telemetry_command` and `_telemetry_timed_out`. Then `telemetry_source_env "$ROOT/factory.env"` in place of the bare `.` of that file.
2. In run mode, once the arguments are accepted (after the checks that exit 2): save the command line, `_telemetry_command="$*"`; `telemetry_now _telemetry_t0 _telemetry_id` gives the start time `T0` and the span id. While enabled, one `git rev-parse --show-toplevel HEAD` in the current folder gives the worktree and the commit at the start (`2> /dev/null || true`); outside a git worktree both stay empty. Then `trap 'with_lock_span $?' EXIT`.
3. When `mkdir "$LOCK"` succeeds: `telemetry_now _telemetry_t1` for `T1`, the time the lock was taken; the span id of step 2 stays. `journal_head` sets the commit it writes in the journal into a variable too, and that commit replaces the one of step 2 (`R3.AC10`: the commit when the call took the lock). `_telemetry_on`, `_telemetry_id`, `_telemetry_t0`, `_telemetry_t1`, `_telemetry_worktree`, `_telemetry_commit` and `_telemetry_command` become `readonly`, with the names the script already protects, before the pre hook is sourced. `_telemetry_timed_out` is not among them: step 5 sets it.
4. `trap release EXIT` replaces the trap of step 2. `release` keeps `$?` as its first statement and calls `with_lock_span` with it at each of its two ends: after the lock is removed, and after the resource is marked dirty. So a `SIGTERM`, `SIGINT` or `SIGHUP`, which the script turns into `exit 143` or `exit 129`, writes the span with that status (`R3.AC13`).
5. In the `--run-timeout` branch, before `exit 124`: `readonly _telemetry_timed_out=1`.
6. `incident <kind> <detail>` appends its line to `incidents.log` as today, then writes one log (`R4`).
7. The shell of `--recover` reads the `factory.env` of the holder's factory with `telemetry_source_env` (Architecture, "Enabled or not").

`with_lock_span <status>` writes:

```
--emit span lock.run start=T0 id=<span id> status=ok|error item-of=<worktree>
       s:lock.resource=<resource> i:exit_code=<status>
       ms:wait_ms=T0,T1   ms:hold_ms=T1,end        (only when the lock was taken)
       b:timed_out=<_telemetry_timed_out set>  b:dirty=<the .dirty file of the resource exists>
       s:worktree=<top>  s:commit_sha=<commit>    (only in a git worktree)
       c:command=<_telemetry_command>
```

`status` is `ok` for status 0 and `error` otherwise (`R3.AC4`). A call that did not take the lock (exit status 75 or 76 from `bin/with-lock.sh` itself, or a signal while it waits) has `_telemetry_t1` empty, so it has no `hold_ms` (`R3.AC12`), and its `wait_ms` runs to the end of the call ("The agent, the holder and the outcome of a lock call"). `--recover`, `--clear`, `-h` and every refused argument end before step 2, so they write no span (`R3.AC14`).

The log of an incident:

```
--emit log lock.incident severity=WARN|INFO item-of=<worktree>
       id=<span id>                                  (run mode only: when _telemetry_id is not empty)
       s:lock.resource=<resource> s:lock.incident=<kind> c:lock.incident.detail=<detail>
```

`WARN` for `dirty`, `timed-out` and `recover-failed`, `INFO` otherwise (`R4.AC3`). In run mode the log carries the span id and the worktree of its call, so it has the `spanId` and the `traceId` of its `lock.run` span (`R4.AC5`). `--recover` and `--clear` have no span and no worktree: their logs belong to the round.

<!-- assumed: "the text of the incident line" of R4.AC4 is its detail, the fourth field of the line in incidents.log; its time, resource and kind are the log's time and attributes (source: R4.AC2, R4.AC4). -->
<!-- assumed: a call that ends with 75 or 76 took no lock; its commit_sha is the commit of the worktree at the start of the call (source: R3.AC10 names the moment the lock was taken, which such a call does not have). -->

### The agent, the holder and the outcome of a lock call (`R3.AC15` to `R3.AC21`)

Changes to `scripts/with-lock.sh`, all inside the branches that run only while `_telemetry_on` is `1`, but the signal traps:

1. Step 1 also sets, empty, `_telemetry_contended`, `_telemetry_signal`, `_telemetry_holder_root`, `_telemetry_holder_head` and `_telemetry_holder_pane`.
2. **Signals.** After the lock is taken, the traps `trap 'exit 129' HUP` and `trap 'exit 143' INT TERM` become `trap '_telemetry_signal=1; exit 129' HUP` and `trap '_telemetry_signal=1; exit 143' INT TERM`. An assignment in a trap changes no status and no output, so it is kept whether telemetry is enabled or not. `_telemetry_signal` is not made `readonly`. **Before** the lock is taken, in run mode and only while `_telemetry_on` is `1`, step 2 of the first version also installs, after `trap 'with_lock_span $?' EXIT`, `trap '_telemetry_die 1 HUP' HUP`, `trap '_telemetry_die 2 INT' INT` and `trap '_telemetry_die 15 TERM' TERM`. `_telemetry_die <number> <name>` sets `_telemetry_signal=1`, removes the traps on `EXIT`, `HUP`, `INT` and `TERM` (`trap - EXIT HUP INT TERM`), kills the sleep of the wait loop when one runs, calls `with_lock_span $((128 + <number>))`, and sends the same signal to its own shell (`kill -s <name> $$`), whose action is the default again: the call dies of the signal, as it does without telemetry, so a caller sees the same end (a shell sees 129, 130 or 143; Python sees a negative return code) (`NFR3`). One end differs, and `NFR3` names it: a `SIGINT` sent to the waiting call alone, not to its process group. Without telemetry, bash in a foreground `sleep` waits for that command, and goes on when the command did not die of the signal, so the call keeps waiting and runs its command; with telemetry, `wait` returns and `_telemetry_die 2 INT` ends the call (round 1, finding 1.1, reproduced on bash 5.3). Keeping `INT` out of the traps before the lock would lose the `interrupted` span of a Ctrl-C to the process group, and a trap that waits for the sleep to end would still differ during the other foreground commands of the loop (`cat`, `find`), so the traps stay as they are. While `_telemetry_on` is `1`, the `EXIT` trap of step 2 is `trap '_telemetry_status=$?; trap "" HUP INT TERM; with_lock_span "$_telemetry_status"' EXIT`: it keeps the status first and then ignores the three signals while it writes the span, as `release()` does, so a signal that arrives while `--emit` runs for a call that ends with 75 or 76 cannot start `_telemetry_die` and write a second `lock.run` span with the same span id (`R3.AC12`: one span; round 0, finding 0.7). The call then ends with its own status. While telemetry is disabled the trap is the one of the first version. Bash runs a trap only after its foreground command ends, so while `_telemetry_on` is `1` the wait loop runs `sleep "$POLL" & _telemetry_sleep=$!; wait "$_telemetry_sleep"` in place of `sleep "$POLL"`: `wait` returns at once when a trapped signal arrives, so the call ends as fast as it does today. While telemetry is disabled the loop and the signals are as in the first version. On bash 5.3 the `EXIT` trap of the first version also runs when an untrapped signal ends the shell, with `$?` = 0 (round 0, reproduced): the traps above end that case, so a waiter killed by a signal writes one span with `exit_code` 128 + its signal (`R3.AC3`, `R3.AC12`) and `lock.outcome` = `interrupted` (`R3.AC16`).
3. **The holder found.** In the wait loop, after the checks that remove a stale lock and before the check of `--timeout`, that is at the first try that finds the lock held by a live or not yet signed holder: when `_telemetry_on` is `1` and `_telemetry_contended` is empty, `_telemetry_contended=1`, and the journal of the holder is read with `read -r … < file` (builtins, `2> /dev/null || true`): the first line of `$LOCK/root` into `_telemetry_holder_root`, the first line of `$LOCK/head` (the holder's worktree) into `_telemetry_holder_head`, the first line of `$LOCK/pane` into `_telemetry_holder_pane`. They are read once: the holder is the first one found, also when the call waits behind others after it. A lock removed as left by a dead holder does not make a call contended: the call never waited behind a running holder (`R3.AC15`).
4. **The journal of this call.** After `mkdir "$LOCK"` succeeds, when `_telemetry_on` is `1` and `HERDR_PANE_ID` is set and not empty: `printf '%s\n' "$HERDR_PANE_ID" > "$LOCK/pane"`, before `owner` is written. The journal gains one file, which holds a pane identifier and no path; `owner`, `root` and `head`, which `bin/factory status` reads, are unchanged (`C7`). While telemetry is disabled the file is not written, so a disabled call leaves the lock folder as today.
5. `_telemetry_contended` and the three holder variables join the `readonly` line of step 3 of the first version.

`with_lock_span <status>` adds to its fields:

```
b:lock.contended=<true when _telemetry_contended is set, else false>
s:lock.outcome=<outcome>
pane=<HERDR_PANE_ID>                                  (only when set and not empty)
holder-root=<root> holder-pane=<pane> holder-worktree=<head>
                                                      (only when contended and the holder's root was read;
                                                       each of the other two only when read)
ms:wait_ms=T0,T1  ms:hold_ms=T1,end                   (when the lock was taken: unchanged)
ms:wait_ms=T0,end                                     (when it was not)
```

`<outcome>`, in this order (`R3.AC16`):

| Condition | `lock.outcome` |
| --- | --- |
| `_telemetry_timed_out` is set | `run_timeout` |
| `_telemetry_signal` is set (a signal in the wait or in the hold) | `interrupted` |
| the lock was not taken (`_telemetry_t1` empty) and the status is 75 | `wait_timeout` |
| the lock was not taken and the status is 76 | `dirty` |
| the status is 0 | `completed` |
| any other status (a command that failed, a pre hook that failed: 70) | `failed` |

`wait_timeout` and `dirty` apply only to a call that did not take the lock, and a command that itself exits 75 or 76 under the lock is `failed` (`R3.AC16`, as amended after round 0).
The wait of a call that did not take the lock runs from its start to its end (`R3.AC5`, as amended after round 0), so every `lock.run` span is one observation of the wait histogram (`R10.AC1`).

**`--emit` resolves them** (`scripts/telemetry.py#build_record`), only for a span:

- `pane=<pane>` → `agent.name` = the first column of the first row of `state/panes.tsv` of `ROOT` that has at least three tab-separated columns and whose second column, stripped, equals `<pane>` (`R3.AC17`). No such row, or no file: no attribute.
- `holder-root=<path>`: when `os.path.realpath(path)` is not `os.path.realpath(ROOT)`, `lock.holder.other_factory` = `true`, and `holder-pane=` and `holder-worktree=` are ignored (`R3.AC20`). Otherwise `holder-pane=` gives `lock.holder.agent` by the same lookup (`R3.AC18`), and `holder-worktree=` gives `lock.holder.item` = `item_of(<path>)`, when it has one (`R3.AC19`). Without `holder-root=` the other two are ignored.
- An empty value of any of the four drops it, as for `s:`.

So the agent of a holder is the agent of the pane the holder recorded when it took the lock, looked up in the table of the factory when the waiting call ends; panes change only when `bin/agents.py` starts or removes an agent (`NFR7`).

**The duration.** `wait_ms` = round((T1 − T0) × 1000) and `hold_ms` = round((end − T1) × 1000), where `end` is the record's end after its clamp, and the span runs from T0 to that end, both with 6 decimals: the sum differs from the duration by at most 1 ms of rounding (`R3.AC21`). The first version already writes them this way; the revision adds the proof.

### The limits of a call (`R13`, revision `lock-timeouts`)

All of it is in `scripts/with-lock.sh`, and none of it starts a process or writes a record that the script did not start or write before.

**Whole seconds** (`R13.AC4`, `R13.AC5`). The three options read their value with one helper, `seconds <option> <value>`, in the loop that reads the arguments. The value must be one or more digits (`case "$v" in ''|*[!0-9]*)`); its leading zeros are dropped (an empty rest is 0), so `08` is 8 and not an octal error in the arithmetic of the wait. A rest of more than 9 digits is taken as 999999999 seconds (about 31 years), because bash arithmetic wraps above 2⁶³ − 1 and a wrapped value would be negative, which the script reads as no limit (round 0, finding 0.6). `--poll` must also be at least 1. A value that fails, or an option given as the last argument with no value, prints `with-lock: <option> needs whole seconds` (with `, at least 1` for `--poll`) on standard error and exits 2. The `${2:?…}` expansions go: bash exits 1 when they fail, and prints a line that does not start with `with-lock:`. The check runs before "The call is accepted", so a refused value writes no `lock.run` span (`R3.AC14`) and takes no lock.

**The wait** (`R13.AC1` to `R13.AC3`). The loop keeps `waited`, the seconds it has slept. Before each sleep it takes `nap=$POLL`, and when `TIMEOUT` is greater than 0 and `TIMEOUT - waited` is smaller, `nap` becomes that difference. It prints `waiting ${nap}s`, sleeps `nap` (with telemetry, the backgrounded `sleep` and `wait` that are there now, given `nap`), and adds `nap` to `waited`. The test of the limit, `waited -ge TIMEOUT`, stays where it is, after the try to take the lock. So with `--timeout 1` and the default poll, the call tries, sleeps 1 second, tries once more and exits 75. A call never gives up before it has slept its limit, and gives up one try after it. A holder that releases the lock before the limit is found by the next try, at most `--poll` seconds later.

**The process group of the command** (`R13.AC6` to `R13.AC11`). Under `--run-timeout` the command is started with job control on for that one line:

```
set -m
sh -c 'echo "$$" > "$1" && shift && exec "$@"' with-lock "$LOCK/group" "$@" < /dev/null &
_with_lock_cmd_pid=$!
_with_lock_cmd_group=$_with_lock_cmd_pid
set +m
```

The job is the `sh`, the leader of its own group, so `$$` is the group. It writes it to `$LOCK/group`, then becomes the command by `exec`, which keeps the pid, so `_with_lock_cmd_pid` is the command's pid as before. The job writes the file itself, before the command runs, so the file is there even when the call dies right after the fork. When it cannot write it (the folder is gone), the command does not run. `with-lock` is the name in the errors of that `sh`; a command that does not exist exits 127, as before (code review 1.1; the line was `"$@" < /dev/null &`).

With job control on, bash puts a background job in a process group of its own, whose identifier is the pid of the job; `set +m` right after it turns job control off again for the rest of the script, so the timer subshell and the hooks stay in the group of the call. Job control would leave the standard input of the job as it is: `< /dev/null` keeps what bash gives a background command without job control, an empty input (`R13.AC11`). Checked on bash 5.3 under a pseudo-terminal (`pty.fork`): the job's group is its pid, the call keeps the group of its caller, and the terminal keeps its foreground group. Bash 3.2 is checked by the `tests (macos-latest)` job of CI, which runs `tests/with-lock.test.sh`.

`end_group <pgid>` ends a group: `kill -TERM -- -<pgid>`, then `kill -CONT -- -<pgid>`, so a process stopped by a read from the terminal gets the signal at once. It then checks, once a second for up to 5 seconds, `kill -0 -- -<pgid>`; when the group is still there, `kill -KILL -- -<pgid>`, and up to 5 more checks. A group still there after them (a process stuck in the kernel) gets one line on standard error, `with-lock: processes of the command still run after SIGKILL (group <pgid>)`, and the call goes on. Every `kill` has `2> /dev/null || true`.

`_with_lock_cmd_group` holds the group of the command apart from `_with_lock_cmd_pid`. The pid is cleared once the call has waited for the command's process, as now; the group is cleared only once nothing is left of it to end (round 0, finding 0.1).

- The timer subshell keeps its sleep of `--run-timeout` seconds, with its trap that ends it on `SIGTERM` or `SIGINT` during that sleep. Once the sleep is over it ignores both (`trap '' TERM INT`), so whoever kills it from then on waits for it instead of stopping it halfway. Then, as now, it tests that the command's process still runs, writes `$LOCK/timed-out` and its message, and calls `end_group "$_with_lock_cmd_group"` in place of its signals to that one pid (`R13.AC6`, `R13.AC8`).
- The call waits for the command's process, clears the pid, then kills the timer and waits for it, as now. A timer still in its sleep ends at once; a timer ending the group ignores the kill, and the wait lasts until `end_group` has returned. Then the group is cleared when `$LOCK/timed-out` does not exist (the command ended before the limit: what it left in its group stays, as today), or when `kill -0 -- -<group>` fails. With `$LOCK/timed-out` the call exits 124, so `release` and the post hook run once no process of the group is left (`R13.AC7`). Otherwise it exits with the command's status (`R13.AC10`).
- `release` first stops the timer and waits for it, as now; by the rule above, this lets a timer that is ending the group finish. Then, when `_with_lock_cmd_group` is set and `kill -0 -- -<group>` succeeds, it calls `end_group` on it. It clears the group, and waits for the pid when the pid is set. This replaces its `kill -TERM` of the pid. It is the path of a `SIGTERM`, `SIGINT` or `SIGHUP` that comes during the run, and also of one that comes while the call waits for the timer after the limit (`R13.AC9`). In that second case the pid is already empty, and the group is not. A `SIGINT` typed in a terminal no longer reaches the command directly, since the command is not in the foreground group; it reaches the call, whose trap exits 143, and `release` ends the group.
- Without `--run-timeout`, the command runs in the foreground, in the group of the call, as now.

**The group of a holder that is gone** (`R13.AC12` to `R13.AC15`, code review 1.1; decision 26 of round `wf-r3`, option (c)). A `SIGKILL` to the group of the call ends the call and its timer, not the command's group. The lock then has an owner whose pid is gone, and a `group` file whose processes run. The rule of a running holder becomes:

```
group_runs() {   # the group of the holder's command still has a process
  local g
  g=$(cat "$LOCK/group" 2> /dev/null || true)
  case "$g" in ''|*[!0-9]*) return 1 ;; esac
  kill -0 -- "-$g" 2> /dev/null
}
holder_runs() {  # its pid, or its command's group
  local owner pid
  owner=$(cat "$LOCK/owner" 2> /dev/null || true)
  pid=${owner%% *}
  if [ -n "$pid" ] && kill -0 "$pid" 2> /dev/null; then return 0; fi
  group_runs
}
```

- The wait loop takes the holder as gone with `[ -n "$pid" ] && ! holder_runs` in place of its own `kill -0` of the pid, so a lock whose group runs is waited for (`R13.AC12`), and `--timeout` gives up on it with 75 as on any holder. Once no process of the group is left, the loop goes on as for any dead holder: it removes the lock, or marks the resource dirty when `post-owed` is there (`R13.AC13`). Nothing else of the loop changes.
- While it waits behind such a lock, its line is `with-lock: <resource> is held by process group <g> of a holder that is gone (<owner>); waiting <n>s` in place of `is held (<owner>)` (`R13.AC14`). The test is the holder's pid gone and `group_runs`.
- `--clear` and `--recover` already ask `holder_runs`, so both wait for a group that the dead holder still answered for. `--clear` exits 1 and leaves the lock (`R13.AC15`); when the pid is gone, its line is `with-lock: <resource> is held by process group <g> of a holder that is gone: nothing to clear`. `--recover` says the same in its own words, `with-lock: the processes of the command of <resource> still run (process group <g>): wait for them`. A dirty mark that comes while such a group runs is never made: the wait loop marks only once the group is empty.
- The file says that the call still answers for the group, and it goes where the call lets the group go (round 0 of the guard, finding 2.1): next to `_with_lock_cmd_group=""` after the wait for the command, when the command ended before the limit or nothing is left of the group (`rm -f "$LOCK/group"`); and in `release`, after the `end_group` of a signal, in the same place. So the processes that a command leaves on purpose when it ends before the limit (requirements, Out Of Scope) never hold the lock. A call whose post hook then fails leaves a dirty lock without `group`, and `--recover` and `--clear` work on it as before (`R13.AC16`). `release` removes the lock folder with what is left of the journal, as before.
- The one path left on which `group` outlives what the call answered for: a `SIGKILL` between the end of the command and that `rm`, a few instructions. The processes the command left then keep the lock until they end (Failure Modes).
- Without `--run-timeout` there is no `group` file, and a lock behaves as before.

The usage comment at the top of the script says that `--timeout` and `--poll` take whole seconds, that a call gives up within one try of its limit whatever `--poll` is, that `--run-timeout` ends the whole process group of the command, and that the lock stays held while a process of that group runs after its call is gone (`C10`).

**The runbook** (round 0 of the guard, finding 2.5). One row in the table of `references/running.md`, section 5, after the row of a dirty resource: the symptom `bin/with-lock.sh` waits, or exits 75, with `is held by process group <g> of a holder that is gone`; the cause, a call killed (`SIGKILL`) while its command ran under `--run-timeout`, whose processes still run and keep the lock; what to do: `pgrep -l -g <g>` shows them, `kill -- -<g>` ends them with the operator's OK when the command is theirs, and the next call frees the lock, or marks the resource dirty when a post hook was owed (the row above).

<!-- assumed (revision lock-timeouts): the 5 seconds of grace after `SIGTERM` and the `SIGKILL` that follows are the ones the script already gives the command's process (`R13.AC8`), now applied to its group. -->

### The queue of a resource (`R15`, revision `lock-queue`)

All of it is in `scripts/with-lock.sh`, in run mode, before the lock is taken. The lock, its journal, the hooks, `--run-timeout`, `--clear`, `--recover` and the records do not change (`C12`).

**The turns.** The queue of a resource is the folder `<resource>.queue` of the lock folder, beside `<resource>.lock`, so every factory that names the resource and shares the lock folder sees the same queue (`R15.AC6`). A waiting call holds one file there, named by its turn: a positive integer with no leading zero, a smaller number being an earlier turn. The file holds one line, `<pid> <factory folder>`. `bin/factory status` and `bin/factory close` (`internal/round`) read only the names of the lock folder that end with `.lock`, so the queue is invisible to them, as `C12` asks.

- `queue_join`, right after the first try of a call that fails. `[ -d "$QUEUE" ] || mkdir -p "$QUEUE"`, so the folder costs a process only to the call that makes it. The largest number among its files, read with a glob (`for e in "$QUEUE"/*`) and bash arithmetic (`10#<name>`), builtins only. The line written to the call's own file `$LOCKS/.<resource>.queue.<pid>` (a redirection, no process), then `ln` of that file to `<largest + 1>`, and to the next number for as long as `ln` fails because that name exists. The call keeps its own file until it leaves, to link its turn again (below). `ln` does not replace a name, so two calls that join at the same moment get two numbers, and a file has its whole line from the moment it has its name, as the dirty mark does (`mark_dirty`). A call that joins after another one has joined sees that one's file, so its number is larger. When `ln` fails and the name does not exist (a folder that cannot be written), the call prints `with-lock: cannot join the queue of <resource>: waiting without a turn` and waits as a call that has no turn yet: it tries the lock whenever no live call waits.
- `queue_ahead`, at each try. For each file of the folder whose number is smaller than the call's turn (every file, while the call has none), it reads the line with `read -r` and asks `kill -0` of its pid. A pid that runs counts in `AHEAD`, and the first of them, the smallest number, is kept as `FIRST`: its path and its line `<pid> <factory folder>`, for the waiting line. A pid that does not run is a call that is gone. So is the call's own pid (`$$`) in a file that is not its turn (every file, while it has none): the system gave the pid of a call that is gone to this call, which would otherwise count itself ahead and wait for itself without end (finding 0.6). A gone call's file is read again and removed (`rm -f`) only when it still holds that pid, so a number that a call joining at that moment has just linked is left to it; the same `rm -f` removes that call's own file `$LOCKS/.<resource>.queue.<pid>`, except when the pid is `$$`, whose own file is the call's (finding 0.7). The file does not count (`R15.AC3`, `R15.AC5`). A file whose name is not a number, or whose line has no pid, is left alone and does not count. While the call has a turn, it then reads `$QUEUE/<turn>`: when that name is missing or holds another pid (removed by hand, or by the race of two calls removing one gone file, Failure Modes), the call links its own file again with `ln`, at its turn when the name is free, else at the next free number after the largest, as a join does. It starts no process but the `rm` of a call that is gone and that `ln`.
- `queue_leave` removes `$QUEUE/<turn>` only when its line holds the call's own pid (`$$`), and the call's own file `$LOCKS/.<resource>.queue.<pid>`, in one `rm -f`. It runs right after `mkdir` of the lock succeeds, before the journal is written, and on the end of a call that did not take the lock. A call without a turn removes nothing.

**The wait loop** becomes, in the order of its steps:

```
while :; do
  the resource is dirty → refuse, 76                                  (as today)
  queue_ahead
  if AHEAD is 0 and mkdir "$LOCK" succeeds → break                    (its turn, and a free lock)
  if the call has no turn → queue_join                                (its wait begins)
  if the lock exists → a dead holder: mark the resource dirty, or remove the lock and continue;
                       an unsigned lock older than a minute: remove it and continue;
                       the holder found, for telemetry                (as today)
  --timeout reached → 75, the line "is still held after <s>s"         (as today)
  the waiting line; sleep nap; waited += nap                          (as today)
done
queue_leave
```

- A call tries `mkdir` only when no live call waits before it. A call that arrives while calls wait counts all of their files, does not try the lock even when it is free, and joins after them (`R15.AC2`). A call that finds the resource free and nobody waiting takes the lock at its first try, without joining and without a process more than today (`R15.AC5`); the files of calls that are gone are removed on the way.
- When the holder releases the lock, the call whose turn is the first among the live ones is the only one that tries it, at its next try, at most `--poll` seconds later (`R15.AC1`, `R15.AC4`). The calls behind it count it and wait. Once it holds the lock its file is gone, and the next call becomes the first.
- A call that is gone is skipped, and its file removed, by the next try of any call behind it or of a call that arrives. Its turn passes to the next live call at that call's next try (`R15.AC3`, `R15.AC4`). A call that ends by itself removes its own file; a call killed with `SIGKILL` leaves it, and `kill -0` decides.
- The checks of a dead holder and of an unsigned lock now run under `[ -d "$LOCK" ]`, since a call can wait while the lock is free. So does the reading of the holder found: `lock.contended` is set only when a holder was found, as the requirements' note on the records says. Any waiting call can still remove the lock of a dead holder or mark the resource dirty; `mark_dirty` makes one mark.
- `--timeout` counts the sleeps as today (`R13.AC1`, `R13.AC2`). The turn of `R13.AC3` is the condition `AHEAD is 0` of the loop.

**The end of a call that did not take the lock** removes its file on each path where the call ends by itself (75, 76, a signal):

- telemetry disabled: in run mode, before the loop, `trap queue_leave EXIT`. It prints nothing and changes no exit status. A signal to a waiting call keeps its default action, as today (`NFR3`); whether bash runs the `EXIT` trap then does not matter, since the file left behind is that of a call that is gone;
- telemetry enabled: the `EXIT` trap of step 2 ("The agent, the holder and the outcome of a lock call", item 2) calls `queue_leave` after it ignores the three signals and before `with_lock_span`, and `_telemetry_die` calls it before it sends the signal to its own shell, since it removes the `EXIT` trap first;
- once the lock is taken, `trap release EXIT` replaces both, and the file is already gone.

**The waiting line** (`R15.AC7`). When `AHEAD` is greater than 0, the line gives it before `; waiting <n>s`:

```
with-lock: q1 is held (<owner>); 2 calls wait before this one; waiting 1s
with-lock: q1 is held by process group <g> of a holder that is gone (<owner>); 1 call waits before this one; waiting 1s
with-lock: q1 is free; 2 calls wait before this one; the first is 4242 /path/of/factory (/path/of/locks/q1.queue/3); waiting 1s
```

While the lock is free, the line names `FIRST`, the call that the others wait for: its pid, its factory folder and the path of its file. A pid that the system gave again to another process makes the queue wait on a free lock (Failure Modes), and the line then says which process and which file to look at. While the lock is held, the holder is what the calls wait for, and the line names it as today. With `AHEAD` at 0 the lines are those of today. No script of the repository reads a waiting line; the checks that read one are `r13_ac3`, `r13_ac14` and those of this revision (`grep -rn 'is held\|waiting [$0-9{]\|with-lock: ' tests scripts references`).

The line of a call that gives up keeps its form, `with-lock: <resource> is still held after <s>s (<…>)`, because `scripts/telemetry_commands.py#LOCK_BUSY` reads it to give a failed tool call `error.type` = `lock_busy`. The parenthesis gives the owner of the lock, as today, or, when the lock is free and calls wait before this one, `<n> calls wait before this one; the first is <pid> <factory folder> (<file>)`.

**The usage comment** gains a paragraph after "The limits": the calls that wait for a resource take turns in the order in which they began to wait; a call takes a free lock only when no live call waits before it, so a call that asks while others wait goes behind them; a call that is gone loses its turn; `<resource>.queue` holds one file per waiting call, named by its turn and holding `<pid> <factory folder>`, linked from the call's own file `.<resource>.queue.<pid>` of the lock folder; a file of either kind whose process is not a waiting `with-lock.sh` can be removed by hand: while the lock is free, the waiting line names the first file that the calls wait for; a call of an older `with-lock.sh` does not see the queue. The sentence on the files of the lock folder names `<resource>.queue` and `.<resource>.queue.<pid>`.

**`CHANGELOG.md`**, under `[Unreleased]`, `### Changed`: one line that says that `bin/with-lock.sh` gives a busy lock to the call that has waited longest, that a call that releases a lock and asks for it again waits behind the calls already waiting, that a waiting call that has ended loses its turn, and that a factory gets the queue with `scripts/factory-init.sh <factory-dir> --update-scripts`.

<!-- assumed (revision lock-queue): the turn is taken at the first try that fails, not before the first try: a call on a free resource then writes no file and starts no process (`R15.AC5`). The cost is the window between that try and the `ln`, in which a call that arrives can pass it (Failure Modes); the requirements state it in their note on the order (finding 0.2). -->

### `bin/factory approve` (`R5`)

In stage 2, `bin/factory approve` (`factory-checks`, item C — `internal/cli` and `internal/checks`, `factory-checks#R8.AC1`–`factory-checks#R8.AC3`, `factory-checks#R8.AC6`–`factory-checks#R8.AC7`) replaces `scripts/approve.sh`. After CLI argument checks pass (`R5.AC7` — bad arguments emit nothing), `approve` captures `start` and registers a `defer` writing one spool v1 span named `walden.approve` to `state/telemetry/events.jsonl` while telemetry is enabled, carrying `start`, `end`, non-zero 16-hex `span_id`, `status` (`ok`/`error`), `walden.phase`, `walden.feature` (when resolved), `exit_code`, `approve.outcome` (`approved`/`refused`/`unchecked`), `approve.reason` (first refusal line without leading prefix on exit 1, `R5.AC5`), `worktree` and full `commit_sha` (when resolved), and `item` plus `factory.item.id` resolved from `board/events.jsonl`. On spool write failure it prints one warning naming `state/telemetry` on stderr without changing exit status or stdout.

### `bin/factory preflight` (`R6`)

In stage 2, `bin/factory preflight` (`factory-checks`, item C — `internal/checks` and `internal/cli`, `factory-checks#R8.AC1`, `factory-checks#R8.AC4`–`factory-checks#R8.AC7`) replaces `scripts/preflight-delivery.sh`. After CLI argument checks pass (`R6.AC7` — bad arguments emit nothing), `Preflight` captures `start` and registers a `defer` writing one spool v1 span named `delivery.preflight` to `state/telemetry/events.jsonl` while telemetry is enabled, carrying `start`, `end`, non-zero 16-hex `span_id`, `status` (`ok`/`error`), `exit_code`, `delivery.outcome` (`passed`/`refused`/`unchecked`), `delivery.findings` (count of `REFUSED` lines), `delivery.features` (`--all` or space-joined features, omitted when none), `worktree` and full `commit_sha` (when resolved), and `item` plus `factory.item.id` resolved from `board/events.jsonl` when the worktree belongs to an item. On spool write failure it prints one warning naming `state/telemetry` on stderr without changing exit status or stdout.

### `bin/notify.sh` (`R7`)

After the check of the title, before `factory.env` is sourced: source the hook file, `telemetry_on`; then `telemetry_source_env "$ROOT/factory.env"` in place of the bare `.` of that file. The channel is `herdr` when Herdr showed it, `desktop` when `osascript` or `notify-send` did, and `bell` otherwise. After its last line of output:

```
--emit log operator.notify body=<title, with "[ROUND] " in front as the script writes it>
       s:notify.channel=<channel> c:notify.body=<body>
```

The help text is lines 2 to 12 of the script: nothing is added above line 13.

### `bin/agents.py` (`R8`)

`telemetry_log(action, name, severity="INFO", row=None, pane=None)`: when enabled, `subprocess.run([<ROOT>/bin/telemetry.py, "--emit", "log", "agent.lifecycle", "severity=…", "s:agent.action=…", "s:agent.name=…", …], stdin=DEVNULL, stdout=DEVNULL)`, standard error inherited. A missing `bin/telemetry.py` prints no raw error: `add` and `remove` print once, on standard error, `agents: telemetry: no bin/telemetry.py`, and `up` prints instead its line about the daemon, `agents: the telemetry daemon did not start (no bin/telemetry.py): bin/telemetry.py --daemon starts it`. Any other `OSError` prints `agents: telemetry: <strerror>` on standard error. In each case the command goes on (revision `agents-up-errno`, round `wf-r3`; the sentence of before named the raw error of a missing file).

- `start_agent`, after its line `started …`: `start`, with `agent.role` and `agent.kind` from the row and `agent.pane` (`R8.AC1`, `R8.AC2`).
- `start_agent`, in the `else` of its loop, just before `die`: `start-failed`, `ERROR`, with the same attributes (`R8.AC4`).
- `cmd_remove`, after its line `removed …`: `remove`, with `agent.pane` of the recorded pane (`R8.AC3`). The pane is kept in a variable, `pane = panes[name]["pane"]`, before `del panes[name]`.

`list` and `--dry-run` never reach these points (`R8.AC5`).

<!-- assumed: "fails to start an agent" of R8.AC4 is the start that Herdr refused after the four tries of start_agent; a check that stops the command before anything is started (a bad row, no role file) is a refused command, not a failed start (source: scripts/agents.py#start_agent, R8.AC4's acceptance check). -->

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

- `tests/lib.sh` unsets `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_EXPORTER_OTLP_HEADERS`, `OTEL_EXPORTER_OTLP_COMPRESSION`, `OTEL_EXPORTER_OTLP_TIMEOUT`, `OTEL_SERVICE_NAME`, `OTEL_RESOURCE_ATTRIBUTES`, `OTEL_SDK_DISABLED` and `FACTORY_OTEL_CAPTURE` when it loads. Once the scripts are hooked, an existing test run in a shell with an endpoint would write a spool, and `bin/factory close` would send it to that collector.
- `tests/hooks.test.sh` follows the frame of `tests/telemetry.test.sh`: `bash tests/hooks.test.sh <criterion> …` runs only the named criteria and fails on an unknown name; each criterion is one function with its own scratch factory; each check ends its name with `(script-event-hooks <criterion>)`; the function ends with `ok    criterion holds (script-event-hooks <criterion>)` only when at least one check ran and none failed; run whole, the file ends with `every criterion of script-event-hooks holds (94)`, over the 94 criteria other than `R1.AC3`, listed literally.
- A check enables telemetry by a line in the scratch `factory.env` or a variable on the command line, with the endpoint of a mock collector of `tests/mock-collector.py`. It reads the spool as JSON lines, and what a backend receives by running `$F/bin/telemetry.py --once` and reading the mock's `requests.jsonl`.
- Stand-ins, first in `PATH`: a subcommand-aware JSON stand-in `walden` (on `status <feat> --json`, prints `{"ok":true,"result":{"documents":[{"name":"requirements.md","status":"in-review","fresh":true},{"name":"design.md","status":"in-review","fresh":true},{"name":"tasks.md","status":"in-review","fresh":true}]}}` with exit 0 unless toggled to exit 1 for the `unchecked` case of `R5`, and exits 0 on `review approve` and `release check`), a Herdr that keeps tabs, panes and agents in a file (the one of `tests/agents.test.sh`, copied, with a switch that makes `agent start` fail), and `herdr`, `osascript` and `notify-send` for `bin/notify.sh`, which the test copies from `scripts/notify.sh` over the scratch factory's replacement. In `worktree_setup` and `three_approvals`, `team.tsv` and `state/panes.tsv` define an orchestrator and a reviewer so `bin/factory item add`, `bin/factory assign`, and `bin/factory review submit` populate `board/events.jsonl` (using `HERDR_PANE_ID` for those panes, and `HERDR_PANE_ID` unset as assistant for `bin/factory approve B ...`). No check reaches a real Herdr, notifies the person who runs it, or leaves `127.0.0.1`.
- The checks of `R11` and `R12` make their repositories with `tests/lib.sh#new_repo` (a seed, a bare `origin`, a checkout, and a worktree added by `bin/worktree.sh`), commit in the worktree with `tgit`, and run `$F/bin/telemetry.py --sample` with the Herdr stand-in of `tests/lib.sh#fake_herdr`, as `tests/lifecycle.test.sh` does (`C8`). A second factory for `R3.AC20` is a second run of `scripts/factory-init.sh` with the same `LOCK_DIR`.
- The checks of `R10` and `R12` read the `histogram` and `sum` points in the metrics requests of the mock, and decide them from values the test reads elsewhere: the `wait_ms` and `hold_ms` of the received spans, the counts of the commits it made, and the bucket bounds of the requirements.
- Expected values: literals of the requirements and of the test (markers, exit statuses, names), the test's own clock readings, `git rev-parse HEAD` read by the test before a call, and the round and item trace identifiers computed by the test with `hashlib` from the formulas of `otel-core-and-exporter` ("Identifiers").

## Options Considered

1. **Chosen: one writer in `bin/telemetry.py`, called only when enabled.** One place builds a record of spool record version 1 and appends it, and `bin/telemetry.py` already owns that format. Every process a hook starts for telemetry is a run of that file, so one stand-in sees them all (`R1.AC2`).
2. **Bash writes the line itself with `printf >>`.** It saves the process of the write, but bash 3.2 still needs a process for any time finer than a second, a command line with control characters needs JSON escaping that bash 3.2 does badly, and the item lookup would be written again in each script. Rejected.
3. **A separate writer script, such as `bin/telemetry-emit.py`.** It keeps `scripts/telemetry.py` as `otel-core-and-exporter` leaves it, and avoids the merge with the features that also extend it. It either copies the format code or imports the internals of `bin/telemetry.py`, and a second file runs for telemetry. Rejected: the merge is one dispatch line and two functions.
4. **The Python hooks append the line in-process.** No process, but a second writer of the format. Rejected: an agent start or a close already costs seconds.
5. **Times from the mtimes of the lock's journal files**, written by builtins, to save the two `--now` runs of `bin/with-lock.sh`. Rejected: the result depends on the timestamp resolution of the file system of the lock folder.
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

- **Cost while enabled.** `bin/with-lock.sh` starts `--now` twice, `git rev-parse` once and `--emit` once, plus one `--emit` per incident; `bin/factory approve` and `bin/factory preflight` write directly to `state/telemetry/events.jsonl` in-process (zero subprocess cost); `bin/notify.sh` starts one `--emit`; `bin/agents.py` one per agent event; `bin/factory close` up to three (`--emit`, `--stop`, `--final`). While disabled the cost is zero subprocesses.
- **The spool cannot be written** (a full disk, `state/telemetry` not a folder): the record is lost, one line on standard error says so, the hook goes on with its status and output.
- **A hook killed with `SIGKILL`**: no span. The traps of `bin/with-lock.sh` that write its span (`release()` and the `EXIT` trap before the lock) ignore `SIGHUP`, `SIGINT` and `SIGTERM` while they run, so only a `SIGKILL` can cut a span short. Out of scope.
- **Clock steps.** A wall-clock step between `T0` and `T1` gives a wrong `wait_ms` or `hold_ms`, even a negative one. Accepted: spans of OpenTelemetry are wall-clock times too. A step back between `T0` and the end of a span would give an `end` before its `start`, a line that spool record version 1 rejects: `--emit` sets such an `end` to `start`, so the span is kept with a duration of 0.
- **The bash reading of `factory.env`** follows shlex for the forms a factory uses; a value with backslashes or quotes joined to other text can read differently (see the note in Architecture). The worst case is one record written or missed.
- **The final export of `bin/factory close`** sends what is in the spool at that moment. A hook of another factory command running at the same time appends after it; the next `--once` or daemon sends it.
- **`bin/factory close` waits** for `--stop` up to the timeout plus 15 seconds when a daemon does not stop, and for `--final` up to the timeout plus 5 seconds. A collector that never answers costs a closing round that long.
- **The same span sent twice.** A daemon cycle cut short by `--stop` and the final export can send the same records twice, with the same span ids: the at-least-once of `otel-core-and-exporter`.
- **`R8.AC4` costs 12 seconds**: `start_agent` tries four times with 3 seconds between tries, and a hook adds no seam to it. Rejected change: a setting for that delay, because `C3` forbids a new variable and the delay is the agent's, not the hook's.
- **A holder not yet signed** (between its `mkdir` and its journal) gives a contended call with no holder attributes, or with a root and no worktree or pane: the journal is read once, at the first wait.
- **A holder whose telemetry is disabled** writes no `pane`: the waiting call names no `lock.holder.agent`.
- **A factory reached through two paths** (a link): `holder-root=` is compared after `realpath`, so it is the same factory.
- **A signal while a call waits** for the lock: with telemetry enabled, the call writes its span as `interrupted` and then dies of the same signal; with telemetry disabled, nothing changes. A `SIGKILL` writes nothing. A `SIGINT` sent to the waiting process alone ends the call only while telemetry is enabled (`NFR3`, item 2). Accepted: no script of the factory sends one, and a Ctrl-C reaches the whole process group, whose end is the same either way.
- **The cost of the sample** grows by three runs of `git` per worktree of `wt/`, every sample interval (60 seconds by default): `git log --numstat` over the 152 commits of this repository took 0.04 s in round 0.
- **Revision `item-id-records`: records written before the revision.** A record appended to the spool before the change and exported after it has its trace and no `factory.item.id`; a filter on the attribute misses it, as it misses every record of earlier rounds.
- **Revision `lock-timeouts`, a command that reads the terminal.** Under `--run-timeout` the command is no longer in the foreground group of a terminal. A process that opens `/dev/tty` to read, or changes its modes, is stopped by `SIGTTIN` or `SIGTTOU` until the limit, which then ends it (`end_group` sends `SIGCONT` after `SIGTERM`). Accepted: commands under a lock are tests and builds, their standard input is already empty, and a prompt there would hang today too.
- **A process that leaves the group** (a daemon that calls `setsid`) is not ended by the limit (requirements, Out Of Scope).
- **The identifier of a group used again.** Once the command's process is reaped and its group is empty, the system can give that number to a new group, and a check of `end_group` could see it. Accepted: a pid is reused only after the whole range of pids has been used, and the checks last at most 10 seconds.
- **Revision `lock-timeouts`, code review 1.1: a group left by a holder that is gone has no time limit.** Its timer was in the group of the call and died with it. The lock stays held until the group's last process ends; each waiting call names the group, so that `kill -- -<g>` ends it, and `--clear` refuses until then. The runbook of `references/running.md`, section 5, has the row for that line (round 0 of the guard, finding 2.5). Accepted (requirements, Out Of Scope).
- **Revision `lock-timeouts`, code review 1.1: the number of that group given again** to an unrelated group, after the first has ended and before a call looks at the lock. The lock then looks held: a wait and a refusal of `--clear`, never two holders. The waiting line names the group, so that `pgrep -l -g <g>` shows whose it is. Accepted: it needs the whole range of pids used while the lock lies there.
- **Revision `lock-timeouts`, code review 1.1: `bin/factory status` and `bin/factory close`** judge a holder by its pid and do not read `group`: while such a group runs, the first does not show the lock as held and the second does not count its worktree as in use (requirements, Out Of Scope).
- **Revision `lock-timeouts`, round 0 of the guard, finding 2.3: a group whose last process is a zombie** counts as running, because `kill -0 -- -<g>` succeeds on it. Under a parent that does not reap the orphans it adopts (a container whose first process does not reap), the lock stays held until that parent ends. Accepted: on the hosts the factory supports, the first process reaps; counting the members that are not zombies would need a `ps` on every poll.
- **Revision `lock-timeouts`, round 0 of the guard, finding 2.1: a `SIGKILL` right after the command ended before the limit**, before the call removed `group`: what the command left keeps the lock until it ends. Accepted: a window of a few instructions.
- **Revision `lock-timeouts`, code review 1.1: a call that dies before its job has written `group`.** The job is in its own group from the fork, survives, and writes the file a millisecond later. A call that frees the stale lock in that millisecond deletes the folder first, and the job, which cannot write, does not run the command.
- **The messages change.** `waiting <n>s` gives the sleep that the call takes, which can be shorter than `--poll`; `--poll`, `--timeout` or `--run-timeout` given an empty or a missing value now exit 2 with a `with-lock:` line, where bash exited 1. No script or test of the repository reads either (checked with `grep -rn "waiting" tests scripts`).
- **Bash 3.2 not checked on this machine** (round 0, finding 0.4). The job control of `R13` is checked here on bash 5.3, with and without a pseudo-terminal. On the bash 3.2 of macOS it is checked only by CI, which has no terminal. If bash 3.2 gives the job no group of its own, `R13.AC8` fails by its duration and `R13.AC6` by its bound (Verification Plan), and option 12 replaces the four lines that start the command. Whether to check it earlier, under a bash 3.2 container, is a question for the operator (item board): it would pull a public image.
- **Revision `lock-queue`: a pid used again while the file of a call killed with `SIGKILL` lies in the queue.** When the pid goes to a call of the same resource, that call counts the file as gone, since it holds its own pid under a number that is not its turn, and removes it (finding 0.6). When it goes to any other process, the file counts as a live call, and the calls behind it wait until that process ends, as they would behind a holder whose pid was used again. The file is removed by the first try of any call behind it or of a call that arrives, so the window is a queue in which the killed call was the last and no call came until its pid was given again. Accepted: the same rule as for a holder. While the lock is free, the waiting line of every call behind it names that file, its pid and its factory folder (finding 0.4), and the usage comment says that such a file can be removed by hand.
- **Revision `lock-queue`: a call of an older `bin/with-lock.sh`**, from a factory of the machine whose scripts were not updated, does not see the queue: it takes the lock whenever it finds it free, also while the first call of the queue has not tried yet (requirements, Out Of Scope). The `CHANGELOG.md` line says how a factory gets the new script.
- **Revision `lock-queue`: the window between a call's first failed try and its file.** It holds the glob of the folder, the write of the line and one `ln`, one process (two for the call that makes the folder). A call that arrives in that window, and finds the lock free, takes it before that call. Accepted: the two waits began within the time of one try, and the requirements count the order from the moment a call has its turn (their note on the order, `NFR10`).
- **Revision `lock-queue`: two calls remove the file of one call that is gone.** Both read its pid gone; the first removes it; a call that joins at that moment links the same number; the second reads the file again before it removes it, and leaves it, since it holds another pid. What remains is the time between that second read and its `rm`. When that loses, the joining call's file is gone, and a call that arrives can pass it until the joining call's next try, which links its file again. Accepted: it needs a gone call, two calls behind it and a join within the same instant, and it lasts one poll. The same next try repairs a file removed by hand while its call waits.
- **Revision `lock-queue`: the hand-off waits for the first call's poll.** With the default `--poll` of 30 seconds a released lock can stay free up to 30 seconds while the calls behind the first one wait too. Today it stays free until the next try of the fastest waiting call, which a chain of calls by one agent beats at once. Accepted: option 21.
- **Revision `lock-queue`: `kill -0` on a pid of another user** fails with a refused permission, so such a call counts as gone and loses its turn, as such a holder counts as dead today. The default lock folder is under the home of the user.
- **Revision `lock-queue`: a waiting call that is stopped** (`SIGSTOP`, a terminal's Ctrl-Z) keeps its turn and holds the calls behind it while it is stopped, as a stopped holder holds the lock (requirements note).
- **Revision `lock-queue`: a dirty resource** ends every waiting call with 76 at its next try; each removes its file, so the queue empties with the mark. `--clear` and `--recover` do not touch the queue.
- **Revision `lock-queue`: the numbers of the turns grow** as long as the queue is never empty, by one per call; bash arithmetic counts to 2⁶³ − 1. Once the queue is empty, numbering starts again at 1.
- **Commits made after the last sample** of the round are not recorded (requirements, Out Of Scope). `bin/factory close` runs no sample.
- **`commits.txt` removed** by hand: the next sample records again every commit that no remote-tracking branch has, and `factory.code.*` counts them again. A `lifecycle.json` set aside does not touch it.
- **A commit pushed before any sample** is never recorded: a remote-tracking branch reaches it.
- **More than 1000 new commits in one worktree**: only the newest 1000 are recorded.
- **`cursors.json` lost or set aside**: the `series` start again, so the next point of a series starts at its own observations; a collector sees a new start of the series, which delta temporality allows.

## Verification Plan

Every criterion but `R1.AC3` is proven by `tests/hooks.test.sh` (and `tests/with-lock.test.sh` for `R13`, `R15`), through the scripts and `bin/factory` commands a user runs in a scratch factory made by `tests/lib.sh#new_factory` (with `board/events.jsonl` populated via `bin/factory` for `bin/factory approve`, `bin/factory preflight`, and `bin/factory close`). `R1.AC3` is proven by running the remaining Bash test files (`bash tests/run.sh with-lock agents`) together with the Go tests of `factory-checks` (`internal/checks`, `internal/cli` for `factory approve` and `factory preflight`) and `factory-close` (`internal/closing`, `internal/cli` for `factory close`), with every `OTEL_*` variable unset; exact Go test names are pinned in E's tasks once C and D's tasks exist. `R5`, `R6`, and `R9` are additionally covered directly at the Go package level by `factory-checks` (`factory-checks#R8.AC1`–`factory-checks#R8.AC7`) and `factory-close` (`factory-close#R6.AC1`–`factory-close#R6.AC5`, `factory-close#R6.AC8`–`factory-close#R6.AC9`).

The file runs under the default `PATH` and under `PATH=/usr/bin:/bin:/usr/sbin:/sbin` (`NFR1`), and `tests/lint.sh` runs `bash -n` and `shellcheck` on it and on `scripts/telemetry-hook.sh`. No proof imports a script, and every Python run of the tests uses `-B`.

Times. `R2.AC11`, `R3.AC5`, `R3.AC6` and `R9.AC8` state bounds, and each is decided by one run. The first three compare a span with readings of the test's own clock taken around the call, so a loaded machine makes both sides longer and cannot make a correct run fail. `R9.AC8` has a margin of ten: a 500 ms export timeout, so a 5.5-second bound, against a collector that holds its answer 20 seconds; the run must end in under 6 seconds where the same run disabled takes under 1. The factory serialises full suites; the proofs carry no lock.

Revision `item-id-records` (round `wf-r3`). `R14.AC1` to `R14.AC3` are proven in `tests/hooks.test.sh` by the new functions `c_R14_AC1` to `c_R14_AC3`, in its frame. Each check ends its name with `(script-event-hooks R14.ACn)`, and each function ends with `ok    criterion holds (script-event-hooks R14.ACn)`. The three join `CRITERIA`, and the count of the closing line goes from 94 to 97.

- `c_R14_AC1`: `worktree_setup` (item `B` for `feat` in `board/events.jsonl`); in `$WT`, a call of `bin/with-lock.sh` and a call stopped by `--run-timeout 1`; `bin/factory approve B requirements`; `bin/factory preflight "$WT"`; `--once`. Expected: two `lock.run` spans, the incident log, `walden.approve` and `delivery.preflight` received, each with `factory.item.id` = `B` and the `traceId` of item `B` computed by the test (`item_trace B`).
- `c_R14_AC2`: `integration_setup` and the commits of `c_R11_AC9` (one of `feat`, one of `feat` merged into `_integration` before any sample); samples; `--once`. Expected: both logs carry `factory.item.id` = `B`.
- `c_R14_AC3`: a call of `bin/with-lock.sh` from a folder outside any worktree, and one from a worktree that no row names (the row of `feat` removed); `bin/notify.sh`; `bin/agents.py add` with the stand-in Herdr; `close_py`; a commit of `_integration` and a sample; `--once`. `integration_setup` runs first and `agents_setup` last: both write `$SCRATCH/fake/herdr` (the first through `tests/lib.sh#fake_herdr`), and the stand-in of `agents_setup`, kept, answers both `agent add` and the `agent list` of the sample; the check asserts that `bin/agents.py add` and the sample each exit 0 (round 0, finding 0.4). Expected: each of these records is received (so the check cannot pass on a record that was never sent), and none carries `factory.item.id`. Then `bin/telemetry.py --emit span probe start=1 s:factory.item.id=Y` and the same with `c:factory.item.id=Y` each exit 2 and add no line to the spool.

Expected values are the item the test wrote in the round and the identifiers it computes with `hashlib`; none is read from the script. Cost: about 10 seconds (two scratch repositories, three samples, a run of 1 second under `--run-timeout`, `bin/factory close` once).

The design of `otel-core-and-exporter` was reopened by this revision for its matrix row `R4.AC3`, which leaves all of its tasks unattested until its design and tasks are approved again (`walden release check otel-core-and-exporter` exits 1 meanwhile). The task plan of this revision ends with `walden verify otel-core-and-exporter` after that approval, which reruns its proofs (`tests/telemetry.test.sh`, by criterion), and its release check is part of this revision's readiness (round 0, finding 0.5).

Revision `lock-timeouts`. The criteria of `R13` are proven by `tests/with-lock.test.sh`, where the other checks of `bin/with-lock.sh` are. The file gains a function per criterion, `r13_ac1` to `r13_ac11`, each on a resource of its own in the file's scratch factory. Each check ends its name with `(script-event-hooks <criterion>)`, and each function ends with `ok    criterion holds (script-event-hooks <criterion>)` only when at least one of its checks ran and none failed. `bash tests/with-lock.test.sh R13.AC1 R13.AC6` runs only the named functions and fails on an unknown name. Run with no argument, the file runs its checks as today and then the eleven functions. The checks:

- read the time with `python3 -B -c 'import time; print(time.time())'` before and after a call (bash 3.2 has no clock finer than a second), and decide a bound with Python arithmetic on the two readings;
- run each call that today's code makes wait 30 seconds or without limit through a helper of the file, `within <seconds> <out file> <err file> <command…>`. The helper starts the call in the background under `set -m`, so the call has a process group of its own, with its output in the two files and its input from `/dev/null`. It checks every 0.1 seconds that the call still runs. After the given seconds it sends `SIGKILL` to the call's whole group (`kill -KILL -- -<pid>`), waits for it and returns 124. The checks read the two files, never a `$(…)` of the call, so a process the call left behind cannot hold a pipe of the test open. On today's code, a call that does not end in time therefore fails its check in seconds, and its foreground `sleep`, in the call's group, goes with it (round 0, finding 0.3: the helper as first written returned after 30 s and left the `sleep`; the new one returned 124 after 5.1 s with no process left, on today's `--timeout nope`);
- see the processes of a command through the pid that its child writes to a file, and `kill -0` on that pid, by the test after the call and by the post hook of the criterion's resource, which writes `running` or `gone` to a file;
- take every expected value from the requirements (exit statuses 75, 2, 124, 143, 129, 7 and 0, the option names, the bounds 1 and 2 seconds and 10 seconds) or from what the test itself wrote (a marker file, the holder's `owner` file read before the call).

`R13.AC6` (and so `R13.AC7`, which reads the same run) also bounds the call: it must return in under 6 seconds, the limit of 1 and the grace of 5. Its child is `sleep 300`. A design whose command got no group of its own would send no signal to the command, and the call would return only when its child ended (round 0, finding 0.2: a mutant without `set -m` passed both checks in 30 seconds). `R13.AC9` gains a third run for the window between the limit and the end of the group. Its leader dies on `SIGTERM`, and its child ignores `SIGTERM` (`sh -c 'trap "" TERM; exec sleep 300' &`). The run has `--run-timeout 1`, and `SIGTERM` is sent to the call 2.5 seconds after it started, while the timer is in its grace. Expected: 143, the post hook's `gone`, and no child (round 0, finding 0.1).

Code review 1.1 adds `r13_ac12` to `r13_ac16`; with no argument the file runs them after the eleven. Their setting, shared: one killed holder on `r12` (no hooks) and one on `r13` (with a post hook), each with its own child (round 0 of the guard, finding 2.4). Each call has `--run-timeout 60` and is started under `set -m` by the test, so its pid is its group, with output in files. Its command is `sh -c 'sleep 300 & echo $! > <pid file>; sleep 2'`: the first process of the command ends 2 seconds after the kill and the child stays, so a rule that looked at that process instead of the group fails (finding 2.2). Once the pid file exists, the test sends `kill -KILL -- -<pid of the call>` and waits for the call. Then:

- `r13_ac12`: `within 10 with-lock.sh r12 --timeout 4 --poll 1 -- touch <marker>`, which outlasts the first process: 75, no marker, `kill -0 <child>` succeeds.
- `r13_ac13`: first `within 10 with-lock.sh r13 --timeout 4 --poll 1 -- touch <marker>` while the child of `r13` runs: 75, and no `r13.dirty`. Then the test kills both children (`kill -KILL <child>`, the stimulus "no process of that group runs any more"), and the same call on `r12` gives 0 and the marker, and on `r13` gives 76 and `r13.dirty`.
- `r13_ac14`: the error file of the call of `r13_ac12` has a line that starts with `with-lock:`, holds `process group` and the group of the child, which the test reads with `ps -o pgid= -p <child>` while it runs.
- `r13_ac15`: in the setting of `r13_ac12`, while the child runs, `with-lock.sh r12 --clear`: 1, and `$LOCKS/r12.lock/owner` still there and equal to what the test read before.
- `r13_ac16` (finding 2.1): resource `r16` with a pre hook that saves a file in `LOCK_STATE` (without it `--recover` refuses, as today) and a post hook that fails until the file `allow` exists; `with-lock.sh r16 --run-timeout 60 -- sh -c 'sleep 300 & echo $! > <pid file>'`, which ends at once. Then `r16.dirty` exists; the test creates `allow`, and `with-lock.sh r16 --recover`, while the child runs, gives 0, and `r16.dirty` is gone.

The expected values are the statuses of the requirements (75, 0, 76, 1), the files the test wrote, and the group that `ps` reports, never the `group` file. Cost: about 12 seconds for the five, of which 8 for the two `--timeout 4` calls. `R13.AC16` holds on today's code, which has no `group` file; it guards finding 2.1. On today's code `r13_ac12` gets 0 and the marker, `r13_ac14` finds no such line, and `r13_ac15` gets 0 and no lock (probes of the analysis, A's board).

`R13.AC1` runs twice, with telemetry disabled and enabled (`OTEL_EXPORTER_OTLP_ENDPOINT` set to a port of `127.0.0.1` where nothing listens: a hook sends nothing, `R2.AC4`), because the wait sleeps on another path while telemetry is enabled. Times: `R13.AC1` and `R13.AC8` state bounds, each decided by one run. `R13.AC1` asks for a call between 1 and 2 seconds where today's call takes 30. `R13.AC8` asks for under 10 seconds, against the 5 of the grace and the up to 2 of the polling. The factory runs the file through the lock of its heavy runs; the proofs name no lock. Cost: about 32 seconds for the eleven functions, of which 6 for `R13.AC8`, about 7 for the window run of `R13.AC9`, and 4 for `R13.AC2`.

Revision `lock-queue` (round `wf-r4`). The criteria of `R15` are proven by `tests/with-lock.test.sh`, in the frame of `R13`: `CRITERIA` gains `R15.AC1` to `R15.AC7`; the dispatch runs `r15_ac<n>` for a name `R15.AC<n>` as it runs `r13_ac<n>` for `R13.AC<n>`; `begin_crit` makes the folder `$SCRATCH/q<n>` for an `R15` criterion and keeps `$SCRATCH/r<n>` for `R13`. Each check ends its name with `(script-event-hooks R15.AC<n>)`, and each function ends with `ok    criterion holds (script-event-hooks R15.AC<n>)` only when a check ran and none failed. Run with no argument, the file runs the checks of before, the sixteen functions of `R13`, then the seven of `R15`. Each function builds its own setting, on a resource of its own (`q1` to `q7`), so that a function run alone has it. Helpers of the file:

- `gate <resource>`: a holder whose command creates `started` in the criterion's folder and ends once the test creates `go` there (the holder of `r13_ac3`); it returns once `started` exists, and fails the check after 10 seconds;
- `waits <err file>`: returns once the file has a line with `waiting`, and fails the check after 10 seconds. The test starts a call, then waits for its waiting line before it starts the next, so the order in which the waits begin is set by the test, not by timing;
- every call is started with `start_bg` (its own process group, output in files) and ended with `await_end <pid> 20`, so a call that never gets its turn fails its check in seconds and leaves nothing behind;
- `stamp <file>`: a command that writes the test's clock (`python3 -B -c 'import time; print(time.time())'`) to the file, so the moment a command starts is read by the test's clock.

The checks:

- `r15_ac1`: `gate q1`; three calls, each started once the one before prints its waiting line and one second has passed, with `--poll` 5, 2 and 1, whose commands are `sh -c 'echo <name> >> order; sleep 1'` with the names `W1`, `W2`, `W3`; `go` once the third waits. Expected: the three exit 0, and `order` holds `W1`, `W2`, `W3`. W1 began to wait at t0 and next tries at t0 + 5 s; W2 and W3 try at t0 + 3 s, after `go` at about t0 + 2.3 s, so today's code, which serves the first call to try after the release, serves W1 last by a margin of about 2 seconds (`W2 W3 W1` in 4 runs of 4 on 4eaf1d5; the queue of the design gives `W1 W2 W3`, 3 runs of 3 on the reviewer's prototype).
- `r15_ac2`: one `start_bg` of `sh -c "<with-lock> q2 --poll 1 -- sh -c 'touch started; sleep 3; echo chain >> order'; <with-lock> q2 --poll 1 -- sh -c 'echo chain >> order'"`; once `started` exists and one second has passed, a call with `--poll 2` whose command appends `waiter`. Expected: both exit 0, and `order` holds `chain`, `waiter`, `chain`. Today the second call of the chain takes the lock at once: `chain`, `chain`, `waiter`.
- `gone_ahead <resource>`, the setting of `r15_ac3` and of the second part of `r15_ac4`: `gate`; call A, `--poll 1`, whose command appends `A`; call B, `--timeout 2 --poll 1`; call C, `--poll 1 -- stamp <file>`; each once the one before waits. Then `kill -KILL -- -<A>` and `await_end` of A; `await_end` of B; the test's clock, then `go`; `await_end` of C.
- `r15_ac3`: `gone_ahead q3`. Expected: B exits 75, and its error file has a line that `LOCK_BUSY` of `scripts/telemetry_commands.py` matches (`^with-lock: q3 is still held after [0-9]+s`, written in the test); C exits 0 and its stamp exists; `order` does not hold `A`. Then the end of a call that did not take the lock, each path alone behind `gate q3b`, so that no call behind it removes its file by `kill -0`: a call with `--timeout 1 --poll 1` and telemetry disabled; the same with telemetry enabled at a port of `127.0.0.1` where nothing listens (as `R13.AC1`); a call with `--poll 1` and telemetry enabled, sent `SIGTERM` once it waits (`_telemetry_die`). Expected, after each has ended (75, 75, 143): `$LOCKS/q3b.queue` holds no file, and `$LOCKS` no file whose name starts with `.q3b.queue.`. The usage comment states one file per waiting call, so an empty folder is the documented state, not a value of the script; dropping `queue_leave` from the `EXIT` trap of either path or from `_telemetry_die` fails one of these three checks. The `76` of a dirty resource ends through the same `EXIT` traps.
- `r15_ac4`: `gate q4`; one call with `--poll 1 -- stamp <file>`; once it waits, the test's clock, then `go`. Then `gone_ahead q4b`. Expected, each time: the call exits 0, and its stamp minus the clock read before `go` is under 2 seconds.
- `r15_ac5`: `gate q5`; two calls with `--poll 1`, each started once the one before waits; `kill -KILL` to the group of each, and `await_end` of each; `go`; the test waits for the holder. Then the test's clock, `within 5 … <with-lock> q5 --poll 30 -- touch <marker>`, the clock. Expected: 0, the marker exists, the duration is under 2 seconds, and once it has ended `$LOCKS/q5.queue` holds no file and `$LOCKS` no file whose name starts with `.q5.queue.` (the files the two killed calls left, removed by the last call's try). Then the pid of a gone call given to the next call: `within 5 sh -c '<write "$$ /gone" to $LOCKS/q5b.queue/1>; exec <with-lock> q5b --poll 30 -- touch <marker b>'`, timed by the test's clock as above; the file is written in the form the usage comment documents, and `exec` keeps the shell's pid. Expected: 0, marker b exists, under 2 seconds, and `$LOCKS/q5b.queue` holds no file. Without the rule of finding 0.6 the call waits on a free lock until `within` kills it.
- `r15_ac6`: a second factory made as `c_R3_AC20` of `tests/hooks.test.sh` makes it (`scripts/factory-init.sh`, then `LOCK_DIR` of its `factory.env` set to `$LOCKS`); `gate q6` from the first; a call of the second factory with `--poll 3`, whose command appends `second`; once it waits and one second has passed, a call of the first with `--poll 1`, whose command appends `first`; `go`. Expected: both exit 0, and `order` holds `second`, then `first`.
- `r15_ac7`: `gate q7`; three calls with `--poll 1`, each started once the one before waits; once the third waits, `go`. Expected: the error file of the third has a line that starts with `with-lock:` and holds `; 2 calls wait before this one;`, and that of the second a line that holds `; 1 call waits before this one;`. Then the line of a free lock: `gate q7b`; call X with `--poll 1`, whose pid is the one `start_bg` returns; once it waits, `kill -STOP` X, `go`, and the test waits for the holder; call Y with `--poll 1`; once Y's error file has a line with `is free`, `kill -CONT` X. Expected: that line holds `; 1 call waits before this one; the first is <pid of X> `, and X and Y exit 0. A stopped call is live (requirements, note on a waiting call), so the lock stays free while Y waits.

The expected values are the names, the order and the counts the test set up, the pid that `start_bg` returned, the statuses of the requirements (0, 75) and of a signal (143), the test's clock, and the empty queue folder that the usage comment documents once no call waits; never the number or the content of a file of the queue. `R15.AC4` and `R15.AC5` state bounds, each decided by one run: 2 seconds, `--poll` 1 and one more, against a hand-off of about one second; `R15.AC4` is measured from `go`, before the holder has released the lock, so the interval measured can only be longer than the criterion's. The factory runs the file through the lock of its heavy runs; the proofs name no lock. Cost: about 60 seconds for the seven functions, of which about 15 for `r15_ac1`, 14 for `r15_ac4` and 9 for `r15_ac3`.

Cost: about 94 scratch factories at 0.7 seconds, about 20 scratch repositories for `R11` and `R12`, `R8.AC4`'s 12 seconds, `R2.AC3`'s 200 calls in 8 parallel loops, and the waits of `R3.AC5`, `R9.AC4` and `R9.AC8`. The file is expected to take about three minutes.

### Testability Matrix

Mode: review of the drafted design (updated for stage-2 revision `readers-out`: `bin/factory approve`, `bin/factory preflight` in `internal/checks`/`internal/cli` (`factory-checks#R8`), and `bin/factory close` in `internal/closing`/`internal/cli` (`factory-close#R6`) replace `approve.sh`, `preflight-delivery.sh`, and `close.py`). Language: Bash 3.2, Python 3.9 standard library, and Go 1.22 (`internal/checks`, `internal/closing`, `internal/cli`). Footprint: `scripts/with-lock.sh`, `scripts/notify.sh`, `scripts/agents.py`, `scripts/telemetry.py` (and `scripts/telemetry_*.py`), `scripts/telemetry-hook.sh`, `internal/checks` (`factory-checks#R8`), `internal/closing` (`factory-close#R6`), `internal/cli`, `tests/lib.sh`, `tests/mock-collector.py`, `tests/hooks.test.sh`, `tests/with-lock.test.sh`, `references/running.md` section 11.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | each of the six hooked commands (`with-lock.sh`, `notify.sh`, `agents.py`, `factory approve`, `factory preflight`, `factory close`), in three disabled settings: endpoint unset; set in `factory.env` and empty in the environment; `OTEL_SDK_DISABLED=TRUE  # off` in `factory.env` with the endpoint set; and in a factory without `state/telemetry/`. Also `with-lock.sh plain -- bin/notify.sh t` whose post hook fails | listing of `state/telemetry/` with sizes before and after | identical; absent stays absent | example | inner loop | none: `telemetry_source_env` (Architecture) |
| `R1.AC2` | the six hooked commands disabled, `bin/telemetry.py` replaced by a stand-in that records its calls, no `state/telemetry/`; and the `with-lock.sh` call of `R1.AC1` with a failing post hook | the stand-in's record | empty | example | inner loop | none: every telemetry process of a hook is `bin/telemetry.py`, and `factory.env` does not replace a setting of the environment (Architecture) |
| `R1.AC3` | remaining Bash tests (`tests/run.sh with-lock agents`) plus Go tests of `factory approve`/`preflight` (`internal/checks`, `internal/cli`, `factory-checks`) and `factory close` (`internal/closing`, `internal/cli`, `factory-close`), every `OTEL_*` unset | test outputs | `tests: all green`; Go packages PASS | example | checkpoint | none: `tests/lib.sh` unsets the variables |
| `R2.AC1` | each script enabled once | spool lines; spans and logs received after `--once` | every line a JSON object; received count = line count | example | inner loop | none |
| `R2.AC2` | no `state/telemetry/`; one `with-lock.sh plain -- true` | spool | one `lock.run` line | example | inner loop | none |
| `R2.AC3` | 8 loops of 25 `with-lock.sh` calls on 8 resources, 3000-byte command line, `full` | spool; received spans | 200 lines that parse; 200 `lock.run` spans | property | inner loop | none: platform control (the kernel's `O_APPEND`) |
| `R2.AC4` | mock listening; five scripts enabled | `requests.jsonl` before any `--once` | absent or empty; spool has their lines | example | inner loop | none |
| `R2.AC5` | `state/telemetry` a regular file; each script enabled, `with-lock` command exits 7 | exit statuses | 7; each other the same as the same run disabled | example | inner loop | none |
| `R2.AC6` | as `R2.AC5` | standard output | the command's alone; each other the same as disabled | example | inner loop | none |
| `R2.AC7` | as `R2.AC5` | standard error | a line with `state/telemetry`; no `Traceback` | example | inner loop | none |
| `R2.AC8` | endpoint only in `factory.env`, written as its last line with `  # mock` after the value and no newline at the end; `with-lock`, `notify` | spool | one record each | example | inner loop | none |
| `R2.AC9` | `with-lock` in `wt/repo/feat` with round log and generated `STATUS.md` giving `feat` item `B`; `factory approve` for item `B`, `factory preflight` given `wt/repo/feat` | received `traceId` | the test's own hash of the trace of item `B` | example | inner loop | none |
| `R2.AC10` | `with-lock` outside git; in a worktree no row names | received `traceId` | the test's own hash of the round's trace | example | inner loop | none |
| `R2.AC11` | a call of each span-writing script, the test's clock read before and after | received start and end | start ≥ before − 10 ms; end ≤ after + 10 ms; start ≤ end | example | inner loop | none: `--now` gives the clock (Architecture) |
| `R3.AC1` | `with-lock.sh plain -- true` | received spans | exactly one, `lock.run` | example | inner loop | none |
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
| `R3.AC12` | `--timeout 1 --poll 1` behind a holder; a call on a dirty resource; a waiter sent `SIGTERM`; a call that gave up sent `SIGTERM` while its `EXIT` trap runs `--emit` (a stand-in `bin/telemetry.py` that sleeps after the emit) | `exit_code`; `hold_ms`; the `lock.run` lines of the spool and the call's status | 75, 76 and 143; absent; one line, exit 75 | example | inner loop | none |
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
| `R7.AC1` | real `notify.sh "title" "body"`, stand-in Herdr | received logs | exactly one, `event.name` `operator.notify` | example | inner loop | none |
| `R7.AC2` | `ROUND=r1` in `factory.env` | log body | `[r1] title` | example | inner loop | none |
| `R7.AC3` | body a marker; `full`, then `metadata` | `notify.body`; every body | holds the marker; no body holds it | example | inner loop | none |
| `R7.AC4` | inside a stand-in Herdr; a stand-in `osascript` that succeeds; `herdr`, `osascript`, `notify-send` that all fail | `notify.channel` | `herdr`; `desktop`; `bell` | example | inner loop | none: stand-ins first in `PATH` |
| `R7.AC5` | no argument; `--help` | spool | no line | example | inner loop | none |
| `R8.AC1` | stand-in Herdr; `up` with two agents, `add` a third | received logs | three `agent.lifecycle`, `agent.action` `start` | example | inner loop | none |
| `R8.AC2` | same | `agent.name`, `agent.role`, `agent.kind`, `agent.pane` | `team.tsv`'s values; panes of `state/panes.tsv` | example | inner loop | none |
| `R8.AC3` | `remove` one | received logs | one `remove` with its name | example | inner loop | none |
| `R8.AC4` | stand-in whose `agent start` always fails; `add` | exit; received logs | 1; one `start-failed`, `ERROR`, its name | example | inner loop | none (12 s: the script's retries) |
| `R8.AC5` | `list`, `up --dry-run`, `add <name> --dry-run` | spool | no line | example | inner loop | none |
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
| `R13.AC1` | a holder keeps `r1`; `within 10 with-lock.sh r1 --timeout 1 -- true`, telemetry disabled, then enabled | exit status; the test's clock before and after | 75; 1 ≤ duration < 2 seconds | example | inner loop | controllability: today's call waits 30 s; accepted: `within` |
| `R13.AC2` | a holder that releases `r2` 3 s after it starts; `within 10 with-lock.sh r2 --timeout 1 --poll 30 -- touch <marker>`; the test waits for the holder to end | exit status; the marker file | 75; absent | example | inner loop | none: `within` bounds today's 30 s |
| `R13.AC3` | a holder of `r3` that ends when the test creates `go`; `with-lock.sh r3 --timeout 3 --poll 1 -- touch <marker>`, the only call that waits, in the background; `go` once its error output says it waits | exit status; the marker file | 0; present | example | inner loop | none: the lock becomes its turn when the holder ends (revision `lock-queue`) |
| `R13.AC4` | a holder keeps `r4`; six calls through `within 5`: `--timeout nope`, `1.5`, `""`, `--poll 0.5`, `0`, `-1`, each `-- touch <marker>` | exit status; duration; marker; `owner` of the holder | 2 each, under 1 s; absent; the same `owner` as before | example | inner loop | controllability: `--timeout nope` waits without limit today; accepted: `within` |
| `R13.AC5` | the six calls of `R13.AC4` | standard error | one line that starts with `with-lock:` and holds the option given | example | inner loop | none |
| `R13.AC6` | `within 10 with-lock.sh r6 --run-timeout 1 -- sh -c 'sleep 300 & echo $! > <pid file>; wait'` | exit status; the test's clock; `kill -0 <pid>` after the call | 124; duration < 6 s; no such process | example | inner loop | none: the child writes its pid; the bound fails a command left in the call's group (finding 0.2) |
| `R13.AC7` | the call of `R13.AC6`, `r6` with a post hook that writes `running` or `gone` for that pid | the file of the post hook | `gone` | example | inner loop | observability: the moment of the post hook; accepted: a post hook of the test |
| `R13.AC8` | `--run-timeout 1 -- sh -c 'trap "" TERM; sleep 30 & echo $! > <pid file>; wait'` | exit status; the test's clock; `kill -0 <pid>` | 124; duration < 10 s; no such process | example | inner loop | none |
| `R13.AC9` | `with-lock.sh r9 --run-timeout 60 -- sh -c 'sleep 300 & echo $! > <pid file>; wait'` in the background; `SIGTERM` to the call once the pid file exists; again with `SIGHUP`; then `--run-timeout 1` with a leader that dies on `SIGTERM` and a child that ignores it, `SIGTERM` at 2.5 s | exit status; the post hook's file; `kill -0 <pid>` | 143, then 129, then 143; `gone` each; no such process | example | inner loop | none: `SIGINT` not sent (requirements note); the third run is the window of finding 0.1 |
| `R13.AC10` | `--run-timeout 10 -- sh -c 'exit 7'`; `--run-timeout 10 -- true` | exit status | 7; 0 | example | inner loop | none |
| `R13.AC11` | `printf 'line\n' \| with-lock.sh r11 --run-timeout 10 -- sh -c 'read -r x; echo "[$x]"'` | standard output | `[]` | example | inner loop | none |
| `R13.AC12` | a call with `--run-timeout 60` on `r12`, started under `set -m`, whose first process ends 2 s after the kill, killed by `kill -KILL -- -<its pid>` once its child wrote its pid; then `within 10 with-lock.sh r12 --timeout 4 --poll 1 -- touch <marker>` | exit status; marker; `kill -0 <child>` | 75; absent; the child runs | example | inner loop | none: platform control (the test's job control and `kill`) |
| `R13.AC13` | the same on `r13`, with a post hook: a call while its child runs; then both children killed; the call on `r12` and on `r13` | exit status; marker; `r13.dirty` | 75 and no mark; then 0 and present; 76 and the mark | example | inner loop | none |
| `R13.AC14` | the call of `R13.AC12` | its standard error; `ps -o pgid= -p <child>` | a `with-lock:` line with `process group` and that group | example | inner loop | none |
| `R13.AC15` | the setting of `R13.AC12`, `with-lock.sh r12 --clear` while the child runs | exit status; `owner` of the lock | 1; unchanged | example | inner loop | none |
| `R13.AC16` | `r16`, a pre hook that saves a file in `LOCK_STATE` and a post hook that fails until `allow`; a command that leaves a child and ends at once; then `allow`, and `--recover` while the child runs | exit status; `r16.dirty` | 0; gone | example | inner loop | none: holds today |
| `R14.AC1` | `worktree_setup` (item `B`); `with-lock.sh` in `$WT`, plain and stopped by `--run-timeout 1`; `approve`; `pf`; `--once` | the received `lock.run` spans, incident log, `walden.approve`, `delivery.preflight`: attribute `factory.item.id`, `traceId` | `B`; `item_trace B`, computed by the test | example | inner loop | none |
| `R14.AC2` | `integration_setup`; a commit of `feat`, one of `feat` merged into `_integration` before any sample; samples; `--once` | the `factory.git.commit` logs of the two commits: attribute `factory.item.id` | `B` | example | inner loop | none |
| `R14.AC3` | `with-lock.sh` outside any worktree and in a worktree no row names; `notify.sh`; `agents.py add` (stand-in Herdr of `agents_setup`, set up last); `close_py`; a commit of `_integration`; `--once`; `--emit` with a field named `factory.item.id` | each record received; its attributes; the exit status and the spool of `--emit` | present; no `factory.item.id`; 2 and no new line | example | inner loop | none: each record counted first, so absence is not vacuous; holds today but for the refusal (finding 0.3) |
| `R15.AC1` | `gate q1`; three calls with `--poll` 5, 2, 1, each started once the one before waits, each command appends its name and sleeps 1 s; `go` | exit statuses; the `order` file | 0 each; `W1`, `W2`, `W3` | example | inner loop | controllability: see the gap line |
| `R15.AC2` | a chain of two calls with `--poll 1` in one script, the first holding 3 s; a call with `--poll 2` started 1 s after the chain began | exit statuses; the `order` file | 0; `chain`, `waiter`, `chain` | example | inner loop | none |
| `R15.AC3` | `gone_ahead q3`: behind a gate, A killed by `SIGKILL` to its group, B that gives up with `--timeout 2`, C with `--poll 1`; `go`. Then, each alone behind `gate q3b`: a call that gives up (telemetry disabled, then enabled), a call sent `SIGTERM` (telemetry enabled) | B's and C's status; C's stamp; `order`; the files of `q3b.queue` and `.q3b.queue.*` once each call has ended | 75; 0; present; no `A`; none | example | inner loop | none: holds today, see the gap line |
| `R15.AC4` | one call with `--poll 1` behind a gate; then `gone_ahead q4b` | C's stamp minus the clock read before `go` | under 2 s, each time | example | inner loop | none: holds today, see the gap line |
| `R15.AC5` | two waiting calls killed by `SIGKILL`; the gate ends; `within 5 … q5 --poll 30 -- touch <marker>`. Then a queue file holding the pid of the call that `exec` starts on `q5b` | exit status; marker; the test's clock; the files of `q5.queue`, `.q5.queue.*` and `q5b.queue` | 0; present; under 2 s; none | example | inner loop | none: holds today, see the gap line |
| `R15.AC6` | a second factory with the same `LOCK_DIR`; a gate of the first; a call of the second with `--poll 3`, then one of the first with `--poll 1` | the `order` file | `second`, `first` | example | inner loop | none: platform control (`scripts/factory-init.sh`, `LOCK_DIR`) |
| `R15.AC7` | three calls with `--poll 1` behind a gate; then a stopped call X ahead of a call Y on a free lock | standard error of the third and of the second; Y's line with `is free` | `; 2 calls wait before this one;`; `; 1 call waits before this one;`; `; 1 call waits before this one; the first is <pid of X> ` | example | inner loop | none |

Gap lines:

- `R1.AC2`, `NFR2`: "no process for telemetry" is visible only if every such process goes through one door. Accepted change: the hooks start no process for telemetry but `bin/telemetry.py` while disabled; the bash check uses builtins only (Architecture, "Enabled or not, without a process"; "The writer").
- `R1.AC1`, `R1.AC2`: a bash hook that sources `factory.env` replaces, in place, a setting that the environment exported, so a command or a `bin/notify.sh` started by a disabled `bin/with-lock.sh` sees the endpoint of `factory.env` and writes records (round 0, finding 0.1). Accepted change: `telemetry_source_env` keeps the eight settings of the environment across the sourcing, and the `R1.AC1` and `R1.AC2` rows run a `bin/with-lock.sh` whose post hook fails (Architecture, "Enabled or not, without a process").
- `R2.AC11`, `R3.AC5`, `R3.AC6`: bash 3.2 has no clock finer than a second. Accepted change: `bin/telemetry.py --now` (Architecture, "The writer").
- `R4.AC5`: the log of an incident must carry an identifier its span gets only when the call ends. Accepted change: the span id is drawn at the start of the call, by `--now`, and passed to the span and to every incident log (Architecture, `bin/with-lock.sh`).
- `R9.AC8`: with the mock collector alone, `bin/telemetry.py --final` ends after its own 500 ms socket timeout, so a `bin/factory close` with no limit of its own passes the stated check. Accepted change: a second case, with a stand-in `bin/telemetry.py` that exits 0 at once for `--emit` (step 1) and `--stop`, and whose `--final` is `exec sleep 30`, so the process `bin/factory close` kills is the sleeper itself and no orphan `sleep` is left: `bin/factory close` must return in under 10 seconds and the stand-in must be gone (also proven in Go with `clocktest.Clock` by `internal/closing`, `factory-close#R6.AC8`).
- `R1.AC3`, every criterion: an endpoint in the shell of the person who runs the tests would reach the hooks of the existing tests. Accepted change: `tests/lib.sh` unsets the variables (Architecture, "Tests").
- `R2.AC3`: the check is a stress, not a proof that lines never mix; a writer that writes a line in two parts can pass a run. Accepted: one `os.write` per line is the design's rule, and the 3000-byte lines from 8 writers make a mix likely if the rule is broken.
- `R8.AC4`: no gap; the check costs 12 seconds. Rejected change: a setting for the delay between tries (Failure Modes And Tradeoffs).

- `R3.AC18`, `R3.AC19`: the holder's agent must reach a call that only sees the lock folder. Accepted change: the holder writes its pane in the journal, and `--emit` resolves it (Architecture, "The agent, the holder and the outcome of a lock call").
- `R3.AC16`: `interrupted` cannot be told from a command's own exit 143 by the status alone. Accepted change: the signal traps set `_telemetry_signal` ("The agent, the holder and the outcome of a lock call", item 2).
- `R10.AC1`: a call that gave up has no `wait_ms` in the first version, so "one observation per span" could not hold. Accepted change: its `wait_ms` runs to the end of the call, now stated by `R3.AC5` as amended after round 0.
- `R3.AC16`, `R3.AC12` (round 0, finding 0.1): a waiter killed by a signal wrote `exit_code` 0 and would read `completed`. Accepted change: the traps before the lock and the backgrounded sleep ("The agent, the holder and the outcome of a lock call", item 2); the rows check a waiter sent `SIGTERM`.
- `R11.AC9` (finding 0.3): a commit reached from several worktrees went to the first in sorted order. Accepted change: the worktree whose first parents reach it ("Commits in the sampler"), now in the definition of the requirements; the row checks a commit merged before any sample.
- `R11.AC12`, `R12.AC4` (finding 0.4): a `lifecycle.json` set aside would count commits twice. Accepted change: `commits.txt` ("Commits in the sampler").
- `R10.AC4`, `R12.AC3` (finding 0.5): a point with start equal to its time, and points of one series that overlap. Accepted change: "Times of a point"; the rows check start < time and contiguous points.
- `R10.AC5`, `R12.AC4`: a cycle that fails and is sent again must give the same points. Accepted change: points take their times from their records, not from the clock of the cycle ("Histograms and counters in the export").
- `R11.AC1` to `R11.AC13`: the stimulus is a commit in a worktree. Platform control: scratch repositories with a bare `origin` (`tests/lib.sh#new_repo`), `GIT_COMMITTER_DATE` for `R11.AC2`, and a `.git` file naming a missing folder for `R11.AC13`; no seam.
- `R11.AC12`: "none again" could pass if the sample never ran. The same check requires the merge commit's record in that sample.
- `R10.AC4`: the bucket of the wait is computed by the test from the received `wait_ms` and the bounds of the requirements, never from the script's buckets.
- `R13.AC1`, `R13.AC2`, `R13.AC4` (revision `lock-timeouts`): on today's code these calls wait 30 seconds or without limit, so a failing proof would hang the loop. Accepted change: the test helper `within`, which ends the call's whole process group after a few seconds and fails the check, with the call's output in files (Verification Plan; round 0, finding 0.3). No change to the script.
- `R13.AC7`: the post hook runs inside the call, and nothing outside sees the moment it runs. Platform control: the resource of the check has a post hook, written by the test, that records whether the child runs. No seam in the script.
- `R13.AC6` to `R13.AC9`: "no process of the group" is decided on the one child that each command starts and that writes its own pid; the oracle is that pid, never read from the script. A command with several levels of children is not needed: one level is the case of the orphan `walden verify` (requirements, Introduction).
- `R13.AC6`, `R13.AC7` (round 0, finding 0.2): the absence of the child after the call held even when the command had no group of its own, because the call then waited for the child. Accepted change: a bound of 6 seconds on the call, with a child of 300 seconds; no change to the script.
- `R13.AC9` (round 0, finding 0.1): a signal between the limit and the end of the group was not provoked by any check, and the design lost the group there. Accepted change: a third run in that window, and the group kept in `_with_lock_cmd_group` until it is empty ("The limits of a call"). Checked on the reviewer's prototype with the change: `exit=143 child=gone post=gone`, and AC6–AC9 as before; `tests/with-lock.test.sh` 79 passed.
- `R13.AC3`, `R13.AC10`, `R13.AC11`: they hold on today's code (for `R13.AC3`, today's loop sleeps 1 second and takes the lock once the holder ends; round 0, finding 0.5). Their checks are new, so a proof fails today only because their names are not printed; they guard the capped sleep, what `set -m` would change (the standard input), and the exit status through the new wait for the timer.
- `R13.AC8`: no gap; the check costs 6 seconds, the grace of the requirements.
- `R13.AC12` to `R13.AC15` (code review 1.1): no gap. The test makes the call a group leader with its own job control, so a `SIGKILL` to that group stands for a kill by `timeout -s KILL` or by hand; the group of the child is read with `ps -o pgid=` (POSIX), never from the lock. `R13.AC13` fails today by its first call on `r13` (today 76 at once, since the pid is gone); its last calls guard the end of the wait. `R13.AC16` holds today and guards finding 2.1. The zombie case (finding 2.3) needs a parent that does not reap, which the checks do not build: Failure Modes.
- `R14` (revision `item-id-records`): no gap. The stimuli are the calls the factory makes; the observation is what the mock receives; the oracle is the item the test wrote and the trace it computes. `R14.AC3` counts each record before it looks for the attribute. `R14.AC3` holds on today's code, where no record carries the attribute: its check is new, so its proof fails today only because its name is not printed, and it guards the change against an attribute on a record of no item (round 0, finding 0.3). The refusal of a field named `factory.item.id` is the part of that check that fails on today's code.
- `NFR9`: bridged by the checks of `R13.AC1`, `R13.AC2` and `R13.AC6` to `R13.AC9`.
- `R15.AC1`, `R15.AC2`, `R15.AC6` (revision `lock-queue`): the order in which calls get the lock follows when each one tries, which depends on its poll and on timing. Platform control, accepted: the test starts each call only once the one before prints its waiting line, so the order of the waits is the test's, and gives the earliest call a poll that makes it try after a later call once the holder has released the lock, so that today's code, which serves the first call to try after the release, gives an order the oracle refuses by a margin of seconds: W1's poll of 5 against the tries of W2 and W3 at t0 + 3 s (`R15.AC1`, 2 s), the chain's second call at once (`R15.AC2`), the first factory's try at t0 + 2 s against the second's at t0 + 3 s (`R15.AC6`, 1 s) (finding 0.1). No seam in the script: the order is observed through what the commands append, never through the files of the queue.
- `R15.AC3`, `R15.AC4`, `R15.AC5` (revision `lock-queue`): they hold on today's code, which has no queue, so any call takes a free lock. Their checks are new, so their proofs fail today only because their names are not printed. They guard the queue against the file of a call that is gone: a turn that never passes fails `R15.AC3` and `R15.AC4` by `await_end`, and a free lock not taken fails `R15.AC5` by its bound, also when the file ahead holds the pid of the call itself (finding 0.6). The stimulus "a call that is gone" is a `SIGKILL` to a call's own group (`start_bg`) and a `--timeout`. A call that ends by itself must also remove its file, which no order observes, since `kill -0` skips the file of a call that is gone: `r15_ac3` reads the queue folder once a call that waited alone has ended, on each of the three paths (finding 0.3).
- `R15.AC4`, `R15.AC5`: bounds of 2 seconds on a hand-off of about one, each decided by one run; the oracle is the test's clock and the command's own stamp, never a time of the script.
- `R15.AC7`: no gap. The count is the number of live calls the test started before, all waiting.
- `NFR10`: bridged by the checks of `R15.AC1` to `R15.AC6`.
- Characterization: the wait loop and its traps, which the revision changes, are run by the checks of before in `tests/with-lock.test.sh`, by `r13_ac1` to `r13_ac3` and `r13_ac12` to `r13_ac15`, and by the checks of `R3` in `tests/hooks.test.sh` that wait (`R3.AC5`, `R3.AC12`, `R3.AC15` to `R3.AC21`); no proof of characterization is added. Found with `grep -n 'waiting\|--poll' tests/with-lock.test.sh tests/hooks.test.sh`.
No criterion is unverifiable.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `telemetry_on` before `factory.env` is sourced; `telemetry_source_env` keeps the settings of the environment; the enabled check of `agents.py`, `factory approve`/`preflight` (`internal/checks`) and `factory close` (`internal/closing`); `factory close` runs `--stop` only for a held `daemon.lock`; `tests/lib.sh` unsets the variables; checks R1.AC1, R1.AC2, and R1.AC3 (`with-lock`, `agents`, plus `factory-checks` and `factory-close` Go tests) |
| `R2` | `bin/telemetry.py --emit` (one `O_APPEND` write, `makedirs`, error line), `--now`, the item of a worktree (`item_of` / `board/events.jsonl`), `telemetry_emit` ignoring the status; `internal/checks` direct spool writer; checks R2.AC1–AC11 |
| `R3` | `bin/with-lock.sh` steps 1–5 and `with_lock_span`; the holder found, the `pane` of the journal, the outcome, the fields of `--emit` that resolve the agent and the holder; checks R3.AC1–AC21 |
| `R4` | `incident` writes a log with the span id of its call; checks R4.AC1–AC5 |
| `R5` | `bin/factory approve` (`internal/checks`, `internal/cli`, `factory-checks#R8.AC1`–`factory-checks#R8.AC3`, `factory-checks#R8.AC6`–`factory-checks#R8.AC7`); checks R5.AC1–AC7 |
| `R6` | `bin/factory preflight` (`internal/checks`, `internal/cli`, `factory-checks#R8.AC1`, `factory-checks#R8.AC4`–`factory-checks#R8.AC7`); checks R6.AC1–AC7 |
| `R7` | `bin/notify.sh` channel and log; checks R7.AC1–AC5 |
| `R8` | `telemetry_log` in `start_agent` and `cmd_remove`; checks R8.AC1–AC5 |
| `R9` | `bin/factory close` (`internal/closing`, `internal/cli`, `factory-close#R6.AC1`–`factory-close#R6.AC5`, `factory-close#R6.AC8`–`factory-close#R6.AC9`); checks R9.AC1–AC8 |
| `R10` | `derived_metrics` and `histogram_metric` in `_export_spool`, per batch; checks R10.AC1–AC6 |
| `R11` | `_commit_records` in `sample()`, the worktree of a commit by first parents, `commits.txt`; checks R11.AC1–AC13 |
| `R12` | `derived_metrics` and `sum_metric` in `_export_spool`, per batch; checks R12.AC1–AC4 |
| `R13` | "The limits of a call": `seconds`, the capped `nap` of the wait, the command in its own group under `--run-timeout`, `end_group`; the group written by the job, `group_runs` in `holder_runs`, the waiting line (code review 1.1); the file removed where the call lets the group go (round 0 of the guard); checks R13.AC1–AC16 in `tests/with-lock.test.sh` |
| `R14` | Revision `item-id-records`: `build_record` and `_commit_record` set `factory.item.id` with the record's item; checks R14.AC1–AC3 in `tests/hooks.test.sh` |
| `R15` | Revision `lock-queue`: "The queue of a resource": `queue_join` with `ln`, `queue_ahead` with `kill -0`, `queue_leave` on every end of a call without the lock, the `mkdir` of the wait loop only when no live call waits before the call, the waiting line; checks R15.AC1–AC7 in `tests/with-lock.test.sh`; `R13.AC3` by the same condition |
| `NFR1` | bash builtins, Python standard library, scripts run by path with no import; both `PATH`s; `tests/lint.sh` |
| `NFR2` | `telemetry_on` with builtins only; no `--now`, `--emit`, `git` or `--once` while disabled; R1 checks |
| `NFR3` | `telemetry_emit … || true`, `--emit` prints only on standard error, `bin/factory approve`/`preflight`/`close` keep exit status and stdout unchanged on telemetry errors; R1.AC3, R2.AC5–AC7, R9.AC6–AC7 checks |
| `NFR4` | one write per record, no lock, no network in a hook; only `bin/factory close` runs `--final`, bounded; R2.AC3, R2.AC4, R9.AC8 checks |
| `NFR5` | `--emit` writes spool record version 1 only, with `end` never before `start`; R2.AC1 check exports every line |
| `NFR6` | command line, incident detail and notification body as `content`; R3.AC11, R4.AC4, R7.AC3 checks |
| `NFR7` | the holder read at the first wait and its pane recorded when it took the lock; the commit's own time; R3.AC18, R3.AC19, R11.AC2 checks |
| `NFR8` | point attributes limited to resource, outcome, item and agent; R10.AC3, R12.AC2 checks |
| `NFR9` | the capped wait, `end_group` from the timer and from `release`, the timer that finishes `end_group` once its sleep is over, `_with_lock_cmd_group` kept until the group is empty; R13.AC1, R13.AC2, R13.AC6–AC9 checks; a holder counts as running while its command's group runs, R13.AC12, R13.AC13, R13.AC15 checks |
| `NFR10` | the turns of `<resource>.queue`, shared through the lock folder; a call that is gone removed by the next try behind it; R15.AC1–AC6 checks |
| `C1` | `otel-core-and-exporter` merged into this worktree; its spool format, settings rule, identifiers, `--once`, `--stop`, `--status` and mock collector used as they are |
| `C2` | Stage 2: `scripts/with-lock.sh`, `scripts/notify.sh`, `scripts/agents.py`, `scripts/telemetry-hook.sh`, `scripts/telemetry.py` (and modules), plus `internal/checks`/`internal/cli` (`factory-checks`) and `internal/closing`/`internal/cli` (`factory-close`) |
| `C3` | no new variable; hooks read the endpoint and `OTEL_SDK_DISABLED` only, and `bin/factory close` reads the timeout |
| `C4` | `tests/hooks.test.sh` on `new_factory`, stand-ins, `tests/mock-collector.py` on `127.0.0.1` |
| `C5` | `tests/lint.sh`, `tests/run.sh` under both `PATH`s, plus `factory-checks` and `factory-close` Go tests |
| `C6` | no vendor, host, path or private name in the changed files |
| `C7` | the sampler and the export cycle reused; `lifecycle.json`, spool record version 1 and the journal files that `bin/factory status` reads unchanged; `cursors.json` gains the key `series` |
| `C8` | scratch repositories with a bare `origin` made by `tests/lib.sh#new_repo` |
| `C9` | `references/running.md` section 11, rows for the six new names; `tests/telemetry-round.test.sh` R6.AC9 run by the task that adds them |
| `C10` | only `scripts/with-lock.sh`, `tests/with-lock.test.sh` and one row of `references/running.md`, section 5, change; exit statuses and records unchanged; the journal gains `group` only; `set -m`, `kill -- -<pgid>` and `sh -c … exec`, no `setsid` |
| `C11` | Revision `item-id-records`: the attribute added in `scripts/telemetry.py` (and in `internal/checks` for `walden.approve` and `delivery.preflight`); spool record version 1, the bash hooks and the export unchanged; checks in `tests/hooks.test.sh` |
| `C12` | Revision `lock-queue`: only `scripts/with-lock.sh` with its usage comment, `tests/with-lock.test.sh` and one line of `CHANGELOG.md`; the queue in `<resource>.queue` of the lock folder, which `bin/factory status` and `bin/factory close` do not read; `ln`, `rm`, `mkdir` and builtins; exit statuses, records and journal unchanged |

### Shared files

- **Stage-2 revision `readers-out` (item E) merge order:** E merges **after A (`factory-status`), B (`factory-metrics`), C (`factory-checks`), and D (`factory-close`) are integrated**. C (`internal/checks`, `internal/cli`) provides `bin/factory approve` (`R5`) and `bin/factory preflight` (`R6`); D (`internal/closing`, `internal/cli`) provides `bin/factory close` (`R9`); E updates `tests/hooks.test.sh` and `tests/with-lock.test.sh` and removes `scripts/approve.sh`, `scripts/preflight-delivery.sh`, `scripts/close.py`, `tests/approve.test.sh`, `tests/preflight.test.sh`, and `tests/close.test.sh` (none of which A–D edit).

Files from earlier rounds (historical context):

- `scripts/telemetry.py`:
  - `_export_spool`: `agent-session-tracing` (revision `session-trace-hierarchy`) gives spool spans without a parent the root of their trace and a `factory.scope`, in the same loop where this revision keeps the records of a batch. That revision comes first in the Queue and is merged first; this branch merges it before the task of this revision that changes `_export_spool` and `cursors.json` (the histograms and the sums), and keeps both changes. The tasks of `bin/with-lock.sh` and of the sampler do not touch those two and can be carried out before.
  - The mapping of metrics: `exporter-redaction-payload-resource` changes `to_metric`, the payload and the resource; `continuous-agent-metrics` exports histograms and sums of its own, and reuses `histogram_metric` and `sum_metric` of this revision. Whichever of the two is merged after this one builds on these functions.
  - `sample()`: `phase-history-and-board-events` (`factory-metrics-and-lifecycle`) and `continuous-agent-metrics` change the sampler too. This revision adds one call in `sample()` and the file `commits.txt`; `lifecycle.json` is unchanged.
  - `cursors.json`: `session-trace-hierarchy` adds the top-level key `tree`, this revision the key `series`; both are kept by `load_cursors` and written whole by `save_cursors`.
  - `build_record` of `--emit`: no other item of the Queue changes it.
- `scripts/with-lock.sh`: no other item of the Queue changes it.
- Revision `lock-timeouts` (round `wf-r3`): `scripts/with-lock.sh` and `tests/with-lock.test.sh` are changed by no other item of that Queue. `references/running.md` gets one row in its section 5 (round 0 of the guard, finding 2.5); item B does not change that file, and no other item of the round changes its section 5. The tasks of code review 1.1 are numbered 22, since task 21 of this feature is item B's (revision `item-id-records`), which merges this branch after it. The three documents of this feature are changed by item B of the round too (revision `item-id-records`); this revision is merged first, and B merges its branch before B's design.
- `references/running.md` section 11 and `tests/telemetry-round.test.sh`: `session-trace-hierarchy`, `phase-history-and-board-events`, `exporter-redaction-payload-resource` and `continuous-agent-metrics` add rows to the same table; each adds its own, and the merge keeps them all. This revision adds no check to `tests/telemetry-round.test.sh`; its R6.AC9 reads the table.
- `tests/lib.sh`, `tests/mock-collector.py`: reused unchanged by this revision.
- Revision `item-id-records` (round `wf-r3`): the three documents of this feature are also changed by item A (revision `lock-timeouts`), merged first and merged here (`9841ead`, then at `1fadd2a`). `scripts/telemetry.py` is split into modules by item 0, merged first: the tasks name the modules where `build_record` and `_commit_record` then are. `tests/hooks.test.sh` (its `CRITERIA` and the count 94 of its closing line) is changed by no other item of the round. The documentation step of the round (PLAN, "Integration and delivery") extends the sentence of `references/running.md` section 11, "The phase of an item", that lists what an `item.phase` span carries and names `factory.item.id` only for the board logs: after this revision `factory.item.id` is also on `item.phase`, `lock.run`, the incident logs of `bin/with-lock.sh`, `walden.approve`, `delivery.preflight` and `factory.git.commit` (round 0, finding 0.2). No test reads that text.
- Revision `lock-queue` (round `wf-r4`): `scripts/with-lock.sh` and `tests/with-lock.test.sh` are changed by no other item of the round (item C, which changed them after this revision, was dropped by the operator on 2026-12-07). `CHANGELOG.md` is changed after this revision by item D, last, which renames `[Unreleased]` to `[0.3.1]`, and by item B if it adds a line; B merges on ready and the merge keeps both lines. The proof of the line of this revision looks for its text anywhere in `CHANGELOG.md`, not under `[Unreleased]`, so D's rename keeps it.
