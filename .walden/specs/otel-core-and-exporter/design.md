---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-06T09:36:13Z
last_modified: 2026-12-06T09:36:13Z
approved_fingerprint: sha256:4ee19b0c0406d70768f43fb6647168ae24cde4e0ca9f1444ec54aeb99aaaeef4
source_requirements_approved_at: 2026-12-06T07:52:27Z
source_requirements_fingerprint: sha256:065f02218d667d360d1f8684c8f9c018a112ea6e4aaa667b155a15c7f9d423ba
---

# Feature Design

## Architecture

One new executable script, `scripts/telemetry.py`, Python 3.9 standard library only. `scripts/factory-init.sh` already copies every file of `scripts/` but `factory-*` into a factory's `bin/`, so it becomes `bin/telemetry.py` with no change to the installer. One new test file, `tests/telemetry.test.sh`, and one new test helper, `tests/mock-collector.py`, which later features reuse.

The revision of round `wf-otel-r2` changes this script and adds no file: two steps of paths and one of user names in `Cleaner` ("Cleaning a text"), caps by attribute name and the report of a cut (step 4 of the same), the attributes of the resource and the constant `VERSION` ("OTLP JSON mapping"), the telemetry section of `references/running.md` and one clause of `CONTRIBUTING.md` ("Documentation"). The functions it touches are `Cleaner.__init__`, `Cleaner.basic`, `Cleaner.clean`, `any_value`, `attribute_list`, `_record_attributes`, `_truncated`, `to_span`, `to_log` and `Config._build_resource`.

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
| `daemon.pid` | daemon | its pid, one line; written to a temporary file and moved with `os.replace` |
| `daemon.log` | daemon | one line each time the result of a cycle changes (ok → failed, failed → ok) |
| `last.json` | export cycle | `{"time": <unix seconds>, "ok": <bool>, "detail": "<signal: HTTP 503 | error text | ok>"}`; written to a temporary file and moved with `os.replace` |

Every file of `STATE` that the script writes whole (`cursors.json`, `daemon.pid`, `last.json`) is written by one helper, `write_whole(name, text)`: a temporary file `<name>.tmp.<pid>` in `STATE`, flush, `os.fsync`, `os.replace`. A reader never sees half a file.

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
- *endpoint*: split with `urllib.parse.urlsplit`. Its scheme must be `http` or `https`, in any case; any other scheme (`file`, `ftp`, none) makes every export cycle fail with the detail `endpoint: scheme must be http or https`, before any request, so `urllib` never opens a file or another protocol. A user and a password in it are percent-decoded with `urllib.parse.unquote`, taken out of the URL, and sent as `Authorization: Basic <base64(user:password)>`, unless the headers already have an `Authorization` header, compared without regard to case. The host part is what follows the last `@` of the `netloc` (`netloc.rpartition("@")[2]`), so an IPv6 address keeps its brackets. The URL of a signal keeps scheme, host part and query, and its path is `path.rstrip("/") + "/v1/" + signal` (`R2.AC4`).
- *shown endpoint* (`--status`): `scheme://<host part>path`, without user, password, query or fragment (`R7.AC10`).
- *secret values*: the decoded header values and the decoded endpoint password that are 8 characters or longer, longest first. Step 2 of "Cleaning a text" replaces them.

### The spool record, version 1 (the contract for later features)

One JSON object per line, UTF-8, ended by `\n`. Writers append whole lines with `O_APPEND`. Times are seconds since the Unix epoch, as a JSON number: an integer or a decimal, such as `1764843000` or `1764843000.123456`. The reader parses a line with `json.loads(line, parse_float=decimal.Decimal, parse_constant=<reject>)`, so `NaN`, `Infinity` and `-Infinity` make the line invalid, and converts times to nanoseconds exactly (`int(t * 10**9)`).

A *number* below is a JSON integer or decimal that is not a boolean (`true` is checked first, because Python's `bool` is an `int` and `True == 1`) and whose value as a `float` is finite. A *time* is a number not below 0. An optional field whose value is `null` is absent; an optional text field whose value is `""` is absent too (an `item` of `""` means the round). A required field that is absent or `null` makes the line invalid.

| Field | Kinds | Required | Meaning |
| --- | --- | --- | --- |
| `v` | all | no | format version, the integer `1`; absent means 1; another value, `true` included, makes the line invalid |
| `kind` | all | yes | `span`, `log` or `metric` |
| `name` | span, metric | yes | non-empty text |
| `start`, `end` | span | yes | times; `end` not before `start` |
| `time` | log, metric | yes | time |
| `item` | span, log | no | text: the item of the round, such as `A`; absent means the round |
| `span_id`, `parent_span_id` | span | no | 16 lowercase hex, not all zero; an invalid value is ignored (derived for `span_id`, dropped for the parent) |
| `span_id` | log | no | the span the log belongs to, same shape; an absent or invalid value is omitted from the log (`spanId` not sent), never derived |
| `status` | span | no | `ok` or `error`; anything else is unset |
| `status_message` | span | no | text, with `status: error` |
| `severity` | log | no | `TRACE`, `DEBUG`, `INFO`, `WARN`, `WARNING`, `ERROR`, `FATAL`; absent or another value means `INFO` |
| `body` | log | yes | text, possibly empty |
| `value` | metric | yes | number; a negative value is valid, as for any OpenTelemetry gauge |
| `unit` | metric | no | text, UCUM as OpenTelemetry uses it, such as `{item}` or `s` |
| `attrs` | all | no | object of attribute name to value; another type makes the line invalid |
| `content` | span, log | no | object of attribute name to value, exported only in `full` capture; another type makes the line invalid |

A line that is not a JSON object, or breaks a rule of the table, is invalid (`R5.AC7`). Attribute values: a text, an integer, a decimal, a boolean; `null` drops the attribute; a list or an object is exported as its JSON text. An integer outside the signed 64-bit range, or a decimal whose `float` is not finite, is exported as the `stringValue` of its JSON text. Later features may add fields; the reader ignores fields it does not know.

### Identifiers (`R3`)

- `round_id = sha256("walden-agentic-factory/round\0" + REAL + "\0" + ROUND).hexdigest()[:16]`, where `ROUND` is that of `factory.env` (or `""`). Sixteen lowercase hex characters: no `/`, and no letter after `f`, so no folder name of the path can appear in it except a name made only of hex digits (`R3.AC3`).
- `trace_id(round_id, item)` is `sha256("trace\0" + round_id).hexdigest()[:32]` for the round and `sha256("trace\0" + round_id + "\0" + item).hexdigest()[:32]` for an item.
- A derived span identifier is `sha256("span\0" + source_key + "\0" + str(generation) + "\0" + str(line_offset)).hexdigest()[:16]`, where `line_offset` is the byte offset where the line starts and `generation` is the source's generation in `cursors.json` (`R3.AC7`).
- A computed identifier that is all zeros has its last character replaced with `1` (`R3.AC6`).
- The resource gets `factory.round.id = round_id` (`R2.AC11`), and `factory.round.name = ROUND` when `ROUND` is not empty.

### Cleaning a text (`R4`)

`clean(text, ctx, limit)` returns `(text, cut, size)`, where `size` is the UTF-8 length of the text after steps 1 to 3, before step 4. It runs on every text that comes from a record or from a setting and leaves the machine: string attribute values (record `attrs`, `content`, the values of `OTEL_RESOURCE_ATTRIBUTES`), `OTEL_SERVICE_NAME`, the `ROUND` name, a log body, a span name, a status message, a JSON text made of a list or an object. It does not run on what the script computes itself: the constant `walden-agentic-factory`, `VERSION`, `factory.round.id`, `factory.base_commit`, `os.type`, `host.arch`, trace and span identifiers, times and numbers. Steps, in this order (paths, secrets, user names, size):

1. **Paths** (`R4.AC8`, `R4.AC11` to `R4.AC13`), in this order, each one a regular expression built once in `Cleaner.__init__`:
   1. `ROOT` and `REAL` become `<factory>`, longest first.
   2. The dash-encoded forms of `ROOT` and `REAL` become `<factory>` (`R4.AC12`). For a path `P`, the pi form is `P[1:]` with each `/` written `-`, matched only right after `--`; the Claude Code form is `P` with each character that is not an ASCII letter, a digit or `-` written `-`, matched only where the character before it is not a letter, a digit or `-`. Both are matched only when no letter or digit follows, so `--home-u-f--` becomes `--<factory>--`, `--home-u-f-wt-repo-x--` becomes `--<factory>-wt-repo-x--`, and `projects/-home-u-f-wt-repo-x` becomes `projects/<factory>-wt-repo-x`. The pi forms run before the Claude Code forms, longest first.
   3. The value of `HOME` and its real path become `~`.
   4. A folder name after `/home/` or `/Users/` becomes `<user>` (`R4.AC11`): `/(home|Users)/([^/\s"'`<>:;,|()\[\]{}]+)` is replaced by `/\1/<user>`, under the left boundary below. A name that is already `<user>` holds `<` and is not matched again; `/srv/home/x` is not matched (it continues the path `/srv`), nor is `/home/` with no name; `-I/home/bob/include` is (`-I` is a flag, not a path).
   5. The folder name after `home-` or `Users-` at the start of a dash-encoded path becomes `<user>` (`R4.AC13`): `(?<![A-Za-z0-9._])(--?)(home|Users)-([A-Za-z0-9._]+)` is replaced by `\1\2-<user>`. The name ends at the next `-`, as both CLIs write the next `/` (and Claude Code a `.`) as `-`. `make-home-page` is not matched: a letter comes before `-home-`. A command-line flag of the same shape is rewritten too: `--home-dir /opt/x` becomes `--home-<user> /opt/x` (Failure Modes And Tradeoffs).

   Left boundary of steps 1.1, 1.3 and 1.4: a path is replaced only when it does not continue a longer path, that is when the text just before it is not a `/` followed by one or more letters, digits, `.`, `_` or `-`. The replacement function walks back from the match over those characters and refuses the match when it then finds a `/` after at least one of them. So `/srv/home/u/x` is left whole to step 3, which replaces the user name in it (`/srv/home/<user>/x`, not `/srv~/x`), while `-I/home/u/x`, `--prefix=/home/u/x`, `"/home/u/x"` and `file:///home/u/x` are replaced. A path of steps 1.1 and 1.3 is also replaced only when the character after it is `/`, the end of the text, or not a letter, digit, `.`, `_` or `-`. An empty `HOME` or `/` is not replaced.
2. **Secrets** (`R4.AC3`, `R4.AC7`), each match replaced by `[REDACTED]`:
   - a block from `-----BEGIN ` followed by zero or more words of capitals or digits, each followed by a space, then `PRIVATE KEY-----` (`-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY-----`, which matches PKCS#8 `BEGIN PRIVATE KEY` as well as `BEGIN RSA PRIVATE KEY` and `BEGIN OPENSSH PRIVATE KEY`), to its `-----END ...-----` line, or to the end of the text;
   - `Bearer` (any case) followed by spaces and a token: the token;
   - `gh[pousr]_` followed by 20 or more letters or digits, and `github_pat_` followed by 20 or more letters, digits or `_`;
   - `sk-` followed by 16 or more letters, digits, `_` or `-`;
   - the value after a *secret key*. A secret key is a run of letters, digits, `_`, `.` and `-`, not preceded by a letter or digit, that contains, in any case, `password`, `passwd`, `secret`, `authorization`, `api_key`, `apikey`, `api-key`, or `token` **not followed by a letter**: `token`, `GITHUB_TOKEN`, `access_token`, `x-auth-token` and `token_type` are secret keys; `gen_ai.usage.input_tokens`, `max_tokens` and `tokenizer` are not. The key may be followed by a closing quote (`"` or `'`), then optional spaces, `=` or `:`, and optional spaces. The value is then either a quoted text, from an opening `"` or `'` to the same closing quote or the end of the text, of which the text between the quotes is replaced and the quotes kept; or an unquoted run up to a space, `,`, `;`, `&`, a quote, `}`, `)` or `]`, with a leading `Basic `, `Bearer `, `Token ` or `Digest ` included in the value. So `password="s3 cr3t"` becomes `password="[REDACTED]"`, `{"password": "s3cr3t"}` becomes `{"password": "[REDACTED]"}`, and `Authorization: Bearer abc` becomes `Authorization: [REDACTED]`;
   - each of the *secret values* of Settings (header values and endpoint password of 8 characters or more), wherever it appears. A shorter value is not searched for: replacing a value such as `c` would rewrite every `c` of every text;
   - an attribute (of `attrs`, `content` or the resource) whose own name is a secret key has its whole value replaced when that value is a text, a list or an object. A number or a boolean is kept as it is, so a token count is never redacted.
3. **User name** (`R4.AC9`, `R4.AC10`, `R4.AC14`): the user names are the values of `USER` and `LOGNAME` and `pwd.getpwuid(os.getuid()).pw_name` (an `ImportError` or a `KeyError` gives none), each stripped, kept when it has 3 characters or more, longest first, duplicates in any case removed. Each whole word that is one of them, in any case (`re.IGNORECASE`), becomes `<user>`: a whole word has no letter, digit or `_` just before or after it, and the match is also refused when the word with the character just before it and the one just after it is, exactly and in that case, one of the placeholders written by steps 1 and 2: `<user>` and `<factory>`, so they are not rewritten when the user is called `user` or `factory`, and `[REDACTED]`, so it stays when the user is called `redacted`. Any other user name between `<` and `>` or `[` and `]` is replaced (`R4.AC9`): `[zqxuser] said` → `[<user>] said`, `<zqxuser>` → `<<user>>`, and `<User>` for a user called `user` → `<<user>>` (code review, finding 1.1). Step 3 runs after step 1 (`R4.AC14`), so a user name inside the factory path or the home is already gone; and after step 2, so a user name inside a secret goes with the secret: written first as `<user>`, it would put a `<` inside an `sk-` or `Bearer` token, outside the characters those patterns take, and break the match of a header value, which would then leave the rest of the secret in the text (`R4.AC3`, `R4.AC7`). A user name shorter than 3 characters is not searched for as a word (`R4.AC10`); steps 1.4 and 1.5 still replace it inside paths.
4. **Size** (`R4.AC4`, `R4.AC15`, `R4.AC16`): `limit` is `CAPS.get(name, MAX_TEXT)` for an attribute, where `CAPS = {"gen_ai.tool.call.arguments": 4096, "gen_ai.tool.call.result": 4096, "factory.thinking": 2048}` and `MAX_TEXT = 65536`; a body, a span name, a status message and a resource value use `MAX_TEXT`. When the UTF-8 encoding is longer than `limit`, keep its first `limit` bytes and decode with `errors="ignore"`, which drops a cut character; `cut` is `True`.

A span or log with any `cut` gets the attribute `truncated` = `true` (`boolValue`) (`R4.AC5`). When the cut texts include attributes, it also gets `factory.attr.truncated_fields`, an `arrayValue` whose `values` are the `stringValue` names of those attributes, sorted (`R4.AC17`), and, for each of them, `factory.attr.<name>.original_bytes`, an `intValue` holding the `size` that `clean` returned for it (`R4.AC18`). A cut body, span name or status message sets `truncated` only. These attributes are added last by `_truncated(attributes, cut, sizes)`, which first removes any attribute of the record with the same name, as it does today for `truncated`. `attribute_list` returns the sizes of the cut attributes with the list. Redaction runs before the cut, so a secret across the limit is replaced whole (`R4.AC6`), and `size` is the size of the redacted text. Metric and resource texts are cleaned but carry no flag.

The same steps 1 to 3 run on every line the script prints and on every detail it writes to `last.json` and `daemon.log`. The script never prints or writes a header, a request body or the endpoint's user information, so the secret values reach none of them in the first place (`R4.AC7`).

<!-- assumed: header values and an endpoint password shorter than 8 characters are not searched for in exported texts; the script never copies them into a body, an output or a file, and a record text that happens to contain such a short value is exported as it is (source: round 0 finding 0.1; R4.AC7's acceptance check uses a marker text). -->

### OTLP JSON mapping (`R2`, `R5`)

The OTLP/JSON encoding: lowerCamelCase field names, trace and span identifiers as hex text, 64-bit integers (times, `intValue`, `asInt`) as JSON text.

- **Resource**, the same in every request, built as one map in which a later step replaces an earlier key, so each key appears once:
  1. `service.name` = `walden-agentic-factory`;
  2. the attributes the script computes (`R2.AC12` to `R2.AC16`): `service.version` = `VERSION`; `telemetry.sdk.name` = `walden-agentic-factory`, `telemetry.sdk.language` = `python`, `telemetry.sdk.version` = `VERSION`; `deployment.environment.name` = `local`, only when no pair of `OTEL_RESOURCE_ATTRIBUTES` has the key `deployment.environment.name` or `deployment.environment`; `os.type` = `platform.system().lower()`; `host.arch` = `platform.machine()` mapped as the semantic conventions name it (`x86_64` and `amd64` → `amd64`; `aarch64` and `arm64` → `arm64`; `i386`, `i686` and `x86` → `x86`; `armv7l` → `arm32`; `ppc64` and `ppc64le` → `ppc64`; `s390x` → `s390x`; any other value lowercased; an empty value gives no attribute); `factory.base_commit`, when `ROOT/state/origin` can be read and its first line that starts with `product-commit:` has, after that prefix and the blanks after it, a first word (up to a blank or a `,`) that matches `[0-9a-fA-F]{7,40}` in full;
  3. each pair of `OTEL_RESOURCE_ATTRIBUTES`, in order (a later pair replaces an earlier one), its `service.name` included, so a pair replaces any attribute of step 2 (`R2.AC17`);
  4. `service.name` = `OTEL_SERVICE_NAME`, when it is not empty after stripping;
  5. `factory.round.id` = the round identifier, and `factory.round.name` = `ROUND` when `ROUND` is not empty.

  This is the merge of the OpenTelemetry SDK specification: `OTEL_SERVICE_NAME` wins over a `service.name` of `OTEL_RESOURCE_ATTRIBUTES` (`R2.AC10`), which wins over the default and over the attributes the script detects. Without either, `service.name` is `walden-agentic-factory` (`R2.AC9`). The round attributes come last, so a pair of `OTEL_RESOURCE_ATTRIBUTES` cannot replace them (`R2.AC11`).

  `VERSION` is a constant at the top of `scripts/telemetry_core.py` (of `scripts/telemetry.py` before revision `telemetry-modules` of round `wf-r3`), next to `NAME`, equal to the `version:` of the front matter of `SKILL.md` (`0.2.1` today). A factory has no `SKILL.md` and is not a repository, so the script carries its own version; the proof of `R2.AC12` compares the two, so a release that changes one and not the other fails `tests/telemetry.test.sh`, and `CONTRIBUTING.md` names the constant among the places of a version ("Documentation"). `state/origin` is read with `errors="replace"`; a missing or unreadable file, or a line without a matching word, gives no `factory.base_commit` and no error. Only the hexadecimal word is taken, never the rest of the line, which can name the product's path.

  <!-- assumed: with OTEL_SERVICE_NAME unset or empty and a service.name pair in OTEL_RESOURCE_ATTRIBUTES, that pair gives service.name, as the OpenTelemetry SDK specification does and as R2.AC10 reads ("except a service.name pair when OTEL_SERVICE_NAME is set"); R2.AC9's "without one" is read as "without one from either variable", and an empty OTEL_SERVICE_NAME counts as unset, as in R2.AC9 (source: round 0 finding 0.6). -->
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
        batch = complete lines from offset, at most 500 records or 4 MiB,  (R5.AC6, R5.AC10)
                and always the first complete line, even when it alone is larger than 4 MiB
        empty batch → break
        group valid records by signal; skip invalid lines (R5.AC7)
        for signal in traces, logs, metrics with records: post(signal, payload)
        any failure → write last.json (failed), stop the cycle, cursor unchanged (R6.AC2)
        cursor = offset after the batch's last line; save_cursors() (R6.AC1)
    write last.json (ok)
```

`save_cursors` writes `cursors.json` with `write_whole` (`NFR5`). A batch that ends with a line without `\n` stops before that line (`R5.AC6`). A first line larger than 4 MiB makes a batch of its own, so one large line cannot hold the cursor forever; its texts are cut to 64 KB each by `clean`, so the request stays small.

### Transport (`R2`)

`post(signal, payload)` serialises with `json.dumps(..., separators=(",", ":"))`, gzips when compression is on (`Content-Encoding: gzip`, `R2.AC5`, `R2.AC6`), and sends `POST` with `Content-Type: application/json`, the configured headers (`R2.AC7`), and `urllib.request.urlopen(..., timeout=timeout_ms / 1000)` (`R2.AC8`). The opener has a redirect handler that follows nothing: a 3xx is a failure. Success is a status from 200 to 299. Failure is any other status, a `URLError`, a `socket.timeout` or an `OSError`; it returns a one-line detail such as `traces: HTTP 503`, `traces: timed out after 500 ms` or `logs: connection refused`. A `socket.timeout`, or a `URLError` whose reason is one, gives the `timed out after <ms> ms` detail. No header and no body text goes in the detail.

### Command line (`R7`)

```
bin/telemetry.py --once
bin/telemetry.py --daemon [--interval SECONDS]
bin/telemetry.py --stop
bin/telemetry.py --status
bin/telemetry.py -h | --help
```

Arguments are read by hand, as the other scripts do. Exactly one mode; `--interval` only with `--daemon`, a decimal number of seconds that is finite and greater than 0 (`nan`, `inf` and `0` are refused), default 5. Anything else prints the usage on standard error and exits 2 (`R7.AC12`). An `OSError` on a file or folder of `STATE` (creating it, opening a lock, writing a file) is caught where it happens and becomes the line `telemetry: cannot write state/telemetry: <strerror>`, which names the folder relative to the factory and never the absolute path of the exception (`R7.AC11`, `NFR4`). Any other exception that escapes a mode is caught in `main`, printed as one line `telemetry: <message>` on standard error after steps 1 to 3 of `clean`, and exits 1: no traceback (`R7.AC3`, `R7.AC11`).

- `--once`: disabled → exit 0 (`R1.AC1`). Enabled → one cycle, which sends batches until the source is drained or a request fails. Exit 0 when nothing failed (`R7.AC1`); otherwise the detail on standard error and exit 1 (`R7.AC2`, `R7.AC3`).
- `--daemon`: disabled → exit 0, nothing started (`R1.AC3`). Enabled → `makedirs(STATE)`; if `daemon.lock` is held (non-blocking `flock` fails), print `telemetry: a daemon runs (pid N)` and exit 0 (`R7.AC5`). Otherwise release the lock and start `[sys.executable, "-B", <this script>, "--daemon-loop", "--interval", S]` with `subprocess.Popen(start_new_session=True, stdin=DEVNULL, stdout/stderr=daemon.log)`, and wait up to 10 seconds, polling, for one of three outcomes:
  - `daemon.pid` holds the child's pid: print `telemetry: daemon started (pid N)`, exit 0 (`R7.AC4`);
  - the child ended with status 0 and `daemon.lock` is held: another daemon took the lock first; print `telemetry: a daemon runs (pid N)` with the pid of `daemon.pid`, exit 0 (`R7.AC5`);
  - anything else (the child ended with another status, or ended with 0 while nobody holds the lock, or 10 seconds passed): send `SIGTERM` to a child still running, print `telemetry: daemon did not start (see state/telemetry/daemon.log)`, exit 1.

  `--daemon-loop` is internal and not in the usage.
- `--daemon-loop`: take `daemon.lock` non-blocking; if held, exit 0 (two launchers raced: `R7.AC5`). Write `daemon.pid` with `write_whole`. Install a `SIGTERM` handler that raises `SystemExit`. Loop: one cycle (its failure is logged when the result changed, `R7.AC7`), then `time.sleep(interval)`. On exit remove `daemon.pid`, then release the lock. A stale `daemon.pid` whose process ended holds no lock, so the next `--daemon` starts a new daemon (`R7.AC6`).
- `--stop`: works enabled or disabled, and opens `daemon.pid` and `daemon.lock` only if they exist, never creating them.
  - No `daemon.lock`: print `telemetry: no daemon runs`, exit 0; nothing is touched (`R7.AC9`).
  - `daemon.lock` can be taken non-blocking: no daemon runs. While holding it, remove a stale `daemon.pid` if there is one; release; print `telemetry: no daemon runs`; exit 0 (`R7.AC9`).
  - `daemon.lock` is held: read `daemon.pid`. When it is missing, empty or not a positive integer, print `telemetry: a daemon holds state/telemetry/daemon.lock but its pid is unknown`, exit 1. Otherwise send `SIGTERM` to the pid (a `ProcessLookupError` means it already ended) and poll until `daemon.lock` can be taken, at most the timeout plus 5 seconds; then `SIGKILL` (same rule) and poll 5 more seconds. Once the lock is taken, remove `daemon.pid` if the daemon left it, while holding the lock; release; print `telemetry: daemon stopped (pid N)`; exit 0 (`R7.AC8`). If the lock is still held after both waits, print `telemetry: daemon (pid N) did not stop`, exit 1.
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

### Documentation (`R8`)

`CONTRIBUTING.md`, the sentence that says where a version is (line 29): `VERSION` in `scripts/telemetry_core.py` (in `scripts/telemetry.py` before revision `telemetry-modules`) is added to the front matter of `SKILL.md`, the first entry of `CHANGELOG.md` and the tag, with the check that keeps it equal to `SKILL.md` (the proof of `R2.AC12` in `tests/telemetry.test.sh`), so whoever changes a version learns it before a check fails (`C7`).

The telemetry section of `references/running.md` (section 11) changes in two places, in the style of the section and under `skills/technical-writing` and `skills/unslop`:

- **What it sends.** The paragraph adds, after the sentence on `<factory>` and `~`: the user name, and the folder of any user under `/home/` or `/Users/`, become `<user>`, also in the names of session folders where a path is written with `-` (`R8.AC4`); and, after the sentence on 64 KB: the arguments and the result of a tool call are cut at 4 KB, the thinking at 2 KB, every other text at 64 KB, and a record with a cut text gets `truncated`, `factory.attr.truncated_fields` and `factory.attr.<name>.original_bytes` (`R8.AC5`). The words `full`, `[REDACTED]`, `64 KB` and `truncated` stay, which `tests/lint.sh` checks.
- **What every record carries.** A new paragraph after **Traces**: the resource attributes of `R2.AC12` to `R2.AC16`, each named (`R8.AC3`), and that a pair of `OTEL_RESOURCE_ATTRIBUTES` replaces any of them; `gen_ai.usage.input_tokens` counts every input token, the uncached input, the cache read and the cache written, and `gen_ai.usage.cache_read.input_tokens` and `gen_ai.usage.cache_creation.input_tokens` are parts of it, never to be added to it (`R8.AC1`); `gen_ai.agent.name` is an alias of `agent.name`, with the same value (`R8.AC2`).

### Test harness

- `tests/mock-collector.py <folder> [<port>]`: a `http.server.ThreadingHTTPServer` on `127.0.0.1`, port 0 unless given, with `allow_reuse_address = True` set explicitly, so it can bind a port that a test closed a moment before. It writes its port to `<folder>/port` once listening. For each request, in this order: it reads `<folder>/answer` (`<status> [<delay ms>]`, default `200 0`); appends one JSON line to `<folder>/requests.jsonl` with the method, path, headers, the raw body length, the body decoded (gunzipped when `Content-Encoding: gzip`) and parsed, and flushes it; sleeps the delay; answers. So a request is in the log while its answer is held back (`R2.AC8`, `R6.AC5`), and a request answered 503 is in the log too (`R3.AC7`). A client that gave up during the delay makes writing the answer raise `BrokenPipeError` or `ConnectionResetError`, which the handler ignores. It runs with `python3 -B`, writes nothing in `tests/`, and is started in the background and stopped with `BG_PIDS` of `tests/lib.sh`.
- `tests/telemetry.test.sh`: makes a scratch factory with `new_factory`, unsets every `OTEL_*`, `FACTORY_OTEL_CAPTURE` and proxy variable (`http_proxy`, `https_proxy`, `HTTP_PROXY`, `HTTPS_PROXY`, `ALL_PROXY`, `all_proxy`) and sets `no_proxy=127.0.0.1`, starts collectors, writes spool lines, runs `$F/bin/telemetry.py`, and reads `requests.jsonl` with `json_of` or a short inline Python. It waits for files with polling and a limit (`wait_for` of `tests/lib.sh`), never a fixed sleep: `requests.jsonl` exists as soon as the first request arrived, and `last.json` as soon as the first cycle ended. Each check that proves a criterion carries the criterion in its name, so the line `ok    ... (otel-core-and-exporter R2.AC1)` reports it.

## Options Considered

1. **Chosen: a spool and one exporter.** Scripts append one line to a file; `bin/telemetry.py` sends it later. A writer never opens a socket, so a slow or absent collector cannot slow a factory command (constitution, hard invariant 3).
2. **Each script posts to the collector itself.** Rejected: every hooked command would wait on the network, carry the HTTP and redaction code, and lose its events when the collector is down.
3. **Cursor as a byte offset, against deleting exported lines.** Deleting or rotating needs a lock shared with every writer, and a writer in bash appending with `O_APPEND` has none. An offset needs nothing from writers. The spool grows, which is out of scope.
4. **Daemon liveness by `flock` on `daemon.lock`, against a pid file alone.** A pid can be reused by another process after a crash; a lock dies with its holder. The pid file stays for `--status` and `--stop`.
5. **OTLP/JSON, against protobuf.** Protobuf needs a package or a hand-written encoder; JSON is in the standard library and every OTLP/HTTP receiver accepts it.
6. **Derived span identifiers, against random ones.** A random identifier changes when a failed batch is sent again, so the backend shows the span twice with two identities; a derived one lets the backend, or a reader, see the duplicate.
7. **Revision `wf-otel-r2`: the user name from `USER`, `LOGNAME` and the password database, against the last folder of `HOME`.** `HOME` can point anywhere (a scratch folder in the tests, a service account): its last folder can be `home` or another common word, which would be rewritten in every text. The three sources name the user that runs the script; `USER` and `LOGNAME` let a test choose a distinctive name.
8. **Revision: caps by attribute name in the exporter, against caps in the session parser.** The exporter already cuts every text; a table of three names is the smallest change, and it applies to any record that carries those names. Capping in the parser would leave other writers uncapped and need a second report of the cut.
9. **Revision: fixed caps, against a setting.** A setting (the audit's `FACTORY_OTEL_CAPTURE_CONTENT`) is a new variable of the public contract, which C2 and PLAN.md keep for the operator to decide. Rejected for now.
10. **Revision: `factory.attr.<name>.original_bytes` per cut attribute, against `<name>_bytes` or two parallel arrays.** `gen_ai.tool.call.result_bytes` puts a made-up name in the namespace of the semantic conventions; two arrays (names and sizes) are hard to query. One integer per cut attribute, under `factory.attr.`, reads directly.
11. **Revision: `VERSION` in the script, against reading `state/origin`'s `skill:` line.** `state/origin` exists only for a factory made with a product (`scripts/factory-init.sh`), so the version would often be missing. The constant is always there, and a check keeps it equal to `SKILL.md`.
12. **Revision: the alias documented, against dropping `agent.name` or `gen_ai.agent.name`.** Both are required by `agent-session-tracing` `R2.AC8`, revised by other items of the round; documenting the alias changes no contract.

## Simplicity And Elegance Review

- One file, plain functions and dicts, no classes beyond what `http.server` needs in the test helper. The settings, the cleaning, the mapping and the transport are separate functions, so later features add a source or a record field without touching the transport.
- No new environment variable: the interval is a command-line option.
- The installer, `tests/lint.sh` and `tests/init.test.sh` need no change: they already take every file of `scripts/`.
- The format of a record is flat and small, so a bash writer can produce it with `printf`.
- Not added: retries inside a cycle, backoff, a queue in memory, spool rotation, metric kinds other than a gauge. The cursor and the daemon's interval give the retry.
- The revision adds no file and no setting: three steps in `Cleaner`, a table of caps, a constant, a few lines in `_build_resource` and `_truncated`, and two paragraphs of documentation.

## Failure Modes And Tradeoffs

- **A batch the collector refuses for good** (400, 413): the cursor stays and every cycle fails on it; `--status` and `daemon.log` show the status. Accepted and out of scope by the requirements. Batches are capped at 500 records and 4 MiB of spool text so a 413 stays unlikely.
- **One signal accepted, another refused**: the cursor stays, and the next cycle sends the accepted signal again, with the same identifiers (`NFR3`).
- **A spool replaced by a longer file**: the reader sees only its size and skips the first `offset` bytes of the new file. Writers only append; nobody replaces the spool.
- **A trickling collector**: the timeout of `urllib` bounds each socket operation, not the whole request, so a server that sends one byte per interval can hold a request longer than the timeout. Accepted: the collector is the operator's.
- **Killed daemon**: `kill -9` leaves `daemon.pid`; its lock is gone, so `--status` says not running and `--daemon` starts a new one.
- **Disk full or `state/` read-only**: writing the cursor fails, the cursor on disk is the old one, the records are sent again later; `--once` exits 1 with the error.
- **Proxy variables**: `urllib` follows `http_proxy` and its kin, which an operator's collector may need. The tests unset them and set `no_proxy=127.0.0.1`.
- **Settings read once**: a daemon keeps the settings it started with; a change of `factory.env` needs `--stop` and `--daemon`.
- **Over-redaction**: the key rule replaces values after words such as `token` or `secret`, which can hide a harmless value (`token_type=bearer`, `secret_count=3` in a text). Accepted: leaking a secret costs more. A key with `tokens` (plural) is not a secret key, so token counts of later features (`gen_ai.usage.input_tokens`) survive in texts and as numbers.
- **Under-redaction**: a secret that an attribute holds as a JSON number or boolean (a numeric PIN under `password`) is exported as it is, so that numeric counts are never lost. A header value or endpoint password shorter than 8 characters is not searched for in record texts. Both accepted: secrets in the factory are texts, and an 8-character floor keeps short header values from rewriting every text.
- **Paths under `HOME` named like it**: `/home/bob` is not replaced inside `/home/bobby` (boundary rule); a value that is a relative path stays as it is.
- **A test of a time bound** (`R2.AC8`): it uses a 500 ms timeout against a 5-second delay, a margin of ten, and decides on one run. Under heavy load a run can still take longer; the factory serialises full suites with its lock. The proof also checks that the request reached the collector and that the error names a timeout, so a fast failure of another kind cannot pass it.
- **A daemon that cannot start** (bad interpreter, `STATE` not writable by the child): `--daemon` reports it and exits 1 instead of claiming a start.
- **Revision: a user name that is a common word** (`root`, `runner` on a CI machine, `dev`): every whole word equal to it, in any case, becomes `<user>`, in content and in printed lines. Accepted: the requirements put privacy first. A name shorter than 3 characters is searched for inside paths only.
- **Revision: a user called `home` or `Users`**: step 3 would turn `/home/<user>` into `/<user>/<user>`. Accepted: rare, and still nothing private leaves. The proofs choose distinctive names.
- **Revision: a folder next to the factory whose name starts with the factory's** (`/x/f` and `/x/f-old`): the Claude Code form of `-x-f-old` is matched as `<factory>-old`, since `-` may follow the encoded path (worktrees of the factory are written that way). Accepted: it hides more, never less.
- **Revision: a folder named `home` inside the factory**: `<factory>/home/x` becomes `<factory>/home/<user>`. Accepted: harmless.
- **Revision: a user name with a `.` or a `-`** (`a.b`): Claude Code writes it `a-b` in a session folder, and step 1.5 replaces `a` only, leaving `-b`; step 3 replaces `a.b` as a word. Accepted: the rest of such a name is a fragment.
- **Revision: `VERSION` and `SKILL.md` drift apart** at a release: the check of `R2.AC12` fails in CI, which is the point; `CONTRIBUTING.md` names the constant, so a release that follows it does not get there.
- **Revision: `service.version` tells releases apart, not builds** (decision 4 of the board, listed under Non-blocking). `SKILL.md` keeps one version until the next release, so every build between two releases exports the same `service.version`, and two rounds run on two builds of the same version are told apart only by `factory.round.id` and their times. `factory.base_commit` is the commit of the product that `scripts/factory-init.sh` read when it made the factory, not the commit of the factory's own scripts. So `NFR8`'s "from which commit" holds for the product, and for the factory code only as a release version. The commit the factory was installed from is known to `install.sh`; carrying it to the factory is left to a later item.
- **Revision: step 1.5 also rewrites a command-line flag of the shape `--home-<word>` or `--Users-<word>`** (`pip install --home-dir /opt/x` becomes `--home-<user> /opt/x` in `full` capture). Accepted: nothing private is added and the command stays readable. A lookahead for the closing `--` of a pi folder would spare the flags, but it would also spare a pi folder whose closing `--` was cut away by step 4 of an earlier writer or is followed by another character, and a leaked user name is worse than a rewritten flag.
- **Revision: a home inside a longer path** (`/srv/home/u/x`, a backup of a home) is not replaced by steps 1.3 and 1.4, by the left boundary; step 3 replaces the user name in it when that name has 3 characters or more, and a shorter name stays (`R4.AC10`). Accepted: such a path is not the home, and the requirements replace the name after `/home/` only at the start of a path (`R4.AC11`).
- **Revision: `R2.AC15` proves the mapping of the machine it runs on only** (Linux on `x86_64` locally and on Ubuntu, macOS on `arm64` in CI). The other rows of the table of `host.arch` are not exercised by a proof. A seam to choose the machine (a variable) was rejected: C2 adds no environment variable. Open gap, accepted.
- **Revision: smaller caps hide the end of a long tool result** in `full` capture. Accepted by the requirements; `factory.attr.<name>.original_bytes` says how much was cut. The audit's 70 % reduction of attribute size is read on the data of a round, not proven here.

## Verification Plan

Every criterion is proven by `tests/telemetry.test.sh` against `tests/mock-collector.py`, through the command a user runs (`$F/bin/telemetry.py` of a scratch factory), and read where a user would see it: the requests the collector received, the output and status of the command, and the files of `state/telemetry/` whose format this design states. Nothing imports `scripts/telemetry.py` in a proof, so nothing writes a `__pycache__`. The expected values come from the test: marker texts it wrote, numbers stated by the requirements, and, for identifiers, a second computation in the test of the formulas of Architecture, "Identifiers".

The file runs under the default `PATH` and under `PATH=/usr/bin:/bin:/usr/sbin:/sbin` (`NFR1`), and `tests/lint.sh` runs on the new files. The proof of a task is `bash tests/telemetry.test.sh` with its criterion markers as expected output; the end-to-end proof of the feature is `tests/run.sh` (the repository's own command).

Cost: about 80 runs of the script at roughly 0.1 s each, and the daemon checks wait on polling with intervals of 0.2 s and limits of 10 s; the file is expected to take under a minute.

Revision `wf-otel-r2`: the new criteria are proven the same way, in `tests/telemetry.test.sh`, one function per criterion, each check named with its criterion: `R2.AC12` to `R2.AC17` read the resource of a received request; `R4.AC9` to `R4.AC18` write spool records whose `attrs` and `content` hold the texts of the acceptance checks and read the received attributes; `R8.AC1` to `R8.AC5` read section 11 of `references/running.md` with a short inline Python and look for the words of each acceptance check. The test chooses `USER`, `LOGNAME` and `HOME` for the run of the script (platform control); it reads the version from `SKILL.md` with `sed`, computes the two dash-encoded forms of the scratch factory's real path from the definition in the requirements, and maps `uname -s` and `uname -m` with its own table. The criteria are added to `CRITERIA` at the top of the file. The changed symbols (`Cleaner.basic`, `Cleaner.clean`, `any_value`, `attribute_list`, `_truncated`, `Config._build_resource`) are already exercised by the checks of `R2.AC9` to `R2.AC11`, `R4.AC3` to `R4.AC8` of this file and `R6.AC5` of `tests/sessions.test.sh`, so no characterization proof is needed: those checks run unchanged and must still pass. Cost: about 25 more runs of the script, a few seconds.

### Testability Matrix

Mode: review of the drafted design (the revision of round `wf-otel-r2` adds the rows of `R2.AC12` to `R2.AC17`, `R4.AC9` to `R4.AC18` and `R8.AC1` to `R8.AC5`; the other rows are unchanged). Language: Python 3.9 standard library and bash 3.2. Footprint: `scripts/telemetry.py` (new; in the revision `Cleaner`, `any_value`, `attribute_list`, `_truncated`, `Config._build_resource`), `references/running.md` (section 11), `SKILL.md` (front matter, read), `scripts/factory-init.sh` (writer of `state/origin`, read), `tests/telemetry.test.sh` (new), `tests/mock-collector.py` (new), `tests/lib.sh#new_factory`, `tests/lib.sh#wait_for`, `scripts/factory-init.sh` (copy loop, unchanged), `scripts/status.py#setting` (read for the settings rule).

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | endpoint unset; spool lines; mock listening; `--once` | exit status; `requests.jsonl` | 0; no request | example | inner loop | none |
| `R1.AC2` | endpoint unset; `--once`, `--daemon`, `--status` | listing of `state/telemetry/` before/after | identical; absent stays absent | example | inner loop | none |
| `R1.AC3` | endpoint unset; `--daemon` | exit status; `ps -Aww -o command=` (no column limit, so a long scratch path is not clipped on Linux) | 0; no line with the factory's `bin/telemetry.py` | example | inner loop | none |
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
| `R2.AC7` | `OTEL_EXPORTER_OTLP_HEADERS=x-one=a%20b,x-two=c` | request headers; resource `service.name` | `a b`, `c`; `walden-agentic-factory` unchanged (a short header value rewrites no text) | example | inner loop | none |
| `R2.AC8` | answer `200 5000`; timeout 500 | exit status; elapsed seconds; `requests.jsonl`; stderr | 1; under 4 s; one request on `/v1/traces`; a line with `traces` and `timed out` | example | inner loop | none: platform control (mock delay, request logged before the delay) |
| `R2.AC9` | with and without `OTEL_SERVICE_NAME` | resource attributes | given name; `walden-agentic-factory` | example | inner loop | none |
| `R2.AC10` | `OTEL_RESOURCE_ATTRIBUTES=deployment.environment=test,team=a%2Cb,service.name=ignored` with `OTEL_SERVICE_NAME=chosen` | resource attributes | `test`; `a,b`; exactly one `service.name`, equal to `chosen` | example | inner loop | none |
| `R2.AC11` | any export | resource `factory.round.id` | test's own sha256 of real path and `ROUND` | example | inner loop | none |
| `R2.AC12` | any export | resource `service.version` | the `version:` of `SKILL.md`, read by the test with `sed` | example | inner loop | none: the accepted change `VERSION` (Architecture, "OTLP JSON mapping") |
| `R2.AC13` | any export | resource `telemetry.sdk.*` | `walden-agentic-factory`, `python`, the version of `SKILL.md` | example | inner loop | none |
| `R2.AC14` | no pairs; `deployment.environment.name=staging`; `deployment.environment=test` | resource attributes | `local`; `staging`; `test` under the old key and no `.name` | example | inner loop | none |
| `R2.AC15` | any export, on the machine of the run | resource `os.type`, `host.arch` | the test's own table applied to `uname -s`, `uname -m` | example | inner loop | controllability: the machine; one mapping per platform of CI |
| `R2.AC16` | `$F/state/origin` written by the test: hex word with a suffix; `not a repository`; no file | resource; exit status | `e2e6cd9`; absent; absent and 0 | example | inner loop | none |
| `R2.AC17` | `OTEL_RESOURCE_ATTRIBUTES=service.version=9.9.9,os.type=plan9` | resource | `9.9.9`, `plan9`; the others as without pairs | example | inner loop | none |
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
| `R4.AC3` | one sample of each secret kind in attrs and content, `full`: `Bearer` token, `ghp_`, `github_pat_`, `sk-` tokens, a PKCS#8 `BEGIN PRIVATE KEY` block and a `BEGIN RSA PRIVATE KEY` block, `password="…"`, `{"api_key": "…"}`, `GITHUB_TOKEN=…`, `Authorization: Basic …`, an attribute named `access_token`; with `USER` and `LOGNAME` set to `zqxuser`, the tokens `sk-zqxuser-0123456789abcdefABCDEF` and `Bearer zqxuser.abcdefghijklmnop`; beside them the text `gen_ai.usage.input_tokens=1500` and the integer attribute `gen_ai.usage.input_tokens` = 1500; then, with `USER` and `LOGNAME` set to `redacted`, a `Bearer` token and the text `redacted wrote` | bodies | each sample absent, `[REDACTED]` present, no `sk-<user>` and no `Bearer <user>`; the text `input_tokens=1500` and `intValue` `"1500"` present; with the user `redacted`: `Bearer [REDACTED]` and `<user> wrote` | example | inner loop | none |
| `R4.AC4` | 70000-byte ASCII value; multi-byte value across 65536 | attribute bytes | ≤ 65536; valid UTF-8 | example | inner loop | none |
| `R4.AC5` | same span; a span without long text | `truncated` attribute | `true`; absent | example | inner loop | none |
| `R4.AC6` | an attribute of 65519 bytes of `a`, a space, a 40-character `ghp_` token from byte 65520 to 65560 (across 65536), a space and 100 bytes of `z` | body; attributes | `ghp_` and the token's last 36 characters absent; `[REDACTED]` present (it ends at byte 65530, before the cut); `truncated` = `true` | example | inner loop | none |
| `R4.AC7` | header value marker of 8 characters or more (such as `hdrmark-7f3a9c`), no record holds it; then a second run with a record that holds it; then a third with `USER` and `LOGNAME` set to `zqxuser`, the header value `hdr-zqxuser-secretvalue` and a record that holds it | bodies; stdout/stderr of `--once`, `--status`; files of `state/telemetry/` the script writes (all but the spool) | marker only in request headers; no `hdr-<user>-secretvalue` and no `secretvalue` in any body | example | inner loop | none |
| `R4.AC8` | attrs `$F/wt/repo/x`, `$HOME/.config/x`, with `HOME` set to a scratch folder | attribute values; bodies | `<factory>/wt/repo/x`, `~/.config/x`; paths absent | example | inner loop | none: platform control (`HOME` override) |
| `R4.AC9` | `USER` and `LOGNAME` set to `zqxuser`; attrs `drwx 2 zqxuser staff`, `ZqxUser wrote`, `zqxusers`, and `owner <the output of id -un> here` (skipped when `id -un` has fewer than 3 characters) | attribute values; all bodies | the texts of the acceptance check; `owner <user> here`; `[zqxuser] said` → `[<user>] said`, `<zqxuser>` → `<<user>>`; with `USER` and `LOGNAME` `user`, `<user>` unchanged and `<User>` → `<<user>>`; no whole word equal to `id -un` | example | inner loop | none: platform control (`USER`, `LOGNAME` for one run); the password database is then the only source of the real name |
| `R4.AC10` | `USER=qz`, `LOGNAME=qz`; attrs `qz said`, `/home/qz/x` | attribute values | `qz said`; `/home/<user>/x` | example | inner loop | none: platform control |
| `R4.AC11` | attrs `/home/someone/x`, `/Users/Some.One/y`, `"/Users/bob"`, `/srv/home/x`, `/home/`, `$HOME/z`, `-I/home/someone/include` | attribute values | the texts of the acceptance check; `-I/home/<user>/include` | example | inner loop | none |
| `R4.AC12` | attrs holding the pi form between `--`, and the Claude Code form followed by `-wt-repo-x`, of the scratch factory's real path | attribute values; all bodies | `--<factory>--`; `<factory>-wt-repo-x`; neither form in any body | example | inner loop | none: the test encodes the path from the requirements' definition |
| `R4.AC13` | attrs `/s/--Users-alice-dev-x--/f.jsonl`, `projects/-home-bob-dev-x`, `make-home-page` | attribute values | the texts of the acceptance check | example | inner loop | none |
| `R4.AC14` | `HOME=$SCRATCH/zqhome`, `USER=zqhome`, `LOGNAME=factory` (a word of the scratch factory's real path, `…/factory-test.XXXXXX/factory`); attrs `$HOME/x` and the scratch factory's path | attribute values | `~/x`; `<factory>`; no `<user>` in either | example | inner loop | none: platform control; names chosen so that a user step before the paths breaks both |
| `R4.AC15` | `full`; content `gen_ai.tool.call.result` of 5000 bytes, `gen_ai.tool.call.arguments` of `€` across 4096, a result of 4000 bytes on another span | attribute bytes | ≤ 4096, valid UTF-8, a prefix of the text written; 4000 whole | example | inner loop | none |
| `R4.AC16` | `full`; content `factory.thinking` of 3000 and of 2000 bytes; `factory.prompt` of 5000 | attribute bytes | ≤ 2048; whole; whole | example | inner loop | none |
| `R4.AC17` | `full`; a span with a result of 5000 bytes and arguments of 100; a span with no long text | `factory.attr.truncated_fields`; `truncated` | `arrayValue` of `gen_ai.tool.call.result` only, `true`; neither | example | inner loop | none |
| `R4.AC18` | the span of `R4.AC17`; an attr `big` of 70000 bytes | `factory.attr.*.original_bytes` | `intValue` `"5000"`, none for the arguments; `"70000"` for `big` | example | inner loop | none |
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
| `R6.AC5` | spool records; answer `200 1000`; `--daemon --interval 0.2`; `wait_for` `requests.jsonl` (the daemon's request is in flight and its cycle holds `export.lock`); then `--once` | `--once` exit; spanIds over all requests | 0; each exactly once | example | checkpoint | none: platform control (mock delay, request logged before the delay) |
| `R7.AC1` | answer 200 | exit | 0 | example | inner loop | none |
| `R7.AC2` | answer 503; closed port | exit | 1 | example | inner loop | none |
| `R7.AC3` | answer 503 | stderr | one line with `traces` and `503`; no `Traceback` | example | inner loop | none |
| `R7.AC4` | `--daemon --interval 0.2`; append after return | mock log | record arrives | example | checkpoint | none |
| `R7.AC5` | `--daemon` twice | process count; second output | 1; first pid | example | checkpoint | none |
| `R7.AC6` | `daemon.pid` with an ended pid | `--status` | running, a new pid | example | checkpoint | none |
| `R7.AC7` | a mock started on port 0 and stopped, so its port is closed; spool records; `--daemon --interval 0.2` on that port; `wait_for` `last.json`, then check `"ok": false`; then a mock on that port | `last.json`; mock log; `kill -0` of the daemon's pid | a failed cycle first; records arrive; the daemon still runs | example | checkpoint | none: mock takes a fixed port, `allow_reuse_address` |
| `R7.AC8` | `--stop` with a daemon | `kill -0 pid`; `--status` | not alive; not running | example | checkpoint | none |
| `R7.AC9` | `--stop`, no daemon | exit; output | 0; `no daemon` | example | inner loop | none |
| `R7.AC10` | one failed and one ok `--once`; endpoint with `user:pw@` and `?k=v` | `--status` output | scheme, host, port; `metadata`; not running; `0 bytes`; `ok` with a time; no `pw`, no `k=v` | example | inner loop | none |
| `R7.AC11` | `state/telemetry` is a regular file | exit; stderr | 1; the line `telemetry: cannot write state/telemetry: …`; no `Traceback`; no absolute path of the scratch factory | example | inner loop | none |
| `R7.AC12` | no argument; `--once --daemon`; `--bogus` | exit; stderr; requests | 2; usage; none | example | inner loop | none |
| `R8.AC1` | section 11 of `references/running.md` | its text | names the three token attributes; says the cache counts are included | example | inner loop | none |
| `R8.AC2` | the same section | its text | names `agent.name` and `gen_ai.agent.name` with `alias` | example | inner loop | none |
| `R8.AC3` | the same section | its text | names the eight resource attributes | example | inner loop | none |
| `R8.AC4` | the same section | its text | names `<user>`, `/home/`, `/Users/` | example | inner loop | none |
| `R8.AC5` | the same section | its text | names 4 KB with the two tool attributes, 2 KB with `factory.thinking`, 64 KB, `truncated`, `factory.attr.truncated_fields`, `original_bytes` | example | inner loop | none |

Gap lines:

- `R2.AC8`: no gap. The timing oracle has a margin of ten (0.5 s timeout against a 5 s answer); it is one run, and the factory runs full suites under its lock. A fast failure of another kind (a refused connection, a crash) must not pass it: the mock logs the request before it sleeps, so the proof checks that the request arrived and that the error line says `timed out`. Accepted change: the mock collector logs a request before its delay (Architecture, "Test harness").
- `R2.AC7`, `R2.AC9`, `R2.AC10`: the header value `c` of R2.AC7's check would rewrite every `c` of every text if header values were replaced whatever their length; and R2.AC9 and R2.AC10 left open which `service.name` wins. Accepted changes: only header values of 8 characters or more are searched for, and derived identifiers are never cleaned (Architecture, "Cleaning a text"); the resource is one map merged in the order of the OpenTelemetry SDK specification (Architecture, "OTLP JSON mapping"). The R2.AC7 row checks `service.name` intact, the R2.AC10 row checks `service.name=ignored` against `OTEL_SERVICE_NAME=chosen`.
- `R4.AC3`: quoted values (`password="…"`, JSON `"api_key": "…"`) and the PKCS#8 header `BEGIN PRIVATE KEY` were not matched, and the word `token` matched token counts. Accepted change: the key rule takes a quoted value whole, and `token` counts only when no letter follows it; a numeric attribute is never redacted (Architecture, "Cleaning a text"). The row adds those samples and a token count that must survive.
- `R4.AC6`: a token at byte 65530 leaves `[REDACTED]` across the cut (65530 + 10 bytes), so the oracle would fail a correct implementation. Accepted change: the token starts at byte 65520 and is followed by a space, so `[REDACTED]` ends at byte 65530 and the text after it is still cut.
- `R6.AC5`: starting the daemon and `--once` "at once" gives no sign that the two cycles overlap, so code without `export.lock` could pass. Accepted change: the proof waits for the daemon's request in `requests.jsonl` (logged before the mock's 1-second delay) and only then starts `--once`.
- `R7.AC7`: without a sign of a failed cycle, the mock could listen before the daemon's first cycle, and a daemon that dies on its first failure would pass. Accepted change: the proof waits for `last.json` with `"ok": false` before it starts the mock, and checks the daemon still runs at the end; the mock sets `allow_reuse_address`.
- `R1.AC3`: `ps -A -o command` clips a long command line at the terminal width on Linux. Accepted change: `ps -Aww -o command=`.
- `R3.AC3`: the requirement's acceptance check says "no name of a folder of that path". Folders above a scratch factory have short common names, such as `T` or `tmp`; the round identifier is lowercase hex, so it can contain a folder name only if that name is made of hex digits. The proof checks the hex shape and the absence of the scratch factory's distinctive folder name. Accepted change: the identifier is a hash with no text of `ROUND` (Architecture, "Identifiers").
- `R3.AC7`: observability needed the requests answered 503. Accepted change: the mock collector records every request before it answers (Architecture, "Test harness").
- `R4.AC7`: the spool is the writer's file, not the script's: a record that holds the marker puts it there before the script runs. The proof reads every file of `state/telemetry/` but `events.jsonl` for the marker, and checks the bodies of a run whose record holds it. The marker has 8 characters or more, the floor below which header values are not searched for in texts (Architecture, "Cleaning a text"). Accepted: the files check excludes the spool; `clean` replaces header values in records.
- `R6.AC5`, `R7.AC4` to `R7.AC8`: the daemon's interval controls how long the proofs wait. Accepted change: `--interval` takes a decimal number of seconds, so the proofs use 0.2 (Architecture, "Command line").
- `R7.AC7`: the mock collector must listen on a port chosen before it starts. Accepted change: `tests/mock-collector.py` takes an optional port and sets `allow_reuse_address` (Architecture, "Test harness").
- `R1.AC1` to `R7.AC12`: proxy variables of the person who runs the tests could send loopback requests elsewhere. Accepted change: the test unsets them and sets `no_proxy=127.0.0.1` (Architecture, "Test harness").

- `R2.AC12`, `R2.AC13`: a factory has no `SKILL.md` and is not a repository, so the script cannot read its version at run time. Accepted change: the constant `VERSION` in `scripts/telemetry_core.py` (in `scripts/telemetry.py` before revision `telemetry-modules`), compared with `SKILL.md` by the proof (Architecture, "OTLP JSON mapping").
- `R2.AC15`: the operating system and the architecture are those of the machine that runs the test; a proof sees one row of the table of `host.arch` per platform (Linux `x86_64`, macOS `arm64` in CI). Proposed change: a variable that names the machine. Rejected: C2 adds no environment variable; the gap stays open (Failure Modes And Tradeoffs).
- `R4.AC9`, `R4.AC10`, `R4.AC14`: the real user name is not chosen by the test. Platform control: `USER` and `LOGNAME` for one run (Architecture, "Cleaning a text", step 3). `R4.AC9` sets both to `zqxuser` and puts the output of `id -un` in one attribute, so only the password database can find it there, and checks it arrives as `<user>` (skipped when `id -un` has fewer than 3 characters). `R4.AC14` uses a home folder with a distinctive name, since a user called `home` is a known edge (Failure Modes And Tradeoffs), and `LOGNAME=factory`, a word of the scratch factory's path and of its home, so that a user step run before the paths leaks both. Accepted (round 0, findings 0.2 and 0.3).
- `R4.AC3`, `R4.AC7` (round 0, finding 0.1): a user step before the secrets wrote `<user>` inside a token or a header value and stopped its redaction. Accepted change: the user step runs after the secrets (Architecture, "Cleaning a text", steps 2 and 3); the proofs hold a token and a header value that contain the run's user name, so a test keeps the order.
- `R4.AC11` (round 0, nit 0.7): steps 1.1 and 1.3 had no left boundary (`/srv/home/u/x` became `/srv~/x`), and step 1.4's boundary refused `-I/home/bob`. Accepted change: one left boundary for steps 1.1, 1.3 and 1.4, refusing only a path that continues a longer one; the proof adds `-I/home/someone/include`.
- `R4.AC12`: the expected texts are computed by the test from the definition of a dash-encoded path in the requirements, not by the script. No change.
- `R8.AC1` to `R8.AC5`: the oracle is the presence of the words that each acceptance check names; it does not judge the prose, which the reviewer reads. No change.

- `R4.AC3` (round `wf-r3`, item B, follow-up of the nit 0.13 of round `wf-otel-r2`): the step on user names spares `[REDACTED]` when the user is called `redacted` (Architecture, "Cleaning a text", step 3), and no row said so; the check `a user called redacted leaves [REDACTED] as it is` of `c_R4_AC3` in `tests/telemetry.test.sh` already holds it. The row now names that case; no change to the design or to the check.
Revision: one proposed change was rejected (`R2.AC15`, a variable to choose the machine). No criterion is unverifiable.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | Settings (`settings`, `enabled`) and the early exits of each mode in Command line; checks R1.AC1–AC7 in `tests/telemetry.test.sh` |
| `R2` | Settings (endpoint, compression, timeout, headers, resource), Transport, OTLP JSON mapping (resource, `VERSION`, `state/origin`); checks R2.AC1–AC17 |
| `R3` | Identifiers (round, trace, derived span id, generation); checks R3.AC1–AC8 |
| `R4` | Cleaning a text (paths and their dash-encoded forms, user name, secrets, size by name, `truncated`, `factory.attr.truncated_fields`, `factory.attr.<name>.original_bytes`), capture in OTLP JSON mapping; checks R4.AC1–AC18 |
| `R5` | The spool record, version 1; An export cycle (reading, batching, invalid and partial lines); OTLP JSON mapping; checks R5.AC1–AC10 |
| `R6` | An export cycle (cursor after all 2xx, `.bad`, `export.lock`); checks R6.AC1–AC5 |
| `R7` | Command line (`--once`, `--daemon`, `--daemon-loop`, `--stop`, `--status`, usage, error handling); checks R7.AC1–AC12 |
| `R8` | Documentation (section 11 of `references/running.md`); checks R8.AC1–AC5 |
| `NFR1` | Standard library only, lazy imports, run as `python3 -B`; the test file under both `PATH`s; `tests/lint.sh` |
| `NFR2` | `enabled` checked before any state or network module is touched; R1 checks |
| `NFR3` | Cursor only after all 2xx, derived span ids, `export.lock`; R3.AC7, R6, R7.AC7 checks |
| `NFR4` | `clean` (paths and their dash-encoded forms, folders of users, the user name, secrets, header values of 8 characters or more) on exported texts, printed lines and state details; `cannot write state/telemetry` without absolute paths; shown endpoint; R3.AC3, R4, R7.AC10, R7.AC11 checks |
| `NFR5` | `save_cursors` with a temporary file, `fsync` and `os.replace`; R6.AC1, R6.AC4 checks |
| `NFR6` | `urlopen` timeout per request; `--stop` bounded wait; R2.AC8, R7.AC8 checks |
| `NFR7` | Step 4 of Cleaning a text (`CAPS`, `MAX_TEXT`) and the report of a cut; R4.AC4, R4.AC5, R4.AC15–AC18 checks |
| `NFR8` | The resource of OTLP JSON mapping; R2.AC11–AC17 checks; the limits of `service.version` and `factory.base_commit` in Failure Modes And Tradeoffs |
| `C1` | One file in `scripts/`, copied by the existing loop of `scripts/factory-init.sh` |
| `C2` | The eight settings only; `--interval` is an option |
| `C3` | `tests/telemetry.test.sh` and `tests/mock-collector.py` on `127.0.0.1` |
| `C4` | The spool record, version 1, and the `cursors.json` format; shared files listed below |
| `C5` | `tests/lint.sh`, `tests/run.sh` under both `PATH`s |
| `C6` | No vendor, host, path or private name in the new files; paths in exports replaced by `clean` |
| `C7` | The revision changes `scripts/telemetry.py`, section 11 of `references/running.md`, the sentence of `CONTRIBUTING.md` on where a version is, and `tests/telemetry.test.sh` only; no other specification's criterion is contradicted (Shared files) |

### Shared files

- `scripts/telemetry.py` and `tests/telemetry.test.sh`: agent session tracing (C) and factory metrics and lifecycle (D) extend them. This feature (A) is merged first; C and D merge A before they design on it.
- `tests/mock-collector.py`: reused by C, D and the integration tests (E), without change if they can; A is merged first.
- `state/telemetry/events.jsonl`: script event hooks (B) write it in the format above; A is merged first.
- Revision `wf-otel-r2` (item C, worktree `exporter-redaction-payload-resource`): `scripts/telemetry.py` is also changed by items A (`agent-session-tracing`: the session parser), B and F (`factory-metrics-and-lifecycle`: the sampler), D (`agent-session-tracing`: tool calls) and E (`script-event-hooks`); this revision touches only `Cleaner`, `any_value`, `attribute_list`, `_record_attributes`, `_truncated`, `to_span`, `to_log`, `Config._build_resource` and the constants at the top. `tests/telemetry.test.sh` is also extended by B and E when they need the exporter. Section 11 of `references/running.md` is also changed by B (the names `review.finding.opened` and `.closed` in the table of what is exported), D, E and F. Integration follows the Queue: A and B are merged before C, and D, E and F after it; each later item merges what is integrated before its ready check.
- `tests/sessions.test.sh` (`agent-session-tracing` `R6.AC5`): a tool result of 70000 bytes now arrives with at most 4096 bytes, which its check (at most 65536, `truncated` = `true`) still accepts; the file is not changed.
