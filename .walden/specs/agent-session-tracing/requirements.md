---
walden_schema_version: v1alpha1
status: approved
approved_at: 2026-12-11T19:29:37Z
last_modified: 2026-12-11T19:29:37Z
approved_fingerprint: sha256:f2c6e4c1f3683744e80fd89ab9be7bfc699067eeb9148783aaee61a619dcdc57
---

# Requirements Document

<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-04 -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-05, for the revision session-trace-hierarchy -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-05, for the revision tool-call-diagnostics -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-09, for the stage-2 revision readers-out -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-10, for the stage-3 revision setup-out -->
<!-- assumed: phase approvals delegated by the operator to the spec agent on 2026-12-11, for the stage-4 revision go-session-reader -->

## Introduction

The agents of a factory run in agent CLIs, and each CLI keeps a file per session with every prompt, every response of the model and every tool call. `bin/factory costs` (`factory-costs`) reads those files through the shared session reader of this feature to sum what each agent used. This feature sends those sessions to an observability backend, so a backend can show what an agent did for an item, how long a tool call took, and which model spent the tokens.

This feature makes the Go telemetry exporter of `otel-core-and-exporter` (in `internal/telemetry`) read the session files of the factory's agents, incrementally at each export cycle, and export them as spans with the attributes of the OpenTelemetry semantic conventions for generative AI (`gen_ai.*`). It reads the sessions of two CLIs, pi and Claude Code, in the session folders shared with `bin/factory costs` (`factory-costs`). It decides the item each response worked on from `board/events.jsonl`, so that its spans are in the trace of that item, and links them to the trace of the round.

**Revision `session-trace-hierarchy` (2026-12-05).** The first version exported one root `agent.turn` span per response, timed on the model's answer alone, with its tool calls as children that start after it ended: in round `wf-otel-r1`, 1,649 of 1,666 `agent.tool_call` spans started after their parent ended, and each item trace held up to 339 root spans (audit TEL-01, TEL-07). This revision gives each trace one tree whose children sit inside their parents:

```
factory.item (or factory.round, in the trace of the round)
└─ agent.session   one per session file and trace
   ├─ agent.turn   one per response: the call of the model and the tool calls it asked for
   │  ├─ gen_ai.chat       the call of the model
   │  └─ agent.tool_call   each tool call, after it
   └─ agent.compaction
```

It adds `factory.scope` to every span, a link from the tool call of `herdr agent prompt` that sent a prompt to the session that received it, and the final export of a round.

**Revision `tool-call-diagnostics` (2026-12-05).** In round `wf-otel-r1` every one of the 33 failed tool call spans had an empty status message and no attribute that said why it failed, a lock that was held, a command that timed out and an edit that did not match all looked the same; a response the model never gave (no tokens, no response identifier) was not marked as an error; `agent.compaction` spans lasted 0 seconds and carried no model, no conversation and no size of the context; a `bash` call could be told from another only by parsing its arguments; and nothing said which skills an agent loaded (audit TEL-03, TEL-05, TEL-08, TEL-09). This revision gives a failed tool call an error type, its exit code and a status message (`R14`), marks a failed call of the model as an error (`R15`), completes `agent.compaction` (`R16`), classifies each shell command (`R17`), records the skills loaded (`R18`), and fills `gen_ai.response.model` from the requested model when the session does not record it (`R2.AC16`). It also reads a prompt that Claude Code takes while the agent is working (a queued prompt), which the first version skipped: such a prompt names its item (`R4.AC10`) and links to the dispatch that sent it (`R13.AC5`) (round 0 of `session-trace-hierarchy`, finding 0.3).

**Revision `readers-out` (stage 2, 2026-12-09).** Stage 2 replaced the legacy Markdown readers with commands of `bin/factory`, keeping `bin/factory status --json` format 1 (`C7`).

**Revision `setup-out` (stage 3, 2026-12-10).** Stage 3 replaced the stage-3 scripts with commands of `bin/factory`. `bin/factory lock` preserves the `with-lock: <resource> is still held after <n>s` stderr line on exit 75 (`R14`, `lock_busy`). `R17` (`factory.cmd.kind`) classifies `factory wait` as `wait` and `factory lock` as `lock` (alongside legacy `wait.py` and `with-lock.sh`).

**Revision `go-session-reader` (stage 4, 2026-12-11).** Stage 4 moves the telemetry runtime into `bin/factory` (`internal/telemetry`, Go standard library only). This revision replaces the Python session reader (`scripts/telemetry_reader.py`, `scripts/telemetry_session.py`, `scripts/telemetry_commands.py`) with Go code in `internal/telemetry` plugged into the export cycle and final export of `otel-core-and-exporter`, and exposes shared session-folder discovery and session reading for `bin/factory costs` (`factory-costs`). Item attribution (`R4`) now reads items, worktree names, and holders from `board/events.jsonl` through the state function of `event-log` rather than from `board/STATUS.md`. Everything a collector receives stays unchanged (span names, attributes, links, status codes and messages, redaction and size limits, and the eight OpenTelemetry settings). Former R11 AC5 (`bin/factory close` invoking the final export) is retired here and governed by `factory-close` R6 AC8, which switches from the Python exporter to `bin/factory` when the legacy Python telemetry scripts and tests leave the repository.

In this document:

- *the telemetry exporter*, *telemetry is enabled*, *telemetry is disabled*, *a setting*, *an export cycle*, *the final export*, *a record*, *the content* of a record, *the mock collector*, *the trace of an item* and *the trace of the round* have the meanings that `otel-core-and-exporter` gives them. In short: the telemetry exporter is the Go telemetry export command of `bin/factory` (`internal/telemetry`); telemetry is enabled when `OTEL_EXPORTER_OTLP_ENDPOINT` is set and not empty and `OTEL_SDK_DISABLED` is not `true`; the content is exported only when `FACTORY_OTEL_CAPTURE` is `full`, after secrets are redacted and each text is cut at its limit (at most 65536 bytes); *the final export* is the final export pass of that command, and when it does not deliver everything, each later export cycle is a final export too, until one delivers everything;
- *a session file* is a `*.jsonl` file directly in one of *the session folders* of the factory folder:
  - for pi, `~/.pi/agent/sessions/--<the folder, with "-" for each "/">--/`;
  - for Claude Code, `<config>/projects/<the folder, with "-" for every character that is not a letter, a digit or "-">/`, where `<config>` is `$CLAUDE_CONFIG_DIR` when it is set and `~/.claude` otherwise, and a name longer than 200 characters is found by matching entries in `<config>/projects/` starting with its first 200 characters, as `bin/factory costs` (`factory-costs`) finds it;
  - where *the folder* is the path of the factory folder, and also its real path when that differs;
- *a response* is one answer of a model in a session file: one `message` line whose `message.role` is `assistant` in pi; in Claude Code, the `assistant` lines that carry the same `message.id`, whose `message.model` does not start with `<`;
- *a tool call* is one `toolCall` part of a pi response, or one `tool_use` part of a Claude Code response; *its result* is the pi `toolResult` message, or the Claude Code `tool_result` part, that carries its identifier;
- *a prompt* is a pi `message` line whose `message.role` is `user`, a Claude Code `user` line whose content is text and not a `tool_result`, or a *queued prompt*: a Claude Code `attachment` line whose `attachment.type` is `queued_command`, whose `attachment.commandMode` is `prompt` and whose `attachment.prompt` is a text, which the CLI writes when it takes a prompt while the agent is working, after the tool result it took the prompt with; the text of a queued prompt is its `attachment.prompt`, and its time is the `timestamp` of its line, the time the prompt was sent;
- *a compaction* is a pi `compaction` line, or a Claude Code `system` line whose `subtype` is `compact_boundary`;
- *the turn* of a response is that response and the tool calls it holds. A turn is *complete* when a later prompt or a later response follows the response in its session file, when its session file has ended, or when the final export runs;
- *the items* are the items in the state folded from `board/events.jsonl` by the state function of `event-log`; *the worktree names* of an item are the base folder names of its declared worktree paths (`wt/<repo>/<name>`); *the holder* of an item is the holder of its open step, when it has one;
- *the agent* of a session is the name the session was given (pi `session_info.name`, Claude Code `agentName`), as `bin/factory costs` (`factory-costs`) reads it; *its role* is the role of its row in `team.tsv`, and *its pane* the pane of its row in `state/panes.tsv`;
- a session file *has ended* when another session file of the same agent has a first line whose time is later than the time of its last line, or when the final export runs;
- *the spans of a session* are the `agent.session`, `agent.turn`, `gen_ai.chat`, `agent.tool_call` and `agent.compaction` spans of its session file;
- *the exported span* of a response or a tool call is what the mock collector receives for it after an export cycle, or after the final export for a span that waits for it.
- *a shell tool call* is a tool call of the tool `bash` in pi or `Bash` in Claude Code; *its command* is the text of its `command` argument;
- *a failed tool call* is a tool call whose result says it is an error (pi `isError`, Claude Code `is_error`);
- *the status line* of the result of a shell tool call is the line that its CLI adds to report how the command ended: in pi, the last line when it starts with `Command exited with code`, `Command timed out after`, `Command aborted` or `Command terminated`; in Claude Code, the first line when it is `Exit code <n>`;
- *the error type* of a failed tool call is the first of these that its result matches:

  | Error type | The result |
  | --- | --- |
  | `command_timeout` | of a shell tool call, says the command timed out (pi: `Command timed out after <n> seconds`) |
  | `lock_busy` | of a shell tool call, has the exit code 75 and a line of `bin/factory lock` that says the resource is still held (`with-lock: <resource> is still held after <n>s`) |
  | `command_exit_nonzero` | of a shell tool call, reports an exit code other than 0 in its status line |
  | `edit_mismatch` | of an edit tool call (pi `edit`, Claude Code `Edit` and `MultiEdit`), says the text to replace was not found, or not found once |
  | `permission_denied` | says the agent CLI denied the permission to run the tool |
  | `aborted` | says the call was aborted or interrupted before it ended (pi: `Command aborted`, `Operation aborted`) |
  | `invalid_input` | says the tool does not exist or its arguments are invalid (pi: `Tool <name> not found`) |
  | `unknown` | any other failed tool call |

- *the fixed message* of an error type is `command exited with code <n>` for `command_exit_nonzero` and `lock_busy`, where `<n>` is the exit code, `command timed out` for `command_timeout`, `edit text not found` for `edit_mismatch`, `permission denied`, `aborted`, `invalid input` and `tool error` for the others in the order of the table; for a failed call of the model (`R15`), `model error`, `aborted` and `empty model response`;
- *the kind* of a command is the first of these kinds, in this order, that one of its simple commands matches, where a simple command is a part of the command between `;`, `&`, `&&`, `||`, `|` and line ends, read as the shell reads words, and its *program* is its first word after shell keywords (`!`, `for … in …`, `do`, `while`, `until`, `if`, `then`, `else`, `{`, `(`), variable assignments and the wrappers `env`, `command`, `exec`, `time`, `nohup` and `timeout <duration>`, or the script that `bash`, `sh`, `python` or `python3` is given:

  | Kind | A simple command whose program |
  | --- | --- |
  | `wait` | is named `factory` followed by the word `wait`, or is named `wait.py` |
  | `lock` | is named `factory` followed by the word `lock`, or is named `with-lock.sh` |
  | `poll` | is `sleep` |
  | `proofs` | is named `run-proofs.py` |
  | `test` | has a name that ends with `.test.sh`; is named `run.sh` or `lint.sh` in a folder named `tests`; is `pytest` or `bats`; or is `go`, `cargo`, `npm`, `pnpm`, `yarn` or `make` followed by the word `test` |
  | `walden` | is named `walden` |
  | `herdr` | is named `herdr` |
  | `git` | is named `git` |
  | `other` | any command that matches none of the above, or that cannot be read as words |

- *loading a skill* is one of: a Claude Code tool call of the tool `Skill`, which loads the skill its `skill` argument names; a tool call of the read tool (pi `read`, Claude Code `Read`) of a file named `SKILL.md` whose folder is in a folder named `skills`, or a shell tool call with a simple command whose program is `cat`, `head`, `sed`, `less`, `more` or `nl` and one of whose words names such a file, which loads the skill named after the folder of that file (`skills/<name>/SKILL.md` loads `<name>`); a `SKILL.md` anywhere else, such as the one at the root of a repository, loads nothing; a pi prompt whose text starts with `<skill name="<name>"`, the text pi writes for a skill command, which loads the skill `<name>`;

<!-- assumed: span names are those of PLAN.md, Queue row C of round wf-otel-r1, for `agent.turn` and `agent.tool_call`; a compaction gets a span of its own, `agent.compaction`, because pi records the tokens that a compaction spent and they belong with the tokens of the session. -->
<!-- assumed: the attribute names `agent.name`, `agent.role`, `agent.kind` and `agent.pane` are the ones that `script-event-hooks` gives to `agent.lifecycle`, so that a backend joins both features on them; the `gen_ai.*` names are those of the OpenTelemetry semantic conventions for generative AI; names that this feature adds take the prefix `factory.`. -->
<!-- assumed: `gen_ai.usage.input_tokens` counts every input token of a response, cached or not, as the semantic conventions ask; both CLIs record the uncached input apart from the cache read and the cache written, so the system adds the three. -->
<!-- assumed: a response is in the trace of one item at most. The item named by the last prompt that names one comes first, then the worktrees that the response's own tool calls name, then the one item that the agent holds; a response without any is in the trace of the round (source: PLAN.md of round wf-otel-r1, Queue row C, "3-level item/phase attribution"). -->
<!-- assumed: an `agent.turn` is one response and its tool calls, as the audit's TEL-01 defines it ("[turn_start, max(llm_end, max(tool_end))]", one `gen_ai.chat` child for the call of the model), not every response after one prompt. The model, the tokens, the cost and the texts of a response move to `gen_ai.chat`, so that a sum over every span counts the tokens of a response once. -->
<!-- assumed: a session file whose responses are in two traces gets one `agent.session` span in each, because a parent and its child share a trace; the audit's "one agent.session per gen_ai.conversation.id" holds for a conversation that stays in one trace. -->
<!-- assumed: a span is sent once and never updated, so a span whose end is not known yet waits: an `agent.turn` until its turn is complete, an `agent.session` until its session file has ended, `factory.item` and `factory.round` until the final export. Their children are exported before them, with the parent's identifier, which every run derives the same way. -->
<!-- assumed: `factory.round` gets the span identifier that the links of R5 already name (design of the first version: "a later feature that sends a span for the whole round gives it this one"), so those links reach a span. -->
<!-- assumed: the scope `integration` belongs to the round's work on the integrated build: the sessions of an agent whose role is `tester`, and the turns whose tool calls name the `_integration` worktree, the name PLAN.md gives it. Everything else outside an item's trace is `round`. -->
<!-- assumed: `factory.item.phase` leaves this feature: the first version gave the phase at export time, the defect TEL-02 of the audit, and `factory-metrics-and-lifecycle` (revision `phase-history-and-board-events`, `R13.AC1`) gives the phase at the start of each span (source: board of item B, "For A", 2026-12-05). -->
<!-- assumed (round 0 of the design, third round, STATUS q.54): a dispatch is matched to a prompt by the receiving agent and by time, the prompt arriving while the `herdr agent prompt` call runs, with the text only to choose between two calls that qualify. Rebuilding the text that a worker receives from the orchestrator's command line needs a rule for every shell construct (variables, line breaks, here-documents); on this round's sessions the time rule linked 26 of 29 delivered dispatches, and the best text rule 24. A compaction summary is written by the CLI, not sent, so it is never counted. -->
<!-- assumed: an item is named explicitly when a prompt starts with `Item <id>:`, as the orchestrator's role writes every dispatch (R4.AC1); no environment variable carries it (C3). -->

<!-- assumed (revision tool-call-diagnostics): a queued prompt is a prompt (finding 0.3 of round 0 of session-trace-hierarchy, STATUS q.55). Claude Code sessions on this machine, 2026-12-05, show the shape: an `attachment` line with `attachment.type` `queued_command`, `commandMode` `prompt`, the text in `attachment.prompt`, placed after the `tool_result` the CLI took it with, and a `timestamp` that is the time the prompt was sent (it matches the `enqueue` `queue-operation` line, and is earlier than the `tool_result` line before it). Its time is that `timestamp`, so a dispatch sent while the worker was busy still falls inside the window of the orchestrator's call. -->
<!-- assumed (revision tool-call-diagnostics): the status message of a failed span is metadata in `metadata` capture and content in `full` capture. In `metadata` capture it is a fixed text chosen by the error type, so no text that an agent or a tool wrote leaves the machine (NFR4); in `full` capture it is the line of the result that says the most, cleaned like every text. The audit asks that no failed span have an empty status message; it does not ask for the result's text by default. -->
<!-- assumed: the error type is decided from the result's text and the exit code, as `R4` decides an item from a prompt's text: the text is read, and only the type, the code and a boolean leave the machine. The texts that decide a type are those that pi 1.5.2 writes (its `bash` and `edit` tools, checked in its installed sources on 2026-12-05), those that Claude Code writes, and the line that `bin/factory lock` (earlier `with-lock.sh`) prints when it gives up. -->
<!-- assumed: `aborted` and `permission_denied` are added to the audit's list (`command_exit_nonzero`, `command_timeout`, `lock_busy`, `edit_mismatch`, `invalid_input`, `unknown`), because a call stopped by the operator and a call that the CLI refused were among the failures of round wf-otel-r1 and on this machine, and neither is a defect of the command. -->
<!-- assumed: a pi response that ended with `stopReason` `error` or `aborted` is a failed call of the model with that cause; `empty_model_response` is a response with no output tokens and no response identifier that ended otherwise. The audit's phantom turn (0.094 s, no tokens, no response identifier) is of this family; a pi response with `stopReason` `aborted`, no output and no `responseId` is on this machine. A Claude Code `<synthetic>` line is not a response (definitions above), so it gets no span. -->
<!-- assumed: `gen_ai.operation.name` = `compaction` on `agent.compaction`, as the audit names it; the semantic conventions have no value for it, and `chat` would add the compaction to every sum over the calls of the model. -->
<!-- assumed: a compaction runs from the line before it to its own line when its CLI records no duration: pi writes the compaction line when the summary is done, after the line it compacts at. Claude Code records `compactMetadata.durationMs`, `preTokens` and `postTokens`; pi records `tokensBefore` and no size after (pi 1.5.2, `CompactionEntry`). -->
<!-- assumed: the kinds of a command are the audit's list (TEL-08); `factory.cmd.is_wait` is left out, since it is the kinds `wait` and `poll`. The kind is decided from the words of the command, as `R13` reads `herdr agent prompt`, and no word of it is exported. -->
<!-- assumed (round 0, finding 0.2): only a `SKILL.md` in a folder of a `skills` folder is a skill (`~/.agents/skills/<name>/`, `<factory>/skills/<name>/`, `.claude/skills/<name>/`, the folders the skill tools of both CLIs read). The factory's agents read the `SKILL.md` at the root of their worktree, the product's own guide; naming it after its folder would export the worktree's name as a skill, and in `metadata` capture the name of any folder that holds a `SKILL.md`. -->
<!-- assumed: `factory.skills.loaded` is one text, the names joined with `,`, which the audit allows ("array/CSV"): `otel-core-and-exporter` maps a list to a JSON text, and a list would change the mapping of every record. A skill is named after the folder of its `SKILL.md`, the name the skill tools of both CLIs use; the path is not exported (`R6.AC6`). -->
<!-- assumed: when the session records no response model, the requested model fills `gen_ai.response.model`, with `factory.model.inferred` = `true`, as the audit asks for the provider that never records one (TEL-05: 230 of 230 responses without it). -->
<!-- assumed (revision go-session-reader): item attribution (R4) reads items, worktree names, and holders from board/events.jsonl through the state function of event-log (internal/round) rather than from board/STATUS.md. On any round written by bin/factory, board/STATUS.md is generated from board/events.jsonl, so what a collector receives does not change. -->
<!-- assumed (revision go-session-reader): whether non-session span records arrive through state/telemetry/events.jsonl or board/events.jsonl is left open for otel-core-and-exporter and script-event-hooks to decide in design. R1.AC5, R1.AC6, R10.AC4, and R12 apply to non-session span records regardless of their source. -->
<!-- assumed (revision go-session-reader): R11.AC5 (bin/factory close running the final export) is retired here and reserved without renumbering R11.AC6 because factory-close R6.AC8 owns that behavior and switches internal/closing/telemetry.go from the Python exporter to bin/factory when the Python telemetry scripts leave the repository. -->

## Requirements

### R1 Which sessions are read

**User Story:** As an operator, I want the sessions of this factory's agents, and only those, to reach the backend, so that I see the whole round and nothing from my other work.

#### Acceptance Criteria

1. `R1.AC1` WHILE telemetry is enabled, WHEN an export cycle runs, the system SHALL export the responses of every session file in the pi session folder of the factory folder.
   - Acceptance check: with `HOME` set to a scratch folder that holds a pi session file of the scratch factory with two responses, an export cycle sends two `gen_ai.chat` spans.
2. `R1.AC2` WHILE telemetry is enabled, WHEN an export cycle runs, the system SHALL export the responses of every session file in the Claude Code session folder of the factory folder, under `$CLAUDE_CONFIG_DIR` when it is set and under `~/.claude` otherwise.
   - Acceptance check: a Claude Code session file with two responses under `~/.claude/projects/`, and in a second run one under a scratch `$CLAUDE_CONFIG_DIR/projects/`, each make an export cycle send two `gen_ai.chat` spans.
3. `R1.AC3` WHEN the factory folder is reached through a symbolic link, the system SHALL export the session files of the folders named after its path and after its real path.
   - Acceptance check: with the scratch factory reached through a link, one pi session file in the folder named after the link and one in the folder named after the real path are both exported.
4. `R1.AC4` The system SHALL export no session file outside the session folders of the factory folder.
   - Acceptance check: a pi and a Claude Code session file in the folders of another path, and a Claude Code file in a `subagents/` folder below the session folder, are not exported, while a session file of the factory beside them is.
5. `R1.AC5` IF no session folder of the factory folder exists, THEN the system SHALL end the export cycle with any other records of the export cycle and count it as successful.
   - Acceptance check: with `HOME` pointing at an empty scratch folder and no `$CLAUDE_CONFIG_DIR`, an export cycle exits 0 and sends the non-session records of the cycle.
6. `R1.AC6` IF a session file or a session folder cannot be read, THEN the system SHALL export the other session files and any other records of the export cycle, and count the export cycle as successful.
   - Acceptance check: with one session file made unreadable beside a readable one, an export cycle exits 0 and sends the `gen_ai.chat` spans of the readable one.
7. `R1.AC7` WHILE telemetry is disabled, WHEN an export cycle runs, the system SHALL send no span of any session file.
   - Acceptance check: with session files in place and the endpoint unset, the mock collector receives no request.
8. `R1.AC8` The system SHALL leave every session file unchanged.
   - Acceptance check: the bytes and the modification time of every session file are the same before and after a normal export cycle, after a final export, and after repeated export cycles.

### R2 One span per call of the model

**User Story:** As an operator, I want each answer of a model as a span with its model and its tokens, so that I can see what each agent spent and when.

#### Acceptance Criteria

1. `R2.AC1` WHEN an export cycle reads a complete response, the system SHALL export one span named `gen_ai.chat` for it.
   - Acceptance check: a pi session with three responses gives three `gen_ai.chat` spans; a Claude Code session with one response written over three lines, one per part, gives one.
2. `R2.AC2` The system SHALL give each `gen_ai.chat` span the attributes `gen_ai.operation.name` = `chat`, `gen_ai.provider.name`, `gen_ai.request.model` and `gen_ai.conversation.id`.
   - Acceptance check: the span of a pi response of model `m-one` from provider `p-one` in session `s-one` has `chat`, `p-one`, `m-one` and `s-one`; the span of a Claude Code response has `gen_ai.provider.name` = `anthropic` and its `message.model`.
3. `R2.AC3` WHERE the session records the model that answered a response, the system SHALL give its `gen_ai.chat` span the attribute `gen_ai.response.model` with that model.
   - Acceptance check: a pi response with `responseModel` `m-two` carries `gen_ai.response.model` = `m-two` and no `factory.model.inferred`.
4. `R2.AC4` The system SHALL give each `gen_ai.chat` span the integer attributes `gen_ai.usage.output_tokens`, `gen_ai.usage.cache_read.input_tokens`, `gen_ai.usage.cache_creation.input_tokens`, and `gen_ai.usage.input_tokens` equal to the uncached input plus the cache read plus the cache written.
   - Acceptance check: a pi response with `input` 4, `output` 196, `cacheRead` 1305 and `cacheWrite` 5824 gives 196, 1305, 5824 and 7133; a Claude Code response with the same numbers under its own names gives the same four values.
5. `R2.AC5` WHEN a Claude Code response is written over several lines, the system SHALL count its tokens once.
   - Acceptance check: the response of three lines of `R2.AC1`, each with `output_tokens` 50, gives `gen_ai.usage.output_tokens` = 50.
6. `R2.AC6` WHERE the session records the cost that the CLI estimated for a response, the system SHALL give its `gen_ai.chat` span the attribute `factory.cost.estimated_usd` with that number.
   - Acceptance check: a pi response with `usage.cost.total` 0.033317 gives 0.033317; a Claude Code response, whose CLI records no cost per response, has no such attribute.
7. `R2.AC7` The system SHALL give each span of a session the attribute `agent.kind` with the CLI of its session, `pi` or `claude`.
   - Acceptance check: the `agent.session`, `agent.turn`, `gen_ai.chat` and `agent.tool_call` spans of a pi session carry `pi`, and those of a Claude Code session carry `claude`.
8. `R2.AC8` WHEN the session names the agent, the system SHALL give each span of that session the attributes `agent.name` and `gen_ai.agent.name` with its name.
   - Acceptance check: a pi session named `wf-spec` and a Claude Code session whose `agentName` is `wf-impl` give spans of every name of `R2.AC7` with those names in both attributes; the spans of a pi session with no name carry neither attribute.
9. `R2.AC9` WHEN the agent of a session has a row in `team.tsv`, the system SHALL give each span of that session the attribute `agent.role` with the role of that row.
   - Acceptance check: with `team.tsv` giving `wf-spec` the role `spec`, its `agent.session`, `agent.turn` and `gen_ai.chat` spans carry `agent.role` = `spec`; the spans of an agent without a row carry no `agent.role`.
10. `R2.AC10` WHEN the agent of a session has a row in `state/panes.tsv`, the system SHALL give each span of that session the attribute `agent.pane` with the pane of that row.
    - Acceptance check: with `state/panes.tsv` giving `wf-spec` the pane `p-7`, its `agent.session`, `agent.turn` and `gen_ai.chat` spans carry `agent.pane` = `p-7`; the spans of an agent without a row carry no `agent.pane`.
11. `R2.AC11` The system SHALL give a pi `gen_ai.chat` span the start time of the response and an end time later by the `durationMs` of the response.
    - Acceptance check: a pi response whose `message.timestamp` is `T` milliseconds and whose `durationMs` is 6758 arrives with `startTimeUnixNano` `T`·10⁶ and `endTimeUnixNano` (`T` + 6758)·10⁶.
12. `R2.AC12` The system SHALL give a Claude Code `gen_ai.chat` span the time of the session line before its first line as start time, or, for a response that starts its file, the time of its first line, and the time of its last line as end time.
    - Acceptance check: a Claude Code response whose prompt line is at `T0` and whose last part is at `T1` arrives with start `T0` and end `T1`; a response on the first line of its file at `T2` starts at `T2`.
13. `R2.AC13` WHILE no prompt, no tool result and no line of another response follows a Claude Code response in its session file, the system SHALL hold that response back until its file has not changed for 60 seconds.
    - Acceptance check: a session ending with the first part of a response sends no `gen_ai.chat` span; after a second part of it and a `system` line are appended, still none; after a prompt line is appended, one `gen_ai.chat` span with both parts; in a second session that ends the same way, after the file's modification time is set 61 seconds back, one `gen_ai.chat` span.
14. `R2.AC14` WHEN an export cycle reads a compaction, the system SHALL export one span named `agent.compaction`, with the token attributes of `R2.AC4` when the session records the tokens the compaction spent.
    - Acceptance check: a pi compaction with `usage` gives an `agent.compaction` span with its tokens; a Claude Code `compact_boundary` gives one without token attributes.
15. `R2.AC15` WHERE the session records the identifier that the provider gave a response, the system SHALL give its `gen_ai.chat` span the attribute `gen_ai.response.id` with that identifier.
    - Acceptance check: a pi response with `responseId` `r-one` and a Claude Code response with `message.id` `msg-one` carry those values; a pi response without `responseId` carries no such attribute.
16. `R2.AC16` IF the session records no model that answered a response, THEN the system SHALL give its `gen_ai.chat` span the attribute `gen_ai.response.model` with its requested model, and the boolean attribute `factory.model.inferred` = `true`.
    - Acceptance check: a pi response of model `m-one` without `responseModel` carries `gen_ai.response.model` = `m-one` and `factory.model.inferred` = `true`.

### R3 One span per tool call

**User Story:** As an operator, I want each tool call of an agent as a span inside the turn that asked for it, so that I can see where the time of a round went.

#### Acceptance Criteria

1. `R3.AC1` WHEN an export cycle reads the result of a tool call, the system SHALL export one span named `agent.tool_call` for the tool call.
   - Acceptance check: a pi response with two tool calls followed by their two results gives two `agent.tool_call` spans; so does the same in Claude Code.
2. `R3.AC2` The system SHALL make each `agent.tool_call` span a child of the `agent.turn` span of the turn that holds the tool call, in the same trace.
   - Acceptance check: the `parentSpanId` of each tool call span equals the `spanId` of the `agent.turn` span of its response, and their `traceId` values are equal.
3. `R3.AC3` The system SHALL give each `agent.tool_call` span the attributes `gen_ai.operation.name` = `execute_tool`, `gen_ai.tool.name` and `gen_ai.tool.call.id`.
   - Acceptance check: a call of the tool `bash` with the identifier `toolu_x` gives `execute_tool`, `bash` and `toolu_x`.
4. `R3.AC4` The system SHALL give a pi `agent.tool_call` span the end time of its result's `timestamp` and a start time earlier by the result's `durationMs`.
   - Acceptance check: a pi result at `T` milliseconds with `durationMs` 615 gives start (`T` − 615)·10⁶ and end `T`·10⁶.
5. `R3.AC5` The system SHALL give a Claude Code `agent.tool_call` span the time of the line of its tool call as start time and the time of the line of its result as end time.
   - Acceptance check: a `tool_use` line at `T0` and its `tool_result` line at `T1` give start `T0` and end `T1`.
6. `R3.AC6` WHEN the result of a tool call says it is an error, the system SHALL export the `agent.tool_call` span with status error.
   - Acceptance check: a pi result with `isError` true and a Claude Code `tool_result` with `is_error` true give `status.code` 2; results without an error give spans with no `status.code` 2.
7. `R3.AC7` WHILE the result of a tool call is not in its session file, the system SHALL export no span for that tool call.
   - Acceptance check: a response with one tool call and no result gives its `gen_ai.chat` span and no `agent.tool_call` span; after the result is appended, the next export cycle sends the tool call span, once.

### R4 The item of a response

**User Story:** As an operator, I want each response in the trace of the item it worked on, so that one trace shows everything an item cost.

#### Acceptance Criteria

1. `R4.AC1` WHEN a prompt starts with `Item <id>:` and `<id>` is one of the items, the system SHALL put the turns of the responses that follow that prompt in the session in the trace of item `<id>`.
   - Acceptance check: with items `A` and `C`, a prompt `Item C: read the board` followed by two responses gives two `gen_ai.chat` spans and two `agent.turn` spans with the `traceId` of item `C`.
2. `R4.AC2` WHEN a prompt does not start with `Item <id>:` and names `board/<id>-` of exactly one item, the system SHALL put the turns of the responses that follow it in the trace of that item.
   - Acceptance check: a prompt `go on with board/A-core.md` gives the responses after it the `traceId` of item `A`; a prompt naming `board/A-x.md` and `board/C-y.md` does not.
3. `R4.AC3` WHEN a prompt names no item, the system SHALL keep for the turns of the responses that follow it the item of the last prompt of the session that named one.
   - Acceptance check: `Item C: start`, a response, `continue`, a response: both `gen_ai.chat` spans have the `traceId` of item `C`; a later `Item A: start` moves the next response to item `A`.
4. `R4.AC4` WHEN no prompt before a response names an item, and its tool calls name a path under `wt/<repo>/<name>` for a worktree name of exactly one item, the system SHALL put the turn of that response in the trace of that item.
   - Acceptance check: with item `A` of worktree name `core`, a response with no naming prompt whose tool call reads `wt/repo/core/x.go` gets the `traceId` of item `A`; one whose tool calls name the worktrees of two items does not.
5. `R4.AC5` WHEN neither a prompt nor the tool calls of a response give it an item, and the agent of its session is the holder of exactly one item, the system SHALL put the turn of that response in the trace of that item.
   - Acceptance check: with `wf-impl` the holder of item `B` only, a response of `wf-impl` without a naming prompt or path gets the `traceId` of item `B`; with `wf-impl` holder of `B` and `D`, it gets the `traceId` of the round.
6. `R4.AC6` WHEN none of `R4.AC1` to `R4.AC5` gives a response an item, the system SHALL put its turn in the trace of the round.
   - Acceptance check: a response of an unnamed session with no prompt naming an item and no path of a worktree has the `traceId` of the round.
7. `R4.AC7` WHEN a response is put in the trace of an item, the system SHALL give its `agent.turn`, `gen_ai.chat` and `agent.tool_call` spans the attributes `factory.item.id`, the item, and `factory.item.source`, one of `prompt`, `path` or `holder` after the rule that chose it.
   - Acceptance check: the spans of `R4.AC1`, `R4.AC4` and `R4.AC5` carry `prompt`, `path` and `holder` with their item; the spans of `R4.AC6` carry neither attribute.
8. `R4.AC8` IF `board/events.jsonl` does not exist, cannot be read, or has no items, THEN the system SHALL put every turn in the trace of the round and still export it.
   - Acceptance check: with `board/events.jsonl` absent, and in a second run empty, a prompt `Item C: go` and its response give a `gen_ai.chat` span with the `traceId` of the round, and the export cycle exits 0.
9. `R4.AC9` WHEN an export cycle reads a compaction, the system SHALL put its `agent.compaction` span in the trace that `R4.AC1`, `R4.AC2`, `R4.AC3` and `R4.AC5` give at its place in the session, or in the trace of the round.
   - Acceptance check: a compaction after `Item C: start` has the `traceId` of item `C`; a compaction in a session without a naming prompt, whose agent holds no item, has the `traceId` of the round.
10. `R4.AC10` WHEN a queued prompt starts with `Item <id>:` and `<id>` is one of the items, the system SHALL put the turns of the responses that follow it in the session in the trace of item `<id>`.
    - Acceptance check: a Claude Code session after `Item A: start` whose response is followed by its `tool_result`, a queued prompt `Item C: also this` and a second response gives a first `agent.turn` span in the trace of item `A`, and the `agent.turn` and `gen_ai.chat` spans of the second response in the trace of item `C`.

### R5 Link to the round

**User Story:** As an operator reading one item's trace, I want to reach the trace of the round in one step, so that I can move between an item and the whole round.

#### Acceptance Criteria

1. `R5.AC1` WHEN an `agent.turn` span is in the trace of an item, the system SHALL give it one span link whose trace identifier is that of the round.
   - Acceptance check: the `agent.turn` span of `R4.AC1` has one entry in `links`, whose `traceId` is the `traceId` that `otel-core-and-exporter` defines for the round of the scratch factory, with a `spanId` of 16 hexadecimal characters not all zero.
2. `R5.AC2` The system SHALL give every link to the round the same span identifier, in every run and from every session.
   - Acceptance check: the links of turns of two sessions, exported by two separate runs, carry the same `spanId`.
3. `R5.AC3` WHEN an `agent.turn` span is in the trace of the round, the system SHALL give it no span link.
   - Acceptance check: the `agent.turn` span of `R4.AC6` has no `links`, or an empty list.

### R6 Content only in full capture

**User Story:** As an operator who sends telemetry to a shared backend, I want what agents wrote and read to stay on my machine unless I ask for it, so that a prompt or a file never leaks by default.

#### Acceptance Criteria

1. `R6.AC1` WHILE `FACTORY_OTEL_CAPTURE` is not `full`, the system SHALL export no text of a prompt, of the thinking or the text of a response, of the arguments of a tool call or of its result.
   - Acceptance check: a session whose prompt, thinking, response text, tool arguments and tool result each hold a distinct marker text is exported with capture unset and with `metadata`, through a final export; no received body holds any marker.
2. `R6.AC2` WHILE `FACTORY_OTEL_CAPTURE` is `full`, the system SHALL export the text of the prompt that comes just before a response in its session, and the thinking and text of the response, as attributes of its `gen_ai.chat` span.
   - Acceptance check: in `full` capture, the `gen_ai.chat` span of the first response after the prompt holds the markers of the prompt, of its thinking and of its text, each in an attribute of its own; the `gen_ai.chat` span of a later response that follows a tool result holds no prompt marker, and no `agent.turn` or `agent.session` span holds any marker.
3. `R6.AC3` WHILE `FACTORY_OTEL_CAPTURE` is `full`, the system SHALL export the arguments and the result of a tool call as attributes of its `agent.tool_call` span.
   - Acceptance check: in `full` capture, the tool call span holds the markers of its arguments and of its result, each in an attribute of its own.
4. `R6.AC4` WHILE `FACTORY_OTEL_CAPTURE` is `full`, the system SHALL export each text of `R6.AC2` and `R6.AC3` with every secret that `otel-core-and-exporter` redacts replaced by `[REDACTED]`.
   - Acceptance check: a tool argument holding a `Bearer` token and a tool result holding a `ghp_` token arrive with `[REDACTED]` in their place, and no received body holds either token.
5. `R6.AC5` IF a text of `R6.AC2` or `R6.AC3` is longer than 65536 bytes, THEN the system SHALL export it cut to at most 65536 bytes, with `truncated` = `true` on its span.
   - Acceptance check: in `full` capture, a tool result of 70000 bytes arrives with at most 65536 bytes, and its `agent.tool_call` span has `truncated` = `true`; the `gen_ai.chat` and `agent.turn` spans of its response have no `truncated` attribute.
6. `R6.AC6` The system SHALL export no path that a tool call names outside the texts of `R6.AC2` and `R6.AC3`.
   - Acceptance check: in `metadata` capture, a tool call that reads `wt/repo/core/marker-file.go` gives spans in whose bodies `marker-file` does not appear, after a final export, while the spans of its turn are in the trace of the item of worktree `core`.

### R7 Each span is sent once

**User Story:** As an operator, I want the backend to count each response and each tool call once, also when the exporter stops and starts again, so that the tokens and the times it sums are true.

#### Acceptance Criteria

1. `R7.AC1` WHEN an export cycle starts after an earlier cycle exported the spans of a session file, the system SHALL send only the spans of what was appended to that file since, and the spans it held back.
   - Acceptance check: after an export cycle exported two responses and one more was appended, a second export cycle sends one `gen_ai.chat` span; over both runs each `spanId` arrives once.
2. `R7.AC2` WHEN the exporter is stopped and started again, the system SHALL send no span that a cycle before the stop exported.
   - Acceptance check: after an exporter exports two responses and stops, one response is appended, a new exporter runs an export cycle and then a final export: over all requests, each `spanId` arrives once, with three `gen_ai.chat` and three `agent.turn` spans in all.
3. `R7.AC3` WHEN the result of a tool call is read in a later export cycle than its response, the system SHALL send in that cycle the tool call span and not the `gen_ai.chat` span again.
   - Acceptance check: in the check of `R3.AC7`, the second export cycle sends one `agent.tool_call` span and no `gen_ai.chat` span.
4. `R7.AC4` IF an export cycle fails, THEN the system SHALL send in a later cycle the spans it did not deliver, with the same span identifiers.
   - Acceptance check: an export cycle against a collector that answers 503, then an export cycle against one that answers 200: the second sends every `gen_ai.chat` and `agent.tool_call` span, with the `spanId` values of the first attempt.
5. `R7.AC5` The system SHALL derive the span identifiers of the `agent.turn` and `gen_ai.chat` spans of a response from its session and its own identifier in the session, so that the same response gives the same span identifiers in every run.
   - Acceptance check: a session file exported through a final export, then exported again through a final export after `state/telemetry/cursors.json` is removed, gives the same `spanId` for the `agent.turn` and for the `gen_ai.chat` span of each response both times, each equal to the value the test computes from the formula of the design.
6. `R7.AC6` IF a line of a session file is not complete or not valid JSON, THEN the system SHALL skip an invalid line, wait for an incomplete last line, and export the responses around them.
   - Acceptance check: a session with a response, a line that is not JSON, and a response whose line has no newline yet sends one `gen_ai.chat` span; after the newline is appended, the next export cycle sends the second, once.
7. `R7.AC7` IF a session file is shorter than what was read of it, THEN the system SHALL read it again from its start.
   - Acceptance check: after a session file was exported, then replaced by a shorter one with a new response, the next export cycle sends the `gen_ai.chat` span of the new response.

### R8 A turn holds the call of the model and its tool calls

**User Story:** As an operator reading a waterfall, I want a turn to last from the call of the model to the end of the last tool call it asked for, so that its children sit inside it and its duration is the real time the turn took.

#### Acceptance Criteria

1. `R8.AC1` WHEN the turn of a response is complete, the system SHALL export one span named `agent.turn` for it.
   - Acceptance check: a pi session with a prompt, a response with one tool call, its result, and a second response gives, after a final export, two `agent.turn` spans; a Claude Code session of the same shape gives two.
2. `R8.AC2` WHILE the turn of a response is not complete, the system SHALL export no `agent.turn` span for it.
   - Acceptance check: a pi session that ends with a response, its tool call and the result sends in a normal export cycle the `gen_ai.chat` and `agent.tool_call` spans and no `agent.turn` span; after a prompt is appended, the next export cycle sends that `agent.turn` span, once.
3. `R8.AC3` The system SHALL make the `gen_ai.chat` span of a response a child of the `agent.turn` span of its turn, in the same trace.
   - Acceptance check: the `parentSpanId` of each `gen_ai.chat` span equals the `spanId` of the `agent.turn` span of its response, and their `traceId` values are equal.
4. `R8.AC4` The system SHALL give each `agent.turn` span the earliest start time and the latest end time of its `gen_ai.chat` span and its `agent.tool_call` spans.
   - Acceptance check: a pi response at `T` with `durationMs` 1000 and a tool call whose result is at `T` + 5000 with `durationMs` 3000 give an `agent.turn` span from `T` to `T` + 5000 ms; a Claude Code response whose last `tool_result` comes 40 seconds after its first line gives an `agent.turn` span that ends at that `tool_result`.
5. `R8.AC5` IF a tool call of a turn has no result when the turn is complete, THEN the system SHALL export the `agent.turn` span with the times of its other children.
   - Acceptance check: a pi response with one tool call and no result, followed by a prompt, gives an `agent.turn` span with the start and end of its `gen_ai.chat` span, and no `agent.tool_call` span.
6. `R8.AC6` WHERE the session records its conversation identifier, the system SHALL give each `agent.turn` span the attribute `gen_ai.conversation.id` with that identifier.
   - Acceptance check: the `agent.turn` span of a pi response in session `s-one` carries `gen_ai.conversation.id` = `s-one`.
7. `R8.AC7` The system SHALL give an `agent.turn` span none of the token attributes of `R2.AC4` and no cost attribute of `R2.AC6`.
   - Acceptance check: the `agent.turn` span of a pi response with tokens and a cost carries no `gen_ai.usage.*` and no `factory.cost.estimated_usd` attribute, while its `gen_ai.chat` span carries them.

### R9 A session holds the turns of a session file in a trace

**User Story:** As an operator, I want the turns of one conversation of an agent grouped under one span, so that I can read what one conversation did and how long it lasted.

#### Acceptance Criteria

1. `R9.AC1` WHEN a session file has ended, the system SHALL export one span named `agent.session` for each trace that its turns or its compactions are in.
   - Acceptance check: after a final export, a pi session file whose responses are all after `Item C: start` gives one `agent.session` span in the trace of item `C`; a Claude Code session file with responses after `Item C: start` and after `Item A: start` gives two, one in each trace.
2. `R9.AC2` WHILE a session file has not ended, the system SHALL export no `agent.session` span for it.
   - Acceptance check: a normal export cycle on a session file whose agent has no other session file sends no `agent.session` span; after a second session file of the same agent, whose first line is later than the last line of the first file, is added, the next export cycle sends the `agent.session` span of the first file, and none of the second.
3. `R9.AC3` The system SHALL make each `agent.turn` and each `agent.compaction` span a child of the `agent.session` span of its session file in its trace.
   - Acceptance check: the `parentSpanId` of every `agent.turn` and `agent.compaction` span equals the `spanId` of the `agent.session` span with the same `traceId` and the same session file.
4. `R9.AC4` The system SHALL give each `agent.session` span the earliest start time and the latest end time of its children.
   - Acceptance check: a session file whose first turn starts at `T0` and whose last turn ends at `T1` gives an `agent.session` span from `T0` to `T1`.
5. `R9.AC5` WHERE the session records its conversation identifier, the system SHALL give each of its `agent.session` spans the attribute `gen_ai.conversation.id` with that identifier.
   - Acceptance check: the `agent.session` span of a pi session `s-one` carries `s-one`, and that of a Claude Code session carries its `sessionId`.
6. `R9.AC6` WHEN an `agent.session` span is in the trace of an item, the system SHALL give it the attribute `factory.item.id` with that item.
   - Acceptance check: the `agent.session` span of item `C` in `R9.AC1` carries `factory.item.id` = `C`; the `agent.session` span in the trace of the round carries no `factory.item.id`.
7. `R9.AC7` IF a turn or a compaction of a session file is read after the `agent.session` span of that file in its trace was exported, THEN the system SHALL make it a child of a new `agent.session` span, with another span identifier, exported when the session file has ended again.
   - Acceptance check: after a final export exported the `agent.session` span of a session file, a prompt and a response are appended and a final export runs again: it sends one new `agent.session` span with another `spanId`, parent of the new `agent.turn` span, and does not send the first `agent.session` span again.
8. `R9.AC8` The system SHALL derive the span identifier of an `agent.session` span from its session file and its trace, so that the same session gives the same span identifier in every run.
   - Acceptance check: the session of `R7.AC5`, exported twice through a final export with `state/telemetry/cursors.json` removed between the runs, gives the same `agent.session` `spanId` both times, equal to the value the test computes from the formula of the design.

### R10 One root per trace

**User Story:** As an operator, I want each trace to have one root that holds everything in it, so that I can read the critical path of an item from the top.

#### Acceptance Criteria

1. `R10.AC1` WHEN the final export runs, the system SHALL export one span named `factory.item` for each item whose trace holds a span that the system exported in the round.
   - Acceptance check: with spans exported for items `A` and `C` and none for item `B`, the final export sends one `factory.item` span with the `traceId` of item `A`, one with that of item `C`, and none with that of item `B`; an earlier normal export cycle sent no `factory.item` span.
2. `R10.AC2` WHEN the final export runs, the system SHALL export one span named `factory.round` in the trace of the round, with the span identifier of the links of `R5`.
   - Acceptance check: the final export sends one `factory.round` span whose `traceId` and `spanId` equal the `traceId` and `spanId` of the link of the `agent.turn` span of `R5.AC1`; an earlier normal export cycle sent none.
3. `R10.AC3` The system SHALL make each `agent.session` span a child of the `factory.item` span of its trace, or of the `factory.round` span in the trace of the round.
   - Acceptance check: the `parentSpanId` of the `agent.session` span of item `C` equals the `spanId` of the `factory.item` span of item `C`, and that of an `agent.session` span in the trace of the round equals the `spanId` of `factory.round`.
4. `R10.AC4` WHEN a span record exported from outside a session has no parent span identifier, the system SHALL export it as a child of the `factory.item` span of its item, or of the `factory.round` span when it names no item.
   - Acceptance check: a non-session span record of item `A` without `parent_span_id` arrives with the `parentSpanId` of the `factory.item` span of item `A`; one without an item arrives with the `spanId` of `factory.round` as `parentSpanId`; one with a `parent_span_id` keeps it.
5. `R10.AC5` The system SHALL give each `factory.item` span the earliest start time and the latest end time of the spans of its trace that the system exported.
   - Acceptance check: with a non-session span of item `A` that starts at `T0` and a session turn of item `A` that ends at `T1` later than every other span of item `A`, the `factory.item` span of item `A` runs from `T0` to `T1`.
6. `R10.AC6` The system SHALL give the `factory.round` span the earliest start time and the latest end time of every span that the system exported in the round.
   - Acceptance check: with spans of item `A` and of the round, the `factory.round` span starts at the earliest of their starts and ends at the latest of their ends.
7. `R10.AC7` The system SHALL give each `factory.item` span the attribute `factory.item.id` with its item.
   - Acceptance check: the `factory.item` span of item `A` carries `factory.item.id` = `A`.
8. `R10.AC8` WHEN a final export runs after one that delivered the `factory.item` and `factory.round` spans, the system SHALL send neither again.
   - Acceptance check: a second final export after a successful one sends no `factory.item` and no `factory.round` span.
9. `R10.AC9` The system SHALL give every span of a session, and every span whose parent is a `factory.item` or a `factory.round` span, a start time not before, and an end time not after, those of its parent.
   - Acceptance check: after a scratch round of a pi and a Claude Code session with prompts for two items, tool calls, a compaction and non-session spans, ending with a final export, every received span whose parent was received has `startTimeUnixNano` ≥ the parent's and `endTimeUnixNano` ≤ the parent's: the count of spans outside their parent is 0.
10. `R10.AC10` The system SHALL export no span without a parent in the trace of an item, other than the `factory.item` span of that item.
    - Acceptance check: after the round of `R10.AC9`, each item trace holds exactly one received span without `parentSpanId`, named `factory.item`, and every span of that trace reaches it through received parents.
11. `R10.AC11` The system SHALL give each `factory.item` span one span link to the `factory.round` span.
    - Acceptance check: the `factory.item` span of item `A` has one entry in `links`, whose `traceId` and `spanId` are those of the received `factory.round` span.

### R11 The final export

**User Story:** As an operator closing a round, I want one command that exports what is left and the spans that wait for the end, so that the backend holds the whole tree of the round.

#### Acceptance Criteria

1. `R11.AC1` WHILE telemetry is enabled, WHEN the final export runs, the system SHALL run one export cycle that also exports every `agent.turn` and `agent.session` span it holds back.
   - Acceptance check: with a session whose last turn and whose session span wait, the final export exits 0 and sends that `agent.turn` and that `agent.session` span.
2. `R11.AC2` WHILE telemetry is disabled, WHEN the final export runs, the system SHALL exit with status 0, send no request, and leave `state/telemetry/` as it was.
   - Acceptance check: with session files in place and the endpoint unset, the final export exits 0, the mock collector receives no request, and no file of `state/telemetry/` is created, changed or removed.
3. `R11.AC3` IF the final export does not deliver every span, THEN the system SHALL send the spans it did not deliver in the next export cycle, with the same span identifiers.
   - Acceptance check: after a final export against a collector that answers 503, a following normal export cycle against one that answers 200 sends the `agent.turn`, `agent.session`, `factory.item` and `factory.round` spans, with the `spanId` values of the first attempt, each once.
4. `R11.AC4` IF the final export mode is combined with another mode of the telemetry exporter command, THEN the system SHALL exit with status 2 and print its usage on standard error.
   - Acceptance check: invoking the final export mode together with the normal export mode or the status mode exits 2, prints the usage on standard error and sends no request.
<!-- reserved: R11.AC5 (bin/factory close running the final export) is governed by factory-close R6.AC8, which switches internal/closing/telemetry.go from the Python exporter to bin/factory when the Python telemetry scripts leave the repository. -->
5. `R11.AC6` IF the final export does not deliver every span, THEN the telemetry exporter command SHALL exit with a non-zero status.
   - Acceptance check: running the final export against a collector that answers 503 exits with a status other than 0.

### R12 The scope of a span

**User Story:** As an operator, I want each span to say whether it belongs to an item, to the round or to integration, so that a span without an item is not mistaken for a span whose item was lost.

#### Acceptance Criteria

1. `R12.AC1` The system SHALL give every span it exports the attribute `factory.scope`, with the value `item`, `round` or `integration`.
   - Acceptance check: after the round of `R10.AC9`, every received span, whether from a session or from outside a session, carries `factory.scope` with one of the three values.
2. `R12.AC2` WHEN a span is in the trace of an item, the system SHALL give it `factory.scope` = `item`.
   - Acceptance check: the `factory.item`, `agent.session`, `agent.turn`, `gen_ai.chat` and `agent.tool_call` spans of item `C`, and a non-session span of item `A`, carry `item`.
3. `R12.AC3` WHEN a span of a session is in the trace of the round and the role of its agent is `tester`, the system SHALL give it `factory.scope` = `integration`.
   - Acceptance check: with `team.tsv` giving `wf-tester` the role `tester`, the spans of a session of `wf-tester` in the trace of the round carry `integration`.
4. `R12.AC4` WHEN a turn is in the trace of the round and one of its tool calls names a path under `wt/<repo>/_integration`, the system SHALL give its `agent.turn`, `gen_ai.chat` and `agent.tool_call` spans `factory.scope` = `integration`.
   - Acceptance check: a response of an orchestrator session without an item whose tool call runs a command in `wt/repo/_integration` gives spans with `integration`; the next response, whose tool call names no worktree, gives spans with `round`.
5. `R12.AC5` WHEN a span is in the trace of the round and neither `R12.AC3` nor `R12.AC4` applies to it, the system SHALL give it `factory.scope` = `round`.
   - Acceptance check: the `factory.round` span, a non-session span without an item, and the `agent.session` span of an orchestrator session in the trace of the round carry `round`.

### R13 The link from a dispatch

**User Story:** As an operator, I want to go from the session of a worker to the command of the orchestrator that started its work, so that I can follow the cause of a session across agents.

#### Acceptance Criteria

1. `R13.AC1` WHEN a prompt of a session was sent by a tool call of another session file of the factory, the system SHALL give the `agent.session` span that holds the turn after that prompt one span link to the `agent.tool_call` span of that tool call.
   - Acceptance check: an orchestrator session whose `bash` tool call runs `herdr agent prompt wf-spec "Item C: read the board"`, and a `wf-spec` session that receives the prompt `Item C: read the board` after the start of that tool call, give the `agent.session` span of `wf-spec` in the trace of item `C` one link whose `traceId` and `spanId` are those of the orchestrator's `agent.tool_call` span.
2. `R13.AC2` The system SHALL count a prompt as sent by a tool call only when the command of the tool call runs `herdr agent prompt` with the agent of the receiving session, the time of the prompt is neither before the start nor after the end of the tool call's `agent.tool_call` span, and the prompt is not a compaction summary that the agent CLI wrote; of several such tool calls, the one whose text equals the prompt with white space at both ends removed when exactly one does, and otherwise the one that started last.
   - Acceptance check: a tool call that sends the text to `wf-impl`, a tool call to `wf-spec` whose result came before the prompt, a tool call to `wf-spec` that starts after the prompt, and a Claude Code compaction summary (`isCompactSummary` true) of `wf-spec` written while a tool call to `wf-spec` runs give the `agent.session` span of `R13.AC1` no link; of two tool calls to `wf-spec` that both run at the time of the prompt, the link names the one whose text equals the prompt, also when it started first; of two whose texts both differ from the prompt, the link names the later one.
3. `R13.AC3` WHEN several prompts of a session file in one trace were sent by tool calls, the system SHALL give its `agent.session` span in that trace one link for each of those tool calls.
   - Acceptance check: two dispatched prompts `Item C: write the design` and `Item C: correct it` in one session file give its `agent.session` span of item `C` two links, to the two tool calls.
4. `R13.AC4` IF no tool call sent a prompt of a session, THEN the system SHALL give its `agent.session` span no link for that prompt.
   - Acceptance check: a session whose only prompt was typed, with no matching tool call in any session file, gives an `agent.session` span with no `links`, or an empty list.
5. `R13.AC5` WHEN a queued prompt of a session was sent by a tool call of another session file of the factory, the system SHALL give the `agent.session` span that holds the turn after it one span link to the `agent.tool_call` span of that tool call, by the time of the queued prompt and not by the time of the line before it.
   - Acceptance check: a Claude Code `wf-spec` session whose queued prompt `Item C: also this` has a `timestamp` inside the window of an orchestrator's `herdr agent prompt wf-spec "Item C: also this"` call, and follows a `tool_result` line written after that call ended, gives the `agent.session` span of `wf-spec` in the trace of item `C` one link to that call's `agent.tool_call` span.

### R14 Why a tool call failed

**User Story:** As an operator, I want each failed tool call to say what kind of failure it was, with its exit code and a message, so that I can tell a held lock from a timeout or an edit that did not match without reading every result.

#### Acceptance Criteria

1. `R14.AC1` WHEN an export cycle exports the span of a failed tool call, the system SHALL give it the attribute `error.type` with the error type of the tool call.
   - Acceptance check: failed pi results ending with `Command exited with code 2`, with `Command timed out after 30 seconds`, with a line `with-lock: res is still held after 60s` and `Command exited with code 75`, with `Command aborted`; a failed pi `edit` result `Could not find the exact text in f.txt. …`; a failed pi result `Tool nope not found`; a failed Claude Code `Bash` result whose first line is `Exit code 1`; a failed Claude Code result `Permission for this action was denied …`; and a failed pi `read` result `ENOENT: no such file or directory` give `command_exit_nonzero`, `command_timeout`, `lock_busy`, `aborted`, `edit_mismatch`, `invalid_input`, `command_exit_nonzero`, `permission_denied` and `unknown`.
2. `R14.AC2` WHEN the status line of a failed shell tool call reports the exit code of its command, the system SHALL give its span the integer attribute `process.exit_code` with that code.
   - Acceptance check: the pi result ending with `Command exited with code 2` gives 2, the Claude Code result whose first line is `Exit code 1` gives 1, and the pi result ending with `Command timed out after 30 seconds` has no `process.exit_code`.
3. `R14.AC3` The system SHALL give the span of each failed tool call the boolean attribute `factory.tool.timed_out`: `true` for the error type `command_timeout`, `false` for every other error type.
   - Acceptance check: the timed-out call of `R14.AC1` carries `true`; the call that exited with code 2 carries `false`.
4. `R14.AC4` WHILE `FACTORY_OTEL_CAPTURE` is not `full`, the system SHALL give the span of a failed tool call the fixed message of its error type as its status message.
   - Acceptance check: in `metadata` capture, the calls of `R14.AC1` arrive with `status.message` `command exited with code 2`, `command timed out`, `command exited with code 75`, `aborted`, `edit text not found`, `invalid input`, `command exited with code 1`, `permission denied` and `tool error`, and no received body holds a marker text written in their results.
5. `R14.AC5` WHILE `FACTORY_OTEL_CAPTURE` is `full`, the system SHALL give the span of a failed tool call, as its status message, the last line of its result that is not empty and not its status line, or its status line when there is no other, cut to 256 characters.
   - Acceptance check: in `full` capture, a pi result `building\nFAIL: marker-x\n\nCommand exited with code 1` arrives with `status.message` `FAIL: marker-x`; a pi result that is only `Command timed out after 30 seconds` arrives with that line; a result whose last line has 300 characters arrives with its first 256.
6. `R14.AC6` WHILE `FACTORY_OTEL_CAPTURE` is `full`, the system SHALL export the status message of `R14.AC5` with every secret that `otel-core-and-exporter` redacts replaced by `[REDACTED]`.
   - Acceptance check: a failed result whose last line holds a `ghp_` token arrives with `[REDACTED]` in its status message, and no received body holds the token.
7. `R14.AC7` WHEN an export cycle exports the span of a tool call that did not fail, the system SHALL give it no `error.type`, no `process.exit_code`, no `factory.tool.timed_out` and no status message.
   - Acceptance check: a pi `bash` result that is not an error and ends with `Command exited with code 0` gives a span with none of the three attributes and no `status.message`.

### R15 A failed call of the model

**User Story:** As an operator, I want a call of the model that failed or gave nothing to be marked as an error, so that a turn that did no work does not look like a success.

#### Acceptance Criteria

1. `R15.AC1` WHEN a pi response ended with `stopReason` `error`, the system SHALL export its `gen_ai.chat` span with status error and `error.type` = `model_error`.
   - Acceptance check: a pi response with `stopReason` `error` gives `status.code` 2 and `error.type` = `model_error`.
2. `R15.AC2` WHEN a pi response ended with `stopReason` `aborted`, the system SHALL export its `gen_ai.chat` span with status error and `error.type` = `aborted`.
   - Acceptance check: a pi response with `stopReason` `aborted`, `output` 0 and no `responseId` gives `status.code` 2 and `error.type` = `aborted`.
3. `R15.AC3` WHEN a response that `R15.AC1` and `R15.AC2` do not cover has no output tokens and no response identifier from its provider, the system SHALL export its `gen_ai.chat` span with status error and `error.type` = `empty_model_response`.
   - Acceptance check: a pi response with `stopReason` `stop`, `output` 0 and no `responseId` gives `status.code` 2 and `empty_model_response`; a pi response with `output` 0 and a `responseId` gives no `status.code` 2 and no `error.type`.
4. `R15.AC4` WHILE `FACTORY_OTEL_CAPTURE` is not `full`, the system SHALL give a `gen_ai.chat` span with status error the fixed message of its error type as its status message.
   - Acceptance check: in `metadata` capture, the spans of `R15.AC1`, `R15.AC2` and `R15.AC3` arrive with `model error`, `aborted` and `empty model response`, and no body holds the marker of an `errorMessage`.
5. `R15.AC5` WHILE `FACTORY_OTEL_CAPTURE` is `full`, WHEN a failed pi response records an `errorMessage`, the system SHALL give its `gen_ai.chat` span the first line of that message, cleaned like a text of `R6.AC4` and then cut to 256 characters, as its status message.
   - Acceptance check: in `full` capture, a pi response with `stopReason` `error` and `errorMessage` `marker-e: overloaded` arrives with `status.message` `marker-e: overloaded`.
6. `R15.AC6` WHEN a response has output tokens or a response identifier and did not end with `stopReason` `error` or `aborted`, the system SHALL export its `gen_ai.chat` span without status error and without `error.type`.
   - Acceptance check: the responses of `R2.AC1` arrive with no `status.code` 2 and no `error.type`.

### R16 What a compaction did

**User Story:** As an operator, I want each compaction to show how long it took, with which model, in which conversation, and how big the context was before and after, so that I can see what compaction costs and where it happens.

#### Acceptance Criteria

1. `R16.AC1` The system SHALL give each `agent.compaction` span the attribute `gen_ai.operation.name` = `compaction`.
   - Acceptance check: a pi compaction and a Claude Code `compact_boundary` give spans with `gen_ai.operation.name` = `compaction`.
2. `R16.AC2` WHEN the conversation of a session is known, the system SHALL give each `agent.compaction` span of that session the attribute `gen_ai.conversation.id` with its identifier.
   - Acceptance check: the compaction of a pi session `s-one` carries `s-one`, and that of a Claude Code session carries its `sessionId`.
3. `R16.AC3` WHEN a model is known for a session at a compaction, the system SHALL give the `agent.compaction` span the attribute `gen_ai.request.model` with that model: in pi, the model of the last `model_change` or response before it; in Claude Code, the model of the last response before it.
   - Acceptance check: a pi compaction after a response of model `m-one` and a Claude Code compaction after a response of model `c-model` carry those models; a compaction on the first line of its file carries none.
4. `R16.AC4` WHERE the session records the size of the context before a compaction, the system SHALL give its `agent.compaction` span the integer attribute `factory.compaction.tokens_before` with that size.
   - Acceptance check: a pi compaction with `tokensBefore` 180000 and a Claude Code `compact_boundary` with `compactMetadata.preTokens` 170000 carry 180000 and 170000.
5. `R16.AC5` WHERE the session records the size of the context after a compaction, the system SHALL give its `agent.compaction` span the integer attribute `factory.compaction.tokens_after` with that size.
   - Acceptance check: a Claude Code `compact_boundary` with `compactMetadata.postTokens` 9000 carries 9000; a pi compaction carries no `factory.compaction.tokens_after`.
6. `R16.AC6` WHERE the session records the duration of a compaction, the system SHALL give its `agent.compaction` span the time of its line as end time and a start time earlier by that duration.
   - Acceptance check: a Claude Code `compact_boundary` at `T` with `compactMetadata.durationMs` 41000 arrives with start (`T` − 41000 ms) and end `T`, in nanoseconds.
7. `R16.AC7` WHERE the session records no duration of a compaction, the system SHALL give its `agent.compaction` span the time of the line before it in its file as start time, and the time of its own line as end time.
   - Acceptance check: a pi compaction at `T1` whose line follows a line at `T0` arrives with start `T0` and end `T1`; a compaction on the first line of its file starts and ends at its own time.

### R17 The kind of a shell command

**User Story:** As an operator, I want each shell command an agent ran to say whether it waited, held a lock, polled, tested or worked with git, Walden or Herdr, so that I can see where the time of a round went without parsing the commands.

#### Acceptance Criteria

1. `R17.AC1` The system SHALL give the span of each shell tool call the attribute `factory.cmd.kind` with the kind of its command.
   - Acceptance check: the commands `bin/factory wait --limit 300` (and legacy `wait.py --timeout 300`), `cd wt/r/x && ../../../bin/factory lock suite -- tests/run.sh` (and legacy `with-lock.sh suite -- tests/run.sh`), `for i in $(seq 1 5); do test -e f && break; sleep 10; done`, `python3 run-proofs.py feat`, `bash tests/sample.test.sh R1.AC1`, `walden status feat`, `herdr agent prompt wf-spec "go"`, `git -C wt/r/x log -1`, `bin/factory status` and `ls -la` give `wait`, `lock`, `poll`, `proofs`, `test`, `walden`, `herdr`, `git`, `other` and `other`.
2. `R17.AC2` WHEN the simple commands of a command match more than one kind, the system SHALL give its span the kind that comes first in the order of the kinds.
   - Acceptance check: `git status; sleep 5; bin/factory wait` gives `wait`, and `while ! git fetch; do sleep 30; done` gives `poll`.
3. `R17.AC3` IF the command of a shell tool call cannot be read as words, as an unclosed quote, or is not a text, THEN the system SHALL give its span `factory.cmd.kind` = `other`.
   - Acceptance check: the command `echo "unclosed` and a `bash` call whose `command` argument is a number give `other`.
4. `R17.AC4` The system SHALL give no `factory.cmd.kind` to the span of a tool call that is not a shell tool call.
   - Acceptance check: a pi `read` call and a Claude Code `Edit` call give spans without `factory.cmd.kind`.

### R18 The skills an agent loaded

**User Story:** As an operator, I want to see which skills each agent loaded in each turn and each session, so that I can tell whether an agent worked from the skill it was meant to follow.

#### Acceptance Criteria

1. `R18.AC1` WHEN a tool call loads a skill, the system SHALL give its `agent.tool_call` span the attribute `factory.skill.name` with the name of the skill.
   - Acceptance check: a Claude Code `Skill` call with `skill` = `walden`, a pi `read` of `/x/skills/walden-testability/SKILL.md`, a Claude Code `Read` of `/x/.claude/skills/other/SKILL.md` and a pi `bash` call `cat /x/skills/walden/SKILL.md` give `walden`, `walden-testability`, `other` and `walden`; a pi `read` of `/x/README.md` and a Claude Code `Read` of `/x/wt/repo/feat/SKILL.md` give no `factory.skill.name`.
2. `R18.AC2` WHEN the tool calls of a turn, or the prompt just before its response, load at least one skill, the system SHALL give its `agent.turn` span the attribute `factory.skills.loaded`: the names of those skills, each once, in the order they were first loaded, joined with `,`.
   - Acceptance check: a pi turn whose prompt starts with `<skill name="walden"` and whose tool calls read the `SKILL.md` of `walden-testability` and again that of `walden` carries `walden,walden-testability`; a turn that loads no skill carries no `factory.skills.loaded`.
3. `R18.AC3` WHEN the turns of an `agent.session` span load at least one skill, the system SHALL give that span the attribute `factory.skills.loaded`: the names of those skills, each once, in the order they were first loaded, joined with `,`.
   - Acceptance check: a session whose first turn loads `walden` and whose second loads `walden-testability` and `walden` carries `walden,walden-testability`; a session that loads no skill carries no `factory.skills.loaded`.

## Non-Functional Requirements

- `NFR1` Standard library only and portability: the Go implementation uses only the Go standard library (`go.mod` stays without `require` directives), uses no GNU-only CLI flags, and passes `gofmt -l .`, `go vet ./...`, and `go test ./...` on Linux and macOS. Tests inject the clock and never sleep for whole seconds; any deadline constant in `*_test.go` carries the `// clock-bound` marker. Bridged by every criterion (including `R2.AC13` for the 60-second idle threshold).
- `NFR2` No cost when off: while telemetry is disabled nothing of a session is sent and no file of `state/telemetry/` is written for it. Bridged by `R1.AC7`, `R11.AC2`, and by `R1.AC1` and `R1.AC2` of `otel-core-and-exporter`.
- `NFR3` Read-only on the agents: the system never writes, moves or locks a session file. Bridged by `R1.AC8`.
- `NFR4` Privacy: what an agent wrote or read is content, exported only in `full` capture and cleaned by the exporter of `otel-core-and-exporter`; metadata spans carry names, identifiers, numbers, times and the fixed messages of the error types only. Bridged by `R6.AC1` to `R6.AC6`, `R14.AC4`, `R14.AC6`, `R15.AC4` and `R17.AC1`.
- `NFR5` Exactly once when the collector accepts: each span is sent once across cycles, restarts and final exports, and sent again, with the same identifiers, only after a failed cycle. Bridged by `R7.AC1` to `R7.AC7`, `R9.AC7`, `R10.AC8`, `R11.AC3` and `R11.AC6`.
- `NFR6` Incremental: a cycle reads only the bytes appended to each session file since the last cycle, and the lines it held back for a response or a tool call still incomplete. Bridged by `R7.AC1`, `R7.AC3` and `R2.AC13`.
- `NFR7` A sound tree: in every trace each child sits inside its parent's times, and each item trace has one root. Bridged by `R8.AC4`, `R9.AC4`, `R10.AC5`, `R10.AC6`, `R10.AC9` and `R10.AC10`.

## Constraints And Dependencies

- `C1` This feature depends on `otel-core-and-exporter`: its `internal/telemetry` package, settings rule, export cycle and CLI command, cursors in `state/telemetry/cursors.json`, identifiers of items and of the round, text cleaning, capture modes, and OTLP transport. Its design waits until `otel-core-and-exporter`'s design is approved and its branch is merged into this worktree.
- `C2` The code lives in `internal/telemetry` (extending the Go package of `otel-core-and-exporter`), with Go tests in `internal/telemetry` (and `internal/cli` where invoking the command) against an in-process `httptest` OTLP collector on `127.0.0.1`. `factory-metrics-and-lifecycle` extends the same package, and `factory-costs` reuses its session-folder discovery and session reader.
- `C3` No environment variable is added. The session folders are found from `HOME` and `CLAUDE_CONFIG_DIR`, shared with `bin/factory costs` (`factory-costs`).
- `C4` The session files of the tests are written by the tests, under a scratch `HOME` and a scratch `CLAUDE_CONFIG_DIR`. They hold made-up text only: no session of a real agent, and no real token, path or name, is copied into the repository.
- `C5` `gofmt -l .` prints nothing, `go vet ./...` and the Go tests of this feature pass, and `tests/lint.sh` passes; the full `tests/run.sh` suite runs at integration on the merged tree, not by a task of this revision. Legacy Python scripts (`scripts/telemetry*.py`, `scripts/session-costs.py`) and `tests/sessions.test.sh` stay untouched in this revision so the parity proof of `otel-docs-and-integration-tests` can compare Python 0.6.0 and Go before the Python files leave the repository.
- `C6` No observability vendor, host name, LAN address, user path or private name appears in any tracked file, and no compiled binary is committed.
- `C7` What a collector receives does not change: the span names, attributes, links, status codes and messages, redaction and truncation rules, the eight OpenTelemetry settings, and format 1 of `bin/factory status --json` stay as in 0.6.0 (except `telemetry.sdk.language` = `go`, decided by `otel-core-and-exporter`).
- `C8` Documentation updates for the Go telemetry commands (`references/running.md` section 11, `SKILL.md`, `README.md`) and the Python-vs-Go parity proof belong to `otel-docs-and-integration-tests`; removing `scripts/telemetry*.py`, `scripts/session-costs.py`, and `tests/sessions.test.sh` and switching `internal/closing/telemetry.go` to `bin/factory` belong to the telemetry-removal maintenance work. This revision does not edit `CHANGELOG.md`.

## Out Of Scope

- Agent CLIs other than pi and Claude Code.
- The sessions of Claude Code sub-agents (`subagents/` folders) and of pi sub-agents.
- A span for a tool call whose result never reaches its session file, such as one cut short by a killed agent.
- The system prompt of a session, and the definitions of its tools, even in `full` capture.
- A span that covers every turn after one prompt.
- The cost of a Claude Code response: Claude Code records a cost per session, not per response.
- Linking a `lock.run` span of `script-event-hooks` to the tool call that ran `bin/factory lock`.
- Changing the item of a span once it is exported, when `board/events.jsonl` changes later.
- The telemetry daemon loop, the attribute `factory.item.phase` on the spans of a session, the `item.phase` spans under `factory.item`, and the response metrics (`gen_ai.client.token.usage`, `gen_ai.client.operation.duration`, `factory.cost.usd`, including Claude Code `cost-state` accounting): `factory-metrics-and-lifecycle`.
- The `bin/factory costs` command and table formatting: `factory-costs`, which reuses this feature's session reader.
- `bin/factory close` invoking the final export (`factory-close` R6 AC8) and switching `internal/closing/telemetry.go` and `internal/agents/telemetry.go` from the Python exporter to `bin/factory`, as well as removing `scripts/telemetry*.py`, `scripts/session-costs.py`, and `tests/sessions.test.sh`: the telemetry-removal maintenance work.
- The sizes of the arguments and of the result of a tool call before they are cut, and the caps of each text: `otel-core-and-exporter`.
- `factory.cmd.is_wait`, which is the kinds `wait` and `poll` of `R17`, and a counter of the skills loaded (`factory.skill.loads`).
- Resetting the session of an agent between items (`/new`): the role and the templates of the factory (audit TEL-05, operational part).
- A status for `agent.turn` and `agent.session` from the status of their children.
- The cache written by a provider that records none, such as `gen_ai.usage.cache_creation.input_tokens` = 0 on every response of a provider that does not report it.
- A Claude Code `queued_command` whose `commandMode` is not `prompt` (a queued slash command or shell command), and the `queue-operation` lines: they are not prompts.
- The Claude Code lines of a failed request of the API (`<synthetic>` responses): they are not responses, and get no span.
- A skill loaded by any other means than those that the definition of loading a skill lists, such as a skill whose text an agent CLI puts in the system prompt.
- Spans read after the final export of the round, other than the new `agent.session` span of `R9.AC7`: they keep the parent of `R10.AC3` and `R10.AC4`, and may end after it.
- Exporting `agent.session`, `factory.item` or `factory.round` while the round runs, before the end that the definitions above give them.
- A parent for log records.
- A link from a prompt sent in another way than a tool call of a session file of the factory, such as the role prompt of `bin/factory agents` or a prompt the operator typed.
- Documentation updates for the Go telemetry commands and the 0.6.0-Python-vs-Go parity proof (`otel-docs-and-integration-tests`), and `CHANGELOG.md` (the release step).
