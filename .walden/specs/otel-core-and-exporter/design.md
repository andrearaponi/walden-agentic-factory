---
walden_schema_version: v1alpha1
status: in-review
approved_at: 
last_modified: 2026-12-04T10:29:23Z
approved_fingerprint: 
source_requirements_approved_at: 
source_requirements_fingerprint: 
---

# Feature Design

## Architecture

One new executable script, `scripts/telemetry.py`, Python 3.9 standard library only. `scripts/factory-init.sh` already copies every file of `scripts/` but `factory-*` into a factory's `bin/`, so it becomes `bin/telemetry.py` with no change to the installer. One new test file, `tests/telemetry.test.sh`, and one new test helper, `tests/mock-collector.py`, which later features reuse.

```
writers (later features)          bin/telemetry.py                               collector
  append one JSON line   ──►  state/telemetry/events.jsonl                         (any OTLP/HTTP)
                                    │  read from cursor, complete lines only
                                    ▼
                         settings ─► records ─► clean texts ─► OTLP JSON ─► gzip ─► POST /v1/{traces,logs,metrics}
                                                                                    │ all 2xx?
                                    state/telemetry/cursors.json ◄── yes: new offset (os.replace)
```

### Where the script finds things

- `ROOT` is the parent of the folder that holds the script, as in every other script (`os.path.dirname(os.path.dirname(os.path.abspath(__file__)))`). `REAL` is `os.path.realpath(ROOT)`.
- `STATE` is `ROOT/state/telemetry`. The script creates it, with `os.makedirs`, only when telemetry is enabled and a mode needs to write (`--once`, `--daemon`).
- Files under `STATE`:

| File | Written by | What it holds |
| --- | --- | --- |
| `events.jsonl` | writers of later features (tests here) | the spool: one record per line |
| `cursors.json` | export cycle | `{"version": 1, "sources": {"events.jsonl": {"offset": <int>, "generation": <int>}}}` |
| `cursors.json.bad` | export cycle | an unparsable `cursors.json`, set aside (`R6.AC4`) |
| `export.lock` | export cycle | empty; `fcntl.flock` exclusive lock held during one cycle (`R6.AC5`) |
| `daemon.lock` | daemon | empty; `fcntl.flock` exclusive lock held for the daemon's life |
| `daemon.pid` | daemon | its pid, one line |
| `daemon.log` | daemon | one line each time the result of a cycle changes (ok → failed, failed → ok) |
| `last.json` | export cycle | `{"time": <unix seconds>, "ok": <bool>, "detail": "<signal: HTTP 503 | error text | ok>"}` |

A source key in `cursors.json` is the path of the source relative to `STATE` when it is under it, otherwise its absolute path. Later features that add sources (agent sessions) add keys; this feature has one source, `events.jsonl`.

### Settings (`R1`, `R2`)

`settings(environ, ROOT)` returns a dict of the eight names `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_EXPORTER_OTLP_HEADERS`, `OTEL_EXPORTER_OTLP_COMPRESSION`, `OTEL_EXPORTER_OTLP_TIMEOUT`, `OTEL_SERVICE_NAME`, `OTEL_RESOURCE_ATTRIBUTES`, `OTEL_SDK_DISABLED`, `FACTORY_OTEL_CAPTURE`. For each name:

1. a name present in the environment gives its value, even when empty;
2. otherwise the last line `NAME=...` of `ROOT/factory.env` gives it, read with `shlex.split(..., comments=True)` as `scripts/status.py#setting` does;
3. otherwise it is `""`.

<!-- assumed: a variable present but empty in the environment wins over factory.env, so `OTEL_EXPORTER_OTLP_ENDPOINT= <command>` turns telemetry off for one command (source: requirements, "a setting" and R1.AC6). -->

`enabled(s)` is `s["OTEL_EXPORTER_OTLP_ENDPOINT"].strip() != "" and s["OTEL_SDK_DISABLED"].strip().lower() != "true"`. The check runs before any file under `STATE` is opened and before `urllib`, `gzip` or `fcntl` are imported, so a disabled run reads `factory.env` and exits.

Derived values:

- *capture*: `full` when `FACTORY_OTEL_CAPTURE` is exactly `full`, otherwise `metadata`.
- *compression*: gzip unless `OTEL_EXPORTER_OTLP_COMPRESSION` is `none` (any other value is gzip).
- *timeout*: `OTEL_EXPORTER_OTLP_TIMEOUT` as a positive integer of milliseconds, otherwise 10000.
- *headers*: `OTEL_EXPORTER_OTLP_HEADERS` split on `,`, each part split on the first `=`, key and value stripped and percent-decoded with `urllib.parse.unquote`; a part without `=` or with an empty key is ignored.
- *resource attributes*: `OTEL_RESOURCE_ATTRIBUTES`, parsed the same way.
- *endpoint*: split with `urllib.parse.urlsplit`. A user and password in it are taken out of the URL and sent as `Authorization: Basic`, unless the headers already have `Authorization`. The URL of a signal keeps scheme, host, port and query, and its path is `path.rstrip("/") + "/v1/" + signal` (`R2.AC4`).
- *shown endpoint* (`--status`): `scheme://host[:port]path`, without user, password, query or fragment (`R7.AC10`).

### The spool record, version 1 (the contract for later features)

One JSON object per line, UTF-8, ended by `\n`. Writers append whole lines with `O_APPEND`. Times are seconds since the Unix epoch, as a JSON number: an integer or a decimal, such as `1764843000` or `1764843000.123456`. The reader parses numbers with `decimal.Decimal` and converts times to nanoseconds exactly (`int(t * 10**9)`).

| Field | Kinds | Required | Meaning |
| --- | --- | --- | --- |
| `v` | all | no | format version; absent means 1; another value makes the line invalid |
| `kind` | all | yes | `span`, `log` or `metric` |
| `name` | span, metric | yes | non-empty text |
| `start`, `end` | span | yes | times; `end` not before `start` |
| `time` | log, metric | yes | time |
| `item` | span, log | no | non-empty text: the item of the round, such as `A`; absent means the round |
| `span_id`, `parent_span_id` | span | no | 16 lowercase hex, not all zero; an invalid value is ignored (derived for `span_id`, dropped for the parent) |
| `span_id` | log | no | the span the log belongs to, same rule |
| `status` | span | no | `ok` or `error`; anything else is unset |
| `status_message` | span | no | text, with `status: error` |
| `severity` | log | no | `TRACE`, `DEBUG`, `INFO`, `WARN`, `WARNING`, `ERROR`, `FATAL`; absent means `INFO` |
| `body` | log | yes | text |
| `value` | metric | yes | number |
| `unit` | metric | no | text, UCUM as OpenTelemetry uses it, such as `{item}` or `s` |
| `attrs` | all | no | object of attribute name to value |
| `content` | span, log | no | object of attribute name to value, exported only in `full` capture |

A line that is not a JSON object, or breaks a rule of the table, is invalid (`R5.AC7`). Attribute values: a text, an integer, a decimal, a boolean; `null` drops the attribute; a list or an object is exported as its JSON text. Later features may add fields; the reader ignores fields it does not know.

### Identifiers (`R3`)

- `round_id = sha256("walden-agentic-factory/round\0" + REAL + "\0" + ROUND).hexdigest()[:16]`, where `ROUND` is that of `factory.env` (or `""`). Sixteen lowercase hex characters: no `/`, and no letter after `f`, so no folder name of the path can appear in it except a name made only of hex digits (`R3.AC3`).
- `trace_id(round_id, item)` is `sha256("trace\0" + round_id).hexdigest()[:32]` for the round and `sha256("trace\0" + round_id + "\0" + item).hexdigest()[:32]` for an item.
- A derived span identifier is `sha256("span\0" + source_key + "\0" + str(generation) + "\0" + str(line_offset)).hexdigest()[:16]`, where `line_offset` is the byte offset where the line starts and `generation` is the source's generation in `cursors.json` (`R3.AC7`).
- A computed identifier that is all zeros has its last character replaced with `1` (`R3.AC6`).
- The resource gets `factory.round.id = round_id` (`R2.AC11`), and `factory.round.name = ROUND` when `ROUND` is not empty.

### Cleaning a text (`R4`)

`clean(text, ctx)` returns `(text, cut)`. It runs on every text that leaves the machine: string attribute values (record `attrs`, `content`, resource attributes), a log body, a span name, a status message, a JSON text made of a list or an object. Steps, in this order:

1. **Paths** (`R4.AC8`): replace `ROOT` and `REAL` with `<factory>`, longest first; then the value of `HOME` and its real path with `~`. A path is replaced only when the character after it is `/`, the end of the text, or not a letter, digit, `.`, `_` or `-`. An empty `HOME` or `/` is not replaced.
2. **Secrets** (`R4.AC3`, `R4.AC7`), each match replaced by `[REDACTED]`:
   - a block from `-----BEGIN <words>PRIVATE KEY-----` to its `-----END ...-----` line, or to the end of the text;
   - `Bearer` (any case) followed by spaces and a token: the token;
   - `gh[pousr]_` followed by 20 or more letters or digits, and `github_pat_` followed by 20 or more letters, digits or `_`;
   - `sk-` followed by 16 or more letters, digits, `_` or `-`;
   - after a key whose name contains `token`, `password`, `passwd`, `secret`, `authorization` or `api_key`/`apikey`/`api-key` (any case), followed by `=`, `:` or `": "`: the value, up to a space, quote, `,`, `;` or `&`, with a leading `Basic `, `Bearer `, `Token ` or `Digest ` included in the value;
   - every header value of `OTEL_EXPORTER_OTLP_HEADERS` and the password of the endpoint, wherever it appears;
   - an attribute whose own name matches the key rule above has its whole value replaced.
3. **Size** (`R4.AC4`): when the UTF-8 encoding is longer than 65536 bytes, keep the first 65536 bytes and decode with `errors="ignore"`, which drops a cut character; `cut` is `True`.

A span or log with any `cut` gets the attribute `truncated` = `true` (`boolValue`) (`R4.AC5`). Redaction runs before the cut, so a secret across the limit is replaced whole (`R4.AC6`). Metric and resource texts are cleaned but carry no `truncated` flag.

### OTLP JSON mapping (`R2`, `R5`)

The OTLP/JSON encoding: lowerCamelCase field names, trace and span identifiers as hex text, 64-bit integers (times, `intValue`, `asInt`) as JSON text.

- **Resource**, the same in every request: `service.name`, the resource attributes, `factory.round.id`, `factory.round.name`. `OTEL_SERVICE_NAME`, when not empty, replaces a `service.name` of the resource attributes (`R2.AC9`, `R2.AC10`).
- **Scope**: `{"name": "walden-agentic-factory"}`.
- **Span**: `traceId` (`R3.AC4`, `R3.AC5`), `spanId`, `parentSpanId` when given, `name`, `kind: 1` (internal), `startTimeUnixNano`, `endTimeUnixNano`, `attributes`, `status` (`ok` → `{"code": 1}`, `error` → `{"code": 2, "message": ...}`, otherwise `{}`).
- **Log**: `timeUnixNano`, `observedTimeUnixNano` (the same), `severityText` (`WARNING` written `WARN`), `severityNumber` (TRACE 1, DEBUG 5, INFO 9, WARN 13, ERROR 17, FATAL 21), `body: {"stringValue": ...}`, `attributes`, `traceId`, `spanId` when given.
- **Metric**: one metric per record, `{"name", "unit", "gauge": {"dataPoints": [{"timeUnixNano", "asInt" | "asDouble", "attributes"}]}}`; an integer value is `asInt`, any other number `asDouble`.
- **Attribute values** (`R5.AC5`): `bool` → `boolValue` (checked before `int`), `int` → `intValue` as text, `Decimal` → `doubleValue` as a JSON number, text → `stringValue`.
- In `full` capture, `content` entries are added after `attrs`, and replace an attribute of the same name (`R4.AC2`). In `metadata` capture, `content` is never read past validation (`R4.AC1`).

### An export cycle (`R5`, `R6`)

```
cycle(ROOT, settings):
  makedirs(STATE)                                    # failure → "cannot write state/telemetry" (R7.AC11)
  with flock(STATE/export.lock, LOCK_EX):            # blocks while another cycle runs (R6.AC5)
    cursors = load_cursors()                         # unparsable → rename to .bad, start empty (R6.AC4)
    for each source (this feature: events.jsonl):
      missing → nothing to do (R5.AC8)
      size < offset → offset = 0, generation += 1     (R5.AC9)
      loop:
        batch = complete lines from offset, at most 500 records or 4 MiB   (R5.AC6, R5.AC10)
        empty batch → break
        group valid records by signal; skip invalid lines (R5.AC7)
        for signal in traces, logs, metrics with records: post(signal, payload)
        any failure → write last.json (failed), stop the cycle, cursor unchanged (R6.AC2)
        cursor = offset after the batch's last line; save_cursors() (R6.AC1)
    write last.json (ok)
```

`save_cursors` writes `cursors.json.tmp.<pid>` in `STATE`, flushes, `os.fsync`s, then `os.replace`s it onto `cursors.json` (`NFR5`). A batch that ends with a line without `\n` stops before that line (`R5.AC6`).

### Transport (`R2`)

`post(signal, payload)` serialises with `json.dumps(..., separators=(",", ":"))`, gzips when compression is on (`Content-Encoding: gzip`, `R2.AC5`, `R2.AC6`), and sends `POST` with `Content-Type: application/json`, the configured headers (`R2.AC7`), and `urllib.request.urlopen(..., timeout=timeout_ms / 1000)` (`R2.AC8`). The opener has a redirect handler that follows nothing: a 3xx is a failure. Success is a status from 200 to 299. Failure is any other status, a `URLError`, a `socket.timeout` or an `OSError`; it returns a one-line detail such as `traces: HTTP 503`, `traces: timed out after 500 ms` or `logs: connection refused`. No header and no body text goes in the detail.

### Command line (`R7`)

```
bin/telemetry.py --once
bin/telemetry.py --daemon [--interval SECONDS]
bin/telemetry.py --stop
bin/telemetry.py --status
bin/telemetry.py -h | --help
```

Arguments are read by hand, as the other scripts do. Exactly one mode; `--interval` only with `--daemon`, a positive decimal number of seconds, default 5. Anything else prints the usage on standard error and exits 2 (`R7.AC12`). Any exception that escapes a mode is caught in `main`, printed as one line `telemetry: <message>` on standard error, and exits 1: no traceback (`R7.AC3`, `R7.AC11`).

- `--once`: disabled → exit 0 (`R1.AC1`). Enabled → one cycle, which sends batches until the source is drained or a request fails. Exit 0 when nothing failed (`R7.AC1`); otherwise the detail on standard error and exit 1 (`R7.AC2`, `R7.AC3`).
- `--daemon`: disabled → exit 0, nothing started (`R1.AC3`). Enabled → `makedirs(STATE)`; if `daemon.lock` is held (non-blocking `flock` fails), print `telemetry: a daemon runs (pid N)` and exit 0 (`R7.AC5`). Otherwise start `[sys.executable, "-B", <this script>, "--daemon-loop", "--interval", S]` with `subprocess.Popen(start_new_session=True, stdin=DEVNULL, stdout/stderr=daemon.log)`, and wait up to 10 seconds until `daemon.pid` holds the child's pid or the child has ended. When the child ended because another daemon took the lock first, print `telemetry: a daemon runs (pid N)` with the pid of `daemon.pid`; otherwise print `telemetry: daemon started (pid N)`. Exit 0 (`R7.AC4`, `R7.AC5`). `--daemon-loop` is internal and not in the usage.
- `--daemon-loop`: take `daemon.lock` non-blocking; if held, exit 0 (two launchers raced: `R7.AC5`). Write `daemon.pid`. Install a `SIGTERM` handler that raises `SystemExit`. Loop: one cycle (its failure is logged when the result changed, `R7.AC7`), then `time.sleep(interval)`. On exit remove `daemon.pid` and release the lock. A stale `daemon.pid` whose process ended holds no lock, so the next `--daemon` starts a new daemon (`R7.AC6`).
- `--stop`: works enabled or disabled, and opens `daemon.pid` and `daemon.lock` only if they exist, never creating them. If either does not exist, or `daemon.lock` is not held, print `telemetry: no daemon runs`, remove a stale `daemon.pid`, exit 0 (`R7.AC9`); nothing is created. Otherwise send `SIGTERM` to the pid and wait until `daemon.lock` can be taken, at most the timeout plus 5 seconds, then `SIGKILL` and wait again; remove `daemon.pid`; print `telemetry: daemon stopped (pid N)`; exit 0 (`R7.AC8`).
- `--status`: disabled → `telemetry: disabled (<reason>)` where the reason names `OTEL_EXPORTER_OTLP_ENDPOINT` or `OTEL_SDK_DISABLED`, exit 0, nothing read under `STATE` (`R1.AC4`). Enabled → reads only, and opens `daemon.lock` without creating it; creates nothing:

```
telemetry: enabled
endpoint: http://127.0.0.1:4318
capture: metadata
daemon: running (pid 4242) | not running
pending: events.jsonl 0 bytes
last export: 2026-12-04 11:30:12 ok | 2026-12-04 11:29:55 failed (traces: HTTP 503) | never
```

Pending bytes are the size of the spool minus its cursor offset, or its whole size when it has no cursor or is shorter than the cursor.

### Test harness

- `tests/mock-collector.py <folder> [<port>]`: a `http.server.ThreadingHTTPServer` on `127.0.0.1`, port 0 unless given. It writes its port to `<folder>/port` once listening. For each request it reads `<folder>/answer` (`<status> [<delay ms>]`, default `200 0`), sleeps the delay, appends one JSON line to `<folder>/requests.jsonl` with the method, path, headers, the raw body length, the body decoded (gunzipped when `Content-Encoding: gzip`) and parsed, then answers. It records the request before answering, so a request answered 503 is in the log too. It runs with `python3 -B`, writes nothing in `tests/`, and is started in the background and stopped with `BG_PIDS` of `tests/lib.sh`.
- `tests/telemetry.test.sh`: makes a scratch factory with `new_factory`, unsets every `OTEL_*`, `FACTORY_OTEL_CAPTURE` and proxy variable (`http_proxy`, `https_proxy`, `HTTP_PROXY`, `HTTPS_PROXY`, `ALL_PROXY`, `all_proxy`) and sets `no_proxy=127.0.0.1`, starts collectors, writes spool lines, runs `$F/bin/telemetry.py`, and reads `requests.jsonl` with `json_of` or a short inline Python. It waits for files and counts with polling and a limit (`wait_for` of `tests/lib.sh`), never a fixed sleep. Each check that proves a criterion carries the criterion in its name, so the line `ok    ... (otel-core-and-exporter R2.AC1)` reports it.

## Options Considered

1. **Chosen: a spool and one exporter.** Scripts append one line to a file; `bin/telemetry.py` sends it later. A writer never opens a socket, so a slow or absent collector cannot slow a factory command (constitution, hard invariant 3).
2. **Each script posts to the collector itself.** Rejected: every hooked command would wait on the network, carry the HTTP and redaction code, and lose its events when the collector is down.
3. **Cursor as a byte offset, against deleting exported lines.** Deleting or rotating needs a lock shared with every writer, and a writer in bash appending with `O_APPEND` has none. An offset needs nothing from writers. The spool grows, which is out of scope.
4. **Daemon liveness by `flock` on `daemon.lock`, against a pid file alone.** A pid can be reused by another process after a crash; a lock dies with its holder. The pid file stays for `--status` and `--stop`.
5. **OTLP/JSON, against protobuf.** Protobuf needs a package or a hand-written encoder; JSON is in the standard library and every OTLP/HTTP receiver accepts it.
6. **Derived span identifiers, against random ones.** A random identifier changes when a failed batch is sent again, so the backend shows the span twice with two identities; a derived one lets the backend, or a reader, see the duplicate.

## Simplicity And Elegance Review

- One file, plain functions and dicts, no classes beyond what `http.server` needs in the test helper. The settings, the cleaning, the mapping and the transport are separate functions, so later features add a source or a record field without touching the transport.
- No new environment variable: the interval is a command-line option.
- The installer, `tests/lint.sh` and `tests/init.test.sh` need no change: they already take every file of `scripts/`.
- The format of a record is flat and small, so a bash writer can produce it with `printf`.
- Not added: retries inside a cycle, backoff, a queue in memory, spool rotation, metric kinds other than a gauge. The cursor and the daemon's interval give the retry.

## Failure Modes And Tradeoffs

- **A batch the collector refuses for good** (400, 413): the cursor stays and every cycle fails on it; `--status` and `daemon.log` show the status. Accepted and out of scope by the requirements. Batches are capped at 500 records and 4 MiB of spool text so a 413 stays unlikely.
- **One signal accepted, another refused**: the cursor stays, and the next cycle sends the accepted signal again, with the same identifiers (`NFR3`).
- **A spool replaced by a longer file**: the reader sees only its size and skips the first `offset` bytes of the new file. Writers only append; nobody replaces the spool.
- **A trickling collector**: the timeout of `urllib` bounds each socket operation, not the whole request, so a server that sends one byte per interval can hold a request longer than the timeout. Accepted: the collector is the operator's.
- **Killed daemon**: `kill -9` leaves `daemon.pid`; its lock is gone, so `--status` says not running and `--daemon` starts a new one.
- **Disk full or `state/` read-only**: writing the cursor fails, the cursor on disk is the old one, the records are sent again later; `--once` exits 1 with the error.
- **Proxy variables**: `urllib` follows `http_proxy` and its kin, which an operator's collector may need. The tests unset them and set `no_proxy=127.0.0.1`.
- **Settings read once**: a daemon keeps the settings it started with; a change of `factory.env` needs `--stop` and `--daemon`.
- **Over-redaction**: the key rule replaces values after words such as `token`, which can hide a harmless value. Accepted: leaking a secret costs more.
- **Paths under `HOME` named like it**: `/home/bob` is not replaced inside `/home/bobby` (boundary rule); a value that is a relative path stays as it is.
- **A test of a time bound** (`R2.AC8`): it uses a 500 ms timeout against a 5-second delay, a margin of ten, and decides on one run. Under heavy load a run can still take longer; the factory serialises full suites with its lock.

## Verification Plan

Every criterion is proven by `tests/telemetry.test.sh` against `tests/mock-collector.py`, through the command a user runs (`$F/bin/telemetry.py` of a scratch factory), and read where a user would see it: the requests the collector received, the output and status of the command, and the files of `state/telemetry/` whose format this design states. Nothing imports `scripts/telemetry.py` in a proof, so nothing writes a `__pycache__`. The expected values come from the test: marker texts it wrote, numbers stated by the requirements, and, for identifiers, a second computation in the test of the formulas of Architecture, "Identifiers".

The file runs under the default `PATH` and under `PATH=/usr/bin:/bin:/usr/sbin:/sbin` (`NFR1`), and `tests/lint.sh` runs on the new files. The proof of a task is `bash tests/telemetry.test.sh` with its criterion markers as expected output; the end-to-end proof of the feature is `tests/run.sh` (the repository's own command).

Cost: about 80 runs of the script at roughly 0.1 s each, and the daemon checks wait on polling with intervals of 0.2 s and limits of 10 s; the file is expected to take under a minute.

### Testability Matrix

Mode: review of the drafted design. Language: Python 3.9 standard library and bash 3.2. Footprint: `scripts/telemetry.py` (new), `tests/telemetry.test.sh` (new), `tests/mock-collector.py` (new), `tests/lib.sh#new_factory`, `tests/lib.sh#wait_for`, `scripts/factory-init.sh` (copy loop, unchanged), `scripts/status.py#setting` (read for the settings rule).

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | endpoint unset; spool lines; mock listening; `--once` | exit status; `requests.jsonl` | 0; no request | example | inner loop | none |
| `R1.AC2` | endpoint unset; `--once`, `--daemon`, `--status` | listing of `state/telemetry/` before/after | identical; absent stays absent | example | inner loop | none |
| `R1.AC3` | endpoint unset; `--daemon` | exit status; `ps -A -o command` | 0; no line with the factory's `bin/telemetry.py` | example | inner loop | none |
| `R1.AC4` | endpoint unset; `--status` | output | a line with `disabled` | example | inner loop | none |
| `R1.AC5` | endpoint at mock; `OTEL_SDK_DISABLED=TRUE`; `--once` | `requests.jsonl` | no request | example | inner loop | none |
| `R1.AC6` | two mocks; one in `factory.env`, other in env | each mock's log | only the env's has requests | example | inner loop | none |
| `R1.AC7` | endpoint only in `factory.env` | mock log | request received | example | inner loop | none |
| `R2.AC1` | span records; `--once` | path, method, `Content-Type`, body | `POST /v1/traces`, `application/json`, `resourceSpans` with the names written | example | inner loop | none |
| `R2.AC2` | log records | path, body | `/v1/logs`, `resourceLogs` | example | inner loop | none |
| `R2.AC3` | metric records | path, body | `/v1/metrics`, `resourceMetrics` | example | inner loop | none |
| `R2.AC4` | endpoints `…/` and `…/otlp` | request path | `/v1/traces`, `/otlp/v1/traces` | example | inner loop | none |
| `R2.AC5` | compression unset, then `gzip` | header; raw body | `Content-Encoding: gzip`; gunzips to JSON | example | inner loop | none |
| `R2.AC6` | `OTEL_EXPORTER_OTLP_COMPRESSION=none` | header; raw body | no header; raw JSON | example | inner loop | none |
| `R2.AC7` | `OTEL_EXPORTER_OTLP_HEADERS=x-one=a%20b,x-two=c` | request headers | `a b`, `c` | example | inner loop | none |
| `R2.AC8` | answer `200 5000`; timeout 500 | exit status; elapsed seconds | 1; under 4 s | example | inner loop | none: platform control (mock delay) |
| `R2.AC9` | with and without `OTEL_SERVICE_NAME` | resource attributes | given name; `walden-agentic-factory` | example | inner loop | none |
| `R2.AC10` | `OTEL_RESOURCE_ATTRIBUTES=deployment.environment=test,team=a%2Cb` | resource attributes | `test`; `a,b` | example | inner loop | none |
| `R2.AC11` | any export | resource `factory.round.id` | test's own sha256 of real path and `ROUND` | example | inner loop | none |
| `R3.AC1` | `--once` via `$F` and via a symlink to it | `factory.round.id` | equal | example | inner loop | none |
| `R3.AC2` | two factories, same `ROUND` | `factory.round.id` | different | example | inner loop | none |
| `R3.AC3` | factory in a distinctively named folder | `factory.round.id` | `^[0-9a-f]{16}$`; distinctive name absent | example | inner loop | none |
| `R3.AC4` | records of `A` in two runs, one of `B` | `traceId` | equal for `A`, different for `B` | example | inner loop | none |
| `R3.AC5` | records without item in two runs | `traceId` | equal; not an item's | example | inner loop | none |
| `R3.AC6` | every export of the file | every `traceId`, `spanId` | regexes, not all zero | property | inner loop | none |
| `R3.AC7` | answer 503, `--once`; answer 200, `--once` | `spanId`s of both requests | equal lists | example | inner loop | none: the mock records 503 requests too |
| `R3.AC8` | record with `span_id`, `parent_span_id` | span ids | the written values | example | inner loop | none |
| `R4.AC1` | content with marker; capture `metadata`, unset, `verbose` | all bodies | marker absent | example | inner loop | none |
| `R4.AC2` | capture `full` | span attributes | marker present | example | inner loop | none |
| `R4.AC3` | one sample of each secret kind in attrs and content; `full` | bodies | each sample absent, `[REDACTED]` present | example | inner loop | none |
| `R4.AC4` | 70000-byte ASCII value; multi-byte value across 65536 | attribute bytes | ≤ 65536; valid UTF-8 | example | inner loop | none |
| `R4.AC5` | same span; a span without long text | `truncated` attribute | `true`; absent | example | inner loop | none |
| `R4.AC6` | `ghp_` token starting at byte 65530 | body | token absent; `[REDACTED]` present | example | inner loop | none |
| `R4.AC7` | header value marker, no record holds it; then a second run with a record that holds it | bodies; stdout/stderr of `--once`, `--status`; files of `state/telemetry/` the script writes (all but the spool) | marker only in request headers | example | inner loop | none |
| `R4.AC8` | attrs `$F/wt/repo/x`, `$HOME/.config/x`, with `HOME` set to a scratch folder | attribute values; bodies | `<factory>/wt/repo/x`, `~/.config/x`; paths absent | example | inner loop | none: platform control (`HOME` override) |
| `R5.AC1` | 3 records, `--once`, 3 more, `--once` | span names per request | second request has only the new 3 | example | inner loop | none |
| `R5.AC2` | span with name, times, typed attrs, `error` | span fields | written values; `status.code` 2 | example | inner loop | none |
| `R5.AC3` | log of `A`, `WARN` | log fields | written values; 13; `traceId` of `A` from R3.AC4 | example | inner loop | none |
| `R5.AC4` | metric `factory.items` 3 `{item}` | gauge point | written values | example | inner loop | none |
| `R5.AC5` | attrs text, `42`, `1.5`, `true` | attribute value keys | `stringValue`, `intValue: "42"`, `doubleValue`, `boolValue` | example | inner loop | none |
| `R5.AC6` | last line without `\n`; then `\n` appended | names received per run | partial not sent, then sent once | example | inner loop | none |
| `R5.AC7` | valid, not JSON, unknown kind, valid | names received; second run | two valid; nothing | example | inner loop | none |
| `R5.AC8` | enabled, no spool | exit; requests | 0; none | example | inner loop | none |
| `R5.AC9` | export, then replace spool with a shorter file | names received | the new records | example | inner loop | none |
| `R5.AC10` | 2000 span records | span count; request count on `/v1/traces` | 2000; more than 1 | example | inner loop | none |
| `R6.AC1` | successful `--once` | `cursors.json` offset | spool size from `wc -c` | example | inner loop | none |
| `R6.AC2` | answer 503; closed port; then 200 | offset; names resent | unchanged; same names | example | inner loop | none |
| `R6.AC3` | second `--once` | requests | none new | example | inner loop | none |
| `R6.AC4` | `cursors.json` = `not json` | exit; requests; files | 0; all records; `.bad` holds `not json`; new file parses | example | inner loop | none |
| `R6.AC5` | daemon interval 0.2; answer `200 1000`; `--once` at once | spanIds over all requests | each exactly once | example | checkpoint | none: platform control (mock delay forces overlap) |
| `R7.AC1` | answer 200 | exit | 0 | example | inner loop | none |
| `R7.AC2` | answer 503; closed port | exit | 1 | example | inner loop | none |
| `R7.AC3` | answer 503 | stderr | one line with `traces` and `503`; no `Traceback` | example | inner loop | none |
| `R7.AC4` | `--daemon --interval 0.2`; append after return | mock log | record arrives | example | checkpoint | none |
| `R7.AC5` | `--daemon` twice | process count; second output | 1; first pid | example | checkpoint | none |
| `R7.AC6` | `daemon.pid` with an ended pid | `--status` | running, a new pid | example | checkpoint | none |
| `R7.AC7` | daemon on a closed port; then mock on that port | mock log | records arrive | example | checkpoint | none: mock takes a fixed port |
| `R7.AC8` | `--stop` with a daemon | `kill -0 pid`; `--status` | not alive; not running | example | checkpoint | none |
| `R7.AC9` | `--stop`, no daemon | exit; output | 0; `no daemon` | example | inner loop | none |
| `R7.AC10` | one failed and one ok `--once`; endpoint with `user:pw@` and `?k=v` | `--status` output | scheme, host, port; `metadata`; not running; `0 bytes`; `ok` with a time; no `pw`, no `k=v` | example | inner loop | none |
| `R7.AC11` | `state/telemetry` is a regular file | exit; stderr | 1; names `state/telemetry`; no `Traceback` | example | inner loop | none |
| `R7.AC12` | no argument; `--once --daemon`; `--bogus` | exit; stderr; requests | 2; usage; none | example | inner loop | none |

Gap lines:

- `R2.AC8`: no gap. The timing oracle has a margin of ten (0.5 s timeout against a 5 s answer); it is one run, and the factory runs full suites under its lock. Accepted.
- `R3.AC3`: the requirement's acceptance check says "no name of a folder of that path". Folders above a scratch factory have short common names, such as `T` or `tmp`; the round identifier is lowercase hex, so it can contain a folder name only if that name is made of hex digits. The proof checks the hex shape and the absence of the scratch factory's distinctive folder name. Accepted change: the identifier is a hash with no text of `ROUND` (Architecture, "Identifiers").
- `R3.AC7`: observability needed the requests answered 503. Accepted change: the mock collector records every request before it answers (Architecture, "Test harness").
- `R4.AC7`: the spool is the writer's file, not the script's: a record that holds the marker puts it there before the script runs. The proof reads every file of `state/telemetry/` but `events.jsonl` for the marker, and checks the bodies of a run whose record holds it. Accepted: the files check excludes the spool; `clean` replaces header values in records (Architecture, "Cleaning a text").
- `R6.AC5`, `R7.AC4` to `R7.AC8`: the daemon's interval controls how long the proofs wait. Accepted change: `--interval` takes a decimal number of seconds, so the proofs use 0.2 (Architecture, "Command line").
- `R7.AC7`: the mock collector must listen on a port chosen before it starts. Accepted change: `tests/mock-collector.py` takes an optional port (Architecture, "Test harness").
- `R1.AC1` to `R7.AC12`: proxy variables of the person who runs the tests could send loopback requests elsewhere. Accepted change: the test unsets them and sets `no_proxy=127.0.0.1` (Architecture, "Test harness").

No proposed change was rejected. No criterion is unverifiable.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | Settings (`settings`, `enabled`) and the early exits of each mode in Command line; checks R1.AC1–AC7 in `tests/telemetry.test.sh` |
| `R2` | Settings (endpoint, compression, timeout, headers, resource), Transport, OTLP JSON mapping (resource); checks R2.AC1–AC11 |
| `R3` | Identifiers (round, trace, derived span id, generation); checks R3.AC1–AC8 |
| `R4` | Cleaning a text (paths, secrets, size, `truncated`), capture in OTLP JSON mapping; checks R4.AC1–AC8 |
| `R5` | The spool record, version 1; An export cycle (reading, batching, invalid and partial lines); OTLP JSON mapping; checks R5.AC1–AC10 |
| `R6` | An export cycle (cursor after all 2xx, `.bad`, `export.lock`); checks R6.AC1–AC5 |
| `R7` | Command line (`--once`, `--daemon`, `--daemon-loop`, `--stop`, `--status`, usage, error handling); checks R7.AC1–AC12 |
| `NFR1` | Standard library only, lazy imports, run as `python3 -B`; the test file under both `PATH`s; `tests/lint.sh` |
| `NFR2` | `enabled` checked before any state or network module is touched; R1 checks |
| `NFR3` | Cursor only after all 2xx, derived span ids, `export.lock`; R3.AC7, R6, R7.AC7 checks |
| `NFR4` | `clean` (paths, secrets, header values), shown endpoint; R3.AC3, R4, R7.AC10 checks |
| `NFR5` | `save_cursors` with a temporary file, `fsync` and `os.replace`; R6.AC1, R6.AC4 checks |
| `NFR6` | `urlopen` timeout per request; `--stop` bounded wait; R2.AC8, R7.AC8 checks |
| `C1` | One file in `scripts/`, copied by the existing loop of `scripts/factory-init.sh` |
| `C2` | The eight settings only; `--interval` is an option |
| `C3` | `tests/telemetry.test.sh` and `tests/mock-collector.py` on `127.0.0.1` |
| `C4` | The spool record, version 1, and the `cursors.json` format; shared files listed below |
| `C5` | `tests/lint.sh`, `tests/run.sh` under both `PATH`s |
| `C6` | No vendor, host, path or private name in the new files; paths in exports replaced by `clean` |

### Shared files

- `scripts/telemetry.py` and `tests/telemetry.test.sh`: agent session tracing (C) and factory metrics and lifecycle (D) extend them. This feature (A) is merged first; C and D merge A before they design on it.
- `tests/mock-collector.py`: reused by C, D and the integration tests (E), without change if they can; A is merged first.
- `state/telemetry/events.jsonl`: script event hooks (B) write it in the format above; A is merged first.
