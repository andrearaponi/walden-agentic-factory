---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-11T01:27:31Z
last_modified: 2026-12-11T01:27:31Z
approved_fingerprint: sha256:4d77d2876757e4a633ebb5d24704876492d42f3095f19e2451607e647b50ef55
source_requirements_approved_at: 2026-12-11T01:24:16Z
source_requirements_fingerprint: sha256:e400929c0fbd5e67527e9dc0e4cee72c39de3939f967d03835b92ba10cbcb9e1
---

# Feature Design

<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-09, for the stage-2 revision readers-out -->
<!-- assumed: testability review acceptance delegated by the operator to the spec agent on 2026-12-10, for the stage-3 revision setup-out -->

## Architecture

**Revision `readers-out` (stage 2, 2026-12-09).** Stage 2 removes `scripts/status.py`, `scripts/view.py`, `scripts/metrics.py`, `scripts/approve.sh`, `scripts/preflight-delivery.sh`, `scripts/validate-ci-walden.sh` and `scripts/close.py`, replacing them with commands of `bin/factory` (`factory-status`, `factory-metrics`, `factory-checks`, `factory-close`):
- `references/running.md`, `SKILL.md`, `references/lessons.md`, `tests/lint.sh`, `tests/lint.test.sh`, `tests/formats.test.sh`, and `tests/telemetry-round.test.sh` update to `bin/factory status`, `bin/factory approve`, `bin/factory preflight`, and `bin/factory close`.

**Revision `setup-out` (stage 3, 2026-12-10).** Stage 3 removes `scripts/with-lock.sh`, `scripts/worktree.sh`, `scripts/agents.py`, `scripts/factory-init.sh`, `scripts/factory-adopt.py`, `scripts/notify.sh`, `scripts/wait.py`, and `scripts/telemetry-hook.sh`, along with their six Bash test files (`tests/with-lock.test.sh`, `tests/agents.test.sh`, `tests/init.test.sh`, `tests/adopt.test.sh`, `tests/product.test.sh`, `tests/wait.test.sh`), replacing them with commands of `bin/factory` (`factory-lock` item F, `factory-worktree` item G, `factory-agents` item H, `factory-setup` item I):
- **`R1.AC1`, `R1.AC3`, `R2.AC1`, `R2.AC2` (formerly `tests/init.test.sh`):** now proven directly in Go under `internal/setup` (`factory-setup`, approved tasks at `3b6c811`, extended by E): `TestSetup_R2_AC7_` proves that a round created by `factory init` starts with telemetry disabled (`bin/telemetry.py --status` reports disabled without creating `state/telemetry/`) and that uncommenting the `OTEL_EXPORTER_OTLP_ENDPOINT` line from `assets/factory/factory.env` enables telemetry (`R1.AC1`, `R1.AC3`); a dedicated test `TestSetup_OtelDocs_R2_AllTelemetryModules` added in `internal/setup` (alongside `TestSetup_R2_AC6_`) globs `scripts/telemetry_*.py` plus `scripts/telemetry.py`, asserts every file exists executable and byte-equal immediately after initial `factory init` (`R2.AC1`), and removes `bin/telemetry.py` plus a module to assert `--update-scripts` restores them (`R2.AC2`), without `telemetry-hook.sh`.
- **Documents (`SKILL.md`, `references/running.md`, `references/lessons.md`, `README.md`, `assets/factory/`):** `SKILL.md` Scripts table removes the 7 removed script rows (leaving `bin/factory`, `bin/session-costs.py`, and `bin/telemetry.py`), expands `bin/factory` to cover `init`, `lock`, `worktree`, `agents`, and `notify`, and updates `bin/telemetry.py` to name `bin/factory agents up`. `references/running.md` section 11 updates `R3.AC6` to `bin/factory agents up` and updates the catalog table rows (`lock.run`/`lock.incident` -> `bin/factory lock`, `operator.notify` -> `bin/factory notify`, `agent.lifecycle` -> `bin/factory agents`). `references/lessons.md`, `README.md`, `references/agent-clis.md`, `references/interview.md`, `references/integration-and-delivery.md`, roles, and templates update all remaining `bin/<removed>` occurrences so `tests/lint.sh`'s `bin/[a-z-]+\.(py|sh)` check stays green and role line limits hold (`implementer <= 53`, `orchestrator <= 80`, `reviewer <= 68`, `spec <= 53`, `tester <= 61`).
- **`tests/lint.sh` and `tests/lint.test.sh`:**
  - `tests/lint.sh` updates its `R3.AC6` check from `agents.py up` to `"bin/factory agents up"`.
  - `tests/lint.sh` replaces its `importlib` import of `scripts/agents.py#KINDS` (`:460-488`) with `factory agents kinds --json` (`factory-agents#R5.AC5`, `internal/agents/kinds.go#KnownKinds`, JSON `{kind: {"label", "role_option", "file_options"}}`): whenever `[ -d cmd/factory ]` (a source checkout), it builds `./cmd/factory` into `"$SCRATCH/factory"` (`GOFLAGS=-mod=readonly GOWORK=off CGO_ENABLED=0 go build -trimpath -buildvcs=false -o "$SCRATCH/factory" ./cmd/factory`) so a stale untracked `scripts/factory` can never override current source and the worktree stays untouched, falling back to `./scripts/factory` only when `cmd/factory` is absent (installed copies and `tests/lint.test.sh`'s `$TREE`), and validates every kind and `role_option` against `assets/factory/team.tsv` and `references/agent-clis.md`.
  - `tests/lint.test.sh` builds `./cmd/factory` (or copies `$SKILL/scripts/factory` when `cmd/factory` is absent) once into `"$SCRATCH/factory-bin"` at startup and copies it into `"$TREE/scripts/factory"` inside `copy()` (passing `R4.AC5` because `SKILL.md` lists `bin/factory`, mirroring an installed copy, and avoiding ~30 redundant Go builds across test cases); updates its shell/Python syntax-error break targets (`scripts/notify.sh` -> `install.sh`, `scripts/wait.py` -> `scripts/telemetry.py`).
- **`tests/lib.sh`:** caches `FACTORY_BIN` once in its own temporary directory outside `$SCRATCH` (`FACTORY_BIN_DIR=$(mktemp -d "${TMPDIR:-/tmp}/factory-bin.XXXXXX")`, removed by `cleanup()` on `EXIT`) so per-criterion `begin()` resets of `$SCRATCH` in `tests/hooks.test.sh`, `tests/lifecycle.test.sh`, `tests/sessions.test.sh`, and `tests/telemetry.test.sh` never delete the cached binary; builds from `$SKILL/cmd/factory` whenever `[ -d "$SKILL/cmd/factory" ]` (`GOFLAGS=-mod=readonly GOWORK=off CGO_ENABLED=0 go build -trimpath -buildvcs=false`), falling back to `$SKILL/scripts/factory` only when `cmd/factory` is absent; updates `new_factory` to run `"$FACTORY_BIN" init "$F" --skill "$SKILL" --name "test round" --prefix t`, exports `FACTORY_NOTIFY_SILENT=1` (suppressing external notification delivery from `bin/factory notify` and `bin/factory lock` without writing a stub in `bin/`), and updates `new_repo` to call `"$F/bin/factory" worktree add` (and `tests/telemetry.test.sh#mkfactory` uses `"$FACTORY_BIN" init "$F2" --skill "$SKILL" --name "$2" --prefix t`).
- **`tests/formats.test.sh`:** retires the `wait.py` closing-line check, updates `R5.AC8` to `bin/factory lock fmt -- true`, updates factory/worktree creation to `factory init` and `bin/factory worktree`, extends the backticked `bin/factory <cmd>` `case` statement to include `worktree | agents | delivery` (when `words[1]` is empty or an alternation token such as bare `` `bin/factory agents` `` in `references/running.md` or `` `bin/factory worktree` ``, verifies `^usage: factory <group> <command>` instead of rejecting `^commands:$`; for concrete two-word subcommands, verifies `^usage: factory <group> <subcmd>` with no `^commands:$`), and strips tokens from bare `--` onward before checking `--<option>` flags against `--help` (so wrapped command arguments after `bin/factory lock <res> --` are not checked as `factory lock` options).
- **`tests/telemetry-round.test.sh`:** updates all steps to `"$FACTORY_BIN" init --skill "$SKILL"`, `bin/factory worktree add`, `bin/factory agents up`, `bin/factory lock`, `env -u FACTORY_NOTIFY_SILENT bin/factory notify`, and `bin/factory agents remove` (unsetting `FACTORY_NOTIFY_SILENT` only on the step-4 `notify` call so the live notification cascade runs against `write_standins` without notifying the operator).
- **Stage-3 preflight gate (Question 4, default Option B while open with the operator):** after E deletes `scripts/factory-init.sh`, `factory-checks` `R3.AC4` (revised by E) recognizes the skill repository via `SKILL.md` + `cmd/factory/`, so the primary gate runs 0.6.0's `factory preflight --factory <0.6.0 factory folder>` (0 findings), and the companion check (Q4 default Option B) runs 0.5.0's compiled `bin/factory preflight` on a throwaway clone with an empty `scripts/factory-init.sh` committed so the 0.5.0 binary independently checks the tree and refuses only the known intentional historical/synthetic `bin/<removed>` lines.

This feature changes no script, except the constant `VERSION` of `scripts/telemetry_core.py` at the release of revision `changelog-release` (`C2`, `C8`). It writes what the four telemetry features added into the documents and the templates, adds checks that hold those documents to the code, and adds one end-to-end check of a whole round.

| File | Change |
| --- | --- |
| `assets/factory/factory.env` | a block of comment lines: the eight settings of telemetry, off (`R1.AC1` to `R1.AC3`) |
| `assets/factory/PLAN.md` | a Telemetry line under "Goal" and one reserved decision (`R1.AC4`, `R1.AC5`) |
| `references/interview.md` | question 20 of Round C (`R1.AC6`) |
| `SKILL.md` | Scripts table row for `bin/telemetry.py` (and `bin/factory`), plus one paragraph under it (`R3.AC1`, `R3.AC2`, `R4.AC5`) |
| `README.md` | a section `## Telemetry` (`R3.AC3`) |
| `references/running.md` | a section `## 11. Telemetry` (`R3.AC4` to `R3.AC10`, `R6.AC9`) |
| `references/agent-clis.md` | one sentence in the section of pi, one in the section of Claude Code (`R3.AC11`, `R3.AC12`) |
| `CHANGELOG.md` | telemetry description under `## [Unreleased]` or a numbered entry (`R3.AC13`, `R3.AC14`) |
| `tests/lint.sh` | two blocks: the settings, options, endpoints and scripts that the documents name (`R4.AC1` to `R4.AC5`, `R1.AC2`); what the documents say (`R1.AC4` to `R1.AC6`, `R3.AC1` to `R3.AC13`); agent CLI check via `factory agents kinds --json` |
| `tests/lint.test.sh` | one case per criterion of `R4`, and one for the second block (`R4.AC6`); revision `changelog-release`: two cases of `R3.AC13`; prebuilt `factory` in `copy()` |
| `internal/setup` (`factory-setup`, item I + E) | Go tests `TestSetup_R2_AC7_` and `TestSetup_OtelDocs_R2_AllTelemetryModules` (alongside `TestSetup_R2_AC6_`) replacing `tests/init.test.sh` for `R1.AC1`, `R1.AC3`, `R2.AC1`, `R2.AC2` |
| `tests/formats.test.sh` | a section on the lines that the telemetry reads (`R5`), updated to `bin/factory lock`/`worktree`/`init` |
| `tests/telemetry-round.test.sh` | the round of the end-to-end check, three times (`R6`, `R7`), updated to `bin/factory agents`/`lock`/`notify`/`init`/`worktree` |

### Built on

The four telemetry features (`otel-core-and-exporter`, `script-event-hooks`, `agent-session-tracing`, `factory-metrics-and-lifecycle`), stage 2 (`factory-status`, `factory-metrics`, `factory-checks`, `factory-close`), and stage 3 (`factory-lock` F, `factory-worktree` G, `factory-agents` H, `factory-setup` I).

### The templates (`R1`)

**`assets/factory/factory.env`** gets, after `LOCK_DIR`, one block. Every line of it starts with `#`, so the shell, `bin/telemetry.py` (`read_env_file`: `^\s*NAME=`), and `internal/round` (`Setting`) read none of it, and a factory just made is disabled (`R1.AC1`):

```
# Telemetry: OpenTelemetry traces, logs and metrics of the round, which bin/telemetry.py
# sends to an OTLP/HTTP collector. Off while OTEL_EXPORTER_OTLP_ENDPOINT is empty. A variable
# of the environment wins over its line here. A collector that is not on this machine, and
# full capture, are decisions of the operator.
# The collector. Remove the "#" and write its address to turn telemetry on.
# OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:4318"
# Headers of every request: key=value,key=value. Keep a token in the environment.
# OTEL_EXPORTER_OTLP_HEADERS=""
# gzip, or none.
# OTEL_EXPORTER_OTLP_COMPRESSION="gzip"
# Milliseconds before a request gives up.
# OTEL_EXPORTER_OTLP_TIMEOUT="10000"
# The service.name of every record.
# OTEL_SERVICE_NAME="walden-agentic-factory"
# More attributes of every record: key=value,key=value.
# OTEL_RESOURCE_ATTRIBUTES=""
# true turns telemetry off, whatever the endpoint.
# OTEL_SDK_DISABLED="false"
# metadata: names, times, numbers. full: also prompts, completions, tool calls and board texts.
# FACTORY_OTEL_CAPTURE="metadata"
```

Each setting has exactly one line of the form `# NAME="value"`. Taken out of the template, without its `#` and its blank, the line of the endpoint is a line that every reader of `factory.env` reads (`R1.AC3`). Its example value is a loopback address, the default port of OTLP/HTTP.

<!-- assumed: the example value of the endpoint is http://127.0.0.1:4318, a collector on this machine, not a placeholder: a placeholder made enabled by mistake would make every export fail on its scheme, and a loopback address is what R4.AC4 allows (source: otel-core-and-exporter design, "Settings"; requirements R4.AC4). -->

**`assets/factory/PLAN.md`**, under "Goal", after the line of the operator:

```
- **Telemetry:** <off, or the collector of OTEL_EXPORTER_OTLP_ENDPOINT and the FACTORY_OTEL_CAPTURE, metadata or full, that the operator chose>. They are written in factory.env.
```

and under "Decisions reserved to the operator", before the item of the operator's own decisions:

```
- sending the telemetry of the round to a collector that is not on this machine, and choosing `full` capture: prompts, completions, tool calls and board texts then leave the machine;
```

**`references/interview.md`**, Round C, a question 20 after "Languages": whether the round sends telemetry, to which collector, and with which capture. Recommend off, or a collector on this machine with `metadata`. Say that `full` sends prompts, completions and tool calls, cleaned of secrets but not of what the code itself says. The answer fills the Telemetry line of the plan and the lines of `factory.env`. No question is renumbered.

### The documents (`R3`)

- **`SKILL.md`**, table under "Scripts": a row `bin/telemetry.py` (used by `bin/factory agents up`, `bin/factory close`, and by you) that names `--once`, `--daemon`, `--stop`, `--status` and `--sample` and what each does (in stage 3 `telemetry-hook.sh` is removed along with its row, leaving `bin/factory`, `bin/session-costs.py`, and `bin/telemetry.py`). Under the table, one paragraph: telemetry is off until `OTEL_EXPORTER_OTLP_ENDPOINT` is set, in the environment or in `factory.env`; a collector off the machine and `full` capture are the operator's decision, as rule 8 says; a link to `references/running.md` (its telemetry section). No rule of "What holds a factory together" changes (`C3`).
- **`README.md`**: a section `## Telemetry`, before `## Documentation`: off by default; turned on by `OTEL_EXPORTER_OTLP_ENDPOINT`, in the environment or in `factory.env`; `metadata` sends names, times, numbers and identifiers, `full` adds prompts, completions, tool calls and the texts of the boards, cleaned of secrets and cut at 64 KB; any OTLP/HTTP collector, no vendor; a link to `references/running.md`. The row of `references/running.md` in the Documentation table names telemetry too.
- **`references/running.md`**: a section `## 11. Telemetry`, and its line in the contents. Its parts:
  - *Turning it on.* A table with the header `| Setting | Default | What it changes |` and one row per setting of telemetry, each cell filled (`R3.AC4`). A sentence that a setting of the environment wins over `factory.env`, even an empty one, so an endpoint exported in the operator's shell turns telemetry on, and `OTEL_EXPORTER_OTLP_ENDPOINT= <command>` turns it off for one command (`R3.AC5`). A collector off the machine and `full` capture are the operator's decisions.
  - *The daemon.* `bin/factory agents up` starts it when telemetry is enabled; `bin/telemetry.py --status` and the `telemetry:` line of `bin/factory status` show it, with the bytes not exported yet and the last export; `bin/telemetry.py --stop` stops it; `bin/factory close` stops it and sends what is left; `bin/telemetry.py --daemon` starts it again, with `--interval` and `--sample-interval`; `--once` sends once; `--sample` reads the boards and `bin/factory status --json` once (`R3.AC6`).
  - *What it sends.* `metadata` and `full`; in both, the folder of the factory becomes `<factory>` and the home `~`; secrets become `[REDACTED]`; each text is cut at 64 KB and its record gets `truncated` = `true` (`R3.AC7`).
  - *Traces.* Each item of `## Items` has a trace of its own; a record that belongs to no item is in the trace of the round; each response span of an item has a link to the trace of the round; every record carries `factory.round.id`, which tells two rounds apart (`R3.AC8`).
  - *What is exported.* A table with the header `| Name | Kind | Written by | Trace |`, one row per name (`R3.AC9`, `R6.AC9`):

    | Name | Kind | Written by | Trace |
    | --- | --- | --- | --- |
    | `lock.run` | span | `bin/factory lock` | the item of its worktree, else the round |
    | `walden.approve` | span | `bin/factory approve` | the item of its worktree, else the round |
    | `delivery.preflight` | span | `bin/factory preflight` | the item of its worktree, else the round |
    | `item.phase` | span | a sample of `bin/telemetry.py`, from `board/STATUS.md` | the item |
    | `agent.turn` | span | `bin/telemetry.py`, from the sessions of pi and Claude Code | the item of the prompt, of a path or of the holder, else the round |
    | `agent.tool_call` | span | `bin/telemetry.py`, from the sessions of pi and Claude Code | the trace of its `agent.turn` |
    | `agent.compaction` | span | `bin/telemetry.py`, from the sessions of pi and Claude Code | the item of the prompt or of the holder, else the round |
    | `lock.incident` | log | `bin/factory lock` | the trace of its `lock.run`; the round for `--recover` and `--clear` |
    | `operator.notify` | log | `bin/factory notify` | the round |
    | `agent.lifecycle` | log | `bin/factory agents` | the round |
    | `round.closed` | log | `bin/factory close` | the round |
    | `operator.question` | log | a sample of `bin/telemetry.py`, from `board/STATUS.md` | its item when it is an item of `## Items`, else the round |
    | `operator.decision` | log | a sample of `bin/telemetry.py`, from `board/STATUS.md` | the item of its question, else the round |
    | `review.finding.opened` | log | a sample of `bin/telemetry.py`, from the board of an item | the item |
    | `review.finding.closed` | log | a sample of `bin/telemetry.py`, from the board of an item | the item |
    | `retro.signal` | log | a sample of `bin/telemetry.py`, from `RETRO.md` | the round |
    | `factory.attention` | log | a sample of `bin/telemetry.py`, from `bin/factory status --json` | the round |
    | `factory.items` | metric | a sample of `bin/telemetry.py`, from `bin/factory status --json` | none: a metric has no trace |
    | `factory.agents` | metric | a sample of `bin/telemetry.py`, from `bin/factory status --json` | none: a metric has no trace |
    | `factory.questions.blocking` | metric | a sample of `bin/telemetry.py`, from `bin/factory status --json` | none: a metric has no trace |
    | `factory.questions.non_blocking` | metric | a sample of `bin/telemetry.py`, from `bin/factory status --json` | none: a metric has no trace |
    | `factory.lock.held_seconds` | metric | a sample of `bin/telemetry.py`, from `bin/factory status --json` | none: a metric has no trace |
    | `factory.disk.free_gb` | metric | a sample of `bin/telemetry.py`, from `bin/factory status --json` | none: a metric has no trace |
    | `factory.disk.min_free_gb` | metric | a sample of `bin/telemetry.py`, from `bin/factory status --json` | none: a metric has no trace |
    | `factory.attention.count` | metric | a sample of `bin/telemetry.py`, from `bin/factory status --json` | none: a metric has no trace |

    A log's name is its attribute `event.name`. Each row holds one name. A sample is taken by `bin/telemetry.py --sample`, and by the daemon when it starts and at each sample interval.
  - *Files on the machine.* A table with the header `| File | What it is for |`, one row per file of `state/telemetry/`: `events.jsonl`, `cursors.json`, `cursors.json.bad`, `lifecycle.json`, `lifecycle.json.bad`, `last.json`, `daemon.pid`, `daemon.log`, `daemon.lock`, `export.lock`, `sample.lock`. That `events.jsonl` grows for the life of the factory, and that nothing in that folder is sent but what the records hold (`R3.AC10`).
- **`references/agent-clis.md`**: in section 2, after the line on sessions, that `bin/telemetry.py` reads the folder of the factory under `~/.pi/agent/sessions/` while telemetry is enabled, and only reads it (`R3.AC11`); in section 3, that it reads the folder of the factory under `~/.claude/projects/`, or under `$CLAUDE_CONFIG_DIR/projects/` when `CLAUDE_CONFIG_DIR` is set (`R3.AC12`).
- **`CHANGELOG.md`**: describes `bin/telemetry.py` and `OTEL_EXPORTER_OTLP_ENDPOINT` under `## [Unreleased]` or under a numbered entry (`R3.AC13`, `R3.AC14`).

Every text follows `assets/factory/skills/technical-writing/SKILL.md` and `assets/factory/skills/unslop/SKILL.md` (`NFR5`), names no vendor and no address but a loopback address or a placeholder (`NFR4`).

### The checks of `tests/lint.sh` (`R1.AC2`, `R1.AC4` to `R1.AC6`, `R3`, `R4`)

Two Python blocks, run like the others of the file (`python3 -`, a heredoc, output in `$SCRATCH`), after the check of the `bin/` names. Each prints one line per check, `ok<TAB><name>` or `FAIL<TAB><name><TAB><detail>`; `lint.sh` turns each line into `pass` or `fail` of `tests/lib.sh`, detail under the name. Each name ends with `(otel-docs-and-integration-tests <criterion>)`.

*The documents* are the files of the `documents` array that `lint.sh` already builds (`SKILL.md`, `references/`, all of `assets/`, and `README.md`, `CHANGELOG.md`, `CONTRIBUTING.md`, `SECURITY.md` when they exist), every regular file below a folder of it, read as UTF-8 with `errors="replace"`. That array holds the templates too: the files of `assets/factory/`.

**Block 1: what the documents name.**

- *The settings* are read from `scripts/telemetry.py` and its modules without running them: `ast.parse` of `scripts/telemetry.py`, then of each `scripts/telemetry_*.py` in sorted order, the first top-level assignment `SETTINGS = (...)`, `ast.literal_eval` of its value. No import, so no bytecode. When none holds that assignment, the block fails with a line that says so (`R4.AC1`, `R4.AC2`, `R1.AC2`; revision `telemetry-modules`, `C7`).
- *The usage* is the output of `python3 -B scripts/telemetry.py --help`, with the eight settings unset (`tests/lib.sh` unsets them). Its options are the words `--[a-z][a-z-]*` it holds, plus `--help` and `-h`. `--help` writes nothing (`otel-core-and-exporter`, "Command line"). A run that fails fails the block.

| Check | Rule | Fails with |
| --- | --- | --- |
| `R4.AC1` | each match of `(?<![A-Za-z0-9_])(?:FACTORY_)?OTEL_[A-Z0-9_]*[A-Z0-9](?![A-Za-z0-9_])` in a document is a setting. A family such as `OTEL_EXPORTER_OTLP_*` or `OTEL_*` matches nothing: the match must end with a capital or a digit that no `_` follows. A name in bold, `**OTEL_…**`, matches | `<file>: <name>` for each |
| `R4.AC2` | each setting is named in `assets/factory/factory.env` | `<name>` for each missing |
| `R1.AC2` | in that template, each line that names a setting starts with `#`, and each setting has exactly one line `^#\s*NAME=` | `<line number>: <line>` |
| `R4.AC3` | for each `bin/telemetry.py` in a document, the text after it up to the first of: a `` ` ``, another `bin/`, a `;`, a `,`, a `.` followed by a blank or the end of the line, the end of the line. Each match of `(?<![A-Za-z0-9_-])--?[A-Za-z][A-Za-z0-9-]*` there is an option of the usage. So `bin/telemetry.py, then bin/factory status --json` checks no option of `bin/factory status` | `<file>: <option>` for each |
| `R4.AC4` | each `OTEL_EXPORTER_OTLP_ENDPOINT` followed by `=` gives a value: the text between quotes when one follows, the text up to the matching `>` when `<` follows, otherwise the text up to a blank, a `` ` `` or the end of the line, without the `.`, `,`, `;`, `:` and `)` that end it, so `http://localhost:4318.` at the end of a sentence is `http://localhost:4318`. It is empty, or a placeholder `<…>`, or a URL whose `urlsplit(...).hostname` is `127.0.0.1`, `localhost` or `::1` | `<file>: <value>` for each |
| `R4.AC5` | each file of `scripts/` whose name does not start with `factory-` and does not match `^telemetry_[a-z0-9_]+\.py$` (a module of `bin/telemetry.py`) is the first cell of a row of the table under `## Scripts` of `SKILL.md`, written `` `bin/<name>` `` | `<name>` for each |

**Revision `telemetry-modules` (round `wf-r3`).** The code of `bin/telemetry.py` is in fifteen modules, `scripts/telemetry_*.py`, which the row of `bin/telemetry.py` names together. Today the check of `R4.AC5` leaves out every name that starts with `telemetry_` (`tests/lint.sh`, `not name.startswith("telemetry_")`), so an unlisted `scripts/telemetry_extra.sh` passes. The revision replaces that test with the pattern of the table above, `re.fullmatch(r"telemetry_[a-z0-9_]+\.py", name)`, the definition of a module in the requirements. The comment after the check says the same. `tests/lint.test.sh` gains the two cases of the table below, closed by one line printed only when both held, `ok    exactly the modules of bin/telemetry.py are exempt (otel-docs-and-integration-tests R4.AC5)`, so that one proof step reads them (round 0, findings 3.2 and 3.4). `tests/lint.sh` and `tests/lint.test.sh` are the only files changed (`C7`).

**Block 2: what the documents say.** One check per criterion. A word is matched without regard to case, a name in backticks exactly. *The telemetry section* is the text of `references/running.md` from the `## ` heading that holds `telemetry` to the next `## ` heading. A check of `README.md` or `CHANGELOG.md` is not run when the file does not exist, as the other checks of those pages.

| Check | What is checked |
| --- | --- |
| `R1.AC4` | `assets/factory/PLAN.md` has one line with `OTEL_EXPORTER_OTLP_ENDPOINT`, `FACTORY_OTEL_CAPTURE` and a placeholder `<…>` |
| `R1.AC5` | a list item under `## Decisions reserved to the operator` of that template holds `telemetry`, `full`, `collector` and `machine` |
| `R1.AC6` | the text under `### Round C` of `references/interview.md` holds `telemetry`, `collector` and `FACTORY_OTEL_CAPTURE` |
| `R3.AC1` | a row of the Scripts table starts with `` | `bin/telemetry.py` | `` and holds `--once`, `--daemon`, `--stop`, `--status`, `--sample` |
| `R3.AC2` | a paragraph of `SKILL.md` holds `OTEL_EXPORTER_OTLP_ENDPOINT`, `operator` and a link `](references/running.md` |
| `R3.AC3` | `README.md` has a `## ` heading that holds `telemetry`; its section holds `OTEL_EXPORTER_OTLP_ENDPOINT`, `FACTORY_OTEL_CAPTURE`, `metadata`, `full` and a link `](references/running.md` |
| `R3.AC4` | the settings table of the telemetry section has a row for each setting, each cell not empty |
| `R3.AC5` | a sentence of the section holds `factory.env` and `environment` |
| `R3.AC6` | the section holds `bin/factory agents up`, `--status`, `bin/factory status`, `--stop` and `bin/factory close` |
| `R3.AC7` | the section holds `full`, `[REDACTED]`, `64 KB` and `truncated` |
| `R3.AC8` | the section holds `factory.round.id`, `trace of the round` and `link` |
| `R3.AC9` | the catalog table has at least one row; each row has one name in backticks, a kind of `span`, `log` or `metric`, and a Written by cell not empty; no name is in two rows |
| `R3.AC10` | the files table has rows for `events.jsonl`, `cursors.json` and `lifecycle.json`, each with its second cell not empty |
| `R3.AC11` | the text of `## 2. pi` of `references/agent-clis.md` holds `bin/telemetry.py` and `~/.pi/agent/sessions/` |
| `R3.AC12` | the text of `## 3. Claude Code` holds `bin/telemetry.py`, `~/.claude/projects/` and `CLAUDE_CONFIG_DIR` |
| `R3.AC13` | an entry of `CHANGELOG.md`, the text from one `## [` heading to the next, holds `bin/telemetry.py` and `OTEL_EXPORTER_OTLP_ENDPOINT`; the entries are read in the order of the file, `## [Unreleased]` first (revision `changelog-release`) |

These checks see words, not meaning. Whether a row says what a setting changes, or a sentence says that the environment wins, is read by the reviewer at code review (`NFR5`). `R3.AC14` is the check of the version that `lint.sh` already has (`tests/lint.sh`, the block after "The version of the skill is written twice"): it compares the `version:` of `SKILL.md` with the first `## [<number>]` heading of `CHANGELOG.md` and prints the number it found, so it names no fixed number. It stays as it is.

**Revision `changelog-release` (round `wf-r3`).** Today the check of `R3.AC13` reads only the text under `## [Unreleased]` (`tests/lint.sh`, the block that sets `CHANGES`), so the release of the round, which leaves that entry empty, fails it. The revision splits `CHANGELOG.md` at each line that starts with `## [`, and `CHANGES` becomes the text of the first entry, in the order of the file, that holds both `bin/telemetry.py` and `OTEL_EXPORTER_OTLP_ENDPOINT`. When no entry holds both, `CHANGES` is empty and the check fails with the line `no entry of CHANGELOG.md names bin/telemetry.py and OTEL_EXPORTER_OTLP_ENDPOINT`. Its descriptive line becomes `CHANGELOG.md describes the telemetry under Unreleased or a numbered entry`, so that a proof can tell the revised check from the old one; the closing line `criterion holds (otel-docs-and-integration-tests R3.AC13)` does not change. The check of `NFR5` already reads `CHANGES` as "the `CHANGELOG.md` entry" of the telemetry texts, so after the revision it reads the entry that describes the telemetry, wherever that entry is, and not an empty `## [Unreleased]`. That part has its own case in `tests/lint.test.sh` (round 0, finding 0.1): a lint that kept giving `NFR5` the text under `## [Unreleased]` would, after a release, read no changelog text and still pass, because the check of `NFR5` leaves out a text that is empty (`if CHANGES:`). `tests/lint.sh` and `tests/lint.test.sh` are the only files of the checks that change (`C8`).

### The release of the round (revision `changelog-release`)

The round releases the skill as `0.3.0` (decision 44 of round `wf-r3`). The section "A release" of `CONTRIBUTING.md` lists the places of a version: three files, and the tag. The release changes those three files, and the example of `README.md` that names a tag (round 0, finding 0.4):

- `SKILL.md`: `version: "0.3.0"` in the front matter;
- `CHANGELOG.md`: a heading `## [0.3.0] - <the day of the release>` right under `## [Unreleased]`, so that every entry of `## [Unreleased]` is under it and `## [Unreleased]` stays, empty. The day is that of the commit of the release, as each earlier entry carries the day of its tag; if the tag falls on a later day, the heading gets that day, in one edit (round 0, finding 0.3);
- `scripts/telemetry_core.py`: `VERSION = "0.3.0"`, which `otel-core-and-exporter#R2.AC12` holds equal to `SKILL.md` (`tests/telemetry.test.sh`);
- `README.md`, not a place that "A release" lists: the example tag of "install one version" becomes `v0.3.0`, the version that the tag of the release will name.

The tag and the GitHub release are not files of the repository: the operator's assistant makes them after the merge (PLAN.md, Goal). The release is the last change before the final verify of the round, after the change of the checks above, so that `tests/lint.sh` passes on every commit.

### The cases of `tests/lint.test.sh` (`R4.AC6`)

Each case uses the file's own `copy` and `caught`, and names its criterion with the same marker:

| Case | Break | Lint fails on | And names |
| --- | --- | --- | --- |
| `R4.AC1` | `README.md` names `**OTEL_EXPORTER_OTLP_TRACES_ENDPOINT**`, in bold | block 1, `R4.AC1` | the variable |
| `R4.AC1`, contrast | `README.md` names `OTEL_EXPORTER_OTLP_*` | no line of `R4.AC1` | — |
| `R4.AC2` | the template loses its line of `OTEL_EXPORTER_OTLP_TIMEOUT` | `R4.AC2` | the variable |
| `R4.AC3` | `references/running.md` writes `bin/telemetry.py --flush` | `R4.AC3` | `--flush` |
| `R4.AC3`, contrast | `references/running.md` writes `Run bin/telemetry.py, then bin/factory status --json.` | no line of `R4.AC3` | — |
| `R4.AC4` | `README.md` writes `OTEL_EXPORTER_OTLP_ENDPOINT=http://192.0.2.20:4318`, an address of a documentation range (RFC 5737): no LAN address is written in a tracked file (`C6`) | `R4.AC4` | `README.md` |
| `R4.AC4`, contrast | `README.md` writes the endpoint as `http://127.0.0.1:4318`, `http://localhost:4318`, `http://[::1]:4318` and `<collector>`, and in a sentence that ends `OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318.` | no line of `R4.AC4` | — |
| `R4.AC5` | an executable `scripts/extra.sh` | `R4.AC5` | `extra.sh` |
| `R4.AC5`, revision `telemetry-modules` | two executable files that no row names, `scripts/telemetry_extra.sh` and `scripts/telemetry_extra.py.sh`: only an anchored pattern catches the second (`re.match` and `str.startswith` let it pass) | `R4.AC5` | `telemetry_extra.sh` and `telemetry_extra.py.sh` |
| `R4.AC5`, revision `telemetry-modules`, contrast | an executable `scripts/telemetry_extra.py`, which no row names | no line of `R4.AC5` | — |
| block 2 | `references/running.md` without its telemetry section | the lines of block 2 | — |
| `R3.AC13`, revision `changelog-release` | `CHANGELOG.md` without its lines that name `OTEL_EXPORTER_OTLP_ENDPOINT`, so that no entry names both words | `R3.AC13` | — |
| `R3.AC13`, revision `changelog-release`, contrast | two later releases: right under the line `## [Unreleased]`, the lines `## [9.9.9] - 2026-12-07`, `### Fixed`, `- A later fix.` and `## [9.9.8] - 2026-12-06`, and `version: "9.9.9"` in `SKILL.md`; whether the tree is before or after the release of the round, the telemetry is then under a numbered entry that is not the newest | none: the lint passes, with the lines of `R3.AC13` and `NFR5` | — |
| `NFR5`, revision `changelog-release` | the copy of two later releases, with an em dash written at the end of the first line that names `OTEL_EXPORTER_OTLP_ENDPOINT`: the dash is in the entry of the telemetry, under a numbered entry that is not the newest | `NFR5` | `CHANGELOG.md: an em dash` |

The three cases are closed by one line printed only when all three held, `ok    the telemetry stays described in CHANGELOG.md after a release (otel-docs-and-integration-tests R3.AC13)`, as the cases of `R4.AC5` are. They come after the closing line of `R4.AC6` (`crit R4.AC6 "$all"`) and before `finish`, so that a failure of theirs does not fail the closing line of `R4.AC6` (round 0, finding 0.5). The copy is edited with `awk` into a new file, then moved: no `sed -i` (`NFR1`). The em dash is written by `printf '\342\200\224'`, so no dash is in the source of the test.

### `factory-setup` Go tests (`R1.AC1`, `R1.AC3`, `R2`)

In stage 3, `tests/init.test.sh` is removed and replaced by Go tests under `internal/setup` (`factory-setup`, approved tasks `3b6c811`, extended by E):

- `R1.AC1` and `R1.AC3`: `TestSetup_R2_AC7_` (`./internal/setup`) creates a round via `setup.Run` with every OTel env var unset, verifies `round.Folder.TelemetryEnabled()` is false and `python3 -B bin/telemetry.py --status` reports disabled naming `OTEL_EXPORTER_OTLP_ENDPOINT` without creating `state/telemetry/`, then uncomments the `OTEL_EXPORTER_OTLP_ENDPOINT` line from `factory.env` with a loopback URL and verifies `TelemetryEnabled()` is true and `bin/telemetry.py --status` reports enabled naming that URL.
- `R2.AC1` and `R2.AC2`: `TestSetup_OtelDocs_R2_AllTelemetryModules` (added by E in `internal/setup` alongside `TestSetup_R2_AC6_`, which checks `telemetry.py` and `telemetry_core.py` after `--update-scripts`) globs `scripts/telemetry_*.py` plus `scripts/telemetry.py`, asserts every file exists executable and byte-equal immediately after initial `factory init` (`R2.AC1`), and removes `bin/telemetry.py` plus a module and verifies `factory init --update-scripts` restores them executable and byte-equal (`R2.AC2`), without `telemetry-hook.sh`.

### `tests/formats.test.sh` (`R5`)

A section "The lines that the telemetry reads", before the section of the Repositories table. It turns telemetry on only on its own command lines (`OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:<port>` of a mock collector of its own), so the sections before and after it run with telemetry disabled. `HERDR_ENV`, `CLAUDE_CONFIG_DIR` and the proxy variables (`http_proxy`, `https_proxy`, `HTTP_PROXY`, `HTTPS_PROXY`, `ALL_PROXY`, `all_proxy`) are unset on those lines, `no_proxy` and `NO_PROXY` are `127.0.0.1`, `HOME` is `$SCRATCH/home`, and `TZ=UTC`: a proxy of the person who runs the tests never sees the request to the mock.

1. `board/events.jsonl` is written first as a valid canonical event log covering all 10 phases of the `Phases:` line of `assets/factory/board/STATUS.md` (`A1` in `spec`, and `P1`..`P9` in `queued`, `preparation`, `reproduction`, `round 0`, `implementation`, `review`, `ready`, `integrated`, `delivered` — using a canonical `delivery.merged` JSONL event for `delivered`, with the `delivered` item's `merge.done` before `delivery.merged` and the `integrated` item's `merge.done` after `delivery.merged`), and verified read-only with `bin/factory log verify`. Then `board/STATUS.md` is written from the template (so `bin/factory` does not overwrite the template lines of `R5.AC2`–`R5.AC4`, while `bin/factory status --json` reads `board/events.jsonl` and `scripts/telemetry_board.py` reads the template-filled `board/STATUS.md`): under `## Items`, one item per phase of the template's `Phases:` line, item `A1` in `spec` with the Feature cell taken from the template (`<name> (Walden: <feature>, revision)` filled with `feat-a`, as the section on the Feature cell does), the other items `P1`, `P2`, … in the other phases; under Decisions, Blocking and Non-blocking, the decision, question and default lines taken from the template with the `given` helper, filled as that section fills them (question 8 of `A1`, choice 9 of `A1`, decision of question 7 asked `2026-11-20 10:00` and decided `2026-11-20 16:00`).
2. `board/A1-feat-a.md` from `board/_ITEM.md`, with the finding row taken from the template and filled `1.2`, `minor`, `t-implementer`, `open` (the `row` and `put` helpers). `RETRO.md` gets, under `## Signals`, the line given by the template, filled with `2026-11-20 18:00`, `t-spec`, a fact and `board/A1`.
3. A pi session under `$SCRATCH/home/.pi/agent/sessions/--<the factory path, "/" as "-">--/`: a `session` line, a prompt that is the spec agent's prompt of `$F/roles/orchestrator.md` (the text between the quotes after `herdr agent prompt t-spec "`), with `<id>` as `A1` and `<feature>` as `feat-a`, and an assistant response after it.
4. `bin/factory lock fmt -- true` in `$WT`.
5. `bin/telemetry.py --sample`, then `bin/telemetry.py --once`; the checks read the requests of the mock.

The `bin/factory` command-checking loop in `tests/formats.test.sh` also adds `worktree | agents | delivery` to its two-word subcommand `case` statement, accepts bare group commands (when `words[1]` is empty or an alternation token such as `bin/factory agents` in `references/running.md`) by verifying `^usage: factory <group> <command>` instead of rejecting `^commands:$` (while still verifying concrete two-word subcommands have no `^commands:$`), and stops extracting `--<option>` tokens at bare `--` so arguments of a wrapped command in `bin/factory lock <res> -- <cmd>` are not checked against `factory lock --help`.

| Criterion | Observed in what the mock received |
| --- | --- |
| `R5.AC1` | the `agent.turn` span has the `traceId` of `A1` and `factory.item.source` = `prompt` |
| `R5.AC2` | one `operator.question` log with `operator.question.number` = `8` and the `traceId` of `A1` |
| `R5.AC3` | the `operator.question` log of number `9` has `operator.question.by_default` = `true` |
| `R5.AC4` | one `operator.decision` log with `wait_seconds` = `21600` and `operator.decision.outcome` = `as recommended` |
| `R5.AC5` | one `review.finding.opened` log with `review.finding.id` `1.2`, `.severity` `minor`, `.owner` `t-implementer`, `.state` `open` |
| `R5.AC6` | one `retro.signal` log with `retro.who` = `t-spec` and `retro.source` = `board/A1` |
| `R5.AC7` | for each phase of the template's list, a `factory.items` point whose `factory.item.phase` is that phase with `_` for a space |
| `R5.AC8` | the `lock.run` span has the `traceId` of `A1` |

The trace identifiers are computed by the test with `hashlib`, from the formulas of `otel-core-and-exporter` ("Identifiers"): the round from the real path of `$F` and its `ROUND`, the item from the round. Each check ends its name with the marker of its criterion. The section reads the requests with a short inline Python, as `tests/telemetry.test.sh` does.

### `tests/telemetry-round.test.sh` (`R6`, `R7`)

A new file in the frame of `tests/telemetry.test.sh`: `bash tests/telemetry-round.test.sh <criterion> …` runs only the named criteria and fails on an unknown name; one function per criterion; each check ends its name with `(otel-docs-and-integration-tests <criterion>)`; a criterion ends with `ok    criterion holds (otel-docs-and-integration-tests <criterion>)` only when at least one check ran and none failed; run whole, the file ends with `every criterion of otel-docs-and-integration-tests holds (16)`. It unsets every `OTEL_*`, `FACTORY_OTEL_CAPTURE`, `CLAUDE_CONFIG_DIR`, `HERDR_ENV` and proxy variable, sets `no_proxy=127.0.0.1` and `PYTHONDONTWRITEBYTECODE=1`, and runs every Python with `-B`.

**Three runs of the round.** The round of the requirements runs in three modes. Each mode runs at most once per run of the file, the first time a criterion asks for it, in a folder of its own under the file's scratch folder; the criteria read what it left there.

| Mode | `factory.env` | The mock collector | Criteria |
| --- | --- | --- | --- |
| `full` | endpoint of the mock, `FACTORY_OTEL_CAPTURE="full"` | answers 200 | `R6.AC1` to `R6.AC9`, `R7.AC2` to `R7.AC4` |
| `metadata` | endpoint of the mock, no capture line | answers 503 until `bin/factory close` has returned; then 200, and the round ends with one `bin/telemetry.py --once` | `R6.AC10`, `R7.AC1` |
| `off` | no endpoint | listens, answers 200 | `R7.AC5`, `R7.AC6` |

**The round**, the same in each mode. Its folder `R` holds the factory, the home, the product, the mock and the outputs. The environment of every step: `HOME=$R/home`, `CLAUDE_CONFIG_DIR=$R/home/claude`, `PATH` with the stand-ins first, `FAKE_HERDR=$R/herdr.json`, `HERDR_WORKSPACE_ID=w1`.

0. *Setup.* The factory `$R/factory`, made by `"$FACTORY_BIN" init "$R/factory" --skill "$SKILL" --name "e2e round" --prefix t` (reusing `tests/lib.sh`'s built `FACTORY_BIN`), with `LOCK_DIR` in `$R/locks`. Stand-ins: `herdr`, the one of `tests/hooks.test.sh#agents_setup` (tabs, panes and agents in `$FAKE_HERDR`), copied; `osascript` and `notify-send`, which exit 0; a subcommand-aware JSON stand-in `walden` that prints `{"ok":true,"result":{"documents":[{"name":"requirements.md","status":"in-review","fresh":true},{"name":"design.md","status":"in-review","fresh":true},{"name":"tasks.md","status":"in-review","fresh":true}]}}` with exit 0 on `walden status <feat> --json`, and exits 0 on `review approve` and `release check`. `team.tsv`: `t-orch` (`orchestrator`, `pi`), `t-spec` (`spec`, `pi`), and `t-reviewer` (`reviewer`, `claude`). The repository `app` and its worktree `wt/app/feat`, made by `bin/factory worktree add`, with `.walden/specs/feat/requirements.md` committed in it (`tgit`), so the worktree is clean when `bin/factory preflight` reads it. `hooks/r-dirty.post.sh` holds `false`. Using a temporary `state/panes.tsv` row for `t-orch` and `HERDR_PANE_ID` set to that pane, `bin/factory item add A` (worktree `app=wt/app/feat`, feature `feat`), `bin/factory assign A --to t-spec --step spec`, and `bin/factory item add B` (worktree `app=wt/app/other`, left in `queued` so no unused second worktree is required) populate `board/events.jsonl` and its generated `board/STATUS.md` and `board/A-feat.md`; the temporary `state/panes.tsv` is then removed before step 1 so `bin/factory agents up` writes the live panes of `t-orch`, `t-spec`, and `t-reviewer`. The product `$R/product`, made by `"$FACTORY_BIN" init --new-product "$R/product" --skill "$SKILL"`. The mock collector in `$R/mock`, its answer set, its port in `factory.env` as the mode says.
1. `HERDR_ENV=1 bin/factory agents up` (starts `t-orch`, `t-spec`, and `t-reviewer`, recording their live panes in `state/panes.tsv`). Its standard output is kept: in `full` and `metadata` it holds `telemetry: daemon started (pid N)`; `N` goes into the list of pids that the file kills at its end.
2. In `wt/app/feat`: `bin/factory lock r-ok -- true <command marker> "Bearer <token>"`; `bin/factory lock r-timeout --run-timeout 1 -- sleep 30 > /dev/null`, its standard output to `/dev/null` so that no pipe of the caller stays open while the stopped command ends; `bin/factory lock r-dirty -- true`, whose post hook fails, so `r-dirty` is left dirty (silenced by `FACTORY_NOTIFY_SILENT=1` from `tests/lib.sh`).
3. `bin/factory approve A requirements` (run with `HERDR_PANE_ID` unset as assistant against the JSON stand-in `walden`); `bin/factory preflight $R/factory/wt/app/feat feat`.
4. `env -u FACTORY_NOTIFY_SILENT HERDR_ENV=1 bin/factory notify "a decision waits" "<notify marker>"` (against stand-in `herdr`/`osascript`/`notify-send` first on `PATH`).
5. Blocking question 1 of item `A` (holding the question marker and a `ghp_` token) and non-blocking question 2 of item `B` are recorded through `bin/factory ask --item A --file <q1.json>` and `bin/factory ask --item B --file <q2.json>` with `HERDR_PANE_ID` set to `t-orch`'s pane from `state/panes.tsv` (updating both `board/events.jsonl` and `board/STATUS.md`). `HERDR_ENV=1 bin/telemetry.py --sample`.
6. Item `A` moves to `round 0` (`bin/factory assign A --to t-reviewer --step round0 --on design`, run with `t-orch`'s pane), question 1 is answered (`bin/factory answer 1 --by operator --text "A <decision marker>"`, omitting `--changed` so the decision is recorded as recommended, run with `HERDR_PANE_ID` unset as assistant), item `A` gets a finding (`bin/factory review submit A --file <round.json>`, run with `t-reviewer`'s pane from `state/panes.tsv`, with `round: 0`, `on: "design"`, `commits: {"app": "<HEAD of wt/app/feat>"}`, and one `major` finding owned by `t-spec` holding `<finding marker>`), and `RETRO.md` gets a signal (`bin/factory signal "<fact holding signal marker>" --source "board/A"`, run with `t-spec`'s pane or unset).
7. The sessions, each written whole under another name and renamed into its folder, so a reader never meets half a file:
   - pi, under `$R/home/.pi/agent/sessions/--<the factory path, "/" as "-">--/`: `session`; `session_info` named `t-spec`; the prompt `Item A: <pi marker> …`; a response with a `toolCall`; its `toolResult`; a `compaction`.
   - Claude Code, under `$R/home/claude/projects/<the factory path, each character not a letter, digit or "-" as "-">/`: a prompt that names no item; a response whose `tool_use` reads `<factory>/wt/app/feat/README` with an argument that holds the arguments marker; its `tool_result`, whose text holds the result marker and an `sk-` key; a prompt after it, which completes the response.
8. In the background, from the factory folder, `bin/factory lock r-held -- sh -c '<touch $R/held; wait for $R/release>'`; once `$R/held` exists, `HERDR_ENV=1 bin/telemetry.py --sample`; then `$R/release`, and the call is waited for.
9. `HERDR_ENV=1 bin/factory agents remove t-reviewer`.
10. `bin/factory close --product $R/product`, with `HERDR_ENV` unset, as the tests of that command run it.
11. In `metadata` only: the answer of the mock becomes 200, and `bin/telemetry.py --once` runs.

The exit status of each step is written in `$R/steps`, one line `<step> <status>`. Expected: 0 for every step but `r-timeout` (124) and `factory preflight` (0 or 1: it may refuse the head, and its span is written either way). Each criterion checks this list first, with the expected statuses written in the test, so a round whose stand-in broke fails every criterion instead of passing one on nothing.

The markers (nine) are words of letters and digits, starting with `zq`, such as `zqcommand71`: no `-` or `_`, and none of the words that `otel-core-and-exporter` treats as a secret key, so that no rule of redaction meets them. The secrets (a `Bearer` token, a `ghp_` token, an `sk-` key) are built at run time from parts, as `tests/telemetry.test.sh` builds its token, so that no secret-shaped text is in a tracked file.

**The oracles.** The expected identifiers are computed by the test with `hashlib` from the formulas of `otel-core-and-exporter`: `round_id` from the real path of `$R/factory` and `e2e round`, the traces of the round, of `A` and of `B` from it. What the mock received is read with a short inline Python over `requests.jsonl`: the spans, the logs (by `event.name`), the metrics, the resources, the text of each body, the status each request was answered. Nothing imports `scripts/telemetry.py`.

| Criterion | Mode | Check |
| --- | --- | --- |
| `R6.AC1` | full | at least one record of each of the eleven names; each received record of those names has the trace of `A`, except the two the round made for others: the `lock.run` whose `lock.resource` is `r-held` (from the factory folder: the round) and the `operator.question` of number `2` (item `B`) |
| `R6.AC2` | full | the `agent.turn` span whose `agent.kind` is `claude` has the trace of `A` and `factory.item.source` = `path` |
| `R6.AC3` | full | the `operator.question` log of number `2` has the trace of `B`, which differs from that of `A` |
| `R6.AC4` | full | at least one log of each of the five names, and each has the trace of the round |
| `R6.AC5` | full | each `agent.turn` span with the trace of `A` has exactly one link, whose `traceId` is that of the round |
| `R6.AC6` | full | every resource of every request has `factory.round.id` equal to the computed `round_id` |
| `R6.AC7` | full | at least one point of each of the seven metrics |
| `R6.AC8` | full | after step 10, the pid printed at step 1 is not a running process (`kill -0`), no process's command line holds the factory's `bin/telemetry.py` (`ps -Aww -o pid=,command=`), and `bin/telemetry.py --status` prints `pending: events.jsonl 0 bytes` |
| `R6.AC9` | full | the names received (span names, values of `event.name`, metric names) are a subset of the first cells of the catalog table of `$SKILL/references/running.md`; and the same comparison, on a copy of that file without the row of `agent.compaction`, fails and names it |
| `R6.AC10` | metadata | at least one request was answered 503; each `spanId` of a span received in any request is in exactly one request answered 200; the span names in requests answered 200 include the seven span names of `R6.AC1` |
| `R7.AC1` | metadata | the round sent requests, and no body holds any of the nine markers |
| `R7.AC2` | full | each of the nine markers is in a body |
| `R7.AC3` | full | no body holds any of the three secrets; the `command` of the `lock.run` of `r-ok`, the `operator.question.text` of question 1 and the `gen_ai.tool.call.result` of the Claude Code call each hold `[REDACTED]` |
| `R7.AC4` | full | no body holds the real path of `$R/factory` or the value of `HOME` |
| `R7.AC5` | off | the mock received no request |
| `R7.AC6` | off | `$R/factory/state/telemetry` does not exist, and no process's command line holds the factory's `bin/telemetry.py` |

In `full` the daemon and `bin/factory close` can both send a record: a daemon stopped between a 2xx and its cursor sends it again later, with the same identifiers (`otel-core-and-exporter`, at least once). So the checks of `full` count names and traces, never requests. The one check that counts deliveries, `R6.AC10`, runs in `metadata`, where no request is answered 200 before the daemon is stopped.

No process is left: the file kills, at its end, every pid it listed (the mocks, the daemons that `up` printed, a background call), as `BG_PIDS` of `tests/lib.sh` does; the round's own steps stop what they start (`bin/factory close` stops the daemon; `--run-timeout` stops `sleep 30`; `r-held` is released). No step reaches an address other than `127.0.0.1`, and none reaches a real Herdr, a session of the person who runs the tests, or the lock folder of the machine (`NFR2`).

### Shared files

- **Stage-3 revision `setup-out` (item E) merge order:** E merges **after F (`factory-lock`), G (`factory-worktree`), H (`factory-agents`), and I (`factory-setup`) are integrated** (and after K1/K2). F–I provide `bin/factory lock`, `bin/factory worktree`, `bin/factory notify`, `bin/factory agents` (including `agents kinds --json`), and `bin/factory init` without touching `SKILL.md`, `references/running.md`, `README.md`, `tests/lib.sh`, `tests/lint.sh`, `tests/lint.test.sh`, `tests/formats.test.sh`, or `tests/telemetry-round.test.sh`; E updates those documents and tests and removes the 8 replaced scripts and 6 Bash test files.

## Options Considered

1. **Where the checks of the documents live. Chosen: `tests/lint.sh`.** The facts of `R1.AC4` to `R1.AC6` and `R3` must keep holding at every change, need no factory, and fit what `lint.sh` already holds (the names, links and prompt sections of the documents). Rejected: the new test file, which `C2` keeps for the end-to-end check; a second new file, which `C2` does not allow.
2. **The round. Chosen: three modes, each run once per run of the file and read by several criteria.** One round per criterion would run it sixteen times. One round for everything cannot hold `full` and `metadata` at once, nor enabled and disabled. Joining the 503 run to `metadata` costs nothing to `R7.AC1`: every body counts, those answered 503 included.
3. **The settings that the lint knows. Chosen: `SETTINGS` of `scripts/telemetry.py`, read with `ast`.** The lint then holds the documents to the code, as `R4` asks; a list written in the lint would be a third copy of the eight names. The cases of `lint.test.sh` use literal names, so the oracle of `R4` does not come from the code.
4. **The usage. Chosen: the output of `bin/telemetry.py --help`.** It is what a user reads. Parsing `USAGE` in the source would read a constant that the script could stop printing.
5. **The catalog. Chosen: a table with a fixed header in the telemetry section.** The requirements place it there; the header lets the lint and the round find it among the three tables of the section.
7. **Revision `changelog-release`: where the telemetry may be described. Chosen: any entry of `CHANGELOG.md`.** Rejected: the newest numbered entry, as decision 45 first named it, which holds at the release of `0.3.0` and fails at the next one, when `## [0.3.0]` becomes the second numbered entry; and `## [Unreleased]` only, the old check, which no release can pass. Rejected also: a version written in the proof, the old step of `R3.AC14`, which every release would break.
8. **Revision `changelog-release`: how the release is proven. Chosen: a task with a delivery proof.** The version `0.3.0` in the three files that "A release" lists, and in the example of `README.md`, is a fact about what this release shipped, and a proof that names it would fail at the next release. A delivery proof is proven once on the committed tree, then reads `delivered`. The checks that must keep holding (`R3.AC13`, `R3.AC14`, `otel-core-and-exporter#R2.AC12`) are proven by their own regression steps, which name no number.
6. **The Herdr stand-in. Chosen: a copy in the new file.** A shared stand-in would be a new file and changes to `tests/agents.test.sh` and `tests/hooks.test.sh`, outside `C2`.

## Simplicity And Elegance Review

- No script changes, no new helper file, no environment variable. The checks use the public commands (`--status`, `--help`, `--sample`, `--once`, `bin/factory agents`, `bin/factory lock`, `bin/factory notify`, `bin/factory init`, `bin/factory worktree`, `bin/factory status`, `bin/factory approve`, `bin/factory preflight`, `bin/factory close`) and what a backend receives.
- The lint blocks reuse the `documents` array, the output pattern and the `pass` and `fail` of `tests/lib.sh`; the new cases reuse `copy` and `caught`; the agent CLI check queries `factory agents kinds --json`.
- The end-to-end file has one function that runs a round, parametrised by its mode, and sixteen short functions that read what the mock received.
- Not added: a check that each catalog name appears in `scripts/` (the round already proves each name it receives is in the catalog), a documentation-only test file, a stand-in for `bin/factory status` (the real one runs, with the Herdr stand-in).

## Failure Modes And Tradeoffs

- **A dependency changes after this design.** Each stage-3 feature (F–I) merges into integration before E's tasks run.
- **The lint checks words, not meaning.** A section that holds the names and says something wrong passes. The reviewer reads the text at code review (`NFR5`). Accepted: a check of meaning would need a model.
- **The lint refuses some honest texts.** A document that names an `OTEL_` variable to say that the factory does not read it fails `R4.AC1`; it must write the family with `*`. An endpoint given in prose, without `=`, is not checked by `R4.AC4`; the rule of `C6` and the reviewer cover it.
- **The lint runs `scripts/telemetry.py --help` and `factory agents kinds --json`.** A script or binary that cannot run fails the lint, where before only syntax was checked. Accepted: the usage and CLI kinds are what the documents must agree with.
- **Two copies of the Herdr stand-in** (`tests/hooks.test.sh`, `tests/telemetry-round.test.sh`; `tests/agents.test.sh` is removed in stage 3). A change of the Herdr calls of `bin/factory agents` must be made in both. Accepted within `C2`; a shared helper is a later maintenance item.
- **Duplicates in `full`.** The daemon and `bin/factory close` may both deliver a record (at least once). The checks of `full` are on names and traces; only `R6.AC10`, in `metadata`, counts deliveries.
- **The 503 run.** The daemon retries every 5 seconds during the round: a few more requests, all answered 503. `bin/factory close` reports that the export failed and exits 0, as `script-event-hooks` specifies; the `--once` that follows sends everything once.
- **A Claude Code response held for 60 seconds** would make the round wait. The session holds a prompt after the response, so the response is complete when it is read, and no step waits for the clock.
- **Timing.** The round waits for files (`$R/held`, the port of the mock), never for a fixed time. `--run-timeout 1` bounds `sleep 30`. The checks read the mock after `bin/factory close` returned, so every request is in `requests.jsonl`.
- **Revision `telemetry-modules`: a file named like a module that a user runs**, such as an executable `scripts/telemetry_cleanup.py` written as a tool, passes the check of `R4.AC5` unlisted. Accepted (requirements, assumed note): the review of a change that adds a file to `scripts/` sees it, and the row of `bin/telemetry.py` says that its modules are imported and never run.
- **Revision `changelog-release`: an entry that names both words in passing**, such as a later Fixed line about `bin/telemetry.py` and `OTEL_EXPORTER_OTLP_ENDPOINT`, makes the check pass even if the Added entry of the telemetry were deleted. Accepted: the words are the check's view of the description, as for every check of Block 2, and the reviewer reads the text (`NFR5`).
- **Revision `changelog-release`: a release that forgets one place of the version.** `tests/lint.sh` catches `SKILL.md` against `CHANGELOG.md`, and `tests/telemetry.test.sh` (`otel-core-and-exporter#R2.AC12`) catches `VERSION` against `SKILL.md`. The example of `README.md` and the tag are not checked: the delivery proof of the release reads the example once, and the tag is the assistant's.
- **Cost.** A round takes about 10 to 20 seconds; the whole file, three rounds, about a minute; one criterion alone, one round. `lint.test.sh` takes about 80 seconds today, and its seven new cases add about 20.

## Verification Plan

Every criterion is proven by a check whose name ends with `(otel-docs-and-integration-tests <criterion>)`, in the file below, through the command a user or a contributor runs:

| Criteria | File | What the check observes |
| --- | --- | --- |
| `R1.AC2`, `R1.AC4` to `R1.AC6`, `R3.AC1` to `R3.AC13`, `R4.AC1` to `R4.AC5` (the tree as it is) | `tests/lint.sh` | the documents and templates of the tree |
| `R3.AC14` | `tests/lint.sh` | its existing line `SKILL.md and CHANGELOG.md give the same version, <number>`, matched without its number |
| `R3.AC13`, `R3.AC14`, `NFR5`, revision `changelog-release` | `tests/lint.test.sh` | the lint on a copy with no entry of the telemetry (its `FAIL` line), on a copy with two later releases (exit 0), and on that copy with an em dash in the entry of the telemetry (the `FAIL` line of `NFR5`), and the closing line of the three; the existing case of a `SKILL.md` with another version (the `FAIL` line of the version) runs in the same file |
| the release of the round (`R3.AC13`, `R3.AC14`, as delivered) | `tests/lint.sh`, `tests/telemetry.test.sh` (`otel-core-and-exporter#R2.AC12`), and a read of the heading, the constant and the example of `README.md` | once, on the committed tree: a delivery proof |
| `R4.AC1` to `R4.AC6` | `tests/lint.test.sh` | the lint on a copy of the tree broken in one way: its `FAIL` line and the name in it |
| `R1.AC1`, `R1.AC3`, `R2.AC1`, `R2.AC2` | `./internal/setup` (`TestSetup_R2_AC7_`, `TestSetup_OtelDocs_R2_AllTelemetryModules`, `TestSetup_R2_AC6_`) | a factory that `factory init` made: `TelemetryEnabled()`, `--status`, all `scripts/telemetry*.py` files immediately after init (`R2.AC1`) and after `--update-scripts` restore (`R2.AC2`) |
| `R5.AC1` to `R5.AC8` | `tests/formats.test.sh` | lines taken from the templates and roles, read by the telemetry; what a mock collector received |
| `R6.AC1` to `R6.AC10`, `R7.AC1` to `R7.AC6` | `tests/telemetry-round.test.sh` | the round of the end-to-end check; what a mock collector received, processes, files |

The expected values come from the test: literals of the requirements (names, numbers, the version), markers and secrets it wrote, and identifiers it computed with `hashlib` from the formulas of `otel-core-and-exporter` (`NFR3`). Each file runs under the default `PATH` and under `PATH=/usr/bin:/bin:/usr/sbin:/sbin` (`NFR1`), and leaves no bytecode in `scripts/` or `tests/`. The end-to-end proof of the feature is the repository's own command, `tests/run.sh`, at integration, with `tests/lint.sh` among its files.

### Testability Matrix

Mode: review of the drafted design (updated for stage-3 revision `setup-out`: `bin/factory init`, `bin/factory lock`, `bin/factory notify`, `bin/factory worktree`, and `bin/factory agents` replace the 8 removed stage-3 scripts, and `internal/setup` Go tests `TestSetup_R2_AC7_` and `TestSetup_OtelDocs_R2_AllTelemetryModules` / `TestSetup_R2_AC6_` replace `tests/init.test.sh`). Language: Bash 3.2, Python 3.9 standard library, and Go 1.22 (`bin/factory` built from `./cmd/factory`, `./internal/setup`). Footprint: `scripts/telemetry.py` (`SETTINGS`, `--help`, `--status`, `--sample`, `--once`), `cmd/factory` (`factory-lock`, `factory-worktree`, `factory-agents`, `factory-setup`, `factory-status`, `factory-checks`, `factory-close`), `internal/setup` (`TestSetup_R2_AC7_`, `TestSetup_OtelDocs_R2_AllTelemetryModules`, `TestSetup_R2_AC6_`), `tests/lib.sh` (`FACTORY_BIN_DIR`, `new_factory`, `new_repo`, `wait_for`, `BG_PIDS`, `FACTORY_NOTIFY_SILENT`), `tests/mock-collector.py`, `tests/hooks.test.sh#agents_setup`, `tests/lint.sh`, `tests/lint.test.sh#copy`, `tests/lint.test.sh#caught`, `tests/formats.test.sh#given`, `tests/formats.test.sh#row`, `assets/factory/roles/orchestrator.md`, the templates of `assets/factory/`.

| Criterion | Stimulus | Observation | Oracle | Proof | Loop | Gap |
| --- | --- | --- | --- | --- | --- | --- |
| `R1.AC1` | `factory init` (`TestSetup_R2_AC7_`), settings unset | `TelemetryEnabled()`, `--status` output; no `state/telemetry` | stated words | example | inner loop | none |
| `R1.AC2` | the template as it is | lint line, Block 1 | stated rule | example | inner loop | none |
| `R1.AC3` | template line uncommented with loopback address (`TestSetup_R2_AC7_`) | `TelemetryEnabled()`, `--status` output | the address the test wrote | example | inner loop | none |
| `R1.AC4` | the template as it is | lint line, Block 2 | stated names | example | inner loop | none |
| `R1.AC5` | the template as it is | lint line, Block 2 | stated words | example | inner loop | none |
| `R1.AC6` | `interview.md` as it is | lint line, Block 2 | stated words | example | inner loop | none |
| `R2.AC1` | initial `factory init` (`TestSetup_OtelDocs_R2_AllTelemetryModules`) | `bin/telemetry.py` and every globbed `scripts/telemetry_*.py` module in `bin/` | all 16 files executable and byte-equal to `scripts/` | example | inner loop | none |
| `R2.AC2` | `bin/telemetry.py` and a module removed, `factory init --update-scripts` (`TestSetup_OtelDocs_R2_AllTelemetryModules` + `TestSetup_R2_AC6_`) | restored files in `bin/` | executable and byte-equal to `scripts/` | example | inner loop | none |
| `R3.AC1` | `SKILL.md` as it is | lint line, Block 2 | five stated modes | example | inner loop | none |
| `R3.AC2` | `SKILL.md` as it is | lint line, Block 2 | stated name, word, link | example | inner loop | none |
| `R3.AC3` | `README.md` as it is | lint line, Block 2 | stated names, link | example | inner loop | none |
| `R3.AC4` | running.md as it is | lint line, settings table | eight names, cells filled | example | inner loop | oracle (meaning): settings table; reviewer |
| `R3.AC5` | running.md as it is | lint line, Block 2 | two stated words in one sentence | example | inner loop | oracle (meaning): reviewer |
| `R3.AC6` | running.md as it is | lint line, Block 2 | five stated names | example | inner loop | oracle (meaning): reviewer |
| `R3.AC7` | running.md as it is | lint line, Block 2 | four stated words | example | inner loop | none |
| `R3.AC8` | running.md as it is | lint line, Block 2 | stated name and words | example | inner loop | oracle (meaning): reviewer |
| `R3.AC9` | running.md as it is | lint line, catalog table | three columns per row | example | inner loop | observability: catalog header |
| `R3.AC10` | running.md as it is | lint line, files table | three stated files | example | inner loop | none |
| `R3.AC11` | agent-clis.md as it is | lint line, Block 2 | stated names | example | inner loop | none |
| `R3.AC12` | agent-clis.md as it is | lint line, Block 2 | stated names | example | inner loop | none |
| `R3.AC13` | CHANGELOG.md as it is; copy with no entry of the telemetry; copy with two later releases above it | lint line, Block 2; lint `FAIL` line; lint exit 0 | stated names; versions written by the test | example | checkpoint | controllability (the tree holds one branch at a time): copies in `lint.test.sh` |
| `R3.AC14` | the tree as it is, before and after the release; copy with `9.9.9` in `SKILL.md` (existing case) | lint version line, without its number; lint `FAIL` line | equality of the two numbers; the literal the test wrote | example | inner loop | none |
| `R4.AC1` | copy naming a foreign `OTEL_` name; a family | lint `FAIL` line and detail | literal name | example | checkpoint | none |
| `R4.AC2` | copy without one template line | lint `FAIL` line and detail | literal name | example | checkpoint | none |
| `R4.AC3` | copy writing `--flush` | lint `FAIL` line and detail | literal option | example | checkpoint | none |
| `R4.AC4` | copy with a non-loopback endpoint; loopback contrast | lint `FAIL` line and detail | literal file name | example | checkpoint | none |
| `R4.AC5` | copy with `scripts/extra.sh`; copy with `scripts/telemetry_extra.sh` and `scripts/telemetry_extra.py.sh`; contrast `scripts/telemetry_extra.py` | lint `FAIL` line and detail; no `FAIL` line of `R4.AC5` for the contrast | literal name, written by the test | example | checkpoint | none |
| `R4.AC6` | the five cases | `lint.test.sh` lines | `caught` on the named check | example | checkpoint | none |
| `R5.AC1` | role prompt in a pi session; `--once` | mock: `agent.turn` | `hashlib` trace of `A1`; `prompt` | contract | inner loop | none |
| `R5.AC2` | template question line; `--sample`, `--once` | mock: `operator.question` | number 8; trace of `A1` | contract | inner loop | none |
| `R5.AC3` | template default line | mock: `operator.question` | `true` | contract | inner loop | none |
| `R5.AC4` | template decision line, 10:00/16:00 | mock: `operator.decision` | 21600; `as recommended` | contract | inner loop | controllability (time zone): `TZ=UTC` |
| `R5.AC5` | template finding row | mock: `review.finding.opened` | four literals | contract | inner loop | none |
| `R5.AC6` | template signal line | mock: `retro.signal` | two literals | contract | inner loop | none |
| `R5.AC7` | valid `board/events.jsonl` covering all 10 phases of `assets/factory/board/STATUS.md` (with canonical `delivery.merged` verified by `bin/factory log verify`, `delivered` merged before `delivery.merged` and `integrated` merged after), written before the template-filled `board/STATUS.md` | mock: `factory.items` points | the template's list, `_` for space | contract | inner loop | none |
| `R5.AC8` | template Feature cell; `bin/factory lock` in `wt/app/feat-a` | mock: `lock.run` | `hashlib` trace of `A1` | contract | inner loop | none |
| `R6.AC1` | round, `full` | mock: spans and logs | names; `hashlib` trace of `A` | end-to-end | checkpoint | controllability (daemon, delivery): set-based checks |
| `R6.AC2` | round, `full` | mock: Claude `agent.turn` | trace of `A`; `path` | end-to-end | checkpoint | controllability (60 s hold): prompt after the response |
| `R6.AC3` | round, `full` | mock: question 2 | `hashlib` trace of `B` | end-to-end | checkpoint | none |
| `R6.AC4` | round, `full` | mock: five logs | `hashlib` trace of the round | end-to-end | checkpoint | none |
| `R6.AC5` | round, `full` | mock: links of `agent.turn` | trace of the round | end-to-end | checkpoint | none |
| `R6.AC6` | round, `full` | mock: resources | `hashlib` `round_id` | end-to-end | checkpoint | none |
| `R6.AC7` | round, `full`, a held lock at a sample | mock: metrics | seven stated names | end-to-end | checkpoint | none |
| `R6.AC8` | round, `full`, `bin/factory close` | pid, `ps`, `--status` | pid printed by `up`; 0 bytes | end-to-end | checkpoint | none |
| `R6.AC9` | round, `full` | mock: names; running.md table | catalog rows; contrast copy | end-to-end | checkpoint | observability: catalog header |
| `R6.AC10` | round, `metadata`, 503 then 200 | mock: statuses and span ids | exactly one 200 per span | end-to-end | checkpoint | oracle (at least once): count in `metadata` only |
| `R7.AC1` | round, `metadata`, nine markers | mock: bodies | markers the test wrote | end-to-end | checkpoint | none |
| `R7.AC2` | round, `full`, nine markers | mock: bodies | markers the test wrote | end-to-end | checkpoint | none |
| `R7.AC3` | round, `full`, three secrets | mock: bodies, three attributes | secrets the test built; `[REDACTED]` | end-to-end | checkpoint | none |
| `R7.AC4` | round, `full` | mock: bodies | real path of the factory; `HOME` | end-to-end | checkpoint | none |
| `R7.AC5` | round, `off` | mock: no request | zero | end-to-end | checkpoint | none |
| `R7.AC6` | round, `off` | files; `ps` | no folder; no process | end-to-end | checkpoint | none |

Why end-to-end for `R6` and `R7`: what they state is the correlation of records written by several processes (six scripts, the daemon, two kinds of session files, the boards) in one backend. Each source alone is proven by the example proofs of its own feature; only a round with every source at once shows that their traces, links and round identifier agree. Why checkpoint: each round starts a daemon, a mock collector and about thirty processes, for 10 to 20 seconds. `R4` is checkpoint because `tests/lint.test.sh` runs the whole lint on a copy of the tree once per case, about 80 seconds for the file.

Gap lines:

- `R3.AC4`, oracle: "a reader finds for each one what it changes" is meaning. Change: the settings of the telemetry section are a table `| Setting | Default | What it changes |`, so the lint checks one row per setting with each cell filled; the meaning is read at code review (Architecture, "The documents"; "The checks of `tests/lint.sh`"). Accepted.
- `R3.AC5`, `R3.AC6`, `R3.AC8`, oracle: the lint sees the names and words of each fact, not the fact. Change: none beyond the word checks; the reviewer reads the section at code review (`NFR5`). Accepted as a limit (Failure Modes, "The lint checks words").
- `R3.AC9`, `R6.AC9`, observability: the section has three tables, and a parser must find the catalog among them. Change: the catalog has the header `| Name | Kind | Written by | Trace |`, one name per row (Architecture, "The documents"). Accepted.
- `R5.AC4`, controllability: board times are local, so a run across a change of summer time could shift `wait_seconds`. Change: the sample of the section runs with `TZ=UTC` (platform control; Architecture, "`tests/formats.test.sh`"). Accepted.
- `R6.AC1` to `R6.AC9`, `R7.AC2` to `R7.AC4`, controllability: the daemon that `up` starts exports during the round, at its own times, and a record can be delivered twice. Change: the checks of `full` are on names and traces, never on counts of requests; every check reads the mock after `bin/factory close` has returned (Architecture, "`tests/telemetry-round.test.sh`"). Accepted.
- `R6.AC2`, controllability: a Claude Code response with nothing after it is held 60 seconds. Change: the session holds a prompt after the response, and each session file is renamed into place whole (Architecture, the round, step 7). Accepted.
- `R6.AC10`, oracle: "exactly once" cannot be checked where a daemon may deliver before `bin/factory close`. Change: the count runs in `metadata`, where every request before the final `--once` is answered 503 (Architecture, "Three runs of the round"). Accepted.
- `R3.AC13`, controllability (revision `changelog-release`): the tree holds the telemetry under `## [Unreleased]` before the release and under a numbered entry after it, so a run on the tree proves one branch only, and nothing on the tree shows the check failing. Change: two cases in `tests/lint.test.sh`, on copies of the tree (platform control: the file's own `copy` and `caught`; Architecture, "The cases of `tests/lint.test.sh`"). The case of two later releases holds on the tree before and after the release of the round. Accepted. Its loop is checkpoint because `tests/lint.test.sh` runs the whole lint once per case, about 9 minutes for the file on this machine; the step on the tree itself stays inner loop.
- `NFR5`, observability (revision `changelog-release`, round 0, finding 0.1): the check of `NFR5` drops a text that is empty, so on the tree after a release its closing line holds whether it read the entry of the telemetry or an empty `## [Unreleased]`. Change: a case in `tests/lint.test.sh` with an em dash in the entry of the telemetry, under a numbered entry (Architecture, "The cases of `tests/lint.test.sh`"); it fails a lint that reads `## [Unreleased]` only. Accepted.
- Cost of `R6` and `R7`: sixteen criteria over one round each would run sixteen rounds. Change: each mode runs once per run of the file and is read by several criteria; a criterion run alone runs one round. Accepted. Rejected: a fourth mode only for `R6.AC10`, which would add a round for no observation that `metadata` lacks.

No criterion is unverifiable. The next step is the reviewer's critical reading (round 0) of this design.

## Requirement Coverage

| Requirement | Covered By |
| --- | --- |
| `R1` | `assets/factory/factory.env` block, `assets/factory/PLAN.md` lines, `references/interview.md` question 20; checked by `./internal/setup` (`TestSetup_R2_AC7_`, `R1.AC1`, `R1.AC3`) and `tests/lint.sh` (`R1.AC2`, `R1.AC4` to `R1.AC6`) |
| `R2` | `internal/setup` (`factory init`, `--update-scripts`); checked by `./internal/setup` (`TestSetup_OtelDocs_R2_AllTelemetryModules` and `TestSetup_R2_AC6_`, `R2.AC1`, `R2.AC2`) |
| `R3` | `SKILL.md`, `README.md`, `references/running.md` section 11, `references/agent-clis.md`, `CHANGELOG.md`; checked by `tests/lint.sh`, Block 2 and the version check; revision `changelog-release`: the check of `R3.AC13` reads every entry, two cases in `tests/lint.test.sh`, the release of `0.3.0` |
| `R4` | `tests/lint.sh`, Block 1; its failures shown by `tests/lint.test.sh`; revision `telemetry-modules`: the modules of `bin/telemetry.py` exempt from `R4.AC5` by their name, two cases in `tests/lint.test.sh` |
| `R5` | the templates and roles as they are, read by the four features; checked by the telemetry section of `tests/formats.test.sh` |
| `R6` | `tests/telemetry-round.test.sh`, modes `full` and `metadata`; the catalog of `references/running.md` (`R6.AC9`) |
| `R7` | `tests/telemetry-round.test.sh`, modes `metadata`, `full` and `off` |
| `NFR1` | Bash 3.2 and Python 3.9 standard library in every check, `python3 -B`, no GNU-only option; `tests/run.sh` on both `PATH`s |
| `NFR2` | scratch `HOME`, `CLAUDE_CONFIG_DIR`, `LOCK_DIR`; stand-ins for Herdr, notifiers and Walden; mock on `127.0.0.1`; every pid killed at the end |
| `NFR3` | identifiers from `hashlib` and the formulas of `otel-core-and-exporter`; markers, secrets, times and counts written by the test; nothing imports `scripts/telemetry.py` |
| `NFR4` | `tests/lint.sh`, Block 1 (`R4.AC1`, `R4.AC2`, `R4.AC4`) |
| `NFR5` | the reviewer's reading of the documents and templates at code review |
| `C8` | revision `changelog-release`: `tests/lint.sh` (the entry that `CHANGES` holds, the line of `R3.AC13`) and `tests/lint.test.sh` only; the version check unchanged. No proof sees which files a change touches: the reviewer reads the diff at code review (round 0, finding 0.2) |
| `C7` | revision `telemetry-modules`: `tests/lint.sh` (the settings read from `scripts/telemetry.py` or its modules; the check of `R4.AC5`) and `tests/lint.test.sh` only |
