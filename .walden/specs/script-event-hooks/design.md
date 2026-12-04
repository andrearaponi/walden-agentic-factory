---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-04T11:58:12Z
last_modified: 2026-12-04T11:58:12Z
approved_fingerprint: sha256:2fa56378d22f36cef2f49de896fef847435ae5ce903a428d6148686433451241
source_requirements_approved_at: 2026-12-04T10:37:49Z
source_requirements_fingerprint: sha256:e6422a4bbffacc44f3a8f5e904903852d72f0622d7c388d3338fc0c4ffe6e5fa
---

# Feature Design

## Architecture

The six hooked scripts write records to the spool of `otel-core-and-exporter` through one writer: two internal modes added to `bin/telemetry.py`, `--now` and `--emit`. The four bash hooks decide whether telemetry is enabled without starting a process, through one sourced file, `bin/telemetry-hook.sh`; the two Python hooks decide it with the `settings()` they already have. While telemetry is disabled no hook starts a process for it, so every process a hook starts for telemetry is a run of `bin/telemetry.py`.

```
with-lock.sh ─┐  . bin/telemetry-hook.sh        telemetry_on: TM=1|0, no process
approve.sh   ─┤  TM=1 only:                      bin/telemetry.py --now   → "<time> <span id>"
preflight.sh ─┤                                  bin/telemetry.py --emit … → one line, O_APPEND
notify.sh    ─┘                                                               │
agents.py  ── enabled? (own settings()) ── bin/telemetry.py --emit … ─────────┤
close.py   ── enabled? ── --emit round.closed; --stop (daemon holds lock); --once (bounded)
                                                                              ▼
                                                          state/telemetry/events.jsonl
```

Files:

| File | Change |
| --- | --- |
| `scripts/telemetry.py` | two internal modes, `--now` and `--emit`, kept out of the usage like `--daemon-loop` |
| `scripts/telemetry-hook.sh` | new: functions sourced by the four bash hooks; executable, as lint wants every file of `scripts/` |
| `scripts/with-lock.sh`, `scripts/approve.sh`, `scripts/preflight-delivery.sh`, `scripts/notify.sh` | source the file, take times, write records |
| `scripts/agents.py`, `scripts/close.py` | an enabled check and a call of `bin/telemetry.py` |
| `tests/lib.sh` | unsets every `OTEL_*` variable and `FACTORY_OTEL_CAPTURE` when it loads |
| `tests/hooks.test.sh` | new: the checks of this feature |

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

<!-- assumed: the bash reading of factory.env differs from shlex only for backslash escapes and quotes joined to other text (`"a"b`, `a\ b`, `""x`); a factory.env written as the template writes it never has them, and the Python hooks and bin/telemetry.py use shlex itself (source: scripts/status.py#setting, otel-core-and-exporter design, "Settings"). -->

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

A log's time is the time of the run, and its second word is its attribute `event.name`. A time `<t>` is what `--now` printed. A span's `end` is never before its `start`: spool record version 1 makes such a line invalid, and the exporter would drop it (`NFR5`). Each field is one argument, split at its first `=`; an empty value of `s:` or `c:` drops the attribute. Arguments are decoded from the bytes of the command line as UTF-8, with a byte that is not UTF-8 replaced by U+FFFD.

The record is one JSON object, `json.dumps(record, ensure_ascii=False, separators=(",", ":"))` and `\n`, with `"v": 1` and the times as JSON numbers with 6 decimals. It is written by one `os.write` on a descriptor opened with `O_WRONLY | O_APPEND | O_CREAT` and mode `0o644`, after `os.makedirs(STATE, exist_ok=True)` (`R2.AC1`, `R2.AC2`). One write of one line, with no lock and no `fsync`: the kernel places each `O_APPEND` write at the end of the file whole, so lines of several writers do not mix (`R2.AC3`). A short write, or any `OSError` on `STATE`, prints `telemetry: cannot write state/telemetry: <strerror>`, the line of `otel-core-and-exporter`, and exits 1; nothing else is printed and no traceback (`R2.AC7`). A field it does not know, a missing `start=`, or a value that is not of its type prints `telemetry: --emit: <the field>` and exits 2, with nothing written: the hooks are its only callers, so this is a defect of a hook, shown on its standard error.

### The item of a worktree (`R2.AC9`, `R2.AC10`)

`item-of=<path>`: when `os.path.realpath(path)` is `<real ROOT>/wt/<repo>/<name>`, exactly two folders under `wt/`, the item is the one `bin/approve.sh` finds: in `board/STATUS.md`, the section `## Items`, the first table row whose third cell, without `` ` `` and `*`, starts with a run of `[A-Za-z0-9._-]` equal to `<name>`; its item is the second cell, without `` ` ``, `*` and blanks, kept only when it is made of `[A-Za-z0-9._-]`. Any other path, a missing board, or no row gives no `item`, so the record belongs to the trace of the round.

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

`status` is `ok` for status 0 and `error` otherwise (`R3.AC4`). A call that ends with 75 or 76 never took the lock: `_telemetry_t1` is empty, so it has no `wait_ms` and no `hold_ms` (`R3.AC12`). `--recover`, `--clear`, `-h` and every refused argument end before step 2, so they write no span (`R3.AC14`).

The log of an incident:

```
--emit log lock.incident severity=WARN|INFO item-of=<worktree>
       id=<span id>                                  (run mode only: when _telemetry_id is not empty)
       s:lock.resource=<resource> s:lock.incident=<kind> c:lock.incident.detail=<detail>
```

`WARN` for `dirty`, `timed-out` and `recover-failed`, `INFO` otherwise (`R4.AC3`). In run mode the log carries the span id and the worktree of its call, so it has the `spanId` and the `traceId` of its `lock.run` span (`R4.AC5`). `--recover` and `--clear` have no span and no worktree: their logs belong to the round.

<!-- assumed: "the text of the incident line" of R4.AC4 is its detail, the fourth field of the line in incidents.log; its time, resource and kind are the log's time and attributes (source: R4.AC2, R4.AC4). -->
<!-- assumed: a call that ends with 75 or 76 took no lock; its commit_sha is the commit of the worktree at the start of the call (source: R3.AC10 names the moment the lock was taken, which such a call does not have). -->

### `bin/approve.sh` (`R5`)

After the phase is accepted (the last check that exits 2 for a bad argument): source the hook file, `telemetry_on`, set `TOP=""`, `_telemetry_reason=""`, `_telemetry_t0=""` and `_telemetry_id=""`, `telemetry_now _telemetry_t0 _telemetry_id`, `trap 'approve_span $?' EXIT`. The checks that follow can exit 2 before `TOP` is computed (no folder, not a git worktree): the trap then writes an `unchecked` span with no worktree. `refuse` and the inline refusal after round 0 keep the text they print after `REFUSED ` in `_telemetry_reason`, set once.

```
--emit span walden.approve start=T0 id=<span id> status=ok|error item-of=<top>
       s:walden.feature=<feature> s:walden.phase=<phase> i:exit_code=<status>
       s:approve.outcome=approved|refused|unchecked      (0, 1, 2)
       s:approve.reason=<_telemetry_reason>             (when set)
       s:worktree=<top> s:commit_sha=<git -C top rev-parse HEAD 2> /dev/null || true>   (when top is not empty)
```

`<top>` is the real path that the script computes. A refusal by Walden itself prints no `REFUSED` line, so it has no `approve.reason`.

### `bin/preflight-delivery.sh` (`R6`)

After the arguments are accepted (after the check of `--all` with features): source the hook file, `telemetry_on`, set `TOP=""`, `findings=0`, `own_out=""`, `_telemetry_t0=""` and `_telemetry_id=""`, then `telemetry_now _telemetry_t0 _telemetry_id`. `_telemetry_features` is `--all`, the features joined by a space, or empty; it is taken before `FEATURES` is set to `("")` for `--all`, and written `${FEATURES[*]+"${FEATURES[*]}"}`, which bash 3.2 accepts for an empty array under `set -u`. The script's own `trap … EXIT`, which removes the output of the factory's checks, becomes one function that removes it and then writes the span. That function is installed here, before `cd "$WT"` and the checks that exit 2, and the later `trap … EXIT` line is removed; the later `own_out=""` stays as it is. The span it writes:

```
--emit span delivery.preflight start=T0 id=<span id> status=ok|error item-of=<top>
       i:exit_code=<status> s:delivery.outcome=passed|refused|unchecked   (0, 1, 2)
       i:delivery.findings=<findings>                    (the REFUSED lines it printed)
       s:delivery.features=<_telemetry_features>         (when not empty)
       s:worktree=<top> s:commit_sha=<git rev-parse HEAD 2> /dev/null || true> (when top is not empty)
```

### `bin/notify.sh` (`R7`)

After the check of the title, before `factory.env` is sourced: source the hook file, `telemetry_on`; then `telemetry_source_env "$ROOT/factory.env"` in place of the bare `.` of that file. The channel is `herdr` when Herdr showed it, `desktop` when `osascript` or `notify-send` did, and `bell` otherwise. After its last line of output:

```
--emit log operator.notify body=<title, with "[ROUND] " in front as the script writes it>
       s:notify.channel=<channel> c:notify.body=<body>
```

The help text is lines 2 to 12 of the script: nothing is added above line 13.

### `bin/agents.py` (`R8`)

`telemetry_log(action, name, severity="INFO", row=None, pane=None)`: when enabled, `subprocess.run([<ROOT>/bin/telemetry.py, "--emit", "log", "agent.lifecycle", "severity=…", "s:agent.action=…", "s:agent.name=…", …], stdin=DEVNULL, stdout=DEVNULL)`, standard error inherited. An `OSError` (no `bin/telemetry.py`) prints `agents: telemetry: <error>` on standard error and goes on.

- `start_agent`, after its line `started …`: `start`, with `agent.role` and `agent.kind` from the row and `agent.pane` (`R8.AC1`, `R8.AC2`).
- `start_agent`, in the `else` of its loop, just before `die`: `start-failed`, `ERROR`, with the same attributes (`R8.AC4`).
- `cmd_remove`, after its line `removed …`: `remove`, with `agent.pane` of the recorded pane (`R8.AC3`). The pane is kept in a variable, `pane = panes[name]["pane"]`, before `del panes[name]`.

`list` and `--dry-run` never reach these points (`R8.AC5`).

<!-- assumed: "fails to start an agent" of R8.AC4 is the start that Herdr refused after the four tries of start_agent; a check that stops the command before anything is started (a bad row, no role file) is a refused command, not a failed start (source: scripts/agents.py#start_agent, R8.AC4's acceptance check). -->

### `bin/close.py` (`R9`)

After the last line it prints and before `return 0`, so every run that does not close the round, and exits 1 or 2, is untouched (`R9.AC3`):

1. When enabled: `--emit log round.closed body="round closed"` with `i:close.worktrees.needed`, `i:close.worktrees.unneeded` and `i:close.worktrees.removed`, the three numbers of its line `worktrees of wt/` (`R9.AC1`, `R9.AC2`). No `item-of`. Standard input and output to `/dev/null`, standard error inherited, so the line of `--emit` about a spool it cannot write reaches the user (`R2.AC7`); its status is ignored. An `OSError` of `subprocess.run` (no `bin/telemetry.py`, or one that cannot be run) is caught and prints nothing: step 3 meets the same cause and prints the one line of `R9.AC7`.
2. Enabled or not: when `state/telemetry/daemon.lock` exists and another process holds it (an `fcntl.flock(LOCK_EX | LOCK_NB)` on a descriptor opened read-only, without creating anything, fails), run `bin/telemetry.py --stop`, with its output captured, and a limit of the timeout plus 15 seconds (`R9.AC4`). A free lock is released at once and nothing is run, so a disabled factory with no daemon is left as it was (`R1.AC1`, `R1.AC2`). An `OSError` of the probe (no file, `state/telemetry` not a folder) counts as no daemon. A `--stop` that exits other than 0, raises `subprocess.TimeoutExpired`, or raises `OSError` prints one line, `close: the telemetry daemon did not stop (<the last line of its errors, or "no answer in <n> s", or "no bin/telemetry.py">)`, and `bin/close.py` goes on to step 3.
3. When enabled: run `bin/telemetry.py --once`, output captured, with `timeout=` the export timeout plus 5 seconds (`R9.AC5`, `R9.AC8`). The export timeout is `OTEL_EXPORTER_OTLP_TIMEOUT` from the environment or `factory.env`, as a positive integer of milliseconds, otherwise 10000, as `otel-core-and-exporter` reads it. On expiry `subprocess.run` kills the run. `subprocess.TimeoutExpired` and `OSError` are caught.
4. When step 3 exits other than 0, runs out of time, or cannot start (no `bin/telemetry.py`): one line on standard error, `close: the telemetry of the round was not all exported (<the last line of its errors, or "no answer in <n> s", or "no bin/telemetry.py">); bin/telemetry.py --once sends the rest` (`R9.AC7`). No step lets an exception out of `main`, so no run prints a `Traceback`, and the exit status stays 0 (`R9.AC6`).

The daemon is stopped before the export, so the export does not wait for a cycle of the daemon on `export.lock`. The spans of every other hook carry their own span id; a record sent twice, once by a cycle cut short and once by the final export, keeps its identity.

### Tests

- `tests/lib.sh` unsets `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_EXPORTER_OTLP_HEADERS`, `OTEL_EXPORTER_OTLP_COMPRESSION`, `OTEL_EXPORTER_OTLP_TIMEOUT`, `OTEL_SERVICE_NAME`, `OTEL_RESOURCE_ATTRIBUTES`, `OTEL_SDK_DISABLED` and `FACTORY_OTEL_CAPTURE` when it loads. Once the scripts are hooked, an existing test run in a shell with an endpoint would write a spool, and `tests/close.test.sh` would send it to that collector.
- `tests/hooks.test.sh` follows the frame of `tests/telemetry.test.sh`: `bash tests/hooks.test.sh <criterion> …` runs only the named criteria and fails on an unknown name; each criterion is one function with its own scratch factory; each check ends its name with `(script-event-hooks <criterion>)`; the function ends with `ok    criterion holds (script-event-hooks <criterion>)` only when at least one check ran and none failed; run whole, the file ends with `every criterion of script-event-hooks holds (64)`, over the 64 criteria other than `R1.AC3`, listed literally.
- A check enables telemetry by a line in the scratch `factory.env` or a variable on the command line, with the endpoint of a mock collector of `tests/mock-collector.py`. It reads the spool as JSON lines, and what a backend receives by running `$F/bin/telemetry.py --once` and reading the mock's `requests.jsonl`.
- Stand-ins, first in `PATH`, as the existing tests use them: `walden` (from `tests/approve.test.sh` and `tests/preflight.test.sh`), a Herdr that keeps tabs, panes and agents in a file (the one of `tests/agents.test.sh`, copied, with a switch that makes `agent start` fail), and `herdr`, `osascript` and `notify-send` for `bin/notify.sh`, which the test copies from `scripts/notify.sh` over the scratch factory's replacement. No check reaches a real Herdr, notifies the person who runs it, or leaves `127.0.0.1`.
- Expected values: literals of the requirements and of the test (markers, exit statuses, names), the test's own clock readings, `git rev-parse HEAD` read by the test before a call, and the round and item trace identifiers computed by the test with `hashlib` from the formulas of `otel-core-and-exporter` ("Identifiers").

## Options Considered

1. **Chosen: one writer in `bin/telemetry.py`, called only when enabled.** One place builds a record of spool record version 1 and appends it, and `bin/telemetry.py` already owns that format. Every process a hook starts for telemetry is a run of that file, so one stand-in sees them all (`R1.AC2`).
2. **Bash writes the line itself with `printf >>`.** It saves the process of the write, but bash 3.2 still needs a process for any time finer than a second, a command line with control characters needs JSON escaping that bash 3.2 does badly, and the item lookup would be written again in each script. Rejected.
3. **A separate writer script, such as `bin/telemetry-emit.py`.** It keeps `scripts/telemetry.py` as `otel-core-and-exporter` leaves it, and avoids the merge with the features that also extend it. It either copies the format code or imports the internals of `bin/telemetry.py`, and a second file runs for telemetry. Rejected: the merge is one dispatch line and two functions.
4. **The Python hooks append the line in-process.** No process, but a second writer of the format. Rejected: an agent start or a close already costs seconds.
5. **Times from the mtimes of the lock's journal files**, written by builtins, to save the two `--now` runs of `bin/with-lock.sh`. Rejected: the result depends on the timestamp resolution of the file system of the lock folder.

## Simplicity And Elegance Review

- One format writer, one sourced file of five functions, and in each hook one call where its event ends. The hooks pass facts they already have (exit status, worktree, findings, reason); `bin/telemetry.py` turns them into a record.
- No new environment variable, no new option of any hooked script, no change to what any of them prints or returns.
- No randomness or clock in bash: `--now` gives both, so the bash hooks stay builtins plus one call per time they read.
- Not added: a span for `--recover` and `--clear`, a time per hook step, a retry of a failed append, a link from `lock.run` to the agent's tool call (`agent-session-tracing`).

## Failure Modes And Tradeoffs

- **Cost while enabled.** `bin/with-lock.sh` starts `--now` twice, `git rev-parse` once and `--emit` once, plus one `--emit` per incident; `bin/approve.sh` and `bin/preflight-delivery.sh` start `--now` and `--emit` and, in a worktree, one `git rev-parse`; `bin/notify.sh` one `--emit`; `bin/agents.py` one per agent event; `bin/close.py` up to three. Each run of `bin/telemetry.py` costs a Python start and the compilation of the script, some tens of milliseconds. Accepted: the commands these wrap last seconds to minutes. While disabled the cost is a read of `factory.env` by builtins.
- **The spool cannot be written** (a full disk, `state/telemetry` not a folder): the record is lost, one line on standard error says so, the hook goes on with its status and output.
- **A hook killed with `SIGKILL`**, or a `bin/with-lock.sh` killed while its trap runs: no span, or a span without its end. Out of scope.
- **Clock steps.** A wall-clock step between `T0` and `T1` gives a wrong `wait_ms` or `hold_ms`, even a negative one. Accepted: spans of OpenTelemetry are wall-clock times too. A step back between `T0` and the end of a span would give an `end` before its `start`, a line that spool record version 1 rejects: `--emit` sets such an `end` to `start`, so the span is kept with a duration of 0.
- **The bash reading of `factory.env`** follows shlex for the forms a factory uses; a value with backslashes or quotes joined to other text can read differently (see the note in Architecture). The worst case is one record written or missed.
- **The final export of `bin/close.py`** sends what is in the spool at that moment. A hook of another factory command running at the same time appends after it; the next `--once` or daemon sends it.
- **`bin/close.py` waits** for `--stop` up to the timeout plus 15 seconds when a daemon does not stop, and for `--once` up to the timeout plus 5 seconds. A collector that never answers costs a closing round that long.
- **The same span sent twice.** A daemon cycle cut short by `--stop` and the final export can send the same records twice, with the same span ids: the at-least-once of `otel-core-and-exporter`.
- **`R8.AC4` costs 12 seconds**: `start_agent` tries four times with 3 seconds between tries, and a hook adds no seam to it. Rejected change: a setting for that delay, because `C3` forbids a new variable and the delay is the agent's, not the hook's.

## Verification Plan

Every criterion but `R1.AC3` is proven by `tests/hooks.test.sh`, through the scripts a user runs, in a scratch factory made by `tests/lib.sh#new_factory` (or, for `bin/close.py`, a product and a round as `tests/close.test.sh` makes them). The checks look where a user or a backend would: the exit status and the output of the hooked script, the lines of `state/telemetry/events.jsonl`, and the requests that `tests/mock-collector.py` received after `$F/bin/telemetry.py --once`. `R1.AC3` is proven by the existing test files of the hooked scripts, run as they are: `bash tests/run.sh with-lock approve preflight agents close`, with every `OTEL_*` variable unset by `tests/lib.sh`.

The file runs under the default `PATH` and under `PATH=/usr/bin:/bin:/usr/sbin:/sbin` (`NFR1`), and `tests/lint.sh` runs `bash -n` and `shellcheck` on it and on `scripts/telemetry-hook.sh`. No proof imports a script, and every Python run of the tests uses `-B`.

Times. `R2.AC11`, `R3.AC5`, `R3.AC6` and `R9.AC8` state bounds, and each is decided by one run. The first three compare a span with readings of the test's own clock taken around the call, so a loaded machine makes both sides longer and cannot make a correct run fail. `R9.AC8` has a margin of ten: a 500 ms export timeout, so a 5.5-second bound, against a collector that holds its answer 20 seconds; the run must end in under 6 seconds where the same run disabled takes under 1. The factory serialises full suites; the proofs carry no lock.

Cost: about 64 scratch factories at 0.7 seconds, `R8.AC4`'s 12 seconds, `R2.AC3`'s 200 calls in 8 parallel loops, and the waits of `R3.AC5`, `R9.AC4` and `R9.AC8`. The file is expected to take about two minutes.

### Testability Matrix

Mode: review of the drafted design. Language: bash 3.2 and Python 3.9 standard library. Footprint: `scripts/with-lock.sh` (`journal_head`, `incident`, `mark_dirty`, `release`, the wait loop, the `--run-timeout` branch), `scripts/approve.sh` (`refuse`, the inline refusal), `scripts/preflight-delivery.sh` (`refuse`, its `EXIT` trap), `scripts/notify.sh`, `scripts/agents.py` (`settings`, `start_agent`, `cmd_remove`), `scripts/close.py` (`settings`, `main`), `scripts/telemetry.py` (new modes), `scripts/telemetry-hook.sh` (new), `tests/lib.sh` (`new_factory`, `new_repo`, `wait_for`), `tests/mock-collector.py`, the stand-ins of `tests/agents.test.sh`, `tests/approve.test.sh` and `tests/preflight.test.sh`.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | each of the six scripts, in three disabled settings: endpoint unset; set in `factory.env` and empty in the environment; `OTEL_SDK_DISABLED=TRUE  # off` in `factory.env` with the endpoint set; and in a factory without `state/telemetry/`. Also, with the endpoint in `factory.env` and empty in the environment: `with-lock.sh plain -- bin/notify.sh t` whose post hook fails, so `bin/with-lock.sh` runs `bin/notify.sh` from `mark_dirty` too | listing of `state/telemetry/` with sizes before and after | identical; absent stays absent | example | inner loop | none: `telemetry_source_env` (Architecture) |
| `R1.AC2` | the six scripts disabled, `bin/telemetry.py` replaced by a stand-in that records its calls, no `state/telemetry/`; and the `with-lock.sh` call of `R1.AC1` with a failing post hook | the stand-in's record | empty | example | inner loop | none: every telemetry process of a hook is `bin/telemetry.py`, and `factory.env` does not replace a setting of the environment (Architecture) |
| `R1.AC3` | the existing test files of the hooked scripts, every `OTEL_*` unset | `tests/run.sh with-lock approve preflight agents close` | `tests: all green`; the five files unchanged | example | checkpoint | none: `tests/lib.sh` unsets the variables |
| `R2.AC1` | each script enabled once | spool lines; spans and logs received after `--once` | every line a JSON object; received count = line count | example | inner loop | none |
| `R2.AC2` | no `state/telemetry/`; one `with-lock.sh plain -- true` | spool | one `lock.run` line | example | inner loop | none |
| `R2.AC3` | 8 loops of 25 `with-lock.sh` calls on 8 resources, 3000-byte command line, `full` | spool; received spans | 200 lines that parse; 200 `lock.run` spans | property | inner loop | none: platform control (the kernel's `O_APPEND`) |
| `R2.AC4` | mock listening; five scripts enabled | `requests.jsonl` before any `--once` | absent or empty; spool has their lines | example | inner loop | none |
| `R2.AC5` | `state/telemetry` a regular file; each script enabled, `with-lock` command exits 7 | exit statuses | 7; each other the same as the same run disabled | example | inner loop | none |
| `R2.AC6` | as `R2.AC5` | standard output | the command's alone; each other the same as disabled | example | inner loop | none |
| `R2.AC7` | as `R2.AC5` | standard error | a line with `state/telemetry`; no `Traceback` | example | inner loop | none |
| `R2.AC8` | endpoint only in `factory.env`, written as its last line with `  # mock` after the value and no newline at the end; `with-lock`, `notify` | spool | one record each | example | inner loop | none |
| `R2.AC9` | `with-lock` in `wt/repo/feat` with `STATUS.md` giving `feat` item `B`; `approve.sh`, `preflight-delivery.sh` given it | received `traceId` | the test's own hash of the trace of item `B` | example | inner loop | none |
| `R2.AC10` | `with-lock` outside git; in a worktree no row names | received `traceId` | the test's own hash of the round's trace | example | inner loop | none |
| `R2.AC11` | a call of each span-writing script, the test's clock read before and after | received start and end | start ≥ before − 10 ms; end ≤ after + 10 ms; start ≤ end | example | inner loop | none: `--now` gives the clock (Architecture) |
| `R3.AC1` | `with-lock.sh plain -- true` | received spans | exactly one, `lock.run` | example | inner loop | none |
| `R3.AC2` | same | `lock.resource` | `plain` | example | inner loop | none |
| `R3.AC3` | commands exiting 0 and 7; one stopped by `--run-timeout 1` | `exit_code` | 0, 7, 124 | example | inner loop | none |
| `R3.AC4` | same | `status.code` | 1, 2, 2 | example | inner loop | none |
| `R3.AC5` | a holder keeps `plain` 2 s after the call starts (`--poll 1`); a call on a free resource | `wait_ms`; duration by the test's clock | ≥ 1500 and ≤ duration; lower than duration | example | inner loop | none |
| `R3.AC6` | command `sleep 0.5` | `hold_ms`; duration | ≥ 500 and ≤ duration | example | inner loop | none |
| `R3.AC7` | the calls of `R3.AC3` | `timed_out` | `true` for the stopped one, `false` for the others | example | inner loop | none |
| `R3.AC8` | a post hook that fails; one that succeeds | `dirty`; `.dirty` file | `true` and present; `false` | example | inner loop | none |
| `R3.AC9` | call in a subfolder of `wt/repo/feat`; call outside git | `worktree` | `<factory>/wt/repo/feat`; absent | example | inner loop | none |
| `R3.AC10` | call in that worktree | `commit_sha` | `git rev-parse HEAD` read by the test before | example | inner loop | none |
| `R3.AC11` | command holding a marker; `full`, then `metadata` | `command`; every received body | holds the marker; no body holds it | example | inner loop | none |
| `R3.AC12` | `--timeout 1 --poll 1` behind a holder; a call on a dirty resource | `exit_code`; `hold_ms` | 75 and 76; absent | example | inner loop | none |
| `R3.AC13` | wrapper and command sent `SIGTERM` while the command sleeps | `exit_code` | 143 | example | inner loop | none |
| `R3.AC14` | `--recover`, `--clear`, a refused argument | spool | no `lock.run` line | example | inner loop | none |
| `R4.AC1` | run stopped by `--run-timeout`, post hook that fails, `--recover` that fails, one that succeeds, `--clear` | lines added to `incidents.log`; incident logs received | equal counts | example | inner loop | none |
| `R4.AC2` | same | `lock.incident`, `lock.resource` | `timed-out`, `dirty`, `recover-failed`, `recovered`, `cleared`, each with its resource | example | inner loop | none |
| `R4.AC3` | same | `severityText` | `WARN` ×3, `INFO` ×2 | example | inner loop | none |
| `R4.AC4` | run stopped by `--run-timeout`, command with a marker; `full`, then `metadata` | `lock.incident.detail`; every body | holds the marker; no body holds it | example | inner loop | none |
| `R4.AC5` | same run | log `spanId`, `traceId`; its span's | equal | example | inner loop | none |
| `R5.AC1` | approved (`requirements`, stand-in `walden` exit 0), refused (design, last round 0 found a major), unchecked (a folder outside git) | received spans | one `walden.approve` each | example | inner loop | none |
| `R5.AC2` | `feat design` | `walden.feature`, `walden.phase` | `feat`, `design` | example | inner loop | none |
| `R5.AC3` | the three calls | `exit_code`; `status.code` | 0, 1, 2; 1, 2, 2 | example | inner loop | none |
| `R5.AC4` | the three calls | `approve.outcome` | `approved`, `refused`, `unchecked` | example | inner loop | none |
| `R5.AC5` | refused call | `approve.reason`; its output | text after `REFUSED ` on the first such line | example | inner loop | none |
| `R5.AC6` | approved call | `worktree`, `commit_sha` | `<factory>/wt/repo/feat`; the test's `git rev-parse HEAD` | example | inner loop | none |
| `R5.AC7` | no argument; phase `bogus`; four arguments | spool | no `walden.approve` line | example | inner loop | none |
| `R6.AC1` | clean call; refused call | received spans | one `delivery.preflight` each | example | inner loop | none |
| `R6.AC2` | same | `exit_code`; `status.code` | 0, 1; 1, 2 | example | inner loop | none |
| `R6.AC3` | same; a factory check that exits 3; a folder outside git, which exits 2 before `TOP` is set | `delivery.outcome` | `passed`, `refused`, `unchecked`, `unchecked` | example | inner loop | none |
| `R6.AC4` | uncommitted file and `$HOME` in a tracked file; clean call | `delivery.findings` | 2; 0 | example | inner loop | none |
| `R6.AC5` | `feat-a feat-b`, `--all` (stand-in `walden`), no feature | `delivery.features` | `feat-a feat-b`, `--all`, absent | example | inner loop | none |
| `R6.AC6` | clean call | `worktree`, `commit_sha` | `<factory>/wt/repo/feat`; the test's `git rev-parse HEAD` | example | inner loop | none |
| `R6.AC7` | no argument; unknown option | spool | no `delivery.preflight` line | example | inner loop | none |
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
| `R9.AC1` | a run of `close.py` that exits 0 | received logs | one `round.closed`, `traceId` of the round | example | inner loop | none |
| `R9.AC2` | worktrees made so the run prints `1 still needed, 2 not needed and still there, 0 removed` | that line; the three attributes | the line; 1, 2, 0 | example | inner loop | none |
| `R9.AC3` | a run without product (exit 1); an unknown argument (exit 2) | spool | no `round.closed` line | example | inner loop | none |
| `R9.AC4` | a daemon of `--daemon --interval 0.2`; `close.py` enabled; again with the endpoint unset for `close.py` | `kill -0` of `daemon.pid`'s pid | not running, both times | example | checkpoint | none |
| `R9.AC5` | spool lines of other scripts; no daemon; mock 200 | received records; `--status` | those records and `round.closed`; `0 bytes` pending | example | inner loop | none |
| `R9.AC6` | endpoint at a closed port; mock answering 503; no `bin/telemetry.py` | exit status | 0 each | example | inner loop | none |
| `R9.AC7` | same | standard error; standard output | one `not all exported` line, no `Traceback`; output as disabled | example | inner loop | none |
| `R9.AC8` | `OTEL_EXPORTER_OTLP_TIMEOUT=500`, mock holding answers 20 s; and a stand-in `bin/telemetry.py` that exits 0 at once for `--emit` and `--stop` and runs `exec sleep 30` for `--once` | elapsed time by the test; the stand-in's pid | under 6 s; under 10 s and the stand-in no longer runs | example | checkpoint | oracle: see the gap line |

Gap lines:

- `R1.AC2`, `NFR2`: "no process for telemetry" is visible only if every such process goes through one door. Accepted change: the hooks start no process for telemetry but `bin/telemetry.py` while disabled; the bash check uses builtins only (Architecture, "Enabled or not, without a process"; "The writer").
- `R1.AC1`, `R1.AC2`: a bash hook that sources `factory.env` replaces, in place, a setting that the environment exported, so a command or a `bin/notify.sh` started by a disabled `bin/with-lock.sh` sees the endpoint of `factory.env` and writes records (round 0, finding 0.1). Accepted change: `telemetry_source_env` keeps the eight settings of the environment across the sourcing, and the `R1.AC1` and `R1.AC2` rows run a `bin/with-lock.sh` whose post hook fails (Architecture, "Enabled or not, without a process").
- `R2.AC11`, `R3.AC5`, `R3.AC6`: bash 3.2 has no clock finer than a second. Accepted change: `bin/telemetry.py --now` (Architecture, "The writer").
- `R4.AC5`: the log of an incident must carry an identifier its span gets only when the call ends. Accepted change: the span id is drawn at the start of the call, by `--now`, and passed to the span and to every incident log (Architecture, `bin/with-lock.sh`).
- `R9.AC8`: with the mock collector alone, `bin/telemetry.py --once` ends after its own 500 ms socket timeout, so a `bin/close.py` with no limit of its own passes the stated check. Accepted change: a second case, with a stand-in `bin/telemetry.py` that exits 0 at once for `--emit` (step 1) and `--stop`, and whose `--once` is `exec sleep 30`, so the process `bin/close.py` kills is the sleeper itself and no orphan `sleep` is left: `bin/close.py` must return in under 10 seconds and the stand-in must be gone (Architecture, `bin/close.py`, step 3).
- `R1.AC3`, every criterion: an endpoint in the shell of the person who runs the tests would reach the hooks of the existing tests, and `tests/close.test.sh` would export to it. Accepted change: `tests/lib.sh` unsets the variables (Architecture, "Tests").
- `R2.AC3`: the check is a stress, not a proof that lines never mix; a writer that writes a line in two parts can pass a run. Accepted: one `os.write` per line is the design's rule, and the 3000-byte lines from 8 writers make a mix likely if the rule is broken.
- `R8.AC4`: no gap; the check costs 12 seconds. Rejected change: a setting for the delay between tries (Failure Modes And Tradeoffs).

No criterion is unverifiable.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `telemetry_on` before `factory.env` is sourced; `telemetry_source_env` keeps the settings of the environment; the enabled check of `agents.py` and `close.py`; `close.py` runs `--stop` only for a held `daemon.lock`; `tests/lib.sh` unsets the variables; checks R1.AC1, R1.AC2, and the existing test files for R1.AC3 |
| `R2` | `bin/telemetry.py --emit` (one `O_APPEND` write, `makedirs`, error line), `--now`, the item of a worktree, `telemetry_emit` ignoring the status; checks R2.AC1–AC11 |
| `R3` | `bin/with-lock.sh` steps 1–5 and `with_lock_span`; checks R3.AC1–AC14 |
| `R4` | `incident` writes a log with the span id of its call; checks R4.AC1–AC5 |
| `R5` | `bin/approve.sh` trap and `_telemetry_reason`; checks R5.AC1–AC7 |
| `R6` | `bin/preflight-delivery.sh` trap, findings and features; checks R6.AC1–AC7 |
| `R7` | `bin/notify.sh` channel and log; checks R7.AC1–AC5 |
| `R8` | `telemetry_log` in `start_agent` and `cmd_remove`; checks R8.AC1–AC5 |
| `R9` | `bin/close.py` steps 1–4, none of which lets an exception out; checks R9.AC1–AC8 |
| `NFR1` | bash builtins, Python standard library, scripts run by path with no import; both `PATH`s; `tests/lint.sh` |
| `NFR2` | `telemetry_on` with builtins only; no `--now`, `--emit`, `git` or `--once` while disabled; R1 checks |
| `NFR3` | `telemetry_emit … || true`, `--emit` prints only on standard error, `close.py` keeps 0; R1.AC3, R2.AC5–AC7, R9.AC6–AC7 checks |
| `NFR4` | one write per record, no lock, no network in a hook; only `close.py` runs `--once`, bounded; R2.AC3, R2.AC4, R9.AC8 checks |
| `NFR5` | `--emit` writes spool record version 1 only, with `end` never before `start`; R2.AC1 check exports every line |
| `NFR6` | command line, incident detail and notification body as `content`; R3.AC11, R4.AC4, R7.AC3 checks |
| `C1` | `otel-core-and-exporter` merged into this worktree; its spool format, settings rule, identifiers, `--once`, `--stop`, `--status` and mock collector used as they are |
| `C2` | the six scripts; the shared helper in `scripts/telemetry-hook.sh` and two modes of `scripts/telemetry.py`, both copied to `bin/` |
| `C3` | no new variable; hooks read the endpoint and `OTEL_SDK_DISABLED` only, and `close.py` the timeout |
| `C4` | `tests/hooks.test.sh` on `new_factory`, stand-ins, `tests/mock-collector.py` on `127.0.0.1` |
| `C5` | `tests/lint.sh`, `tests/run.sh` under both `PATH`s |
| `C6` | no vendor, host, path or private name in the changed files |

### Shared files

- `scripts/telemetry.py`: created by `otel-core-and-exporter` (A, merged here first); this feature adds `--now` and `--emit` and one dispatch line. `agent-session-tracing` (C) and `factory-metrics-and-lifecycle` (D) extend it too. Order: A, then B, then C, then D. C is specified in parallel with B: its merge at integration meets this feature's dispatch lines in the argument reading.
- `scripts/agents.py`: this feature adds `telemetry_log` in `start_agent` and `cmd_remove`; D starts the daemon from `up`. B is merged first; D merges B before it designs on that file.
- `tests/lib.sh`: this feature adds the unset of the `OTEL_*` variables near its top. If C or D change the file, B is merged first.
- `tests/mock-collector.py`: reused unchanged from A.
- `state/telemetry/events.jsonl`: written in A's format, no change to it.
