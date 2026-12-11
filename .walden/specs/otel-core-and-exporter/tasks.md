---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-11T19:11:24Z
last_modified: 2026-12-11T19:35:34Z
approved_fingerprint: sha256:d12aa85ac319cd83d2ba20fe3492dca6bc0f002fc1bca0d8279e90be9c26f960
source_design_approved_at: 2026-12-11T19:00:09Z
source_design_fingerprint: sha256:94eae440f033dc0ac77828a996f49b6dc021e1dfc5f56747eafe9fc3624a2a6b
---

# Implementation Plan

Conventions for all tasks below:

- **Files and isolation.** All new code lives in `internal/telemetry/` (`config.go`, `id.go`, `clean.go`, `record.go`, `otlp.go`, `transport.go`, `state.go`, `export.go`), `internal/telemetry/telemetrytest/collector.go`, and `internal/cli/telemetry.go` (plus `*_test.go` files). Zero existing Go files, Python files (`scripts/telemetry*.py`, `tests/telemetry.test.sh`), docs (`references/running.md`, `CONTRIBUTING.md`, `SKILL.md`), or `tests/lint.sh` are edited. Standard library only (`go.mod` has no `require`).
- **Task order front-loads the shared package API.** Tasks 1 to 5 build `telemetrytest.Collector`, `Config`/`Options`, identifiers, `Record`/`Link`, `Cleaner`, `OTLP*`/`DerivedMetrics`/`ResponseMetrics`/`CostRecord`, `Cursors`/`TreeState`/`Dispatch`, and `Source`/`RegisterSource`/`ExportContext`/`ExportPass` before wiring `internal/cli/telemetry.go` (Task 6) and end-to-end/doc/gate checks (Task 7), so downstream stage-4 specs (`S`, `L`, `H`) see the complete package surface first.
- **Test naming and non-vacuous proofs.** Every acceptance criterion `R<n>.AC<m>` has a dedicated Go test named `TestTelemetry_R<n>_AC<m>_<ShortName>` (the trailing `_` separates e.g. `R1_AC1_` from `R1_AC10_`), verified with `go test -count=1 -v -run '^TestTelemetry_R<n>_AC<m>_'` matching `--- PASS: TestTelemetry_R<n>_AC<m>_`. Expected values are independent hand-worked literals, independent SHA-256 calculations, or independent reads of `SKILL.md`, never computed by the code under test.
- **No sleeps, offline, read-only, secret-scanner safe.** Every test binds only to `127.0.0.1` via `telemetrytest.Collector`, clears ambient `OTEL_*`/`FACTORY_OTEL_CAPTURE`/proxy variables (`NO_PROXY=127.0.0.1`), writes only to `t.TempDir()`, never calls `time.Sleep`, marks any short real timeout (`50 * time.Millisecond` in `R2.AC8`) with `// clock-bound`, and constructs secret samples at run time from pieces (`"gh" + "p_"`, `"-----BEGIN " + "PRIVATE KEY-----"`) so no tracked line looks like a real token.
- **Post-item-E survival.** Every proof command stays portable and valid after item E removes `scripts/telemetry*.py` and `tests/telemetry.test.sh` (the implementer still runs `bash tests/telemetry.test.sh` as a pre-close check while Python remains, and full `tests/run.sh` runs once at integration).

- [x] 1. Build `telemetrytest.Collector`, identifiers (`id.go`), settings and resource (`config.go`), and HTTP/gzip transport (`transport.go`)
  - Requirements: `R2.AC4`, `R2.AC5`, `R2.AC6`, `R2.AC7`, `R2.AC8`, `R2.AC9`, `R2.AC10`, `R2.AC11`, `R2.AC13`, `R2.AC14`, `R2.AC15`, `R2.AC16`, `R2.AC17`, `R3.AC1`, `R3.AC2`, `R3.AC3`, `R3.AC4`, `R3.AC5`, `R3.AC6`, `NFR1`, `NFR6`, `NFR8`, `NFR9`, `C1`, `C2`, `C4`, `C7`
  - Design: Architecture ("Package layout", "Settings and `Config`", "Version", "Identifiers", "Transport", "Test harness"), Verification Plan
  - Notes: Create `internal/telemetry/telemetrytest/collector.go` (`httptest.NewServer` on `127.0.0.1`, recording `RecordedRequest{Method, Path, Query, Headers, RawBody, Body}` under a mutex BEFORE blocking or answering, gunzipping `Content-Encoding: gzip`, supporting queued statuses and `Started`/`Release` channels plus `Spans()`, `Logs()`, `Metrics()`, `ResourceAttrs()`, `AttrMap()` helpers). Create `internal/telemetry/id.go` (`SHA`, `RoundID`, `TraceID`, `RoundSpanID`, `ItemSpanID`, `DerivedSpanID`, `ValidHex16`, `ValidHex32`, exact 0.6.0 formulas with all-zero last-char `'1'` guard), `internal/telemetry/config.go` (`Options` with `LookupEnv`/`OSUser`/`OS`/`Arch`/`Version`/`Now`/`Zone`/`HTTPClient`/`Sources`/`BeforeLock`/`AfterLock`, `Settings`, `ReadSettings` reusing `internal/round.Folder.Setting` and reading `ROUND` only from `factory.env`, `DisabledReason`, `ParsePairs` with `unquotePercent` keeping `+` literal and passing malformed `%` verbatim, `NewConfig`, `ShownEndpoint`, `URL`, `BasicAuth`, `SecretValues` len >= 8 runes, `BaseCommit`, `HostArch`, `buildResource` with `skill.Version()` and `telemetry.sdk.language="go"`), minimal `internal/telemetry/clean.go` placeholder (`NewCleaner`/`Basic`/`Clean`/`IsSecretName`, completed in Task 3), minimal `Payload`/`MarshalJSONNoEscape` in `internal/telemetry/otlp.go`, and `internal/telemetry/transport.go` (`Post` with `SetEscapeHTML(false)`, `gzip` `mtime=0`, headers, Basic auth without overriding explicit `Authorization`, `CheckRedirect: http.ErrUseLastResponse`, 64 KiB body drain, sanitized error detail). Add `internal/telemetry/config_transport_test.go` and `internal/telemetry/id_test.go` observing real HTTP requests at `telemetrytest.Collector`: include raw-bytes-not-JSON check on `R2.AC5`, `OTEL_RESOURCE_ATTRIBUTES=factory.round.id=forged` check on `R2.AC11`, `Release`-channel 50 ms `// clock-bound` timeout + `Config.TimeoutMS == 10000` default check on `R2.AC8`, and real-host + `Options.OS`/`Options.Arch` table coverage on `R2.AC15`.
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R2_AC4_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R2_AC4_"
      covers: ["R2.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R2_AC5_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R2_AC5_"
      covers: ["R2.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R2_AC6_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R2_AC6_"
      covers: ["R2.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R2_AC7_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R2_AC7_"
      covers: ["R2.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R2_AC8_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R2_AC8_"
      covers: ["R2.AC8", "NFR6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R2_AC9_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R2_AC9_"
      covers: ["R2.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R2_AC10_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R2_AC10_"
      covers: ["R2.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R2_AC11_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R2_AC11_"
      covers: ["R2.AC11"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R2_AC13_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R2_AC13_"
      covers: ["R2.AC13"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R2_AC14_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R2_AC14_"
      covers: ["R2.AC14"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R2_AC15_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R2_AC15_"
      covers: ["R2.AC15"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R2_AC16_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R2_AC16_"
      covers: ["R2.AC16"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R2_AC17_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R2_AC17_"
      covers: ["R2.AC17", "NFR8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R3_AC1_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R3_AC1_"
      covers: ["R3.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R3_AC2_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R3_AC2_"
      covers: ["R3.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R3_AC3_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R3_AC3_"
      covers: ["R3.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R3_AC4_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R3_AC4_"
      covers: ["R3.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R3_AC5_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R3_AC5_"
      covers: ["R3.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R3_AC6_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R3_AC6_"
      covers: ["R3.AC6"]

- [x] 2. Implement spool record version 1 parser (`record.go`) and OTLP JSON span/log/metric encoders (`otlp.go`)
  - Requirements: `R2.AC1`, `R2.AC2`, `R2.AC3`, `R3.AC8`, `R3.AC10`, `R5.AC2`, `R5.AC3`, `R5.AC4`, `R5.AC5`, `C4`
  - Design: Architecture ("The spool record, version 1", "OTLP JSON mapping and derived metrics"), Failure Modes And Tradeoffs, Verification Plan
  - Notes: Create `internal/telemetry/record.go` (`Record`, `Link`, `ParseLine` rejecting raw invalid UTF-8 via `utf8.Valid` and decoding via `json.NewDecoder` + `UseNumber()` with trailing-token rejection, `ParseTimeNano` using `math/big.Rat` for exact 9-decimal nanoseconds `< 2^64`, `SeverityNumber`, `NamesParent` tracking non-null `parent_span_id`, link filtering). Complete core `internal/telemetry/otlp.go`: pointer fields (`*string`, `*bool`, `*float64`, `*OTLPArrayValue`) on `OTLPValue` and metric data point `AsInt`/`AsDouble`, non-`omitempty` `Status` marshaling `{}` when unset, non-nil empty slices (`[]OTLPAttr{}`), `AttributeList` with lexicographically sorted keys, `PlaceSpoolSpan`, `ToSpan`, `ToLog`, `ToMetric`, and `PostRecords` (chunking at `BatchRecords=500` and UTF-8 content weight `BatchBytes=4 MiB`). Add `internal/telemetry/record_otlp_test.go` posting encoded spans, logs, and metrics to `telemetrytest.Collector` and asserting zero-value preservation (`false`, `""`, `0`, `status: {}`), exact 9-decimal `startTimeUnixNano`, invalid UTF-8 rejection, `WARNING -> WARN (13)`, `parent_span_id: "xyz"` dropped, and valid/invalid span `links` (export-cycle wiring of `PlaceSpoolSpan` for `R3.AC9` and invalid-line cursor skipping for `R5.AC7` are proven end-to-end through `ExportPass` in Task 5).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R2_AC1_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R2_AC1_"
      covers: ["R2.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R2_AC2_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R2_AC2_"
      covers: ["R2.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R2_AC3_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R2_AC3_"
      covers: ["R2.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R3_AC8_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R3_AC8_"
      covers: ["R3.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R3_AC10_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R3_AC10_"
      covers: ["R3.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R5_AC2_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R5_AC2_"
      covers: ["R5.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R5_AC3_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R5_AC3_"
      covers: ["R5.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R5_AC4_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R5_AC4_"
      covers: ["R5.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R5_AC5_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R5_AC5_"
      covers: ["R5.AC5"]

- [x] 3. Implement text cleaning, secret/path/user redaction, capture gating, and attribute caps (`clean.go`, `otlp.go`)
  - Requirements: `R4.AC1`, `R4.AC2`, `R4.AC3`, `R4.AC4`, `R4.AC5`, `R4.AC6`, `R4.AC8`, `R4.AC9`, `R4.AC10`, `R4.AC11`, `R4.AC12`, `R4.AC13`, `R4.AC14`, `R4.AC15`, `R4.AC16`, `R4.AC17`, `R4.AC18`, `NFR4`, `NFR7`
  - Design: Architecture ("Cleaning a text", "OTLP JSON mapping and derived metrics"), Options Considered (5, 6), Failure Modes And Tradeoffs, Verification Plan
  - Notes: Complete `internal/telemetry/clean.go` with exact step ordering (UTF-8 valid -> paths -> secrets -> user names -> size cap) and wire `TruncatedAttributes` into `ToSpan`/`ToLog` in `internal/telemetry/otlp.go`. Pin every round-0 parity detail: (a) Claude Code dash-encoded factory paths replace every Unicode rune not in ASCII `[A-Za-z0-9-]` with `'-'`; (b) dash-encoded user folders use single-dash regex `-(home|Users)-([A-Za-z0-9._]+)` with `!isDashLeftChar(s[start-1])` so `a--home-bob-dev` and `cmd--Users-alice-proj` redact while `make-home-page` stays intact; (c) `IsSecretName(key)` requires all bytes in `[A-Za-z0-9_.-]` and lowercased `key` containing any of `password`, `passwd`, `secret`, `authorization`, `api_key`, `apikey`, `api-key` anywhere OR `token` not followed by `[a-z]` (so `passwords="abc"`, `secretKey=myval`, `api_keys=myval` redact while `secret/foo`, `gen_ai.usage.input_tokens`, `max_tokens`, and `tokenizer` stay intact); (d) empty quoted secret values (`password=""`, `password=''`) stay unchanged; (e) `SecretValues` (headers + endpoint password, >= 8 runes) redacted before user names; (f) user names >= 3 runes from `USER`, `LOGNAME`, and `Options.OSUser()` redacted whole-word case-insensitively while sparing literal `<user>`, `<factory>`, and `[REDACTED]`; (g) `Caps` (4096 for `gen_ai.tool.call.arguments`/`gen_ai.tool.call.result`, 2048 for `factory.thinking`, 65536 default `MaxText`) with UTF-8 rune-boundary truncation, `truncated=true`, sorted `factory.attr.truncated_fields`, and `factory.attr.<name>.original_bytes`. Add `internal/telemetry/clean_test.go` observing all 17 criteria below on received HTTP request bodies at `telemetrytest.Collector` (constructing secret samples from string pieces at run time; `R4.AC7` is proven in Task 6 through `cli.Main` across bodies, stdout/stderr, and `state/telemetry/` files).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R4_AC1_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R4_AC1_"
      covers: ["R4.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R4_AC2_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R4_AC2_"
      covers: ["R4.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R4_AC3_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R4_AC3_"
      covers: ["R4.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R4_AC4_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R4_AC4_"
      covers: ["R4.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R4_AC5_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R4_AC5_"
      covers: ["R4.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R4_AC6_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R4_AC6_"
      covers: ["R4.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R4_AC8_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R4_AC8_"
      covers: ["R4.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R4_AC9_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R4_AC9_"
      covers: ["R4.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R4_AC10_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R4_AC10_"
      covers: ["R4.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R4_AC11_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R4_AC11_"
      covers: ["R4.AC11"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R4_AC12_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R4_AC12_"
      covers: ["R4.AC12"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R4_AC13_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R4_AC13_"
      covers: ["R4.AC13"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R4_AC14_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R4_AC14_"
      covers: ["R4.AC14", "NFR4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R4_AC15_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R4_AC15_"
      covers: ["R4.AC15"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R4_AC16_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R4_AC16_"
      covers: ["R4.AC16"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R4_AC17_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R4_AC17_"
      covers: ["R4.AC17"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R4_AC18_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R4_AC18_"
      covers: ["R4.AC18", "NFR7"]

- [x] 4. Implement derived/response metrics (`otlp.go`) and atomic state/cursor persistence (`state.go`)
  - Requirements: `C4`
  - Design: Architecture ("State files under `<factory>/state/telemetry/`", "OTLP JSON mapping and derived metrics"), Verification Plan
  - Notes: Complete `internal/telemetry/otlp.go` with `LockBounds`, `TokenBounds`, `DurationBounds`, `HistogramMetric` (delta temporality 1, non-omitempty `Sum`/`Min`/`Max` `float64`, non-nil `BucketCounts`/`ExplicitBounds`), `SumMetric` (delta temporality 1, `IsMonotonic: true`, `AsInt`/`AsDouble`), `pointTimes` (compact sorted-key canonical JSON series key via `MarshalJSONNoEscape`, minimum 1 ms interval), `DerivedMetrics` (`lock.run` wait/held histograms and `factory.git.commit` code counters), `CostRecord(agent, item string, whenNano uint64, amount float64) Record`, and `ResponseMetrics` (appending `gen_ai.token.type` as an uncleaned literal attribute AFTER `AttributeList` so `input`, `output`, `cache_read`, and `cache_creation` never redact). Create `internal/telemetry/state.go` with `Cursors`, `SourceCursor`, `TreeState`, `MaxDispatches = 1024`, `Dispatch` (custom `MarshalJSON`/`UnmarshalJSON` encoding as the 6-element heterogeneous JSON array `[agent, digest, startNano, endNano, traceID, spanID]`, where `Digest == ""` marshals as JSON `null` and JSON `null` unmarshals as `Digest == ""`, while non-empty non-hex16 digests are rejected, matching `scripts/telemetry_session.py:228-230,397-410`), `EnsureState`, `WriteWhole` (unique temp + `Sync` + `Rename`), `LoadCursors` (renaming to `cursors.json.bad` ONLY on invalid top-level JSON or invalid `sources`; resetting corrupt `series`/`tree` in place while keeping `Sources`), `SaveCursors`, `ReadBatch` using `bufio.Reader.ReadBytes('\n')` (never `bufio.Scanner`, supporting lines > 64 KiB and holding back trailing partial lines without `\n`), `WriteLast`, `ReadLast`, `LockExport`, `ProbeDaemon` (strictly read-only `O_RDONLY` + `LOCK_EX|LOCK_NB`), and `ReadPID`. Add `internal/telemetry/metrics_state_test.go` with the four contract proofs below (`R5.AC6`, `R5.AC11`-`R5.AC13`, and `R6.AC4` are proven end-to-end through `ExportPass` in Task 5).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_DispatchJSON$", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_DispatchJSON"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_ResponseMetrics_TokenTypesUnredacted$", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_ResponseMetrics_TokenTypesUnredacted"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_ReadBatch_Over64KiB$", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_ReadBatch_Over64KiB"
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_LoadCursors_PartialRecovery$", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_LoadCursors_PartialRecovery"

- [x] 5. Implement `ExportPass`, pluggable `Source` registry, `--final` trace roots, and read-only `FormatStatus` (`export.go`)
  - Requirements: `R1.AC1`, `R1.AC2`, `R1.AC4`, `R1.AC5`, `R1.AC6`, `R1.AC7`, `R3.AC7`, `R3.AC9`, `R5.AC1`, `R5.AC6`, `R5.AC7`, `R5.AC8`, `R5.AC9`, `R5.AC10`, `R5.AC11`, `R5.AC12`, `R5.AC13`, `R6.AC1`, `R6.AC2`, `R6.AC3`, `R6.AC4`, `R6.AC5`, `R7.AC13`, `R7.AC14`, `NFR2`, `NFR3`, `NFR5`, `C4`, `C5`
  - Design: Architecture ("An export cycle and pluggable `Source` registry", "Spool vs `board/events.jsonl` boundary", "Command line"), Verification Plan
  - Notes: Create `internal/telemetry/export.go` with `Source`, `RegisterSource` (panicking on empty or duplicate `Name()`, ordering by `(Order(), Name())`), `ExportContext` (`Config`, `Cursors`, `Options`, `StateDir`, `SaveCursors`, `PostRecords`, `PostResponseMetrics`, `PostDerivedMetrics`, `WidenTree`, `KeepDispatches`), `ExportPass` (early disabled no-op, `EnsureState`, `BeforeLock`/`AfterLock` around `LockExport`, `exportLocked` with `exportSpool`, ordered registered `Sources`, `ExportRoots` on `final`, persisted `Tree.Final` retry, error cleaning through `cfg.Cleaner.Basic` and `syscall.Errno`-only `StateError` wrapping for `state/telemetry` `*os.PathError`, `WriteLast`), and strictly read-only `FormatStatus` (never creating or altering any file under `state/telemetry/`, cleaning all output lines through `Cleaner.Basic`). Add `internal/telemetry/export_test.go` proving every AC below through the real `ExportPass` against `telemetrytest.Collector` and `state/telemetry/cursors.json` (including enabled contrast in `R1.AC1`, `PlaceSpoolSpan` default root `parentSpanId` + `factory.scope` in `R3.AC9`, trailing partial line + cursor preservation in `R5.AC6`, invalid line skip + cursor advance in `R5.AC7`, derived lock histograms/code counters/503-safe `cursors.json["series"]` persistence in `R5.AC11`-`R5.AC13`, unparsable `cursors.json` -> `cursors.json.bad` rename in `R6.AC4`, concurrent `-race` overlap via `Collector` `Started`/`Release` + `BeforeLock`/`AfterLock` in `R6.AC5`, and `TestTelemetry_SourceRegistry` proving `(Order(), Name())` ordering, duplicate-name panic, and no-op idle behavior).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R1_AC1_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R1_AC1_"
      covers: ["R1.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R1_AC2_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R1_AC2_"
      covers: ["R1.AC2", "NFR2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R1_AC4_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R1_AC4_"
      covers: ["R1.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R1_AC5_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R1_AC5_"
      covers: ["R1.AC5"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R1_AC6_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R1_AC6_"
      covers: ["R1.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R1_AC7_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R1_AC7_"
      covers: ["R1.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R3_AC7_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R3_AC7_"
      covers: ["R3.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R3_AC9_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R3_AC9_"
      covers: ["R3.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R5_AC1_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R5_AC1_"
      covers: ["R5.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R5_AC6_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R5_AC6_"
      covers: ["R5.AC6"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R5_AC7_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R5_AC7_"
      covers: ["R5.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R5_AC8_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R5_AC8_"
      covers: ["R5.AC8"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R5_AC9_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R5_AC9_"
      covers: ["R5.AC9"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R5_AC10_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R5_AC10_"
      covers: ["R5.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R5_AC11_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R5_AC11_"
      covers: ["R5.AC11"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R5_AC12_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R5_AC12_"
      covers: ["R5.AC12"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R5_AC13_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R5_AC13_"
      covers: ["R5.AC13"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R6_AC1_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R6_AC1_"
      covers: ["R6.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R6_AC2_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R6_AC2_"
      covers: ["R6.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R6_AC3_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R6_AC3_"
      covers: ["R6.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R6_AC4_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R6_AC4_"
      covers: ["R6.AC4", "NFR5"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestTelemetry_R6_AC5_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R6_AC5_"
      covers: ["R6.AC5", "NFR3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R7_AC13_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R7_AC13_"
      covers: ["R7.AC13"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R7_AC14_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R7_AC14_"
      covers: ["R7.AC14"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_SourceRegistry$", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_SourceRegistry"

- [x] 6. Wire `factory telemetry export [--final]` and `factory telemetry status` in `internal/cli/telemetry.go`
  - Requirements: `R2.AC12`, `R4.AC7`, `R7.AC1`, `R7.AC2`, `R7.AC3`, `R7.AC10`, `R7.AC11`, `R7.AC12`, `R7.AC15`, `R7.AC16`, `R7.AC17`, `C1`, `C3`
  - Design: Architecture ("Command line", "Version"), Shared files, Verification Plan
  - Notes: Create `internal/cli/telemetry.go` calling M's `register(...)` in `init()` (zero edits to `commands.go`, `perm.go`, `help.go`, `help_test.go`, `cli.go`, or `testdata/0.6.0/`) to register `telemetry export` (`Usage: "telemetry export [--final] [--factory <folder>]"`, `Roles: []string{assistant}`, `Example: "factory telemetry export"`, `Args: [2]int{0, 0}`, boolean `--final`) and `telemetry status` (`Usage: "telemetry status [--factory <folder>]"`, `Roles: []string{assistant}`, `Example: "factory telemetry status"`, `Args: [2]int{0, 0}`). Neither calls `c.caller` or Herdr and neither requires `team.tsv`. On error from `telemetry.ExportPass`, `runTelemetryExport` returns `Refuse("telemetry: %s", err.Error())` (single cleaned line on stderr, exit 1). Add `internal/cli/telemetry_test.go` covering: `TestTelemetry_R4_AC7_` running `telemetry export` (503 then 200, plus a header marker in the endpoint path and a user-in-header secret) and `telemetry status` through `cli.Main` and verifying the marker appears in request headers only and NEVER in received bodies, stdout/stderr, or any file under `state/telemetry/` other than `events.jsonl`; `R7.AC1`; `R7.AC2` and `R7.AC3` (503, 302 redirect asserting `302` on stderr and zero `GET` requests, short `Release`-channel `50 * time.Millisecond // clock-bound` timeout asserting exit 1 and timeout stderr line, closed port, and `file:///etc/passwd`); `R7.AC10` (fixed `Now`/`Zone`, held vs free `daemon.lock` + `daemon.pid`, `http://user:pw@127.0.0.1:<p>/?k=v`, corrupt `cursors.json`/`last.json`, read-only snapshot); `R7.AC11` (`state/telemetry` as regular file, single line naming `state/telemetry`, no scratch abs path); `R7.AC12`; `R7.AC15`; `R7.AC16`; `R7.AC17` (plus verifying `TestCommandRegistration_060Contract` and `TestCommandRegistration_NewCommandIsolation` stay green); and `TestTelemetry_R2_AC12_CompiledBinaryVersion` (building `./cmd/factory` into `t.TempDir()` and running `bin/factory telemetry export` inside an isolated scratch factory lacking `SKILL.md` to confirm `service.version` and `telemetry.sdk.version` equal `metadata.version` parsed independently from repo `SKILL.md`).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R2_AC12_", "./internal/cli"]
      expect_output: "--- PASS: TestTelemetry_R2_AC12_"
      covers: ["R2.AC12"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R4_AC7_", "./internal/cli"]
      expect_output: "--- PASS: TestTelemetry_R4_AC7_"
      covers: ["R4.AC7"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R7_AC1_", "./internal/cli"]
      expect_output: "--- PASS: TestTelemetry_R7_AC1_"
      covers: ["R7.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R7_AC2_", "./internal/cli"]
      expect_output: "--- PASS: TestTelemetry_R7_AC2_"
      covers: ["R7.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R7_AC3_", "./internal/cli"]
      expect_output: "--- PASS: TestTelemetry_R7_AC3_"
      covers: ["R7.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R7_AC10_", "./internal/cli"]
      expect_output: "--- PASS: TestTelemetry_R7_AC10_"
      covers: ["R7.AC10"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R7_AC11_", "./internal/cli"]
      expect_output: "--- PASS: TestTelemetry_R7_AC11_"
      covers: ["R7.AC11"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R7_AC12_", "./internal/cli"]
      expect_output: "--- PASS: TestTelemetry_R7_AC12_"
      covers: ["R7.AC12"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R7_AC15_", "./internal/cli"]
      expect_output: "--- PASS: TestTelemetry_R7_AC15_"
      covers: ["R7.AC15"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R7_AC16_", "./internal/cli"]
      expect_output: "--- PASS: TestTelemetry_R7_AC16_"
      covers: ["R7.AC16"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R7_AC17_", "./internal/cli"]
      expect_output: "--- PASS: TestTelemetry_R7_AC17_"
      covers: ["R7.AC17"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestCommandRegistration_", "./internal/cli"]
      expect_output: "--- PASS: TestCommandRegistration_060Contract"

- [x] 7. Verify telemetry documentation (`R8`), compiled-binary end-to-end scenario, and repository quality gates
  - Requirements: `R8.AC1`, `R8.AC2`, `R8.AC3`, `R8.AC4`, `R8.AC5`, `NFR1`, `NFR9`, `C6`, `C8`
  - Design: Architecture ("Documentation"), Verification Plan
  - Notes: Add `internal/telemetry/docs_test.go` verifying section 11 of `references/running.md` for `R8.AC1` through `R8.AC5` (reading `../../references/running.md`, portable after item E removes Python scripts and after item D updates docs). Add `TestTelemetry_EndToEnd_Binary` in `internal/cli/telemetry_test.go` compiling `./cmd/factory` into `t.TempDir()` and exercising an end-to-end round scenario (disabled no-op -> `factory.env` enabled `export` with span/log/metric/`lock.run`/`factory.git.commit` + secret/path/user/cap redaction -> `status` -> `export --final` emitting `factory.item` and `factory.round` roots once) against `telemetrytest.Collector`. Before closing `implementation`, also run `bash tests/telemetry.test.sh` to confirm the legacy Python suite stays green until item E removes it (omitted from `Verification:` below so proofs survive item E's deletion of `tests/telemetry.test.sh`; full `tests/run.sh` runs once at integration).
  - Verification:
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R8_AC1_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R8_AC1_"
      covers: ["R8.AC1"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R8_AC2_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R8_AC2_"
      covers: ["R8.AC2"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R8_AC3_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R8_AC3_"
      covers: ["R8.AC3"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R8_AC4_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R8_AC4_"
      covers: ["R8.AC4"]
    - command: ["go", "test", "-count=1", "-v", "-run", "^TestTelemetry_R8_AC5_", "./internal/telemetry"]
      expect_output: "--- PASS: TestTelemetry_R8_AC5_"
      covers: ["R8.AC5"]
    - command: ["go", "test", "-race", "-count=1", "-v", "-run", "^TestTelemetry_EndToEnd_Binary$", "./internal/cli"]
      expect_output: "--- PASS: TestTelemetry_EndToEnd_Binary"
    - command: ["sh", "-c", "test -d internal/telemetry && test -f internal/cli/telemetry.go && test -f internal/cli/telemetry_test.go && out=$(gofmt -l internal/telemetry internal/cli/telemetry.go internal/cli/telemetry_test.go) && test -z \"$out\" && echo 'gofmt ok'"]
      expect_output: "gofmt ok"
    - command: ["sh", "-c", "go vet ./internal/telemetry/... ./internal/cli/... ./cmd/factory && GOOS=darwin go build -o /dev/null ./cmd/factory && echo 'vet and darwin build ok'"]
      expect_output: "vet and darwin build ok"
    - command: ["sh", "-c", "if grep -qE '^require([[:space:]]|\\()' go.mod; then exit 1; fi; echo 'stdlib only ok'"]
      expect_output: "stdlib only ok"
    - command: ["sh", "-c", "test -d internal/telemetry && test -f internal/cli/telemetry_test.go && { grep -rn 'time\\.Sleep' internal/telemetry internal/cli/telemetry_test.go; rc=$?; test \"$rc\" -eq 1; } && echo 'no time.Sleep ok'"]
      expect_output: "no time.Sleep ok"
    - command: ["bash", "tests/lint.sh"]
      expect_output: ", 0 failed"
