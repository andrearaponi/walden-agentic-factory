---
walden_schema_version: v1alpha1
status: in-review
approved_at: 
last_modified: 2026-12-11T18:26:06Z
approved_fingerprint: 
source_requirements_approved_at: 
source_requirements_fingerprint: 
---

# Feature Design

## Architecture

Stage 4 moves the OpenTelemetry core and exporter of `walden-agentic-factory` from Python (`scripts/telemetry.py` and its modules `telemetry_core`, `_config`, `_record`, `_clean`, `_otlp`, `_state`, `_export`) into Go using the Go standard library only (`go.mod` stays at `go 1.22` with zero `require`). It introduces three cohesive components:

1. **`internal/telemetry`**: the reusable Go core package shared by every stage-4 telemetry item (`agent-session-tracing`, `factory-metrics-and-lifecycle`, `script-event-hooks`, `factory-costs`, `factory-serve`, and `otel-docs-and-integration-tests`).
2. **`internal/telemetry/telemetrytest`**: an offline loopback OTLP/HTTP test collector built on `net/http/httptest` (matching `internal/herdr/herdrtest` and `internal/walden/waldentest`) that `internal/telemetry`, `internal/cli`, and downstream stage-4 packages reuse.
3. **`internal/cli/telemetry.go`**: self-registering CLI subcommands `factory telemetry export [--final]` and `factory telemetry status` registered through item M's `register(...)` mechanism in `init()`, modifying no existing CLI file.

All legacy Python files (`scripts/telemetry*.py`, `scripts/session-costs.py`), Bash tests (`tests/telemetry.test.sh`, `tests/mock-collector.py`), docs (`references/running.md`, `SKILL.md`, `README.md`, `CONTRIBUTING.md`), and `tests/lint.sh` stay untouched and passing until items D and E.

```
spool writers / registered Sources       bin/factory telemetry export [--final]        collector
  state/telemetry/events.jsonl    ──►      ExportPass (under export.lock)          (any OTLP/HTTP)
  + registered Sources (L, H, S)                │
                                                ▼
             settings ─► records ─► Cleaner ─► OTLP JSON (no HTML escape) ─► gzip ─► POST /v1/{traces,logs,metrics}
                                     + derived lock/code metrics                          │ all 2xx?
                                     + trace roots (--final)                              ▼
                                                state/telemetry/cursors.json ◄── yes: atomic WriteWhole
                                                state/telemetry/last.json    ◄── ok / sanitized failure detail
```

### Package layout (`internal/telemetry`)

| File | Responsibility |
| --- | --- |
| `internal/telemetry/config.go` | The 8 OTel settings (`ReadSettings`, `DisabledReason`), `Options` test seams, `Config` (`NewConfig`), `ParsePairs` (`unquotePercent`), URL/userinfo parsing (`ShownEndpoint`, `URL`, `BasicAuth`, `SecretValues`), `Resource` builder, `BaseCommit`, `HostArch`, binary `Version` via `skill.Version()` |
| `internal/telemetry/id.go` | Deterministic hex identifiers (`SHA`, `RoundID`, `TraceID`, `RoundSpanID`, `ItemSpanID`, `DerivedSpanID`, `ValidHex16`, `ValidHex32`) |
| `internal/telemetry/clean.go` | `Cleaner` (`NewCleaner`, `Basic`, `Clean`, `IsSecretName`, `TruncateUTF8`), path/dash-path redaction, secret redaction, user-name redaction, attribute caps (`Caps`, `MaxText`) |
| `internal/telemetry/record.go` | Spool record version 1 (`Record`, `Link`, `ParseLine`, exact decimal `ParseTimeNano` via `math/big.Rat`, `SeverityNumber`) |
| `internal/telemetry/otlp.go` | OTLP JSON wire structs and encoders (`MarshalJSONNoEscape`), `ToSpan`, `ToLog`, `ToMetric`, `PlaceSpoolSpan`, `AttributeList`, `TruncatedAttributes`, `HistogramMetric`, `SumMetric`, `DerivedMetrics`, `ResponseMetrics`, `CostRecord` |
| `internal/telemetry/transport.go` | `Post` (`http.Client` with timeout and no redirects, gzip with `mtime=0`, headers, Basic auth, 64 KiB response drain, sanitized single-line errors) |
| `internal/telemetry/state.go` | `Cursors`, `SourceCursor`, `TreeState`, `LastExport`, `EnsureState`, `WriteWhole` (temp + `Sync` + `Rename`), `LoadCursors`, `SaveCursors`, `ReadBatch`, `WriteLast`, `ReadLast`, `LockExport`, `ProbeDaemon`, `ReadPID` |
| `internal/telemetry/export.go` | `Source` interface, `RegisterSource`, `ExportContext`, `ExportPass`, `exportSpool`, `ExportRoots`, `WidenTree`, `KeepDispatches`, `Status` / `FormatStatus` |
| `internal/telemetry/telemetrytest/collector.go` | Loopback `httptest.NewServer` OTLP collector recording decoded requests, supporting status queues and synchronization channels (`Started`, `Release`) |
| `internal/cli/telemetry.go` | Self-registered `factory telemetry export [--final]` and `factory telemetry status` |

### State files under `<factory>/state/telemetry/`

- `Factory` is resolved via `filepath.Abs(dir)` and `RealFactory` via `filepath.EvalSymlinks(abs)` (falling back to `abs`). Neither `ExportPass` nor `Status` requires `team.tsv` or `board/events.jsonl` to exist.
- `StateDir` is `<Factory>/state/telemetry`. `EnsureState` creates it with `os.MkdirAll(stateDir, 0o755)` ONLY when telemetry is enabled and `ExportPass` runs. Disabled runs and `Status` never create, alter, or remove any file or directory there (`R1.AC2`, `R7.AC10`).
- Every whole-file write (`cursors.json`, `last.json`) goes through `WriteWhole(stateDir, name, data)`: create `<stateDir>/<name>.tmp.<pid>.<atomicSeq>` with `0o644`, write all bytes, `f.Sync()`, `f.Close()`, `os.Rename(tmp, dst)` (unlinking `tmp` on any error) (`NFR5`).

| File | Written by | Format and role |
| --- | --- | --- |
| `events.jsonl` | writers (`internal/spool`, tests) | spool record version 1, one UTF-8 JSON line terminated by `\n` |
| `cursors.json` | `SaveCursors` | `{"version":1,"sources":{"events.jsonl":{"offset":<int>,"generation":<int>},...},"series":{...},"tree":{"extents":{...},"round":[s,e],"dispatches":[...],"roots_sent":false,"final":false}}` |
| `cursors.json.bad` | `LoadCursors(..., true)` | unparsable or invalid `cursors.json` renamed aside (`R6.AC4`) |
| `export.lock` | `LockExport` | empty file locked with exclusive `syscall.Flock(fd, LOCK_EX)` for one export pass (`R6.AC5`) |
| `last.json` | `WriteLast` | `{"time":<unix-seconds-float>,"ok":<bool>,"detail":"<cleaned-detail>"}` (read by `factory telemetry status` and `internal/status/telemetry.go`) |
| `daemon.lock`, `daemon.pid` | daemon (item L / legacy Python) | probed strictly read-only (`O_RDONLY` + `LOCK_EX\|LOCK_NB`) by `ProbeDaemon` for `Status` (`R7.AC10`) |

A `SourceCursor` keeps `Offset int64`, `Generation int`, and `Session json.RawMessage` (`json:"session,omitempty"`), matching the 0.6.0 `cursors.json` schema byte-for-byte so `internal/status/telemetry.go`, `agent-session-tracing` (S), and 0.6.0 fixtures share one cursor file format.

### Settings and `Config` (`R1`, `R2`)

`Options` carries injectable test seams with production defaults:

```go
type Options struct {
	LookupEnv  func(string) (string, bool) // nil: os.LookupEnv
	OSUser     func() string               // nil: currentOSUser (os/user.Current)
	OS         string                      // "": runtime.GOOS
	Arch       string                      // "": runtime.GOARCH
	Version    string                      // "": skill.Version()
	Now        func() time.Time            // nil: time.Now
	Zone       *time.Location              // nil: view.MachineZone()
	HTTPClient *http.Client                // nil: built per Config with TimeoutMS and no redirects
	Sources    []Source                    // nil: use registered Sources; non-nil: explicit list
	BeforeLock func()                      // test hook called right before acquiring export.lock
	AfterLock  func()                      // test hook called right after acquiring export.lock
}
```

`ReadSettings(factoryDir string, opts Options) Settings` reads the 8 settings (`round.OTelSettingNames()`):
1. If `lookupEnv(name)` reports the variable is present (even if `""`), use its value (`R1.AC6`).
2. Otherwise read the last `NAME=...` line of `<factoryDir>/factory.env` through `(&round.Folder{Dir: abs, RealDir: real}).Setting(name)` (`R1.AC7`, reusing the binary's single `factory.env` reader).
3. Otherwise `""`.

`ROUND` is read ONLY from `factory.env` via `Setting("ROUND")` (never from the process environment and never falling back to `filepath.Base(factoryDir)`, preserving 0.6.0 `round_id` and omitting `factory.round.name` when `ROUND` is unset).

`DisabledReason(s Settings) string` returns:
- `"OTEL_SDK_DISABLED is true"` when `strings.EqualFold(strings.TrimSpace(s.SDKDisabled), "true")` (`R1.AC5`);
- `"OTEL_EXPORTER_OTLP_ENDPOINT is not set"` when `strings.TrimSpace(s.Endpoint) == ""` (`R1.AC1`);
- `""` when telemetry is enabled.

`NewConfig(factoryDir string, s Settings, opts Options) *Config` computes:
- `CaptureFull`: `s.Capture == "full"` (`R4.AC1`, `R4.AC2`).
- `Gzip`: `strings.ToLower(strings.TrimSpace(s.Compression)) != "none"` (`R2.AC5`, `R2.AC6`).
- `TimeoutMS`: positive ASCII-digits integer from trimmed `s.Timeout`, else `10000` (`R2.AC8`).
- `Headers`: `ParsePairs(s.Headers)` (`R2.AC7`). `ParsePairs` splits on `,`, splits each item on the first `=`, trims ASCII whitespace around key and value, percent-decodes with `unquotePercent` (matching Python `urllib.parse.unquote`: decodes `%XX`, keeps `+` literal, passes malformed `%` through unchanged), and skips items without `=` or with empty keys.
- `ResourcePairs`: `ParsePairs(s.ResourceAttributes)` (`R2.AC10`).
- `Endpoint` parsing via `net/url.Parse(strings.TrimSpace(s.Endpoint))`:
  - Scheme lowercased must be `"http"` or `"https"` and `u.Host` must be non-empty; otherwise `EndpointError = "endpoint: scheme must be http or https"` (or `"endpoint: not a valid URL"` on parse error) (`R7.AC2`, `R7.AC3`).
  - If `u.User != nil`, extract `BasicAuth = &BasicCredentials{User: u.User.Username(), Password: pass}` (already percent-decoded by `net/url`).
  - `ShownEndpoint = fmt.Sprintf("%s://%s%s", scheme, u.Host, u.Path)` (no userinfo, no query, no fragment; empty on URL parse error, `R7.AC10`).
  - `URL(signal)`: copy URL with `User = nil`, `Fragment = ""`, `Scheme = scheme`, `Path = strings.TrimRight(u.Path, "/") + "/v1/" + signal`, keeping `RawQuery` (`R2.AC4`).
- `SecretValues`: all values from `Headers` plus non-empty `BasicAuth.Password` whose Unicode rune length is `>= 8`, deduplicated and sorted longest-first then lexicographically (`R4.AC7`).
- `Cleaner`: `NewCleaner(absFactory, realFactory, homeDir, userNames, SecretValues)`.
- `Resource`: built once via `buildResource` (`R2.AC9` to `R2.AC17`).

### Version (`R2.AC12`, `R2.AC13`, `C7`)

`skill.go` at the repository root already embeds `SKILL.md` with `//go:embed SKILL.md` and exposes `skill.Version() string` (already used by `factory version` and `eventlog.Open`). `internal/telemetry` uses `skill.Version()` as the default for `Config.Version`, which populates `service.version` and `telemetry.sdk.version`.

- Because `SKILL.md` is embedded into `bin/factory` at `go build` time, the version is compiled into the binary and works in any factory folder with no `SKILL.md` on disk, with a single source of truth that cannot drift from `SKILL.md`.
- **What item E (`telemetry-out`) updates** when it deletes `scripts/telemetry_core.py`:
  - `CONTRIBUTING.md` ("A release"): remove `and the constant VERSION in scripts/telemetry_core.py` and state that `bin/factory` embeds `SKILL.md` via `skill.go#Version()` (checked by `TestEventLog_R10_AC4_Version` and `TestTelemetry_R2_AC12_ServiceVersion`).
  - `tests/lint.sh`: keep checking that `SKILL.md` and `CHANGELOG.md` versions match; no separate `VERSION` constant check is needed.
- **What item R (`release-0-7-0`) writes**: `metadata.version: "0.7.0"` in `SKILL.md` and the `[0.7.0]` section in `CHANGELOG.md`. Rebuilding `bin/factory` compiles `0.7.0` into `factory version`, `service.version`, and `telemetry.sdk.version` automatically.

### The spool record, version 1 (`R5`)

One UTF-8 JSON object per line ended by `\n`. `ParseLine(raw []byte) (*Record, bool)` decodes with `json.NewDecoder` + `UseNumber()` (rejecting trailing non-whitespace tokens, `NaN`, and `Infinity`).

`ParseTimeNano(v any) (uint64, bool)` accepts only `json.Number` (rejecting booleans and strings), confirms finite `float64`, parses the exact decimal string with `math/big.Rat`, rejects negative values, multiplies by `1_000_000_000`, truncates toward zero via `big.Int.Quo`, and requires `q.IsUint64()` (`< 2^64`). Nine-decimal nanosecond timestamps (`1764843000.123456789`) convert with zero floating-point rounding error (`R5.AC2`).

| Field | Kinds | Required | Validation rule |
| --- | --- | --- | --- |
| `v` | all | no | absent, `null`, or exact integer `1`; any other value (`true`, `2`, `1.0`) rejects the line |
| `kind` | all | yes | `"span"`, `"log"`, or `"metric"` |
| `name` | span, metric | yes | non-empty string |
| `start`, `end` | span | yes | valid times (`ParseTimeNano`); `end >= start` |
| `time` | log, metric | yes | valid time (`ParseTimeNano`) |
| `item` | span, log | no | absent, `null`, `""` means round (`""`); non-string rejects the line |
| `span_id`, `parent_span_id` | span | no | valid 16 lowercase hex non-zero; invalid is ignored (`NamesParent` records whether `parent_span_id` was present and non-null, matching 0.6.0 so `"parent_span_id":"xyz"` drops the parent instead of falling back to the root) |
| `span_id` | log | no | valid 16 lowercase hex non-zero; absent or invalid omitted |
| `status` | span | no | `"ok"` or `"error"`; anything else unset |
| `status_message` | span | no | optional string (non-string ignored) |
| `links` | span | no | list of objects with valid 32-hex `trace_id` and 16-hex `span_id` (both non-zero); invalid items ignored (`R3.AC10`) |
| `severity` | log | no | `TRACE`, `DEBUG`, `INFO`, `WARN`, `WARNING`, `ERROR`, `FATAL`; anything else defaults to `INFO` (`WARNING` exported as `WARN`, severity 13) |
| `body` | log | yes | string (may be `""`) |
| `value` | metric | yes | finite `json.Number` (negative allowed; bool/string rejected); integer literals without `.`/`e`/`E` fitting `int64` export as `asInt`, others as `asDouble` |
| `unit` | metric | no | optional string (non-string rejects the line) |
| `attrs` | all | no | JSON object (non-object rejects the line) |
| `content` | span, log | no | JSON object (non-object rejects the line); ignored unless `CaptureFull` |

Unknown fields are ignored for forward compatibility. Invalid lines are skipped (`R5.AC7`).

### Identifiers (`R3`)

All formulas match 0.6.0 `scripts/telemetry_core.py` byte-for-byte:
- `SHA(text string, size int) string`: `sha256.Sum256([]byte(text))` lowercase hex truncated to `size`; if every character is `'0'`, replace the last character with `'1'` (`R3.AC6`).
- `RoundID(realFactory, roundName string) string`: `SHA("walden-agentic-factory/round\x00" + realFactory + "\x00" + roundName, 16)` (`R3.AC1` to `R3.AC3`).
- `TraceID(roundID, item string) string`: when `item != ""`, `SHA("trace\x00" + roundID + "\x00" + item, 32)` (`R3.AC4`); else `SHA("trace\x00" + roundID, 32)` (`R3.AC5`).
- `RoundSpanID(roundID string) string`: `SHA("round.span\x00" + roundID, 16)`.
- `ItemSpanID(roundID, item string) string`: `SHA("factory.item\x00" + roundID + "\x00" + item, 16)`.
- `DerivedSpanID(source string, generation int, offset int64) string`: `SHA(fmt.Sprintf("span\x00%s\x00%d\x00%d", source, generation, offset), 16)` (`R3.AC7`).

### Cleaning a text (`R4`)

`Cleaner.Basic(text)` runs steps 1 to 3; `Cleaner.Clean(text, limit)` runs `Basic` then step 4 and returns `(cleaned string, truncated bool, origBytes int)` where `origBytes` is `len(redacted)` in UTF-8 bytes before truncation. Because Go's RE2 `regexp` has no lookarounds, boundary checks use explicit byte/rune scans that are strictly equivalent to Python's rules and linear-time guaranteed:

0. **UTF-8 normalization**: `strings.ToValidUTF8(text, "\ufffd")`.
1. **Paths** (`R4.AC8`, `R4.AC11` to `R4.AC13`), in exact order:
   1. Factory paths (`Factory`, `RealFactory`, trailing `/` stripped, excluding `""` and `"/"`, deduplicated, longest-first): exact match where `atPathStart(s, start)` holds and `end == len(s) || !isPathChar(s[end])` -> `"<factory>"`.
   2. Pi dash-encoded factory paths (same list, paths starting with `/`, `strings.ReplaceAll(p[1:], "/", "-")`): exact match where `start >= 2 && s[start-2:start] == "--"` and `end == len(s) || !isASCIIAlnum(s[end])` -> `"<factory>"` (`R4.AC12`).
   3. Claude Code dash-encoded factory paths (same list, every byte not in `[A-Za-z0-9-]` replaced by `'-'`): exact match where `start == 0 || !isASCIIAlnumOrHyphen(s[start-1])` and `end == len(s) || !isASCIIAlnum(s[end])` -> `"<factory>"` (`R4.AC12`).
   4. Home paths (`HOME`, `EvalSymlinks(HOME)`, trailing `/` stripped, non-empty, deduplicated, longest-first): exact match where `atPathStart(s, start)` holds and `end == len(s) || !isPathChar(s[end])` -> `"~"` (`R4.AC8`).
   5. User folders: regex `/(home|Users)/([^/\s"'` + "`" + `<>:;,|()\[\]{}]+)`, replacing only matches where `atPathStart(s, start)` holds -> `"/\1/<user>"` (`R4.AC11`).
   6. Dash-encoded user folders: regex `(--?)(home|Users)-([A-Za-z0-9._]+)`, replacing only matches where `start == 0 || !isDashLeftChar(s[start-1])` (`[A-Za-z0-9._]`) -> `"\1\2-<user>"` (`R4.AC13`).
   - `atPathStart(s, start)` walks `i` back while `i > 0 && isPathChar(s[i-1])` (`[A-Za-z0-9._-]`) and returns `false` iff `0 < i && i < start && s[i-1] == '/'` (refusing `/srv/home/x` while accepting `-I/home/bob/include`, `"/Users/bob"`, `file:///home/u/x`).
2. **Secrets** (`R4.AC3`, `R4.AC7`), each match replaced by `"[REDACTED]"`:
   1. PEM private key blocks: `(?s)-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY-----.*?(?:-----END (?:[A-Z0-9]+ )*PRIVATE KEY-----|\z)`.
   2. Key-value secrets (`redactKeyValues`): scan candidate keys (`[A-Za-z0-9_.-]+` not preceded by `[A-Za-z0-9]`). `IsSecretName(key)` returns `true` iff lowercased `key` contains `password`, `passwd`, `secret`, `authorization`, `api_key`, `apikey`, `api-key`, or `token` at an index not immediately followed by an ASCII letter `[a-z]` (so `access_token` and `GITHUB_TOKEN` match while `gen_ai.usage.input_tokens`, `max_tokens`, and `tokenizer` do not). When followed by optional `"`/`'`, `[ \t]*`, `=` or `:`, `[ \t]*`, replace a quoted value's interior (preserving quotes) or an unquoted value `(?:(?:Basic|Bearer|Token|Digest)[ \t]+)?(?:\[REDACTED\]|[^\s,;&"'})\]])+` (unless already `[REDACTED]`) with `[REDACTED]`.
   3. `Bearer` tokens: `(?i)\b(Bearer[ \t]+)[A-Za-z0-9._~+/=-]+` -> `${1}[REDACTED]`.
   4. Known token patterns: `gh[pousr]_[A-Za-z0-9]{20,}`, `github_pat_[A-Za-z0-9_]{20,}`, `sk-[A-Za-z0-9_-]{16,}` -> `"[REDACTED]"`.
   5. Configured `SecretValues` (header values and endpoint password of length `>= 8` runes, longest-first): `strings.ReplaceAll(s, v, "[REDACTED]")`.
   - Attribute values whose key satisfies `IsSecretName(key)` are replaced with `"[REDACTED]"` whenever the value is a string, slice, or map; numbers and booleans stay intact (`R4.AC3`).
3. **User names** (`R4.AC9`, `R4.AC10`, `R4.AC14`): collect trimmed values of `USER`, `LOGNAME`, and `OSUser()`, keeping names with rune length `>= 3`, deduplicated case-insensitively, sorted longest-first. Match case-insensitively on whole-word boundaries (adjacent runes before `start` and at `end` are not `unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'`). Skip replacement when `start > 0 && end < len(s)` and `s[start-1:end+1]` is literally `"<user>"`, `"<factory>"`, or `"[REDACTED]"`. Runs AFTER paths and secrets (`R4.AC14`, `R4.AC3`, `R4.AC7`).
4. **Size cap** (`R4.AC4` to `R4.AC6`, `R4.AC15` to `R4.AC18`):
   - `Caps = map[string]int{"gen_ai.tool.call.arguments": 4096, "gen_ai.tool.call.result": 4096, "factory.thinking": 2048}`, `MaxText = 65536`.
   - When `len(cleaned) > limit`, walk `n := limit` back while `n > 0 && !utf8.RuneStart(cleaned[n]) { n-- }` so `cleaned[:n]` is valid UTF-8 of at most `limit` bytes.
   - When any text on a span or log is cut, `TruncatedAttributes` strips any pre-existing `truncated` / `factory.attr.truncated_fields` / `factory.attr.<name>.original_bytes` keys and appends: `truncated = true` (`boolValue`), plus (when attributes were cut) `factory.attr.truncated_fields` (sorted `arrayValue` of `stringValue`) and `factory.attr.<name>.original_bytes` (`intValue` string of `origBytes` after redaction).

`Cleaner.Basic` also cleans every printed line of `factory telemetry` (`stdout`/`stderr`) and every detail written to `last.json` (`R4.AC7`, `NFR4`).

### OTLP JSON mapping and derived metrics (`R2`, `R5`)

All JSON serialization uses `MarshalJSONNoEscape` (`json.NewEncoder` with `SetEscapeHTML(false)`), so `<factory>` and `<user>` are never escaped to `\u003c`/`\u003e` on the wire.

- **Resource** (`buildResource`), one map where later steps replace earlier keys:
  1. `service.name` = `"walden-agentic-factory"` (computed, not cleaned);
  2. Detected attributes (computed, not cleaned): `service.version` = `cfg.Version`, `telemetry.sdk.name` = `"walden-agentic-factory"`, `telemetry.sdk.language` = `"go"` (`R2.AC13`), `telemetry.sdk.version` = `cfg.Version`, `deployment.environment.name` = `"local"` (only when `OTEL_RESOURCE_ATTRIBUTES` sets neither `deployment.environment.name` nor `deployment.environment`, `R2.AC14`), `os.type` = lowercased `cfg.OS` (`R2.AC15`), `host.arch` = mapped `cfg.Arch` (`amd64` -> `amd64`, `x86_64` -> `amd64`, `arm64` -> `arm64`, `aarch64` -> `arm64`, `386`/`i386`/`i686`/`x86` -> `x86`, `arm`/`armv7l` -> `arm32`, `ppc64`/`ppc64le` -> `ppc64`, `s390x` -> `s390x`, `R2.AC15`), `factory.base_commit` from `state/origin`'s `product-commit:` line matching `^[0-9a-fA-F]{7,40}$` (`R2.AC16`);
  3. Each `(k, v)` of `OTEL_RESOURCE_ATTRIBUTES` in order (cleaned, secret-key checked; overrides step 1 and step 2, `R2.AC10`, `R2.AC17`);
  4. `service.name` = trimmed `OTEL_SERVICE_NAME` when non-empty (cleaned, overrides step 3, `R2.AC9`, `R2.AC10`);
  5. `factory.round.id` = `cfg.RoundID` (computed, never overridden, `R2.AC11`) and `factory.round.name` = `cfg.RoundName` when non-empty (cleaned).
- **Scope**: `{"name": "walden-agentic-factory"}`.
- **Spool span placement (`PlaceSpoolSpan`, `R3.AC9`)**: sets `factory.scope` to `"item"` when `rec.Item != ""` else `"round"`; if `!rec.NamesParent`, sets `rec.ParentSpanID` to `ItemSpanID(rid, rec.Item)` or `RoundSpanID(rid)`.
- **Span (`ToSpan`)**: `traceId`, `spanId` (`rec.SpanID` or `DerivedSpanID("events.jsonl", gen, offset)`), optional `parentSpanId`, cleaned `name`, `kind: 1`, `startTimeUnixNano`, `endTimeUnixNano`, `status` (`ok` -> `{"code":1}`, `error` -> `{"code":2,"message":...}`, else `{}`), `attributes` (with `content` merged over `attrs` in `full` mode, plus `TruncatedAttributes`), optional `links` (`R3.AC10`).
- **Log (`ToLog`)**: `timeUnixNano`, `observedTimeUnixNano` (same), `severityText` (`WARNING` -> `WARN`), `severityNumber` (1/5/9/13/17/21), `body: {"stringValue": ...}`, `attributes`, `traceId`, optional `spanId`.
- **Metric (`ToMetric`, `R5.AC4`)**: single-point `gauge` with `timeUnixNano`, `asInt` (JSON string when integer in `int64`) or `asDouble`, `attributes`, cleaned `name` and optional `unit`.
- **Derived metrics (`DerivedMetrics`, `R5.AC11` to `R5.AC13`)**:
  - `LockBounds = []float64{0.1, 1, 5, 15, 30, 60, 120, 300, 600, 900, 1800, 3600}`.
  - From `lock.run` spans: `factory.lock.wait.duration` (unit `"s"`, `wait_ms / 1000.0`) and `factory.lock.held.duration` (unit `"s"`, `hold_ms / 1000.0` when present), delta histograms (`aggregationTemporality: 1`) grouped by `lock.resource`, `lock.outcome`, `factory.item.id` (when set), `agent.name` (when set).
  - From `factory.git.commit` logs: `factory.code.lines_added` (`"{line}"`), `factory.code.lines_deleted` (`"{line}"`), `factory.code.files_changed` (`"{file}"`), monotonic delta sums (`aggregationTemporality: 1`, `isMonotonic: true`, `asInt`) grouped by `factory.item.id` (when set), `agent.name` (when set).
  - `pointTimes(series, name, attrs, group)`: series key matches Python (`name + " " + canonicalJSON(attrMap)`). `start` = `series[key]` if present else earliest observation start; `end` = `max(latest observation end, start + 1_000_000)` (1 ms minimum interval). A copy of `cursors.Series` is passed into `DerivedMetrics` and committed to `cursors.Series` ONLY after every HTTP request of the batch returns 2xx (`R5.AC13`).
- **Reusable response metric helpers for item S**: `internal/telemetry` also exports `HistogramMetric`, `SumMetric`, `ResponseMetrics` (`gen_ai.client.token.usage` with `TokenBounds`, `gen_ai.client.operation.duration` with `DurationBounds`, and `factory.cost.usd` with `asDouble`), and `TokenBounds`/`DurationBounds` so S does not duplicate metric aggregation or OTLP schemas.

### An export cycle and pluggable `Source` registry (`R5`, `R6`, `R7`, `C4`, `C5`)

```go
type Source interface {
	Name() string
	Order() int // deterministic order: L=10 (phase history/metrics), H=15 (if event-log hooks), S=20 (sessions)
	Export(ctx context.Context, pass *ExportContext, final bool) error
}

func RegisterSource(s Source)
```

`ExportPass(ctx context.Context, factoryDir string, final bool, opts Options) error`:
1. `ReadSettings` + `DisabledReason`: if disabled, return `nil` immediately without touching `state/telemetry/` (`R1.AC1`, `R1.AC2`).
2. `NewConfig`; `EnsureState` (failure returns a `StateError` formatted as `cannot write state/telemetry: <reason>`, `R7.AC11`).
3. Call `opts.BeforeLock` if non-nil, acquire exclusive `flock` on `state/telemetry/export.lock` (`R6.AC5`), call `opts.AfterLock` if non-nil; defer unlock/close.
4. Run `exportLocked(ctx, cfg, final, opts)`, write `last.json` via `WriteLast` (with cleaned detail `"ok"` or the failure detail), and return the error (or `nil`).
5. Inside `exportLocked`:
   - If `cfg.EndpointError != ""`, fail immediately with `cfg.EndpointError` (`R7.AC2`, `R7.AC3`).
   - `cursors := LoadCursors(stateDir, true)` (unparsable file renamed to `cursors.json.bad`, `R6.AC4`). Ensure valid `Tree` and `Series`.
   - If `final && !cursors.Tree.Final`: set `cursors.Tree.Final = true` and `SaveCursors` (`R7.AC14`). Set `final = cursors.Tree.Final`.
   - Run `exportSpool` on `state/telemetry/events.jsonl`:
     - Missing spool -> succeed with nothing sent (`R5.AC8`).
     - `size < entry.Offset` -> reset `entry.Offset = 0`, `entry.Generation++` (`R5.AC9`; persisted only after first 2xx batch, or immediately if the new file has no complete lines).
     - Loop `ReadBatch(spoolPath, entry.Offset)`: complete `\n`-terminated lines only (`R5.AC6`), up to `BatchRecords = 500` lines or `BatchBytes = 4 MiB`, always taking at least the first complete line (`R5.AC10`).
     - Parse lines (`ParseLine`), skip invalid lines (`R5.AC7`), build `traces`/`logs`/`metrics` + `DerivedMetrics` on a working copy of `cursors.Series`.
     - `Post` each non-empty signal in order `traces`, `logs`, `metrics`. On any failure, return immediately leaving `cursors.json` untouched (`R6.AC2`).
     - On all 2xx: `WidenTree` with span extents, adopt updated `Series`, set `entry.Offset = batchEnd`, and `SaveCursors` (`R6.AC1`).
   - Run each `Source` in `Order()` ascending (`opts.Sources` if non-nil, else globally registered sources). On any error, return immediately.
   - If `final`: call `ExportRoots` (`R7.AC13`):
     - If `!cursors.Tree.RootsSent`: build one `factory.item` span per sorted non-empty item key in `Tree.Extents` (`span_id = ItemSpanID`, `attrs = {"factory.item.id": item, "factory.scope": "item"}`, `links = [{"trace_id": TraceID(rid, ""), "span_id": RoundSpanID(rid)}]`) and one `factory.round` span (`span_id = RoundSpanID`, `attrs = {"factory.scope": "round"}`, extent = `Tree.Round` or `[now, now]`). Post traces; on 2xx set `RootsSent = true` and `SaveCursors`.
     - Clear `cursors.Tree.Final = false` and `SaveCursors` (`R7.AC14`).

### Spool vs `board/events.jsonl` boundary (`C5`, `design-go-runtime.md` §12)

- **What X decides**: `internal/telemetry` keeps the spool source (`state/telemetry/events.jsonl`, spool record version 1, derived lock/code metrics) fully implemented and active, AND exposes `RegisterSource` / `Source` so event-log sources participate in the same `ExportPass` and `cursors.json`. This guarantees 0.6.0 spool parity for all five existing Go commands (`internal/spool`) and for item D's parity proof on a recorded 0.6.0 spool.
- **What X leaves to H (`script-event-hooks`)**: whether command records (`lock.run`, `lock.incident`, `walden.approve`, `delivery.preflight`, `operator.notify`, `agent.lifecycle`, `round.closed`) stay in `state/telemetry/events.jsonl` (Option H1: replace only `telemetry.py --emit` in `factory close` with `internal/spool.EmitLog`, keeping `factory lock`/`preflight`/`notify`/`close` free of `state/events.lock` and `board/events.jsonl` writes) or migrate some or all of them to `board/events.jsonl` via a registered `Source` at `Order: 15` (Option H2). Either choice leaves OTLP collector output byte-for-byte identical.

### Transport (`R2`)

`Post(ctx context.Context, signal string, payload any, cfg *Config) string`:
- Marshals `payload` with `MarshalJSONNoEscape` (compact JSON, no HTML escaping).
- When `cfg.Gzip` is true, compresses with `gzip.NewWriter` (`w.ModTime = time.Unix(0, 0)`) and sets `Content-Encoding: gzip` (`R2.AC5`); otherwise sends uncompressed without `Content-Encoding` (`R2.AC6`).
- Sets `Content-Type: application/json`, applies `cfg.Headers` in order (`R2.AC7`), and adds `Authorization: Basic ...` from `cfg.BasicAuth` only when no configured header matches `authorization` case-insensitively.
- Uses `cfg.HTTPClient` (defaulting to an `http.Client{Timeout: time.Duration(cfg.TimeoutMS) * time.Millisecond, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}`).
- Drains up to 65536 bytes of `resp.Body` and closes it.
- Returns `""` on `200 <= StatusCode < 300`, `fmt.Sprintf("%s: HTTP %d", signal, StatusCode)` on non-2xx, `fmt.Sprintf("%s: timed out after %d ms", signal, cfg.TimeoutMS)` on timeout (`context.DeadlineExceeded` / `net.Error.Timeout()`), or `fmt.Sprintf("%s: %s", signal, sanitizedNetErr)` on transport failure (extracting root `syscall.Errno` / `url.Error.Err` without ever echoing URLs, headers, or bodies, `R4.AC7`, `R7.AC3`).

### Command line (`internal/cli/telemetry.go`, `R7`)

Registered in `internal/cli/telemetry.go#init()` via item M's `register(...)` with no `Order` / `HelpOrder` (so `factory --help`, `factory telemetry --help`, and `factory help assistant` include them automatically while leaving all 0.6.0 golden files and agent role help outputs unchanged, `R7.AC17`):

- **`factory telemetry export [--final] [--factory <folder>]`** (`Roles: []string{assistant}`, `Example: "factory telemetry export"`, `Args: [2]int{0, 0}`):
  - Does not call `c.caller` or Herdr and does not require `team.tsv` (`R7.AC16`).
  - Calls `telemetry.ExportPass(context.Background(), c.Factory, final, opts)` wiring `Now: c.Env.Now`, `Zone: c.Env.Zone`.
  - On `nil`: exit 0 (`R7.AC1`). On error: return `Refuse("telemetry: %s", cleanedDetail)` so `cli.Main` prints that single cleaned line to `c.Env.Stderr` and exits 1 with no stack trace (`R7.AC2`, `R7.AC3`, `R7.AC11`).
- **`factory telemetry status [--factory <folder>]`** (`Roles: []string{assistant}`, `Example: "factory telemetry status"`, `Args: [2]int{0, 0}`):
  - Does not call `c.caller` or Herdr and does not require `team.tsv` (`R7.AC16`).
  - Calls `telemetry.FormatStatus(c.Env.Stdout, c.Factory, opts)` strictly read-only (`R1.AC2`, `R1.AC4`, `R7.AC10`).
  - When disabled: writes `telemetry: disabled (<reason>)\n` and exits 0.
  - When enabled: writes the 6 lines (`telemetry: enabled`, `endpoint: ...`, `capture: metadata|full`, `daemon: running (pid N) | not running`, `pending: events.jsonl N bytes`, `last export: YYYY-MM-DD HH:MM:SS ok | failed (...) | never`) cleaned through `Cleaner.Basic` and exits 0.
- Help (`--help`, `-h`) on `factory telemetry`, `factory telemetry export`, and `factory telemetry status` is handled by `internal/cli/cli.go` before `Run` (exits 0, stdout usage, empty stderr, zero filesystem side effects, `R7.AC15`). Unknown subcommands, missing subcommand (`factory telemetry`), unknown flags, and unexpected arguments exit 2 with usage on stderr via `cli.Main` (`R7.AC12`).

### Documentation (`R8`)

`references/running.md` section 11 already satisfies `R8.AC1` through `R8.AC5`. X leaves `references/running.md` untouched (so `tests/lint.sh` stays green while Python scripts remain); item D (`otel-docs-and-integration-tests`) updates section 11 to name `bin/factory telemetry` and `go` while preserving every criterion of `R8`.

### Test harness (`internal/telemetry/telemetrytest`)

`telemetrytest.NewCollector(t)` starts an `httptest.NewServer` on `127.0.0.1` (OS-chosen port, closed via `t.Cleanup`). For every `POST`:
1. Reads headers and raw body, gunzips when `Content-Encoding: gzip`, parses JSON, and appends a `RecordedRequest{Method, Path, Query, Headers, RawBody, Body}` under a mutex BEFORE blocking or answering (matching `tests/mock-collector.py`, so 503 and timed-out requests are observable, `R2.AC8`, `R3.AC7`).
2. Signals `OnRequest` / `Started` channel if configured, and waits on `Release` channel (or `r.Context().Done()`) when configured to block, giving deterministic, zero-sleep proofs for `R2.AC8` and `R6.AC5`.
3. Answers with the next queued status code (default `200`).

Helpers (`Spans()`, `Logs()`, `Metrics()`, `ResourceAttrs()`, `AttrMap()`) inspect received payloads directly in Go tests without parsing stdout.

## Options Considered

1. **Chosen: `skill.Version()` (embedded `SKILL.md`) over a second hard-coded Go `const Version`.** `skill.go` already uses `//go:embed SKILL.md` so the version is compiled into `bin/factory` and works without `SKILL.md` in any factory folder, with zero risk of drift between `SKILL.md`, `factory version`, `log.opened`, and OTLP `service.version`. Rejected: duplicating a manual constant in `internal/telemetry` adds a second edit site for every release and offers no benefit over `//go:embed`.
2. **Chosen: subcommands `factory telemetry export [--final]` and `factory telemetry status` over mode flags `factory telemetry --once|--final|--status`.** Matches `factory agents`, `factory worktree`, and `factory log verify`, avoids mutually-exclusive flag combinations in Go's `flag.FlagSet`, and lets item L register `telemetry daemon` and `telemetry stop` in `internal/cli/telemetry_daemon.go` via M's `register(...)` without editing `internal/cli/telemetry.go`.
3. **Chosen: pluggable `Source` registry with `Order()` (`L=10`, `H=15`, `S=20`) over hard-coding S/L/H calls inside `export.go`.** Lets X ship and test completely standalone without importing S, L, or H, guarantees `L` updates phase history before `S` reads it, and lets tests substitute fake sources cleanly.
4. **Chosen: `math/big.Rat` for `ParseTimeNano` and raw `json.Number` integer/decimal classification over `float64`.** `float64` has only 53 bits of significand (15 to 17 decimal digits), which loses nanosecond precision on 19-digit Unix nanosecond timestamps (`1764843000.123456789`). `math/big.Rat` is in the Go standard library and matches Python's `Decimal` to the nanosecond.
5. **Chosen: explicit byte/rune boundary scanners in `Cleaner` over regex lookarounds.** Go's RE2 forbids `(?<!...)` and `(?![...])`. Hand-written scanners for `atPathStart`, `IsSecretName`, `redactKeyValues`, and whole-word user names are linear-time, exact 1:1 equivalents of `scripts/telemetry_clean.py`, and simpler to audit.
6. **Chosen: `json.NewEncoder` with `SetEscapeHTML(false)` over `json.Marshal`.** `json.Marshal` escapes `<` and `>` to `\u003c` and `\u003e`, which would corrupt `<factory>` and `<user>` placeholders on the wire. `SetEscapeHTML(false)` matches Python's `json.dumps(..., ensure_ascii=False)`.
7. **Chosen: reusable `internal/telemetry/telemetrytest.Collector` (`httptest.NewServer`) over shelling out to `tests/mock-collector.py`.** Runs in-process in milliseconds with zero subprocesses, supports channel-based synchronization (`Started`/`Release`) with zero sleeps, and stays usable after item E removes legacy test scripts.
8. **Chosen: keep spool source active and leave H's command-record storage open (Option H1 vs H2) rather than forcing a decision in X.** Preserves all 5 existing Go spool writers (`internal/spool`), supports item D's parity proof on a recorded 0.6.0 spool, and lets H choose cleanly during its own design.

## Simplicity And Elegance Review

- One package `internal/telemetry` with 8 short, single-purpose files (mirroring the proven decomposition of `scripts/telemetry_*.py`), zero external dependencies, and one CLI registration file `internal/cli/telemetry.go` that touches zero existing files.
- Reuses `skill.Version()` for version, `internal/round.Folder.Setting` for `factory.env`, `internal/view.MachineZone` for local status timestamps, and M's `register(...)` for CLI wiring, with zero duplicated parsers or registries.
- No global mutable cleaner state (unlike Python's `_CLEANER[:] = [self.cleaner]`): `Cleaner` lives on `Config` and is passed explicitly, making parallel Go tests race-free under `go test -race`.
- Not added: backoff retries, spool rotation, protobuf/gRPC, extra env vars, or daemon lifecycle (owned by L).

## Failure Modes And Tradeoffs

- **Permanent 4xx rejection by collector (400, 413)**: cursor stays put and export fails until the operator acts; out of scope by requirements. Batch limits (500 records / 4 MiB) keep payloads below typical collector limits.
- **Partial cycle failure (traces 200, logs 503)**: cursor does not advance, so the next cycle resends traces with identical derived `spanId`s (`NFR3`).
- **Spool replaced by a longer file**: size >= offset skips the first `offset` bytes of the new file. Accepted; writers only append.
- **Slow trickling collector**: `http.Client.Timeout` bounds the entire request (stronger than Python's per-socket `urlopen` timeout).
- **Disk full or unwritable `state/telemetry`**: `WriteWhole` removes its temp file and leaves the old `cursors.json` untouched; `ExportPass` returns a `StateError` formatted as `telemetry: cannot write state/telemetry: <reason>` without exposing absolute paths (`R7.AC11`, `NFR4`, `NFR5`).
- **macOS `CGO_ENABLED=0` and `os/user.Current()`**: on Linux `CGO_ENABLED=0`, `os/user.Current()` reads `/etc/passwd` cleanly; on macOS `CGO_ENABLED=0`, `/etc/passwd` omits standard OpenDirectory local users, so `os/user.Current()` falls back to `""` and `Cleaner` relies on `USER` and `LOGNAME` (which macOS shells and Herdr always set). `Options.OSUser` still verifies OS-user redaction deterministically on every platform in Go unit tests.
- **Over-redaction / under-redaction**: matches 0.6.0 exactly (`token` not followed by letter redacts `token_type` while sparing `input_tokens`; numeric/boolean secret-named attributes stay unredacted; header values < 8 runes are not searched in bodies; `--home-dir` flags match dash-encoded user-folder syntax and rewrite to `--home-<user>`; common-word usernames like `root` or `runner` rewrite to `<user>`).
- **Go proxy variables**: `http.DefaultTransport` honors `HTTP_PROXY`/`HTTPS_PROXY`/`NO_PROXY`; tests use `httptest.NewServer` on `127.0.0.1` with a direct transport or `NO_PROXY=127.0.0.1` so host proxy settings never intercept loopback requests.
- **Real-host vs injected `os.type`/`host.arch` (`R2.AC15`)**: CLI and binary tests observe the real host's `runtime.GOOS`/`runtime.GOARCH` (`linux/amd64` locally, `darwin/arm64` in CI); unit tests also inject `Options.OS`/`Options.Arch` to exercise every row of `hostArchMap` without adding any environment variable (`C2`).
- **`service.version` distinguishes releases, not intermediate commits**: matches 0.6.0 (`factory.base_commit` records the product's commit from `state/origin`).

## Verification Plan

All 85 acceptance criteria are proven in Go tests (fast, deterministic, offline, zero whole-second sleeps, `-race`-clean) plus repository gates:

- **Package unit & integration tests (`internal/telemetry/*_test.go`)**: dedicated tests named `TestTelemetry_R<n>_AC<m>_<ShortName>` covering settings (`R1`), OTLP transport & resource (`R2`), deterministic IDs/scope/links (`R3`), capture/redaction/caps (`R4`), spool parsing/batching/derived metrics/series continuity (`R5`), cursor atomicity/recovery/locking (`R6`), export/final/status/errors (`R7`), and `references/running.md` documentation checks (`R8`). Expected values are independent hand-worked literals and independent SHA-256 computations, never computed by the code under test.
- **CLI & compiled-binary tests (`internal/cli/telemetry_test.go`)**: exercises `cli.Main` for `telemetry export`, `telemetry export --final`, `telemetry status`, `--help`/`-h`, exit-2 errors, `--factory`, role/caller isolation without Herdr or `team.tsv`, and `factory --help` / `factory help <role>`; plus an end-to-end test that compiles `./cmd/factory` into `t.TempDir()` and runs it inside an isolated factory folder without `SKILL.md` against `telemetrytest.Collector` (`R2.AC12`, `R2.AC13`, `R7.AC13` to `R7.AC17`).
- **Repository checks**: `gofmt -l .` empty, `go vet ./...`, `GOOS=darwin go build -o /dev/null ./cmd/factory`, stdlib-only check (`go.mod` has no `require`), `bash tests/lint.sh`, and existing `bash tests/telemetry.test.sh` unchanged and passing (full `tests/run.sh` runs at integration per `PLAN.md`).
- **No characterization proofs needed**: X adds new files (`internal/telemetry/*`, `internal/cli/telemetry.go`) and modifies no existing Go or Python symbols; M's `internal/cli/register_test.go` and `internal/cli/help_test.go` already guard all existing 0.6.0 CLI contracts.

### Testability Matrix

Mode: **review of the drafted design**. Language and toolchain: **Go 1.22** (`go.mod`, toolchain Go 1.26, stdlib only). Footprint: `internal/telemetry/{config,id,clean,record,otlp,transport,state,export}.go` (new), `internal/telemetry/telemetrytest/collector.go` (new), `internal/cli/telemetry.go` (new), `internal/cli/commands.go#register` (existing, read), `skill.go#Version` (existing, read), `internal/round/round.go#Setting` (existing, read), `internal/view` (`MachineZone`, existing, read), `references/running.md` (section 11, existing, read), `SKILL.md` (front matter, existing, read).

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | unset endpoint; spool records; collector listening; `export` and `export --final` | exit status; `collector.Requests()` | `0`; `0` requests | example | inner loop | none |
| `R1.AC2` | unset endpoint; `export`, `export --final`, `status` (with existing and absent `state/telemetry/`) | recursive directory snapshot before/after | byte-identical; absent stays absent | example | inner loop | none |
| `R1.AC4` | unset endpoint; `telemetry status` | exit status; stdout; stderr | `0`; line containing `disabled`; empty stderr | example | inner loop | none |
| `R1.AC5` | collector endpoint + `OTEL_SDK_DISABLED=TRUE`; spool records; `export` | exit status; `collector.Requests()` | `0`; `0` requests | example | inner loop | none |
| `R1.AC6` | `factory.env` -> collector1, env -> collector2; then env `ENDPOINT=""` over `factory.env` | requests on collector1 and collector2 | only collector2 receives; then `0` requests | example | inner loop | none |
| `R1.AC7` | env unset, `factory.env` -> collector; `export` | `collector.Requests()` | records received at `factory.env` collector | example | inner loop | none |
| `R2.AC1` | span records in spool; `export` | request method, path, `Content-Type`, JSON body | `POST /v1/traces`, `application/json`, `resourceSpans` | example | inner loop | none |
| `R2.AC2` | log records in spool; `export` | request path, JSON body | `POST /v1/logs`, `resourceLogs` | example | inner loop | none |
| `R2.AC3` | metric records in spool; `export` | request path, JSON body | `POST /v1/metrics`, `resourceMetrics` | example | inner loop | none |
| `R2.AC4` | endpoints `http://127.0.0.1:<p>/` and `…/otlp` | request path | `/v1/traces` and `/otlp/v1/traces` | example | inner loop | none |
| `R2.AC5` | compression unset, then `gzip` | `Content-Encoding` header; gunzipped body | `gzip`; valid OTLP JSON | example | inner loop | none |
| `R2.AC6` | `OTEL_EXPORTER_OTLP_COMPRESSION=none` | `Content-Encoding` header; raw body | header absent; raw JSON parses | example | inner loop | none |
| `R2.AC7` | `OTEL_EXPORTER_OTLP_HEADERS=x-one=a%20b,x-two=c` + Basic auth URL | request headers; resource `service.name` | `x-one: a b`, `x-two: c`, Basic auth; `service.name` intact | example | inner loop | none |
| `R2.AC8` | collector blocks on `Release` channel; timeout `50` ms; also unset/`0`/`abc` config check | exit status; stderr; `collector.Requests()`; `Config.TimeoutMS` | `1`; `traces` + `timed out`; 1 request logged; default `10000` | example | inner loop | controllability (network delay): closed by `telemetrytest.Collector` `Release` channel + `Config.TimeoutMS` |
| `R2.AC9` | with `OTEL_SERVICE_NAME=custom` and without | resource `service.name` | `custom`; `walden-agentic-factory` | example | inner loop | none |
| `R2.AC10` | `OTEL_RESOURCE_ATTRIBUTES=deployment.environment=test,team=a%2Cb,service.name=ignored` + `OTEL_SERVICE_NAME=chosen` | resource attributes | `test`, `a,b`, single `service.name=chosen` | example | inner loop | none |
| `R2.AC11` | export with and without `ROUND` in `factory.env` | resource `factory.round.id` and `factory.round.name` | independent SHA-256 of real path + `ROUND`; name present/absent | example | inner loop | none |
| `R2.AC12` | compiled `bin/factory` run in isolated `t.TempDir()` factory without `SKILL.md` | resource `service.version` | `metadata.version` parsed independently from repo `SKILL.md` | end-to-end | inner loop | observability (no `SKILL.md` in factory): closed by compiled-binary test in `t.TempDir()` |
| `R2.AC13` | export | resource `telemetry.sdk.*` | `walden-agentic-factory`, `go`, version from `SKILL.md` | example | inner loop | none |
| `R2.AC14` | no attrs; `deployment.environment.name=staging`; `deployment.environment=test` | resource attributes | `local`; `staging`; `test` with no `.name` | example | inner loop | none |
| `R2.AC15` | real host export + unit tests with `Options.OS`/`Options.Arch` | resource `os.type`, `host.arch` | host OS/arch + all `hostArchMap` rows (`amd64`, `arm64`, `x86`, `arm32`, `ppc64`, `s390x`) | example | inner loop | controllability (single host OS/arch): closed by `Options.OS`/`Options.Arch` seam |
| `R2.AC16` | `state/origin` with `product-commit: e2e6cd9, with changes`; `not a repository`; missing file | resource `factory.base_commit`; exit status | `e2e6cd9`; absent; absent and `0` | example | inner loop | none |
| `R2.AC17` | `OTEL_RESOURCE_ATTRIBUTES=service.version=9.9.9,os.type=plan9` | resource attributes | `9.9.9`, `plan9`; other defaults intact | example | inner loop | none |
| `R3.AC1` | export via real factory path and symlink to it | `factory.round.id` | equal, matching independent SHA-256 | example | inner loop | none |
| `R3.AC2` | two factories with same `ROUND` | `factory.round.id` | different | example | inner loop | none |
| `R3.AC3` | factory in distinctively named folder | `factory.round.id` | `^[0-9a-f]{16}$`; folder name absent | example | inner loop | none |
| `R3.AC4` | two runs for item `A`, one for item `B` | `traceId` | equal for `A`, distinct for `B` | example | inner loop | none |
| `R3.AC5` | two runs without item | `traceId` | equal; distinct from item `traceId`s | example | inner loop | none |
| `R3.AC6` | all generated `traceId` and `spanId` values across test inputs (including all-zero hash edge) | ID strings | `^[0-9a-f]{32}$` / `^[0-9a-f]{16}$`, never all zero | property | inner loop | none |
| `R3.AC7` | collector 503 on pass 1, 200 on pass 2 | `spanId`s in both recorded requests | equal lists | example | inner loop | none |
| `R3.AC8` | spool spans with valid `span_id`/`parent_span_id`, and with `"parent_span_id":"xyz"` | `spanId`, `parentSpanId` | valid values preserved; `"xyz"` yields absent `parentSpanId` | example | inner loop | none |
| `R3.AC9` | spool spans for item `A` and for round, omitting `parent_span_id` | `parentSpanId`, `factory.scope` | `item_span_id`/`item` and `round_span_id`/`round` | example | inner loop | none |
| `R3.AC10` | spool span with one valid link and invalid links (short hex, all-zero, wrong type) | span `links` | single valid `{"traceId","spanId"}` | example | inner loop | none |
| `R4.AC1` | marked content with `metadata`, unset, `verbose` | all raw bodies | marker absent | example | inner loop | none |
| `R4.AC2` | marked content with `FACTORY_OTEL_CAPTURE=full` | span/log attributes | marker present | example | inner loop | none |
| `R4.AC3` | all secret kinds (Bearer, `ghp_`, `github_pat_`, `sk-`, PKCS#8 + RSA PEM, quoted/JSON/env key-values, secret-named attr, user-in-token, `redacted` user) + `input_tokens=1500` | raw bodies and attributes | secrets replaced with `[REDACTED]`; `input_tokens` intact; `[REDACTED]` preserved when user=`redacted` | example | inner loop | none |
| `R4.AC4` | 70000-byte ASCII attr; multi-byte `€` attr crossing 65536 | attribute UTF-8 bytes | `<= 65536`; `utf8.ValidString` true | example | inner loop | none |
| `R4.AC5` | cut span and uncut span | `truncated` attribute | `boolValue: true`; absent on uncut | example | inner loop | none |
| `R4.AC6` | 65519 `a` + space + 40-char `ghp_` token crossing 65536 + tail | raw body and attributes | token absent; `[REDACTED]` present; `truncated=true` | example | inner loop | none |
| `R4.AC7` | header marker >= 8 chars (plus user-in-header) and endpoint password; `export` and `status` | bodies, stdout/stderr, files in `state/telemetry/` (except spool) | marker only in HTTP headers; absent from bodies, outputs, state files | example | inner loop | none |
| `R4.AC8` | attrs with `<factory>/wt/repo/x` and `$HOME/.config/x` | attribute values; raw bodies | `<factory>/wt/repo/x`, `~/.config/x`; raw paths absent | example | inner loop | none |
| `R4.AC9` | `Options.LookupEnv`/`Options.OSUser` with `zqxuser`, OS user, and `user`/`factory`/`redacted` | attribute values; raw bodies | whole words -> `<user>`; `zqxusers` intact; `<user>`/`<factory>`/`[REDACTED]` intact; `<User>` -> `<<user>>` | example | inner loop | controllability (OS user): closed by `Options.LookupEnv` + `Options.OSUser` seam |
| `R4.AC10` | `USER=qz`, `LOGNAME=qz`, `OSUser=qz`; attrs `qz said`, `/home/qz/x` | attribute values | `qz said`; `/home/<user>/x` | example | inner loop | controllability (OS user): closed by `Options.OSUser` seam |
| `R4.AC11` | `/home/someone/x`, `/Users/Some.One/y`, `"/Users/bob"`, `/srv/home/x`, `/home/`, `$HOME/z`, `-I/home/someone/include` | attribute values | expected replacements; `/srv/home/x` and `/home/` unchanged | example | inner loop | none |
| `R4.AC12` | pi (`--...--`) and Claude Code (`-...-wt-repo-x`) dash-encoded real factory path | attribute values; raw bodies | `--<factory>--`, `<factory>-wt-repo-x`; raw encoded forms absent | example | inner loop | none |
| `R4.AC13` | `/s/--Users-alice-dev-x--/f.jsonl`, `projects/-home-bob-dev-x`, `make-home-page` | attribute values | `<user>` in both dash paths; `make-home-page` unchanged | example | inner loop | none |
| `R4.AC14` | `HOME=<tmp>/zqhome`, `USER=zqhome`, `LOGNAME=factory` with `$HOME/x` and `<factory>` | attribute values | `~/x` and `<factory>`, no `<user>` | example | inner loop | controllability (env/OS user): closed by `Options.LookupEnv` + `Options.OSUser` seam |
| `R4.AC15` | `full`; 5000-byte `gen_ai.tool.call.result`, multi-byte `gen_ai.tool.call.arguments` crossing 4096, 4000-byte result | attribute bytes | `<= 4096`, valid UTF-8, exact prefix; 4000 whole | example | inner loop | none |
| `R4.AC16` | `full`; 3000-byte and 2000-byte `factory.thinking`; 5000-byte `factory.prompt` | attribute bytes | `<= 2048`; 2000 whole; 5000 whole | example | inner loop | none |
| `R4.AC17` | `full`; span with 5000-byte result + 100-byte args; uncut span | `factory.attr.truncated_fields`, `truncated` | `["gen_ai.tool.call.result"]`, `true`; neither on uncut | example | inner loop | none |
| `R4.AC18` | same span + 70000-byte `big` attr | `factory.attr.*.original_bytes` | `intValue: "5000"`, none for args; `"70000"` for `big` | example | inner loop | none |
| `R5.AC1` | 3 spool lines, `export`, 3 more lines, `export` | received span names per pass | pass 2 sends only the 3 new records | example | inner loop | none |
| `R5.AC2` | span with 9-decimal times, typed attrs, `status: error` + `status_message`, and `status: ok` | OTLP span fields | exact `startTimeUnixNano`/`endTimeUnixNano`, attrs, `status.code` 2 and 1 | example | inner loop | none |
| `R5.AC3` | logs of item `A` (`WARN`), `WARNING`, and omitted severity | OTLP log fields | `WARN`/13, `WARN`/13, `INFO`/9, body, attrs, `traceId` | example | inner loop | none |
| `R5.AC4` | gauge record `factory.items` value 3 unit `{item}` and float value | OTLP gauge data point | `asInt: "3"` / `asDouble`, unit, time, attrs | example | inner loop | none |
| `R5.AC5` | attrs string, int, float, bool, null, slice/object, int64-overflow | OTLP attribute value keys | `stringValue`, `intValue` string, `doubleValue`, `boolValue`, null dropped | example | inner loop | none |
| `R5.AC6` | trailing spool line without `\n`, `export`, then append `\n`, `export` | received records; cursor offset | partial held back, then sent once | example | inner loop | none |
| `R5.AC7` | valid, malformed JSON, unknown kind, `v: 2`, `end < start`, valid | received records; second pass | only 2 valid records sent; 0 on pass 2 | example | inner loop | none |
| `R5.AC8` | enabled factory, missing spool; `export` | exit status; `collector.Requests()` | `0`; `0` requests | example | inner loop | none |
| `R5.AC9` | export spool, replace with shorter spool, `export` | received records; `cursors.json` generation | new records sent; `generation` incremented | example | inner loop | none |
| `R5.AC10` | 2000 spool span records; `export` | span count; `/v1/traces` request count | `2000` spans; `> 1` requests (4 batches of 500) | example | inner loop | none |
| `R5.AC11` | 2 `lock.run` spans with `hold_ms` + 1 without `hold_ms` | `/v1/metrics` delta histograms | `factory.lock.wait.duration` count 3, `factory.lock.held.duration` count 2, `LockBounds`, sums, attrs | example | inner loop | none |
| `R5.AC12` | 2 `factory.git.commit` logs for item `A` | `/v1/metrics` monotonic delta sums | `factory.code.lines_added`, `_deleted`, `files_changed` with summed `asInt` and `factory.item.id=A` | example | inner loop | none |
| `R5.AC13` | 503 failure then 2 accepted batches for same lock series | `cursors.json["series"]`; point timestamps | unchanged on 503; point 2 `startTimeUnixNano ==` point 1 `timeUnixNano`, `time > start` | example | inner loop | none |
| `R6.AC1` | successful `export` | `cursors.json` offset | equals spool byte size | example | inner loop | none |
| `R6.AC2` | 503 collector, closed port, then 200 collector | `cursors.json` offset; resent records | offset unchanged on failure; identical records delivered on 200 | example | inner loop | none |
| `R6.AC3` | second `export` with no new lines | `collector.Requests()` | `0` new requests | example | inner loop | none |
| `R6.AC4` | `cursors.json` = `not json`; `export` | exit; requests; `cursors.json.bad`; new `cursors.json` | `0`; all records sent; `.bad` holds `not json`; new file valid | example | inner loop | none |
| `R6.AC5` | 2 concurrent `ExportPass` goroutines; collector blocks pass 1 via `Started`/`Release`; `BeforeLock`/`AfterLock` hooks confirm pass 2 waits | pass 2 lock wait; total received `spanId`s | pass 2 blocked until pass 1 finishes; every record sent exactly once (with `-race`) | example | inner loop | controllability (concurrency): closed by `Collector` `Started`/`Release` + `Options.BeforeLock`/`AfterLock` |
| `R7.AC1` | `export` against 200 collector and with empty spool | exit status | `0` | example | inner loop | none |
| `R7.AC2` | `export` against 503, closed port, and `file:///etc/passwd` | exit status | `1` for all three | example | inner loop | none |
| `R7.AC3` | `export` against 503 and `file:///etc/passwd` | stderr | 1 line naming `traces` + `503` (or `endpoint`), no `goroutine`/stack trace | example | inner loop | none |
| `R7.AC10` | failed + ok `export` with fixed `Now`/`Zone`; held vs free `daemon.lock` + `daemon.pid`; `http://user:pw@127.0.0.1:<p>/?k=v`; corrupt `cursors.json`/`last.json` | stdout; directory listing of `state/telemetry/` | 6 lines with sanitized endpoint, mode, daemon pid/not running, pending bytes, formatted last export; no `pw`/`k=v`; zero filesystem changes | example | inner loop | controllability (clock/tz): closed by `Options.Now` + `Options.Zone` seam |
| `R7.AC11` | `state/telemetry` created as regular file; `export` | exit status; stderr | `1`; 1 line naming `state/telemetry`, no stack trace, no scratch abs path | example | inner loop | none: platform control (regular file fails `MkdirAll` even as root) |
| `R7.AC12` | `telemetry`, `telemetry bogus`, `telemetry export --bogus`, `telemetry export extra`, `telemetry status extra` | exit status; stdout; stderr; requests | `2`; empty stdout; usage on stderr; `0` requests | example | inner loop | none |
| `R7.AC13` | export spans for item `A`, run `export --final` twice with injected `Now` | `/v1/traces` spans | `factory.item` (linked to `factory.round`) and `factory.round` sent once with exact extents; second `--final` sends none | example | inner loop | controllability (empty-extent clock): closed by `Options.Now` seam |
| `R7.AC14` | `export --final` against 503, then `export` (without `--final`) against 200 | `cursors.json["tree"]["final"]`; `/v1/traces` spans | `true` after 503; roots sent and `final` cleared to `false` after 200 | example | inner loop | none |
| `R7.AC15` | `telemetry`, `telemetry export`, `telemetry status` each with `--help` and `-h` | exit; stdout; stderr; `state/telemetry/` | `0`; `usage: factory telemetry` on stdout; empty stderr; folder untouched | example | inner loop | none |
| `R7.AC16` | `export` and `status` with `--factory <dir>` lacking `team.tsv`, from agent pane, foreign pane, and no pane | exit; fake Herdr calls | `0`; `0` Herdr calls | example | inner loop | none |
| `R7.AC17` | `factory --help`, `factory telemetry --help`, `factory help <role>` for all 6 roles | stdout | listed in top/group/`assistant` help; absent from the 5 agent roles; 0.6.0 contract tests green | example | inner loop | none |
| `R8.AC1` | section 11 of `references/running.md` | section text | names all 3 token attrs and says cache counts are included in `gen_ai.usage.input_tokens` | example | inner loop | none |
| `R8.AC2` | section 11 of `references/running.md` | section text | names `agent.name` and `gen_ai.agent.name` as alias | example | inner loop | none |
| `R8.AC3` | section 11 of `references/running.md` | section text | names all 8 resource attributes of `R2.AC12` to `R2.AC16` | example | inner loop | none |
| `R8.AC4` | section 11 of `references/running.md` | section text | names `<user>`, `/home/`, `/Users/` | example | inner loop | none |
| `R8.AC5` | section 11 of `references/running.md` | section text | names 4 KB with tool attrs, 2 KB with `factory.thinking`, 64 KB, `truncated`, `factory.attr.truncated_fields`, `original_bytes` | example | inner loop | none |

Gap lines:

- `R2.AC8`: controllability gap (network timeout without whole-second test sleep). Proposed change: `telemetrytest.Collector` blocks handler on a `Release` channel closed in `t.Cleanup` (logging the request first), combined with a short 50 ms `OTEL_EXPORTER_OTLP_TIMEOUT` (`// clock-bound`) and direct check of `Config.TimeoutMS == 10000` for unset/invalid values (Architecture, "Test harness" and "Settings and `Config`"). State: **accepted**.
- `R2.AC12`: packaging observability gap (`go test` runs inside the repo where `SKILL.md` exists). Proposed change: compiled-binary test builds `./cmd/factory` into `t.TempDir()` and runs `bin/factory telemetry export` in an isolated scratch factory lacking `SKILL.md` (Verification Plan). State: **accepted**.
- `R2.AC15`: platform controllability gap (`runtime.GOOS`/`runtime.GOARCH` exercises only one host per OS). Proposed change: injectable `Options.OS` and `Options.Arch` fields (Go struct fields only, never environment variables, preserving `C2`) to test every row of `hostArchMap` in unit proofs alongside the real-host CLI proof (Architecture, "Settings and `Config`"). State: **accepted**.
- `R4.AC9`, `R4.AC10`, `R4.AC14`: environment and OS-passwd controllability gap (`os/user.Current()` reflects the machine's user). Proposed change: injectable `Options.LookupEnv` and `Options.OSUser` fields on `telemetry.Options` (Architecture, "Settings and `Config`"). State: **accepted**.
- `R6.AC5`: concurrency controllability gap (proving two concurrent `ExportPass` runs actually overlap on `export.lock` without sleeps). Proposed change: `telemetrytest.Collector` `Started`/`Release` channels plus `Options.BeforeLock`/`Options.AfterLock` hooks (Architecture, "An export cycle" and "Test harness"). State: **accepted**.
- `R7.AC10`, `R7.AC13`: clock and timezone controllability gap (`last.json` formatting and `factory.round` empty-extent fallback). Proposed change: injectable `Options.Now` and `Options.Zone` fields wired from `cli.Env.Now` and `cli.Env.Zone` (Architecture, "Settings and `Config`" and "Command line"). State: **accepted**.
- `R7.AC11`: filesystem controllability on root runners (`chmod 0555` ignored by root). Platform control: create `state/telemetry` as a regular file so `os.MkdirAll` fails with `ENOTDIR` even as root (Verification Plan). State: **accepted**.

No proposed change was rejected. No criterion is unverifiable.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `ReadSettings`, `DisabledReason`, early no-op return in `ExportPass` and `FormatStatus`; `TestTelemetry_R1_AC*` (`R1.AC3` reserved, moved to item L) |
| `R2` | `NewConfig`, `ParsePairs`, `buildResource` (`telemetry.sdk.language="go"`, `skill.Version()`, `BaseCommit`, `HostArch`), `Post` (`gzip`/`none`, headers, Basic auth, timeout, no redirects); `TestTelemetry_R2_AC*` |
| `R3` | `id.go` (`SHA`, `RoundID`, `TraceID`, `RoundSpanID`, `ItemSpanID`, `DerivedSpanID`), `PlaceSpoolSpan`, span `Links`; `TestTelemetry_R3_AC*` |
| `R4` | `Cleaner` (`Basic`, `Clean`, `IsSecretName`, `Caps`, `MaxText`, `TruncateUTF8`), `TruncatedAttributes`, `CaptureFull` gating; `TestTelemetry_R4_AC*` |
| `R5` | `ParseLine`, `ParseTimeNano` (`math/big.Rat`), `ToSpan`, `ToLog`, `ToMetric`, `ReadBatch`, `DerivedMetrics` (`HistogramMetric`, `SumMetric`), `cursors.Series`; `TestTelemetry_R5_AC*` |
| `R6` | `LoadCursors` (`.bad` rename), `SaveCursors` (`WriteWhole`), `LockExport` (`flock`), advance only after all 2xx; `TestTelemetry_R6_AC*` |
| `R7` | `internal/cli/telemetry.go` (`telemetry export [--final]`, `telemetry status`), `ExportRoots`, persisted `Tree.Final`, read-only `FormatStatus`, M's `register(...)` (`R7.AC4` to `R7.AC9` reserved, moved to item L); `TestTelemetry_R7_AC*` |
| `R8` | `references/running.md` section 11 verified unchanged here (updated to Go commands in items D and E); `TestTelemetry_R8_AC*` |
| `NFR1` | Go standard library only (`go.mod` zero `require`), `gofmt`, `go vet`, `GOOS=darwin go build`, `tests/lint.sh`, legacy `tests/telemetry.test.sh` passing |
| `NFR2` | `DisabledReason` checked before `EnsureState` or network calls; `TestTelemetry_R1_AC*` |
| `NFR3` | Cursor and `Series` saved only after 2xx, `DerivedSpanID`, `LockExport`, persisted `Tree.Final`; `TestTelemetry_R3_AC7`, `R5_AC13`, `R6_AC*`, `R7_AC14` |
| `NFR4` | `Cleaner.Basic` on all exported texts, CLI outputs, and `last.json`, `ShownEndpoint`, `cannot write state/telemetry` without abs path; `TestTelemetry_R3_AC3`, `R4_AC*`, `R7_AC10`, `R7_AC11` |
| `NFR5` | `WriteWhole` (unique temp + `Sync` + `Rename`) for `cursors.json` and `last.json`; `TestTelemetry_R6_AC1`, `R6_AC4`, `R7_AC10` |
| `NFR6` | `http.Client.Timeout` bounded by `Config.TimeoutMS`; `TestTelemetry_R2_AC8` |
| `NFR7` | `Caps` (4096/2048), `MaxText` (65536), `TruncateUTF8`, `TruncatedAttributes`; `TestTelemetry_R4_AC4`, `R4_AC5`, `R4_AC15` to `R4_AC18` |
| `NFR8` | `buildResource` (`service.version`, `telemetry.sdk.*`, `deployment.environment.name`, `os.type`, `host.arch`, `factory.base_commit`); `TestTelemetry_R2_AC11` to `R2_AC17` |
| `NFR9` | Offline loopback `telemetrytest.Collector`, injected `Options` seams, zero whole-second sleeps, `-race`-clean; all `internal/telemetry` and `internal/cli/telemetry_test.go` tests |
| `C1` | `internal/telemetry` + `internal/cli/telemetry.go`, stdlib only, state in `<factory>/state/telemetry/` |
| `C2` | Only the 8 OTel settings; `telemetry.sdk.language="go"` is the sole collector-visible change |
| `C3` | Built on merged `command-registration` (item M @ `7963698`); zero edits to shared `internal/cli/` files |
| `C4` | Exported `Config`, `Cleaner`, `Record`, `OTLP*`, `DerivedMetrics`, `ResponseMetrics`, `Source`/`RegisterSource`, `ExportContext`, `telemetrytest.Collector` |
| `C5` | Spool source active + `Source` registry ready; H decides spool vs `board/events.jsonl` for command hooks |
| `C6` | Legacy Python scripts, Bash tests, docs, and `tests/lint.sh` untouched until items D and E |
| `C7` | `skill.Version()` embeds `SKILL.md`; E updates `CONTRIBUTING.md`, R bumps `SKILL.md` and `CHANGELOG.md` |
| `C8` | No vendor, host, user path, LAN IP, private name, or local factory script path in any tracked file |

### Shared files

Queue integration order: `M -> X -> S, L, H, C, V -> D -> E -> R` (`A` already merged).

- **`internal/cli/`**: M (`command-registration`, merged first, already merged into X at `7963698`) refactored command registration so X (`internal/cli/telemetry.go`), L (`internal/cli/telemetry_daemon.go`), C (`internal/cli/costs.go`), and V (`internal/cli/serve.go`) each register their own commands in separate files with zero shared-line edits.
- **`internal/telemetry/` and `internal/telemetry/telemetrytest/`**: created by X (merged before S, L, H, C, V, D). S, L, and H either add subpackages (`internal/telemetry/sessions`, `internal/telemetry/lifecycle`) or distinct files registering a `Source` via `telemetry.RegisterSource`, avoiding edits to X's files.
- **`skill.go` and `SKILL.md` (version)**: X reads `skill.Version()` (unchanged file). E (`telemetry-out`) removes `scripts/telemetry_core.py` and updates `CONTRIBUTING.md` and `tests/lint.sh` to reflect `skill.Version()`. R (`release-0-7-0`, merged last) sets `0.7.0` in `SKILL.md` and `CHANGELOG.md`.
- **`references/running.md` (section 11), `README.md`, `CONTRIBUTING.md`, `tests/lint.sh`, `scripts/telemetry*.py`, `tests/telemetry.test.sh`, `tests/mock-collector.py`**: read-only / untouched by X. D (`otel-docs-and-integration-tests`, after X, S, L, H) updates docs and adds the parity proof; E (`telemetry-out`, after D) removes the 17 Python files and their Bash tests and updates callers (`internal/agents/telemetry.go`, `internal/closing/telemetry.go`, `CONTRIBUTING.md`, `tests/lint.sh`).
