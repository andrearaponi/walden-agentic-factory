---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-12T11:05:42Z
last_modified: 2026-12-12T11:05:42Z
approved_fingerprint: sha256:313eabbab8cd14a0a01b291a54afa19efdd03a73f3033511a5239be83cb61d72
source_requirements_approved_at: 2026-12-12T10:38:06Z
source_requirements_fingerprint: sha256:8f51fabb06d4eb27f2ba171ab1b279b6cbf79969316ac573c8284b9320b7dab9
---

# Feature Design

<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-09, for the stage-2 revision readers-out -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-10, for the stage-3 revision setup-out -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-12, for the stage-4 revision go-telemetry-docs-and-parity -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-12, for the revision stale-telemetry-text -->

## Architecture

**Revision `stale-telemetry-text` (2026-12-12).** Release 0.7.0 (`telemetry-out`) removed all 17 legacy Python scripts (`scripts/telemetry*.py` and `scripts/session-costs.py`) and legacy Bash telemetry tests, leaving `scripts/` with no tracked files, and switched `internal/agents/telemetry.go` and `internal/closing/telemetry.go` directly to `bin/factory telemetry`. This revision modifies only `tests/lint.sh` (dropping the obsolete `not re.fullmatch(r"telemetry_[a-z0-9_]+\.py", name)` exemption and its 3-line comment from `R4.AC5`) and `tests/lint.test.sh` (removing `LEGACY_TEL` and the `telemetry_*.py` exemption assertion, and replacing it with a failure test confirming an unlisted `scripts/telemetry_extra.py` is caught under `R4.AC5`). Zero Go runtime files, docs, templates, or parity fixtures change.

**Revision `go-telemetry-docs-and-parity` (stage 4, 2026-12-12).** Stage 4 moves all OpenTelemetry export, agent session tracing, lifecycle metrics, git commit discovery, and daemon management into `bin/factory` (`bin/factory telemetry export [--final]`, `bin/factory telemetry status`, `bin/factory telemetry daemon`, `bin/factory telemetry stop`, and `bin/factory telemetry sample`), built from four integrated packages under `internal/telemetry/`:

- `otel-core-and-exporter` (`internal/telemetry`, `internal/cli/telemetry.go`, `internal/telemetry/telemetrytest.Collector`)
- `agent-session-tracing` (`internal/telemetry/sessions`, `internal/cli/telemetry_sessions.go`)
- `factory-metrics-and-lifecycle` (`internal/telemetry/lifecycle`, `internal/cli/telemetry_daemon.go`)
- `script-event-hooks` (`internal/telemetry/commits`, `internal/cli/telemetry_commits.go`, `internal/spool`)

This revision updates the documentation, lint checks, integration bridge, Go end-to-end round proofs, and 0.6.0-Python-vs-Go parity proof without touching any legacy Python script under `scripts/` (`C2`) and without depending on `factory-serve` (`C1`).

### File map

| File | Change |
| --- | --- |
| `SKILL.md` | `bin/factory` row of the Scripts table names `telemetry export`, `telemetry daemon`, `telemetry stop`, `telemetry status`, and `telemetry sample` (`R3.AC1`, `R3.AC2`); legacy Python script rows removed in 0.7.0 (untouched in `stale-telemetry-text`) |
| `README.md` | `## Telemetry` describes `bin/factory telemetry` and the Go standard library (`R3.AC3`; untouched in `stale-telemetry-text`) |
| `references/running.md` | `## 11. Telemetry` documents the five Go commands, `telemetry.sdk.language` = `go`, event-log timestamps from `board/events.jsonl` (without `phases.jsonl` or `phases.lock`), the 38-row catalog table written by Go commands/sources, and the Go `state/telemetry/` files table (`R3.AC4` to `R3.AC10`, `R6.AC9`; untouched in `stale-telemetry-text`) |
| `references/agent-clis.md` | the two `Telemetry.` bullets (section 2 pi and section 3 Claude Code) name `bin/factory telemetry` (`R3.AC11`, `R3.AC12`; untouched in `stale-telemetry-text`) |
| `tests/lint.sh` | **edited in `stale-telemetry-text`**: drop `and not re.fullmatch(r"telemetry_[a-z0-9_]+\.py", name)` and its 3-line comment from `R4.AC5` so any unlisted file in `scripts/` (not starting with `factory-`) is caught; preserves `LINT_FACTORY`, Go settings read from `internal/telemetry/config.go` (`C7`), `bin/factory telemetry` usage check (`R4.AC3`), and Block 2 checks |
| `tests/lint.test.sh` | **edited in `stale-telemetry-text`**: replace the `LEGACY_TEL` / `telemetry_extra.sh` / `telemetry_extra.py.sh` / exempt `telemetry_extra.py` block under `R4.AC5` with a failure case asserting that an unlisted `scripts/telemetry_extra.py` is caught and named alongside `scripts/extra.sh` (`R4.AC5`, `R4.AC6`) |
| `tests/formats.test.sh` | add `telemetry` to the two-word subcommand group `case` list so backticked `bin/factory telemetry <subcmd>` commands in the updated docs pass `tests/formats.test.sh` (`C5`) |
| `internal/cli/telemetry_bridge.go` | new file registering `lifecycle.PhaseResolver` on `sessions.RegisterPhaseResolver` and `lifecycle.EmitResponseMetrics` on `sessions.RegisterResponseMetricsHook` |
| `internal/setup/otel_docs_test.go` | Go tests proving `R1.AC1`, `R1.AC3`, `R2.AC1`, `R2.AC2` using a compiled `./cmd/factory` binary (`bin/factory telemetry status` and `bin/factory telemetry --help`) with zero Python execution |
| `internal/cli/telemetry_formats_test.go` | Go tests proving `R5.AC1` to `R5.AC8` against `telemetrytest.Collector` with zero Python execution |
| `internal/cli/telemetry_round_test.go` | Go tests proving `R6.AC1` to `R6.AC10` and `R7.AC1` to `R7.AC6` against `telemetrytest.Collector` in three isolated modes (`full`, `metadata` with 503 retry, `off`) with zero Python execution |
| `internal/cli/telemetry_parity_test.go` | Go parity comparator and tests proving `R8.AC1` to `R8.AC5` offline against committed 0.6.0 Python capture files with zero Python execution |
| `internal/cli/testdata/telemetry-parity/` | committed synthetic recorded round (`round/`), 0.6.0 Python captures (`python-0.6.0/metadata.json`, `python-0.6.0/full.json`), and named allowlist (`allowed-diffs.json`) |

### Shared files and merge order

In this revision (`stale-telemetry-text`), item **O** has no dependencies and no other item depends on it, so O merges out of Queue order as soon as it is ready:

- **`.walden/specs/otel-docs-and-integration-tests/design.md`:** also inspected by item **R** (`release-0-8-0`, Queue row 6, which checks designs mentioning `0.7.0` and updates only what pins the release version). **Item O merges before item R** (item R merges last). All `0.7.0` mentions in this design are historical release references, not a release version pin.
- **`tests/lint.sh` and `tests/lint.test.sh`:** item O edits only Block 1 (`R4.AC5`) in `tests/lint.sh` and the `R4.AC5` test block in `tests/lint.test.sh`. Item **S** (`agents-up-serve`) edits `references/running.md` section 11 and may adjust Block 2 if needed; **item O merges before item S**.
- Zero overlap with items **W** (`internal/wait`, `internal/cli/wait_test.go`), **F** (round steps), or **T** (skill docs and lessons).

### Integration bridge (`internal/cli/telemetry_bridge.go`)

The four telemetry packages already register their `telemetry.Source` implementations via `internal/cli/` imports:
- `internal/telemetry/lifecycle` (`Order=10`, imported by `internal/cli/telemetry_daemon.go`)
- `internal/telemetry/commits` (`Order=15`, blank-imported by `internal/cli/telemetry_commits.go`)
- `internal/telemetry/sessions` (`Order=20`, blank-imported by `internal/cli/telemetry_sessions.go`)

`internal/cli/telemetry_bridge.go` adds one `init()` function that wires the two cross-package hooks without coupling `sessions` and `lifecycle` directly:

```go
package cli

import (
	"context"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/lifecycle"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/sessions"
)

func init() {
	sessions.RegisterPhaseResolver(lifecycle.PhaseResolver)
	sessions.RegisterResponseMetricsHook(func(
		ctx context.Context,
		pass *telemetry.ExportContext,
		records []telemetry.Record,
		endedClaude *sessions.ClaudeCostSnapshot,
	) (bool, error) {
		var snap *lifecycle.ClaudeCostSnapshot
		if endedClaude != nil {
			snap = &lifecycle.ClaudeCostSnapshot{
				Agent:    endedClaude.Agent,
				Item:     endedClaude.Item,
				WhenNano: endedClaude.WhenNano,
				Amount:   endedClaude.Amount,
			}
		}
		return lifecycle.EmitResponseMetrics(ctx, pass, records, snap)
	})
}
```

With this bridge registered:
- Every session span (`agent.session`, `agent.turn`, `gen_ai.chat`, `agent.tool_call`, `agent.compaction`) belonging to an item receives `factory.item.phase` from `lifecycle.ReadPhaseTimeline` at `rec.StartNano` (`R6.AC1`, `R8.AC2`).
- Every session export batch and closing pass emits `gen_ai.client.token.usage`, `gen_ai.client.operation.duration`, and `factory.cost.usd` via `pass.PostResponseMetrics` (`R6.AC7`, `R8.AC2`), advancing `Cursors.Series` only after HTTP 2xx.

### Documents (`R1`, `R3`)

The templates (`assets/factory/factory.env`, `assets/factory/PLAN.md`) and `references/interview.md` already satisfy `R1.AC2` and `R1.AC4` to `R1.AC6` and are untouched by this revision. `CHANGELOG.md` already satisfies `R3.AC13` and `R3.AC14` and is untouched (`C8`). The four documents updated are:

- **`SKILL.md` (`R3.AC1`, `R3.AC2`):** in `## Scripts`, the row starting `` | `bin/factory` | `` names telemetry (`telemetry export`, `telemetry daemon`, `telemetry stop`, `telemetry status`, `telemetry sample`). The existing paragraph under `## Scripts` (`OTEL_EXPORTER_OTLP_ENDPOINT`, operator decision, relative link to `references/running.md`) stays intact. The legacy Python script rows were removed in 0.7.0. No rule under "What holds a factory together" changes (`C3`).
- **`README.md` (`R3.AC3`):** `## Telemetry` describes `bin/factory telemetry` (Go standard library, zero external packages), off by default, enabled by `OTEL_EXPORTER_OTLP_ENDPOINT` in the environment or `factory.env`, `FACTORY_OTEL_CAPTURE` (`metadata` default vs `full`), redaction and truncation rules, operator decision for off-machine collectors and `full`, and the relative link to `references/running.md` section 11.
- **`references/running.md`, `## 11. Telemetry` (`R3.AC4` to `R3.AC10`, `R6.AC9`):**
  - *Turning it on (`R3.AC4`, `R3.AC5`):* settings read by `bin/factory telemetry` and the factory commands; `| Setting | Default | What it changes |` table with all eight settings; environment wins over `factory.env`, verified with `bin/factory telemetry status`.
  - *The daemon and commands (`R3.AC6`):* `bin/factory agents up` starts the daemon when telemetry is enabled; `bin/factory telemetry daemon` starts it manually (`--interval` default 5 s, `--sample-interval` default 60 s, `--foreground`); `bin/factory telemetry export` exports once (spool, `board/events.jsonl` lifecycle records, worktree commits, and sessions); `bin/factory telemetry export --final` closes open sessions and emits root spans (`factory.item`, `factory.round`) once; `bin/factory telemetry sample` takes one live machine status sample; `bin/factory telemetry status` and the `telemetry:` line of `bin/factory status` report state and pending spool bytes; `bin/factory telemetry stop` stops the daemon; `bin/factory close` stops the daemon and flushes remaining records.
  - *What it sends (`R3.AC7`, `internal/telemetry/docs_test.go`):* preserves every documented rule tested by `internal/telemetry/docs_test.go`: `<factory>`, `~`, `<user>`, `/home/`, `/Users/`, session folder names, `[REDACTED]`, `gen_ai.tool.call.arguments` and `gen_ai.tool.call.result` capped at `4 KB`, `factory.thinking` capped at `2 KB`, every other text capped at `64 KB`, `truncated` = `true`, `factory.attr.truncated_fields`, and `factory.attr.<name>.original_bytes`.
  - *Traces (`R3.AC8`):* one trace per item (`factory.item` root), non-item records in the trace of the round (`factory.round` root), each `agent.turn` of an item links to the trace of the round, `agent.session` links to the `herdr agent prompt` tool call that dispatched it, every span carries `factory.scope` (`item`, `round`, `integration`), every record carries `factory.round.id`, and every item record carries `factory.item.id`.
  - *The phase of an item (`R3.AC6`, `R3.AC10`):* folded directly from `board/events.jsonl` at exact event-log timestamps (no `phases.jsonl` or `phases.lock`). `item.phase` spans carry `factory.item.phase`, `factory.item.next_phase`, and `factory.item.phase.entry_seen` = `true`. Session spans carry `factory.item.phase` at span start time; board logs naming an item carry `factory.item.id`, `factory.item.phase`, and the `spanId` of that `item.phase` span.
  - *What every record carries (`R3.AC6`, `internal/telemetry/docs_test.go`):* `service.version`, `telemetry.sdk.name` (`walden-agentic-factory`), `telemetry.sdk.language` (`go`), `telemetry.sdk.version`, `deployment.environment.name` (`local`), `os.type`, `host.arch`, `factory.base_commit`. Preserves input token accounting (`gen_ai.usage.cache_read.input_tokens` and `gen_ai.usage.cache_creation.input_tokens` are parts of `gen_ai.usage.input_tokens`) and `gen_ai.agent.name` as an alias of `agent.name`.
  - *What is exported (`R3.AC9`, `R6.AC9`):* table `| Name | Kind | Written by | Trace |` listing all 38 exported records (11 spans, 11 logs, 16 metrics), each `Written by` naming only Go commands/sources (`bin/factory lock`, `bin/factory approve`, `bin/factory preflight`, `bin/factory notify`, `bin/factory agents`, `bin/factory close`, `bin/factory telemetry export`, `bin/factory telemetry export --final`, `bin/factory telemetry sample`) and zero mentions of the legacy Python exporter (`scripts/telemetry.py`):

    | Name | Kind | Written by | Trace |
    | --- | --- | --- | --- |
    | `lock.run` | span | `bin/factory lock` | the item of its worktree, else the round |
    | `walden.approve` | span | `bin/factory approve` | the item of its worktree, else the round |
    | `delivery.preflight` | span | `bin/factory preflight` | the item of its worktree, else the round |
    | `item.phase` | span | `bin/factory telemetry export`, from `board/events.jsonl` | the item |
    | `agent.session` | span | `bin/factory telemetry export`, when a session file has ended, and in `--final` | the item of its turns, else the round |
    | `agent.turn` | span | `bin/factory telemetry export`, from the sessions of pi and Claude Code | the item of the prompt, of a path or of the holder, else the round |
    | `gen_ai.chat` | span | `bin/factory telemetry export`, from the sessions of pi and Claude Code | the trace of its `agent.turn` |
    | `agent.tool_call` | span | `bin/factory telemetry export`, from the sessions of pi and Claude Code | the trace of its `agent.turn` |
    | `agent.compaction` | span | `bin/factory telemetry export`, from the sessions of pi and Claude Code | the item of the prompt or of the holder, else the round |
    | `factory.item` | span | `bin/factory telemetry export --final`; the root of the trace of an item | the item |
    | `factory.round` | span | `bin/factory telemetry export --final`; the root of the trace of the round | the round |
    | `lock.incident` | log | `bin/factory lock` | the trace of its `lock.run`; the round for `--recover` and `--clear` |
    | `operator.notify` | log | `bin/factory notify` | the round |
    | `agent.lifecycle` | log | `bin/factory agents` | the round |
    | `round.closed` | log | `bin/factory close` | the round |
    | `operator.question` | log | `bin/factory telemetry export`, from `board/events.jsonl` | its item when present, else the round |
    | `operator.decision` | log | `bin/factory telemetry export`, from `board/events.jsonl` | the item of its question, else the round |
    | `review.finding.opened` | log | `bin/factory telemetry export`, from `board/events.jsonl` | the item |
    | `review.finding.closed` | log | `bin/factory telemetry export`, from `board/events.jsonl` | the item |
    | `retro.signal` | log | `bin/factory telemetry export`, from `board/events.jsonl` | the round |
    | `factory.attention` | log | `bin/factory telemetry sample`, from live status | the round |
    | `factory.git.commit` | log | `bin/factory telemetry export`, from the worktrees of the factory | the item of its worktree, else the round |
    | `factory.items` | metric | `bin/factory telemetry export`, from `board/events.jsonl` | none: a metric has no trace |
    | `factory.agents` | metric | `bin/factory telemetry sample`, from live status | none: a metric has no trace |
    | `factory.questions.blocking` | metric | `bin/factory telemetry export`, from `board/events.jsonl` | none: a metric has no trace |
    | `factory.questions.non_blocking` | metric | `bin/factory telemetry export`, from `board/events.jsonl` | none: a metric has no trace |
    | `factory.lock.held_seconds` | metric | `bin/factory telemetry sample`, from live status | none: a metric has no trace |
    | `factory.disk.free_gb` | metric | `bin/factory telemetry sample`, from live status | none: a metric has no trace |
    | `factory.disk.min_free_gb` | metric | `bin/factory telemetry sample`, from live status | none: a metric has no trace |
    | `factory.attention.count` | metric | `bin/factory telemetry sample`, from live status | none: a metric has no trace |
    | `factory.lock.wait.duration` | metric | `bin/factory telemetry export`, from `lock.run` spans | none: a metric has no trace |
    | `factory.lock.held.duration` | metric | `bin/factory telemetry export`, from `lock.run` spans | none: a metric has no trace |
    | `factory.code.lines_added` | metric | `bin/factory telemetry export`, from `factory.git.commit` logs | none: a metric has no trace |
    | `factory.code.lines_deleted` | metric | `bin/factory telemetry export`, from `factory.git.commit` logs | none: a metric has no trace |
    | `factory.code.files_changed` | metric | `bin/factory telemetry export`, from `factory.git.commit` logs | none: a metric has no trace |
    | `gen_ai.client.token.usage` | metric | `bin/factory telemetry export`, from session files | none: a metric has no trace |
    | `gen_ai.client.operation.duration` | metric | `bin/factory telemetry export`, from session files | none: a metric has no trace |
    | `factory.cost.usd` | metric | `bin/factory telemetry export`, from session files | none: a metric has no trace |

  - *Files on the machine (`R3.AC10`):* table `| File | What it is for |` naming the 13 files kept by `bin/factory telemetry` under `state/telemetry/`: `events.jsonl`, `cursors.json`, `cursors.json.bad`, `commits.txt`, `lifecycle.json`, `lifecycle.json.bad`, `lifecycle.lock`, `last.json`, `daemon.pid`, `daemon.log`, `daemon.lock`, `export.lock`, and `sample.lock`. `phases.jsonl` and `phases.lock` are removed from both prose and table.
- **`references/agent-clis.md` (`R3.AC11`, `R3.AC12`):** updates only the two `Telemetry.` bullets (pi: `bin/factory telemetry` reading `~/.pi/agent/sessions/`; Claude Code: `bin/factory telemetry` reading `~/.claude/projects/` or `$CLAUDE_CONFIG_DIR/projects/`).

Every edited text follows `assets/factory/skills/technical-writing/SKILL.md` and `assets/factory/skills/unslop/SKILL.md` (`NFR5`) and contains no vendor name, real token, user path, or non-loopback address (`NFR4`, `C6`).

### Lint checks (`tests/lint.sh`, `tests/lint.test.sh`, `tests/formats.test.sh`)

**`tests/lint.sh` (`R1.AC2`, `R1.AC4` to `R1.AC6`, `R3`, `R4`, `C7`):**

1. **Shared `LINT_FACTORY` build:** move the `LINT_FACTORY` resolution block (building `./cmd/factory` into `"$SCRATCH/factory"` with `GOFLAGS=-mod=readonly GOWORK=off CGO_ENABLED=0` when `[ -d cmd/factory ]`, else falling back to `./scripts/factory` when executable) above the telemetry block so both telemetry checks and the agent CLI kinds check reuse one binary without rebuilding.
2. **No dependency on `scripts/telemetry.py` (`C7`):** replace `if [ -f scripts/telemetry.py ]; then` with `if [ -f internal/telemetry/config.go ] || [ -f scripts/telemetry.py ]; then`. Pass `"$LINT_FACTORY"` as `sys.argv[1]` to the Python check block.
3. **Reading settings from Go source (`R4.AC1`, `R4.AC2`, `R1.AC2`, `C7`):** `settings_of_source()` checks `internal/telemetry/config.go` first, locating `func ReadSettings(` and extracting unique `values["((?:FACTORY_)?OTEL_[A-Z0-9_]+)"]` string literals in source order (zero execution, zero bytecode). Only when `internal/telemetry/config.go` is absent (older trees) does it fall back to AST-parsing `SETTINGS` from `scripts/telemetry*.py`.
4. **Checking `bin/factory telemetry` subcommands and options (`R4.AC3`):**
   - `telemetry_usage(factory_bin)` runs `[factory_bin, "telemetry", "--help"]` (with all eight OTel settings unset by `tests/lib.sh`) and parses subcommand names from lines matching `^\s+telemetry\s+([a-z][a-z0-9-]*)\b` (`daemon`, `export`, `sample`, `status`, `stop`).
   - For each subcommand `sub`, it runs `[factory_bin, "telemetry", sub, "--help"]` and collects `set(re.findall(r"--[a-z][a-z-]*", out)) | {"--help", "-h"}` into `SUBCMD_OPTIONS[sub]`. Top-level options permitted immediately after `bin/factory telemetry` without a subcommand are `{"--help", "-h"}`.
   - For every occurrence of `bin/factory telemetry` in every file of `DOCS`, slice `rest` up to the first of `` ` ``, `bin/`, `;`, `,`, `.` followed by space or EOL, `)`, or EOL. Strip optional brackets `[` and `]` around tokens (such as `[--final]`).
     - Empty `rest` (bare `` `bin/factory telemetry` `` or `bin/factory telemetry, then bin/factory status --json`) passes.
     - If the first token does not start with `-` and is not a `<...>` placeholder, verify it is in `SUBCMD_OPTIONS`; if not, fail with `<file>: <token>` (catching `bin/factory telemetry bogus`). Then verify every `--?[A-Za-z][A-Za-z0-9-]*` flag in the remaining tokens is in `SUBCMD_OPTIONS[subcmd]`; if not, fail with `<file>: <option>` (catching `bin/factory telemetry export --flush` or a valid flag on the wrong subcommand).
     - If the first token starts with `-`, verify every flag in `rest` is in `{"--help", "-h"}`.
5. **Block 1 rules (`R4.AC1`, `R4.AC2`, `R1.AC2`, `R4.AC4`, `R4.AC5`):** `R4.AC1` (`(?<![A-Za-z0-9_])(?:FACTORY_)?OTEL_[A-Z0-9_]*[A-Z0-9](?![A-Za-z0-9_])`), `R4.AC2`, `R1.AC2`, and `R4.AC4` (loopback `127.0.0.1`, `localhost`, `::1` or `<...>` placeholder) stay unchanged. In revision `stale-telemetry-text`, **`R4.AC5`** drops the obsolete `telemetry_[a-z0-9_]+\.py` exemption and its 3-line comment:
   ```python
   check("R4.AC5", "every script that is not factory-* is in the Scripts table of SKILL.md",
         [name for name in script_names
          if not name.startswith("factory-") and name not in named])
   ```
   On the live repository tree (`scripts/` absent), `script_names` is `[]` and `R4.AC5` passes; on an installed copy or `$TREE` copy holding `scripts/factory`, `"factory"` is in `named` and passes; any unlisted file in `scripts/` (including `scripts/extra.sh` or `scripts/telemetry_extra.py`) fails `R4.AC5` and is named in the output.
6. **Updated Block 2 checks:**
   - `R3.AC1`: row starting `` | `bin/factory` | `` in `SKILL.md` Scripts table holds `telemetry export`, `telemetry daemon`, `telemetry stop`, `telemetry status`, and `telemetry sample`.
   - `R3.AC6`: `references/running.md` section 11 holds `bin/factory agents up`, `bin/factory telemetry daemon`, `bin/factory telemetry export`, `--final`, `bin/factory telemetry sample`, `bin/factory telemetry status`, `bin/factory status`, `bin/factory telemetry stop`, `bin/factory close`, and `board/events.jsonl`, and matches `re.search(r"`telemetry\.sdk\.language`[^.\n]*`go`", RUNNING)` (tying `telemetry.sdk.language` directly to `` `go` `` rather than a bare substring `"go"`, which matches prose such as "records go to" even when `telemetry.sdk.language` is still `python`).
   - `R3.AC9`: catalog table `| Name | Kind | Written by | Trace |` has unique backticked names, kinds in `("span", "log", "metric")`, non-empty `Written by`, and no legacy Python telemetry script name in `Written by` (constructed in `tests/lint.sh` as `"bin/" + "telemetry.py"` so `tests/lint.sh` carries no literal retired `bin/` path after 0.7.0 removed `scripts/telemetry.py`).
   - `R3.AC10`: files table `| File | What it is for |` has non-empty rows for `events.jsonl`, `cursors.json`, `lifecycle.json`, `lifecycle.lock`, `commits.txt`, `last.json`, `daemon.pid`, `daemon.log`, `daemon.lock`, `export.lock`, and `sample.lock`, and neither `phases.jsonl` nor `phases.lock` appears in the table.
   - `R3.AC11`: `## 2. pi` of `references/agent-clis.md` holds `bin/factory telemetry` and `~/.pi/agent/sessions/`.
   - `R3.AC12`: `## 3. Claude Code` of `references/agent-clis.md` holds `bin/factory telemetry`, `~/.claude/projects/`, and `CLAUDE_CONFIG_DIR`.
   - `R3.AC13`: an entry of `CHANGELOG.md` (split on `^## \[`) holds `OTEL_EXPORTER_OTLP_ENDPOINT` and either `bin/factory telemetry` or the historical 0.3.0 script name (constructed in `tests/lint.sh` as `"bin/" + "telemetry.py"` so `tests/lint.sh` stays preflight-clean after 0.7.0 removed Python) (`C8`).
   - `R3.AC14` and `NFR5`: preserved unchanged.

**`tests/lint.test.sh` (`R4.AC6`, `C7`):**
- `copy()` copies `internal/telemetry/config.go` into `"$TREE/internal/telemetry/config.go"` (when present in `$SKILL`), without copying `cmd/factory` so `lint.sh` keeps using the prebuilt `"$TREE/scripts/factory"` binary.
- `R4.AC1`: preserves foreign variable (`**OTEL_EXPORTER_OTLP_TRACES_ENDPOINT**`) and star-family contrast (`OTEL_EXPORTER_OTLP_*`), and adds a `C7` case that removes `"$TREE"/scripts/telemetry*.py`, adds `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` to `README.md`, and verifies `tests/lint.sh` still fails on `R4.AC1` naming the variable without `scripts/telemetry.py`.
- `R4.AC3`: tests `bin/factory telemetry export --flush` (caught, names `--flush`), `bin/factory telemetry bogus` (caught, names `bogus`), and contrast `Run bin/factory telemetry, then bin/factory status --json.` (passes `R4.AC3`).
- `R4.AC2`, `R4.AC4`, Block 2 (`R3.AC4`), `R3.AC13`, and `NFR5` cases remain intact.
- `R4.AC5` (**updated in `stale-telemetry-text`**): keeps the `scripts/extra.sh` failure case, removes `LEGACY_TEL` and the obsolete `telemetry_extra.sh` / `telemetry_extra.py.sh` / exempt `telemetry_extra.py` block, and replaces it with a failure case writing an executable `scripts/telemetry_extra.py` and asserting `caught "an unlisted telemetry_*.py file in scripts/ is caught ($OTEL R4.AC5)"` and `expect_grep ... "telemetry_extra\.py"`.

**`tests/formats.test.sh` (`C5`):**
- Adds `| telemetry` to the group-command `case ${words[0]} in` (`item | review | finding | merge | log | worktree | agents | delivery | telemetry`) so backticked `bin/factory telemetry <subcmd>` references in the updated docs are validated as two-word subcommands against `bin/factory telemetry <subcmd> --help`.

### Go setup tests (`internal/setup/otel_docs_test.go`: `R1.AC1`, `R1.AC3`, `R2.AC1`, `R2.AC2`)

A new test file `internal/setup/otel_docs_test.go` compiles `./cmd/factory` into `t.TempDir()` once per test helper and runs `setup.Run` with `Executable: binPath` (zero Python execution; in 0.7.0, `factory-setup` removed `TestSetup_OtelDocs_R2_AllTelemetryModules` from `round_test.go`):

- `TestOtelDocs_R1_AC1_DefaultDisabled`: unsets all eight OTel env vars (via `unsetEnvForTest` / scrubbed `cmd.Env`), creates a round via `setup.Run(ModeRound)`, runs `<dir>/bin/factory telemetry status`, asserts exit 0, output contains `disabled` and `OTEL_EXPORTER_OTLP_ENDPOINT`, and `<dir>/state/telemetry` does not exist.
- `TestOtelDocs_R1_AC3_TemplateUncommentEnables`: unsets all eight OTel env vars (via `unsetEnvForTest` / scrubbed `cmd.Env`, so caller shell env never shadows `factory.env`), starts `telemetrytest.NewCollector(t)`, reads the `# OTEL_EXPORTER_OTLP_ENDPOINT=...` line from `assets/factory/factory.env`, strips the leading `#` and replaces its value with `col.URL`, appends it to `<dir>/factory.env`, runs `<dir>/bin/factory telemetry status`, asserts exit 0, output contains `enabled` and `col.URL`.
- `TestOtelDocs_R2_AC1_InitCopiesExecutableFactoryWithTelemetry`: creates a round via `setup.Run(ModeRound)`, asserts `<dir>/bin/factory` exists with execute bit (`mode&0o111 != 0`), and runs `<dir>/bin/factory telemetry --help`, asserting exit 0 and stdout lists `export`, `status`, `daemon`, `stop`, and `sample`.
- `TestOtelDocs_R2_AC2_UpdateScriptsRestoresFactory`: removes `<dir>/bin/factory`, runs `setup.Run(ModeRound, UpdateScripts: true)`, asserts `<dir>/bin/factory` is restored executable and `<dir>/bin/factory telemetry --help` lists all five subcommands.

### Go template-contract tests (`internal/cli/telemetry_formats_test.go`: `R5.AC1` to `R5.AC8`)

All eight `R5` criteria run in Go against `telemetrytest.NewCollector(t)` in isolated scratch factories with zero Python execution (`NFR1`, `NFR2`). Expected trace IDs are computed independently inside the test file with `crypto/sha256` from the published formulas (`sha256("walden-agentic-factory/round\x00" + realFactory + "\x00" + roundName)[:16]`, `sha256("trace\x00" + rid + "\x00" + item)[:32]`), never calling `internal/telemetry` ID functions (`NFR3`).

| Test | Stimulus | Observation in `telemetrytest.Collector` |
| --- | --- | --- |
| `TestOtelDocs_R5_AC1_RolePromptAttribution` | extract the spec prompt from `assets/factory/roles/orchestrator.md`, substitute `<id>`=`A1` and `<feature>`=`feat-a`, write a pi session under scratch `HOME/.pi/agent/sessions/--<slug>--/`, run `bin/factory telemetry export` | `agent.turn` and `gen_ai.chat` spans have computed `traceId(A1)` and `factory.item.source` = `prompt` |
| `TestOtelDocs_R5_AC2_AskQuestionLog` | `bin/factory ask --item A1` (question 1) and export | one `operator.question` log with `operator.question.number` = `"1"` and `traceId(A1)` |
| `TestOtelDocs_R5_AC3_DefaultQuestionLog` | `bin/factory ask --item A1` non-blocking with `default` set and export | `operator.question` log with `operator.question.by_default` = `true` |
| `TestOtelDocs_R5_AC4_DecisionWaitSeconds` | `cli.Run` `ask` with injected clock `2026-11-20T10:00:00Z` and `answer` with injected clock `2026-11-20T16:00:00Z` (no `--changed`), then export | `operator.decision` log with `wait_seconds` = `21600` and `operator.decision.outcome` = `as recommended` |
| `TestOtelDocs_R5_AC5_ReviewFindingLog` | `bin/factory review submit A1` with finding `0.1`, severity `minor`, owner `t-implementer`, then export | `review.finding.opened` log with `review.finding.id`=`0.1`, `.severity`=`minor`, `.owner`=`t-implementer`, `.state`=`open` |
| `TestOtelDocs_R5_AC6_SignalLog` | `bin/factory signal` as `t-spec` with `--source board/A1`, then export | `retro.signal` log with `retro.who`=`t-spec` and `retro.source`=`board/A1` |
| `TestOtelDocs_R5_AC7_AllStatusTemplatePhases` | parse `Phases:` from `assets/factory/board/STATUS.md`, build a canonical `board/events.jsonl` placing one item in each phase (verified by `bin/factory log verify`), export | `factory.items` points include every phase from the template with `_` for space and none `other` |
| `TestOtelDocs_R5_AC8_LockWorktreeTrace` | `bin/factory lock fmt -- true` run in `wt/app/feat-a` owned by `A1`, then export | `lock.run` span has computed `traceId(A1)` |

### Go end-to-end round tests (`internal/cli/telemetry_round_test.go`: `R6.AC1` to `R6.AC10`, `R7.AC1` to `R7.AC6`)

Compiles `./cmd/factory` once into a scratch directory and drives the exact 10-step round of the requirements across three isolated modes against `telemetrytest.NewCollector(t)` (zero Python execution, loopback `127.0.0.1` only, scratch `HOME`, `CLAUDE_CONFIG_DIR`, `LOCK_DIR`, `TZ=UTC`, proxy vars cleared, `NO_PROXY=127.0.0.1`, fake `herdr`, fake `walden`, fake `osascript`/`notify-send`):

| Mode | `factory.env` | Collector behavior | Criteria |
| --- | --- | --- | --- |
| `full` | `OTEL_EXPORTER_OTLP_ENDPOINT=<col.URL>`, `FACTORY_OTEL_CAPTURE="full"` | answers 200 | `R6.AC1` to `R6.AC9`, `R7.AC2` to `R7.AC4` |
| `metadata` | `OTEL_EXPORTER_OTLP_ENDPOINT=<col.URL>`, capture unset | pre-queued 500 x HTTP 503 until `bin/factory telemetry export --final` returns; then cleared to 200 and one `bin/factory telemetry export` runs | `R6.AC10`, `R7.AC1` |
| `off` | no endpoint | listening, answers 200 | `R7.AC5`, `R7.AC6` |

**Pre-E / post-E compatibility:** right after `factory init` creates the scratch factory, the test harness removes any `telemetry*.py` files inside `<scratch>/factory/bin/` if present (globbing `filepath.Join(factoryDir, "bin", "telemetry*.py")`). Before `E` switches `internal/agents/telemetry.go` and `internal/closing/telemetry.go`, this guarantees `bin/factory agents up` and `bin/factory close` never spawn Python; step 1 starts the Go daemon via `bin/factory telemetry daemon --interval 0.2 --sample-interval 60` in `full` mode and `--interval 5 --sample-interval 60` in `metadata` mode (`R6.AC10`), step 10 emits `round.closed` via `bin/factory close`, stops the Go daemon via `bin/factory telemetry stop`, and flushes via `bin/factory telemetry export --final` (expecting exit 0 in `full` mode, and exit 1 `Refuse` in `metadata` mode against HTTP 503 while persisting `cursors.Tree.Final = true` in `state/telemetry/cursors.json`, followed by exit 0 on the post-flip `bin/factory telemetry export`). After `E` switches `agents` and `close` to Go, removing `telemetry*.py` is a no-op and all three telemetry commands are idempotent (`StartDaemon` returns exit 0 if already running, `StopDaemon` returns exit 0 if already stopped, `ExportRoots` checks `RootsSent`).

**Decoded payload scanning (`R7.AC1` to `R7.AC4`):** `telemetrytest.Collector` automatically gunzips gzip-encoded request bodies into `req.Body`; all marker, secret, and path assertions marshal and scan `req.Body` (decoded JSON), never raw gzip bytes (`req.RawBody`). Nine markers (`zqcmd71` to `zqresult79`) cover lock command line, notify body, question text, decision text, finding text, signal text, pi prompt, Claude Code tool arguments, and Claude Code tool result. Three secrets (`Bearer`, `ghp_`, `sk-`) are assembled at runtime from split literals so no secret-shaped pattern appears in source code (`C6`).

**Process and timing discipline (`NFR1`, `NFR2`):**
- `t.Cleanup` records the daemon pid from `bin/factory telemetry daemon` output (and `state/telemetry/daemon.pid`) and kills any lingering process if a step fails early.
- Step 2's timeout test uses `bin/factory lock r-timeout --run-timeout 1 -- sleep 30` (with stdout redirected so no pipe stays open).
- Step 7 writes each session file to a sibling temp name and renames it atomically into place, with timestamps strictly after step 6's `item.assigned` (`round0`) so `lifecycle.PhaseResolver` attaches `factory.item.phase = "round_0"`, and includes a trailing user prompt in the Claude Code session so the response completes immediately without waiting for the 60-second idle hold.
- Step 8 synchronizes on file creation (`$R/held` and `$R/release`), never fixed sleeps.
- `R6.AC8` checks the daemon pid is dead (`syscall.Kill(pid, 0)` returns `ESRCH`), `telemetry.ProbeDaemon` is false, and `bin/factory telemetry status` reports `daemon: not running` and `pending: events.jsonl 0 bytes`.
- `R6.AC9` extracts all backticked names from the `| Name | Kind | Written by | Trace |` catalog table of `references/running.md`, verifies every received span name, log `event.name`, and metric name is present, and verifies in a negative contrast check that removing `agent.compaction` from an in-memory copy fails and names `agent.compaction`.
- `R6.AC10` snapshots `n503 := len(col.Requests())` right after `export --final` fails against 503, asserts `n503 > 0 && n503 < 500`, resets `col.SetStatuses()` to 200, runs `bin/factory telemetry export`, and asserts every `spanId` observed across all requests appears in exactly one request in `col.Requests()[n503:]` and that the 200-answered spans cover all 10 span names of `R6.AC1` plus `factory.round`.
- `R7.AC5` and `R7.AC6` verify zero requests and no `state/telemetry/` directory (and no daemon lock/pid) when disabled, plus a positive contrast call with the endpoint set that reaches the collector and creates `state/telemetry/events.jsonl`.

### 0.6.0-Python-vs-Go parity proof (`internal/cli/telemetry_parity_test.go` and `internal/cli/testdata/telemetry-parity/`: `R8.AC1` to `R8.AC5`)

**Committed fixture layout (`internal/cli/testdata/telemetry-parity/`):**

- `round/`: portable recorded round inputs containing zero real paths, zero real secrets, and zero vendor names (`NFR4`, `C6`), and avoiding common host and CI usernames (`runner`, `root`, `admin`, `ubuntu`, `user`, `test`, etc. as whole words of 3 or more characters) in all committed strings because `internal/telemetry/config.go` and `clean.go` redact `user.Current().Username` even when `USER`/`LOGNAME` are scrubbed:
  - `factory.env` (`ROUND="parity-round"`, `AGENT_PREFIX="t-"`, `REMOTE="origin"`)
  - `state/origin` (`product-commit: deadbeef1234`)
  - `state/panes.tsv` and `team.tsv` (mixed pi + Claude Code team)
  - `board/events.jsonl`: canonical event log (`bin/factory log verify` clean) covering `log.opened`, `item.added` (`A`, `wt/app/feat`), phase transitions (`queued` -> `spec` -> `round_0` -> `implementation`), blocking question 1 + answer (as recommended, whole-minute UTC timestamps), non-blocking default question 2, bare `decision`, `review.round` opening and closing finding `0.1`, and `signal`
  - `state/telemetry/events.jsonl.tmpl`: spool records (`lock.run` with `wait_ms`/`hold_ms` and `{{SECRET_BEARER}}` + `{{FACTORY}}` placeholders, `lock.incident` carrying the `span_id` of its `lock.run`, `walden.approve`, `delivery.preflight`, `operator.notify`, `agent.lifecycle`, `round.closed`, plus deterministic live machine sample gauges `factory.agents`, `factory.lock.held_seconds`, `factory.disk.free_gb`, `factory.disk.min_free_gb`, `factory.attention.count` and `factory.attention` log)
  - `sessions/pi/s1.jsonl.tmpl`: pi session with `session`, `session_info`, `Item A:` prompt, thinking (`> 2 KB` for truncation), bash tool call (`> 4 KB` arg and `> 4 KB` error result with exit code 2), skill `read` (`factory.skills.loaded`), `herdr agent prompt t-reviewer` dispatch tool call, `compaction`, and closing prompt (`{{FACTORY}}` and `{{HOME}}` expanded at materialization time)
  - `sessions/claude/c1.jsonl.tmpl`: Claude Code session carrying `"agentName": "t-reviewer"` on its JSONL records (matching `scripts/telemetry_reader.py` and `internal/telemetry/sessions/reader.go`, so `t-reviewer`'s `agent.session` carries `agent.name`, `agent.role`, `agent.pane`, the dispatch link to the `herdr agent prompt` `agent.tool_call`, and `agent.name` = `"t-reviewer"` on `factory.cost.usd`), an initial prompt without item name whose timestamp falls inside `[start, end]` of the `herdr agent prompt t-reviewer` `agent.tool_call` in `s1.jsonl.tmpl` (satisfying `d.StartNano <= ask.TimeNano && ask.TimeNano <= d.EndNano` so both 0.6.0 Python and Go emit the dispatch link), a `Read` tool call referencing `{{FACTORY}}/wt/app/feat/README.md` (path attribution), a `Bash` tool call (`bin/factory lock ...`, error exit code 1) with `{{SECRET_KEY}}` in result, a follow-up prompt, and `cost-state` (`totalCostUSD: 0.05`)
  - `git-commit.json`: deterministic commit definition (fixed author/committer name, email, and RFC3339 timestamps, using non-username-colliding author name such as `Parity Bot`) materialized into a scratch bare remote + `wt/app/feat` worktree so the commit SHA, `lines_added`, `lines_deleted`, `files_changed`, and `subject` are identical on Linux and macOS
- `python-0.6.0/metadata.json` and `python-0.6.0/full.json`: OTLP JSON request arrays captured once in 0.7.0 (before `E` removed `scripts/telemetry.py`) on the materialized recorded round in `metadata` and `full` capture using this capture protocol (with `TZ=UTC` set for the entire capture so `scripts/telemetry_board.py#board_time` parses board timestamps in UTC rather than host local time):
  1. Step Python's clock (`time.time`) to each board checkpoint's event timestamp + 30 s across the matching 0.6.0 generated boards (`board/STATUS.md`, `board/A-feat.md`, `RETRO.md`), including sampling `review.finding.closed` before item `A` leaves `round_0` (so `review.finding.closed` carries `factory.item.phase` = `"round_0"` and its `item.phase` `spanId`) and sampling `implementation` before the session timestamps (so all session spans carry `factory.item.phase`). Right before the final `implementation` checkpoint's `--sample` call (and not before earlier checkpoints where item `A`'s holder differs, nor after `--sample` finishes), materialize `wt/app/feat` from `git-commit.json` so 0.6.0 Python's `_commit_records()` inside `--sample` emits `factory.git.commit` (with `agent.name` = `"t-implementer"`) and derived `factory.code.*` counters matching Go.
  2. During those `--sample` calls, provide a board-only `bin/factory status --json` shim that emits board-only JSON directly (only `items` and `waiting`, omitting `agents`, `resources`, `disk`, and `attention`, without forwarding `FACTORY_LOW_DISK_GB=bad` to Go's `bin/factory status`), while `scripts/telemetry.py --sample` runs with `FACTORY_LOW_DISK_GB=bad` (so Python omits `factory.disk.min_free_gb`) so live host gauges never collide with the deterministic live-sample records committed in `state/telemetry/events.jsonl.tmpl`.
  3. After the final `implementation` checkpoint's `--sample` finishes, append the materialized `state/telemetry/events.jsonl.tmpl` spool records and materialize `sessions/pi/s1.jsonl.tmpl` and `sessions/claude/c1.jsonl.tmpl`, then run `scripts/telemetry.py --once` and `--final` against a local collector in `metadata` and `full` capture (with `TZ=UTC`). Because placeholders (`{{SECRET_BEARER}}`, `{{SECRET_KEY}}`, `{{FACTORY}}`, `{{HOME}}`) are expanded before running 0.6.0 Python, the captured JSON holds only `[REDACTED]`, `<factory>`, and `~`, never real secrets or paths (`C6`).
- `allowed-diffs.json`: data-driven allowlist read by the parity comparator. Each entry holds `id`, `decision`, and `scope`:
  1. `sdk-language` (decision: `PLAN.md` Goal, operator 2026-12-11): resource attribute `telemetry.sdk.language` (`go` vs `python`).
  2. `event-log-timestamps` (decision: `PLAN.md` Goal / `design-go-runtime.md` section 12): event-log timestamps vs 1-minute sampling, with mandatory Go-side invariants asserted against `round/board/events.jsonl` on every waived field:
     - `item.phase` spans (`startTimeUnixNano`, `endTimeUnixNano`, timestamp-derived `spanId`, and `factory.item.phase.entry_seen` = `true` in Go vs `false` on Python's first sampled phase): `compareParity` asserts each Go `item.phase` span has `startTimeUnixNano` and `endTimeUnixNano` equal to the exact `board/events.jsonl` entry/exit event timestamps, `spanId` equal to the independent `PhaseSpanID(roundID, item, entryNano, phase)` formula, and `factory.item.phase.entry_seen` = `true`;
     - `factory.item` and `factory.round` root spans (`startTimeUnixNano`, `endTimeUnixNano`, because `WidenTree` widens root extents from `item.phase` spans whose timestamps come from `board/events.jsonl` in Go vs sample times in 0.6.0 Python): `compareParity` asserts Go's `factory.item` root extents equal the exact `[min(startTimeUnixNano), max(endTimeUnixNano)]` of Go's non-root spans for item `A`, and Go's `factory.round` root extents equal the exact `[min(startTimeUnixNano), max(endTimeUnixNano)]` of Go's non-root spans across the round;
     - event-derived gauges (`factory.items`, `factory.questions.blocking`, `factory.questions.non_blocking`: `timeUnixNano` and consecutive-duplicate suppression): `compareParity` asserts every Go data point's `timeUnixNano` equals its exact `board/events.jsonl` event timestamp, and that consecutive-deduplicated value sequences and final values per `(metric, attributes)` match 0.6.0 Python identically;
     - board logs (`operator.question`, `operator.decision`, `review.finding.opened`, `review.finding.closed`, `retro.signal`: `timeUnixNano`, `observedTimeUnixNano`, timestamp-derived `spanId`, `wait_seconds`, and `review.finding.resolution_seconds`): `compareParity` asserts every Go board log has `timeUnixNano == observedTimeUnixNano` equal to its exact `board/events.jsonl` event timestamp, `spanId` equal to its Go `item.phase` `spanId` when item-scoped, `operator.decision` `wait_seconds` equal to the exact `answered - asked` whole seconds from `board/events.jsonl` (matching 0.6.0 Python on whole-minute UTC timestamps), and `review.finding.closed` `review.finding.resolution_seconds` equal to the exact `closed - opened` whole seconds from `board/events.jsonl` (matching 0.6.0 Python under uniform +30 s stepping).
  3. `board-log-structured-text` (decision: Question 3, operator, 2026-12-12): `scope.board_log_attrs` = `["operator.question.text", "operator.decision.text"]`, gated strictly on `e.ID == "board-log-structured-text"` and `CaptureMode == "full"`, and applied only to `operator.question` (`question.asked`) and `question.answered` `operator.decision` (carrying `operator.question.number`): Go sends `data.question` and `data.answer` from `board/events.jsonl` instead of the rendered Markdown lines of `board/STATUS.md`. Mandatory Go-side invariants asserted by `compareParity`:
     - in `full` capture, every `operator.question` log's `operator.question.text` equals exact `data.question` from `round/board/events.jsonl`, every `question.answered` `operator.decision` log's `operator.decision.text` equals exact `data.answer` from `round/board/events.jsonl`, and bare `decision` logs (no `operator.question.number`) are never waived and still match both 0.6.0 Python and `data.decision`;
     - in `metadata` capture, neither attribute is ever waived and both remain absent (presence/absence is always compared strictly).

**Question 3 (`operator.question.text` and `operator.decision.text` in `full` capture; Option A, operator, 2026-12-12):**
Premise verification of 0.6.0 `scripts/telemetry.py` against integrated Stage-4 Go found that in `full` capture only (`metadata` capture matches 100%), 0.6.0 Python parsed rendered Markdown bullets from `board/STATUS.md` into `operator.question.text` (`"for operator: Which format? Options: ..."` / `"for assistant: Which name? Decided by default: foo."`) and `operator.decision.text` (`"question 1 (asked YYYY-MM-DD HH:MM): A (as recommended)"`), whereas Go (`internal/telemetry/lifecycle/events.go`, implementing `factory-metrics-and-lifecycle` R5.AC6 and R5.AC12) reads `board/events.jsonl` directly and sends `data.question` (`"Which format?"`) and `data.answer` (`"A"`). Under Option A (Question 3, operator, 2026-12-12), `board-log-structured-text` is the third named entry in `allowed-diffs.json`, bounded by the Go-side invariants above so no other difference or metadata leak can pass.

**Parity comparator (`compareParity`):**
1. **Run-bound normalization & verification (`R8.AC1`):** computes expected `round_id`, `traceId(round)`, `traceId(A)`, `os.type`, `host.arch`, and `SKILL.md` version independently in Go. Verifies every Go resource has the exact same resource attribute key set as the 0.6.0 Python capture, carries those exact run-bound values and `telemetry.sdk.language` = `go`, and matches every other resource attribute value identically. Verifies every `scopeSpans`, `scopeLogs`, and `scopeMetrics` envelope carries `scope.name` = `"walden-agentic-factory"`.
2. **Name, trace, parent-child, spanId, and link topology (`R8.AC2`):** verifies exact equality of the span name multiset, log `event.name` multiset, and metric name set; verifies every span's logical trace (`round` vs `item:A`), logical parent node, and logical link target (`factory.round` for `agent.turn` of `A` and `factory.item`, `herdr agent prompt` `agent.tool_call` for `t-reviewer`'s `agent.session`); verifies Go's `factory.round` and `factory.item` root `spanId` values equal the independent `RoundSpanID(roundID)` and `ItemSpanID(roundID, "A")` formulas; verifies every log's logical trace, that `lock.incident` carries `spanId` equal to its `lock.run` `spanId`, that item-scoped board logs carry `spanId` equal to their Go `item.phase` `spanId`, and that non-span-bound logs (`operator.notify`, `agent.lifecycle`, `round.closed`, `factory.attention`, `factory.git.commit`, `retro.signal`, and bare `decision`) carry an empty/absent `spanId`; verifies exact `spanId` string equality between Go and 0.6.0 Python on all deterministic session spans (`agent.session`, `agent.turn`, `gen_ai.chat`, `agent.tool_call`, `agent.compaction`, whose IDs depend only on session/entry IDs and not `round_id`).
3. **Deep record parity (`R8.AC3`):** pairs spans, logs, and metric points by deterministic logical keys and compares:
   - exact nanosecond timestamps (`startTimeUnixNano`, `endTimeUnixNano`, `timeUnixNano`, `observedTimeUnixNano`) on all deterministic records outside `event-log-timestamps` (all spool spans/logs/gauges, all session spans, `factory.git.commit` logs, derived lock/code metrics, and response metrics);
   - span `kind` (`1`), `status.code`, and `status.message`;
   - log `body`, `severityText`, and `severityNumber`;
   - every attribute key, OTLP value type (`stringValue`, `intValue`, `doubleValue`, `boolValue`, `arrayValue`), and value (exact numeric equality for JSON `doubleValue` numbers so `5` and `5.0` agree, exact string equality for `stringValue`/`intValue`), including redaction (`[REDACTED]`) and truncation (`truncated`, `factory.attr.truncated_fields`, `original_bytes`);
   - every metric `unit`, kind (`gauge`/`sum`/`histogram`), `aggregationTemporality`, `isMonotonic`, `explicitBounds`, `bucketCounts`, `count`, `sum`, `min`, `max`, point attribute sets, and strict separation of `asInt` (string) vs `asDouble` (number) data point keys (never conflating `asInt` with `asDouble`).
   Only waives Python-vs-Go equality on fields explicitly authorized by `allowed-diffs.json`, and enforces all Go-side `board/events.jsonl` and root-extent invariants listed under `event-log-timestamps` and `board-log-structured-text` above on every waived field.
4. **Negative mutation checks (`R8.AC4`):** `TestOtelDocs_R8_AC4_UnlistedDifferenceFails` mutates a passing Go snapshot in twelve subcases: (a) changing span attribute `lock.outcome`, (b) dropping `agent.compaction`, (c) changing resource `telemetry.sdk.name`, (d) shifting `lock.run` `startTimeUnixNano`, (e) changing an `asInt` gauge data point to `asDouble`, (f) corrupting `item.phase` `startTimeUnixNano` and `factory.item.phase.entry_seen=false`, (g) corrupting `operator.decision` `wait_seconds=0`, (h) corrupting `review.finding.closed` `review.finding.resolution_seconds=999999`, (i) corrupting `operator.question.text` in `full` capture, (j) corrupting `question.answered` `operator.decision.text` in `full` capture, (k) corrupting bare `decision` `operator.decision.text` in `full` capture, and (l) injecting `operator.question.text` or `operator.decision.text` in `metadata` capture; asserts `compareParity` fails on every subcase and reports the exact mutated field, missing span, or violated invariant.
5. **Offline execution (`R8.AC5`):** `TestOtelDocs_R8_*` reads only `internal/cli/testdata/telemetry-parity/` and runs `bin/factory telemetry export` and `--final` against `telemetrytest.Collector`, with zero `python3` invocation and zero reads of `scripts/telemetry*.py`.

## Options Considered

1. **Where to wire the `sessions` + `lifecycle` integration bridge. Chosen: dedicated `internal/cli/telemetry_bridge.go`.** Keeps `internal/telemetry/sessions` and `internal/telemetry/lifecycle` decoupled (zero circular imports, zero edits to `internal/telemetry/`), mirrors `telemetry_sessions.go` and `telemetry_commits.go`, and activates automatically for every `bin/factory telemetry` command. Rejected: modifying `internal/telemetry/sessions` to import `lifecycle` (violates `C2` and package layering).
2. **How `tests/lint.sh` reads the eight telemetry settings without `scripts/telemetry.py`. Chosen: parse `values["((?:FACTORY_)?OTEL_[A-Z0-9_]+)"]` from `func ReadSettings` in `internal/telemetry/config.go` (falling back to `scripts/telemetry*.py` AST only on older trees).** Satisfies `C7` and `R4.AC1` directly ("read from the Go source (`internal/telemetry`)"), requires no Go compilation in `lint.test.sh` `$TREE` copies, and keeps working now that 0.7.0 deleted Python. Rejected: hardcoding the eight names in `tests/lint.sh` (violates `R4`'s contract of holding docs to code); adding a hidden CLI flag to print settings (adds undocumented surface outside `C4`).
3. **How `R1.AC1`, `R1.AC3`, `R2.AC1`, `R2.AC2` were proven in Go independently of `factory-setup`. Chosen: dedicated `internal/setup/otel_docs_test.go` running compiled `./cmd/factory`.** Kept existing `internal/setup/round_test.go` tests green until `E` revised `factory-setup` in 0.7.0, while proving `bin/factory telemetry status` and `bin/factory telemetry --help` with zero Python. Rejected: editing `TestSetup_R2_AC7_` and `TestSetup_OtelDocs_R2_AllTelemetryModules` in place before `E` ran.
4. **How `R6`/`R7` Go round tests coexisted with pre-0.7.0 `internal/agents/telemetry.go` and `internal/closing/telemetry.go`. Chosen: `telemetry_round_test.go` removed any `telemetry*.py` files inside `<scratch>/factory/bin/` right after `factory init` and explicitly ran `bin/factory telemetry daemon`, `stop`, and `export --final` alongside `agents up` and `close`.** Guaranteed zero Python processes ever started before 0.7.0, and since 0.7.0 switched `internal/agents/telemetry.go` and `internal/closing/telemetry.go` to invoke `bin/factory telemetry` directly, that `telemetry*.py` glob strip is an idempotent no-op. Rejected: modifying `internal/agents/telemetry.go` or `internal/closing/telemetry.go` in this feature (`C9`).
5. **How `R8` encodes allowed differences (including Question 3 Option A). Chosen: a committed `allowed-diffs.json` data file read by `compareParity`, with each entry naming its authorizing decision and enforcing Go-side `board/events.jsonl` invariants on every waived field.** Keeps all three decided differences (`sdk-language`, `event-log-timestamps`, and `board-log-structured-text` per Question 3, operator, 2026-12-12) auditable in data without hiding Go regressions. Rejected: hardcoding allowlist rules in Go code or waiving `operator.question.text`/`operator.decision.text` unconditionally across all logs and capture modes.
6. **How `R8` handles live machine gauges (`factory.disk.free_gb`, `factory.agents`, etc.) and run-bound paths/secrets in committed fixtures. Chosen: commit deterministic live-sample records in `state/telemetry/events.jsonl.tmpl`, materialize `{{FACTORY}}`, `{{HOME}}`, `{{SECRET_BEARER}}`, and `{{SECRET_KEY}}` into `t.TempDir()`, and build the git commit from `git-commit.json` with fixed git timestamps.** Eliminates host disk-space flakiness across machines/OSes and keeps committed fixtures 100% free of paths and secrets (`C6`, `NFR4`). Rejected: running live `telemetry sample` inside `R8` (host disk free GB differs between capture time and CI runners).
7. **How `R6.AC10` tracks 503 vs 200 responses without editing `internal/telemetry/telemetrytest/collector.go`. Chosen: pre-queue 500 x 503 via `col.SetStatuses`, snapshot `n503 := len(col.Requests())` after `export --final` returns (asserting `0 < n503 < 500`), clear `col.SetStatuses()` to 200, and inspect `col.Requests()[n503:]`.** Race-free, exact, and avoids touching `internal/telemetry/` (`C2`).
8. **How to revise `R4.AC5` after 0.7.0 removed `scripts/telemetry*.py` (revision `stale-telemetry-text`). Chosen: keep `R4.AC5` active without the `telemetry_[a-z0-9_]+\.py` exemption, catching `scripts/telemetry_extra.py` in `tests/lint.test.sh`, while leaving `settings_of_source()`'s older-tree fallback and `R3.AC9`/`R3.AC13` `LEGACY_TELEMETRY` checks untouched.** Keeps `tests/lint.sh` guarding against unlisted files placed in `scripts/` (while `scripts/factory` in installed/test trees matches the `bin/factory` row of `SKILL.md`), eliminates the dead exemption cleanly, and avoids breaking older-tree compatibility or `R3.AC9`/`R3.AC13`. Rejected: retiring `R4.AC5` completely (would drop the guard against unlisted files placed under `scripts/`).

## Simplicity And Elegance Review

- One 25-line bridge file (`internal/cli/telemetry_bridge.go`) connects `sessions` and `lifecycle` with zero changes to any `internal/telemetry/` package.
- One shared `LINT_FACTORY` build in `tests/lint.sh` serves both the telemetry option checks and the agent CLI kinds check.
- `R5`, `R6`/`R7`, and `R8` each live in one focused Go test file under `internal/cli/` (`telemetry_formats_test.go`, `telemetry_round_test.go`, `telemetry_parity_test.go`), and `R1`/`R2` live in `internal/setup/otel_docs_test.go`, all using `telemetrytest.Collector` and Go's standard library only.
- `R8`'s `compareParity` is a pure function over decoded OTLP JSON slices and `allowed-diffs.json`, making negative mutation testing (`R8.AC4`) instant and deterministic with no network or process startup.
- Not added: any new CLI flag, any new environment variable, any edit to `scripts/` or `internal/telemetry/`, or any helper package outside existing test files.

## Failure Modes And Tradeoffs

- **Question 3 Option A (`board-log-structured-text`, 2026-12-12):** `operator.question.text` and `question.answered` `operator.decision.text` in `full` capture take Go's structured `data.question`/`data.answer` from `board/events.jsonl` rather than 0.6.0's Markdown bullets, while `compareParity` enforces exact `board/events.jsonl` equality in `full` capture, keeps bare `decision` unwaived, and rejects any leak of either attribute in `metadata` capture (proven by `R8.AC4` mutations `(i)` to `(l)`).
- **Legacy Python R5 block in `tests/formats.test.sh`:** removed in 0.7.0 (`telemetry-out`); `tests/formats.test.sh` now checks `bin/factory telemetry` subcommands with no Python telemetry tests.
- **`tests/lint.sh` word checks vs prose meaning:** `R3.AC4`, `R3.AC5`, `R3.AC6`, and `R3.AC8` check structural presence (tables, filled cells, required command/attribute names), not prose accuracy. Meaning is checked by human/reviewer reading (`NFR5`). Accepted: automated checks cannot verify natural-language meaning.
- **`tests/lint.sh` requires `internal/telemetry/config.go` (or `scripts/telemetry.py`) to extract settings:** `tests/lint.test.sh` copies `internal/telemetry/config.go` into `$TREE` (without `cmd/factory`, keeping `$TREE` fast by reusing prebuilt `scripts/factory`). Accepted: keeps lint tied to Go source without compiling Go 30 times in `lint.test.sh`.
- **Unquoted prose after `bin/factory telemetry` in docs:** `R4.AC3` parses tokens after `bin/factory telemetry` up to backtick, punctuation, or EOL; writing `bin/factory telemetry` inside backticks (the repository convention) prevents prose verbs after it from being mistaken for subcommands. Accepted and documented.
- **At-least-once duplicates in `full` mode (`R6`):** because the background Go daemon exports concurrently during the round before `telemetry stop` and `export --final`, a record can be delivered more than once. `full`-mode assertions check sets/properties rather than delivery counts; exact-once delivery on 200 after 503 is asserted in `metadata` mode (`R6.AC10`) where no request succeeds before the final export.
- **503 queue size in `R6.AC10`:** pre-queuing 500 x 503 with daemon `--interval 5` (default) during a ~2-second Go round is >10x larger than the requests emitted, and asserting `n503 < 500` fails loudly if the queue were ever exhausted.
- **Gzipped `RawBody` trap (`R7`):** scanning raw HTTP bytes for leaked markers or secrets passes vacuously when OTLP compression is `gzip`. All `R7` checks scan decoded `req.Body` JSON.
- **0.6.0 Python capture provenance (`R8`):** `python-0.6.0/metadata.json` and `python-0.6.0/full.json` were generated by executing the committed 0.6.0 `scripts/telemetry.py` before `E` deleted it in 0.7.0, and committed as frozen reference fixtures. Since 0.7.0, the Go parity test stays self-contained forever (`R8.AC5`).
- **Rejected testability tradeoff (fourth round mode for `R6.AC10`):** adding a fourth round run solely for 503 retry would duplicate setup cost without giving any observation that `metadata` mode lacks; combining 503 retry with `metadata` mode (`R7.AC1` scans all received bodies, 503 and 200 alike) is cheaper and preserves full coverage.

## Verification Plan

Every criterion is proven by a dedicated check or Go test whose name identifies the feature and criterion, running without external dependencies or network access beyond `127.0.0.1`:

| Criteria | File | Command / Observation |
| --- | --- | --- |
| `R1.AC1`, `R1.AC3`, `R2.AC1`, `R2.AC2` | `internal/setup/otel_docs_test.go` | `go test -v -count=1 -run ^TestOtelDocs_R[12]_ ./internal/setup`: compiled `bin/factory` in created/updated rounds (`telemetry status`, `telemetry --help`, no `state/telemetry` when disabled) |
| `R1.AC2`, `R1.AC4` to `R1.AC6`, `R3.AC1` to `R3.AC14`, `R4.AC1` to `R4.AC5` | `tests/lint.sh` | `bash tests/lint.sh`: documents, templates, Go settings from `internal/telemetry/config.go`, `bin/factory telemetry` usage, version match without fixed number |
| `R4.AC6` (plus `R4.AC1` to `R4.AC5`, `C7`, `R3.AC13`, `NFR5` negative checks) | `tests/lint.test.sh` | `bash tests/lint.test.sh`: broken tree copies fail on the named check (including `R4.AC1` with `scripts/telemetry*.py` absent, `R4.AC3` on `--flush`/`bogus`, and `R4.AC5` catching both `scripts/extra.sh` and `scripts/telemetry_extra.py` with no exemption) |
| `C5` (backticked `bin/factory telemetry` doc commands) | `tests/formats.test.sh` | `bash tests/formats.test.sh`: every backticked `bin/factory` command in docs matches `--help` |
| `R5.AC1` to `R5.AC8` | `internal/cli/telemetry_formats_test.go` | `go test -v -count=1 -run ^TestOtelDocs_R5_ ./internal/cli`: templates, roles, and `bin/factory` commands exported to `telemetrytest.Collector` |
| `R6.AC1` to `R6.AC10`, `R7.AC1` to `R7.AC6` | `internal/cli/telemetry_round_test.go` | `go test -v -count=1 -run ^TestOtelDocs_R[67]_ ./internal/cli`: three isolated round modes (`full`, `metadata`+503, `off`) against `telemetrytest.Collector` |
| `R8.AC1` to `R8.AC5` | `internal/cli/telemetry_parity_test.go` | `go test -v -count=1 -run ^TestOtelDocs_R8_ ./internal/cli`: offline Go-vs-committed-0.6.0-Python parity comparator across `metadata` and `full` captures plus negative mutation checks |
| `NFR1`, `C5` | repository checks | `gofmt -l .` empty, `go vet ./...`, `internal/telemetry/docs_test.go` (`go test ./internal/telemetry`), and the feature's Go and lint suites; full `tests/run.sh` runs at integration |

### Testability Matrix

Mode: **review of the drafted design** (revision `stale-telemetry-text`). Language and versions: Go 1.22 (`go.mod`, Go 1.26 on machine; standard library only), Bash 3.2, Python 3.9+ standard library (for `tests/lint.sh` and `tests/lint.test.sh` only; zero Python in Go tests). Footprint: `SKILL.md`, `README.md`, `references/running.md` (section 11), `references/agent-clis.md` (sections 2 and 3), `references/interview.md`, `assets/factory/factory.env`, `assets/factory/PLAN.md`, `assets/factory/board/STATUS.md`, `assets/factory/roles/orchestrator.md`, `CHANGELOG.md`, `tests/lint.sh` (modified in `stale-telemetry-text`, `R4.AC5`), `tests/lint.test.sh` (modified in `stale-telemetry-text`, `R4.AC5`), `tests/formats.test.sh`, `internal/telemetry/config.go#ReadSettings`, `internal/telemetry/docs_test.go`, `internal/telemetry/telemetrytest/collector.go#Collector`, `internal/telemetry/sessions/reader.go#RegisterPhaseResolver`, `internal/telemetry/sessions/reader.go#RegisterResponseMetricsHook`, `internal/telemetry/lifecycle/sample.go#PhaseResolver`, `internal/telemetry/lifecycle/sample.go#EmitResponseMetrics`, `internal/telemetry/lifecycle/daemon.go#StartDaemon`, `internal/telemetry/lifecycle/daemon.go#StopDaemon`, `internal/cli/telemetry.go`, `internal/cli/telemetry_daemon.go`, `internal/cli/telemetry_bridge.go`, `internal/setup/otel_docs_test.go`, `internal/cli/telemetry_formats_test.go`, `internal/cli/telemetry_round_test.go`, `internal/cli/telemetry_parity_test.go`, `internal/cli/testdata/telemetry-parity/`.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | `setup.Run(ModeRound)` with all 8 OTel env vars unset (`otel_docs_test.go`) | `bin/factory telemetry status` output; `state/telemetry/` absence | stated words (`disabled`, `OTEL_EXPORTER_OTLP_ENDPOINT`) | example | inner loop | none |
| `R1.AC2` | `assets/factory/factory.env` as committed | `tests/lint.sh` Block 1 line | stated comment rule and 8 Go settings | example | inner loop | none |
| `R1.AC3` | all 8 OTel env vars unset; template `# OTEL_EXPORTER_OTLP_ENDPOINT` uncommented with `col.URL` (`otel_docs_test.go`) | `bin/factory telemetry status` output | `enabled` and `col.URL` | example | inner loop | none |
| `R1.AC4` | `assets/factory/PLAN.md` as committed | `tests/lint.sh` Block 2 line | stated names and `<...>` placeholder | example | inner loop | none |
| `R1.AC5` | `assets/factory/PLAN.md` as committed | `tests/lint.sh` Block 2 line | stated words under reserved decisions | example | inner loop | none |
| `R1.AC6` | `references/interview.md` as committed | `tests/lint.sh` Block 2 line | stated words under Round D | example | inner loop | none |
| `R2.AC1` | `setup.Run(ModeRound)` with compiled `factory` (`otel_docs_test.go`) | `bin/factory` file mode; `bin/factory telemetry --help` output | execute bit and five subcommand names | example | inner loop | none |
| `R2.AC2` | delete `bin/factory`, run `setup.Run(UpdateScripts: true)` (`otel_docs_test.go`) | restored `bin/factory` mode; `bin/factory telemetry --help` output | execute bit and five subcommand names | example | inner loop | none |
| `R3.AC1` | `SKILL.md` as committed | `tests/lint.sh` Block 2 line | five subcommand names in `bin/factory` row | example | inner loop | none |
| `R3.AC2` | `SKILL.md` as committed | `tests/lint.sh` Block 2 line | stated name, word, relative link | example | inner loop | none |
| `R3.AC3` | `README.md` as committed | `tests/lint.sh` Block 2 line | stated heading, names, relative link | example | inner loop | none |
| `R3.AC4` | `references/running.md` section 11 | `tests/lint.sh` settings table check | 8 setting rows with filled cells | example | inner loop | oracle (meaning): settings table; reviewer |
| `R3.AC5` | `references/running.md` section 11 | `tests/lint.sh` Block 2 line | `factory.env` and `environment` in one sentence | example | inner loop | oracle (meaning): reviewer |
| `R3.AC6` | `references/running.md` section 11 | `tests/lint.sh` Block 2 line + regex | stated Go commands, `telemetry.sdk.language` tied to `` `go` ``, `board/events.jsonl` | example | inner loop | oracle (meaning): reviewer |
| `R3.AC7` | `references/running.md` section 11 | `tests/lint.sh` Block 2 + `docs_test.go` | stated words (`full`, `[REDACTED]`, `64 KB`, `truncated`) | example | inner loop | none |
| `R3.AC8` | `references/running.md` section 11 | `tests/lint.sh` Block 2 line | `factory.round.id`, `trace of the round`, `link` | example | inner loop | oracle (meaning): reviewer |
| `R3.AC9` | `references/running.md` section 11 | `tests/lint.sh` catalog table check | 4-column header, valid kinds, non-empty Go source, no legacy Python script (`"bin/" + "telemetry.py"`) | example | inner loop | observability: catalog header |
| `R3.AC10` | `references/running.md` section 11 | `tests/lint.sh` files table check | 11 required Go files (`lifecycle.lock` included); `phases.jsonl` and `phases.lock` absent | example | inner loop | none |
| `R3.AC11` | `references/agent-clis.md` section 2 | `tests/lint.sh` Block 2 line | `bin/factory telemetry` and `~/.pi/agent/sessions/` | example | inner loop | none |
| `R3.AC12` | `references/agent-clis.md` section 3 | `tests/lint.sh` Block 2 line | `bin/factory telemetry`, `~/.claude/projects/`, `CLAUDE_CONFIG_DIR` | example | inner loop | none |
| `R3.AC13` | `CHANGELOG.md` as committed; broken/shifted copies in `lint.test.sh` | `tests/lint.sh` Block 2 + `lint.test.sh` cases | `OTEL_EXPORTER_OTLP_ENDPOINT` and (`bin/factory telemetry` or historical 0.3.0 script name) | example | checkpoint | controllability (single tree state): copies in `lint.test.sh` |
| `R3.AC14` | `SKILL.md` + `CHANGELOG.md` as committed; mismatched copy in `lint.test.sh` | `tests/lint.sh` version line (no fixed number) + `lint.test.sh` | equality of the two numbers | example | inner loop | none |
| `R4.AC1` | copy naming foreign `OTEL_` var; star family contrast; `scripts/telemetry*.py` removed (`lint.test.sh`) | `tests/lint.sh` `FAIL` line and detail | literal variable name; Go settings from `internal/telemetry/config.go` | example | checkpoint | controllability (no `scripts/telemetry.py`): copy `config.go` in `lint.test.sh` |
| `R4.AC2` | copy missing `OTEL_EXPORTER_OTLP_TIMEOUT` in `factory.env` (`lint.test.sh`) | `tests/lint.sh` `FAIL` line and detail | literal setting name | example | checkpoint | none |
| `R4.AC3` | copy with `bin/factory telemetry export --flush`, `bin/factory telemetry bogus`, and contrast (`lint.test.sh`) | `tests/lint.sh` `FAIL` line and detail | `--flush`, `bogus`; no failure on contrast | example | checkpoint | none |
| `R4.AC4` | copy with RFC 5737 endpoint; loopback/placeholder contrast (`lint.test.sh`) | `tests/lint.sh` `FAIL` line and detail | `README.md` | example | checkpoint | none |
| `R4.AC5` | copies with `scripts/extra.sh` and `scripts/telemetry_extra.py` (`lint.test.sh`) | `tests/lint.sh` `FAIL` line and detail | literal script names (`extra.sh`, `telemetry_extra.py`); no exemption | example | checkpoint | none |
| `R4.AC6` | all five broken-tree cases (`lint.test.sh`) | `tests/lint.test.sh` closing lines | `caught` on each named check | example | checkpoint | none |
| `R5.AC1` | `orchestrator.md` spec prompt in pi session; `telemetry export` (`telemetry_formats_test.go`) | `Collector.Spans()` (`agent.turn`, `gen_ai.chat`) | independent `sha256` `traceId(A1)`; `prompt` | contract | inner loop | none |
| `R5.AC2` | `bin/factory ask --item A1`; `telemetry export` | `Collector.Logs()` (`operator.question`) | number `"1"`; `sha256` `traceId(A1)` | contract | inner loop | none |
| `R5.AC3` | `bin/factory ask` non-blocking with `default`; `telemetry export` | `Collector.Logs()` (`operator.question`) | `by_default` = `true` | contract | inner loop | none |
| `R5.AC4` | `cli.Run` `ask` at 10:00Z and `answer` at 16:00Z via injected clock; `telemetry export` | `Collector.Logs()` (`operator.decision`) | `wait_seconds` = `21600`; `as recommended` | contract | inner loop | controllability (clock): injected `Env.Now` |
| `R5.AC5` | `bin/factory review submit A1` with finding `0.1`; `telemetry export` | `Collector.Logs()` (`review.finding.opened`) | four literal attribute values | contract | inner loop | none |
| `R5.AC6` | `bin/factory signal` as `t-spec` `--source board/A1`; `telemetry export` | `Collector.Logs()` (`retro.signal`) | `t-spec`, `board/A1` | contract | inner loop | none |
| `R5.AC7` | canonical `board/events.jsonl` covering all phases of `assets/factory/board/STATUS.md`; `telemetry export` | `Collector.Metrics()` (`factory.items`) | template phases with `_` for space | contract | inner loop | none |
| `R5.AC8` | `bin/factory lock fmt -- true` in `wt/app/feat-a`; `telemetry export` | `Collector.Spans()` (`lock.run`) | independent `sha256` `traceId(A1)` | contract | inner loop | none |
| `R6.AC1` | full round (`telemetry_round_test.go`) | `Collector.Spans()`, `Collector.Logs()` | 10 span names, 4 log names, `sha256` `traceId(A)`, `factory.item.phase` | end-to-end | checkpoint | controllability (async daemon delivery; historical pre-0.7.0 Python-daemon guard): set-based checks (`telemetry*.py` strip in `telemetry_round_test.go` is now a no-op) |
| `R6.AC2` | full round, Claude Code session reading `wt/app/feat` | `Collector.Spans()` (`agent.turn`, `gen_ai.chat`) | `sha256` `traceId(A)`; `path` | end-to-end | checkpoint | controllability (60 s Claude hold): trailing user prompt |
| `R6.AC3` | full round, question of item `B` | `Collector.Logs()` (`operator.question`) | `sha256` `traceId(B)` != `traceId(A)` | end-to-end | checkpoint | none |
| `R6.AC4` | full round, round-level events | `Collector.Logs()` (5 event names) | `sha256` `traceId(round)` | end-to-end | checkpoint | none |
| `R6.AC5` | full round, `agent.turn` of item `A` | `Collector.Spans()` `links` | 1 link with `traceId(round)` | end-to-end | checkpoint | none |
| `R6.AC6` | full round, all requests | `telemetrytest.ResourceAttrs(req)` | `sha256` `round_id`, `telemetry.sdk.language` = `go` | end-to-end | checkpoint | none |
| `R6.AC7` | full round with held lock at sample | `Collector.Metrics()` | all 10 stated metric names | end-to-end | checkpoint | none |
| `R6.AC8` | full round ending with `close`, `telemetry stop`, `telemetry export --final` | `syscall.Kill(pid, 0)`, `ProbeDaemon`, `telemetry status` | pid dead; `daemon: not running`; `pending: events.jsonl 0 bytes` | end-to-end | checkpoint | none |
| `R6.AC9` | full round + `references/running.md` catalog + contrast copy without `agent.compaction` | received names vs catalog table | subset match; negative contrast names `agent.compaction` | end-to-end | checkpoint | observability: catalog table header |
| `R6.AC10` | metadata round with 500 x 503 until `export --final`, then 200 + `telemetry export` | `Collector.Requests()` before/after flip | each `spanId` delivered once in 200 requests; all 11 span names | end-to-end | checkpoint | controllability/oracle (503 queue + at-least-once): pre-queued 503s in `metadata` mode |
| `R7.AC1` | metadata round with 9 markers | decoded `req.Body` JSON | zero markers present | end-to-end | checkpoint | observability (gzip): scan decoded `req.Body` |
| `R7.AC2` | full round with 9 markers | decoded `req.Body` JSON | all 9 markers present | end-to-end | checkpoint | none |
| `R7.AC3` | full round with 3 runtime-built secrets | decoded `req.Body` JSON and cleaned attributes | zero secrets present; `[REDACTED]` in all 3 attributes | end-to-end | checkpoint | observability (gzip): scan decoded `req.Body` |
| `R7.AC4` | full round | decoded `req.Body` JSON | zero scratch factory/HOME paths; `<factory>` present | end-to-end | checkpoint | observability (gzip): scan decoded `req.Body` |
| `R7.AC5` | off round (endpoint unset) + enabled contrast | `Collector.Requests()` | 0 requests when off; >0 on contrast | end-to-end | checkpoint | none |
| `R7.AC6` | off round (endpoint unset) + enabled contrast | `state/telemetry/` existence; daemon lock/pid | absent when off; `events.jsonl` created on contrast | end-to-end | checkpoint | none |
| `R8.AC1` | Go `telemetry export` + `--final` on materialized `testdata/telemetry-parity/round/` (`telemetry_parity_test.go`) | `compareParity` on resource attributes vs `python-0.6.0/*.json` | committed 0.6.0 capture + independent formulas + `allowed-diffs.json` | differential | inner loop | controllability (temp path `round_id`, host OS/arch): formula check + normalization |
| `R8.AC2` | Go `telemetry export` + `--final` on recorded round | `compareParity` on names, parent-child tree, root/`lock.incident`/session `spanId`s, and links | committed 0.6.0 capture + independent root `spanId` formulas | differential | inner loop | none |
| `R8.AC3` | Go `telemetry export` + `--final` in `metadata` and `full` capture | `compareParity` on every span, log, and metric point plus Go `board/events.jsonl` invariants on every waived field | committed 0.6.0 capture + `allowed-diffs.json` (3 entries, including `board-log-structured-text`, Question 3, 2026-12-12) + `round/board/events.jsonl` | differential | inner loop | controllability (capture clock/TZ/git-sample timing/live-status isolation, root extents, CI usernames, secrets/paths): capture protocol, `allowed-diffs.json`, Go invariants, template expansion |
| `R8.AC4` | mutate passing Go snapshot (12 subcases: attribute, dropped span, `telemetry.sdk.name`, `lock.run` timestamp, `asInt`->`asDouble`, `item.phase` time/`entry_seen`, `wait_seconds`, `resolution_seconds`, `full` `operator.question.text`, `full` answered `operator.decision.text`, `full` bare `decision` text, `metadata` leak of `operator.question.text`/`operator.decision.text`) | `compareParity` error list | non-empty failure naming exact mutated field/record | example | inner loop | none |
| `R8.AC5` | run `TestOtelDocs_R8_*` with zero `python3` calls and zero reads of `scripts/telemetry*.py` | test execution + static check (no `python3` / `scripts/telemetry` in `telemetry_parity_test.go`) | passes offline in Go alone | example | inner loop | none |

Why end-to-end for `R6` and `R7`: they verify correlation across all four telemetry packages, the `sessions`+`lifecycle` bridge, real `bin/factory` commands (`agents`, `lock`, `approve`, `preflight`, `notify`, `ask`, `answer`, `review submit`, `signal`, `close`), the background Go daemon, and both agent CLIs in one backend. Why checkpoint for `R4`, `R6`, and `R7`: `tests/lint.test.sh` runs the full lint on ~30 broken tree copies, and `telemetry_round_test.go` spawns the compiled binary, background daemon, and git/lock subprocesses across three round modes. Why differential and inner loop for `R8`: comparing a Go rewrite against a trusted 0.6.0 predecessor capture is a differential proof, and running offline against committed JSON files takes ~1 second with no daemon.

Gap lines:

- `R3.AC4`, oracle: "a reader finds for each one what it changes" is prose meaning. Change: keep `| Setting | Default | What it changes |` table so `tests/lint.sh` checks every setting row is filled; reviewer checks meaning (`Architecture`, "Documents"). Accepted.
- `R3.AC5`, `R3.AC6`, `R3.AC8`, oracle: `tests/lint.sh` checks required names/words, not prose meaning. Change: none beyond word checks; reviewer reads the text at code review (`Failure Modes And Tradeoffs`). Accepted.
- `R3.AC9`, `R6.AC9`, observability: section 11 has three tables, so automated checks need an unambiguous catalog table anchor. Change: fixed header `| Name | Kind | Written by | Trace |`, one backticked name per row (`Architecture`, "Documents"). Accepted.
- `R3.AC13`, controllability: one git tree holds only one changelog branch (pre- or post-release). Change: broken and two-later-releases copies in `tests/lint.test.sh` (`Architecture`, "Lint checks"). Accepted.
- `R4.AC1`, controllability (`C7`): `tests/lint.test.sh`'s `$TREE` did not copy `internal/telemetry/config.go`. Change: `copy()` in `tests/lint.test.sh` copies `internal/telemetry/config.go` without `cmd/factory`, plus a test case deleting `scripts/telemetry*.py` (`Architecture`, "Lint checks"). Accepted.
- `R5.AC4`, controllability (clock): waiting 6 hours in real time is impossible in tests. Change: inject `Env.Now` in `cli.Run` for `ask` (10:00Z) and `answer` (16:00Z) (`Architecture`, "Go template-contract tests"). Accepted.
- `R6.AC1` to `R6.AC9`, controllability (concurrent daemon delivery and historical pre-0.7.0 Python daemon): before 0.7.0 (`E`), `bin/factory agents up` spawned the 0.6.0 Python daemon if `telemetry.py` was present in `bin/`, and concurrent daemon exports can send duplicates. Change: `telemetry_round_test.go` stripped any `telemetry*.py` files inside `<scratch>/factory/bin/` right after `factory init` (now a post-0.7.0 no-op, as `internal/agents/telemetry.go` invokes `bin/factory telemetry daemon` directly), ran explicit Go `telemetry daemon`/`stop`/`export --final`, and used set-based assertions in `full` mode (`Architecture`, "Go end-to-end round tests"). Accepted.
- `R6.AC2`, controllability (60-second Claude Code idle hold): an unclosed Claude Code response waits 60 s. Change: include a trailing user prompt in the Claude Code session and rename each session file atomically (`Architecture`, "Go end-to-end round tests"). Accepted.
- `R6.AC10`, controllability/oracle (503 queue + at-least-once delivery): `telemetrytest.Collector` does not expose per-request reply status and concurrent daemon exports can duplicate in `full` mode. Change: pre-queue 500 x 503 in `metadata` mode, snapshot `n503 := len(col.Requests())` after `export --final` (asserting `0 < n503 < 500`), flip to 200, and assert exact-once `spanId` delivery on `col.Requests()[n503:]` (`Architecture`, "Go end-to-end round tests"). Accepted. Rejected: adding a fourth round mode solely for `R6.AC10` (recorded in `Failure Modes And Tradeoffs`).
- `R7.AC1`, `R7.AC3`, `R7.AC4`, observability (gzip): scanning raw `req.RawBody` bytes passes vacuously when compressed. Change: scan decoded `req.Body` JSON (`Architecture`, "Go end-to-end round tests"). Accepted.
- `R8.AC1`, `R8.AC3`, controllability (run-bound IDs, host OS/arch, capture clock/TZ/git-sample timing/live-status isolation, root extents, CI usernames, secrets/paths, git SHA): temp directory paths change `round_id`/trace IDs, 0.6.0 `--sample` emits live host gauges, parses board times in local TZ, runs `_commit_records()` only inside `--sample`, and stamps wall-clock `phases.jsonl` times; `WidenTree` widens root spans from `item.phase`; `user.Current().Username` is redacted on CI; and committed fixtures cannot hold real paths or secrets (`C6`). Change: capture 0.6.0 Python under `TZ=UTC` with stepped clock (event time + 30 s, sampling `review.finding.closed` before leaving `round_0`, materializing `wt/app/feat` right before the final `implementation` `--sample`) and a direct board-only `status --json` shim (`FACTORY_LOW_DISK_GB=bad` on Python only), commit deterministic live-sample spool records and CI-safe strings, expand `{{FACTORY}}`/`{{HOME}}`/`{{SECRET_*}}` templates at materialization, build git commits from fixed-timestamp `git-commit.json`, assert exact Go `board/events.jsonl` and root-extent invariants on every waived field, and drive allowed differences from `allowed-diffs.json` (`Architecture`, "0.6.0-Python-vs-Go parity proof"). Accepted.

No criterion is unverifiable. The next step is the reviewer's critical reading (round 0) of this design.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `assets/factory/factory.env`, `assets/factory/PLAN.md`, `references/interview.md`; proven by `internal/setup/otel_docs_test.go` (`R1.AC1`, `R1.AC3`) and `tests/lint.sh` (`R1.AC2`, `R1.AC4` to `R1.AC6`) |
| `R2` | `internal/setup` (`factory init`, `--update-scripts`); proven by `internal/setup/otel_docs_test.go` (`R2.AC1`, `R2.AC2`) |
| `R3` | `SKILL.md` (`bin/factory` row), `README.md` (`## Telemetry`), `references/running.md` (`## 11. Telemetry`), `references/agent-clis.md` (two `Telemetry.` bullets), `CHANGELOG.md`; proven by `tests/lint.sh` Block 2, version check, `tests/lint.test.sh`, and `internal/telemetry/docs_test.go` |
| `R4` | `tests/lint.sh` Block 1 (settings from `internal/telemetry/config.go`, `bin/factory telemetry` usage from `LINT_FACTORY`, loopback endpoints, Scripts table); proven by `tests/lint.test.sh` (`R4.AC6`) |
| `R5` | `internal/cli/telemetry_bridge.go` and `internal/cli/telemetry_formats_test.go` (`R5.AC1` to `R5.AC8`) against `telemetrytest.Collector` |
| `R6` | `internal/cli/telemetry_bridge.go`, `references/running.md` catalog (`R6.AC9`), and `internal/cli/telemetry_round_test.go` (`full` and `metadata`+503 modes, `R6.AC1` to `R6.AC10`) |
| `R7` | `internal/cli/telemetry_round_test.go` (`metadata`, `full`, and `off` modes, decoded JSON scanning, `R7.AC1` to `R7.AC6`) |
| `R8` | `internal/cli/telemetry_bridge.go`, `internal/cli/telemetry_parity_test.go`, and `internal/cli/testdata/telemetry-parity/` (`round/`, `python-0.6.0/`, `allowed-diffs.json`, `R8.AC1` to `R8.AC5`) |
| `NFR1` | Go standard library only (`go.mod` no `require`), `gofmt`/`go vet`/`go test`, injected clocks, Bash 3.2 portable `tests/lint.sh`/`tests/lint.test.sh`, zero `__pycache__` |
| `NFR2` | `telemetrytest.Collector` on `127.0.0.1`, scratch `HOME`/`CLAUDE_CONFIG_DIR`/`LOCK_DIR`, fake Herdr/Walden/notifiers, `t.Cleanup` daemon reaping |
| `NFR3` | Independent `crypto/sha256` trace/round ID formulas in Go tests, test-authored markers/secrets/times/counts, committed 0.6.0 Python capture baseline |
| `NFR4` | `tests/lint.sh` Block 1 (`R4.AC1`, `R4.AC2`, `R4.AC4`), placeholder expansion in `testdata/telemetry-parity/` (`{{FACTORY}}`, `{{HOME}}`, `{{SECRET_*}}`) |
| `NFR5` | `tests/lint.sh` `NFR5` text check and reviewer reading of edited docs |
| `C1` | Depends on merged `otel-core-and-exporter`, `agent-session-tracing`, `factory-metrics-and-lifecycle`, and `script-event-hooks` (`84109f5`); no dependency on `factory-serve` |
| `C2` | Feature files: telemetry docs, `tests/lint.sh`, `tests/lint.test.sh`, `tests/formats.test.sh`, `internal/cli/telemetry_bridge.go`, Go tests, and `testdata/telemetry-parity/`; in revision `stale-telemetry-text`, only `tests/lint.sh` and `tests/lint.test.sh` change outside `.walden/specs/` |
| `C3` | `assets/factory/roles/` and `SKILL.md` rules untouched; role line limits and `references/lessons.md` unchanged |
| `C4` | No new env var and no change to public OTel or `status --json` format 1 contracts |
| `C5` | `gofmt -l .`, `go vet ./...`, feature Go tests, `tests/lint.sh`, `tests/lint.test.sh`, and `tests/formats.test.sh` pass; full `tests/run.sh` runs at integration |
| `C6` | No vendor, LAN IP, user path, real token, or compiled binary in tracked files (templates expand placeholders at runtime) |
| `C7` | `tests/lint.sh` reads the eight telemetry settings from `internal/telemetry/config.go` without requiring any Python telemetry script; verified by `tests/lint.test.sh` |
| `C8` | `CHANGELOG.md` untouched; `R3.AC13` accepts `bin/factory telemetry` or historical 0.3.0 script name (split in `tests/lint.sh`); `R3.AC14` pins no version number |
| `C9` | All 17 legacy Python scripts and legacy Bash telemetry tests were removed in 0.7.0, leaving `scripts/` with no tracked files; this feature adds or restores nothing under `scripts/` |
